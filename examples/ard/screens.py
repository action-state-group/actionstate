# SPDX-License-Identifier: Apache-2.0
"""The words the person reads, in one place so the terminal and the Goose windows say the same thing.

Wording rules (design §8, Sherlock2 11-17, and Sherlock2's what-check on #285): the screen says *assessment*, never
*admission*; every amount is msat; a seller's history is shown, never scored, and never called lost, failed or
dishonest; counts are the seller's own, signed and witnessed, and the screen says so; the adjudicator is said to be run
by Action State, which runs every party here, so it is not independent of them; the witness is not said to be either way
(Steven's u120: as witness we attest existence and time, not the merits)."""
from __future__ import annotations

import os
import zoneinfo
from datetime import datetime
from pathlib import Path
from typing import TYPE_CHECKING

import feeds
import dnsaid
import party as pt
from feeds import viewer_says, viewer_words  # noqa: F401
import wording
from cast import SCENARIO, SELLERS, SAMPLE_DEALS

if TYPE_CHECKING:
    from buyer import Assessment, Evidence
    from limits import Limits

PACK_NOTE = "example rules for this demo, not a published set"  # Sherlock2 on #332 (buzz 458673a9)
#: What the demo adapter fills in for the demo operator (buyer.inputs): those rows pass by construction, not by a check.
OPERATOR_NOTE = ("Some inputs were set by the operator and not checked: which marketplace the seller is on, the "
                 "list of sellers this pack accepts, who time-stamps the seller's card, and who controls the seller's "
                 "key.")
#: The note once some card shown carries a time-stamp receipt that verified (evidencebook#957; Sherlock2's words on
#: #350): who time-stamps a card is the operator's only where its receipt is not checked, and a passing receipt shows
#: only that the stamp came from the key the operator named (``party.witness_directory``), so that stays on the screen.
OPERATOR_NOTE_SOME_STAMPED = ("Some inputs were set by the operator and not checked: which marketplace the seller is "
                              "on, the list of sellers this pack accepts, who time-stamps a seller's card whose receipt "
                              "is not checked, which key belongs to the witness, and who controls the seller's key.")
OPERATOR_NOTE_STAMPED = ("Some inputs were set by the operator and not checked: which marketplace the seller is on, the "
                         "list of sellers this pack accepts, which key belongs to the witness, and who controls the "
                         "seller's key.")


def operator_note(stamped: int, of: int) -> str:
    """The operator note for ``of`` cards shown, ``stamped`` of them with a time-stamp receipt that verified."""
    if of and stamped == of:
        return OPERATOR_NOTE_STAMPED
    return OPERATOR_NOTE_SOME_STAMPED if stamped else OPERATOR_NOTE
ASSESSMENT_NOTE = ("the agent's assessment of each seller; your pick decides who is paid, "
                   "and nothing is paid above a seller's limit")
#: Said wherever a seller's card is shown as signed or time-stamped: its first deals are the seed's sample history, so a
#: witnessed count never reads as real trade (the twin's plan review, checked by the coordinator, 2026-11-25).
#: The one line a seller's window gives for a question no other tool answers, so the agent has a fixed line to say
#: instead of making one up (Sherlock2 on #521).
SELLER_HELP = "I can show what happened since your last look, your History card, or your receipt. Ask for one of those."


def sample_note(seller: str) -> str:
    """Said wherever a seller's card is shown: how many of its deals are the sample history ``demo.py seed`` made."""
    return f"Its first {SAMPLE_DEALS[seller]} deals are sample history the operator made before this run."
WITNESS_LINE = f"time-stamped by {pt.WITNESS_NAME}."
def independence_line() -> str:
    """The adjudicator's conflict line, in the viewer's words (``capsule-viewer-words disclosure --key shared_operator``)."""
    return viewer_says("the adjudicator's independence line", "disclosure", "--key", "shared_operator")


def counts_line(o: dict, own: bool) -> str:
    """A card's deal count and outcomes in the viewer's words (``capsule-viewer-words counts``): ``3 deals, 1 not met, 2 not
    final yet`` for its owner, ``3 deals, 1 didn't go as agreed, 2 not final yet`` for another reader. ``o`` is the card's
    ``outcomes`` (``of``, ``did_not_hold``, ``undecided``)."""
    return viewer_says("the card's counts", "counts", "--reader", "owner" if own else "recipient", "--of", str(o["of"]),
                       "--not-met", str(o["did_not_hold"]), "--open", str(o.get("undecided") or 0))


def own_sample_note(seller: str, made: int, real: bool, counted: bool = False) -> str:
    """:func:`sample_note` as the seller's owner reads it in their own window (Sherlock2 on evidencebook-skills#456):
    "your" first deals, then the deals made in this run, counted from the seller's own records (``made``:
    :func:`flow.deals_made`, never the card, whose counts can lag a stamp), on this run's rail: "the only deal made in
    this run (simulated payment, no money moved)", never "real". On a real rail it names the rail only, not a payment,
    which the deal's own lines report.

    ``counted``: the card's count line above already names the sample deals (screens.card_line's ``samples``), so this
    line says only the deals made in this run; "Your first 15 deals are sample history" after a count line that had already named
    them said them twice, in two framings (PR 825's hand run, P3 2)."""
    n = SAMPLE_DEALS[seller]
    rail = "on the real Lightning rail" if real else "simulated payment, no money moved"
    if counted:  # Sherlock2's words (PR 825 round 2): the note says only where the real deals came from and how paid
        how = "on the real Lightning rail" if real else "(simulated payment, no money moved)"
        if made <= 0:
            return "No deal has been made in this run yet."
        if made == 1:
            return f"That deal was made in this run {how}."
        return f"Those {made} deals were made in this run {how}."
    line = f"Your first {n} deals are sample history the operator made before this run"
    if made <= 0:
        return line + "; no deal has been made in this run yet."
    if made == 1:
        return line + f"; after them came the only deal made in this run ({rail})."
    return line + f"; after them came {made} deals made in this run ({rail})."


