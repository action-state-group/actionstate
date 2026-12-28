# SPDX-License-Identifier: Apache-2.0
"""A seller's offer-terms file and the decisions made from it (scenario B, evidencebook#1818; design note
``docs/skills/design/ard-buyer-seller-skills.md`` §3.3 step 3a).

The file is the seller owner's own: Markdown a person reads, whose one fenced ``yaml`` block names the seller's
negotiation pack (``packs/<name>``, actionstate#2167). The pack holds what the seller reads from a buyer's History card,
the terms each kind of buyer record gets, the bounds the seller never passes, and how it agrees off its listing inside
them. Every decision is capsule-engine's (``negotiation evaluate``): this module asks and never decides.

The card is ``standard_history/6`` (evidencebook spec/standard-history-v0.md §15), which carries deals as buyer
(``roles.bought``), disputes decided against the holder (``disputes.raised`` and ``disputes.received``,
``by_outcome.against``) and returns by kind (``returns.used_both``, spec §15.1). It has no purchases-at-list-terms vs
negotiated count (dropped, Steven 2026-12-15, evidencebook#1916), and this file names only what the card has.
"""
from __future__ import annotations

import hashlib
import json
import os
import re
import subprocess
from dataclasses import dataclass, field
from pathlib import Path

import _paths

#: The terms a counter may ask to change, each with the direction that favours the buyer, so a bound reads one way:
#: ``min`` for a term the buyer wants lower (price, delivery days), ``max`` for one it wants higher (warranty days, the
#: battery minimum, return days).
TERMS = {"price_msat": "min", "delivery_days": "min", "warranty_days": "max", "battery_min_pct": "max",
         "return_days": "max"}
#: The terms a pack may give per buyer: never the price or anything else the listing states.
PER_BUYER_TERMS = ("return_days", "restocking_fee_pct")
YAML_BLOCK = re.compile(r"^```yaml\n(.*?)^```$", re.M | re.S)
#: Where a pack a terms file names lives.
PACKS = _paths.ROOT / "packs"


class TermsError(ValueError):
    """A terms file or pack this module refuses: the seller then offers its listing only."""


@dataclass(frozen=True)
class Bounds:
    """One product's hard bounds: for each term, the furthest the seller goes toward the buyer."""
    product: str
    limits: dict[str, int]


@dataclass(frozen=True)
class OfferTerms:
    seller: str
    digest: str  # sha256 of the file's bytes: what the owner approved and what each auto-agreement cites
    reads: tuple[str, ...]
    per_buyer: dict[str, dict[str, int]]
    bounds: dict[str, Bounds]
    max_rounds: int
    auto_agree: dict[str, int] | None  # the buyer-record conditions for standing approval; None: no standing approval
    confirm_with_owner: bool
    beyond_bounds: str  # "decline", or "counter" at the file's counter_at
    never_changes: tuple[str, ...]
    used_returns_rule: dict | None = None  # {min, months, return_days}: the used-returns rule; None: no such rule
    counter_at: dict = field(default_factory=dict)
    pack: Path = Path()  # the compiled pack-definition.json
    pack_id: str = ""


def _engine(args: list[str], stdin: str | None = None) -> dict:
    """capsule-engine's JSON answer to ``negotiation`` ``args``; :class:`TermsError` on any refusal."""
    exe = os.environ.get("CAPSULE_ENGINE")
    if not exe:
        raise TermsError("set CAPSULE_ENGINE to a capsule-engine binary")
    try:
        run = subprocess.run([exe, "negotiation", *args], input=stdin, capture_output=True, text=True, timeout=30)
        if run.returncode:
            raise TermsError(f"capsule-engine refused: {(run.stderr or run.stdout).strip()[:300]}")
        answer = json.loads(run.stdout)
        if not isinstance(answer, dict):
            raise TermsError("capsule-engine did not answer with an object")
        return answer
    except (OSError, subprocess.TimeoutExpired, ValueError) as exc:  # ValueError: not JSON, or not UTF-8
        raise TermsError(f"capsule-engine did not answer: {exc}") from None


def load_pack(path: Path) -> OfferTerms:
    """The terms of a compiled negotiation pack, as capsule-engine reads it; its digest is the pack's."""
    checked = _engine(["validate", "--pack", str(path)])
    try:
        raw = Path(path).read_bytes()
        if not isinstance(checked.get("pack_id"), str):
            raise TermsError(f"{path}: capsule-engine named no pack")
        digest = hashlib.sha256(raw).hexdigest()
        if digest != checked["definition_digest"]:  # what is shown to the owner is what the engine checked
            raise TermsError(f"{path}: the pack changed while it was read")
        d = json.loads(raw)
        return OfferTerms(
            seller=d["seller"], digest=digest, reads=tuple(d["reads_from_buyer_card"]),
            per_buyer=d["per_buyer"], bounds={p: Bounds(p, v) for p, v in d["bounds"].items()},
            max_rounds=d["max_rounds"], auto_agree=d.get("auto_agree"),
            confirm_with_owner=d["confirm_with_owner"] == "always", beyond_bounds=d["beyond_bounds"],
            never_changes=tuple(d["never_changes"]), used_returns_rule=d.get("used_returns_rule"),
            counter_at=d.get("counter_at", {}), pack=Path(path), pack_id=checked["pack_id"])
    except (OSError, ValueError, KeyError, TypeError, AttributeError) as exc:
        raise TermsError(f"{path}: cannot read it: {exc}") from None


