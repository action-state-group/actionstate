# SPDX-License-Identifier: Apache-2.0
"""The newer recurring charge, changed account and watched rail definitions
also check a purchase; their earlier versions do not."""
from __future__ import annotations

from pathlib import Path

import pytest

import capsule_engine
from capsule_engine.guards.wickets import load_definition_text

DEFS = Path(capsule_engine.__file__).parent / "guards" / "wickets" / "catalog_defs"


def _classes(name: str) -> set[str]:
    return set(load_definition_text((DEFS / name).read_text()).config["action_classes"])


@pytest.mark.parametrize("new,old", [
    ("recurring_charge.v1.2.yaml", "recurring_charge.v1.1.yaml"),
    ("counterparty_identity_change.v1.2.yaml", "counterparty_identity_change.v1.1.yaml"),
    ("destination_rail.v1.1.yaml", "destination_rail.yaml"),
])
def test_the_new_version_adds_purchases_and_nothing_else(new, old):
    assert _classes(new) == _classes(old) | {"money.purchase"}
    assert "money.purchase" not in _classes(old)
