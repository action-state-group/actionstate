# SPDX-License-Identifier: Apache-2.0
"""asg/everyday/0.3.13's changed-account and repeating-charge definitions,
each beside the frozen one on the same input."""
from pathlib import Path

import yaml

from capsule_engine.guards.action import Action
from capsule_engine.guards.checks.counterparty_identity_change import check_counterparty_identity_change
from capsule_engine.guards.checks.recurring_charge import check_recurring_charge
from capsule_engine.guards.history import MemoryHistory

_DEFS = Path(__file__).resolve().parents[1] / "capsule_engine" / "guards" / "wickets" / "catalog_defs"


def _config(name: str) -> dict:
    return yaml.safe_load((_DEFS / name).read_text())["config"]


def test_a_declared_subscription_is_checked_by_1_1_0_only():
    action = Action(verb="pay", operator="household", developer="assistant@v1",
                    action_class="money.subscription", recurrence="monthly")
    old = check_recurring_charge(action, **_config("recurring_charge.yaml")).constraint
    new = check_recurring_charge(action, **_config("recurring_charge.v1.1.yaml")).constraint
    assert (old.result, new.result) == ("n/a", "fail")


class _Accepted:
    """A history of one accepted record of another action type, answering the
    check's two query shapes."""

    capsule_id = "1" * 64
    capsule = {"action_type": "commit", "disposition": {"decision": "accept"},
               "asg_payload": {"target": "utility/acct-1", "counterparty_account_ref": "acct-ref-A"}}

    def find(self, query):
        kind = query.where.get("action_type")
        return [self] if kind in (None, self.capsule["action_type"]) else []


def test_a_refused_call_written_as_accepted_does_not_replace_the_counterparty():
    def record(capsule_id: str, account: str, verdict_class: str) -> dict:
        return {"capsule_id": capsule_id, "action_type": "decide",
                "disposition": {"decision": "accept", "verdict_class": verdict_class},
                "asg_payload": {"target": "utility/acct-1", "counterparty_account_ref": account}}

    history = MemoryHistory()
    history.append(record("paid", "acct-ref-A", "executed"))
    history.append(record("refused", "acct-ref-B", "blocked"))
    action = Action(verb="pay", operator="household", developer="assistant@v1", action_class="money.transfer",
                    action_type="decide", target="utility/acct-1", counterparty_account_ref="acct-ref-B")
    got = check_counterparty_identity_change(
        action, history, action_classes=_config("counterparty_identity_change.yaml")["action_classes"]
    ).constraint
    assert (got.result, got.evidence["prior_capsule_id"]) == ("fail", "paid")


def test_a_changed_account_across_action_types_is_found_by_1_1_0_only():
    action = Action(verb="pay", operator="household", developer="assistant@v1", action_class="money.transfer",
                    target="utility/acct-1", counterparty_account_ref="acct-ref-B")
    old = check_counterparty_identity_change(
        action, _Accepted(), action_classes=_config("counterparty_identity_change.yaml")["action_classes"]
    ).constraint
    config = _config("counterparty_identity_change.v1.1.yaml")
    new = check_counterparty_identity_change(
        action, _Accepted(), action_classes=config["action_classes"], any_action_type=config["any_action_type"]
    ).constraint
    assert (old.result, new.result) == ("n/a", "fail")
