# SPDX-License-Identifier: Apache-2.0
"""Scenario B's offer-terms files and the seller's decisions from them (evidencebook#1818; design note §3.3 step 3a)."""
from __future__ import annotations

import copy
from pathlib import Path

import pytest
import yaml

import offer_terms as ot

HERE = Path(__file__).resolve().parents[1]
TERMS = HERE / "scenario_b" / "terms"


def _card(deals=0, bought=0, raised_against=0, received_against=0) -> dict:
    tally = lambda against: {"of": against, "by_outcome": {"of": against, "open": 0, "for": 0, "against": against,
                                                           "split": 0, "no_finding": 0, "withdrawn": 0}}
    return {"roles": {"of": deals, "bought": bought, "provided": deals - bought},
            "disputes": {"raised": tally(raised_against), "received": tally(received_against)}}


def _file(d: dict) -> bytes:
    return ("# terms\n\n```yaml\n" + yaml.safe_dump(d) + "```\n").encode()


@pytest.fixture
def tallbrook() -> ot.OfferTerms:
    return ot.load(TERMS / "tallbrook.md")


@pytest.fixture
def sparrow() -> ot.OfferTerms:
    return ot.load(TERMS / "sparrow.md")


def _yaml(name: str) -> dict:
    text = (TERMS / f"{name}.md").read_text()
    return yaml.safe_load(ot.YAML_BLOCK.findall(text)[0])


def test_both_sellers_files_load_and_digest_their_bytes(tallbrook, sparrow):
    import hashlib
    assert tallbrook.seller == "tallbrook" and tallbrook.auto_agree == {"bought_min": 5, "disputes_lost_max": 0}
    assert not tallbrook.confirm_with_owner and tallbrook.beyond_bounds == "decline"
    assert sparrow.seller == "sparrow" and sparrow.auto_agree is None and sparrow.confirm_with_owner
    assert tallbrook.digest == hashlib.sha256((TERMS / "tallbrook.md").read_bytes()).hexdigest()


@pytest.mark.parametrize("change, says", [
    (lambda d: d.update(surprise=1), "unknown keys"),
    (lambda d: d.pop("max_rounds"), "missing"),
    (lambda d: d.update(max_rounds=0), "max_rounds"),
    (lambda d: d.update(max_rounds="2"), "max_rounds"),
    (lambda d: d["bounds"]["dock-usb4"].update(colour=1), "unknown keys"),
    (lambda d: d["bounds"].update({"dock-usb4": {}}), "bounds no term"),
    (lambda d: d["per_buyer"].pop("no_record"), "missing: no_record"),
    (lambda d: d.update(confirm_with_owner="sometimes"), "always or never"),
    (lambda d: d.update(beyond_bounds="haggle"), "decline or counter"),
    (lambda d: d.update(never_changes=["currency"]), "never_changes"),
    (lambda d: d.update(reads_from_buyer_card=["returns"]), "reads_from_buyer_card"),
    (lambda d: d.update(reads_from_buyer_card=["deals"]), "auto_agree reads"),
])
def test_a_terms_file_that_is_not_whole_is_refused(change, says):
    d = copy.deepcopy(_yaml("tallbrook"))
    change(d)
    with pytest.raises(ot.TermsError, match=says):
        ot.parse(_file(d))


def test_a_file_needs_exactly_one_yaml_block():
    with pytest.raises(ot.TermsError, match="exactly one"):
        ot.parse(b"# no block\n")
    one = _file(_yaml("tallbrook")).decode()
    with pytest.raises(ot.TermsError, match="found 2"):
        ot.parse((one + one).encode())


def test_a_buyer_with_no_record_is_never_read_as_clean(sparrow):
    r = ot.record_of(_card(), "verified")
    assert r.kind == "no_record"
    assert ot.per_buyer_terms(sparrow, r, sparrow.digest, True) == {"return_days": 14, "restocking_fee_pct": 10}
    assert ot.per_buyer_terms(sparrow, ot.record_of(_card(4, 3), "verified"), sparrow.digest, True) == {"return_days": 30}


