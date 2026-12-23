# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2011 part 1: each seller's own UCP catalog and profile, and the buyer's reading of them.
No network, no binary."""
from __future__ import annotations

import json
from pathlib import Path

import pytest

from ucp import catalog, profile, shopper

META = {"ucp-agent": {"profile": "https://buyer.demo.test/p.json"}}


def _calls():
    return {n: (lambda tool, args, c=c: getattr(c, tool)(args)) for n, c in catalog.catalogs().items()}


def test_every_product_of_every_seller_has_a_positive_whole_cent_dollar_price():
    for name, c in catalog.catalogs().items():
        got = c.search_catalog({"meta": META, "catalog": {"filters": {"price": {"min": 0}}, "pagination": {"limit": 20}}})
        assert got["products"], name
        for p in got["products"]:
            price = p["variants"][0]["price"]
            assert price["currency"] == "USD" and type(price["amount"]) is int and price["amount"] > 0, (name, p["id"])


def test_a_product_id_that_collides_with_a_generated_variant_id_is_refused(tmp_path):
    f = tmp_path / "p.yaml"
    f.write_text("s:\n  label: S\n  products:\n    - {id: x, title: t, description: d, price_cents: 5}\n"
                 "    - {id: x-default, title: u, description: d, price_cents: 6}\n")
    with pytest.raises(ValueError):
        catalog.load(f)


def test_search_finds_a_product_by_what_it_is_and_shows_the_sellers_price():
    alder = catalog.catalogs()["alder"]
    got = alder.search_catalog({"meta": META, "catalog": {"query": "badges"}})
    assert [p["id"] for p in got["products"]] == ["badges-200"]
    assert got["products"][0]["variants"][0]["price"] == {"amount": 24000, "currency": "USD"}
    assert got["ucp"]["capabilities"] == {catalog.CAP_SEARCH: [{"version": catalog.VERSION}]}


def test_the_buyer_finds_the_same_product_at_each_sellers_own_price_cheapest_first():
    offers = shopper.find(_calls(), "badges")
    assert [(o.seller, o.amount_cents) for o in offers] == [("kestrel", 20000), ("alder", 24000), ("tallbrook", 31000)]
    assert all(o.currency == "USD" for o in offers)


def test_a_same_price_different_product_is_told_apart():
    # the price shown comes with the product's own id and title, so two products at one price are not mixed up
    entry = {"label": "Twin", "products": [
        {"id": "a-1", "title": "Red cups", "description": "cups", "price_cents": 5000},
        {"id": "b-1", "title": "Blue mugs", "description": "mugs", "price_cents": 5000}]}
    c = catalog.Catalog("twin", entry)
    offers = shopper.search("twin", lambda t, a: getattr(c, t)(a), "mugs")
    assert [(o.product_id, o.title) for o in offers] == [("b-1", "Blue mugs")]


def test_a_price_filter_narrows_in_cents():
    k = catalog.catalogs()["kestrel"]
    got = k.search_catalog({"meta": META, "catalog": {"filters": {"price": {"max": 10000}}}})
    assert [p["id"] for p in got["products"]] == ["stickers-500"]


@pytest.mark.parametrize("args", [
    {"catalog": {"query": "badges"}},                                   # no meta.ucp-agent
    {"meta": {"ucp-agent": {}}, "catalog": {"query": "badges"}},       # no profile
    {"meta": META},                                                      # no catalog object
    {"meta": META, "catalog": {}},                                      # nothing to search for
    {"meta": META, "catalog": {"query": 5}},                            # a query that is not text
    {"meta": META, "catalog": {"filters": {"price": {"max": "9"}}}},    # a price in text
    "badges",
])
def test_a_malformed_search_is_refused(args):
    with pytest.raises(catalog.CatalogError):
        catalog.catalogs()["alder"].search_catalog(args)


def test_lookup_reports_missing_ids_as_messages_and_dedups():
    a = catalog.catalogs()["alder"]
    got = a.lookup_catalog({"meta": META, "catalog": {"ids": ["badges-200", "badges-200", "badges-200-default", "nope"]}})
    assert [p["id"] for p in got["products"]] == ["badges-200"]
    inputs = got["products"][0]["variants"][0]["inputs"]
    assert {i["id"] for i in inputs} == {"badges-200", "badges-200-default"}
    assert got["messages"] == [{"type": "info", "code": "not_found", "content": "nope"}]


def test_lookup_refuses_no_ids_and_too_many():
    a = catalog.catalogs()["alder"]
    for ids in ([], "x", [1], [f"p{i}" for i in range(catalog.MAX_IDS + 1)]):
        with pytest.raises(catalog.CatalogError):
            a.lookup_catalog({"meta": META, "catalog": {"ids": ids}})


def test_get_product_by_product_or_variant_id_and_a_missing_one_is_a_message():
    a = catalog.catalogs()["alder"]
    assert a.get_product({"meta": META, "catalog": {"id": "lanyards-100"}})["product"]["title"].startswith("100 lanyards")
    assert a.get_product({"meta": META, "catalog": {"id": "lanyards-100-default"}})["product"]["id"] == "lanyards-100"
    miss = a.get_product({"meta": META, "catalog": {"id": "zzz"}})
    assert "product" not in miss and miss["ucp"]["status"] == "error"
    assert miss["messages"][0]["code"] == "not_found" and miss["messages"][0]["severity"] == "unrecoverable"


def test_the_buyer_refuses_a_price_that_is_not_dollars():
    bad = {"products": [{"id": "x", "title": "t", "variants": [{"id": "x-v", "price": {"amount": 100, "currency": "EUR"}}]}]}
    with pytest.raises(shopper.CatalogRefused):
        shopper.search("s", lambda t, a: bad, "x")
    zero = {"products": [{"id": "x", "title": "t", "variants": [{"id": "x-v", "price": {"amount": 0, "currency": "USD"}}]}]}
    with pytest.raises(shopper.CatalogRefused):
        shopper.search("s", lambda t, a: zero, "x")


def test_a_seller_whose_catalog_fails_is_left_out_not_guessed():
    calls = _calls()
    calls["alder"] = lambda t, a: {"products": [{"id": "x"}]}
    assert "alder" not in {o.seller for o in shopper.find(calls, "badges")}


def test_the_profile_names_the_catalog_and_its_mcp_endpoint():
    p = profile.business_profile("http://127.0.0.1:9/mcp")
    assert profile.mcp_endpoint(p) == "http://127.0.0.1:9/mcp"
    assert shopper.endpoint_of(p) == "http://127.0.0.1:9/mcp"
    assert profile.has_capability(p, catalog.CAP_LOOKUP)
    json.dumps(p)
    with pytest.raises(shopper.CatalogRefused):
        shopper.endpoint_of({"ucp": {"capabilities": {}, "services": {}}})
    with pytest.raises(ValueError):
        profile.mcp_endpoint({"ucp": {}})


def test_finding_a_product_never_reads_the_lightning_catalog(monkeypatch):
    """Acceptance 1, box 2: the main run's search reads the sellers' own catalog file and never ``catalog.yaml``."""
    opened = []
    real = Path.read_text

    def spy(self, *a, **k):
        opened.append(self.name)
        return real(self, *a, **k)
    monkeypatch.setattr(Path, "read_text", spy)
    assert shopper.find(_calls(), "badges")
    assert opened and "catalog.yaml" not in opened and set(opened) == {"products.yaml"}


def test_a_buyer_finds_a_product_over_mcp_from_the_profile_alone():
    """Over a real endpoint: the buyer starts from the seller's origin, reads ``/.well-known/ucp``, follows its MCP
    endpoint, and the price it shows is the one the seller's catalog answered."""
    from ucp import client, seller

    cats = catalog.catalogs()
    eps = {n: seller.UcpEndpoint(n, cats[n]).start() for n in ("alder", "kestrel")}
    try:
        calls = {}
        for n, ep in eps.items():
            prof = client.read_profile(f"http://127.0.0.1:{ep.port}")
            calls[n] = client.caller(shopper.endpoint_of(prof))
        offers = shopper.find(calls, "lanyards")
        assert [(o.seller, o.product_id, o.amount_cents) for o in offers] == [("alder", "lanyards-100", 9500)]
        assert shopper.get_product("alder", calls["alder"], "badges-200").amount_cents == 24000
        with pytest.raises(Exception):  # a request without meta is refused by the endpoint
            calls["alder"]("search_catalog", {"catalog": {"query": "badges"}})
    finally:
        for ep in eps.values():
            ep.close()


