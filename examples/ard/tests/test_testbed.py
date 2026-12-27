# SPDX-License-Identifier: Apache-2.0
"""The multi-role testbed (evidencebook-skills#382): its config, the order ``testbed.py up`` runs in and what it stops
on a failure, the witness it names, and the witness's and the rail's screens."""
from __future__ import annotations

import importlib.util
import json
import os
import re
import secrets
import shutil
import subprocess
import sys
import time
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parents[1]
import feeds  # noqa: E402
import testbed  # noqa: E402


@pytest.fixture(autouse=True)
def _rail_left_as_found(monkeypatch):
    """``up`` and ``reopen`` set the run's rail in this process: it is put back after each test."""
    monkeypatch.setenv("ARD_RAIL", "x")
    monkeypatch.delenv("ARD_RAIL")


def _cfg(tmp_path, text):
    f = tmp_path / "testbed.yaml"
    f.write_text(text)
    return f


def test_the_shipped_config_names_every_role_and_the_hosted_witness():
    c = testbed.config()
    assert set(c["roles"]) == set(testbed.AGENTS + testbed.SCREENS)
    assert (c["witness"], c["rail"]) == ("public", "ucp")  # the hosted witness and the dollar run are the defaults


@pytest.mark.parametrize("text, says", [
    ("roles: [alder, kestrel, adjudicator, maya, notary]\nwitness: public\nrail: fake\n", "notary"),
    ("roles: [alder, kestrel, maya]\nwitness: public\nrail: fake\n", "adjudicator is missing"),
    ("roles: [alder, kestrel, adjudicator, maya]\nwitness: hosted\nrail: fake\n", "witness is one of"),
    ("roles: [alder, kestrel, adjudicator, maya]\nwitness: public\nrail: lightning\n", "rail is ucp, fake"),
    ("roles: [alder, kestrel, adjudicator, maya, maya]\nwitness: public\nrail: fake\n", "each once"),
    ("roles: [alder, kestrel, adjudicator, maya]\nwitness: public\nrail: fake\nextra: 1\n", "only"),
])
def test_a_config_it_cannot_run_is_refused(tmp_path, text, says):
    with pytest.raises(testbed.Stop, match=says):
        testbed.config(_cfg(tmp_path, text))


# -- the order of `up`, and what a failure leaves --------------------------------------------------------------------

@pytest.fixture
def world(tmp_path, monkeypatch):
    """``up`` with every outside step recorded in ``steps`` instead of run; ``fail`` names a step that fails."""
    class Steps(list):
        seeded: list = []

    steps, fail = Steps(), set()
    steps.seeded = []
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path / "tb"))
    import reset
    monkeypatch.setattr(reset, "goose_running", lambda: "goose" in fail)
    # with a wait: whether Goose is still there once it was given the time to finish quitting; without: after our own quit
    monkeypatch.setattr(reset, "goose_quitting", lambda wait_s=None: bool(wait_s) and "goose" in fail)

    def run(argv, **kw):
        name = Path(argv[1]).name if len(argv) > 1 else argv[0]
        step = {"demo.py": argv[2] if len(argv) > 2 else "", "open-windows.py": "windows",
                "countersigner.py": f"countersigner {argv[2] if len(argv) > 2 else ''}"}.get(name, name)
        steps.append(step)
        if step == "seed":
            steps.seeded.append(argv)
        if step == "seed" and "seed^C" in fail:
            raise KeyboardInterrupt
        if step == "osascript":
            return subprocess.CompletedProcess(argv, 0, "", "")
        return subprocess.CompletedProcess(argv, 1 if step in fail else 0, "", "")
    monkeypatch.setattr(testbed.subprocess, "run", run)
    monkeypatch.setattr(testbed, "start_witness", lambda say=print: steps.append("witness up") or {
        "ARD_WITNESS": "local", "ARD_WITNESS_URL": "https://localhost:1", "ARD_WITNESS_KEY": "ab" * 32})
    monkeypatch.setattr(testbed, "stop_witness", lambda say=print: steps.append("witness down"))
    monkeypatch.setattr(testbed, "open_screen", lambda role, env: steps.append(f"screen {role}"))
    monkeypatch.setattr(testbed, "stop_screens", lambda h: steps.append("screens down"))
    monkeypatch.setattr(testbed, "close_screens", lambda: steps.append("tmux closed"))
    monkeypatch.setattr(testbed, "close_agents", lambda: steps.append("agents closed"))
    monkeypatch.setattr(testbed, "open_agents_cli", lambda env, rail, refresh, say=print: steps.append("agents") or (
        1 if "agents" in fail else 0))
    monkeypatch.setattr(testbed, "probe_hosted", lambda say=print: steps.append("probe") or (
        "slow" if "slow" in fail else "unmeasured" if "unmeasured" in fail else "ok"))
    return steps, fail


def _up(witness="local", ask=lambda q: "n", probe=True, agents="desktop"):
    c = testbed.config()
    c["witness"] = witness
    c["agents"] = agents
    return testbed.up(c, say=lambda *_: None, ask=ask, probe=probe)


def test_up_resets_then_starts_the_witness_seeds_and_opens_every_screen(world):
    steps, _ = world
    assert _up() == 0
    # the seed and the windows share the config's rail: a history in dollars under msat windows would mix the two runs
    assert [a[a.index("--rail") + 1] for a in steps.seeded] == [testbed.config()["rail"]]
    assert steps == ["agents closed", "reset", "witness down", "witness up", "seed", "countersigner up", "tmux closed",
                     "screen witness",
                     "screen rail",
                     "screen catalog", "screen countersigner", "windows"]


def test_a_failed_seed_stops_the_witness_this_run_started(world):
    steps, fail = world
    fail.add("seed")
    with pytest.raises(testbed.Stop, match="seed failed"):
        _up()
    assert steps[-3:] == ["screens down", "tmux closed", "witness down"] and "windows" not in steps


def test_ctrl_c_stops_the_witness_this_run_started(world):
    steps, fail = world
    fail.add("seed^C")
    assert _up() == 130
    assert steps[-3:] == ["screens down", "tmux closed", "witness down"] and "windows" not in steps


def test_a_refused_reset_starts_nothing_and_stops_nothing(world):
    # the earlier run's records stay, so the witness they name stays too
    steps, fail = world
    fail.add("reset")
    with pytest.raises(testbed.Stop, match="reset refused"):
        _up()
    assert steps == ["agents closed", "reset"]


def test_down_leaves_the_witness_when_reset_refuses(world):
    steps, fail = world
    fail.add("reset")
    with pytest.raises(testbed.Stop, match="witness was left running"):
        testbed.down(say=lambda *_: None, ask=lambda q: "n")
    assert "witness down" not in steps


def test_down_ends_the_run_without_refreshing_main_and_up_still_does(world, monkeypatch):
    """evidencebook-skills#535: only the reset that starts a run refreshes main."""
    steps, _ = world
    argvs = []
    inner = testbed.subprocess.run
    monkeypatch.setattr(testbed.subprocess, "run", lambda argv, **kw: argvs.append(list(argv)) or inner(argv, **kw))
    testbed.down(say=lambda *_: None, ask=lambda q: "n")
    _up()
    resets = [a[2:] for a in argvs if a[1:2] and a[1].endswith("demo.py") and a[2] == "reset"]
    assert resets == [["reset", "--end-of-run"], ["reset"]]


def test_a_witness_that_fails_to_start_is_stopped(world, monkeypatch):
    # start.sh starts the witness before its health check, so a failed start can leave it running
    steps, _ = world

    def failing(say=print):
        steps.append("witness up")
        raise testbed.Stop("the local witness did not start")
    monkeypatch.setattr(testbed, "start_witness", failing)
    with pytest.raises(testbed.Stop):
        _up()
    assert steps[-4:] == ["witness up", "screens down", "tmux closed", "witness down"] and "seed" not in steps


def test_windows_that_do_not_open_stop_the_witness_this_run_started(world):
    steps, fail = world
    fail.add("windows")
    assert _up() == 1
    assert steps[-5:] == ["windows", "screens down", "tmux closed", "countersigner down", "witness down"]  # all it started, too


def test_a_local_witness_without_python_311_is_refused_before_anything_changes(world, monkeypatch):
    steps, _ = world
    monkeypatch.setattr(testbed.sys, "version_info", (3, 10, 0))
    monkeypatch.setattr(testbed.shutil, "which", lambda name: None)
    with pytest.raises(testbed.Stop, match="Python 3.11"):
        _up()
    assert steps == []


def test_with_goose_running_it_asks_first_and_a_no_changes_nothing(world):
    steps, fail = world
    fail.add("goose")
    with pytest.raises(testbed.Stop, match="Nothing was changed"):
        _up(ask=lambda q: "n")
    assert steps == []


