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

import pytest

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


@pytest.mark.parametrize("tty", [True, False])
def test_a_refusal_said_to_the_person_prints_no_object_at_a_terminal(monkeypatch, capsys, tty):
    monkeypatch.setattr(sys.stdout, "isatty", lambda: tty)
    r1.say("not_set_up", person_has_it=True)
    assert capsys.readouterr().out == ("" if tty else r1.text(r1.failure("not_set_up")) + "\n")
    r1.say("not_set_up")  # every other failure keeps its object, at a terminal too
    assert capsys.readouterr().out == r1.text(r1.failure("not_set_up")) + "\n"


@pytest.mark.parametrize("rc,lines", [(2, 0), (1, 1)])
def test_a_reopen_adds_no_second_object_after_the_windows_own_refusal(monkeypatch, capsys, rc, lines):
    import testbed
    monkeypatch.setattr(testbed, "config", lambda: {"rail": "fake", "agents": "desktop", "witness": "hosted"})
    monkeypatch.setattr(testbed, "read_env", lambda path: {})
    monkeypatch.setattr(testbed, "run_env", lambda witness: {})
    monkeypatch.setattr(testbed.subprocess, "run", lambda *a, **k: type("Done", (), {"returncode": rc})())
    monkeypatch.setenv("ARD_RAIL", "fake")
    assert testbed.main(["reopen"]) == rc
    assert len(capsys.readouterr().out.splitlines()) == lines
