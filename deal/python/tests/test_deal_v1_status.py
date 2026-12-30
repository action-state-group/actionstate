# SPDX-License-Identifier: Apache-2.0
"""x-deal-v1 status values (evidencebook#461 PR 6d-2), held to Go by
testdata/deal-v1/status, which Go's TestStatusVectors writes."""
from __future__ import annotations

import json
from pathlib import Path

import pytest
from agent_action_capsule.canonical import jcs

from actionstate_deal import row_status
from actionstate_deal.v1 import status

VECTORS = Path(__file__).resolve().parents[3] / "testdata" / "deal-v1" / "status" / "vectors.json"
CASES = json.loads(VECTORS.read_text())["cases"]


@pytest.mark.parametrize("case", CASES, ids=[c["name"] for c in CASES])
def test_status_vectors(case):
    v = status.build_status(case["books"])
    assert jcs(v) == jcs(case["status"])
    stamps = {int(k): t for k, t in (case.get("stamps") or {}).items()}
    # The same rows from the value as built and as read from its wire form.
    for value in (v, case["status"]):
        inputs = {row["id"]: status.resolve_row(row, case["at"], stamps) for row in value["rows"]}
        assert {k: row_status.compute(i).status for k, i in inputs.items()} == case["rows"]
        stands = {}
        for k, i in inputs.items():
            r = next((r for r in i.get("rulings", []) if r["final"] and r["time"] is not None), None)
            if r is not None:
                stands[k] = r["value"] + "@" + r["time"]
        assert stands == case.get("stands", {})


REPORTS = json.loads((VECTORS.parent.parent / "report" / "vectors.json").read_text())["cases"]


@pytest.mark.parametrize("case", REPORTS, ids=[c["name"] for c in REPORTS])
def test_report_vectors(case):
    from actionstate_deal.v1 import report

    got = report.build_report(case["books"], case["copy"])
    assert jcs(got) == jcs(case["report"])


# -- refusals and edges ----------------------------------------------------------------

import copy as _copy

from actionstate_deal import v1

BASE = CASES[0]["books"]
REPORT = REPORTS[0]


def books(**change):
    b = _copy.deepcopy(BASE)
    b.update(change)
    return b


@pytest.mark.parametrize("change, detail", [
    ({"own": []}, "the holder's book is empty"),
    ({"offer": None}, "a record has an x-deal-v1 block and a body"),
    ({"proof_held": "yes"}, "cannot unmarshal string into a Go value of type bool"),
    ({"payments": {"no_such_row": {"check": "pass"}}}, "which the terms do not have"),
])
def test_build_status_refuses(change, detail):
    with pytest.raises(v1.StatusError) as exc:
        v1.build_status(books(**change))
    assert detail in str(exc.value)


def test_the_offer_must_be_a_propose():
    with pytest.raises(v1.StatusError) as exc:
        v1.build_status(books(offer=BASE["own"][0]["record"]))
    assert str(exc.value) == "xdealv1: status: the offer is a agree record"


@pytest.mark.parametrize("t, want", [
    (None, None), ("", None), ("2026-11-01T00:00:00Z", "2026-11-01T00:00:00Z"), ({"stamp": 3}, {"stamp": 3}),
])
def test_status_time(t, want):
    assert v1.status_time(t) == want


@pytest.mark.parametrize("t", [{"stamp": 0}, {"stamp": "1"}, {"stamp": 1, "x": 2}, 5, [], {"stamp": True}])
def test_status_time_refuses(t):
    with pytest.raises(v1.StatusError):
        v1.status_time(t)


@pytest.mark.parametrize("owed, want", [
    ({"amount_minor": 6000, "currency": "USD"}, {"value": "6000", "assetCode": "USD", "assetScale": 2}),
    ({"amount_minor": 6000, "currency": "XXX"}, None),
    ({"amount_minor": -1, "currency": "USD"}, None),
    ({"amount_minor": 6000, "Currency": "USD"}, None),
    ({"amount_minor": 6000, "currency": "USD", "x": 1}, None),
    ({"amount_minor": None, "currency": "USD"}, None),
])
def test_owed_amount(owed, want):
    assert v1.owed_amount(owed) == want


