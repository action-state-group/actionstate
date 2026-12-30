# SPDX-License-Identifier: Apache-2.0
"""Scenario B's offer-terms files, the negotiation packs they name and the seller's decisions from them, which are
capsule-engine's (evidencebook#1818, actionstate#2167; design note §3.3 step 3a)."""
from __future__ import annotations

import itertools
import json
import os
import subprocess
from pathlib import Path

import pytest
import yaml

import offer_terms as ot


pytestmark = pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names the evaluator")

HERE = Path(__file__).resolve().parents[1]
TERMS = HERE / "scenario_b" / "terms"


def _card(deals=0, bought=0, raised_against=0, received_against=0) -> dict:
    tally = lambda against: {"of": against, "by_outcome": {"of": against, "open": 0, "for": 0, "against": against,
                                                           "split": 0, "no_finding": 0, "withdrawn": 0}}
    return {"roles": {"of": deals, "bought": bought, "provided": deals - bought},
            "disputes": {"raised": tally(raised_against), "received": tally(received_against)}}


def _terms(t, r, sealed, mandate, months=None):
    return ot.per_buyer_offer(t, r, sealed, mandate, months)["per_buyer"]


def _applies(t, r, months):
    return ot.per_buyer_offer(t, r, t.digest, True, months)["used_returns_rule"]


@pytest.fixture
def tallbrook() -> ot.OfferTerms:
    return ot.load(TERMS / "tallbrook.md")


@pytest.fixture
def sparrow() -> ot.OfferTerms:
    return ot.load(TERMS / "sparrow.md")


def _source(name: str) -> dict:
    return yaml.safe_load((ot.PACKS / f"ard-demo-negotiation-{name}" / "pack-source.yaml").read_text())


@pytest.fixture
def variant(tmp_path):
    """A seller's pack with its source changed, compiled and loaded."""
    count = itertools.count()

    def make(name: str, change) -> ot.OfferTerms:
        d = _source(name)
        change(d)
        out = tmp_path / str(next(count))
        out.mkdir()
        (out / "pack-source.yaml").write_text(yaml.safe_dump(d))
        run = subprocess.run([os.environ["CAPSULE_ENGINE"], "pack", "compile", "pack-source.yaml", "--out", "out/compiled"],
                             cwd=out, capture_output=True, text=True)
        if run.returncode:
            raise ot.TermsError(run.stderr or run.stdout)
        return ot.load_pack(out / "out" / "compiled" / "pack-definition.json")
    return make


def test_both_sellers_files_name_their_pack_and_digest_it(tallbrook, sparrow):
    import hashlib
    assert tallbrook.seller == "tallbrook" and tallbrook.auto_agree == {"bought_min": 5, "disputes_lost_max": 0}
    assert not tallbrook.confirm_with_owner and tallbrook.beyond_bounds == "decline"
    assert sparrow.seller == "sparrow" and sparrow.auto_agree is None and sparrow.confirm_with_owner
    assert tallbrook.digest == hashlib.sha256(tallbrook.pack.read_bytes()).hexdigest()


@pytest.mark.parametrize("text", ["# no block\n", "```yaml\npack: a\n```\n```yaml\npack: b\n```\n",
                                  "```yaml\npack: ../x\n```\n", "```yaml\npack: a\nmax_rounds: 9\n```\n",
                                  "```yaml\npack: no-such-pack\n```\n"])
def test_a_terms_file_that_names_no_one_pack_is_refused(tmp_path, text):
    (tmp_path / "terms.md").write_text(text)
    with pytest.raises(ot.TermsError):
        ot.load(tmp_path / "terms.md")


def test_a_pack_the_engine_refuses_is_refused(variant):
    with pytest.raises(ot.TermsError):
        variant("tallbrook", lambda d: d.update(max_rounds=0))


def test_a_pack_changed_after_it_was_loaded_decides_nothing(variant):
    t = variant("tallbrook", lambda d: None)
    doc = json.loads(t.pack.read_bytes())
    doc["max_rounds"] = 9
    t.pack.write_text(json.dumps(doc, sort_keys=True, separators=(",", ":")))
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(t, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, t.digest, True)
    assert d.action == "decline" and d.terms == STANDING
    assert _terms(t, r, t.digest, True) is None