def trying_again(what: str, exc: BaseException) -> str:
    """A step an agent does on its own that failed this round, in a person's words (evidencebook-skills#327, Sherlock2:
    "one plain line saying it will retry"). A slow witness says so; any other failure says only that it is retried. The
    failure's own text goes to the party's log (:meth:`party.Party.log`), never into a chat."""
    if isinstance(exc, pt.WitnessSlow):
        return f"{what}: waiting for {pt.WITNESS_NAME}, which is slow or not answering; {TRYING_AGAIN}"
    return f"{what}: not done yet (the reason is in agent.log); {TRYING_AGAIN}"


#: How every :func:`trying_again` line ends: a party's log says it once until something else happens (once_per_failure).
TRYING_AGAIN = "trying again"


def once_per_failure(failing: set[str], line: str) -> bool:
    """Whether ``line`` should be said: a :func:`trying_again` line only while it is not already said for this failure
    (a step that keeps failing says so once, not every round or every request); any other line is said, and ends every
    failure said so far, so a failure that comes back after progress is said again."""
    if line.endswith(TRYING_AGAIN):
        if line in failing:
            return False
        failing.add(line)
        return True
    failing.clear()
    return True


def fee_note(fee_msat: int | None, real: bool, invoice_msat: int | None = None, beside: tuple[int, ...] = ()) -> str:
    """The fee on Maya's payment line: on a real rail it is the routing fee her own wallet reports for the
    send. It says nothing about what the seller's wallet was credited (Maya has no record of that)."""
    if fee_msat is None:
        return ""
    fee = msat(fee_msat) if invoice_msat is None else amounts(invoice_msat, fee_msat, *beside)[1]
    return f" (routing fee {fee}, as her wallet reports it)" if real else f" (fee {fee})"


def time_zone() -> str:
    """This Mac's IANA time zone name (``America/Chicago``), for the viewer's time form: ``TZ`` when it names one, else
    where ``/etc/localtime`` points, else UTC."""
    for name in (os.environ.get("TZ", "").lstrip(":"), os.path.realpath("/etc/localtime").partition("zoneinfo/")[2]):
        try:
            if name and zoneinfo.ZoneInfo(name):
                return name
        except (ValueError, zoneinfo.ZoneInfoNotFoundError):
            continue
    return "UTC"


def local_time(iso: str, date: bool = True) -> str:
    """A record's UTC time as a person reads it, in the viewer's one time form (``capsule-viewer-words time``:
    "2026-11-25 12:16:32 CST", Sherlock's ruling on evidencebook#1783), in this Mac's zone. The records keep UTC; only what
    is shown changes (run finding F7, 2026-11-25). Anything that is not an ISO time with its offset is shown as it is.
    ``date`` is ignored: the viewer's form always has the date."""
    try:
        t = datetime.fromisoformat(iso.replace("Z", "+00:00"))
    except (ValueError, AttributeError):
        return iso
    if t.tzinfo is None:
        return iso
    return viewer_says("the time", "time", "--zone", time_zone(), "--ms", str(int(t.timestamp() * 1000)))


def msat(n: int) -> str:
    """An amount in the run's unit (:func:`party.money`)."""
    return pt.money(n)


def amounts(*minors: int) -> list[str]:
    """Amounts one line compares, in the run's unit (:func:`party.money`); bitcoin ones in one unit
    (:func:`feeds.amounts`)."""
    return [pt.money(m) for m in minors] if pt.CURRENCY != "BTC" else feeds.amounts(*minors)


def limit_figures(limits) -> tuple[int, ...]:
    """The person's set limits, whose unit the lines of one search take (Sherlock a56238a7, evidencebook#1783)."""
    return tuple(x for x in (limits.per_order, limits.weekly) if x is not None) if limits else ()


def search_price(price_msat: int, limits) -> str:
    """A price in the list, the pick line or the payment question of a search, in the unit her limit is set in."""
    beside = limit_figures(limits)
    return amounts(price_msat, *beside)[0] if beside else msat(price_msat)


def paid_line(invoice_msat: int, fee_msat: int | None, status: str, real: bool, who: str = "",
              limits: Limits | None = None) -> str:
    """Maya's payment line: the invoice and its fee stand side by side, so in one unit (:func:`feeds.amounts`)."""
    beside = ((fee_msat,) if fee_msat is not None else ()) + limit_figures(limits)
    invoice = amounts(invoice_msat, *beside)[0] if beside else msat(invoice_msat)
    return f"invoice {invoice}{who}: {status}{fee_note(fee_msat, real, invoice_msat, limit_figures(limits))}"


def plural(n: int, one: str, many: str = "") -> str:
    return f"{n} {one if n == 1 else (many or one + 's')}"


def stop(name: str) -> str:
    """``name`` ending a sentence: a name that already ends in a period ("Acme Print Co.") gets no second one
    (evidencebook-skills#362)."""
    return name if name.endswith(".") else name + "."


