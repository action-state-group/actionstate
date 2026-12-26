# SPDX-License-Identifier: Apache-2.0
"""A port the demo picks cannot be lost between the pick and the bind (evidencebook#2835)."""
from __future__ import annotations

import socket
import subprocess
import sys
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parent
sys.path[:0] = [str(HERE.parent), str(HERE.parent / "hosted"), str(HERE.parent / "ucp"), str(HERE)]

import countersigner  # noqa: E402
import server  # noqa: E402


def _take(port: int) -> None:
    with socket.socket() as s:
        s.bind(("127.0.0.1", port))


def test_the_countersigner_hands_its_child_the_bound_socket(tmp_path, monkeypatch):
    seen = {}

    def popen(argv, **kw):
        port = seen["held"].getsockname()[1]
        with pytest.raises(OSError):
            _take(port)
        assert argv[argv.index("--fd") + 1] == str(seen["held"].fileno()) and kw["pass_fds"] == (seen["held"].fileno(),)
        assert "--port" not in argv
        raise RuntimeError("seen")

    real = countersigner._bound_socket
    monkeypatch.setattr(countersigner, "_bound_socket", lambda: seen.setdefault("held", real()))
    monkeypatch.setattr(countersigner.subprocess, "Popen", popen)
    monkeypatch.setattr(countersigner, "_python", lambda *a: "python")
    monkeypatch.setattr(countersigner, "_keys", lambda d: ("seed", "key"))
    for name in ("_certificate", "_ca_bundle", "stop"):
        monkeypatch.setattr(countersigner, name, lambda *a: None)
    monkeypatch.setattr(countersigner, "directory", lambda key: {})
    monkeypatch.setattr(countersigner, "issuers", lambda parties: [])
    with pytest.raises(RuntimeError, match="seen"):
        countersigner.start(tmp_path, [])
    assert seen["held"].fileno() == -1  # the parent let go of its copy


def test_the_inherited_socket_is_one_uvicorn_serves_on():
    pytest.importorskip("uvicorn")
    import time
    import urllib.request

    with countersigner._bound_socket() as held:
        port = held.getsockname()[1]
        child = subprocess.Popen(
            [sys.executable, "-c", "import sys,uvicorn\nasync def app(s,r,send):\n    if s['type']=='http':\n"
             "        await send({'type':'http.response.start','status':200,'headers':[]});"
             "await send({'type':'http.response.body','body':b'ok'})\nuvicorn.run(app,fd=int(sys.argv[1]),lifespan='off')",
             str(held.fileno())], pass_fds=(held.fileno(),))
    try:
        for _ in range(100):
            try:
                assert urllib.request.urlopen(f"http://127.0.0.1:{port}", timeout=2).read() == b"ok"
                break
            except OSError:
                time.sleep(0.1)
        else:
            pytest.fail("nothing served on the inherited socket")
    finally:
        child.kill()
        child.wait()


def test_book_serve_is_tried_again_on_another_port_when_the_first_is_taken(tmp_path):
    taken, holders = [], []

    class Cases:
        def start_serve(self, home, port, endpoint):
            if not taken:  # another process takes the port first
                holders.append(socket.socket())
                holders[0].bind(("127.0.0.1", port))
                holders[0].listen()
            taken.append(port)
            try:
                _take(port)
            except OSError:
                raise SystemExit("book serve stopped at start (exit 1)")
            return "child"

    try:
        child, port = server.start_serve_on_a_free_port(Cases(), tmp_path, "https://cases.example")
    finally:
        for h in holders:
            h.close()
    assert child == "child" and len(taken) == 2 and port == taken[1] != taken[0]


def test_book_serve_that_never_starts_is_reported(tmp_path):
    class Cases:
        def start_serve(self, home, port, endpoint):
            raise SystemExit("book serve stopped at start (exit 2)")

    with pytest.raises(SystemExit, match="exit 2"):
        server.start_serve_on_a_free_port(Cases(), tmp_path, "https://cases.example")


def test_book_serve_that_never_answers_is_not_waited_for_again(tmp_path):
    calls = []

    class Cases:
        def start_serve(self, home, port, endpoint):
            calls.append(port)
            raise SystemExit("book serve did not answer its manifest within 120 s")

    with pytest.raises(SystemExit, match="did not answer"):
        server.start_serve_on_a_free_port(Cases(), tmp_path, "https://cases.example")
    assert len(calls) == 1
