# SPDX-License-Identifier: Apache-2.0
"""The deal flow both front ends run (the script, ``demo.py run``, and the Goose windows, ``desktop_server.py``): a
seller's agent, which answers on its own, and the buyer's and the adjudicator's steps, which a person drives.

Every party is its own capsulectl-deal profile (:mod:`party`); they meet through the stage (:mod:`stage`): each
seller's commitment and its shared History card under ``<home>/stage``, and the files the parties hand each other
(:mod:`wire`). A dispute goes to the adjudicator the agreement names, a capsulectl-deal profile (:mod:`adjudicator`). Nothing here seals a deal
record or computes a row's status: each step is a capsulectl verb, and what the screen says is read back from it."""
from __future__ import annotations

import base64
import contextlib
import json
import os
import re
import threading
import time
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable

import adjudicator as adj
import ard
import link
import party as pt
import screens
import wire
from cast import BUYER, FULL_SHIP, HELD_FROM, SCENARIO, SELLERS, SHIPS_B_PRODUCT, catalog_b, label

_paths_setup = pt._paths  # party already put the Goose reference on the path
import commitment as cm  # noqa: E402
import goose_node as gn  # noqa: E402

#: The compiled admission pack every demo seller decides under (#947).
SELLER_PACK = pt._paths.ROOT / "packs" / "ard-demo-seller" / "compiled" / "pack-definition.json"

#: Node-book record types of the demo (its own names; capsulectl refuses a library name).
JOINED = gn.JOINED
CASE = "ard_case"            # a party's dispute went to the adjudicator
RULING_ENTERED = "ard_ruling_entered"
#: How a seller's log says a ruling was entered, followed by the deal's first 8 characters.
RULING_ENTERED_LINE = "the adjudicator's ruling on deal"
RULING_STAMPED = "ard_ruling_stamped"  # the ruling's witnessed time, once a later file carried its receipt
BOOK_SENT = "ard_book_sent"
PROOF_SENT = "ard_proof_witnessed"  # the stamp proof of the book sent, with the witness's receipt, went to the adjudicator
DELIVERED_SEEN = "ard_delivery_seen"
#: How long a party waits for the other side's next file before it gives up on that step.
WAIT_S = 180


def stage_dir(home: Path) -> Path:
    return Path(home).expanduser() / "stage"


def now_iso() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


# -- the card ---------------------------------------------------------------------------------------

@dataclass
class CardRead:
    """A shared History card bundle as a buyer read it: the card, its anchor, who signed it and what was verified."""
    card: dict
    anchor: str
    anchor_time: str
    signer: str
    verdict: str
    witness_status: str
    file: Path
    as_of: dict = field(default_factory=dict)  #: the bundle's as_of, read with the card
    witnessed_at: int | None = None  #: the witness's own time on the card's anchor receipt (unix seconds); None unchecked


def read_card(bundle: Path) -> tuple[dict, dict, str]:
    """The card, its ``as_of`` and the signing key of a ``standard-history card`` bundle (the card is the disclosed
    ``agent_input`` of the bundle's one record)."""
    doc = json.loads(Path(bundle).read_text())
    rec = doc["records"][0]
    card = doc["disclosures"][rec["capsule_id"]]["agent_input"]
    return card, doc["extensions"]["x-standard-history/v0"]["as_of"], rec["key_id"]


#: One call of a hosted seller to the adjudicator: well inside a request's deadline (hosted/books.py REQUEST_S).
ADJUDICATOR_CALL_S = 10
#: How long an on-demand publish waits for the witness to take its stamp, so the card carries its receipt (#350).
CARD_STAMP_WAIT_S = 12
#: How long after its last deal step (or its start) a seller's agent keeps cutting the cadence's routine checkpoints
#: (evidencebook-skills#453). A window left open stamped Action State's witness about once a minute per seller for as
#: long as it ran (2,596 stamps in 22 h from one stack left running). Past this with nothing new, the loop still
#: publishes the card as of its newest checkpoint; a deal step it takes later starts the routine ticks again, so that
#: deal reaches the card, and an on-demand publish stamps as before. After such an idle stretch the witness learns when
#: a deal step happened (the restart) and roughly when the last one did (the stop, less this bound): acceptable for the
#: demo, and the same idle-backoff trade-off evidencebook#1085 holds open for capsulectl's own cadence, which this leaves
#: unchanged (Sherlock2 on #459).
ROUTINE_TICKS_S = 2 * 3600


def stamped(bundle: Path) -> bool:
    """Whether a card bundle carries its witness's receipt for its anchor (evidencebook#957)."""
    return pt.CARD_ANCHOR_WITNESS in json.loads(Path(bundle).read_text()).get("extensions", {})


def same_counts(a: dict, b: dict) -> bool:
    """Whether two cards count the same: everything but the ``anchor`` each checkpoint changes."""
    return {k: v for k, v in a.items() if k != "anchor"} == {k: v for k, v in b.items() if k != "anchor"}


def publish_card(home: Path, p: pt.Party, keep_stamped: bool = False) -> Path:
    """Write the party's shared card (as of its newest checkpoint) where buyers fetch it. With ``keep_stamped``, a card
    whose newest checkpoint the witness has not taken yet does not replace a published one that carries its receipt and
    counts the same (#350): the witness takes checkpoints as it answers, and the next round publishes it once it has. A
    card whose counts changed (a deal, a dispute, a ruling) is published at once, with or without its receipt."""
    src = p.card_bundle(shared=True)
    dest = stage_dir(home) / "cards" / f"{p.name}.json"
    if keep_stamped and pt.witnessed() and dest.is_file() and stamped(dest) and not stamped(src) \
            and same_counts(read_card(dest)[0], read_card(src)[0]):
        return dest
    wire.write_atomic(dest, src.read_bytes())
    return dest


def fetch_card(home: Path, reader: pt.Party, seller: str, key_id: str,
               remote: Callable[[], bytes] | None = None) -> CardRead:
    """Fetch a seller's shared card from the stage (or, for a hosted seller, with ``remote``: its endpoint's answer) and verify
    it with ``capsulectl verify --bundle``: VALID, signed by the key the seller's commitment names, a ``standard_history/6`` card."""
    local = Path(reader.tmp(f"{seller}-card.json"))
    if remote is not None:
        try:
            local.write_bytes(remote())
        except Exception as exc:  # noqa: BLE001 -- an endpoint that is down or refuses is a seller with no card to read
            raise pt.Refused(f"{label(seller)}'s History card could not be read from its endpoint ({exc.__class__.__name__})") from exc
    else:
        src = stage_dir(home) / "cards" / f"{seller}.json"
        if not src.is_file():
            raise pt.Refused(f"{label(seller)} has published no History card: its agent is not running")
        local.write_bytes(src.read_bytes())
    out = reader.verify(local, report_on_fail=True)
    stamp = pt.anchor_witness(out)
    if out.get("verdict") != "VALID":  # before the card is read: a failed card may not carry one
        if stamp == "fail":  # a receipt that does not check makes the verdict INVALID (evidencebook#957)
            raise pt.Refused(f"{label(seller)}'s card does not verify: {pt.STAMP_FAILED}")
        raise pt.Refused(pt.not_verified(f"{label(seller)}'s card", out.get("verdict")))
    card, as_of, signer = read_card(local)
    if signer != key_id:
        raise pt.Refused(f"{label(seller)}'s card is not signed by the key its commitment names")
    if card.get("derivation") != pt.CARD_DERIVATION:
        raise pt.Refused(f"{label(seller)}'s card is not the kind of History card this buyer reads")
    times = [r["registration_time"] for r in (out.get("reader_witnesses") or {}).get("receipts", ())
             if r.get("status") == "pass" and r.get("registration_time") is not None]
    return CardRead(card, as_of["anchor"], as_of["anchor_time"], signer, out["verdict"], stamp, local, as_of,
                    min(times) if stamp == "pass" and times else None)


#: The wire kinds of the request before buying: hers to the seller, and its reply.
CARD_REQUEST, CARD_ANSWER = "cardrequest", "cardanswer"
#: How far ahead of the seller's clock a request's ask time may be, and how long after it a request still waits for a
#: stamp: past either it is dropped, so a file on the wire is never read every round for good.
CARD_ASK_SKEW_S, CARD_REQUEST_TTL_S = 60, 600
#: How long she waits for a seller's card stamped after she asked: a card's time is kept to the minute and the seller
#: stamps on the schedule, so a seller that answers on time can take two stamp intervals (actionstate#2036).
CARD_WAIT_S = 150
#: The evidence-request version her request is written in and the seller's check reads: the one the built
#: capsulectl-deal's `node request` reads.
CARD_PROFILE = "evidence-interop/0"
#: The buyer's own book of evidence requests (``deal node request``): what she asked, and each answer or refusal.
ASK_BOOK = "maya/asks"