@pytest.mark.parametrize("change, detail", [
    ({"audience": "other"}, 'audience "other" is not a copy audience'),
    ({"nonce": "AB"}, "the nonce must be 64 lowercase hex"),
    ({"audience": "adjudicator", "referee": ""}, "names the referee it is handed to"),
    ({"referee": "Lamp Court"}, "only an adjudicator's copy names a referee"),
    ({"as_of": "2026-11-01T12:00:00+01:00"}, "is not RFC 3339 UTC to the second"),
    ({"as_of": "2026-10-01T00:00:00Z"}, "after as_of 2026-10-01T00:00:00Z"),
])
def test_build_report_refuses(change, detail):
    c = dict(REPORT["copy"])
    c.update(change)
    with pytest.raises(v1.StatusError) as exc:
        v1.build_report(REPORT["books"], c)
    assert detail in str(exc.value)


@pytest.mark.parametrize("over, detail", [
    ([], "does not begin with the offer's digest"),
    (["0" * 64], "does not begin with the offer's digest"),
    (None, "which the books given do not hold"),
])
def test_build_report_refuses_payment_legs_not_held(over, detail):
    """Go's TestBuildReportPaymentLegs: a payment result that does not begin
    with the offer's digest, or names a record the books do not hold."""
    case = next(c for c in REPORTS if c["name"] == "appendix-a-payee-leg-unstated")
    books = _copy.deepcopy(case["books"])
    res = books["Books"]["payments"]["paid_as_agreed"]
    res["checked_over"] = res["checked_over"] + ["e" * 64] if over is None else over
    with pytest.raises(v1.StatusError) as exc:
        v1.build_report(books, case["copy"])
    assert detail in str(exc.value)


def test_report_payload_is_the_reports_jcs():
    r = v1.build_report(REPORT["books"], REPORT["copy"])
    assert v1.report_payload(r) == jcs(REPORT["report"])


# -- books read as Go's json.Unmarshal reads them (#549 review r1) ---------------------
# Each outcome below is Go's, from the deal-v1 runner on the same input.

ROW = BASE["offer"]["body"]["terms_rows"]["rows"][0]["id"]


@pytest.mark.parametrize("change", [
    {"payments": {ROW: {"reason": 7}}},
    {"payments": {ROW: {"excluded": "abc"}}},
    {"payments": {ROW: {"settlement": 5}}},
    {"rulings_unnamed": 1 << 63},
    {"case_book": [{"record_id": "x", "record": None}]},
    {"own": "x"},
])
def test_build_status_refuses_what_go_s_decode_refuses(change):
    with pytest.raises(v1.StatusError):
        v1.build_status(books(**change))


@pytest.mark.parametrize("change", [
    {"payments": {ROW: None}},
    {"case_book": (BASE.get("case_book") or []) + [{"record_id": "x"}]},
    {"conflicting_final_rulings": [None]},
])
def test_build_status_takes_what_go_s_decode_takes(change):
    assert v1.build_status(books(**change)) == v1.build_status(books())


def test_a_null_bool_is_its_zero_value():
    assert v1.build_status(books(proof_held=None)) == v1.build_status(books(proof_held=False))


def test_status_books_match_members_in_any_case():
    assert v1.build_status({k.upper(): v for k, v in BASE.items()}) == v1.build_status(BASE)


def test_a_report_s_books_and_copy_are_read_as_go_reads_them():
    rb = _copy.deepcopy(REPORT["books"])
    rb["Stamps"] = {"999": None}
    assert v1.build_report(rb, REPORT["copy"]) == v1.build_report(REPORT["books"], REPORT["copy"])
    rb = _copy.deepcopy(REPORT["books"])
    rb["own"] = rb.pop("Own")
    assert v1.build_report(rb, REPORT["copy"]) == v1.build_report(REPORT["books"], REPORT["copy"])
    rb = _copy.deepcopy(REPORT["books"])
    rb["Counterpart"] = {"counted": "bad"}
    adj = dict(REPORT["copy"], audience="adjudicator", referee="Lamp Court")
    with pytest.raises(v1.StatusError):
        v1.build_report(rb, adj)
    rb["Counterpart"] = None
    rb["Stamps"] = {"x": "2026-11-01T00:00:00Z"}
    with pytest.raises(v1.StatusError):
        v1.build_report(rb, REPORT["copy"])