def card_line(card: dict, own: bool = False, samples: tuple[int, dict | None] | None = None,
              holder: str | None = None) -> str:
    """A card's counts in words: deals counted, how many did not hold, any still open, and the disputes it
    received (the page's line, see below).

    ``own`` is the holder reading its own card, in its own window or on its own card page: the counts line is the viewer's
    for that reader (:func:`counts_line`, evidencebook#1783), for another reader the third-party one.

    ``samples`` is ``(n, real)`` for a card that may count ``n`` sample deals of the operator's: ``real``,
    :func:`pages.real_counts` of the card, when they can be split out, else None. The line counts as the page of the same
    reader does:

    * another reader's (the received card page): the card's own totals, with the page's one sample line inside that
      sentence (:func:`wording.sample_clause`; Sherlock's ruling on evidencebook#2422: labelled, never subtracted);
    * ``own`` (the holder's deals page): the real deals only, then the samples as a count of their own; with ``real`` None,
      no count, only that it is not shown and why.

    The disputes a card received are worded as the received card page words them, in :func:`wording.received_disputes`
    (#829: page and chat never word one card two ways), with ``holder`` the name the page gives the holder
    (pages.received_holder_name: the verified signer's name, or None for "them"); the holder reading its own card gets
    "you" for the name (Sherlock2 on #829: the owner's page draws no such line, so its chat takes the same helper, one
    card, one wording), and no sentence when none were received."""
    o = card["outcomes"]
    line = wording.received_disputes(card, "you" if own else holder)
    plus, sample = "", ""
    if samples and samples[0] > 0:
        n, real = samples
        if not own:
            sample = " " + wording.sample_clause(n, o["of"], real is not None)
        elif real is None:  # the dispute counts mix sample and real deals too: withheld, or nothing when none was received
            return f"{wording.outcomes_not_shown(n)}." + (f" {wording.DISPUTES_NOT_SHOWN}" if line else "")
        else:
            o, plus = real, " " + wording.sample_deals_not_counted(n)  # inside the count's own sentence (#814)
    if not o["of"]:  # Sherlock2 on #362: never "0 deals, every one went as agreed", nor "no disputes" over one
        counted = "No deals in the window"  # a /5 card can have deals outside its window, so never "yet" (u746)
        ds = card.get("disputes")
        ds = ds if isinstance(ds, dict) else {}
        tallies = [t if isinstance(t, dict) else {} for t in (ds.get("received"), ds.get("raised"))]
        if not any(t.get("of", 0) or any((t.get("by_outcome") if isinstance(t.get("by_outcome"), dict) else {}).values())
                   for t in tallies):
            return f"{counted}{plus}{sample}, and no disputes. {wording.DISPUTES_TAKEN_IN_ONLY}"
    else:
        counted = counts_line(o, own).rstrip(".")  # the viewer's line, whole; the caller adds the sentence's own full stop
    return f"{counted}{plus}{sample}." + (f" {line}" if line else "")  # no received dispute, no sentence (the page's rule)


#: The remedy a ruling against the seller carries here: none, since every deal is agreed as not refundable (each side's
#: own sealed intent says ``recourse.refundable: false``: the buyer's in ``buyer.py``, the seller's in ``flow.py``).
NO_REFUND = "No refund: this deal was agreed as not refundable."
#: Scenario B's deals carry return days, so a ruling that orders nothing says only that (Sherlock2 on #1920, Buzz
#: ec7aa63c: no screen calls a deal with return days not refundable).
NO_REFUND_ORDERED = "This ruling orders no refund."


def remedy_words(row_id: str, due: str | None, whom: str) -> str:
    """The remedy a ruling ordered on ``row_id``, due at ``due`` (the ruling's ``remedy_due``), as ``whom`` reads it
    ("you" or the seller's name): "" when the ruling ordered none (no due time, or a row the adjudicator orders no
    remedy for, adjudicator.REMEDIES). Scenario B's warranty ruling orders a repair (evidencebook#1818)."""
    import adjudicator as adj  # not at the top: adjudicator's import chain reads the screens

    kind = adj.REMEDIES.get(row_id)
    if not kind or not due:
        return ""
    return f"It orders {whom} to make a {kind} by {local_time(due, date=True)}."


#: How a deal row reads to a person, by id: the one table the ruled line and the receipt share (#483). A row whose id is
#: not here is left off the sentences that name rows rather than printed raw.
ROW_WORDS = {pt.PAID: "payment", pt.DELIVERED: "delivery",
             "warranty_battery": "battery warranty"}  # scenario B's warranty row (seller_b.WARRANTY, evidencebook#1818)
#: What a row reads as where a sentence must name it and :data:`ROW_WORDS` does not know its id: never the raw id (#487).
UNKNOWN_ROW = "another part of the deal"


def _ground(row: dict, record, whose: str) -> str:
    """What a ruling against the seller on the delivery rests on, as its own signed delivery record says it: its own
    statement that the delivery was not met when the record states that, else the record itself; "" when the line has
    no record to name (another row, or none held)."""
    if record is None or row.get("id") != pt.DELIVERED:
        return ""
    on = ("own signed statement that the delivery was not met" if record.states_not_met
          else "own signed delivery record")
    return f"on {whose} {on} ({record.shipped} shipped). "  # the record's own word (Sherlock2 on #1141)


def ruled_for_seller(report: dict, stamped_at: str, record=None) -> list[str]:
    """What a ruling the seller entered says, from its own records (evidencebook-skills#360, Steven's run at 2fa6abe:
    "the seller should see that line too"): who ruled and the outcome from its ``deal report`` row and, for a ruling
    against it on the delivery, what it rests on as its own signed delivery record says it (``record``,
    :func:`flow.delivery_record`); the time Action State's witness stamped the ruling as the seller's agent noted it when
    it took the ruling (``stamped_at``, "" while it holds no receipt); and, for a ruling against it, the remedy Maya's card
    (:data:`NO_REFUND`). A ruled row whose id :data:`ROW_WORDS` does not know reads :data:`UNKNOWN_ROW`: the line is
    never dropped, which would hide a ruling from the party it went against (Sherlock2 on #489). Sherlock2 on #457 (buzz 7e446929, 79366361): "The adjudicator ruled against you on your
    own signed statement that the delivery was not met (150 of 200 badges shipped). Action State's witness
    time-stamped it at ..." (its agent had said the witness ruled, for not delivering, then "because"); since #686 the
    second sentence reads "It was time-stamped by <witness> at ...", so the local witness's lower-case name never starts one."""
    out = []
    for row in report.get("rows", []):
        r = row.get("ruling") or {}
        if row.get("status") != "ruled" or not r:
            continue
        what = ROW_WORDS.get(row.get("id"), UNKNOWN_ROW)  # never print a row id a person cannot read (#487)
        found = "not met" if r.get("value") == "not_met" else "met"
        # the witness's name goes mid-sentence: the local one is "the local test witness", lower case (#686)
        when = (f"It was time-stamped by {pt.WITNESS_NAME} at {local_time(stamped_at, date=True)}." if stamped_at
                else f"It is not time-stamped yet by {pt.WITNESS_NAME}." if pt.witnessed()
                else "It is not time-stamped: this run names no witness (ARD_WITNESS=off).")  # none is coming (#1756)
        against_it = r.get("against") == "seller" and r.get("value") == "not_met"
        ground = _ground(row, record, "your") if against_it else ""
        if ground:
            line = f"The adjudicator ruled against you {ground}{when}"
        else:
            who = {"seller": "The adjudicator ruled against you", "buyer": "The adjudicator ruled for you"}.get(
                r.get("against"), "The adjudicator ruled")
            line = f"{who}: {what} {found}. {when}"
        if against_it:
            ordered = remedy_words(row.get("id"), r.get("remedy_due"), "you")
            line += f" {ordered or (NO_REFUND_ORDERED if SCENARIO == 'b' else NO_REFUND)}"
        out.append(line)
    return out


