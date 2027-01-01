# SPDX-License-Identifier: Apache-2.0
"""The seller's signed MCP endpoint (:class:`seller_mcp.SellerEndpoint`) over a guest's own book.

Each tool body of the base endpoint is overridden to run through :meth:`books.BookProvider.serve`: the guest's request reaches
only the book of the key that signed it. A key with no book is answered from the seller's base (its public ``ard.json``,
commitment and the sample-history card), and a call that would change a deal it has no book for is refused so the buyer starts
over (a returned guest after the book expired). Per-key limits and the per-book caps are applied here, where the key is known."""
from __future__ import annotations

import hashlib
import html
import json
import re
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable

import books as bk
import adjudicator as adj
import cast
import state
import wire
import hostlimits as limits
from party import Refused
from seller_mcp import SellerEndpoint

BUSY = "busy, retry later"
RESTARTED = "this seller restarted; start the deal again"
#: A file this demo seller's own capsulectl could not read (it marks it rejected): most often a buyer on a newer capsulectl than the release the
#: hosted sellers run (a main-mode install: the payment record then carries a field the release does not know).
REJECTED_LEG = ("This demo seller could not read your {kind}, so it did not accept it.{money} If you installed from main rather than from the "
                "release, that is the likely cause: install the release (the set-up without --main) and start again.")
NO_MONEY = " No money moved (the payment is simulated)."
#: The shared book holds every guest's deal (each counted on the seller's card, Sherlock2's ruling); it takes this many, then the
#: seller is replaced by a new one (a new identity: a reset to the seed would break the witness's chain, DESIGN.md 3).
MAX_GUEST_DEALS = 100
MAX_DEALS_PER_KEY_DAY = 3
DAY_S = 86400
DEAL_STARTS_PER_ADDRESS_DAY, DEAL_STARTS_PER_SELLER_DAY = 30, 400  # a workshop shares one address; a griefer's keys are free
LIMIT_LINE = ("This demo seller has reached its limit of {n} guest deals. A new demo seller, with a new key and fresh records, "
              "replaces it; try again once it is listed.")
KEY_LINE = ("This demo seller takes {n} deals in 24 hours from one buyer, so it will not take another from you until the oldest "
            "of your {n} is more than 24 hours old.")
screens_HOSTED_NO_DISPUTE = "The guest run does not include disputes: this is a demo seller."  # screens.HOSTED_NO_DISPUTE (the buyer's)
#: Scenario B's sellers refuse all three of these, so their refusal names all three (Sherlock on actionstate#3118).
HOSTED_NO_AFTER_DEAL = "The guest run does not include disputes, warranty claims or returns: this is a demo seller."
CARD = re.compile(r"/cards/([a-z0-9-]+)\.json")


def _handled(home: Path, seller: str, deal_id: str) -> bool:
    """Whether the seller accepted this deal: its ``agreed`` mark, which ``flow.SellerAgent`` writes only after it has received the
    offer (a verified, signed one) and sealed its agreement. The ``offer`` mark is no proof: it is also written for an offer that was
    refused. A junk offer a key can write for free is never accepted, so it never counts against the limit and is dropped."""
    if (home / seller / "handled" / f"{deal_id}.agreed").is_file():
        return True
    # scenario B: the negotiation's own record says what was agreed (seller_b.Thread); a buyer's agreement may never come
    return any(t.get("agreed") and deal_id in {t.get("thread"), t.get("agreed"), *t.get("offers", {})} for t in _threads(home, seller))


def _threads(home: Path, seller: str) -> list[dict]:
    """Scenario B's negotiations in the book (``<seller>/b/<thread>.json``); none in scenario A."""
    out = []
    for f in (home / seller / "b").glob("*.json"):
        try:
            t = json.loads(f.read_text())
        except (OSError, ValueError):
            continue
        if isinstance(t, dict) and "thread" in t:
            out.append(t)
    return out


def _starts(home: Path, seller: str, live: dict[str, tuple[str, float]]) -> dict[str, tuple[str, float]]:
    """The bindings that are one deal each, what the limits count. In scenario B a negotiation binds several ids (its
    ``ask``, each offer and counter), and the deal is the ``ask``'s."""
    if cast.SCENARIO != "b":
        return live
    return {d: v for d, v in live.items() if wire.path(home, seller, d, "ask").is_file()}