@pytest.mark.parametrize("change", [{"audience": 5}, {"nonce": 5}, {"as_of": 5}, {"referee": 5}, {"text": []},
                                    {"text": "x"}])
def test_a_copy_member_of_another_type_is_refused(change):
    with pytest.raises(v1.StatusError):
        v1.build_report(REPORT["books"], dict(REPORT["copy"], **change))


def test_a_copy_s_text_is_the_report_s_text():
    got = v1.build_report(REPORT["books"], dict(REPORT["copy"], text={"line": "x"}))
    assert got["report"] == {"line": "x"}


def test_row_inputs_reads_the_books_checks():
    b = {k: BASE[k] for k in ("offer", "own", "counterpart", "case_book") if k in BASE}
    for k in ("own", "counterpart", "case_book"):
        b[k] = [{"record": r["record"], "record_id": r["record_id"],
                 "time": r["time"] if isinstance(r.get("time"), str) else None} for r in b.get(k) or []]
    recomputed = [r["id"] for r in BASE["offer"]["body"]["terms_rows"]["rows"] if r.get("recomputed")]
    assert recomputed
    ins = v1.row_inputs(dict(b, checks={recomputed[0]: "fail"}), "2026-11-26T12:00:00Z")
    assert [i.get("check") for i in ins if i["row"]["id"] == recomputed[0]] == ["fail"]
    with pytest.raises(v1.StatusError):
        v1.row_inputs(dict(b, checks={"no_such_row": "fail"}), "2026-11-26T12:00:00Z")


# -- a later member decodes into what an earlier one left (#549 review r2) -------------
# Each outcome below is Go's, from the deal-v1 runner on the same input.


def test_a_later_spelling_of_a_pointer_merges_into_it():
    rb = _copy.deepcopy(REPORT["books"])
    rb["Fact"] = {"current": True}
    rb["fact"] = {}
    assert v1.build_report(rb, REPORT["copy"])["status_fact"] == {"current": True}


def test_a_later_null_books_keeps_the_books():
    rb = _copy.deepcopy(REPORT["books"])
    rb["books"] = None
    assert v1.build_report(rb, REPORT["copy"]) == v1.build_report(REPORT["books"], REPORT["copy"])


def test_a_later_null_stamp_clears_it():
    with pytest.raises(v1.StatusError):
        v1.status_time({"stamp": 1, "STAMP": None})
    assert v1.status_time({"STAMP": None, "stamp": 2}) == {"stamp": 2}


def test_text_entries_merge_across_spellings():
    got = v1.build_report(REPORT["books"], dict(REPORT["copy"], text={"a": 1}, TEXT={"b": 2}))
    assert got["report"] == {"a": 1, "b": 2}


@pytest.mark.parametrize("settlement", [{"terms": 7}, {"payment_state": 1}, {"differs": "x"}, {"iso20022": []}, 5])
def test_a_settlement_of_another_type_is_refused(settlement):
    with pytest.raises(v1.StatusError):
        v1.build_status(books(payments={ROW: {"settlement": settlement}}))


def test_a_settlement_of_its_types_is_taken():
    s = {"terms": "t", "payment_state": None, "differs": ["a"], "iso20022": {"x": "y"}, "delivery_state": "d"}
    assert v1.build_status(books(payments={ROW: {"settlement": s}}))["rows"]


def test_an_unknown_member_is_ignored_wherever_it_is():
    # Go ignores a member StatusBooks has no field for (#549 review r3).
    b = books()
    b["\x00decoded"] = True
    assert v1.build_status(b) == v1.build_status(books())
    rb = _copy.deepcopy(REPORT["books"])
    rb["Books"]["\x00decoded"] = True
    assert v1.build_report(rb, REPORT["copy"]) == v1.build_report(REPORT["books"], REPORT["copy"])