def limit_line(limits: Limits, pack_ceilings: list[int]) -> str:
    """The spending limits the person confirmed, or that none is set and what limits apply then (evidencebook-skills#331,
    #562): each period's figure from the sealed record, and for one not set that it is not checked. Names no one; the
    amounts are configuration."""
    if limits.per_order is not None and limits.weekly is not None:
        per_order, weekly = amounts(limits.per_order, limits.weekly)
        return (f"Your spending limits: {per_order} for any one order; {weekly} in total over 7 "
                "days. Each payment is checked against them.")
    if limits.per_order is not None:
        return (f"Your spending limit: {msat(limits.per_order)} for any one order. You haven't set a 7-day limit, so your "
                "total over 7 days isn't checked.")
    if limits.weekly is not None:
        return (f"Your spending limit: {msat(limits.weekly)} in total over 7 days. You haven't set a per-order limit, so "
                "a single order isn't checked against a limit of yours.")
    cs = amounts(*sorted(pack_ceilings))
    under = cs[0] if len(cs) == 1 else ", ".join(cs[:-1]) + " or " + cs[-1]
    return (f"No spending limit is set yet, so only this pack's limits apply: deals under {under}, depending on the "
            "seller's history.")  # "yet": a limit is set only from the person's yes (Sherlock2 on #361)


#: The limit dialog's yes button (ard_set_limit).
LIMIT_YES = "Set limit"

#: The strict rule's dialog (ard_set_card_rule, actionstate#2036): a rule of hers, said as one, never a fault of a card.
CARD_RULE_TITLE = "Strict History card rule"
CARD_RULE_ON_YES, CARD_RULE_OFF_YES = "Require it", "Stop requiring it"
CARD_WAIT_YES = "Wait for it"
#: What a purchase says under the rule, before the payment question.
CARD_RULE_LINE = "Your strict rule asks for a History card stamped after you asked to buy."


def card_rule_question(on: bool) -> tuple[str, str, str]:
    """The title, question and yes button that set or drop the strict rule."""
    if on:
        return (CARD_RULE_TITLE, "Require a History card stamped after you ask to buy? Each purchase then waits for the "
                "seller's next scheduled time-stamp, up to 2.5 minutes, and buys nothing if none comes.", CARD_RULE_ON_YES)
    return (CARD_RULE_TITLE, "Stop requiring a History card stamped after you ask to buy?", CARD_RULE_OFF_YES)


def card_wait_question(seller: str) -> tuple[str, str, str]:
    """The title, question and yes button shown before a purchase waits under the strict rule: a chat shows a step's
    lines only when it ends, so the reason is on screen before the wait starts (Sherlock on #3342)."""
    return (CARD_RULE_TITLE, f"{CARD_RULE_LINE} {seller} is asked for one now, and nothing new shows while you wait for "
            "its next scheduled time-stamp, up to 2.5 minutes.", CARD_WAIT_YES)


def card_rule_line(on: bool) -> str:
    return "Your strict History card rule is on." if on else "Your strict History card rule is off."


#: What each limit is called in its dialog, and what it does.
_LIMIT_WORDS = {
    "per_order": ("per-order limit", "An order that costs more waits for your OK."),
    "weekly": ("7-day limit", "An order that would take your 7-day total past it waits for your OK."),
}


#: Each limit by the name the person is told it by.
LIMIT_NAMES = {p: w[0] for p, w in _LIMIT_WORDS.items()}


def limit_question(period: str, limit_msat: int) -> tuple[str, str]:
    """The dialog that sets one spending limit the person's agent proposed (evidencebook-skills#361, #562): only their
    click on :data:`LIMIT_YES` sets it. Its words are sealed with the limit."""
    name, what = _LIMIT_WORDS[period]
    return (f"Set your {name}", f"Set your {name} to {msat(limit_msat)}? {what}")


def within_limit(price_msat: int, limits: Limits, cap_msat: int | None = None) -> str:
    """What the assessment says of a price against the person's limits (Sherlock2, #562), by which she set. The per-order
    caps finding fails only over the per-order limit; the 7-day total is checked at payment, against the deals she has
    paid by then, only when she set a 7-day limit. "" with no limit set (the pack's tiers speak then). For a price
    within the per-order limit: over it, :func:`over_limit_line` speaks instead (action-state-group/evidencebook#1843), so its comparison is the one."""
    if limits.per_order is None:
        return " No per-order limit of yours; your 7-day total is checked at payment." if limits.weekly is not None else ""
    week = "your 7-day total is checked at payment." if limits.weekly is not None else "your total over 7 days isn't checked."
    beside = [*limit_figures(limits), price_msat] + ([cap_msat] if cap_msat else [])  # the search's amounts: one unit
    return f" Within your limit of {amounts(*beside)[0]} for one order; {week}"


#: The prefix of a line for a seller the pack says GO whose price is over the person's own per-order limit (action-state-group/evidencebook#1843). It is
#: her limit speaking, not the pack's, so it is no fourth verdict word: the pack's three stay in :data:`VERDICT_WORDS`.
OVER_LIMIT_PREFIX = "Needs your OK"


