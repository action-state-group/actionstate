# SPDX-License-Identifier: Apache-2.0
"""The countersign upgrade (evidencebook-skills#383): who the demo's countersigner admits and how its directory names
it, the receipt's countersign line from capsulectl's report (Sherlock2's words, Buzz f903059c), and stopping only the
countersigner a folder started. The upgrade itself, with the real capsule-anchor and capsulectl, is in
tests/test_e2e.py."""
from __future__ import annotations

import os
import subprocess
import sys
import types
from datetime import datetime
from pathlib import Path
from types import SimpleNamespace

import pytest

import countersigner as cs
import receipt
import reset

# capsulectl's report of a deal countersigned through every record (`deal report --read-only` -> countersign, run
# 2026-11-26 against capsule-anchor with capsulectl-deal at evidencebook 63f2d61; directory path shortened)
COUNTERSIGNED = {"rung": "countersigned", "signer": "the demo's countersigner", "recomputed_at": "2026-11-26T18:46:50.731966Z",
                 "through_step": 4, "steps": 4,
                 "covers": "The countersignature covers your deal book through record 4 of 4, as the records' digests: not this report, and not the other side's records.",
                 "directory": "/home/countersigner/directory.json",
                 "entries": [{"state": "resolved", "signer": "the demo's countersigner", "key_id": "c9c1" * 16,
                              "recomputed_at": "2026-11-26T18:46:50.731966Z", "receipt": "verified", "through_step": 4,
                              "steps": 4, "bundle_digest": "134f" * 16}]}


def _party(tmp_path: Path, name: str, log_id: str, key: str):
    d = tmp_path / name
    prof = d / ".config" / "capsule" / "profiles"
    prof.mkdir(parents=True)
    (prof / f"ard-{name}.yaml").write_text(f"name: ard-{name}\ntype: sqlite\nlog_id: {log_id}\nnamespace: deal\n")
    return SimpleNamespace(name=name, dir=d, profile=f"ard-{name}", key_id=key)


def test_the_allowlist_pins_each_partys_log_id_to_its_signing_key(tmp_path):
    maya = _party(tmp_path, "maya", "deal-cadence/aaaa", "11" * 32)
    alder = _party(tmp_path, "alder", "deal-cadence/bbbb", "22" * 32)
    assert cs.issuers([maya, alder]) == [{"ledger_id": "deal-cadence/aaaa", "pubkey_hex": "11" * 32},
                                         {"ledger_id": "deal-cadence/bbbb", "pubkey_hex": "22" * 32}]


def test_a_profile_without_a_log_id_is_refused(tmp_path):
    p = _party(tmp_path, "maya", "x", "11" * 32)
    (p.dir / ".config" / "capsule" / "profiles" / "ard-maya.yaml").write_text("name: ard-maya\n")
    with pytest.raises(cs.CountersignerError, match="names no log id"):
        cs.issuers([p])


def test_the_directory_names_only_the_demos_countersigner():
    assert cs.directory("ab" * 32) == {"countersigners": [{"name": "the demo's countersigner", "key_ids": ["ab" * 32]}]}


def test_the_folder_is_inside_the_demo_home_so_reset_forgets_it(tmp_path):
    assert cs.default_dir(tmp_path) == tmp_path / "countersigner"


def test_countersigned_in_sherlock2s_words():
    line = receipt.countersign_line(COUNTERSIGNED, "Maya")
    # the line gives the local time: 18:46Z is already the next day east of UTC+5
    day = datetime.fromisoformat(COUNTERSIGNED["recomputed_at"].replace("Z", "+00:00")).astimezone().date()
    assert line.startswith(f"Countersigned by the demo's countersigner at {day.isoformat()} ")
    covers = COUNTERSIGNED["covers"]
    assert line.endswith(f'. Maya\'s receipt says: "{covers}" In this demo the operator runs it and every party, '
                         "so it is not independent of them.")
    # to the person reading their own receipt, capsulectl's sentence as it is: it already says "your"
    whole = "The countersignature covers your deal book through record 3 of 3, as the records' digests."
    own = receipt.countersign_line({**COUNTERSIGNED, "through_step": 3, "steps": 3, "covers": whole}, receipt.YOU)
    assert f". {whole} In this demo" in own and "receipt says" not in own
    for old in ("amounts", "fees", "It signed", "does not cover"):  # the demo's own coverage prose, gone (#785)
        assert old not in own and old not in line
    assert "not countersigned yet" not in line


