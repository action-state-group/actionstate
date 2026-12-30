# SPDX-License-Identifier: Apache-2.0
"""A producer-selected receipt bundle (a Mesh payer's deal, cut from one shared
ledger; its report is sealed for the owner (keep)): its verified rows are shown with a notice that the selection cannot be
checked to be complete, and the page never reads as verified overall."""
from __future__ import annotations

from receipt_helpers import PACK, PACK_SHA, load, render, snapshot, visible_text

from capsule_viewer.receipt import receipt_page
from capsule_viewer.shell import INCOMPLETE_SELECTION
from capsule_viewer.verifier_report import context_from_capsulectl


def test_the_selected_receipt_shows_its_rows_and_says_the_selection_is_unchecked():
    html = render("mesh-payer-selected", audience="keep")
    text = visible_text(html)
    assert INCOMPLETE_SELECTION in text
    assert "This bundle did not verify" not in text
    assert "Incomplete" in text
    # Nothing before the notice (the banner) reads as verified.
    assert "Verified" not in text.split(INCOMPLETE_SELECTION)[0]
    records = snapshot(html)
    shown = [r for r in records.values() if r["disclosure"] == "disclosed"]
    # The deal's steps; its report is the sealed text above them.
    assert [r["facts"]["record_type"] for r in shown] == ["baseline", "outcome", "close"]
    # What the report cites and the bundle does not carry (the exchange record,
    # the settlement legs) is "not present", never shown.
    assert all(r["disclosure"] in ("disclosed", "not_present") for r in records.values())


def test_an_older_logs_receipt_says_so_too():
    """The verifier names the earlier form of the checkpoint beside the selection; the notice stays."""
    bundle, output = load("mesh-payer-selected")
    output["interval_coverage"]["findings"].append("checkpoint_earlier_form")
    context, assurance = context_from_capsulectl(bundle, output)
    html = receipt_page(context, assurance, PACK, PACK_SHA, audience="keep")
    assert INCOMPLETE_SELECTION in visible_text(html)


def test_a_complete_bundle_carries_no_such_notice():
    assert INCOMPLETE_SELECTION not in visible_text(render("keep"))
