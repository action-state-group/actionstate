# SPDX-License-Identifier: Apache-2.0
"""The countersigner's TLS certificate (evidencebook-skills#473): capsulectl, a Go program, connects to the countersigner
with Go's crypto/x509, which refuses an EC key given by explicit curve parameters, as macOS's own openssl (LibreSSL
3.3.6) writes one. The demo makes the certificate itself, on the named curve, and replaces one made before.

``fixtures/explicit-ec-params.crt`` is such a certificate, made on 2026-11-28 by ``/usr/bin/openssl`` (LibreSSL 3.3.6)
with the command countersigner.py ran before #473: ``openssl req -x509 -newkey ec -pkeyopt
ec_paramgen_curve:prime256v1 -nodes -days 365 -subj /CN=localhost -addext subjectAltName=DNS:localhost``."""
from __future__ import annotations

import os
import shutil
import socket
import ssl
import stat
import subprocess
import sys
import threading
from pathlib import Path

import pytest
from cryptography import x509
from cryptography.hazmat.primitives import serialization

import countersigner as cs
from test_countersign import _party, fake_start  # noqa: F401 (fake_start is a fixture)

_REAL_CERTIFICATE, _REAL_CA_BUNDLE = cs._certificate, cs._ca_bundle
EXPLICIT = Path(__file__).parent / "fixtures" / "explicit-ec-params.crt"

GO_PARSE = """package main

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
)

func main() {
	// one line per argument, in order, with no path in it (a path may hold spaces)
	for _, f := range os.Args[1:] {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Println(err)
			continue
		}
		p, _ := pem.Decode(b)
		if p == nil {
			fmt.Println("no PEM block")
			continue
		}
		if _, err := x509.ParseCertificate(p.Bytes); err != nil {
			fmt.Println(err)
		} else {
			fmt.Println("ok")
		}
	}
}
"""


def _go_parse(tmp_path: Path, *certs: Path) -> list[str]:
    """What Go's x509.ParseCertificate says of each certificate, as capsulectl would parse it. Go is required: the
    local check and CI's ard-demo job both have it, and a skip here would hide the very bug this file is about."""
    go = shutil.which("go")
    if go is None:
        pytest.fail("Go is needed to parse the certificate the way capsulectl does (brew install go)")
    mod = tmp_path / "goparse"
    mod.mkdir()
    (mod / "go.mod").write_text("module goparse\n\ngo 1.21\n")
    (mod / "main.go").write_text(GO_PARSE)
    done = subprocess.run([go, "run", ".", *map(str, certs)], cwd=mod, capture_output=True, text=True, timeout=300,
                          env={**os.environ, "GOFLAGS": "-mod=mod", "GOWORK": "off"})
    assert done.returncode == 0, done.stderr
    said = done.stdout.splitlines()
    assert len(said) == len(certs), done.stdout
    return said


def test_the_certificate_is_on_the_named_curve_for_localhost(tmp_path):
    cs._certificate(tmp_path)
    der = ssl.PEM_cert_to_DER_cert((tmp_path / "tls.crt").read_text())
    assert cs.P256_NAMED_SPKI in der and cs._certificate_ok(tmp_path)
    cert = x509.load_pem_x509_certificate((tmp_path / "tls.crt").read_bytes())
    assert cert.extensions.get_extension_for_class(x509.SubjectAlternativeName).value.get_values_for_type(
        x509.DNSName) == ["localhost"]
    key = serialization.load_pem_private_key((tmp_path / "tls.key").read_bytes(), password=None)
    assert key.public_key().public_numbers() == cert.public_key().public_numbers()
    assert stat.S_IMODE((tmp_path / "tls.key").stat().st_mode) == 0o600
    assert not list(tmp_path.glob("*.tmp"))


def test_go_parses_the_demos_certificate_and_refuses_the_one_libressl_made(tmp_path):
    tmp_path = tmp_path / "a folder with spaces"  # Codex, PR round 1: a path with a space is read whole
    tmp_path.mkdir()
    cs._certificate(tmp_path)
    assert _go_parse(tmp_path, tmp_path / "tls.crt", EXPLICIT) == ["ok", "x509: invalid ECDSA parameters"]


