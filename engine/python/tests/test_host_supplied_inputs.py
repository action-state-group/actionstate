# SPDX-License-Identifier: Apache-2.0
"""instruction_source/1.0.0 and user_control_state/1.0.0, on what the host
reports. Go twin: engine/go/guard/host_inputs_test.go."""
from __future__ import annotations

from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.guards import Action
from capsule_engine.guards.checks import CONFIGURED_CHECKS, RUNNABLE_CHECKS
from capsule_engine.guards.history import MemoryHistory
from capsule_engine.guards.stated import INSTRUCTION_SOURCES, USER_CONTROL_STATES, one_of
from capsule_engine.guards.wickets import load_definition_text
from capsule_engine.packs.schema import NORMALIZED_ACTION_FIELDS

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
