# SPDX-License-Identifier: Apache-2.0
"""The set-up's witness check makes a real stamp (evidencebook-skills#359): taken, refused (409 and another 4xx) and
not reached, each against capsulectl-deal itself, with a local witness the throwaway profile is pointed at."""
from __future__ import annotations

import http.server
import os
import shutil
import socket
import ssl
import struct
import subprocess
import tempfile
import threading
import time
import types
from pathlib import Path

import pytest

import witness_check as wc

#: A tick as capsulectl-deal (evidencebook 4c07d0f) printed it when Action State's witness took the stamp.
TAKEN = {"cadence_log": "deal-cadence/bacb0c7fa7cfa304", "checkpoint": 4, "delivered": [3], "pending": [
    {"checkpoint": 4, "not_tried_this_run": True, "reason": "not_attempted",
     "text": "pending: not sent yet; it goes at the next tick."}], "published_this_run": 1, "state": "ticked"}

needs_ctl = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"),
                               reason="CAPSULECTL_DEAL names capsulectl-deal, which talks to the local witness")


@pytest.fixture
def witness_on(monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "public")


def test_off_checks_nothing(monkeypatch):
    """With ARD_WITNESS=off no stamp is made: not even a throwaway profile."""
    import ctl

    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setattr(ctl, "Ctl", lambda *a, **k: pytest.fail("no profile is made with ARD_WITNESS=off"))
    r = wc.check()
    assert r.ok and "ARD_WITNESS=off" in r.line


def test_taken(witness_on, monkeypatch):
    """A tick that delivered a checkpoint passes, and the throwaway folder is gone afterwards."""
    homes: list[Path] = []

    class Ctl:
        def __init__(self, home, profile, binary=None):
            homes.append(Path(home))

        def run(self, *args):
            return TAKEN if args[0] == "tick" else {}

    import ctl

    monkeypatch.setattr(ctl, "Ctl", Ctl)
    r = wc.check(say=lambda _: None)
    assert r == wc.Result(True, "Action State's witness took a test stamp.")
    assert homes and not homes[0].exists()


REFUSED_409 = {"checkpoint": 7, "delivered": [], "state": "ticked", "pending": [{"checkpoint": 7, "reason": "witness_error",
    "http_status": 409, "permanent": True, "text": "not delivered: the witness answered with an error (HTTP 409); this delivery is not retried."}]}


