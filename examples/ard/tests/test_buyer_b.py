# SPDX-License-Identifier: Apache-2.0
"""Scenario B's buyer against a real seller (evidencebook#1818; design note §3.2 step 5a): Becket asks, counters and
agrees first over the wire while :mod:`seller_b` answers; then the payment on the agreed offer."""
from __future__ import annotations

import json
import re
import os
import threading
from pathlib import Path

import pytest

import adjudicator as adj
import authorize as az
import buyer_b as bb
import cast
import flow
import limits
import offer_terms as ot
import party as pt
import pay as rails
import seller_b as sb
import wire
import wording

pytestmark = [pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal"), pytest.mark.usefixtures("schedule_due")]


@pytest.fixture
def world(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    mk = lambda n: pt.Party(tmp_path, n).create("node", neutral=True, witness=False)
    becket, tallbrook, sparrow, judge = mk("becket"), mk("tallbrook"), mk("sparrow"), mk("adjudicator")
    ref = {"key_id": judge.key_id, "rules_digest": adj.rules_digest(), "rules_url": adj.rules_url()}
    pack = flow.SELLERS["alder"]["terms_pack"]
    sellers = {p.name: sb.SellerB(tmp_path, p, ot.load(sb.TERMS_DIR / f"{p.name}.md"), ref, pack) for p in (tallbrook, sparrow)}
    az.seal_terms(tallbrook, sellers["tallbrook"].t)
    stop = threading.Event()

    def loop():
        while not stop.is_set():
            for s in sellers.values():
                s.step()
            stop.wait(0.2)

    t = threading.Thread(target=loop, daemon=True)
    t.start()
    yield tmp_path, becket, sellers
    stop.set()
    t.join(5)


def _opening(price: int, who: str = "Marlowick Refurb") -> bb.Opening:
    # one name per seller, at the order, the payment and the return (#2789)
    return bb.Opening(flow.sample_buyer_decision(price), "a USB4 dock by Friday", who, rails.FakeRail.SEALED, {})


def _without_digests(value) -> str:
    """``value`` as JSON with its digests and ids cut out: a random one can spell any amount (#2907)."""
    # only runs with a letter in them: an all-digit string may be the amount, padded
    return re.sub(r"(?<![0-9a-f])(?=[0-9]*[a-f])[0-9a-f]{16,}", "", json.dumps(value))


def test_a_digest_is_cut_and_a_padded_amount_is_not():
    assert "10000" not in _without_digests({"d": "be4d100009e3" + "a" * 52})
    assert "10000" in _without_digests({"limit_msat": "0000000000010000"})
    assert "10000" in _without_digests({"limit_msat": 10000})


def _limit(p: pt.Party, msat: int) -> None:
    limits.seal(p, msat, "Set your spending limit?\nAnswer: Set limit", "per_order")


def test_becket_asks_counters_and_hears_the_decline_with_the_offer_that_stands(world):
    home, becket, sellers = world
    _limit(becket, 10_000)
    tallbrook = sellers["tallbrook"].p
    thread, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.key_id, "dock-usb4", 1500, seconds=30)
    assert opening.kind == "offer" and opening.why["cites"] == sellers["tallbrook"].t.digest
    _, a = bb.counter(home, becket, "tallbrook", tallbrook.key_id, thread, opening, {"delivery_days": 2}, "c" * 64, seconds=30)
    assert a.kind == "decline" and a.stands["deal_id"] == opening.deal_id
    # only the terms asked for went to the seller: no limit, no words of the person's
    sent = json.loads(wire.path(home, "tallbrook", opening.deal_id, sb.COUNTER).read_text())
    assert set(sent) == {"file", "mandate"} and "10000" not in _without_digests(sent["file"]["agent_input"]["body"])


def test_no_limit_set_sends_no_yes_and_the_seller_offers_its_listing(world):
    home, becket, sellers = world
    tallbrook = sellers["tallbrook"].p
    thread, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.key_id, "dock-usb4", 1500, seconds=30)
    assert "cites" not in opening.why and becket.notes(az.MANDATE_YES) == []
    with pytest.raises(bb.NotCovered):
        bb.counter(home, becket, "tallbrook", tallbrook.key_id, thread, opening, {"delivery_days": 2}, "c" * 64, seconds=1)


