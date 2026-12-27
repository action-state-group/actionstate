# SPDX-License-Identifier: Apache-2.0
"""effort_recorded (evidencebook#3628). No pack cites it yet, so the check and
the engine's record-only rule are tested on their own."""
from __future__ import annotations

from types import SimpleNamespace

import pytest

from capsule_engine.guards.capsule import ConstraintOutcome
from capsule_engine.guards.checks.effort_recorded import check_effort_recorded
from capsule_engine.guards.engine import _decide

CLASSES = ["money.purchase"]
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


@pytest.mark.parametrize("member", [None, {}, {"searched": True}, {**ALL, "searched": 1}])
def test_no_whole_account_is_not_evaluable(member):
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
