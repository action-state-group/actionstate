# SPDX-License-Identifier: BSD-3-Clause
"""Leaves out, with a stated reason, the tests whose generators import agent-action-capsule's scripts when those
scripts are not on the path (actionstate#3311). CI puts a checkout's ``python`` and ``python/scripts`` on
PYTHONPATH."""
from __future__ import annotations

import importlib.util

NEEDS_AAC_SCRIPTS = ["test_inference_service_history_verdicts_v0_vectors.py"]
MISSING = importlib.util.find_spec("generate_interop_profile_v0_vectors") is None

collect_ignore = NEEDS_AAC_SCRIPTS if MISSING else []


def pytest_terminal_summary(terminalreporter):
    if MISSING:
        terminalreporter.write_line(
            f"NOT RUN: {', '.join(NEEDS_AAC_SCRIPTS)}: put agent-action-capsule's python and python/scripts "
            "on PYTHONPATH (the python job in ci.yml does)")
