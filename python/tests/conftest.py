# SPDX-License-Identifier: BSD-3-Clause
"""Leaves out, with a stated reason, what cannot run without agent-action-capsule's generator scripts
(actionstate#3311): the tests whose generators import them. CI puts a checkout of agent-action-capsule's
``python`` and ``python/scripts`` on PYTHONPATH, so there everything runs."""
from __future__ import annotations

import importlib.util

import pytest

MODULES = ("generate_interop_profile_v0_vectors", "generate_anchor_witness_v1_vectors")
MISSING = [m for m in MODULES if importlib.util.find_spec(m) is None]
WHY = ("needs agent-action-capsule's generator scripts: put its python and python/scripts on PYTHONPATH "
       "(the python job in ci.yml does)")

# A module that imports a generator at its top cannot be collected at all.
NOT_COLLECTED = "test_inference_service_history_verdicts_v0_vectors.py"
# Elsewhere only the tests that run a generator need the scripts.
RUNS_A_GENERATOR = {
    "test_card_registration_v0_vectors.py": {"test_corpus_regenerates_byte_for_byte"},
    "test_deal_reconcile_v0_vectors.py": {"test_generator_is_deterministic_and_reproduces_every_file"},
    "test_inference_service_history_v0_interop_v1_vectors.py": {
        "test_generator_is_deterministic_and_reproduces_every_file"},
    "test_inference_service_history_v0_vectors.py": {"test_generator_is_deterministic_and_reproduces_every_file"},
    "test_inference_service_history_v1_vectors.py": {
        "test_the_directory_is_regenerated_byte_for_byte", "test_the_generator_withholds_by_hand_as_the_rule_says"},
    "test_inference_service_history_v2_vectors.py": {
        "test_base_generator_is_deterministic_and_reproduces_every_file",
        "test_the_directory_is_regenerated_byte_for_byte", "test_the_generator_withholds_by_hand_as_the_rule_says"},
    "test_inference_service_history_v3_vectors.py": {"test_the_directory_is_regenerated_byte_for_byte"},
    "test_personal_history_basic_v0_vectors.py": {"test_generator_is_deterministic_and_reproduces_every_file"},
    "test_personal_history_outcome_v0_vectors.py": {"test_generator_is_deterministic_and_reproduces_every_file"},
}

collect_ignore = [NOT_COLLECTED] if MISSING else []


def pytest_collection_modifyitems(items):
    if not MISSING:
        return
    for item in items:
        if getattr(item, "originalname", item.name) in RUNS_A_GENERATOR.get(item.path.name, ()):
            item.add_marker(pytest.mark.skip(reason=WHY))


def pytest_terminal_summary(terminalreporter):
    if MISSING:
        terminalreporter.write_line(f"NOT RUN: {NOT_COLLECTED} and the generator tests: {WHY}")