@pytest.mark.parametrize("answer", ["null", "[]", '{"kind":"counter","action":"agree"}', "\\377"])
def test_an_answer_that_is_not_whole_is_a_decline(tallbrook, tmp_path, monkeypatch, answer):
    fake = tmp_path / "engine"
    fake.write_text(f"#!/bin/sh\nprintf '{answer}'\n")
    fake.chmod(0o755)
    monkeypatch.setenv("CAPSULE_ENGINE", str(fake))
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, tallbrook.digest, True)
    assert d.action == "decline" and d.terms == STANDING
    assert ot.per_buyer_offer(tallbrook, r, tallbrook.digest, True)["per_buyer"] is None


@pytest.mark.parametrize("answer", [
    {"kind": "counter", "action": "agree", "terms": {}, "reason": "", "counter": False, "cites": "D"},
    {"kind": "offer", "needs_owner": False, "used_returns_rule": False, "per_buyer": {"return_days": 1}, "cites": "D"},
    {"kind": "offer", "needs_owner": False, "used_returns_rule": False, "per_buyer": {"price_msat": 1}, "cites": "D"},
    {"kind": "counter", "action": "agree", "terms": {"price_msat": 1500}, "reason": "", "counter": False, "cites": "D"},
    {"kind": "counter", "action": "agree", "terms": {"price_msat": 1, "delivery_days": 2}, "reason": "", "counter": True,
     "cites": "D"}])
def test_an_answer_the_sealed_digest_or_the_listing_does_not_allow_is_refused(tallbrook, monkeypatch, answer):
    said = {k: tallbrook.digest if v == "D" else v for k, v in answer.items()} | {"definition_digest": tallbrook.digest}
    monkeypatch.setattr(ot, "_engine", lambda *a, **k: said)
    r = ot.record_of(_card(7, 5), "verified")
    sealed = tallbrook.digest if "price_msat" in str(answer) else None  # sealed where the answer's terms are what is wrong
    if answer["kind"] == "counter":
        assert ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, sealed, True).action == "decline"
    else:
        assert ot.per_buyer_offer(tallbrook, r, sealed, True)["per_buyer"] is None


def test_no_engine_means_nothing_off_the_listing(tallbrook, monkeypatch):
    monkeypatch.delenv("CAPSULE_ENGINE")
    r = ot.record_of(_card(7, 5), "verified")
    d = ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, tallbrook.digest, True)
    assert d.action == "decline" and "CAPSULE_ENGINE" in d.reason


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
def test_a_counter_at_that_equals_or_passes_its_bound_is_refused(variant, term, value):
    with pytest.raises(ot.TermsError):
        variant("sparrow", lambda d: d.update(counter_at={"laptop-x1-used": {term: value}}))


def test_a_counter_is_never_worse_for_the_buyer_than_the_standing_offer(variant):
    t = variant("sparrow", lambda d: d.update(counter_at={"laptop-x1-used": {"battery_min_pct": 80, "price_msat": 9000}}))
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
    assert _terms(sparrow, r, sparrow.digest if sealed == "ok" else sealed, mandate) is None


def test_per_buyer_terms_in_an_opening_offer_are_standing_approval_only_in_a_file_with_auto_agree(tallbrook, sparrow):
    # Sherlock2, 2026-12-15: Brackwillow Desk Supply's tighter terms apply with no dialog; Marlowick's need its owner's yes
    r = ot.record_of(None, "unavailable")
    assert not ot.per_buyer_offer(tallbrook, r, tallbrook.digest, True)["needs_owner"]
    assert ot.per_buyer_offer(sparrow, r, sparrow.digest, True)["needs_owner"]