def test_down_waits_for_a_goose_that_is_still_quitting_before_it_asks(world, monkeypatch):
    # #736: the RUNBOOK's `osascript quit` returns before Goose has gone, so down asked to quit a Goose already quitting
    import reset
    steps, _ = world
    waits = []
    monkeypatch.setattr(reset, "goose_running", lambda: True)
    monkeypatch.setattr(reset, "goose_quitting", lambda wait_s=None: waits.append(wait_s) or False)  # gone within the wait
    asked = []
    testbed.down(say=lambda *_: None, ask=lambda q: asked.append(q) or "n")
    assert asked == [] and waits == [testbed.GOOSE_QUIT_WAIT_S]


def test_down_asks_in_shutdown_words_and_up_in_its_own(world):
    steps, fail = world
    fail.add("goose")
    asked = []
    with pytest.raises(testbed.Stop, match="Nothing was changed"):
        testbed.down(say=lambda *_: None, ask=lambda q: asked.append(q) or "n")
    with pytest.raises(testbed.Stop, match="Nothing was changed"):
        _up(ask=lambda q: asked.append(q) or "n")
    assert "still running" in asked[0] and "shut down" in asked[0] and "opens its own" not in asked[0]
    assert "the testbed opens its own" in asked[1]


def test_the_hosted_witness_starts_no_local_one(world):
    steps, _ = world
    assert _up(witness="public") == 0
    assert steps[0] == "probe" and "witness up" not in steps


def test_a_slow_hosted_witness_is_switched_for_the_local_one_on_a_yes(world):
    steps, fail = world
    fail.add("slow")
    asked = []
    assert _up(witness="public", ask=lambda q: asked.append(q) or "") == 0  # Return takes the default, yes
    assert "30 seconds" in asked[0] and steps[0] == "probe" and "witness up" in steps


def test_a_witness_that_could_not_be_measured_is_not_called_slow(world):
    steps, fail = world
    fail.add("unmeasured")
    asked = []
    assert _up(witness="public", ask=lambda q: asked.append(q) or "y") == 0
    assert "could not be measured" in asked[0] and "30 seconds" not in asked[0] and "witness up" in steps


def test_probe_hosted_runs_the_probe_on_the_hosted_witness_only(monkeypatch):
    # four throwaway profiles, one stamp each; a witness variable this shell carries never reaches the probe
    monkeypatch.setenv("ARD_E2E_WITNESS_URL", "https://localhost:9")
    monkeypatch.setenv("ARD_WITNESS", "local")
    monkeypatch.setenv("ARD_WITNESS_URL", "https://localhost:9")
    monkeypatch.setenv("ARD_EVIDENCEBOOK", "/eb")
    seen = []

    def run(argv, env=None, **kw):
        seen.append((argv, env))
        return subprocess.CompletedProcess(argv, rc, "", "")
    monkeypatch.setattr(testbed.subprocess, "run", run)
    for rc, outcome in ((0, "ok"), (1, "slow"), (2, "unmeasured"), (-9, "unmeasured")):
        assert testbed.probe_hosted(say=lambda *_: None) == outcome
    argv, env = seen[0]
    assert argv[1].endswith("tests/witness_probe.py") and argv[2:] == ["--stamps", "1", "--parallel", "4"]
    assert not any(k.startswith(("ARD_E2E_WITNESS", "ARD_WITNESS")) for k in env) and env["ARD_EVIDENCEBOOK"] == "/eb"


def test_a_slow_hosted_witness_is_kept_on_a_no(world):
    steps, fail = world
    fail.add("slow")
    assert _up(witness="public", ask=lambda q: "n") == 0
    assert "witness up" not in steps


@pytest.mark.parametrize("witness, probe", [("local", True), ("off", True), ("public", False)])
def test_the_probe_runs_only_for_the_hosted_witness_and_can_be_skipped(world, witness, probe):
    steps, _ = world
    _up(witness=witness, probe=probe)
    assert "probe" not in steps


def test_the_run_names_only_the_witness_it_chose(monkeypatch):
    # a variable an earlier run left in this shell cannot name a witness that is gone
    monkeypatch.setenv("ARD_WITNESS", "local")
    monkeypatch.setenv("ARD_WITNESS_URL", "https://localhost:9")
    monkeypatch.setenv("ARD_WITNESS_KEY", "cd" * 32)
    env = testbed.run_env({})
    assert env["ARD_WITNESS"] == "public" and "ARD_WITNESS_URL" not in env and "ARD_WITNESS_KEY" not in env
    local = {"ARD_WITNESS": "local", "ARD_WITNESS_URL": "https://localhost:1", "ARD_WITNESS_KEY": "ab" * 32}
    assert {k: testbed.run_env(local)[k] for k in local} == local


def test_reopen_refuses_once_the_local_witness_is_gone(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path))
    testbed.write_env(testbed.witness_env_file(), {"ARD_WITNESS": "local", "ARD_WITNESS_URL": "https://localhost:1",
                                                   "ARD_WITNESS_KEY": "ab" * 32})
    with pytest.raises(testbed.Stop, match="no longer running") as stopped:
        testbed.reopen(testbed.config())
    assert stopped.value.cause == "not_set_up"


def test_the_witness_env_file_round_trips(tmp_path):
    f = tmp_path / "w.env"
    env = {"ARD_WITNESS": "local", "SSL_CERT_FILE": str(tmp_path / "a b" / "ca.pem")}
    testbed.write_env(f, env)
    assert testbed.read_env(f) == env


def test_stop_witness_leaves_a_process_that_is_not_ours(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path))
    p = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)"])
    try:
        testbed._pid_file().parent.mkdir(parents=True)
        testbed._pid_file().write_text(str(p.pid))
        testbed.stop_witness(say=lambda *_: None)
        assert p.poll() is None  # still running: its pid file did not make it ours
        assert not testbed._pid_file().exists()
    finally:
        p.kill()
        p.wait()


def _fake_witness(argv_tail):
    """A live process whose command line is ``argv_tail`` after the interpreter, as ``ps`` shows a real witness."""
    return subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)", *argv_tail])


def test_our_witness_is_known_by_its_key_file_when_the_command_line_shows_the_resolved_interpreter(tmp_path, monkeypatch):
    # evidencebook-skills#595: the venv's python resolves to the Homebrew interpreter, so the venv path is not in
    # the command line; the key file's path under the testbed's state dir is.
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path))
    key = tmp_path / "local-witness" / "tls.key"
    p = _fake_witness(["-m", "uvicorn", "--factory", "capsule_anchor.app:create_app", "--host", "127.0.0.1",
                       "--port", "1", "--ssl-keyfile", str(key), "--ssl-certfile", str(key.with_suffix(".crt"))])
    try:
        assert testbed._is_our_witness(p.pid)
        testbed._pid_file().parent.mkdir(parents=True)
        testbed._pid_file().write_text(str(p.pid))
        testbed.stop_witness(say=lambda *_: None)
        p.wait(timeout=10)  # stop_witness ended it: it was recognized
    finally:
        p.kill()
        p.wait()


def test_our_witness_is_known_when_the_terminal_width_is_narrow(tmp_path, monkeypatch):
    # evidencebook-skills#599: with COLUMNS set, procps cuts the command line there, and the key file's path sits at
    # its end; the check reads the whole line.
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path))
    monkeypatch.setenv("COLUMNS", "80")
    key = tmp_path / "local-witness" / "tls.key"
    p = _fake_witness(["-m", "uvicorn", "--factory", "capsule_anchor.app:create_app", "--host", "127.0.0.1",
                       "--port", "1", "--ssl-keyfile", str(key), "--ssl-certfile", str(key.with_suffix(".crt"))])
    try:
        assert testbed._is_our_witness(p.pid)
    finally:
        p.kill()
        p.wait()


@pytest.mark.parametrize("name, tail", [
    ("another testbed's witness", ["capsule_anchor.app:create_app", "--ssl-keyfile", "{other}/local-witness/tls.key"]),
    ("a prefix-sharing path", ["capsule_anchor.app:create_app", "--ssl-keyfile", "{mine}x/local-witness/tls.key"]),
    ("a longer file name", ["capsule_anchor.app:create_app", "--ssl-keyfile", "{key}.bak"]),
    ("a path below the key", ["capsule_anchor.app:create_app", "--ssl-keyfile", "{key}/x"]),
    ("no key file", ["capsule_anchor.app:create_app", "--port", "1"]),
    ("our key file, not capsule-anchor", ["uvicorn", "other:app", "--ssl-keyfile", "{key}"]),
    ("our venv path only", ["{mine}/local-witness/venv/bin/python", "capsule_anchor.app:create_app"]),
])
def test_a_process_that_is_not_the_testbeds_witness_is_refused(tmp_path, monkeypatch, name, tail):
    mine = tmp_path / "mine"
    monkeypatch.setenv("ARD_TESTBED", str(mine))
    tail = [a.format(mine=mine, other=tmp_path / "other", key=mine / "local-witness" / "tls.key") for a in tail]
    p = _fake_witness(tail)
    try:
        assert not testbed._is_our_witness(p.pid), name
    finally:
        p.kill()
        p.wait()


