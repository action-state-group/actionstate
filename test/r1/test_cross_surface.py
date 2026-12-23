# SPDX-License-Identifier: Apache-2.0
"""One failure, one object, on the CLI, MCP and HTTP (evidencebook#2430, #2469, REQUIREMENT.md R1).

The same kind of failure (a request whose input is not right) is seeded on the CLI and the MCP servers and the R1 fields of what
each one answers are compared for equality: the real ``capsulectl`` command line (built from the capsule-evidence
commit the CI job pins; ``CAPSULECTL`` names the binary) and the MCP servers of this repository (the goose loop, the
tau2 airline, capsule-engine's, whose tools are plain functions so its ``mcp<2.0`` pin does not meet this job's ``mcp==2.3.0``). The HTTP leg is the ARD demo's surfaces.
Each object is also validated against ``#/$defs/failure`` of the published schema, whose sha256 is pinned
here, and the helper's fixed reasons are compared with the wording pack of that same capsulectl.

Run by ``.github/workflows/r1-surfaces.yml``; it is skipped (not passed) when ``CAPSULECTL`` is unset.
"""
from __future__ import annotations

import asyncio
import hashlib
import json
import os
import subprocess
import sys
import urllib.request
from pathlib import Path

import pytest
from evidencebook.failure import RESERVED

ROOT = Path(__file__).resolve().parents[2]
CAPSULECTL = os.environ.get("CAPSULECTL")
CORE_DIR = os.environ.get("CAPSULECTL_CORE_DIR")  # the capsule-evidence/capsulectl module directory the binary was built from
pytestmark = pytest.mark.skipif(not (CAPSULECTL and CORE_DIR), reason="CAPSULECTL and CAPSULECTL_CORE_DIR are not set")

SCHEMA_SHA256 = "c03debb950bbde5bee0f271ddbb91e329b0877297dbfec09c49e47387e9694fd"
#: What every surface must say identically is ``RESERVED``. ``error``, ``detail``, ``ok`` and the CLI's ``say``/``hold``/``voice`` are
#: each surface's own additive members and stay outside the comparison. ``available_actions`` is inside it: the seed
#: below is a failure the CLI answers with no hint, so every surface must answer with none too.
def r1(obj: dict) -> dict:
    """The R1 fields (every name the helper reserves, so an optional ``retry_after`` or ``policy`` counts when present)."""
    return {k: obj[k] for k in RESERVED if k in obj}


def cli_failure() -> dict:
    done = subprocess.run([CAPSULECTL, "verify", "--bundle", "/no/such/bundle.json"], capture_output=True, text=True, stdin=subprocess.DEVNULL)
    assert done.returncode == 2, done
    return json.loads(done.stdout.strip().splitlines()[-1])


def goose_failure() -> dict:
    """A bad-input failure through the real tool wrapper, so the exception classification is the one the server runs."""
    sys.path.insert(0, str(ROOT / "python" / "examples" / "goose"))
    import loop_server

    def bad_input() -> str:
        raise ValueError("bad input")

    return json.loads(loop_server._tool(bad_input)())


def goose_cli_failure() -> tuple[dict, dict]:
    """capsulectl's own failure object, passed on through ctl.Refused, is what the server answers: returns that answer
    and what the same command printed on its own (ctl adds ``--profile``, whose hint the seed's command has not)."""
    sys.path.insert(0, str(ROOT / "python" / "examples" / "goose"))
    import loop_server
    from ctl import Ctl

    args = ("verify", "--bundle", "/no/such/bundle.json")

    def run() -> str:
        Ctl(Path(os.environ.get("RUNNER_TEMP", "/tmp")), "p", binary=CAPSULECTL).run(*args)
        return "{}"

    own = subprocess.run([CAPSULECTL, "--profile", "p", *args], capture_output=True, text=True, stdin=subprocess.DEVNULL,
                         env={**os.environ, "HOME": os.environ.get("RUNNER_TEMP", "/tmp"), "XDG_CONFIG_HOME": os.environ.get("RUNNER_TEMP", "/tmp") + "/.config"})
    return json.loads(loop_server._tool(run)()), json.loads(own.stdout.strip().splitlines()[-1])


def engine_failure() -> dict:
    """capsule-engine's tool answer for a bad ``until``, through the tool function the server registers."""
    from capsule_engine.guards.history import MemoryHistory
    from capsule_engine.mcp import tools

    return tools.ledger_query(MemoryHistory([]), until="not a date")


def tau2_failure() -> dict:
    sys.path.insert(0, str(ROOT / "examples" / "tau2-live"))
    import airline_mcp

    err = ValueError("bad input")
    return json.loads(airline_mcp.fail(airline_mcp.cause_of(err), f"Error: {err}"))


