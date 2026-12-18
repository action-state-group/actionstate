# SPDX-License-Identifier: Apache-2.0
"""The buyer's agent reading a seller's UCP profile and catalog.

``call(tool, arguments)`` is the transport: it returns the tool's ``structuredContent`` (what the MCP binding answers).
The agent searches by what the person asked for, and the price it shows is the seller's own variant price from the
catalog answer, never one it was told."""
from __future__ import annotations

from dataclasses import dataclass
from typing import Callable

from ucp import profile as prof

AGENT_PROFILE = "https://buyer.demo.test/profiles/shopping-agent.json"  # the buyer's agent's profile, a demo address
Call = Callable[[str, dict], dict]


class CatalogRefused(Exception):
    """The seller's catalog answered something the buyer will not use."""


@dataclass(frozen=True)
class Offer:
    seller: str
    product_id: str
    variant_id: str
    title: str
    amount_cents: int  # US dollars, in cents
    currency: str


def _meta() -> dict:
    return {"ucp-agent": {"profile": AGENT_PROFILE}}


def _offers(seller: str, products) -> list[Offer]:
    if not isinstance(products, list):
        raise CatalogRefused("the answer has no products list")
    out = []
    for p in products:
        try:
            v = p["variants"][0]
            price = v["price"]
            if price["currency"] != "USD" or type(price["amount"]) is not int or price["amount"] <= 0:
                raise CatalogRefused(f"{seller}: a price that is not a positive amount in US dollars")
            out.append(Offer(seller, p["id"], v["id"], p["title"], price["amount"], "USD"))
        except (KeyError, IndexError, TypeError):
            raise CatalogRefused(f"{seller}: a product without an id, a title and a variant price") from None
    return out


MAX_PAGES = 10


def search(seller: str, call: Call, query: str) -> list[Offer]:
    """What ``seller``'s own catalog lists for ``query``, with its own prices, over all its pages (the cheapest offer may
    sit on a later one)."""
    out: list[Offer] = []
    cursor = None
    for _ in range(MAX_PAGES):
        cat = {"query": query, **({"pagination": {"cursor": cursor}} if cursor else {})}
        got = call("search_catalog", {"meta": _meta(), "catalog": cat})
        out += _offers(seller, got.get("products"))
        page = got.get("pagination") or {}
        if not page.get("has_next_page"):
            return out
        cursor = page.get("cursor")
        if not isinstance(cursor, str) or not cursor:  # the spec: a cursor MUST come with has_next_page; without it the list is cut off
            raise CatalogRefused(f"{seller}: more results but no cursor to read them")
    raise CatalogRefused(f"{seller}: more than {MAX_PAGES} pages of results")


def lookup(seller: str, call: Call, ids: list[str]) -> list[Offer]:
    return _offers(seller, call("lookup_catalog", {"meta": _meta(), "catalog": {"ids": ids}}).get("products"))


def get_product(seller: str, call: Call, ident: str) -> Offer | None:
    got = call("get_product", {"meta": _meta(), "catalog": {"id": ident}})
    return _offers(seller, [got["product"]])[0] if "product" in got else None


def find(sellers: dict[str, Call], query: str) -> list[Offer]:
    """Search every seller (``name -> call``), cheapest first. A seller whose catalog fails is left out, not guessed."""
    found: list[Offer] = []
    for name, call in sellers.items():
        try:
            found += search(name, call, query)
        except Exception:  # noqa: BLE001 - whatever this seller's failure is, it is this seller's only
            continue  # an answer it will not use, an endpoint that is down or slow: that seller only
    return sorted(found, key=lambda o: (o.amount_cents, o.seller))


def endpoint_of(profile: dict) -> str:
    """The MCP endpoint a seller's profile names, after checking it lists the catalog search capability."""
    if not prof.has_capability(profile, "dev.ucp.shopping.catalog.search"):
        raise CatalogRefused("the profile does not list catalog search")
    return prof.mcp_endpoint(profile)
