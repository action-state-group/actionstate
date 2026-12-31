"""A record with no decision is compared when no accepted one names an account
for the target, and never replaces an accepted one (actionstate#4166). Go
twin: engine/go/guard/identity_undecided_test.go."""

import shutil
from pathlib import Path

import pytest

from capsule_engine.guards.action import Action
from capsule_engine.guards.checks.counterparty_identity_change import check_counterparty_identity_change
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards import LocalSigner
from capsule_engine.packs import build_engine, install_pack, load_pack_dir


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


ENGINE = Path(__file__).parents[2]
CATALOG = ENGINE / "python" / "capsule_engine" / "packs" / "catalog" / "everyday"


@pytest.mark.parametrize("version, want", [("0.4.1", "n/a"), ("0.4.2", "fail")])
def test_the_everyday_packs_and_an_undecided_record(tmp_path, version, want):
    """0.4.1 does not read an undecided record and 0.4.2 does, also past an
    accepted record that names no account."""
    pack_dir = CATALOG
    if version == "0.4.1":
        pack_dir = Path(shutil.copytree(ENGINE / "go" / "packs" / "everyday-0.4.1", tmp_path / "frozen"))
        shutil.copy(CATALOG / "AI-BOOTSTRAP.md", pack_dir)
    pack = load_pack_dir(pack_dir)
    assert pack.pack_id == f"asg/everyday/{version}"
    bare = _record(2, None, "accept")
    del bare["asg_payload"]["counterparty_account_ref"]
    action = Action(verb="pay", operator="household", developer="assistant@v1", action_class="money.transfer",
                    target="utility/acct-1", counterparty_account_ref="B")
    with MemoryHistory([_record(1, "A", None), bare]) as store:
        installed = install_pack(pack, project_dir=tmp_path / "project", mode="observe")
        signer = LocalSigner(key_id="identity-undecided", secret=b"identity-undecided-fixture")
        decision = build_engine(installed, history=store, signer_provider=lambda: signer).check(action)
    (constraint,) = [c for c in decision.constraints if c.id == "counterparty_identity_change"]
    assert constraint.result == want