def test_a_counter_over_the_limit_sends_nothing(world):
    home, becket, sellers = world
    _limit(becket, 1500)
    tallbrook = sellers["tallbrook"].p
    thread, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.key_id, "dock-usb4", 1500, seconds=30)
    with pytest.raises(bb.NotCovered):
        bb.counter(home, becket, "tallbrook", tallbrook.key_id, thread, opening, {"price_msat": 1600}, "c" * 64, seconds=1)
    assert not wire.path(home, "tallbrook", opening.deal_id, sb.COUNTER).exists()


def test_becket_agrees_first_then_pays_the_agreed_offer_on_the_persons_yes(world):
    home, becket, sellers = world
    _limit(becket, 10_000)
    sparrow = sellers["sparrow"].p
    thread, opening = bb.ask_offer(home, becket, "sparrow", sparrow.key_id, "laptop-x1-used", 8490, seconds=30)
    counter_id, held = bb.counter(home, becket, "sparrow", sparrow.key_id, thread, opening, {"warranty_days": 60},
                                  "c" * 64, seconds=30)
    assert held.kind == "held"
    sellers["sparrow"].owner_answer(counter_id, True)
    agreed = bb.answer_to(home, becket, "sparrow", counter_id, held.mine, seconds=30)
    assert agreed.kind == "agree" and agreed.terms["warranty_days"] == 60
    bb.confirm(home, becket, "sparrow", agreed, _opening(8490))
    for _ in range(50):  # the seller keeps the buyer's agreement: both hold it
        if any("agreed too" in line for line in sellers["sparrow"].lines):
            break
        threading.Event().wait(0.2)
    assert any("agreed too" in line for line in sellers["sparrow"].lines)
    # the shop's own check at delivery reads the agreed terms as its owner's, not as picks it would pause on (the
    # end-to-end run of #1818 found every scenario B delivery held)
    check = sparrow.check(agreed.deal_id, "commit", "Used business laptop", 8490, "the buyer", refundable=True)  # 30-day returns: agreed as refundable
    assert check["proceed"], check.get("card")
    deal = bb.agreed_deal("sparrow", sparrow.key_id, agreed, rails.FakeRail.SEALED, becket.name)
    asked = []
    payment = bb.pay_agreed(home, becket, deal, "Used business laptop", "Marlowick Refurb", rails.FakeRail(),
                            "Pay 8,490 msat?", lambda q: asked.append(q) or "yes", simulated=True, payee={})
    assert payment is not None and asked
    assert json.loads(wire.path(home, "sparrow", deal.deal_id, "ref").read_text())["amount_msat"] == 8490
    assert wire.path(home, "sparrow", deal.deal_id, "paid").is_file()


def test_no_yes_to_the_payment_pays_nothing(world):
    home, becket, sellers = world
    _limit(becket, 10_000)
    tallbrook = sellers["tallbrook"].p
    thread, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.key_id, "dock-usb4", 1500, seconds=30)
    agreed = bb.accept(home, becket, "tallbrook", tallbrook.key_id, thread, opening, _opening(1500, "Brackwillow Desk Supply"), seconds=30)
    assert agreed.kind == "agree"
    deal = bb.agreed_deal("tallbrook", tallbrook.key_id, agreed, rails.FakeRail.SEALED, becket.name)
    rail = rails.FakeRail()
    assert bb.pay_agreed(home, becket, deal, "USB4 laptop dock", "Brackwillow Desk Supply", rail, "Pay?", lambda q: "no",
                         simulated=True, payee={}) is None
    assert rail.paid == [] and not wire.path(home, "tallbrook", deal.deal_id, "paid").exists()


def _paid_laptop(home, becket, sellers):
    sparrow = sellers["sparrow"].p
    thread, opening = bb.ask_offer(home, becket, "sparrow", sparrow.key_id, "laptop-x1-used", 8490, seconds=30)
    counter_id, held = bb.counter(home, becket, "sparrow", sparrow.key_id, thread, opening, {"warranty_days": 90},
                                  "c" * 64, seconds=30)
    sellers["sparrow"].owner_answer(counter_id, True)
    agreed = bb.answer_to(home, becket, "sparrow", counter_id, held.mine, seconds=30)
    bb.confirm(home, becket, "sparrow", agreed, _opening(8490))
    deal = bb.agreed_deal("sparrow", sparrow.key_id, agreed, rails.FakeRail.SEALED, becket.name)
    assert bb.pay_agreed(home, becket, deal, "Used business laptop", "Marlowick Refurb", rails.FakeRail(),
                         "Pay?", lambda q: "yes", simulated=True, payee={}) is not None
    return deal, agreed


