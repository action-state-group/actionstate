# SPDX-License-Identifier: Apache-2.0
"""Scenario B's seller (evidencebook#1818; design note ``docs/skills/design/ard-buyer-seller-skills.md`` §3.3 steps 3
and 3a): Brackwillow Desk Supply and Marlowick answer a buyer's request for an offer, and its counters, from their offer-terms files
(:mod:`offer_terms`), with x-deal-v1 offers, counters (``deal offer --counter-to``), declines and agreements.

A negotiation goes over the wire (:mod:`wire`) as one thread of files. Each file is keyed by the deal id it answers, so
no name is used twice:

- ``ask`` (buyer to seller, under a thread id the buyer picks): ``{"buyer", "key_id", "product", "card", "mandate"}``,
  where ``card`` is the buyer's shared History card bundle and ``mandate`` its signed yes for the listed price
  (:func:`authorize.mandate_yes`, order = the thread id), each a whole bundle or null.
- ``answer`` (seller to buyer, under the id it answers: the thread id for the opening offer, then the buyer's counter's
  deal id, or the deal id of the seller offer the buyer accepted): ``{"kind": "offer" | "decline" | "agree" | "held",
  "file", "deal_id", "terms", "why"}``. ``file`` is the capsulectl file, whole. A decline cites only the buyer's counter
  (x-deal-v1 PROFILE §3.3), so the answer names the seller offer that still stands (``stands``: its deal id, digest and
  terms). ``held`` says the owner was asked and nothing is signed yet.
- ``counter`` (buyer to seller, under the deal id of the seller offer it answers): ``{"file", "mandate"}``, the buyer's
  counter (a ``deal offer --counter-to`` file) and its yes for the counter's price, or null.
- ``accept`` (buyer to seller, under the deal id of the seller offer it accepts): ``{"file", "mandate"}``: the buyer's
  agreement (whoever received the last offer agrees first) and its yes for that offer's price.
- ``agree`` (buyer to seller, under the deal id of its own counter the seller agreed): the buyer's agreement, whole,
  so both hold the agreement.

Every off-listing term follows step 3a: never past the file's hard bounds or rounds, only with the buyer's mandate yes
for the amount, and either under the file's standing approval (sealed digest, cited) or with the owner's yes
(:meth:`SellerB.owner_answer`). Without either, the seller declines the counter and its offer stands."""
from __future__ import annotations

import hashlib
import json
import os
from dataclasses import asdict, dataclass, field
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Callable

import re
import threading

import yaml

import adjudicator as adj
import authorize as az
import cast
import flow
import offer_terms as ot
import pages
import party as pt
import seller_mcp
import wire
import wording

HERE = Path(__file__).resolve().parent
CATALOG = HERE / "scenario_b" / "catalog.yaml"
TERMS_DIR = HERE / "scenario_b" / "terms"

ASK, ANSWER, COUNTER, ACCEPT, AGREE = "ask", "answer", "counter", "accept", "agree"
#: A buyer's warranty claim beside its dispute: the row and what the buyer says it reads now (Sherlock2 on #1818 Act 2,
#: Buzz 7830dfab: the owner accepts it, and the adjudicator rules on the seller's own signed statement).
CLAIM = "claim"
#: A buyer's return of an agreed deal's item: its sealed record, which this seller answers with its own (design note §3.3
#: step 3a, Returns; evidencebook#1818 Act 3).
RETURN = "return"
#: ``ARD_NARRATE=1``: each seller event is said as one first-person line (Sherlock2's words, #1920, Buzz 45cda9fa);
#: unset, the lines stay as they were.
NARRATE = os.environ.get("ARD_NARRATE") == "1"
#: What a term is called where a person reads it.
TERM_WORDS = {"price_msat": "price", "delivery_days": "delivery (days)", "warranty_days": "warranty (days)",
              "battery_min_pct": "battery at least (%)", "return_days": "returns (days)",
              "restocking_fee_pct": "restocking fee (%)"}


#: The sample deals are made within a day of the history's first checkpoint (seed.py makes them as it begins, in minutes).
SAMPLES_MADE_WITHIN = timedelta(days=1)


def samples_gone(card: dict | None) -> bool:
    """Whether the window of the buyer's card shows it has passed every sample deal of that history (#3800): then none of
    its deals is called sample history. A card that cannot show it keeps the label."""
    return pages._bundle_holds_samples(card or {}, SAMPLES_MADE_WITHIN) is False


def new_thread(thread: str, ask: dict, product: str, record: "ot.BuyerRecord", months: int | None) -> "Thread":
    """The negotiation one ask opens, with what its card shows of the buyer."""
    return Thread(thread, ask["buyer"], ask["key_id"], product, asdict(record), months,
                  samples_gone=samples_gone(ask.get("card")))


def _returns_sample(th: "Thread", used: int) -> str:
    """The sample label of the used-returns sentence, where the count includes the seeded return."""
    if th.buyer not in cast.BACKFILL or not cast.BACKFILL_RETURNS or th.samples_gone:
        return ""
    return f" One of the {used} returns is {cast.BACKFILL_LABEL}."