def over_limit_line(a: Assessment, limits: Limits) -> str:
    """The assessment line for a seller the pack says GO whose price is over the person's per-order limit, or "" for any
    other. The verdict word "Good to buy" would be taken back by the next sentence (action-state-group/evidencebook#1843), so this says what the next
    step does instead; the sealed assessment stays GO, and the payment step asks her, which is the one gate."""
    if a.verdict != "GO" or limits.per_order is None or a.price_msat <= limits.per_order:  # over fails only, as the check does
        return ""
    price, limit = amounts(a.price_msat, *limit_figures(limits))[:2]  # the per-order limit is the first set one
    return (f"{OVER_LIMIT_PREFIX}: this seller's history supports the order, but {price} is over your limit of "
            f"{limit} for one order, so the order would wait for your OK at payment.")  # Sherlock2's words (action-state-group/evidencebook#1843)


#: A hosted seller is a demo seller run by Action State (the twin's wording, DESIGN.md 3d; the real Sherlock2's review is owed after the
#: end-to-end test). Its first deals are the sample history made before the guest run; its limit and its replacement are stated once here.
HOSTED_GUEST_DEAL_LIMIT = 100


def others_zone(domain: str) -> bool:
    """Whether the sellers were looked up at a domain other than exactly ours. Only our own are known to be run by Action
    State; a seller publishes no operator of its own, so another domain's sellers are named by the domain."""
    return domain.strip().rstrip(".").lower() != dnsaid.DOMAIN


def hosted_demo_note(seller: str) -> str:
    domain = dnsaid.domain()
    if others_zone(domain):  # Sherlock's words (Buzz eb735ab4): no count and no replacement; the kit always seeds samples
        return (f"Seller found at {domain}, which is not one of Action State's demo sellers. Action State has not checked who "
                "runs it. This is a demo purchase: payment is simulated and no money moves. Its history may include sample deals made "
                "before anyone bought from it.")
    return ("Demo seller run by Action State, not an independent business. Payment is simulated and no money moves; its first "
            f"{SAMPLE_DEALS.get(seller, 0)} deals are sample history made before the guest run. After "
            f"{HOSTED_GUEST_DEAL_LIMIT} guest deals it is replaced by a new demo seller with fresh records, so a deal made here may no longer be on its card.")


#: What a guest can do when it is the hosted sellers that are behind (evidencebook-skills#1037). It promises no update and gives no
#: time: the redeploy is manual (hosted/DEPLOY.md section 6).
HOSTED_SELLER_BEHIND = ("Only Action State Group can update them, and there is no set time. Report it at "
                        "https://github.com/action-state-group/evidencebook/issues/new and try again once you are told it is done.")


def hosted_seller_behind() -> str:
    """Who can update a hosted seller that runs another build."""
    domain = dnsaid.domain()
    return f"Only whoever runs the sellers at {domain} can update them." if others_zone(domain) else HOSTED_SELLER_BEHIND


def hosted_build_mismatch(mine: str, theirs: str) -> str:
    """Before anything starts on the hosted path: this computer's deal software is another build than the hosted sellers' (a set-up
    with --main, or a release the sellers are not on yet), so they would refuse its payment (evidencebook-skills#566)."""
    domain = dnsaid.domain()
    sellers, them = ((f"The sellers at {domain}", f"the sellers at {domain}") if others_zone(domain)
                     else ("The hosted demo sellers", "the demo sellers"))
    return (f"{sellers} run the deal software built from evidencebook {theirs[:7]}, and this computer's is built from "
            f"{mine[:7]}, so they would refuse your payment. Nothing was started. The hosted path needs the release set-up: run the "
            f"set-up without --main, then this command again. If you already have the latest release, it is {them} "
            f"that need updating, and nothing you do here changes that. {hosted_seller_behind()}")


#: After a guest's deal with a hosted seller: where it stands, and what this demo cannot show (:mod:`wording`).
HOSTED_AFTER_DEAL = wording.HOSTED_AFTER_DEAL
#: The per-key limit as the hosted seller says it (hosted/endpoint.py KEY_LINE with its number): said by the buyer BEFORE the payment
#: question, when the seller's own count says so, or, for a seller that cannot be asked for its count, when the buyer's own records
#: show that many deals with the seller in the last 24 hours.
HOSTED_DEALS_PER_KEY = wording.HOSTED_DEALS_PER_KEY
HOSTED_KEY_LIMIT = ("This demo seller takes 3 deals in 24 hours from one buyer, so it will not take another from you until the oldest "
                    "of your 3 is more than 24 hours old.")
#: The buyer's own records say the per-key limit may be used up, and the seller, which keeps the exact count, did not answer when asked:
#: said instead of the limit, so the person is never told of a limit the seller may not hold.
HOSTED_ALLOWANCE_UNREAD = ("This demo seller did not answer just now, so nothing was sent and nothing was paid. You can try again.")
#: A search that found no seller at all (#1065): said instead of "only <names> answered", which would name nobody.
NO_SELLER_ANSWERED = ("No seller answered. Their windows may not be running: start them, then ask me to search again.")  # Sherlock2 (buzz b2a82a10)
#: A step that needs sellers, with none to work from: a window opened again (it keeps the hosted sellers it verified, not the
#: search), a step asked for before any search, a search that found no seller, or one that could not be saved (#1059). One
#: line, true in each; the agent starts from the search again.
REOPENED = ("I have no sellers to work from. Ask me to find the sellers again; "
            "after that I can show their History cards and assess them, and then you can pick.")  # Sherlock2 (buzz a7b2b479)
#: An assessment asked for after a search found sellers and before their History cards were fetched (#1059).
NO_CARDS = ("I haven't looked at the sellers' History cards yet. Ask me to show them; then I can assess each "
            "seller whose card checks out.")  # Sherlock2 (buzz a7d3a649)
#: A pick of a seller the latest search found but with no current assessment (never assessed, or its History card was
#: fetched again, #972): the search did run, so REOPENED is false there (the asg-tester's hand run of PR 938).
NOT_ASSESSED = ("I have no current assessment of this seller, so I did not pick anyone. Ask me to assess "
                "the sellers first. A seller whose History card did not check out can't be assessed, so it can't be picked.")  # Sherlock2 (buzz 670b45c8)
