# SPDX-License-Identifier: Apache-2.0
"""``demo.py reset``: it refuses unsafe targets and a running Goose, stops only Python running the demo's own scripts
while holding the home's own lock files, refuses if anything else holds the home or listens on the demo's ports,
deletes the home, and clears Goose's recipe trust. Real processes stand in for the stage and the servers; no Goose."""
from __future__ import annotations

import json
import os
import random
import re
import shutil
import signal
import socket
import subprocess
import sys
import time
import types
from pathlib import Path

import pytest

import reset

needs_lsof = pytest.mark.skipif(not shutil.which("lsof"), reason="reset finds the home's holders with lsof")


def _bindable(port: int) -> bool:
    with socket.socket() as s:
        try:
            s.bind(("127.0.0.1", port))
        except OSError:
            return False
        return True


def _use_free_demo_ports(monkeypatch) -> None:
    """Point the demo at a relay and stage port whose ports (``reset.demo_ports``, and the relay) are free, chosen where no other
    test process listens. Reset refuses when anything else listens on those ports, and under pytest-xdist the other
    workers listen on ports the OS hands out from its ephemeral range (from 32768 on Linux, 49152 on macOS), so a port
    from that range, or one of the stage's ports beside it, can be taken by another worker mid-test (#267). Each
    worker draws from a band of its own below 32768 instead."""
    worker = os.environ.get("PYTEST_XDIST_WORKER", "gw0")
    band = 20000 + (int(worker.removeprefix("gw") or 0) % 30) * 400
    for _ in range(100):
        relay = band + random.randrange(0, 400 - 23)
        monkeypatch.setenv("ARD_RELAY_PORT", str(relay))
        monkeypatch.setenv("ARD_STAGE_PORT", str(relay + 1))
        if all(map(_bindable, reset.demo_ports())):
            return
    raise RuntimeError(f"no free demo ports in {band}-{band + 399}")


# A stand-in blocks on its stdin pipe: it lives until the test kills it, and ends by itself only if pytest goes first.
def _holder(tmp: Path, script: str, *args: str, hold: Path | None = None, hold_dir: Path | None = None, cwd: Path | None = None,
            ignore_term: bool = False, listen: int | None = None, folder_name: str | None = None,
            options: tuple[str, ...] = ()) -> subprocess.Popen:
    """Python running a script named ``script`` with ``args``: holding ``hold`` open, working in ``cwd``, ignoring
    SIGTERM or listening on ``listen``, as asked."""
    code = "import signal, socket, sys\n"
    if ignore_term:
        code += "signal.signal(signal.SIGTERM, signal.SIG_IGN)\n"
    if hold:
        code += f"f = open({str(hold)!r}, 'a')\n"
    if hold_dir:  # a folder handle, as an app that has the folder open holds
        code += f"import os\nfd = os.open({str(hold_dir)!r}, os.O_RDONLY)\n"
    if listen:
        code += f"s = socket.socket(); s.bind(('127.0.0.1', {listen})); s.listen()\n"
    code += "print('up', flush=True)\nsys.stdin.read()\n"
    n = len(list((tmp / "scripts").glob("*"))) if (tmp / "scripts").exists() else 0
    folder = tmp / "scripts" / (folder_name or str(n))
    folder.mkdir(parents=True)
    (folder / script).write_text(code)
    p = subprocess.Popen([sys.executable, *options, str(folder / script), *args], cwd=cwd, stdout=subprocess.PIPE,
                         stdin=subprocess.PIPE, text=True)
    assert p.stdout.readline().strip() == "up"
    return p


def _done(*procs: subprocess.Popen) -> None:
    for p in procs:
        p.kill()
        p.wait()


MINE, DEMO_A, DEMO_B = "a" * 64, "b" * 64, "c" * 64
#: A recipe open-windows.py builds for Maya (paths made neutral, the skill text left out), and the name of the trust file
#: Goose Desktop 1.59.2 made when its link was opened and trusted (2026-11-25 09:10:13Z, on the Mac of the by-hand run).
_REAL_LOGIN_HOME = reset._login_home  # conftest replaces it for each test
FIXTURE = Path(__file__).parent / "fixtures" / "goose-trust-recipe.json"
FIXTURE_HASH = "9da4a35c36d5212244208afcf1dfd3f7efb54c33b5dc0aee0925fe406b515425"


@pytest.fixture
def mac(tmp_path, monkeypatch):
    """A home, a user folder with Goose's recipe trust, its settings and two saved recipes, and free demo ports."""
    monkeypatch.setenv("HOME", str(tmp_path / "user"))
    _use_free_demo_ports(monkeypatch)
    monkeypatch.setattr(reset, "goose_running", lambda: False)
    hashes = tmp_path / "user" / "Library" / "Application Support" / "Goose" / "recipe_hashes"
    hashes.mkdir(parents=True)
    for h in (MINE, DEMO_A, DEMO_B):
        (hashes / f"{h}.hash").write_text("2026-11-18T00:00:00Z")
    (hashes.parent / "settings.json").write_text("{}")
    saved = tmp_path / "user" / ".config" / "goose" / "recipes" / reset.SAVED_RECIPE
    saved.parent.mkdir(parents=True)
    saved.write_text("title: x")
    (saved.parent / "other.yaml").write_text("title: y")
    home = tmp_path / "ard"
    (home / "stage").mkdir(parents=True)
    root = tmp_path / "goose-root"  # the demo's Goose root notes the demo's two recipes; MINE is the person's own
    root.mkdir()
    (root / reset.DEMO_TRUST).write_text(json.dumps([DEMO_A, DEMO_B, "f" * 64]))  # f…: a noted recipe no longer trusted
    monkeypatch.setenv("ARD_GOOSE_ROOT", str(root))
    return home, hashes, saved


def test_the_stage_lock_name_is_the_stages_own():
    import stage

    assert reset.STAGE_LOCK == stage.STAGE_LOCK


def test_refuses_while_goose_runs_and_changes_nothing(mac, monkeypatch):
    home, hashes, saved = mac
    monkeypatch.setattr(reset, "goose_running", lambda: True)
    monkeypatch.setattr(reset, "goose_pids", lambda: [])  # never this computer's own Goose
    monkeypatch.setattr(reset, "GOOSE_WAIT_S", 0.2)
    with pytest.raises(reset.ResetRefused, match="still running after 0 s: quit it first"):
        reset.reset(home, say=lambda *_: None)
    assert home.exists() and len(list(hashes.glob("*.hash"))) == 3 and saved.exists()