def test_lookup_and_get_product_apply_filters_after_the_id_resolves():
    a = catalog.catalogs()["alder"]
    cheap = {"price": {"max": 1}}
    got = a.lookup_catalog({"meta": META, "catalog": {"ids": ["badges-200"], "filters": cheap}})
    assert got["products"] == []
    miss = a.get_product({"meta": META, "catalog": {"id": "badges-200", "filters": cheap}})
    assert "product" not in miss and miss["ucp"]["status"] == "error"
    ok = a.get_product({"meta": META, "catalog": {"id": "badges-200", "filters": {"price": {"max": 24000}}}})
    assert ok["product"]["id"] == "badges-200"


@pytest.mark.parametrize("filters", [{"bogus": 1}, {"categories": "badges"}, {"price": {"max": -1}}, {"price": {"cap": 5}}, []])
def test_an_unknown_or_malformed_filter_is_refused_not_read_as_none(filters):
    with pytest.raises(catalog.CatalogError):
        catalog.catalogs()["alder"].search_catalog({"meta": META, "catalog": {"query": "badges", "filters": filters}})


def test_a_category_filter_narrows_and_a_price_filter_in_another_currency_is_ignored_with_a_message():
    k = catalog.catalogs()["kestrel"]
    got = k.search_catalog({"meta": META, "catalog": {"filters": {"categories": ["stickers"]}}})
    assert [p["id"] for p in got["products"]] == ["stickers-500"]
    eur = k.search_catalog({"meta": META, "catalog": {"query": "badges", "context": {"currency": "EUR"}, "filters": {"price": {"max": 1}}}})
    assert [p["id"] for p in eur["products"]] == ["badges-200"]
    assert eur["messages"][0]["code"] == "filter_ignored"


