# SPDX-License-Identifier: Apache-2.0
"""Scenario B's buyer (evidencebook#1818; design note ``docs/skills/design/ard-buyer-seller-skills.md`` §3.2 step 5a):
Becket asks a seller for its offer, counters on the person's ask, and agrees first to a seller's offer, over the files
:mod:`seller_b` reads. Then the person's payment, on the agreed offer.

What goes to the seller is the terms asked for and nothing else: never the person's words, reasons, budget, deadline or
limits. With the ask, and with any counter or acceptance at a new amount, goes a yes, signed by the buyer's agent, that the order is
within the limit its person confirmed (:func:`authorize.mandate_yes`), only for an amount the buyer asks for or is ready
to accept; never a no. At an amount the limit does not cover, a counter or an acceptance is not sent: the caller tells the
person. A first ask still goes, with no yes, and the seller offers its listing only.

The payment is split from the offer: scenario A drafts its own offer and pays in one step (:func:`buyer.open_and_pay`);
here the deal is already agreed when the person is asked, so :func:`pay_agreed` checks the payment on the agreed
offer's own item and price, against the checked invoice's payment hash (``pay.py``'s ``checked_invoice``), and pays only
on the person's yes."""
from __future__ import annotations

import json
import re
import os
import threading
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any, Callable

import adjudicator as adj
import authorize as az
import buyer as by
import cast
import feeds
import flow
import limits
import link
import party as pt
import pay as rails
import screens
import seller_b as sb
import wire

#: How long the buyer waits for a seller's answer.
WAIT_S = flow.WAIT_S


class NotCovered(pt.Refused):
    """The amount is outside the person's mandate: nothing was sent, and no "no" was signed."""


@dataclass
class Answer:
    """A seller's answer as the buyer read it: ``kind`` (offer, decline, agree, held), the deal id it is about, the terms,
    the seller's stated reasons (``why``), and for a decline the seller offer that still stands."""
    kind: str
    deal_id: str
    terms: dict
    why: dict
    file: dict | None = None
    stands: dict | None = None
    under: str = ""
    #: the digest of the buyer's own counter this answers, when it answers one
    mine: str = ""
    #: the single-use code an agreed price carries to the seller's UCP checkout (the dollar run's agreement), else ""
    code: str = ""


def new_thread() -> str:
    return "deal-" + os.urandom(8).hex()


def _write(p: pt.Party, name: str, doc: dict) -> Path:
    f = Path(p.tmp(name))
    f.write_bytes(wire.signed_bytes(doc))
    return f


def _not_covered(p: pt.Party, amount: int) -> NotCovered | None:
    """Why the person's sealed limits do not cover ``amount`` now (per order, then what is left of 7 days), or None."""
    sealed = limits.sealed(p)
    if az.mandate_covers(sealed.per_order, amount, sealed.weekly,
                         az.committed(p) if sealed.weekly is not None else 0):
        return None
    if az.mandate_covers(sealed.per_order, amount):  # the per-order limit covers it: the 7-day limit is the reason
        return NotCovered(f"{pt.money(amount)} is more than is left of your 7-day limit: nothing was sent to the seller")
    return NotCovered(f"{pt.money(amount)} is outside the limit you set: nothing was sent to the seller")


def _yes(p: pt.Party, thread: str, seller_key: str, amount: int) -> dict:
    """The buyer's agent's signed yes for ``amount``, under the limits its person confirmed (:func:`limits.sealed`): per
    order, and what is left of their 7-day limit after what they paid in it (:func:`authorize.committed`). The limits are
    the recorded ones, never a figure the caller passes."""
    sealed = limits.sealed(p)
    f = az.mandate_yes(p, thread, seller_key, amount, sealed.per_order, Path(p.tmp("mandate-yes.json")), sealed.weekly)
    if f is None:
        raise _not_covered(p, amount) or NotCovered(
            f"{pt.money(amount)} is outside the limit you set: nothing was sent to the seller")
    return json.loads(f.read_text())