#: A step that was running when a new search replaced the sellers found, or a later step replaced the card or assessment
#: it read: its result is not used (evidencebook-skills#929).
SEARCH_CHANGED = ("While I was doing this, the sellers were found again, or a card, assessment or pick changed, so I did "
                  "not use the result. Nothing was paid. Ask me to do it again.")  # Sherlock2's words (buzz b3567cb3)
#: A dispute against a hosted seller.
HOSTED_NO_DISPUTE = "The guest run does not include disputes: this is a demo seller."


#: Why a seller whose listing's name cannot be shown is refused (#967; Sherlock2, buzz 670b45c8).
UNSHOWABLE_NAME = "it gives no name that can be shown"


def listing_lines(item: dict) -> list[str]:
    """A seller's ARD listing as the search fetched and checked it (evidencebook-skills#345), in Sherlock2's shape
    (buzz 9a59de7c): the verdict in the header, the site name once with its caveat, the offer as the seller's own
    unsigned words, then the checks. Named fields only, never the entry's description or a URL (those stay in the
    buyer's ``ard_listing_checked`` record). Names no party."""
    name = item.get("name", "the seller")
    entry = item.get("entry")
    if entry is None:
        return [f"{name}: no listing could be read at the search: {item.get('problem', 'not fetched')}."]
    checked = "problem" not in item
    out = [f"{name}: its listing at the search. " + ("It checks out." if checked else f"It did not pass: {item['problem']}.")]
    tm = entry.get("trustManifest")
    named = tm.get("identity") if isinstance(tm, dict) else None
    listed = item.get("publisher") or "none"
    via_dns = item.get("via") == "dns-aid"  # no registry named this seller: nothing to compare the listing with
    site = listed if named == listed else (f"{named or 'none named in the listing'}, though "
                                           + ("its own identifier names " if via_dns else "the registry names ") + listed)
    out.append(f"  site: {site} (a demo site: nothing proves who runs it" + (
        "; it is not the DNS name the seller was found under)" if via_dns else ")"))
    reg = item.get("registry") or {}
    if not via_dns and item.get("problem") != UNSHOWABLE_NAME and reg.get("displayName") != entry.get("displayName"):
        out.append(f"  name: {entry.get('displayName')}, though the registry names it {reg.get('displayName')}")
    offer = entry.get("x-demo-offer")
    if offer is not None and not isinstance(offer, dict):
        out.append("  offer: not readable in this listing")
    elif offer:
        price = offer.get("price_msat")
        stated = msat(price) if isinstance(price, int) else str(price)
        product = f"; product {offer['product']} in the catalog stand-in" if offer.get("product") else ""
        out.append(f"  offer: {offer.get('item')} at {stated} (the seller's own words, not signed{product})")
    if item.get("hosted"):
        out.append(f"  demo seller: {hosted_demo_note(str(item.get('id', '')))}")
    out += [f"  checked: {c}" for c in item.get("checks", [])]
    if not checked:
        out.append(f"  not passed: {item['problem']}")
    return out


#: A hosted seller's card counts every guest's deal, and a first-time guest meets "not final yet" before any deal of their own
#: (:func:`wording.hosted_card_note`; evidencebook-skills#693 for the own-deal variant).


def card_signer(name: str, listed: bool) -> str:
    """Who a card is said to be signed by. ``listed``: Maya has no deal with this seller under the card's key, so only the key
    was checked, the one the seller's ARD listing names, and ``name`` is the listing's (Sherlock2 on PR 968: the chat says
    no more than the received card page's heading)."""
    return f"the key {name}'s ARD listing names" if listed else name


def signed_line(name: str, seller: str, witness_checked: bool = False, hosted: bool = False, own_deal: bool = False,
                counted: bool = False, listed: bool = False, samples: str = "aged") -> str:
    """Who signed the card, and its time-stamp when its receipt verified (``witness_checked``). ``counted``: the card line
    above already names the sample deals (card_line's ``samples``), so the sample note is not said again (PR 825's hand
    run, P3 2). A hosted seller's line also says what its counts are, by ``samples`` (pages.hosted_chat_samples's state,
    Sherlock2 on #1056): "aged" (the samples have left the card's window) says whose the counted deals are, Maya's included
    once she has a deal with this seller (``own_deal``, :func:`buyer.has_deal_with`); "hidden" and "other" say only the
    not-final note (:func:`wording.hosted_card_note`).
    ``listed``: :func:`card_signer`'s, which also says the name is not checked."""
    if hosted:
        note = wording.hosted_card_note(SAMPLE_DEALS.get(seller) if samples == "aged" else None, own_deal)
    else:
        note = "" if counted else sample_note(seller)
    who = card_signer(name, listed)
    signed = f"Signed by {who}{',' if listed else ''} and {WITNESS_LINE}" if witness_checked else f"Signed by {stop(who)}"
    if listed:
        signed += " The name is the listing's, not checked."
    return f"{signed} These are the seller's own counts.{' ' + note if note else ''}"


def seller_not_met_line(name: str) -> str:
    """Under an assessment, when the seller's own signed delivery record states the delivery not met and the deal is still
    inside its window (#1074; Sherlock2's words and ruling: keep the card's count and the verdict, say this). The card
    counts that deal "not final yet", which is right, and a buyer is not told the seller itself said it fell short."""
    return f"{name}'s own delivery record says not met. It is not final until its {wording.DISPUTE_DAYS}-day window ends."


def own_ruling(a: Assessment) -> dict | None:
    return next((v for v in a.own.rulings if v["adverse"]), None)


def open_disputes_line(name: str, card: dict, holder: str | None = None) -> str:
    """Under a GO, the disputes still open about this seller, from its card. The pack's open-disputes row only records
    them (pack-source.yaml: anyone can open one), so a bare GO right after the buyer disputed this seller would read as
    if the dispute had changed nothing without saying why (Sherlock2 on #418, 2026-11-27). Empty when none is open.
    ``holder`` is that of the card's History line (:func:`card_line`), so the two word one card one way (#936)."""
    counted = wording.received_disputes(card, holder)  # the card's words, as its page draws them (#829)
    if not counted or not card["disputes"]["received"]["by_outcome"].get("open", 0):
        return ""
    return (f"{name}'s card says: {counted} This pack records open disputes but does not hold for them, since anyone can "
            "open one. A dispute decided against them would lower their limit, and a ruling against them that you hold "
            "would block buying from them for 180 days.")


