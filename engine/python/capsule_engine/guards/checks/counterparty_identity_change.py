# SPDX-License-Identifier: Apache-2.0
"""counterparty_identity_change check: compare the account a counterparty is
paid into against the value last recorded for that counterparty.

The prior value is read from the history: the most recent accepted decision
whose ``asg_payload.target`` equals this action's ``target`` and which
recorded a ``counterparty_account_ref``. Only under ``compare_undecided`` and
with no accepted record are records that carry no decision compared (``_prior_record``). A counterparty
with neither has nothing to compare against, so the rule does not apply.
Applies only to the configured ``action_classes``.
"""
from __future__ import annotations

from ..action import Action
from ..capsule import ConstraintOutcome, not_applicable_evidence
from ..history import History, Query
from ..history_verdict import sealed_decision
from .base import CheckOutcome

__all__ = ["check_counterparty_identity_change"]

_CHECK_ID = "counterparty_identity_change"
_METHOD = "prior_recorded_value_v0"


def _n_a(reason: str, *, in_scope: bool, missing_field: str | None = None) -> CheckOutcome:
    return CheckOutcome(
        constraint=ConstraintOutcome(
            id=_CHECK_ID,
            result="n/a",
            reason=reason,
            evidence=not_applicable_evidence(_CHECK_ID, in_scope=in_scope, missing_field=missing_field),
            check_type="policy",
            method=_METHOD,
        )
    )


def _prior_record(
    action: Action, history: History, any_action_type: bool, compare_undecided: bool
) -> tuple[str, str, bool] | None:
    """(capsule_id, counterparty_account_ref, accepted) of the record the
    action's account is compared with: the latest accepted decision for this
    target that recorded one, in log order. A record with no decision never
    replaces an accepted one. Only with ``compare_undecided`` (1.3.0) and no
    accepted record are those compared: the latest whose account differs from the action's, so that a later one
    cannot silence an earlier one, else the latest (actionstate#4166). A
    rejected record, or one with any other decision, is not read."""
    where = {"asg_payload.target": action.target}
    if not any_action_type:
        where["action_type"] = action.action_type
    accepted = undecided = differing = None
    for record in history.find(Query(where=where)):
        capsule = record.capsule
        payload = capsule.get("asg_payload") or {}
        if payload.get("target") != action.target:
            continue
        ref = payload.get("counterparty_account_ref")
        if ref is None:
            continue
        decision = sealed_decision(capsule)
        if decision == "accept":
            accepted = (record.capsule_id, ref, True)
        elif decision is None and compare_undecided:
            undecided = (record.capsule_id, ref, False)
            if ref != action.counterparty_account_ref:
                differing = undecided
    return accepted or differing or undecided


def check_counterparty_identity_change(
    action: Action, history: History, *, action_classes: list[str], any_action_type: bool = False,
    compare_undecided: bool = False,
) -> CheckOutcome:
    if action.action_class not in action_classes:
        return _n_a("the rule is not configured for this action class", in_scope=False)
    if action.target is None:
        return _n_a("the action names no target; the counterparty could not be identified",
                    in_scope=True, missing_field="target")
    if action.counterparty_account_ref is None:
        return _n_a("the action carries no counterparty_account_ref; it could not be compared",
                    in_scope=True, missing_field="counterparty_account_ref")
    prior = _prior_record(action, history, any_action_type, compare_undecided)
    if prior is None:
        return _n_a("no prior account is recorded for this counterparty; there is nothing to compare",
                    in_scope=False)
    prior_capsule_id, prior_ref, accepted = prior
    evidence = {
        "target": action.target,
        "counterparty_account_ref": action.counterparty_account_ref,
        "prior_capsule_id": prior_capsule_id,
        "prior_counterparty_account_ref": prior_ref,
    }
    if action.counterparty_account_ref != prior_ref:
        return CheckOutcome(
            constraint=ConstraintOutcome(
                id=_CHECK_ID,
                result="fail",
                reason="the counterparty's account differs from the one last recorded for it" if accepted
                else "the counterparty's account differs from one recorded for it without a decision",
                evidence=evidence,
                check_type="policy",
                method=_METHOD,
            )
        )
    return CheckOutcome(
        constraint=ConstraintOutcome(
            id=_CHECK_ID,
            result="pass",
            reason="the counterparty's account matches the one last recorded for it",
            evidence=evidence,
            check_type="policy",
            method=_METHOD,
        )
    )