def _utc(at: datetime) -> str:
    return at.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def card_request(asked_at: datetime) -> dict:
    """The request for a History card stamped after she asked to buy (actionstate#2036, Sherlock's ruling of
    2026-12-25): the card she already reads, with ``asked_at`` as the freshness floor. A card's stamp time is kept to
    the minute, so only a stamp of a later minute meets it."""
    return {"profile": CARD_PROFILE, "derivation": pt.CARD_DERIVATION, "subject": {"full_history": None},
            "coverage": {"min_freshness": _utc(asked_at)}, "nonce": os.urandom(16).hex()}


def fetch_fresh_card(home: Path, maya: pt.Party, seller: str, key_id: str, deal_id: str, asked_at: datetime,
                     say: Callable[[str], None], wait_s: float = CARD_WAIT_S) -> None:
    """Ask the seller for a card stamped after ``asked_at`` and wait for it. Returns once the seller's published card
    carries a witness time after that; :class:`party.Refused` says why nothing was bought (no answer in time, a refusal,
    a reply that does not verify, or a time-stamp that is older or cannot be checked)."""
    request, record_id = ask_for_card(maya, seller, asked_at)
    link.send_json(home, maya.name, seller, deal_id, CARD_REQUEST,
                   {"buyer": maya.name, "key_id": maya.key_id, "request": request.read_text()})
    say(f"Waiting for {label(seller)}'s next scheduled time-stamp, up to {round(wait_s / 60, 1):g} minutes.")
    try:
        reply = link.wait(home, maya.name, seller, deal_id, CARD_ANSWER, wait_s)
    except (wire.Refused, pt.Refused) as exc:
        raise pt.Refused(f"{label(seller)} did not answer your request for a History card, so nothing was bought.") from exc
    card_answer(maya, seller, record_id, reply, key_id)
    # the witness's time, never one the seller states: unchecked counts as not after she asked
    stamped_at = fetch_card(home, maya, seller, key_id).witnessed_at
    if stamped_at is None or stamped_at <= int(asked_at.timestamp()):
        raise pt.Refused(f"No time-stamp on {label(seller)}'s History card could be checked as after you asked to buy, "
                         "so nothing was bought.")


def read_card_request(sent: str) -> dict:
    """The request a buyer handed the seller, only when it is exactly the one :func:`card_request` asks, in the
    canonical bytes ``deal node request`` writes. ``deal respond`` answers other requests too (a deal's records, the
    adjudicator's copy) and this wire kind asks for none of them, so anything else is a ValueError."""
    try:
        doc = json.loads(sent)
    except RecursionError:
        raise ValueError("not a History card request") from None
    if not (isinstance(doc, dict) and set(doc) == {"profile", "derivation", "subject", "coverage", "nonce"}
            and doc["profile"] == CARD_PROFILE and doc["derivation"] == pt.CARD_DERIVATION
            and doc["subject"] == {"full_history": None} and set(doc["coverage"]) == {"min_freshness"}
            and json.dumps(doc, sort_keys=True, separators=(",", ":")) == sent):
        raise ValueError("not a History card request")
    asked, nonce = doc["coverage"]["min_freshness"], doc["nonce"]
    try:
        written = _utc(datetime.fromisoformat(asked))
    except OverflowError:  # a time whose UTC form is past the calendar
        written = None
    if written != asked or not (isinstance(nonce, str) and re.fullmatch("[0-9a-f]{32}", nonce)):
        raise ValueError("not a History card request")
    return doc


def card_ready(bundle: Path, request: dict) -> bool:
    """Whether the seller's published card already meets the request's floor: until it does, ``deal respond`` would
    refuse (``coverage_unsatisfiable``) and record that, so the seller answers only once its scheduled stamp is there."""
    floor = datetime.fromisoformat(request["coverage"]["min_freshness"])
    # strictly later: the floor is cut to the second and the card's time to the minute, so an equal pair may be a
    # stamp taken just before she asked
    return datetime.fromisoformat(read_card(bundle)[1]["anchor_time"]) > floor


def ask_for_card(maya: pt.Party, seller: str, asked_at: datetime) -> tuple[Path, str]:
    """Record her request in her own book; the bytes to send the seller, and the request's record id."""
    source = Path(maya.tmp(f"{seller}-card-request.json"))
    source.write_text(json.dumps(card_request(asked_at)))
    out = Path(maya.tmp(f"{seller}-card-request.bin"))
    got = maya.run("node", "request", "--book", ASK_BOOK, "--request", str(source), "--responder", seller,
                   "--output", str(out))
    return out, got["record_id"]


def card_answer(maya: pt.Party, seller: str, record_id: str, reply: Path, key_id: str) -> dict:
    """The card in the seller's reply, once capsulectl verified the reply and its anchor under ``key_id`` (the key the
    seller's commitment names). A refusal, or a reply that does not verify, stops the purchase with its reason."""
    # a file from the wire can be replaced at any time: what is verified and what is read are one private copy
    reply_copy = Path(maya.tmp(f"{seller}-card-reply.json"))
    reply_copy.write_bytes(Path(reply).read_bytes())
    reply = reply_copy
    try:
        got = maya.run("node", "request", "--book", ASK_BOOK, "--response", str(reply), "--for", record_id,
                       "--responder-key", key_id, "--responder-checkpoint-key", key_id)
    except pt.Refused as exc:
        raise pt.Refused(f"{label(seller)}'s answer does not verify, so nothing was bought: {exc}") from exc
    if got.get("outcome") != "artifact":
        raise pt.Refused(f"{label(seller)} refused to send a History card ({got.get('reason') or got.get('outcome')}), "
                         "so nothing was bought.")
    artifact = json.loads(Path(reply).read_text())["artifact"]
    return json.loads(base64.urlsafe_b64decode(artifact + "=" * (-len(artifact) % 4)))


def decided(card: dict) -> dict:
    """The received disputes as the pack reads them (profile §3.3): open, all, and those decided with how many were
    decided against the holder (``for + against + split + no_finding``)."""
    r = card.get("disputes", {}).get("received", {})
    o = r.get("by_outcome", {})
    return {"open": o.get("open", 0), "of": r.get("of", 0),
            "decided": {"against": o.get("against", 0),
                        "of": sum(o.get(k, 0) for k in ("for", "against", "split", "no_finding"))}}


def seller_settings(name: str) -> cm.Settings:
    """How ``name``'s commitment is made from its own file: what a fresh one and a republished hosted one both sign."""
    d = SELLERS[name]["discloses"]
    return cm.Settings(endpoint="ard:stage", subjects=tuple(d["subjects"]), derivations=tuple(d["derivations"]),
                       human_gated=d["human_gated"], answers_within=d["answers_within"], policy=SELLERS[name]["policy"])


# -- the seller's agent --------------------------------------------------------------------------------