@needs_lsof
def test_reset_waits_for_a_goose_that_is_still_quitting(mac, monkeypatch):
    # osascript -e 'quit app "Goose"' returns before Goose exits; the reset right after it must wait, not refuse
    home, hashes, _ = mac
    answers = iter([True, True, True])
    monkeypatch.setattr(reset, "goose_running", lambda: next(answers, False))
    monkeypatch.setattr(reset.time, "sleep", lambda s: None)
    assert reset.reset(home, say=lambda *_: None) == 0
    assert not home.exists() and _left(hashes) == [f"{MINE}.hash"]


def test_a_failed_goose_check_refuses(monkeypatch):
    monkeypatch.setattr(reset.subprocess, "run", lambda *a, **k: types.SimpleNamespace(returncode=3, stderr="boom", stdout=""))
    with pytest.raises(reset.ResetRefused, match="could not check whether Goose runs"):
        reset.goose_running()


def test_only_a_process_whose_executable_is_goose_counts_as_goose(monkeypatch):
    """#1014: pgrep -f lists any process whose arguments name the path, so reset said Goose ran when it did not."""
    ran = {"11": "/Applications/Goose.app/Contents/MacOS/Goose", "22": "/bin/zsh",
           "33": "/Applications/Goose.app/Contents/Frameworks/Goose Helper.app/Contents/MacOS/Goose Helper"}

    def run(cmd, **kw):
        out = "\n".join(ran) if cmd[0] == "pgrep" else ran.get(cmd[-1], "")
        return types.SimpleNamespace(returncode=0, stdout=out, stderr="")
    monkeypatch.setattr(reset.subprocess, "run", run)
    assert reset.goose_pids() == [11] and reset.goose_running()
    del ran["11"]
    assert not reset.goose_running()


def test_a_process_that_runs_but_cannot_be_named_refuses(monkeypatch):
    def run(cmd, **kw):
        return types.SimpleNamespace(returncode=0 if cmd[0] == "pgrep" else 1, stdout=str(os.getpid()) if cmd[0] == "pgrep" else "",
                                     stderr="operation not permitted")
    monkeypatch.setattr(reset.subprocess, "run", run)
    with pytest.raises(reset.ResetRefused, match="could not check whether Goose runs.*operation not permitted"):
        reset.goose_pids()


@needs_lsof
def test_a_lock_holder_that_goes_between_the_scan_and_the_refusal_does_not_refuse(mac, tmp_path):
    home, _, _ = mac
    lock = home / "stage" / reset.STAGE_LOCK
    lock.write_text("")
    reader = _holder(tmp_path, "tail.py", "-f", str(lock), hold=lock)
    _done(reader)
    reset._refuse_on({reader.pid: "a lock file of this home"}, {reader.pid}, home, set())  # gone: nothing to refuse on


def test_an_exited_process_not_yet_reaped_is_not_there():
    child = subprocess.Popen([sys.executable, "-c", "pass"])
    try:
        deadline = time.monotonic() + 10
        while reset._there(child.pid):
            assert time.monotonic() < deadline
            time.sleep(0.05)
        assert reset._alive(child.pid)  # it still takes a signal until it is reaped
    finally:
        child.wait()


@pytest.mark.parametrize("target", ["/", "HOME", "HOME_PARENT"])
def test_refuses_root_and_the_user_folder_before_anything(mac, target):
    home = {"/": Path("/"), "HOME": Path.home(), "HOME_PARENT": Path.home().parent}[target]
    with pytest.raises(reset.ResetRefused, match="your user folder or above"):
        reset.reset(home, say=lambda *_: None)


def test_refuses_a_symlinked_home(mac, tmp_path):
    home, _, _ = mac
    link = tmp_path / "ard-link"
    link.symlink_to(home)
    with pytest.raises(reset.ResetRefused, match="symbolic link"):
        reset.reset(link, say=lambda *_: None)
    assert home.exists()


def test_refuses_a_symlinked_lock_file(mac, tmp_path):
    home, _, _ = mac
    (tmp_path / "elsewhere.lock").write_text("")
    (home / "stage" / reset.STAGE_LOCK).symlink_to(tmp_path / "elsewhere.lock")
    with pytest.raises(reset.ResetRefused, match="not a plain file"):
        reset.reset(home, say=lambda *_: None)
    assert home.exists()


def test_refuses_when_lsof_is_missing(mac, monkeypatch):
    home, hashes, _ = mac
    monkeypatch.setattr(reset.shutil, "which", lambda name: None)
    with pytest.raises(reset.ResetRefused, match="lsof is needed"):
        reset.reset(home, say=lambda *_: None)
    assert home.exists() and len(list(hashes.glob("*.hash"))) == 3


def test_any_lsof_complaint_refuses(mac, monkeypatch):
    home, _, _ = mac
    monkeypatch.setattr(reset.shutil, "which", lambda name: "/usr/sbin/lsof")
    monkeypatch.setattr(reset.subprocess, "run",
                        lambda *a, **k: types.SimpleNamespace(returncode=0, stdout="p1\nfcwd\nn/x\n", stderr="lsof: WARNING: can't stat()"))
    with pytest.raises(reset.ResetRefused, match="lsof could not finish"):
        reset.reset(home, say=lambda *_: None)
    assert home.exists()


@needs_lsof
def test_stops_this_homes_stage_and_server_leaves_a_prefix_home_alone_and_clears_the_trust(mac, tmp_path):
    home, hashes, saved = mac
    sibling = home.parent / (home.name + "-2")  # a home whose path starts with this one's
    (sibling / "stage").mkdir(parents=True)
    stage = _holder(tmp_path, "stage.py", str(home), hold=home / "stage" / reset.STAGE_LOCK)  # as if started by hand
    server = _holder(tmp_path, "desktop_server.py", hold=home / ".desktop-maya.lock")
    other = _holder(tmp_path, "stage.py", str(sibling), hold=sibling / "stage" / reset.STAGE_LOCK)
    said = []
    try:
        assert reset.reset(home, say=said.append) == 0
        stage.wait(timeout=10), server.wait(timeout=10)
        assert other.poll() is None  # the other home's stage is not this home's
    finally:
        _done(stage, server, other)
    assert not home.exists() and sibling.exists()
    assert _left(hashes) == [f"{MINE}.hash"] and (hashes.parent / "settings.json").exists()  # only the demo's trust files
    assert not saved.exists() and (saved.parent / "other.yaml").exists()
    assert any("stopped stage.py and desktop_server.py on this home" in s for s in said)
    assert "Cleared Goose's trust in 2 of the demo's recipes, so each window asks Trust and Execute again; other recipes keep their trust." in said
    assert "Removed the saved Maya recipe." in said