#: A card row's words where they are not its name: ``roles.bought`` counts agreed deals, paid or not (#3717).
ROW_WORDS = {"bought": "as buyer"}


def _rows_text(rows: list[tuple[str, int]]) -> str:
    return ", ".join(f"{ROW_WORDS.get(name, name.replace('_', ' '))} {n}" for name, n in rows)


def _sample(th: "Thread", rows: bool = True) -> str:
    """The label a backfilled buyer history carries wherever its rows are shown (#1818; Sherlock2 on #1920). Once the
    card also counts purchases the run made (a checkpoint a minute: scenario B's Run 8 reads Run 7's purchase), it says
    how many of them are the sample ones, so a live purchase is never called sample history: beside the card's rows it
    names the deals (``rows``), and after the standing line's "deals as buyer on record" "of them" can mean only those
    (the Sherlock twin standing in for Sherlock2 on #1920)."""
    n = cast.BACKFILL.get(th.buyer)
    if n is None or th.samples_gone:
        return ""
    bought = ot.BuyerRecord(**th.record).bought
    if bought <= n:
        return f" ({cast.BACKFILL_LABEL})"
    sample = cast.BACKFILL_LABEL.replace("sample history", "are sample history", 1) if rows else cast.BACKFILL_LABEL
    return f" ({n} of those {bought} deals as buyer {sample})" if rows else f" ({n} of them {sample})"


def term_text(k: str, v: int) -> str:
    """One term as a person reads it: the price in the run's unit (:func:`party.money`), else a number."""
    return f"price {pt.money(v)}" if k == "price_msat" else f"{TERM_WORDS.get(k, k)} {v:,}"


def in_reading_order(terms: dict) -> list[tuple[str, int]]:
    """``terms`` in the one order a person reads them in, whatever order they arrived in (the engine answers sorted by
    key): :data:`TERM_WORDS`'s, then any other term by name."""
    first = list(TERM_WORDS)
    return sorted(terms.items(), key=lambda kv: (first.index(kv[0]), "") if kv[0] in first else (len(first), kv[0]))


def terms_words(terms: dict) -> str:
    return "; ".join(term_text(k, v) for k, v in in_reading_order(terms))


#: What a buyer is told when the seller's negotiation pack declines its counter.
DECLINED = "The seller declined. Its offer still stands."


def reason_words(reason: str) -> str:
    for k, w in TERM_WORDS.items():
        reason = reason.replace(k, w)
    return reason
#: The terms an offer carries as numbers: the listing's, which a counter may move inside the file's bounds.
NUMERIC = ("price_msat", *[k for k in ot.TERMS if k != "price_msat"], "restocking_fee_pct")
#: The battery-floor warranty row (Sherlock2, 2026-12-15, evidencebook#1818 issuecomment-7742495225): the floor holds for
#: the whole warranty period, so a later reading below it breaks the row.
WARRANTY = "warranty_battery"


def catalog() -> dict[str, dict[str, dict]]:
    return yaml.safe_load(CATALOG.read_text())["products"]


def listed(seller: str, product: str) -> dict[str, int]:
    """The listing's numeric terms for ``product`` at ``seller``."""
    p = catalog()[seller][product]
    out = {k: p[k] for k in NUMERIC if k in p}
    if _dollar_run():  # the dollar run's price is the seller's own UCP catalog's (US cents), the one place a dollar price is written
        from ucp import catalog as ucp_catalog

        v = ucp_catalog.demo_catalogs().get(seller)
        v = v.variant(product) if v is not None else None
        if v is None:
            raise ValueError(f"{seller} lists {product!r} for scenario B, but its UCP catalog does not")
        out["price_msat"] = v["price_cents"]
    return out


def _dollar_run() -> bool:
    return os.environ.get("ARD_RAIL") == "ucp"


def window_months(card: dict | None) -> int | None:
    """The card's window in months, or None for an all-time card or none."""
    w = (card or {}).get("window") or {}
    return w.get("months") if isinstance(w.get("months"), int) else None


def _iso(at: datetime) -> str:
    return at.strftime("%Y-%m-%dT%H:%M:%SZ")