def _claim_seen(seller):
    for _ in range(50):
        if seller.claims():
            return seller.claims()
        threading.Event().wait(0.2)
    assert seller.claims(), seller.lines  # what the seller said instead
    return seller.claims()


@pytest.mark.parametrize("yes", [True, False])
def test_a_warranty_claim_waits_for_the_owner_who_signs_only_on_yes(world, yes):
    # Sherlock2 on #1818 Act 2 (Buzz 7830dfab): the owner accepts the claim; a yes signs the shop's statement that the
    # warranty was not met; a no signs nothing and the case needs a person
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, agreed = _paid_laptop(home, becket, sellers)
    said = []
    bb.claim_warranty(home, becket, deal, 70, said.append)
    assert said == ["warranty claim sent to the seller and to the adjudicator"]
    [c] = _claim_seen(sellers["sparrow"])
    assert c == {"deal_id": deal.deal_id, "buyer": "becket", "reads_pct": 70, "floor_pct": agreed.terms["battery_min_pct"],
                 "days": 90, "shipped_pct": None}  # no delivery record, so no shipped figure (#3078)
    assert sellers["sparrow"].claim_answer(deal.deal_id, yes) == ("accepted" if yes else "not accepted")
    assert wire.path(home, "becket", deal.deal_id, "statement").is_file() == yes
    assert sellers["sparrow"].claims() == []
    with pytest.raises(pt.Refused):  # one claim per deal
        bb.claim_warranty(home, becket, deal, 70, said.append)


@pytest.mark.parametrize("yes", [True, False])
def test_the_adjudicator_decides_the_claim_only_on_sparrows_own_signed_statement(world, yes):
    # Sherlock2's three conditions (Buzz 7830dfab): the owner's yes signs "warranty not met" and the check decides
    # against Marlowick on that record; on a no nothing decides the case automatically
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    bb.claim_warranty(home, becket, deal, 70, lambda line: None)
    _claim_seen(sellers["sparrow"])
    sellers["sparrow"].claim_answer(deal.deal_id, yes)
    judge = pt.Party(home, "adjudicator")
    wire.write_atomic(adj._named_file(home), json.dumps({"key_id": judge.key_id}).encode())
    a = adj.Adjudicator(home)
    assert a.ask() == [deal.deal_id]
    for q in (sellers["sparrow"].p, becket):  # a copy rests on a checkpoint (no witness here)
        q.stamp()
    adj.answer_requests(home, sellers["sparrow"].p, "sparrow", "seller", lambda line: None)
    adj.answer_requests(home, becket, "becket", "buyer", lambda line: None)
    [case] = a.cases()
    assert case["answers"]["seller"]["offer"] and case["answers"]["buyer"]["offer"]  # each side's own copy carried it
    d = a.check(case, {side: str(x["file"]) for side, x in case["answers"].items()})
    if yes:
        assert d["decisive"]["against"] == "seller" and d["decisive"]["value"] == "not_met", d
    else:
        assert "decisive" not in d and d.get("needs_person"), d


def test_both_sides_copies_export_after_the_wire_carries_the_signed_files(world):
    # evidencebook#1818: a pair written back with Python's spacing was kept by deal receive, but its payload no longer
    # hashed to its commitment, and every report of the deal failed
    home, becket, sellers = world
    _limit(becket, 10_000)
    tallbrook = sellers["tallbrook"].p
    thread, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.key_id, "dock-usb4", 1500, seconds=30)
    agreed = bb.accept(home, becket, "tallbrook", tallbrook.key_id, thread, opening, _opening(1500, "Brackwillow Desk Supply"), seconds=30)
    for q in (becket, tallbrook):
        q.stamp()
        assert q.bundle(agreed.deal_id).is_file()


def test_a_signed_pair_is_written_back_byte_for_byte():
    # as Go's encoding/json writes it: compact, <, > and & and U+2028 escaped, other non-ASCII as itself
    go = r'{"record":{"payload":{"said":"a \u0026 b \u003cc\u003e \u2028 café"},"n":[1,2]}}'
    assert wire.signed_bytes(json.loads(go)) == go.encode()