def test_search_pages_by_cursor():
    k = catalog.catalogs()["kestrel"]
    first = k.search_catalog({"meta": META, "catalog": {"filters": {"price": {"min": 0}}, "pagination": {"limit": 1}}})
    assert len(first["products"]) == 1 and first["pagination"]["has_next_page"] and first["pagination"]["total_count"] == 2
    second = k.search_catalog({"meta": META, "catalog": {"filters": {"price": {"min": 0}},
                                                          "pagination": {"limit": 1, "cursor": first["pagination"]["cursor"]}}})
    assert [p["id"] for p in second["products"]] != [p["id"] for p in first["products"]]
    assert second["pagination"] == {"has_next_page": False, "total_count": 2}
    for bad in ({"limit": 0}, {"limit": "5"}, {"cursor": "x"}, {"after": 1}):
        with pytest.raises(catalog.CatalogError):
            k.search_catalog({"meta": META, "catalog": {"query": "badges", "pagination": bad}})


def test_a_seller_that_is_down_is_left_out_of_the_comparison():
    calls = _calls()

    def down(tool, args):
        raise RuntimeError("connection refused")
    calls["alder"] = down
    assert {o.seller for o in shopper.find(calls, "badges")} == {"kestrel", "tallbrook"}


def test_an_oversize_batch_is_a_json_rpc_invalid_params_error_over_mcp():
    from mcp.shared.exceptions import MCPError

    from ucp import client, seller

    ep = seller.UcpEndpoint("alder", catalog.catalogs()["alder"]).start()
    try:
        call = client.caller(ep.url)
        with pytest.raises(MCPError) as e:
            call("lookup_catalog", {"meta": META, "catalog": {"ids": [f"p{i}" for i in range(catalog.MAX_IDS + 1)]}})
        assert e.value.code == seller.INVALID_PARAMS
    finally:
        ep.close()