def ard_failures() -> dict[str, dict]:
    """The same bad input on each of the ARD demo's surfaces (evidencebook#2469): the sellers' endpoint and the hosted
    limits (a request too large), the stand-in registry (a search with no text) and a window tool's step."""
    os.environ.setdefault("ARD_EVIDENCEBOOK", str(ROOT))
    for d in (ROOT / "examples" / "ard", ROOT / "examples" / "ard" / "hosted"):
        if str(d) not in sys.path:
            sys.path.insert(0, str(d))
    import desktop_server
    import discovery
    import hostlimits
    import seller_mcp

    def http(app) -> dict:
        sent: list[dict] = []

        async def send(message):
            sent.append(message)

        async def receive():
            return {"type": "http.request", "body": b"", "more_body": False}

        asyncio.run(app({"type": "http", "path": "/mcp", "method": "POST", "client": ("10.0.0.1", 1),
                         "headers": [(b"content-length", b"1000000000")]}, receive, send))
        assert sent[0]["status"] == 413
        return json.loads(sent[1]["body"])

    registry = discovery.StandInRegistry([])
    try:
        with urllib.request.urlopen(urllib.request.Request(registry.url, data=b"{}"), timeout=10) as r:
            search = json.loads(r.read())
    finally:
        registry.close()

    def bad_input() -> None:
        raise ValueError("bad input")

    desktop_server._own_stdout()
    job = desktop_server._Job()
    desktop_server._run_job(job, bad_input, (), {}, None, None)
    return {"seller endpoint": http(seller_mcp._Signed(None)), "hosted limits": http(hostlimits.IpLimits(None)),
            "registry search": search, "window tool": job.failure}


def test_every_ard_surface_answers_the_clis_object():
    cli = cli_failure()
    for surface, obj in ard_failures().items():
        assert r1(obj) == r1(cli), surface


def test_the_same_failure_is_the_same_object_on_the_cli_and_every_mcp_server():
    cli, goose, tau2, engine = cli_failure(), goose_failure(), tau2_failure(), engine_failure()
    passed_on, printed = goose_cli_failure()
    assert cli["error_class"] == "invalid_input"  # the seed really is the input failure on the real CLI
    assert r1(cli) == r1(goose) == r1(tau2) == r1(engine)
    assert r1(passed_on) == r1(printed)  # the same command's own object, passed on unchanged
    assert cli["available_actions"] == []  # the seed is hint-less on the real CLI, or the comparison above proves less


def test_each_surface_object_validates_against_the_published_schema():
    import jsonschema

    schema_path = Path(CORE_DIR) / "schemas" / "capsule-cli-result-v1.json"
    assert hashlib.sha256(schema_path.read_bytes()).hexdigest() == SCHEMA_SHA256
    schema = json.loads(schema_path.read_text())
    failure_schema = {**schema["$defs"]["failure"], "$defs": schema["$defs"]}
    failure_schema["allOf"] = [{k: v for k, v in schema.items() if k != "$defs"}]
    for obj in (cli_failure(), goose_failure(), goose_cli_failure()[0], tau2_failure(), engine_failure(), *ard_failures().values()):
        jsonschema.validate(obj, failure_schema)


def test_the_helper_reasons_are_the_capsulectl_wording():
    from evidencebook.failure import CAUSES

    pack = json.loads((Path(CORE_DIR) / "cli" / "assets" / "wording" / "capsulectl-en.json").read_text())
    pack = pack["entries"]
    for cause, (_, _, requirement, reason, _) in CAUSES.items():
        key = "say.error.other" if requirement == "other" else f"say.error.cause.{requirement}"
        assert reason == pack[key], cause


def test_goose_says_a_missing_binary_is_not_set_up_and_a_timeout_is_not_a_refusal(monkeypatch, tmp_path):
    """capsulectl-deal not installed is "not set up" (retryable once installed); a verb that did not finish may have
    written, so it is neither a refusal nor retryable."""
    sys.path.insert(0, str(ROOT / "python" / "examples" / "goose"))
    import ctl
    import loop_server

    def say(run):
        def tool_under_test() -> str:
            return run()

        return json.loads(loop_server._tool(tool_under_test)())

    missing = ctl.Ctl(tmp_path, "p", binary=str(tmp_path / "missing"))
    got = say(lambda: missing.run("deal", "list"))
    assert (got["error_class"], got["retryable"]) == ("not_set_up", True)

    def timed_out(*args, **kwargs):
        raise subprocess.TimeoutExpired("x", 1)

    monkeypatch.setattr(ctl.subprocess, "run", timed_out)
    slow = ctl.Ctl(tmp_path, "p", binary=CAPSULECTL)
    got = say(lambda: slow.run("deal", "list"))
    assert (got["error_class"], got["retryable"]) == ("operation_failed", False)


def test_goose_card_registration_passes_capsulectl_books_own_failure_on(monkeypatch, tmp_path):
    """loop_register_card runs capsulectl-book itself: a non-zero exit that printed an R1 object keeps every field."""
    sys.path.insert(0, str(ROOT / "python" / "examples" / "goose"))
    import loop_server

    class Node:
        home, operator, key_id = tmp_path, "op", "a" * 64

        def _run(self, *args):
            return {"staple": {"reply": {"anchor": {"digest": "d"}}}}

        def _file(self, name, text):
            return str(tmp_path / name)

    printed = {"spec_version": "capsule-cli-result/v1", "error_class": "conflict", "requirement": "conflict",
               "reason": "It clashes with what is already recorded.", "retryable": False, "available_actions": [],
               "error": "already registered"}

    def book(*args, **kwargs):
        return subprocess.CompletedProcess(args, 5, stdout=json.dumps(printed).encode(), stderr=b"")

    monkeypatch.setenv("GOOSE_CARD_SERVICE", str(tmp_path / "service.json"))
    monkeypatch.setattr(loop_server, "_node", Node())
    monkeypatch.setattr(loop_server.subprocess, "run", book)
    got = json.loads(loop_server.loop_register_card(str(tmp_path / "out.json")))
    assert r1(got) == r1(printed) and got["ok"] is False and got["error"] == "already registered"