@needs_lsof
def test_a_reader_of_a_lock_file_is_not_ours_and_is_not_killed(mac, tmp_path):
    home, _, _ = mac
    (home / "stage" / reset.STAGE_LOCK).write_text("")
    reader = _holder(tmp_path, "tail.py", "-f", str(home / "stage" / reset.STAGE_LOCK), hold=home / "stage" / reset.STAGE_LOCK)
    try:
        with pytest.raises(reset.ResetRefused, match=f"pid {reader.pid} .*a lock file of this home.*Nothing was changed"):
            reset.reset(home, say=lambda *_: None)
        assert reader.poll() is None
    finally:
        _done(reader)
    assert home.exists()


@needs_lsof
def test_a_lock_holder_that_exits_after_it_was_listed_does_not_refuse(mac, tmp_path, monkeypatch):
    """#544: lsof names the holder, then it exits before its argv is read; it is gone, so there is nothing to close."""
    home, _, _ = mac
    lock = home / "stage" / reset.STAGE_LOCK
    lock.write_text("")
    reader = _holder(tmp_path, "tail.py", "-f", str(lock), hold=lock)
    real = reset._runs_our_script

    def exits_first(pid):
        if pid == reader.pid:
            reader.kill()
            reader.wait()
        return real(pid)

    monkeypatch.setattr(reset, "_runs_our_script", exits_first)
    try:
        assert reset.reset(home, say=lambda *_: None) == 0
    finally:
        _done(reader)
    assert not home.exists()


@needs_lsof
def test_refuses_a_process_that_only_names_our_script_and_kills_nothing(mac, tmp_path):
    home, hashes, _ = mac
    editor = _holder(tmp_path, "vim.py", "/x/demo/ard/desktop_server.py", hold=home / "stage" / "notes.txt")
    try:
        with pytest.raises(reset.ResetRefused, match=f"pid {editor.pid} "):
            reset.reset(home, say=lambda *_: None)
        assert editor.poll() is None
    finally:
        _done(editor)
    assert home.exists() and len(list(hashes.glob("*.hash"))) == 3


@needs_lsof
def test_a_shell_inside_the_home_is_told_to_cd_out_not_killed(mac, tmp_path):
    home, _, _ = mac
    shell = _holder(tmp_path, "zsh.py", cwd=home)
    try:
        with pytest.raises(reset.ResetRefused, match="cd out of it"):
            reset.reset(home, say=lambda *_: None)
        assert shell.poll() is None
    finally:
        _done(shell)
    assert home.exists()


@needs_lsof
def test_an_old_stage_without_a_lock_that_names_this_home_is_stopped(mac, tmp_path):
    # Ethan's reset test (2026-11-18): a stage.py started before stages held a lock, serving this home on the port
    home, hashes, _ = mac
    port = int(reset.demo_ports()[0])
    server = _holder(tmp_path, "desktop_server.py", hold=home / ".desktop-maya.lock")
    old = _holder(tmp_path, "stage.py", str(home), listen=port)
    try:
        assert reset.holders(home)[0] == {server.pid, old.pid}
        assert reset.reset(home, say=lambda *_: None) == 0
        server.wait(timeout=10)
        old.wait(timeout=10)
    finally:
        _done(server, old)
    assert not home.exists() and _left(hashes) == [f"{MINE}.hash"]


@needs_lsof
def test_a_stage_from_an_older_commit_of_this_checkout_is_stopped(mac, tmp_path, monkeypatch):
    # run from this checkout's examples/ard by a relative path, naming no home: its script is ours whatever commit it was
    home, _, _ = mac
    folder = tmp_path / "scripts" / "checkout-demo-ard"
    monkeypatch.setattr(reset, "HERE", folder.resolve())
    port = int(reset.demo_ports()[1])
    folder.mkdir(parents=True)
    (folder / "stage.py").write_text(f"import socket, sys\ns = socket.socket(); s.bind(('127.0.0.1', {port})); s.listen()\n"
                                     "print('up', flush=True)\nsys.stdin.read()\n")
    rel = subprocess.Popen([sys.executable, "stage.py"], cwd=folder, stdout=subprocess.PIPE, stdin=subprocess.PIPE, text=True)
    assert rel.stdout.readline().strip() == "up"
    try:
        assert reset.holders(home)[0] == {rel.pid}
        assert reset.reset(home, say=lambda *_: None) == 0
        rel.wait(timeout=10)
    finally:
        _done(rel)
    assert not home.exists()


@needs_lsof
def test_a_stranger_on_the_stage_port_refuses_before_anything_is_stopped(mac, tmp_path):
    home, hashes, _ = mac
    port = int(reset.demo_ports()[1])
    server = _holder(tmp_path, "desktop_server.py", hold=home / ".desktop-maya.lock")
    stranger = _holder(tmp_path, "stage.py", str(tmp_path / "another-home"), listen=port)  # our name, not our home
    other = _holder(tmp_path, "tail.py", listen=int(reset.demo_ports()[0]))
    try:
        with pytest.raises(reset.ResetRefused, match=f"other than the stage of .*pid {stranger.pid} .*on port {port}.*Nothing was changed"):
            reset.reset(home, say=lambda *_: None)
        assert server.poll() is None and stranger.poll() is None and other.poll() is None
    finally:
        _done(server, stranger, other)
    assert home.exists() and len(list(hashes.glob("*.hash"))) == 3


def test_one_lsof_answers_for_every_port_the_first_port_in_order_per_process(monkeypatch):
    first, second = reset.demo_ports()[:2]
    asked = []

    def lsof(*args):
        asked.append(args)
        return [(11, "3", f"*:{second}"), (11, "4", f"127.0.0.1:{first}"), (12, "3", f"[::1]:{second}")]

    monkeypatch.setattr(reset, "_lsof", lsof)
    assert reset._listeners() == {11: first, 12: second}
    assert len(asked) == 1 and asked[0][0] == "-nP" and asked[0][-1] == "-sTCP:LISTEN"
    assert [a for a in asked[0] if a.startswith("-iTCP:")] == [f"-iTCP:{p}" for p in reset.demo_ports()]
    monkeypatch.setattr(reset, "_lsof", lambda *args: [])
    assert reset._listeners() == {}