def test_classify():
    assert wc.classify(TAKEN).ok
    # an older checkpoint taken while the witness refuses the newer one for good is the failure this check is for
    assert not wc.classify({**REFUSED_409, "delivered": [4]}).ok
    assert "(HTTP 409)" in wc.classify(REFUSED_409).line
    # capsule-cli 052a8a6 sends a refused stamp once more a minute later; on the probe's new log a first 409 already
    # means the witness refuses stamps
    first_409 = {"delivered": [], "pending": [{"checkpoint": 1, "reason": "witness_error", "http_status": 409, "permanent": False,
                 "text": "pending: the witness "
                 "refused it as not continuing the checkpoint it last accepted (HTTP 409); it is sent once more at a "
                 "later capsulectl run, a minute or more after the refusal."}]}
    assert wc.classify(first_409) == wc.classify(REFUSED_409)
    # status 0 (evidencebook#2100: a receipt the client does not accept) is no refusal and no answer: it says neither
    no_status = {"delivered": [], "pending": [{"checkpoint": 3, "http_status": 0, "permanent": True, "reason":
                 "witness_error", "text": "not delivered: the delivery failed; it is not retried."}]}
    r = wc.classify(no_status)
    assert not r.ok and "did not complete a test stamp" in r.line and "refused" not in r.line and "answered" not in r.line
    assert wc.classify(no_status, "capsulectl-deal v0.1.15").line == r.line + " (capsulectl-deal v0.1.15)"
    # an earlier checkpoint taken and a later one failing is still a failure, and the line does not claim none was taken
    assert wc.classify({**no_status, "delivered": [2]}) == r
    assert wc.classify({"delivered": [], "pending": [{"reason": "not_attempted", "text": "pending: not sent yet"}]}) is None
    assert wc.classify({"delivered": [], "pending": [{"reason": "refused", "http_status": 403, "text": "pending: ... (HTTP 403) ..."}]}) is None
    # the row's fields decide, never its words (#1788): a row with no `http_status` (a capsulectl-deal older than v0.1.15)
    # cannot be told from a 409 and fails at once, even beside a delivered checkpoint, whatever its text says
    old_binary = {"delivered": [4], "pending": [{"checkpoint": 1, "reason": "witness_error", "text": "x"}]}
    assert not wc.classify(old_binary).ok and "(HTTP" not in wc.classify(old_binary).line
    assert "did not say why" in wc.classify(old_binary).line and "refused" not in wc.classify(old_binary).line
    # Sherlock's wording (Bots Buzz e3156b6b), with the version when it is known and without it when it is not
    assert wc.classify(old_binary).line == ("Action State's witness did not complete a test stamp, and this capsulectl-deal did not say why. "
                                            "Update capsulectl-deal to v0.1.16 or later and run the check again.")
    assert wc.classify(old_binary, "capsulectl-deal v0.1.15").line == ("Action State's witness did not complete a test stamp, and this "
        "capsulectl-deal (v0.1.15) did not say why. Update capsulectl-deal to v0.1.16 or later and run the check again.")
    # a 5xx answer with the field is not a refusal that fails at once
    assert wc.classify({"delivered": [], "pending": [{"checkpoint": 1, "reason": "witness_error", "http_status": 502, "permanent": False, "text": "(HTTP 409)"}]}) is None
    # a permanent refusal that is not a 409 fails at once and names its status from the field
    gone = {"delivered": [], "pending": [{"checkpoint": 1, "reason": "witness_error", "http_status": 422, "permanent": True, "text": "x"}]}
    assert "(HTTP 422)" in wc.classify(gone).line


def test_last_reason_names_the_status_from_the_rows_field_not_its_words():
    """#1788: the plain line for a wait that ended without a stamp reads ``http_status``, never the row's text."""
    five_oh_two = {"delivered": [], "pending": [{"reason": "witness_error", "http_status": 502, "text": "x"}]}
    assert wc.last_reason(five_oh_two) == "Action State's witness answered a test stamp with an error (HTTP 502)."
    words_only = {"delivered": [], "pending": [{"reason": "witness_error", "text": "answered (HTTP 502)"}]}
    assert wc.last_reason(words_only) == "Action State's witness took no test stamp."
    no_answer = {"delivered": [], "pending": [{"reason": "witness_error", "http_status": 0, "text": "x"}]}
    assert wc.last_reason(no_answer) == "Action State's witness took no test stamp."


def _plugin(tmp_path, body):
    f = tmp_path / "capsulectl-deal"
    f.write_text("#!/bin/sh\n" + body + "\n")
    f.chmod(0o755)
    return str(f)


def test_the_version_is_the_plugins_own_line(tmp_path):
    # the plugin carries the receipt check, so its version is what a helper needs (evidencebook#2100)
    plugin = _plugin(tmp_path, 'echo "capsulectl-deal v0.1.15 (commit 64d4c5aa9cb2f09fdbf8aab7caec33c433ddf43e)"')
    assert wc._version(plugin) == "capsulectl-deal v0.1.15"


@pytest.mark.parametrize("body", ["exit 1", "echo not a version line", "echo", "sleep 30"])
def test_a_version_that_cannot_be_read_leaves_the_line_without_it(tmp_path, monkeypatch, body):
    monkeypatch.setattr(wc, "_VERSION_TIMEOUT_S", 0.5)  # only the hanging plugin waits
    assert wc._version(_plugin(tmp_path, body)) == ""
    assert wc._version(str(tmp_path / "absent")) == ""
    line = wc.classify({"delivered": [], "pending": [{"http_status": 0, "permanent": True, "reason": "witness_error",
                                                       "text": "not delivered: the delivery failed; it is not retried."}]}, "").line
    assert line.endswith("would not be time-stamped.")


