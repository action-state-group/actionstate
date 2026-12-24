#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""Generate the standard history vectors (``spec/standard-history-v0.md``, cited as SH).

Each case is one card with what a verifier may hold beside it: the policy's window and digest
(SH §5.1), the anchor (SH §6 ``as_of``) and the deal entries (SH §5.2). SH §6 lists the
negatives. ``vectors.json`` holds the ``standard_history/1`` cases; ``vectors-2.json`` holds the
``standard_history/2`` cases, ``vectors-3.json`` the ``standard_history/3`` ones (SH §11),
``vectors-4.json`` the ``standard_history/4`` ones (SH §12), ``vectors-5.json`` the
``standard_history/5`` ones (SH §14), ``vectors-6.json`` the ``standard_history/6`` ones (SH §15) and
``vectors-7.json`` the ``standard_history/7`` ones (SH §16), ``vectors-8.json`` the ``standard_history/8``
ones (SH §17), each naming the token it is checked under in
``inputs.derivation``.

Every card and every expected property is stated here by hand from SH §4 to §6. The script
imports no implementation: ``deal/python/tests/test_standard_history_v0_vectors.py`` runs the Python
reference (``actionstate_deal.standard_history_card``) and ``go/standardhistory`` runs the Go one
against these files.

Output: ``vectors/standard-history-v0/`` (or ``--out DIR``). Deterministic: no clock, no
randomness; every digest is a label digest for these vectors only. ``README.md`` is never
rewritten; every file in the directory is listed in ``SHA256SUMS``. Standard library only.
"""
from __future__ import annotations

import argparse
import copy
import hashlib
import json
from pathlib import Path
from typing import Any

import history_frame

ROOT = Path(__file__).resolve().parents[2]
DEFAULT_OUT = ROOT / "testdata" / "standard-history-v0"
SET = "aac-standard-history-v0"
SPEC = "spec/standard-history-v0.md"
GENERATOR = "python/scripts/generate_standard_history_v0_vectors.py"
STATUS = ("Conformance vectors for the informational Standard History Derivation v0 "
          "(spec/standard-history-v0.md), standard_history/1. Every digest is a label digest for these "
          "vectors only.")
STATUS_2 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/2: deals without a recorded amount. Every "
            "digest is a label digest for these vectors only.")
STATUS_3 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/3: deals counted from their term rows, with "
            "the remedied and not-honoured counts and the coverage start. Every digest is a label digest for these vectors only.")
STATUS_4 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/4: /3 with no deal left out for want of a "
            "witness time. Every digest is a label digest for these vectors only.")
STATUS_5 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/5: /4 counting every deal in the window, shop "
            "purchases paid up front included. Every digest is a label digest for these vectors only.")
STATUS_6 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/6: /5 with the counts by kind: returns by who "
            "recorded them, condition claims, deliveries by who confirmed them, and rows whose kind is not "
            "stated. Every digest is a label digest for these vectors only.")
STATUS_7 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/7: /6 with each dispute's outcome counted as "
            "provisional or final. Every digest is a label digest for these vectors only.")
STATUS_8 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/8: /7 with two seller tallies: the disputes "
            "received on deals the holder provided that are still unanswered with the response window passed, or that "
            "still wait for an answer, and those deals by the forum classes their agreements name. Every digest is a label digest for these vectors only.")
STATUS_9 = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md), standard_history/9 (SH §18).")
STATUS_F = ("Conformance vectors for the informational Standard History Derivation v0 "
            "(spec/standard-history-v0.md section 16.1): a ruling's finality as of the card's time, from its "
            "mark, its challenge_by and a challenge. Every time is a UTC time to the second.")
SH1, SH2, SH3, SH4 = "standard_history/1", "standard_history/2", "standard_history/3", "standard_history/4"
SH5 = "standard_history/5"
SH6 = "standard_history/6"
SH7 = "standard_history/7"
SH8 = "standard_history/8"
SH9 = "standard_history/9"
PROPERTIES = ("card_form", "counts_integral", "denominator", "window_from_policy", "as_of",
              "counts_recompute")


def label(text: str) -> str:
    return hashlib.sha256(f"standard-history-v0 vectors: {text}".encode()).hexdigest()


ANCHOR = label("the anchor of the holder's stream")
ANCHOR_TIME = "2026-10-28T12:00:00Z"
FIRST_CHECKPOINT = "2026-03-04T09:00:00Z"
AS_OF = {"anchor": ANCHOR, "anchor_time": ANCHOR_TIME, "first_checkpoint_time": FIRST_CHECKPOINT}
POLICY_3M = {"digest": label("the holder's policy, window 3 months"), "window": {"months": 3}}
# 30000 months back from 2026 is before year 1: every deal is after the start (SH §5.1).
POLICY_FAR = {"digest": label("the holder's policy, window 30000 months"), "window": {"months": 30000}}
POLICY_ALL = {"digest": label("the holder's policy, window everything"), "window": {"all": True}}


def amount(value: str, code: str, scale: int) -> dict:
    """SR "Amounts". The band is the asset code, so these are real codes; the deals are not real."""
    return {"assetCode": code, "assetScale": scale, "value": value}


def deal(ref: str, agreed_at: str, role: str, amt: dict | None, outcome: str, happened: str,
         cls: str | None, disputes: tuple = ()) -> dict:
    """A deal entry (SH §5.2). ``amt`` None is an unpriced deal (/2 only): the entry has no amount."""
    d = {"deal": ref, "agreed_at": agreed_at, "role": role, "amount": amt, "outcome": outcome,
         "happened": happened,
         "disputes": [{"side": s, "outcome": o, "forum": f} for s, o, f in disputes]}
    if amt is None:
        del d["amount"]
    if cls is not None:
        d["counterparty_class"] = cls
    return d


# The holder's stream at the anchor. With the 3-month window, S is 2026-07-28T12:00:00Z (SH §5.1).
DEALS = [
    # 45.00 USD: decade 1.
    deal("deal-01", "2026-09-02T10:00:00Z", "provided", amount("4500", "USD", 2), "held", "stamped_by_both",
         "person_agent"),
    # 120.00 USD: decade 2.
    deal("deal-02", "2026-08-15T10:00:00Z", "bought", amount("12000", "USD", 2), "held", "receipt_only",
         "business_agent", (("raised", "for", "rail"),)),
    # No counterparty_class: counted, and in class_missing. 18.50 USD: decade 1.
    deal("deal-03", "2026-10-20T10:00:00Z", "provided", amount("1850", "USD", 2), "undecided", "no_record",
         None, (("received", "open", "network"),)),
    # Agreed exactly at S: in the window. 9.99 EUR: decade 0.
    deal("deal-04", "2026-07-28T12:00:00Z", "bought", amount("999", "EUR", 2), "did_not_hold", "stamped_by_both",
         "person_agent", (("raised", "split", "auto"),)),
    # A shop purchase paid up front: in the window, not counted. Its dispute counts nowhere.
    deal("deal-05", "2026-09-10T10:00:00Z", "bought", amount("6000", "USD", 2), "held", "receipt_only",
         "shop_preauth", (("received", "open", "rail"),)),
    deal("deal-06", "2026-10-01T10:00:00Z", "bought", amount("500", "USD", 2), "held", "receipt_only",
         "shop_preauth"),
    # One second before S: outside a 3-month window, inside "all". 300 USD: decade 2.
    deal("deal-07", "2026-07-28T11:59:59Z", "provided", amount("300", "USD", 0), "held", "stamped_by_both",
         "person_agent"),
    # 21000 millisatoshi (21 sat): 5 digits, scale 11, so decade 5 - 11 - 1 = -7.
    deal("deal-08", "2026-10-27T10:00:00Z", "provided", amount("21000", "BTC", 11), "held", "receipt_only",
         "business_agent"),
]


def tally(of: int, **parts: int) -> dict:
    return {"of": of, **parts}


def band(currency: str, decade: int | None, of: int, held: int = 0, did_not_hold: int = 0, undecided: int = 0) -> dict:
    return {"currency": currency, "decade": decade, "of": of, "held": held, "did_not_hold": did_not_hold,
            "undecided": undecided}


def disputes_tally(of: int, outcomes: dict, forums: dict) -> dict:
    by_outcome = {o: 0 for o in ("open", "for", "against", "split", "no_finding", "withdrawn")}
    by_outcome.update(outcomes)
    by_forum = {f: 0 for f in ("auto", "network", "rail", "external")}
    by_forum.update(forums)
    return {"of": of, "by_outcome": {"of": of, **by_outcome}, "by_forum": {"of": of, **by_forum}}


NO_DISPUTES = {"raised": disputes_tally(0, {}, {}), "received": disputes_tally(0, {}, {})}


def card(*, holder_kind: str = "person", controller_class: str = "person_declared", window: dict,
         policy: str, in_window: dict, class_missing: dict, outcomes: dict, bands: list, roles: dict,
         happened: dict, disputes: dict) -> dict:
    return {"derivation": "standard_history/1", "holder_kind": holder_kind, "controller_class": controller_class,
            "anchor": ANCHOR, "since": "2026-03", "window": window, "policy": policy,
            "in_window": in_window, "class_missing": class_missing, "outcomes": outcomes, "bands": bands,
            "roles": roles, "happened": happened, "disputes": disputes}


# SH §5 by hand over DEALS, 3-month window: deal-07 is out; deal-05 and deal-06 are not counted.
PERSON_3M = card(
    window={"months": 3}, policy=POLICY_3M["digest"],
    in_window=tally(7, counted=5, not_counted=2),
    class_missing=tally(5, count=1),
    outcomes=tally(5, held=3, did_not_hold=1, undecided=1),
    bands=[band("BTC", -7, 1, held=1), band("EUR", 0, 1, did_not_hold=1),
           band("USD", 1, 2, held=1, undecided=1), band("USD", 2, 1, held=1)],
    roles=tally(5, provided=3, bought=2),
    happened=tally(5, stamped_by_both=2, receipt_only=2, no_record=1),
    disputes={"raised": disputes_tally(2, {"for": 1, "split": 1}, {"rail": 1, "auto": 1}),
              "received": disputes_tally(1, {"open": 1}, {"network": 1})},
)

# The same stream with window "everything", as a node: deal-07 joins (held, stamped, USD decade 2).
NODE_ALL = card(
    holder_kind="node", controller_class="node_declared",
    window={"all": True}, policy=POLICY_ALL["digest"],
    in_window=tally(8, counted=6, not_counted=2),
    class_missing=tally(6, count=1),
    outcomes=tally(6, held=4, did_not_hold=1, undecided=1),
    bands=[band("BTC", -7, 1, held=1), band("EUR", 0, 1, did_not_hold=1),
           band("USD", 1, 2, held=1, undecided=1), band("USD", 2, 2, held=2)],
    roles=tally(6, provided=4, bought=2),
    happened=tally(6, stamped_by_both=3, receipt_only=2, no_record=1),
    disputes=PERSON_3M["disputes"],
)

# SH §5.1's clamp: anchor on 31 May, 3 months back is 28 February (2027 is not a leap year).
CLAMP_AS_OF = {"anchor": ANCHOR, "anchor_time": "2027-05-31T00:00:00Z", "first_checkpoint_time": FIRST_CHECKPOINT}
CLAMP_DEALS = [
    deal("deal-21", "2027-02-28T00:00:00Z", "provided", amount("2500", "GBP", 2), "held", "stamped_by_both",
         "person_agent"),
    deal("deal-22", "2027-02-27T23:59:59Z", "provided", amount("2500", "GBP", 2), "held", "stamped_by_both",
         "person_agent"),
]
CLAMP_CARD = card(
    window={"months": 3}, policy=POLICY_3M["digest"],
    in_window=tally(1, counted=1, not_counted=0), class_missing=tally(1, count=0),
    outcomes=tally(1, held=1, did_not_hold=0, undecided=0), bands=[band("GBP", 1, 1, held=1)],
    roles=tally(1, provided=1, bought=0), happened=tally(1, stamped_by_both=1, receipt_only=0, no_record=0),
    disputes=NO_DISPUTES,
)

# Every deal outside the window: every tally is 0 of 0, and bands is empty.
EMPTY_AS_OF = {"anchor": ANCHOR, "anchor_time": "2027-06-30T00:00:00Z", "first_checkpoint_time": FIRST_CHECKPOINT}
EMPTY_CARD = card(
    window={"months": 3}, policy=POLICY_3M["digest"],
    in_window=tally(0, counted=0, not_counted=0), class_missing=tally(0, count=0),
    outcomes=tally(0, held=0, did_not_hold=0, undecided=0), bands=[],
    roles=tally(0, provided=0, bought=0), happened=tally(0, stamped_by_both=0, receipt_only=0, no_record=0),
    disputes=NO_DISPUTES,
)

# A 3-month window across a year end, a sub-unit deal and a zero amount: anchor 2027-01-15, so S is
# 2026-10-15. 250 sat (250000 msat) is decade 6 - 11 - 1 = -6; a zero amount has no decade (null)
# and sorts first in its currency.
SMALL_AS_OF = {"anchor": ANCHOR, "anchor_time": "2027-01-15T00:00:00Z", "first_checkpoint_time": FIRST_CHECKPOINT}
SMALL_DEALS = [
    deal("deal-31", "2026-10-15T00:00:00Z", "provided", amount("250000", "BTC", 11), "held", "stamped_by_both",
         "person_agent"),
    deal("deal-32", "2026-12-01T10:00:00Z", "bought", amount("0", "USD", 2), "undecided", "no_record", None),
    deal("deal-33", "2026-11-01T10:00:00Z", "bought", amount("1500", "USD", 2), "held", "receipt_only",
         "business_agent"),
    deal("deal-34", "2026-10-14T23:59:59Z", "bought", amount("1500", "USD", 2), "held", "receipt_only",
         "business_agent"),
]
SMALL_CARD = card(
    window={"months": 3}, policy=POLICY_3M["digest"],
    in_window=tally(3, counted=3, not_counted=0), class_missing=tally(3, count=1),
    outcomes=tally(3, held=2, did_not_hold=0, undecided=1),
    bands=[band("BTC", -6, 1, held=1), band("USD", None, 1, undecided=1), band("USD", 1, 1, held=1)],
    roles=tally(3, provided=1, bought=2), happened=tally(3, stamped_by_both=1, receipt_only=1, no_record=1),
    disputes=NO_DISPUTES,
)

# The decade rule on the amounts a payment adapter writes (SR "Amounts"): 1 msat, 1 sat, 250 sat and
# 1 BTC over Lightning (BTC, scale 11), and 1 cent of USDC on Base (CAIP-19, scale 6).
USDC = "eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913"
DECADE_DEALS = [
    deal(f"deal-4{i}", f"2026-10-0{i}T10:00:00Z", "provided", amt, "held", "stamped_by_both", "person_agent")
    for i, amt in enumerate([amount("1", "BTC", 11), amount("1000", "BTC", 11), amount("250000", "BTC", 11),
                             amount("100000000000", "BTC", 11), amount("10000", USDC, 6)], start=1)
]
DECADE_CARD = card(
    window={"months": 3}, policy=POLICY_3M["digest"],
    in_window=tally(5, counted=5, not_counted=0), class_missing=tally(5, count=0),
    outcomes=tally(5, held=5, did_not_hold=0, undecided=0),
    # "BTC" sorts before "eip155:..." by code point.
    bands=[band("BTC", -11, 1, held=1), band("BTC", -8, 1, held=1), band("BTC", -6, 1, held=1),
           band("BTC", 0, 1, held=1), band(USDC, -2, 1, held=1)],
    roles=tally(5, provided=5, bought=0), happened=tally(5, stamped_by_both=5, receipt_only=0, no_record=0),
    disputes=NO_DISPUTES,
)

# deal-05 (a shop purchase paid up front: held, bought, receipt_only, USD decade 1, one received
# open rail dispute) counted as if it were not shop_preauth. Every tally still agrees with the others.
SHOP_COUNTED = copy.deepcopy(PERSON_3M)
SHOP_COUNTED.update(
    in_window=tally(7, counted=6, not_counted=1),
    class_missing=tally(6, count=1),
    outcomes=tally(6, held=4, did_not_hold=1, undecided=1),
    bands=[band("BTC", -7, 1, held=1), band("EUR", 0, 1, did_not_hold=1),
           band("USD", 1, 3, held=2, undecided=1), band("USD", 2, 1, held=1)],
    roles=tally(6, provided=3, bought=3),
    happened=tally(6, stamped_by_both=2, receipt_only=3, no_record=1),
    disputes={"raised": PERSON_3M["disputes"]["raised"],
              "received": disputes_tally(2, {"open": 2}, {"network": 1, "rail": 1})},
)


def mutate(base: dict, fn) -> dict:
    c = copy.deepcopy(base)
    fn(c)
    return c


def props(**overrides: str) -> dict:
    p = {k: "PASS" for k in PROPERTIES}
    p.update(overrides)
    return p


def case(cid: str, description: str, sections: list, card_value: dict, expected: dict, *,
         policy: dict | None = None, as_of: dict | None = None, deals: list | None = None,
         derivation: str | None = None) -> dict:
    inputs: dict = {"card": card_value}
    if derivation is not None:
        inputs["derivation"] = derivation
    if policy is not None:
        inputs["policy"] = policy
    if as_of is not None:
        inputs["as_of"] = as_of
    if deals is not None:
        inputs["deals"] = deals
    fails = [k for k in PROPERTIES if expected[k] == "FAIL"]
    standard = not fails and all(expected[k] == "PASS" for k in ("card_form", "counts_integral", "denominator"))
    return {"id": cid, "description": description, "sections": sections, "inputs": inputs,
            "expected": {"properties": expected, "standard": standard, "fails": fails}}


FULL = {"policy": POLICY_3M, "as_of": AS_OF, "deals": DEALS}
NC = "NOT_CHECKED"


def cases() -> list:
    return [
        # Positive.
        case("person-3-months", "A person's card, 3-month window, checked with the policy, the anchor and "
             "every deal entry: one deal outside the window, two shop purchases not counted, one deal "
             "without counterparty_class", ["§4", "§5", "§6", "§7"], PERSON_3M, props(), **FULL),
        case("person-3-months-without-deals", "The same card, checked without the deal entries: the counts "
             "are the holder's statement", ["§2", "§6"], PERSON_3M, props(counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF),
        case("person-3-months-card-only", "The same card, checked with nothing beside it",
             ["§6"], PERSON_3M, props(window_from_policy=NC, as_of=NC, counts_recompute=NC)),
        case("person-3-months-without-policy", "The same card, checked with the anchor and every deal entry "
             "but without the policy: the counts recompute over the card's own window, and the window is the "
             "holder's statement", ["§6"], PERSON_3M, props(window_from_policy=NC),
             as_of=AS_OF, deals=DEALS),
        case("node-all", "A node's card over the same stream, window everything: the deal outside 3 months "
             "now counts", ["§4", "§5.1", "§5.3"], NODE_ALL, props(),
             policy=POLICY_ALL, as_of=AS_OF, deals=DEALS),
        case("window-month-end", "Anchor on 31 May: 3 months back is 28 February, and a deal one second "
             "earlier is outside", ["§5.1"], CLAMP_CARD, props(),
             policy=POLICY_3M, as_of=CLAMP_AS_OF, deals=CLAMP_DEALS),
        case("empty-window", "No deal in the window: every tally is 0 of 0", ["§4", "§5.3"], EMPTY_CARD,
             props(), policy=POLICY_3M, as_of=EMPTY_AS_OF, deals=DEALS),
        case("year-end-small-and-zero", "A 3-month window across a year end; a 250-sat deal in decade -6 "
             "and a zero amount in the band without a decade", ["§4", "§5.1", "§5.3"], SMALL_CARD, props(),
             policy=POLICY_3M, as_of=SMALL_AS_OF, deals=SMALL_DEALS),
        case("window-before-year-one", "A 30000-month window starts before year 1, so it counts every deal",
             ["§5.1"], mutate(NODE_ALL, lambda c: c.update(holder_kind="person", controller_class="person_declared",
                                                           window={"months": 30000}, policy=POLICY_FAR["digest"])),
             props(), policy=POLICY_FAR, as_of=AS_OF, deals=DEALS),
        case("decade-examples", "Signed decades: 1 msat -11, 1 sat -8, 250 sat -6, 1 BTC 0, 1 cent of "
             "USDC -2", ["§4", "§5.3"], DECADE_CARD, props(), policy=POLICY_3M, as_of=AS_OF, deals=DECADE_DEALS),
        # Negative.
        case("percentage-fraction", "A share stated as a fraction in place of a count",
             ["§4 Counts", "§6"], mutate(PERSON_3M, lambda c: c["outcomes"].update(held=0.6)),
             props(counts_integral="FAIL", denominator=NC, counts_recompute=NC), **FULL),
        case("percentage-member", "A percentage member beside the counts",
             ["§4", "§6"], mutate(PERSON_3M, lambda c: c["outcomes"].update(held_percent=60)),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL),
        case("count-without-denominator", "A tally without its of", ["§4 Denominators", "§6"],
             mutate(PERSON_3M, lambda c: c["roles"].pop("of")),
             props(denominator="FAIL", counts_recompute=NC), **FULL),
        case("tallies-disagree", "happened partitions its own of, but counts more deals than were counted",
             ["§4 Denominators", "§6"],
             mutate(PERSON_3M, lambda c: c.update(happened=tally(6, stamped_by_both=2, receipt_only=2,
                                                                  no_record=2))),
             props(denominator="FAIL", counts_recompute=NC), **FULL),
        case("counted-shop-purchase", "A shop purchase paid up front counted, every tally consistent",
             ["§5.3", "§7", "§6"], SHOP_COUNTED, props(counts_recompute="FAIL"), **FULL),
        case("window-not-in-policy", "The card states a 12-month window and the 3-month window's counts; the "
             "policy sets 3 months. The counts are recomputed over the card's own window, so they differ too",
             ["§5.1", "§6"], mutate(PERSON_3M, lambda c: c.update(window={"months": 12})),
             props(window_from_policy="FAIL", counts_recompute="FAIL"), **FULL),
        case("window-not-in-policy-counts-match", "A card over window everything, checked against a policy "
             "that sets 3 months: the counts are right for the card's own window, which is not the policy's",
             ["§5.1", "§6"], NODE_ALL, props(window_from_policy="FAIL"),
             policy=POLICY_3M, as_of=AS_OF, deals=DEALS),
        case("counterparty-member", "A member naming counterparties", ["§4", "§6"],
             mutate(PERSON_3M, lambda c: c.update(counterparties=["an example shop"])),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL),
        case("since-day", "since carries a day, finer than a month", ["§4", "§6"],
             mutate(PERSON_3M, lambda c: c.update(since="2026-03-04")),
             props(card_form="FAIL", denominator=NC, as_of="FAIL", counts_recompute=NC), **FULL),
        case("since-non-ascii-digits", "since written in Arabic-Indic digits", ["§4", "§6"],
             mutate(PERSON_3M, lambda c: c.update(since="\u0662\u0660\u0662\u0666-03")),
             props(card_form="FAIL", denominator=NC, as_of="FAIL", counts_recompute=NC), **FULL),
        case("bands-unsorted", "Two bands out of order", ["§4", "§6"],
             mutate(PERSON_3M, lambda c: c["bands"].insert(0, c["bands"].pop(1))),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL),
        case("band-duplicate", "One band split into two entries", ["§4", "§6"],
             mutate(PERSON_3M, lambda c: c["bands"].__setitem__(slice(2, 3), [band("USD", 1, 1, held=1),
                                                                              band("USD", 1, 1, undecided=1)])),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL),
        case("currency-free-text", "A band's currency is a name, not an SR assetCode", ["§4", "§6", "§9"],
             mutate(PERSON_3M, lambda c: c["bands"][0].update(currency="Example Bakery")),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL),
        case("node-person-class", "A node card with the person controller class", ["§4", "§6"],
             mutate(NODE_ALL, lambda c: c.update(controller_class="person_declared")),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC),
             policy=POLICY_ALL, as_of=AS_OF, deals=DEALS),
        case("node-class-free-text", "A node card whose controller_class is a name", ["§4", "§6", "§9"],
             mutate(NODE_ALL, lambda c: c.update(controller_class="alice_smith")),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC),
             policy=POLICY_ALL, as_of=AS_OF, deals=DEALS),
        case("band-empty", "A band with no counted deal in it", ["§4", "§6"],
             mutate(EMPTY_CARD, lambda c: c["bands"].append(band("USD", 1, 0))),
             props(denominator="FAIL", counts_recompute=NC), policy=POLICY_3M, as_of=EMPTY_AS_OF, deals=DEALS),
        case("window-all-false", "A window of {\"all\": false}", ["§4", "§6"],
             mutate(PERSON_3M, lambda c: c.update(window={"all": False})),
             props(card_form="FAIL", denominator=NC, window_from_policy="FAIL", counts_recompute=NC), **FULL),
        case("class-missing-over", "class_missing counts more deals than its of", ["§4 Denominators", "§6"],
             mutate(PERSON_3M, lambda c: c.update(class_missing=tally(5, count=6))),
             props(denominator="FAIL", counts_recompute=NC), **FULL),
        case("dispute-forum-total", "A dispute tally's by_forum counts more disputes than the tally",
             ["§4 Denominators", "§6"],
             mutate(PERSON_3M, lambda c: c["disputes"]["raised"].update(
                 by_forum={"of": 3, "auto": 1, "network": 0, "rail": 2, "external": 0})),
             props(denominator="FAIL", counts_recompute=NC), **FULL),
        case("other-anchor", "The card names another anchor than the one answered at", ["§4", "§6"],
             mutate(PERSON_3M, lambda c: c.update(anchor=label("another anchor"))),
             props(as_of="FAIL"), **FULL),
    ]


# standard_history/2 (SH §4, §5.2, §5.3): DEALS and two deals whose records give no agreed amount.
UNPRICED_DEALS = DEALS + [
    # Counted and unpriced: held, provided, receipt_only, one raised dispute the holder withdrew.
    deal("deal-09", "2026-09-20T10:00:00Z", "provided", None, "held", "receipt_only", "person_agent",
         (("raised", "withdrawn", "external"),)),
    # Unpriced and a shop purchase paid up front: in the window, not counted, so in no tally but in_window.
    deal("deal-10", "2026-10-05T10:00:00Z", "bought", None, "held", "receipt_only", "shop_preauth"),
    # Counted and unpriced, undecided, without counterparty_class: in unpriced.undecided and class_missing.
    deal("deal-11", "2026-10-12T10:00:00Z", "bought", None, "undecided", "no_record", None),
    # Unpriced and before the window start: in no count at all.
    deal("deal-12", "2026-06-01T10:00:00Z", "provided", None, "did_not_hold", "no_record", "person_agent"),
]


def card2(base: dict, unpriced: dict, **members) -> dict:
    """A /2 card: ``base``'s members with ``members`` replaced, and ``unpriced``, in the counting
    table's member order."""
    c = {**base, **members, "derivation": SH2}
    out = {}
    for k in c:
        out[k] = c[k]
        if k == "bands":
            out["unpriced"] = unpriced
    return out


