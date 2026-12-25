# SPDX-License-Identifier: BSD-3-Clause
"""Leaves out, with a stated reason, what cannot run without agent-action-capsule's generator scripts
(actionstate#3311): the tests whose generators import them. CI's company-specs job puts a checkout of
agent-action-capsule's ``python`` and ``python/scripts`` on PYTHONPATH, so there everything runs. Give absolute
paths: some generators run from another directory."""
from __future__ import annotations

import importlib.util

import pytest

INTEROP = "generate_interop_profile_v0_vectors"
ANCHOR = "generate_anchor_witness_v1_vectors"
MISSING = {m for m in (INTEROP, ANCHOR) if importlib.util.find_spec(m) is None}


def why(module: str) -> str:
    return (f"needs agent-action-capsule's {module}: put its python and python/scripts on PYTHONPATH "
            "(as ci.yml's company-specs job does)")


# A module that imports a generator at its top cannot be collected at all.
NOT_COLLECTED = "test_inference_service_history_verdicts_v0_vectors.py"
BYTE_FOR_BYTE = "test_generator_is_deterministic_and_reproduces_every_file"
DIRECTORY = "test_the_directory_is_regenerated_byte_for_byte"
BY_HAND = "test_the_generator_withholds_by_hand_as_the_rule_says"
# Elsewhere only the tests that run a generator need its module: file -> (module, tests).
RUNS_A_GENERATOR = {
    "test_card_registration_v0_vectors.py": (ANCHOR, {"test_corpus_regenerates_byte_for_byte"}),
    "test_deal_reconcile_v0_vectors.py": (INTEROP, {BYTE_FOR_BYTE}),
    "test_inference_service_history_v0_interop_v1_vectors.py": (INTEROP, {BYTE_FOR_BYTE}),
    "test_inference_service_history_v0_vectors.py": (INTEROP, {BYTE_FOR_BYTE}),
    "test_inference_service_history_v1_vectors.py": (INTEROP, {DIRECTORY, BY_HAND}),
    "test_inference_service_history_v2_vectors.py": (
        INTEROP, {"test_base_generator_is_deterministic_and_reproduces_every_file", DIRECTORY, BY_HAND}),
    "test_inference_service_history_v3_vectors.py": (INTEROP, {DIRECTORY}),
    "test_personal_history_basic_v0_vectors.py": (INTEROP, {BYTE_FOR_BYTE}),
    "test_personal_history_outcome_v0_vectors.py": (INTEROP, {BYTE_FOR_BYTE}),
}

collect_ignore = [NOT_COLLECTED] if INTEROP in MISSING else []


def pytest_collection_modifyitems(items):
    for item in items:
        module, tests = RUNS_A_GENERATOR.get(item.path.name, (None, ()))
        if module in MISSING and getattr(item, "originalname", item.name) in tests:
            item.add_marker(pytest.mark.skip(reason=why(module)))


def pytest_terminal_summary(terminalreporter):
    if MISSING:
        left_out = f" {NOT_COLLECTED} and" if INTEROP in MISSING else ""
        terminalreporter.write_line(
            f"NOT RUN:{left_out} the tests that run a generator: " + "; ".join(why(m) for m in sorted(MISSING)))
