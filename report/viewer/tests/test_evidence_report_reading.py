# SPDX-License-Identifier: Apache-2.0
"""capsule-viewer#505: the evidence report page says, in words, what failed
and what that means for relying on the file.

Each test renders a frozen verifier result (``tests/testdata/evidence-report``)
or that result with one field changed, the way the page would receive it from
capsule-emit; nothing here re-checks a file.
"""
from __future__ import annotations

import dataclasses
import html
import json
from pathlib import Path

import pytest
from capsule_evidence.evidence_file import Check, EvidenceFileCheck
from evidence_report_helpers import frozen_check

from capsule_viewer.evidence_report import render_report_html

GOLDENS = Path(__file__).parent / "testdata" / "evidence-report"
CERT = "completeness_certificate_invalid"


def case(name: str) -> tuple[dict, EvidenceFileCheck]:
    path = GOLDENS / name
    return (
        json.loads((path / "bundle.json").read_text(encoding="utf-8")),
        frozen_check(json.loads((path / "check.json").read_text(encoding="utf-8"))),
    )


def directory() -> dict:
    return json.loads((GOLDENS / "witnessed" / "witnesses.json").read_text(encoding="utf-8"))


def with_checks(check: EvidenceFileCheck, **status: tuple[str, tuple[str, ...]]) -> EvidenceFileCheck:
    """``check`` with the named checks' status and findings replaced."""
    return dataclasses.replace(
        check,
        checks=[Check(c.name, *status[c.name]) if c.name in status else c for c in check.checks],
    )


def item(page: str, plain: str) -> str:
    """The What was checked row holding ``plain`` (the same sentence can also
    appear in What this means, above it)."""
    at = page.index(html.escape(plain), page.index("<h2>What was checked</h2>"))
    return page[page.rindex("<li", 0, at) : page.index("</li>", at)]


def meaning(page: str) -> str:
    start = page.index("<h2>What this means</h2>")
    return page[start : page.index("<h2>What was checked</h2>")]


def test_each_failing_row_says_in_words_what_failed_and_the_shared_code_comes_second():
    bundle, check = case("witnessed")
    page = render_report_html(bundle, check, source="f.json")
    for c in check.checks:
        if c.status != "fail":
            continue
        row = item(page, c.plain)
        why = row.index("Why: The file&#x27;s completeness certificate")
        code = row.index(f"Verifier code: {CERT}. The same problem fails 1 other check on this list.")
        assert why < code


def test_a_code_on_one_failing_check_is_not_called_shared():
    bundle, check = case("witnessed")
    check = with_checks(check, per_record_membership=("pass", ()))
    page = render_report_html(bundle, check)
    assert f"Verifier code: {CERT}.</div>" in page and "The same problem" not in page


def test_an_unknown_code_is_shown_as_given_with_no_sentence():
    bundle, check = case("witnessed")
    check = with_checks(check, interval_coverage=("fail", ("x_new_code",)), per_record_membership=("pass", ()))
    page = render_report_html(bundle, check)
    row = item(page, check.checks[4].plain)
    assert "Verifier code: x_new_code" in row and "Why:" not in row
    assert "Next step:</strong> Ask whoever gave you this file for a fresh copy" in page
    assert "Likely cause" not in page


def test_the_banner_says_no_record_is_at_fault_when_the_records_table_marks_none():
    bundle, check = case("witnessed")
    page = render_report_html(bundle, check)
    assert (
        "This file does not check. The failing items are marked under What was checked. "
        "No record in the Records table fails its own checks." in page
    )
    assert '<span class="mark fail">' not in page


def test_the_banner_points_at_the_records_table_when_it_marks_a_record():
    bundle, check = case("tampered-record")
    page = render_report_html(bundle, check)
    assert "The failing records are marked in the Records table." in page
    assert '<span class="mark fail">' in page
    assert "Do not rely on the records marked as failing in the Records table." in page


def test_a_failing_witness_receipt_alone_is_pointed_at_where_it_is_shown():
    """A failing receipt fails the file though it is outside ``checks``."""
    bundle, check = case("witnessed")
    check = dataclasses.replace(
        with_checks(check, interval_coverage=("pass", ()), per_record_membership=("pass", ())),
        witness=Check("witnesses", "fail"),
        witness_receipts=[{**check.witness_receipts[0], "status": "fail"}],
    )
    assert check.verdict == "INVALID"
    page = render_report_html(bundle, check)
    assert "The failing items are marked on the Witness receipts line." in page
    assert "under What was checked" not in page
    assert html.escape(Check("witnesses", "fail").plain) in meaning(page)
    assert "does not verify</strong> against this file&#x27;s signed checkpoint" in page


def test_the_witness_line_names_the_witness_and_says_what_it_attested():
    bundle, check = case("witnessed")
    page = render_report_html(bundle, check, witness_directory=directory())
    assert "test witness (witness.example): verified, under a key this verifier knows for that witness" in page
    assert (
        "A verified receipt shows that this file&#x27;s signed checkpoint was registered with that witness, so it "
        "existed by then. It says nothing about what the records say or about this file&#x27;s other checks."
    ) in page
    assert "vouches" not in page
    assert "shows no registration" not in page
    # Without a directory the host is all the page can name.
    assert "<dd>witness.example: verified" in render_report_html(bundle, check)


