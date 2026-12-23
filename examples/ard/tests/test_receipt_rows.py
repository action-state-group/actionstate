# SPDX-License-Identifier: Apache-2.0
"""The chat receipt says each term in the viewer's words (evidencebook#1783): the status words the page shows
(``receipt-model``) and the page's sentences (``capsule-viewer-words text``). The rows are capsulectl-shaped dicts; the
words command is the real one."""
from __future__ import annotations

import json

import pytest

import flow
import party as pt
import receipt
import screens

END = "2026-11-30T21:00:00Z"
AS_OF = "2026-11-26T18:00:00Z"
KESTREL = flow.DeliveryRecord("150 of 200 badges", True)
SIMULATED = "Simulated payment: no money moved"


def _lines(row_id, status, shown, words="", record=None, real=True, guest=False, as_of=AS_OF, **more):
    rep = {"as_of": as_of, "rows": [{"id": row_id, "status": status, **more}]}
    return receipt.row_lines(rep, {row_id: {"shown": shown, "words": words}}, record=record, real=real, guest=guest)


def _until():
    return screens.local_time(END, date=True)


def test_a_status_with_no_sentence_reads_the_pages_status_words():
    assert _lines(pt.DELIVERED, "waiting", "waiting_for_you", "Waiting for you") == ["delivery: Waiting for you"]


def test_the_seller_said_not_met_offers_a_dispute_until_the_windows_end():
    assert _lines(pt.DELIVERED, "waiting", "other_not_met", window_end=END) == [
        f"The seller said delivery was not met. You can dispute it until {_until()}"]
    assert _lines(pt.DELIVERED, "waiting", "other_not_met") == ["The seller said delivery was not met"]
    assert _lines(pt.DELIVERED, "waiting", "other_not_met", window_end=END, guest=True) == [
        "The seller said delivery was not met"]


def test_a_delivery_not_met_keeps_the_delivered_count():
    assert _lines(pt.DELIVERED, "waiting", "other_not_met", record=KESTREL, window_end=END) == [
        f"Shipped 150 of 200 badges, said delivery was not met. Either side can dispute until {_until()}"]
    assert _lines(pt.DELIVERED, "agreed", "agreed_not_met", record=KESTREL, window_end=END) == [
        "Shipped 150 of 200 badges, said delivery was not met"]


def test_a_row_met_so_far_names_how_long_either_side_can_dispute():
    words = "Both say the same so far"
    assert _lines(pt.DELIVERED, "agreed_so_far", "agreed_so_far", words, window_end=END) == [
        f"delivery: {words}. Either side can dispute until {_until()}"]
    assert _lines(pt.DELIVERED, "agreed_so_far", "agreed_so_far", words, window_end=END, guest=True) == [
        f"delivery: {words}"]


@pytest.mark.parametrize("kind,said", [("ruled", "ruled"), ("ruled_provisional", "provisionally ruled")])
def test_a_ruling_not_met_names_the_side_it_went_against(kind, said):
    ruling = {"against": "seller", "value": "not_met"}
    assert _lines(pt.DELIVERED, "ruled", kind, "Ruled", ruling=ruling) == [f"delivery: {said} not met, against the seller"]


def test_a_recorded_payment_reads_the_pages_sentence_while_no_side_has_spoken_of_the_rest():
    rep = {"rows": [{"id": pt.PAID, "status": "not_due"}, {"id": pt.DELIVERED, "status": "not_due"}]}
    shown = {pt.PAID: {"shown": "payment_recorded", "words": "Payment recorded"},
             pt.DELIVERED: {"shown": "not_due", "words": "Not due"}}
    assert receipt.row_lines(rep, shown, real=True) == [
        "Payment recorded. Neither side has said yet whether the other terms were met", "delivery: Not due"]


def test_a_deal_of_the_payment_alone_speaks_of_no_other_terms():
    assert _lines(pt.PAID, "not_due", "payment_recorded", "Payment recorded") == ["payment: Payment recorded"]


def test_a_simulated_payment_says_so_once():
    rep = {"rows": [{"id": pt.PAID, "status": "agreed"}, {"id": pt.DELIVERED, "status": "agreed"}]}
    shown = {r["id"]: {"shown": "agreed", "words": "Both say the same"} for r in rep["rows"]}
    lines = receipt.row_lines(rep, shown, real=False)
    assert lines == ["payment: Both say the same", "delivery: Both say the same", SIMULATED]
    assert receipt.row_lines(rep, shown, real=True) == lines[:2]


def test_an_unknown_row_is_named_in_words_never_by_its_id():  # #487
    lines = _lines("x_row", "in_dispute", "in_dispute", "In dispute")
    assert lines == ["another part of the deal: In dispute"]


def test_a_closed_window_offers_no_dispute():
    for as_of in (END, "2026-12-01T00:00:00Z", None):
        assert _lines(pt.DELIVERED, "waiting", "other_not_met", window_end=END, as_of=as_of) == [
            "The seller said delivery was not met"]


@pytest.mark.parametrize("kind,said", [("ruled", "ruled"), ("ruled_provisional", "provisionally ruled")])
def test_a_ruling_against_no_one_side_names_none(kind, said):
    ruling = {"against": None, "value": "not_met"}
    assert _lines(pt.DELIVERED, "ruled", kind, "Ruled", ruling=ruling) == [f"delivery: {said} not met"]


def test_a_recorded_payment_beside_a_said_term_reads_only_that_it_is_recorded():
    rep = {"rows": [{"id": pt.PAID, "status": "waiting"}, {"id": pt.DELIVERED, "status": "waiting", "value": "not_met"}]}
    shown = {pt.PAID: {"shown": "payment_recorded", "words": "Payment recorded"},
             pt.DELIVERED: {"shown": "other_not_met", "words": "Other side said not met"}}
    assert receipt.row_lines(rep, shown, real=True) == [
        "payment: Payment recorded", "The seller said delivery was not met"]


@pytest.mark.parametrize("answer", [
    {"result": {"kind": "failed"}, "model": None, "rows": []},
    {"result": {"kind": "checked"}, "model": None, "rows": []},
    {"result": {"kind": "checked"}, "model": {}, "rows": []},
])
def test_an_answer_that_checked_nothing_is_no_receipt(monkeypatch, tmp_path, answer):
    class Copy:
        def bundle(self, deal_id, wait):
            return tmp_path / "bundle.json"

        def verify(self, bundle, report_on_fail):
            return {}

        def write(self, name, value):
            return tmp_path / name

    monkeypatch.setattr(receipt.feeds, "viewer_says", lambda *args, **kwargs: json.dumps(answer))
    with pytest.raises(receipt.ReceiptError):
        receipt.shown_rows(Copy(), "d-1")


def test_a_dispute_offer_two_terms_share_is_said_once_after_them():
    rows = [{"id": row, "status": "agreed", "window_end": "2026-12-30T17:09:58Z"} for row in (pt.PAID, pt.DELIVERED)]
    shown = {row["id"]: {"shown": "agreed_so_far", "words": "Both say the same so far"} for row in rows}
    lines = receipt.row_lines({"rows": rows, "as_of": AS_OF.replace("2026-11", "2026-12")}, shown, real=True)
    offer = [line for line in lines if "dispute until" in line]
    assert len(lines) == 3 and offer == [lines[-1]] and all(line.endswith("Both say the same so far") for line in lines[:2])
