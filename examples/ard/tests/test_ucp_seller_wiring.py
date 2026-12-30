# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 1, the seller side: a seller's own deal endpoint serves its UCP catalog tools and its UCP profile
(``ard_get /.well-known/ucp``), signed like every call to it, and the buyer's agent finds a product through them with no
URL it was told. Over real HTTP on 127.0.0.1; no network."""
from __future__ import annotations

import json

import pytest
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

import link
import seller_mcp
from party import Refused
from ucp import client, profile, shopper

KEY = Ed25519PrivateKey.from_private_bytes(bytes([7]) * 32)


def _call_for(url):
    return client.signed_caller(url, KEY)


@pytest.fixture()
def sellers(tmp_path):
    eps = {n: seller_mcp.SellerEndpoint(tmp_path, n).start() for n in ("alder", "kestrel")}
    yield eps
    for e in eps.values():
        e.close()


def test_the_buyer_finds_a_product_from_each_sellers_own_endpoint(sellers):
    calls = {}
    for n, e in sellers.items():
        prof = json.loads(link._run(link._call, e.url, "ard_get", {"path": profile.WELL_KNOWN}, KEY))
        assert shopper.endpoint_of(prof) == e.url  # the profile names the same endpoint the buyer already reached
        calls[n] = _call_for(shopper.endpoint_of(prof))
    offers = shopper.find(calls, "badges")
    assert [(o.seller, o.amount_cents, o.currency) for o in offers] == [("kestrel", 20000, "USD"), ("alder", 24000, "USD")]


def test_the_catalog_tools_need_a_signed_request_like_the_deal_tools(sellers):
    with pytest.raises(Exception):
        link._run(link._call, sellers["alder"].url, "search_catalog",
                  {"meta": {"ucp-agent": {"profile": "p"}}, "catalog": {"query": "badges"}}, None)


def test_a_seller_with_ucp_off_serves_neither_tools_nor_profile(tmp_path):
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False, ucp=None)
    with pytest.raises(Refused):
        e.ard(profile.WELL_KNOWN)


def test_a_seller_with_no_demo_catalog_has_no_profile(tmp_path):
    e = seller_mcp.SellerEndpoint(tmp_path, "nobody", require_signature=False)
    assert e.ucp is None
    with pytest.raises(Refused):
        e.ard(profile.WELL_KNOWN)


def test_the_profile_names_the_public_address_a_hosted_seller_gives(tmp_path):
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False, ucp_url="https://alder.example/mcp")
    assert profile.mcp_endpoint(json.loads(e.ard(profile.WELL_KNOWN))) == "https://alder.example/mcp"


# -- the ARD listing points to the seller's UCP profile -------------------------------------------------------------------

import ard  # noqa: E402


def _entry(**seller):
    return ard.entry("alder", {"label": "Aldermoss Badge Works", "item": "200 badges", "price_msat": 2000, **seller}, {"k": 1}, "http://x")


def test_a_ucp_seller_listing_carries_the_pointer_to_its_profile_and_others_do_not():
    assert _entry(ucp=True)["x-demo-ucp"] == {"profile": "/.well-known/ucp"}
    assert "x-demo-ucp" not in _entry()  # the Lightning run's listing is unchanged
    assert _entry(ucp=True)["x-demo-offer"] == _entry()["x-demo-offer"]  # and the stated offer stays what it was


def _tools(endpoint) -> set[str]:
    import asyncio

    from mcp.client import Client

    async def go():
        async with Client(endpoint.url) as c:
            return {t.name for t in (await c.list_tools()).tools}
    return asyncio.run(go())


def test_the_tool_list_has_the_ucp_tools_only_for_a_ucp_seller(tmp_path):
    deal = {"deal_put", "deal_list", "deal_get", "ard_get", "deal_withdraw", "deal_allowance"}
    on = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False).start()
    off = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False, ucp=None).start()
    try:
        assert _tools(on) == deal | {"search_catalog", "lookup_catalog", "get_product", "create_checkout", "get_checkout",
                                    "update_checkout", "complete_checkout", "cancel_checkout", "get_order",
                                    # the ACP session tools sit beside them (evidencebook#2053)
                                    "acp_create_checkout_session", "acp_get_checkout_session", "acp_update_checkout_session",
                                    "acp_complete_checkout_session", "acp_cancel_checkout_session"}
        assert _tools(off) == deal  # the deal tools are exactly what they were
    finally:
        on.close()
        off.close()


def test_a_broken_catalog_file_does_not_stop_a_seller_and_the_profile_says_why(tmp_path, monkeypatch):
    """A Lightning run shares these sellers: an unreadable ``products.yaml`` must not stop its endpoint, and a UCP request is
    refused with the reason rather than read as 'no UCP'."""
    from ucp import catalog

    def broken():
        raise FileNotFoundError("products.yaml")
    monkeypatch.setattr(catalog, "demo_catalogs", broken)
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False)
    assert e.ucp is None and "cannot be read" in e.ucp_error
    with pytest.raises(Refused, match="cannot be read"):
        e.ard(profile.WELL_KNOWN)
    assert _tools(e.start()) >= {"deal_put"}
    e.close()


# -- a whole signed checkout over the seller's endpoint ---------------------------------------------------------------------

import hashlib  # noqa: E402

from ucp import checkout, shopper  # noqa: E402

COMMITMENT = b'{"key_id": "k", "seller": "alder"}'
CARD = {"form": "standard_history/6", "digest_alg": "SHA-256", "digest": "b" * 64, "expected_pin": "a" * 64,
        "uri": "https://buyer.example/evidence"}
META = {"ucp-agent": {"profile": "https://buyer.example/profile.json"}}


def test_a_buyer_finds_buys_and_is_refused_without_a_mandate_over_the_signed_endpoint(tmp_path):
    """The whole path over HTTP and the signed endpoint: profile and keys, catalog, checkout with the evidence link, the seller's
    authorisation, the buyer's mandate, the order; and another signing key cannot touch the buyer's checkout."""
    from ucp import ap2

    e = seller_mcp.SellerEndpoint(tmp_path, "alder", origin_get=lambda p: COMMITMENT if p == "/commitments/alder.json" else None,
                                  terms_origin="https://alder.example").start()
    try:
        call = client.signed_caller(e.url, KEY)
        prof = json.loads(link._run(link._call, e.url, "ard_get", {"path": profile.WELL_KNOWN}, KEY))
        assert {checkout.CAP_CHECKOUT, checkout.CAP_EVIDENCE, checkout.CAP_AP2} <= set(prof["ucp"]["capabilities"])
        offer = shopper.search("alder", call, "badges")[0]
        digest = hashlib.sha256(COMMITMENT).hexdigest()
        p = shopper.buy(call, offer, 1, CARD, 24000, digest, shopper.Platform(ap2.new_key(), "buyer-platform"), prof["keys"], approved=True,
                        read=client.signed_ard(e.url, KEY))
        assert p.total_cents == 24000 and p.terms_digest == prof["ucp"]["capabilities"][checkout.CAP_EVIDENCE][0]["config"]["sealed_terms"]["digest"]
        # no mandate: the same seller places no order
        c = call("create_checkout", {"meta": META, "checkout": {"currency": "USD", checkout.CAP_EVIDENCE: {"buyer_card": CARD},
                                                                "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}]}})
        assert c[checkout.CAP_EVIDENCE]["terms"]["document_uri"].endswith("/commitments/alder.json")
        import uuid
        got = call("complete_checkout", {"meta": {**META, "idempotency-key": str(uuid.uuid4())}, "id": c["id"], "checkout": {
            "payment": {"instruments": [{"id": "i", "handler_id": checkout.HANDLER_ID, "type": "simulated", "selected": True}]}}})
        assert got["messages"][0]["code"] == "mandate_required"
        # another signing key cannot read, change or place this buyer's checkout
        other = client.signed_caller(e.url, Ed25519PrivateKey.from_private_bytes(bytes([9]) * 32))
        assert other("get_checkout", {"meta": META, "id": c["id"]})["messages"][0]["code"] == "not_found"
    finally:
        e.close()


def test_an_evidence_link_is_refused_by_a_seller_that_has_not_signed_terms(tmp_path):
    e = seller_mcp.SellerEndpoint(tmp_path, "alder").start()  # no origin: no signed terms yet
    try:
        from mcp.shared.exceptions import MCPError  # noqa: F401

        with pytest.raises(Exception, match="no signed terms"):
            client.signed_caller(e.url, KEY)("create_checkout", {"meta": META, "checkout": {
                "currency": "USD", checkout.CAP_EVIDENCE: {"buyer_card": CARD},
                "line_items": [{"item": {"id": "badges-200"}, "quantity": 1}]}})
    finally:
        e.close()


def test_terms_are_linked_only_where_the_seller_says_they_are_served(tmp_path):
    """The commitment is served by the seller's ARD origin, not by this endpoint: no address is guessed from the endpoint's own."""
    e = seller_mcp.SellerEndpoint(tmp_path, "alder", origin_get=lambda p: COMMITMENT, ucp_url="https://alder.example/mcp")
    assert e._terms() is None
    e.terms_origin = "https://alder.example:8443/"
    assert e._terms()["uri"] == "https://alder.example:8443/commitments/alder.json"


def test_an_invalid_checkout_request_is_json_rpc_invalid_params_over_the_wire(tmp_path):
    from mcp.shared.exceptions import MCPError

    e = seller_mcp.SellerEndpoint(tmp_path, "alder", require_signature=False).start()
    try:
        with pytest.raises(MCPError) as got:
            client.caller(e.url)("create_checkout", {"meta": META, "checkout": {"currency": "EUR", "line_items": []}})
        assert got.value.error.code == -32602
    finally:
        e.close()
