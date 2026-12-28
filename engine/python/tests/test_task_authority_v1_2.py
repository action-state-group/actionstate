# SPDX-License-Identifier: Apache-2.0
"""task_authority/1.2.0 covers sending, publishing, deleting, cancelling,
refunding and disclosing; 1.0.0 and 1.1.0 do not."""
from __future__ import annotations

from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.guards.wickets import load_definition_text

DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"
ADDED = {"communication.send", "communication.publish", "data.delete", "booking.cancel", "money.refund",
         "disclosure.personal", "disclosure.secret"}


def _classes(name: str) -> set[str]:
    return set(load_definition_text((DEFS / name).read_text()).config["action_classes"])


def test_1_2_is_1_1_and_the_added_classes():
    assert _classes("task_authority.v1.2.yaml") == _classes("task_authority.v1.1.yaml") | ADDED


@pytest.mark.parametrize("name", ["task_authority.yaml", "task_authority.v1.1.yaml"])
def test_the_earlier_versions_hold_none_of_them(name):
    assert not _classes(name) & ADDED