def _holder(ev: Evidence) -> str | None:
    """The seller's name as the card line and its page give it: only where Maya dealt with the card's key (``ev.dealt``)."""
    return SELLERS[ev.seller]["label"] if getattr(ev, "dealt", False) else None


#: The verdicts in the words the person reads (Steven's, from his hand runs; buy-with-evidence says them the same way). A
#: tool line says them itself, since the agent says a tool line as printed (a hand run read "GO" 4 of 4 times).
VERDICT_WORDS = {"GO": "Good to buy", "LIMIT": "Small orders only", "NO": "Not from this seller"}


def decision_line(a: Assessment, ev: Evidence, ceiling_msat_for_tier: int | None = None, limit_msat: int | None = None,
                  limits: Limits | None = None) -> str:
    """One line: the decision and why, for this seller and this price (Sherlock2's wording, #285). ``limits`` set the unit
    (:func:`search_price`)."""
    if a.verdict == "GO":
        beside = [ceiling_msat_for_tier] if ceiling_msat_for_tier else []
        if limit_msat is not None:  # :func:`within_limit` follows on the same line: one unit for all of them
            beside.append(limit_msat)
        price, *said = amounts(a.price_msat, *beside, *limit_figures(limits))
        cap = said[0] if ceiling_msat_for_tier else ""
        within = f" (allows deals under {cap})" if cap else ""
        return f"Good to buy: {price} is within this pack's limit for it{within}"
    card = ev.card or {}
    ruled = own_ruling(a)
    if a.verdict == "NO" and ruled:
        at = local_time(ruled["at"]) if ruled.get("at") else ""
        when = at.split(" ")[0] if at[:1].isdigit() else at  # the date alone; a command's failure stays whole
        line = (f"Not from this seller: you hold a ruling against it (deal {ruled['deal_id'][5:13]}, delivery not met, ruled {when}). "
                "The Everyday Rules this demo set up for you block a seller you hold a ruling against for 180 days.")
        return line  # the card's dispute counts are on its page, not in this line (#1095)
    if a.verdict == "LIMIT" and "disputes-against" in a.reasons:
        cap = ""
        if a.cap_msat:
            under, price = amounts(a.cap_msat, a.price_msat, *limit_figures(limits))[:2]
            cap = f" At this limit the pack allows deals under {under} only, so no deal opens at {price}."
        counted = wording.received_disputes(card, _holder(ev))  # the card's words, as its page draws them (#829)
        said = f". Its card says: {counted} This" if counted else "; this"
        return f"Small orders only: a dispute about this seller was decided against them{said} pack limits any lost dispute.{cap}"
    if a.verdict == "LIMIT" and a.cap_msat is not None:
        why = "; " + ", ".join(a.reasons) if a.reasons else ""
        under, price = amounts(a.cap_msat, a.price_msat, *limit_figures(limits))[:2]
        return f"Small orders only: this history supports deals under {under}; the {price} price is not under that{why}"
    return f"{VERDICT_WORDS.get(a.verdict, a.verdict)}: see the assessment rows"


def limit_outcome(a: Assessment, limits: Limits | None = None) -> str:
    """What a pick of a seller that is not GO shows: nothing opens and nothing is paid."""
    if a.verdict == "LIMIT" and a.cap_msat:
        price, under = amounts(a.price_msat, a.cap_msat, *limit_figures(limits))[:2]
        return (f"Small orders only: {price} is at or over this seller's limit (deals under {under}); "
                "no deal opens and nothing is paid")
    return f"{VERDICT_WORDS.get(a.verdict, a.verdict)}: no deal opens and nothing is paid"


def check_lines(ev: Evidence) -> list[str]:
    return [f"{'–' if c.stated else '✓' if c.ok else '✗'} {c.name}: {c.detail}" for c in ev.checks]


# -- the dispute, the case and the ruling ------------------------------------------------------------

def delivered_line(seller: str, shipped: str) -> str:
    return f"{seller}'s delivery record says {shipped} were shipped."


DISPUTE_RAISED = ("Dispute raised on this deal's delivery. Sent to {seller} and to the adjudicator your agreement names. "
                  "Nothing is refunded by this step.")


def dispute_stated(seller: str, shipped: str | None) -> str:
    """What Maya's dispute says and what it does not, kept apart (evidencebook-skills#457: her agent called it "your
    signed statement that the delivery was short: 150 of 200 badges"): her statement says only "not met"; a count is the
    seller's own delivery record."""
    said = "Your signed statement says the delivery was not met; it gives no count."
    if shipped:
        return f"{said} The count, {shipped} shipped, is {seller}'s own delivery record."
    return f"{said} {seller} has sent no delivery record yet."


#: The foot of the held-order question, whichever layout (#270 items 2 and 3). It names no place to change the rules:
#: the demo has none (Steven's feedback of 2026-11-25; Sherlock2 on #321, option a); the limit is the one the person
#: confirmed in chat (ard_set_limit, #361).
#: It says where the answer is kept, not that the receipt page shows it: the page, drawn by capsule-viewer, shows no
#: approval (evidencebook-skills#927; Sherlock2's ruling, option A).
HELD_FOOT = "Your answer is saved in your own records of this deal."
HELD_TITLE = "The Everyday Rules held this order for your OK"  # Sherlock2 on #237