@pytest.mark.parametrize("name", ["", "*:http", "*:1", "no-port"])
def test_a_listener_whose_port_cannot_be_read_refuses_before_anything_changes(mac, monkeypatch, name):
    home, hashes, saved = mac
    monkeypatch.setattr(reset, "_lsof", lambda *args: [(11, "3", name)] if "-sTCP:LISTEN" in args else [])
    with pytest.raises(reset.ResetRefused, match="pid 11 on the stage's ports but not which one"):
        reset.reset(home, say=lambda *_: None)
    assert home.exists() and len(list(hashes.glob("*.hash"))) == 3 and saved.exists()


def test_an_lsof_error_still_refuses_the_port_check(monkeypatch):
    monkeypatch.setattr(reset.subprocess, "run", lambda *a, **k: types.SimpleNamespace(returncode=2, stdout="", stderr="boom"))
    monkeypatch.setattr(reset.shutil, "which", lambda name: "/usr/sbin/lsof")
    with pytest.raises(reset.ResetRefused, match="lsof could not finish"):
        reset._listeners()


@needs_lsof
def test_another_homes_stage_from_this_checkout_is_refused_not_stopped(mac, tmp_path, monkeypatch):
    """Two homes whose port bases are 20 apart: the other's registry sits on this one's MCP port."""
    home, _, _ = mac
    folder = tmp_path / "scripts" / "checkout-demo-ard"
    monkeypatch.setattr(reset, "HERE", folder.resolve())
    port = reset.demo_ports()[3]
    theirs = _holder(tmp_path, "stage.py", str(tmp_path / "another-home"), listen=port, folder_name="checkout-demo-ard")
    try:
        with pytest.raises(reset.ResetRefused, match=f"other than the stage of {home} .*pid {theirs.pid} .*on port {port}.*another ARD_STAGE_PORT"):
            reset.reset(home, say=lambda *_: None)
        assert theirs.poll() is None and home.exists()
    finally:
        _done(theirs)


def test_the_demo_ports_are_the_six_the_stage_listens_on(monkeypatch):
    monkeypatch.setenv("ARD_STAGE_PORT", "30000")
    assert reset.demo_ports() == [30000, 30010, 30011, 30020, 30021, 30022]
    monkeypatch.setenv("ARD_STAGE_PORT", "31000")  # read at each call, never at import
    assert reset.demo_ports() == [31000, 31010, 31011, 31020, 31021, 31022]


@needs_lsof
def test_a_stranger_on_a_sellers_mcp_port_refuses_and_is_left_running(mac):
    home, _, _ = mac
    port = reset.demo_ports()[-1]
    stranger = _holder(home.parent, "tail.py", listen=port)
    try:
        with pytest.raises(reset.ResetRefused, match=f"on port {port}"):
            reset.reset(home, say=lambda *_: None)
        assert stranger.poll() is None and home.exists()
    finally:
        _done(stranger)


@needs_lsof
def test_an_inline_program_named_like_our_script_on_the_port_is_refused_not_killed(mac, tmp_path):
    home, hashes, _ = mac
    port = int(reset.demo_ports()[1])
    code = f"import socket, sys; s = socket.socket(); s.bind(('127.0.0.1', {port})); s.listen(); print('up', flush=True); sys.stdin.read()"
    inline = subprocess.Popen([sys.executable, f"-c{code}", "stage.py", str(home)], stdout=subprocess.PIPE,
                              stdin=subprocess.PIPE, text=True)
    assert inline.stdout.readline().strip() == "up"
    try:
        with pytest.raises(reset.ResetRefused, match=f"pid {inline.pid} .*Nothing was changed"):
            reset.reset(home, say=lambda *_: None)
        assert inline.poll() is None
    finally:
        _done(inline)
    assert home.exists() and len(list(hashes.glob("*.hash"))) == 3


def test_an_argument_that_cannot_be_read_as_a_path_is_no_match(monkeypatch, tmp_path):
    monkeypatch.setattr(reset, "_argv", lambda pid: ["/usr/bin/python3", "/elsewhere/stage.py", "~nosuchuser-ard/x"])
    assert reset._started_for(1, tmp_path) is False


@needs_lsof
def test_reset_runs_with_no_evidencebook_or_engine_set(mac, tmp_path):
    # reset needs no evidencebook checkout: demo.py must not stop at its setup first. The child runs its own pgrep,
    # so a stub on the PATH stands in for "Goose is not running" on a Mac where Goose is open.
    home, hashes, saved = mac
    stub = tmp_path / "stub-bin"
    stub.mkdir()
    (stub / "pgrep").write_text("#!/bin/sh\nexit 1\n")
    (stub / "pgrep").chmod(0o755)
    env = {k: v for k, v in os.environ.items()
           if k not in ("ARD_EVIDENCEBOOK", "CAPSULE_ENGINE", "CAPSULECTL_DEAL", "ARD_HOME")}
    env["PATH"] = f"{stub}:{env.get('PATH', '')}"
    # The child is no part of this process's real-folder guard and its reset scans every process for a countersigner of a
    # renamed-aside home (#644), so it would read, and stop, a person's running demo (#654): it runs demo.py with that scan
    # empty, as _only_my_countersigners does here, and is otherwise the command a person types.
    demo_py = Path(reset.__file__).with_name("demo.py")
    code = ("import os, runpy, sys; sys.path.insert(0, os.path.dirname(sys.argv[1])); import countersigner; "
            "countersigner.orphans = lambda: set(); import pathlib, reset; reset._login_home = pathlib.Path.home; sys.argv = sys.argv[1:]; runpy.run_path(sys.argv[0], run_name='__main__')")
    run = subprocess.run([sys.executable, "-c", code, str(demo_py), "reset", "--home", str(home)],
                         env=env, capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=120)
    assert run.returncode == 0, run.stderr
    assert "removed" in run.stdout and not home.exists() and not saved.exists() and _left(hashes) == [f"{MINE}.hash"]


@needs_lsof
def test_a_process_that_ignores_term_is_killed_after_the_wait(mac, tmp_path):
    home, _, _ = mac
    stage = _holder(tmp_path, "stage.py", str(home), hold=home / "stage" / reset.STAGE_LOCK, ignore_term=True)
    try:
        reset._stop(home, {stage.pid}, wait_s=0.5)
        assert stage.wait(timeout=10) == -signal.SIGKILL
    finally:
        _done(stage)