# -- against capsulectl-deal, with a local witness -------------------------------------------------------------------


@pytest.fixture(scope="module")
def cert(tmp_path_factory):
    d = tmp_path_factory.mktemp("cert")
    # made with `cryptography`, P-256 on the named curve: macOS's own openssl (LibreSSL) writes explicit curve
    # parameters, which Go refuses (evidencebook#1759)
    import datetime
    import ipaddress

    from cryptography import x509
    from cryptography.hazmat.primitives import hashes, serialization
    from cryptography.hazmat.primitives.asymmetric import ec
    from cryptography.x509.oid import NameOID

    key = ec.generate_private_key(ec.SECP256R1())
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "127.0.0.1")])
    now = datetime.datetime.now(datetime.timezone.utc)
    crt = (x509.CertificateBuilder().subject_name(name).issuer_name(name).public_key(key.public_key())
           .serial_number(x509.random_serial_number()).not_valid_before(now - datetime.timedelta(minutes=5))
           .not_valid_after(now + datetime.timedelta(days=2))
           .add_extension(x509.SubjectAlternativeName([x509.IPAddress(ipaddress.ip_address("127.0.0.1"))]), critical=False)
           .sign(key, hashes.SHA256()))
    (d / "c.pem").write_bytes(crt.public_bytes(serialization.Encoding.PEM))
    (d / "k.pem").write_bytes(key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.TraditionalOpenSSL,
                                                serialization.NoEncryption()))
    return d


def serve(cert: Path, status: int, hang: threading.Event | None = None, delay: float = 0,
          reading: threading.Event | None = None):
    """A witness on 127.0.0.1 that answers every stamp with ``status`` after ``delay`` seconds (or, with ``hang``, not
    until it is set); its home page answers 200. ``reading`` is set as a stamp's body is about to be read."""
    posts: list[str] = []

    class H(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            if reading is not None:
                reading.set()
            self.rfile.read(int(self.headers.get("Content-Length") or 0))
            posts.append(self.path)
            if hang is not None:
                hang.wait(120)
            time.sleep(delay)
            self.send_response(status)
            self.end_headers()
            self.wfile.write(b"refused")

        def handle(self):
            try:
                super().handle()
            except OSError:
                # The check stopped waiting first, as the hang and slow cases make it: its connection is gone, while
                # this thread reads the stamp or answers it. Left alone, the server thread's traceback lands on stderr
                # during whichever test runs next, and fails a test that reads stderr (test_main_says_one_line,
                # evidencebook-skills#419).
                pass

        def do_GET(self):
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b"home")

        def log_message(self, *_):
            pass

    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(cert / "c.pem", cert / "k.pem")
    srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv, posts


@pytest.mark.parametrize("left", ["while it reads the stamp", "before it answers"])
def test_a_client_that_leaves_prints_nothing(cert, capsys, left):
    """A check that stops waiting resets its connection; the stub's thread prints no traceback, which would land in
    a later test's stderr (evidencebook-skills#419). A read the reset interrupts raises on some Pythons and returns
    short on others, so the test waits for the request to reach the handler and then to end, not for a whole body
    (evidencebook-skills#1173)."""
    reading, ended, answer = threading.Event(), threading.Event(), threading.Event()
    srv, posts = serve(cert, 409, hang=answer, reading=reading)  # no answer before the reset
    close = srv.shutdown_request  # the last thing a request's thread does, after any traceback is printed
    srv.shutdown_request = lambda request: (close(request), ended.set())
    try:
        ctx = ssl.create_default_context()
        ctx.check_hostname, ctx.verify_mode = False, ssl.CERT_NONE
        s = ctx.wrap_socket(socket.create_connection(("127.0.0.1", srv.server_address[1])))
        half = left == "while it reads the stamp"
        s.sendall(b"POST /stamp HTTP/1.1\r\nHost: x\r\nContent-Length: %d\r\n\r\nxx" % (100000 if half else 2))
        assert reading.wait(5)
        deadline = time.monotonic() + 5
        while not half and not posts and time.monotonic() < deadline:  # the whole stamp is read, not yet answered
            time.sleep(0.01)
        assert half or posts
        s.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("ii", 1, 0))  # close with a reset
        s.close()
        answer.set()
        assert ended.wait(10)
    finally:
        answer.set()
        srv.shutdown()
    assert "Traceback" not in capsys.readouterr().err