def hold_question(item: str, price_msat: int, limits: dict, reasons: list[str], over_limit: bool,
                  seller: str | None = None, rail: str | None = None, compared: tuple[int, ...] = ()) -> tuple[str, str]:
    """The one question for an order the Everyday Rules hold, as a dialog's title and text (evidencebook-skills#270,
    Steven's "Spending-limit question"). Over a limit alone it shows the figures from the sealed caps findings
    (``limits``: ``weekly`` and ``per_order``, each the finding's ``(limit, value)``, never recomputed); when another rule
    holds the order too, it lists every reason in their place (Steven, 2026-11-23: one ask, every reason). ``rail`` is
    the payment's rail clause, such as "on the simulated rail: no money moves". ``compared`` is every figure the
    reasons and the card set the price beside (:class:`limits.Held`): the first line's price takes their unit (#1783)."""
    weekly, per_order = limits.get("weekly"), limits.get("per_order")
    price = None  # the first line's price takes the figures' unit where the dialog shows figures (#1783)
    if over_limit and weekly and not per_order:  # both limits failing: the reasons layout, so neither is dropped
        cap, total = weekly
        spent, with_order, limit, price = amounts(total - price_msat, total, cap, price_msat, *compared)[:4]
        title = "This order goes over your 7-day limit"
        figures = [f"Spent in the last 7 days: {spent}", f"With this order: {with_order}", f"Your 7-day limit: {limit}"]
        foot = HELD_FOOT
    elif over_limit and per_order and not weekly:
        cap, value = per_order
        this, limit, price = amounts(value, cap, price_msat, *compared)[:3]
        title = "This order goes over your per-order limit"
        figures = [f"This order: {this}", f"Your per-order limit: {limit}"]
        foot = HELD_FOOT
    else:
        title, figures, foot = HELD_TITLE, reason_lines(reasons), HELD_FOOT
        price = amounts(price_msat, *compared)[0] if compared else None
    what = f"{item} from {seller}" if seller else item
    line = f"{what} for {price or msat(price_msat)}" + (f", {rail}" if rail else "") + ". Nothing has been paid yet."
    return title, "\n".join([line, *figures, foot])


def reason_lines(reasons: list[str]) -> list[str]:
    """The hold's reasons as the dialog lists them, each with a capital (Sherlock2 on #270); the agent says the same
    lines after Don't buy (evidencebook-skills#591). Each is capsulectl's words for its finding, never reworded here
    (Sherlock2's ruling (A) on evidencebook-skills#783)."""
    return [r[:1].upper() + r[1:] for r in reasons]


def picked_line(name: str, price_msat: int, limits: Limits | None = None) -> str:
    """What the screen says once the pick is sealed, with the assessments, before any payment. It names nobody as who
    picked: the record says whether the person or their agent did (``buyer.seal_pick``)."""
    return f"The pick of {name} at {search_price(price_msat, limits)} is saved, with what was checked about each seller, before any payment."


def rules_approved(over_limit: bool = True) -> str:
    """What the screen says after the person approves a held order. It names no reason: they follow once, one per line."""
    what = "this order over your limit" if over_limit else "this held order"
    return (f"You approved {what}. Paying now. Your approval "
            "is saved in your own records of this deal.")  # sealed with her answer, before anything is sent or paid (buyer.open_and_pay)


#: What the screen says when the deal check holds an order and the person did not approve it: over the spending limit
#: the person set (Steven's ruling that a failing caps check on a person-set limit escalates, ops u325) or on any other
#: ASK rule (Sherlock2, 2026-11-23). It does not repeat "held this order", which the line before the reasons says next. It names no reason: the reasons follow once, one per line (evidencebook-skills#591),
#: so none is shown twice (#1081).
HELD_NOT_APPROVED = "This order needed your OK, and nothing was paid."


#: The line above capsulectl's card in a dialog: the card is what the person's answer is sealed with, so it is shown in
#: full (Sherlock2's ruling on evidencebook#890, Option A: every word the record says Maya approved was on her screen).
CARD_HEAD = "Saved with your answer:"


def with_card(text: str, card: str) -> str:
    """A dialog's text with capsulectl's card shown in full below it (:data:`CARD_HEAD`)."""
    return f"{text}\n\n{CARD_HEAD}\n{card}" if card else text


def discovery_lines(path: str, domain: str, asked: list[str], reasons: list[str], registry_url: str, query: str,
                    hosted: list[str] | None = None) -> list[str]:
    """Which way discovery went, in plain words, at the top of what Maya's agent says: the real DNS-AID lookup or the
    stand-in registry, and what is real and what is a stand-in."""
    if path == "dns-aid" and hosted:
        who = (f"the sellers were found at {domain} and are not Action State's demo sellers, and Action State has not checked "
               "who runs them" if others_zone(domain) else "the sellers are demo sellers run by Action State, not independent businesses")
        import adjudicator as adj  # here: it imports this module

        return [f"found through DNS-AID: the dns-aid client read {', '.join(asked)}",
                f"What is real here: the DNS records on {domain}, the sellers' HTTPS endpoints that carry your deal files, each seller's "
                "signed terms and History card, and the witness that time-stamps the records (Action State's public witness). What is "
                f"not: {who}; the payment is simulated and no money "
                "moves; the product catalog runs on this computer. "
                + (f"The adjudicator runs on this computer, reached at {adj.public_host()}; only a short delivery can be disputed."
                   if adj.public_url() else "There is no adjudicator in this run, and no disputes.")]
    if path == "dns-aid":
        return [f"found through DNS-AID: the dns-aid client read {', '.join(asked)}",
                f"real: the records on {domain} and the MCP endpoints they name, which carry Maya's deal files to each "
                "seller. Stand-ins: the sellers, their keys and signed terms, the catalog, the witness, the payment rail "
                "and the adjudicator all run on this computer, the adjudicator's files go through its own MCP endpoint, "
                f"{domain} is a demo domain (not the sellers' own), and the endpoints are plain HTTP on 127.0.0.1"]
    if reasons and reasons[0].startswith("on your own Mac"):
        return []  # the original on-your-Mac path says nothing about DNS: no lookup is made (evidencebook-skills#552)
    return [f"searched a local stand-in registry, run by the operator: POST {registry_url} {{query: {query!r}}}",
            f"DNS-AID lookup not used: {'; '.join(reasons)}"]