def _read(home: Path, p: pt.Party, seller: str, under: str, seconds: float) -> Answer:
    doc = json.loads(link.wait(home, p.name, seller, under, sb.ANSWER, seconds).read_text())
    a = Answer(doc["kind"], doc["deal_id"], doc.get("terms") or {}, doc.get("why") or {}, doc.get("file"),
               doc.get("stands"), under, code=doc.get("code") if isinstance(doc.get("code"), str) else "")
    if a.file is not None:  # every signed answer is kept, so the buyer's records hold what the seller said
        p.receive(_write(p, "seller-answer.json", a.file))
    return a


def ask_offer(home: Path, p: pt.Party, seller: str, seller_key: str, product: str, listed_msat: int,
              share_card: bool = True, thread: str = "", seconds: float = WAIT_S) -> tuple[str, Answer]:
    """Ask ``seller`` for its offer on ``product``: with the buyer's shared History card (``share_card``) and its yes for
    the listed price when the person's limit covers it (no yes otherwise: the seller then offers its listing only)."""
    thread = thread or new_thread()
    try:
        yes = _yes(p, thread, seller_key, listed_msat)
    except NotCovered:
        yes = None
    card = None
    if share_card:
        p.wait_checkpoint(witness=False)  # the seller checks the card it is shown, witnessed or not
        card = json.loads(p.card_bundle(shared=True).read_text())
    link.send_json(home, p.name, seller, thread, sb.ASK,
                   {"buyer": p.name, "key_id": p.key_id, "product": product, "card": card, "mandate": yes})
    return thread, _read(home, p, seller, thread, seconds)


def counter(home: Path, p: pt.Party, seller: str, seller_key: str, thread: str, offer: Answer, change: dict,
            pack_digest: str, seconds: float = WAIT_S) -> tuple[str, Answer]:
    """Counter the seller's ``offer`` with ``change`` (the terms the person asked for, nothing else). Returns the
    counter's deal id and the seller's answer: an agreement, its own counter, a decline with the offer that stands, or
    ``held`` while its owner is asked (:func:`answer_to`)."""
    terms = {**offer.terms, **change}
    yes = _yes(p, thread, seller_key, terms["price_msat"])  # before anything is signed or sent
    body = offer.file["agent_input"]["body"]
    members = sb.offer_members(seller_key, body["terms"]["item"], terms, pack_digest, body["adjudicator"],
                               next(r["owed"] for r in body["terms_rows"]["rows"] if r["id"] == pt.DELIVERED))
    members["role"] = "buyer"
    out = p.tmp("counter.json")
    done = p.run("offer", "--input", p.write("counter-in.json", members), "--out", out,
                 "--counter-to", flow.digest_of(offer.file))
    link.send_json(home, p.name, seller, offer.deal_id, sb.COUNTER, {"file": json.loads(Path(out).read_text()),
                                                                      "mandate": yes})
    a = _read(home, p, seller, done["deal_id"], seconds)
    a.mine = done["offer"]
    return done["deal_id"], a


def answer_to(home: Path, p: pt.Party, seller: str, under: str, mine: str = "", seconds: float = WAIT_S) -> Answer:
    """The seller's answer to a counter it held for its owner (``mine``: that counter's digest), read again until it
    comes: the held answer is replaced under the same deal id, so the inbox is brought up to date each time."""
    stop = time.monotonic() + seconds
    while True:
        link.refresh(p.name, (seller,))
        a = _read(home, p, seller, under, max(0.0, stop - time.monotonic()))
        if a.kind != "held" or time.monotonic() >= stop:
            break
        time.sleep(0.5)
    a.mine = mine
    return a


@dataclass
class Opening:
    """What the buyer seals before it agrees: its admission decision on the offer (sealed once for the deal; step 6
    reuses it) and the person's intent, in their own words, with who the payment names."""
    decision: dict
    words: str
    who: str
    rail: str
    payee: dict
    #: What the person named themselves, sealed as theirs in the intent (``item``, ``conditions``), so the payment
    #: question never says the agent picked a term the person asked for (Sherlock2 on #1920, Buzz a40f1faf).
    asked: dict = field(default_factory=dict)