@needs_lsof
def test_a_pid_that_holds_no_lock_of_this_home_is_never_signalled(mac, tmp_path):
    home, _, _ = mac
    stranger = _holder(tmp_path, "stage.py", "elsewhere")  # our script's name, but no lock of this home: a reused pid, say
    try:
        assert reset._signal_ours(home, {stranger.pid}, signal.SIGTERM) == set()
        assert stranger.poll() is None
    finally:
        _done(stranger)


@needs_lsof
def test_ours_is_found_with_a_space_in_the_script_path_and_a_python_option(mac, tmp_path):
    home, _, _ = mac
    stage = _holder(tmp_path, "stage.py", str(home), hold=home / "stage" / reset.STAGE_LOCK,
                    folder_name="Demo Projects/demo/ard", options=("-W", "ignore"))
    try:
        assert reset.holders(home)[0] == {stage.pid}
        reset.reset(home, say=lambda *_: None)
        stage.wait(timeout=10)
    finally:
        _done(stage)
    assert not home.exists()


def test_python_c_and_m_are_never_our_script(monkeypatch):
    for argv in (["/usr/bin/python3", "-c", "print()", "stage.py"], ["/usr/bin/python3", "-m", "stage.py"],
                 ["/usr/bin/vim", "stage.py"], ["/usr/bin/python3", "-W", "ignore", "tail.py", "stage.py"],
                 ["/usr/bin/python3", "-cprint()", "stage.py"], ["/usr/bin/python3", "-Ic", "print()", "stage.py"],
                 ["/usr/bin/python3", "-um", "stage"], ["/usr/bin/python3", "-", "stage.py"]):
        monkeypatch.setattr(reset, "_argv", lambda pid, a=argv: a)
        assert not reset._runs_our_script(1), argv
    for argv in (["/usr/bin/python3", "-Wignore", "stage.py"], ["/usr/bin/python3", "-uW", "ignore", "stage.py"],
                 ["/usr/bin/python3", "-X", "dev", "--", "stage.py"], ["/usr/bin/python3", "-B", "/a/stage.py"]):
        monkeypatch.setattr(reset, "_argv", lambda pid, a=argv: a)
        assert reset._runs_our_script(1), argv
    monkeypatch.setattr(reset, "_argv", lambda pid: ["/x/Python.app/Contents/MacOS/Python", "-u", "/a b/desktop_server.py"])
    assert reset._runs_our_script(1)
    monkeypatch.setattr(reset, "_argv", lambda pid: None)  # unreadable: not ours, so the reset refuses
    assert not reset._runs_our_script(1)


@needs_lsof
def test_a_probe_failure_after_the_stop_says_the_processes_were_stopped(mac, tmp_path, monkeypatch):
    home, _, _ = mac
    server = _holder(tmp_path, "desktop_server.py", hold=home / ".desktop-maya.lock")
    checks = []
    real = reset._refuse_on

    def failing(*a):
        checks.append(1)
        if len(checks) > 1:  # the check after the stop
            raise reset.ResetRefused("lsof could not finish (boom).")
        return real(*a)
    monkeypatch.setattr(reset, "_refuse_on", failing)
    try:
        with pytest.raises(reset.ResetRefused) as e:
            reset.reset(home, say=lambda *_: None)
        server.wait(timeout=10)
    finally:
        _done(server)
    assert str(e.value).endswith("were stopped; the home was kept.") and "Nothing was changed" not in str(e.value)
    assert home.exists()


def test_the_login_home_is_the_password_databases_not_the_HOME_variables(monkeypatch, tmp_path):
    # #1126: Goose.app, opened by the person's login, writes its files there whatever HOME reset has
    monkeypatch.setenv("HOME", str(tmp_path / "other"))
    monkeypatch.setattr(reset.pwd, "getpwuid", lambda uid: type("P", (), {"pw_dir": str(tmp_path / "login")})())
    monkeypatch.setattr(reset, "_login_home", _REAL_LOGIN_HOME)
    assert reset._hashes() == tmp_path / "login" / "Library" / "Application Support" / "Goose" / "recipe_hashes"


@needs_lsof
def test_a_missing_home_and_no_goose_folder_still_reset(tmp_path, monkeypatch):
    monkeypatch.setenv("HOME", str(tmp_path / "user"))
    _use_free_demo_ports(monkeypatch)
    monkeypatch.setattr(reset, "goose_running", lambda: False)
    said = []
    assert reset.reset(tmp_path / "never-made", say=said.append) == 0
    # #518: nothing to clear, nothing said: no Goose-internals line on a person's first screen
    assert not any("Goose" in s or "recipe" in s or "trust" in s.lower() for s in said), said


def test_reset_says_only_what_it_did():
    assert reset.reset_lines(0, False) == []
    assert reset.reset_lines(0, True) == ["Removed the saved Maya recipe."]
    assert reset.reset_lines(3, False) == ["Cleared Goose's trust in 3 of the demo's recipes, so each window asks Trust and "
                                           "Execute again; other recipes keep their trust."]


def _left(hashes: Path) -> list[str]:
    return sorted(p.name for p in hashes.glob("*.hash"))


def test_the_trust_hash_is_goose_1_59_2s_name_for_a_real_trust_file():
    # A recipe the demo's open-windows.py builds, with the paths of the Mac it ran on replaced (they change the hash, so
    # the expected name below was taken from the trust file Goose Desktop 1.59.2 made for this exact recipe).
    recipe = json.loads(FIXTURE.read_text())
    assert reset.trust_hash(recipe) == FIXTURE_HASH
    assert reset.trust_hash({k: v for k, v in recipe.items() if k != "version"}) == FIXTURE_HASH  # version defaults
    reordered = dict(reversed(list(recipe.items())))
    assert reset.trust_hash(reordered) == FIXTURE_HASH  # Goose's schema fixes the order, not the link's JSON
    ext = recipe["extensions"][0]
    for other in ({"type": "builtin", "name": "developer"}, {k: v for k, v in ext.items() if k != "description"},
                  {**ext, "args": []}, {**ext, "envs": {}}, {**ext, "env_keys": ["X"]}):
        with pytest.raises(ValueError, match="the demo's recipe shape only"):  # Goose would normalize these
            reset.trust_hash({**recipe, "extensions": [other]})