def test_the_one_command_passes_shellcheck():
    if not shutil.which("shellcheck"):
        pytest.skip("shellcheck is not installed")
    subprocess.run(["shellcheck", str(HERE / "testbed.sh")], check=True)


# -- the witness the run names ---------------------------------------------------------------------------------------

def _party_with(env: dict, code: str = "import party as pt; print(pt.WITNESS_URL, pt.WITNESS_KEY, pt.WITNESS_NAME, sep='|')"
                ) -> subprocess.CompletedProcess:
    full = {k: v for k, v in os.environ.items() if not k.startswith("ARD_WITNESS")}
    return subprocess.run([sys.executable, "-c", f"import sys; sys.path.insert(0, {str(HERE)!r}); import _paths; "
                           f"_paths.setup(); {code}"], env={**full, **env}, capture_output=True, text=True)


def test_a_local_witness_is_named_with_its_url_and_key():
    run = _party_with({"ARD_WITNESS": "local", "ARD_WITNESS_URL": "https://localhost:5", "ARD_WITNESS_KEY": "ab" * 32})
    assert run.returncode == 0, run.stderr
    assert run.stdout.strip() == f"https://localhost:5|{'ab' * 32}|the local test witness"


@pytest.mark.parametrize("env", [{"ARD_WITNESS": "local"}, {"ARD_WITNESS": "local", "ARD_WITNESS_URL": "https://x"},
                                 {"ARD_WITNESS": "local", "ARD_WITNESS_KEY": "ab" * 32}])
def test_a_local_witness_without_both_its_url_and_key_is_refused(env):
    run = _party_with(env)
    assert run.returncode != 0 and "needs both ARD_WITNESS_URL and ARD_WITNESS_KEY" in run.stderr


def test_the_hosted_witness_is_the_default():
    run = _party_with({})
    assert run.returncode == 0, run.stderr
    assert run.stdout.split("|")[0] == "https://witness.agentactioncapsule.org"


def test_a_profile_names_a_local_witness_after_init(tmp_path, monkeypatch):
    # deal init can name only the hosted witness: with another one, init runs without one and the profile then names it
    import party as pt
    monkeypatch.setenv("ARD_WITNESS", "local")
    monkeypatch.setattr(pt, "WITNESS_URL", "https://localhost:5")
    monkeypatch.setattr(pt, "WITNESS_KEY", "ab" * 32)
    calls = []

    def run(self, *args):
        calls.append(args)
        if args[0] == "init":
            prof = self.dir / ".config" / "capsule" / "profiles" / f"{self.profile}.yaml"
            prof.parent.mkdir(parents=True, exist_ok=True)
            prof.write_text("store: x\ncheckpoint:\n    interval: 1m\n")
            (self.dir / "deal").mkdir(parents=True, exist_ok=True)
        return {}
    monkeypatch.setattr(pt.Party, "run", run)
    p = pt.Party(tmp_path, "maya")
    p.create("person")
    assert "--no-witness" in calls[0]
    text = (p.dir / ".config" / "capsule" / "profiles" / "ard-maya.yaml").read_text()
    assert "endpoint: https://localhost:5" in text and f"public_key: {'ab' * 32}" in text
    q = pt.Party(tmp_path, "sample-buyer-alder")  # a profile made without a witness on purpose stays without
    calls.clear()
    q.create("person", witness=False)
    assert "endpoint:" not in (q.dir / ".config" / "capsule" / "profiles" / "ard-sample-buyer-alder.yaml").read_text()


def _witness_verb(tmp_path: Path, script: str) -> dict:
    """The environment of a run whose ``capsulectl-deal`` is ``script``, which also notes that it ran."""
    fake = tmp_path / "capsulectl-deal"
    fake.write_text(f"#!/bin/sh\ntouch {tmp_path}/ran\n{script}\n")
    fake.chmod(0o700)
    return {"GOOSE_CAPSULECTL_DEAL": str(fake), "CAPSULECTL_DEAL": str(fake)}


def test_the_hosted_witness_is_capsulectls_read_on_first_use(tmp_path):
    env = _witness_verb(tmp_path, """echo '{"witness_endpoint": "https://w.example", "witness_public_key": "cd"}'""")
    run = _party_with(env, f"import party as pt, os; print(os.path.exists({str(tmp_path / 'ran')!r})); "
                           "print(pt.WITNESS_URL, pt.witness_key(), pt.HOSTED_WITNESS_KEY)")
    assert run.returncode == 0, run.stderr
    assert run.stdout.split() == ["False", "https://w.example", "cd", "cd"]


def test_a_witness_verb_that_fails_stops_the_run_with_its_error(tmp_path):
    run = _party_with(_witness_verb(tmp_path, "echo no such verb >&2; exit 2"), "import party as pt; pt.WITNESS_URL")
    assert run.returncode != 0 and "no such verb" in run.stderr


@pytest.mark.parametrize("env", [{"ARD_WITNESS": "local", "ARD_WITNESS_URL": "https://localhost:5",
                                  "ARD_WITNESS_KEY": "ab" * 32}, {"ARD_WITNESS": "off"}, {}])
def test_importing_the_demo_runs_no_witness_verb(tmp_path, env):
    code = "import buyer, party as pt, screens; print(pt.WITNESS_NAME)"
    if env.get("ARD_WITNESS") == "local":
        code += "; print(pt.witness_key(), buyer.OPERATOR_FACTS['witness'])"
    run = _party_with({**_witness_verb(tmp_path, "exit 2"), **env}, code)
    assert run.returncode == 0, run.stderr
    assert not (tmp_path / "ran").exists()


def test_the_pack_trusts_the_runs_witness(monkeypatch):
    import pack as packs
    import party as pt
    monkeypatch.setattr(pt, "WITNESS_KEY", "ab" * 32)
    got = {}
    monkeypatch.setattr(packs, "compile_source", lambda text, version, work=None: got.setdefault("text", text))
    packs.starting()
    assert "ab" * 32 in got["text"] and pt.HOSTED_WITNESS_KEY not in got["text"]


def test_every_window_is_handed_the_local_witness(monkeypatch):
    spec = importlib.util.spec_from_file_location("open_windows_tb", HERE / "goose" / "open-windows.py")
    ow = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ow)
    for k, v in {"CAPSULE_ENGINE": "/e", "ARD_EVIDENCEBOOK": "/b", "CAPSULECTL_DEAL": "/d", "ARD_WITNESS": "local",
                 "ARD_WITNESS_URL": "https://localhost:5", "ARD_WITNESS_KEY": "ab" * 32, "SSL_CERT_FILE": "/ca.pem"}.items():
        monkeypatch.setenv(k, v)
    for role in testbed.AGENTS:
        args = ow.recipe(role, "fake")["extensions"][0]["args"]
        assert {"ARD_WITNESS=local", "ARD_WITNESS_URL=https://localhost:5", f"ARD_WITNESS_KEY={'ab' * 32}",
                "SSL_CERT_FILE=/ca.pem"} <= set(args)


# -- the two screens ---------------------------------------------------------------------------------------------------

def test_the_rail_screen_says_who_paid_whom_in_plain_words(tmp_path):
    from cast import label
    feeds.payment(tmp_path, "invoice", "maya", "kestrel", 1000, "f" * 64, "simulated")
    feeds.payment(tmp_path, "paid", "maya", "kestrel", 1000, "e" * 64, "simulated")
    feeds.payment(tmp_path, "not_paid", "maya", "alder", 2000, "d" * 64, "lightning")
    events = [json.loads(x) for x in feeds.path(tmp_path, "rail").read_text().splitlines()]
    assert all(len(e["reference"]) == 12 for e in events)  # never a whole hash
    said = [feeds.words("rail", e, label) for e in events]
    assert "Kestrel Print made an invoice for 1 sat to Maya (simulated: no money moves)" in said[0]
    assert "Maya paid Kestrel Print 1 sat (simulated: no money moves)" in said[1]
    assert "Maya's payment of 2 sat to Alder Print Co. did not go through; no money moved" in said[2]
    assert "simulated" not in said[2]