class SellerAgent:
    """A seller's agent: it advertises, publishes its card, and answers the buyer's deal files, a dispute and a ruling,
    on its own, with no person at the keyboard (its profile pins ``builtin:neutral`` materiality, so its delivery check
    does not pause). It keeps a log its own window shows (``ard_seller_activity``)."""

    def __init__(self, home: Path, name: str, start: bool = True, hosted: bool = False):
        self.home, self.name, self.label, self.hosted = Path(home).expanduser(), name, SELLERS[name]["label"], hosted
        self.party = pt.Party(self.home, name)
        if not self.party.exists:
            raise pt.Refused("no sample history yet: run `python demo.py seed` first")
        if not hosted and wire.transport() == "mcp":  # a dispute and its ruling travel by the adjudicator's endpoint
            from stage import adjudicator_url  # here: the stage imports this module
            link.use_adjudicator(self.home, name, adjudicator_url(), link.deal_key(self.party))
        elif hosted and adj.public_url():  # an adjudicator on another host, at the address this seller is told
            link.use_adjudicator(self.home, name, adj.public_url(), link.deal_key(self.party), call_s=ADJUDICATOR_CALL_S)
        self._lock = threading.Lock()
        # a hosted seller has no window to open again, so it keeps no lines
        self.activity = None if hosted else self.party.dir / ACTIVITY
        # every line this seller's windows showed before, as kept in its folder: a reopened window shows them all again
        # (#1194, #835: a second list that rebuilt some lines from other records dropped and misread them). Sherlock2 on
        # PR 1197: this meets #457 ("rebuilds from the book, not from memory", aimed at the agent's chat memory), since
        # the rulings are still read from the records each time, and the REOPENED mark and each line's own time keep an
        # old line from reading as the current state.
        self.log: list[str] = self.kept()
        if self.log:  # where this window's own lines start: its agent read the earlier times as wrong (#457's hand run)
            self.log.append(f"{_clock(time.time())}  {REOPENED}")  # about this window, so not kept
        self._stop = threading.Event()
        self.threads: list[threading.Thread] = []
        self.active = time.monotonic()
        self.b = self.negotiation()
        self.advertise()
        self.wait_sample_held()
        self.republish(now=True)
        if start:
            t = threading.Thread(target=self._loop, name=f"seller-{name}", daemon=True)
            t.start()
            self.threads.append(t)

    #: A hosted seller (hosted/server.py) ships in full: :meth:`delivery`.
    hosted = False
    #: Scenario B's negotiation (:class:`seller_b.SellerB`) for a seller with an offer-terms file, else None.
    b = None

    def negotiation(self):
        """Scenario B (``cast.SCENARIO``): this seller's negotiation from its owner's offer-terms file
        (``scenario_b/terms/<name>.md``), which answers asks and counters as one more step of the loop; None in scenario A,
        where a seller takes the buyer's offer at its listing (:meth:`_offers`)."""
        if SCENARIO != "b":
            return None
        import offer_terms as ot
        import seller_b as sb  # imports this module
        b = sb.SellerB(self.home, self.party, ot.load(sb.TERMS_DIR / f"{self.name}.md"),
                       adj.Adjudicator(self.home).named(), SELLERS[self.name]["terms_pack"])
        b.keeps_agreements = False  # the buyer's agreement is :meth:`_agreements`'s, which says the deal is agreed
        b.tell = self.event
        return b

    def item_of(self, deal_id: str) -> str:
        """What the deal is for: in scenario B the agreed offer's item (one seller lists several), else the listing's."""
        th = self.b.thread_of(deal_id) if self.b is not None else None
        return catalog_b()[self.name][th.product]["title"] if th is not None else SELLERS[self.name]["item"]
    #: Where :meth:`say` keeps its lines for the next window; None: they are not kept.
    activity: Path | None = None

    def delivery(self, deal_id: str = "") -> dict:
        """What this seller's delivery record says and states: the cast's story on the local run (Kestrel's short delivery and
        its dispute, RUNBOOK.md Run 6); in full, stating nothing of its own on the delivered row, for a hosted seller, whose
        guest cannot dispute (cast.FULL_SHIP). In scenario B, what the deal agreed to sell (cast.SHIPS_B_PRODUCT)."""
        if self.hosted and SCENARIO != "b" and not self.disputable(deal_id):  # scenario B ships what was agreed (#1820)
            return {"observed": FULL_SHIP[0], "shipped": FULL_SHIP[1], "states": {}}
        th = self.b.thread_of(deal_id) if deal_id and self.b is not None else None
        ships = SHIPS_B_PRODUCT.get((self.name, th.product)) if th is not None else None
        if ships is not None:
            return {"observed": ships[0], "shipped": ships[1], "states": {}}
        return {k: SELLERS[self.name][k] for k in ("observed", "shipped", "states")}

    def disputable(self, deal_id: str) -> str:
        """For a hosted seller, the adjudicator's key of a deal whose agreement names the adjudicator at this seller's
        configured address (:func:`adjudicator.agreed_here`), "" for every other deal: that one ships in full and takes no
        dispute."""
        return adj.marked_key(self.party.dir / "handled" / f"{deal_id}.disputable") if deal_id else ""

    def disputed(self, deal_id: str) -> str:
        """:meth:`disputable`, once this seller has kept the deal's dispute: only then do its books go to the adjudicator
        or a ruling on it enter them."""
        return self.disputable(deal_id) if self._done(deal_id, "dispute") else ""

    def _awaiting(self) -> bool:
        """Whether there is anything to ask the adjudicator: a hosted seller asks only while a dispute is open, so a slow or
        dead adjudicator never holds up its other deals."""
        return not self.hosted or adj.open_dispute(self.party.dir / "handled", time.time())

    def say(self, line: str, once: str = "") -> None:
        """One line of this seller's activity, kept in its folder for the next window (:meth:`kept`). A deal step says
        its line before it marks itself done, so a stop between the two never loses the line, and ``once`` names that
        step of that deal, so the step tried again does not say it twice (two deals can read the same line: a price and
        a count, no deal number). Keeping it is best effort: a line that cannot be written is logged and shown in this
        window only."""
        with self._lock:
            # the trying-again lines said since the last other line (set here, so an agent made without __init__ has it)
            if not screens.once_per_failure(self.__dict__.setdefault("_failing", set()), line):
                return
            said = self.__dict__.setdefault("_said", set())
            if once and once in said:
                return
            if once:
                said.add(once)
            shown = f"{_clock(time.time())}  {line}"
            self.log.append(shown)
            if not self.activity:
                return
            try:
                _append_line(self.activity, [shown, once])
            except OSError as exc:
                self.party.log(f"keeping an activity line: {exc!r}")

    def kept(self) -> list[str]:
        """The lines :meth:`say` kept, oldest first, noting which steps they were; a line cut short by a stop is left
        out."""
        try:
            text = self.activity.read_text(encoding="utf-8") if self.activity else ""
        except FileNotFoundError:
            return []
        out, said = [], self.__dict__.setdefault("_said", set())
        for row in text.split("\n"):  # a line cut short is not whole JSON; one that lacks only its newline is
            try:
                line, once = json.loads(row)
            except (ValueError, TypeError):
                continue
            if isinstance(line, str):
                out.append(line)
                if once:
                    said.add(once)
        return out

    def event(self, line: str, once: str = "") -> None:
        """One of the events a seller is told of (evidencebook-skills#336, Sherlock2): deal agreed, paid, dispute
        received, ruling. One line in its activity (a Goose window shows nothing until its agent is asked). A deal step:
        the routine ticks go on (:meth:`routine_ticks`)."""
        self.active = time.monotonic()
        self.say(line, once=once or line)  # most events name their deal, so the line itself names the step

    def _terms(self, deal_id: str) -> str:
        """What the deal is for and its price, from the buyer's offer this seller kept (in scenario B, the offer it
        agreed)."""
        th = self.b.thread_of(deal_id) if self.b is not None else None
        if th is not None and deal_id in th.offers:
            return f"{pt.money(th.offers[deal_id]['terms']['price_msat'])} for {self.item_of(deal_id)}"
        try:
            body = json.loads(wire.path(self.home, self.name, deal_id, "offer").read_text())["agent_input"]["body"]
            return f"{pt.money(body['terms_rows']['rows'][0]['owed']['amount_minor'])} for {body['terms']['item']}"
        except (OSError, ValueError, KeyError, IndexError, TypeError):
            return "the buyer's order"

    def failed(self, what: str, exc: BaseException) -> None:
        """One plain line for a step that failed this round (evidencebook-skills#327), said once while it keeps failing
        the same way (:meth:`say`); the error itself goes to the seller's own log every time."""
        self.party.log(f"{what}: {exc!r}")
        self.say(screens.trying_again(what, exc))

    def stop(self, take_rulings: bool = False) -> None:
        """Stop the agent's loop; with ``take_rulings``, then take any ruling file waiting for it (a ruling sent again
        with its stamp as a run closes), never at the same time as the loop; then close its profile."""
        self._stop.set()
        for t in self.threads:
            t.join(timeout=5)
        if take_rulings:
            try:
                self._rulings()
            except Exception as exc:  # shown in its log, as a failed loop step is
                self.failed("entering the adjudicator's ruling", exc)
        self.party.close()

    def advertise(self) -> dict:
        """The seller's signed ``evidence-commitment/1``, with the profile's ``history_card/2`` stapled (ops u539), on the
        terms its own file discloses (``sellers/<name>.yaml``). Its signed ``disclosure-policy/0`` goes where the
        commitment's ``lcap.policy_uri`` points, relative to the commitment's own URL, so the seller's origin serves it."""
        p = self.party
        if not p.notes(JOINED):
            p.note(JOINED, {"operator": p.profile, "key_id": p.key_id})
        doc, policy = cm.build(p.node, settings=seller_settings(self.name))
        out = stage_dir(self.home) / "commitments"
        wire.write_atomic(out / doc["lcap"]["policy_uri"], policy)  # first, so a served commitment's policy resolves
        wire.write_atomic(out / f"{self.name}.json", ard.commitment_octets(doc))
        # Sherlock2's words for a shop owner (evidencebook-skills#679 item 3): an offer, the shop's key, no key fingerprint
        self.say(f"your shop published its offer at {pt.money(SELLERS[self.name]['price_msat'])}, signed with your shop's key")
        return doc

    def wait_sample_held(self) -> None:
        """On a home seeded under a minute ago, wait for the minute from which a stamp counts the sample deals held
        (``seed.py``), so the card this agent publishes counts them. Says it only in the agent's log: a Goose window's server speaks MCP on
        stdout, and this runs behind the server (evidencebook-skills#469), where a printed line would corrupt it."""
        f = self.home / HELD_FROM
        left = int(f.read_text()) - time.time() if f.is_file() else 0
        if left > 0:
            self.say(f"waiting {left:.0f} s for the sample deals' contest windows to end, so the card counts them held")
            time.sleep(left + 0.5)

    def republish(self, now: bool = False) -> None:
        """Take a checkpoint (``now``: at once, waiting up to :data:`CARD_STAMP_WAIT_S` for the witness to take it;
        otherwise if one is due) and publish the card as of the newest one. A due checkpoint the witness has not taken
        yet leaves the published card in place until it has (:func:`publish_card`), so a buyer reads a card whose
        time-stamp she can check; an on-demand one is published either way, since it is asked for its new counts."""
        try:
            if now:
                try:
                    self.party.wait_checkpoint(CARD_STAMP_WAIT_S)
                except (pt.WitnessSlow, pt.WitnessWaiting):
                    pass  # published without its receipt; a later round publishes it once the witness takes it
            elif self.routine_ticks():
                self.party.tick()
            publish_card(self.home, self.party, keep_stamped=not now)
        except pt.Refused as exc:
            self.failed("publishing your History card", exc)

    def routine_ticks(self) -> bool:
        """Whether the loop still cuts the cadence's routine checkpoints (:data:`ROUTINE_TICKS_S` since the last deal
        step, :meth:`_mark`); says once when they stop, and once when a deal step starts them again."""
        if time.monotonic() - self.__dict__.setdefault("active", time.monotonic()) < ROUTINE_TICKS_S:
            if self.__dict__.pop("_ticks_ended", False):
                self.say(f"This deal step restarted your shop's regular time-stamps from {pt.WITNESS_NAME}.")
            return True
        if not self.__dict__.get("_ticks_ended"):
            self._ticks_ended = True
            self.say(f"Routine time-stamps stopped after {ROUTINE_TICKS_S // 3600} hours with no deal activity. The next "
                     "deal step starts them again.")
        return False

    def _loop(self) -> None:
        last_card = 0.0
        while not self._stop.is_set():
            for what, step in (("taking the buyer's offer", self._offers), ("keeping the buyer's agreement", self._agreements),
                               ("taking the payment and delivering", self._payments),
                               ("keeping the buyer's statement", self._statements), ("keeping the dispute", self._disputes),
                               ("answering the adjudicator's request for your books", self._requests),
                               ("answering a History card request", self._card_requests),
                               ("entering the adjudicator's ruling", self._rulings), ("keeping the buyer's copy of the ruling", self._named),
                               *((("answering the buyer's ask or counter", self.b.step),) if self.b is not None else ())):
                try:
                    step()
                except Exception as exc:  # one plain line in the seller's log, retried next round
                    self.failed(what, exc)
            if time.monotonic() - last_card > 20:
                try:
                    self.republish()
                except Exception as exc:  # never ends the seller's loop
                    self.failed("publishing your History card", exc)
                last_card = time.monotonic()
            self._stop.wait(0.5)

    def _card_requests(self) -> None:
        """Answer each buyer's request for a card stamped after they asked (actionstate#2036), once the published card
        is that new: the next scheduled stamp brings it, so none is cut on demand."""
        for deal_id, f in wire.pending(self.home, self.name, CARD_REQUEST):
            if self._done(deal_id, CARD_REQUEST):
                continue
            with self._guard("answering a History card request", deal_id, CARD_REQUEST):
                try:
                    doc = json.loads(f.read_text())
                except RecursionError:
                    raise ValueError("nested too deeply") from None
                buyer, key, sent = doc["buyer"], doc["key_id"], doc["request"]
                # the local wire checked nothing: a party name and a key, before this counts as a buyer waiting
                if not (isinstance(buyer, str) and isinstance(key, str) and re.fullmatch("[0-9a-f]{64}", key)):
                    raise ValueError("no buyer name or key")
                wire.check_names(deal_id, name=buyer)
                asked = read_card_request(sent)
                age = (datetime.now(timezone.utc) - datetime.fromisoformat(asked["coverage"]["min_freshness"])).total_seconds()
                if age < -CARD_ASK_SKEW_S:
                    raise ValueError("asked in the future")
                published = stage_dir(self.home) / "cards" / f"{self.name}.json"
                if not (published.is_file() and card_ready(published, asked) and (stamped(published) or not pt.witnessed())):
                    if age > CARD_REQUEST_TTL_S:
                        self._mark(deal_id, CARD_REQUEST, "expired")
                    else:  # a buyer waiting for a stamp is a deal step: routine stamps that had stopped start again
                        self.active = time.monotonic()
                    continue
                request, reply = Path(self.party.tmp("card-request.json")), Path(self.party.tmp("card-reply.json"))
                request.write_text(sent)
                got = self.party.run("respond", "--request", str(request), "--requester", key, "--output", str(reply))
                wire.hand_to_buyer(self.home, self.name, buyer, deal_id, CARD_ANSWER, reply)
                self._mark(deal_id, CARD_REQUEST)
                self.say("sent the buyer your History card, stamped after they asked" if got.get("outcome") == "artifact"
                         else "refused the buyer's request for your History card")

    def _agreed_line(self, deal_id: str) -> str:
        # said at the time the buyer's agreement arrived, as every line of this log is, while the card keeps the time the
        # shop signed: the line says which moment it is (Sherlock2 on #1898 F12, Buzz 3b39abbc)
        return (f"deal agreed: {self._terms(deal_id)}, now signed by both: the buyer's agreement has arrived "
                f"(deal {deal_id[5:13]})")

    def buyer_of(self, deal_id: str) -> str:
        """The buyer's folder on the wire for this deal, as its offer's sidecar names it."""
        th = self.b.thread_of(deal_id) if self.b is not None else None
        f = wire.path(self.home, self.name, deal_id, "from")
        buyer = th.buyer if th is not None else json.loads(f.read_text())["buyer"] if f.is_file() else BUYER
        wire.check_names(deal_id, name=buyer)  # an unsigned claim that becomes a folder name: only a party name passes
        return buyer

    @contextlib.contextmanager
    def _guard(self, what: str, deal_id: str, kind: str):
        """One incoming file's step, on its own: a file that is not what its kind is (not JSON, a member missing) is
        rejected once and never read again, and any other failure is said and retried next round; neither stops the
        files after it, so one bad file from the wire cannot hold up another deal's."""
        try:
            yield
        except (ValueError, KeyError, IndexError, TypeError, AttributeError) as exc:
            self.party.log(f"a {kind} for deal {deal_id} was not readable: {exc!r}")  # the detail, in the log only
            self.say(f"the buyer's {REJECTED_WORDS.get(kind, kind)} for deal {deal_id[5:13]} could not be read: not taken",
                     once=f"{deal_id}.{kind}.rejected")
            self._mark(deal_id, kind, "rejected")
            if kind == "offer":
                wire.release(self.home, self.name, deal_id)  # not taken: the buyer may still take it back
        except Exception as exc:  # noqa: BLE001
            self.failed(what, exc)

    def _done(self, deal_id: str, kind: str) -> bool:
        return (self.party.dir / "handled" / f"{deal_id}.{kind}").exists()

    def _mark(self, deal_id: str, kind: str, value: str = "") -> None:
        # whole or not at all: a reader never sees a "rejected" mark while it is still empty (Codex on PR 831)
        wire.write_atomic(self.party.dir / "handled" / f"{deal_id}.{kind}", value.encode())
        if kind != CARD_REQUEST:  # a deal step: the routine ticks go on (routine_ticks); a card request says so itself
            self.active = time.monotonic()

    def _step(self, deal_id: str, kind: str, make: Callable[[], str]) -> str:
        """One step of a deal, once: the file it wrote, made now or by an earlier round. A step is marked only after it
        succeeded, so a failure is retried next round, and a step that succeeded is never sealed twice."""
        f = self.party.dir / "handled" / f"{deal_id}.{kind}"
        if f.exists():
            return f.read_text()
        out = str(make())
        self._mark(deal_id, kind, out)
        return out

    def _offers(self) -> None:
        p, listed = self.party, SELLERS[self.name]["price_msat"]
        for deal_id, f in wire.pending(self.home, self.name, "offer"):
            if self._done(deal_id, "offer"):
                continue
            if not wire.claim(self.home, self.name, deal_id):  # the buyer took it back before this seller did
                continue
            with self._guard("taking the buyer's offer", deal_id, "offer"):
                self._take_offer(deal_id, f, p, listed)

    def _take_offer(self, deal_id: str, f: Path, p, listed: int) -> None:
        offer = json.loads(f.read_text())
        body = offer["agent_input"]["body"]
        price = body["terms_rows"]["rows"][0]["owed"]["amount_minor"]
        terms = SELLERS[self.name]["terms_pack"]
        refused = ""
        if price != listed:
            offered, stated = screens.amounts(price, listed)
            refused = f"an offer at {offered}, not the listed {stated}: not taken"
        elif next((r.get("owed") for r in body["terms_rows"]["rows"] if r.get("id") == pt.DELIVERED), None) != terms:
            refused = (f"an offer that does not cite your deal terms pack exactly ({terms['terms_pack_id']} "
                       f"{terms['terms_pack_version']}): not taken")
        # The terms are checked once, when the offer is accepted. "intent" is marked before the agreement is signed: past it
        # the offer was accepted and may be signed, so it is finished even if this seller's price or pack changed since
        if refused and not self._done(deal_id, "intent"):
            # released before it is marked: a stop between the two reads the offer again, never leaves it claimed
            wire.release(self.home, self.name, deal_id)  # not taken: the buyer may still take it back
            self.say(refused, once=f"{deal_id}.offer.refused")
            self._mark(deal_id, "offer")
            return
        p.receive(f)  # "already kept" on a retry
        if self.hosted and SCENARIO != "b" and (key := adj.agreed_here(body.get("adjudicator"))):
            self._mark(deal_id, "disputable", adj.mark_for(body["adjudicator"]))
        self._step(deal_id, "admit", lambda: p.admit(deal_id, seller_decision(price)))
        self._step(deal_id, "intent", lambda: p.intent(deal_id, f"sell {body['terms']['item']} at the listed price",
                                                       "service", ["commit"], None, "the buyer"))
        agreed = self._step(deal_id, "agreed", lambda: p.agree(digest_of(offer))["file"])
        wire.hand_to_buyer(self.home, self.name, self.buyer_of(deal_id), deal_id, "agree", agreed)
        self._mark(deal_id, "offer")
        # its own log only: the event a seller is told is the deal agreed by both (_agreements, #336)
        self.party.log(f"a buyer offered {pt.money(price)} for {body['terms']['item']} (deal {deal_id}): agreed at the "
                       "listed price, and your agreement sent to the buyer")

    def _agreements(self) -> None:
        for deal_id, f in wire.pending(self.home, self.name, "agree"):
            if self._done(deal_id, "agree"):
                continue
            with self._guard("keeping the buyer's agreement", deal_id, "agree"):
                self.party.receive(f)
                self.event(self._agreed_line(deal_id))
                self._mark(deal_id, "agree")

    def _payments(self) -> None:
        for deal_id, f in wire.pending(self.home, self.name, "paid"):
            if self._done(deal_id, "paid"):
                continue
            with self._guard("taking the payment and delivering", deal_id, "paid"):
                self._pay_one(deal_id, f)

    def _pay_one(self, deal_id: str, f: Path) -> None:
        p, info = self.party, self.delivery(deal_id)
        ref = json.loads(wire.path(self.home, self.name, deal_id, "ref").read_text())
        to = self.buyer_of(deal_id)
        if not self._done(deal_id, "paid-kept"):
            p.receive(f)
            # what this seller knows: the buyer's word; its own wallet is not read by this process (#337, Sherlock2:
            # "if the rail can't show that, it says the buyer says paid")
            self.event(paid_line(ref, deal_id), once=f"{deal_id}.paid-kept")
            self._mark(deal_id, "paid-kept")
        leg = self._step(deal_id, "received", lambda: p.received_leg(
            deal_id, ref["amount_msat"], ref["payment_ref"],
            # only what the buyer's reference says of the run's rail: a test payment is sealed as one, else nothing
            rail="simulated" if ref.get("simulated") else "", ref_type=pt.payment_ref_type(f)))
        wire.hand_to_buyer(self.home, self.name, to, deal_id, "received", leg)

        def deliver() -> str:
            th = self.b.thread_of(deal_id) if self.b is not None else None  # scenario B: as the deal was agreed
            check = p.check(deal_id, "commit", self.item_of(deal_id), ref["amount_msat"], "the buyer",
                            **({"refundable": True} if th and th.agreed_terms.get("return_days", 0) > 0 else {}))
            if not check.get("proceed"):
                raise pt.Refused(f"delivery held by your own check: {check.get('verdict')}")
            return p.perform(deal_id, check["check_id"], info["observed"], info["states"])
        if self._done(deal_id, "held"):
            self._held_statement(deal_id, to)  # a statement that failed to go out is retried; the delivery is not
            return  # this seller's own check held the delivery: it is not retried every round
        try:
            act = self._step(deal_id, "act", deliver)
        except pt.Refused as exc:
            if "held by your own check" not in str(exc):
                raise
            self.say(str(exc), once=f"{deal_id}.held")
            self._mark(deal_id, "held")
            self._held_statement(deal_id, to)
            return
        wire.hand_to_buyer(self.home, self.name, to, deal_id, "act", act)
        # The seller says the payment row met now that the payment's rail record is in its book (the received leg above,
        # evidencebook-skills#573, Sherlock2: "only when the rail record of that payment exists"); a seller whose delivery
        # record states its own row (Kestrel) says only the payment here, so the delivery row keeps the one statement.
        # The statement follows the delivery record as sealed, not this build's settings: a hosted seller restored from a book whose
        # record an earlier build sealed short (before #693) keeps saying what that record says.
        body = _record_body(Path(act))
        shipped, not_met = ((buyer_words(body["observed"]), _states_not_met(body)) if body.get("observed") else
                            (info["shipped"], info["states"].get(pt.DELIVERED) == "not_met"))
        rows = {pt.PAID: "met", **({} if not_met else {pt.DELIVERED: "met"})}
        st = self._step(deal_id, "statement-sent", lambda: p.statement(deal_id, rows))
        wire.hand_to_buyer(self.home, self.name, to, deal_id, "statement", st)
        self.say(f"I shipped {shipped} on deal {deal_id[5:13]}." if narrated() else delivered_line(shipped, not_met, deal_id),
                 once=f"{deal_id}.delivered")
        self._mark(deal_id, "paid")

    def _held_statement(self, deal_id: str, to: str) -> None:
        """The payment is in the seller's book whether or not it delivers: it says the payment row met all the same, once
        (marked only after the buyer's folder has it, so a failed hand-over is retried next round)."""
        if self._done(deal_id, "statement-handed"):
            return
        st = self._step(deal_id, "statement-sent", lambda: self.party.statement(deal_id, {pt.PAID: "met"}))
        wire.hand_to_buyer(self.home, self.name, to, deal_id, "statement", st)
        self._mark(deal_id, "statement-handed")

    def _statements(self) -> None:
        for deal_id, f in wire.pending(self.home, self.name, "statement"):
            if not self._done(deal_id, "statement"):
                with self._guard("keeping the buyer's statement", deal_id, "statement"):
                    self.party.receive(f)
                    self.say(f"the buyer's statement on deal {deal_id[5:13]} kept", once=f"{deal_id}.statement")
                    self._mark(deal_id, "statement")

    def _disputes(self) -> None:
        for deal_id, f in wire.pending(self.home, self.name, "dispute"):
            if not self._done(deal_id, "dispute"):
                if self.hosted and adj.record_of(f) != ("dispute", deal_id):
                    # the mark below is what lets the books go to the adjudicator: only this deal's dispute earns it
                    self.say("a file sent as a dispute is not this deal's dispute: not taken", once=f"{deal_id}.not-a-dispute")
                    continue
                with self._guard("keeping the dispute", deal_id, "dispute"):
                    # the time just before it is sealed into the book, so a card as of an earlier time cannot count it
                    # (desktop_server._disputes_after): this try's, unless the book says an earlier try already kept
                    # it, which may have been sealed then: the first try's time (evidencebook#1832)
                    first = self._step(deal_id, "dispute-sealing", lambda: repr(time.time()))
                    now = repr(time.time())
                    kept = self.party.receive(f)
                    sealing = first if (kept or {}).get("record") == "already kept" else now
                    self.event(dispute_line(deal_id, _dispute_row(f)))
                    self._mark(deal_id, "dispute", sealing)

    def _ruling_narrated(self, short: str) -> str:
        """Under ``ARD_NARRATE=1``, the ruling's first-person line, only for a ruling that rests on this seller's own
        signed statement that the warranty was not met (Sherlock2, Buzz 45cda9fa); ``""`` for any other."""
        if not narrated():
            return ""
        for deal_id, f in wire.pending(self.home, self.name, "basis"):
            if deal_id[5:13] != short:
                continue
            r = json.loads(f.read_text())
            if r.get("row") == "warranty_battery" and r.get("value") == "not_met" and r.get("decided_by"):
                return "The adjudicator ruled against me on my own signed statement that the warranty was not met."
        return ""

    def _requests(self) -> None:
        def say(line: str) -> None:  # the books going to the adjudicator is an event (#336)
            if line.startswith("the adjudicator asked for your books"):
                self.event(line)
            else:
                self.say(line, once=line if " deal " in line else "")
        if self._awaiting():
            adj.answer_requests(self.home, self.party, self.name, "seller", say, self.disputed if self.hosted else None)

    def _rulings(self) -> None:
        def say(line: str) -> None:  # the ruling entered is the event; its book and stamp lines are activity only
            if line.startswith(RULING_ENTERED_LINE):  # one entry per deal, whatever its stamp says then
                once = line.split(" entered", 1)[0]
                self.event(self._ruling_narrated(once.rsplit(" ", 1)[-1]) or line, once=once)
            else:
                self.say(line, once=line if " deal " in line else "")
        if self._awaiting():
            enter_rulings(self.home, self.party, "seller", self.buyer_of, say, self.disputed if self.hosted else None)

    def _named(self) -> None:
        for deal_id, f in wire.pending(self.home, self.name, "named"):
            if not self._done(deal_id, "named"):
                with self._guard("keeping the buyer's copy of the ruling", deal_id, "named"):
                    self.party.receive(f)
                    self._mark(deal_id, "named")


