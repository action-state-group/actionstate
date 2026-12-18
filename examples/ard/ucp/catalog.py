# SPDX-License-Identifier: Apache-2.0
"""One seller's UCP catalog: the three tools of UCP 2026-08-25's catalog MCP binding
(https://ucp.dev/2026-08-25/specification/shopping/catalog/mcp/).

``search_catalog``  ``catalog.query`` (and filters), answers ``{"ucp", "products"}``.
``lookup_catalog``  ``catalog.ids`` (product or variant ids), answers the products found; ids not found come back as
                    ``not_found`` info messages, never as an error.
``get_product``     ``catalog.id``, answers ``{"ucp", "product"}`` for one product or variant id.

Every request carries ``meta["ucp-agent"].profile`` (the binding says it is required). The seller's price is the
variant's ``price`` in cents of US dollars. The tools answer from this seller's own file (``products.yaml``)."""
from __future__ import annotations

import functools
import re
from pathlib import Path

import yaml

VERSION = "2026-08-25"
CAP_SEARCH = "dev.ucp.shopping.catalog.search"
CAP_LOOKUP = "dev.ucp.shopping.catalog.lookup"
PRODUCTS = Path(__file__).with_name("products.yaml")
#: The most products a search answers, and the most ids a lookup takes (the spec asks for at least 10).
MAX_RESULTS = 20
DEFAULT_PAGE = 10
MAX_IDS = 25
FILTERS = {"categories", "price"}
ID = re.compile(r"[a-z0-9][a-z0-9_-]{0,63}")


class CatalogError(ValueError):
    """A request the catalog refuses: a malformed request, not a business outcome (those are messages). The MCP endpoint
    answers it as a JSON-RPC invalid-params error (-32602), as the binding's conformance list asks for oversize batches."""


def load(path: Path = PRODUCTS) -> dict[str, dict]:
    """Every seller's catalog file, checked: ids, titles and prices are present and the price is a whole number of cents above 0."""
    doc = yaml.safe_load(Path(path).read_text())
    if not isinstance(doc, dict):
        raise ValueError(f"{path}: not a mapping of sellers")
    for seller, s in doc.items():
        if not isinstance(s, dict) or not isinstance(s.get("label"), str) or not isinstance(s.get("products"), list) or not s["products"]:
            raise ValueError(f"{path}: {seller} needs a label and products")
        seen = set()
        for p in s["products"]:
            ok = (isinstance(p, dict) and isinstance(p.get("id"), str) and ID.fullmatch(p["id"]) and isinstance(p.get("title"), str)
                  and isinstance(p.get("description"), str) and type(p.get("price_cents")) is int and p["price_cents"] > 0
                  and isinstance(p.get("keywords", []), list))
            if not ok or p["id"] in seen or f"{p['id']}-default" in seen:
                raise ValueError(f"{path}: {seller} has a bad or repeated product: {p!r}")
            seen.update((p["id"], f"{p['id']}-default"))
            if p["id"].endswith("-default"):  # it would collide with the variant id its parent's id generates
                raise ValueError(f"{path}: {seller}'s product id {p['id']!r} ends in -default, which names a generated variant")
    return doc


def _money(cents: int) -> dict:
    return {"amount": cents, "currency": "USD"}


