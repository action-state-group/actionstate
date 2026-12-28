# SPDX-License-Identifier: Apache-2.0
"""user_control_state check, on what the host reports: paused, halted fail,
active, audit pass, and anything else is not judged: the action is asked about."""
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


def _outcome(result: str, reason: str, evidence: dict, asks: bool = False) -> CheckOutcome:
    return CheckOutcome(constraint=ConstraintOutcome(
        id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD),
        asks_when_unevaluated=asks)


def check_user_control_state(action: Action, *, action_classes: list[str]) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    value = one_of(action.user_control_state, USER_CONTROL_STATES)
    if value is None:
        # Only an absent value means the host does not supply it: one that is
        # there and cannot be read is asked about.
        unread = action.user_control_state is not None
        return _outcome("n/a", "the user_control_state the host states cannot be read" if unread else "the host states no user_control_state",
                        not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field="user_control_state"), asks=unread)
    passed = value in _PASSING
    return _outcome("pass" if passed else "fail",
                    "the host reports the user has not paused or halted the agent" if passed else _SAYS[value],
                    {"user_control_state": value})
