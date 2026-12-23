# SPDX-License-Identifier: Apache-2.0
"""The adjudicator's MCP endpoint (evidencebook#1770): who puts what, who reads what."""
import json
import os

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

import httpsig
import link
import seller_mcp
import wire
from party import Refused

DEAL = "deal-" + "ab" * 8
KEYS = {n: Ed25519PrivateKey.from_private_bytes(bytes([i]) * 32) for i, n in enumerate(["maya", "alder", "eve"], 1)}
IDS = {n: httpsig.key_id_of(k) for n, k in KEYS.items()}
PARTIES = {"buyer": "maya", "seller": "alder"}


@pytest.fixture(autouse=True)
def _mcp(monkeypatch):
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")


@pytest.fixture()
def endpoint(tmp_path):
    e = seller_mcp.AdjudicatorEndpoint(tmp_path, lambda: {n: IDS[n] for n in ("maya", "alder")}).start()
    yield e
    e.close()


def client(tmp_path, endpoint, name):
    return link.SellerLink(tmp_path, name, lambda s: endpoint.url if s == "adjudicator" else None, private=KEYS[name])


def put(lk, kind, doc):
    return lk.put("adjudicator", DEAL, kind, json.dumps(doc).encode())


def test_each_party_hands_in_its_own_files_and_the_adjudicator_reads_them(tmp_path, endpoint):
    maya, alder = client(tmp_path, endpoint, "maya"), client(tmp_path, endpoint, "alder")
    assert put(maya, "parties", PARTIES) and put(maya, "dispute", {"d": 1}) and put(maya, "answer-buyer", {"a": 1})
    assert put(alder, "answer-seller", {"a": 2})
    assert json.loads(wire.path(tmp_path, "adjudicator", DEAL, "answer-seller").read_text()) == {"a": 2}


@pytest.mark.parametrize("who, kind, doc", [
    ("alder", "answer-buyer", {}),  # the other side's
    ("maya", "parties", {"buyer": "maya", "seller": "eve"}),  # does not change
    ("maya", "parties", {"buyer": "alder", "seller": "eve"}),  # not named in it
    ("maya", "ruling", {}),  # the adjudicator's own kind
])
def test_a_put_as_another_is_refused(tmp_path, endpoint, who, kind, doc):
    assert put(client(tmp_path, endpoint, "maya"), "parties", PARTIES)
    with pytest.raises(Refused):
        put(client(tmp_path, endpoint, who), kind, doc)


def test_a_key_the_stage_did_not_name_is_refused(tmp_path, endpoint):
    with pytest.raises(Refused):
        put(client(tmp_path, endpoint, "eve"), "parties", {"buyer": "eve", "seller": "alder"})


def test_a_seller_fetches_before_it_has_written_and_a_newer_file_replaces_the_old(tmp_path, endpoint):
    alder = client(tmp_path, endpoint, "alder")
    out = wire.outbox_path(tmp_path, "adjudicator", "alder", DEAL, "ruling")
    out.write_text('{"v": 1}')
    assert alder.sync("adjudicator") == 1
    out.write_text('{"v": 2}')
    assert alder.sync("adjudicator") == 1
    assert json.loads(wire.path(tmp_path, "alder", DEAL, "ruling").read_text()) == {"v": 2}


def test_a_party_reads_only_its_own_outbox(tmp_path, endpoint):
    wire.outbox_path(tmp_path, "adjudicator", "alder", DEAL, "ruling").write_text("{}")
    for buyer in ("alder", "maya"):
        with pytest.raises(Refused):
            endpoint.get(DEAL, "ruling", buyer, IDS["maya"])
    with pytest.raises(Refused):
        endpoint.files("alder", IDS["maya"])


def test_a_dispute_and_its_ruling_travel_by_the_endpoint_with_no_folder_shared(tmp_path, endpoint, monkeypatch):
    monkeypatch.setattr(link, "adjudicators", {})
    for name in ("maya", "alder"):
        link.use_adjudicator(tmp_path, name, endpoint.url, KEYS[name])
    assert link.registered(tmp_path) == {n: IDS[n] for n in ("maya", "alder")}
    dispute = tmp_path / "dispute.json"
    dispute.write_text("{}")
    import adjudicator as adj
    adj.send_dispute(tmp_path, dispute, DEAL, "maya", "alder")
    assert [d for d, _ in wire.pending(tmp_path, "adjudicator", "dispute")] == [DEAL]
    assert link.adjudicator_has(tmp_path, "maya", DEAL, "dispute") and not link.adjudicator_has(tmp_path, "alder", DEAL, "dispute")
    wire.hand_to_buyer(tmp_path, "adjudicator", "alder", DEAL, "ruling", dispute)
    wire.hand_json(tmp_path, "adjudicator", "maya", DEAL, "adjrequest", {"n": 1})
    link.from_adjudicator("alder")
    link.from_adjudicator("maya")
    assert wire.path(tmp_path, "alder", DEAL, "ruling").read_text() == "{}"
    assert wire.path(tmp_path, "maya", DEAL, "adjrequest").is_file()
    assert not wire.path(tmp_path, "maya", DEAL, "ruling").exists()


