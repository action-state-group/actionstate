# SPDX-License-Identifier: Apache-2.0
"""dedupe/1.2.0: a payment of an amount the offer on the check lists twice or
more is asked about, and only an offer of this deal, under its own digest,
counts (actionstate#3898)."""

import json
from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.packs.loader import load_pack_dir
from capsule_engine.report.live_check import decide_check_input

CASES = Path(__file__).resolve().parents[3] / "vectors/engine/guard/v0/inputs/everyday-041"
EVERYDAY = Path(capsule_engine.__file__).parent / "packs/catalog/everyday"


@pytest.mark.parametrize(
    ("case", "asked"),
    [
        ("offer-lists-the-amount-twice", True),
        ("offer-lists-the-amount-once", False),
        ("offer-of-another-deal", False),
    ],
)
def test_an_amount_listed_twice_asks(case, asked):
    envelope = json.loads((CASES / f"{case}.json").read_text())
    decision = decide_check_input(load_pack_dir(EVERYDAY), envelope).decision
    dedupe = next(c for c in decision.constraints if c.id == "dedupe")
    assert (dedupe.result == "fail") is asked