def test_disputes_lost_count_both_sides_of_the_card(tallbrook):
    # a dispute the buyer raised and lost counts as much as one raised against it (spec §5.4: "found for the holder")
    raised = ot.record_of(_card(6, 6, raised_against=1), "verified")
    received = ot.record_of(_card(6, 6, received_against=1), "verified")
    assert raised.disputes_lost == received.disputes_lost == 1
    assert raised.kind == received.kind == "any_dispute_lost"
    # Tallbrook's returns stay free (Steven, via Sherlock2 Buzz d567ea70): a shorter window, no restocking fee
    assert ot.per_buyer_terms(tallbrook, raised, tallbrook.digest, True) == {"return_days": 14}


@pytest.mark.parametrize("state", ["unavailable", "invalid"])
def test_a_buyer_with_no_card_or_one_that_does_not_check_gets_the_no_record_terms(tallbrook, sparrow, state):
    # Sherlock2, 2026-12-15: not refused for that alone
    r = ot.record_of(None, state)
    assert r.kind == "no_record" and ot.rows_read(tallbrook, r) == []
    assert ot.per_buyer_terms(tallbrook, r, tallbrook.digest, True) == ot.per_buyer_terms(
        tallbrook, ot.record_of(_card(), "verified"), tallbrook.digest, True)
    d = ot.decide_counter(tallbrook, r, "dock-usb4", {"delivery_days": 3}, {"delivery_days": 2}, 0, tallbrook.digest, True)
    assert d.action == "decline" and "standing approval" in d.reason  # no purchases on record
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"warranty_days": 60}, 0, None, True)
    assert d.action == "ask_owner"


def test_a_card_without_counts_is_refused():
    with pytest.raises(ot.TermsError):
        ot.record_of({"roles": {}}, "verified")


STANDING = {"price_msat": 1500, "delivery_days": 3}


def test_tallbrook_agrees_to_thursday_inside_its_standing_approval_citing_the_sealed_digest(tallbrook):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, tallbrook.digest, True)
    assert (d.action, d.terms, d.cites) == ("agree", {"price_msat": 1500, "delivery_days": 2}, tallbrook.digest)


def test_tallbrook_declines_wednesday_and_its_offer_stands(tallbrook):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 1}, 0, tallbrook.digest, True)
    assert d.action == "decline" and d.terms == STANDING and "beyond" in d.reason


def test_tallbrook_never_discounts(tallbrook):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"price_msat": 1400}, 0, tallbrook.digest, True)
    assert d.action == "decline"


@pytest.mark.parametrize("card", [_card(9, 4), _card(9, 9, received_against=1), _card(5, 0)])
def test_tallbrook_declines_a_buyer_its_standing_approval_does_not_cover(tallbrook, card):
    # five sales and no purchases is not five purchases (Codex brief review R2-03)
    d = ot.decide_counter(tallbrook, ot.record_of(card, "verified"), "dock-usb4", STANDING, {"delivery_days": 2}, 0,
                          tallbrook.digest, True)
    assert d.action == "decline" and "standing approval" in d.reason


@pytest.mark.parametrize("sealed", [None, "0" * 64])
def test_tallbrook_agrees_to_nothing_off_the_listing_without_the_file_its_owner_sealed(tallbrook, sealed):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, sealed, True)
    assert d.action == "decline" and "approved and sealed" in d.reason


def test_no_mandate_yes_means_nothing_off_the_listing(tallbrook, sparrow):
    r = ot.record_of(_card(7, 5), "verified")
    for t, product in ((tallbrook, "dock-usb4"), (sparrow, "laptop-x1-used")):
        d = ot.decide_counter(t, r, product, STANDING, {"delivery_days": 2}, 0, t.digest, False)
        assert d.action == "decline" and "mandate" in d.reason


LAPTOP = {"price_msat": 8490, "warranty_days": 30, "battery_min_pct": 85}


def test_sparrow_asks_its_owner_to_counter_at_its_counter_at(sparrow):
    r = ot.record_of(_card(12, 12), "verified")
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"warranty_days": 90, "battery_min_pct": 90}, 0, None, True)
    assert d.action == "ask_owner" and d.counter
    assert d.terms == {"price_msat": 8490, "warranty_days": 90, "battery_min_pct": 88}


def test_sparrow_asks_its_owner_to_agree_inside_its_bounds(sparrow):
    r = ot.record_of(_card(12, 12), "verified")
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"warranty_days": 60}, 0, None, True)
    assert d.action == "ask_owner" and not d.counter and d.terms["warranty_days"] == 60


