# SPDX-License-Identifier: Apache-2.0
"""The evidence report page, held to its frozen pages.

``tests/testdata/evidence-report/<case>/`` holds a bundle, the result
capsule-emit's ``check_evidence_file`` gave for it (frozen by ``freeze.py``
from capsule-emit 0.9.1), and ``page.html``, the page this module draws from
the two. The frozen result is rendered here, not re-checked, so these hold the
renderer whatever the verifier later says; ``test_evidence_report.py`` holds
the live check.

Until capsule-viewer#505 each ``page.html`` was the page capsule-emit's own
renderer drew (that version is in git history at 68438cd8), with one
departure (evidencebook#209). Since #505 the page is this package's own: it
says what a failing check's code means, what a failing file means for its
records, what a witness receipt attests, and that the citation check covers
nothing at depth 0, so the pages are re-frozen from this renderer. Regenerate
them after a deliberate page change with
  UPDATE_GOLDENS=1 .venv/bin/pytest tests/test_evidence_report_golden.py
and review the diff.
"""
from __future__ import annotations

import dataclasses
import json
import os
from pathlib import Path

import pytest
from capsule_evidence.evidence_file import EvidenceFileCheck
from evidence_report_helpers import frozen_check

from capsule_viewer import evidence_report

GOLDENS = Path(__file__).parent / "testdata" / "evidence-report"
CASES = sorted(p.name for p in GOLDENS.iterdir() if p.is_dir())
SOURCE = "f.json"
UPDATE = os.environ.get("UPDATE_GOLDENS") == "1"


def load(case: str) -> tuple[dict, EvidenceFileCheck, dict | None]:
    path = GOLDENS / case
    witnesses = path / "witnesses.json"
    return (
        json.loads((path / "bundle.json").read_text(encoding="utf-8")),
        frozen_check(json.loads((path / "check.json").read_text(encoding="utf-8"))),
        json.loads(witnesses.read_text(encoding="utf-8")) if witnesses.exists() else None,
    )


def test_every_verdict_and_shape_is_frozen():
    verdicts = {load(case)[1].verdict for case in CASES}
    assert verdicts == {"VALID", "INCOMPLETE", "INVALID"}
    assert {"no-digest", "not-a-bundle", "witnessed", "altered-result", "hostile-record"} <= set(CASES)


@pytest.mark.parametrize("case", CASES)
def test_the_page_is_the_frozen_page(case):
    bundle, check, witnesses = load(case)
    if check.kind_ok and check.bundle_digest is None:
        # No digest to bind a result handed in from outside: the page is drawn
        # anyway by check_and_render, which checks this very object.
        with pytest.raises(evidence_report.BundleMismatch):
            evidence_report.render_report_html(bundle, check, source=SOURCE)
        page = evidence_report._page(bundle, check, SOURCE, witnesses)
    else:
        page = evidence_report.render_report_html(bundle, check, source=SOURCE, witness_directory=witnesses)
    golden = GOLDENS / case / "page.html"
    if UPDATE:
        golden.write_text(page, encoding="utf-8")
    assert page == golden.read_text(encoding="utf-8")


@pytest.mark.parametrize("case", CASES)
def test_prose_breaks_between_words(case):
    """A phone wraps a sentence between words; only a token too long for the line is cut."""
    page = (GOLDENS / case / "page.html").read_text(encoding="utf-8")
    assert "word-break:break-all" not in page
    assert "dd{margin:0;overflow-wrap:anywhere}" in page


_CONFIRMED = "In short: every record here is signed and unchanged since it was signed."
_UNCONFIRMED = "In short: not everything in this file could be confirmed; the marks above show what was."


@pytest.mark.parametrize("case", CASES)
def test_the_last_line_says_signed_and_unchanged_only_when_both_checks_passed(case):
    result = frozen_check(json.loads((GOLDENS / case / "check.json").read_text(encoding="utf-8")))
    page = (GOLDENS / case / "page.html").read_text(encoding="utf-8")
    passed = {c.name for c in result.checks if c.status == "pass"}
    confirmed = result.ok and {"records", "signatures"} <= passed
    assert (_CONFIRMED in page) == confirmed
    assert (_UNCONFIRMED in page) == (not confirmed)


@pytest.mark.parametrize("change", ["unclaimed", "missing", "repeated"])
def test_the_last_line_needs_every_record_signed(change):
    bundle, check, witnesses = load("whole-log")
    records = list(check.records)
    records = {
        "missing": records[:-1],
        "unclaimed": [*records[:-1], dataclasses.replace(records[-1], signature="unclaimed")],
        "repeated": [*records[:-1], records[0]],
    }[change]
    page = evidence_report._page(bundle, dataclasses.replace(check, records=type(check.records)(records)), SOURCE, witnesses)
    assert _UNCONFIRMED in page and _CONFIRMED not in page


def test_every_record_is_said_signed_only_when_every_signature_checks():
    # the same key id on a record is not a signature that checked (actionstate#3993's review)
    bundle, check, _ = load("tampered-record")
    assert check.signer_matches_checkpoint and any(r.signature != "authored" for r in check.records)
    page = evidence_report.render_report_html(bundle, check, source=SOURCE)
    assert "signed the checkpoint and every record" not in page and "not every record is confirmed as signed by this key" in page