def free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def made_folders(root: Path) -> set[str]:
    return {p.name for p in root.glob("ard-witness-check-*") if p.is_dir()}


@needs_ctl
@pytest.mark.parametrize("status", [409, 400])
def test_refused(witness_on, monkeypatch, cert, tmp_path, status):
    """A witness whose home page answers but that refuses stamps fails at once, in plain words, with the details in
    the log only."""
    monkeypatch.setenv("SSL_CERT_FILE", str(cert / "c.pem"))
    srv, posts = serve(cert, status)
    # The check's throwaway folder goes to a temp root of this test's own, so a witness check another process runs
    # at the same time in the shared temp folder adds nothing this test sees (#688).
    root = tmp_path / "tmp"
    root.mkdir()
    monkeypatch.setattr(tempfile, "tempdir", str(root))
    made: list[Path] = []
    mkdtemp = tempfile.mkdtemp

    def recording_mkdtemp(*args, **kwargs):
        made.append(Path(mkdtemp(*args, **kwargs)))
        return str(made[-1])

    monkeypatch.setattr(tempfile, "mkdtemp", recording_mkdtemp)
    try:
        log = tmp_path / "check.log"
        r = wc.check(log=log, endpoint=f"https://127.0.0.1:{srv.server_address[1]}", wait_s=20)
    finally:
        srv.shutdown()
    assert not r.ok
    assert r.line == (f"Action State's witness answered but refused a test stamp (HTTP {status}). Its home page may "
                      "still load, but the demo's records would not be time-stamped.")
    assert posts, "the check sent a stamp"
    assert "deal tick --now" in log.read_text()
    assert len(made) == 1 and made[0].parent == root, "the check made its folder under this test's temp root"
    assert not made_folders(root), "the check removed its throwaway folder"


@needs_ctl
def test_a_slow_answer_is_waited_for(witness_on, monkeypatch, cert, tmp_path):
    """The wait reaches each witness request: an answer after 8 s, past capsulectl's default 5 s delivery budget, is
    still read (here a refusal, since a fake witness cannot sign a receipt)."""
    monkeypatch.setenv("SSL_CERT_FILE", str(cert / "c.pem"))
    srv, posts = serve(cert, 409, delay=8)
    try:
        r = wc.check(log=tmp_path / "check.log", endpoint=f"https://127.0.0.1:{srv.server_address[1]}", wait_s=20)
    finally:
        srv.shutdown()
    assert r.line.startswith("Action State's witness answered but refused a test stamp (HTTP 409)."), r.line
    assert len(posts) == 1


