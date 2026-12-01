# SPDX-License-Identifier: Apache-2.0
"""The RUNBOOK's steps that Steven's hand run of 2026-11-26 found missing or wrong, held to the code's own words, so
the walkthrough and Maya's tools cannot drift apart (evidencebook-skills#411, #412, #413, #414)."""
from __future__ import annotations

import re
from pathlib import Path

import screens

RUNBOOK = (Path(__file__).resolve().parents[1] / "RUNBOOK.md").read_text()


def _run(n: int) -> str:
    """Run ``n`` of "The steps": its section, up to the next heading."""
    m = re.search(rf"^### Run {n}\. .*?(?=^### |^## |\Z)", RUNBOOK, re.M | re.S)
    assert m, f"no Run {n}"
    return m.group(0)


def test_maya_opens_her_kestrel_receipt_after_the_ruling_before_ordering_again():
    """#411: after the adjudicator's not-met ruling (Run 10) and its entry (Run 11), Maya opens her receipt as a page
    while her latest deal is Kestrel's, so the seal shows; then the second order."""
    assert "Show the ruling." in _run(10) and "against Kestrel Print" in _run(10)  # ruled with no person (#416)
    step = _run(13)
    page, order = step.index("Open your receipt as a page."), step.index("Order 200 more badges.")
    assert page < order
    assert "Didn't go as agreed" in step and "Ruled: Delivery not met" in step


def test_the_limit_question_comes_after_the_search_and_one_yes_sets_only_the_limit():
    """#413."""
    step = _run(2)
    assert "no History card and no assessment yet" in step
    assert "your yes sets the limit and nothing more" in step


def test_the_dark_seller_variant_closes_kestrels_window_before_the_dispute():
    """#484: the one variant kept, the seller who goes dark, closes Kestrel's window before Run 7 (a window that is open
    answers within seconds), shows the no-answer lines the hand run read, and rejoins the main path at Run 13."""
    heads = re.findall(r"^## (.*)$", RUNBOOK, re.M)
    assert heads.index("Variant: the seller who goes dark") == heads.index("Troubleshooting") - 1
    section = RUNBOOK.split("\n## Variant: the seller who goes dark\n", 1)[1].split("\n## ", 1)[0]
    assert "close Kestrel's window" in section and "Kestrel Print: no answer yet" in section
    assert "before Run 7, close Kestrel's window" in section
    assert "Runs 13 to 16" in section
    last = max(int(n) for n in re.findall(r"^### Run (\d+)\.", RUNBOOK, re.M))
    cited = [int(n) for m in re.findall(r"\bRuns? (\d+)(?: to (\d+))?", section) for n in m if n]
    assert cited and max(cited) <= last