def _ask_again(home: Path, seller: str, deal_id: str, content: str) -> None:
    """A negotiation is begun once, under an id nothing else holds: an id already bound (an ask, or an offer or a counter
    of a negotiation) takes no new ask, which would write over it and count as no new deal."""
    ask = wire.path(home, seller, deal_id, "ask")
    if ask.is_file() and ask.read_text() == content:  # a retry
        return
    if (home / "stage" / "wire" / seller / f"{deal_id}.key.bound").is_file():
        raise Refused("this deal is already under negotiation: ask under a new one")


def asks(home: Path, seller: str) -> list[tuple[float, str]]:
    """When each ask came in and the fingerprint of the key that signed it, newest first; nothing of what was asked."""
    seen = [(t, hashlib.sha256(k.encode()).hexdigest()[:16]) for d, (k, t) in _bindings(home, seller).items()
            if wire.path(home, seller, d, "ask").is_file()]
    return sorted(seen, reverse=True)


def asks_page(label: str, seen: list[tuple[float, str]]) -> bytes:
    """The seller's read-only window: the asks it has had."""
    rows = "".join(f"<tr><td>{datetime.fromtimestamp(t, timezone.utc):%Y-%m-%d %H:%M:%S} UTC</td><td><code>{fp}</code></td></tr>"
                   for t, fp in seen) or '<tr><td colspan="2">No asks yet.</td></tr>'
    return ('<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">'
            f"<title>{html.escape(label)}: incoming asks</title><h1>{html.escape(label)}: incoming asks</h1>"
            "<p>A fictional demo seller: nothing is for sale and payment is simulated. Each row is a request for an offer: "
            "when it arrived and a fingerprint of the key that signed it. What was asked is not shown.</p>"
            f"<table><tr><th>Arrived</th><th>Key fingerprint</th></tr>{rows}</table>").encode()


def _bindings(home: Path, seller: str) -> dict[str, tuple[str, float]]:
    """The guest deals in the book: deal id -> (the key it is bound to, when it was bound). A binding file is written only for a
    deal a guest made (the sample history made none)."""
    wire = home / "stage" / "wire" / seller
    out = {}
    for f in (wire.glob("deal-*.bound") if wire.is_dir() else []):
        try:
            out[f.name.split(".")[0]] = (json.loads(f.read_text())["key"], f.stat().st_mtime)
        except (OSError, ValueError, KeyError):
            continue
    return out


def _negotiating(home: Path, seller: str) -> set[str]:
    """The ids of the scenario B negotiations the seller has answered with an offer: a person is deciding, so they stand for
    a day, not for :data:`BARE_BINDING_S`. With them, each id the outbox answers naming one of those offers (a declined
    counter's own), so the same counter sent again still finds its answer."""
    ids = {d for t in _threads(home, seller) if t.get("offers") for d in (t["thread"], *t["offers"])}
    for f in (home / "stage" / "outbox" / seller).glob("*/*.answer.json"):
        try:
            stands = json.loads(f.read_text()).get("stands") or {}
        except (OSError, ValueError):
            continue
        if stands.get("deal_id") in ids:
            ids.add(f.name.split(".")[0])
    return ids


#: A binding (made by the first file of a deal, its ``from``) that no offer follows within this long is not a deal: it is dropped.
BARE_BINDING_S = 900


def _forget(home: Path, seller: str, deal_id: str) -> None:
    """Drop what a deal that never was leaves behind: its files both ways and, in scenario B, its negotiation and the marks
    that say it was taken, so the same ask sent again is answered again."""
    b = home / seller / "b"
    for folder, pattern in ((home / "stage" / "wire" / seller, f"{deal_id}.*"), (home / "stage" / "outbox" / seller, f"*/{deal_id}.*"),
                            (b, f"{deal_id}.json"), (b / "deal", deal_id), (b / "handled", f"{deal_id}.*"),
                            (home / seller / "handled", f"{deal_id}.offer-refusal")):  # who was refused, and why
        for f in folder.glob(pattern):
            f.unlink(missing_ok=True)


