# SPDX-License-Identifier: Apache-2.0
"""A seller's offer-terms file and the decisions made from it (scenario B, evidencebook#1818; design note
``docs/skills/design/ard-buyer-seller-skills.md`` §3.3 step 3a).

The file is the seller owner's own: Markdown a person reads, with exactly one fenced ``yaml`` block that this module reads.
It says what the seller reads from a buyer's History card, the terms each kind of buyer record gets, the hard bounds the
seller never passes, and how it agrees off its listing inside them: by standing approval (``auto_agree``, Tallbrook) or by
asking its owner (``confirm_with_owner: always``, Sparrow). Everything here is a pure function of the file, the buyer's
verified card and the terms asked: no process, no file written, so each rule has a unit test.

The card is ``standard_history/6`` (evidencebook spec/standard-history-v0.md §15), which carries purchases
(``roles.bought``), disputes decided against the holder (``disputes.raised`` and ``disputes.received``,
``by_outcome.against``) and returns by kind (``returns.used_both``, spec §15.1). It has no purchases-at-list-terms vs
negotiated count (dropped, Steven 2026-12-15, evidencebook#1916), and this file names only what the card has.
"""
from __future__ import annotations

import hashlib
import re
from dataclasses import dataclass, field
from pathlib import Path

import yaml

#: The terms a counter may ask to change, each with the direction that favours the buyer, so a bound reads one way:
#: ``min`` for a term the buyer wants lower (price, delivery days), ``max`` for one it wants higher (warranty days, the
#: battery minimum, return days).
TERMS = {"price_msat": "min", "delivery_days": "min", "warranty_days": "max", "battery_min_pct": "max",
         "return_days": "max"}
#: What a terms file may read from a buyer's card: the counts ``standard_history/6`` carries.
CARD_ROWS = ("deals", "bought", "disputes_lost", "used_returns")
#: The kinds of buyer record a file gives terms for. A buyer with no card, or one that did not check, is ``no_record``.
RECORDS = ("no_record", "clean_record", "any_dispute_lost")
PER_BUYER_TERMS = ("return_days", "restocking_fee_pct")
#: What a counter can never change (design note §3.3 step 3a, "the terms it never changes").
FIXED = ("currency", "rail", "adjudicator")
YAML_BLOCK = re.compile(r"^```yaml\n(.*?)^```$", re.M | re.S)


class TermsError(ValueError):
    """A terms file this module refuses: the seller then offers its listing only."""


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
    #: {product: {term: value}}: what the seller counters with when a buyer asks past that term's limit, set by the
    #: owner short of the limit, so a counter never states the limit (actionstate#2167).
    counter_at: dict[str, dict[str, int]] = field(default_factory=dict)


def _int(v, what: str, low: int = 0) -> int:
    if type(v) is not int or v < low:
        raise TermsError(f"{what} must be a whole number of at least {low}")
    return v


def _keys(d, allowed: set[str], required: set[str], what: str) -> dict:
    if not isinstance(d, dict):
        raise TermsError(f"{what} must be a mapping")
    if extra := set(d) - allowed:
        raise TermsError(f"{what} has unknown keys: {', '.join(sorted(extra))}")
    if missing := required - set(d):
        raise TermsError(f"{what} is missing: {', '.join(sorted(missing))}")
    return d