def load(path: Path) -> OfferTerms:
    """The terms the file at ``path`` names: its one ``yaml`` block is the line ``pack: <name>``."""
    try:
        blocks = YAML_BLOCK.findall(Path(path).read_text())
    except (OSError, UnicodeDecodeError) as exc:
        raise TermsError(f"{path}: cannot read it: {exc}") from None
    named = re.fullmatch(r"pack: ([a-z0-9-]+)\n", blocks[0]) if len(blocks) == 1 else None
    if not named:
        raise TermsError(f"{path}: needs exactly one ```yaml block, `pack: <name>`")
    return load_pack(PACKS / named[1] / "compiled" / "pack-definition.json")


# -- the buyer's card ---------------------------------------------------------------------------------------------

@dataclass(frozen=True)
class BuyerRecord:
    """What a seller read from a buyer's card: ``state`` is ``verified`` (the card was read and checked), ``unavailable``
    (no card came back) or ``invalid`` (a card came back and did not check). Counts only for a verified card."""
    state: str
    deals: int = 0
    bought: int = 0
    disputes_lost: int = 0
    used_returns: int = 0  # returns.used_both: returns both sides recorded, as used, in the card's window

    @property
    def kind(self) -> str:
        """The per-buyer case: a card with no counted deal is ``no_record``, never clean, and so is no card or one that
        did not check (Sherlock2, 2026-12-15: not refused for that alone)."""
        if self.state != "verified" or self.deals == 0:
            return "no_record"
        return "any_dispute_lost" if self.disputes_lost else "clean_record"


def record_of(card: dict | None, state: str) -> BuyerRecord:
    """The counts a seller reads from a ``standard_history/6`` card it verified. Disputes lost are those decided against
    the holder, raised or received (spec §5.4)."""
    if state != "verified":
        return BuyerRecord(state)
    if not isinstance(card, dict):
        raise TermsError("a verified card must be a card")
    try:
        deals, bought = card["roles"]["of"], card["roles"]["bought"]
        lost = sum(card["disputes"][side]["by_outcome"]["against"] for side in ("raised", "received"))
    except (KeyError, TypeError):
        raise TermsError("the card has no roles or disputes counts") from None
    if not all(type(v) is int and v >= 0 for v in (deals, bought, lost)):
        raise TermsError("the card's counts are not whole numbers")
    try:  # /6 only: an older card has no returns tally, so no used returns are counted
        used = card.get("returns", {}).get("used_both", 0)
    except AttributeError:
        raise TermsError("the card's returns is not a tally") from None
    if type(used) is not int or used < 0:
        raise TermsError("the card's counts are not whole numbers")
    return BuyerRecord("verified", deals, bought, lost, used)


def rows_read(t: OfferTerms, r: BuyerRecord) -> list[tuple[str, int]]:
    """The card rows this seller relies on, in its file's order, for the owner's dialog and the seller's line."""
    return [(name, getattr(r, name)) for name in t.reads] if r.state == "verified" else []


def _counts(v) -> bool:
    return isinstance(v, dict) and all(type(n) is int for n in v.values())


def _whole_terms(action: str, terms: dict, counter: bool, standing: dict, asked: dict) -> bool:
    """A decline carries the standing offer; anything agreed or asked of the owner carries every term, and, unless it
    is the seller's own counter, exactly the standing offer with the buyer's ask."""
    if action == "decline":
        return terms == standing
    wanted = {**standing, **asked}
    return set(terms) == set(wanted) and (counter or terms == wanted)