def test_with_narration_each_seller_event_is_one_first_person_line(world, monkeypatch):
    # ARD_NARRATE=1, in Sherlock2's words (#1920, Buzz 45cda9fa); unset, the plain lines (the tests above)
    monkeypatch.setattr(sb, "NARRATE", True)
    home, becket, sellers = world
    _limit(becket, 10_000)
    tallbrook = sellers["tallbrook"].p
    thread, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.key_id, "dock-usb4", 1500, seconds=30)
    bb.counter(home, becket, "tallbrook", tallbrook.key_id, thread, opening, {"delivery_days": 1}, "c" * 64, seconds=30)
    lines = sellers["tallbrook"].lines
    assert lines[:2] == ["becket found my listing and asked for my offer.",
                         "I read becket's History card: deals 0, as buyer 0, disputes lost 0, used returns 0. " + wording.DISPUTES_TAKEN_IN_ONLY]
    assert lines[2].startswith("I offered becket price 1,500 msat;")
    assert lines[3] == ("becket asked for delivery (days) 1. I declined because delivery (days) is beyond what the terms "
                        "file allows; my offer stands.")
    sparrow = sellers["sparrow"]
    thread, opening = bb.ask_offer(home, becket, "sparrow", sparrow.p.key_id, "laptop-x1-used", 8490, seconds=30)
    counter_id, _ = bb.counter(home, becket, "sparrow", sparrow.p.key_id, thread, opening, {"warranty_days": 60},
                               "c" * 64, seconds=30)
    sparrow.owner_answer(counter_id, False)
    assert sparrow.lines[-2:] == ["becket asked for warranty (days) 60. I asked my owner.",
                                  "My owner didn't say yes, so I signed a decline; my offer stands."]


def test_the_ruling_is_narrated_only_when_it_rests_on_the_sellers_own_statement(tmp_path, monkeypatch):
    monkeypatch.setattr(flow, "SCENARIO", "b")
    monkeypatch.setenv("ARD_NARRATE", "1")
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.home, agent.name = tmp_path, "sparrow"
    rec = {"row": "warranty_battery", "value": "not_met", "against": "seller", "decided_by": "r" * 64}
    wire.send_json(tmp_path, "sparrow", "deal-0123456789abcdef", "basis", rec)
    assert agent._ruling_narrated("01234567") == ("The adjudicator ruled against me on my own signed statement that the "
                                                  "warranty was not met.")
    wire.send_json(tmp_path, "sparrow", "deal-0123456789abcdef", "basis", {**rec, "decided_by": ""})
    assert agent._ruling_narrated("01234567") == ""  # a person's ruling: the plain line
    monkeypatch.setenv("ARD_NARRATE", "0")
    wire.send_json(tmp_path, "sparrow", "deal-0123456789abcdef", "basis", rec)
    assert agent._ruling_narrated("01234567") == ""


def test_a_second_counter_to_the_offer_that_still_stands_is_answered(world):
    # the seller marked a counter handled by the offer's deal id alone, so a second counter to the same standing offer
    # (Wednesday declined, then Thursday) was never taken (the end-to-end run of #1818)
    home, becket, sellers = world
    _limit(becket, 10_000)
    tallbrook = sellers["tallbrook"].p
    thread, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.key_id, "dock-usb4", 1500, seconds=30)
    _, first = bb.counter(home, becket, "tallbrook", tallbrook.key_id, thread, opening, {"delivery_days": 1}, "c" * 64, seconds=30)
    assert first.kind == "decline"
    _, second = bb.counter(home, becket, "tallbrook", tallbrook.key_id, thread, opening, {"delivery_days": 2}, "c" * 64,
                           seconds=30)
    assert second.kind in ("agree", "decline") and second.deal_id != first.deal_id
    assert sum("declined" in line or "agreed" in line for line in sellers["tallbrook"].lines) == 2


def test_a_yes_refused_over_the_7_day_limit_says_that_limit(monkeypatch):
    # Sherlock2 on #1920 (Buzz 211bead5): a refusal names the limit that refused it
    import buyer_b
    import limits

    monkeypatch.setattr(buyer_b.az, "mandate_yes", lambda *a, **k: None)
    monkeypatch.setattr(limits, "sealed", lambda p: limits.Limits(per_order=10_000, weekly=10_000))
    monkeypatch.setattr(buyer_b.az, "committed", lambda p: 2_000)  # paid in the last 7 days: 8,000 left
    with pytest.raises(buyer_b.NotCovered, match=r"^8,490 msat is more than is left of your 7-day limit: nothing was sent"):
        buyer_b._yes(type("P", (), {"tmp": lambda self, n: n})(), "t", "k", 8490)
    with pytest.raises(buyer_b.NotCovered, match=r"^12 sat is outside the limit you set"):
        buyer_b._yes(type("P", (), {"tmp": lambda self, n: n})(), "t", "k", 12_000)