def test_a_feed_that_cannot_be_written_never_fails_the_step(tmp_path):
    blocked = tmp_path / "home"
    blocked.write_text("a file where the home's folder would be")
    feeds.payment(blocked, "paid", "maya", "alder", 2000, "c" * 64, "simulated")  # no exception


def test_follow_waits_for_a_line_to_be_written_whole(tmp_path):
    f = feeds.path(tmp_path, "rail")
    f.parent.mkdir(parents=True)
    f.write_text(json.dumps({"n": 1}) + "\n" + '{"n": 2')
    it = feeds.follow(tmp_path, "rail", poll_s=0)
    assert next(it) == {"n": 1}
    with open(f, "a") as fh:
        fh.write("}\n")
    assert next(it) == {"n": 2}


def test_watch_once_prints_what_the_role_saw(tmp_path):
    feeds.payment(tmp_path, "paid", "maya", "alder", 2000, "c" * 64, "simulated")
    run = subprocess.run([sys.executable, str(HERE / "watch.py"), "rail", "--once", "--home", str(tmp_path)],
                         capture_output=True, text=True, env={k: v for k, v in os.environ.items() if k != "ARD_HOME"})
    assert run.returncode == 0, run.stderr
    assert "The payment rail" in run.stdout and "Maya paid Alder Print Co. 2 sat" in run.stdout


def test_reset_counts_an_open_screen_among_the_demos_own(tmp_path):
    import reset
    (tmp_path / ".watch-rail.lock").write_text("")
    assert tmp_path / ".watch-rail.lock" in reset._locks(tmp_path)
    assert "watch.py" in reset.SCRIPTS


def test_a_successful_up_leaves_its_screens_and_witness_running(world):
    steps, _ = world
    assert _up() == 0
    assert "screens down" not in steps and steps[-1] == "windows"


def test_stop_screens_signals_only_our_own_watch_process(tmp_path, monkeypatch):
    import reset
    (tmp_path / ".watch-rail.lock").write_text("")
    killed = []
    monkeypatch.setattr(reset, "_lsof", lambda *a: [(111, "3w", a[0]), (222, "4w", a[0])])
    monkeypatch.setattr(reset, "_runs_our_script", lambda pid: pid == 111)
    monkeypatch.setattr(testbed.os, "kill", lambda pid, sig: killed.append(pid))
    testbed.stop_screens(tmp_path)
    assert killed == [111]


C = "http://127.0.0.1:9"  # the catalog stand-in's origin, as the buyer knows it


def _check(monkeypatch, offer, served):
    import ard
    monkeypatch.setattr(ard, "_fetch", lambda url, body=None: json.dumps(served).encode())
    item = {"id": "kestrel", "checks": []}
    return ard._catalog_check(item, offer, C), item


OFFER = {"item": "200 badges", "price_msat": 1000, "product": "badges-200",
         "catalog": f"{C}/catalog/kestrel/badges-200.json"}
SERVED = {"seller": "kestrel", "product": "badges-200", "title": "200 badges", "price_msat": 1000}


def test_a_listing_is_checked_against_this_sellers_entry_in_the_catalog(monkeypatch):
    import ard
    ok, item = _check(monkeypatch, OFFER, SERVED)
    assert ok and "problem" not in item and "catalog (a stand-in)" in item["checks"][0]
    ok, item = _check(monkeypatch, OFFER, {**SERVED, "price_msat": 500})  # the catalog says 500 msat: refused
    assert not ok and item["problem"] == ard.CATALOG_DIFFERS


@pytest.mark.parametrize("link", [
    f"{C}/catalog/alder/badges-200.json",  # another seller's entry, copying its price
    "http://127.0.0.1:8/catalog/kestrel/badges-200.json",  # a catalog on another host the listing names
    None,  # no catalog at all: refused, never passed in silence
])
def test_a_listing_that_links_no_entry_of_this_seller_in_the_catalog_is_refused(monkeypatch, link):
    import ard
    offer = {k: v for k, v in OFFER.items() if k != "catalog"} | ({"catalog": link} if link else {})
    ok, item = _check(monkeypatch, offer, SERVED)
    assert not ok and item["problem"] == ard.CATALOG_UNLINKED


def test_an_entry_the_catalog_serves_for_another_seller_is_refused(monkeypatch):
    import ard
    ok, item = _check(monkeypatch, OFFER, {**SERVED, "seller": "alder"})
    assert not ok and item["problem"] == ard.CATALOG_DIFFERS


def test_the_stage_serves_each_sellers_product_and_shows_each_read(tmp_path, monkeypatch):
    import stage
    st = stage.Stage.__new__(stage.Stage)
    st.home = tmp_path
    got = json.loads(st.page("/catalog/kestrel/badges-200.json"))
    assert (got["title"], got["price_msat"], got["stand_in"]) == ("200 conference badges, delivered by Friday", 1000, True)
    assert st.page("/catalog/kestrel/mugs.json") is None and st.page("/catalog/../x.json") is None
    from cast import label
    (event,) = [json.loads(x) for x in feeds.path(tmp_path, "catalog").read_text().splitlines()]
    assert "A buyer's agent read Kestrel Print's product badges-200" in feeds.words("catalog", event, label)


def test_the_catalog_screen_lists_what_the_catalog_holds(tmp_path):
    run = subprocess.run([sys.executable, str(HERE / "watch.py"), "catalog", "--once", "--home", str(tmp_path)],
                         capture_output=True, text=True, env={k: v for k, v in os.environ.items() if k != "ARD_HOME"})
    assert run.returncode == 0, run.stderr
    assert "not a real store" in run.stdout
    assert "Kestrel Print: product badges-200, 200 conference badges, delivered by Friday, 1 sat" in run.stdout


def test_a_countersigner_that_does_not_start_stops_the_run(world):
    steps, fail = world
    fail.add("countersigner up")
    with pytest.raises(testbed.Stop, match="countersigner did not start"):
        _up()
    assert "windows" not in steps and steps[-4:] == ["screens down", "tmux closed", "countersigner down", "witness down"]


def test_the_countersigner_needs_python_311_even_with_the_hosted_witness(world, monkeypatch):
    # it runs capsule-anchor as the local witness does: refused before the reset, not after the seed
    steps, _ = world
    monkeypatch.setattr(testbed.sys, "version_info", (3, 10, 0))
    monkeypatch.setattr(testbed.shutil, "which", lambda name: None)
    with pytest.raises(testbed.Stop, match="Python 3.11"):
        _up(witness="public")
    assert steps == ["probe"]  # measuring the hosted witness changes nothing


def test_the_countersigner_screen_says_what_it_signed_and_that_it_is_not_independent(tmp_path):
    from cast import label
    feeds.countersigned(tmp_path, "maya", "deal-0123456789abcdef", {"rung": "countersigned", "through_step": 7,
                                                                    "steps": 7, "signer": "x"})
    feeds.countersigned(tmp_path, "maya", "deal-0123456789abcdef", {"finding": "not_countersigned"})
    a, b = [feeds.words("countersigner", json.loads(x), label)
            for x in feeds.path(tmp_path, "countersigner").read_text().splitlines()]
    assert ("Maya's book sent its own records of deal 01234567 (digests and seal times, and its own payments' amounts, "
            "fees, references and status; never the other side's records); the demo's countersigner signed records 1 to "
            "7 of 7, as capsulectl reports.") in a
    assert "no countersignature counts yet (capsulectl's finding: not_countersigned)" in b
    # u640: the countersigner sees the party's own payment legs, never a preimage or the counterparty's legs
    assert "seal times" in feeds.HEADINGS["countersigner"] and "payment reference" in feeds.HEADINGS["countersigner"] and "never a payment's secret" in feeds.HEADINGS[
        "countersigner"] and "not independent" in feeds.HEADINGS["countersigner"]
    assert "not independent" in testbed.TITLES["countersigner"]


# -- the screens run in tmux, never in Terminal windows (Ethan, 2026-11-26) ------------------------------------------

def _tmux_world(monkeypatch, has_session: bool):
    calls = []

    def tmux(*args):
        calls.append(args)
        return subprocess.CompletedProcess(args, 0 if args[0] != "has-session" or has_session else 1, "", "")
    monkeypatch.setattr(testbed, "_tmux", tmux)
    monkeypatch.setattr(testbed.shutil, "which", lambda name: "/opt/homebrew/bin/tmux" if name == "tmux" else None)
    return calls


def test_the_first_screen_starts_the_testbed_tmux_session(monkeypatch):
    calls = _tmux_world(monkeypatch, has_session=False)
    testbed.open_screen("countersigner", {"ARD_HOME": "/tmp/h"})
    new = calls[-1]
    assert new[:3] == ("new-session", "-d", "-s") and new[3] == testbed.TMUX_SESSION
    assert new[new.index("-n") + 1] == "Countersigner (testbed, not independent)"
    assert "export ARD_HOME=/tmp/h; exec " in new[-1] and new[-1].endswith("watch.py countersigner")