@pytest.mark.parametrize("later, kept", [
    (["unused"], True),   # 2, then 1, then 2: Go's slice kept the second element
    ([], False),          # an empty array is a new slice
    (None, False),        # a null sets it to nil
])
def test_a_list_keeps_what_an_earlier_spelling_decoded(later, kept):
    # Go's answers, from the deal-v1 runner on the same books (#549 review r3).
    b = books()
    b.pop("conflicting_final_rulings", None)
    b["conflicting_final_rulings"] = ["unused", ROW]
    b["CONFLICTING_FINAL_RULINGS"] = later
    b["Conflicting_Final_Rulings"] = [None, None]
    flags = [r["input"].get("conflicting_final_rulings", False) for r in v1.build_status(b)["rows"]]
    assert flags[0] is kept


def test_returns_as_of_pairs_only_held_records():
    # Go's TestReturnsAsOfPairsOnlyHeldRecords: two receipts name return A, the first dated
    # after T and the second untimed; as of T, A pairs with the second, and a return none of
    # whose records exist is no result (standard-history §15.2).
    at = "2026-11-20T00:00:00Z"

    def held(t):
        return not isinstance(t, str) or t <= at

    a = {"condition": "used", "time": "2026-11-10T00:00:00Z", "index": 3}
    r1 = {"condition": "used", "time": "2026-11-25T00:00:00Z", "index": 4, "answers": 3}
    r2 = {"condition": "unused", "time": None, "index": 5, "answers": 3}
    b = {"condition": "unused", "time": "2026-11-26T00:00:00Z", "index": 6}
    returns = [{"buyer": a, "seller": r1}, {"buyer": b}, {"seller": r2}]
    want = [{"buyer": a, "seller": r2}]
    assert v1.returns_as_of(returns, "buyer", held) == want
    assert v1.returns_as_of(returns, "seller", held) == want
    assert v1.returns_as_of([], "buyer", held) == []


def test_returns_as_of_with_every_record_held_is_the_status_values():
    # Read again with every record held, returns_as_of gives each case's returns.
    for case in json.loads(VECTORS.read_text())["cases"]:
        returns = case["status"].get("returns", [])
        role = case["status"]["role"]
        assert v1.returns_as_of(returns, role, lambda t: True) == returns, case["name"]


def test_returns_follow_the_holders_book():
    """The two seller's-card examples of the ruling on standard-history §15.2's order (Go
    TestReturnsFollowTheHoldersBook)."""
    def side(cond, day, index, answers=None):
        s = {"condition": cond, "time": f"2026-11-{day}T09:00:00Z", "index": index}
        if answers is not None:
            s["answers"] = answers
        return s

    def every(_):
        return True

    a, b = side("used", 10, 0), side("used", 11, 1)
    r1, r2 = side("used", 12, 0, 0), side("unused", 13, 1)
    returns = [{"buyer": a, "seller": r1}, {"buyer": b}, {"seller": r2}]
    assert status.returns_as_of(returns, "seller", every) == [{"buyer": a, "seller": r1}, {"seller": r2}, {"buyer": b}]
    assert status.returns_as_of(returns, "buyer", every) == [{"buyer": a, "seller": r1}, {"buyer": b}, {"seller": r2}]

    rb, ra = side("used", 12, 0, 1), side("used", 13, 1, 0)
    crossed = [{"buyer": a, "seller": ra}, {"buyer": b, "seller": rb}]
    assert status.returns_as_of(crossed, "seller", every) == [{"buyer": b, "seller": rb}, {"buyer": a, "seller": ra}]
    assert status.returns_as_of(crossed, "buyer", every) == [{"buyer": a, "seller": ra}, {"buyer": b, "seller": rb}]