def test_a_seller_agreement_to_a_counter_is_confirmed_only_within_what_is_left(monkeypatch):
    # Codex on #1920: Becket's counter went with a yes, then a payment used the 7-day limit while the owner answered
    import buyer_b
    import limits

    monkeypatch.setattr(limits, "sealed", lambda p: limits.Limits(per_order=10_000, weekly=10_000))
    monkeypatch.setattr(buyer_b.az, "committed", lambda p: 5_000)
    agreed = buyer_b.Answer("agree", "deal-x", {"price_msat": 8490}, {}, mine="d" * 64)
    monkeypatch.setattr(buyer_b, "_agree", lambda *a, **k: pytest.fail("agreed past the limit"))
    monkeypatch.setattr(buyer_b.cast, "label", {"sparrow": "Marlowick Refurb"}.get)  # this process's cast is scenario A's
    with pytest.raises(buyer_b.NotCovered, match=r"^Marlowick Refurb agreed to your counter, but 8,490 msat is more than "
                                                  r"is left of your 7-day limit\. You have not agreed, and nothing was paid\.$"):
        buyer_b.confirm(None, None, "sparrow", agreed, None)


def test_a_return_is_an_event_on_the_deal_that_the_shop_answers_with_its_own_paired_record(world):
    # #1818 Act 3: Becket returns the item; the shop records it received; the two pair by `answers`
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    said = []
    record_id = bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", said.append, seconds=30, said="I used it, return it")
    assert said == ["return sent to the seller, as used", "the seller recorded it received"]
    assert wire.path(home, "becket", deal.deal_id, "return-received").is_file()
    becket.stamp()  # a card rests on a checkpoint (no witness here)
    card, _, _ = flow.read_card(becket.card_bundle(shared=True))
    assert card["derivation"] == "standard_history/6"
    assert sb.window_months(card) == 3, card.get("window")  # the rule reads "in the last 3 months"
    assert card["returns"]["used_both"] == 1 and card["returns"]["both"] == 1, card["returns"]
    assert card["returns"]["buyer_only"] == 0 and card["returns"]["seller_only"] == 0


def test_a_return_is_used_or_unused_only(world):
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    with pytest.raises(pt.Refused, match="used or unused"):
        bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "broken", lambda line: None, said="I used it, return it")


@pytest.mark.parametrize("used,offered", [(1, 30), (2, 14)])
def test_the_opening_offer_states_the_used_returns_rule_only_when_the_card_meets_it(world, monkeypatch, used, offered):
    # Sherlock's approved line (Buzz 19cc8def); the rule sets the new order's terms, citing the file's digest
    home, becket, sellers = world
    _limit(becket, 10_000)
    tallbrook = sellers["tallbrook"]
    monkeypatch.setattr(tallbrook, "read_buyer", lambda card, key_id: (ot.BuyerRecord("verified", 8, 8, 0, used), 3))
    monkeypatch.setattr(cast, "BACKFILL", {"becket": 7})
    monkeypatch.setattr(cast, "BACKFILL_RETURNS", 1)
    _, opening = bb.ask_offer(home, becket, "tallbrook", tallbrook.p.key_id, "dock-usb4", 1500, seconds=30)
    assert opening.terms["return_days"] == offered
    if used < 2:
        assert "rule" not in opening.why
        return
    digest = tallbrook.t.digest[:12]
    assert opening.why["rule"] == (
        "Returns are free. Our terms: with 2 or more used returns in the last 3 months, we refund after inspecting the "
        "item, not at drop-off. Your History card shows 2, both recorded by you and the seller. One of the 2 returns is "
        f"sample history, backfilled by the demo operator. Terms file: {digest}.")
    assert not any(w in opening.why["rule"].lower() for w in ("score", "rating", "trusted"))


def test_a_return_travels_over_the_default_mcp_transport_lists():
    assert "return" in wire.TO_SELLER and "return-received" in wire.TO_BUYER


