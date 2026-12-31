# SPDX-License-Identifier: Apache-2.0
"""Maya's side: read each seller's History card, assess each seller under her pack, pick, deal, pay, and dispute.

The card is the seller's shared ``standard_history/6`` bundle (:func:`flow.fetch_card`), checked with ``capsulectl
verify --bundle``. The assessment is ``capsule-engine admission evaluate`` under the demo pack; its inputs are what
Maya verified (the card) and what her own book holds about the seller, read from capsulectl's own report of each of
her deals with it (``deal report --read-only``): a ruling she holds against the seller is a verdict, adverse when it
went against the seller (Steven, ops u187: a person's own sealed ruling against a merchant decides NO). What the
evaluator reads and the decision are sealed in Maya's node book."""
from __future__ import annotations

import hashlib
import json
import re
import subprocess
import threading
import time
import uuid
from collections import ChainMap
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Callable, Sequence

import yaml

import adjudicator as adj
import ard
import dnsaid
import feeds
import flow
import limits
import link
import party as pt
import pay as rails  # buyer.pay is the function below
import receipt
import screens
import wire
from cast import ASK, BUYER, SELLERS, label
from pack import Pack

ASSESSED = "ard_assessment"
PICKED = "ard_pick"
CARD_RECEIVED = "ard_card_received"
DEAL_OPENED = "ard_deal_opened"
#: Said when Maya's book holds a ruling and the key that made it cannot be read from her agreement (#2526).
UNREAD_ADJUDICATOR = ("Your records hold a ruling on this seller, but I could not read from your agreement who the adjudicator is, "
                      "so I did not assess this seller.")  # Sherlock's words (Buzz 72756671)
DEAL_WITHDRAWN = "ard_deal_withdrawn"  # the offer was taken back and the seller confirmed (or knew nothing of it): the deal is over
LISTING_CHECKED = "ard_listing_checked"  # one per seller a search found: what was fetched and checked (#345)
#: What the operator fills in for the rows the card cannot answer: the controller the pack's trust roots name, and the
#: witness of the card's checkpoint. A card carries its witness's receipt for its anchor and ``verify --bundle`` checks
#: it (evidencebook#957, ``flow.anchor_witness``); ``gather`` shows that check, and the operator note names the witness
#: as unchecked only for cards whose receipt did not pass (``screens.operator_note``). The pack's witness input stays
#: the operator's either way, so a card with no receipt (``ARD_WITNESS=off``) is assessed as before. Never printed.
OPERATOR_FACTS = ChainMap({"controller": "demo-controller"}, pt.WITNESS_FACT)
#: The witness line when the card's time-stamp is not checked: a receipt that could not be checked, or none (Sherlock2's
#: words on #350).
STAMP_WITHHELD = "not checked: the card carries a time-stamp receipt this buyer could not check"
STAMP_NONE = "not checked: the card carries no time-stamp receipt"


@dataclass
class Check:
    name: str
    ok: bool
    detail: str
    stated: bool = False  # filled in or stated, not checked here


@dataclass
class Evidence:
    seller: str
    checks: list[Check] = field(default_factory=list)
    card: dict | None = None
    read: flow.CardRead | None = None
    card_record: str = ""
    #: ``(displayName, key_id)``: the name the seller's own ARD entry gives and the key of the commitment it names, for the
    #: received card page's heading (pages.listed_holder_name)
    listing: tuple | None = None
    #: whether Maya had a deal with this seller under the card's key when the card was fetched (screens.card_signer)
    dealt: bool = False

    def ok(self, name: str, detail: str = "") -> None:
        self.checks.append(Check(name, True, detail))

    def fail(self, name: str, detail: str) -> None:
        self.checks.append(Check(name, False, detail))

    def stated(self, name: str, detail: str) -> None:
        self.checks.append(Check(name, True, detail, stated=True))


@dataclass
class Own:
    """What Maya's own book holds about a seller, read from capsulectl's reports of her deals with it."""
    deals: int = 0
    settled: int = 0
    rulings: list[dict] = field(default_factory=list)  # [{"deal_id", "adjudicator", "at", "adverse", "row", "value"}]
    #: deals whose delivery row is still open inside its window on the seller's own signed "not met" and nothing else
    #: (#1074): the card counts such a deal "not final yet" and the assessment does not move; the buyer is only told
    stated_not_met: list[str] = field(default_factory=list)


@dataclass
class Assessment:
    seller: str
    price_msat: int
    verdict: str
    tier: str | None
    cap_msat: int | None
    pack_id: str
    pack_digest: str
    reasons: list[str]
    rows: list[dict]
    record_id: str
    decision: dict
    own: Own


def _as_text(value: object) -> str | None:
    """A value the registry or a seller supplied, as canonical JSON text: the node book seals no floats, so a seller's
    float price or the registry's relevance score must not stop the buyer's records (or her search)."""
    if value is None:
        return None
    text = json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    return text.encode("utf-8", "backslashreplace").decode()


def record_search(maya: pt.Party, registry_url: str, query: str, entries: list[dict]) -> list[str]:
    """Keep the search's checks in Maya's own records, one ``ard_listing_checked`` note per seller found
    (evidencebook-skills#345, Sherlock2 on #352): its identifier, the address its entry was fetched (or tried) from,
    the sha256 of that entry's canonical JSON (:func:`card_digest`'s form), the offer the entry stated (the seller's
    own words, as JSON text), each check it passed and, when one failed, the plain reason and its detail. Each search adds its own
    notes under one ``search`` id with the number of sellers it found, so an incomplete batch shows; none is rewritten.
    Returns the record ids."""
    search_id, ids = uuid.uuid4().hex, []
    for e in entries:
        own = e.get("entry")
        rec = {"search": search_id, "sellers_found": len(entries), "seller": e.get("id", ""),
               "identifier": str(e.get("identifier", "")), "registry": registry_url, "query": query,
               "score": _as_text(e.get("score")), "fetched_from": e.get("fetched_from", ""),
               "entry_sha256": card_digest(own) if own is not None else "",
               "offer_stated": _as_text(own.get("x-demo-offer")) if isinstance(own, dict) else None,
               "checks": list(e.get("checks", [])), "passed": "problem" not in e}
        if "problem" in e:
            rec["problem"] = e["problem"]
            rec["detail"] = e.get("detail", "")
        ids.append(maya.note(LISTING_CHECKED, rec, subject_ref=e.get("id", ""))["record_id"])
    return ids


def gather(home: Path, maya: pt.Party, entry: dict, deals: Sequence = (), routes=None) -> Evidence:
    """Fetch one seller's shared History card and check it: VALID under ``verify --bundle``, signed by the key the
    seller's verified commitment names, a ``standard_history/6`` card, its time-stamp receipt checked. ``deals`` are those
    the seller agreed (:func:`agreed_deals`): without one with this seller under that key, her chat says the name is only the listing's."""
    ev = Evidence(entry["id"])
    if entry.get("problem") or "commitment" not in entry:
        ev.fail("commitment", entry.get("problem", "no commitment"))
        return ev
    key = entry["commitment"]["key_id"]
    # the commitment's checks stay in Maya's records (the search's checks), never in her chat (#332, Sherlock2)
    try:  # a hosted seller's card is read through its endpoint (its book is not a folder on this computer)
        path = f"/cards/{entry['id']}.json"
        get = (lambda: routes.ard_get(entry["id"], path)) if routes else (lambda: link.ard_get(maya.name, entry["id"], path))
        remote = get if entry.get("hosted") else None
        r = flow.fetch_card(home, maya, entry["id"], key, **({"remote": remote} if remote else {}))
    except pt.Refused as exc:
        ev.fail("History card", str(exc))
        return ev
    ev.read, ev.card = r, r.card
    own = entry.get("entry")
    ev.listing = (own.get("displayName"), key) if isinstance(own, dict) else None
    # no digests, key ids, derivation names or checkpoint hashes in Maya's chat (#332, Sherlock2); they stay in her own
    # records (the CARD_RECEIVED note below names the seller's key, the card's checkpoint and its digest)
    name = entry.get("name") or label(entry["id"])
    ev.dealt = any(d.seller == entry["id"] and d.seller_key == key for d in deals)
    ev.ok("History card", f"signed by {screens.card_signer(name, not ev.dealt)}, and it checks out, as of "
                          f"{screens.local_time(r.anchor_time, date=True)}")
    if r.witness_status == "pass":
        ev.ok("witness", f"time-stamped by {pt.WITNESS_NAME}: capsulectl checked that its receipt verifies under the "
                         "witness's key")
    elif r.witness_status == "withheld":  # verify could not check it: no directory row, or the card's checkpoint
        ev.stated("witness", STAMP_WITHHELD)
    elif r.witness_status == "":  # no receipt carried: no witness took the card's checkpoint (or ARD_WITNESS=off)
        ev.stated("witness", STAMP_NONE)
    else:
        ev.fail("witness", f"the card's witness receipt does not verify ({r.witness_status or 'no status'})")
    ev.card_record = maya.note(CARD_RECEIVED, {"seller": key, "anchor": r.anchor, "card_sha256": card_digest(r.card)},
                               subject_ref=key)["record_id"]
    return ev


