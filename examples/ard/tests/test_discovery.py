# SPDX-License-Identifier: Apache-2.0
"""Discovery through the demo's stand-ins: each seller serves its own ard.json, the stand-in registry answers
POST /search, and the buyer checks each result against the seller's own entry and commitment. No engine needed."""
from __future__ import annotations

import json
import urllib.request

import pytest

import ard
import discovery
import commitment as cm
from discovery import Discovery

SELLERS = {"alder": {"label": "Aldermoss Badge Works", "price_msat": 289, "item": "200 conference badges"},
           "kestrel": {"label": "Kestrelwick Badge Works", "price_msat": 268, "item": "200 conference badges"}}


@pytest.fixture
def docs(monkeypatch):
    monkeypatch.setattr(cm, "verify", lambda doc: None)  # the commitment's own check has its tests in the Goose reference
    return {n: {"key_id": f"{n}-key", "profile": "evidence-commitment/1"} for n in SELLERS}


@pytest.fixture
def disc(docs):
    d = Discovery(SELLERS, lambda n: docs.get(n))
    yield d
    d.close()


def test_each_seller_serves_its_own_entry_with_a_test_publisher(disc):
    with urllib.request.urlopen(disc.sellers["alder"].origin + ard.WELL_KNOWN) as r:
        m = json.loads(r.read())
    (e,) = m["entries"]
    assert e["identifier"] == "urn:air:alder.test:print:alder"
    assert e["trustManifest"]["identity"] == "alder.test"
    assert {"identifier", "displayName", "type", "url"} <= set(e)


def test_the_registry_answers_search_and_the_buyer_verifies_each_seller(disc):
    found = ard.lookup(disc.registry.url, disc.origins, "conference badges print")
    assert sorted(f["id"] for f in found) == ["alder", "kestrel"]
    for f in found:
        assert "problem" not in f and f["commitment"]["key_id"] == f"{f['id']}-key"
        assert "the registry's copy matches the seller's own" in f["checks"]


def test_each_check_reads_plainly(disc):
    """evidencebook-skills#345: the checks a buyer's agent shows in a listing name no identifier, digest, file or score."""
    for f in ard.lookup(disc.registry.url, disc.origins, "conference badges print"):
        assert len(f["checks"]) == 4  # Sherlock2's four lines (buzz 9a59de7c)
        for c in f["checks"]:
            for jargon in ("urn:", "sha256", "relevance", ".json", "{", "http", "commitment", "digest"):
                assert jargon not in c, (jargon, c)


def test_the_search_carries_only_the_item_query(disc, monkeypatch):
    sent = []
    real = ard._fetch
    monkeypatch.setattr(ard, "_fetch", lambda url, body=None: (sent.append(body), real(url, body))[1])
    ard.search(disc.registry.url, "conference badges")
    assert json.loads(sent[0]) == {"query": {"text": "conference badges"}, "federation": "none", "pageSize": 10}


def test_an_entry_whose_identity_names_another_domain_is_refused(disc, monkeypatch):
    real = ard.entry
    monkeypatch.setattr(ard, "entry", lambda n, s, d, o: {**real(n, s, d, o), "trustManifest": {
        **real(n, s, d, o)["trustManifest"], "identity": "evil.example"}} if n == "kestrel" else real(n, s, d, o))
    found = {f["id"]: f for f in ard.lookup(disc.registry.url, disc.origins, "conference badges print")}
    assert "commitment" in found["alder"]
    assert found["kestrel"]["problem"] == ard.WRONG_SITE and "commitment" not in found["kestrel"]
    assert "'evil.example' does not name its publisher kestrel.test" in found["kestrel"]["detail"]


def test_a_commitment_whose_digest_differs_from_the_entry_is_refused(disc, monkeypatch):
    real = ard.entry

    def tampered(n, s, d, o):
        e = real(n, s, d, o)
        if n == "kestrel":
            tm = e["trustManifest"]
            e = {**e, "trustManifest": {**tm, "attestations": [{**a, "digest": "sha256:" + "0" * 64} for a in tm["attestations"]]}}
        return e

    monkeypatch.setattr(ard, "entry", tampered)
    found = {f["id"]: f for f in ard.lookup(disc.registry.url, disc.origins, "conference badges print")}
    assert "commitment" in found["alder"] and "the seller's signed terms are the ones the listing names, and the signature checks out" in found["alder"]["checks"]
    assert found["kestrel"]["problem"] == ard.NOT_NAMED and "commitment" not in found["kestrel"]
    assert "sha256:" + "0" * 64 in found["kestrel"]["detail"]


def test_an_unreachable_publisher_is_refused(disc):
    found = ard.lookup(disc.registry.url, {"alder.test": disc.origins["alder.test"]}, "badges print")
    by = {f["id"]: f for f in found}
    assert by["kestrel"]["problem"] == ard.UNREACHABLE
    assert by["kestrel"]["detail"] == "publisher kestrel.test is not one the buyer can reach"


def test_a_search_without_text_gets_an_error(disc):
    req = urllib.request.Request(disc.registry.url, data=b'{"query": {}}', headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req) as r:
        assert "query.text" in json.loads(r.read())["error"]