def test_the_shop_answers_the_signed_record_not_the_wrapper_around_it(world):
    # Codex on PR 1: the shop signs what the signed record says (its act, its id), whatever the wrapper around it says
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    f, record_id = becket.perform_return(deal.deal_id, "return_used", "Used business laptop", "Marlowick Refurb", "I used it, I return it.")
    doc = json.loads(Path(f).read_text())
    sparrow = sellers["sparrow"]
    sparrow.step()
    lying = {"file": doc, "record_id": "0" * 64, "condition": "unused"}  # the wrapper says unused; the record says used
    sparrow._return(deal.deal_id, lying)  # the signed act is what counts: it answers THIS record, as used
    got = pt.return_record(json.loads(wire.path(home, "becket", deal.deal_id, "return-received").read_text()))
    assert got["act"] == "return_received_used" and got["answers"] == record_id


def test_a_second_return_of_the_same_deal_is_refused_and_seals_and_sends_nothing(world, monkeypatch):
    # Sherlock/Steven on PR 1: the return count drives the used-returns terms, so a repeated call must not add a return
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    first = bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", lambda line: None, seconds=30, said="I used it, return it")
    sealed, sent = [], []
    real_perform, real_send = becket.perform_return, bb.link.send_json
    monkeypatch.setattr(becket, "perform_return", lambda *a, **k: sealed.append(a) or real_perform(*a, **k))
    monkeypatch.setattr(bb.link, "send_json", lambda *a, **k: sent.append(a) or real_send(*a, **k))
    said = []
    with pytest.raises(pt.Refused, match="already returned.*nothing was sent"):
        bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", said.append, seconds=30, said="I used it, return it")
    assert sealed == [] and sent == [] and said == []  # nothing sealed, nothing sent, nothing said as sent
    got = pt.return_record(json.loads(wire.path(home, "becket", deal.deal_id, "return-received").read_text()))
    assert got["answers"] == first  # the one receipt answers the one return
    assert len([n for n in becket.notes(bb.RETURNED) if n["statement"]["deal_id"] == deal.deal_id]) == 1