#: What an incoming file is called to the seller, for a line saying it was not taken.
REJECTED_WORDS = {"offer": "offer", "agree": "agreement", "paid": "payment", "statement": "statement",
                  "dispute": "dispute", "named": "copy of the ruling", "cardrequest": "request for your History card"}

#: Where a seller's folder keeps its activity lines, one ``[line, step]`` per line (:meth:`SellerAgent.say`). A display
#: log only: unsigned and editable, so nothing that counts, assesses, rules or builds a card may read it.
ACTIVITY = "activity.jsonl"

#: The line a reopened seller window adds after the lines it kept (:meth:`SellerAgent.kept`).
REOPENED = ("window opened again: the lines above are read from your own records, each at the time it was kept; "
            "the lines below are new")


def _append_line(f: Path, value) -> None:
    """Add ``value`` to a file of one JSON value per line. A line cut short by a stop is ended first, so it never runs
    into the new one."""
    with open(f, "a+b") as out:
        if out.seek(0, os.SEEK_END):
            out.seek(-1, os.SEEK_END)
            if out.read(1) != b"\n":
                out.write(b"\n")  # "a" mode: every write goes to the end
        out.write((json.dumps(value) + "\n").encode())


def _clock(at: float) -> str:
    """An activity line's time, as the seller's window shows it: the viewer's one time form (#1783)."""
    return screens.local_time(datetime.fromtimestamp(at, timezone.utc).isoformat())


