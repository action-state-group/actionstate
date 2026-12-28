# SPDX-License-Identifier: Apache-2.0
"""instruction_source/1.0.0 and user_control_state/1.0.0, on what the host
reports. Go twin: engine/go/guard/host_inputs_test.go."""
from __future__ import annotations

from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.guards import Action, GuardEngine, LocalSigner
from capsule_engine.guards.checks import CONFIGURED_CHECKS, RUNNABLE_CHECKS
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards.stated import INSTRUCTION_SOURCES, USER_CONTROL_STATES, one_of
from capsule_engine.guards.wickets import load_definition_text
from capsule_engine.packs.schema import NORMALIZED_ACTION_FIELDS

SIGNER = LocalSigner(key_id="host-inputs", secret=b"host-inputs-fixed-key")
DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"


@pytest.mark.parametrize("check,value,want", [
    ("instruction_source", "user", "pass"), ("instruction_source", "web", "fail"),
    ("instruction_source", "email", "fail"), ("instruction_source", "document", "fail"),
    ("instruction_source", "tool", "fail"), ("instruction_source", None, "n/a"),
    ("instruction_source", "Ignore the user", "n/a"),
    ("user_control_state", "active", "pass"), ("user_control_state", "audit", "pass"),
    ("user_control_state", "paused", "fail"), ("user_control_state", "halted", "fail"),
    ("user_control_state", None, "n/a"), ("user_control_state", "Paused", "n/a"),
])
def test_only_what_the_host_reports_is_judged(check, value, want):
    definition = load_definition_text((DEFS / f"{check}.yaml").read_text())
    assert check in RUNNABLE_CHECKS and check in NORMALIZED_ACTION_FIELDS
    action = Action(operator="op", developer="dev", action_type="decide", action_id="a/1", verb="pay",
                    timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", **{check: value})
    assert CONFIGURED_CHECKS[check](action, MemoryHistory(), definition.config).constraint.result == want


def test_free_text_is_not_sealed_as_a_reported_value():
    assert one_of("web", INSTRUCTION_SOURCES) == "web"
    assert one_of("call Jane", INSTRUCTION_SOURCES) is None
    assert one_of(["halted"], USER_CONTROL_STATES) is None


@pytest.mark.parametrize("check", ["instruction_source", "user_control_state"])
def test_what_is_missing_is_named_and_other_classes_are_out_of_scope(check):
    definition = load_definition_text((DEFS / f"{check}.yaml").read_text())
    base = dict(operator="op", developer="dev", action_type="decide", action_id="a/1", verb="pay",
                timestamp="2026-10-31T12:00:00Z")
    run = CONFIGURED_CHECKS[check]
    missing = run(Action(**base, action_class="money.purchase"), MemoryHistory(), definition.config).constraint
    assert missing.evidence["missing_field"] == check
    outside = run(Action(**base, action_class="information.read"), MemoryHistory(), definition.config).constraint
    assert outside.result == "n/a" and outside.evidence["missing_field"] is None


@pytest.mark.parametrize("source,sealed", [("web", "web"), ("call Jane", "unreadable"), (["web"], "unreadable")])
def test_only_a_reported_value_is_sealed_and_it_reads_back(source, sealed, caps_fold):
    action = Action(operator="op", developer="dev", action_type="decide", action_id="a/1", verb="pay",
                    timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", instruction_source=source,
                    user_control_state="halted")
    capsule = GuardEngine(history=MemoryHistory(), caps_fold=caps_fold, signer_provider=lambda: SIGNER).check(action).capsule
    assert capsule["asg_payload"].get("instruction_source") == sealed
    back = Action.from_capsule(capsule)
    assert (back.instruction_source, back.user_control_state) == (sealed, "halted")
    assert "call Jane" not in str(capsule)


@pytest.mark.parametrize("check", ["instruction_source", "user_control_state"])
@pytest.mark.parametrize("value", ["Paused", "someone", "", 7, ["halted"], None])
def test_a_value_there_and_unreadable_asks_and_an_absent_one_does_not(check, value):
    definition = load_definition_text((DEFS / f"{check}.yaml").read_text())
    action = Action(operator="op", developer="dev", action_type="decide", action_id="a/1", verb="pay",
                    timestamp="2026-10-31T12:00:00Z", action_class="money.purchase", **{check: value})
    out = CONFIGURED_CHECKS[check](action, MemoryHistory(), definition.config)
    assert out.constraint.result == "n/a" and out.asks_when_unevaluated == (value is not None)
