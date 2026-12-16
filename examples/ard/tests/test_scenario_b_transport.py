# SPDX-License-Identifier: Apache-2.0
"""Scenario B's negotiation files over a seller's signed MCP endpoint (evidencebook#1818; seller_mcp, seller_b): the
ask binds the thread to the buyer's key, the seller binds its own offers and the counters it answers to that key, and
no other key can counter, accept or read the answers."""
from __future__ import annotations

import json

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

import httpsig
import link
import seller_mcp
import wire
from party import Refused

THREAD, OFFER, COUNTER = "deal-" + "11" * 8, "deal-" + "22" * 8, "deal-" + "33" * 8
KEY_A, KEY_B = (Ed25519PrivateKey.from_private_bytes(bytes([n]) * 32) for n in (1, 2))
A, B = httpsig.key_id_of(KEY_A), httpsig.key_id_of(KEY_B)


@pytest.fixture()
def signed(tmp_path, monkeypatch):
    monkeypatch.setenv(wire.TRANSPORT_ENV, "mcp")
    e = seller_mcp.SellerEndpoint(tmp_path, "summit").start()
    yield e
    e.close()


def _link(tmp_path, endpoint, key, me="becket"):
    return link.SellerLink(tmp_path, me, lambda s: endpoint.url if s == "summit" else None, private=key)


def _file(key_id: str) -> dict:
    return {"record": {"key_id": key_id, "signature": "00"}, "agent_input": {"body": {}}}


def _ask(key_id: str, buyer: str = "becket") -> bytes:
    return json.dumps({"buyer": buyer, "key_id": key_id, "product": "dock-usb4", "card": None, "mandate": None}).encode()


def test_the_ask_binds_the_thread_to_the_key_it_names(tmp_path, signed):
    a = _link(tmp_path, signed, KEY_A)
    assert a.put("summit", THREAD, "ask", _ask(A))
    assert json.loads(wire.path(tmp_path, "summit", THREAD, "ask").read_text())["key_id"] == A
    with pytest.raises(Refused, match="names another key"):
        a.put("summit", "deal-" + "44" * 8, "ask", _ask(B))
    with pytest.raises(Refused, match="names its buyer"):
        a.put("summit", "deal-" + "55" * 8, "ask", json.dumps({"key_id": A}).encode())


def test_only_the_negotiations_key_counters_accepts_and_reads_the_answers(tmp_path, signed):
    a, b = _link(tmp_path, signed, KEY_A), _link(tmp_path, signed, KEY_B, me="intruder")
    a.put("summit", THREAD, "ask", _ask(A))
    signed.bind(OFFER, A, "becket")  # the seller's own offer
    src = tmp_path / "answer.json"
    src.write_text('{"kind": "offer"}')
    wire.hand_to_buyer(tmp_path, "summit", "becket", THREAD, "answer", src)
    assert [(i["deal_id"], i["kind"]) for i in json.loads(signed.files("becket", A))] == [(THREAD, "answer")]
    assert json.loads(signed.files("becket", B)) == []
    for kind in ("counter", "accept"):
        with pytest.raises(Refused, match="not bound to the key|not signed under"):
            b.put("summit", OFFER, kind, json.dumps({"file": _file(B), "mandate": None}).encode())
        with pytest.raises(Refused, match="not signed under the key"):  # the key's request, someone else's file
            a.put("summit", OFFER, kind, json.dumps({"file": _file(B), "mandate": None}).encode())
    assert a.put("summit", OFFER, "counter", json.dumps({"file": _file(A), "mandate": None}).encode())
    with pytest.raises(Refused, match="not bound"):
        b.put("summit", "deal-" + "66" * 8, "counter", json.dumps({"file": _file(B), "mandate": None}).encode())


def test_a_deal_the_seller_bound_is_not_rebound_to_another_buyer(tmp_path, signed):
    signed.bind(COUNTER, A, "becket")
    signed.bind(COUNTER, A, "becket")  # again: the same binding
    with pytest.raises(Refused, match="another key or buyer name"):
        signed.bind(COUNTER, B, "becket")
    with pytest.raises(Refused, match="another key or buyer name"):
        signed.bind(COUNTER, A, "someone-else")