def test_agreeing_to_a_counter_needs_a_record_auto_agree_covers(tallbrook):
    for card, action in ((_card(7, 5), "agree"), (_card(7, 5, received_against=1), "decline"), (_card(2, 2), "decline"),
                         (_card(), "decline"), (None, "decline")):
        r = ot.record_of(card, "verified" if card else "unavailable")
        d = ot.decide_counter(tallbrook, r, "dock-usb4", STANDING, {"delivery_days": 2}, 0, tallbrook.digest, True)
        assert d.action == action


def test_the_standing_line_says_deals_as_buyer_on_record_paid_or_not():
    # seven deals, five as buyer: the line counts the buyer's five and never calls them purchases (#3717)
    line = ot.standing_line(ot.record_of(_card(7, 5), "verified"), 3)
    assert line == "5 deals as buyer on record in the last 3 months, paid or not, no disputes lost"
    assert not any(w in line for w in ("completed", "confirmed", "at list", "purchase"))
    assert ot.standing_line(ot.record_of(_card(3, 1), "verified"), 3).startswith("1 deal as buyer on record")


@pytest.mark.parametrize("lost, words", [(1, "1 dispute lost"), (2, "2 disputes lost")])
def test_the_standing_line_gives_the_count_of_lost_disputes(lost, words):
    line = ot.standing_line(ot.record_of(_card(9, 6, received_against=lost), "verified"), 3)
    assert line == f"6 deals as buyer on record in the last 3 months, paid or not, {words}"


def test_the_standing_line_names_no_months_for_an_all_time_card():
    line = ot.standing_line(ot.record_of(_card(7, 5), "verified"), 0)
    assert line == "5 deals as buyer on record, paid or not, no disputes lost"


@pytest.mark.parametrize("state", ["unavailable", "invalid"])
def test_the_standing_line_says_nothing_of_disputes_without_a_verified_card(state):
    assert ot.standing_line(ot.record_of(None, state), 3) == "0 deals as buyer on record in the last 3 months, paid or not"


# -- the used-returns rule (Act 3; design note §3.3 step 3a, Returns) -------------------------------------------

def _with_returns(card: dict, used_both: int, buyer_only: int = 0, seller_only: int = 0) -> dict:
    both = used_both
    return {**card, "returns": {"of": both + buyer_only + seller_only, "both": both, "buyer_only": buyer_only,
                                "seller_only": seller_only, "used_both": used_both, "condition_differs": 0}}


@pytest.mark.parametrize("used,applies", [(0, False), (1, False), (2, True), (3, True)])
def test_two_or_more_used_returns_in_the_cards_window_change_the_return_term(tallbrook, used, applies):
    r = ot.record_of(_with_returns(_card(7, 7), used), "verified")
    assert r.used_returns == used
    assert _applies(tallbrook, r, 3) is applies
    terms = _terms(tallbrook, r, tallbrook.digest, True, 3)
    assert terms == {"return_days": 14 if applies else 30}  # a clean record is 30 days; the rule's term is 14


def test_the_rule_reads_only_a_card_of_its_own_window(tallbrook):
    r = ot.record_of(_with_returns(_card(7, 7), 5), "verified")
    for months in (None, 1, 6):
        assert not _applies(tallbrook, r, months)
        assert _terms(tallbrook, r, tallbrook.digest, True, months) == {"return_days": 30}


def test_a_return_one_side_recorded_does_not_count_and_an_older_card_has_none(tallbrook):
    one_sided = ot.record_of(_with_returns(_card(7, 7), 1, buyer_only=3, seller_only=2), "verified")
    assert one_sided.used_returns == 1 and not _applies(tallbrook, one_sided, 3)
    assert ot.record_of(_card(7, 7), "verified").used_returns == 0  # a /5 card has no returns tally


def test_no_card_or_an_unchecked_one_never_triggers_the_rule(tallbrook):
    for state in ("unavailable", "invalid"):
        assert not _applies(tallbrook, ot.record_of(None, state), 3)


def test_the_terms_file_says_the_rule_in_the_cards_words_and_no_score(tallbrook):
    text = (TERMS / "tallbrook.md").read_text().lower()
    assert "in the last 3 months" in text and "90 days" not in text
    for word in ("score", "rating", "trusted", "limit"):
        assert word not in text, word
