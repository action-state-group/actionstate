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
