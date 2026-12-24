"""asg/everyday/0.3.11: a covered action with a missing fact is not evaluable,
and the rule's ``missing_fact`` says whether a person is asked (actionstate#2875).

The inputs are the conformance vectors' own
(``vectors/engine/guard/v0/inputs/missing-facts``), so Go decides the same
cases. Each is a payment to a shop first, then the case."""

from __future__ import annotations

import json
import shutil
from pathlib import Path

import pytest
import yaml

from capsule_engine.guards import Action, LocalSigner
from capsule_engine.guards.capsule import ALLOW, ESCALATE
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.packs import PackDefinitionError, build_engine, install_pack, load_pack_dir

ROOT = Path(__file__).resolve().parents[2]
INPUTS = ROOT.parent / "vectors" / "engine" / "guard" / "v0" / "inputs" / "missing-facts"
EVERYDAY = ROOT / "python" / "capsule_engine" / "packs" / "catalog" / "everyday"
PACK = load_pack_dir(EVERYDAY)


def _decide(case: str, tmp_path, **check):
    steps = json.loads((INPUTS / f"{case}.json").read_text())["steps"]
    installed = install_pack(PACK, project_dir=tmp_path, mode="observe")
    signer = LocalSigner(key_id="missing-facts", secret=b"missing-facts-key")
    engine = build_engine(installed, history=MemoryHistory(), signer_provider=lambda: signer)
    known, subject = [Action(**step) for step in steps]
    assert engine.check(known).outcome == ALLOW
    return engine.check(subject, **check)


def _constraint(decision, check: str):
    (found,) = [c for c in decision.constraints if c.id == check]
    return found


def test_an_ordinary_card_purchase_from_a_known_shop_does_not_ask(tmp_path):
    decision = _decide("ordinary", tmp_path)
    assert (decision.outcome, decision.asked_unevaluated_checks) == (ALLOW, ())


@pytest.mark.parametrize(
    ("case", "check", "missing"),
    [
        ("no-recipient-role", "recipient_role", "recipient_role"),
        ("no-amount", "caps", "amount_minor"),
        ("no-refundable", "refundability", "refundable"),
        ("no-change-count", "material_fields_changed", "material_fields_changed"),
        ("unreadable-offer-count", "offer_fields_changed", "offer_fields_basis"),
        ("message-with-no-recipient", "recipient_seen_before", "target"),
        ("no-rail", "destination_rail", "rail"),
        ("cited-task-record-absent", "task_authority", "task_authority_record"),
    ],
)
def test_a_missing_fact_of_a_rule_that_asks(case, check, missing, tmp_path):
    decision = _decide(case, tmp_path)
    constraint = _constraint(decision, check)
    assert (constraint.result, constraint.evidence["missing_field"]) == ("n/a", missing)
    assert check in decision.asked_unevaluated_checks
    assert decision.outcome == ESCALATE


@pytest.mark.parametrize(
    ("case", "check", "missing"),
    [
        ("no-recurrence", "recurring_charge", "recurrence"),
        ("no-account-ref", "counterparty_identity_change", "counterparty_account_ref"),
        ("ordinary", "offer_fields_changed", "offer_fields_changed"),
        ("ordinary", "channel_change", "channel"),
        ("ordinary", "upfront_amount", "upfront_amount_minor"),
        ("ordinary", "task_authority", "task_authority_ref"),
    ],
)
def test_a_missing_fact_of_a_rule_that_only_records(case, check, missing, tmp_path):
    decision = _decide(case, tmp_path)
    constraint = _constraint(decision, check)
    assert (constraint.result, constraint.evidence["missing_field"]) == ("n/a", missing)
    assert (decision.outcome, decision.asked_unevaluated_checks) == (ALLOW, ())


def test_a_task_record_that_does_not_match_the_one_cited_asks(tmp_path):
    decision = _decide("cited-task-record-absent", tmp_path, task_authority_record={"body": {"allowed_actions": ["pay"]}})
    assert _constraint(decision, "task_authority").evidence["missing_field"] == "task_authority_record"
    assert (decision.outcome, decision.asked_unevaluated_checks) == (ESCALATE, ("task_authority",))


def test_several_missing_facts_are_one_question(tmp_path):
    decision = _decide("several", tmp_path)
    assert decision.outcome == ESCALATE
    assert set(decision.asked_unevaluated_checks) == {"destination_rail", "refundability", "material_fields_changed"}


@pytest.mark.parametrize("member", [{"missing_fact": "ask"}, {"record_when_missing": ["amount_minor"]}])
@pytest.mark.parametrize("kind", [{"measurability": "declared_not_measured"}, {"mode": "judged"}])
def test_a_rule_that_cites_no_check_takes_no_missing_fact(kind, member, tmp_path):
    source = yaml.safe_load((EVERYDAY / "pack-source.yaml").read_text())
    row = next(o for o in source["obligations"] if o.get("measurability") == "declared_not_measured")
    if "mode" in kind:  # a judged rule that is not also a declared one
        del row["measurability"], row["evidence_instrument"]
    row.update(kind, **member)
    shutil.copytree(EVERYDAY, tmp_path, dirs_exist_ok=True)
    (tmp_path / "pack-source.yaml").write_text(yaml.safe_dump(source, sort_keys=False, allow_unicode=True))
    with pytest.raises(PackDefinitionError, match="cites no check"):
        load_pack_dir(tmp_path)