def _prune_bare_bindings(home: Path, seller: str, now: float) -> None:
    """Drop the bindings no offer followed: a key is free, so a bare ``from`` must not spend the seller's deal budget (or grow
    its book) for ever. The deal's own files go with it."""
    wire = home / "stage" / "wire" / seller
    kept = _negotiating(home, seller)
    for deal_id, (_key, bound_at) in _bindings(home, seller).items():
        if now - bound_at > (DAY_S if deal_id in kept else BARE_BINDING_S) and not _handled(home, seller, deal_id):
            _forget(home, seller, deal_id)


def _live(home: Path, seller: str, now: float) -> dict[str, tuple[str, float]]:
    """The bindings that stand at ``now``: :func:`_bindings` less the bare ones :func:`_prune_bare_bindings` would drop first. Every
    count below is taken over these, so the read (:func:`allowance`) and the decision (:func:`_caps`, which prunes first) agree."""
    kept = _negotiating(home, seller)
    return {d: (k, t) for d, (k, t) in _bindings(home, seller).items()
            if now - t <= (DAY_S if d in kept else BARE_BINDING_S) or _handled(home, seller, d)}


def _counted(live: dict[str, tuple[str, float]], caller: str, now: float) -> list[float]:
    """When each deal this key started in the last :data:`DAY_S` was bound, oldest first: what the per-key limit counts."""
    return sorted(t for k, t in live.values() if k == caller and now - t < DAY_S)


def _new_deal_refusal(home: Path, seller: str, caller: str, now: float) -> str | None:
    """The sentence this seller refuses a NEW deal from ``caller`` with at ``now``, or None when it would take one. Reads only: :func:`_caps`
    decides a new deal by it, and :func:`allowance` reports it before the buyer asks the person anything."""
    live = _starts(home, seller, _live(home, seller, now))
    # scenario B signs in a later round, so the book's limit is taken at the ask: every negotiation still standing counts, signed
    # or not, and none can be signed that was not counted here
    if (len(live) if cast.SCENARIO == "b" else sum(1 for d in live if _handled(home, seller, d))) >= MAX_GUEST_DEALS:
        return LIMIT_LINE.format(n=MAX_GUEST_DEALS)
    if len(_counted(live, caller, now)) >= MAX_DEALS_PER_KEY_DAY:  # live: already one per deal
        return KEY_LINE.format(n=MAX_DEALS_PER_KEY_DAY)
    return None


def _caps(home: Path, seller: str, kind: str, deal_id: str, caller: str, now: float | None = None) -> None:
    """What one guest key may do to the shared book: start at most :data:`MAX_DEALS_PER_KEY_DAY` deals a day; and the book takes
    :data:`MAX_GUEST_DEALS` guest deals in all (a deal counts once its offer is in: a bare binding does not). The files a key can store
    need no cap of their own: each belongs to one of these deals (or a bare binding, dropped after :data:`BARE_BINDING_S`), and a deal
    holds at most one file of each kind a buyer hands a seller, each replaced whole (#678)."""
    now = time.time() if now is None else now
    _prune_bare_bindings(home, seller, now)
    live = _live(home, seller, now)
    if kind in ("from", "offer", "ask") and not _handled(home, seller, deal_id):
        if deal_id not in live:  # a new deal: every limit of a new one (a retry of a deal already bound is not a new deal)
            if (refusal := _new_deal_refusal(home, seller, caller, now)):
                raise Refused(refusal)
        # the book's limit is enforced again where a deal becomes accepted, not only where it is bound: two bindings made at 99 deals
        # must not both go on to be accepted. A deal already accepted goes on to its end.
        elif sum(1 for d in _starts(home, seller, live) if _handled(home, seller, d)) >= MAX_GUEST_DEALS:
            raise Refused(LIMIT_LINE.format(n=MAX_GUEST_DEALS))