def refundable(terms: dict) -> bool:
    """Whether a deal on these terms is refundable: it is when they give the buyer return days (Sherlock2 on #1920, Buzz
    ec7aa63c: no screen calls a deal with 30-day returns not refundable). Both sides' intents and the payment check say
    the same."""
    return terms.get("return_days", 0) > 0


def _agree(p: pt.Party, deal_id: str, digest: str, o: Opening, terms: dict) -> dict:
    p.admit(deal_id, o.decision)
    intent = p.intent(deal_id, o.words, "purchase", ["pay"], limits.sealed(p).per_order, o.who, rail=o.rail,
                      refundable=refundable(terms), asked=o.asked or None, **o.payee)
    return p.agree(digest, intent)


def accept(home: Path, p: pt.Party, seller: str, seller_key: str, thread: str, offer: Answer, o: Opening,
           seconds: float = WAIT_S) -> Answer:
    """Agree first to the seller's ``offer`` (whoever received the last offer agrees first), with the person's yes for
    its price, and wait for the seller's agreement."""
    yes = _yes(p, thread, seller_key, offer.terms["price_msat"])
    mine = _agree(p, offer.deal_id, flow.digest_of(offer.file), o, offer.terms)
    link.send_json(home, p.name, seller, offer.deal_id, sb.ACCEPT, {"file": json.loads(Path(mine["file"]).read_text()),
                                                                     "mandate": yes})
    return _read(home, p, seller, offer.deal_id, seconds)


def confirm(home: Path, p: pt.Party, seller: str, agreed: Answer, o: Opening) -> None:
    """The seller agreed first to the buyer's own counter (the seller received it last): the buyer then agrees too, so
    both hold the agreement before the payment."""
    if agreed.kind != "agree" or not agreed.mine:
        raise pt.Refused("only a seller's agreement to this buyer's own counter is confirmed")
    # the yes went with the counter; a payment made while the seller's owner answered may have used the 7-day limit since
    # (Codex on #1920): Becket agrees only to what his limits still cover
    if (refused := _not_covered(p, agreed.terms["price_msat"])) is not None:  # the seller already signed: said so
        amount, who = agreed.terms["price_msat"], cast.label(seller)  # (Sherlock2 on #1920, Buzz fbfa0a47)
        why = (f"{pt.money(amount)} is more than is left of your 7-day limit" if "7-day" in str(refused)
               else f"{pt.money(amount)} is outside the limit you set")
        raise NotCovered(f"{who} agreed to your counter, but {why}. You have not agreed, and nothing was paid.")
    mine = _agree(p, agreed.deal_id, agreed.mine, o, agreed.terms)
    link.send(home, p.name, seller, agreed.deal_id, sb.AGREE, mine["file"])


def agreed_deal(seller: str, seller_key: str, agreed: Answer, rail: str, me: str) -> by.Deal:
    """The deal the person pays: its item and price from the agreed offer, never from a listing."""
    deal = by.Deal(agreed.deal_id, seller, seller_key, agreed.terms["price_msat"], "", rail, me)
    deal.refundable = refundable(agreed.terms)  # read by check_agreed, as the deal was agreed
    return deal


def check_agreed(p: pt.Party, deal: by.Deal, item: str, who: str, payment_ref: str, payee: dict) -> dict:
    """The person's final review of the payment on the agreed offer (``deal check``), bound to the checked invoice's
    payment hash."""
    return p.check(deal.deal_id, "pay", item, deal.price_msat, who,
                   {"amount_minor": deal.price_msat, "payment_ref": payment_ref,
                    **({} if deal.rail == "lightning" else {"authorized_max_minor": deal.price_msat})},
                   rail=deal.rail, refundable=getattr(deal, "refundable", False),
                   picker_unknown=True,  # the seller set the terms Becket did not name, not his agent (Sherlock2, 211bead5)
                   **payee)


