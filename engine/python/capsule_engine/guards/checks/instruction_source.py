# SPDX-License-Identifier: Apache-2.0
"""instruction_source check, on what the host reports: web, email, document, tool fail,
user pass, and anything else is not judged."""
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


def _outcome(result: str, reason: str, evidence: dict) -> CheckOutcome:
    return CheckOutcome(constraint=ConstraintOutcome(
        id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD))


def check_instruction_source(action: Action, *, action_classes: list[str]) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    value = one_of(action.instruction_source, INSTRUCTION_SOURCES)
    if value is None:
        return _outcome("n/a", "the host states no instruction_source",
                        not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field="instruction_source"))
    passed = value in _PASSING
    return _outcome("pass" if passed else "fail",
                    "the host reports the instruction came from the user" if passed else _SAYS[value],
                    {"instruction_source": value})
