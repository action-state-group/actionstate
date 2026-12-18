# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011: Maya's UCP purchase through the desktop tools, over the real stage: ard_ucp_find lists each demo seller's own
catalog price, ard_ucp_buy places the simulated order only on the person's yes (ARD_APPROVAL=none stands for the yes here, the
simulated rail only) and says the sellers are demo sellers; a no signs no mandate and orders nothing."""
from __future__ import annotations

import json
import types

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

KEY = Ed25519PrivateKey.from_private_bytes(bytes([6]) * 32)


@pytest.fixture()
def desk(tmp_path, monkeypatch):
    """The real stage (its sellers' MCP endpoints, terms served at their origins) and the desktop tools over it; Maya's book is a
    stub that holds one card bundle, since the purchase only reads her shared History card."""
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")
    import socket

    import desktop_server as ds
    import link
    import stage
    from ucp import client

    def free() -> int:
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            return sock.getsockname()[1]
    # never the demo's own ports, nor those of another test's stage still in this process
    monkeypatch.setattr(stage, "MCP_PORTS", {n: free() for n in stage.MCP_PORTS})
    monkeypatch.setattr(stage, "SELLER_PORTS", {n: free() for n in stage.SELLER_PORTS})
    monkeypatch.setattr(stage, "HTTP_PORT", free())

    bundle = tmp_path / "card.json"
    bundle.write_text(json.dumps({"records": [{"capsule_id": "c1", "key_id": "k"}], "disclosures": {"c1": {"agent_input": {"deals": 1}}},
                                  "extensions": {"x-standard-history/v0": {"as_of": {"anchor": "a" * 64, "anchor_time": "2026-12-17T00:00:00Z"}}}}))
    maya = types.SimpleNamespace(name="maya", card_bundle=lambda shared: bundle)
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(maya=maya))
    monkeypatch.setattr(ds, "_ucp_demo", None)
    monkeypatch.setattr(ds, "_ucp_found", [])
    monkeypatch.setattr(link, "deal_key", lambda party: KEY)
    mcp_urls = {}

    st = stage.Stage(tmp_path)
    try:
        for e in st.endpoints:  # a seeded stage serves each seller's signed commitment; here a fixed document stands in
            e.origin_get = lambda path, n=e.seller: json.dumps({"seller": n}).encode() if path == f"/commitments/{n}.json" else None
        mcp_urls.update({e.seller: e.url for e in st.endpoints})
        monkeypatch.setattr(stage, "MCP_URLS", mcp_urls)
        monkeypatch.setattr(link, "ard_get", lambda me, seller, path: client.signed_ard(mcp_urls[seller], KEY)(path).encode())
        ds.st = st
        yield ds
    finally:
        st.close()


def _ep(ds, name):
    return next(e for e in ds.st.endpoints if e.seller == name)


def test_find_then_buy_places_a_simulated_order_after_a_yes(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    shown = desk.ard_ucp_find("badges")
    assert "Kestrel" in shown and "Alder" in shown and "simulated" in shown
    out = desk.ard_ucp_buy("kestrel", 2)
    assert "Ordered 2" in out and "matches this purchase" in out and "demo sellers" in out and "simulated" in out
    assert len(_ep(desk, "kestrel").checkout._orders) == 1


def test_no_yes_orders_nothing(desk, monkeypatch):
    monkeypatch.delenv("ARD_APPROVAL", raising=False)
    monkeypatch.setattr(desk, "ask_person", lambda *a, **k: False)
    desk.ard_ucp_find("badges")
    out = desk.ard_ucp_buy("alder", 1)
    assert out.startswith("REFUSED:") and "Not approved" in out
    assert not _ep(desk, "alder").checkout._orders


def test_buy_before_find_names_the_step(desk):
    out = desk.ard_ucp_buy("alder", 1)
    assert out.startswith("REFUSED:") and "Search first" in out