def test_a_certificate_made_before_the_fix_is_replaced_and_a_good_one_kept(tmp_path):
    shutil.copy(EXPLICIT, tmp_path / "tls.crt")
    (tmp_path / "tls.key").write_text("an old key\n")
    assert not cs._certificate_ok(tmp_path)
    cs._certificate(tmp_path)
    assert cs._certificate_ok(tmp_path)
    made = (tmp_path / "tls.crt").read_bytes(), (tmp_path / "tls.key").read_bytes()
    cs._certificate(tmp_path)
    assert ((tmp_path / "tls.crt").read_bytes(), (tmp_path / "tls.key").read_bytes()) == made


def test_a_certificate_without_its_key_is_remade(tmp_path):
    cs._certificate(tmp_path)
    (tmp_path / "tls.key").unlink()
    assert not cs._certificate_ok(tmp_path)
    cs._certificate(tmp_path)
    assert cs._certificate_ok(tmp_path)


def _serve_once(d: Path) -> int:
    """A TLS listener on localhost serving the folder's certificate for one handshake; returns its port."""
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(d / "tls.crt", d / "tls.key")
    srv = socket.socket()
    srv.bind(("127.0.0.1", 0))
    srv.listen(1)

    def accept():
        conn, _ = srv.accept()
        try:
            with ctx.wrap_socket(conn, server_side=True):
                pass
        except (ssl.SSLError, OSError):
            pass
        finally:
            srv.close()
    threading.Thread(target=accept, daemon=True).start()
    return srv.getsockname()[1]


def test_the_bundle_trusts_the_new_certificate(tmp_path):
    """Python's ssl, which start() checks /health with, trusts the certificate through the bundle the parties get
    (with its default context's strict checks on Python 3.13 and later)."""
    cs._certificate(tmp_path)
    cs._ca_bundle(tmp_path, None)
    port = _serve_once(tmp_path)
    ctx = ssl.create_default_context(cafile=str(tmp_path / "ca-bundle.pem"))
    with socket.create_connection(("127.0.0.1", port), timeout=5) as raw:
        with ctx.wrap_socket(raw, server_hostname="localhost") as tls:
            assert tls.getpeercert()["subjectAltName"] == (("DNS", "localhost"),)


def test_a_running_countersigner_on_an_old_certificate_is_restarted_on_a_new_one(tmp_path, monkeypatch, fake_start):
    """A home from before #473 whose countersigner still runs, for the same parties, on the explicit-parameter
    certificate: start() remakes the certificate and the bundle and restarts it; the next start keeps it."""
    d = tmp_path / "countersigner"
    d.mkdir()
    maya = _party(tmp_path, "maya", "deal-cadence/aaaa", "11" * 32)
    # fake_start stubs these two; this test needs the real ones
    monkeypatch.setattr(cs, "_certificate", _REAL_CERTIFICATE)
    monkeypatch.setattr(cs, "_ca_bundle", _REAL_CA_BUNDLE)
    monkeypatch.setattr(cs, "_name_directory", lambda d, parties: None)

    def services():  # fake_start records every Popen, the ps calls of is_ours() too
        return [p for p in fake_start if cs.APP in p.args]
    cs.start(d, [maya], say=lambda *_: None)
    first = services()[0]
    shutil.copy(EXPLICIT, d / "tls.crt")  # as a home made before the fix holds it
    cs.start(d, [maya], say=lambda *_: None)
    assert first.poll() is not None and len(services()) == 2
    assert cs.running(d)["pid"] == services()[1].pid
    assert cs._certificate_ok(d) and (d / "tls.crt").read_text() in (d / "ca-bundle.pem").read_text()
    made = (d / "tls.crt").read_bytes()
    cs.start(d, [maya], say=lambda *_: None)
    assert len(services()) == 2 and (d / "tls.crt").read_bytes() == made


