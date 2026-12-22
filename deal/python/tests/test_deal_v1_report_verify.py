# SPDX-License-Identifier: Apache-2.0
"""VerifyReport (evidencebook#554) held to Go: each case of
testdata/deal-v1/report-verify/vectors.json, which Go's
TestReportVerifyVectors writes, gives Go's signer, or Go's stage and the
fragment of Go's refusal."""
from __future__ import annotations

import json
from pathlib import Path

import pytest

from evidencebook_deal.check import StageError
from evidencebook_deal import v1

VECTORS = Path(__file__).resolve().parents[3] / "testdata" / "deal-v1" / "report-verify" / "vectors.json"
CASES = json.loads(VECTORS.read_text())["cases"]


@pytest.mark.parametrize("case", CASES, ids=[c["name"] for c in CASES])
def test_report_verify_vector(case):
    report, first = bytes.fromhex(case["report"]), bytes.fromhex(case["first"])
    want = case["want"]
    if "key_id" in want:
        got = v1.verify_report(report, first)
        assert got.key_id == want["key_id"]
        assert got.report["profile"] == v1.PROFILE
        return
    with pytest.raises(StageError) as exc:
        v1.verify_report(report, first)
    assert exc.value.stage == want["stage"]
    assert want.get("error", "") in str(exc.value)


def test_ruling_independence_is_absent_or_shared_operator():
    """evidencebook#1186: ruling.independence is the producer's finding; no
    other value, such as a positive "independent", passes."""
    from evidencebook_deal.v1.report_verify import _check_rulings

    def doc(ruling):
        return {"rows": [{"id": "paid_as_agreed", "ruling": ruling}]}

    _check_rulings(doc(None))
    _check_rulings(doc({"against": "seller"}))
    _check_rulings(doc({"against": "seller", "independence": "shared_operator"}))
    for bad in ("independent", "", "not independent (shared operator)", True):
        with pytest.raises(StageError):
            _check_rulings(doc({"against": "seller", "independence": bad}))


def test_ruling_challenge_by_is_a_utc_time_to_the_second():
    """evidencebook#2006: ruling.challenge_by, when present, is RFC 3339 UTC to
    the second with Z; the frozen port accepts it and never writes it."""
    from evidencebook_deal.v1.report_verify import _check_rulings

    # Year 0 is a time Go's calendar holds, so the report check reads it as Go does.
    for ok in ("2026-11-20T10:00:00Z", "0000-02-29T00:00:00Z"):
        _check_rulings({"rows": [{"id": "r", "ruling": {"against": None, "challenge_by": ok}}]})
    for bad in ("2026-11-20 10:00:00", "2026-11-20T10:00:00+00:00", "2026-11-20T10:00:00.5Z", "2026-02-30T10:00:00Z", "", 5):
        with pytest.raises(StageError):
            _check_rulings({"rows": [{"id": "r", "ruling": {"against": None, "challenge_by": bad}}]})


def test_ruling_finality_is_the_producers_finding_refused_only_where_impossible():
    """evidencebook#2593: ruling.finality, when present, is "final" or
    "provisional"; "final" only on a ruling marked final and, with a
    challenge_by, only after it. The port accepts it and, as it never writes
    challenge_by, writes final or provisional from the ruling's final mark."""
    from evidencebook_deal.v1.report_verify import _check_rulings

    def doc(ruling, as_of="2026-11-21T12:00:00Z"):
        status = "ruled" if ruling.get("final") else "in_dispute"
        return {"as_of": as_of, "rows": [{"id": "r", "status": status, "ruling": ruling}]}

    _check_rulings(doc({"against": None}))
    _check_rulings(doc({"against": None, "final": False, "digest": "a" * 64, "finality": "provisional"}))
    _check_rulings(doc({"against": None, "final": True, "finality": "final"}))
    _check_rulings(doc({"against": None, "final": True, "finality": "provisional", "challenge_by": "2026-11-22T00:00:00Z"}))
    _check_rulings(doc({"against": None, "final": True, "finality": "final", "challenge_by": "2026-11-20T10:00:00Z"}))
    for bad in ("Final", "", "open", 5, True, None):
        with pytest.raises(StageError):
            _check_rulings(doc({"against": None, "final": True, "finality": bad}))
    with pytest.raises(StageError):  # final on a ruling not marked final
        _check_rulings(doc({"against": None, "final": False, "digest": "a" * 64, "finality": "final"}))
    for by in ("2026-11-21T12:00:00Z", "2026-11-22T00:00:00Z"):  # at or before the deadline
        with pytest.raises(StageError):
            _check_rulings(doc({"against": None, "final": True, "finality": "final", "challenge_by": by}))


def test_the_producer_states_the_finality_the_card_would():
    """evidencebook#2593: the port gives Go's finality for the same books: the
    ruling's mark, its challenge_by and the held time of each challenge, never the
    mark alone."""
    import copy

    from evidencebook_deal.v1 import report

    path = VECTORS.parents[2] / "deal-v1" / "report" / "vectors.json"
    case = next(c for c in json.loads(path.read_text())["cases"] if c["name"] == "appendix-a-21-nov")

    def finality(by):
        books = copy.deepcopy(case["books"])
        ruling = next(r["record"]["body"] for r in books["Books"]["case_book"]
                      if r["record"]["body"].get("final") is True)
        if by is not None:
            ruling["challenge_by"] = by
        built = report.build_report(books, case["copy"])
        return next(row["ruling"] for row in built["rows"] if row["ruling"])["finality"]

    assert finality(None) == "final"
    assert finality("2026-11-20T10:00:00Z") == "final"  # window passed at as_of 2026-11-21T12:00:00Z
    assert finality("2026-11-22T00:00:00Z") == "provisional"  # window still open
    assert finality("2026-11-21T12:00:00Z") == "provisional"  # at the deadline itself


def test_the_producer_counts_a_challenge_by_the_time_it_was_held():
    """evidencebook#2593: a challenge counts by its held time (never a stated
    one): made in time before challenge_by it keeps the ruling provisional,
    held after it, or with no time, it does not."""
    import copy

    from evidencebook_deal.v1 import report
    from evidencebook_deal.v1.check import digest

    path = VECTORS.parents[2] / "deal-v1" / "report" / "vectors.json"
    case = next(c for c in json.loads(path.read_text())["cases"] if c["name"] == "appendix-a-21-nov")
    by = "2026-11-20T10:00:00Z"

    def finality(held):
        books = copy.deepcopy(case["books"])
        ruling = next(r for r in books["Books"]["case_book"] if r["record"]["body"].get("final") is True)
        ruling["record"]["body"]["challenge_by"] = by
        base = books["Books"]["own"][-1]
        rec = copy.deepcopy(base)
        blk = rec["record"]["x-deal-v1"]
        blk["seq"] = base["record"]["x-deal-v1"]["seq"] + 1
        blk["prev"] = {"type": "deal-record", "digest_alg": "SHA-256", "digest": digest(base["record"])}
        blk["record_type"] = "dispute"
        rec["record"]["body"] = {"kind": "challenge", "ruling": {"type": "deal-record", "digest_alg": "SHA-256", "digest": digest(ruling["record"])}}
        rec["record_id"] = "c" * 64
        rec["time"] = held
        books["Books"]["own"].append(rec)
        built = report.build_report(books, case["copy"])
        return next(row["ruling"] for row in built["rows"] if row["ruling"])["finality"]

    assert finality("2026-11-19T00:00:00Z") == "provisional"  # held before the deadline
    assert finality("2026-11-20T11:00:00Z") == "final"  # held after it
    assert finality(None) == "final"  # no held time: left out