def test_report_carries_the_conflict_member_and_leaves_out_an_empty_agreement():
    import copy

    from actionstate_deal.v1 import report

    case = next(c for c in REPORTS if c["books"]["Counterpart"] is not None)
    books = copy.deepcopy(case["books"])
    other = {"log_id": "deal/ffffffffffffffffffffffffffffffff", "record_id": "b" * 64}
    books["Counterpart"]["conflict"] = {"basis": "first_received", "agreement": "a" * 64, "others": [other]}
    cp = report.build_report(books, case["copy"])["rests_on"]["counterparty"]
    assert cp["conflict"] == {"basis": "first_received", "agreement": "a" * 64, "others": [other]}
    # nothing counted: the agreement member is left out, as Go's omitempty does
    books["Counterpart"]["conflict"]["agreement"] = ""
    cp = report.build_report(books, case["copy"])["rests_on"]["counterparty"]
    assert "agreement" not in cp["conflict"]
    # no conflict: the member is not written
    assert "conflict" not in report.build_report(case["books"], case["copy"])["rests_on"]["counterparty"]


def test_status_version_three_carries_forums_and_answers():
    """Version 3 (SH 17): the agreement's forum classes, and per dispute the times of
    the valid answers; the shared ``answers`` vector holds Go, Rust and Python to the
    same bytes, so here only the pieces."""
    assert status.STATUS_VERSION == 4
    case = next(c for c in CASES if c["name"] == "answers")
    v = status.build_status(case["books"])
    assert v["v"] == 4
    assert v["forums"] == ["auto"]
    dispute_rows = [r for r in v["rows"] if r["input"].get("disputes")]
    assert len(dispute_rows) == 1
    first, second = dispute_rows[0]["input"]["disputes"]
    assert first["answers"] == ["2026-11-12T10:00:00Z"], "only the other side's valid answer, by digest"
    assert second["answers"] == [None, {"stamp": 14}]
    base = next(c for c in CASES if c["name"] == "appendix-a")
    assert all("answers" not in d for r in base["status"]["rows"] for d in r["input"].get("disputes", []))


@pytest.mark.parametrize("forums,want", [
    (None, []), ([], []),
    (["rail:x", "auto:twin", "auto:other", "external:y"], ["auto", "external", "rail"]),
])
def test_forum_classes(forums, want):
    assert status._forum_classes(forums) == want


@pytest.mark.parametrize("stamped, want", [(False, "not_met"), (True, "not_met")])
def test_report_does_not_apply_a_replacement(stamped, want):
    from actionstate_deal.v1 import report

    books = _copy.deepcopy(next(c for c in CASES if c["name"] == "decisions")["books"])
    if stamped:
        for r in books["case_book"]:
            if r["record"]["x-deal-v1"]["record_type"] == "challenge_decision" and r["record"]["body"]["outcome"] == "replaced":
                r["time"] = {"stamp": 15}
    rbooks = dict(REPORTS[0]["books"], Books=books,
                  Stamps={"12": "2026-11-22T10:00:00Z", "13": "2026-11-24T09:00:00Z", "15": "2026-11-23T09:00:00Z"})
    got = report.build_report(rbooks, dict(REPORTS[0]["copy"], as_of="2026-11-26T12:00:00Z"))
    row = next(r for r in got["rows"] if r["id"] == "as_described")
    assert row["ruling"]["value"] == want


def test_unrecomputed_legs_left_out_are_those_of_the_vector():
    """With no payment row, a settle under other terms or stating no status is
    left out, and every other is kept (actionstate#3852)."""
    from actionstate_deal.v1.status_provider import other_terms_settles

    v = json.loads((VECTORS.parent.parent / "report" / "unrecomputed-legs.json").read_text())
    legs = [bytes.fromhex(leg) for leg in v["legs"]]
    assert other_terms_settles(bytes.fromhex(v["offer"]), legs, True) == v["other_terms"]


BAND_CASES = json.loads((VECTORS.parents[1] / "value-band" / "cases.json").read_text())["cases"]


@pytest.mark.parametrize("case", BAND_CASES, ids=[c["name"] for c in BAND_CASES])
def test_value_band_cases(case):
    """The shared value_band cases (actionstate#4384)."""
    assert status.value_band(case["terms"], case["rows"]) == case["value_band"]