def _evaluate(t: OfferTerms, kind: str, r: BuyerRecord, sealed_digest: str | None, mandate_ok: bool,
              months: int | None = None, **more) -> dict:
    """One question to the pack ``t``, pinned to the digest it was loaded with: a pack changed since answers nothing.
    An answer that is not whole, or not about this pack, is refused."""
    card = {"state": r.state, "deals": r.deals, "bought": r.bought, "disputes_lost": r.disputes_lost,
            "used_returns": r.used_returns, "months": months or 0}
    doc = {"kind": kind, "card": card, "mandate_ok": mandate_ok, "sealed_digest": sealed_digest or "", **more}
    a = _engine(["evaluate", "--pack", str(t.pack), "--pack-id", t.pack_id, "--digest", t.digest], json.dumps(doc))
    whole = a.get("kind") == kind and a.get("definition_digest") == t.digest
    sealed = sealed_digest == t.digest
    if kind == "offer":
        given = a.get("per_buyer", False)
        whole = (whole and type(a.get("needs_owner")) is bool and type(a.get("used_returns_rule")) is bool
                 and (given is None or (sealed and mandate_ok and _counts(given) and set(given) <= set(PER_BUYER_TERMS)
                                        and a.get("cites") == t.digest)))
    else:
        action, terms = a.get("action"), a.get("terms")
        whole = (whole and action in ("agree", "ask_owner", "decline") and _counts(terms)
                 and _whole_terms(action, terms, a.get("counter"), more["standing"], more["asked"])
                 and isinstance(a.get("reason"), str) and type(a.get("counter")) is bool
                 and (action == "decline" or mandate_ok)
                 and (not a.get("counter") or action == "ask_owner")  # only the owner can send the seller's own counter
                 and (action != "agree" or (sealed and t.auto_agree is not None and a.get("cites") == t.digest))
                 and (action != "ask_owner" or t.confirm_with_owner))
    if not whole:
        raise TermsError("capsule-engine's answer is not one for this pack")
    return a


def per_buyer_offer(t: OfferTerms, r: BuyerRecord, sealed_digest: str | None, mandate_ok: bool,
                    months: int | None = None) -> dict:
    """The pack's one answer for an opening offer: ``per_buyer`` (None: the listing only), ``needs_owner`` and
    ``used_returns_rule``. Anything the engine cannot answer is the listing."""
    try:
        return _evaluate(t, "offer", r, sealed_digest, mandate_ok, months)
    except TermsError:
        return {"per_buyer": None, "needs_owner": True, "used_returns_rule": False}


def standing_line(r: BuyerRecord, months: int) -> str:
    """The line a seller's standing approval states for this buyer: the deals as buyer on record in the card's window,
    paid or not (``roles.bought`` counts agreed deals, unfinished ones and ones the buyer alone recorded; #3717), never
    "completed", "confirmed" or "at list terms" (Sherlock2, 2026-12-15). Disputes are said only when a verified card
    worked them out, and lost ones are counted. ``months`` is the card's window; 0 for an all-time card, which names
    none."""
    window = f" in the last {months} months" if months else ""
    line = f"{r.bought} {'deal' if r.bought == 1 else 'deals'} as buyer on record{window}, paid or not"
    if r.state != "verified":
        return line
    lost = f"{r.disputes_lost} dispute{'' if r.disputes_lost == 1 else 's'} lost" if r.disputes_lost else "no disputes lost"
    return f"{line}, {lost}"


# -- a counter ----------------------------------------------------------------------------------------------------

@dataclass(frozen=True)
class Decision:
    """What the seller does with a counter: ``agree`` (standing approval: ``cites`` is the terms digest), ``ask_owner``
    (a dialog; ``terms`` is what a yes agrees to or counters with), ``counter`` (sent only after the owner's yes, so this
    is always reached through ``ask_owner``) or ``decline`` (its last offer stands). ``reason`` is said in plain words."""
    action: str
    terms: dict[str, int]
    reason: str
    cites: str = ""
    counter: bool = False  # True when ``terms`` differ from the buyer's ask: the seller's own counter at its ``counter_at``


def _better(term: str, a: int, b: int) -> int:
    """The one of ``a`` and ``b`` that favours the buyer."""
    return min(a, b) if TERMS[term] == "min" else max(a, b)


def worse_for_buyer(terms: dict[str, int], standing: dict[str, int]) -> bool:
    """Whether any of ``terms`` favours the buyer less than the same term of ``standing``."""
    return any(k in standing and _better(k, v, standing[k]) != v for k, v in terms.items() if k in TERMS)


def decide_counter(t: OfferTerms, r: BuyerRecord, product: str, standing: dict[str, int], asked: dict[str, int],
                   rounds: int, sealed_digest: str | None, mandate_ok: bool) -> Decision:
    """The pack's answer to a buyer's counter ``asked`` against the standing offer ``standing`` (design note §3.3 step
    3a). ``rounds`` counts the counters already answered; ``sealed_digest`` is the pack digest the owner approved and
    sealed (None when none is); ``mandate_ok`` the buyer's signed yes that the order is within its person's mandate.
    Anything the engine cannot answer is a decline."""
    try:
        d = _evaluate(t, "counter", r, sealed_digest, mandate_ok, product=product, standing=standing, asked=asked,
                      rounds=rounds)
        return Decision(d["action"], d["terms"], d["reason"], cites=d.get("cites", ""), counter=d["counter"])
    except TermsError as exc:
        return Decision("decline", standing, f"the negotiation pack could not be asked: {exc}")
