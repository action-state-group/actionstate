# SPDX-License-Identifier: Apache-2.0
"""The R1 failure object on the demo's operator commands (evidencebook#2591): each row of the Failures table of
skills/ard-operator/SKILL.md prints it as the last line of stdout. The rows that run inside a stage are asserted where
those runs are (test_no_assessable_seller.py, test_seed_hosted.py, test_testbed.py). No binary is run."""
from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path

import r1

ARD = Path(__file__).resolve().parents[1]


def _run(tmp_path, *argv: str) -> tuple[int, str]:
    env = {"PATH": os.environ["PATH"], "HOME": str(tmp_path), "PYTHONDONTWRITEBYTECODE": "1"}
    done = subprocess.run(argv, capture_output=True, text=True, env=env, cwd=tmp_path, timeout=60)
    lines = done.stdout.strip().splitlines()
    return done.returncode, lines[-1] if lines else ""


def test_an_unset_variable_is_not_set_up(tmp_path):
    for command in ("seed", "run"):
        assert _run(tmp_path, sys.executable, str(ARD / "demo.py"), command) == (1, r1.text(r1.failure("not_set_up")))
    assert _run(tmp_path, sys.executable, str(ARD / "goose" / "open-windows.py")) == (2, r1.text(r1.failure("not_set_up")))


def test_the_set_up_scripts_literal_is_the_helpers_object(tmp_path):
    code, last = _run(tmp_path, "bash", str(ARD / "setup.sh"), "--no-such-option")
    assert code == 1 and json.loads(last) == r1.failure("input")
