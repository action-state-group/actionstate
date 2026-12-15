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
def summit() -> ot.OfferTerms:
    return ot.load(TERMS / "summit.md")


@pytest.fixture
def sparrow() -> ot.OfferTerms:
    return ot.load(TERMS / "sparrow.md")


def _yaml(name: str) -> dict:
    text = (TERMS / f"{name}.md").read_text()
    return yaml.safe_load(ot.YAML_BLOCK.findall(text)[0])


def test_both_sellers_files_load_and_digest_their_bytes(summit, sparrow):
    import hashlib
    assert summit.seller == "summit" and summit.auto_agree == {"bought_min": 5, "disputes_lost_max": 0}
    assert not summit.confirm_with_owner and summit.beyond_bounds == "decline"
    assert sparrow.seller == "sparrow" and sparrow.auto_agree is None and sparrow.confirm_with_owner
    assert summit.digest == hashlib.sha256((TERMS / "summit.md").read_bytes()).hexdigest()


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
    d = copy.deepcopy(_yaml("summit"))
    change(d)
    with pytest.raises(ot.TermsError, match=says):
        ot.parse(_file(d))


def test_a_file_needs_exactly_one_yaml_block():
    with pytest.raises(ot.TermsError, match="exactly one"):
        ot.parse(b"# no block\n")
    one = _file(_yaml("summit")).decode()
    with pytest.raises(ot.TermsError, match="found 2"):
        ot.parse((one + one).encode())


def test_a_buyer_with_no_record_is_never_read_as_clean(sparrow):
    r = ot.record_of(_card(), "verified")
    assert r.kind == "no_record"
    assert ot.per_buyer_terms(sparrow, r, sparrow.digest, True) == {"return_days": 14, "restocking_fee_pct": 10}
    assert ot.per_buyer_terms(sparrow, ot.record_of(_card(4, 3), "verified"), sparrow.digest, True) == {"return_days": 30}


def test_disputes_lost_count_both_sides_of_the_card(summit):
    # a dispute the buyer raised and lost counts as much as one raised against it (spec §5.4: "found for the holder")
    raised = ot.record_of(_card(6, 6, raised_against=1), "verified")
    received = ot.record_of(_card(6, 6, received_against=1), "verified")
    assert raised.disputes_lost == received.disputes_lost == 1
    assert raised.kind == received.kind == "any_dispute_lost"
    assert ot.per_buyer_terms(summit, raised, summit.digest, True) == {"return_days": 14, "restocking_fee_pct": 15}


@pytest.mark.parametrize("state", ["unavailable", "invalid"])
def test_a_card_that_was_not_read_and_checked_gets_the_listing_only(summit, state):
    r = ot.record_of(None, state)
    assert r.kind == "unavailable" and ot.per_buyer_terms(summit, r, summit.digest, True) is None and ot.rows_read(summit, r) == []
    d = ot.decide_counter(summit, r, "dock-usb4", {"delivery_days": 3}, {"delivery_days": 2}, 0, summit.digest, True)
    assert d.action == "decline" and "could not be read" in d.reason


def test_a_card_without_counts_is_refused():
    with pytest.raises(ot.TermsError):
        ot.record_of({"roles": {}}, "verified")


STANDING = {"price_msat": 1500, "delivery_days": 3}


def test_summit_agrees_to_thursday_inside_its_standing_approval_citing_the_sealed_digest(summit):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(summit, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, summit.digest, True)
    assert (d.action, d.terms, d.cites) == ("agree", {"price_msat": 1500, "delivery_days": 2}, summit.digest)


def test_summit_declines_wednesday_and_its_offer_stands(summit):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(summit, r, "dock-usb4", STANDING, {"delivery_days": 1}, 0, summit.digest, True)
    assert d.action == "decline" and d.terms == STANDING and "beyond" in d.reason


def test_summit_never_discounts(summit):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(summit, r, "dock-usb4", STANDING, {"price_msat": 1400}, 0, summit.digest, True)
    assert d.action == "decline"


@pytest.mark.parametrize("card", [_card(9, 4), _card(9, 9, received_against=1), _card(5, 0)])
def test_summit_declines_a_buyer_its_standing_approval_does_not_cover(summit, card):
    # five sales and no purchases is not five purchases (Codex brief review R2-03)
    d = ot.decide_counter(summit, ot.record_of(card, "verified"), "dock-usb4", STANDING, {"delivery_days": 2}, 0,
                          summit.digest, True)
    assert d.action == "decline" and "standing approval" in d.reason


@pytest.mark.parametrize("sealed", [None, "0" * 64])
def test_summit_agrees_to_nothing_off_the_listing_without_the_file_its_owner_sealed(summit, sealed):
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(summit, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, sealed, True)
    assert d.action == "decline" and "approved and sealed" in d.reason


def test_no_mandate_yes_means_nothing_off_the_listing(summit, sparrow):
    r = ot.record_of(_card(7, 5), "verified")
    for t, product in ((summit, "dock-usb4"), (sparrow, "laptop-x1-used")):
        d = ot.decide_counter(t, r, product, STANDING, {"delivery_days": 2}, 0, t.digest, False)
        assert d.action == "decline" and "mandate" in d.reason


LAPTOP = {"price_msat": 8490, "warranty_days": 30, "battery_min_pct": 85}


def test_sparrow_asks_its_owner_to_counter_at_its_bound(sparrow):
    r = ot.record_of(_card(12, 12), "verified")
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"warranty_days": 90, "battery_min_pct": 90}, 0, None, True)
    assert d.action == "ask_owner" and d.counter
    assert d.terms == {"price_msat": 8490, "warranty_days": 90, "battery_min_pct": 88}


def test_sparrow_asks_its_owner_to_agree_inside_its_bounds(sparrow):
    r = ot.record_of(_card(12, 12), "verified")
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"warranty_days": 60}, 0, None, True)
    assert d.action == "ask_owner" and not d.counter and d.terms["warranty_days"] == 60


def test_sparrow_never_goes_below_its_floor_even_for_its_owner(sparrow):
    r = ot.record_of(_card(12, 12), "verified")
    d = ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"price_msat": 7000}, 0, None, True)
    assert d.action == "ask_owner" and d.terms["price_msat"] == 8000  # the owner is asked only about terms inside bounds


def test_max_rounds_ends_the_negotiation(sparrow, summit):
    r = ot.record_of(_card(12, 12), "verified")
    assert ot.decide_counter(sparrow, r, "laptop-x1-used", LAPTOP, {"warranty_days": 60}, 3, None, True).action == "decline"
    assert ot.decide_counter(summit, r, "dock-usb4", STANDING, {"delivery_days": 2}, 2, summit.digest, True).action == "decline"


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


def test_per_buyer_terms_are_standing_approval_only_for_a_buyer_auto_agree_covers(summit, sparrow):
    covered = ot.record_of(_card(7, 5), "verified")
    assert not ot.per_buyer_needs_owner(summit, covered) and ot.per_buyer_needs_owner(sparrow, covered)
    for card in (_card(7, 5, received_against=1), _card(2, 2), _card()):
        assert ot.per_buyer_needs_owner(summit, ot.record_of(card, "verified"))
    assert ot.per_buyer_needs_owner(summit, ot.record_of(None, "unavailable"))
