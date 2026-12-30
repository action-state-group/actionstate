# SPDX-License-Identifier: Apache-2.0
"""How the 7-day total reads ledger records by their decision, direction and
amounts (Go: ``spend_window_records_test.go``)."""
from __future__ import annotations

from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.folds.catalog import Catalog as FoldCatalog
from capsule_engine.guards.action import Action
from capsule_engine.guards.checks.caps import (
    WINDOW_UNREADABLE_REASON,
    _undecided_in_window,
    check_caps,
    counts_executed_acts,
)
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.packs import load_pack_dir
from capsule_engine.packs.loader import CORE_FOLD_CATALOG_DIR

AS_OF = "2026-09-10T12:00:00Z"


def _definition():
    pack = load_pack_dir(Path(capsule_engine.__file__).parent / "packs" / "catalog" / "everyday")
    return next(f for f in pack.folds if f.fold_id == "spend.weekly/3.1.0")


def _record(n: int = 1, timestamp: str = "2026-09-09T12:00:00Z", decision: str | None = None, **payload) -> dict:
    capsule = {"capsule_id": f"c{n}", "action_id": f"payments.send/{n}", "operator": "op", "timestamp": timestamp,
               "asg_payload": {"amount_minor": 2500, **payload}}
    if decision is not None:
        capsule["disposition"] = {"decision": decision}
    return capsule


@pytest.mark.parametrize("records, expected", [
    ([_record()], (0, 1)),
    ([_record(spend_minor=900)], (900, 0)),
    ([_record(), _record()], (0, 1)),
    ([_record(decision="reject")], (0, 0)),
    ([_record(checkpoint={"dry_run": True})], (0, 0)),
    ([_record(direction="in")], (0, 0)),
    ([_record(live_history="no_disposition")], (0, 0)),
    ([_record(timestamp="2001-01-01T00:00:00Z")], (0, 0)),
    ([_record(decision="accept"), _record()], (0, 0)),
    ([_record(decision="accept", checkpoint={"dry_run": True}), _record()], (0, 1)),
    ([_record(stated={"class": "spend"})], (0, 0)),
    ([_record(timestamp="2001-01-01T00:00:00Z"), _record()], (0, 0)),
    ([_record(direction="in"), _record()], (0, 0)),
    ([_record(decision="executed"), _record(spend_minor=900)], (0, 0)),
])
def test_undecided_records_in_the_window(records, expected):
    assert _undecided_in_window(_definition(), records, "op", AS_OF) == expected


def test_only_a_fold_that_counts_executed_acts_reads_them():
    assert counts_executed_acts(_definition())
    assert not counts_executed_acts(FoldCatalog(CORE_FOLD_CATALOG_DIR).get("spend.weekly/3.0.0").definition)


def test_an_accepted_record_with_no_amount_stands_for_no_other_record():
    accepted = _record(decision="accept")
    del accepted["asg_payload"]["amount_minor"]
    action = Action(operator="op", developer="dev", verb="payments.send", action_class="money.purchase",
                    amount_minor=600, timestamp=AS_OF)
    outcome = check_caps(action, MemoryHistory([accepted, {**_record(), "capsule_id": "c2"}]),
                         definition=_definition(), cap_minor=10000)
    assert (outcome.constraint.result, outcome.constraint.reason) == ("n/a", WINDOW_UNREADABLE_REASON)
