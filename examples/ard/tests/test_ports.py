# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2533: two runs on one machine never collide on the stage's ports."""
from __future__ import annotations

import json
import os
import signal
import socket
import subprocess
import sys
import time
import urllib.request
from pathlib import Path

import pytest

import _ports
import reset

HERE = Path(__file__).resolve().parents[1]


def test_the_allocator_covers_every_port_the_stage_listens_on(monkeypatch):
    monkeypatch.setenv("ARD_STAGE_PORT", "30000")
    assert sorted(p - 30000 for p in reset.demo_ports()) == list(_ports.OFFSETS)


@pytest.mark.parametrize("offset", _ports.OFFSETS)
def test_a_base_with_any_one_port_taken_is_passed_over(monkeypatch, offset):
    first = _ports.free_base()
    _ports.release(first)
    with socket.socket() as held:
        held.bind(("127.0.0.1", first + offset))
        second = _ports.free_base()
        while {second + o for o in _ports.OFFSETS} & {first + o for o in _ports.OFFSETS}:
            second = _ports.free_base()
        _ports.release(second)
        bases = iter([first // _ports.BLOCK, second // _ports.BLOCK])
        monkeypatch.setattr(_ports.random, "randrange", lambda *a: next(bases))
        assert _ports.free_base() == second


def test_a_port_handed_out_is_not_handed_out_again_while_this_process_lives(monkeypatch):
    port = _ports.free_port()
    assert _ports.SINGLES <= port < _ports.TOP <= 32768
    other = next(p for p in range(_ports.SINGLES, _ports.TOP) if p != port and _ports._claim(p, (0,)))
    _ports.release(other)
    picks = iter([port, other])
    monkeypatch.setattr(_ports.random, "randrange", lambda *a: next(picks))
    assert _ports.free_port() == other
    for p in (port, other):
        _ports.release(p)


@pytest.mark.skipif(not (os.environ.get("CAPSULECTL_DEAL") and os.environ.get("ARD_EVIDENCEBOOK")),
                    reason="the stage needs capsulectl-deal and an evidencebook checkout")
def test_two_stages_serve_at_once_each_on_its_own_ports(tmp_path):
    bases = [_ports.free_base()]
    while len(bases) < 2:
        base = _ports.free_base()
        if not {base + o for o in _ports.OFFSETS} & {bases[0] + o for o in _ports.OFFSETS}:
            bases.append(base)
    env = {k: v for k, v in os.environ.items() if k != "ARD_SCENARIO"}
    stages = [subprocess.Popen([sys.executable, str(HERE / "stage.py"), str(tmp_path / str(base))], stdin=subprocess.DEVNULL,
                               stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True,
                               env={**env, "ARD_STAGE_PORT": str(base), "ARD_WITNESS": "off", "ARD_TRANSPORT": "mcp",
                                   "PYTHONFAULTHANDLER": "1"})
              for base in bases]
    try:
        for base, stage in zip(bases, stages):
            deadline = time.monotonic() + 60
            while True:
                assert stage.poll() is None, stage.stderr.read()
                try:
                    with urllib.request.urlopen(f"http://127.0.0.1:{base}/adjudicator/rules", timeout=1) as r:
                        assert r.status == 200
                    break
                except OSError:
                    assert time.monotonic() < deadline, "the stage did not start"
                    time.sleep(0.2)
            for offset in _ports.OFFSETS:
                socket.create_connection(("127.0.0.1", base + offset), timeout=2).close()
    finally:
        for stage in stages:
            stage.terminate()
        stuck = []  # every stage is waited for and ended, whichever of them hangs
        for stage in stages:
            try:
                stage.wait(30)
            except subprocess.TimeoutExpired:  # say where it stands (evidencebook#2755): faulthandler dumps on SIGABRT
                stage.send_signal(signal.SIGABRT)
                try:
                    stuck.append(stage.communicate(timeout=30)[1])
                except subprocess.TimeoutExpired:
                    stage.kill()
                    stuck.append(stage.communicate(timeout=30)[1])
        assert not stuck, "a stage did not stop on SIGTERM:\n" + "\n".join(stuck)
