#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The hosted seller's entrypoint (DESIGN.md 5): ``server.py serve <seller>`` and ``server.py seed <seller>``.

``serve`` restores the seller's public base from the private bucket, then serves its signed MCP endpoint (one book per guest,
:mod:`endpoint`), its public ``/.well-known/ard.json`` and ``/commitments/...`` (from the base, never changed after the seed),
``/build.json`` and ``/health``, behind the per-address limits (:mod:`hostlimits`). ``seed`` makes the seller's profile and its
sample history inside GCP (the key is generated here and never printed) and publishes ``base/`` create-only.

Environment: ``ARD_HOSTED_BUCKET`` (the bucket; with ``ARD_HOSTED_STORE_DIR`` a local directory stands in for it),
``ARD_HOSTED_ROOT`` (state root on local disk, default ``/srv/ard``), ``ARD_HOSTED_ORIGIN`` (the public ``https://<host>``), ``ARD_HOSTED_HOSTS`` (more host names it answers to),
``ARD_HOSTED_BOOK`` (``fork`` or ``shared``), ``PORT``. No key, seed or file content is printed or logged: only names and sizes."""
from __future__ import annotations

import asyncio
import io
import json
from datetime import datetime, timezone
import os
import sys
import tarfile
import tempfile
import threading
import time
from pathlib import Path
from typing import Callable

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent))

#: The rail of the hosted sellers: US dollars, payment simulated, as the demo's main run (evidencebook#1820, #2133).
RAIL = "ucp"
# party.CURRENCY is read when the modules below load, so the rail is set first. Scenario A's is set only for the program itself:
# an import changes no environment under a process that has already read its own.
if os.environ.get("ARD_SCENARIO") == "b":
    os.environ.setdefault("ARD_RAIL", RAIL)
elif __name__ == "__main__":
    if os.environ.setdefault("ARD_RAIL", RAIL) != RAIL:
        raise SystemExit(f"ARD_RAIL={os.environ['ARD_RAIL']}: the hosted sellers take US dollars only (ARD_RAIL={RAIL}, or unset)")

import books as bk  # noqa: E402
import evidence_http  # noqa: E402
import hostlimits  # noqa: E402
import state  # noqa: E402

BUILD_FILE = Path(os.environ.get("ARD_HOSTED_BUILD_FILE", "/etc/ard-hosted-build"))
HEALTH, BUILD = "/health", "/build.json"
#: The most one request spends calling the adjudicator, all its calls together.
ADJUDICATOR_ROUND_S = 30
INIT_WAIT_S = 30  # building an agent waits this long for a checkpoint at most: the request has spent time before it
STEP_MARGIN_S = 15  # DESIGN.md 3 step 3
STAMP_EVERY_S = 30  # a card read stamps at most this often (DESIGN.md 3d)


def store_from_env() -> state.ObjectStore:
    if os.environ.get("ARD_HOSTED_STORE_DIR"):
        return state.LocalStore(Path(os.environ["ARD_HOSTED_STORE_DIR"]))
    return state.GcsStore(os.environ["ARD_HOSTED_BUCKET"])


def build_info() -> bytes:
    """What this image is (capsulectl release, demo commit), written at build time: never anything from the state."""
    lines = BUILD_FILE.read_text().splitlines() if BUILD_FILE.is_file() else []
    return json.dumps({"build": lines}, sort_keys=True).encode()


#: A cut-only tick: under capsulectl-deal's 2 s floor for a witness request, so it records the checkpoint and sends nothing.
CUT_ONLY = ("--deliver-for", "1ms")
#: A delivering tick also cuts a checkpoint that has come due; none is sent this close to one, so no cut goes out unsaved.
DUE_MARGIN_S = 10
#: What the cut says of the checkpoint it made: the delivering tick, which cuts none, does not say it.
CUT_FACTS = ("state", "tick", "checkpoint", "stamped_on_demand")


def two_phase(party, name: str, *args, **kw) -> dict:
    """``Party.tick`` or ``Party.stamp`` for a hosted book, in two phases (evidencebook#1765): cut and record the checkpoint,
    snapshot the book to the bucket, then deliver. An instance that dies after the witness took a checkpoint leaves a
    snapshot that holds it, so the restored book continues the witness's chain (without this it is refused, 409)."""
    deadline = args[0] if name == "tick" and args else kw.get("deadline")
    kind = "routine" if name == "tick" else (args[0] if args else kw.get("kind", "deal"))
    stamp, made = ("--now",) if name == "stamp" else (), {}
    for _ in range(2):  # again when the save took so long that the next checkpoint is about to come due
        cut = party.run("tick", *stamp, *CUT_ONLY)
        stamp = ()
        if cut.get("state") == "ticked" and not made:  # the first: StampWait takes this or any later one as its receipt
            made = {k: cut[k] for k in CUT_FACTS if k in cut}
        bk.save_now(party.dir.parent)
        if not _due_within(cut.get("due"), DUE_MARGIN_S):  # read after the save, just before the send
            out = party.run("tick") if deadline is None else party.run_by(deadline, "tick")
            return party._fed({**out, **made}, kind)
    return party._fed({**cut, **made}, kind)  # nothing sent: the next poll cuts the due one, saves and sends


def _due_within(due, seconds: float) -> bool:
    try:
        at = datetime.fromisoformat(str(due).replace("Z", "+00:00"))
    except ValueError:
        return False
    return (at - datetime.now(timezone.utc)).total_seconds() < seconds


#: The sellers a hosted service can be: scenario A's two, and scenario B's two (run with ``ARD_SCENARIO=b``).
SELLER_NAMES = ("alder", "kestrel", "tallbrook", "sparrow")
#: Standing terms only the hosted server loads: a hosted seller has no owner to ask (evidencebook#1820).
HOSTED_TERMS = Path(__file__).resolve().parent / "terms"
#: The names scenario B's two sellers are listed and shown under (listing/build.py PUBLIC; Sherlock on actionstate#3118).
PUBLIC_NAMES = {"tallbrook": "Brackwillow Desk Supply", "sparrow": "Marlowick Refurb"}
#: Said with every offer, so the buyer reads it before agreeing: the offer states returns and a warranty this seller refuses.
RECORDED_ONLY = "In the guest run these terms are recorded only: the hosted seller takes no return or warranty claim."
#: The adjudicator as an agreement names it (key id, rules), kept in the seller's folder. Public: a hosted seller never
#: holds the adjudicator's private key.
ADJUDICATOR_FILE = "adjudicator.json"


def offer_terms_file(seller: str) -> Path:
    """The offer-terms file a hosted scenario B seller negotiates under."""
    import seller_b as sb

    own = HOSTED_TERMS / f"{seller}.md"
    return own if own.is_file() else sb.TERMS_DIR / f"{seller}.md"


#: The rail an alder or kestrel book was seeded on, in the seller's own folder, so that every copy of the book holds it.
RAIL_FILE = "rail"


class WrongBook(RuntimeError):
    """A stored alder or kestrel book this server must not serve."""


class DollarBooks:
    """The store of a serving alder or kestrel. Every read of the base or the live book, the one a request restores included, is refused
    unless the book was seeded in dollars (#2133) and has the base's own key, so neither an old msat book nor a live book left
    from the seller before a replacement is ever stamped or written. Scenario B's sellers have always counted in dollars and
    are served from their store as it is."""

    def __init__(self, store: state.ObjectStore, seller: str):
        self.store, self.seller, self.key = store, seller, None
        for obj in (f"base/{seller}.tar", f"live/{seller}.tar"):  # both now, before anything starts; the base's key first
            self.get(obj)

    def get(self, name: str) -> tuple[bytes, int] | None:
        got = self.store.get(name)
        if got is not None and name in (f"base/{self.seller}.tar", f"live/{self.seller}.tar"):
            self._check(name, got[0])
        return got

    def generation(self, name: str) -> int:
        return self.store.generation(name)

    def put(self, name: str, data: bytes, if_generation_match: int) -> int:
        return self.store.put(name, data, if_generation_match)

    def _check(self, name: str, data: bytes) -> None:
        import publish

        with tarfile.open(fileobj=io.BytesIO(data)) as t:
            mark = f"{self.seller}/{RAIL_FILE}"
            rail = t.extractfile(mark).read().decode() if mark in t.getnames() else None
        if rail != RAIL:
            raise WrongBook(f"{name} was not seeded in US dollars: replace the seller (DEPLOY.md 8)")
        key = publish._key_id(data, self.seller)
        self.key = self.key or key
        if key != self.key:
            raise WrongBook(f"{name} holds another identity than the seller's base: retire it (DEPLOY.md 8)")


def seller_agent_class():
    """``flow.SellerAgent`` whose scenario B negotiation needs no adjudicator key and no owner."""
    import flow

    class HostedSellerAgent(flow.SellerAgent):
        def negotiation(self):
            if flow.SCENARIO != "b":
                return None
            import offer_terms as ot
            import seller_b as sb

            named = json.loads((Path(self.home) / self.name / ADJUDICATOR_FILE).read_text())
            b = sb.SellerB(self.home, self.party, ot.load(offer_terms_file(self.name)), named,
                           flow.SELLERS[self.name]["terms_pack"])
            import authorize as az

            if az.sealed_digest(self.party, b.t) != b.t.digest:  # a file edited since the seed sealed it sells nothing
                raise RuntimeError(f"{self.name}: the offer terms file is not the one sealed at seed: seed again")
            b._price_code = lambda *_: None  # no hosted checkout takes a code; the buyer pays on the simulated rail
            b.keeps_agreements = False  # as flow.SellerAgent: the buyer's agreement is its own step's
            b.tell = self.event
            answer = b._answer

            def said(th, thread, doc):
                if doc.get("kind") == "offer":
                    why = doc.get("why") or {}
                    doc = {**doc, "why": {**why, "rule": " ".join(filter(None, (why.get("rule"), RECORDED_ONLY)))}}
                return answer(th, thread, doc)

            b._answer = said
            return b

    return HostedSellerAgent


class HostedAgent:
    refused = False  # set while a round runs when the witness refuses the chain (class default: a test builds the agent without __init__)
    """One book's seller agent, driven request by request: its loop body is one :meth:`round` (a request to
    ``flow.SellerAgent``'s steps, then the cadence-gated card publication). Built once per loaded book."""

    def __init__(self, home: Path, seller: str):
        import party as party_mod

        self.seller, self.last_card, self.card_now = seller, float("-inf"), False
        self.refused = False  # the witness refused a checkpoint as not continuing its chain (409) during this round
        # building the agent stamps (the witness takes a checkpoint): a refusal there is watched too, and raised before the book is
        # committed. The class methods are wrapped only while the agent is built (one agent is built at a time, under the seller's lock).
        saved = {n: getattr(party_mod.Party, n) for n in ("tick", "stamp")}
        party_mod.Party.deadline = min(time.monotonic() + INIT_WAIT_S,  # read by the wait while the agent is built
                                       getattr(bk.building, "deadline", float("inf")) - STEP_MARGIN_S)
        try:
            for n in saved:
                setattr(party_mod.Party, n, self._watched(n, saved[n]))
            self.agent = seller_agent_class()(home, seller, start=False, hosted=True)
        finally:
            for n, f in saved.items():
                setattr(party_mod.Party, n, f)
            party_mod.Party.deadline = None
        # building the agent published a stamped card: a card read in the same request does not wait for a second one
        self.last_stamp, self.built = time.monotonic(), True
        if self.refused:
            self.refused = False
            self.agent.stop() if hasattr(self.agent, "stop") else None
            raise bk.StampRefused("the witness refused this book's checkpoint while the agent was built")
        failed = self.agent.failed  # the agent keeps a failed step in the book's own log; Cloud Logging sees only stdout

        def logged(what: str, exc: BaseException) -> None:
            """One line on stdout: the step and the exception class, never the message (it can name a record) or a key."""
            print(f"seller step failed: {self.seller}: {what}: {type(exc).__name__}", flush=True)
            failed(what, exc)
        self.agent.failed = logged
        # the limit is enforced where a deal is accepted (an offer that was stored while the seller could not take it, and is taken by a later
        # round, must not take the book past its limit): the agent's own step is wrapped
        take = self.agent._take_offer

        def limited(deal_id, f, p, listed):
            import endpoint as ep
            handled = Path(home) / seller / "handled"
            # a deal already accepted (its own `agreed` mark) goes on to its end: a retry after a failed handoff is not a new deal
            if not (handled / f"{deal_id}.agreed").is_file() and len(list(handled.glob("*.agreed"))) >= ep.MAX_GUEST_DEALS:
                raise ValueError("the demo seller's guest deal limit is reached")  # the agent marks the offer rejected and releases it
            return take(deal_id, f, p, listed)
        self.agent._take_offer = limited
        # a witness that refuses a checkpoint is not an exception: it comes back inside the tick result, as ``pending``. That
        # hid the 409 of forked books; each pending entry now goes to stdout (its reason and checkpoint, nothing else)
        for name in ("tick", "stamp"):
            setattr(self.agent.party, name, self._watched(name, getattr(self.agent.party, name)))
        self.deadline = float("inf")  # set by the request path before each round (the provider's monotonic clock)

    def _watched(self, name: str, orig):
        def watched(*args, **kw):
            # ``orig`` is the party's bound method, or (while the agent is built) the class's, whose first argument is the party
            party = getattr(orig, "__self__", None)
            rest = args
            if party is None and args:
                party, rest = args[0], args[1:]
            # a party with its capsulectl ticks in two phases; a test's stand-in has none and is only watched
            out = two_phase(party, name, *rest, **kw) if hasattr(party, "ctl") else orig(*args, **kw)
            for p in (out.get("pending") or []) if isinstance(out, dict) else []:
                text = " ".join(str(p.get("text") or "").split())[:300]  # the witness's own words (the HTTP status), no key or record
                print(f"witness pending: {self.seller}: {name}: checkpoint {p.get('checkpoint')}: {p.get('reason')}: {text}", flush=True)
                status = p.get("http_status")  # the row's own status (evidencebook#1242), not its text
                # a 409, or no integer status (none: a capsulectl-deal older than v0.1.15; or a value that is not a number): taken
                # for a 409, so the book is not committed
                if p.get("reason") == "witness_error" and (status == 409 or not isinstance(status, int) or isinstance(status, bool)):
                    self.refused = True
            return out
        return watched

    def round(self) -> None:
        a = self.agent
        if (p := getattr(a, "party", None)) is not None:  # every step's wait for a checkpoint ends inside the request
            p.deadline = self.deadline - STEP_MARGIN_S
        import link  # the adjudicator's link, when this seller has one: its calls share what is left of the request

        if judge := link.adjudicators.get(getattr(a, "name", "")):
            # short of the deadline by the margin a step needs: the round still ends and its snapshot is committed
            judge.until = min(self.deadline - STEP_MARGIN_S, time.monotonic() + ADJUDICATOR_ROUND_S)
        negotiation = getattr(a, "b", None)  # scenario B: asks and counters, as flow.SellerAgent's own loop takes them
        for what, step in (*((("answering the buyer's ask or counter", negotiation.step),) if negotiation else ()),
                           ("taking the buyer's offer", a._offers), ("keeping the buyer's agreement", a._agreements),
                           ("taking the payment and delivering", a._payments),
                           ("keeping the buyer's statement", a._statements), ("keeping the dispute", a._disputes),
                           ("answering the adjudicator's request for your books", a._requests),
                           ("entering the adjudicator's ruling", a._rulings),
                           ("keeping the buyer's copy of the ruling", a._named)):
            if time.monotonic() + STEP_MARGIN_S > self.deadline:  # no step is started that the request cannot finish
                break
            try:
                step()
            except Exception as exc:  # one plain line in the book's own log, retried on the next request
                a.failed(what, exc)
        if self.refused:  # before anything is committed or answered: see books.StampRefused
            self.refused = False
            raise bk.StampRefused("the witness refused this book's checkpoint")
        built, self.built = getattr(self, "built", False), False
        fresh, self.card_now = self.card_now, False  # a card read asks for a stamp that covers the deals so far
        # at most one such stamp in STAMP_EVERY_S: it holds the seller's one lock and costs a witness round trip, so a reader
        # polling the card cannot starve the guests who are dealing (it reads the current card instead)
        if fresh and not built and time.monotonic() - self.last_stamp >= STAMP_EVERY_S and time.monotonic() + STEP_MARGIN_S <= self.deadline:
            a.republish(now=True)
            self.last_card = self.last_stamp = time.monotonic()
        elif time.monotonic() - self.last_card > 20 and time.monotonic() + STEP_MARGIN_S <= self.deadline:
            a.republish()
            self.last_card = time.monotonic()
        if self.refused:  # a stamp in the card's publication (the steps above raise at their own end)
            self.refused = False
            raise bk.StampRefused("the witness refused this book's checkpoint")

    def close(self) -> None:
        self.agent.stop()


def base_pages(root: Path, seller: str, origin: str):
    """The seller's public pages from its base: ``/.well-known/ard.json``, its signed commitment and its policy file."""
    import ard
    import stage
    from cast import SCENARIO, SELLERS

    base = root / "base"
    entry = {**SELLERS[seller], "catalog_url": stage.catalog_url(seller, SELLERS[seller]["product"]),
             # scenario B sells by negotiation and serves no checkout, so it has no order number to pay under
             **({"payment": ard.TEST_PAYMENT} if SCENARIO != "b" else {})}

    def get(path: str) -> bytes | None:
        f = base / "stage" / "commitments" / f"{seller}.json"
        if not f.is_file():
            return None
        doc = json.loads(f.read_bytes())
        if path == ard.WELL_KNOWN:
            return json.dumps(ard.manifest(seller, entry, doc, origin), sort_keys=True).encode()
        if path == f"/commitments/{seller}.json":
            return ard.commitment_octets(doc)
        uri = doc.get("lcap", {}).get("policy_uri", "")
        if uri and path == f"/commitments/{uri}" and stage.POLICY_URI.fullmatch(uri):
            p = base / "stage" / "commitments" / uri
            return p.read_bytes() if p.is_file() else None
        return None
    return get


class PublicPages:
    """ASGI: the unsigned public pages (and ``/health``); everything else goes to the signed MCP app."""

    def __init__(self, app, get, asks=None):
        self.app, self.get, self.asks = app, get, asks

    async def __call__(self, scope, receive, send):
        if scope["type"] == "http" and scope["method"] == "GET":
            path = scope["path"]
            body = b"ok" if path == HEALTH else build_info() if path == BUILD else (
                self.get(path) if path == "/.well-known/ard.json" or path.startswith("/commitments/") else None)
            ctype = b"text/plain" if path == HEALTH else b"application/json"
            if path == "/asks" and self.asks is not None:
                body, ctype = await asyncio.to_thread(self.asks), b"text/html; charset=utf-8"
            if body is not None:
                await send({"type": "http.response.start", "status": 200, "headers": [
                    (b"content-type", ctype), (b"content-length", str(len(body)).encode()), (b"cache-control", b"no-store")]})
                return await send({"type": "http.response.body", "body": body})
        await self.app(scope, receive, send)


def asks_window(seller: str, store: state.ObjectStore) -> Callable[[], bytes]:
    """``GET /asks`` (scenario B): the shared book's incoming asks, read from a copy of its stored snapshot: no round runs
    and nothing is written."""
    from endpoint import asks, asks_page

    def page() -> bytes:
        got = store.get(f"live/{seller}.tar")  # none until a guest has written
        seen = []
        if got is not None:
            with tempfile.TemporaryDirectory() as tmp:
                state.unpack(got[0], Path(tmp))
                seen = asks(Path(tmp), seller)
        return asks_page(PUBLIC_NAMES[seller], seen)
    return page


def public_hosts(origin: str) -> tuple[str, ...]:
    """The host names the seller is reached at over HTTPS: the origin's, and any in ``ARD_HOSTED_HOSTS`` (comma separated; the
    service's own ``*.run.app`` name, which works before and without a domain mapping). An ``http://`` origin (a test on this
    computer) has none: that is the endpoint's plain-http case."""
    from urllib.parse import urlparse

    u = urlparse(origin)
    if u.scheme != "https" or not u.hostname:
        return ()
    extra = [h.strip().lower() for h in os.environ.get("ARD_HOSTED_HOSTS", "").split(",") if h.strip()]
    return tuple(dict.fromkeys([u.hostname.lower(), *extra]))


def build_app(seller: str, store: state.ObjectStore, root: Path, origin: str, mode: str = "shared"):
    from endpoint import HostedEndpoint

    root = Path(root)
    import adjudicator as adj

    adj.public_url()  # a malformed address stops the seller here, not at its first dispute
    base = state.Book(store, seller, root / "base")
    got = store.get(base.base)
    if got is None:
        raise SystemExit(f"no {base.base}: run `server.py seed {seller}` first")
    state.unpack(got[0], root / "base")
    new_books = hostlimits.NewBooks()
    provider = bk.BookProvider(store, seller, root, lambda home: HostedAgent(home, seller), mode=mode,
                               new_book_allowed=new_books.allow, new_book_refund=new_books.refund, on_wedged=lambda: threading.Timer(1, os._exit, (3,)).start())
    get = base_pages(root, seller, origin)
    hosts = public_hosts(origin)
    ep = HostedEndpoint(provider, seller, get, address=hostlimits.ADDRESS.get, public_hosts=hosts)
    app = PublicPages(ep.app(), get, asks_window(seller, store) if os.environ.get("ARD_SCENARIO") == "b" else None)
    if evidence_http.enabled():  # default off (evidencebook-skills#1203): a seller without the switch serves none of its paths
        signer = evidence_http.Signer(root / "base" / seller / "deal" / "signing.seed")
        provider.reserve = evidence_http.reserve_for(seller)
        app = evidence_http.EvidenceRoutes(app, evidence_http.EvidenceHttp(
            provider, seller, origin, signer,
            listed=evidence_http.listed_derivations(root / "base" / "stage" / "commitments" / f"{seller}.json")), hosts)
    limited = hostlimits.IpLimits(app)
    limited.provider = provider
    return limited


#: How often, and for how long after a dispute arrives, the seller runs a round with no request: until the adjudicator has
#: ruled, the ruling is entered and its stamp is proved.
DISPUTE_ROUND_S = 15


def open_dispute(root: Path, now: float) -> bool:
    """Whether a book here took a dispute recently enough that a ruling or its stamp may still be on the way."""
    import adjudicator as adj

    return any(adj.open_dispute(d, now) for d in root.glob("books/**/handled"))


def dispute_timer(provider, root: Path, wait: Callable[[float], None] = time.sleep) -> None:
    first = True  # one round at start restores the book, so a dispute open before a restart is found
    while True:
        wait(DISPUTE_ROUND_S)
        try:  # one round under the book's own lock and snapshot, as a request runs it
            if first or open_dispute(root, time.time()):
                provider.serve("dispute-timer", False, lambda home: None)
                first = False
        except Exception as exc:  # noqa: BLE001 -- the next tick tries again
            print(f"dispute round failed: {type(exc).__name__}", flush=True)


def seed_one(seller: str, home: Path, store: state.ObjectStore, say=print) -> None:
    """Make ``seller``'s profile and sample history in ``home`` and publish ``base/`` (create-only). Mirrors
    ``seed.seed`` for one seller (a request to share that function is in DESIGN.md 8); the base card is cut only after the
    sample deals' held-from minute, so every guest's first card counts them held."""
    import adjudicator as adj
    import flow
    import party as pt
    import seed as sd
    from cast import HELD_FROM, SAMPLE_DEALS, SELLERS, sample_buyer

    home = Path(home)
    if store.get(f"base/{seller}.tar") is not None:
        raise SystemExit(f"{seller} already has a base: replacing an identity is a decision (DESIGN.md 3), not a rerun")
    if (home / seller / "deal").exists():  # a seed that stopped part way: its deals' windows are over and can never count held
        raise SystemExit(f"{home} holds {seller}'s profile from a seed that did not finish: delete it, then run the seed again")
    named = adj.Adjudicator(home).create().named()
    s = pt.Party(home, seller).create("node", neutral=True, witness=False)
    if flow.SCENARIO == "b":  # the negotiation's two inputs a restored book must hold: the public naming, the sealed terms
        import authorize as az
        import offer_terms as ot

        (home / seller / ADJUDICATOR_FILE).write_text(json.dumps(named))
        az.seal_terms(s, ot.load(offer_terms_file(seller)))
    else:
        (home / seller / RAIL_FILE).write_text(os.environ.get("ARD_RAIL", ""))
    b = pt.Party(home, sample_buyer(seller)).create("person", neutral=True, witness=False)
    window_end = int(time.time()) + sd.MAKE_S
    errors: list[str] = []

    def stream(k: int) -> None:
        for i in range(k, SAMPLE_DEALS[seller], sd.STREAMS):
            try:
                sd.sample_deal(b, s, SELLERS[seller]["price_msat"], named, window_end)
            except Exception as exc:  # noqa: BLE001
                errors.append(f"sample deal {i + 1}: {exc}")
                return
    ts = [threading.Thread(target=stream, args=(k,)) for k in range(sd.STREAMS)]
    [t.start() for t in ts]
    [t.join() for t in ts]
    if errors:
        raise SystemExit(f"{seller}: seed stopped: {'; '.join(errors)}")
    s.add_witness()
    wait = pt.StampWait()
    while pt.witnessed():
        try:
            got = s.stamp()
        except pt.Refused as exc:
            got = {"error": str(exc)}
        if wait.add(got) and time.time() < window_end:
            break
        if time.time() > window_end - 5:
            raise SystemExit(f"{seller}: its sample deals were not stamped by the witness within their window")
        time.sleep(1)
    held_from = sd._floor_minute(window_end) + 60
    (home / HELD_FROM).write_text(str(held_from))
    agent = seller_agent_class()(home, seller, start=False, hosted=True)  # waits for the held-from minute, then cuts the card and commitment
    agent.stop()
    state.Book(store, seller, home).publish_base()
    say(f"{seller}: base published (sample history {SAMPLE_DEALS[seller]} deals)")


USAGE = ("usage: server.py serve|seed <alder|kestrel>\n"
         "       server.py publish <alder|kestrel> ...\n"
         "       server.py restore <alder|kestrel> <backup object> <generation>")


def main(argv: list[str]) -> None:
    if len(argv) >= 3 and argv[1] == "publish" and set(argv[2:]) <= set(SELLER_NAMES):
        import publish

        publish.publish(store_from_env(), argv[2:])
        return
    if len(argv) == 5 and argv[1] == "restore" and argv[2] in SELLER_NAMES and argv[4].isdigit():
        import publish

        print(f"restored; base generation {publish.restore(store_from_env(), argv[2], argv[3], int(argv[4]))}")
        return
    if len(argv) != 3 or argv[1] not in ("serve", "seed"):
        raise SystemExit(USAGE)
    cmd, seller = argv[1], argv[2]
    root = Path(os.environ.get("ARD_HOSTED_ROOT", "/srv/ard"))
    store = store_from_env()
    if cmd == "seed":
        seed_one(seller, root / "seedhome", store)
        return
    import adjudicator as adj
    import uvicorn

    mode = os.environ.get("ARD_HOSTED_BOOK", "shared")
    if mode != "shared":
        raise SystemExit("ARD_HOSTED_BOOK is shared: books forked from one seller share one witness chain, and the witness refuses "
                         "all but the first fork to stamp (409), so only a shared book is served (DESIGN.md 3)")
    adj.enable()
    if os.environ.get("ARD_SCENARIO") != "b":
        try:
            store = DollarBooks(store, seller)
        except WrongBook as exc:
            raise SystemExit(str(exc)) from None
    app = build_app(seller, store, root, os.environ["ARD_HOSTED_ORIGIN"], mode)
    if adj.public_url():  # a dispute's ruling arrives when no buyer is calling: rounds are run for it (evidencebook#1744)
        threading.Thread(target=dispute_timer, args=(app.provider, root), daemon=True).start()
    uvicorn.run(app, host="0.0.0.0", port=int(os.environ.get("PORT", "8080")), log_level="warning", proxy_headers=False)


if __name__ == "__main__":
    main(sys.argv)