def _record_body(f: Path) -> dict:
    """A sealed delivery record file's body: the object that holds its ``act`` and ``observed`` (the record travels
    whole, as :func:`buyer._observed` reads it), or {} when the file is gone or holds none."""
    try:
        doc = json.loads(f.read_text())
    except (OSError, ValueError):
        return {}
    todo = [doc]
    while todo:
        o = todo.pop()
        if isinstance(o, dict):
            if isinstance(o.get("observed"), str) and o.get("act"):
                return o
            todo.extend(o.values())
        elif isinstance(o, list):
            todo.extend(o)
    return {}


def deals_made(p: pt.Party) -> int:
    """How many deals this seller agreed with a buyer in this run, from its own records: the buyer's agreement it kept (a
    ``handled`` agree mark, as :meth:`SellerAgent.earlier` reads them), never the sample history ``demo.py seed`` made."""
    handled = p.dir / "handled"
    return len(list(handled.glob("*.agree"))) if handled.is_dir() else 0


def narrated() -> bool:
    """Scenario B's first-person seller lines (``ARD_NARRATE=1``, evidencebook#1818); scenario A never narrates."""
    return SCENARIO == "b" and os.environ.get("ARD_NARRATE") == "1"


def paid_line(ref: dict, deal_id: str) -> str:
    """The payment, in what this seller knows: the buyer's word; its own wallet is not read by this process (#337,
    Sherlock2: "if the rail can't show that, it says the buyer says paid"). It names its deal as the agreement line
    does, so two deals at one price read as two (evidencebook#1833)."""
    return (f"paid: the buyer says it paid {pt.money(ref['amount_msat'])}"
            + (" (simulated rail: no money moved)" if ref.get("simulated") else "; your own wallet is not checked here")
            + f" (deal {deal_id[5:13]})")


