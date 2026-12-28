# SPDX-License-Identifier: Apache-2.0
"""user_control_state check, on what the host reports: paused, halted fail,
active, audit pass, and anything else is not judged."""
from __future__ import annotations

from ..action import Action
from ..capsule import ConstraintOutcome, not_applicable_evidence
from ..stated import USER_CONTROL_STATES, one_of
from .base import CheckOutcome

__all__ = ["check_user_control_state"]

_CHECK_ID = "user_control_state"
_METHOD = "host_reported_state_v0"
_PASSING = ('active', 'audit')
# What the person is told, with what to do next (checks.go says the same).
_SAYS = {state: f'You {verb} me. Say "go on" when you want me to continue.'
         for state, verb in (("paused", "paused"), ("halted", "stopped"))}


def _outcome(result: str, reason: str, evidence: dict) -> CheckOutcome:
    return CheckOutcome(constraint=ConstraintOutcome(
        id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD))


def check_user_control_state(action: Action, *, action_classes: list[str]) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    value = one_of(action.user_control_state, USER_CONTROL_STATES)
    if value is None:
        return _outcome("n/a", "the host states no user_control_state",
                        not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field="user_control_state"))
    passed = value in _PASSING
    return _outcome("pass" if passed else "fail",
                    "the host reports the user has not paused or halted the agent" if passed else _SAYS[value],
                    {"user_control_state": value})
