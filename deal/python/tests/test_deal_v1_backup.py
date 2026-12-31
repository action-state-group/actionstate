# SPDX-License-Identifier: Apache-2.0
"""With a backup adjudicator named no ruling is known to count
(actionstate#4452), as Go does it: rows, remedies and disputes read as with no
ruling, the report still shows the ruling with its own mark, and VerifyReport
takes testdata/deal-v1/report-verify/backup.json as Go's
TestReportVerifyBackupVectors writes it."""
from __future__ import annotations

import copy
import json
from pathlib import Path

import pytest

from actionstate_deal import v1
from actionstate_deal.check import StageError
from actionstate_deal.v1 import report, status
from actionstate_deal.v1.check import digest

DATA = Path(__file__).resolve().parents[3] / "testdata" / "deal-v1"
CASES = json.loads((DATA / "report-verify" / "backup.json").read_text())["cases"]
CASE = next(c for c in json.loads((DATA / "report" / "vectors.json").read_text())["cases"]
            if c["name"] == "appendix-a-21-nov")
STATEMENT = {"operator": "o", "ties": "none", "fee_payer": "buyer", "record_url": "u"}


@pytest.mark.parametrize("case", CASES, ids=[c["name"] for c in CASES])
def test_report_verify_backup_vector(case):
    args = bytes.fromhex(case["report"]), bytes.fromhex(case["first"])
    want = case["want"]
    if "key_id" in want:
        assert v1.verify_report(*args).key_id == want["key_id"]
        return
    with pytest.raises(StageError) as exc:
        v1.verify_report(*args)
    assert exc.value.stage == want["stage"]
    assert want["error"] in str(exc.value)


def named_books(withdrawn: bool = False, ruled: bool = True) -> dict:
    """Appendix A's buyer with a backup named, its ruling's challenge_by passed."""
    books = copy.deepcopy(CASE["books"])
    b = books["Books"]
    backup = dict(b["own"][0]["record"]["body"]["adjudicator"], key_id="b" * 64)
    referees = {"backup_adjudicator": backup, "adjudicator_statement": STATEMENT,
                "backup_adjudicator_statement": STATEMENT}
    b["offer"]["body"].update(referees)
    for book in (b["own"], b["counterpart"]):
        book[0]["record"]["body"].update(referees)
        book[0]["record"]["body"]["offer"]["digest"] = digest(b["offer"])
    for r in b["case_book"]:
        if r["record"]["body"].get("final") is True:
            r["record"]["body"]["challenge_by"] = "2026-11-20T10:00:00Z"
    if withdrawn:
        for book in (b["own"], b["counterpart"]):
            found = next((r for r in book if r["record"]["x-deal-v1"]["record_type"] == "dispute"
                          and r["record"]["body"]["kind"] == "dispute"), None)
            if found is None:
                continue
            rec = copy.deepcopy(found)
            blk = rec["record"]["x-deal-v1"]
            blk["seq"] = book[-1]["record"]["x-deal-v1"]["seq"] + 1
            blk["prev"] = {"type": "deal-record", "digest_alg": "SHA-256", "digest": digest(book[-1]["record"])}
            rec["record"]["body"] = {"kind": "withdrawal", "row": found["record"]["body"]["row"]}
            rec["record_id"], rec["time"] = "d" * 64, "2026-11-21T10:00:00Z"
            book.append(rec)
    if not ruled:
        b["case_book"] = []
    b["conflicting_final_rulings"] = ["as_described"]
    return books


def row_of(built: dict) -> dict:
    return next(r for r in built["rows"] if r["id"] == "as_described")


@pytest.mark.parametrize("withdrawn", (False, True))
def test_a_ruling_with_a_backup_named_does_not_count(withdrawn):
    built = report.build_report(named_books(withdrawn), CASE["copy"])
    plain = report.build_report(named_books(withdrawn, ruled=False), CASE["copy"])
    row, unruled = row_of(built), row_of(plain)
    assert (row["status"] == "in_dispute") is not withdrawn
    for member in ("status", "value", "remedy"):
        assert row[member] == unruled[member]
    assert built["settled"] == plain["settled"]
    assert built["disputes"] == plain["disputes"]
    assert [d["outcome"] for d in built["disputes"]] == ["withdrawn" if withdrawn else "open"]
    ruling = row["ruling"]
    # This port writes no challenge_by member; the deadline, passed, is still read.
    assert (ruling["final"], ruling["finality"]) == (True, "provisional")


def test_a_stepped_in_ruling_with_no_backup_is_no_ruling():
    books = copy.deepcopy(CASE["books"])
    for r in books["Books"]["case_book"]:
        if r["record"]["x-deal-v1"]["record_type"] == "ruling":
            r["record"]["body"]["stepped_in"] = "refusal"
    unruled = copy.deepcopy(books)
    unruled["Books"]["case_book"] = []
    row, plain = row_of(report.build_report(books, CASE["copy"])), row_of(report.build_report(unruled, CASE["copy"]))
    assert row["status"] == plain["status"] != "ruled"
    assert row["value"] == plain["value"]
    assert row["ruling"] is None
    value = status.build_status(books["Books"])
    assert all(r["ruling_against"] is None and not r["input"].get("rulings") for r in value["rows"])


def test_the_status_value_counts_no_ruling_with_a_backup_named():
    """The Standard History derivation recomputes from these inputs."""
    value = status.build_status(named_books()["Books"])
    for row in value["rows"]:
        assert not row["input"].get("conflicting_final_rulings")
        assert row["ruling_against"] is None
        assert all(r["final"] is False for r in row["input"].get("rulings", []))
    assert [d["outcome"] for d in value["disputes"]] == ["open"]


def not_reached(books: dict) -> dict:
    """books with the as_described row hanging on a record no book marks."""
    b = books["Books"]
    terms = b["offer"]["body"]["terms_rows"]
    next(r for r in terms["rows"] if r["id"] == "as_described")["due"] = {"after": "never"}
    terms.setdefault("named", {})["never"] = {"side": "seller", "latest": "2026-11-02T00:00:00Z"}
    for book in (b["own"], b["counterpart"]):
        book[0]["record"]["body"]["offer"]["digest"] = digest(b["offer"])
    return books


def test_a_ruling_shows_on_a_row_not_reached_only_with_a_backup_named():
    plain = row_of(report.build_report(not_reached(copy.deepcopy(CASE["books"])), CASE["copy"]))
    assert (plain["status"], plain["ruling"]) == ("not_reached", None)
    row = row_of(report.build_report(not_reached(named_books()), CASE["copy"]))
    assert (row["status"], row["remedy"]) == ("not_reached", None)
    assert (row["ruling"]["final"], row["ruling"]["finality"]) == (True, "provisional")