def test_later_screens_are_windows_of_that_session(monkeypatch):
    calls = _tmux_world(monkeypatch, has_session=True)
    testbed.open_screen("rail", {})
    assert calls[-1][:4] == ("new-window", "-d", "-t", f"={testbed.TMUX_SESSION}:") and "Rail (testbed)" in calls[-1]


def test_no_screen_opens_a_terminal_window():
    src = (HERE / "testbed.py").read_text()
    assert 'application "Terminal"' not in src and "do script" not in src


def test_without_tmux_the_screens_are_refused_plainly(monkeypatch):
    monkeypatch.setattr(testbed.shutil, "which", lambda name: None)
    with pytest.raises(testbed.Stop, match="brew install tmux"):
        testbed.open_screen("rail", {})


def test_close_screens_ends_only_the_testbed_session(monkeypatch):
    calls = _tmux_world(monkeypatch, has_session=True)
    testbed.close_screens()
    assert calls == [("kill-session", "-t", f"={testbed.TMUX_SESSION}")]


# -- the agents as goose command line sessions (evidencebook-skills#447) -----------------------------------------------

def test_the_agents_default_to_goose_desktop_and_name_only_known_modes(tmp_path):
    base = "roles: [alder, kestrel, adjudicator, maya]\nwitness: public\nrail: fake\n"
    assert testbed.config()["agents"] == "desktop"
    assert testbed.config(_cfg(tmp_path, base))["agents"] == "desktop"
    assert testbed.config(_cfg(tmp_path, base + "agents: cli\n"))["agents"] == "cli"
    with pytest.raises(testbed.Stop, match="agents is one of desktop, cli"):
        testbed.config(_cfg(tmp_path, base + "agents: terminal\n"))


def test_up_with_cli_agents_ends_the_old_sessions_resets_and_opens_goose_sessions_not_windows(world):
    steps, fail = world
    fail.add("goose")  # a Goose Desktop that runs is not asked about, and no window is opened for it
    assert _up(agents="cli") == 0
    assert steps == ["agents closed", "reset", "witness down", "witness up", "seed", "countersigner up", "tmux closed",
                     "screen witness", "screen rail", "screen catalog", "screen countersigner", "agents"]
    assert "windows" not in steps and "osascript" not in steps


def test_up_with_desktop_agents_opens_the_windows_and_first_ends_goose_sessions_a_cli_run_left(world):
    """Switching from a cli run: its goose sessions end before the reset, whichever mode this run is in."""
    steps, _ = world
    assert _up(agents="desktop") == 0
    assert steps[-1] == "windows" and "agents" not in steps and steps.index("agents closed") < steps.index("reset")


def test_cli_agents_that_do_not_start_stop_the_run_like_windows_that_do_not_open(world):
    steps, fail = world
    fail.add("agents")
    assert _up(agents="cli") == 1
    assert steps[-5:] == ["agents", "screens down", "tmux closed", "countersigner down", "witness down"]


def test_down_ends_the_goose_sessions_before_the_reset_and_asks_nothing_about_desktop(world):
    steps, fail = world
    fail.add("goose")
    asked = []
    assert testbed.down(say=lambda *_: None, ask=lambda q: asked.append(q) or "n", cli=True) == 0
    assert asked == [] and steps.index("agents closed") < steps.index("reset") and steps[-2:] == ["tmux closed", "witness down"]


def test_down_leaves_the_witness_when_reset_refuses_with_cli_agents(world):
    steps, fail = world
    fail.add("reset")
    with pytest.raises(testbed.Stop, match="witness was left running"):
        testbed.down(say=lambda *_: None, cli=True)
    assert steps == ["agents closed", "reset"]


def _argv_world(monkeypatch):
    calls = []
    monkeypatch.setattr(testbed.subprocess, "run", lambda argv, **kw: calls.append(list(argv)) or subprocess.CompletedProcess(
        argv, 0, "", ""))
    return calls


@pytest.mark.parametrize("inside", [None, "/private/tmp/tmux-501/default,123,0"])
def test_every_tmux_call_names_the_testbeds_own_server_whatever_tmux_says(monkeypatch, tmp_path, inside):
    """Rerun 3's first `up` landed on the default server when TMUX was blanked: no call may leave the server to tmux."""
    monkeypatch.delenv("ARD_TESTBED_TMUX", raising=False)
    monkeypatch.delenv("ARD_TESTBED", raising=False)
    if inside is None:
        monkeypatch.delenv("TMUX", raising=False)
    else:
        monkeypatch.setenv("TMUX", inside)
    calls = _argv_world(monkeypatch)
    monkeypatch.setattr(testbed.shutil, "which", lambda name: "/opt/homebrew/bin/tmux")
    testbed._tmux("has-session", "-t", "=ard-testbed")
    testbed.close_screens()
    testbed.close_agents()
    testbed.open_screen("rail", {})
    assert calls and all(c[:3] == ["tmux", "-L", "ard-testbed"] for c in calls)


def test_two_testbed_folders_never_share_a_tmux_server(monkeypatch, tmp_path):
    monkeypatch.delenv("ARD_TESTBED_TMUX", raising=False)
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path / "a"))
    a = testbed.tmux_socket()
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path / "b"))
    b = testbed.tmux_socket()
    assert a != b and a.startswith("ard-testbed-") and b != "ard-testbed"
    monkeypatch.setenv("ARD_TESTBED_TMUX", "mine-1")
    assert testbed.tmux_socket() == "mine-1" and testbed.attach_command() == "tmux -L mine-1 attach -t ard-testbed"


def _fake_windows(monkeypatch, running, died=()):
    """A tmux session whose windows are ``running`` (names); a new window opens unless its role is in ``died``."""
    names, made, dead = set(running), [], set()

    def tmux(*args):
        out = ""
        if args[0] == "list-windows":
            out = "".join(f"{1 if n in dead else 0}|{n}\n" for n in sorted(names))
        elif args[0] == "capture-pane":
            out = "\n\nError: extension failed to start\n\n" if args[-1].split(":=", 1)[1] in dead else ""
        elif args[0] == "kill-window":
            names.discard(args[2].split(":=", 1)[1])
            dead.discard(args[2].split(":=", 1)[1])
        return subprocess.CompletedProcess(args, 0, out, "")
    monkeypatch.setattr(testbed, "_tmux", tmux)
    monkeypatch.setattr(testbed.shutil, "which", lambda name: "/opt/homebrew/bin/tmux")
    monkeypatch.setattr(testbed.time, "sleep", lambda s: None)

    def new_window(name, cmd, what, keep_failed=False):
        made.append((name, cmd))
        names.add(name)
        if any(testbed.agent_window(r) == name for r in died):
            dead.add(name)  # the window stays, dead, as remain-on-exit failed leaves it
    monkeypatch.setattr(testbed, "_new_window", new_window)
    return names, made


class _Ow:
    rail_problem = staticmethod(lambda home, rail: "")  # the history agrees with the rail

    """Stands in for open-windows.py: one command per role."""
    class ConfigError(Exception):
        pass

    @staticmethod
    def cli_commands(rail, env, folder, refresh=False):
        return {r: f"exec goose run {r}" for r in testbed.AGENTS}


def test_cli_agents_start_in_order_with_maya_last_and_say_where_they_are(monkeypatch):
    names, made = _fake_windows(monkeypatch, running=set())
    monkeypatch.setattr(testbed, "_open_windows_module", lambda: _Ow)
    said = []
    assert testbed.open_agents_cli({}, "fake", True, said.append) == 0
    assert [n for n, _ in made] == ["Alder (agent)", "Kestrel (agent)", "Adjudicator (agent)", "Maya (agent)"]
    assert testbed.attach_command() in said[-1] and "Ctrl-C" in said[-1] and "twice" not in said[-1]
    assert "until it prints 'session closed'" in " ".join(said[-1].split())  # the RUNBOOK's words (#736)
    assert all(len(row) <= 80 for row in said[-1].splitlines()) and len(said[-1].splitlines()) > 1  # wrapped at words
    assert testbed.attach_command() in said[-1]  # the command to paste is never broken across rows
    assert said[0] == "started the alder, kestrel, adjudicator, maya goose sessions"


