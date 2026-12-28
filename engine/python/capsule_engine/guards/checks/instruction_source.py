# SPDX-License-Identifier: Apache-2.0
"""instruction_source check, on what the host reports: web, email, document, tool fail,
user pass, and anything else is not judged: the action is asked about."""
from __future__ import annotations

from ..action import Action
from ..capsule import ConstraintOutcome, not_applicable_evidence
from ..stated import INSTRUCTION_SOURCES, one_of
from .base import CheckOutcome

__all__ = ["check_instruction_source"]

_CHECK_ID = "instruction_source"
# What the person is told, with what to do next (checks.go says the same).
_SAYS = {source: f"This came from {words}, not from you. If you want it, tell me yourself." for source, words in (
    ("web", "a web page"), ("email", "an email"), ("document", "a document"), ("tool", "a tool's output"))}
_METHOD = "host_reported_source_v0"
_PASSING = ('user',)


def _outcome(result: str, reason: str, evidence: dict, asks: bool = False) -> CheckOutcome:
    return CheckOutcome(constraint=ConstraintOutcome(
        id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD),
        asks_when_unevaluated=asks)


def check_instruction_source(action: Action, *, action_classes: list[str]) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    value = one_of(action.instruction_source, INSTRUCTION_SOURCES)
    if value is None:
        # Only an absent value means the host does not supply it: one that is
        # there and cannot be read is asked about.
        unread = action.instruction_source is not None
        return _outcome("n/a", "the instruction_source the host states cannot be read" if unread else "the host states no instruction_source",
                        not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field="instruction_source"), asks=unread)
    passed = value in _PASSING
    return _outcome("pass" if passed else "fail",
                    "the host reports the instruction came from the user" if passed else _SAYS[value],
                    {"instruction_source": value})