def parse(raw: bytes, where: str = "the terms file") -> OfferTerms:
    """The terms in ``raw`` (a file's bytes), refused unless its one ``yaml`` block has every member, no other, and each
    of the right type."""
    text = raw.decode("utf-8")
    blocks = YAML_BLOCK.findall(text)
    if len(blocks) != 1:
        raise TermsError(f"{where}: needs exactly one ```yaml block, found {len(blocks)}")
    try:
        d = yaml.safe_load(blocks[0])
    except yaml.YAMLError as exc:
        raise TermsError(f"{where}: its yaml block does not read: {exc}") from None
    top = {"seller", "reads_from_buyer_card", "per_buyer", "bounds", "max_rounds", "auto_agree", "confirm_with_owner",
           "beyond_bounds", "never_changes", "used_returns_rule", "counter_at"}
    _keys(d, top, top - {"auto_agree", "used_returns_rule", "counter_at"}, where)
    if not isinstance(d["seller"], str) or not re.fullmatch(r"[a-z][a-z0-9-]*", d["seller"]):
        raise TermsError(f"{where}: seller must be a name (a-z, 0-9, -)")
    reads = d["reads_from_buyer_card"]
    if not isinstance(reads, list) or not reads or any(r not in CARD_ROWS for r in reads) or len(set(reads)) != len(reads):
        raise TermsError(f"{where}: reads_from_buyer_card lists some of {', '.join(CARD_ROWS)}, each once")
    per_buyer = {}
    for kind, terms in _keys(d["per_buyer"], set(RECORDS), set(RECORDS), f"{where}: per_buyer").items():
        per_buyer[kind] = {k: _int(v, f"{where}: per_buyer.{kind}.{k}")
                           for k, v in _keys(terms, set(PER_BUYER_TERMS), {"return_days"}, f"{where}: per_buyer.{kind}").items()}
    bounds = {}
    if not isinstance(d["bounds"], dict) or not d["bounds"]:
        raise TermsError(f"{where}: bounds names at least one product")
    for product, limits in d["bounds"].items():
        if not isinstance(product, str) or not re.fullmatch(r"[a-z0-9-]+", product):
            raise TermsError(f"{where}: bounds: {product!r} is not a product id")
        _keys(limits, set(TERMS), set(), f"{where}: bounds.{product}")
        if not limits:
            raise TermsError(f"{where}: bounds.{product} bounds no term")
        bounds[product] = Bounds(product, {k: _int(v, f"{where}: bounds.{product}.{k}") for k, v in limits.items()})
    counter_at = {}
    for product, values in _keys(d.get("counter_at", {}), set(bounds), set(), f"{where}: counter_at").items():
        limits = bounds[product].limits
        counter_at[product] = {}
        for k, v in _keys(values, set(limits), set(), f"{where}: counter_at.{product}").items():
            v = _int(v, f"{where}: counter_at.{product}.{k}")
            if v == limits[k] or not _within(k, v, limits[k]):
                raise TermsError(f"{where}: counter_at.{product}.{k} must stop short of its bound, never at or past it")
            counter_at[product][k] = v
    auto = d.get("auto_agree")
    if auto is not None:
        auto = {k: _int(v, f"{where}: auto_agree.{k}")
                for k, v in _keys(auto, {"bought_min", "disputes_lost_max"}, {"bought_min", "disputes_lost_max"},
                                  f"{where}: auto_agree").items()}
        if "bought" not in reads or "disputes_lost" not in reads:
            raise TermsError(f"{where}: auto_agree reads bought and disputes_lost, so reads_from_buyer_card lists both")
    rule = d.get("used_returns_rule")
    if rule is not None:
        rule = {k: _int(v, f"{where}: used_returns_rule.{k}", 1 if k != "return_days" else 0)
                for k, v in _keys(rule, {"min", "months", "return_days"}, {"min", "months", "return_days"},
                                  f"{where}: used_returns_rule").items()}
        if "used_returns" not in reads:
            raise TermsError(f"{where}: used_returns_rule reads used_returns, so reads_from_buyer_card lists it")
    if d["confirm_with_owner"] not in ("always", "never"):
        raise TermsError(f"{where}: confirm_with_owner is always or never")
    if d["beyond_bounds"] not in ("decline", "counter"):
        raise TermsError(f"{where}: beyond_bounds is decline or counter")
    never = d["never_changes"]
    if not isinstance(never, list) or set(never) != set(FIXED) or len(never) != len(FIXED):
        raise TermsError(f"{where}: never_changes lists {', '.join(FIXED)}")
    return OfferTerms(seller=d["seller"], digest=hashlib.sha256(raw).hexdigest(), reads=tuple(reads), per_buyer=per_buyer,
                      bounds=bounds, max_rounds=_int(d["max_rounds"], f"{where}: max_rounds", 1), auto_agree=auto,
                      confirm_with_owner=d["confirm_with_owner"] == "always", beyond_bounds=d["beyond_bounds"],
                      never_changes=tuple(never), used_returns_rule=rule,
                      counter_at=counter_at)


def load(path: Path) -> OfferTerms:
    try:
        raw = path.read_bytes()
    except OSError as exc:
        raise TermsError(f"{path}: cannot read it: {exc}") from None
    return parse(raw, str(path))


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


def per_buyer_terms(t: OfferTerms, r: BuyerRecord, sealed_digest: str | None, mandate_ok: bool,
                    months: int | None = None) -> dict[str, int] | None:
    """The per-buyer terms for this record, or None, when the seller offers its listing only: a card that was not
    verified, no current mandate yes from the buyer, or a terms file that is not the one its owner signed and sealed
    (per-buyer terms are terms off the listing, design note §3.3 step 3a)."""
    if r.kind not in t.per_buyer or not mandate_ok or sealed_digest != t.digest:
        return None
    terms = dict(t.per_buyer[r.kind])
    if used_returns_apply(t, r, months):
        terms["return_days"] = t.used_returns_rule["return_days"]
    return terms


def used_returns_apply(t: OfferTerms, r: BuyerRecord, months: int | None) -> bool:
    """Whether the file's used-returns rule covers this buyer: the card verified, its window is the rule's (the rule
    says "in the last N months", so a card of another window is not read as that), and ``used_returns`` is at least the
    rule's minimum. Returns themselves stay free: only returns both sides recorded as used count."""
    u = t.used_returns_rule
    return u is not None and r.state == "verified" and months == u["months"] and r.used_returns >= u["min"]