@pytest.mark.parametrize("covers", [None, ""])
def test_with_no_covers_from_capsulectl_the_line_says_nothing_about_coverage(covers):
    cs = {k: v for k, v in COUNTERSIGNED.items() if k != "covers"} | ({} if covers is None else {"covers": covers})
    line = receipt.countersign_line(cs, receipt.YOU)
    assert line.startswith("Countersigned by ") and "covers" not in line and "receipt says" not in line
    assert line.endswith(". In this demo the operator runs it and every party, so it is not independent of them.")


def test_countersigned_in_part_names_the_records_after_it():
    covers = COUNTERSIGNED["covers"].replace("record 4 of 4", "record 4 of 6")
    part = {**COUNTERSIGNED, "rung": "countersigned_in_part", "through_step": 4, "steps": 6, "covers": covers}
    line = receipt.countersign_line(part, "Maya")
    assert "record 4 of 6" in line and line.endswith(" Records 5 to 6 are not countersigned yet.")


def test_before_the_step():
    line = receipt.countersign_line({"finding": "not_countersigned", "directory": "/d"}, "Maya")
    assert line == "Not countersigned yet: no countersigner has signed Maya's records of this deal."


@pytest.mark.parametrize("finding,why", [
    ("unchecked", "it could not be checked: there is no usable countersigner directory, the one there could not be "
                  "read, or the countersigned copy stored there does not verify"),
    ("unverified", "it does not verify, or it is of a type that is not checked"),
    ("unresolved_signer", "its signer is not listed in the countersigner directory, so who signed is unknown"),
    ("self_countersigned", "it is by a key that signs a record in this Bundle, or by one named as its producer's, and a self-countersignature "
                            "is not a check by anyone else")])
def test_a_countersignature_that_does_not_count_is_never_a_rung_nor_nothing(finding, why):
    line = receipt.countersign_line({"finding": finding}, "Maya")
    assert line == ("Not countersigned: a countersignature is held for Maya's records of this deal, but it does "
                    f"not count: {why}.")
    assert "Countersigned by" not in line and "_" not in line


def test_no_report_yet():
    assert "no report of Maya's records was given" in receipt.countersign_line(None, "Maya")


def test_a_refused_report_says_why_and_promises_no_time():
    import party as pt
    line = receipt.countersign_line(pt.Refused("your deal book has records after its last checkpoint"), "Maya")
    assert "could not be read: it has records newer than its last stamp" in line and "minute" not in line


@pytest.fixture
def decoy(tmp_path):
    """A process that is not a countersigner, and one that looks like another folder's countersigner."""
    procs = []

    def spawn(*argv: str) -> int:
        p = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(60)", *argv])
        procs.append(p)
        return p.pid
    yield spawn
    for p in procs:
        p.kill()
        p.wait()


def test_stop_never_signals_a_process_that_is_not_this_folders_countersigner(tmp_path, decoy):
    d = tmp_path / "countersigner"
    d.mkdir()
    for argv in ((), (cs.APP, "--ssl-certfile", str(tmp_path / "other" / "tls.crt"))):
        pid = decoy(*argv)
        (d / cs.STATE).write_text(f'{{"pid": {pid}, "url": "https://localhost:1", "key": "k", "issuers": []}}')
        assert cs.running(d) is None
        assert cs.stop(d) is False
        assert not (d / cs.STATE).exists()
        os.kill(pid, 0)  # still running


def test_stop_ends_this_folders_countersigner_and_is_safe_to_repeat(tmp_path, decoy):
    d = tmp_path / "countersigner"
    d.mkdir()
    pid = decoy(cs.APP, "--ssl-certfile", str(d / "tls.crt"))
    (d / cs.STATE).write_text(f'{{"pid": {pid}, "url": "https://localhost:1", "key": "k", "issuers": []}}')
    assert cs.running(d)["pid"] == pid
    assert cs.is_ours(d, pid)
    assert cs.stop(d) is True
    assert not cs.is_ours(d, pid)
    assert cs.stop(d) is False


def test_env_says_how_to_start_it_when_none_runs(tmp_path):
    with pytest.raises(cs.CountersignerError, match="countersigner.py up"):
        cs.env(tmp_path / "countersigner")


