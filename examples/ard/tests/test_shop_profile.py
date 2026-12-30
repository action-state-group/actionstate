"""The file that names the hosted sellers' record keys for a buyer's rules (hosted/shop_profile.py, #4161)."""

from __future__ import annotations

import http.server
import json
import sys
import threading
import urllib.error
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "hosted"))

import shop_profile as sp  # noqa: E402

SELLERS = ["https://alder-svc.x.example", "https://kestrel-svc.x.example"]
KEYS = {"alder": "11" * 32, "kestrel": "22" * 32}


def site(published: bytes | None = None):
    def fetch(url: str) -> bytes:
        if url == "https://x.example/.well-known/ucp":
            if published is None:
                raise urllib.error.HTTPError(url, 404, "Not Found", {}, None)
            return published
        return json.dumps({"key_id": KEYS[url.rsplit("/", 1)[1].removesuffix(".json")]}).encode()
    return fetch


@pytest.fixture(autouse=True)
def signed(monkeypatch):
    monkeypatch.setattr(sp.cm, "verify", lambda doc: None)


def test_the_file_names_every_sellers_live_key(capsys):
    assert sp.main(SELLERS, site()) == 0
    doc = json.loads(capsys.readouterr().out)
    assert sp.named_keys(doc) == set(KEYS.values())
    assert [k["kid"] for k in doc["keys"]] == ["alder-" + "1" * 16, "kestrel-" + "2" * 16]
    assert all(set(k) == {"kid", "kty", "crv", "use", "alg", "x"} for k in doc["keys"])  # public members only


def test_a_check_says_which_key_is_not_published(capsys):
    full = json.dumps(sp.profile(KEYS)).encode()
    old = json.dumps(sp.profile({**KEYS, "kestrel": "33" * 32})).encode()
    check = ["--check", "https://x.example", *SELLERS]
    assert sp.main(check, site(full)) == 0
    assert sp.main(check, site(old)) == 1
    assert "kestrel: MISSING" in capsys.readouterr().out
    assert sp.main(check, site(None)) == 1  # no file at all


def test_a_commitment_that_does_not_verify_writes_nothing(monkeypatch, capsys):
    def bad(_doc):
        raise ValueError("signature")
    monkeypatch.setattr(sp.cm, "verify", bad)
    assert sp.main(SELLERS, site()) == 2
    assert capsys.readouterr().out == ""


@pytest.mark.parametrize("change", [{"use": "enc"}, {"key_ops": ["sign"]}, {"key_ops": "verify"}, {"key_ops": ["verify", 1]}, {"kty": "EC"}, {"x": "short"}, {"kid": "other"}])
def test_a_key_the_buyers_check_would_not_take_is_missing(change):
    doc = sp.profile(KEYS)
    doc["keys"][1].update(change)
    assert sp.named_keys(doc) == {KEYS["alder"]}


def test_a_redirect_or_a_file_too_large_is_not_read():
    """The buyer's check reads neither."""
    class Site(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(302 if self.path == "/a" else 200)
            if self.path == "/a":
                self.send_header("Location", "/b")
            self.end_headers()
            if self.path == "/big":
                self.wfile.write(b" " * (sp.MAX + 1))

        def log_message(self, *_a):
            pass

    server = http.server.HTTPServer(("127.0.0.1", 0), Site)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    try:
        with pytest.raises(urllib.error.HTTPError):
            sp.fetch(f"http://127.0.0.1:{server.server_port}/a")
        with pytest.raises(ValueError, match="more than"):
            sp.fetch(f"http://127.0.0.1:{server.server_port}/big")
    finally:
        server.shutdown()
        server.server_close()