def test_kill_returns_only_when_its_child_has_exited(tmp_path, monkeypatch):
    """``ps`` can stop showing the command before the child can be waited for (actionstate#4568): here it stops at once,
    while the child takes a moment to end after the signal. Its exit status is kept."""
    slow = ("import signal, sys, time\n"
            "signal.signal(signal.SIGTERM, lambda *_: (time.sleep(0.5), sys.exit(17)))\n"
            "print('up', flush=True)\ntime.sleep(30)\n")
    child = subprocess.Popen([sys.executable, "-c", slow], stdout=subprocess.PIPE, text=True)
    try:
        assert child.stdout.readline() == "up\n"
        seen = iter([True])
        monkeypatch.setattr(cs, "is_ours", lambda d, pid: next(seen, False))
        monkeypatch.setitem(cs._started, child.pid, (tmp_path.resolve(), child))
        cs._kill(tmp_path, child.pid)
        assert child.returncode == 17
    finally:
        child.kill()
        child.wait()


class _Child:
    """A started service whose first ``stuck`` waits run out."""

    def __init__(self, stuck: int, ended: int | None = None):
        self.stuck, self.ended, self.killed, self.waits = stuck, ended, False, 0

    def poll(self):
        return self.ended

    def wait(self, timeout=None):
        self.waits += 1
        if self.waits <= self.stuck:
            raise subprocess.TimeoutExpired("countersigner", timeout)
        return 0

    def kill(self):
        self.killed = True


def _stop_child(tmp_path, monkeypatch, child, ours: bool):
    seen = iter([ours])
    monkeypatch.setattr(cs, "is_ours", lambda d, pid: next(seen, False))
    monkeypatch.setattr(cs.os, "kill", lambda pid, sig: None)
    monkeypatch.setattr(cs, "_started", {4242: (tmp_path.resolve(), child)})
    cs._kill(tmp_path, 4242, 0.01)


def test_a_child_that_does_not_end_is_killed(tmp_path, monkeypatch):
    child = _Child(stuck=1)
    _stop_child(tmp_path, monkeypatch, child, ours=True)
    assert child.killed and child.waits == 2 and cs._started == {}


def test_a_child_that_outlives_the_kill_is_an_error_and_stays_registered(tmp_path, monkeypatch):
    child = _Child(stuck=2)
    with pytest.raises(cs.CountersignerError, match="did not stop"):
        _stop_child(tmp_path, monkeypatch, child, ours=True)
    assert cs._started == {4242: (tmp_path.resolve(), child)}


def test_a_child_that_had_already_ended_is_waited_for(tmp_path, monkeypatch):
    child = _Child(stuck=0, ended=None)  # ``ps`` no longer shows it and poll() does not yet say it ended
    _stop_child(tmp_path, monkeypatch, child, ours=False)
    assert child.waits == 1 and not child.killed and cs._started == {}


def test_a_child_of_another_folder_is_left_alone(tmp_path, monkeypatch):
    """A copied home's state names the pid of the first folder's countersigner: stopping the copy does not end it."""
    child = _Child(stuck=1)
    monkeypatch.setattr(cs, "is_ours", lambda d, pid: False)
    monkeypatch.setattr(cs, "_started", {4242: ((tmp_path / "first").resolve(), child)})
    cs._kill(tmp_path / "copy", 4242, 0.01)
    assert child.waits == 0 and not child.killed and 4242 in cs._started


def test_a_folder_named_from_inside_its_home_is_matched_in_full(tmp_path, monkeypatch):
    """A relative folder would be found inside the command of any countersigner whose folder ends the same way."""
    asked = []
    monkeypatch.chdir(tmp_path)
    monkeypatch.setattr(cs, "is_ours", lambda d, pid: asked.append(d) is not None)
    cs._kill(Path("countersigner"), 4242, 0.01)
    assert set(asked) == {tmp_path.resolve() / "countersigner"}


def test_a_countersigner_of_an_earlier_command_that_outlives_the_kill_is_an_error(tmp_path, monkeypatch):
    """``down`` in a later command has no child to wait for: one still listed after both signals has not stopped."""
    monkeypatch.setattr(cs, "is_ours", lambda d, pid: True)
    monkeypatch.setattr(cs.os, "kill", lambda pid, sig: None)
    monkeypatch.setattr(cs, "_started", {})
    with pytest.raises(cs.CountersignerError, match="did not stop"):
        cs._kill(tmp_path, 4242, 0.01)