def test_a_witness_name_from_the_directory_is_escaped():
    bundle, check = case("witnessed")
    hostile = directory()
    hostile["witnesses"][0]["name"] = "<img src=x onerror=alert(1)>"
    page = render_report_html(bundle, check, witness_directory=hostile)
    assert "<img" not in page and "&lt;img src=x onerror=alert(1)&gt; (witness.example)" in page


def test_a_citation_check_at_depth_0_says_it_covers_nothing():
    bundle, check = case("witnessed")
    assert check.closure_depth == 0
    page = render_report_html(bundle, check)
    row = item(page, "Records can point to other records. This file does not promise to include them, so there is nothing to check here.")
    assert row.startswith('<li class="none">') and "<strong>Covers nothing.</strong>" in row
    assert html.escape(Check("graph_closure", "pass").plain) not in page
    assert (
        "Any record this file&#x27;s records point to. The file does not promise to include them."
        in page
    )
    assert "step(s)" not in page


@pytest.mark.parametrize("depth, words", [(1, "more than 1 step back"), (2, "more than 2 steps back")])
def test_a_citation_check_above_depth_0_reads_as_the_verifier_gave_it(depth, words):
    bundle, check = case("witnessed")
    page = render_report_html(bundle, dataclasses.replace(check, closure_depth=depth))
    assert item(page, Check("graph_closure", "pass").plain).startswith('<li class="pass">')
    assert words in page and "Covers nothing" not in page


def test_a_failing_file_says_what_still_holds_the_likely_cause_and_the_next_step():
    bundle, check = case("witnessed")
    block = meaning(render_report_html(bundle, check))
    assert "Still holds:</strong> Every record is intact" in block and "every signature checks" in block
    assert "So each record is as the holder of its signing key sealed it. It cannot show that the records are one " \
        "unbroken stretch of the log under the signed checkpoint; or that each record is proven to be in the log at " \
        "the position it claims." in block
    assert "Does not hold:</strong> The proof that these records are one unbroken stretch" in block
    assert "Likely cause:</strong> The file was changed after it was exported" in block
    assert "Next step:</strong> Ask whoever gave you this file for a fresh export" in block


def test_unsigned_records_with_a_failing_certificate_are_not_called_failing_records():
    bundle, check = case("witnessed")
    check = dataclasses.replace(
        with_checks(check, signatures=("withheld", ())),
        records=[dataclasses.replace(r, signature="unclaimed") for r in check.records],
    )
    block = meaning(render_report_html(bundle, check))
    assert html.escape(Check("signatures", "withheld").plain) in block
    assert "Do not rely on the records marked as failing" not in block
    # An id that recomputes is no sign of who made a record.
    assert "a record with no signature shows only that its content matches its id, not who made it" in block
    assert "So each record is as" not in block


def test_a_verifier_without_its_proof_library_sends_the_reader_to_one_with_it():
    bundle, check = case("witnessed")
    missing = ("completeness_verifier_unavailable",)
    check = with_checks(check, interval_coverage=("fail", missing), per_record_membership=("fail", missing))
    page = render_report_html(bundle, check)
    block = meaning(page)
    # Sherlock2 on PR 773: the words match a check that did not run, not a
    # file that was found bad, and never say the file may be fine.
    assert "This file could not be fully checked here." in page and "This file does not check" not in page
    assert "Not checked here:</strong>" in block and "Does not hold" not in block
    assert "may be fine" not in page
    assert "Why: This check did not run here: the verifier that drew this page is installed without" in page
    assert "this page cannot say whether the file&#x27;s records are in the log" in block
    assert "<code>pip install 'agent-action-capsule[bundle]'</code>" in block
    assert "fresh export" not in block


@pytest.mark.parametrize("name", ["whole-log", "unsigned-checkpoint", "not-a-bundle"])
def test_a_file_that_does_not_fail_or_is_not_a_bundle_has_no_meaning_block(name):
    bundle, check = case(name)
    assert check.ok or not check.kind_ok
    assert "What this means" not in render_report_html(bundle, check)


@pytest.mark.parametrize("statuses", [["withheld"], ["fail"], ["pass", "withheld"]])
def test_a_receipt_not_verified_is_not_read_as_a_registration(statuses):
    bundle, check = case("witnessed")
    receipt = check.witness_receipts[0]
    check = dataclasses.replace(
        check,
        witness=Check("witnesses", "fail" if "fail" in statuses else statuses[-1]),
        witness_receipts=[{**receipt, "status": st} for st in statuses],
    )
    page = render_report_html(bundle, check)
    assert "A verified receipt shows" in page
    assert "A receipt that was not checked or does not verify shows no registration." in page


def test_a_check_that_did_not_run_beside_a_real_failure_keeps_the_failing_banner():
    bundle, check = case("witnessed")
    check = with_checks(
        check,
        interval_coverage=("fail", ("completeness_verifier_unavailable",)),
        per_record_membership=("fail", (CERT,)),
    )
    page = render_report_html(bundle, check)
    assert "This file does not check." in page and "could not be fully checked" not in page
    assert "Does not hold:</strong>" in meaning(page)
