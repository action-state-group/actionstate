# SPDX-License-Identifier: Apache-2.0
"""The seen-before check's notes reach whoever asked, through the MCP tool
``intent_declare``, so they speak of no reader (actionstate#3382). The note is
not part of the sealed record."""
from __future__ import annotations

from dataclasses import replace
from pathlib import Path

import pytest

from capsule_engine.folds.loader import load_definition_file as load_fold
from capsule_engine.guards import Action, LocalSigner
from capsule_engine.guards.capsule import ALLOW, build_decision_capsule
from capsule_engine.guards.checks import check_counterparty_seen_before, check_recipient_seen_before
from capsule_engine.guards.history import MemoryHistory

ROOT = Path(__file__).parent.parent / "capsule_engine"
FOLD = load_fold(ROOT / "folds" / "catalog_defs" / "counterparty.seen_before.yaml")
CHECKS = {"counterparty": check_counterparty_seen_before, "recipient": check_recipient_seen_before}
SIGNER = LocalSigner(key_id="k1", secret=b"s1")


def _action(n: int) -> Action:
    return Action(
        verb="buy", operator="household", developer="assistant@v1", action_class="money.purchase",
        amount_minor=1_500, currency="EUR", target="merchant/ref-1",
        timestamp=f"2026-10-0{n}T09:00:00Z", action_id=f"buy/{n}",
    )


def _capsule(n: int, constraints=()) -> dict:
    return build_decision_capsule(
        action=_action(n), outcome=ALLOW, constraints=constraints, signer=SIGNER, checkpoint={}
    )


def _check(noun: str, history: MemoryHistory):
    return CHECKS[noun](_action(3), history, definition=FOLD, action_classes=["money.purchase"]).constraint


@pytest.mark.parametrize("noun", CHECKS)
def test_first_time_note(noun):
    note = _check(noun, MemoryHistory())
    assert note.result == "fail"
    assert note.reason == f"first-time {noun}: no accepted prior action"


@pytest.mark.parametrize("noun", CHECKS)
def test_repeat_note(noun):
    note = _check(noun, MemoryHistory([_capsule(1), _capsule(2)]))
    assert note.result == "pass"
    assert note.reason == f"repeat {noun}: 2 accepted prior action(s)"


@pytest.mark.parametrize("noun", CHECKS)
def test_the_note_is_not_sealed(noun):
    note = _check(noun, MemoryHistory())
    other = replace(note, reason="other words")
    sealed, reworded = _capsule(3, [note]), _capsule(3, [other])
    assert sealed == reworded
    assert sealed["capsule_id"] == reworded["capsule_id"]