NO_UNPRICED = tally(0, held=0, did_not_hold=0, undecided=0)

# SH §5 by hand over UNPRICED_DEALS, 3-month window: PERSON_3M's counts, deal-09 and deal-11 counted
# in every tally and in `unpriced` but in no band, deal-10 in in_window.not_counted only, deal-12 in
# nothing.
PERSON_3M_2 = card2(
    PERSON_3M, tally(2, held=1, did_not_hold=0, undecided=1),
    in_window=tally(10, counted=7, not_counted=3),
    class_missing=tally(7, count=2),
    outcomes=tally(7, held=4, did_not_hold=1, undecided=2),
    roles=tally(7, provided=4, bought=3),
    happened=tally(7, stamped_by_both=2, receipt_only=3, no_record=2),
    disputes={"raised": disputes_tally(3, {"for": 1, "split": 1, "withdrawn": 1},
                                       {"rail": 1, "auto": 1, "external": 1}),
              "received": PERSON_3M["disputes"]["received"]},
)
# The same stream with no unpriced deal: PERSON_3M's counts and `unpriced` 0 of 0.
PERSON_3M_2_PRICED = card2(PERSON_3M, NO_UNPRICED)
FULL_2 = {"policy": POLICY_3M, "as_of": AS_OF, "deals": UNPRICED_DEALS, "derivation": SH2}


