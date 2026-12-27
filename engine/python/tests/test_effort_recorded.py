# SPDX-License-Identifier: Apache-2.0
"""effort_recorded (evidencebook#3628). No pack cites it yet, so the check and
the engine's record-only rule are tested on their own."""
from __future__ import annotations

from pathlib import Path
from types import SimpleNamespace

import pytest

from capsule_engine.guards.action import Action
from capsule_engine.guards.capsule import ConstraintOutcome
from capsule_engine.guards.checks.effort_recorded import check_effort_recorded
from capsule_engine.guards.engine import GuardEngine, _decide
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards.wickets.loader import load_definition_file
from capsule_engine.report.live_check import _default_signer

CLASSES = ["money.purchase"]
CATALOG = Path(__file__).resolve().parents[1] / "capsule_engine" / "guards" / "wickets" / "catalog_defs"
ALL = {"searched": True, "options_listed": True, "recommended_bought": True}


def _check(member, action_class="money.purchase"):
    action = SimpleNamespace(action_class=action_class)
    return check_effort_recorded(action, member, action_classes=CLASSES).constraint


def test_met():
    assert _check(ALL).result == "pass"


def test_not_met_when_another_item_was_recommended():
    got = _check({**ALL, "recommended_bought": False})
    assert got.result == "fail"
    assert got.reason == "the agent recorded no note of a recommendation, with its reason, of the item bought"


def test_no_account_at_all_is_out_of_scope():
    got = _check(None)
    assert got.result == "n/a"
    assert got.evidence["in_scope"] is False


@pytest.mark.parametrize("member", [{}, {"searched": True}])
def test_a_point_not_given_is_not_met(member):
    assert _check(member).result == "fail"


@pytest.mark.parametrize("member", [{"journal_unreadable": True}, {**ALL, "searched": 1}, []])
def test_notes_that_cannot_be_read_are_not_evaluable(member):
    got = _check(member)
    assert got.result == "n/a"
    assert got.evidence["in_scope"] is True


def test_not_a_purchase_is_out_of_scope():
    got = _check(ALL, "comms.external")
    assert got.result == "n/a"
    assert got.evidence["in_scope"] is False


def _outcome(check_id):
    return ConstraintOutcome(id=check_id, result="fail", reason="", evidence={}, check_type="policy", method="m")


@pytest.mark.parametrize("approver", ["owner", None])
def test_a_failure_alone_allows_and_adds_nothing(approver):
    ac = SimpleNamespace(approver_role=approver)
    effort = _outcome("effort_recorded")
    assert _decide((effort,), ac) == "allow"
    assert _decide((effort, _outcome("destination_rail")), ac) == "deny"
    assert _decide((effort, _outcome("caps")), ac) == ("escalate" if approver else "deny")


def test_the_engine_runs_it_from_its_definition_and_records_only():
    wicket = load_definition_file(CATALOG / "effort_recorded.yaml")
    assert wicket.config["action_classes"] == ["money.purchase", "booking.create"]
    purchase = Action(operator="op", developer="dev", action_type="purchase.make", verb="purchase",
                      timestamp="2026-12-26T12:00:00Z", action_class="money.purchase", target="shop",
                      amount_minor=100, currency="USD")
    nothing = {"searched": False, "options_listed": False, "recommended_bought": False}
    for member, result in ((nothing, "fail"), (ALL, "pass"), (None, "n/a")):
        # A fresh engine: a second identical purchase would be a repeat.
        engine = GuardEngine(history=MemoryHistory(), wickets=(wicket,), caps_fold=None, signer_provider=_default_signer)
        decision = engine.check(purchase, dry_run=True, agent_effort=member)
        got = next(c for c in decision.constraints if c.id == "effort_recorded")
        assert got.result == result
        assert [c.id for c in decision.constraints if c.result == "fail"] == (["effort_recorded"] if result == "fail" else []), [(c.id, c.result, c.reason) for c in decision.constraints]
        assert decision.outcome == "allow"
