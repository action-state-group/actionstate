"""A record with no decision is compared when no accepted one names an account
for the target, and never replaces an accepted one (actionstate#4166). Go
twin: engine/go/guard/identity_undecided_test.go."""

import pytest

from capsule_engine.guards.action import Action
from capsule_engine.guards.checks.counterparty_identity_change import check_counterparty_identity_change


class _Record:
    def __init__(self, n, account, decision):
        self.capsule_id = str(n) * 64
        self.capsule = {"action_type": "commit",
                        "asg_payload": {"target": "utility/acct-1", "counterparty_account_ref": account}}
        if decision is not None:
            self.capsule["disposition"] = {"decision": decision}


class _Ledger:
    def __init__(self, *records):
        self.records = [_Record(n, account, decision) for n, (account, decision) in enumerate(records, 1)]

    def find(self, query):
        return self.records


@pytest.mark.parametrize("records, pay, want", [
    ([("A", None)], "B", "fail"),
    ([("A", None)], "A", "pass"),
    ([("A", "accept"), ("B", None)], "B", "fail"),
    ([("A", "accept"), ("B", None)], "A", "pass"),
    ([("A", None), ("B", None)], "B", "fail"),
    ([("A", None), ("B", None)], "A", "fail"),
    ([("A", "reject")], "B", "n/a"),
])
def test_an_undecided_record_is_compared_only_without_an_accepted_one(records, pay, want):
    action = Action(verb="pay", operator="household", developer="assistant@v1", action_class="money.transfer",
                    target="utility/acct-1", counterparty_account_ref=pay)
    outcome = check_counterparty_identity_change(action, _Ledger(*records), action_classes=["money.transfer"])
    assert outcome.constraint.result == want
