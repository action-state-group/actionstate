"""A record with no decision is compared when no accepted one names an account
for the target, and never replaces an accepted one (actionstate#4166). Go
twin: engine/go/guard/identity_undecided_test.go."""

import pytest

from capsule_engine.guards.action import Action
from capsule_engine.guards.checks.counterparty_identity_change import check_counterparty_identity_change
from capsule_engine.guards.history import MemoryHistory


def _record(n, account, decision, action_type="decide"):
    capsule = {"capsule_id": str(n) * 64, "action_type": action_type,
               "asg_payload": {"target": "utility/acct-1", "counterparty_account_ref": account}}
    if decision is not None:
        capsule["disposition"] = {"decision": decision}
    return capsule


def _check(capsules, pay, **config):
    action = Action(verb="pay", operator="household", developer="assistant@v1", action_class="money.transfer",
                    target="utility/acct-1", counterparty_account_ref=pay)
    return check_counterparty_identity_change(
        action, MemoryHistory(capsules), action_classes=["money.transfer"],
        **{"compare_undecided": True, **config}).constraint


@pytest.mark.parametrize("records, pay, want, prior", [
    ([("A", None)], "B", "fail", 1),
    ([("A", None)], "A", "pass", 1),
    ([("A", "accept"), ("B", None)], "B", "fail", 1),
    ([("A", "accept"), ("B", None)], "A", "pass", 1),
    ([("A", None), ("B", None)], "B", "fail", 1),
    ([("A", None), ("B", None)], "A", "fail", 2),
    ([("A", None), ("B", None)], "C", "fail", 2),
    ([("A", None), ("B", None), ("A", "accept")], "A", "pass", 3),
    ([("A", None), ("B", None), ("A", "accept")], "B", "fail", 3),
    ([("A", "reject")], "B", "n/a", None),
])
def test_an_undecided_record_is_compared_only_without_an_accepted_one(records, pay, want, prior):
    constraint = _check([_record(n, account, decision) for n, (account, decision) in enumerate(records, 1)], pay)
    assert constraint.result == want
    if prior is not None:
        assert constraint.evidence["prior_capsule_id"] == str(prior) * 64


def test_any_action_type_compares_an_undecided_record_of_another_type():
    capsules = [_record(1, "A", None, action_type="commit")]
    assert _check(capsules, "B").result == "n/a"
    assert _check(capsules, "B", any_action_type=True).result == "fail"


def test_without_compare_undecided_an_undecided_record_is_not_read():
    assert _check([_record(1, "A", None)], "B", compare_undecided=False).result == "n/a"