def test_reopen_starts_only_the_sessions_that_were_quit_and_a_second_reopen_starts_none(monkeypatch):
    names, made = _fake_windows(monkeypatch, running={"Alder (agent)", "Kestrel (agent)", "Witness (testbed)"})
    monkeypatch.setattr(testbed, "_open_windows_module", lambda: _Ow)
    first = []
    assert testbed.open_agents_cli({}, "fake", False, first.append) == 0
    assert first[0] == "started the adjudicator, maya goose sessions"  # which sessions the reopen restarted (#736)
    assert [n for n, _ in made] == ["Adjudicator (agent)", "Maya (agent)"]
    said = []
    assert testbed.open_agents_cli({}, "fake", False, said.append) == 0
    assert len(made) == 2 and "already running" in said[0]


def test_a_goose_session_that_ends_at_start_fails_the_open_and_says_how_to_read_why(monkeypatch):
    names, made = _fake_windows(monkeypatch, running=set(), died=("kestrel",))
    monkeypatch.setattr(testbed, "_open_windows_module", lambda: _Ow)
    said = []
    assert testbed.open_agents_cli({}, "fake", True, said.append) == 1
    assert "the kestrel goose session ended at start; it printed:" in said[0] and "Error: extension failed to start" in said[0]
    assert "goose run kestrel" in said[1]  # and the command to run it by hand


def test_a_failed_session_left_from_before_is_not_running_and_is_replaced_on_reopen(monkeypatch):
    names, made = _fake_windows(monkeypatch, running={"Alder (agent)", "Kestrel (agent)", "Adjudicator (agent)",
                                                      "Maya (agent)"})
    monkeypatch.setattr(testbed, "_open_windows_module", lambda: _Ow)
    names.add("Maya (agent)")
    dead = {"Maya (agent)"}
    inner = testbed._tmux

    def tmux(*args):
        if args[0] == "list-windows":  # Maya's session failed earlier: its window is still there, dead
            return subprocess.CompletedProcess(args, 0, "".join(f"{1 if n in dead else 0}|{n}\n" for n in sorted(names)), "")
        if args[0] == "kill-window":
            dead.discard(args[2].split(":=", 1)[1])
            names.discard(args[2].split(":=", 1)[1])
        return inner(*args)
    monkeypatch.setattr(testbed, "_tmux", tmux)
    assert testbed.agent_windows_open() == {"alder", "kestrel", "adjudicator"}
    assert testbed.open_agents_cli({}, "fake", False, lambda *_: None) == 0
    assert [n for n, _ in made] == ["Maya (agent)"]


def test_agents_the_cli_cannot_start_are_refused_in_the_testbeds_words(monkeypatch):
    class Bad(_Ow):
        @staticmethod
        def cli_commands(rail, env, folder, refresh=False):
            raise Bad.ConfigError("the goose command line is not installed")
    monkeypatch.setattr(testbed, "_open_windows_module", lambda: Bad)
    _fake_windows(monkeypatch, running=set())
    with pytest.raises(testbed.Stop, match="goose command line is not installed"):
        testbed.open_agents_cli({}, "fake", True)


def test_close_agents_ends_only_the_agent_windows_by_exact_name(monkeypatch):
    names, _ = _fake_windows(monkeypatch, running={"Alder (agent)", "Maya (agent)", "Rail (testbed)", "Alder"})
    testbed.close_agents()
    assert names == {"Rail (testbed)", "Alder"}


def test_reopen_with_cli_agents_does_not_open_goose_desktop(monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_TESTBED", str(tmp_path))
    got = []
    monkeypatch.setattr(testbed, "open_agents_cli", lambda env, rail, refresh, say=print: got.append(refresh) or 0)
    monkeypatch.setattr(testbed, "open_windows", lambda env, rail: pytest.fail("Goose Desktop was started"))
    c = testbed.config()
    c["agents"] = "cli"
    assert testbed.reopen(c) == 0 and got == [False]  # same root: settings are not copied again


def test_no_tmux_call_leaves_the_testbeds_server_in_the_source():
    src = (HERE / "testbed.py").read_text()
    assert src.count('subprocess.run(["tmux"') == 1  # _tmux, which names the server


# -- goose/open-windows.py: the command line's own start ------------------------------------------------------------

@pytest.fixture
def ow(monkeypatch, tmp_path):
    spec = importlib.util.spec_from_file_location("open_windows_cli_tb", HERE / "goose" / "open-windows.py")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    demo = tmp_path / "demo-goose"
    (demo / "config").mkdir(parents=True)
    (demo / "config" / "config.yaml").write_text("GOOSE_PROVIDER: claude-acp\nextensions: {}\n")
    (demo / "data" / "sessions").mkdir(parents=True)
    (demo / "data" / "sessions" / "sessions.db").write_text("desktop's chats")
    acp = tmp_path / "acp"
    (acp / "node_modules" / ".bin").mkdir(parents=True)
    (acp / "node_modules" / ".bin" / "claude-agent-acp").write_text("")
    goose = tmp_path / "bin" / "goose"
    goose.parent.mkdir()
    goose.write_text("#!/bin/sh\n")
    goose.chmod(0o755)
    monkeypatch.setenv("ARD_GOOSE_ROOT", str(demo))
    monkeypatch.setenv("ARD_ACP_PREFIX", str(acp))
    monkeypatch.setattr(mod, "SYSTEM_CONFIG", tmp_path / "no-system-config.yaml")
    monkeypatch.setattr(mod, "launchd_env", lambda name: pytest.fail("the command line does not read launchd"))
    mod.test_env = {"PATH": f"{goose.parent}:/usr/bin", "HOME": str(tmp_path), "CAPSULE_ENGINE": "/e",
                    "ARD_EVIDENCEBOOK": "/b", "CAPSULECTL_DEAL": "/d", "ARD_WITNESS": "local",
                    "ARD_WITNESS_URL": "https://localhost:5", "ARD_WITNESS_KEY": "ab" * 32, "SSL_CERT_FILE": "/ca.pem",
                    "ARD_STAGE_PORT": "50123"}
    for k, v in mod.test_env.items():
        if k not in ("PATH", "HOME"):
            monkeypatch.setenv(k, v)
    monkeypatch.setattr(mod.envhelp, "message", lambda *a, **k: None)  # the three paths are fake here
    return mod


def test_cli_commands_run_each_agent_on_the_testbeds_own_root_with_the_keychain_closed(ow, tmp_path):
    folder = tmp_path / "agents"
    cmds = ow.cli_commands("fake", ow.test_env, folder, refresh=True)
    assert list(cmds) == ["alder", "kestrel", "adjudicator", "maya"]  # Maya last
    root = folder / "goose-root"
    for role, cmd in cmds.items():
        assert cmd.startswith(f"cd {folder} && exec env -u GOOSE_ADDITIONAL_CONFIG_FILES ")  # not the checkout (#1757)
        for want in ("GOOSE_DISABLE_KEYRING=true", f"GOOSE_PATH_ROOT={root}", "GOOSE_PROVIDER=claude-acp", "ARD_ACP_PREFIX=",
                     "ARD_PYTHON=", "GOOSE_SEARCH_PATHS="):
            assert want in cmd
        assert f" run --recipe {folder}/recipe-{role}.yaml --interactive" in cmd and "/bin/goose" in cmd
    # the root is a copy of the demo Goose's settings; Desktop's chats are not copied
    assert (root / "config" / "config.yaml").is_file() and not (root / "data").exists()


def test_the_session_database_is_made_once_before_the_four_sessions_start(ow, tmp_path):
    """evidencebook-skills#541: four goose sessions starting at once on a root with no database race for it and one ends with
    "database is locked"; one goose command made first leaves them a database to open."""
    log = tmp_path / "goose-calls"
    goose = Path(ow.test_env["PATH"].split(":")[0]) / "goose"
    goose.write_text(f'#!/bin/sh\necho "$GOOSE_PATH_ROOT $@" >> {log}\n/bin/mkdir -p "$GOOSE_PATH_ROOT/data/sessions"\n'
                     '/usr/bin/touch "$GOOSE_PATH_ROOT/data/sessions/sessions.db"\n')
    folder = tmp_path / "agents"
    ow.cli_commands("fake", ow.test_env, folder, refresh=True)
    root = folder / "goose-root"
    assert log.read_text().splitlines() == [f"{root} session list"]
    assert (root / "data" / "sessions" / "sessions.db").is_file()
    ow.cli_commands("fake", ow.test_env, folder, refresh=False)  # every start runs it: a file from a start cut short is no database
    assert len(log.read_text().splitlines()) == 2


def test_a_goose_that_cannot_make_its_database_is_reported_before_any_session_starts(ow, tmp_path):
    goose = Path(ow.test_env["PATH"].split(":")[0]) / "goose"
    goose.write_text("#!/bin/sh\necho 'disk full' >&2\nexit 3\n")
    with pytest.raises(ow.ConfigError, match="Goose could not set up its session folder in .*Goose said: disk full. Run the same command again"):
        ow.cli_commands("fake", ow.test_env, tmp_path / "agents", refresh=True)


@pytest.mark.skipif(not os.access("/Applications/Goose.app/Contents/Resources/bin/goose", os.X_OK), reason="Goose.app is needed")
def test_four_real_goose_processes_start_on_an_empty_root_once_its_database_is_made(ow, tmp_path):
    """evidencebook-skills#541 with the real goose: made first, the database does not lock for four concurrent starts."""
    goose = "/Applications/Goose.app/Contents/Resources/bin/goose"
    for i in range(3):
        root = tmp_path / f"root{i}"
        root.mkdir()
        given = {"GOOSE_DISABLE_KEYRING": "true", "GOOSE_PATH_ROOT": str(root), "HOME": str(tmp_path), "PATH": "/usr/bin:/bin"}
        ow.create_session_db(goose, root, given)
        procs = [subprocess.Popen([goose, "session", "list"], env=given, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
                 for _ in range(4)]
        try:
            outs = [(p.communicate(timeout=60)[0], p.returncode) for p in procs]
        finally:  # a goose that hangs is ended, and every process is reaped, whatever the assertion says
            for p in procs:
                if p.poll() is None:
                    p.kill()
                p.wait()
        assert all(rc == 0 and "locked" not in out for out, rc in outs), outs


def _marker(tmp_path, monkeypatch, *, commit=None, stamp=None, pid=None, text=None):
    """A ``.main-resolved`` in a demo home, as setup.sh leaves it (by default: this checkout, now, this process)."""
    head = "a" * 40
    monkeypatch.setattr(testbed, "_checkout_head", lambda: head)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "examples"))
    (tmp_path / "examples").mkdir(exist_ok=True)
    path = tmp_path / "examples" / ".main-resolved"
    path.write_text(text if text is not None else f"{commit or head} {int(time.time()) if stamp is None else stamp} {os.getpid() if pid is None else pid}\n")
    return path