@pytest.mark.parametrize("asked", [{"price_msat": 1}, {"warranty_days": 3650},
                                   {"battery_min_pct": 100, "price_msat": 1}])
def test_an_ask_past_a_bound_with_no_counter_at_is_declined(sparrow, asked):
    r = ot.record_of(_card(12, 12), "verified")
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, asked, 0, None, True)
    assert d.action == "decline" and d.terms == LAPTOP and "beyond" in d.reason


@pytest.mark.parametrize("term, value", [("price_msat", 8000), ("price_msat", 7999), ("warranty_days", 90),
                                         ("warranty_days", 91), ("battery_min_pct", 89), ("battery_min_pct", 90)])
def test_a_counter_at_that_equals_or_passes_its_bound_is_refused(term, value):
    d = _yaml("sparrow")
    d["counter_at"] = {"laptop-x1-used": {term: value}}
    with pytest.raises(ot.TermsError, match="short of its bound"):
        ot.parse(_file(d))


@pytest.mark.parametrize("counter_at", [{"dock-usb4": {"price_msat": 9000}}, {"laptop-x1-used": {"delivery_days": 3}},
                                        {"laptop-x1-used": {"price_msat": "8100"}}, ["laptop-x1-used"]])
def test_a_counter_at_for_nothing_bounded_is_refused(counter_at):
    d = _yaml("sparrow")
    d["counter_at"] = counter_at
    with pytest.raises(ot.TermsError, match="counter_at"):
        ot.parse(_file(d))


def test_a_counter_is_never_worse_for_the_buyer_than_the_standing_offer():
    d = _yaml("sparrow")
    d["counter_at"] = {"laptop-x1-used": {"battery_min_pct": 80, "price_msat": 9000}}
    t = ot.parse(_file(d))
    r = ot.record_of(_card(12, 12), "verified")
    got = ot.decide_counter(t, r, "laptop-x1-used", LAPTOP, {"battery_min_pct": 100, "warranty_days": 10}, 0, None, True)
    assert got.action == "decline"  # nothing better than what stands
    fee = LAPTOP | {"restocking_fee_pct": 10}  # a per-buyer term no counter asks about is carried as it stands
    got = ot.decide_counter(t, r, "laptop-x1-used", fee, {"price_msat": 1, "warranty_days": 60}, 0, None, True)
    assert got.terms == fee | {"warranty_days": 60}
    assert ot.worse_for_buyer(LAPTOP, LAPTOP | {"warranty_days": 60}) and not ot.worse_for_buyer(fee, fee)
    got = ot.decide_counter(t, r, "laptop-x1-used", LAPTOP, {"price_msat": 1, "warranty_days": 60}, 0, None, True)
    assert got.action == "ask_owner" and got.terms == LAPTOP | {"warranty_days": 60}  # 9,000 would be dearer than 8,490


def test_max_rounds_ends_the_negotiation(sparrow, tallbrook):
    r = ot.record_of(_card(12, 12), "verified")
    assert ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"warranty_days": 60}, 3, None, True).action == "decline"
    assert ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 2}, 2, tallbrook.digest, True).action == "decline"


def test_a_term_the_file_does_not_bound_is_not_negotiable(sparrow):
    r = ot.record_of(_card(12, 12), "verified")
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"delivery_days": 1}, 0, None, True)
    assert d.action == "decline" and "not negotiable" in d.reason
    d = ot.decide_counter(sparrow, r, "dock-usb4", LAPTOP, {"warranty_days": 60}, 0, None, True)
    assert d.action == "decline"
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"currency": 1}, 0, None, True)
    assert d.action == "decline"


def test_the_rows_read_are_the_files_rows_in_its_order(sparrow):
    r = ot.record_of(_card(12, 11, received_against=1), "verified")
    assert ot.rows_read(sparrow, r) == [("deals", 12), ("bought", 11), ("disputes_lost", 1)]


@pytest.mark.parametrize("sealed, mandate", [(None, True), ("0" * 64, True), ("ok", False)])
def test_per_buyer_terms_need_the_sealed_file_and_a_mandate_yes(sparrow, sealed, mandate):
    r = ot.record_of(_card(4, 3), "verified")
    assert ot.per_buyer_terms(sparrow, r, sparrow.digest if sealed == "ok" else sealed, mandate) is None