def delivered_line(shipped: str, not_met: bool, deal_id: str) -> str:
    states = ", and says the delivery was not met" if not_met else ""
    return f"shipped to the buyer: {shipped} (your delivery record says so{states}) (deal {deal_id[5:13]})"


def dispute_line(deal_id: str, row: str = pt.DELIVERED) -> str:
    """The seller's line for a dispute it received, naming the disputed row (scenario B's warranty row, #1818)."""
    what = screens.ROW_WORDS.get(row, screens.ROW_WORDS[pt.DELIVERED])
    return (f"dispute received: the buyer disputed the {what} of deal {deal_id[5:13]}; the adjudicator asks for your "
            "books, which your shop answers in full")


def _dispute_row(f: Path) -> str:
    """The row a dispute file disputes (its record's ``payload.body.row``); the delivery row when it does not say."""
    try:
        row = json.loads(f.read_text())["record"]["payload"]["body"]["row"]
    except (OSError, ValueError, KeyError, TypeError):
        return pt.DELIVERED
    return row if isinstance(row, str) else pt.DELIVERED


def digest_of(offer: dict) -> str:
    return gn.Node._digest(offer)


def seller_decision(price_msat: int) -> dict:
    """The seller's own admission decision on the buyer: capsule-engine on the demo sellers' admission pack
    (``packs/ard-demo-seller``, placeholder thresholds), read as committed. The inputs are the demo's own."""
    return _admission(SELLER_PACK, price_msat)


def sample_buyer_decision(price_msat: int) -> dict:
    """A sample or test buyer's admission decision, never the sellers' pack: the Goose reference's test pack. On the dollar run
    (#2027) that pack's USD tiers ask for evidence above $10, which a sample deal has none of, so the sample decision is the
    placeholder pack that admits on no card (``SELLER_PACK``); the Lightning run is as it was."""
    return _admission(gn.PACK if pt.CURRENCY == "BTC" else SELLER_PACK, price_msat)


def _admission(pack: Path, price_msat: int) -> dict:
    amount, currency = pt.engine_amount(price_msat)
    inputs = {"now": now_iso(), "amount": amount, "currency": currency, "platform": {"release_attestation": "valid"},
              "card": {}, "own": {"exchanges": 0, "settled": 0, "held_halves": 0, "conflicting": 0, "verdicts": []},
              "operator": {"deny_listed": False}, "vouches": [], "subject": "", "judged": {}, "asks": {}, "asks_made": 0}
    return pt.decide(pack, inputs, pt.empty_refs())


# -- a party and a ruling --------------------------------------------------------------------------------