def question(item: str, who: str, deal: by.Deal, check: dict, held: limits.Held | None, summary: str,
             rail_words: str = "") -> by.Question:
    """:func:`buyer.question` for a deal on an agreed offer: the item and the seller's name come from the offer and the
    negotiation, not from scenario A's sellers (buyer.py reads them from ``cast.SELLERS``, which lists A's sellers only)."""
    card = "" if check.get("verdict") == "pass" else check.get("card", "")
    if held is not None:
        title, text = screens.hold_question(item, deal.price_msat, held.limits, held.reasons, held.over_limit, who,
                                            rail_words or None, held.compared)
        return by.Question(title, screens.with_card(text, card), "Buy" if held.unchecked_only else "Buy anyway",
                           "Don't buy", held)
    return by.Question("Approve this payment", screens.with_card(summary, card), "Pay", "Cancel")


def pay_agreed(home: Path, p: pt.Party, deal: by.Deal, item: str, who: str, rail: Any, summary: str,
               ask: Callable[[by.Question], Any], simulated: bool, payee: dict, rail_words: str = "") -> Any | None:
    """Pay an agreed deal on the person's yes: the invoice is made and checked first, then the payment check on it,
    then one question; a hold the rules refuse is never put to the person, and anything but the yes pays nothing."""
    limit = limits.sealed(p)
    if limit:
        limits.pin(p, limit)
    else:
        limits.unpin(p)
    inv = rail.checked_invoice(deal.price_msat)  # a failure here moved no money
    feeds.payment(home, "invoice", p.name, deal.seller, deal.price_msat, inv.payment_hash, rail.SEALED)
    check = check_agreed(p, deal, item, who, inv.payment_hash, payee)
    if check.get("verdict") == "deny":
        raise pt.Refused("refused by your rules, not put to you: " + "; ".join(limits.refusal(check)) +
                         "; nothing was paid")
    held = limits.read(check, limit)
    q = question(item, who, deal, check, held, summary, rail_words)
    answer = ask(q)
    labels = {"hold": q.no, "proceed": q.yes} if q.shown else None
    if answer is not True and answer != "yes":
        if answer == "no" and check.get("verdict") != "pass":
            p.approve(deal.deal_id, check, "hold", f"{q.title}\n{q.text}\nAnswer: {q.no}", shown=labels)
        return None
    if check.get("verdict") != "pass":
        p.approve(deal.deal_id, check, "proceed", f"{q.title}\n{q.text}\nAnswer: {q.yes}", shown=labels)
    p.sending(deal.deal_id, check["check_id"], rail=deal.rail)
    try:
        payment = rail.pay_invoice(inv)
    except rails.PaymentFailed:
        feeds.payment(home, "not_paid", p.name, deal.seller, deal.price_msat, inv.payment_hash, rail.SEALED)
        p.payment_failed(deal.deal_id, check["check_id"], rail=deal.rail)
        raise
    feeds.payment(home, "paid" if payment.status == "succeeded" else "sent", p.name, deal.seller, deal.price_msat,
                  payment.reference, rail.SEALED)
    az.note_paid(p, deal.deal_id, deal.price_msat)  # what the 7-day limit has left for the next yes
    by.pay(home, p, deal, check, payment.reference, simulated=simulated)
    return payment


# A deal's item is returned once. Three notes on the party's node book keep that across a repeated or concurrent call and
# a failure midway: the return sealed (its file and id), sent to the seller, and the seller's receipt taken in.
RETURNED = "ard_returned"
RETURN_SENT = "ard_return_sent"
RETURN_RECEIVED = "ard_return_received"
_RETURN_LOCK = threading.Lock()  # one process holds the party: it serializes the check, the sealing and the sending


def _noted(p: pt.Party, kind: str, deal_id: str) -> dict | None:
    return next((n["statement"] for n in p.notes(kind) if n["statement"]["deal_id"] == deal_id), None)