def test_each_tick_gets_the_time_left_and_none_starts_after_the_wait(witness_on, monkeypatch):
    """Each tick's --deliver-for is the time left, and no tick starts with under MIN_TRY_S left."""
    now = [0.0]
    calls: list[tuple[float, tuple]] = []

    class Ctl:
        def __init__(self, home, profile, binary=None):
            pass

        def run(self, *args):
            calls.append((now[0], args))
            if args[0] == "tick":
                now[0] += 7  # a tick that spends its time and takes no stamp
            return {"delivered": [], "pending": [{"reason": "witness_timeout", "text": "pending: slow"}]}

    import ctl

    monkeypatch.setattr(ctl, "Ctl", Ctl)
    # the fake clock is the module under test's own: patching the ``time`` module itself (``wc.time`` is that module) would
    # move the clock of every other thread of the process too, which made this test fail in the full suite (#2116)
    monkeypatch.setattr(wc, "time", types.SimpleNamespace(monotonic=lambda: now[0],
                                                         sleep=lambda s: now.__setitem__(0, now[0] + s)))
    r = wc.check(wait_s=20)
    ticks = [(t, a) for t, a in calls if a[0] == "tick"]
    assert [a for _, a in ticks] == [("tick", "--now", "--deliver-for", f"{20 - t:.1f}s") for t, _ in ticks]
    assert all(20 - t >= wc.MIN_TRY_S for t, _ in ticks)
    assert len(ticks) == 3  # at 0, 9 and 18 s; none at 27 s
    assert r == wc.Result(False, "Action State's witness did not answer a test stamp within 20 seconds.")


@needs_ctl
def test_not_reached(witness_on, monkeypatch, cert, tmp_path):
    monkeypatch.setenv("SSL_CERT_FILE", str(cert / "c.pem"))
    r = wc.check(log=tmp_path / "check.log", endpoint=f"https://127.0.0.1:{free_port()}", wait_s=3)
    assert r == wc.Result(False, "Action State's witness could not be reached: check this Mac's network.")


@needs_ctl
def test_no_answer(witness_on, monkeypatch, cert, tmp_path):
    """A witness that takes the connection but never answers a stamp fails once the wait is over."""
    monkeypatch.setenv("SSL_CERT_FILE", str(cert / "c.pem"))
    hang = threading.Event()
    srv, posts = serve(cert, 200, hang)
    start = time.monotonic()
    try:
        r = wc.check(log=tmp_path / "check.log", endpoint=f"https://127.0.0.1:{srv.server_address[1]}", wait_s=3)
    finally:
        hang.set()
        srv.shutdown()
    assert time.monotonic() - start < 3 + 5, "the wait bounds the witness request too"
    assert posts
    assert r == wc.Result(False, "Action State's witness did not answer a test stamp within 3 seconds.")


def test_main_says_one_line(witness_on, monkeypatch, capsys, tmp_path):
    """The command prints one plain line and where the details are; exit 1."""
    monkeypatch.setattr(wc, "check", lambda log: wc.Result(False, "Action State's witness took no test stamp."))
    monkeypatch.setattr(tempfile, "tempdir", str(tmp_path))  # main keeps the log on a failure: it lands here, not in $TMPDIR (#610)
    assert wc.main([]) == 1
    err = capsys.readouterr().err.splitlines()
    assert err[0] == "Action State's witness took no test stamp."
    assert err[1].startswith(f"The details are in {tmp_path}") and err[1].endswith(".log.")


@pytest.mark.parametrize("status", [None, "409", True, "HTTP 409\nx"])
def test_a_status_that_is_no_number_is_read_as_one_the_tool_cannot_tell(status):
    row = {"checkpoint": 7, "reason": "witness_error", "http_status": status, "text": "not delivered"}
    r = wc.classify({"delivered": [3], "pending": [row]})
    assert not r.ok and "did not say why" in r.line and "\n" not in r.line


def test_a_permanent_that_is_not_true_does_not_fail_a_row_on_its_own():
    row = {"checkpoint": 7, "reason": "witness_error", "http_status": 502, "permanent": "false", "text": "not delivered"}
    assert wc.classify({"delivered": [], "pending": [row]}) is None


def test_a_later_row_of_the_same_reason_does_not_hide_an_earlier_status():
    tick = {"pending": [{"reason": "witness_error", "http_status": 502}, {"reason": "witness_error", "http_status": 0}]}
    assert "HTTP 502" in wc.last_reason(tick)