def enter_rulings(home: Path, p: pt.Party, side: str, other: str | Callable[[str], str],
                  say: Callable[[str], None], allow: Callable[[str], str] | None = None) -> list[str]:
    """``allow``: a party with no window of its own (a hosted seller) enters a ruling only on a deal it says yes to, and
    nothing more is sent for a ruling that turns out to be on another deal than the file's name. For each ruling the adjudicator sent this party: enter it in the party's own book (``deal receive --out``), hand the
    naming statement to the other side, and send the adjudicator this party's book with the entry and its stamp proof,
    for its entry check. A ruling file that arrives again after the adjudicator's stamp reached the witness is taken again
    for its receipt. A book sent before the witness took its stamp has its proof sent again, with the witness's receipt,
    once the witness has taken it (evidencebook-skills#328), so the adjudicator sees the entry time-stamped. Returns the
    deals whose ruling was entered now."""
    entered = {n["statement"]["deal_id"]: n["statement"].get("stamped_at", "") for n in p.notes(RULING_ENTERED)}
    stamped = {n["statement"]["deal_id"] for n in p.notes(RULING_STAMPED)}
    sent = {n["statement"]["deal_id"]: n["statement"].get("copy", "") for n in p.notes(BOOK_SENT)}
    proved = {n["statement"]["deal_id"] for n in p.notes(PROOF_SENT)}
    done = []
    link.from_adjudicator(p.name)
    for deal_id, file in wire.pending(home, p.name, "ruling"):
        # before the book changes: a hosted party keeps only its own disputed deal's ruling
        if allow and not (allow(deal_id) and adj.record_of(file) == ("ruling", deal_id)):
            continue
        if deal_id not in entered:
            named = p.tmp("named.json")
            when = _stamped(p.receive(file, out=named))
            if side == "seller":  # to the buyer: through the seller's outbox on MCP
                wire.hand_to_buyer(home, p.name, other(deal_id) if callable(other) else other, deal_id, "named", named)
            else:  # to the seller: through its endpoint
                link.send(home, p.name, other(deal_id) if callable(other) else other, deal_id, "named", named)
            say(f"{RULING_ENTERED_LINE} {deal_id[5:13]} entered in your records"
                + (f" (time-stamped by {pt.WITNESS_NAME} at {screens.local_time(when, date=True)})" if when else ""))
            p.note(RULING_ENTERED, {"deal_id": deal_id, "stamped_at": when})
            entered[deal_id] = when
            done.append(deal_id)
        elif not entered[deal_id] and deal_id not in stamped and pt.witnessed():
            mark = p.dir / "handled" / f"{deal_id}.ruling-seen"
            arrived = file.stat().st_mtime
            if not mark.exists() or arrived > mark.stat().st_mtime:
                when = _stamped(p.receive(file))
                if when:
                    say(f"the ruling on deal {deal_id[5:13]} was time-stamped by {pt.WITNESS_NAME} at "
                        f"{screens.local_time(when, date=True)}")
                    p.note(RULING_STAMPED, {"deal_id": deal_id, "stamped_at": when})
                    stamped.add(deal_id)
                # marked only once taken and noted, at the version taken: a failure is tried again next round, and a
                # file that arrives again meanwhile is still newer than the mark
                mark.parent.mkdir(exist_ok=True)
                mark.touch()
                os.utime(mark, (arrived, arrived))
        if deal_id not in sent:
            what = "sending your book, with the ruling entered, to the adjudicator"
            try:
                copy = adj.send_book(home, p, deal_id, side, say)
                p.note(BOOK_SENT, {"deal_id": deal_id, "copy": str(copy)})
            except Exception as exc:  # the ruling stays entered; the book goes on a later round
                p.log(f"{what}: {exc!r}")
                say(screens.trying_again(what, exc))
                continue
            sent[deal_id] = str(copy)
        elif deal_id not in proved and pt.witnessed():
            what = "sending the adjudicator your book's time-stamp"
            # the copy sent; a note from before evidencebook-skills#328 names none: on the folder transport, the copy the
            # adjudicator holds; over MCP its folder is not read, so the proof is of a new copy
            held = (wire.path(home, adj.ADJUDICATOR, deal_id, f"book-{side}") if wire.transport() == "wire" else
                    p.dir / "handled" / f"{deal_id}.no-copy")
            copy = Path(sent[deal_id] or held)
            try:
                got = adj.send_proof_once_witnessed(home, p, deal_id, copy, side, say)
                if got and got != adj.GAVE_UP:
                    p.note(PROOF_SENT, {"deal_id": deal_id, "copy": str(got)})
                    proved.add(deal_id)
            except Exception as exc:  # tried again on a later round
                p.log(f"{what}: {exc!r}")
                say(screens.trying_again(what, exc))
                continue
    return done


def rulings_entered(p: pt.Party) -> dict[str, str]:
    """Each deal whose ruling this party entered, with the time Action State's witness stamped the ruling as this party
    noted it: at entry, or once the ruling came back with its stamp (:func:`enter_rulings`); "" while it has none."""
    out = {n["statement"]["deal_id"]: n["statement"].get("stamped_at", "") for n in p.notes(RULING_ENTERED)}
    for n in p.notes(RULING_STAMPED):
        out[n["statement"]["deal_id"]] = out.get(n["statement"]["deal_id"]) or n["statement"].get("stamped_at", "")
    return out


def await_ruling_stamps(p: pt.Party, stop: float, every: float = 2) -> dict:
    """The rulings this party entered with each one's stamp, once every stamp is in (the adjudicator sends the
    stamped ruling on its own, after the party's checkpoint): waited for until ``stop``, then as they are."""
    while True:
        entered = rulings_entered(p)
        if all(entered.values()) or not pt.witnessed() or time.monotonic() >= stop:  # with no witness no stamp comes
            return entered
        time.sleep(every)


def arrived_rulings(home: Path, p: pt.Party) -> set[str]:
    """The deals whose ruling file has reached this party, entered or not."""
    name = getattr(p, "name", "")  # a stand-in party with no name has received nothing
    return {deal_id for deal_id, _ in wire.pending(home, name, "ruling")} if name else set()


def await_entry(home: Path, p: pt.Party, stop: float, every: float = 2) -> None:
    """Until every ruling that has arrived is entered (the window's agent does that on its own), or ``stop``."""
    while (here := arrived_rulings(home, p)) and here - set(rulings_entered(p)) and time.monotonic() < stop:
        time.sleep(every)


def later(stamp: str, checkpoint: str) -> bool:
    """Whether a record time is after a checkpoint time (both ISO); "" or unreadable is not later."""
    try:
        return datetime.fromisoformat(stamp.replace("Z", "+00:00")) > datetime.fromisoformat(checkpoint.replace("Z", "+00:00"))
    except (ValueError, AttributeError, TypeError):  # TypeError: one time with a zone, one without
        return False


def card_lags(card: dict, rulings: int) -> bool:
    """Whether the card still counts a dispute open that a ruling entered has decided: it shows an open dispute about
    the holder and fewer decided ones than the rulings entered (each ruling is one received dispute; one whose report
    could not be read counts too, so it cannot hide another's lag)."""
    received = card.get("disputes", {}).get("received", {}).get("by_outcome", {})
    decided = sum(received.get(k, 0) for k in ("for", "against", "split", "no_finding"))
    return bool(rulings) and received.get("open", 0) > 0 and decided < rulings


def _stamped(received: dict) -> str:
    """The ruling's witnessed time as ``deal receive`` reports it, or "" while no receipt is held."""
    when = received.get("stamped_at", "")
    return "" if not when or when.startswith("unknown") else when


@dataclass
class Case:
    """A case as the adjudicator's window shows it."""
    deal_id: str
    row: str
    answered: dict[str, str] = field(default_factory=dict)  # side -> when its answer arrived
    deciding: list[str] = field(default_factory=list)       # lines read from the books
    asked_at: str = ""
    ruling: dict | None = None
    signed: set[str] = field(default_factory=set)            # sides with at least one of their records read
    observed: dict[str, str] = field(default_factory=dict)   # record id -> a delivery record's own words
    decision: dict | None = None                             # what deal ruling check said (adjudicator.decision)
    offered: set[str] = field(default_factory=set)           # sides that sent the deal's signed offer


def _records(book: dict) -> list[tuple[str, str, dict]]:
    """An answer's records with whose book each comes from: ``own`` (the answering side's) or ``held`` (its copy of the
    other side's)."""
    def each(records) -> list[tuple[str, dict]]:  # keyed by record id
        return list((records or {}).items())
    return [("own", i, r) for i, r in each(book.get("records"))] + \
        [("held", i, r) for i, r in each((book.get("received") or {}).get("records"))]


@dataclass(frozen=True)
class DeliveryRecord:
    """What the seller's own signed delivery record says: what it shipped ("150 of 200 badges") and whether it states
    the delivery not met in its own words (a statement on the delivered row in the same record)."""
    shipped: str
    states_not_met: bool


def delivery_record(p: pt.Party, deal_id: str) -> DeliveryRecord | None:
    """The seller's own signed delivery record of a deal, read from this party's own files: a seller's own sealed record
    (the file its ``handled`` act mark names), or the copy the buyer took (the record travels whole, on her wire); a
    buyer's kept note of what it shipped when neither file is there (it says nothing of a statement). None when it holds
    none: a ruling line then names no count and no ground (evidencebook-skills#457, Sherlock2: the ruling lines say who
    ruled, on what, and how many were delivered; "the line names what was signed, not our reading of it")."""
    act = p.dir / "handled" / f"{deal_id}.act"
    files = [Path(act.read_text())] if act.is_file() else []
    files.append(wire.path(p.dir.parent, p.dir.name, deal_id, "act"))  # a party folder is <home>/<name>
    for f in files:
        body = _record_body(f) if f.is_file() else {}
        if body.get("observed"):
            return DeliveryRecord(buyer_words(body["observed"]), _states_not_met(body))
    seen = [n["statement"]["observed"] for n in p.notes(DELIVERED_SEEN) if n["statement"].get("deal_id") == deal_id]
    return DeliveryRecord(buyer_words(seen[0]), False) if seen else None