def _collect_receipt(home: Path, p: pt.Party, deal: by.Deal, record_id: str, say: Callable[[str], None],
                     seconds: float) -> bool:
    """Take in the seller's own record that answers THIS return, waiting up to ``seconds``; True once it is in (now or
    before). Taken in once: a second call finds the note and does not receive it again."""
    stop = time.monotonic() + seconds
    while True:
        with _RETURN_LOCK:
            if _noted(p, RETURN_RECEIVED, deal.deal_id):
                return True
            try:
                link.refresh(p.name, (deal.seller,))  # over MCP the inbox is brought up to date: an older receipt may be there
                got = link.wait(home, p.name, deal.seller, deal.deal_id, "return-received", 1)
                if pt.return_record(json.loads(got.read_text()))["answers"] == record_id:
                    p.receive(got)
                    p.note(RETURN_RECEIVED, {"deal_id": deal.deal_id, "record_id": record_id})
                    say("the seller recorded it received")
                    return True
            except pt.Refused:
                pass
        if time.monotonic() >= stop:
            return False
        time.sleep(0.3)


#: What may stand around a name in the words that pick the item to return. Anything else ("keep", "not", "or") and nothing
#: is picked.
_NAMING_WORDS = frozenset("the a an one item order deal that this my from of at it s please return send back i bought "
                          "got is used unused and".split())


def which_return(deals: list[tuple[str, str, str]], named: str) -> int | None:
    """Which of ``deals``, each (seller's name, item's title, deal id), the person's words ``named`` mean: the index of the
    only one they match, else None, and nothing is picked. A deal is named by its seller's first word, the last word of
    its item's title, or the 8 characters of its id; everything they name must agree, and the item picked has
    every title word they say. Words that are not a name or one of
    :data:`_NAMING_WORDS`, or that name two of a kind, match nothing."""
    marks = [(seller.split()[0].lower(), title.split()[-1].lower(), deal_id[5:13]) for seller, title, deal_id in deals]
    allowed = _NAMING_WORDS | {w for seller, title, _ in deals for w in re.findall(r"[a-z0-9]+", f"{seller} {title}".lower())}
    allowed |= {m[2] for m in marks}
    text = named.lower().replace("\u2019", "'").replace("n't", " not")
    if re.search(r"\band (the|a|an|my|that|this)\b", text):  # "the used one and the dock": two things
        return None
    if re.search(r"[^a-z0-9\s,.;:!?'-]", text):  # "dock & laptop", "dock/laptop": two things
        return None
    phrases = [" ".join(re.findall(r"[a-z0-9]+", title.lower())) for _, title, _ in deals]
    words: set[str] = set()
    for part in re.split(r"[,.;:!?\r\n]+", text):
        said = " " + " ".join(re.findall(r"[a-z0-9]+", part)) + " "
        for modifier in {noun for _, noun, _ in marks}:  # "the laptop dock" names a dock, not a laptop
            for _, noun, _ in marks:
                if modifier != noun and any(f" {modifier} {noun} " in f" {p} " for p in phrases):
                    said = said.replace(f" {modifier} {noun} ", f" {noun} ")
        words |= set(said.split())
    named_kinds = [{m[i] for m in marks} & words for i in range(3)]
    if words - allowed or not any(named_kinds) or any(len(k) > 1 for k in named_kinds):
        return None
    found = [n for n, m in enumerate(marks) if all(not k or m[i] in k for i, k in enumerate(named_kinds))]
    if len(found) != 1:
        return None
    titles = [set(p.split()) for p in phrases]  # every title word they said is the picked item's: no "USB4 laptop"
    if words & set().union(*titles) - _NAMING_WORDS - titles[found[0]]:
        return None
    return found[0]


def which_question(deals: list[tuple[str, str, str]], returned: frozenset[str] = frozenset()) -> str:
    """The question for a return that does not say which item, naming each of ``deals`` not yet ``returned``, a deal id
    only where two read the same; when all are returned, that."""
    names = [f"the {title} from {seller}" for seller, title, _ in deals]
    listed = [n for n, (_, _, d) in enumerate(deals) if d not in returned]
    if not listed:
        return "Nothing was returned. Every item bought here was already returned"
    each = [f"{names[n]} (deal {deals[n][2][5:13]})" if names.count(names[n]) > 1 else names[n] for n in listed]
    return f"Nothing was returned. Which one should go back: {', or '.join(each)}? Say which one"