def offer_members(to_key: str, item: str, terms: dict[str, int], pack_digest: str, adjudicator: dict,
                  terms_pack: dict[str, str], due_s: int = 86400, window_s: int = 7 * 86400) -> dict:
    """A seller's offer (or counter) to ``to_key`` on ``terms``: the buyer owes the price, the seller delivers under its
    deal terms pack, and a battery minimum with warranty days becomes a row of its own whose contest window lasts the
    warranty. The other numeric terms are the offer's conditions, as text."""
    now = datetime.now(timezone.utc)
    due, end = _iso(now + timedelta(seconds=due_s)), _iso(now + timedelta(seconds=window_s))
    # the delivery is due within the agreed delivery days, and a warranty runs from then (Codex on #1920)
    ships = now + timedelta(days=terms["delivery_days"]) if "delivery_days" in terms else now + timedelta(seconds=due_s)
    price = terms["price_msat"]
    rows = [{"id": pt.PAID, "owed_by": "buyer", "owed": {"amount_minor": price, "currency": pt.CURRENCY},
             "recomputed": True, "due": {"at": due}, "window_end": {"at": end}},
            {"id": pt.DELIVERED, "owed_by": "seller", "owed": terms_pack, "due": {"at": _iso(ships)},
             "window_end": {"at": max(end, _iso(ships))}}]
    if "battery_min_pct" in terms and "warranty_days" in terms:
        rows.append({"id": WARRANTY, "owed_by": "seller",
                     "owed": {"battery_min_pct": terms["battery_min_pct"], "days": terms["warranty_days"]},
                     "due": {"at": _iso(ships)},
                     "window_end": {"at": _iso(ships + timedelta(days=terms["warranty_days"]))}})
    return {"role": "seller", "to": to_key,
            "terms": {"item": item, "price_minor": price, "currency": pt.CURRENCY,
                      "conditions": {k: str(v) for k, v in terms.items() if k != "price_msat"}},
            "pack_digest": pack_digest, "agree_by": _iso(now + timedelta(days=2)),
            "terms_rows": {"rows": rows, "named": {}},
            "adjudicator": adjudicator, "forums": [pt.FORUM],
            "witnesses": [{"key_id": pt.WITNESS_KEY, "url": pt.WITNESS_URL}] if pt.witnessed() else []}


def terms_of(offer_doc: dict) -> dict[str, int]:
    """The numeric terms an offer file carries: its price and its conditions read back as whole numbers."""
    body = offer_doc["agent_input"]["body"]
    out = {"price_msat": body["terms"]["price_minor"]}
    for k, v in (body["terms"].get("conditions") or {}).items():
        if k in NUMERIC and isinstance(v, str) and v.isdigit():
            out[k] = int(v)
    return out


@dataclass
class Thread:
    """One negotiation as the seller keeps it (``<party>/b/<thread>.json``)."""
    thread: str
    buyer: str
    key_id: str
    product: str
    record: dict
    months: int | None = None
    rounds: int = 0
    offers: dict[str, dict] = field(default_factory=dict)  # deal id -> {"digest", "terms"}: the seller's own offers
    standing: str = ""  # the deal id of the seller offer that stands
    mandates: list[int] = field(default_factory=list)  # the amounts the buyer's checked yes covers
    samples_gone: bool = False  # the card's window has passed the sample history (samples_gone)
    agreed: str = ""
    agreed_terms: dict[str, int] = field(default_factory=dict)  # the terms both sides agreed (a warranty claim reads them)