def test_a_port_taken_by_something_else_is_not_taken_for_the_stage(disc, monkeypatch):
    """An earlier demo's stage on the port (it answers POST with 501) is refused, not used: rehearsal, 2026-11-17."""
    import threading
    from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

    import stage

    class Old(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

    old = ThreadingHTTPServer(("127.0.0.1", 0), Old)  # answers every POST 501, as the old stage did
    threading.Thread(target=old.serve_forever, daemon=True).start()
    try:
        port = old.server_address[1]
        monkeypatch.setattr(stage, "HTTP_PORT", port)
        monkeypatch.setattr(stage, "REGISTRY_URL", f"http://127.0.0.1:{port}/search")
        with pytest.raises(RuntimeError, match=f"port {port} is taken by something that is not this run's stage.py"):
            stage.stage_up()
    finally:
        old.shutdown()
        old.server_close()
    port = int(disc.registry.url.split(":")[2].split("/")[0])  # the demo's own stand-in registry
    monkeypatch.setattr(stage, "HTTP_PORT", port)
    monkeypatch.setattr(stage, "REGISTRY_URL", disc.registry.url)
    assert stage.stage_up()


def test_the_stage_probe_fetches_no_seller(disc, monkeypatch):
    """The probe is a search with no query.text, answered before any seller is fetched: a slow seller never
    makes the demo's own stage look foreign (Codex, #173)."""
    import stage
    fetched = []
    import discovery
    orig = discovery.urllib.request.urlopen

    def spy(url, *a, **k):
        fetched.append(getattr(url, "full_url", url))
        return orig(url, *a, **k)

    monkeypatch.setattr(discovery.urllib.request, "urlopen", spy)
    port = int(disc.registry.url.split(":")[2].split("/")[0])
    monkeypatch.setattr(stage, "HTTP_PORT", port)
    monkeypatch.setattr(stage, "REGISTRY_URL", disc.registry.url)
    assert stage.stage_up() and not [u for u in fetched if "ard.json" in str(u)]


def test_the_sellers_publishers_are_different_registrable_domains():
    """evidencebook#1114: capsulectl-deal reads two domains with one registrable domain (the name before a suffix) as one
    party, and ``.test`` is no public suffix, so ``alder.ard-demo.test`` and ``kestrel.ard-demo.test`` made Aldermoss a seller
    Maya had already dealt with. Each seller is its own name under ``.test``."""
    registrable = {n: ard.publisher(n).rsplit(".", 2)[-2:] for n in SELLERS}
    assert len({tuple(v) for v in registrable.values()}) == len(SELLERS), registrable
    assert all(ard.publisher(n) == f"{n}.test" for n in SELLERS)


def test_a_busy_port_is_a_plain_refusal_naming_the_port_not_a_traceback():
    # evidencebook#1746
    import socket

    import pytest

    with socket.socket() as held:
        held.bind(("127.0.0.1", 0))
        held.listen()
        port = held.getsockname()[1]
        with pytest.raises(RuntimeError) as err:
            discovery._serve(port, lambda *a: None)
    assert f"port {port} is in use" in str(err.value) and f"lsof -nP -iTCP:{port}" in str(err.value)


def test_only_a_busy_port_is_refused_plainly(monkeypatch):
    import errno

    import pytest

    def refuse(*a, **k):
        raise OSError(errno.EACCES, "Permission denied")

    monkeypatch.setattr(discovery, "ThreadingHTTPServer", refuse)
    with pytest.raises(OSError) as err:  # another failure is not called a busy port
        discovery._serve(80, lambda *a: None)
    assert not isinstance(err.value, RuntimeError)


def test_a_stage_that_cannot_bind_says_why_plainly_and_exits_1(monkeypatch, tmp_path, capsys):
    import stage

    def busy(home):
        raise RuntimeError("the demo's local port 1 is in use: another demo run or test holds it.")

    monkeypatch.setattr(stage, "Stage", busy)
    assert stage.main(["stage.py", str(tmp_path)]) == 1
    assert "stage: the demo's local port 1 is in use" in capsys.readouterr().err

def test_a_listing_pointing_to_a_ucp_profile_is_read_only_in_its_one_form(disc, monkeypatch):
    """evidencebook#2011: the buyer takes the profile's fixed path on the seller's own endpoint, never an address a listing names."""
    real = ard.entry

    def pointing(n, s, d, o):
        e = real(n, s, d, o)
        if n == "alder":
            return {**e, "x-demo-ucp": {"profile": ard.UCP_PROFILE}}
        if n == "kestrel":
            return {**e, "x-demo-ucp": {"profile": "http://evil.example/.well-known/ucp"}}
        return e

    monkeypatch.setattr(ard, "entry", pointing)
    found = {f["id"]: f for f in ard.lookup(disc.registry.url, disc.origins, "conference badges print")}
    assert found["alder"]["ucp_profile"] == "/.well-known/ucp" and "commitment" in found["alder"]
    assert found["kestrel"]["ucp_profile"] is None and "commitment" in found["kestrel"]
