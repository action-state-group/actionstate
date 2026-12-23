# SPDX-License-Identifier: Apache-2.0
"""The distribution can be published and stands on the store alone."""
import importlib.metadata


def test_the_distribution_requires_no_direct_reference() -> None:
    # PyPI refuses an upload whose metadata holds one.
    required = importlib.metadata.requires("actionstate-deal")
    assert required and not [r for r in required if "@" in r]


def test_the_distribution_does_not_require_capsule_evidencebook() -> None:
    required = importlib.metadata.requires("actionstate-deal") or []
    assert not [r for r in required if r.lower().startswith("capsule-evidencebook")]


def test_the_distribution_carries_both_license_texts() -> None:
    # standard_history_card.py is BSD-3-Clause, the public suffix tables are MPL-2.0; the rest is Apache-2.0.
    dist = importlib.metadata.distribution("actionstate-deal")
    assert dist.metadata["License-Expression"] == "Apache-2.0 AND BSD-3-Clause AND MPL-2.0"
    # The metadata names each license file the build put in the dist-info's licenses folder.
    shipped = set(dist.metadata.get_all("License-File") or [])
    assert {"LICENSE", "LICENSE-BSD-3-Clause"} <= shipped
