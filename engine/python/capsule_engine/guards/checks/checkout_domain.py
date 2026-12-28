# SPDX-License-Identifier: Apache-2.0
"""checkout_domain check: is the payment entered on the shop's own website?

Fails the first time ``shop_domain`` takes payment on a given other website;
a pair on an earlier accepted record passes. Both websites are as the agent
stated them.
"""
from __future__ import annotations

from datetime import datetime

from ..action import Action
from ..capsule import ConstraintOutcome, not_applicable_evidence
from ..history import History, Query
from ..stated import site
from .base import CheckOutcome

__all__ = ["check_checkout_domain"]

_CHECK_ID = "checkout_domain"
_METHOD = "first_pair_v0"


def _outcome(result: str, reason: str, evidence: dict) -> CheckOutcome:
    return CheckOutcome(constraint=ConstraintOutcome(
        id=_CHECK_ID, result=result, reason=reason, evidence=evidence, check_type="policy", method=_METHOD))


def _instant(value: str) -> datetime:
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def check_checkout_domain(action: Action, history: History, *, action_classes: list[str]) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _outcome("n/a", "the rule is not configured for this action class",
                        not_applicable_evidence(_CHECK_ID, in_scope=False))
    shop, paid_on = site(action.shop_domain), site(action.checkout_domain)
    for name, value in (("shop_domain", shop), ("checkout_domain", paid_on)):
        if value is None:
            return _outcome("n/a", f"the action states no {name}; the websites could not be compared",
                            not_applicable_evidence(_CHECK_ID, in_scope=True, missing_field=name))
    evidence = {"shop_domain": shop, "checkout_domain": paid_on}
    if shop == paid_on:
        return _outcome("pass", "the payment is entered on the shop's own website", evidence)
    at = _instant(action.resolved_timestamp())
    for record in history.find(Query()):
        if _instant(record.capsule["timestamp"]) > at:
            continue
        payload = record.capsule.get("asg_payload") or {}
        if ((record.capsule.get("disposition") or {}).get("decision") == "accept"
                and (site(payload.get("shop_domain")), site(payload.get("checkout_domain"))) == (shop, paid_on)):
            return _outcome("pass", "this shop has taken payment on this website before",
                            {**evidence, "prior_capsule_id": record.capsule_id})
    return _outcome("fail", "the shop takes this payment on another website", evidence)