def card_digest(card: dict) -> str:
    # backslashreplace: a lone surrogate in a seller's listing hashes as its JSON escape and never stops the record (#967)
    text = json.dumps(card, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    return hashlib.sha256(text.encode("utf-8", "backslashreplace")).hexdigest()


def own_history(maya: pt.Party, seller_key: str) -> Own:
    """Maya's own deals with the seller, from capsulectl: each deal's report as it stands. A row ruled by the deal's
    adjudicator is a verdict, adverse when it went against the seller."""
    own = Own()
    stamped = {n["statement"]["deal_id"]: n["statement"].get("stamped_at", "")
               for kind in (flow.RULING_ENTERED, flow.RULING_STAMPED) for n in maya.notes(kind)
               if n["statement"].get("stamped_at")}
    for d in maya.deals():
        if d.get("version") != "x-deal-v1" or d.get("counterparty_key") != seller_key:
            continue
        own.deals += 1
        try:
            rep = maya.report(d["deal_id"])
        except pt.Refused:
            # A buyer's book has records after its last checkpoint right after her step, and only a seller's agent cuts them on
            # its own, so before any dispute her report is refused (#1074's hand run). The verdict's inputs still wait for the
            # next checkpoint, as before; the one line below takes the checkpoint, as the receipt page does, and reads again.
            own.stated_not_met += _stated_after_checkpoint(maya, d["deal_id"])
            continue
        report = rep.get("report", rep)
        adjudicator = None  # read once, a failure included, and only for a deal with a final ruling
        own.settled += 1 if report.get("settled") else 0
        for row in report.get("rows", []):
            if _seller_states_not_met(maya, d["deal_id"], row):
                own.stated_not_met.append(d["deal_id"])
            r = row.get("ruling")
            if r and r.get("final"):
                # the ruling's time is when the witness stamped it; until then, when Maya's records last changed
                if adjudicator is None:
                    adjudicator = _agreed_adjudicator(maya, d["deal_id"])
                own.rulings.append({"deal_id": d["deal_id"], "adjudicator": adjudicator,
                                    "at": stamped.get(d["deal_id"]) or d.get("last_record_at", ""), "row": row["id"],
                                    "value": r.get("value"), "adverse": r.get("against") == "seller"})
    return own


def _agreed_adjudicator(maya: pt.Party, deal_id: str) -> str:
    """The key id of the adjudicator Maya's agreement for ``deal_id`` names, read from her own copy of the deal: a ruling
    counts in her book only if that adjudicator signed it. ``""`` when it cannot be read (:func:`check_rulings_named`)."""
    bundle = getattr(maya, "bundle", None)  # a test's stand-in party has none
    if bundle is None:
        return ""
    path = None
    try:
        path = Path(bundle(deal_id))
        copy = json.loads(path.read_text())
        key = copy["extensions"]["x-deal-v1"]["book"]["agreement"]["payload"]["body"]["adjudicator"]["key_id"]
    except (pt.Refused, OSError, ValueError, KeyError, TypeError) as exc:
        maya.log(f"the adjudicator of {deal_id} could not be read from her agreement: {exc}")
        return ""
    finally:
        if path is not None:
            path.unlink(missing_ok=True)  # a whole signed copy of the deal, written for this one read
    return key if isinstance(key, str) else ""


def lists_adjudicators(pack: Pack) -> list:
    """The adjudicators ``pack`` names (``trust_roots.adjudicators``), none when it names none or is not on disk."""
    return json.loads(pack.path.read_text()).get("trust_roots", {}).get("adjudicators") or [] if pack else []


def check_rulings_named(own: Own, pack: Pack) -> None:
    """A pack that lists adjudicators counts only a ruling fed with a listed key, so one fed with none would read an adverse
    ruling as none: under such a pack an unread key stops the assessment (#2526)."""
    listed = lists_adjudicators(pack)
    if listed and any(not r.get("adjudicator") for r in own.rulings):
        raise pt.Refused(UNREAD_ADJUDICATOR)


def _stated_after_checkpoint(maya: pt.Party, deal_id: str) -> list[str]:
    """``[deal_id]`` when the report of a deal read after taking a checkpoint (:func:`receipt.read_report`) shows the seller's
    own "not met" inside its window; ``[]`` when it cannot be read: the line is then left out, never guessed. A checkpoint
    is taken (a stamp the witness is told of) only for a deal whose seller's own record states the row not met, so no
    other deal's book is touched by an assessment."""
    record = flow.delivery_record(maya, deal_id)
    if record is None or not record.states_not_met:
        return []
    try:
        rep = receipt.read_report(maya, deal_id)
    except pt.Refused:
        return []
    rows = rep.get("report", rep).get("rows", [])
    return [deal_id] if any(_seller_states_not_met(maya, deal_id, row) for row in rows) else []


def _seller_states_not_met(maya: pt.Party, deal_id: str, row: dict) -> bool:
    """Whether this report row is the delivered row, still ``waiting`` inside its window on one side's "not met", and that
    side is the seller alone: the report's own ``relied_on`` names the side (receipt ``_spoke``), and the seller's own signed
    delivery record must state the row not met (the copy Maya holds, :func:`flow.delivery_record`). After the window the
    same value is ``uncontested`` and counts as didn't go as agreed through the card's own rule, so nothing is said here."""
    if row.get("id") != pt.DELIVERED or row.get("status") != "waiting" or row.get("value") != "not_met":
        return False
    if receipt._spoke(row) is not False:  # only a report that names the seller alone as the one who spoke: if Maya spoke, or
        return False                      # the report names no single side, the line would put words in the seller's mouth
    record = flow.delivery_record(maya, deal_id)
    return record is not None and record.states_not_met


def inputs(ev: Evidence, price_msat: int, own: Own, now: datetime, name_rulings: bool = False) -> dict:
    """The evaluator's inputs (capsule-engine ``admission/json.go``) from what Maya verified and her own book. A ruling
    says it is final and whose it is only with ``name_rulings``, for a pack that lists adjudicators: under any other pack
    it counts the same without, and an engine from before those members refuses them (#2526)."""
    card = ev.card or {}
    r = ev.read
    bands = [{"currency": b["currency"], "decade": b["decade"], "subjects": b["held"] + b["did_not_hold"],
              "adverse": b["did_not_hold"]} for b in card.get("bands", []) if b.get("decade") is not None]
    c: dict[str, Any] = {"state": "verified" if ev.card else "unanswered", "bands": bands,
                         "disputes": flow.decided(card), **OPERATOR_FACTS}
    if r:
        c["first_checkpoint_at"], c["latest_checkpoint_at"] = r.anchor_time, r.anchor_time
    amount, currency = pt.engine_amount(price_msat)
    return {"now": now.strftime("%Y-%m-%dT%H:%M:%SZ"), "amount": amount, "currency": currency,
            "platform": {"release_attestation": "valid", "owner_signed": True}, "card": c,
            "selection": {"state": "unanswered", "unanswered_disputes": []},
            "own": {"exchanges": own.deals, "settled": own.settled, "held_halves": 0, "conflicting": 0,
                    "verdicts": [{"at": v["at"], "adverse": v["adverse"],
                                  **({"final": True, "adjudicator": v["adjudicator"]}
                                     if name_rulings and v.get("adjudicator") else {})}
                                 for v in own.rulings if v["at"]]},
            "operator": {"deny_listed": False, "allow_listed": True}, "subject": ev.seller,
            "vouches": [], "judged": {}, "asks": {}, "asks_made": 0}


def assess(maya: pt.Party, ev: Evidence, seller_key: str, price_msat: int, pack: Pack) -> Assessment:
    """Decide with capsule-engine under ``pack`` (with the x-deal-v1 admit body, so a GO can be sealed for the deal),
    and seal the decision in Maya's book as an ``ard_assessment`` note citing the card she read."""
    now = datetime.now(timezone.utc)
    own = own_history(maya, seller_key)
    check_rulings_named(own, pack)
    refs = {"asks": [], "answers": [], "card_digest": card_digest(ev.card or {})}
    d = pt.decide(pack.path, inputs(ev, price_msat, own, now, bool(lists_adjudicators(pack))), refs)
    tier = d.get("tier")
    cap = pack.ceiling_msat(tier) if d["verdict"] == "LIMIT" and tier else None
    rows = d.get("rows", [])
    reasons = [x["row"] for x in rows if x.get("result") == "fail" and x.get("effect") not in (None, "none")]
    sealed = maya.note(ASSESSED, {"peer": seller_key, "decision": d["verdict"], "pack_id": pack.pack_id,
                                  "pack_digest": pack.digest, "tier": tier, "price_msat": price_msat, "limit_msat": cap,
                                  "own_rulings": len(own.rulings)},
                       subject_ref=seller_key, cites=(ev.card_record,) if ev.card_record else ())
    return Assessment(ev.seller, price_msat, d["verdict"], tier, cap, pack.pack_id, pack.digest, reasons, rows,
                      sealed["record_id"], d, own)


class NotGoNow(pt.Refused):
    """:func:`assess_again` no longer says what the person was shown."""


def assess_again(maya: pt.Party, ev: Evidence | None, seller: str, seller_key: str, price_msat: int, pack: Pack) -> None:
    """Assess the seller again from the records as they are, when the person has pressed Buy and before anything is sent
    or paid (#2819). Only a GO is ever paid, so anything else stops the purchase: :class:`NotGoNow`, or
    :class:`party.Refused` when the records cannot be read. A ruling that arrives between this and the payment is not
    caught."""
    name = SELLERS[seller]["label"]
    if ev is None:
        raise NotGoNow(f"I have no current assessment of {name}, so nothing was paid. Ask me to assess the sellers again.")
    try:
        maya.wait_checkpoint(witness=False)  # records after the last checkpoint leave a deal's report, and its ruling, unreadable
        now = assess(maya, ev, seller_key, price_msat, pack)
    except pt.Refused as exc:
        raise pt.Refused(f"I could not check my records on {name} again, so nothing was paid. Ask me to assess "
                         "the sellers again.") from exc
    if now.verdict == "GO":
        return
    if any(r["adverse"] for r in now.own.rulings):
        raise NotGoNow(f"A ruling against {name} reached my records after I assessed it, so nothing was paid. Ask me to "
                       "assess the sellers again.")
    raise NotGoNow(f"The assessment rules no longer say Good to buy for {name} at {pt.money(price_msat)}, so nothing was "
                   "paid. Ask me to assess the sellers again.")


def _edits(a: str, b: str) -> int:
    """The edit distance (insert, delete, replace one letter) between two words."""
    row = list(range(len(b) + 1))
    for i, ca in enumerate(a, 1):
        prev, row[0] = row[0], i
        for j, cb in enumerate(b, 1):
            prev, row[j] = row[j], min(row[j] + 1, row[j - 1] + 1, prev + (ca != cb))
    return row[-1]


def _named(said: set[str], key: str) -> int:
    """2 when ``said`` holds the first word of the seller's label, 1 when a word of it is a close misspelling of that
    word (evidencebook-skills#572: "kestral"), else 0. Close is one letter off, two for a name of 7 or more letters,
    for a word of 4 or more letters that starts with the same letter: "older" is not "alder"."""
    name = re.findall(r"[a-z0-9]+", SELLERS[key]["label"].lower())
    if not name:
        return 0
    first = name[0]
    if first in said:
        return 2
    allowed = 2 if len(first) >= 7 else 1
    return int(any(len(w) >= 4 and w[0] == first[0] and _edits(w, first) <= allowed for w in said))


def _labels() -> list[list[str]]:
    """The words of every demo seller's label, both stories'."""
    return [re.findall(r"[a-z0-9]+", yaml.safe_load(p.read_text())["label"].lower())
            for p in sorted((Path(__file__).parent / "sellers").glob("*.yaml"))]


def _crossed(words: str, seller: str) -> bool:
    """Whether ``words`` follow ``seller``'s first word with a word of another seller's name only ("Kestrelwick
    Refurb"): that names no one seller, so the person is asked which (actionstate#2645)."""
    own = re.findall(r"[a-z0-9]+", SELLERS[seller]["label"].lower())
    others = {w for label in _labels() for w in label} - set(own)
    for clause in re.split(r"[.,;:!?\n]+", words.lower()):  # "Pick Aldermoss. Desk delivery please." crosses no name
        said = re.findall(r"[a-z0-9]+", clause)
        if any(after in others and _named({first}, seller) for first, after in zip(said, said[1:])):
            return True
    return False


def named_how(words: str, seller: str) -> int:
    """How ``words`` name ``seller`` and no other seller: 2 exactly (its label's first word), 1 by a close misspelling of
    it, 0 not at all. Only a 1 or 2 is the person's own pick of it. Words naming two sellers ("choose between Aldermoss and
    Kestrelwick") or none ("the cheaper one") are 0."""
    said = set(re.findall(r"[a-z0-9]+", words.lower()))
    if _crossed(words, seller):
        return 0
    mine = _named(said, seller)
    return mine if mine and not any(_named(said, k) for k in SELLERS if k != seller) else 0


def names_only(words: str, seller: str) -> bool:
    """Whether ``words`` name ``seller`` (its label's first word, or a close misspelling of it) and no other seller: only
    then are they the person's own pick of it (:func:`named_how`)."""
    return named_how(words, seller) > 0


def seal_pick(maya: pt.Party, seller_key: str, chosen: Assessment, others: list[Assessment], said: str = "") -> str:
    """The pick, sealed before any deal or payment, citing every assessment it was made against. ``said`` is the
    person's own words naming the seller when they picked it (``by: maya``); without them the agent picked
    (``by: agent``)."""
    cites = tuple(a.record_id for a in [chosen, *others])
    rec = maya.note(PICKED, {"seller": seller_key, "price_msat": chosen.price_msat, "assessment": chosen.verdict,
                             "assessed_against": list(cites), "by": "maya" if said else "agent",
                             **({"said": said} if said else {})}, subject_ref=seller_key, cites=cites)
    return rec["record_id"]


# -- the deal --------------------------------------------------------------------------------------

@dataclass
class Deal:
    deal_id: str
    seller: str
    seller_key: str
    price_msat: int
    offer: str
    #: the rail token the intent and the check seal (pay.Rail.SEALED: "simulated" on the fake rail)
    rail: str = "lightning"
    #: the buyer's folder on the wire: the seller answers there
    me: str = BUYER
    #: the offer file to send (:func:`draft_deal`), and the intent the agreement cites
    offer_file: str = ""
    intent: str = ""
    #: who the intent sealed as the payee (:func:`payee`), which the check names again
    payee: dict = field(default_factory=dict)


def payee(me: str, seller: str) -> dict:
    """Who a payment to ``seller`` names, sealed in Maya's intent and her payment check. A hosted seller is named by the
    DNS-AID name she found it at (``kestrel.yzhang.io``, never the service target; #757, Sherlock2's door, buzz 670b45c8),
    and by that name as its profile id too: capsulectl matches counterparties by registrable domain, which every hosted
    seller shares (Sherlock2, buzz ca9c028b). A seller on this computer keeps its ``.test`` publisher domain."""
    if not link.hosted(me, seller):
        return {"domain": ard.publisher(seller)}
    name = f"{seller}.{dnsaid.domain()}"
    return {"domain": name, "profile_id": name}


def draft_deal(maya: pt.Party, seller: str, seller_key: str, chosen: Assessment, adjudicator: dict,
               rail: str = "lightning", me: str = BUYER, limit: int | None = None, request: str = ASK,
               picked: str = "") -> Deal:
    """Maya's side of a deal from a GO assessment, before the seller hears of it: the offer (naming the adjudicator and
    the witness), written but not sent, and her intent. Her payment can be checked on it already (``deal check``), so
    the person answers before anything reaches the seller (evidencebook-skills#289, evidencebook#890). ``picked`` is
    her own words when she picked this seller: sealed as her pick of its item, so capsulectl's card never says the
    agent picked it (#454); without them the agent picked, and the card says so. ``limit`` is the person's per-order
    limit: the most this deal may cost, sealed in her intent as its authorised maximum, which capsule-engine's per-order
    check reads (her weekly limit is the rules checker's alone, over the deals she has paid)."""
    if chosen.verdict != "GO":
        raise pt.Refused(f"the assessment is {chosen.verdict}"
                         + (f": deals under {pt.money(chosen.cap_msat)}" if chosen.cap_msat else "")
                         + "; no deal opens and nothing is paid")
    item = SELLERS[seller]["item"]  # the seller's own listing (sellers/<name>.yaml)
    o = maya.offer(seller_key, item, chosen.price_msat, chosen.pack_digest, adjudicator, SELLERS[seller]["terms_pack"])
    deal = Deal(o["deal_id"], seller, seller_key, chosen.price_msat, o["offer"], rail, me, offer_file=o["file"])
    deal.payee = payee(me, seller)  # read once: her check names the payee her intent sealed
    deal.intent = maya.intent(deal.deal_id, request, "purchase", ["pay"], limit, label(seller), rail=rail, **deal.payee)
    if picked:
        maya.picked(deal.deal_id, picked, item)
    return deal


#: Said before an order is drafted when this computer's ``capsulectl-deal`` cannot cancel it as unsent.
OLD_DEAL_SOFTWARE = ("Your copy of the deal software is too old for this demo, or did not answer. Run the set-up again, then ask "
                     "again. Nothing was sent and nothing was paid.")


def cancel_takes_unsent(binary: str) -> bool:
    """Whether this ``capsulectl-deal`` takes ``deal offer cancel --unsent`` (evidencebook#1331, capsulectl v0.1.6). Asked
    before every order, since a set-up run again replaces the binary in place; no answer counts as no."""
    try:
        out = subprocess.run([binary, "offer", "cancel", "--help"], capture_output=True, text=True,
                             stdin=subprocess.DEVNULL, timeout=30)
    except (OSError, subprocess.SubprocessError):
        return False
    return out.returncode == 0 and "--unsent" in out.stdout


def cancel_draft(maya: pt.Party, deal: Deal) -> None:
    """Withdraw an offer that was never sent (``deal offer cancel``): the seller's book holds nothing of it, and Maya's
    holds the cancelled offer with any check and answer sealed on it. ``--unsent`` says the offer's file never left, so
    capsulectl does not count it as an earlier dealing with the seller (evidencebook-skills#933): only for such an offer."""
    maya.run("offer", "cancel", deal.offer, "--unsent", "--out", maya.tmp("cancel.json"))


class NoAgreement(pt.Refused):
    """The seller's agreement did not arrive in the wait: what the buyer saw, not a refusal by the seller (a seller that
    refused sends nothing, #1064), so the tool result does not start with the ``REFUSED:`` status (desktop_server)."""


def send_deal(home: Path, maya: pt.Party, deal: Deal, chosen: Assessment, say: Callable[[str], None]) -> Deal:
    """Send a drafted offer and agree: the seller's agreement, Maya's admission (the assessment's own decision) and
    her agreement."""
    seller, me = deal.seller, deal.me
    link.send_json(home, me, seller, deal.deal_id, "from", {"buyer": me})  # before the offer: where the seller answers
    link.send(home, me, seller, deal.deal_id, "offer", deal.offer_file)
    maya.note(DEAL_OPENED, {"deal_id": deal.deal_id, "seller": deal.seller_key, "seller_name": seller, "price_msat": deal.price_msat,
                            "offer": deal.offer, "rail": deal.rail, "me": me})
    named = pt.WITNESS_NAME if link.hosted(me, seller) else f"the deal's adjudicator and {pt.WITNESS_NAME}"  # a hosted run has no adjudicator
    say(f"offer sent to {label(seller)}: {pt.money(deal.price_msat)} for {SELLERS[seller]['item']}; the agreement names {named}")
    try:
        agreed_by_seller = link.wait(home, me, seller, deal.deal_id, "agree", flow.WAIT_S)
    except pt.Refused:
        # take the offer back if the seller has not taken it, so a seller window opened later does not agree to a deal
        # nobody pays (a deal the seller agreed would count on its card as undecided)
        outcome = link.withdraw(home, me, seller, deal.deal_id)
        if outcome == "withdrawn" or outcome == "unknown":
            maya.note(DEAL_WITHDRAWN, {"deal_id": deal.deal_id})
            # no cause is named: a seller that refused the offer sends the buyer nothing (#1064), so this side cannot tell it
            # from a closed window; it knows only that no agreement arrived
            raise NoAgreement(f"No agreement from {label(seller)} arrived in {flow.WAIT_S} s: the offer is withdrawn, "
                             "nothing was paid") from None
        gone = f"No agreement from {label(seller)} arrived in {flow.WAIT_S} s"
        if outcome == "already_accepted":  # the seller had claimed the offer (wire.claim), before deciding it: it may still refuse it
            raise NoAgreement(f"{gone}, and the offer could not be withdrawn because {label(seller)} had already picked it up: "
                             "it may still be agreed. Nothing was paid") from None
        raise NoAgreement(f"{gone}, and the withdrawal of the offer could not be confirmed: the offer may stand. "
                         "Nothing was paid") from None
    maya.receive(agreed_by_seller)
    maya.admit(deal.deal_id, chosen.decision)
    agreed = maya.agree(deal.offer, deal.intent)
    link.send(home, me, seller, deal.deal_id, "agree", agreed["file"])
    say(f"agreed: both sides signed the agreement for deal {deal.deal_id[5:13]}")
    return deal


def open_deal(home: Path, maya: pt.Party, seller: str, seller_key: str, chosen: Assessment,
              adjudicator: dict, say: Callable[[str], None], rail: str = "lightning", me: str = BUYER) -> Deal:
    """Open Maya's side of the deal from a GO assessment and agree it (:func:`draft_deal`, then :func:`send_deal`)."""
    return send_deal(home, maya, draft_deal(maya, seller, seller_key, chosen, adjudicator, rail, me), chosen, say)


def deals_from_notes(maya: pt.Party) -> list[Deal]:
    """Maya's deals, oldest first, from her own node book: a reopened window has no other memory of them."""
    out = []
    for n in maya.notes(DEAL_OPENED):
        st = n["statement"]
        if "seller_name" in st:
            out.append(Deal(st["deal_id"], st["seller_name"], st["seller"], st["price_msat"], st["offer"], st["rail"], st["me"]))
    return out


#: The name of the thread :func:`report_rules` starts.
RULES_REPORT = "ard-rules-result"


def report_rules(maya: pt.Party, deal: Deal, check: dict) -> None:
    """Have capsulectl seal the check's rules as an Evidence Result on Maya's private rules book (``deal rules-result``,
    evidencebook-skills#971), once the payment or the cancellation has completed.

    On its own thread and not through :meth:`party.Party.run`: the person's answer never waits for it and it never holds
    the party's lock. capsulectl takes its own store lock, which another verb waits for. Whatever it reports changes
    nothing the person sees: it goes to Maya's log. The thread is not a daemon, so a process that is ending lets it
    finish; running the verb again is the retry."""
    ctl = getattr(maya, "ctl", None)  # a test's stand-in party has none
    if ctl is None:
        return

    def run() -> None:
        try:
            out = ctl.run("rules-result", "--deal", deal.deal_id, "--check", check["check_id"])
            maya.log(f"rules result for {deal.deal_id}: {out.get('status')} {out.get('reason') or ''}".rstrip())
        except Exception as exc:  # never the person's problem: the payment and the check stand as they are
            maya.log(f"rules result for {deal.deal_id} failed: {exc!r}")

    try:  # not a daemon even from a daemon tool thread, whose flag a thread would inherit
        threading.Thread(target=run, name=RULES_REPORT, daemon=False).start()
    except Exception as exc:  # no thread to be had: the payment or cancellation just made is returned as it stands
        maya.log(f"rules result for {deal.deal_id} not started: {exc!r}")


def seller_of(maya: pt.Party) -> Callable[[str], str]:
    """The seller's folder on the wire for each of Maya's deals: a ruling's naming statement goes to that deal's seller."""
    by_deal = {d.deal_id: d.seller for d in deals_from_notes(maya)}
    return lambda deal_id: by_deal[deal_id]


def check_payment(maya: pt.Party, deal: Deal, payment_ref: str) -> dict:
    """Maya's final review of the payment (``deal check``): it pauses for her answer, with the card she is shown."""
    return maya.check(deal.deal_id, "pay", SELLERS[deal.seller]["item"], deal.price_msat, label(deal.seller),
                      # a rail other than lightning states the most the payment may take (capsulectl's check)
                      {"amount_minor": deal.price_msat, "payment_ref": payment_ref,
                       **({} if deal.rail == "lightning" else {"authorized_max_minor": deal.price_msat})}, rail=deal.rail,
                      **deal.payee)


def pay(home: Path, maya: pt.Party, deal: Deal, check: dict, reference: str, simulated: bool) -> None:
    """After the rail paid: the payer leg, handed to the seller with the payment's reference (the seller's payee leg
    names it)."""
    leg = maya.pay_leg(deal.deal_id, check["check_id"], rail=deal.rail)  # the run's own rail setting
    # both files are queued before either is sent: a window that closes during the first upload still holds the
    # payer leg, and neither is made again by a retry
    link.send_batch(home, deal.me, deal.seller, deal.deal_id,
                    [("ref", json.dumps({"amount_msat": deal.price_msat, "payment_ref": reference,
                                         "simulated": simulated}).encode()), ("paid", Path(leg).read_bytes())])


@dataclass
class Question:
    """The one dialog before a payment: its title, text and buttons, and what the rules held, if they did."""
    title: str
    text: str
    yes: str
    no: str
    held: limits.Held | None = None
    #: set by the ``ask`` that puts these buttons in front of a person; an answer given without showing them leaves it False
    shown: bool = False


def question(deal: Deal, check: dict, held: limits.Held | None, summary: str, rail_words: str = "") -> Question:
    """The dialog for the checked payment. Held by the rules: the held-order question (:func:`screens.hold_question`,
    Steven's design in evidencebook-skills#270), Buy anyway or Don't buy (Buy when no rule failed and one could not be
    checked, #904). Otherwise the payment dialog, Pay or Cancel.
    A check that paused shows capsulectl's card in full below (:func:`screens.with_card`), since the person's answer is
    sealed with it (Sherlock2's ruling on evidencebook#890, Option A)."""
    card = "" if check.get("verdict") == "pass" else check.get("card", "")
    if held is not None:
        title, text = screens.hold_question(SELLERS[deal.seller]["item"], deal.price_msat, held.limits, held.reasons,
                                            held.over_limit, label(deal.seller), rail_words or None, held.compared)
        # "anyway" only when she overrides a rule that failed (Sherlock2 on evidencebook-skills#904)
        return Question(title, screens.with_card(text, card), "Buy" if held.unchecked_only else "Buy anyway", "Don't buy", held)
    return Question("Approve this payment", screens.with_card(summary, card), "Pay", "Cancel")


#: The buyer's own count of its deals in the last 24 hours is an estimate: it stops this many seconds short of the 24 hours so it never
#: refuses before the seller's own window (counted from the binding, a little before the first acknowledgement) has passed.
HOSTED_ESTIMATE_MARGIN_S = 1800

#: What every seller in this demo sells, in one order: 200 conference badges (cast.SELLERS' listings and ASK).
ORDER_BADGES = 200


def quantity_problem(ask: str) -> str | None:
    """The ask names a number of badges the sellers do not sell: they sell one order of 200 badges at the listed price, never another
    quantity, and the price is not scaled. Said before the search, in plain words, so no order for a different number is priced as 200."""
    found = re.findall(r"(\d[\d,]*)\s+(?:more\s+|extra\s+|additional\s+)?(?:conference\s+)?badges?\b", ask, re.IGNORECASE)  # "100 more badges"
    found += re.findall(r"\bbadges?\s*(?:[:=x×]|quantity|qty|count)\s*(\d[\d,]*)", ask, re.IGNORECASE)  # "badges: 100"
    for clause in re.split(r"[;.\n]", ask):  # "quantity 100" counts only in a clause that is about badges ("lanyards quantity 100" is not ours)
        if re.search(r"badge", clause, re.IGNORECASE):
            found += re.findall(r"\b(?:quantity|qty)\s*[:=]?\s*(\d[\d,]*)", clause, re.IGNORECASE)
    wrong = [n for n in found if int(n.replace(",", "")) != ORDER_BADGES]
    if not wrong:
        return None
    return (f"The sellers here sell one order of {ORDER_BADGES} conference badges at the price they list, and nothing else. "
            f"Ask for {ORDER_BADGES} badges, or leave the number out.")


def local_deal_commit() -> str | None:
    """The evidencebook commit this computer's ``capsulectl-deal`` was built from (``--version`` prints it), or None."""
    import os
    try:
        out = subprocess.run([os.environ.get("CAPSULECTL_DEAL", "capsulectl-deal"), "--version"], capture_output=True, text=True,
                             timeout=20).stdout
    except (OSError, subprocess.SubprocessError):
        return None
    found = re.search(r"commit ([0-9a-f]{40})", out)
    return found.group(1) if found else None


def seller_build_commit(origin: str) -> str | None:
    """The evidencebook commit a hosted seller's image was built from, from its public ``/build.json``; None when it cannot be read."""
    import urllib.request
    try:
        with urllib.request.urlopen(f"{origin}/build.json", timeout=10) as r:  # the seller's own public page, https
            lines = json.loads(r.read()).get("build", [])
    except Exception:  # noqa: BLE001 -- unknown is not a difference
        return None
    for line in lines:
        found = re.fullmatch(r"evidencebook: ([0-9a-f]{40})", str(line))
        if found:
            return found.group(1)
    return None


def build_difference(origin: str) -> tuple[str, str] | None:
    """``(this computer's, the seller's)`` evidencebook commits when a hosted seller at ``origin`` (its https origin) was built
    from another commit than this computer's capsulectl-deal, else None (the same build, or either one unknown)."""
    mine, theirs = local_deal_commit(), seller_build_commit(origin) if origin.startswith("https://") else None
    return (mine, theirs) if mine and theirs and mine != theirs else None


def hosted_problem(home: Path, maya: pt.Party, seller: str, seller_key: str = "") -> str | None:
    """What stops a payment to a HOSTED seller before the person is asked anything, in plain words, or None. (1) The hosted sellers
    run the released capsulectl (DESIGN.md 3c): a buyer on another build (a main-mode install) makes payment records the seller's
    schema refuses, and the payment then never gets an answer. (2) The seller takes a new deal only within its limits (3 deals in 24
    hours from one buyer key, and its book's caps): the seller's own count says whether it would take one now (DESIGN.md 3d), so a
    refusal is said before the payment question, not after the person's yes. A seller without that read is answered from the buyer's
    own records (:func:`_estimate_used_up`)."""
    if not link.hosted(maya.name, seller):
        return None
    origin = (link.links[maya.name].endpoint(seller) or "").rsplit("/mcp", 1)[0]
    if (differ := build_difference(origin)):
        mine, theirs = differ
        maya.log(f"{label(seller)}'s image was built from evidencebook {theirs}, this computer's capsulectl-deal from {mine}: payment not started")
        ours = not screens.others_zone(dnsaid.domain())
        seller_word, them_need = (("This demo seller", "the demo sellers need") if ours else
                                  ("This seller", f"the sellers at {dnsaid.domain()} need"))
        return (f"{seller_word} and your copy of the deal software are not the same build, so a payment made by yours may be refused. "
                "Nothing was sent and nothing was paid. Either side may need updating: if you installed from main, install the release instead "
                f"(the set-up without --main); if you are on the release, check that it is the latest; if it is, {them_need} "
                "updating, and nothing you do here changes that. " + screens.hosted_seller_behind())
    answer = link.allowance(maya.name, seller)
    if isinstance(answer, dict):  # the seller's own count: exact
        if (refusal := answer.get("refusal")):
            said = f"{label(seller)} takes no new deal from this key now ({refusal})"
            if answer.get("remaining") == 0:  # the per-key limit: it frees up when the oldest counted deal leaves the 24 hours
                try:
                    said += "; its oldest counted deal leaves the 24 hours at " + datetime.fromtimestamp(
                        answer.get("oldest_leaves_at"), timezone.utc).isoformat(timespec="minutes")
                except (TypeError, ValueError, OverflowError, OSError):  # a time that is not one
                    pass
            maya.log(said)
            return refusal
        return None
    if not _estimate_used_up(maya, seller, seller_key):
        return None
    if answer == link.UNSUPPORTED:
        return screens.HOSTED_KEY_LIMIT
    # the seller could have been asked but did not answer: the estimate alone never says the limit (it may be wrong after a stall)
    maya.log(f"{label(seller)} did not answer the allowance read; this computer's own records count {screens.HOSTED_DEALS_PER_KEY} deals in 24 hours: payment not started")
    return screens.HOSTED_ALLOWANCE_UNREAD


def _estimate_used_up(maya: pt.Party, seller: str, seller_key: str) -> bool:
    """Whether the buyer's own records show the per-key limit used up: for a seller that does not report its own count. An estimate,
    never exact: it counts from this computer's first acknowledgement, the seller from its binding, which a stall can move hours apart."""
    def sent_at(d: Deal) -> float:
        """When this computer first sent the offer: its send receipt's creation time (a retry's later touch does not move it). The
        seller counts from the binding, a little earlier than the first acknowledgement; HOSTED_ESTIMATE_MARGIN_S keeps this
        estimate from refusing what the seller would still take (the seller stays the authority and says its own sentence)."""
        try:
            st = link.links[maya.name]._receipt(seller, d.deal_id, "offer").stat()
        except OSError:
            return 0.0
        return min(st.st_mtime, getattr(st, "st_birthtime", st.st_mtime))
    # only deals with THIS seller identity (a replaced seller is a new key: its limit starts again)
    recent = [d for d in agreed_deals(maya, [d for d in deals_from_notes(maya)
                                             if d.seller == seller and (not seller_key or d.seller_key == seller_key)])
              if time.time() - sent_at(d) < 86400 - HOSTED_ESTIMATE_MARGIN_S]
    return len(recent) >= screens.HOSTED_DEALS_PER_KEY


def confirm_order_price(maya: pt.Party, deal_id: str, price_msat: int, request: str, said: str) -> None:
    """The person's yes to an order over the limit noted on its deal, noted as this deal's limit before the agreement:
    ``deal agree`` seals none above the noted limit (evidencebook#3499, #3686). The note keeps ``request``, what they
    asked for; ``said``, the card they answered and the answer, confirms it (capsulectl takes no words of an earlier
    note as that answer). Their spending limit, which their other orders are held to, stays as it is."""
    noted = maya.run("note", "--deal", deal_id, "--kind", "intent", "--input",
                     maya.write("order_limit.json", {"verbatim": request, "max_total_minor": price_msat}))
    maya.run("note", "--deal", deal_id, "--kind", "approval", "--check", noted["capsule_id"], "--choice",
             "confirm_limits", "--said", said)


def open_and_pay(home: Path, maya: pt.Party, seller: str, seller_key: str, chosen: Assessment, adjudicator: dict,
                 rail: Any, summary: str, ask: Callable[[Question], Any], say: Callable[[str], None],
                 simulated: bool, said: Callable[[str], str] = lambda text: text,
                 rail_words: str = "", request: str = ASK, picked: str = "") -> tuple[Deal, Any] | None:
    """The payment checked first, then the person's answer, then the deal: nothing reaches the seller until the person
    said yes (evidencebook-skills#289). Maya's offer is drafted, not sent (:func:`draft_deal`), the invoice is made and
    capsulectl's payment check runs on it (under the spending limit she confirmed, if any: :mod:`limits`;
    her sealed intent carries the same figure, with ``request``, what she asked for in her own words, and ``picked``, her
    own words when she picked this seller: :func:`draft_deal`). Then one
    dialog (:func:`question`) through ``ask``, which returns True or ``"yes"`` for the yes button, ``"no"`` for the
    other, and anything else when nobody answered or no dialog was shown. On yes, a paused check is answered in the words
    the dialog showed and the button (``said`` renders them as the dialog did: the dialog as shown, card included, then the button, never words of the person's own beyond that click), the offer is sent and agreed, and the
    invoice paid. Otherwise the person's no to a paused check is sealed (no answer is never sealed as one), the unsent
    offer is cancelled, and None is returned: nothing was sent and nothing paid."""
    if (problem := hosted_problem(home, maya, seller, seller_key)):
        raise pt.Refused(problem)  # before any dialog: nothing is asked of the person for a payment that cannot go through
    ctl = getattr(maya, "ctl", None)  # a test's stand-in party has none
    if ctl and not cancel_takes_unsent(ctl.binary):
        raise pt.Refused(OLD_DEAL_SOFTWARE)  # before the draft: an order it cannot cancel is never made
    limit = limits.sealed(maya)  # the ones she confirmed, in her own book: every entry to a payment reads them here
    if limit:
        limits.pin(maya, limit)
    else:
        limits.unpin(maya)
    deal = draft_deal(maya, seller, seller_key, chosen, adjudicator, rail=rail.SEALED, me=maya.name, limit=limit.per_order, request=request,
                      picked=picked)
    check = None
    try:  # until the offer is sent, any failure cancels it: the seller never hears of it
        inv = rail.checked_invoice(chosen.price_msat)  # a failure here moved no money (pay.NotSent)
        feeds.payment(home, "invoice", maya.name, seller, chosen.price_msat, inv.payment_hash, rail.SEALED)
        check = check_payment(maya, deal, inv.payment_hash)
        if check.get("verdict") == "deny":  # a rule that refuses (23 to 25): not put to the person, nothing is paid
            raise pt.Refused("refused by your rules, not put to you: " + "; ".join(limits.refusal(check)) +
                             "; nothing was sent to the seller and nothing was paid")
        # the payment boundary (evidencebook-skills#783): a hold is read from capsule-engine's dispositions and
        # capsulectl's words, and output that lacks them raises here, before the question and before anything is sent
        # or paid, so a hold never reaches the person as an ordinary payment question
        held = limits.read(check, limit)
        q = question(deal, check, held, summary, rail_words)
        answer = ask(q)
        labels = {"hold": q.no, "proceed": q.yes} if q.shown else None
        words = said(f"{q.title}\n{q.text}")
        if answer is not True and answer != "yes":
            if answer == "no" and check.get("verdict") != "pass":
                maya.approve(deal.deal_id, check, "hold", f"{words}\nAnswer: {q.no}", shown=labels)
            cancel_draft(maya, deal)
            report_rules(maya, deal, check)
            return None
        if check.get("verdict") != "pass":  # her yes to a card that asked; "proceed" waits on the agreements
            maya.approve(deal.deal_id, check, "proceed", f"{words}\nAnswer: {q.yes}", shown=labels)
        if limit.per_order is not None and chosen.price_msat > limit.per_order:
            confirm_order_price(maya, deal.deal_id, chosen.price_msat, request, f"{words}\nAnswer: {q.yes}")
    except BaseException:
        cancel_draft(maya, deal)
        if check is not None:
            report_rules(maya, deal, check)
        raise
    send_deal(home, maya, deal, chosen, say)
    maya.sending(deal.deal_id, check["check_id"], rail=deal.rail)  # refused here, nothing has moved
    try:
        payment = rail.pay_invoice(inv)
    except rails.PaymentFailed:  # the rail says no money moved: the payment no longer counts against the limit
        feeds.payment(home, "not_paid", maya.name, seller, chosen.price_msat, inv.payment_hash, rail.SEALED)
        maya.payment_failed(deal.deal_id, check["check_id"], rail=deal.rail)
        report_rules(maya, deal, check)
        raise
    feeds.payment(home, "paid" if payment.status == "succeeded" else "sent", maya.name, seller, chosen.price_msat,
                  payment.reference, rail.SEALED)
    pay(home, maya, deal, check, payment.reference, simulated=simulated)
    report_rules(maya, deal, check)
    return deal, payment


def take_delivery(home: Path, maya: pt.Party, deal: Deal, refresh: bool = True) -> str | None:
    """Keep the seller's payee leg and its delivery record once both are on the stage, and return what the delivery
    record says it shipped; None while either is missing. Each file is kept once, so the payment tool and Maya's agent
    (:func:`pick_up_deliveries`) can both call it."""
    seen = [n["statement"]["observed"] for n in maya.notes(flow.DELIVERED_SEEN) if n["statement"]["deal_id"] == deal.deal_id]
    if seen:
        return seen[0]
    files = {k: wire.path(home, deal.me, deal.deal_id, k) for k in ("received", "act")}
    if refresh and not all(f.is_file() for f in files.values()):
        link.refresh(maya.name, [deal.seller])  # what the seller has for Maya, fetched into her inbox
    if not all(f.is_file() for f in files.values()):
        return None
    for kind, f in files.items():
        mark = maya.dir / "handled" / f"{deal.deal_id}.{kind}"
        if not mark.exists():
            maya.receive(f)
            mark.parent.mkdir(exist_ok=True)
            mark.touch()
    observed = _observed(json.loads(files["act"].read_text()))
    maya.note(flow.DELIVERED_SEEN, {"deal_id": deal.deal_id, "observed": observed})
    return observed


def await_delivery(home: Path, maya: pt.Party, deal: Deal, seconds: float = flow.WAIT_S) -> str:
    """Wait for the seller's payee leg and its delivery record (:func:`take_delivery`); refused after ``seconds``, and
    Maya's agent picks the delivery up when it comes (:func:`pick_up_deliveries`)."""
    stop = time.monotonic() + seconds
    while True:
        observed = take_delivery(home, maya, deal)
        if observed is not None:
            return observed
        if time.monotonic() >= stop:
            raise pt.Refused(f"{label(deal.seller)} has not recorded the payment and the delivery yet "
                             f"({label(deal.seller)}'s window may be closed). The payment is recorded on your side; this window shows the delivery when it comes")
        time.sleep(0.5)


def agreed_deals(maya: pt.Party, deals: Sequence) -> list:
    """Of Maya's ``deals``, those the seller agreed to: her own book holds the deal (``deal list`` names its log). A book
    opens with her agreement, which ``deal agree`` seals only after it accepted the seller's (#974), so an agreement file
    that arrived and was refused, a decline, or an offer withdrawn unanswered is no agreement. These are the deals that
    tie a seller's name to a key, for her chat and her received card page."""
    if not deals:
        return []
    held = {d["deal_id"] for d in maya.deals() if d.get("log_id")}
    return [d for d in deals if d.deal_id in held]


def has_deal_with(maya: pt.Party, seller: str, seller_key: str) -> bool:
    """Whether Maya has a deal this seller agreed, under the key it is listed with now: a hosted seller replaced at its limit
    is a new key with fresh records, so her deal with the one before is not on its card (evidencebook-skills#693)."""
    return bool(agreed_deals(maya, [d for d in deals_from_notes(maya) if d.seller == seller and d.seller_key == seller_key]))


def paid(home: Path, deal: Deal) -> bool:
    """Whether Maya handed the seller her payer leg for this deal."""
    return link.sent(home, deal.me, deal.seller, deal.deal_id, "paid")


def pick_up_deliveries(home: Path, maya: pt.Party, say: Callable[[str], None], refresh: bool = True) -> list[str]:
    """For each of Maya's paid deals whose delivery the payment tool did not see (the seller's window was closed, say):
    take the delivery once it is on the stage and say what was shipped. Nothing is sent in Maya's name
    (:func:`after_delivery`; her own yes does that, F10). Returns the deals picked up now. ``refresh``: ask the sellers first,
    for each deal, as :func:`take_delivery` does by default; the window's loop passes ``refresh=False``: it has just refreshed the
    sellers it awaits, and a hosted seller it is no longer waiting on is not called at all (one deal_list per paid deal per cycle was the
    tester's ~70 requests a minute)."""
    done = []
    for deal in deals_from_notes(maya):
        if not paid(home, deal) or any(n["statement"]["deal_id"] == deal.deal_id for n in maya.notes(flow.DELIVERED_SEEN)):
            continue
        observed = take_delivery(home, maya, deal) if refresh else take_delivery(home, maya, deal, refresh=False)
        if observed is None:
            continue
        done.append(deal.deal_id)
        what = shipped(observed)
        say(screens.delivered_line(label(deal.seller), what))
        say(after_delivery(deal.seller, what, link.hosted(deal.me, deal.seller)))
    return done


def _observed(doc: Any) -> str:
    """The ``observed`` token of a perform record file (the record travels whole; its payload says what was seen)."""
    found = []

    def walk(o: Any) -> None:
        if isinstance(o, dict):
            if "observed" in o and isinstance(o["observed"], str):
                found.append(o["observed"])
            for v in o.values():
                walk(v)
        elif isinstance(o, list):
            for v in o:
                walk(v)
        elif isinstance(o, str) and len(o) > 40:
            import base64
            try:
                walk(json.loads(base64.b64decode(o + "==")))
            except Exception:
                pass
    walk(doc)
    return found[0] if found else ""


def shipped(observed: str) -> str:
    """The delivery record's token in words: ``partial:badges_150_of_200`` is "150 of 200 badges"."""
    tail = observed.split(":", 1)[-1]
    parts = tail.split("_")
    if len(parts) == 4 and parts[2] == "of":
        return f"{parts[1]} of {parts[3]} {parts[0]}"
    return observed


#: Maya's own note that she said she received a deal's delivery, so her statement is sealed once.
RECEIVED_SAID = "ard_received_said"


def after_delivery(seller: str, what: str, hosted: bool = False) -> str:
    """What Maya is told once a delivery arrives. Nothing is said in her name here: whether she received what she paid
    for is her own answer (run finding F10, evidencebook-skills#304). With a hosted seller she is also told where the deal
    stands and what the guest run does not include (:data:`screens.HOSTED_AFTER_DEAL`)."""
    if what.startswith("200 of 200"):
        text = (f"Nothing has been sent in your name. If you received it, you can say so, and {label(seller)} gets "
                "your statement that you received what you paid for.")
    elif hosted:
        text = "You ordered 200 badges."  # a hosted seller takes no dispute: offering one, then saying there are none, contradicted itself
    else:
        text = "You ordered 200 badges. If fewer arrived, you can dispute the delivery."
    return f"{text} {screens.HOSTED_AFTER_DEAL}" if hosted else text


def received_said(maya: pt.Party, deal: Deal) -> bool:
    return any(n["statement"]["deal_id"] == deal.deal_id for n in maya.notes(RECEIVED_SAID))


def disputed(maya: pt.Party, deal: Deal) -> bool:
    """Whether Maya disputed this deal's delivery (:func:`dispute` notes it): her statement then says it was not met."""
    return any(n["statement"]["deal_id"] == deal.deal_id for n in maya.notes(flow.CASE))


def to_confirm(maya: pt.Party, deals: list[Deal]) -> list[Deal]:
    """Of these deals with one seller, those whose receipt Maya can still confirm: not yet said, not disputed."""
    return [d for d in deals if not received_said(maya, d) and not disputed(maya, d)]


def confirm_by_question(home: Path, maya: pt.Party, deal: Deal, seller_label: str, ask: Callable[[str], bool],
                        say: Callable[[str], None]) -> bool:
    """The run script's own receipt step: ask Maya, and only her yes sends her statement. True when it was sent."""
    if not ask(f"Did you receive what you paid for from {seller_label}? Choosing yes sends {seller_label} your "
               "statement that you received it."):
        say("Nothing was sent in your name.")
        return False
    close_received(home, maya, deal)
    say("Your statement sent: you received what you paid for.")
    return True


def close_received(home: Path, maya: pt.Party, deal: Deal) -> None:
    """Maya said she got what she paid for: her statement that both rows were met, handed to the seller. Called only
    after her own yes (desktop_server.ard_confirm_received's dialog, or the run script's question), never on a
    delivery's arrival."""
    if received_said(maya, deal):
        return
    if disputed(maya, deal):
        raise pt.Refused("You disputed this delivery: your dispute stands, and nothing was sent")
    link.send(home, maya.name, deal.seller, deal.deal_id, "statement",
              maya.statement(deal.deal_id, {pt.PAID: "met", pt.DELIVERED: "met"}))
    maya.note(RECEIVED_SAID, {"deal_id": deal.deal_id})


def dispute(home: Path, maya: pt.Party, deal: Deal) -> dict:
    """Maya disputes the delivery: her statement that it was not met, then ``deal dispute``; the dispute goes to the
    seller and to the adjudicator the agreement names, which then asks each side for its books."""
    hosted = link.hosted(deal.me, deal.seller)
    if hosted and not adj.public_url():  # no adjudicator the hosted seller can reach: the guest run ends at the deal
        raise pt.Refused(screens.HOSTED_NO_DISPUTE)
    # the delivery row is what she disputes; she says the payment was met only when her payer leg reached the seller,
    # never for a deal whose payment did not go through
    rows = {pt.DELIVERED: "not_met", **({pt.PAID: "met"} if paid(home, deal) else {})}
    link.send(home, maya.name, deal.seller, deal.deal_id, "statement", maya.statement(deal.deal_id, rows))
    d = maya.dispute(deal.deal_id, pt.DELIVERED)
    link.send(home, maya.name, deal.seller, deal.deal_id, "dispute", d["file"])
    if hosted:
        adj.name_parties(home, deal.deal_id, deal.me, deal.seller, maya.key_id, deal.seller_key)
    adj.send_dispute(home, Path(d["file"]), deal.deal_id, buyer=deal.me, seller=deal.seller)
    maya.note(flow.CASE, {"deal_id": deal.deal_id})
    return d


def seller_statements(home: Path, maya: pt.Party, sellers: list[str] | None = None) -> None:
    """Keep any statement or naming statement a seller sent. ``sellers``: whom to ask first (default: every seller); a hosted
    seller is a billed Cloud Run service that scales to zero only while nobody calls it, so the window asks it only while a deal
    with it is open (:func:`hosted_sellers_awaited`)."""
    link.refresh(maya.name, list(SELLERS) if sellers is None else sellers)
    for kind in ("statement", "named"):
        for deal_id, f in wire.pending(home, maya.name, kind):
            mark = maya.dir / "handled" / f"{deal_id}.{kind}"
            if not mark.exists():
                maya.receive(f)
                mark.parent.mkdir(exist_ok=True)
                mark.touch()


#: How long a hosted seller is still asked, after its deal's delivery was seen, for what it sends last (its statement, a ruling).
HOSTED_GRACE_S = 180.0
#: A hosted seller is asked at most this often by the window's loop. One ask is one MCP tool call, which is THREE HTTP requests to the seller
#: (initialize, the initialized notification, the call: the tester's bursts of 3 about 0.1 s apart), and a delivery arrives within seconds while the
#: payment tool itself waits for it; the loop only picks up a late one. 15 s is 4 asks, 12 requests, a minute (3 s was 20 asks, 60 requests).
HOSTED_POLL_S = 15.0
#: The longest a window waits on a hosted deal that has no delivery yet: a deal that stalled (a buyer who never paid) must not keep
#: the seller's instance awake for ever. A window reopened later asks again for as long.
HOSTED_OPEN_MAX_S = 1800.0


def hosted_sellers_awaited(maya: pt.Party, finished_at: dict[str, float], now: float) -> list[str]:
    """The sellers the window's background loop should ask now: every on-your-Mac seller (it costs nothing), and a HOSTED seller
    only while Maya has a deal with it that is open (no delivery seen yet) or whose delivery was seen less than
    :data:`HOSTED_GRACE_S` ago. A guest who walks away with a window open then no longer keeps the sellers' Cloud Run instances
    awake (an idle window called each of them every 3 s). ``finished_at`` remembers when each deal's delivery was first seen."""
    seen = {n["statement"]["deal_id"] for n in maya.notes(flow.DELIVERED_SEEN)}
    withdrawn = {n["statement"]["deal_id"] for n in maya.notes(DEAL_WITHDRAWN)}
    waited = set()
    for deal in deals_from_notes(maya):
        if deal.deal_id in withdrawn:
            continue
        if deal.deal_id in seen:
            finished_at.setdefault(deal.deal_id, now)
            if now - finished_at[deal.deal_id] < HOSTED_GRACE_S:
                waited.add(deal.seller)
        else:
            first = finished_at.setdefault(("open", deal.deal_id), now)
            if now - first < HOSTED_OPEN_MAX_S:
                waited.add(deal.seller)
    # a file still queued for a seller (Maya's statement sent while it was down) is flushed by the same refresh: that seller is asked too
    return [s for s in SELLERS if not link.hosted(maya.name, s) or s in waited or link.queued(maya.name, s)]


def sellers_due(me: str, sellers: list[str], polled_at: dict[str, float], now: float) -> list[str]:
    """Of ``sellers`` (:func:`hosted_sellers_awaited`), those to ask now: every on-your-Mac seller each cycle, a hosted one only when
    :data:`HOSTED_POLL_S` has passed since it was last asked (``polled_at`` remembers when)."""
    due = []
    for s in sellers:
        if link.hosted(me, s):
            if now - polled_at.get(s, float("-inf")) < HOSTED_POLL_S:
                continue
            polled_at[s] = now
        due.append(s)
    return due


def sellers_label(key: str, commitments: dict[str, dict]) -> str:
    return next((SELLERS[n]["label"] for n, c in commitments.items() if c.get("key_id") == key), key[:8] + "…")
