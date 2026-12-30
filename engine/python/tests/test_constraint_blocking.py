# SPDX-License-Identifier: Apache-2.0
"""Every sealed constraint says whether a failure of it would have stopped or
held the action (actionstate#4392)."""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from capsule_engine.guards.capsule import (
    RECORD_ONLY_CHECKS,
    ConstraintOutcome,
    _to_constraint_record,
    not_applicable_evidence,
)


@pytest.mark.parametrize("result", ["pass", "fail", "n/a"])
def test_an_enforced_check_is_blocking_whatever_its_result(result):
    evidence = not_applicable_evidence("caps", in_scope=False) if result == "n/a" else None
    assert _to_constraint_record(ConstraintOutcome(id="caps", result=result, evidence=evidence)).blocking is True


@pytest.mark.parametrize("result", ["pass", "fail"])
def test_a_record_only_check_is_not_blocking_even_when_it_fails(result):
    assert RECORD_ONLY_CHECKS == {"effort_recorded"}
    assert _to_constraint_record(ConstraintOutcome(id="effort_recorded", result=result)).blocking is False


def test_a_positional_call_with_the_removed_blocking_argument_is_refused():
    with pytest.raises(TypeError):
        ConstraintOutcome("caps", "fail", None, None, "blocking", None, "infra")


CATALOG = Path(__file__).resolve().parents[1] / "capsule_engine" / "packs" / "catalog"


@pytest.mark.parametrize("pack", ["everyday", "payments-safety", "seller"])
def test_every_constraint_of_a_sample_ledger_says_whether_it_is_blocking(pack):
    records = [json.loads(line) for line in (CATALOG / pack / "fixtures" / "mini_ledger.jsonl").read_text().splitlines()]
    constraints = [c for record in records for c in record.get("constraints", [])]
    assert constraints
    for c in constraints:
        assert c.get("blocking") is (c["id"] not in RECORD_ONLY_CHECKS), c["id"]
