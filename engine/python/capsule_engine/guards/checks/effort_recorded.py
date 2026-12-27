# SPDX-License-Identifier: Apache-2.0
"""effort_recorded check (evidencebook#3628): before a purchase, did the agent
record where it looked, how many options it found, and the recommendation,
with its reason, of the item then bought.

Reads ``agent_effort``, passed beside the action: the agent's own account, so
it says what was recorded, not what was done or told to the person. All three
values are needed; a partial account is not evaluable, never "not met". With no
account at all (a caller that predates it) the rule does not apply, as outside
the configured ``action_classes``. A failure records and
no more (the engine's ``_RECORD_ONLY_CHECKS``).
"""
from __future__ import annotations

from collections.abc import Mapping
from typing import TypedDict

from ..action import Action
from ..capsule import ConstraintOutcome, NotApplicableEvidence, not_applicable_evidence
from .base import CheckOutcome

__all__ = ["check_effort_recorded"]

_CHECK_ID = "effort_recorded"
_METHOD = "recorded_notes_v0"
_FIELD = "agent_effort"
_POINTS = (
    ("searched", "where it looked"),
    ("options_listed", "how many options it found"),
    ("recommended_bought", "a recommendation, with its reason, of the item bought"),
)


class EffortEvidence(TypedDict):
    searched: bool
    options_listed: bool
    recommended_bought: bool


def _outcome(result: str, reason: str, evidence: EffortEvidence | NotApplicableEvidence) -> CheckOutcome:
    return CheckOutcome(
        constraint=ConstraintOutcome(
            id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD
        )
    )


def check_effort_recorded(
    action: Action, agent_effort: Mapping[str, object] | None, *, action_classes: list[str]
) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    if agent_effort is None:
        # A caller that predates the member: the rule does not apply.
        return _outcome("n/a", "no account of the agent's notes was sent",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    given = agent_effort if isinstance(agent_effort, Mapping) else {}
    if any(not isinstance(given.get(name), bool) for name, _ in _POINTS):
        return _outcome("n/a", "no account of the agent's notes was given; it could not be checked",
                        not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field=_FIELD))
    evidence = EffortEvidence(
        searched=bool(given["searched"]),
        options_listed=bool(given["options_listed"]),
        recommended_bought=bool(given["recommended_bought"]),
    )
    missing = [words for name, words in _POINTS if not given[name]]
    if missing:
        return _outcome("fail", "the agent recorded no note of " + ", nor of ".join(missing), evidence)
    return _outcome("pass", "the agent recorded all three points", evidence)