class Catalog:
    """``seller``'s catalog over ``products`` (one entry of :func:`load`)."""

    def __init__(self, seller: str, entry: dict):
        self.seller, self.label, self._products = seller, entry["label"], entry["products"]

    # -- the product object ---------------------------------------------------------------------------------------

    def _variant_id(self, p: dict) -> str:
        return f"{p['id']}-default"

    def _product(self, p: dict, matched: str | None = None) -> dict:
        """The UCP product object: one default variant carries the price (UCP's ``variants[].price``)."""
        v = {"id": self._variant_id(p), "sku": f"{self.seller}-{p['id']}".upper(), "title": p["title"],
             "description": {"plain": p["description"]}, "price": _money(p["price_cents"]),
             "availability": {"available": True}, "seller": {"name": self.label}}
        if matched is not None:
            v["inputs"] = [{"id": matched, "match": "exact" if matched == v["id"] else "featured"}]
        return {"id": p["id"], "handle": p["id"], "title": p["title"], "description": {"plain": p["description"]},
                "categories": [{"value": c, "taxonomy": "merchant"} for c in p.get("keywords", [])[:1]],
                "price_range": {"min": _money(p["price_cents"]), "max": _money(p["price_cents"])}, "variants": [v]}

    def _envelope(self, capability: str) -> dict:
        return {"version": VERSION, "capabilities": {capability: [{"version": VERSION}]}}

    # -- the requests ---------------------------------------------------------------------------------------------

    @staticmethod
    def _request(arguments) -> dict:
        """The ``catalog`` member of a tool call, after the binding's required ``meta``."""
        if not isinstance(arguments, dict):
            raise CatalogError("a request is a JSON object")
        agent = (arguments.get("meta") or {}).get("ucp-agent") if isinstance(arguments.get("meta"), dict) else None
        if not isinstance(agent, dict) or not isinstance(agent.get("profile"), str) or not agent["profile"]:
            raise CatalogError("meta.ucp-agent.profile is required")
        cat = arguments.get("catalog")
        if not isinstance(cat, dict):
            raise CatalogError("a catalog request has a catalog object")
        return cat

    def listed(self) -> dict[str, dict]:
        """``{product id: {title, price_msat}}`` in the shape the ARD side reads (cast.seller_file): the title and the price in the
        run's minor unit, which on the dollar run is cents (the ``price_msat`` name is the older run's, kept so the readers need
        no second shape)."""
        return {p["id"]: {"title": p["title"], "price_msat": p["price_cents"]} for p in self._products}

    def variant(self, ident: str) -> dict | None:
        """What a checkout line needs of the product or variant ``ident``: its id, title and unit price in cents; None if unknown."""
        found = self._find(ident) if isinstance(ident, str) else None
        if found is None:
            return None
        p, _ = found
        return {"id": ident, "product_id": p["id"], "title": p["title"], "price_cents": p["price_cents"]}

    def _find(self, ident: str) -> tuple[dict, str] | None:
        for p in self._products:
            if ident in (p["id"], self._variant_id(p)):
                return p, ident
        return None

    @staticmethod
    def _filters(cat: dict) -> tuple[dict, list, bool]:
        """The request's filters, checked: only ``categories`` and ``price`` (minor units) are known here, a filter this
        seller does not know is refused (not read as no filter), and a member that is present is never ``null``. A price
        filter is denominated in ``context.currency``; this seller prices in US dollars only, so a filter in another
        currency is ignored and says so (the spec lets a business ignore a filter it cannot convert, with a message).
        Returns the filters to apply, the messages, and whether the request gave any filter at all (an ignored one still
        counts as the search's input)."""
        filters = {} if "filters" not in cat else cat["filters"]
        if not isinstance(filters, dict) or set(filters) - FILTERS:
            raise CatalogError(f"filters is an object with only {', '.join(sorted(FILTERS))}")
        cats = filters.get("categories", [])
        if not isinstance(cats, list) or not all(isinstance(c, str) for c in cats):
            raise CatalogError("categories is a list of strings")
        price = filters.get("price", {})
        messages = []
        if not isinstance(price, dict) or set(price) - {"min", "max"} or any(type(v) is not int or v < 0 for v in price.values()):
            raise CatalogError("a price filter has whole-number min and max, in cents")
        context = cat.get("context", {})
        if not isinstance(context, dict):
            raise CatalogError("context is an object")
        currency = context.get("currency")
        if currency is not None and not (isinstance(currency, str) and re.fullmatch(r"[A-Z]{3}", currency)):
            raise CatalogError("context.currency is an ISO 4217 code")
        given = bool(filters)
        if price and currency not in (None, "USD"):
            messages.append({"type": "warning", "code": "filter_ignored", "content": f"the price filter is in {currency}; this seller prices in USD"})
            filters = {k: v for k, v in filters.items() if k != "price"}
        return filters, messages, given

    @staticmethod
    def _passes(p: dict, filters: dict) -> bool:
        price = filters.get("price") or {}
        if "min" in price and p["price_cents"] < price["min"] or "max" in price and p["price_cents"] > price["max"]:
            return False
        cats = filters.get("categories")
        return not cats or bool(set(cats) & set(p.get("keywords", [])[:1]))

    def search_catalog(self, arguments) -> dict:
        cat = self._request(arguments)
        query = cat.get("query")
        if "query" in cat and not isinstance(query, str):
            raise CatalogError("query is a string")
        filters, messages, given = self._filters(cat)
        if not query and not given:
            raise CatalogError("a search has a query or a filter")  # the spec: at least one recognised input
        page = {} if "pagination" not in cat else cat["pagination"]
        if not isinstance(page, dict) or set(page) - {"cursor", "limit"}:
            raise CatalogError("pagination is an object with cursor and limit")
        limit = page.get("limit", DEFAULT_PAGE)
        if type(limit) is not int or limit < 1:
            raise CatalogError("limit is a whole number above 0")
        limit = min(limit, MAX_RESULTS)
        cursor = page.get("cursor", "0")
        if not (isinstance(cursor, str) and re.fullmatch(r"[0-9]{1,9}", cursor)):
            raise CatalogError("cursor is an opaque string from a previous answer")
        start = int(cursor)
        words = re.findall(r"[a-z0-9]+", (query or "").lower())
        hits = [p for p in self._products
                if self._passes(p, filters)
                and (not words or all(w in " ".join([p["title"], p["description"], *p.get("keywords", [])]).lower() for w in words))]
        shown = hits[start:start + limit]
        more = start + limit < len(hits)
        out = {"ucp": self._envelope(CAP_SEARCH), "products": [self._product(p) for p in shown],
               "pagination": {"has_next_page": more, "total_count": len(hits), **({"cursor": str(start + limit)} if more else {})}}
        if messages:
            out["messages"] = messages
        return out

    def lookup_catalog(self, arguments) -> dict:
        cat = self._request(arguments)
        ids = cat.get("ids")
        if not isinstance(ids, list) or not ids or not all(isinstance(i, str) for i in ids):
            raise CatalogError("ids is a list of strings")
        if len(ids) > MAX_IDS:
            raise CatalogError(f"at most {MAX_IDS} ids")
        filters, messages, _ = self._filters(cat)
        products: dict[str, dict] = {}
        for ident in dict.fromkeys(ids):  # duplicates are deduplicated
            hit = self._find(ident)
            if hit is None:
                messages.append({"type": "info", "code": "not_found", "content": ident})
                continue
            p, matched = hit
            if not self._passes(p, filters):  # filters apply after the identifier resolves; the product drops out
                continue
            prod = products.setdefault(p["id"], self._product(p, matched))
            if prod["variants"][0]["inputs"][0]["id"] != matched:  # a product id and its variant id resolved to one variant
                prod["variants"][0]["inputs"].append({"id": matched, "match": "exact" if matched.endswith("-default") else "featured"})
        out = {"ucp": self._envelope(CAP_LOOKUP), "products": list(products.values())}
        if messages:
            out["messages"] = messages
        return out

    def get_product(self, arguments) -> dict:
        cat = self._request(arguments)
        ident = cat.get("id")
        if not isinstance(ident, str) or not ident:
            raise CatalogError("id is a product or variant id")
        filters, messages, _ = self._filters(cat)
        hit = self._find(ident)
        if hit is None or not self._passes(hit[0], filters):
            env = {**self._envelope(CAP_LOOKUP), "status": "error"}
            return {"ucp": env, "messages": [{"type": "error", "code": "not_found", "content": f"Product not found: {ident}",
                                              "severity": "unrecoverable"}]}
        out = {"ucp": self._envelope(CAP_LOOKUP), "product": self._product(hit[0])}
        if messages:
            out["messages"] = messages
        return out


def catalogs(path: Path = PRODUCTS) -> dict[str, Catalog]:
    return {name: Catalog(name, entry) for name, entry in load(path).items()}


@functools.cache
def demo_catalogs() -> dict[str, Catalog]:
    """The demo sellers' catalogs, read once: every endpoint a process builds (a hosted seller builds one per operation) shares them."""
    return catalogs()