def cases_2() -> list:
    return [
        # Positive.
        case("unpriced-counted", "Two counted deals without a recorded amount, one held and one undecided: "
             "every total counts them, no band does, and unpriced is 2 of 2; an unpriced shop purchase is "
             "only not_counted, and an unpriced deal before the window counts nowhere",
             ["§4", "§5.2", "§5.3", "§6"], PERSON_3M_2, props(), **FULL_2),
        case("unpriced-without-deals", "The same card, checked without the deal entries: the counts, "
             "unpriced included, are the holder's statement", ["§2", "§6"], PERSON_3M_2,
             props(counts_recompute=NC), policy=POLICY_3M, as_of=AS_OF, derivation=SH2),
        case("unpriced-card-only", "The same card, checked with nothing beside it", ["§6"], PERSON_3M_2,
             props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH2),
        case("unpriced-none", "A /2 card over a stream whose every deal has an amount: unpriced is 0 of 0",
             ["§4", "§5.3"], PERSON_3M_2_PRICED, props(), policy=POLICY_3M, as_of=AS_OF, deals=DEALS,
             derivation=SH2),
        # Negative.
        case("unpriced-left-out", "The unpriced deals left out of every tally, the tallies agreeing with "
             "each other", ["§3", "§5.3", "§6"],
             card2(PERSON_3M, NO_UNPRICED, in_window=tally(8, counted=5, not_counted=3)),
             props(counts_recompute="FAIL"), **FULL_2),
        case("unpriced-in-band", "The unpriced deals counted in a zero-amount USD band instead of unpriced, "
             "the tallies agreeing with each other", ["§5.3", "§6"],
             mutate(PERSON_3M_2, lambda c: c.update(
                 unpriced=NO_UNPRICED,
                 bands=[band("BTC", -7, 1, held=1), band("EUR", 0, 1, did_not_hold=1),
                        band("USD", None, 2, held=1, undecided=1), band("USD", 1, 2, held=1, undecided=1),
                        band("USD", 2, 1, held=1)])),
             props(counts_recompute="FAIL"), **FULL_2),
        case("unpriced-outside-outcomes", "unpriced counts a deal but outcomes and the other totals do "
             "not", ["§4 Denominators", "§6"],
             card2(PERSON_3M, tally(1, held=1, did_not_hold=0, undecided=0),
                   in_window=tally(8, counted=5, not_counted=3)),
             props(denominator="FAIL", counts_recompute=NC), **FULL_2),
        case("v2-without-unpriced", "A /2 card without the unpriced member", ["§4", "§6"],
             mutate(PERSON_3M_2, lambda c: c.pop("unpriced")),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_2),
        case("unpriced-with-currency", "unpriced names a currency, as if it were a band", ["§4", "§6"],
             mutate(PERSON_3M_2, lambda c: c["unpriced"].update(currency="USD")),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_2),
        case("v1-card-for-v2-request", "A /1 card answering a /2 request", ["§3", "§6"], PERSON_3M,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF, deals=DEALS, derivation=SH2),
        case("v2-card-for-v1-request", "A /2 card answering a /1 request", ["§3", "§6"], PERSON_3M_2_PRICED,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF, deals=DEALS, derivation=SH1),
        case("v1-card-with-unpriced", "A /1 card that carries unpriced, checked under /1", ["§4", "§6"],
             PERSON_3M_2_PRICED | {"derivation": SH1},
             props(card_form="FAIL", denominator=NC, counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF, deals=DEALS, derivation=SH1),
    ]


# standard_history/3 (SH §11). Each deal entry carries its row results as of the anchor's time T.
COVERAGE_START = "2026-04-10T08:00:00Z"
AS_OF_3 = {**AS_OF, "coverage_start_time": COVERAGE_START}
# A later anchor: S is 2026-08-27T12:00:00Z, so the same deals are in the window.
ANCHOR_B = label("a later anchor of the holder's shelf log")
AS_OF_3B = {"anchor": ANCHOR_B, "anchor_time": "2026-11-27T12:00:00Z", "first_checkpoint_time": FIRST_CHECKPOINT,
            "coverage_start_time": COVERAGE_START}


def row(owed_by: str, status: str, value: str | None = None, remedy: str | None = None,
        local: bool = False) -> dict:
    """A row result (SH §11.2). An unmet row that is not ruled carries remedy none unless given."""
    r = {"owed_by": owed_by, "status": status}
    if value is not None:
        r["value"] = value
    if remedy is None and value == "not_met" and status in ("agreed_so_far", "agreed", "uncontested"):
        remedy = "none"
    if remedy is not None:
        r["remedy"] = remedy
    if local:
        r["local"] = True
    return r


def deal3(ref: str, agreed_at: str, role: str, amt: dict | None, rows: list, happened: str, cls: str | None,
          disputes: tuple = (), left_out: str | None = None) -> dict:
    """A /3 deal entry (SH §11.2): /2's entry with ``rows`` in place of ``outcome``."""
    d = deal(ref, agreed_at, role, amt, "held", happened, cls, disputes)
    del d["outcome"]
    d["rows"] = rows
    if left_out is not None:
        d["left_out"] = left_out
    return d


H, C = "holder", "counterparty"
MET, NOT_MET = "met", "not_met"


def deals3(later: bool) -> list:
    """The holder's shelf at the first anchor, or (``later``) at the later one. Only deal-302 and deal-314
    change between them, and neither book has a new fact: their rows' dates passed."""
    return [
        # undecided: every row agreed as met but one, whose date can no longer be set. One row rests
        # on a record with no witnessed time (local).
        deal3("deal-301", "2026-09-02T10:00:00Z", "provided", amount("4500", "USD", 2),
              [row(H, "agreed", MET), row(C, "agreed", MET, local=True), row(C, "not_reached")],
              "stamped_by_both", "person_agent"),
        # undecided: the other side's row is not yet due; at the later anchor it has no statement
        # after its due date, still undecided.
        deal3("deal-302", "2026-09-05T10:00:00Z", "bought", amount("12000", "USD", 2),
              [row(H, "agreed", MET), row(C, "no_statement" if later else "not_due")], "receipt_only",
              "business_agent", (("raised", "for", "rail"),)),
        # did_not_hold, not remedied: the holder's row agreed as not met, no ruling. A row not
        # reached does not hide it.
        deal3("deal-303", "2026-09-10T10:00:00Z", "bought", amount("999", "EUR", 2),
              [row(H, "agreed", NOT_MET), row(C, "agreed", MET), row(C, "not_reached")], "stamped_by_both",
              "person_agent"),
        # did_not_hold, not remedied: ruled not met, remedy ordered and not yet due. No class.
        deal3("deal-304", "2026-09-12T10:00:00Z", "provided", amount("1850", "USD", 2),
              [row(H, "ruled", NOT_MET, "due")], "receipt_only", None),
        # did_not_hold, remedied: one unmet row ruled with its remedy made, another agreed as not met
        # and remedied by the holder without a ruling.
        deal3("deal-305", "2026-09-15T10:00:00Z", "provided", amount("21000", "BTC", 11),
              [row(H, "ruled", NOT_MET, "made"), row(H, "agreed", NOT_MET, "made"), row(C, "uncontested", MET)],
              "stamped_by_both", "person_agent"),
        # held: only the counterparty failed, one row uncontested as not met and one ruled with its
        # remedy not honoured; neither is the holder's. Unpriced.
        deal3("deal-306", "2026-09-20T10:00:00Z", "provided", None,
              [row(H, "agreed", MET), row(C, "uncontested", NOT_MET), row(C, "ruled", NOT_MET, "not_honoured")],
              "receipt_only", "person_agent"),
        # did_not_hold: the holder's row agreed as not met is final, so the counterparty's row in
        # dispute does not hide it.
        deal3("deal-307", "2026-09-25T10:00:00Z", "bought", amount("300", "USD", 0),
              [row(H, "agreed", NOT_MET), row(C, "in_dispute")], "no_record", "business_agent",
              (("received", "open", "network"),)),
        # did_not_hold, not remedied: a ruling the holder did not honour (the remedy's date passed
        # without one) comes before undecided.
        deal3("deal-308", "2026-10-01T10:00:00Z", "provided", amount("5000", "EUR", 2),
              [row(H, "ruled", NOT_MET, "not_honoured"), row(C, "no_statement")], "stamped_by_both",
              "person_agent", (("received", "against", "external"),)),
        # undecided: waiting for the other side on a statement of not met, resting on an untimed
        # record, comes before the holder's row agreed as not met inside its contest window. Zero
        # amount.
        deal3("deal-309", "2026-10-05T10:00:00Z", "bought", amount("0", "USD", 2),
              [row(C, "waiting", NOT_MET, local=True), row(H, "agreed_so_far", NOT_MET)], "no_record",
              "business_agent"),
        # undecided: its only row's date can no longer be set. Unpriced.
        deal3("deal-310", "2026-10-10T10:00:00Z", "provided", None,
              [row(H, "not_reached")], "no_record", "person_agent"),
        # Left out: its agreement names witnesses and no time from them is held. Not counted.
        deal3("deal-311", "2026-10-12T10:00:00Z", "provided", amount("1000", "USD", 2),
              [row(H, "agreed", MET)], "stamped_by_both", "person_agent", left_out="no_witness_time"),
        # A shop purchase paid up front: not counted, its dispute counts nowhere. It also carries
        # left_out, and is not counted as shop_preauth, the first reason.
        deal3("deal-312", "2026-10-15T10:00:00Z", "bought", amount("6000", "USD", 2),
              [row(C, "agreed", MET)], "receipt_only", "shop_preauth", (("received", "open", "rail"),),
              left_out="no_witness_time"),
        # Before the window at both anchors.
        deal3("deal-313", "2026-06-01T10:00:00Z", "provided", amount("4500", "USD", 2),
              [row(H, "agreed", NOT_MET)], "stamped_by_both", "person_agent"),
        # undecided: agreed as met, inside the contest window; at the later anchor the window has
        # ended, so agreed and held.
        deal3("deal-314", "2026-10-20T10:00:00Z", "provided", amount("2500", "USD", 2),
              [row(H, "agreed" if later else "agreed_so_far", MET), row(C, "uncontested", MET)], "receipt_only",
              "person_agent"),
    ]


DEALS_3, DEALS_3B = deals3(False), deals3(True)


def remedied(of: int, count: int = 0) -> dict:
    return {"of": of, "count": count}


not_honoured = remedied


def reasons(of: int, shop_preauth: int = 0, no_witness_time: int = 0) -> dict:
    return {"of": of, "shop_preauth": shop_preauth, "no_witness_time": no_witness_time}


def card3(*, anchor: str = ANCHOR, outcomes: dict, bands: list) -> dict:
    """A /3 card over DEALS_3 or DEALS_3B (3-month window), in the counting table's member order. Only
    the outcomes move between the two anchors; every other tally is the same."""
    return {"derivation": SH3, "holder_kind": "person", "controller_class": "person_declared",
            "anchor": anchor, "since": "2026-03", "coverage_start": "2026-04", "window": {"months": 3},
            "policy": POLICY_3M["digest"],
            "in_window": tally(13, counted=11, not_counted=2),
            "not_counted": reasons(2, shop_preauth=1, no_witness_time=1), "class_missing": tally(11, count=1),
            "outcomes": outcomes, "remedied": remedied(5, count=1),
            "not_honoured": not_honoured(5, count=1), "local_times": tally(11, count=2),
            "bands": bands, "unpriced": tally(2, held=1, did_not_hold=0, undecided=1),
            "roles": tally(11, provided=7, bought=4),
            "happened": tally(11, stamped_by_both=4, receipt_only=4, no_record=3),
            "disputes": {"raised": disputes_tally(1, {"for": 1}, {"rail": 1}),
                         "received": disputes_tally(2, {"open": 1, "against": 1}, {"network": 1, "external": 1})}}


def outs(of: int, held: int = 0, did_not_hold: int = 0, undecided: int = 0) -> dict:
    return tally(of, held=held, did_not_hold=did_not_hold, undecided=undecided)


# SH §11 by hand over DEALS_3 at the first anchor: deal-313 is out of the window; deal-311 (left out)
# and deal-312 (shop) are not counted; deal-304 has no class. held: 306; did_not_hold: 303, 304,
# 305 (remedied), 307, 308 (not honoured); undecided: 301, 302, 309, 310, 314.
PERSON_3M_3 = card3(
    outcomes=outs(11, held=1, did_not_hold=5, undecided=5),
    bands=[band("BTC", -7, 1, did_not_hold=1), band("EUR", 0, 1, did_not_hold=1),
           band("EUR", 1, 1, did_not_hold=1), band("USD", None, 1, undecided=1),
           band("USD", 1, 3, did_not_hold=1, undecided=2), band("USD", 2, 2, did_not_hold=1, undecided=1)],
)
# The same deals at the later anchor: deal-314 is now held; deal-302 is still undecided.
PERSON_3M_3B = card3(
    anchor=ANCHOR_B,
    outcomes=outs(11, held=2, did_not_hold=5, undecided=4),
    bands=[band("BTC", -7, 1, did_not_hold=1), band("EUR", 0, 1, did_not_hold=1),
           band("EUR", 1, 1, did_not_hold=1), band("USD", None, 1, undecided=1),
           band("USD", 1, 3, held=1, did_not_hold=1, undecided=1), band("USD", 2, 2, did_not_hold=1, undecided=1)],
)
FULL_3 = {"policy": POLICY_3M, "as_of": AS_OF_3, "deals": DEALS_3, "derivation": SH3}


def _five_lines(t: dict) -> dict:
    """A tally counted by the five lines of an earlier draft of /3."""
    return {**{k: v for k, v in t.items() if k not in ("held", "did_not_hold", "undecided")},
            "held": t["held"], "held_so_far": 0, "did_not_hold": t["did_not_hold"], "undecided": t["undecided"],
            "ruling_not_honoured": 0}


def cases_3() -> list:
    return [
        # Positive.
        case("outcomes-from-rows", "Every outcome, a final unmet row that a row in dispute does not hide, an unmet "
             "row still in its contest window that a row waiting on a statement of not met comes before, a ruling the holder did not honour that comes before undecided, a row not reached (undecided, "
             "and after did_not_hold), a deal "
             "where only the counterparty failed (held), a remedy made without a ruling, a deal left out without "
             "a witness time, a shop purchase that also carries left_out (tallied under shop_preauth, the first "
             "reason), two unpriced deals and a zero amount",
             ["§11.2", "§11.3", "§11.4", "§11.6", "§11.7"], PERSON_3M_3, props(), **FULL_3),
        case("quiet-deals-later-anchor", "The same deals at a later anchor with no new fact: a contest window "
             "has ended (undecided to held), a row not yet due now has no statement (undecided still)",
             ["§11.1", "§11.3"], PERSON_3M_3B, props(),
             policy=POLICY_3M, as_of=AS_OF_3B, deals=DEALS_3B, derivation=SH3),
        case("outcomes-without-shelf", "The first card, checked without the deal entries: the counts are the "
             "holder's statement", ["§11.7", "§11.8"], PERSON_3M_3, props(counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF_3, derivation=SH3),
        case("outcomes-card-only", "The first card, checked with nothing beside it", ["§11.7"], PERSON_3M_3,
             props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH3),
        # Negative.
        case("outcome-not-first", "deal-309 counted as did_not_hold for its unmet row still in its contest "
             "window, though the row waiting on a statement of not met applies first, every tally agreeing with "
             "the others", ["§11.3", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(
                 outcomes=outs(11, held=1, did_not_hold=6, undecided=4), remedied=remedied(6, count=1),
                 not_honoured=not_honoured(6, count=1),
                 bands=c["bands"][:3] + [band("USD", None, 1, did_not_hold=1)] + c["bands"][4:])),
             props(counts_recompute="FAIL"), **FULL_3),
        case("dispute-hides-unmet", "deal-307, whose holder row was agreed as not met, counted as undecided for "
             "the counterparty's row in dispute, every tally agreeing with the others", ["§11.3", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(
                 outcomes=outs(11, held=1, did_not_hold=4, undecided=6), remedied=remedied(4, count=1),
                 not_honoured=not_honoured(4, count=1),
                 bands=c["bands"][:5] + [band("USD", 2, 2, undecided=2)])),
             props(counts_recompute="FAIL"), **FULL_3),
        case("ruling-not-honoured-undecided", "deal-308, whose ruling the holder did not honour, counted as "
             "undecided for its row with no statement, every tally agreeing with the others", ["§11.3", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(
                 outcomes=outs(11, held=1, did_not_hold=4, undecided=6), remedied=remedied(4, count=1),
                 not_honoured=not_honoured(4),
                 bands=c["bands"][:2] + [band("EUR", 1, 1, undecided=1)] + c["bands"][3:])),
             props(counts_recompute="FAIL"), **FULL_3),
        case("other-side-did-not-hold", "deal-306, where only the counterparty failed, counted as did_not_hold "
             "(not honoured), every tally agreeing with the others", ["§11.3", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(
                 outcomes=outs(11, did_not_hold=6, undecided=5), remedied=remedied(6, count=1),
                 not_honoured=not_honoured(6, count=2), unpriced=tally(2, held=0, did_not_hold=1, undecided=1))),
             props(counts_recompute="FAIL"), **FULL_3),
        case("not-reached-left-out", "deal-301's row not reached left out, so the deal counted as held, every "
             "tally agreeing with the others", ["§11.3", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(
                 outcomes=outs(11, held=2, did_not_hold=5, undecided=4),
                 bands=c["bands"][:4] + [band("USD", 1, 3, held=1, did_not_hold=1, undecided=1), c["bands"][5]])),
             props(counts_recompute="FAIL"), **FULL_3),
        case("not-reached-hides-unmet", "deal-303, whose holder row was agreed as not met, counted as undecided "
             "for its row not reached, every tally agreeing with the others", ["§11.3", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(
                 outcomes=outs(11, held=1, did_not_hold=4, undecided=6), remedied=remedied(4, count=1),
                 not_honoured=not_honoured(4, count=1),
                 bands=c["bands"][:1] + [band("EUR", 0, 1, undecided=1)] + c["bands"][2:])),
             props(counts_recompute="FAIL"), **FULL_3),
        case("left-out-counted", "deal-311, left out for want of a witness time, counted as held, every tally "
             "agreeing with the others", ["§11.2", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(
                 in_window=tally(13, counted=12, not_counted=1), not_counted=reasons(1, shop_preauth=1),
                 class_missing=tally(12, count=1), outcomes=outs(12, held=2, did_not_hold=5, undecided=5),
                 bands=c["bands"][:4] + [band("USD", 1, 4, held=1, did_not_hold=1, undecided=2), c["bands"][5]],
                 local_times=tally(12, count=2), roles=tally(12, provided=8, bought=4),
                 happened=tally(12, stamped_by_both=5, receipt_only=4, no_record=3))),
             props(counts_recompute="FAIL"), **FULL_3),
        case("local-times-dropped", "The two counted deals whose rows rest on an untimed record left out of "
             "local_times", ["§11.2", "§11.6", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(local_times=tally(11, count=0))),
             props(counts_recompute="FAIL"), **FULL_3),
        case("refund-not-remedied", "deal-305, whose unmet rows are remedied (one by a ruling, one by the "
             "holder without one), not counted as remedied", ["§11.4", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(remedied=remedied(5, count=0))),
             props(counts_recompute="FAIL"), **FULL_3),
        case("not-honoured-uncounted", "deal-308, whose ruling the holder did not honour, left out of "
             "not_honoured", ["§11.4", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(not_honoured=not_honoured(5))),
             props(counts_recompute="FAIL"), **FULL_3),
        case("not-honoured-not-did-not-hold", "not_honoured counted over another of than the did_not_hold "
             "deals", ["§11.6", "§11.7"], mutate(PERSON_3M_3, lambda c: c.update(not_honoured=not_honoured(4, count=1))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_3),
        case("remedied-and-not-honoured", "A deal counted both remedied and not honoured: the two counts "
             "exceed the did_not_hold deals", ["§11.4", "§11.6", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(remedied=remedied(5, count=5))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_3),
        case("remedied-not-did-not-hold", "remedied counted over another of than the did_not_hold deals",
             ["§11.6", "§11.7"], mutate(PERSON_3M_3, lambda c: c.update(remedied=remedied(4, count=1))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_3),
        case("not-counted-wrong-reason", "Both deals not counted tallied as left out for want of a witness "
             "time, though deal-312 is a shop purchase", ["§11.6", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(not_counted=reasons(2, no_witness_time=2))),
             props(counts_recompute="FAIL"), **FULL_3),
        case("not-counted-not-the-window", "The not_counted tally partitions its own of, which is not "
             "in_window.not_counted", ["§11.6", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(not_counted=reasons(1, shop_preauth=1))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_3),
        case("outcomes-five-lines", "outcomes counted by five lines, held_so_far and ruling_not_honoured among "
             "them", ["§11.6", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(outcomes=_five_lines(c["outcomes"]))),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_3),
        case("band-five-lines", "A band counted by five lines", ["§11.6", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c["bands"].__setitem__(0, _five_lines(c["bands"][0]))),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_3),
        case("no-coverage-start", "A /3 card without coverage_start", ["§11.6", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.pop("coverage_start")),
             props(card_form="FAIL", denominator=NC, as_of="FAIL", counts_recompute=NC), **FULL_3),
        case("coverage-start-before-since", "coverage_start before since", ["§11.5", "§11.7"],
             mutate(PERSON_3M_3, lambda c: c.update(coverage_start="2026-02")),
             props(card_form="FAIL", denominator=NC, as_of="FAIL", counts_recompute=NC), **FULL_3),
        case("coverage-start-other-month", "coverage_start is not the month of the coverage start",
             ["§11.5", "§11.7"], mutate(PERSON_3M_3, lambda c: c.update(coverage_start="2026-05")),
             props(as_of="FAIL"), **FULL_3),
        case("anchor-before-coverage-start", "The anchor is earlier than the coverage start it states",
             ["§11.1", "§11.7"], mutate(PERSON_3M_3, lambda c: c.update(coverage_start="2026-10")),
             props(as_of="FAIL"), policy=POLICY_3M, as_of={**AS_OF_3, "coverage_start_time": "2026-10-29T00:00:00Z"},
             deals=DEALS_3, derivation=SH3),
        case("v2-card-for-v3-request", "A /2 card answering a /3 request", ["§11.7"], PERSON_3M_2_PRICED,
             props(card_form="FAIL", denominator=NC, as_of="FAIL", counts_recompute=NC), **FULL_3),
        case("v3-card-for-v2-request", "A /3 card answering a /2 request", ["§11.7"], PERSON_3M_3,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF, deals=DEALS, derivation=SH2),
    ]


def deals4() -> list:
    """The /3 shelf at the first anchor (SH §12), with no left_out. Three deals carry no_witness_time:
    deal-311, whose agreement names a witness and whose records hold no time from it (its row local);
    deal-315, whose agreement names no witness (every row local); and deal-316, an agreement followed
    by silence, whose rows hold no statement and so are not local. deal-312 is the shop purchase."""
    out = []
    for d in DEALS_3:
        d = copy.deepcopy(d)
        d.pop("left_out", None)
        if d["deal"] == "deal-311":
            d["rows"] = [row(H, "agreed", MET, local=True)]
            d["no_witness_time"] = True
        out.append(d)
    for d in (deal3("deal-315", "2026-10-25T10:00:00Z", "provided", amount("800", "USD", 2),
                    [row(H, "agreed", MET, local=True), row(C, "agreed", MET, local=True)], "receipt_only",
                    "person_agent"),
              deal3("deal-316", "2026-10-26T10:00:00Z", "bought", amount("300000", "USD", 2),
                    [row(H, "no_statement"), row(C, "no_statement")], "no_record", "person_agent")):
        d["no_witness_time"] = True
        out.append(d)
    return out


DEALS_4 = deals4()


def card4(base: dict, **members) -> dict:
    """A /4 card: ``base``, a /3 card, without not_counted and under SH4, with ``members`` replaced, in
    the counting table's member order."""
    c = {k: v for k, v in base.items() if k != "not_counted"}
    c["derivation"] = SH4
    c.update(members)
    return c


# SH §12 by hand over DEALS_4: deal-313 is out of the window; deal-312 (shop) alone is not counted.
# As PERSON_3M_3, plus deal-311 (held, USD decade 1, stamped by both, provided), deal-315 (held, USD
# decade 0, receipt only, provided) and deal-316 (undecided, USD decade 3, no record, bought), all
# three in local_times by no_witness_time.
PERSON_3M_4 = card4(
    PERSON_3M_3,
    in_window=tally(15, counted=14, not_counted=1), class_missing=tally(14, count=1),
    outcomes=outs(14, held=3, did_not_hold=5, undecided=6), local_times=tally(14, count=5),
    bands=PERSON_3M_3["bands"][:4] + [band("USD", 0, 1, held=1), band("USD", 1, 4, held=1, did_not_hold=1, undecided=2),
                                      PERSON_3M_3["bands"][5], band("USD", 3, 1, undecided=1)],
    roles=tally(14, provided=9, bought=5), happened=tally(14, stamped_by_both=5, receipt_only=5, no_record=4),
)
FULL_4 = {"policy": POLICY_3M, "as_of": AS_OF_3, "deals": DEALS_4, "derivation": SH4}


def cases_4() -> list:
    return [
        # Positive.
        case("no-witness-time-counted", "Three deals with no witnessed time, each counted and in local_times: "
             "one whose agreement names a witness and whose records hold no time from it, one whose agreement "
             "names no witness, and an agreement followed by silence whose rows are not local; the shop purchase "
             "alone not counted", ["§12"], PERSON_3M_4, props(), **FULL_4),
        case("no-witness-time-without-shelf", "The same card, checked without the deal entries: the counts are "
             "the holder's statement", ["§12"], PERSON_3M_4, props(counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF_3, derivation=SH4),
        case("no-witness-time-card-only", "The same card, checked with nothing beside it", ["§12"], PERSON_3M_4,
             props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH4),
        # Negative.
        case("no-witness-time-left-out", "The three deals with no witnessed time left out as /3 would leave "
             "them out, every tally agreeing with the others", ["§12"],
             card4(PERSON_3M_3, in_window=tally(15, counted=11, not_counted=4)),
             props(counts_recompute="FAIL"), **FULL_4),
        case("silent-deal-not-local", "deal-316, an agreement followed by silence, counted but left out of "
             "local_times because none of its rows is local", ["§12"],
             mutate(PERSON_3M_4, lambda c: c.update(local_times=tally(14, count=4))),
             props(counts_recompute="FAIL"), **FULL_4),
        case("not-counted-member", "A /4 card carrying /3's not_counted tally", ["§12"],
             {**PERSON_3M_4, "not_counted": reasons(1, shop_preauth=1)},
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_4),
        case("v3-card-for-v4-request", "A /3 card answering a /4 request", ["§12"], PERSON_3M_3,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_4),
        case("v4-card-for-v3-request", "A /4 card answering a /3 request", ["§12"], PERSON_3M_4,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_3),
    ]


def deals5() -> list:
    """The /4 shelf (SH §14) and deal-317: a second shop purchase paid up front, where the holder
    raised a dispute through the payment rail that is still open and the shop's row is in dispute.
    deal-312, the first shop purchase, carries a dispute the shop raised."""
    return copy.deepcopy(DEALS_4) + [
        deal3("deal-317", "2026-10-27T10:00:00Z", "bought", amount("4999", "USD", 2),
              [row(H, "agreed", MET), row(C, "in_dispute")], "receipt_only", "shop_preauth",
              (("raised", "open", "rail"),))]


DEALS_5 = deals5()


def card5(base: dict, **members) -> dict:
    """A /5 card: ``base``, a /4 card, under SH5 with a shop_preauth tally after local_times, with
    ``members`` replaced, in the counting table's member order."""
    c: dict = {}
    for k, v in base.items():
        c[k] = v
        if k == "local_times":
            c["shop_preauth"] = tally(base["in_window"]["counted"], count=0)
    c["derivation"] = SH5
    c.update(members)
    return c


# SH §14 by hand over DEALS_5: deal-313 is out of the window; every other deal is counted. As
# PERSON_3M_4, plus deal-312 (held: its one row, the shop's, agreed as met; USD decade 1, receipt only,
# bought, one received open rail dispute) and deal-317 (undecided: the shop's row in dispute; USD
# decade 1, receipt only, bought, one raised open rail dispute), both in shop_preauth.count.
PERSON_3M_5 = card5(
    PERSON_3M_4,
    in_window=tally(16, counted=16, not_counted=0), class_missing=tally(16, count=1),
    outcomes=outs(16, held=4, did_not_hold=5, undecided=7), local_times=tally(16, count=5),
    bands=PERSON_3M_4["bands"][:5] + [band("USD", 1, 6, held=2, did_not_hold=1, undecided=3)]
    + PERSON_3M_4["bands"][6:],
    roles=tally(16, provided=9, bought=7), happened=tally(16, stamped_by_both=5, receipt_only=7, no_record=4),
    disputes={"raised": disputes_tally(2, {"for": 1, "open": 1}, {"rail": 2}),
              "received": disputes_tally(3, {"open": 2, "against": 1}, {"network": 1, "external": 1, "rail": 1})},
    shop_preauth=tally(16, count=2),
)
FULL_5 = {"policy": POLICY_3M, "as_of": AS_OF_3, "deals": DEALS_5, "derivation": SH5}


def cases_5() -> list:
    return [
        # Positive.
        case("shop-purchases-counted", "Two shop purchases paid up front, each counted like any other deal in "
             "the outcomes, the bands, the roles, how it happened and the disputes, and both in shop_preauth: one "
             "held, with a dispute the shop raised, and one undecided, with a dispute the holder raised through "
             "the payment rail", ["§14"], PERSON_3M_5, props(), **FULL_5),
        case("shop-purchases-without-shelf", "The same card, checked without the deal entries: the counts are "
             "the holder's statement", ["§14"], PERSON_3M_5, props(counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF_3, derivation=SH5),
        case("shop-purchases-card-only", "The same card, checked with nothing beside it", ["§14"], PERSON_3M_5,
             props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH5),
        # Negative.
        case("shop-purchases-not-counted", "The two shop purchases left out as /4 would leave them out, every "
             "other tally agreeing with the others", ["§14"],
             card5(PERSON_3M_4, in_window=tally(16, counted=14, not_counted=2)),
             props(denominator="FAIL", counts_recompute=NC), **FULL_5),
        case("shop-purchases-dropped", "The two shop purchases left out of the window altogether, every tally "
             "agreeing with the others", ["§14"],
             card5(PERSON_3M_4, in_window=tally(14, counted=14, not_counted=0)),
             props(counts_recompute="FAIL"), **FULL_5),
        case("shop-dispute-dropped", "The dispute the holder raised on deal-317, a shop purchase, left out of "
             "the raised disputes, the deal counted otherwise", ["§5.4", "§14"],
             mutate(PERSON_3M_5, lambda c: c["disputes"].update(
                 raised=disputes_tally(1, {"for": 1}, {"rail": 1}))),
             props(counts_recompute="FAIL"), **FULL_5),
        case("shop-preauth-uncounted", "The two shop purchases counted but not in shop_preauth.count", ["§14"],
             mutate(PERSON_3M_5, lambda c: c.update(shop_preauth=tally(16, count=0))),
             props(counts_recompute="FAIL"), **FULL_5),
        case("shop-preauth-not-the-counted", "shop_preauth counted over another of than the counted deals",
             ["§14"], mutate(PERSON_3M_5, lambda c: c.update(shop_preauth=tally(15, count=2))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_5),
        case("shop-preauth-and-class-missing", "shop_preauth.count and class_missing.count together exceed the "
             "counted deals, though a deal of the class shop_preauth carries a class", ["§14"],
             mutate(PERSON_3M_5, lambda c: c.update(shop_preauth=tally(16, count=16))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_5),
        case("v4-card-for-v5-request", "A /4 card answering a /5 request", ["§14"], PERSON_3M_4,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_5),
        case("v5-card-for-v4-request", "A /5 card answering a /4 request", ["§14"], PERSON_3M_5,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_4),
    ]


# standard_history/6 (SH §15): the /5 shelf with each row's kind and stated_by, each dispute's row_kind and
# each deal's returns, and six more deals. The kinds of the /5 shelf's rows, in row order, and of its disputes:
KINDS_6 = {
    "deal-301": ["delivery", "payment", "other"], "deal-302": ["payment", "delivery"],
    "deal-303": ["payment", "delivery", "warranty"], "deal-304": ["delivery"],
    "deal-305": ["condition", "delivery", "payment"], "deal-306": ["delivery", "payment", "payment"],
    "deal-307": ["payment", "condition"], "deal-308": ["delivery", "payment"], "deal-309": ["delivery", "payment"],
    "deal-310": ["delivery"], "deal-311": ["not_stated"], "deal-312": ["condition"], "deal-313": ["delivery"],
    "deal-314": ["delivery", "payment"], "deal-315": ["delivery", "payment"], "deal-316": ["payment", "delivery"],
    "deal-317": ["payment", "condition"],
}
DISPUTE_KINDS_6 = {"deal-302": ["payment"], "deal-307": ["condition"], "deal-308": ["payment"],
                   "deal-312": ["condition"], "deal-317": ["condition"]}


def stated_by(r: dict) -> str:
    """SH §15.2: whose statements the row's status rests on. A side states its own row met, and the
    other side's row not met; the statuses that compare both sides' statements rest on both."""
    if r["status"] in ("not_reached", "not_due", "no_statement"):
        return "none"
    if r["status"] in ("waiting", "uncontested"):
        own = r["value"] == MET
        return "holder" if (r["owed_by"] == H) == own else "counterparty"
    return "both"


def row6(owed_by: str, status: str, value: str | None = None, kind: str = "payment",
         by: str | None = None, remedy: str | None = None) -> dict:
    r = row(owed_by, status, value, remedy)
    r["kind"] = kind
    r["stated_by"] = by or stated_by(r)
    return r


def ret(at: str | None, recorded_by: str, condition: str) -> dict:
    return {"at": at, "recorded_by": recorded_by, "condition": condition}


def deal6(ref: str, agreed_at: str, role: str, amt: dict, rows: list, happened: str, cls: str,
          disputes: tuple = (), returns: tuple = ()) -> dict:
    d = deal3(ref, agreed_at, role, amt, rows, happened, cls, tuple(x[:3] for x in disputes))
    for x, k in zip(d["disputes"], disputes):
        x["row_kind"] = k[3]
    d["returns"] = list(returns)
    return d


def deals6() -> list:
    out = []
    for d in copy.deepcopy(DEALS_5):
        for r, k in zip(d["rows"], KINDS_6[d["deal"]], strict=True):
            r["kind"] = k
            r["stated_by"] = stated_by(r)
        for x, k in zip(d["disputes"], DISPUTE_KINDS_6.get(d["deal"], []), strict=True):
            x["row_kind"] = k
        d["returns"] = []
        out.append(d)
    return out + [
        # Agreed before the window, so in no count but returns. Its first return is a pair whose earlier
        # record, the buyer's, is before the window (out); its second, a pair inside it (in).
        deal6("deal-600", "2026-06-15T10:00:00Z", "bought", amount("2000", "USD", 2),
              [row6(H, "agreed", MET), row6(C, "agreed", MET, "delivery")], "receipt_only", "business_agent",
              returns=(ret("2026-07-20T09:00:00Z", "both", "used"), ret("2026-08-10T09:00:00Z", "both", "unused"))),
        # undecided: the holder's deliveries as a seller, stated by the seller alone (seller_only), by the
        # buyer alone, in disagreement and with no statement (each other). The buyer raised a delivery claim.
        deal6("deal-601", "2026-10-02T10:00:00Z", "provided", amount("5000", "USD", 2),
              [row6(H, "uncontested", MET, "delivery"), row6(H, "waiting", MET, "delivery", by=C),
               row6(H, "in_disagreement", kind="delivery"), row6(H, "no_statement", kind="delivery"),
               row6(C, "agreed", MET)], "stamped_by_both", "person_agent",
              (("received", "for", "network", "delivery"),)),
        # held: the holder raised a condition claim and lost it, beside an open payment dispute. One return,
        # recorded by both as used.
        deal6("deal-602", "2026-10-03T10:00:00Z", "bought", amount("15000", "USD", 2),
              [row6(H, "agreed", MET), row6(C, "ruled", MET, "condition", remedy="none")], "receipt_only",
              "business_agent", (("raised", "against", "network", "condition"), ("raised", "open", "rail", "payment")),
              (ret("2026-10-08T10:00:00Z", "both", "used"),)),
        # held: a pair whose sides state different conditions, a return the buyer recorded alone and a receipt
        # the seller recorded alone stating used (seller_only, not used_both).
        deal6("deal-603", "2026-10-04T10:00:00Z", "bought", amount("2500", "EUR", 2),
              [row6(H, "agreed", MET), row6(C, "agreed", MET, "delivery")], "stamped_by_both", "person_agent",
              returns=(ret("2026-10-09T10:00:00Z", "both", "differs"), ret("2026-10-11T10:00:00Z", "buyer", "unused"),
                       ret("2026-10-12T10:00:00Z", "seller", "used"))),
        # held: two returns, then two receipts each naming its return: two pairs, both used.
        deal6("deal-604", "2026-10-05T10:00:00Z", "bought", amount("4000", "USD", 2),
              [row6(H, "agreed", MET), row6(C, "agreed", MET, "delivery")], "receipt_only", "business_agent",
              returns=(ret("2026-10-13T10:00:00Z", "both", "used"), ret("2026-10-14T10:00:00Z", "both", "used"))),
        # held: the seller's receipt recorded before the buyer's return, which names it: one pair, at the
        # receipt's time. Then a return and a receipt each recorded before its side held the other's, so
        # neither names the other: one buyer_only and one seller_only, not a pair.
        deal6("deal-605", "2026-10-06T10:00:00Z", "bought", amount("3000", "USD", 2),
              [row6(H, "agreed", MET), row6(C, "agreed", MET, "delivery")], "no_record", "person_agent",
              returns=(ret("2026-10-15T10:00:00Z", "both", "unused"), ret("2026-10-19T10:00:00Z", "buyer", "unused"),
                       ret("2026-10-19T11:00:00Z", "seller", "unused"))),
        # held: a return the seller never received, then a used return the seller's receipt names: one
        # buyer_only and one pair in used_both. Pairing by position would pair the receipt with the first.
        deal6("deal-606", "2026-10-07T10:00:00Z", "bought", amount("3500", "USD", 2),
              [row6(H, "agreed", MET), row6(C, "agreed", MET, "delivery")], "receipt_only", "business_agent",
              returns=(ret("2026-10-16T10:00:00Z", "buyer", "unused"), ret("2026-10-18T10:00:00Z", "both", "used"))),
    ]


DEALS_6 = deals6()
# SH §15.2: a dispute's row_kind is the kind of the row it is about, so one of its deal's rows has it.
for _d in DEALS_6:
    assert all(x["row_kind"] in {r["kind"] for r in _d["rows"]} for x in _d["disputes"]), _d["deal"]


def card6(base: dict, **members) -> dict:
    """A /6 card: ``base``, a /5 card, under SH6 with the four /6 tallies after shop_preauth, with
    ``members`` replaced, in the counting table's member order."""
    c: dict = {}
    for k, v in base.items():
        c[k] = v
        if k == "shop_preauth":
            c["returns"] = c["condition_claims"] = c["deliveries"] = c["kind_not_stated"] = None
    c["derivation"] = SH6
    c.update(members)
    return c


def returns_tally(of: int, both: int, buyer_only: int, seller_only: int, used_both: int, condition_differs: int) -> dict:
    return {"of": of, "both": both, "buyer_only": buyer_only, "seller_only": seller_only, "used_both": used_both,
            "condition_differs": condition_differs}


def deliveries_tally(of: int, confirmed_by_buyer: int, seller_only: int, other: int) -> dict:
    return {"of": of, "confirmed_by_buyer": confirmed_by_buyer, "seller_only": seller_only, "other": other}


# SH §15 by hand over DEALS_6. As PERSON_3M_5, plus deal-601 (undecided, USD decade 1, stamped by both,
# provided, a received delivery claim the buyer won), deal-602 (held, USD decade 2, receipt only, bought,
# two raised disputes: a condition claim lost and an open payment dispute), and deal-603 (held, EUR
# decade 1, stamped by both), deal-604 and deal-606 (held, USD decade 1, receipt only) and deal-605 (held,
# USD decade 1, no record), all bought. deal-600 is out of the window and only in returns.
# returns: deal-600's second pair; deal-602's pair; deal-603's pair (differs), buyer return and seller
# receipt; deal-604's two pairs; deal-605's pair; deal-606's buyer return and pair: 10, of them 7 pairs,
# 4 used (602, 604 twice, 606) and 1 differing (603).
# deliveries, the holder-owed delivery rows of the counted provided deals: confirmed by the buyer on
# 301, 306, 314 and 315; seller_only on 601; other on 304 and 308 (ruled), 305 (agreed not met), 310 (not
# reached) and 601's three others. deal-311's row has no kind. kind_not_stated: the 32 rows of the /5
# shelf's counted deals and the 13 of 601 to 606, deal-311's row alone without a kind.
PERSON_3M_6 = card6(
    PERSON_3M_5,
    in_window=tally(22, counted=22, not_counted=0), class_missing=tally(22, count=1),
    outcomes=outs(22, held=9, did_not_hold=5, undecided=8), local_times=tally(22, count=5),
    shop_preauth=tally(22, count=2),
    returns=returns_tally(12, 7, 3, 2, 4, 1), condition_claims={"of": 2, "lost": 1},
    deliveries=deliveries_tally(12, 4, 1, 7), kind_not_stated=tally(47, count=1),
    bands=[band("BTC", -7, 1, did_not_hold=1), band("EUR", 0, 1, did_not_hold=1),
           band("EUR", 1, 2, held=1, did_not_hold=1), band("USD", None, 1, undecided=1),
           band("USD", 0, 1, held=1), band("USD", 1, 10, held=5, did_not_hold=1, undecided=4),
           band("USD", 2, 3, held=1, did_not_hold=1, undecided=1), band("USD", 3, 1, undecided=1)],
    roles=tally(22, provided=10, bought=12), happened=tally(22, stamped_by_both=7, receipt_only=10, no_record=5),
    disputes={"raised": disputes_tally(4, {"for": 1, "open": 2, "against": 1}, {"rail": 3, "network": 1}),
              "received": disputes_tally(4, {"open": 2, "against": 1, "for": 1},
                                         {"network": 2, "external": 1, "rail": 1})},
)
FULL_6 = {"policy": POLICY_3M, "as_of": AS_OF_3, "deals": DEALS_6, "derivation": SH6}


def _set(member: str, value) -> Any:
    return lambda c: c.update({member: value})


def _with_return(deals: list, ref: str, r: dict) -> list:
    """``deals`` with the return ``r`` the holder's side recorded alone added to ``ref``: after the results
    that have a record of the holder's side, before those the other side recorded alone (SH §15.2)."""
    out = copy.deepcopy(deals)
    d = next(d for d in out if d["deal"] == ref)
    holder = "buyer" if d["role"] == "bought" else "seller"
    assert r["recorded_by"] == holder, r
    other = next((i for i, x in enumerate(d["returns"]) if x["recorded_by"] not in ("both", holder)),
                 len(d["returns"]))
    d["returns"].insert(other, r)
    return out


def _with_returns(deals: list, ref: str, returns: tuple) -> list:
    out = copy.deepcopy(deals)
    next(d for d in out if d["deal"] == ref)["returns"] = list(returns)
    return out


def cases_6() -> list:
    return [
        # Positive.
        case("counts-by-kind", "The /5 shelf with row kinds, and six more deals: returns recorded by both as "
             "used, by both in conditions that differ, by the buyer alone and by the seller alone; two returns "
             "each named by its receipt; a receipt recorded before the return that names it, then a return and a receipt neither naming the other; a return the seller "
             "never received before a used return its receipt names; a return in the window of a deal agreed "
             "before it, and a pair whose earlier record is before the window; a delivery row with no kind; a "
             "condition claim the holder raised and lost beside a payment dispute, and one the other side raised; "
             "deliveries confirmed by the buyer, stated by the seller alone, by the buyer alone, in disagreement, "
             "with no statement, both sides stating not met, ruled and not reached",
             ["§15"], PERSON_3M_6, props(), **FULL_6),
        case("counts-by-kind-without-shelf", "The same card, checked without the deal entries: the counts are the "
             "holder's statement", ["§15"], PERSON_3M_6, props(counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF_3, derivation=SH6),
        case("counts-by-kind-card-only", "The same card, checked with nothing beside it", ["§15"], PERSON_3M_6,
             props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH6),
        case("return-without-time", "deal-603 gains a return the buyer recorded alone whose records hold no "
             "time: it is in the window (at null) and leaves local_times as it was",
             ["§15.3"], mutate(PERSON_3M_6, _set("returns", returns_tally(13, 7, 4, 2, 4, 1))),
             props(), **{**FULL_6, "deals": _with_return(DEALS_6, "deal-603", ret(None, "buyer", "used"))}),
        # SH §15.2's order on the seller's card (deal-601, provided; returns count only on bought deals, so
        # the counts stay PERSON_3M_6's). The buyer returns A (10-10, used) then B (10-11, used); the seller
        # receipts R1 (10-12, used), naming A, then R2 (10-13, unused), naming none: A's pair at R1's place,
        # then R2, then B, which only the buyer's book holds.
        case("seller-card-return-order", "deal-601, the holder's sale, lists its returns in the seller's "
             "book's order: the pair at the seller's receipt, the seller's lone receipt, then the buyer's "
             "lone return", ["§15.2"], PERSON_3M_6, props(),
             **{**FULL_6, "deals": _with_returns(DEALS_6, "deal-601", (
                 ret("2026-10-10T10:00:00Z", "both", "used"), ret("2026-10-13T10:00:00Z", "seller", "unused"),
                 ret("2026-10-11T10:00:00Z", "buyer", "used")))}),
        # Crossed receipts: the buyer returns A (10-10) then B (10-11); the seller receipts B (10-12) first,
        # then A (10-13). The seller's card lists B's pair first: the order is not a timeline.
        case("seller-card-crossed-receipts", "deal-601's two pairs in the seller's book's order: B's receipt "
             "came first, so B's pair is listed before A's although A was returned first",
             ["§15.2"], PERSON_3M_6, props(),
             **{**FULL_6, "deals": _with_returns(DEALS_6, "deal-601", (
                 ret("2026-10-11T10:00:00Z", "both", "used"), ret("2026-10-10T10:00:00Z", "both", "used")))}),
        # Negative: counts that agree with each other but not with the entries.
        case("receipt-counted-as-return", "deal-605's pair counted as a buyer return and a seller receipt",
             ["§15.1", "§15.3"], mutate(PERSON_3M_6, _set("returns", returns_tally(13, 6, 4, 3, 4, 1))),
             props(counts_recompute="FAIL"), **FULL_6),
        case("unnamed-pair-counted-once", "deal-605's later return and receipt, neither naming the other, "
             "counted as one pair", ["§15.1", "§15.3"],
             mutate(PERSON_3M_6, _set("returns", returns_tally(11, 8, 2, 1, 4, 1))),
             props(counts_recompute="FAIL"), **FULL_6),
        case("receipts-on-second-return", "deal-604's two receipts both paired with its second return: one buyer "
             "return, one pair and one seller receipt",
             ["§15.1", "§15.3"], mutate(PERSON_3M_6, _set("returns", returns_tally(13, 6, 4, 3, 3, 1))),
             props(counts_recompute="FAIL"), **FULL_6),
        case("paired-by-position", "deal-606's receipt paired by position with the return the seller never "
             "received: one pair that differs and one buyer return, no used return",
             ["§15.1", "§15.3"], mutate(PERSON_3M_6, _set("returns", returns_tally(12, 7, 3, 2, 3, 2))),
             props(counts_recompute="FAIL"), **FULL_6),
        case("seller-only-used-both", "deal-603's receipt the seller recorded alone counted in used_both",
             ["§15.3"], mutate(PERSON_3M_6, _set("returns", returns_tally(12, 7, 3, 2, 5, 1))),
             props(counts_recompute="FAIL"), **FULL_6),
        case("kindless-delivery-counted", "deal-311's row, with no kind, counted as a delivery the buyer "
             "confirmed", ["§15.3"], mutate(PERSON_3M_6, _set("deliveries", deliveries_tally(13, 5, 1, 7))),
             props(counts_recompute="FAIL"), **FULL_6),
        case("seller-only-confirmed", "deal-601's delivery stated by the seller alone counted as confirmed by "
             "the buyer", ["§15.3"], mutate(PERSON_3M_6, _set("deliveries", deliveries_tally(12, 5, 0, 7))),
             props(counts_recompute="FAIL"), **FULL_6),
        # Negative: counts that do not agree with each other.
        case("returns-not-partitioned", "returns' both, buyer_only and seller_only do not add up to its of",
             ["§15.3"], mutate(PERSON_3M_6, _set("returns", returns_tally(13, 7, 3, 2, 4, 1))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_6),
        case("used-and-differs-above-both", "used_both and condition_differs together exceed returns.both",
             ["§15.3"], mutate(PERSON_3M_6, _set("returns", returns_tally(12, 7, 3, 2, 6, 2))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_6),
        case("raised-disputes-without-of", "The card with the raised disputes' of left out: a denominator FAIL, not a "
             "crash on the condition claims' comparison with it", ["§15.3"],
             mutate(PERSON_3M_6, lambda c: c["disputes"]["raised"].pop("of")),
             props(denominator="FAIL", counts_recompute=NC), **FULL_6),
        case("v5-card-for-v6-request", "A /5 card answering a /6 request", ["§15.3"], PERSON_3M_5,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_6),
        case("v6-card-for-v5-request", "A /6 card answering a /5 request", ["§15.3"], PERSON_3M_6,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_5),
    ]


# standard_history/7 (SH §16): /6 with each dispute's `finality` as of the card's time, and by_outcome split.
# DEALS_6's disputes with their finality: deal-302's `for` (final: the challenge window passed unchallenged),
# deal-601's `for` (final), deal-308's `against` the holder (provisional: a ruling marked final, still inside its
# challenge_by) and deal-602's raised `against` (provisional: challenged in time, undecided at the anchor); the open
# disputes' finality is none.
FINALITY_7 = {("deal-302", 0): "final", ("deal-601", 0): "final", ("deal-308", 0): "provisional",
              ("deal-602", 0): "provisional"}


def deals7(finality: dict | None = None, outcome: dict | None = None) -> list:
    """DEALS_6 as /7 entries: each dispute gains `finality` (none unless FINALITY_7, or ``finality``, says
    otherwise), with ``outcome`` replacing a dispute's outcome where given."""
    fin = {**FINALITY_7, **(finality or {})}
    out = copy.deepcopy(DEALS_6)
    for d in out:
        for i, x in enumerate(d["disputes"]):
            if outcome and (d["deal"], i) in outcome:
                x["outcome"] = outcome[(d["deal"], i)]
            x["finality"] = fin.get((d["deal"], i), "none")
            assert (x["finality"] == "none") == (x["outcome"] in ("open", "withdrawn")), (d["deal"], x)
    return out


DEALS_7 = deals7()


def card7(base: dict, raised: dict, received: dict, lost: int) -> dict:
    """A /7 card: ``base``, a /6 card, under SH7, with each side's by_outcome replaced and the condition
    claims lost as given (SH §16.3), in the counting table's member order."""
    c = copy.deepcopy(base)
    c["derivation"] = SH7
    for side, parts in (("raised", raised), ("received", received)):
        c["disputes"][side]["by_outcome"] = {"of": c["disputes"][side]["of"], **{k: parts.get(k, 0) for k in OUTCOMES_7}}
    c["condition_claims"] = {"of": c["condition_claims"]["of"], "lost": lost}
    return c


OUTCOMES_7 = ["open", "withdrawn", "for_provisional", "for_final", "against_provisional", "against_final",
              "split_provisional", "split_final", "no_finding_provisional", "no_finding_final"]

# SH §16 by hand over DEALS_7: PERSON_3M_6's disputes as /6 counts them, each as `finality` says. Raised: deal-302's
# `for` is final, deal-602's `against` the holder is provisional, and two are open. Received: deal-308's `against` is
# provisional, deal-601's `for` is final, and two are open. The holder's one lost condition claim (deal-602's) is
# still provisional, so none is lost yet.
PERSON_3M_7 = card7(PERSON_3M_6, {"open": 2, "for_final": 1, "against_provisional": 1},
                    {"open": 2, "against_provisional": 1, "for_final": 1}, lost=0)
FULL_7 = {"policy": POLICY_3M, "as_of": AS_OF_3, "deals": DEALS_7, "derivation": SH7}


def cases_7() -> list:
    final_loss = deals7({("deal-602", 0): "final"})
    split_deals = deals7(
        {("deal-302", 0): "final", ("deal-601", 0): "provisional", ("deal-307", 0): "none"},
        {("deal-302", 0): "split", ("deal-601", 0): "no_finding", ("deal-307", 0): "withdrawn"})
    return [
        case("provisional-and-final", "PERSON_3M_6's disputes, each counted once as provisional or final: a "
             "ruling still inside its challenge window or challenged and undecided is provisional, one past it "
             "unchallenged is final, open ones are not split; the holder's one condition claim lost is still "
             "provisional, so it is not yet lost", ["§16.1", "§16.2", "§16.3"], PERSON_3M_7, props(), **FULL_7),
        case("provisional-and-final-without-shelf", "The same card, checked without the deal entries: the counts "
             "are the holder's statement", ["§16"], PERSON_3M_7, props(counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF_3, derivation=SH7),
        case("provisional-and-final-card-only", "The same card, checked with nothing beside it", ["§16"],
             PERSON_3M_7, props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH7),
        case("loss-final", "deal-602's lost condition claim is final, as of the card's time: it is in "
             "against_final and in condition_claims.lost", ["§16.2", "§16.3"],
             card7(PERSON_3M_6, {"open": 2, "for_final": 1, "against_final": 1},
                   {"open": 2, "against_provisional": 1, "for_final": 1}, lost=1),
             props(), **{**FULL_7, "deals": final_loss}),
        case("split-no-finding-withdrawn", "A split ruling that is final, a no-finding ruling still provisional, "
             "and a received dispute withdrawn (not split)", ["§16.2"],
             card7(PERSON_3M_6, {"open": 2, "split_final": 1, "against_provisional": 1},
                   {"open": 1, "withdrawn": 1, "against_provisional": 1, "no_finding_provisional": 1}, lost=0),
             props(), **{**FULL_7, "deals": split_deals}),
        # Negative: counts that agree with each other but not with the entries.
        case("provisional-counted-final", "deal-308's ruling, still provisional, counted as final",
             ["§16.1", "§16.2"],
             card7(PERSON_3M_6, {"open": 2, "for_final": 1, "against_provisional": 1},
                   {"open": 2, "against_final": 1, "for_final": 1}, lost=0),
             props(counts_recompute="FAIL"), **FULL_7),
        case("final-loss-not-counted-lost", "deal-602's lost condition claim is final but condition_claims.lost "
             "leaves it out", ["§16.3"],
             card7(PERSON_3M_6, {"open": 2, "for_final": 1, "against_final": 1},
                   {"open": 2, "against_provisional": 1, "for_final": 1}, lost=0),
             props(counts_recompute="FAIL"), **{**FULL_7, "deals": final_loss}),
        # Negative: counts that do not agree with each other.
        case("by-outcome-not-partitioned", "The raised by_outcome's parts do not add up to its of",
             ["§16.2"], mutate(PERSON_3M_7, lambda c: c["disputes"]["raised"]["by_outcome"].update(for_final=2)),
             props(denominator="FAIL", counts_recompute=NC), **FULL_7),
        case("lost-above-against-final", "condition_claims.lost counts a loss the raised disputes' against_final "
             "does not hold", ["§16.3"], mutate(PERSON_3M_7, lambda c: c["condition_claims"].update(lost=1)),
             props(denominator="FAIL", counts_recompute=NC), **FULL_7),
        case("by-outcome-with-v6-parts", "A /7 card whose by_outcome has /6's parts, not split by finality",
             ["§16.2"],
             mutate(PERSON_3M_7, lambda c: c["disputes"]["raised"].update(by_outcome={
                 "of": 4, "open": 2, "for": 1, "against": 1, "split": 0, "no_finding": 0, "withdrawn": 0})),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_7),
        case("v6-card-for-v7-request", "A /6 card answering a /7 request", ["§16.3"], PERSON_3M_6,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_7),
        case("v7-card-for-v6-request", "A /7 card answering a /6 request", ["§16.3"], PERSON_3M_7,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_6),
    ]


# standard_history/8 (SH §17): /7 with each dispute's `answer` as of the card's time and each deal's agreed
# forum classes, and two seller tallies. The counted provided deals of DEALS_7 are 301, 304, 305, 306, 308, 310,
# 311, 314, 315 and 601 (313 is agreed before the window). Their received disputes: deal-308's `against`, which
# the holder answered with a statement on the disputed row before the card's time, and deal-601's `for`, which
# the holder answered only after the card's time and whose response window had passed by it (so `unanswered`).
# deal-307's and deal-312's received disputes are on deals the holder bought, so in neither seller tally;
# deal-312's buyer answered it. Every other dispute is `unanswered`.
ANSWER_8 = {("deal-308", 0): "answered", ("deal-312", 0): "answered"}
# The forum classes each agreement names (SH §17.2): none, one, or several; a bought deal's too, which the seller
# tallies never read.
FORUMS_8 = {"deal-301": ["network"], "deal-305": ["auto", "external"], "deal-306": ["rail"],
            "deal-308": ["external"], "deal-311": ["network"], "deal-314": ["auto"],
            "deal-601": ["external", "network"], "deal-302": ["rail"], "deal-307": ["auto", "network"],
            "deal-602": ["network"]}


def deals8(answer: dict | None = None, forums: dict | None = None, deals: list | None = None) -> list:
    """DEALS_7 (or ``deals``) as /8 entries: each dispute gains `answer` (unanswered unless ANSWER_8, or
    ``answer``, says otherwise) and each deal `forums` (none unless FORUMS_8, or ``forums``, names some)."""
    ans = {**ANSWER_8, **(answer or {})}
    fs = {**FORUMS_8, **(forums or {})}
    out = copy.deepcopy(DEALS_7 if deals is None else deals)
    for d in out:
        for i, x in enumerate(d["disputes"]):
            x["answer"] = ans.get((d["deal"], i), "unanswered")
        d["forums"] = fs.get(d["deal"], [])
        assert d["forums"] == sorted(set(d["forums"])), d["deal"]
    return out


DEALS_8 = deals8()


def card8(base: dict, unanswered: dict, agreed_forums: dict) -> dict:
    """A /8 card: ``base``, a /7 card, under SH8 with the two seller tallies after kind_not_stated, in the
    counting table's member order."""
    c: dict = {}
    for k, v in base.items():
        c[k] = v
        if k == "kind_not_stated":
            c["unanswered"] = unanswered
            c["agreed_forums"] = agreed_forums
    c["derivation"] = SH8
    return copy.deepcopy(c)


def forums_tally(of: int, none: int, auto: int = 0, network: int = 0, rail: int = 0, external: int = 0) -> dict:
    return {"of": of, "none": none, "auto": auto, "network": network, "rail": rail, "external": external}


# SH §17.3 by hand over DEALS_8: PERSON_3M_7 with the seller tallies. unanswered: deal-308's and deal-601's received
# disputes, deal-601's not answered as of the card's time with its window passed (count); none waiting. agreed_forums over the 10 counted provided deals: 304,
# 310 and 315 name no forum; auto 305 and 314; network 301, 311 and 601; rail 306; external 305, 308 and 601.
# 305 and 601 name two classes each, so the classes add up to 9, above the 7 deals naming one.
PERSON_3M_8 = card8(PERSON_3M_7, {"of": 2, "count": 1, "waiting": 0}, forums_tally(10, 3, auto=2, network=3, rail=1, external=3))
FULL_8 = {"policy": POLICY_3M, "as_of": AS_OF_3, "deals": DEALS_8, "derivation": SH8}


def _bought_8(c: dict) -> None:
    """SH §17.3 by hand over deal-302 and deal-307 alone, both bought, both in the window: deal-302 undecided (its
    seller's delivery not yet due), deal-307 did not hold (the holder's payment agreed not met, not remedied);
    both USD decade 2; four rows, each with a kind; deal-302's raised dispute ruled for the holder, final, and
    deal-307's received one open. No deal provided, so both seller tallies are empty."""
    c.update(in_window=tally(2, counted=2, not_counted=0), class_missing=tally(2, count=0),
             outcomes=outs(2, did_not_hold=1, undecided=1), remedied=tally(1, count=0),
             not_honoured=tally(1, count=0), local_times=tally(2, count=0), shop_preauth=tally(2, count=0),
             returns=returns_tally(0, 0, 0, 0, 0, 0), condition_claims={"of": 0, "lost": 0},
             deliveries=deliveries_tally(0, 0, 0, 0), kind_not_stated=tally(4, count=0),
             bands=[band("USD", 2, 2, did_not_hold=1, undecided=1)], unpriced=outs(0),
             roles=tally(2, provided=0, bought=2), happened=tally(2, stamped_by_both=0, receipt_only=1, no_record=1))
    for side, outcome, forum in (("raised", "for_final", "rail"), ("received", "open", "network")):
        t = c["disputes"][side]
        t["of"] = t["by_outcome"]["of"] = t["by_forum"]["of"] = 1
        t["by_outcome"] = {k: int(k == outcome) for k in t["by_outcome"]} | {"of": 1}
        t["by_forum"] = {k: int(k == forum) for k in t["by_forum"]} | {"of": 1}


BOUGHT_8 = mutate(card8(PERSON_3M_7, {"of": 0, "count": 0, "waiting": 0}, forums_tally(0, 0)), _bought_8)


# One sale with several disputes (SH §17.3): deal-308, provided, also has a dispute the holder raised on its delivery
# row and a second one received on it, both open and unanswered with their windows passed. unanswered counts each
# received dispute, never the raised one and never once per sale: of 3 (308's two and 601's), count 2 (308's new one
# and 601's).
EXTRA_308 = [{"side": "raised", "outcome": "open", "forum": "rail", "row_kind": "delivery", "finality": "none",
              "answer": "unanswered"},
             {"side": "received", "outcome": "open", "forum": "network", "row_kind": "delivery",
              "finality": "none", "answer": "unanswered"}]


def _many_disputes(c: dict) -> None:
    c["unanswered"] = {"of": 3, "count": 2, "waiting": 0}
    for side, forum in (("raised", "rail"), ("received", "network")):
        t = c["disputes"][side]
        t["of"] += 1
        for k in ("of", "open"):
            t["by_outcome"][k] += 1
        for k in ("of", forum):
            t["by_forum"][k] += 1


def _deals_many_disputes() -> list:
    out = copy.deepcopy(DEALS_8)
    next(d for d in out if d["deal"] == "deal-308")["disputes"].extend(copy.deepcopy(EXTRA_308))
    return out


MANY_8 = mutate(PERSON_3M_8, _many_disputes)


def _withdrawn_in_window(c: dict) -> None:
    """MANY_8 with deal-308's second received dispute withdrawn within its window before any answer: in
    disputes.received as withdrawn, not open, and in neither part of unanswered."""
    c["unanswered"] = {"of": 3, "count": 1, "waiting": 0}
    by = c["disputes"]["received"]["by_outcome"]
    by["open"] -= 1
    by["withdrawn"] += 1


def _deals_withdrawn_in_window(answer: str = "withdrawn") -> list:
    """deal-308's second received dispute withdrawn: within its window before any answer (``withdrawn``),
    after its window passed with no answer (``unanswered``), or after an answer (``answered``)."""
    out = _deals_many_disputes()
    x = next(d for d in out if d["deal"] == "deal-308")["disputes"][2]
    assert x["side"] == "received", x
    x.update(outcome="withdrawn", answer=answer)
    return out


WITHDRAWN_8 = mutate(MANY_8, _withdrawn_in_window)
# The same withdrawn dispute, withdrawn only after its window passed with no answer: silence past the window is
# recorded, so it is in count (of 3, count 2: 601's and this one).
WITHDRAWN_LATE_8 = mutate(WITHDRAWN_8, _set("unanswered", {"of": 3, "count": 2, "waiting": 0}))


def cases_8() -> list:
    answered_late = deals8({("deal-601", 0): "answered"})
    waiting = deals8({("deal-601", 0): "waiting"})
    withdrawn = {**FULL_8, "deals": _deals_withdrawn_in_window()}
    bought_card, bought_only = BOUGHT_8, [d for d in DEALS_8 if d["deal"] in ("deal-302", "deal-307")]
    many = {**FULL_8, "deals": _deals_many_disputes()}
    return [
        case("seller-tallies", "PERSON_3M_7 with the two seller tallies: of the two disputes received on deals the "
             "holder provided, one answered before the card's time and one answered only after it, its response "
             "window passed, so unanswered "
             "as of it; the disputes received on deals it bought are in neither; of its ten deals as a seller, "
             "three name no forum and two name two classes, each counted in both", ["§17.1", "§17.2", "§17.3"],
             PERSON_3M_8, props(), **FULL_8),
        case("seller-tallies-without-shelf", "The same card, checked without the deal entries: the counts are the "
             "holder's statement", ["§17"], PERSON_3M_8, props(counts_recompute=NC),
             policy=POLICY_3M, as_of=AS_OF_3, derivation=SH8),
        case("seller-tallies-card-only", "The same card, checked with nothing beside it", ["§17"], PERSON_3M_8,
             props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH8),
        case("answered-late", "deal-601's received dispute answered before the card's time but after its response "
             "window passed: a late answer is an answer, so none unanswered",
             ["§17.1", "§17.3"], card8(PERSON_3M_7, {"of": 2, "count": 0, "waiting": 0},
                                       forums_tally(10, 3, auto=2, network=3, rail=1, external=3)),
             props(), **{**FULL_8, "deals": answered_late}),
        case("waiting-within-window", "deal-601's received dispute not answered as of the card's time, its response "
             "window still open (the card's time just inside it): waiting, not unanswered", ["§17.1", "§17.3"],
             card8(PERSON_3M_7, {"of": 2, "count": 0, "waiting": 1},
                   forums_tally(10, 3, auto=2, network=3, rail=1, external=3)),
             props(), **{**FULL_8, "deals": waiting}),
        case("withdrawn-within-window", "deal-308's second received dispute withdrawn within its response window "
             "before any answer: in neither part of unanswered", ["§17.1", "§17.3"], WITHDRAWN_8, props(),
             **withdrawn),
        case("withdrawn-after-window", "deal-308's second received dispute withdrawn only after its response "
             "window passed with no answer: unanswered, not left out for being withdrawn", ["§17.1", "§17.3"],
             WITHDRAWN_LATE_8, props(), **{**FULL_8, "deals": _deals_withdrawn_in_window("unanswered")}),
        case("withdrawn-after-answer", "deal-308's second received dispute answered, then withdrawn: answered",
             ["§17.1", "§17.3"], WITHDRAWN_8, props(),
             **{**FULL_8, "deals": _deals_withdrawn_in_window("answered")}),
        case("buyer-only", "A holder that only bought: one dispute raised and one received on its purchases, and "
             "both seller tallies empty", ["§17.3"], bought_card, props(), **{**FULL_8, "deals": bought_only}),
        case("one-sale-several-disputes", "deal-308, a sale, also has a dispute the holder raised and a second one "
             "it received, both unanswered: unanswered counts each received dispute, not the raised one and not "
             "once per sale", ["§17.1", "§17.3"], MANY_8, props(), **many),
        # Negative: counts that agree with each other but not with the entries.
        case("bought-dispute-counted", "deal-307's dispute, received on a deal the holder bought, counted in "
             "unanswered", ["§17.3"], mutate(PERSON_3M_8, _set("unanswered", {"of": 3, "count": 2, "waiting": 0})),
             props(counts_recompute="FAIL"), **FULL_8),
        case("unanswered-counted-answered", "deal-601's dispute, answered only after the card's time, counted as "
             "answered", ["§17.1"], mutate(PERSON_3M_8, _set("unanswered", {"of": 2, "count": 0, "waiting": 0})),
             props(counts_recompute="FAIL"), **FULL_8),
        case("bought-forum-counted", "deal-302's forum class, on a deal the holder bought, counted in agreed_forums",
             ["§17.3"], mutate(PERSON_3M_8, _set("agreed_forums", forums_tally(10, 3, auto=2, network=3, rail=2,
                                                                                external=3))),
             props(counts_recompute="FAIL"), **FULL_8),
        case("forum-classes-counted-once", "deal-305's two classes counted as one deal naming none",
             ["§17.3"], mutate(PERSON_3M_8, _set("agreed_forums", forums_tally(10, 4, auto=1, network=3, rail=1,
                                                                                external=2))),
             props(counts_recompute="FAIL"), **FULL_8),
        # Negative: counts that do not agree with each other.
        case("raised-dispute-counted", "deal-308's dispute the holder raised counted in unanswered", ["§17.3"],
             mutate(MANY_8, _set("unanswered", {"of": 4, "count": 3, "waiting": 0})), props(counts_recompute="FAIL"),
             **many),
        case("disputes-counted-per-sale", "unanswered counting deal-308 once, as a sale, not each dispute received "
             "on it", ["§17.3"], mutate(MANY_8, _set("unanswered", {"of": 2, "count": 1, "waiting": 0})),
             props(counts_recompute="FAIL"), **many),
        case("waiting-counted-unanswered", "deal-601's dispute, its response window still open, counted as "
             "unanswered (the card's time just past the window would make it so)", ["§17.1"],
             mutate(PERSON_3M_8, _set("unanswered", {"of": 2, "count": 1, "waiting": 0})),
             props(counts_recompute="FAIL"), **{**FULL_8, "deals": waiting}),
        case("withdrawn-counted", "deal-308's dispute withdrawn within its window counted as unanswered", ["§17.1"],
             mutate(WITHDRAWN_8, _set("unanswered", {"of": 3, "count": 2, "waiting": 0})),
             props(counts_recompute="FAIL"), **withdrawn),
        case("withdrawn-late-left-out", "deal-308's dispute withdrawn only after its window passed unanswered, left "
             "out of count for being withdrawn", ["§17.1"], WITHDRAWN_8, props(counts_recompute="FAIL"),
             **{**FULL_8, "deals": _deals_withdrawn_in_window("unanswered")}),
        case("forum-classes-below-named", "The forum classes add up to fewer than the deals naming one",
             ["§17.3"], mutate(PERSON_3M_8, _set("agreed_forums", forums_tally(10, 3, auto=1, network=2, rail=1,
                                                                                external=2))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_8),
        case("forum-class-above-named", "One forum class counts more deals than name a forum",
             ["§17.3"], mutate(PERSON_3M_8, _set("agreed_forums", forums_tally(10, 3, auto=2, network=8, rail=1,
                                                                                external=3))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_8),
        case("agreed-forums-not-provided", "agreed_forums counts other than the deals the holder provided",
             ["§17.3"], mutate(PERSON_3M_8, _set("agreed_forums", forums_tally(11, 4, auto=2, network=3, rail=1,
                                                                                external=3))),
             props(denominator="FAIL", counts_recompute=NC), **FULL_8),
        case("unanswered-above-of", "unanswered counts more disputes than it is of", ["§17.3"],
             mutate(PERSON_3M_8, _set("unanswered", {"of": 2, "count": 3, "waiting": 0})),
             props(denominator="FAIL", counts_recompute=NC), **FULL_8),
        case("unanswered-above-received", "unanswered is of more disputes than the holder received", ["§17.3"],
             mutate(PERSON_3M_8, _set("unanswered", {"of": 5, "count": 1, "waiting": 0})),
             props(denominator="FAIL", counts_recompute=NC), **FULL_8),
        case("unanswered-without-provided", "A holder that provided no deal with disputes in unanswered",
             ["§17.3"], mutate(bought_card, _set("unanswered", {"of": 1, "count": 1, "waiting": 0})),
             props(denominator="FAIL", counts_recompute=NC), **{**FULL_8, "deals": bought_only}),
        case("unanswered-parts-above-of", "unanswered's count and waiting add up to more than it is of", ["§17.3"],
             mutate(PERSON_3M_8, _set("unanswered", {"of": 2, "count": 1, "waiting": 2})),
             props(denominator="FAIL", counts_recompute=NC), **FULL_8),
        case("agreed-forums-without-none", "agreed_forums without its none part", ["§17.3"],
             mutate(PERSON_3M_8, lambda c: c["agreed_forums"].pop("none")),
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_8),
        case("v7-card-for-v8-request", "A /7 card answering a /8 request", ["§17.3"], PERSON_3M_7,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_8),
        case("v8-card-for-v7-request", "A /8 card answering a /7 request", ["§17.3"], PERSON_3M_8,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_7),
    ]


# SH §18.2: the settlements the holder's records name, one label per x402 settlement.
def settlement(name: str) -> str:
    return label("x402 settlement " + name)


# deal -> the settlement of each of its payment rows, in order; None, or no entry, where none passed.
# deal-306's second payment has none; deal-303 names deal-301's, and deal-603 that of deal-600, which is
# outside the window.
SETTLED_9 = {"deal-301": [settlement("a")], "deal-302": [settlement("b")], "deal-303": [settlement("a")],
             "deal-306": [settlement("c"), None], "deal-314": [settlement("d")], "deal-600": [settlement("e")],
             "deal-603": [settlement("e")]}


def deals9(settled: dict | None = None) -> list:
    """DEALS_8 as /9 entries: each row result gains `settlement`."""
    named = {**SETTLED_9, **(settled or {})}
    out = copy.deepcopy(DEALS_8)
    for d in out:
        passed = list(named.get(d["deal"], []))
        for r in d["rows"]:
            r["settlement"] = passed.pop(0) if r["kind"] == "payment" and passed else None
        assert not passed, d["deal"]
    return out


DEALS_9 = deals9()


def outside_payment(deals: list) -> dict:
    """SH §18.2 and §18.3 over ``deals``: one settlement supports one row, over every deal held; the
    tally is over the deals in the window that have a payment row."""
    winner: dict = {}
    for d in sorted(deals, key=lambda d: (d["agreed_at"], d["deal"])):
        for i, r in enumerate(d["rows"]):
            if r["settlement"] is not None:
                winner.setdefault(r["settlement"], (d["deal"], i))
    of = settled = 0
    for d in deals:
        if d["agreed_at"] < "2026-07-28T12:00:00Z":
            continue
        payments = [(i, r) for i, r in enumerate(d["rows"]) if r["kind"] == "payment"]
        if payments:
            of += 1
            settled += all(winner.get(r["settlement"]) == (d["deal"], i) for i, r in payments)
    return {"of": of, "settled_outside": settled, "no_outside_record": of - settled}


def card9(base: dict, *, business: dict | None = None) -> dict:
    """A /9 card: ``base``, a /8 card, under SH9 with `counts_label`; with ``business``, its
    outside_payment tally, a node holder's declared to be a business."""
    c: dict = {}
    for k, v in base.items():
        c[k] = v
        if k == "controller_class":
            if business is not None:
                c["holder_kind"], c["controller_class"] = "node", "node_declared"
                c["holder_business"] = "declared"
            c["counts_label"] = "self_reported"
        if k == "agreed_forums" and business is not None:
            c["outside_payment"] = business
    c["derivation"] = SH9
    return copy.deepcopy(c)


# By hand (SH §18.2, §18.3): 18 counted deals have a payment row; deal-301, deal-302 and deal-314 are
# settled outside.
OUTSIDE_9 = {"of": 18, "settled_outside": 3, "no_outside_record": 15}
PERSON_3M_9 = card9(PERSON_3M_8)
BUSINESS_9 = card9(PERSON_3M_8, business=OUTSIDE_9)
FULL_9 = {"policy": POLICY_3M, "as_of": AS_OF_3, "deals": DEALS_9, "derivation": SH9}


def cases_9() -> list:
    both_306 = deals9({"deal-306": [settlement("c"), settlement("f")]})
    same_twice = deals9({"deal-306": [settlement("c"), settlement("c")]})
    assert outside_payment(DEALS_9) == OUTSIDE_9 == outside_payment(same_twice)
    covered = {"of": 18, "settled_outside": 4, "no_outside_record": 14}
    assert outside_payment(both_306) == covered

    def reports(deals: list) -> list:
        return sorted({r["settlement"] for d in deals for r in d["rows"] if r["settlement"] is not None})

    def c9(cid: str, description: str, sections: list, card_value: dict, expected: dict, *,
           deals: list | None = None, handed: list | None = None, **inputs) -> dict:
        deals = DEALS_9 if deals is None else deals
        inputs = {**FULL_9, "deals": deals, **inputs}
        out = case(cid, description, sections, card_value, expected, **inputs)
        out["inputs"]["settlement_reports"] = reports(deals) if handed is None else handed
        return out

    def bad(cid: str, description: str, sections: list, card_value: dict, **kwargs) -> dict:
        return c9(cid, description, sections, card_value, props(card_form="FAIL", denominator=NC,
                                                                 counts_recompute=NC), **kwargs)

    def recount(cid: str, description: str, settled: int, **kwargs) -> dict:
        tallied = {"of": 18, "settled_outside": settled, "no_outside_record": 18 - settled}
        return c9(cid, description, ["§18.2"], mutate(BUSINESS_9, _set("outside_payment", tallied)),
                  props(counts_recompute="FAIL"), **kwargs)

    return [
        c9("label-only", "PERSON_3M_8 as a /9 card: every count self reported, no business members",
           ["§18.1", "§18.3"], PERSON_3M_9, props()),
        c9("business", "A node holder that declares itself a business: of its 18 counted deals with a payment, "
           "three are settled outside; one with a second payment unsettled, one naming a settlement an earlier "
           "deal has, and one naming the settlement of a deal outside the window are not", ["§18.2", "§18.3"],
           BUSINESS_9, props()),
        c9("business-every-row-settled", "deal-306's second payment has its own settlement too", ["§18.2"],
           card9(PERSON_3M_8, business=covered), props(), deals=both_306),
        c9("business-one-settlement-two-rows", "deal-306's two payments name one settlement: it supports one "
           "row, so the deal is not settled outside", ["§18.2"], BUSINESS_9, props(), deals=same_twice),
        c9("business-without-reports", "The deal entries handed over without the check reports: the counts "
           "cannot be recomputed", ["§18.3"], BUSINESS_9, props(counts_recompute=NC), handed=[]),
        case("business-card-only", "The same card, checked with nothing beside it", ["§18"], BUSINESS_9,
             props(window_from_policy=NC, as_of=NC, counts_recompute=NC), derivation=SH9),
        recount("partial-deal-counted-settled", "deal-306, with one of its two payments settled, counted as "
                "settled outside", 4),
        recount("settlement-counted-twice", "deal-303 counted on the settlement deal-301 has", 4),
        recount("settlement-reused-from-outside-window", "deal-603 counted on the settlement of deal-600, which "
                "is outside the window", 4),
        recount("one-settlement-two-rows-counted", "one settlement counted for both of deal-306's payments", 4,
                deals=same_twice),
        c9("outside-payment-parts", "outside_payment's parts do not add up to its total", ["§18.3"],
           mutate(BUSINESS_9, _set("outside_payment", {"of": 18, "settled_outside": 3, "no_outside_record": 14})),
           props(denominator="FAIL", counts_recompute=NC)),
        c9("outside-payment-above-counted", "outside_payment counts more deals than are counted", ["§18.3"],
           mutate(BUSINESS_9, _set("outside_payment", {"of": 23, "settled_outside": 3, "no_outside_record": 20})),
           props(denominator="FAIL", counts_recompute=NC)),
        bad("label-missing", "A /9 card without counts_label", ["§18.1"],
            mutate(PERSON_3M_9, lambda c: c.pop("counts_label"))),
        bad("label-other-value", "counts_label with another value", ["§18.1"],
            mutate(PERSON_3M_9, _set("counts_label", "peer_confirmed"))),
        bad("person-declared-business", "A person holder's card carrying holder_business", ["§18.3"],
            mutate(BUSINESS_9, lambda c: c.update(holder_kind="person", controller_class="person_declared"))),
        bad("business-other-value", "holder_business with another value", ["§18.3"],
            mutate(BUSINESS_9, _set("holder_business", "verified"))),
        bad("business-without-outside-payment", "holder_business without outside_payment", ["§18.3"],
            mutate(BUSINESS_9, lambda c: c.pop("outside_payment"))),
        bad("outside-payment-without-business", "outside_payment without holder_business", ["§18.3"],
            mutate(BUSINESS_9, lambda c: c.pop("holder_business"))),
        c9("v8-card-for-v9-request", "A /8 card answering a /9 request", ["§18.3"], PERSON_3M_8,
           props(card_form="FAIL", denominator=NC, counts_recompute=NC)),
        case("v9-card-for-v8-request", "A /9 card answering a /8 request", ["§18.3"], PERSON_3M_9,
             props(card_form="FAIL", denominator=NC, counts_recompute=NC), **FULL_8),
    ]


def finality_cases() -> list:
    """SH §16.1: a ruling's finality as of the card's time, from its mark, its challenge_by and a challenge."""
    def z(day: str) -> str:
        return f"2026-10-{day}T12:00:00Z"

    def c(cid: str, description: str, final: bool, by: str | None, challenges: list, at: str, expected: str) -> dict:
        return {"id": cid, "description": description,
                "inputs": {"ruling": {"final": final, "challenge_by": by, "challenges": challenges}, "at": at},
                "expected": expected}

    def ch(made: str, decided: str | None = None) -> dict:
        return {"at": z(made), "decided_at": z(decided) if decided else None}
    return [
        c("before-challenge-by", "A ruling marked final, the card's time before challenge_by", True, z("20"), [],
          z("10"), "provisional"),
        c("at-challenge-by", "The card's time is challenge_by itself: still inside it", True, z("20"), [], z("20"),
          "provisional"),
        c("after-challenge-by-unchallenged", "The card's time is after challenge_by and no challenge was made", True,
          z("20"), [], z("21"), "final"),
        c("challenged-in-time-undecided", "Challenged before challenge_by, no decision, the card's time after "
          "challenge_by", True, z("20"), [ch("18")], z("25"), "provisional"),
        c("challenged-in-time-then-decided", "Challenged before challenge_by and decided before the card's time",
          True, z("20"), [ch("18", "23")], z("25"), "final"),
        c("decided-inside-window", "Challenged and decided while the window is still open: another challenge can "
          "still come in, so the ruling is provisional", True, z("20"), [ch("15", "17")], z("18"), "provisional"),
        c("challenged-at-challenge-by", "Challenged at challenge_by itself, in time, and undecided", True, z("20"),
          [ch("20")], z("25"), "provisional"),
        c("decision-after-card-time", "Challenged in time; the decision is after the card's time, so it does not "
          "yet exist", True, z("20"), [ch("18", "27")], z("25"), "provisional"),
        c("late-challenge", "A challenge made after challenge_by does not make the ruling provisional", True,
          z("20"), [ch("22")], z("25"), "final"),
        c("two-challenges-one-decided", "Two challenges made in time, the first decided and the second not: the "
          "ruling is provisional", True, z("20"), [ch("17", "22"), ch("19")], z("25"), "provisional"),
        c("two-challenges-first-undecided", "Two challenges made in time, the first undecided and the second "
          "decided: the ruling is provisional", True, z("20"), [ch("17"), ch("19", "23")], z("25"), "provisional"),
        c("two-challenges-both-decided", "Two challenges made in time, both decided before the card's time", True,
          z("20"), [ch("17", "22"), ch("19", "23")], z("25"), "final"),
        c("not-marked-final", "A ruling not marked final stays provisional past challenge_by", False, z("20"), [],
          z("25"), "provisional"),
        c("final-without-challenge-by", "A ruling marked final with no challenge_by has no derived window and is "
          "final", True, None, [], z("10"), "final"),
        c("not-final-without-challenge-by", "A ruling not marked final and with no challenge_by is provisional",
          False, None, [], z("10"), "provisional"),
    ]


def _dump(value: Any) -> bytes:
    return (json.dumps(value, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


# HF §6.1: what the standard_history/1 counting table and wording pack restate of this document.
DEAL_ENTRY = ["deal", "agreed_at", "counterparty_class", "role", "amount", "outcome", "happened", "disputes"]  # §5.2
COUNTERPARTY_CLASSES = ["person_agent", "business_agent", "shop_preauth"]  # §7
NOT_COUNTED = ["shop_preauth"]  # §5.3
RECORD_KINDS = ["receipt_document"]  # §8
UNITS = ["deals", "disputes"]  # §4
UNITS_6 = ["returns", "rows"]  # §15.3: returns and row results are counted too
PACK_STRINGS = {  # §2, §6 "What a verifier shows"
    "count.of": "{count} of {of}",
    "counts.cover": "the counts cover counted deals in the stated window",
    "counts.not_recomputed": "the holder's statement under the holder key, not recomputed",
    "deals.not_counted": "deals in the window not counted",
    "deals.undecided": "counted deals without a decided outcome",
}
PACK_STRINGS_2 = {**PACK_STRINGS, "deals.unpriced": "counted deals without a recorded amount, in no value band"}
# §11.2, §11.8 for /3.
DEAL_ENTRY_3 = ["deal", "agreed_at", "counterparty_class", "left_out", "role", "amount", "rows", "happened",
                "disputes"]
DEAL_ENTRY_4 = [m if m != "left_out" else "no_witness_time" for m in DEAL_ENTRY_3]  # §12
ROW_RESULT = ["owed_by", "status", "value", "remedy", "local"]
ROW_STATUSES = ["not_reached", "not_due", "no_statement", "waiting", "uncontested", "agreed_so_far", "agreed",
                "in_disagreement", "in_dispute", "ruled"]
NOT_COUNTED_3 = ["shop_preauth", "no_witness_time"]
PACK_STRINGS_3 = {
    **PACK_STRINGS_2,
    "deals.undecided": "counted deals not decided: a row not yet final, not reached, in disagreement or dispute, or without the statement it needed",
    "deals.local_times": "counted deals with a row that rests on a record no witness timed",
    "deals.remedied": "of the deals that did not hold, those whose unmet rows the holder remedied",
    "deals.not_honoured": "of the deals that did not hold, those where the holder did not honour a ruling",
    "deals.not_counted.reasons": "of the deals not counted, by why: a shop purchase paid up front, or no time from a witness the agreement names",
    "coverage.start": "complete from {coverage_start}; before it, the deals the holder carried into its shelf log",
    "level.recomputed": "recounted from the holder's whole shelf",
    "level.form_only": "checked for its form only",
    "anchor.unwitnessed": "unwitnessed: no witness receipt for this snapshot",
    "anchor.witnessed_only": "the witness timed this snapshot, not the records the counts rest on",
}
PACK_STRINGS_4 = {**{k: v for k, v in PACK_STRINGS_3.items() if k != "deals.not_counted.reasons"},  # §12
                  "deals.local_times": "counted deals with a row that rests on a record no witness timed, or with "
                                       "no witnessed time at all"}
PACK_STRINGS_5 = {**{k: v for k, v in PACK_STRINGS_4.items() if k != "deals.not_counted"},  # §14
                  "counts.cover": "the counts cover every deal in the stated window",
                  "deals.shop_preauth": "counted deals that were shop purchases paid up front"}
PACK_STRINGS_6 = {**PACK_STRINGS_5,  # §15.3 "What a verifier shows"
                  "deals.returns": "returns in the window, by who recorded them: both sides, only the buyer or only the seller",
                  "deals.returns.used_both": "returns both sides recorded as used",
                  "deals.returns.condition_differs": "returns the two sides recorded in different conditions",
                  "deals.condition_claims": "condition claims the holder raised, and how many it lost",
                  "deals.deliveries": "of the holder's deliveries as a seller: confirmed by the buyer, stated only by the seller, or neither",
                  "deals.kind_not_stated": "rows of the counted deals that state no kind"}
PACK_STRINGS_7 = {**PACK_STRINGS_6,  # §16.3 "What a verifier shows"
                  "deals.condition_claims": "condition claims the holder raised, and how many it lost with a final ruling",
                  "deals.disputes.provisional": "disputes with a ruling not yet final: still inside its challenge window, "
                                                "challenged and not yet decided, or not marked final"}
FINALITIES = ["provisional", "final", "none"]  # §16.1
FORUM_CLASSES = ["auto", "network", "rail", "external"]  # §5.4, §17.2
ANSWERS = ["answered", "waiting", "unanswered", "withdrawn"]  # §17.1
PACK_STRINGS_8 = {**PACK_STRINGS_7,  # §17.3 "What a verifier shows"
                  "deals.unanswered": "disputes buyers raised on the holder's sales still unanswered as of the "
                                      "card's time, with the response window passed or no witnessed time to "
                                      "measure it from",
                  "deals.unanswered.waiting": "disputes on the holder's sales not answered yet, with the response "
                                              "window still open",
                  "deals.agreed_forums": "the holder's sales by the forums their agreements name: how many name "
                                         "none, and how many name each kind"}
PACK_STRINGS_9 = {**PACK_STRINGS_8,  # §18.3 "What a verifier shows"
                  "deals.self_reported": "every count on this card is self reported",
                  "deals.holder_business": "the holder declares itself a business",
                  "deals.outside_payment": "of the holder's deals with a payment, how many an outside record "
                                           "shows settled, and how many have no outside record"}
ROW_KINDS = ["delivery", "condition", "warranty", "payment", "other", "not_stated"]  # §15.1
STATED_BY = ["none", "holder", "counterparty", "both"]  # §15.2
RETURN_RESULT = ["at", "recorded_by", "condition"]  # §15.2


def check_frame(all_cases: list, instance: str = SH1) -> None:
    """HF §6.3: the instance's counting table and wording pack (``spec/history-frame/``) equal, member
    for member, what this generator's constants and cases give, and every case's ``standard`` is
    HF §4.5's acceptance rule under the table's ``may_be_not_checked``."""
    if instance in (SH3, SH4, SH5, SH6, SH7, SH8, SH9):
        check_frame_3(all_cases, instance)
        return
    table, pack = history_frame.load(instance)
    model = PERSON_3M if instance == SH1 else PERSON_3M_2
    raised = PERSON_3M["disputes"]["raised"]
    every_deal = [d for c in all_cases for d in c["inputs"].get("deals", [])]
    assert all(set(d) <= set(DEAL_ENTRY) for d in every_deal), "deal entry"
    assert {d["counterparty_class"] for d in every_deal if "counterparty_class" in d} <= set(COUNTERPARTY_CLASSES)
    # §5.3 on the positive case: in_window.not_counted is the deals in the window of a class in NOT_COUNTED.
    person = next(c for c in all_cases if c["id"] == ("person-3-months" if instance == SH1 else "unpriced-counted"))
    in_window = [d for d in person["inputs"]["deals"] if d["agreed_at"] >= "2026-07-28T12:00:00Z"]
    assert model["in_window"]["not_counted"] == sum(d.get("counterparty_class") in NOT_COUNTED for d in in_window)
    standard = [c["expected"]["properties"] for c in all_cases if c["expected"]["standard"]]
    expected_table = {
        **history_frame.header("counting_table", instance),
        "inputs": {"deal_entry": DEAL_ENTRY,
                   "dispute_entry": list(deal("x", "", "", {}, "", "", None, (("s", "o", "f"),))["disputes"][0]),
                   "counterparty_class": COUNTERPARTY_CLASSES, "not_counted": NOT_COUNTED,
                   "record_kinds": RECORD_KINDS},
        "card_members": list(model),
        "tallies": {**{name: list(model[name]) for name in
                       ("in_window", "class_missing", "outcomes")},
                    "band": list(model["bands"][0]),
                    **({"unpriced": list(model["unpriced"])} if "unpriced" in model else {}),
                    **{name: list(model[name]) for name in ("roles", "happened", "disputes")},
                    "dispute": list(raised), "by_outcome": list(raised["by_outcome"]),
                    "by_forum": list(raised["by_forum"])},
        "units": UNITS,
        "properties": list(PROPERTIES),
        "may_be_not_checked": history_frame.not_checked_when_accepted(standard, list(PROPERTIES)),
    }
    assert table == expected_table, "counting table differs from this generator"
    assert pack == {**history_frame.header("wording_pack", instance), "language": "en",
                    "strings": PACK_STRINGS if instance == SH1 else PACK_STRINGS_2}, \
        "wording pack differs from this generator"
    for c in all_cases:
        statuses = c["expected"]["properties"]
        assert c["expected"]["standard"] is history_frame.accepted(statuses, table["may_be_not_checked"]), c["id"]


def check_frame_3(all_cases: list, instance: str = SH3) -> None:
    """HF §6.3 for /3 (SH §11), /4 (SH §12), /5 (SH §14) and /6 (SH §15): its counting table and
    wording pack restate the section and this generator's cases."""
    v9 = instance == SH9
    v8 = instance == SH8 or v9
    v7 = instance == SH7 or v8
    v6 = instance == SH6 or v7
    v5 = instance == SH5 or v6
    v4 = instance == SH4 or v5
    table, pack = history_frame.load(instance)
    model = BUSINESS_9 if v9 else PERSON_3M_8 if v8 else PERSON_3M_7 if v7 else PERSON_3M_6 if v6 else PERSON_3M_5 if v5 else PERSON_3M_4 if v4 else PERSON_3M_3
    raised = model["disputes"]["raised"]
    # Only the cases checked under this token: a card answering another token's request may carry
    # that token's deals.
    every_deal = [d for c in all_cases if c["inputs"]["derivation"] == instance for d in c["inputs"].get("deals", [])]
    deal_entry = DEAL_ENTRY_4 + ["returns"] + (["forums"] if v8 else []) if v6 else DEAL_ENTRY_4 if v4 else DEAL_ENTRY_3
    row_result = ROW_RESULT + ["kind", "stated_by"] + (["settlement"] if v9 else []) if v6 else ROW_RESULT
    dispute_entry = (["side", "outcome", "forum"] + (["row_kind"] if v6 else []) + (["finality"] if v7 else [])
                     + (["answer"] if v8 else []))
    assert all(set(d) <= set(deal_entry) for d in every_deal), "deal entry"
    every_row = [r for d in every_deal for r in d["rows"]]
    assert all(set(r) <= set(row_result) for r in every_row), "row result"
    assert all(list(x) == dispute_entry for d in every_deal for x in d["disputes"]), "dispute entry"
    if v6:
        assert {r["kind"] for r in every_row} <= set(ROW_KINDS) and {r["stated_by"] for r in every_row} <= set(STATED_BY)
        assert all(list(x) == RETURN_RESULT for d in every_deal for x in d["returns"]), "return result"
    assert {r["status"] for r in every_row} <= set(ROW_STATUSES), "row status"
    in_window = [d for d in (DEALS_6 if v6 else DEALS_5 if v5 else DEALS_4 if v4 else DEALS_3)
                 if d["agreed_at"] >= "2026-07-28T12:00:00Z"]
    shops = sum(d.get("counterparty_class") == "shop_preauth" for d in in_window)
    assert model["in_window"]["not_counted"] == (0 if v5 else sum(
        d.get("counterparty_class") in NOT_COUNTED_3 or d.get("left_out") in NOT_COUNTED_3 for d in in_window))
    assert not v5 or (shops == 2 and model["shop_preauth"]["count"] == shops)
    standard = [c["expected"]["properties"] for c in all_cases if c["expected"]["standard"]]
    not_counted = {} if v4 else {"not_counted": NOT_COUNTED_3}
    expected_table = {
        **history_frame.header("counting_table", instance),
        "inputs": {"deal_entry": deal_entry,
                   "row_result": row_result,
                   "row_status": ROW_STATUSES,
                   "row_value": ["met", "not_met"],
                   "remedy": ["none", "due", "made", "not_honoured"],
                   "unruled_remedy": ["none", "made"],
                   "owed_by": ["holder", "counterparty"],
                   **({"row_kind": ROW_KINDS, "stated_by": STATED_BY} if v6 else {}),
                   **({"finality": FINALITIES} if v7 else {}),
                   **({"forum_class": FORUM_CLASSES, "answer": ANSWERS} if v8 else {}),
                   "dispute_entry": dispute_entry,
                   **({"return_result": RETURN_RESULT, "return_recorded_by": ["both", "buyer", "seller"],
                       "return_condition": ["used", "unused", "differs"]} if v6 else {}),
                   "counterparty_class": COUNTERPARTY_CLASSES, **not_counted,
                   "record_kinds": RECORD_KINDS},
        "card_members": list(model),
        "tallies": {"in_window": list(model["in_window"]),
                    **({} if v4 else {"not_counted": list(model["not_counted"])}),
                    "class_missing": list(model["class_missing"]),
                    "outcomes": list(model["outcomes"]), "remedied": list(model["remedied"]),
                    "not_honoured": list(model["not_honoured"]),
                    "local_times": list(model["local_times"]),
                    **({"shop_preauth": list(model["shop_preauth"])} if v5 else {}),
                    **({name: list(model[name]) for name in ("returns", "condition_claims", "deliveries",
                                                             "kind_not_stated")} if v6 else {}),
                    **({name: list(model[name]) for name in ("unanswered", "agreed_forums")} if v8 else {}),
                    **({"outside_payment": list(model["outside_payment"])} if v9 else {}),
                    "band": list(model["bands"][0]), "unpriced": list(model["unpriced"]),
                    **{name: list(model[name]) for name in ("roles", "happened", "disputes")},
                    "dispute": list(raised), "by_outcome": list(raised["by_outcome"]),
                    "by_forum": list(raised["by_forum"])},
        "units": UNITS + (UNITS_6 if v6 else []),
        "properties": list(PROPERTIES),
        "may_be_not_checked": history_frame.not_checked_when_accepted(standard, list(PROPERTIES)),
    }
    assert table == expected_table, "counting table differs from this generator"
    assert pack == {**history_frame.header("wording_pack", instance), "language": "en",
                    "strings": PACK_STRINGS_9 if v9 else PACK_STRINGS_8 if v8 else PACK_STRINGS_7 if v7 else PACK_STRINGS_6 if v6 else PACK_STRINGS_5 if v5 else PACK_STRINGS_4 if v4
                    else PACK_STRINGS_3}, \
        "wording pack differs from this generator"
    for c in all_cases:
        assert c["expected"]["standard"] is history_frame.accepted(c["expected"]["properties"],
                                                                   table["may_be_not_checked"]), c["id"]


def build() -> dict:
    all_cases, all_cases_2, all_cases_3, all_cases_4 = cases(), cases_2(), cases_3(), cases_4()
    all_cases_5, all_cases_6, all_cases_7, all_cases_8 = cases_5(), cases_6(), cases_7(), cases_8()
    all_cases_9 = cases_9()
    ids = [c["id"] for c in all_cases + all_cases_2 + all_cases_3 + all_cases_4 + all_cases_5 + all_cases_6 + all_cases_7
           + all_cases_8 + all_cases_9]
    assert len(ids) == len(set(ids)), "duplicate case id"
    check_frame(all_cases)
    check_frame([c for c in all_cases_2 if c["inputs"]["derivation"] == SH2], SH2)
    check_frame([c for c in all_cases_3 if c["inputs"]["derivation"] == SH3], SH3)
    check_frame([c for c in all_cases_4 if c["inputs"]["derivation"] == SH4], SH4)
    check_frame([c for c in all_cases_5 if c["inputs"]["derivation"] == SH5], SH5)
    check_frame([c for c in all_cases_6 if c["inputs"]["derivation"] == SH6], SH6)
    check_frame([c for c in all_cases_7 if c["inputs"]["derivation"] == SH7], SH7)
    check_frame([c for c in all_cases_8 if c["inputs"]["derivation"] == SH8], SH8)
    check_frame([c for c in all_cases_9 if c["inputs"]["derivation"] == SH9], SH9)
    corpus = {"set": SET, "status": STATUS, "spec": SPEC, "properties": list(PROPERTIES),
              "count": len(all_cases), "cases": all_cases}
    corpus_2 = {"set": SET, "status": STATUS_2, "spec": SPEC, "derivation": SH2, "properties": list(PROPERTIES),
                "count": len(all_cases_2), "cases": all_cases_2}
    corpus_3 = {"set": SET, "status": STATUS_3, "spec": SPEC, "derivation": SH3, "properties": list(PROPERTIES),
                "count": len(all_cases_3), "cases": all_cases_3}
    corpus_4 = {"set": SET, "status": STATUS_4, "spec": SPEC, "derivation": SH4, "properties": list(PROPERTIES),
                "count": len(all_cases_4), "cases": all_cases_4}
    corpus_5 = {"set": SET, "status": STATUS_5, "spec": SPEC, "derivation": SH5, "properties": list(PROPERTIES),
                "count": len(all_cases_5), "cases": all_cases_5}
    corpus_6 = {"set": SET, "status": STATUS_6, "spec": SPEC, "derivation": SH6, "properties": list(PROPERTIES),
                "count": len(all_cases_6), "cases": all_cases_6}
    corpus_7 = {"set": SET, "status": STATUS_7, "spec": SPEC, "derivation": SH7, "properties": list(PROPERTIES),
                "count": len(all_cases_7), "cases": all_cases_7}
    corpus_8 = {"set": SET, "status": STATUS_8, "spec": SPEC, "derivation": SH8, "properties": list(PROPERTIES),
                "count": len(all_cases_8), "cases": all_cases_8}
    corpus_9 = {"set": SET, "status": STATUS_9, "spec": SPEC, "derivation": SH9, "properties": list(PROPERTIES),
                "count": len(all_cases_9), "cases": all_cases_9}
    cases_f = finality_cases()
    corpus_f = {"set": SET, "status": STATUS_F, "spec": SPEC, "count": len(cases_f), "cases": cases_f}
    files = {"vectors.json": _dump(corpus), "vectors-2.json": _dump(corpus_2), "vectors-3.json": _dump(corpus_3),
             "vectors-4.json": _dump(corpus_4), "vectors-5.json": _dump(corpus_5), "vectors-6.json": _dump(corpus_6),
             "vectors-7.json": _dump(corpus_7), "vectors-8.json": _dump(corpus_8), "vectors-9.json": _dump(corpus_9),
             "finality-7.json": _dump(corpus_f)}
    files["manifest.json"] = _dump({
        "set": SET, "status": STATUS, "spec": SPEC, "generator": GENERATOR,
        "files": [{"path": name, "sha256": hashlib.sha256(data).hexdigest(), "count": json.loads(data).get("count")}
                  for name, data in sorted(files.items())],
    })
    return files


def write(out: Path) -> None:
    out.mkdir(parents=True, exist_ok=True)
    for name, data in build().items():
        (out / name).write_bytes(data)
    files = sorted((p.relative_to(out).as_posix(), p) for p in out.rglob("*") if p.is_file())
    lines = [f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {rel}" for rel, p in files if rel != "SHA256SUMS"]
    (out / "SHA256SUMS").write_text("\n".join(lines) + "\n", encoding="utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("--out", type=Path, default=DEFAULT_OUT)
    args = parser.parse_args()
    write(args.out)


if __name__ == "__main__":
    main()
