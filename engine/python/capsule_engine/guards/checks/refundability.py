# SPDX-License-Identifier: Apache-2.0
"""refundability check: can the payment be refunded?

Reads ``Action.refundable`` and fails when it is ``False``. It records the
value it read and the rail beside it (``None`` when the action names none);
it does not read the refund terms themselves. Applies only to the configured
``action_classes``.

refundability/1.2.0 also fails, whatever ``refundable`` says, on a recorded
refund fee above 0, on a ``cancel_by`` passed or closer than ``notice_hours``
to the action's own timestamp (one that cannot be read fails too), and on a
purchase whose authorised maximum is at or above ``large.minor``. Another
currency is not compared.
"""
from __future__ import annotations

from collections.abc import Mapping
from datetime import datetime, timedelta
from typing import TypedDict

from ..action import Action
from ..capsule import ConstraintOutcome, NotApplicableEvidence, not_applicable_evidence
from ..stated import rfc3339, sealed_time
from .base import CheckOutcome

__all__ = ["check_refundability"]

_CHECK_ID = "refundability"
_METHOD = "declared_boolean_v0"


class RefundabilityEvidence(TypedDict):
    refundable: bool
    rail: str | None


def _outcome(result: str, reason: str, evidence: RefundabilityEvidence | NotApplicableEvidence) -> CheckOutcome:
    return CheckOutcome(
        constraint=ConstraintOutcome(
            id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD
        )
    )


def _closes_soon(cancel_by: str, at: str, hours: int) -> bool:
    try:
        if rfc3339(cancel_by) is None:
            return True
        until = datetime.fromisoformat(cancel_by.replace("Z", "+00:00"))
        return until - datetime.fromisoformat(at.replace("Z", "+00:00")) < timedelta(hours=hours)
    except (ValueError, TypeError):
        # Not a time with an offset: the term cannot be read.
        return True


def _term_reasons(action: Action, notice_hours: int | None, large: Mapping | None) -> list[str]:
    reasons = []
    if notice_hours is not None:
        if action.refund_fee_minor is not None and action.refund_fee_minor > 0:
            reasons.append("refund_fee")
        if action.cancel_by is not None and _closes_soon(action.cancel_by, action.resolved_timestamp(), notice_hours):
            reasons.append("cancel_by")
    if large is not None and action.action_class in large["action_classes"] and action.currency == large["currency"]:
        amounts = [a for a in (action.amount_minor, action.spend_authorized_minor) if a is not None]
        if amounts and max(amounts) >= large["minor"]:
            reasons.append("large_purchase")
    return reasons


def check_refundability(
    action: Action, *, action_classes: list[str], notice_hours: int | None = None, large: Mapping | None = None
) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    reasons = _term_reasons(action, notice_hours, large)
    if reasons:
        evidence = {"refundable": action.refundable, "rail": action.rail, "reasons": reasons,
                    "refund_fee_minor": action.refund_fee_minor, "cancel_by": sealed_time(action.cancel_by)}
        return _outcome("fail", "the refund terms or the size of the purchase need a yes", evidence)
    if action.refundable is None:
        return _outcome("n/a", "the action carries no refundable; whether it can be undone could not be checked",
                        not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field="refundable"))
    evidence = RefundabilityEvidence(refundable=action.refundable, rail=action.rail)
    if action.refundable:
        return _outcome("pass", "the payment is refundable", evidence)
    return _outcome("fail", "the payment is not refundable", evidence)
