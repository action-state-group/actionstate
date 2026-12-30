# SPDX-License-Identifier: Apache-2.0
"""The Python program's two names (actionstate#3886): `capsule-engine-py`, and
`capsule-engine`, which the Go program keeps and this one will drop."""
from __future__ import annotations

import sys

import pytest

from capsule_engine import __version__
from capsule_engine.cli import main


def run(monkeypatch, capsys, program: str, *argv: str):
    monkeypatch.setattr(sys, "argv", [f"/venv/bin/{program}", *argv])
    code = main()
    out, err = capsys.readouterr()
    return code, out, err


@pytest.mark.parametrize("program", ["capsule-engine-py", "capsule-engine", "capsule-engine.exe"])
def test_version_says_which_program_it_is(monkeypatch, capsys, program):
    code, out, _ = run(monkeypatch, capsys, program, "--version")
    assert (code, out) == (0, f"capsule-engine-py {__version__} (Python)\n")


def test_only_the_old_name_says_it_will_go_and_only_on_stderr(monkeypatch, capsys):
    new = run(monkeypatch, capsys, "capsule-engine-py", "constraints", "list")
    old = run(monkeypatch, capsys, "capsule-engine", "constraints", "list")
    assert new[0] == old[0] == 0
    assert old[1] == new[1], "stdout is the same under both names"
    assert "will go" not in new[2]
    assert "will go, not before actionstate 0.54.0: use capsule-engine-py" in old[2]


@pytest.mark.parametrize("argv, command", [
    (("admission", "evaluate", "--pack", "p.json"), "admission"),
    (("pack", "compile", "src"), "pack"),
    (("outcomes", "check"), "outcomes"),
    (("negotiation", "validate"), "negotiation"),
    (("guard", "check"), "guard check"),
])
def test_a_go_only_command_names_the_go_program(monkeypatch, capsys, argv, command):
    code, out, err = run(monkeypatch, capsys, "capsule-engine-py", *argv)
    assert (code, out) == (2, "")
    assert f"`{command}` is not in the Python engine (/venv/bin/capsule-engine-py)" in err
    assert "engine/go/cmd/capsule-engine" in err


def test_a_call_with_arguments_is_not_the_old_name(capsys):
    assert main(["--version"]) == 0
    assert capsys.readouterr().err == ""