def test_reset_deletes_only_the_noted_recipes_trust_and_never_by_time(tmp_path):
    user, root = tmp_path / "user", tmp_path / "goose-root"
    hashes = reset._hashes(user)
    hashes.mkdir(parents=True)
    mine = {"title": "mine", "description": "the person's own"}
    demo = [{"title": "alder", "description": "d"}, {"title": "maya", "description": "d"}]
    (hashes / f"{reset.trust_hash(mine)}.hash").write_text("2026-11-25T00:00:00Z")  # trusted after the demo noted: kept
    reset.note_trust(demo[:1], root)
    reset.note_trust(demo, root)  # a second open adds, and notes each recipe once
    assert json.loads((root / reset.DEMO_TRUST).read_text()) == sorted(reset.trust_hash(r) for r in demo)
    assert reset.clear_recipe_trust(root, user) == 0  # nothing trusted yet: nothing deleted, whatever its age
    assert _left(hashes) == [f"{reset.trust_hash(mine)}.hash"] and not (root / reset.DEMO_TRUST).exists()
    reset.note_trust(demo, root)
    for r in demo:
        (hashes / f"{reset.trust_hash(r)}.hash").write_text("t")
    assert reset.clear_recipe_trust(root, user) == 2 and _left(hashes) == [f"{reset.trust_hash(mine)}.hash"]
    (root / reset.DEMO_TRUST).write_text("{not json")
    assert reset.clear_recipe_trust(root, user) == 0 and len(_left(hashes)) == 1  # an unreadable note deletes nothing
    outside = hashes.parent / "x.hash"
    outside.write_text("t")
    (root / reset.DEMO_TRUST).write_text(json.dumps(["../x" + "0" * 60]))  # 64 characters, not a hash: ignored
    assert reset.clear_recipe_trust(root, user) == 0 and outside.exists()


def test_a_home_another_app_holds_names_the_ways_out(monkeypatch, tmp_path):
    # Steven's upgrade run (2026-11-25): the Claude app held the demo's pages folder open, and reset refused with no
    # way out; the refusal now says how an app lets go, and that a new ARD_HOME avoids it
    monkeypatch.setattr(reset, "_listeners", lambda: {})
    monkeypatch.setattr(reset, "_command", lambda pid: "/Applications/Claude.app/Contents/MacOS/Claude")
    monkeypatch.setattr(reset, "_there", lambda pid: True)  # the holder still runs
    with pytest.raises(reset.ResetRefused) as e:
        reset._refuse_on({4242: str(tmp_path / "pages")}, set(), tmp_path, set())
    said = str(e.value)
    assert "pid 4242 (/Applications/Claude.app/Contents/MacOS/Claude) holds" in said
    assert "removed from that session or the app quits" in said and "set ARD_HOME to a new folder" in said


# ---- main mode: every internal run follows main (evidencebook-skills#525) -------------------------------------------------
def _fake_setup(monkeypatch, returncode=0):
    calls = []
    monkeypatch.setattr(reset.subprocess, "run", lambda cmd, **kw: calls.append(cmd) or types.SimpleNamespace(returncode=returncode))
    return calls


def test_reset_in_main_mode_follows_main_before_it_returns(tmp_path, monkeypatch):
    (tmp_path / "resolved.txt").write_text("mode: main\nevidencebook: " + "1" * 40 + "\n")
    calls = _fake_setup(monkeypatch)
    assert reset.follow_main(say=lambda *_: None, demo=tmp_path) == 0
    assert calls == [["/bin/bash", str(reset.HERE / "setup.sh"), "--main", "--update"]]


def test_the_reset_line_names_the_skills_ref_it_keeps_or_main(tmp_path, monkeypatch):
    """evidencebook-skills#669: the line before the set-up's own says where evidencebook-skills will be."""
    monkeypatch.delenv("ARD_SKILLS_REF", raising=False)
    _fake_setup(monkeypatch)
    said = []
    (tmp_path / "resolved.txt").write_text("mode: main\nevidencebook-skills-ref: " + "c" * 40 + "\n")
    reset.follow_main(say=said.append, demo=tmp_path)
    (tmp_path / "resolved.txt").write_text("mode: main\n")
    reset.follow_main(say=said.append, demo=tmp_path)
    assert "stays at the ref tried, ccccccc" in said[0] and "evidencebook-skills at main," in said[1]


@pytest.mark.parametrize("record", [None, "mode: release\ncapsulectl: v0.1.7\n"])
def test_reset_leaves_a_release_set_up_alone(tmp_path, monkeypatch, record):
    """A person outside Action State (release, or no record at all) is never moved onto main by a reset."""
    if record:
        (tmp_path / "resolved.txt").write_text(record)
    calls = _fake_setup(monkeypatch)
    assert reset.follow_main(say=lambda *_: None, demo=tmp_path) == 0
    assert calls == []


def test_reset_does_not_follow_main_again_when_testbed_sh_just_did(tmp_path, monkeypatch):
    """evidencebook-skills#542: testbed.sh's set-up resolved and built main; the reset that starts its run prints no second set-up."""
    (tmp_path / "resolved.txt").write_text("mode: main\n")
    calls = _fake_setup(monkeypatch)
    monkeypatch.setenv("ARD_MAIN_RESOLVED", "1")
    said = []
    assert reset.follow_main(say=said.append, demo=tmp_path) == 0
    assert calls == [] and said == []


def test_reset_fails_when_main_cannot_be_followed_and_falls_back_to_nothing(tmp_path, monkeypatch):
    (tmp_path / "resolved.txt").write_text("mode: main\n")
    _fake_setup(monkeypatch, returncode=1)
    with pytest.raises(SystemExit, match="main could not be followed"):
        reset.follow_main(say=lambda *_: None, demo=tmp_path)


@needs_lsof
def test_a_refused_reset_does_not_touch_main(mac, monkeypatch, tmp_path):
    """The refresh is the reset's last step: a reset that refuses (Goose runs) changes and rebuilds nothing."""
    home, _, _ = mac
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "examples"))
    (tmp_path / "examples").mkdir()
    (tmp_path / "examples" / "resolved.txt").write_text("mode: main\n")
    calls = _fake_setup(monkeypatch)
    monkeypatch.setattr(reset, "goose_running", lambda: True)
    monkeypatch.setattr(reset, "goose_pids", lambda: [4242])
    monkeypatch.setattr(reset, "GOOSE_WAIT_S", 0.2)
    with pytest.raises(reset.ResetRefused, match="pid 4242"):
        reset.main(["--home", str(home)])
    assert calls == [] and home.exists()


