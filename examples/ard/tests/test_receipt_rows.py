# SPDX-License-Identifier: Apache-2.0
"""Maya's text receipt names the side that spoke on a waiting row, and never reads "not due yet" for a payment the book
records (evidencebook-skills#573, Sherlock2's words). No binary is run: the rows are capsulectl-shaped dicts."""
from __future__ import annotations

import pytest

import flow
import party as pt
import receipt
import screens

END = "2026-11-30T21:00:00Z"
KESTREL = flow.DeliveryRecord("150 of 200 badges", True)


def _row(row_id, status, value=None, **more):
    return {"rows": [{"id": row_id, "status": status, **({"value": value} if value else {}), **more}]}


def test_the_buyer_reads_that_the_seller_said_the_payment_met_and_that_she_has_not():
    rep = _row(pt.PAID, "waiting", "met")
    assert receipt.row_lines(rep, buyer_said=False) == ["payment: the seller said it was met; waiting for you to say"]


def test_the_delivery_the_seller_said_was_not_met_names_the_count_and_the_end_of_her_window():
    rep = _row(pt.DELIVERED, "waiting", "not_met", window_end=END)
    from screens import local_time
    assert receipt.row_lines(rep, buyer_said=False, record=KESTREL) == [
        f"delivery: the seller said it was not met (150 of 200 badges delivered); you can agree or raise a problem "
        f"until {local_time(END, date=True)}"]


def test_a_delivery_not_met_with_no_record_or_window_names_neither_a_count_nor_a_date():
    assert receipt.row_lines(_row(pt.DELIVERED, "waiting", "not_met"), buyer_said=False) == [
        "delivery: the seller said it was not met; you can agree or raise a problem"]


def test_a_row_the_buyer_has_said_reads_that_she_said_it():
    rep = _row(pt.DELIVERED, "waiting", "met")
    assert receipt.row_lines(rep, buyer_said=True) == ["delivery: you said it was met; waiting for the seller to say"]


def test_the_sellers_own_receipt_reads_the_other_way():
    rep = _row(pt.PAID, "waiting", "met")
    assert receipt.row_lines(rep, seller=True, buyer_said=False) == ["payment: you said it was met; waiting for the buyer to say"]
    assert receipt.row_lines(rep, seller=True, buyer_said=True) == ["payment: the buyer said it was met; waiting for you to say"]


def test_with_no_record_of_who_spoke_the_row_says_only_one_side():
    assert receipt.row_lines(_row(pt.PAID, "waiting", "met")) == ["payment: one side has said it was met; waiting for the other"]


@pytest.mark.parametrize("real,rail", [(False, "the simulated rail"), (True, "the rail")])
@pytest.mark.parametrize("held", [{"relied_on": [{"record": "r", "side": "buyer"}]}, {"check": "passed"}])
def test_a_payment_the_book_records_never_reads_not_due_yet(real, rail, held):
    out = receipt.row_lines(_row(pt.PAID, "not_due", **held), real=real)
    assert out == [f"payment: recorded on {rail}; neither side has said yet whether it was met"]


def test_a_payment_row_with_no_payment_recorded_still_reads_not_due_yet():
    assert receipt.row_lines(_row(pt.PAID, "not_due")) == ["payment: not due yet"]
    assert receipt.row_lines(_row(pt.DELIVERED, "not_due", relied_on=[{"record": "r"}])) == ["delivery: not due yet"]


def test_a_payment_the_two_sides_said_met_reads_met_after_the_ruling():
    rep = {"rows": [{"id": pt.PAID, "status": "agreed_so_far", "value": "met"},
                    {"id": pt.DELIVERED, "status": "ruled", "ruling": {"against": "seller", "value": "not_met"}}]}
    assert receipt.row_lines(rep, buyer_said=True) == [
        "payment: met so far, as both sides said; either side can raise a problem",
        "delivery: the adjudicator ruled it not met, against the seller"]


def test_a_met_so_far_row_names_the_end_of_its_window_and_a_ruling_against_a_seller_reads_against_you():
    rep = {"rows": [{"id": pt.PAID, "status": "agreed_so_far", "value": "met", "window_end": "2026-12-06T18:00:00Z"},
                    {"id": pt.DELIVERED, "status": "ruled", "ruling": {"against": "seller", "value": "not_met"}}]}
    lines = receipt.row_lines(rep, seller=True)
    assert lines[0] == ("payment: met so far, as both sides said; either side can raise a problem until "
                        + screens.local_time("2026-12-06T18:00:00Z", date=True))
    assert "(met)" not in lines[0]
    assert lines[1] == "delivery: the adjudicator ruled it not met, against you"


