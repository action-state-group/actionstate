"""A row whose payment check waits for the window (actionstate#713) fails it
once ``at`` is after ``window_end``: the shared cases Go and Rust run too."""

import json
from pathlib import Path

import pytest

from actionstate_deal.v1.status import _compute
from actionstate_deal.v1 import resolve_row

CASES = json.loads((Path(__file__).parents[3] / "testdata/deal-v1/payment-window/cases.json").read_text())["cases"]


@pytest.mark.parametrize("case", CASES, ids=[c["name"] for c in CASES])
def test_a_pending_payment_fails_after_the_window(case):
    got = resolve_row(case["row"], case["at"], {})
    assert got.get("check", "") == case["check"]
    assert _compute(got).status == case["status"]