def test_the_reset_that_ends_a_run_never_follows_main(tmp_path, monkeypatch):
    """evidencebook-skills#535: --end-of-run only removes the home; the reset that starts a run still refreshes main."""
    (tmp_path / "resolved.txt").write_text("mode: main\nevidencebook: " + "1" * 40 + "\n")
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path))
    monkeypatch.delenv("ARD_HOME", raising=False)
    calls = _fake_setup(monkeypatch)
    monkeypatch.setattr(reset, "reset", lambda home, **kw: 0)
    assert reset.main(["--home", str(tmp_path / "home"), "--end-of-run"]) == 0
    assert calls == [] and (tmp_path / "resolved.txt").read_text().startswith("mode: main\nevidencebook: 1")
    assert reset.main(["--home", str(tmp_path / "home")]) == 0
    assert calls == [["/bin/bash", str(reset.HERE / "setup.sh"), "--main", "--update"]]


# ---- a countersigner whose home was renamed aside is found by process (evidencebook-skills#644) ---------------------------
_MINE: set[int] = set()  # the stand-ins this test process started: the only countersigners its resets may find


@pytest.fixture(autouse=True)
def _only_my_countersigners(monkeypatch):
    """``reset`` finds orphaned countersigners machine-wide; a test must never stop one it did not start (a live demo's,
    or another xdist worker's stand-in). conftest's ``_no_real_folder_lookup`` keeps the scan out of a person's own
    demo folders (#654)."""
    real_orphans = reset.countersigner.orphans
    monkeypatch.setattr(reset.countersigner, "orphans", lambda: real_orphans() & _MINE)


def _countersigner(tmp: Path, home: Path, state: bool = True, ignore_term: bool = False) -> subprocess.Popen:
    """A stand-in run as ``countersigner.start`` runs the service: the service's APP and ``--ssl-certfile
    <home>/countersigner/tls.crt`` on its command line, working in that folder, whose ``state.json`` names its pid."""
    folder = home / "countersigner"
    folder.mkdir(parents=True, exist_ok=True)
    (folder / "tls.crt").write_text("x")
    code = "import signal, sys\n" + ("signal.signal(signal.SIGTERM, signal.SIG_IGN)\n" if ignore_term else "") \
        + "print('up', flush=True)\nsys.stdin.read()\n"
    script = tmp / f"cs-{len(list(tmp.glob('cs-*')))}.py"
    script.write_text(code)
    p = subprocess.Popen([sys.executable, str(script), "-m", "uvicorn", "--factory", reset.countersigner.APP, "--host",
                          "127.0.0.1", "--ssl-keyfile", str(folder / "tls.key"), "--ssl-certfile", str(folder / "tls.crt")],
                         cwd=folder, stdout=subprocess.PIPE, stdin=subprocess.PIPE, text=True)
    assert p.stdout.readline().strip() == "up"
    _MINE.add(p.pid)
    if state:
        (folder / reset.countersigner.STATE).write_text(json.dumps({"pid": p.pid}))
    return p


def _rename_aside(mac_home: Path, tmp: Path) -> tuple[Path, Path]:
    """The operator's workaround for a held home: rename it aside, and the next reset starts on a fresh one."""
    held = tmp / "ard-held"
    mac_home.rename(held)
    (mac_home / "stage").mkdir(parents=True)
    return mac_home, held


@needs_lsof
def test_reset_stops_a_countersigner_whose_home_was_renamed_aside(mac, tmp_path):
    home, _, _ = mac
    cs = _countersigner(tmp_path, home)
    fresh, held = _rename_aside(home, tmp_path)
    said = []
    try:
        assert reset.countersigner.orphans() == {cs.pid}
        reset.reset(fresh, say=said.append)
        cs.wait(timeout=10)
    finally:
        _done(cs)
    assert not fresh.exists() and held.exists()  # the renamed folder is the operator's, never deleted
    assert any("renamed aside" in s and f"pid {cs.pid}" in s and str(held / "countersigner") in s for s in said)


@needs_lsof
def test_a_copy_left_at_the_old_path_does_not_hide_the_orphan_and_the_stop_does_not_depend_on_the_certificate(mac, tmp_path):
    home, _, _ = mac
    cs = _countersigner(tmp_path, home, ignore_term=True)
    fresh, held = _rename_aside(home, tmp_path)
    (fresh / "countersigner").mkdir()
    (fresh / "countersigner" / "tls.crt").write_text("a copy")  # a full copy saved at the old path
    try:
        assert reset.countersigner.is_orphan(cs.pid)
        reset._stop(fresh, {cs.pid}, wait_s=0.5)  # ignores SIGTERM: killed after the wait, still found throughout
        assert cs.wait(timeout=10) == -signal.SIGKILL
    finally:
        _done(cs)


@needs_lsof
def test_a_countersigner_still_in_its_folder_is_another_homes_and_is_left_alone(mac, tmp_path):
    home, _, _ = mac
    other = tmp_path / "other-home"
    cs = _countersigner(tmp_path, other)
    try:
        assert cs.pid not in reset.countersigner.orphans()
        reset.reset(home, say=lambda *_: None)
        assert cs.poll() is None
    finally:
        _done(cs)


@needs_lsof
def test_a_lookalike_the_demo_did_not_start_is_never_an_orphan(mac, tmp_path):
    # the same command line, its certificate gone, but no state.json in its folder naming it: not started by the demo
    home, _, _ = mac
    cs = _countersigner(tmp_path, home, state=False)
    fresh, held = _rename_aside(home, tmp_path)
    inline = subprocess.Popen([sys.executable, "-c", "import sys; sys.stdin.read()", "--factory", reset.countersigner.APP,
                               "--ssl-certfile", "/gone/countersigner/tls.crt"], stdin=subprocess.PIPE)
    try:
        assert not reset.countersigner.is_orphan(cs.pid) and not reset.countersigner.is_orphan(inline.pid)
        reset.reset(fresh, say=lambda *_: None)
        assert cs.poll() is None and inline.poll() is None
    finally:
        _done(cs, inline)


def test_a_relative_or_other_certificate_argument_is_no_match(monkeypatch):
    app = reset.countersigner.APP
    for argv in ([], ["p", "-m", "uvicorn", "--factory", app, "--ssl-certfile", "tls.crt"],
                 ["p", "-m", "uvicorn", "--factory", "other:app", "--ssl-certfile", "/a/tls.crt"],
                 ["p", "-c", f"{app} --ssl-certfile /a/tls.crt"], ["p", "--factory", app, "--ssl-certfile"]):
        monkeypatch.setattr(reset.countersigner, "_argv_list", lambda pid, a=argv: a)
        monkeypatch.setattr(reset.countersigner, "_cwd", lambda pid: pytest.fail("no match, so no lookup"))
        assert not reset.countersigner.is_orphan(1), argv