def test_the_first_key_a_name_gives_is_kept_and_the_folder_transport_registers_nothing(tmp_path, monkeypatch):
    monkeypatch.setattr(link, "adjudicators", {})
    link.use_adjudicator(tmp_path, "maya", "http://127.0.0.1:1/mcp", KEYS["maya"])
    link.use_adjudicator(tmp_path, "maya", "http://127.0.0.1:1/mcp", KEYS["eve"])
    assert link.registered(tmp_path) == {"maya": IDS["maya"]}
    monkeypatch.setenv("ARD_TRANSPORT", "wire")
    link.use_adjudicator(tmp_path, "alder", "http://127.0.0.1:1/mcp", KEYS["alder"])
    assert "alder" not in link.adjudicators and "alder" not in link.registered(tmp_path)


def test_on_mcp_a_party_with_no_link_never_touches_the_adjudicators_folder(tmp_path, monkeypatch):
    monkeypatch.setattr(link, "adjudicators", {})
    f = tmp_path / "x.json"
    f.write_text("{}")
    for call in (lambda: link.to_adjudicator(tmp_path, "maya", DEAL, "dispute", f),
                 lambda: link.adjudicator_has(tmp_path, "maya", DEAL, "dispute")):
        with pytest.raises(Refused):
            call()
    link.from_adjudicator("maya")
    assert not wire.path(tmp_path, "adjudicator", DEAL, "dispute").exists()


def test_a_file_the_endpoint_did_not_take_is_not_sent(tmp_path, monkeypatch):
    import adjudicator as adj
    monkeypatch.setattr(link, "adjudicators", {})
    monkeypatch.setattr(link, "FLUSH_S", 1)
    link.use_adjudicator(tmp_path, "maya", "http://127.0.0.1:9/mcp", KEYS["maya"])  # nothing listens
    f = tmp_path / "x.json"
    f.write_text("{}")
    with pytest.raises(Refused, match="has not taken the book-buyer yet"):
        adj._hand(tmp_path, "maya", DEAL, "book-buyer", f)


def test_a_ruling_is_not_fetched_past_a_basis_that_failed(tmp_path, endpoint, monkeypatch):
    alder = client(tmp_path, endpoint, "alder")
    wire.hand_json(tmp_path, "adjudicator", "alder", DEAL, "basis", {"row": "r"})
    wire.hand_json(tmp_path, "adjudicator", "alder", DEAL, "ruling", {})
    for kind in ("basis", "ruling"):  # the same file time, or the ruling older: the basis is still listed first
        os.utime(wire.outbox_path(tmp_path, "adjudicator", "alder", DEAL, kind), (1, 1) if kind == "ruling" else (2, 2))
    real = link._call

    async def failing(url, tool, args, private=None):
        if tool == "deal_get" and args["kind"] == "basis":
            raise RuntimeError("down")
        return await real(url, tool, args, private)
    monkeypatch.setattr(link, "_call", failing)
    assert alder.sync("adjudicator") == 0 and not wire.path(tmp_path, "alder", DEAL, "ruling").exists()
    monkeypatch.setattr(link, "_call", real)
    assert alder.sync("adjudicator") == 2


def test_a_dispute_the_endpoint_did_not_take_is_refused_and_stays_queued(tmp_path, monkeypatch):
    import adjudicator as adj
    monkeypatch.setattr(link, "adjudicators", {})
    monkeypatch.setattr(link, "FLUSH_S", 1)
    link.use_adjudicator(tmp_path, "maya", "http://127.0.0.1:9/mcp", KEYS["maya"])  # nothing listens
    f = tmp_path / "x.json"
    f.write_text("{}")
    with pytest.raises(Refused, match="has not taken the dispute yet"):
        adj.send_dispute(tmp_path, f, DEAL, "maya", "alder")
    assert link.adjudicators["maya"].queued("adjudicator") == 2


@pytest.mark.parametrize("sellers, linked", [("hosted", False), ("local", True)])
def test_a_hosted_buyer_has_no_link_to_an_adjudicator(tmp_path, monkeypatch, sellers, linked):
    import finder
    monkeypatch.setattr(link, "adjudicators", {})
    monkeypatch.setattr(finder.dnsaid, "sellers", lambda: sellers)
    link.use_adjudicator(tmp_path, "maya", finder.adjudicator_url(), KEYS["maya"])
    assert ("maya" in link.adjudicators) is linked
    link.from_adjudicator("maya")  # quiet either way