def test_per_buyer_terms_in_an_opening_offer_are_standing_approval_only_in_a_file_with_auto_agree(tallbrook, sparrow):
    # Sherlock2, 2026-12-15: Tallbrook's tighter terms apply with no dialog; Sparrow's need its owner's yes
    assert not ot.per_buyer_needs_owner(tallbrook) and ot.per_buyer_needs_owner(sparrow)


def test_agreeing_to_a_counter_needs_a_record_auto_agree_covers(tallbrook):
    assert ot.standing_covers(tallbrook, ot.record_of(_card(7, 5), "verified"))
    for card in (_card(7, 5, received_against=1), _card(2, 2), _card()):
        assert not ot.standing_covers(tallbrook, ot.record_of(card, "verified"))
    assert not ot.standing_covers(tallbrook, ot.record_of(None, "unavailable"))


def test_the_standing_line_says_purchases_on_record_in_the_cards_window():
    line = ot.standing_line(ot.record_of(_card(7, 5), "verified"), 3)
    assert line == "5 purchases on record in the last 3 months, no disputes lost"
    assert not any(w in line for w in ("completed", "confirmed", "at list"))


# -- the used-returns rule (Act 3; design note §3.3 step 3a, Returns) -------------------------------------------

def _with_returns(card: dict, used_both: int, buyer_only: int = 0, seller_only: int = 0) -> dict:
    both = used_both
    return {**card, "returns": {"of": both + buyer_only + seller_only, "both": both, "buyer_only": buyer_only,
                                "seller_only": seller_only, "used_both": used_both, "condition_differs": 0}}


@pytest.mark.parametrize("used,applies", [(0, False), (1, False), (2, True), (3, True)])
def test_two_or_more_used_returns_in_the_cards_window_change_the_return_term(tallbrook, used, applies):
    r = ot.record_of(_with_returns(_card(7, 7), used), "verified")
    assert r.used_returns == used
    assert ot.used_returns_apply(tallbrook, r, 3) is applies
    terms = ot.per_buyer_terms(tallbrook, r, tallbrook.digest, True, 3)
    assert terms == {"return_days": 14 if applies else 30}  # a clean record is 30 days; the rule's term is 14


def test_the_rule_reads_only_a_card_of_its_own_window(tallbrook):
    r = ot.record_of(_with_returns(_card(7, 7), 5), "verified")
    for months in (None, 1, 6):
        assert not ot.used_returns_apply(tallbrook, r, months)
        assert ot.per_buyer_terms(tallbrook, r, tallbrook.digest, True, months) == {"return_days": 30}


def test_a_return_one_side_recorded_does_not_count_and_an_older_card_has_none(tallbrook):
    one_sided = ot.record_of(_with_returns(_card(7, 7), 1, buyer_only=3, seller_only=2), "verified")
    assert one_sided.used_returns == 1 and not ot.used_returns_apply(tallbrook, one_sided, 3)
    assert ot.record_of(_card(7, 7), "verified").used_returns == 0  # a /5 card has no returns tally


def test_no_card_or_an_unchecked_one_never_triggers_the_rule(tallbrook):
    for state in ("unavailable", "invalid"):
        assert not ot.used_returns_apply(tallbrook, ot.record_of(None, state), 3)


def test_a_rule_without_its_row_or_with_an_unknown_key_is_refused():
    d = _yaml("tallbrook")
    d["reads_from_buyer_card"] = [r for r in d["reads_from_buyer_card"] if r != "used_returns"]
    with pytest.raises(ot.TermsError, match="used_returns"):
        ot.parse(_file(d))
    d = _yaml("tallbrook")
    d["used_returns_rule"]["score"] = 1
    with pytest.raises(ot.TermsError, match="unknown keys"):
        ot.parse(_file(d))
    d = _yaml("tallbrook")
    d["used_returns_rule"]["min"] = 0
    with pytest.raises(ot.TermsError, match="at least 1"):
        ot.parse(_file(d))


def test_the_terms_file_says_the_rule_in_the_cards_words_and_no_score(tallbrook):
    text = (TERMS / "tallbrook.md").read_text().lower()
    assert "in the last 3 months" in text and "90 days" not in text
    for word in ("score", "rating", "trusted", "limit"):
        assert word not in text, word