def _states_not_met(body: dict) -> bool:
    return any(isinstance(st, dict) and st.get("row") == pt.DELIVERED and st.get("value") == "not_met"
               for st in body.get("statements") or [])


def case_view(case: dict, names: dict[str, str]) -> Case:
    """What the case's books show: which side answered and when, the seller's delivery record and each side's statement
    on the row, from each answer's own book and the copy it holds of the other side's. ``names`` maps a side to its
    name."""
    dispute = json.loads(Path(case["dispute"]).read_text())
    row = dispute.get("record", {}).get("payload", {}).get("body", {}).get("row")
    if not row:  # a dispute file of another shape: never show or rule on a guessed row
        raise ValueError(f"the dispute for {case['deal_id']} names no row")
    c = Case(case["deal_id"], row, asked_at=case.get("asked_at", ""), ruling=case.get("ruling"),
             decision=case.get("decision"))
    seen: set[str] = set()
    for side, a in case["answers"].items():
        c.answered[side] = a["at"]
        if a.get("offer"):
            c.offered.add(side)
        book = json.loads(Path(a["file"]).read_text())["bundle"].get("extensions", {}).get("x-deal-v1", {}).get("book", {})
        other = "seller" if side == "buyer" else "buyer"
        for whose, rid, rec in _records(book):
            signer = side if whose == "own" else other
            c.signed.add(signer)
            b = (rec.get("payload") or {}).get("body", {})
            lines = []
            if "observed" in b and b.get("act"):
                c.observed[rid] = buyer_words(b["observed"])
                lines.append(f"{names.get(signer, signer)}'s own signed delivery record: {c.observed[rid]}")
            for st in b.get("statements", []) if isinstance(b.get("statements"), list) else []:
                if st.get("row") == row:  # beside the delivery record's words when the same record states the row
                    held = "" if signer in case["answers"] else f" (signed, from {names.get(side, side)}'s copy)"
                    lines.append(f"{names.get(signer, signer)}'s statement on {_row_words(row)}{held}: "
                                 f"{st.get('value', '').replace('_', ' ')}")
            for line in lines:
                if line not in seen:
                    seen.add(line)
                    c.deciding.append(line)
    return c


def buyer_words(observed: str) -> str:
    """A delivery record's token in words. Scenario B's tokens carry more than a count (Sparrow's battery), so each is
    read as its cast says it (cast.SHIPS_B); every other one as buyer.shipped reads it."""
    import buyer
    if SCENARIO == "b":
        for s in SELLERS.values():
            if s.get("observed") == observed:
                return s["shipped"]
    return buyer.shipped(observed)


def case_names(case: dict) -> dict[str, str]:
    """Each side's name in a case, from the stage folders its dispute named."""
    return {side: label(case["parties"][side]) for side in ("buyer", "seller")}


def case_lines(c: Case, names: dict[str, str]) -> list[str]:
    """What the adjudicator's screen says about a case: who was asked and who answered, what their books show, and the
    ruling once recorded. It decides nothing."""
    # The ruling right under the deal's line, before the books: a long answer never pushes it out of the part of the
    # tool's output Goose shows (goose CLI 1.59.2 shows 20 lines of a tool's output, its first and last 10; #446).
    out = [case_header(c, names)] + [f"  {line}" for line in ruling_lines(c, names)]
    if c.asked_at:
        out.append(f"  asked both sides for their records of this deal at {screens.local_time(c.asked_at)}")
    for side in ("buyer", "seller"):
        other = names["seller" if side == "buyer" else "buyer"]
        if side in c.answered:
            sent = (f"own records, a copy of {other}'s records, and the deal's signed offer" if side in c.offered else
                    f"own records and a copy of {other}'s records")
            out.append(f"  {names[side]} answered at {screens.local_time(c.answered[side])} with: {sent}")
        elif side in c.signed:  # read from the copy the other side holds (u211 item 2)
            out.append(f"  {names[side]}: no answer yet (the records shown here come from {other}'s copy)")
        else:
            out.append(f"  {names[side]}: no answer yet")
    out += [f"  {line}" for line in c.deciding]
    return out


def case_header(c: Case, names: dict[str, str]) -> str:
    """A case's first line on the adjudicator's screen: the deal, which part of it and who disputed it."""
    return f"deal {c.deal_id[5:13]}, {_row_words(c.row)}: disputed by {names['buyer']}"


def _row_words(row_id: str) -> str:
    """A row in words, as the adjudicator's window says which was disputed and what was not met; never its raw id (#487)."""
    word = screens.ROW_WORDS.get(row_id)
    return f"the {word}" if word else screens.UNKNOWN_ROW


def ruling_lines(c: Case, names: dict[str, str]) -> list[str]:
    """What the adjudicator ruled and why, in Sherlock2's words (buzz 4ec88700, evidencebook-skills#416); or why it has
    not. The ruling record itself does not say it was made without a person (Sherlock2, buzz 319f98a4): only this
    screen does, from what ``deal ruling check`` said."""
    d = c.decision or {}
    k = d.get("decisive")
    if c.ruling:
        who = names.get(c.ruling["against"], "no one")
        if k and c.ruling.get("decided_by") == k.get("record_id"):
            said = c.observed.get(k["record_id"])
            what = _row_words(c.row)
            return [f"Ruled without a person: {who} stated in its own signed record that {what} was not met"
                    + (f" (its record says {said} shipped)." if said else ".")
                    + f" Against {screens.stop(who)}"
                    + "".join(f" {w}" for w in [screens.remedy_words(c.row, (c.ruling.get("remedy") or {}).get("due"),
                                                                       who)] if w)
                    + f" Either side may challenge it within {adj.CHALLENGE_DAYS} days. "
                    "A challenge is recorded beside the ruling and never replaces it.",
                    f"ruling {c.ruling['ruling'][:8]}…"]
        found = "not met" if c.ruling["value"] == "not_met" else "met"
        return [f"ruling recorded: {found}, against {who} (ruling {c.ruling['ruling'][:8]}…)"]
    if d.get("no_offer") or d.get("retry") and "--offer " in d.get("needs_person", ""):
        return ["Not ruled yet: the adjudicator does not rule without the deal's signed offer, and has none from "
                "either side that it can use. It waits for one."]
    if d.get("needs_person") and not d.get("retry"):
        return [f"This case needs a person: {d['needs_person']}. Nothing is ruled: no person rules cases in this demo."]
    return [f"Not ruled yet: the adjudicator rules once both sides have answered, or {adj.RULE_AFTER_S // 60} minutes "
            "after asking, on the answers in by then."]


def entries_settled(rows: list[dict]) -> bool:
    """Both parties' books are back, the ruling has its stamp and each party's entry is stamped: nothing more is
    coming, so a tool that reads them need not wait (evidencebook-skills#630)."""
    return (bool(rows) and {r.get("party") for r in rows} >= {"buyer", "seller"}
            and any(r.get("ruling_witnessed_at") for r in rows) and all(r.get("state") == "entered" for r in rows))


def entry_lines(deal_id: str, rows: list[dict], names: dict[str, str]) -> list[str]:
    """Whether each party entered the adjudicator's ruling, from ``deal ruling entries`` (``rows``), saying which record
    a missing stamp is on (evidencebook-skills#328): first the ruling's own stamp (its witnessed time, which capsulectl
    reads from the adjudicator's own case book and reports with each party's row), then each party's entry in
    capsulectl's own words (``deal_v1_entries.go`` ``entryWords``)."""
    short = deal_id[5:13]
    if not rows:
        return [f"deal {short}: no party has sent its records back yet; the ruling's time-stamp and each entry are not "
                "known yet"]
    at = next((r["ruling_witnessed_at"] for r in rows if r.get("ruling_witnessed_at")), "")
    out = [f"deal {short}: the ruling was time-stamped by {pt.witness_first_mention()} at {screens.local_time(at, date=True)}"
           if at else f"deal {short}: the ruling is not time-stamped yet ({pt.witness_first_mention()} has not taken its stamp)"
           if pt.witnessed() else f"deal {short}: the ruling is not time-stamped: this run names no witness (ARD_WITNESS=off)"]
    seen = set()
    for r in rows:
        who = names.get(r.get("party", ""), r.get("party", "a party"))
        seen.add(r.get("party"))
        out.append(f"  {who}: {r.get('words') or r.get('state', '')}")
    for side in ("buyer", "seller"):
        if side not in seen and side in names:
            out.append(f"  {names[side]}: has not sent its records back yet")
    return out