def test_two_calls_at_once_seal_and_send_one_return(world, monkeypatch):
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    sealed = []
    real_perform = becket.perform_return
    monkeypatch.setattr(becket, "perform_return", lambda *a, **k: sealed.append(a) or real_perform(*a, **k))
    results = []

    def call():
        try:
            results.append(bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", lambda line: None, seconds=30, said="I used it, return it"))
        except pt.Refused as exc:
            results.append(exc)

    threads = [threading.Thread(target=call) for _ in range(2)]
    for th in threads:
        th.start()
    for th in threads:
        th.join(60)
    assert len(sealed) == 1  # one return sealed
    assert sum(isinstance(r, str) for r in results) == 1 and sum(isinstance(r, pt.Refused) for r in results) == 1


def test_a_return_sealed_but_not_sent_is_sent_once_by_the_next_call(world, monkeypatch):
    # a failure after the sealing and before the send: the retry sends the same record, never a second one
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    real_send = bb.link.send_json
    monkeypatch.setattr(bb.link, "send_json", lambda *a, **k: (_ for _ in ()).throw(pt.Refused("the line dropped")))
    with pytest.raises(pt.Refused, match="line dropped"):
        bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", lambda line: None, seconds=1, said="I used it, return it")
    monkeypatch.setattr(bb.link, "send_json", real_send)
    first = bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", lambda line: None, seconds=30, said="I used it, return it")
    got = pt.return_record(json.loads(wire.path(home, "becket", deal.deal_id, "return-received").read_text()))
    assert got["answers"] == first
    assert len([n for n in becket.notes(bb.RETURNED) if n["statement"]["deal_id"] == deal.deal_id]) == 1


def test_a_receipt_that_came_late_is_taken_in_once_by_the_repeat_call(world, monkeypatch):
    # the first call times out before the seller's receipt is read; the repeat is refused, takes the receipt in once and sends nothing
    home, becket, sellers = world
    _limit(becket, 10_000)
    deal, _ = _paid_laptop(home, becket, sellers)
    real_wait = bb.link.wait
    monkeypatch.setattr(bb.link, "wait", lambda *a, **k: (_ for _ in ()).throw(pt.Refused("not there yet")))
    said = []
    first = bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", said.append, seconds=0.5, said="I used it, return it")
    assert said[-1].startswith("the seller has not recorded it yet")
    assert not [n for n in becket.notes(bb.RETURN_RECEIVED) if n["statement"]["deal_id"] == deal.deal_id]
    monkeypatch.setattr(bb.link, "wait", real_wait)
    sent = []
    real_send = bb.link.send_json
    monkeypatch.setattr(bb.link, "send_json", lambda *a, **k: sent.append(a) or real_send(*a, **k))
    for _ in range(2):  # the second repeat finds the receipt already taken in
        with pytest.raises(pt.Refused, match="already returned: that return stands, and nothing was sent"):
            bb.return_item(home, becket, deal, "Used business laptop", "Marlowick Refurb", "used", lambda line: None, seconds=30, said="I used it, return it")
    assert sent == []
    got = [n["statement"] for n in becket.notes(bb.RETURN_RECEIVED) if n["statement"]["deal_id"] == deal.deal_id]
    assert len(got) == 1 and got[0]["record_id"] == first


def test_on_the_dollar_run_the_agreeing_seller_hands_the_buyer_a_code_for_the_agreed_price(world, monkeypatch):
    """evidencebook#2030 part 2: the answer that agrees carries the single-use code the buyer orders with (bound to the buyer's key,
    the product and this deal); on the older runs it carries none."""
    from ucp import checkout as uc
    monkeypatch.setenv("ARD_RAIL", "ucp")
    home, becket, sellers = world
    _limit(becket, 10_000)
    sparrow = sellers["sparrow"].p
    thread, opening = bb.ask_offer(home, becket, "sparrow", sparrow.key_id, "laptop-x1-used", 8490, seconds=30)
    counter_id, held = bb.counter(home, becket, "sparrow", sparrow.key_id, thread, opening, {"warranty_days": 60}, "c" * 64, seconds=30)
    sellers["sparrow"].owner_answer(counter_id, True)
    agreed = bb.answer_to(home, becket, "sparrow", counter_id, held.mine, seconds=30)
    assert agreed.kind == "agree" and agreed.code.startswith("AGREED-")
    with uc.CodeBook(uc.codes_path(home, "sparrow")).edit() as grants:
        g = grants[agreed.code]
    assert g["deal_id"] == agreed.deal_id and g["agreed"] == agreed.terms["price_msat"] and g["item"] == "laptop-x1-used"
    assert g["quantity"] == 1 and g["checkout"] is None and g["caller"] == becket.key_id


def test_on_the_older_runs_the_agreement_carries_no_code(world, monkeypatch):
    monkeypatch.delenv("ARD_RAIL", raising=False)
    home, becket, sellers = world
    _limit(becket, 10_000)
    sparrow = sellers["sparrow"].p
    thread, opening = bb.ask_offer(home, becket, "sparrow", sparrow.key_id, "laptop-x1-used", 8490, seconds=30)
    counter_id, held = bb.counter(home, becket, "sparrow", sparrow.key_id, thread, opening, {"warranty_days": 60}, "c" * 64, seconds=30)
    sellers["sparrow"].owner_answer(counter_id, True)
    agreed = bb.answer_to(home, becket, "sparrow", counter_id, held.mine, seconds=30)
    assert agreed.kind == "agree" and agreed.code == ""


def test_on_the_dollar_run_a_counter_above_the_listing_is_declined_before_the_owner_is_asked(world, monkeypatch):
    monkeypatch.setenv("ARD_RAIL", "ucp")
    home, becket, sellers = world
    _limit(becket, 20_000)
    sparrow = sellers["sparrow"].p
    thread, opening = bb.ask_offer(home, becket, "sparrow", sparrow.key_id, "laptop-x1-used", 8490, seconds=30)
    _, a = bb.counter(home, becket, "sparrow", sparrow.key_id, thread, opening, {"price_msat": 8500}, "c" * 64, seconds=30)
    assert a.kind == "decline"


@pytest.mark.parametrize("observed,figure", [(None, None), ("delivered:laptop_1_of_1_battery_91", 91),
                                             ("delivered:dock_1_of_1", None), ("listed:laptop_battery_91", None)])
def test_a_claim_names_a_shipped_figure_only_from_this_deals_delivery_record(world, observed, figure):
    home, becket, sellers = world
    seller = sellers["sparrow"]
    if observed:
        record = home / "record.json"
        record.write_text(json.dumps({"act": "delivered", "observed": observed}))
        (seller.p.dir / "handled").mkdir(parents=True, exist_ok=True)
        (seller.p.dir / "handled" / "deal-1.act").write_text(str(record))
    assert seller._shipped_battery("deal-1") == figure
    assert seller._shipped_battery("deal-2") is None  # another deal's record names nothing here