def test_a_seller_failing_any_way_is_left_out_including_a_json_rpc_error_and_a_closed_port():
    from mcp.shared.exceptions import MCPError

    from ucp import client

    calls = _calls()

    def rpc(tool, args):
        raise MCPError(code=-32602, message="bad")
    calls["alder"] = rpc
    calls["kestrel"] = client.caller("http://127.0.0.1:1/ucp/mcp")  # nothing listens there
    assert {o.seller for o in shopper.find(calls, "badges")} == {"tallbrook"}


def test_the_buyer_reads_every_page_so_the_cheapest_offer_is_not_missed():
    many = {"label": "Many", "products": [
        {"id": f"cup-{i:02d}", "title": f"Cup {i}", "description": "cup", "price_cents": 100 + i if i != 11 else 50}
        for i in range(12)]}
    c = catalog.Catalog("many", many)
    offers = shopper.search("many", lambda t, a: getattr(c, t)(a), "cup")
    assert len(offers) == 12 and min(o.amount_cents for o in offers) == 50


@pytest.mark.parametrize("cat", [
    {"filters": {"price": None}}, {"filters": {"categories": None}}, {"query": "badges", "pagination": []},
    {"query": "badges", "pagination": {"cursor": "\u00b2"}}, {"query": None}, {"query": "badges", "context": []},
    {"query": "badges", "context": {"currency": []}}, {"query": "badges", "pagination": {"cursor": "9" * 4301}}])
def test_null_or_wrongly_typed_members_are_refused_as_catalog_errors(cat):
    with pytest.raises(catalog.CatalogError):
        catalog.catalogs()["alder"].search_catalog({"meta": META, "catalog": cat})


def test_a_search_with_only_a_price_filter_in_another_currency_is_answered_with_a_warning():
    got = catalog.catalogs()["alder"].search_catalog({"meta": META, "catalog": {"context": {"currency": "EUR"}, "filters": {"price": {"max": 5}}}})
    assert len(got["products"]) == 2 and got["messages"][0]["code"] == "filter_ignored"


def test_the_buyer_refuses_a_next_page_flag_without_a_cursor():
    cut = {"products": [], "pagination": {"has_next_page": True}}
    with pytest.raises(shopper.CatalogRefused):
        shopper.search("s", lambda t, a: cut, "x")
    assert shopper.find({"s": lambda t, a: cut}, "x") == []


def test_any_unreadable_request_is_a_json_rpc_invalid_params_error_over_mcp():
    from mcp.shared.exceptions import MCPError

    from ucp import client, seller

    ep = seller.UcpEndpoint("alder", catalog.catalogs()["alder"]).start()
    try:
        call = client.caller(ep.url)
        for cat in ({"query": "badges", "pagination": {"cursor": "9" * 4301}}, {"filters": {"price": None}}):
            with pytest.raises(MCPError) as e:
                call("search_catalog", {"meta": META, "catalog": cat})
            assert e.value.code == seller.INVALID_PARAMS
    finally:
        ep.close()


def test_ucp_endpoints_started_at_once_each_hold_their_own_port():
    """evidencebook#2835: the server is handed the bound socket, and a start on a held port leaves nothing running."""
    from ucp import seller

    eps = [seller.UcpEndpoint("alder", catalog.catalogs()["alder"]).start() for _ in range(4)]
    try:
        assert len({e.port for e in eps}) == 4 and all(e._socket.getsockname()[1] == e.port for e in eps)
        late = seller.UcpEndpoint("alder", catalog.catalogs()["alder"], port=eps[0].port)
        with pytest.raises((RuntimeError, SystemExit)):
            late.start()
    finally:
        for e in eps:
            e.close()
