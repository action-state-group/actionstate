# SPDX-License-Identifier: Apache-2.0
"""Scenario B's seller over a real capsulectl-deal (evidencebook#1818; design note §3.3 steps 3 and 3a): Brackwillow Desk Supply's opening
offer with per-buyer terms, a counter declined with the offer that stands, one agreed under standing approval, Marlowick's
owner asked, and the buyer agreeing first to a seller's offer."""
from __future__ import annotations

import json
import os
import re
from pathlib import Path

import pytest

import adjudicator as adj
import authorize as az
import cast
import flow
import offer_terms as ot
import party as pt
import seller_b as sb
import wire

pytestmark = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")

THREAD = "deal-" + "ab" * 8
STRANGER = {"name": "becket-2"}


@pytest.fixture
def world(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setenv(wire.TRANSPORT_ENV, "wire")
    mk = lambda n: pt.Party(tmp_path, n).create("node", neutral=True, witness=False)
    becket, tallbrook, sparrow, judge = mk("becket"), mk("tallbrook"), mk("sparrow"), mk("adjudicator")
    ref = {"key_id": judge.key_id, "rules_digest": adj.rules_digest(), "rules_url": adj.rules_url()}
    pack = flow.SELLERS["alder"]["terms_pack"]
    make = lambda p: sb.SellerB(tmp_path, p, ot.load(sb.TERMS_DIR / f"{p.name}.md"), ref, pack)
    return tmp_path, becket, make(tallbrook), make(sparrow), ref, pack


def _card(p: pt.Party) -> dict:
    p.stamp()
    return json.loads(p.card_bundle(shared=True).read_text())


def _ask(home, buyer: pt.Party, seller: sb.SellerB, product: str, card=True, limit: int | None = 10_000,
         thread: str = THREAD) -> dict:
    price = sb.listed(seller.p.name, product)["price_msat"]
    yes = az.mandate_yes(buyer, thread, seller.p.key_id, price, limit, Path(buyer.tmp("yes.json")))
    ask = {"buyer": buyer.name, "key_id": buyer.key_id, "product": product, "card": _card(buyer) if card else None,
           "mandate": json.loads(yes.read_text()) if yes else None}
    wire.send_json(home, seller.p.name, thread, sb.ASK, ask)
    seller.step()
    return _answer(home, buyer, thread)


def _noted_then_agree(buyer: pt.Party, deal_id: str, digest: str, limit: int) -> dict:
    """The buyer agrees to a seller's offer: its request is noted first, or nothing is agreed."""
    return buyer.agree(digest, buyer.intent(deal_id, "buy it on the offered terms", "purchase", ["pay"], limit, "the seller"))


def _answer(home, buyer: pt.Party, under: str) -> dict:
    return json.loads(wire.path(home, buyer.name, under, sb.ANSWER).read_text())


def _counter(home, buyer: pt.Party, seller: sb.SellerB, answer: dict, change: dict, limit: int | None = 10_000,
             thread: str = THREAD) -> dict:
    """The buyer keeps the seller's offer and counters it with ``change``; returns the seller's answer to the counter."""
    f = Path(buyer.tmp("seller-offer.json"))
    f.write_text(json.dumps(answer["file"]))
    buyer.receive(f)
    terms = {**answer["terms"], **change}
    item = answer["file"]["agent_input"]["body"]["terms"]["item"]
    members = sb.offer_members(seller.p.key_id, item, terms, "c" * 64, answer["file"]["agent_input"]["body"]["adjudicator"],
                               seller.terms_pack)
    members["role"] = "buyer"
    out = buyer.tmp("counter.json")
    done = buyer.run("offer", "--input", buyer.write("counter-in.json", members), "--out", out,
                     "--counter-to", flow.digest_of(answer["file"]))
    yes = az.mandate_yes(buyer, thread, seller.p.key_id, terms["price_msat"], limit, Path(buyer.tmp("yes2.json")))
    wire.send_json(home, seller.p.name, answer["deal_id"], sb.COUNTER,
                   {"file": json.loads(Path(out).read_text()), "mandate": json.loads(yes.read_text()) if yes else None})
    seller.step()
    return {"deal_id": done["deal_id"], "digest": done["offer"], "answer": _answer(home, buyer, done["deal_id"])}


def test_tallbrook_opens_with_the_no_record_terms_citing_its_sealed_digest(world):
    home, becket, tallbrook, *_ = world
    az.seal_terms(tallbrook.p, tallbrook.t)
    a = _ask(home, becket, tallbrook, "dock-usb4")
    assert a["kind"] == "offer" and a["terms"]["return_days"] == 14
    assert a["why"]["cites"] == tallbrook.t.digest and a["why"]["per_buyer"] == "no_record"
    body = a["file"]["agent_input"]["body"]
    assert body["role"] == "seller" and body["to"] == becket.key_id and body["terms"]["price_minor"] == 1500


def test_without_a_sealed_file_or_a_yes_tallbrook_offers_its_listing_only(world):
    home, becket, tallbrook, *_ = world
    a = _ask(home, becket, tallbrook, "dock-usb4")  # nothing sealed
    assert "cites" not in a["why"] and a["terms"] == sb.listed("tallbrook", "dock-usb4")
    az.seal_terms(tallbrook.p, tallbrook.t)
    b = _ask(home, becket, tallbrook, "dock-usb4", limit=None, thread="deal-" + "cd" * 8)  # no limit set: no yes
    assert "cites" not in b["why"]


def test_a_buyer_whose_card_does_not_check_is_read_as_no_record(world):
    home, becket, tallbrook, *_ = world
    card = _card(becket)
    card["records"][0]["key_id"] = tallbrook.p.key_id
    record, _ = tallbrook.read_buyer(card, becket.key_id)
    assert record.state == "invalid" and record.kind == "no_record"
    assert tallbrook.read_buyer(None, becket.key_id)[0].state == "unavailable"
    assert tallbrook.read_buyer(_card(becket), becket.key_id)[0].state == "verified"


def test_tallbrook_declines_a_counter_its_standing_approval_does_not_cover_and_its_offer_stands(world):
    home, becket, tallbrook, *_ = world
    az.seal_terms(tallbrook.p, tallbrook.t)
    opening = _ask(home, becket, tallbrook, "dock-usb4")
    c = _counter(home, becket, tallbrook, opening, {"delivery_days": 2})
    a = c["answer"]
    assert a["kind"] == "decline" and a["why"]["reason"] == sb.DECLINED
    assert a["stands"]["deal_id"] == opening["deal_id"] and a["stands"]["terms"] == opening["terms"]
    declined = a["file"]["agent_input"]["body"]
    assert declined["kind"] == "decline" and declined["offer"]["digest"] != a["stands"]["digest"]
    becket.receive(Path(becket.write("decline.json", a["file"])))  # the buyer keeps the signed decline


def test_tallbrook_agrees_to_thursday_for_a_buyer_its_standing_approval_covers(world, monkeypatch):
    home, becket, tallbrook, *_ = world
    az.seal_terms(tallbrook.p, tallbrook.t)
    seven = ot.BuyerRecord("verified", 7, 5, 0)
    monkeypatch.setattr(tallbrook, "read_buyer", lambda card, key: (seven, 3))
    opening = _ask(home, becket, tallbrook, "dock-usb4")
    assert opening["terms"]["return_days"] == 30  # clean record
    a = _counter(home, becket, tallbrook, opening, {"delivery_days": 2})["answer"]
    assert a["kind"] == "agree" and a["terms"]["delivery_days"] == 2 and a["why"]["cites"] == tallbrook.t.digest
    assert "deals 7, as buyer 5, disputes lost 0" in a["why"]["rows"]
    becket.receive(Path(becket.write("agree.json", a["file"])))


def test_a_counter_without_a_yes_for_its_amount_is_declined(world, monkeypatch):
    home, becket, tallbrook, *_ = world
    az.seal_terms(tallbrook.p, tallbrook.t)
    monkeypatch.setattr(tallbrook, "read_buyer", lambda card, key: (ot.BuyerRecord("verified", 7, 5, 0), 3))
    opening = _ask(home, becket, tallbrook, "dock-usb4", limit=None)
    a = _counter(home, becket, tallbrook, opening, {"delivery_days": 2}, limit=None)["answer"]
    assert a["kind"] == "decline" and a["why"]["reason"] == sb.DECLINED


def test_sparrow_asks_its_owner_and_a_yes_agrees(world):
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    assert opening["terms"] == sb.listed("sparrow", "laptop-x1-used")  # no standing approval: the listing
    c = _counter(home, becket, sparrow, opening, {"warranty_days": 60})
    assert c["answer"]["kind"] == "held"
    [q] = sparrow.owner_questions()
    assert q["terms"]["warranty_days"] == 60 and "the buyer's History card" in q["rows"]
    assert sparrow.owner_answer(c["deal_id"], True) == "agreed"
    a = _answer(home, becket, c["deal_id"])
    assert a["kind"] == "agree" and a["why"]["owner"] == "yes" and sparrow.owner_questions() == []


def test_sparrow_counters_at_its_counter_at_with_the_owners_yes(world):
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    c = _counter(home, becket, sparrow, opening, {"warranty_days": 90, "battery_min_pct": 90})
    assert sparrow.owner_answer(c["deal_id"], True) == "countered"
    a = _answer(home, becket, c["deal_id"])
    assert a["kind"] == "offer" and a["terms"]["battery_min_pct"] == 88 and a["terms"]["warranty_days"] == 90
    body = a["file"]["agent_input"]["body"]
    assert body["counter_to"]["digest"] == c["digest"]
    row = next(r for r in body["terms_rows"]["rows"] if r["id"] == sb.WARRANTY)
    assert row["owed"] == {"battery_min_pct": 88, "days": 90}


def _limits_in(doc) -> list:
    """Every value in ``doc``, under any key, that is one of Marlowick's bounds, and every sentence that states one."""
    bounds = set(ot.load(sb.TERMS_DIR / "sparrow.md").bounds["laptop-x1-used"].limits.values())
    if isinstance(doc, dict):
        return [x for v in doc.values() for x in _limits_in(v)]
    if isinstance(doc, list):
        return [x for v in doc for x in _limits_in(v)]
    if isinstance(doc, str):
        # a whole number inside a sentence ("8,000 msat", "90-day", "89%"); a digest or a key is one unspaced word
        words = {w.replace(",", "") for w in re.findall(r"\d[\d,]*", doc)} if " " in doc else {doc.rstrip("%")}
        said = {str(b) for b in bounds} | {f"{b / 100:,.2f}".replace(",", "") for b in bounds if b > 100}  # or in dollars
        return [doc] if (words | set(re.findall(r"\d+\.\d\d", doc.replace(",", "")))) & said else []
    return [doc] if type(doc) is int and doc in bounds else []


@pytest.mark.parametrize("asked", [{"price_msat": 1}, {"warranty_days": 3650}, {"battery_min_pct": 100}])
@pytest.mark.parametrize("yes", [True, False])
def test_no_bound_reaches_the_buyer_who_asks_past_it(world, asked, yes):
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    c = _counter(home, becket, sparrow, opening, asked)
    assert _limits_in(c["answer"]) == []
    # only the term with a counter_at is put to the owner; the others are declined with no person asked
    assert c["answer"]["kind"] == ("held" if list(asked) == ["battery_min_pct"] else "decline")
    if c["answer"]["kind"] == "held":
        assert "terms" not in c["answer"]
        sparrow.owner_answer(c["deal_id"], yes)
        assert _limits_in(_answer(home, becket, c["deal_id"])) == []


def _terms_in(doc) -> list:
    """Every (term, value) ``doc`` states anywhere."""
    if isinstance(doc, dict):
        return [(k, v) for k, v in doc.items() if k in ot.TERMS] + [x for v in doc.values() for x in _terms_in(v)]
    return [x for v in doc for x in _terms_in(v)] if isinstance(doc, list) else []


@pytest.mark.parametrize("asked", [{"delivery_days": 1}, {"price_msat": 1}])
def test_tallbrooks_decline_past_a_bound_states_only_its_listing(world, asked):
    home, becket, tallbrook, *_ = world
    opening = _ask(home, becket, tallbrook, "dock-usb4")
    answer = _counter(home, becket, tallbrook, opening, asked)["answer"]
    [term] = asked
    # the whole of what is said: no other member, and no sentence but the reason, so no added text can state a bound
    assert answer["kind"] == "decline" and set(answer) == {"kind", "file", "deal_id", "stands", "why"}
    assert answer["why"] == {"reason": sb.DECLINED}
    assert set(answer["stands"]) == {"deal_id", "digest", "terms"} and answer["stands"]["terms"] == opening["terms"]
    said = _terms_in(answer)
    assert said and all(v == opening["terms"][k] for k, v in said)


def test_an_owner_yes_after_the_pack_changed_agrees_to_nothing(world, monkeypatch):
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    c = _counter(home, becket, sparrow, opening, {"warranty_days": 60})
    assert c["answer"]["kind"] == "held"
    monkeypatch.setattr(sparrow, "_pack_now", lambda: "0" * 64)
    sparrow.owner_answer(c["deal_id"], True)
    a = _answer(home, becket, c["deal_id"])
    assert a["kind"] == "decline" and a["why"] == {"reason": sb.DECLINED}


def test_a_decline_past_a_bound_and_one_for_the_buyers_record_read_the_same(world):
    # actionstate#2167 (Sherlock): a reason that differs would let a buyer with no record find a bound by asking
    home, becket, tallbrook, *_ = world
    az.seal_terms(tallbrook.p, tallbrook.t)
    opening = _ask(home, becket, tallbrook, "dock-usb4")
    past = _counter(home, becket, tallbrook, opening, {"delivery_days": 1})["answer"]
    record = _counter(home, becket, tallbrook, opening, {"delivery_days": 2})["answer"]
    assert past["why"] == record["why"] == {"reason": sb.DECLINED}
    said = "\n".join(tallbrook.lines)  # the seller's own window keeps the reason of each
    assert "beyond what the terms file allows" in said and "standing approval" in said


def test_an_owner_yes_to_an_older_counter_never_takes_back_what_now_stands(world):
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    first = _counter(home, becket, sparrow, opening, {"warranty_days": 60, "battery_min_pct": 100})
    second = _counter(home, becket, sparrow, opening, {"battery_min_pct": 100})
    assert sparrow.owner_answer(first["deal_id"], True) == "countered"
    assert sparrow.owner_answer(second["deal_id"], True) == "declined"
    a = _answer(home, becket, second["deal_id"])
    assert a["kind"] == "decline" and a["stands"]["terms"]["warranty_days"] == 60


def test_the_owners_no_declines_and_the_offer_stands(world):
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    c = _counter(home, becket, sparrow, opening, {"warranty_days": 60})
    assert sparrow.owner_answer(c["deal_id"], False) == "declined"
    a = _answer(home, becket, c["deal_id"])
    assert a["kind"] == "decline" and a["stands"]["deal_id"] == opening["deal_id"] and a["why"]["reason"] == "the owner didn't say yes"


def test_the_buyer_agrees_first_to_a_seller_offer_and_the_seller_then_agrees(world):
    home, becket, tallbrook, *_ = world
    opening = _ask(home, becket, tallbrook, "dock-usb4")
    f = Path(becket.tmp("seller-offer.json"))
    f.write_text(json.dumps(opening["file"]))
    becket.receive(f)
    deal_id, digest = opening["deal_id"], flow.digest_of(opening["file"])
    becket.admit(deal_id, flow.sample_buyer_decision(1500))
    mine = _noted_then_agree(becket, deal_id, digest, 1500)
    yes = az.mandate_yes(becket, THREAD, tallbrook.p.key_id, 1500, 10_000, Path(becket.tmp("yes3.json")))
    wire.send_json(home, "tallbrook", deal_id, sb.ACCEPT, {"file": json.loads(Path(mine["file"]).read_text()),
                                                       "mandate": json.loads(yes.read_text())})
    tallbrook.step()
    a = _answer(home, becket, deal_id)
    assert a["kind"] == "agree"
    becket.receive(Path(becket.write("seller-agree.json", a["file"])))


def test_an_owner_yes_after_the_buyer_accepted_the_standing_offer_agrees_nothing_more(world):
    # one agreement per thread (Codex on #1920): Becket accepts Marlowick's offer while its owner is still asked
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    c = _counter(home, becket, sparrow, opening, {"warranty_days": 60})
    assert c["answer"]["kind"] == "held"
    f = Path(becket.tmp("seller-offer.json"))
    f.write_text(json.dumps(opening["file"]))
    becket.receive(f)
    deal_id = opening["deal_id"]
    becket.admit(deal_id, flow.sample_buyer_decision(opening["terms"]["price_msat"]))
    mine = _noted_then_agree(becket, deal_id, flow.digest_of(opening["file"]), opening["terms"]["price_msat"])
    yes = az.mandate_yes(becket, THREAD, sparrow.p.key_id, opening["terms"]["price_msat"], 10_000,
                         Path(becket.tmp("yes4.json")))
    wire.send_json(home, "sparrow", deal_id, sb.ACCEPT, {"file": json.loads(Path(mine["file"]).read_text()),
                                                        "mandate": json.loads(yes.read_text())})
    sparrow.step()
    assert _answer(home, becket, deal_id)["kind"] == "agree"
    assert sparrow.owner_answer(c["deal_id"], True) == "closed"
    assert sparrow.owner_questions() == [] and sparrow.thread(THREAD).agreed == deal_id
    assert not wire.path(home, becket.name, c["deal_id"], sb.ANSWER).exists() or \
        _answer(home, becket, c["deal_id"])["kind"] == "held"


def test_the_delivery_is_due_after_the_agreed_delivery_days_and_the_warranty_runs_from_then():
    from datetime import datetime, timedelta, timezone

    def at(s):
        return datetime.strptime(s, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)
    terms = {"price_msat": 8000, "delivery_days": 3, "warranty_days": 90, "battery_min_pct": 88}
    rows = {r["id"]: r for r in sb.offer_members("k", "Used business laptop", terms, "c" * 64, {}, {})["terms_rows"]["rows"]}
    now = datetime.now(timezone.utc)
    shipped = at(rows[pt.DELIVERED]["due"]["at"])
    assert timedelta(days=3) - timedelta(minutes=1) < shipped - now <= timedelta(days=3)
    assert at(rows[pt.DELIVERED]["window_end"]["at"]) >= shipped
    assert at(rows[sb.WARRANTY]["window_end"]["at"]) - shipped == timedelta(days=90)
    assert at(rows[pt.PAID]["due"]["at"]) - now <= timedelta(days=1)


def test_a_seller_ships_the_product_its_deal_sold(monkeypatch):
    # Codex on #1920: Marlowick lists the dock too, and a dock sold is a dock shipped, not its laptop
    monkeypatch.setattr(flow, "SELLERS", {"sparrow": {"observed": "delivered:laptop_1_of_1_battery_91",
                                                      "shipped": "1 used laptop, battery at 91%", "states": {}}})
    products = {"d-dock": "dock-usb4", "d-laptop": "laptop-x1-used"}
    agent = type("A", (), {"hosted": False, "name": "sparrow", "b": type("B", (), {
        "thread_of": lambda self, deal_id: type("T", (), {"product": products[deal_id]})()})()})()
    assert flow.SellerAgent.delivery(agent, "d-dock")["shipped"] == "1 of 1 dock"
    assert flow.SellerAgent.delivery(agent, "d-laptop")["shipped"] == "1 used laptop, battery at 91%"


def test_a_buyer_acceptance_after_the_owner_agreed_to_a_counter_agrees_nothing_more(world):
    # the reverse order (Codex on #1920): the owner's yes agrees first; Becket's later acceptance of the opening is refused
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    c = _counter(home, becket, sparrow, opening, {"warranty_days": 60})
    assert sparrow.owner_answer(c["deal_id"], True) == "agreed"
    f = Path(becket.tmp("seller-offer.json"))
    f.write_text(json.dumps(opening["file"]))
    becket.receive(f)
    becket.admit(opening["deal_id"], flow.sample_buyer_decision(opening["terms"]["price_msat"]))
    mine = _noted_then_agree(becket, opening["deal_id"], flow.digest_of(opening["file"]), opening["terms"]["price_msat"])
    with pytest.raises(pt.Refused, match="already agreed on other terms"):
        sparrow._accept(opening["deal_id"], {"file": json.loads(Path(mine["file"]).read_text())})
    assert sparrow.thread(THREAD).agreed == c["deal_id"]


def test_a_counter_in_an_agreed_negotiation_is_not_taken(world):
    # Codex on #1920: a second counter must not reopen or overwrite an agreement
    home, becket, _, sparrow, *_ = world
    opening = _ask(home, becket, sparrow, "laptop-x1-used")
    c = _counter(home, becket, sparrow, opening, {"warranty_days": 60})
    assert sparrow.owner_answer(c["deal_id"], True) == "agreed"
    with pytest.raises(pt.Refused, match="already agreed"):
        sparrow._counter(opening["deal_id"], {"file": opening["file"]})
    assert sparrow.thread(THREAD).agreed == c["deal_id"] and sparrow.owner_questions() == []


def test_every_negotiation_step_holds_the_lock_the_owners_answer_takes(world, monkeypatch):
    home, becket, _, sparrow, *_ = world
    held = []
    monkeypatch.setattr(sparrow, "_ask", lambda deal_id, doc: held.append(sparrow._agreeing()._is_owned()))
    wire.send_json(home, "sparrow", "deal-" + "a" * 32, sb.ASK, {})
    sparrow.step()
    assert held == [True]


def test_a_backfilled_buyers_label_says_how_many_purchases_are_sample_once_the_card_counts_live_ones(monkeypatch):
    # #1920's hand run, Run 8: Becket's card read "deals 8, as buyer 8" after Run 7's purchase, every one called sample
    import cast
    monkeypatch.setattr(cast, "BACKFILL", {"becket": 7})
    th = lambda bought, buyer="becket": sb.Thread("t", buyer, "k", "laptop", {"state": "verified", "deals": bought,
                                                                              "bought": bought})
    assert sb._sample(th(7)) == " (sample history, backfilled by the demo operator)"
    assert sb._sample(th(8)) == " (7 of those 8 deals as buyer are sample history, backfilled by the demo operator)"
    assert sb._sample(th(8, "maya")) == ""
    assert sb._sample(th(8), rows=False) == " (7 of them sample history, backfilled by the demo operator)"
    assert sb._sample(th(7), rows=False) == " (sample history, backfilled by the demo operator)"


@pytest.mark.parametrize("terms", [
    {"price_msat": 8490, "delivery_days": 3, "warranty_days": 30, "battery_min_pct": 85, "return_days": 30},  # the offer
    {"price_msat": 8490, "delivery_days": 3, "warranty_days": 90, "battery_min_pct": 88, "return_days": 30},  # the counter
    {"price_msat": 1500, "delivery_days": 2, "return_days": 30},  # the agreement
])
def test_terms_read_in_one_order_as_runbook_b_says(terms):
    # the engine answers with its terms sorted by key
    said = sb.terms_words(dict(sorted(terms.items())))
    assert said == sb.terms_words(terms) == sb.terms_words(dict(reversed(terms.items())))
    page = (Path(__file__).resolve().parents[1] / "RUNBOOK-B.md").read_text()
    assert re.search(rf'(offers|agreed): {re.escape(said)}\.', page), said


def test_a_term_the_order_does_not_name_comes_after_the_named_ones_by_name():
    got = [k for k, _ in sb.in_reading_order({"zeta": 1, "return_days": 2, "alpha": 3, "price_msat": 4})]
    assert got == ["price_msat", "return_days", "alpha", "zeta"]


def _anchored_card(first: str, anchor: str, months: int = 3) -> dict:
    card = {"window": {"months": months}, "since": first[:7]}
    return {"records": [{"capsule_id": "c"}], "disclosures": {"c": {"agent_input": card}},
            "extensions": {"x-standard-history/v0": {"as_of": {"first_checkpoint_time": first, "anchor_time": anchor}}}}


@pytest.mark.parametrize("anchor,gone", [
    ("2027-02-01T00:00:00Z", False),  # still in the window
    ("2027-04-01T12:00:00Z", False),  # the window starts within a day of the first checkpoint: the samples may remain
    ("2027-04-03T00:00:00Z", True),
])
def test_the_sample_label_goes_once_the_card_window_has_passed_the_samples(monkeypatch, anchor, gone):
    monkeypatch.setattr(cast, "BACKFILL", {"becket": 7})
    assert sb.samples_gone(_anchored_card("2027-01-01T00:00:00Z", anchor)) is gone


def test_a_month_end_keeps_the_label_while_the_samples_may_be_in_the_window():
    # three months before May 30 and before May 29 are both Feb 28: taking a day off the anchor would lose the margin
    assert not sb.samples_gone(_anchored_card("2027-02-28T00:00:00Z", "2027-05-29T12:00:00Z"))


def test_a_card_that_cannot_show_it_keeps_the_label():
    assert not sb.samples_gone(None) and not sb.samples_gone({"records": []})


def test_no_label_once_the_samples_are_gone(monkeypatch):
    monkeypatch.setattr(cast, "BACKFILL", {"becket": 7})
    record = dict.fromkeys(("bought",), 8)
    th = sb.Thread("t", "becket", "k", "p", {}, samples_gone=True)
    monkeypatch.setattr(sb.ot, "BuyerRecord", lambda **kw: type("R", (), record)())
    assert sb._sample(th) == "" and sb._sample(th, rows=False) == ""


@pytest.mark.parametrize("gone", [False, True])
def test_the_return_sentence_follows_the_sample_label(monkeypatch, gone):
    monkeypatch.setattr(cast, "BACKFILL", {"becket": 7})
    monkeypatch.setattr(cast, "BACKFILL_RETURNS", 1)
    said = sb._returns_sample(sb.Thread("t", "becket", "k", "p", {}, samples_gone=gone), 3)
    assert said == ("" if gone else f" One of the 3 returns is {cast.BACKFILL_LABEL}.")


def test_the_thread_an_ask_opens_carries_what_the_card_shows(monkeypatch):
    monkeypatch.setattr(cast, "BACKFILL", {"becket": 7})
    for anchor, gone in (("2027-02-01T00:00:00Z", False), ("2027-04-03T00:00:00Z", True)):
        ask = {"buyer": "becket", "key_id": "k", "card": _anchored_card("2027-01-01T00:00:00Z", anchor)}
        th = sb.new_thread("t", ask, "p", ot.record_of(None, "unavailable"), 3)
        assert th.samples_gone is gone and (sb._sample(th) == "") is gone


def test_a_card_stamped_at_the_end_of_the_calendar_does_not_overflow():
    assert not sb.samples_gone(_anchored_card("9999-12-31T00:00:00Z", "9999-12-31T00:00:00Z"))