def test_up_hands_the_main_flag_to_its_reset_alone_and_uses_up_the_marker(world, tmp_path, monkeypatch):
    """The set-up's marker (#542) is read by this run's reset only; nothing started later inherits it (a tmux server's shells,
    a reset run by hand) and a second ``up`` finds none, so its reset follows main."""
    envs = []
    real = testbed.subprocess.run
    monkeypatch.setattr(testbed.subprocess, "run", lambda argv, **kw: (envs.append((list(argv), (kw.get("env") or {}).get("ARD_MAIN_RESOLVED"))), real(argv, **kw))[1])
    marker = _marker(tmp_path, monkeypatch)
    _up(agents="cli")
    assert "ARD_MAIN_RESOLVED" not in os.environ and not marker.exists()
    is_reset = lambda argv: argv[1:3] and argv[1].endswith("demo.py") and argv[2] == "reset"
    assert [flag for argv, flag in envs if is_reset(argv)] == ["1"]
    assert set(flag for argv, flag in envs if not is_reset(argv)) <= {None}
    envs.clear()
    _up(agents="cli")  # no set-up before this one
    assert [flag for argv, flag in envs if is_reset(argv)] == [None]
    # a testbed.sh from #543 exports the flag itself: with no valid marker the reset still follows main, and nothing inherits it
    envs.clear()
    monkeypatch.setenv("ARD_MAIN_RESOLVED", "1")
    _marker(tmp_path, monkeypatch, commit="0" * 40)
    _up(agents="cli")
    assert [flag for argv, flag in envs if is_reset(argv)] == [None] and "ARD_MAIN_RESOLVED" not in os.environ


@pytest.mark.parametrize("what, kw", [
    ("another commit", {"commit": "0" * 40}),
    ("another process", {"pid": os.getpid() + 1}),
    ("an earlier day", {"stamp": int(time.time()) - 86400}),
    ("a time to come", {"stamp": int(time.time()) + 3600}),
    ("garbage", {"text": "not a marker\n"}),
    ("nothing but spaces", {"text": "  \n"}),
])
def test_a_marker_that_does_not_vouch_for_this_run_is_ignored_and_deleted(tmp_path, monkeypatch, what, kw):
    marker = _marker(tmp_path, monkeypatch, **kw)
    assert testbed.main_resolved_by_set_up() is False and not marker.exists(), what


def test_the_real_head_query_agrees_with_what_the_set_up_writes(tmp_path):
    """No stand-ins: the marker setup.sh writes is ``git rev-parse HEAD`` of the checkout, this process's id and the time,
    and testbed.py's own check of them (real git, real process id) accepts it."""
    head = subprocess.run(["git", "-C", str(HERE), "rev-parse", "HEAD"], capture_output=True, text=True, check=True).stdout.strip()
    code = ("import os, sys, time; sys.path.insert(0, %r); import testbed\n"
            "open(os.environ['ARD_DEMO_DIR'] + '/.main-resolved', 'w').write('%s %%d %%d\\n' %% (time.time(), os.getpid()))\n"
            "print(testbed.main_resolved_by_set_up())") % (str(HERE), head)
    out = subprocess.run([sys.executable, "-c", code], env={**os.environ, "ARD_DEMO_DIR": str(tmp_path)}, capture_output=True, text=True)
    assert out.stdout.strip() == "True", out.stdout + out.stderr


def test_a_marker_that_vouches_for_this_run_counts_once(tmp_path, monkeypatch):
    marker = _marker(tmp_path, monkeypatch)
    assert testbed.main_resolved_by_set_up() is True and not marker.exists()
    assert testbed.main_resolved_by_set_up() is False  # and nothing is left: no marker, no word


def test_a_goose_that_prints_nothing_or_does_not_answer_is_reported_in_plain_words(ow, tmp_path, monkeypatch):
    goose = Path(ow.test_env["PATH"].split(":")[0]) / "goose"
    goose.write_text("#!/bin/sh\nexit 4\n")
    with pytest.raises(ow.ConfigError, match=r"session folder in .*\. Goose printed nothing and exited with status 4\. Run the same command again"):
        ow.cli_commands("fake", ow.test_env, tmp_path / "agents", refresh=True)

    def slow(*a, **k):
        raise subprocess.TimeoutExpired(a[0], 60)
    monkeypatch.setattr(ow.subprocess, "run", slow)
    with pytest.raises(ow.ConfigError, match=r"Goose did not answer within 60 seconds\. Run the same command again") as e:
        ow.cli_commands("fake", ow.test_env, tmp_path / "agents2", refresh=True)
    assert "timed out" not in str(e.value)


def test_testbed_sh_hands_over_to_the_checkouts_own_copy_after_the_set_up_and_sets_no_flag():
    """evidencebook-skills#542: the running text is the old file once the set-up moved the checkout, so after the set-up it
    execs the checkout's testbed.sh, which skips the set-up; the hand-over is once and not inherited."""
    text = (HERE / "testbed.sh").read_text()
    assert text.index('/setup.sh"') < text.index("ARD_TESTBED_SET_UP_DONE=1 exec") < text.index('testbed.py" up')
    assert "ARD_MAIN_RESOLVED" not in text  # one mechanism: the marker (testbed.py), for a run an old testbed.sh started