def standing_covers(t: OfferTerms, r: BuyerRecord) -> bool:
    """Whether the file's standing approval covers this buyer: the file has ``auto_agree`` and the verified record
    meets every one of its conditions (design note §3.3 step 3a)."""
    return (t.auto_agree is not None and r.state == "verified" and r.bought >= t.auto_agree["bought_min"]
            and r.disputes_lost <= t.auto_agree["disputes_lost_max"])


def per_buyer_needs_owner(t: OfferTerms) -> bool:
    """Whether the seller's opening offer needs the owner's yes to carry the per-buyer terms: in a file with
    ``auto_agree`` they are standing approval for every buyer record (Sherlock2, 2026-12-15, evidencebook#1818 issuecomment-7739995283; the offer
    shows them, the card rows behind them and the digest); in any other file they are off-listing terms like a counter.
    Agreeing to a buyer's counter is :func:`standing_covers`'s, not this."""
    return t.auto_agree is None


def standing_line(r: BuyerRecord, months: int) -> str:
    """The line a seller's standing approval states for this buyer: purchases on record in the card's window, never
    "completed", "confirmed" or "at list terms" (Sherlock2, 2026-12-15: ``roles.bought`` counts unfinished purchases and
    ones the buyer alone recorded). ``months`` is the card's window."""
    return f"{r.bought} purchases on record in the last {months} months, no disputes lost"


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


def _within(term: str, value: int, bound: int) -> bool:
    return value >= bound if TERMS[term] == "min" else value <= bound


def _better(term: str, a: int, b: int) -> int:
    """The one of ``a`` and ``b`` that favours the buyer."""
    return min(a, b) if TERMS[term] == "min" else max(a, b)


def worse_for_buyer(terms: dict[str, int], standing: dict[str, int]) -> bool:
    """Whether any of ``terms`` favours the buyer less than the same term of ``standing``."""
    return any(k in standing and _better(k, v, standing[k]) != v for k, v in terms.items() if k in TERMS)


def decide_counter(t: OfferTerms, r: BuyerRecord, product: str, standing: dict[str, int], asked: dict[str, int],
                   rounds: int, sealed_digest: str | None, mandate_ok: bool) -> Decision:
    """The seller's answer to a buyer's counter ``asked`` against its standing offer ``standing`` (design note §3.3 step
    3a). ``rounds`` counts the counters already answered in this negotiation; ``sealed_digest`` is the terms digest the
    owner approved and sealed (None when none is); ``mandate_ok`` the buyer's signed yes that the order is within its
    person's mandate. Hard bounds hold whatever the owner says: the owner is asked only about terms inside them. An ask
    past a bound is answered with the file's ``counter_at`` for that term, or declined: a bound is never a counter."""
    if set(asked) - set(TERMS) or not asked:
        return Decision("decline", standing, "the counter asks for a term this file does not bound")
    if not mandate_ok:
        return Decision("decline", standing, "the buyer sent no yes that the order is within its person's mandate")
    if rounds >= t.max_rounds:
        return Decision("decline", standing, f"{t.max_rounds} rounds of counters have been answered")
    b = t.bounds.get(product)
    if b is None:
        return Decision("decline", standing, "this product's terms are not negotiable")
    unbounded = [k for k in asked if k not in b.limits and asked[k] != standing.get(k)]
    if unbounded:
        return Decision("decline", standing, f"{', '.join(unbounded)} is not negotiable")
    beyond = [k for k, v in asked.items() if k in b.limits and not _within(k, v, b.limits[k])]
    terms = {**standing, **asked}
    counter = False
    if beyond:
        refused = Decision("decline", standing, f"{', '.join(beyond)} is beyond what the terms file allows")
        at = t.counter_at.get(product, {})
        if t.beyond_bounds == "decline" or any(k not in at for k in beyond):
            return refused
        terms.update({k: at[k] for k in beyond})
        # a counter is never worse for the buyer than the offer that stands
        terms = {k: _better(k, v, standing[k]) if k in TERMS and k in standing else v for k, v in terms.items()}
        if terms == standing:
            return refused
        counter = True
    if t.auto_agree is not None and not counter:
        if sealed_digest != t.digest:
            return Decision("decline", standing, "the terms file is not the one the owner approved and sealed")
        if standing_covers(t, r):
            return Decision("agree", terms, "inside the terms file's standing approval", cites=t.digest)
        if not t.confirm_with_owner:
            return Decision("decline", standing, "the buyer's record does not meet the terms file's standing approval")
    if t.confirm_with_owner:
        return Decision("ask_owner", terms, "terms other than the listing need the owner's yes", counter=counter)
    return Decision("decline", standing, "terms other than the listing need a standing approval this file does not give")