def allowance(home: Path, seller: str, caller: str, now: float) -> dict:
    """The key's allowance of new deals, read with no effect on any deal (DESIGN.md 3d): ``remaining`` of ``limit`` deals in
    ``window_s``; ``oldest_leaves_at``, when the oldest counted deal leaves the window (unix seconds, None with none counted); and
    ``refusal``, the sentence a new deal from this key would be refused with now (None when the seller would take one)."""
    counted = _counted(_starts(home, seller, _live(home, seller, now)), caller, now)
    return {"limit": MAX_DEALS_PER_KEY_DAY, "window_s": DAY_S, "remaining": max(0, MAX_DEALS_PER_KEY_DAY - len(counted)),
            "oldest_leaves_at": counted[0] + DAY_S if counted else None, "refusal": _new_deal_refusal(home, seller, caller, now)}


class HostedEndpoint(SellerEndpoint):
    def __init__(self, provider: bk.BookProvider, seller: str, base_get: Callable[[str], bytes | None],
                 key_limiter: limits.RateLimiter | None = None, address: Callable[[], str] = lambda: "",
                 public_hosts: tuple[str, ...] = (), starts: limits.NewBooks | None = None):
        """``base_get(path)`` is the seller's public page from its base (ard.json, commitment); ``address()`` the client
        address of the request being served (the ASGI layer sets it)."""
        super().__init__(provider.root, seller, require_signature=True, origin_get=base_get, public_hosts=public_hosts,
                         **({"ucp": None} if cast.SCENARIO == "b" else {}))  # scenario B's hosted sellers serve no checkout
        self.provider, self.base_get = provider, base_get
        self.key_limiter = key_limiter or limits.RateLimiter(limits.KEY_PER_MIN)
        # a new deal costs the seller a binding and a round: a free key must not be a free deal, so starts are bounded per client
        # address and per seller (in memory, per instance: the bound on the book itself is the cap and the pruning above)
        self.starts = starts or limits.NewBooks(per_ip=DEAL_STARTS_PER_ADDRESS_DAY, per_seller=DEAL_STARTS_PER_SELLER_DAY)
        self.address = address

    def _inner(self, home: Path) -> SellerEndpoint:
        return SellerEndpoint(home, self.seller, require_signature=True, origin_get=self.base_get,
                              **({"ucp": None} if cast.SCENARIO == "b" else {}))

    def _run(self, caller: str | None, binding: bool, fn: Callable[[SellerEndpoint], str], card_now: bool = False,
             then: Callable[[Path], BaseException | None] | None = None, after_round: bool = False) -> str:
        caller = self._caller(caller)
        if not self.key_limiter.allow(caller):
            raise Refused(BUSY)
        try:
            hint = (lambda agent: setattr(agent, "card_now", True)) if card_now else None
            return self.provider.serve(caller, binding, lambda home: fn(self._inner(home)), self.address(), on_agent=hint, after_round=card_now or after_round,
                                       then=then)
        except bk.Busy as exc:
            raise Refused(str(exc) if str(exc) != "busy" else BUSY) from None
        except state.TooLarge:
            raise Refused("This demo seller has reached its size limit. A new demo seller, with a new key and fresh records, "
                          "replaces it; try again once it is listed.") from None
        except bk.Unavailable:
            raise  # an error answer, not a refusal: the buyer retries it, and nothing was acknowledged

    def put(self, deal_id, kind, content, caller=None):
        if kind in ("from", "offer") and cast.SCENARIO == "b":  # scenario B sells only by negotiation, under its sealed terms file
            raise Refused("This seller takes an ask for its offer, not an offer of yours.")
        if kind == "cardrequest":  # no round here takes it and no new-deal limit counts it: ask at /evidence/request
            raise Refused("This demo seller does not take a card request here.")
        if kind in ("claim", "return") or (kind == "dispute" and not adj.public_url()):  # the guest run ends at the deal
            raise Refused(HOSTED_NO_AFTER_DEAL if cast.SCENARIO == "b" else screens_HOSTED_NO_DISPUTE)
        binding = kind in ("from", "offer", "ask")

        def work(inner: SellerEndpoint) -> str:
            _prune_bare_bindings(inner.home, self.seller, time.time())  # first: a binding that expired is no binding
            bound = (inner.home / "stage" / "wire" / self.seller / f"{deal_id}.key.bound").is_file()
            if kind == "offer" and not bound:
                # a deal is begun by its ``from`` (the buyer sends it first); an offer with none (it was dropped after 15 minutes without
                # one, or never sent) would be bound with no buyer name and could not be answered: the buyer starts the deal again
                raise Refused(RESTARTED)
            if kind == "ask":
                _ask_again(inner.home, self.seller, deal_id, content)
            if kind == "dispute" and not adj.marked_key(inner.home / self.seller / "handled" / f"{deal_id}.disputable"):
                raise Refused(screens_HOSTED_NO_DISPUTE)  # its agreement names no adjudicator this seller can reach
            new = kind in ("from", "ask") and not bound
            _caps(inner.home, self.seller, kind, deal_id, self._caller(caller))
            if new and not self.starts.allow(self.address()):
                raise Refused("This demo seller is starting too many deals from this address today; try again later.")
            return inner.put(deal_id, kind, content, caller)
        def rejected(home: Path) -> BaseException | None:
            # the round that ran with this request took the file or refused it for good (flow.SellerAgent marks a file it cannot read
            # "rejected"): say so now, in plain words, instead of letting the buyer wait for an answer that will never come
            mark = home / self.seller / "handled" / f"{deal_id}.{kind}"
            if kind in ("paid", "agree", "statement") and mark.is_file() and mark.read_text() == "rejected":
                return Refused(REJECTED_LEG.format(kind={"paid": "payment", "agree": "agreement", "statement": "statement"}[kind],
                                                   money=NO_MONEY if kind == "paid" else ""))
            return None
        try:
            return self._run(caller, binding, work, then=rejected)
        except bk.NoBook:
            raise Refused(RESTARTED) from None

    def files(self, buyer, caller=None):
        try:
            return self._run(caller, False, lambda inner: inner.files(buyer, caller))
        except bk.NoBook:
            return json.dumps([])

    def get(self, deal_id, kind, buyer, caller=None):
        try:
            return self._run(caller, False, lambda inner: inner.get(deal_id, kind, buyer, caller))
        except bk.NoBook:
            raise Refused("no such file") from None

    def allowance(self, caller=None):
        """The signing key's allowance of new deals (:func:`allowance`), asked by the buyer before it asks the person to pay. The work
        reads only (DESIGN.md 3d); a key with no book of its own has started no deal here."""
        key = self._caller(caller)
        try:
            # read after the round this request runs: the round may take a pending offer, and the answer must count it
            return self._run(caller, False, lambda inner: json.dumps(allowance(inner.home, self.seller, key, time.time())), after_round=True)
        except bk.NoBook:
            return json.dumps(allowance(self.provider.root / "base", self.seller, key, time.time()))

    def withdraw(self, deal_id, caller=None):
        def work(inner: SellerEndpoint) -> str:
            # a deal that is not this key's is "unknown", and nothing is written for it: a withdrawal leaves a lock file and a marker
            # that no quota counts, so an unbound id must not reach it (and the answer must not tell another key's deal from none)
            bound = _bindings(inner.home, self.seller).get(deal_id)
            if bound is None or bound[0] != self._caller(caller):
                return "unknown"
            return inner.withdraw(deal_id, caller)
        try:
            return self._run(caller, False, work)
        except bk.NoBook:
            return "unknown"

    def ard(self, path, caller=None):
        """The public pages come from the base; the History card from the caller's own book when it has one (so a guest's
        card counts their deals), else from the base."""
        caller = self._caller(caller)
        m = CARD.fullmatch(path) if isinstance(path, str) else None
        if m is None or m.group(1) != self.seller:
            return super().ard(path, caller)
        try:
            return self._run(caller, False, lambda inner: _card(inner.home, self.seller), card_now=True)
        except bk.NoBook:
            return _card(self.provider.root / "base", self.seller)


def _card(home: Path, seller: str) -> str:
    f = home / "stage" / "cards" / f"{seller}.json"
    if not f.is_file():
        raise Refused("no such page")
    return f.read_text()