def test_env_gives_the_countersign_surface_and_the_folders_files(tmp_path, decoy):
    d = tmp_path / "countersigner"
    d.mkdir()
    pid = decoy(cs.APP, "--ssl-certfile", str(d / "tls.crt"))
    (d / cs.STATE).write_text(f'{{"pid": {pid}, "url": "https://localhost:5", "key": "kk", "issuers": []}}')
    assert cs.env(d) == {"ARD_COUNTERSIGN_URL": "https://localhost:5/countersign/register", "ARD_COUNTERSIGN_KEY": "kk",
                         "ARD_COUNTERSIGN_DIRECTORY": str(d / "directory.json"), "SSL_CERT_FILE": str(d / "ca-bundle.pem")}


def test_reset_counts_the_homes_countersigner_as_the_demos_own(tmp_path):
    """The service holds its log under the home; reset stops it as the demo's own, never refuses on it."""
    import time

    d = cs.default_dir(tmp_path / "home")
    d.mkdir(parents=True)
    log = d / "countersigner.log"
    log.write_text("")
    holder = subprocess.Popen([sys.executable, "-c", f"import time; f = open({str(log)!r}); time.sleep(60)", cs.APP,
                               "--ssl-certfile", str(d / "tls.crt")])
    try:
        time.sleep(1)
        ours, others, _ = reset.holders(tmp_path / "home")
        assert holder.pid in ours and holder.pid not in others
    finally:
        holder.kill()
        holder.wait()


@pytest.fixture
def fake_start(tmp_path, monkeypatch):
    """start() with every slow part stubbed; the 'service' is a sleeping process whose argv looks like this folder's
    countersigner, so stop() and is_ours() treat it as the real one."""
    fake = tmp_path / "fakepy"
    fake.write_text(f"#!/bin/sh\nexec {sys.executable} -c 'import time; time.sleep(60)' \"$@\"\n")
    fake.chmod(0o755)
    started = []
    real = subprocess.Popen

    def popen(*a, **k):
        p = real(*a, **k)
        started.append(p)
        return p
    monkeypatch.setattr(cs, "_python", lambda d, say=None: fake)
    monkeypatch.setattr(cs, "_keys", lambda d: ("seed", "ab" * 32))
    monkeypatch.setattr(cs, "_certificate", lambda d: None)
    monkeypatch.setattr(cs, "_ca_bundle", lambda d, ca: None)
    monkeypatch.setattr(cs, "_wait_healthy", lambda d, proc, url, key: None)
    monkeypatch.setattr(cs, "_takes_requests", lambda url, crt: True)
    monkeypatch.setattr(cs.subprocess, "Popen", popen)
    yield started
    for p in started:
        p.kill()
        p.wait()


def test_a_start_that_fails_after_the_service_is_up_leaves_nothing_running(tmp_path, monkeypatch, fake_start):
    """Codex, round 1: naming the directory in a profile can fail after the service answered; start then stops it and
    keeps no state, and the next start works."""
    d = tmp_path / "countersigner"
    d.mkdir()
    maya = _party(tmp_path, "maya", "deal-cadence/aaaa", "11" * 32)

    def refuse(d, parties):
        raise RuntimeError("profile update refused")
    monkeypatch.setattr(cs, "_name_directory", refuse)
    with pytest.raises(RuntimeError, match="profile update refused"):
        cs.start(d, [maya], say=lambda *_: None)
    first = fake_start[0]
    assert first.poll() is not None and not (d / cs.STATE).exists() and cs.running(d) is None
    assert first.pid not in cs._started
    monkeypatch.setattr(cs, "_name_directory", lambda d, parties: None)
    assert cs.start(d, [maya], say=lambda *_: None)["ARD_COUNTERSIGN_KEY"] == "ab" * 32
    assert cs.running(d)["pid"] == fake_start[1].pid
    assert cs.stop(d) is True


def test_it_says_it_is_installing_only_when_it_installs(tmp_path, monkeypatch):
    # evidencebook#1758: a restart that finds capsule-anchor at its ref says nothing about installing
    monkeypatch.delenv("ARD_COUNTERSIGN_PYTHON", raising=False)
    py = tmp_path / "venv" / "bin" / "python"
    py.parent.mkdir(parents=True)
    py.write_text("")
    marker = tmp_path / "venv" / ".capsule-anchor-ref"
    marker.write_text(cs._installs())
    said = []
    assert cs._python(tmp_path, said.append) == py and said == []
    monkeypatch.setattr(cs, "_python_311", lambda: "/usr/bin/true")
    ran = []
    monkeypatch.setattr(cs.subprocess, "run", lambda argv, **k: ran.append(argv) or types.SimpleNamespace(returncode=0, stderr=""))
    # actionstate#4334: a folder made with capsule-anchor alone, which its bare ref marks, is made again
    marker.write_text(cs.ANCHOR_REF)
    cs._python(tmp_path, said.append)
    assert said == ["installing capsule-anchor (once per demo home)"]
    assert ran[-1][-2] == cs.ANCHOR_PIP and Path(ran[-1][-1]).name == "countersign"
    assert cs._python(tmp_path, said.append) == py and len(said) == 1


