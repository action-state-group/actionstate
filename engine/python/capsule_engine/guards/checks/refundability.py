# SPDX-License-Identifier: Apache-2.0
"""refundability check: can the payment be refunded?

Reads ``Action.refundable`` and fails when it is ``False``. It records the
value it read and the rail beside it (``None`` when the action names none);
it does not read the refund terms themselves. Applies only to the configured
``action_classes``.

refundability/1.2.0 also fails, whatever ``refundable`` says, on the stated
``refund_terms``: for each owner the applying term is the one with the earliest
``until`` not before the action's own timestamp, and it fails when an applying
term costs anything or ends within ``min_cancel_hours``, when all of an owner's
terms have passed, or when the terms cannot be read. It also fails on a
purchase whose authorised maximum is at or above ``large.minor``. Another
currency is not compared.
"""
from __future__ import annotations

import re
from collections.abc import Mapping
from datetime import datetime, timezone
from typing import TypedDict

from ..action import Action
from ..capsule import ConstraintOutcome, NotApplicableEvidence, not_applicable_evidence
from ..history import parse_instant
from ..stated import refund_terms, sealed_terms
from .base import CheckOutcome

__all__ = ["check_refundability"]

_CHECK_ID = "refundability"
_METHOD = "declared_boolean_v0"
_FRACTION = re.compile(r"\.(\d+)")
_EPOCH = datetime(1970, 1, 1, tzinfo=timezone.utc)
_NS = 10**9


class RefundabilityEvidence(TypedDict):
    refundable: bool
    rail: str | None


def _outcome(result: str, reason: str, evidence: RefundabilityEvidence | NotApplicableEvidence) -> CheckOutcome:
    return CheckOutcome(
        constraint=ConstraintOutcome(
            id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD
        )
    )


def _instant_ns(value: str) -> int | None:
    """``value`` in nanoseconds since 1970, as Go's time keeps it: a datetime
    stops at microseconds, and a term is compared to the nanosecond."""
    if parse_instant(value) is None:
        return None
    fraction = _FRACTION.search(value)
    whole = parse_instant(_FRACTION.sub("", value, count=1))
    if whole is None:
        return None
    since = whole - _EPOCH
    digits = fraction.group(1) if fraction else ""
    return (since.days * 86400 + since.seconds) * _NS + int(digits[:9].ljust(9, "0"))


def _term_reasons(stated: object, at: str, hours: int) -> list[str]:
    terms = refund_terms(stated)
    now = _instant_ns(at)
    if terms is None or (terms and now is None):
        return ["terms_unreadable"]
    reasons = set()
    for owner in {t["granted_by"] for t in terms}:
        ahead = [(_instant_ns(t["until"]), t["cost_minor"]) for t in terms if t["granted_by"] == owner]
        ahead = [t for t in ahead if t[0] >= now]
        if not ahead:
            reasons.add("term_passed")
            continue
        until = min(t[0] for t in ahead)
        # Terms ending at the same time: the dearest is read.
        if max(cost for end, cost in ahead if end == until) > 0:
            reasons.add("refund_cost")
        if until - now < hours * 3600 * _NS:
            reasons.add("term_ending")
    return sorted(reasons)


def _reasons(action: Action, min_cancel_hours: int | None, large: Mapping | None) -> list[str]:
    reasons = []
    if min_cancel_hours is not None and action.refund_terms is not None:
        reasons += _term_reasons(action.refund_terms, action.resolved_timestamp(), min_cancel_hours)
    if large is not None and action.action_class in large["action_classes"] and action.currency == large["currency"]:
        amounts = [a for a in (action.amount_minor, action.spend_authorized_minor) if a is not None]
        if amounts and max(amounts) >= large["minor"]:
            reasons.append("large_purchase")
    return reasons


def check_refundability(
    action: Action, *, action_classes: list[str], min_cancel_hours: int | None = None, large: Mapping | None = None
) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    reasons = _reasons(action, min_cancel_hours, large)
    # Under the newer versions the record says what terms it read.
    terms = {} if min_cancel_hours is None else {"refund_terms": sealed_terms(action.refund_terms) or "none_stated"}
    if reasons:
        evidence = {"refundable": action.refundable, "rail": action.rail, "reasons": reasons, **terms}
        return _outcome("fail", "the refund terms or the size of the purchase need a yes", evidence)
    if action.refundable is None:
        return _outcome("n/a", "the action carries no refundable; whether it can be undone could not be checked",
                        not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field="refundable"))
    evidence = {**RefundabilityEvidence(refundable=action.refundable, rail=action.rail), **terms}
    if action.refundable:
        return _outcome("pass", "the payment is refundable", evidence)
    return _outcome("fail", "the payment is not refundable", evidence)
