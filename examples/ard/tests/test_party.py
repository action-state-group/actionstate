# SPDX-License-Identifier: Apache-2.0
"""Which capsulectl a party runs (evidencebook-skills#1129): setup.sh installs it in ~/.local/bin, which a person's
terminal on a fresh Mac does not have on its PATH."""
from __future__ import annotations

import threading
from pathlib import Path

import pytest

import party


def _stub(folder: Path, name: str, mode: int = 0o755) -> Path:
    """A capsulectl stand-in that answers with which one it is and the HOME it was given."""
    folder.mkdir(parents=True, exist_ok=True)
    path = folder / "capsulectl"
    path.write_text(f'#!/bin/sh\nprintf \'{{"ran": "{name}", "home": "%s"}}\' "$HOME"\n')
    path.chmod(mode)
    return path


@pytest.fixture
def mac(tmp_path, monkeypatch):
    """A person's HOME and a PATH without ~/.local/bin, and a party whose own folder is elsewhere."""
    home, on_path = tmp_path / "home", tmp_path / "path"
    on_path.mkdir()
    monkeypatch.setenv("HOME", str(home))
    monkeypatch.setenv("PATH", str(on_path))
    monkeypatch.delenv("CAPSULECTL", raising=False)
    p = party.Party.__new__(party.Party)
    p.dir, p._lock = tmp_path / "maya", threading.Lock()
    p.dir.mkdir()
    return p, home / ".local" / "bin", on_path


def test_the_installed_capsulectl_runs_when_none_is_named_or_on_the_path(mac):
    p, installed, _ = mac
    _stub(installed, "installed")
    assert p.core("profile") == {"ran": "installed", "home": str(p.dir)}


def test_a_named_capsulectl_wins_over_the_path_which_wins_over_the_installed_one(mac, tmp_path, monkeypatch):
    p, installed, on_path = mac
    _stub(installed, "installed")
    _stub(on_path, "path")
    assert p.core("profile")["ran"] == "path"
    monkeypatch.setenv("CAPSULECTL", str(_stub(tmp_path / "named", "named")))
    assert p.core("profile")["ran"] == "named"


def test_a_path_the_caller_gives_is_the_one_searched(mac, tmp_path):
    p, _, on_path = mac
    _stub(on_path, "path")
    _stub(tmp_path / "given", "given")
    assert p.core("profile", env={"PATH": str(tmp_path / "given")})["ran"] == "given"


@pytest.mark.parametrize("mode", [None, 0o644])
def test_with_no_runnable_capsulectl_the_party_refuses_saying_so(mac, mode):
    p, installed, _ = mac
    if mode:
        _stub(installed, "installed", mode)
    with pytest.raises(party.Refused, match="capsulectl is not installed: install capsulectl .* or set CAPSULECTL"):
        p.core("profile")