@pytest.fixture
def service(tmp_path):
    """serve(status) -> the URL and certificate of an HTTPS service that answers every GET with that status."""
    import http.server
    import ssl
    import threading

    d = tmp_path / "service"
    d.mkdir()
    cs._certificate(d)
    servers = []

    def serve(status: int):
        class Answer(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(status)
                self.end_headers()

            def log_message(self, *_):
                pass
        s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Answer)
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(d / "tls.crt", d / "tls.key")
        s.socket = ctx.wrap_socket(s.socket, server_side=True)
        threading.Thread(target=s.serve_forever, daemon=True).start()
        servers.append(s)
        return f"https://localhost:{s.server_port}", d / "tls.crt"
    yield serve
    for s in servers:
        s.shutdown()
        s.server_close()


def test_a_service_without_the_countersign_address_takes_no_requests(service):
    """actionstate#4334: capsule-anchor alone answers /health, and 404 where countersign requests go."""
    assert cs._takes_requests(*service(405)) is True  # the address is there and takes only POST
    for status in (200, 404, 500, 503):
        url, crt = service(status)
        assert cs._takes_requests(url, crt) is False, status
    assert cs._takes_requests("https://localhost:1", crt) is False


def test_a_start_whose_service_takes_no_requests_says_what_to_do_and_installs_afresh_next_time(tmp_path, monkeypatch, service):
    d = tmp_path / "service"
    url, _ = service(404)
    (d / "venv").mkdir()
    (d / "venv" / cs.MARKER).write_text(cs._installs())
    monkeypatch.setattr(cs, "_get", lambda u, crt, get=cs._get: {} if u.endswith("/health") else get(u, crt))
    # a Python the caller names is never made again here, so its message is another one
    monkeypatch.setenv("ARD_COUNTERSIGN_PYTHON", "/given/python")
    with pytest.raises(cs.CountersignerError, match="/given/python.*Install .*python/countersign into it, or unset"):
        cs._wait_healthy(d, types.SimpleNamespace(poll=lambda: None), url, "ab" * 32)
    assert (d / "venv" / cs.MARKER).exists()
    monkeypatch.delenv("ARD_COUNTERSIGN_PYTHON")
    with pytest.raises(cs.CountersignerError, match="takes no countersign requests.*countersigner.py up.*again"):
        cs._wait_healthy(d, types.SimpleNamespace(poll=lambda: None), url, "ab" * 32)
    assert not (d / "venv" / cs.MARKER).exists()


@pytest.mark.parametrize("takes", [True, False])
def test_a_running_service_is_kept_only_when_it_takes_requests(tmp_path, monkeypatch, fake_start, takes):
    d = tmp_path / "countersigner"
    maya = _party(tmp_path, "maya", "deal-cadence/aaaa", "11" * 32)
    monkeypatch.setattr(cs, "_name_directory", lambda d, parties: None)
    monkeypatch.setattr(cs, "_certificate_ok", lambda d: True)
    monkeypatch.setattr(cs, "_takes_requests", lambda url, crt: takes)
    cs.start(d, [maya])
    first = cs.running(d)["pid"]
    cs.start(d, [maya])
    assert (cs.running(d)["pid"] == first) is takes
    assert cs.stop(d) is True


def test_a_countersigner_whose_folder_path_ends_the_same_way_is_not_ours(tmp_path, decoy):
    d = tmp_path / "demo" / "countersigner"
    d.mkdir(parents=True)
    longer = f"{tmp_path}/backup{d}/tls.crt"
    for argv in ((cs.APP, "--ssl-certfile", longer), (cs.APP, "--ssl-certfile", f"{d}/tls.crt.old"),
                 (cs.APP, "--ssl-certfile", "elsewhere", f"{d}/tls.crt"), (cs.APP, f"--note={d}/tls.crt")):
        assert not cs.is_ours(d, decoy(*argv)), argv
    assert cs.is_ours(d, decoy(cs.APP, "--ssl-certfile", str(d / "tls.crt")))