def test_a_row_both_sides_said_was_not_met_never_reads_met():  # Sherlock2 on #997
    rep = _row(pt.DELIVERED, "agreed_so_far", "not_met", window_end="2026-12-06T18:00:00Z")
    record = type("R", (), {"shipped": "150 of 200 badges"})()
    assert receipt.row_lines(rep, record=record) == [
        "delivery: both sides said it was not met (150 of 200 badges delivered); either side can raise a problem until "
        + screens.local_time("2026-12-06T18:00:00Z", date=True)]
    assert receipt.row_lines(_row(pt.PAID, "agreed_so_far", "not_met"), record=record) == [
        "payment: both sides said it was not met; either side can raise a problem"]
    assert receipt.row_lines(_row(pt.DELIVERED, "agreed", "not_met"), record=record) == [
        "delivery: both sides said it was not met (150 of 200 badges delivered)"]


class _Notes:
    def __init__(self, notes, tmp):
        self._notes, self.dir = notes, tmp

    def notes(self, kind):
        return [{"statement": {"deal_id": d}} for k, d in self._notes if k == kind]


def test_the_buyer_has_said_after_her_received_or_her_dispute_and_not_before(tmp_path):
    import buyer
    deal = "deal-0123456789abcdef"
    assert receipt._buyer_said(_Notes([], tmp_path), deal, False) is False
    assert receipt._buyer_said(_Notes([(buyer.RECEIVED_SAID, deal)], tmp_path), deal, False) is True
    assert receipt._buyer_said(_Notes([(flow.CASE, deal)], tmp_path), deal, False) is True
    assert receipt._buyer_said(_Notes([(flow.CASE, "deal-other")], tmp_path), deal, False) is False
    assert receipt._buyer_said(object(), deal, False) is None  # a party that keeps no notes names no side


def test_the_seller_knows_the_buyer_has_said_by_the_statement_it_kept(tmp_path):
    deal = "deal-0123456789abcdef"
    p = _Notes([], tmp_path)
    assert receipt._buyer_said(p, deal, True) is False
    (tmp_path / "handled").mkdir()
    (tmp_path / "handled" / f"{deal}.statement").write_text("")
    assert receipt._buyer_said(p, deal, True) is True


def test_a_payment_the_check_found_failed_is_not_read_as_recorded():
    rep = _row(pt.PAID, "not_due", check="failed", relied_on=[{"record": "r", "side": "buyer"}])
    assert receipt.row_lines(rep) == ["payment: not due yet"]


def test_a_delivery_row_names_the_side_of_the_statement_the_report_relied_on_whatever_the_notes_say():
    # her notes are written after her statement went out: a report that relied on her statement alone says she spoke
    rep = _row(pt.DELIVERED, "waiting", "not_met", relied_on=[{"record": "r", "side": "buyer"}])
    assert receipt.row_lines(rep, buyer_said=False) == ["delivery: you said it was not met; waiting for the seller to say"]
    rep = _row(pt.DELIVERED, "waiting", "met", relied_on=[{"record": "r", "side": "seller"}])
    assert receipt.row_lines(rep, buyer_said=True) == ["delivery: the seller said it was met; waiting for you to say"]
    # the payment row's list holds both sides' legs: it names no one side, so the notes decide
    rep = _row(pt.PAID, "waiting", "met", relied_on=[{"record": "a", "side": "buyer"}, {"record": "b", "side": "seller"}])
    assert receipt.row_lines(rep, buyer_said=False) == ["payment: the seller said it was met; waiting for you to say"]


def test_a_met_status_says_met_once_and_a_not_met_value_keeps_its_words():
    rep = {"rows": [{"id": pt.PAID, "status": "agreed", "value": "met"},
                    {"id": pt.DELIVERED, "status": "agreed", "value": "not_met"},
                    {"id": "other", "status": "agreed_so_far", "value": "not_met"}]}
    lines = receipt.row_lines(rep)
    assert lines[0] == "payment: met, as both sides said"
    assert lines[1] == "delivery: both sides said it was not met"
    assert lines[2].endswith(": both sides said it was not met; either side can raise a problem")