def test_the_recipes_read_the_testbeds_environment_and_their_own_chat_record(ow, tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS_URL", "https://stale.example")  # this shell's leftover, not the run's
    folder = tmp_path / "agents"
    ow.cli_commands("fake", ow.test_env, folder, refresh=True)
    for role in ("alder", "kestrel", "adjudicator", "maya"):
        args = json.loads((folder / f"recipe-{role}.yaml").read_text())["extensions"][0]["args"]
        assert "ARD_WITNESS_URL=https://localhost:5" in args and "ARD_STAGE_PORT=50123" in args
        assert "ARD_WITNESS_URL=https://stale.example" not in args
        assert "ARD_OPEN_PAGES=0" in args
    maya = json.loads((folder / "recipe-maya.yaml").read_text())
    db = [a for a in maya["extensions"][0]["args"] if a.startswith("ARD_GOOSE_DB=")]
    assert db == [f"ARD_GOOSE_DB={folder / 'goose-root' / 'data' / 'sessions' / 'sessions.db'}"]
    assert "http://127.0.0.1:50123/search" in maya["instructions"]


def test_the_provider_check_reads_the_commands_environment_not_launchd(ow, tmp_path):
    env = {**ow.test_env, "GOOSE_ADDITIONAL_CONFIG_FILES": "/x.yaml"}
    with pytest.raises(ow.ConfigError, match="this shell hands Goose more config files .*unset GOOSE_ADDITIONAL_CONFIG_FILES"):
        ow.cli_commands("fake", env, tmp_path / "agents", refresh=True)
    # the provider is the one this environment names, which the sessions are handed as it was checked
    env = {**ow.test_env, "GOOSE_PROVIDER": "codex"}
    with pytest.raises(ow.ConfigError, match="runs its own agent"):
        ow.cli_commands("fake", env, tmp_path / "agents2", refresh=True)


def test_the_provider_check_for_desktop_still_reads_launchd(ow, monkeypatch):
    seen = []
    monkeypatch.setattr(ow, "launchd_env", lambda name: seen.append(name) or "")
    ow.check_provider(Path(os.environ["ARD_GOOSE_ROOT"]))
    assert seen == ["GOOSE_ADDITIONAL_CONFIG_FILES", "GOOSE_PROVIDER"]


def test_a_mac_without_the_goose_command_line_is_refused_plainly(ow, tmp_path, monkeypatch):
    monkeypatch.setattr(ow, "BUNDLED_GOOSE", str(tmp_path / "none"))
    env = {**ow.test_env, "PATH": "/usr/bin"}
    with pytest.raises(ow.ConfigError, match="goose command line is not installed"):
        ow.cli_commands("fake", env, tmp_path / "agents", refresh=True)


def test_goose_on_the_path_is_used_before_the_one_in_the_app(ow, tmp_path, monkeypatch):
    app = tmp_path / "Goose" / "goose"
    app.parent.mkdir()
    app.write_text("")
    app.chmod(0o755)
    monkeypatch.setattr(ow, "BUNDLED_GOOSE", str(app))
    assert ow.goose_cli("/usr/bin") == str(app)
    assert ow.goose_cli(ow.test_env["PATH"]).endswith("/bin/goose") and ow.goose_cli(ow.test_env["PATH"]) != str(app)


def test_the_root_copies_settings_again_on_up_and_not_on_reopen(ow, tmp_path):
    folder = tmp_path / "root"
    ow.cli_root(folder, refresh=True)
    (Path(os.environ["ARD_GOOSE_ROOT"]) / "config" / "config.yaml").write_text("GOOSE_PROVIDER: other\n")
    ow.cli_root(folder, refresh=False)
    assert "claude-acp" in (folder / "config" / "config.yaml").read_text()
    ow.cli_root(folder, refresh=True)
    assert "other" in (folder / "config" / "config.yaml").read_text()


@pytest.mark.skipif(not shutil.which("tmux"), reason="tmux is needed")
def test_a_command_that_ends_at_once_leaves_its_window_and_its_output_on_a_real_tmux_server(monkeypatch):
    """The window is made and kept by one tmux call, so a command that fails instantly cannot lose its output first."""
    monkeypatch.setenv("ARD_TESTBED_TMUX", f"ard-test-{os.getpid()}-{secrets.token_hex(4)}")
    monkeypatch.delenv("TMUX", raising=False)
    try:
        for i in range(5):
            name = f"Fast {i} (agent)"
            testbed._new_window(name, "echo boom-" + str(i) + "; exit 3", "a test", keep_failed=True)
        want = sorted(f"1|Fast {i} (agent)" for i in range(5))
        end = time.monotonic() + 10
        while True:  # the panes' shells end on their own time: wait for all five, boundedly
            run = testbed._tmux("list-windows", "-t", f"={testbed.TMUX_SESSION}", "-F", "#{pane_dead}|#{window_name}")
            if sorted(run.stdout.splitlines()) == want or time.monotonic() > end:
                break
            time.sleep(0.1)
        assert sorted(run.stdout.splitlines()) == want
        for i in range(5):
            shown = testbed._tmux("capture-pane", "-p", "-S", "-", "-t", f"={testbed.TMUX_SESSION}:=Fast {i} (agent)").stdout
            assert f"boom-{i}" in shown
    finally:
        _end_server()


def _end_server() -> Path:
    """Kill this test's own tmux server and remove its socket file, which tmux leaves behind (hundreds had piled up in
    /tmp/tmux-<uid>/). The path is the server's own answer, taken before it ends."""
    sock = Path(testbed._tmux("display-message", "-p", "#{socket_path}").stdout.strip())
    testbed._tmux("kill-server")
    if sock.name == testbed.tmux_socket():
        sock.unlink(missing_ok=True)
    return sock


@pytest.mark.skipif(not shutil.which("tmux"), reason="tmux is needed")
def test_the_real_tmux_test_leaves_no_socket_file(monkeypatch):
    monkeypatch.setenv("ARD_TESTBED_TMUX", f"ard-test-{os.getpid()}-{secrets.token_hex(4)}")
    monkeypatch.delenv("TMUX", raising=False)
    try:
        testbed._new_window("Sock (agent)", "sleep 30", "a test")
        live = Path(testbed._tmux("display-message", "-p", "#{socket_path}").stdout.strip())
        assert live.name == testbed.tmux_socket() and live.is_socket()
    finally:
        sock = _end_server()
    assert sock == live and not sock.exists()


def _run_held(cmd):
    return subprocess.run(["sh", "-c", testbed._held(cmd)], capture_output=True, text=True, stdin=subprocess.DEVNULL)


def test_a_held_command_keeps_its_output_its_quoting_and_its_exit_status(monkeypatch):
    monkeypatch.setattr(testbed, "FAIL_HOLD_S", 0)
    failed = _run_held("echo \"it's boom\"; exit 3")
    assert (failed.returncode, failed.stdout) == (3, "it's boom\n")
    assert _run_held("exec echo fine").returncode == 0  # exec inside the command ends the inner shell only


def test_a_failed_command_is_held_and_a_good_one_is_not(monkeypatch):
    monkeypatch.setattr(testbed, "FAIL_HOLD_S", 2)
    start = time.monotonic()
    assert _run_held("exit 0").returncode == 0
    assert time.monotonic() - start < 1.5
    start = time.monotonic()
    assert _run_held("exit 3").returncode == 3
    assert time.monotonic() - start >= 2


def test_the_start_wait_outlasts_the_hold_so_a_late_failure_is_still_seen(monkeypatch):
    names, made = _fake_windows(monkeypatch, running=set())
    monkeypatch.setattr(testbed, "_open_windows_module", lambda: _Ow)
    slept = []
    monkeypatch.setattr(testbed.time, "sleep", slept.append)
    assert testbed.open_agents_cli({}, "fake", True, lambda *_: None) == 0
    assert slept == [testbed.START_WAIT_S + testbed.FAIL_HOLD_S]


def test_cli_commands_resolve_a_relative_folder_and_a_failed_start_prints_a_command_without_exec(ow, tmp_path, monkeypatch):
    # Codex on PR 2076: the `cd` must not be read against itself, and the by-hand line must not replace the shell
    monkeypatch.chdir(tmp_path)
    cmds = ow.cli_commands("fake", ow.test_env, Path("agents"), refresh=True)
    for role, cmd in cmds.items():
        assert cmd.startswith(f"cd {tmp_path.resolve()}/agents && exec env ")
        assert f"GOOSE_PATH_ROOT={tmp_path.resolve()}/agents/goose-root" in cmd
        by_hand = testbed.by_hand(cmd)
        assert by_hand.startswith(f"cd {tmp_path.resolve()}/agents && env ") and "exec" not in by_hand.split(" && ")[1][:6]


@pytest.mark.parametrize("rail", ["ucp", "fake"])
def test_the_screens_and_the_seed_are_told_the_runs_rail(world, monkeypatch, rail):
    """evidencebook#1747: a screen words the catalog and the amounts for the run it watches."""
    seen = []
    monkeypatch.setattr(testbed, "open_screen", lambda role, env: seen.append(env["ARD_RAIL"]))
    monkeypatch.setenv("ARD_RAIL", "lightning")  # what an earlier shell left is never the run's
    c = testbed.config()
    c.update(witness="local", rail=rail)
    assert testbed.up(c, say=lambda *_: None, ask=lambda q: "n") == 0
    assert seen == [rail] * len(testbed.SCREENS)


def test_the_dollar_runs_catalog_screen_is_the_sellers_own_ucp_catalog(monkeypatch):
    monkeypatch.setenv("ARD_RAIL", "ucp")
    assert "each seller's own UCP catalog" in feeds.heading("catalog")
    monkeypatch.setenv("ARD_RAIL", "fake")
    assert "stand-in" in feeds.heading("catalog")


def test_a_command_line_reopen_on_another_currencys_history_is_refused(tmp_path, monkeypatch):
    """evidencebook#1747: with two rails to choose from, the history's and the windows' must agree on the command line too."""
    import cast

    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    (tmp_path / cast.SEED_RAIL).write_text("fake")
    with pytest.raises(testbed.Stop, match="made on the fake rail"):
        testbed.open_agents_cli({}, "ucp", refresh=False, say=lambda *_: None)
