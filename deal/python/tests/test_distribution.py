# SPDX-License-Identifier: Apache-2.0
"""The distribution can be published and stands on the store alone."""
import importlib.metadata
from pathlib import Path


def test_the_distribution_requires_no_direct_reference() -> None:
    # PyPI refuses an upload whose metadata holds one.
    required = importlib.metadata.requires("actionstate-deal")
    assert required and not [r for r in required if "@" in r]


def test_the_distribution_does_not_require_capsule_evidencebook() -> None:
    required = importlib.metadata.requires("actionstate-deal") or []
    assert not [r for r in required if r.lower().startswith("capsule-evidencebook")]


def test_the_distribution_carries_both_license_texts() -> None:
    # standard_history_card.py is BSD-3-Clause; the rest is Apache-2.0.
    dist = importlib.metadata.distribution("actionstate-deal")
    assert dist.metadata["License-Expression"] == "Apache-2.0 AND BSD-3-Clause"
    # The dist-info's licenses folder, found beside the metadata (an editable install's RECORD does not list it).
    folder = dist.locate_file(f"actionstate_deal-{dist.version}.dist-info/licenses")
    shipped = {p.name for p in Path(folder).iterdir()}
    assert {"LICENSE", "LICENSE-BSD-3-Clause"} <= shipped