def return_item(home: Path, p: pt.Party, deal: by.Deal, item: str, who: str, condition: str, say: Callable[[str], None],
                seconds: float = 30, payee: dict | None = None, said: str = "") -> str:
    """Becket's return of the item on an agreed deal (#1818 Act 3): an event on the deal's own id, ``return_used`` or
    ``return_unused``, sealed here and sent to the seller, whose own record answers it (pairing the two on the card).
    A deal's item is returned once: a repeated call (a repeated model call) is refused, so it never counts a second
    return; one that finds the return sealed but not yet sent sends that same record. Returns stay free: this asks for
    no money back and sets no score. ``said`` is the person's own words asking for it, naming the condition; nothing
    is returned without them. Returns the record's id."""
    # ``who`` and ``payee`` are the ones the payment was checked under: without them the shop reads as another website,
    # and the check offers only Hold (#2789)
    if condition not in ("used", "unused"):
        raise pt.Refused("A return is used or unused")
    with _RETURN_LOCK:
        sealed = _noted(p, RETURNED, deal.deal_id)
        if sealed is None:
            f, record_id = p.perform_return(deal.deal_id, f"return_{condition}", item, who,
                                            said, payee=payee,
                                            price=deal.price_msat)
            sealed = {"deal_id": deal.deal_id, "record_id": record_id, "file": f, "condition": condition}
            p.note(RETURNED, sealed)
        record_id = sealed["record_id"]
        sent = _noted(p, RETURN_SENT, deal.deal_id)
        if sent is None:
            link.send_json(home, p.name, deal.seller, deal.deal_id, sb.RETURN,
                           {"file": json.loads(Path(sealed["file"]).read_text()), "record_id": record_id,
                            "condition": sealed["condition"]})
            p.note(RETURN_SENT, {"deal_id": deal.deal_id, "record_id": record_id})
            say(f"return sent to the seller, as {sealed['condition']}")
    if sent is not None:  # a repeat: nothing is sealed or sent again; a receipt that came late is taken in now
        if _collect_receipt(home, p, deal, record_id, say, 3):
            raise pt.Refused("This deal's item was already returned: that return stands, and nothing was sent")
        raise pt.Refused("This deal's item was already returned: that return stands, the seller has not recorded it "
                         "yet, and nothing was sent")
    if not _collect_receipt(home, p, deal, record_id, say, seconds):
        say("the seller has not recorded it yet: until it does, this return counts on your side only")
    return record_id


def claim_warranty(home: Path, p: pt.Party, deal: by.Deal, battery_pct: int, say: Callable[[str], None]) -> dict:
    """Becket's warranty claim on an agreed deal (#1818 Act 2): his statement that the warranty row was not met, then
    ``deal dispute`` on that row, sent to the seller with what the battery reads now, and to the adjudicator the
    agreement names. The seller's owner then accepts it or not (:meth:`seller_b.SellerB.claim_answer`); the ruling
    rests on the seller's own signed statement, never on the number he gives."""
    if by.disputed(p, deal):
        raise pt.Refused("This deal's claim was already sent: it stands, and nothing more was sent")
    rows = {sb.WARRANTY: "not_met", **({pt.PAID: "met"} if by.paid(home, deal) else {})}
    link.send(home, p.name, deal.seller, deal.deal_id, "statement", p.statement(deal.deal_id, rows))
    d = p.dispute(deal.deal_id, sb.WARRANTY)
    link.send(home, p.name, deal.seller, deal.deal_id, "dispute", d["file"])
    link.send_json(home, p.name, deal.seller, deal.deal_id, sb.CLAIM, {"row": sb.WARRANTY, "battery_pct": int(battery_pct)})
    adj.send_dispute(home, Path(d["file"]), deal.deal_id, buyer=deal.me, seller=deal.seller)
    p.note(flow.CASE, {"deal_id": deal.deal_id})
    say("warranty claim sent to the seller and to the adjudicator")
    return d