def test_the_certificate_argument_is_read_by_word_not_by_pattern(monkeypatch, tmp_path):
    # a path holding " --live/countersigner/tls.crt" must not cut the certificate short, so a live home is not an orphan
    folder = tmp_path / "x --ssl-certfile --live" / "countersigner"
    folder.mkdir(parents=True)
    (folder / "tls.crt").write_text("x")
    (folder / "state.json").write_text(json.dumps({"pid": 7}))
    argv = ["p", "-m", "uvicorn", "--factory", reset.countersigner.APP, "--ssl-certfile", str(folder / "tls.crt"), "--port", "1"]
    monkeypatch.setattr(reset.countersigner, "_argv_list", lambda pid: argv)
    monkeypatch.setattr(reset.countersigner, "_cwd", lambda pid: folder)
    assert not reset.countersigner.is_orphan(7)
    monkeypatch.setattr(reset.countersigner, "_cwd", lambda pid: tmp_path)  # but a different folder with its state is
    (tmp_path / "state.json").write_text(json.dumps([7]))  # not a JSON object: no proof, and no crash
    assert not reset.countersigner.is_orphan(7)


def test_a_failed_working_folder_lookup_is_not_taken_for_no_orphan(monkeypatch):
    app = reset.countersigner.APP
    monkeypatch.setattr(reset.countersigner, "_argv_list", lambda pid: ["p", "--factory", app, "--ssl-certfile", "/a/tls.crt"])
    monkeypatch.setattr(reset.countersigner.subprocess, "run",
                        lambda *a, **k: types.SimpleNamespace(returncode=1, stdout="", stderr="lsof: WARNING: can't stat() ..."))
    with pytest.raises(reset.countersigner.CountersignerError):
        reset.countersigner.is_orphan(1)
    monkeypatch.setattr(reset.countersigner.subprocess, "run", lambda *a, **k: (_ for _ in ()).throw(FileNotFoundError("lsof")))
    with pytest.raises(reset.countersigner.CountersignerError):  # lsof missing: the same refusal, never a traceback
        reset.countersigner.is_orphan(1)


@needs_lsof
def test_a_failed_lookup_while_stopping_refuses_with_what_to_look_for_and_stops_nothing(mac, tmp_path, monkeypatch):
    home, _, _ = mac
    cs = _countersigner(tmp_path, home)
    fresh, held = _rename_aside(home, tmp_path)

    def broken(pid):
        raise reset.countersigner.CountersignerError("lsof could not read the working folder")

    monkeypatch.setattr(reset.countersigner, "orphans", lambda: {cs.pid})  # the first scan succeeded; the second lookup fails
    monkeypatch.setattr(reset.countersigner, "orphan_folder", broken)
    try:
        with pytest.raises(reset.ResetRefused) as e:
            reset.reset(fresh, say=lambda *_: None)
        said = str(e.value)
        assert "by their pid" in said and '"[c]apsule_anchor.app:create_app"' in said
        assert said.endswith("Nothing was changed.") and "were stopped" not in said
        assert cs.poll() is None and fresh.exists()
    finally:
        _done(cs)


@needs_lsof
def test_a_real_app_holding_the_pages_folder_is_named_and_left_alone(mac, tmp_path):
    # Steven's 2026-11-30 run: the Claude app held <home>/pages open (a folder connected to a session)
    home, _, _ = mac
    pages = home / "pages"
    pages.mkdir()
    held = pages
    app = _holder(tmp_path, "claude-app.py", hold_dir=pages)
    try:
        with pytest.raises(reset.ResetRefused) as e:
            reset.reset(home, say=lambda *_: None)
        said = str(e.value)
        assert f"pid {app.pid} (" in said and "claude-app.py" in said and str(held) in said
        assert "Nothing was changed." in said and home.exists() and app.poll() is None
    finally:
        _done(app)


def test_acp_pids_searches_the_launchers_adapter_prefix(monkeypatch, tmp_path):
    # #1775: the adapters run from ARD_ACP_PREFIX (default ~/ard-demo/acp), not from the demo's home
    seen = []
    monkeypatch.setattr(reset.subprocess, "run", lambda cmd, **kw: seen.append(cmd) or types.SimpleNamespace(returncode=1, stdout="", stderr=""))
    monkeypatch.setenv("ARD_ACP_PREFIX", str(tmp_path / "acp"))
    assert reset.acp_pids() == [] and seen == [["pgrep", "-f", re.escape(f"{tmp_path}/acp/")]]
    # pgrep -f takes a pattern: a prefix with parentheses must still match itself
    seen.clear()
    monkeypatch.setenv("ARD_ACP_PREFIX", str(tmp_path / "ARD (demo)" / "acp"))
    reset.acp_pids()
    assert seen == [["pgrep", "-f", re.escape(f"{tmp_path}/ARD (demo)/acp/")]]
    monkeypatch.delenv("ARD_ACP_PREFIX")
    monkeypatch.delenv("ARD_DEMO_DIR", raising=False)
    assert reset.acp_prefix() == Path("~/ard-demo/acp").expanduser()


def test_wait_acp_exit_waits_for_the_adapters_to_go(monkeypatch):
    # #1775: the adapters outlive the reset by seconds; the shut-down ps check must not see them
    answers = iter([[11, 12], [12], []])
    monkeypatch.setattr(reset, "acp_pids", lambda *a: next(answers))
    monkeypatch.setattr(reset.time, "sleep", lambda s: None)
    assert reset.wait_acp_exit(wait_s=5) == []


def test_wait_acp_exit_names_adapters_that_stay(monkeypatch):
    monkeypatch.setattr(reset, "acp_pids", lambda *a: [11])
    assert reset.wait_acp_exit(wait_s=0.2) == [11]


def test_reset_says_when_adapters_are_still_running(mac, monkeypatch):
    home, _, _ = mac
    monkeypatch.setattr(reset, "wait_acp_exit", lambda wait_s=None: [4242])
    said = []
    reset.reset(home, say=said.append)
    assert any("helper processes are still running" in line and "4242" in line for line in said)


def test_a_failed_adapter_check_does_not_stop_the_trust_cleanup(mac, monkeypatch):
    home, hashes, _ = mac

    def broken(wait_s=None):
        raise OSError("pgrep: boom")
    monkeypatch.setattr(reset, "wait_acp_exit", broken)
    said = []
    assert reset.reset(home, say=said.append) == 0
    assert any("could not check whether the agents' helper processes have exited" in line for line in said)
    assert not home.exists() and not (hashes / f"{DEMO_A}.hash").exists()