class SellerB:
    """A scenario B seller over its party ``p``: ``terms`` is its owner's offer-terms file, ``adjudicator`` and
    ``terms_pack`` what its offers name. :meth:`step` takes every file waiting for it once."""

    def __init__(self, home: Path, p: pt.Party, terms: ot.OfferTerms, adjudicator: dict, terms_pack: dict[str, str]):
        self.home, self.p, self.t = Path(home), p, terms
        self.adjudicator, self.terms_pack = adjudicator, terms_pack
        self.dir = p.dir / "b"
        self.lines: list[str] = []
        #: whether :meth:`step` keeps the buyer's confirming agreement (a seller agent keeps it in its own step)
        self.keeps_agreements = True
        #: where a line is also told (a seller agent's activity), besides :attr:`lines` and the party's log
        self.tell: Callable[..., None] | None = None

    # -- what the seller keeps -----------------------------------------------------------------------------

    def _thread_file(self, thread: str) -> Path:
        return self.dir / f"{thread}.json"

    def thread(self, thread: str) -> Thread:
        return Thread(**json.loads(self._thread_file(thread).read_text()))

    def _save(self, th: Thread) -> None:
        wire.write_atomic(self._thread_file(th.thread), json.dumps(asdict(th)).encode())
        for deal_id in th.offers:
            wire.write_atomic(self.dir / "deal" / deal_id, th.thread.encode())

    def thread_of(self, deal_id: str) -> Thread | None:
        f = self.dir / "deal" / deal_id
        return self.thread(f.read_text()) if f.is_file() else None

    def _done(self, key: str) -> bool:
        return (self.dir / "handled" / key).exists()

    def _mark(self, key: str) -> None:
        wire.write_atomic(self.dir / "handled" / key, b"")

    def tell_as(self, plain: str, narrated: str, once: str = "") -> None:
        """One event: the first-person line under ``ARD_NARRATE=1``, else the plain one. ``once`` names the step for a
        line that two deals can word the same, so the window's activity does not take the second for a repeat."""
        self.say(narrated if NARRATE else plain, once)

    def say(self, line: str, once: str = "") -> None:
        self.lines.append(line)
        self.p.log(line)
        if self.tell is not None:
            if once:
                self.tell(line, once)
            else:
                self.tell(line)

    # -- the wire ------------------------------------------------------------------------------------------

    def _bind(self, th: Thread, deal_id: str) -> None:
        """Over MCP, the endpoint answers a deal id only to the key it is bound to: the seller binds each id it makes
        (its offers) or answers (the buyer's counters) to the negotiation's buyer key, which the ask bound."""
        wire.write_atomic(self.dir / "deal" / deal_id, th.thread.encode())
        if wire.transport() == "mcp":
            seller_mcp.SellerEndpoint(self.home, self.p.name).bind(deal_id, th.key_id, th.buyer)

    def _answer(self, th: Thread, under: str, doc: dict) -> None:
        f = Path(self.p.tmp("answer.json"))
        f.write_text(json.dumps(doc))
        wire.hand_to_buyer(self.home, self.p.name, th.buyer, under, ANSWER, f)

    def step(self) -> None:
        """Take every ask, counter and acceptance waiting, each once."""
        for kind, take in ((ASK, self._ask), (COUNTER, self._counter), (ACCEPT, self._accept), (AGREE, self._confirmed),
                           (CLAIM, self._claim), (RETURN, self._return)):
            if kind == AGREE and not self.keeps_agreements:
                continue
            for deal_id, f in wire.pending(self.home, self.p.name, kind):
                # by its content too: a second counter to the offer that still stands has that offer's file name
                # (the buyer counters again after a decline, within max_rounds)
                mark = f"{deal_id}.{kind}.{hashlib.sha256(f.read_bytes()).hexdigest()[:16]}"
                if self._done(mark):
                    continue
                try:
                    with self._agreeing():  # every negotiation step, against the owner's answer (Codex on #1920)
                        take(deal_id, json.loads(f.read_text()))
                except (ValueError, KeyError, IndexError, TypeError, AttributeError, pt.Refused) as exc:
                    # a file that is not what its kind is, or one capsulectl refused, is not taken, once: it never
                    # holds up the files after it (as flow.SellerAgent._guard)
                    self.p.log(f"a {kind} for {deal_id} was not taken: {exc!r}")
                    self.say(f"the buyer's {kind} for {deal_id[5:13]} could not be taken")
                self._mark(mark)

    # -- reading the buyer ---------------------------------------------------------------------------------

    def _bundle(self, doc: dict | None, name: str) -> Path | None:
        if not doc:
            return None
        f = Path(self.p.tmp(name))
        f.write_bytes(wire.signed_bytes(doc))
        return f

    def read_buyer(self, card: dict | None, key_id: str) -> tuple[ot.BuyerRecord, int | None]:
        """The buyer's record from the card it sent: ``no_record`` when none came, or the card does not verify, is not
        signed by the buyer's key, or is not a ``standard_history/6`` card (design note §3.3 step 3: not refused for that)."""
        f = self._bundle(card, "buyer-card.json")
        if f is None:
            return ot.record_of(None, "unavailable"), None
        out = self.p.verify(f, report_on_fail=True)
        try:
            body, _, signer = flow.read_card(f)
        except (ValueError, KeyError, IndexError, TypeError):
            return ot.record_of(None, "invalid"), None
        if out.get("verdict") != "VALID" or signer != key_id or body.get("derivation") != pt.CARD_DERIVATION:
            return ot.record_of(None, "invalid"), None
        try:
            return ot.record_of(body, "verified"), window_months(body)
        except ot.TermsError:
            return ot.record_of(None, "invalid"), None

    def _mandate_ok(self, th: Thread, bundle: dict | None, amount: int) -> bool:
        if amount in th.mandates:
            return True
        f = self._bundle(bundle, "mandate.json")
        if f is None or az.check_mandate(self.p, f, th.key_id, th.thread, amount):
            return False
        th.mandates.append(amount)
        return True

    def card_rows(self, th: Thread) -> str:
        """The card rows the shop relies on, as a person reads them (``as buyer 7, disputes lost 0``); ``""`` with no card
        it could check."""
        r = ot.BuyerRecord(**th.record)
        if r.state != "verified":
            return ""
        return _rows_text(ot.rows_read(self.t, r)) + _sample(th)

    def rows_line(self, th: Thread) -> str:
        r = ot.BuyerRecord(**th.record)
        if r.state != "verified":
            return "no checked History card from the buyer, so no record"
        rows = _rows_text(ot.rows_read(self.t, r))
        return f"the buyer's History card: {rows}{_sample(th)}"

    def standing_words(self, th: Thread) -> str:
        """Why the file's standing approval covers this buyer, as both windows say it when the shop agrees (Sherlock2 on
        #1920, Buzz ec7aa63c): the deals as buyer on record in the card's window, labelled when they are sample history."""
        return ot.standing_line(ot.BuyerRecord(**th.record), th.months or 0) + _sample(th, rows=False)

    # -- making offers -------------------------------------------------------------------------------------

    def _offer(self, th: Thread, terms: dict[str, int], counter_to: str = "") -> dict:
        item = catalog()[self.p.name][th.product]["title"]
        pack = flow.seller_decision(terms["price_msat"])["pack"]["digest"]
        members = offer_members(th.key_id, item, terms, pack, self.adjudicator, self.terms_pack)
        out = self.p.tmp("seller-offer.json")
        done = self.p.run("offer", "--input", self.p.write("seller-offer-in.json", members), "--out", out,
                          *(["--counter-to", counter_to] if counter_to else []))
        th.offers[done["deal_id"]] = {"digest": done["offer"], "terms": terms}
        th.standing = done["deal_id"]
        self._bind(th, done["deal_id"])
        return {"deal_id": done["deal_id"], "digest": done["offer"], "file": json.loads(Path(out).read_text())}

    def _ask(self, thread: str, ask: dict) -> None:
        """The opening offer: the listing, or the file's per-buyer terms for this buyer's record with no dialog when the
        file has standing approval (Sherlock2, 2026-12-15, evidencebook#1818 issuecomment-7739995283), citing the digest
        and the card rows behind them."""
        wire.check_names(thread, name=ask["buyer"])
        product = ask["product"]
        if product not in catalog().get(self.p.name, {}):
            raise pt.Refused(f"{self.p.name} does not list {product!r}")
        record, months = self.read_buyer(ask.get("card"), ask["key_id"])
        th = new_thread(thread, ask, product, record, months)
        base = listed(self.p.name, product)
        sealed = az.sealed_digest(self.p, self.t)
        mandate = self._mandate_ok(th, ask.get("mandate"), base["price_msat"])
        offered = ot.per_buyer_offer(self.t, record, sealed, mandate, months)  # asked once: terms and rule are one answer
        extra = None if offered["needs_owner"] else offered["per_buyer"]
        terms = {**base, **(extra or {})}
        o = self._offer(th, terms)
        who = cast.label(th.buyer)
        why = {"rows": self.rows_line(th)}
        if extra is not None:
            why |= {"cites": self.t.digest, "per_buyer": record.kind}
            if offered["used_returns_rule"]:
                u = self.t.used_returns_rule
                # Sherlock's approved line (Buzz 19cc8def), with the sample label where the count includes the seeded return
                sample = _returns_sample(th, record.used_returns)
                why["rule"] = (f"Returns are free. Our terms: with {u['min']} or more used returns in the last {u['months']} "
                               "months, we refund after inspecting the item, not at drop-off. Your History card shows "
                               f"{record.used_returns}, both recorded by you and the seller.{sample} Terms file: "
                               f"{self.t.digest[:12]}.")
        self._answer(th, thread, {"kind": "offer", "file": o["file"], "deal_id": o["deal_id"], "terms": terms, "why": why})
        self._save(th)
        rows = self.card_rows(th)
        if NARRATE:
            self.say(f"{who} found my listing and asked for my offer.")
            self.say(f"I read {who}'s History card: {rows}.{wording.taken_in_only(rows)}" if rows else
                     f"I have no History card from {who} that I could check, so I treat {who} as having no record.")
        self.tell_as(f"offered {catalog()[self.p.name][th.product]['title']} to {who}: {terms_words(terms)}"
                     + (" (per-buyer terms under the sealed terms file)" if extra else " (the listing)"),
                     f"I offered {who} {terms_words(terms)}.")

    # -- a counter -----------------------------------------------------------------------------------------

    def _counter(self, answered: str, doc: dict) -> None:
        th = self.thread_of(answered)
        if th is None or answered not in th.offers:
            raise pt.Refused("a counter to an offer this seller did not make")
        if th.agreed:  # one agreement per thread: nothing is countered after it (Codex on #1920)
            raise pt.Refused("a counter in a negotiation already agreed")
        f = self._bundle(doc["file"], "buyer-counter.json")
        got = self.p.receive(f)
        deal_id = got.get("deal_id") or doc["file"]["agent_input"]["body"].get("deal_id", "")
        counter = doc["file"]
        asked_all = terms_of(counter)
        standing = th.offers[answered]["terms"]
        asked = {k: v for k, v in asked_all.items() if standing.get(k) != v}
        mandate = self._mandate_ok(th, doc.get("mandate"), asked_all["price_msat"])
        sealed = az.sealed_digest(self.p, self.t)
        d = ot.decide_counter(self.t, ot.BuyerRecord(**th.record), th.product, standing, asked, th.rounds, sealed, mandate)
        if _dollar_run() and d.action != "decline" and d.terms["price_msat"] > listed(self.p.name, th.product)["price_msat"]:
            # the UCP checkout's agreed price is at most the list price (ucp.checkout.issue_code): decline before the owner is asked
            d = ot.Decision("decline", standing, "a price above the listing cannot be agreed")
        th.rounds += 1
        digest = flow.digest_of(counter)
        self._bind(th, deal_id)
        who = cast.label(th.buyer)
        asked_words = f"{who} asked for {terms_words(asked)}."
        if d.action == "agree":
            self._agree(th, deal_id, digest, d.terms, under=deal_id, why={"cites": d.cites, "reason": d.reason,
                                                                          "rows": self.rows_line(th),
                                                                          "standing": self.standing_words(th)},
                        narrated=f"{asked_words} I agreed, within my owner's sealed terms.")
        elif d.action == "ask_owner":
            # what the buyer asked, from the offer it answered (the owner's dialog shows each change; Sherlock2 on
            # #1920, Buzz 45cda9fa), and the card rows the shop relies on, or none when it has no checked card
            q = {"pack": self.t.digest, "thread": th.thread, "buyer": th.buyer, "counter": deal_id, "digest": digest, "answered": answered, "terms": d.terms,
                 "counter_terms": d.counter, "rows": self.rows_line(th), "reason": d.reason,
                 "asked": {k: [standing.get(k), v] for k, v in asked.items()}, "card": self.card_rows(th)}
            wire.write_atomic(self.dir / "owner" / f"{deal_id}.json", json.dumps(q).encode())
            # no terms: nothing from the terms file reaches the buyer before the owner answers (actionstate#2167)
            self._answer(th, deal_id, {"kind": "held", "deal_id": deal_id,
                                       "why": {"reason": "the seller is asking its owner"}})
            self.tell_as(f"asked you about {who}'s counter: {terms_words(asked)}", f"{asked_words} I asked my owner.")
        else:
            # one sentence to the buyer whatever the pack's reason: a reason that changes with the ask would show
            # where a limit is (actionstate#2167). The reason stays in the seller's own log and window.
            self._decline(th, deal_id, digest, d.reason, told=DECLINED,
                          narrated=f"{asked_words} I declined because {reason_words(d.reason)}; my offer stands.")
        self._save(th)

    def _decline(self, th: Thread, deal_id: str, digest: str, reason: str, narrated: str = "",
                 told: str = "") -> None:
        out = self.p.tmp("decline.json")
        self.p.run("offer", "decline", digest, "--reason", "other", "--out", out)
        stands = th.offers[th.standing]
        self._answer(th, deal_id, {"kind": "decline", "file": json.loads(Path(out).read_text()), "deal_id": deal_id,
                                   "stands": {"deal_id": th.standing, "digest": stands["digest"], "terms": stands["terms"]},
                                   "why": {"reason": told or reason}})
        self.tell_as(f"declined {cast.label(th.buyer)}'s counter ({reason_words(reason)}); the offer stands: "
                     f"{terms_words(stands['terms'])}",
                     narrated or f"I declined because {reason_words(reason)}; my offer stands.")

    def _agree(self, th: Thread, deal_id: str, digest: str, terms: dict[str, int], under: str, why: dict,
               narrated: str = "") -> None:
        code = self._price_code(th, deal_id, terms["price_msat"])  # before the agreement: a refused code leaves nothing agreed
        self.p.admit(deal_id, flow.seller_decision(terms["price_msat"]))
        # the agreed terms are the owner's (its terms file's standing approval, or its yes), so the shop's own check
        # at delivery reads them as asked, not as the agent's picks it would pause on
        item = catalog()[self.p.name][th.product]["title"]
        self.p.intent(deal_id, f"sell {item} on the agreed terms: {terms_words(terms)}", "service", ["commit"], None,
                      "the buyer", refundable=terms.get("return_days", 0) > 0, asked={"item": item, "conditions": {k: str(v) for k, v in terms.items()
                                                                       if k != "price_msat"}})
        done = self.p.agree(digest)
        th.agreed, th.agreed_terms = deal_id, dict(terms)
        self._answer(th, under, {"kind": "agree", "file": json.loads(Path(done["file"]).read_text()), "deal_id": deal_id,
                                 "terms": terms, "why": why, **({"code": code} if code else {})})
        self.tell_as(f"agreed with {cast.label(th.buyer)}: {terms_words(terms)}"
                     + (f", citing the sealed terms file {why['cites'][:12]}" if why.get("cites") else "")
                     + (f"; on {cast.label(th.buyer)}'s record: {why['standing']}{'.' + wording.taken_in_only(why['standing']) if wording.taken_in_only(why['standing']) else ''}"
                        if why.get("standing") else ""),
                     narrated or f"I agreed to {terms_words(terms)}.")

    def _price_code(self, th: Thread, deal_id: str, price: int) -> str | None:
        """On the dollar run, the single-use code that carries the agreed price to this seller's UCP checkout (design note 3.1), bound
        to the negotiation's buyer key, the product, one unit, the price and this deal's own id; None on the older runs. It travels
        beside the signed agreement, in the answer (the signed file cannot carry it without a new AAC extension version)."""
        if not _dollar_run():
            return None
        from ucp import catalog as ucp_catalog
        from ucp import checkout as ucp_checkout

        return ucp_checkout.issue_code(ucp_checkout.CodeBook(ucp_checkout.codes_path(self.home, self.p.name)),
                                       ucp_catalog.demo_catalogs()[self.p.name], th.key_id, th.product, 1, price, deal_id)

    def _confirmed(self, deal_id: str, doc: dict) -> None:
        """The buyer's agreement after the seller agreed to its counter: kept, so both hold the agreement."""
        th = self.thread_of(deal_id)
        if th is None or th.agreed != deal_id:
            raise pt.Refused("an agreement to a deal this seller did not agree")
        self.p.receive(self._bundle(doc, "buyer-agree.json"))
        self.say(f"{cast.label(th.buyer)} agreed too: the deal is agreed by both")

    # -- the owner -----------------------------------------------------------------------------------------

    def owner_questions(self) -> list[dict]:
        """The counters waiting for the owner's yes, oldest first."""
        d = self.dir / "owner"
        files = sorted(d.glob("deal-*.json"), key=lambda f: f.stat().st_mtime) if d.is_dir() else []
        return [json.loads(f.read_text()) for f in files]

    def owner_answer(self, counter: str, yes: bool) -> str:
        """The owner's answer to the question about ``counter``: a yes agrees (inside the bounds) or counters at the
        file's ``counter_at``; a no, or no answer, declines the buyer's counter and the standing offer stays (step 3a)."""
        with self._agreeing():  # one agreement per thread, against the buyer's acceptance (:meth:`_accept`)
            return self._owner_answer(counter, yes)

    def _agreeing(self) -> threading.RLock:
        """Held while a negotiation changes: the owner's answer runs in another thread of the seller's window than the
        buyer's ask, counter and acceptance (:meth:`step`), and each reads and saves the whole thread (Codex on #1920)."""
        return self.__dict__.setdefault("_agreeing_lock", threading.RLock())

    def _pack_now(self) -> str:
        """The digest of the pack as it is on disk now; "" when it cannot be read."""
        try:
            return ot.load_pack(self.t.pack).digest
        except ot.TermsError:
            return ""

    def _owner_answer(self, counter: str, yes: bool) -> str:
        f = self.dir / "owner" / f"{counter}.json"
        q = json.loads(f.read_text())
        th = self.thread(q["thread"])
        if th.agreed:  # the buyer accepted a standing offer meanwhile: one agreement per thread (Codex on #1920)
            f.unlink()
            return "closed"
        why = {"rows": q["rows"], "owner": "yes" if yes else "no"}
        if not yes:
            self._decline(th, counter, q["digest"], "the owner didn't say yes",
                          narrated="My owner didn't say yes, so I signed a decline; my offer stands.")
        elif q.get("pack") != self._pack_now():  # the owner said yes to what another pack's rules asked
            self._decline(th, counter, q["digest"], "the offer terms changed since you were asked", told=DECLINED,
                          narrated="My offer terms changed since I asked, so I signed a decline; my offer stands.")
            self._save(th)
            f.unlink()
            return "declined"
        elif q["counter_terms"] and ot.worse_for_buyer(q["terms"], th.offers[th.standing]["terms"]):
            # another counter moved the standing offer since the owner was asked: never a counter worse than it
            self._decline(th, counter, q["digest"], "the offer that stands is better for you",
                          narrated="The offer that stands is now better than this counter, so I signed a decline.")
            self._save(th)
            f.unlink()
            return "declined"
        elif q["counter_terms"]:
            o = self._offer(th, q["terms"], counter_to=q["digest"])
            self._answer(th, counter, {"kind": "offer", "file": o["file"], "deal_id": o["deal_id"], "terms": q["terms"],
                                       "why": why})
            self.tell_as(f"countered {cast.label(th.buyer)} with your yes: {terms_words(q['terms'])}",
                         f"My owner said yes, so I sent {cast.label(th.buyer)} a signed counter: {terms_words(q['terms'])}.")
        else:
            self._agree(th, counter, q["digest"], q["terms"], under=counter, why=why,
                        narrated=f"My owner said yes, so I agreed to {terms_words(q['terms'])}.")
        self._save(th)
        f.unlink()
        return "agreed" if yes and not q["counter_terms"] else "countered" if yes else "declined"

    # -- a warranty claim ----------------------------------------------------------------------------------

    def _shipped_battery(self, deal_id: str) -> int | None:
        """The battery figure this deal's own delivery record states (the record this seller's act mark for the deal
        names), or None: with no such record, nothing is said to have been shipped at any figure (actionstate#3078)."""
        mark = self.p.dir / "handled" / f"{deal_id}.act"
        record = Path(mark.read_text()) if mark.is_file() else None
        observed = flow._record_body(record).get("observed", "") if record and record.is_file() else ""
        found = re.search(r"^delivered:\w*?battery_(\d+)", observed)
        return int(found.group(1)) if found else None

    def _claim(self, deal_id: str, doc: dict) -> None:
        """A buyer's warranty claim on an agreed deal: held for the owner, with the agreed floor and days, what the shop
        shipped and what the buyer says it reads now. Nothing is signed until the owner says yes."""
        th = self.thread_of(deal_id)
        if th is None or th.agreed != deal_id or doc["row"] != WARRANTY:
            raise ValueError("a claim names an agreed deal's warranty row")
        terms = th.agreed_terms
        shipped = self._shipped_battery(deal_id)
        q = {"deal_id": deal_id, "buyer": th.buyer, "reads_pct": int(doc["battery_pct"]),
             "floor_pct": int(terms["battery_min_pct"]), "days": int(terms["warranty_days"]),
             "shipped_pct": shipped}
        wire.write_atomic(self.dir / "claims" / f"{deal_id}.json", json.dumps(q).encode())
        self.tell_as(f"{cast.label(th.buyer)} claims the warranty on deal {deal_id[5:13]}: the battery reads {q['reads_pct']}% now; "
                     "your owner is asked",
                     f"{cast.label(th.buyer)} says the battery now reads {q['reads_pct']}% and claims the warranty. I "
                     "asked my owner.")

    def _return(self, deal_id: str, doc: dict) -> None:
        """The buyer's return of the item on an agreed deal: take its sealed record, then seal this shop's own, paired with
        it (``--answers``), stating the condition the buyer's record states (this scripted shop finds what the buyer says;
        a real shop's owner would say what it found). Returns stay free: only a return both sides record as used counts
        toward the buyer's used returns."""
        th = self.thread_of(deal_id)
        if th is None or th.agreed != deal_id:
            raise ValueError("a return names an agreed deal")
        # what the signed record says, never the wrapper's fields: its deal, its act (the condition) and its own id
        rec = pt.return_record({"record": doc["file"]["record"]})
        condition = rec["act"].removeprefix("return_")
        if rec["deal_id"] != deal_id or rec["act"] not in ("return_used", "return_unused") or rec["answers"]:
            raise ValueError("a return is the buyer's own first record on this deal, used or unused")
        self.p.receive(self._bundle(doc["file"], "buyer-return.json"))
        f, _ = self.p.perform_return(deal_id, f"return_received_{condition}", th.product, "the buyer",
                                     answers=rec["record_id"])
        wire.hand_to_buyer(self.home, self.p.name, th.buyer, deal_id, "return-received", f)
        self.tell_as(f"{cast.label(th.buyer)} returned the item on deal {deal_id[5:13]}: your shop recorded it received, {condition}",
                     f"{cast.label(th.buyer)} returned the item. I recorded it received, {condition}.")

    def claims(self) -> list[dict]:
        """The warranty claims waiting for the owner's answer, oldest first."""
        d = self.dir / "claims"
        files = sorted(d.glob("deal-*.json"), key=lambda f: f.stat().st_mtime) if d.is_dir() else []
        return [json.loads(f.read_text()) for f in files]

    def claim_answer(self, deal_id: str, yes: bool) -> str:
        """The owner's answer to a claim. A yes signs the shop's statement that the warranty row was not met and hands
        it to the buyer; the adjudicator then rules on that statement. A no (or none) signs nothing, and nothing is
        ruled automatically: the case needs a person."""
        f = self.dir / "claims" / f"{deal_id}.json"
        q = json.loads(f.read_text())
        if yes:
            st = self.p.statement(deal_id, {WARRANTY: "not_met"})
            wire.hand_to_buyer(self.home, self.p.name, q["buyer"], deal_id, "statement", st)
            # the adjudicator's request is answered again, with this statement in the book (adjudicator.needs_person)
            adj.answer_again(self.p, deal_id)
            self.tell_as(f"your owner accepted the warranty claim on deal {deal_id[5:13]}: your shop signed that the "
                         "warranty was not met",
                         "My owner accepted the claim, so I signed that the warranty was not met.", once=f"claim {deal_id}")
        else:
            self.tell_as(f"your owner did not accept the warranty claim on deal {deal_id[5:13]}: nothing was signed, "
                         "and the case needs a person",
                         "My owner didn't accept the claim. I signed nothing, and the case needs a person.",
                         once=f"claim {deal_id}")
        f.unlink()
        return "accepted" if yes else "not accepted"

    # -- the buyer accepts a seller offer ------------------------------------------------------------------

    def _accept(self, deal_id: str, doc: dict) -> None:
        """The buyer agreed first to this seller's offer (it received the last offer): with its yes for the price, the
        seller agrees too; without one, nothing is agreed (no yes, no agreement)."""
        with self._agreeing():
            self._accept_locked(deal_id, doc)

    def _accept_locked(self, deal_id: str, doc: dict) -> None:
        th = self.thread_of(deal_id)
        if th is None or deal_id not in th.offers:
            raise pt.Refused("an acceptance of an offer this seller did not make")
        if th.agreed and th.agreed != deal_id:  # the owner agreed to a counter first: one agreement per thread
            raise pt.Refused("this negotiation is already agreed on other terms")
        terms = th.offers[deal_id]["terms"]
        if not self._mandate_ok(th, doc.get("mandate"), terms["price_msat"]):
            self._answer(th, deal_id, {"kind": "held", "deal_id": deal_id, "terms": terms,
                                       "why": {"reason": "no yes from the buyer that this amount is within its mandate"}})
            self._save(th)
            return
        self.p.receive(self._bundle(doc["file"], "buyer-accept.json"))
        self._agree(th, deal_id, th.offers[deal_id]["digest"], terms, under=deal_id, why={"rows": self.rows_line(th)})
        self._save(th)
