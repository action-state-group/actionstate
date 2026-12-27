# SPDX-License-Identifier: Apache-2.0
"""effort_recorded check (evidencebook#3628): before a purchase, did the agent
record where it looked, how many options it found, and the recommendation,
with its reason, of the item then bought.

Reads ``agent_effort``, passed beside the action: the agent's own account, so
it says what was recorded, not what was done or told to the person. With no
account at all (a tool that predates it) the rule does not apply; a tool that
could not read its notes says so and the rule is not evaluable; otherwise a
point not given is one not recorded, and the rule is not met. Applies only to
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
_UNREADABLE_FLAG = "journal_unreadable"
_NOT_SENT = "the tool sent no notes of what the agent did before this, so this version did not check it"
_UNREADABLE = "the agent's notes could not be read, so it was not checked"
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
        # A tool that predates the member: the rule does not apply.
        return _outcome("n/a", _NOT_SENT, not_applicable_evidence(_CHECK_ID, in_scope=False))
    given = agent_effort if isinstance(agent_effort, Mapping) else None
    names = [name for name, _ in _POINTS] + [_UNREADABLE_FLAG]
    if (given is None or given.get(_UNREADABLE_FLAG) is True
            or any(given.get(name) is not None and not isinstance(given[name], bool) for name in names)):
        return _outcome("n/a", _UNREADABLE, not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field=_FIELD))
    # A point not given is a note the agent did not record.
    evidence = EffortEvidence(
        searched=given.get("searched") is True,
        options_listed=given.get("options_listed") is True,
        recommended_bought=given.get("recommended_bought") is True,
    )
    missing = [words for name, words in _POINTS if not evidence[name]]
    if missing:
        return _outcome("fail", "the agent recorded no note of " + ", nor of ".join(missing), evidence)
    return _outcome("pass", "the agent recorded all three points", evidence)
