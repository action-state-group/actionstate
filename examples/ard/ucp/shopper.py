# SPDX-License-Identifier: Apache-2.0
"""The buyer's agent reading a seller's UCP profile and catalog.

``call(tool, arguments)`` is the transport: it returns the tool's ``structuredContent`` (what the MCP binding answers).
The agent searches by what the person asked for, and the price it shows is the seller's own variant price from the
catalog answer, never one it was told."""
from __future__ import annotations

import re
import uuid
from dataclasses import dataclass
from typing import Callable

from ucp import ap2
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


# -- checkout (evidencebook#2011 part 2) ----------------------------------------------------------------------------------

EVIDENCE = "org.agentactioncapsule.shopping.evidence_link"
HANDLER_ID = "simulated"


class NotApproved(Exception):
    """The person did not approve this purchase: no mandate is signed, and the checkout is cancelled."""


class CheckoutRefused(Exception):
    """The seller's checkout is not what the buyer agreed to; nothing was paid (the checkout is cancelled when it can be)."""


@dataclass(frozen=True)
class Purchase:
    seller: str
    checkout_id: str
    order_id: str
    total_cents: int
    deal_id: str
    terms_digest: str


def _total(c: dict) -> int:
    """The checkout's total in cents: exactly one ``subtotal`` and one ``total``, integers, and equal (the demo has no tax or fees)."""
    totals = c.get("totals")
    if not isinstance(totals, list) or not all(isinstance(t, dict) for t in totals):
        raise CheckoutRefused("the checkout states no totals")
    kinds = [t.get("type") for t in totals]
    if sorted(kinds) != ["subtotal", "total"]:
        raise CheckoutRefused("the checkout's totals are not exactly one subtotal and one total")
    amounts = {t["type"]: t.get("amount") for t in totals}
    if any(type(a) is not int or a <= 0 for a in amounts.values()):
        raise CheckoutRefused("the checkout's totals are not positive amounts in cents")
    if amounts["subtotal"] != amounts["total"]:
        raise CheckoutRefused("the checkout's total differs from its subtotal (no tax or fee was agreed)")
    return amounts["total"]


HEX64 = re.compile(r"[0-9a-f]{64}")


def _verify(c, offer: Offer, quantity: int, card: dict, agreed_total_cents: int, terms_digest: str) -> tuple[int, dict]:
    """What the buyer holds a checkout answer to, both when it opens and when it completes: it is a success, in US dollars, one
    line of the agreed item, quantity and unit price, the agreed total, and our card echoed as sent with the terms the buyer read."""
    if not isinstance(c, dict):
        raise CheckoutRefused("the seller's answer is not a checkout")
    if (c.get("ucp") or {}).get("status") != "success" or c.get("messages"):
        raise CheckoutRefused(f"the seller answered with an error or a message: {c.get('messages') or c.get('ucp')}")
    if c.get("currency") != "USD":
        raise CheckoutRefused(f"the checkout is in {c.get('currency')!r}, not US dollars")
    lines = c.get("line_items")
    if not (isinstance(lines, list) and len(lines) == 1 and isinstance(lines[0], dict) and isinstance(lines[0].get("item"), dict)):
        raise CheckoutRefused("the checkout does not have exactly one line")
    li = lines[0]
    if (li["item"].get("id") not in (offer.product_id, offer.variant_id) or type(li.get("quantity")) is not int
            or li["quantity"] != quantity or type(li["item"].get("price")) is not int or li["item"]["price"] != offer.amount_cents):
        raise CheckoutRefused("the checkout's line is not the item, quantity and unit price agreed")
    want = offer.amount_cents * quantity
    lt = li.get("totals")
    if not (isinstance(lt, list) and len(lt) == 2 and all(isinstance(t, dict) for t in lt)
            and [(t.get("type"), type(t.get("amount")) is int and t.get("amount")) for t in lt]
            == [("subtotal", want), ("total", want)]):
        raise CheckoutRefused("the line's own totals are not unit price times quantity, in whole cents")
    total = _total(c)
    if total != agreed_total_cents or total != offer.amount_cents * quantity:
        raise CheckoutRefused(f"the checkout total {total} differs from the agreed {agreed_total_cents} cents")
    link = c.get(EVIDENCE)
    if not isinstance(link, dict) or link.get("buyer_card") != card:
        raise CheckoutRefused("the seller did not echo our evidence card as sent")
    terms = link.get("terms")
    deal = link.get("deal_id")
    if not isinstance(deal, str) or not 0 < len(deal) <= 128 or not isinstance(terms, dict) or terms.get("digest_alg") != "SHA-256" \
            or not isinstance(terms.get("digest"), str) or not HEX64.fullmatch(terms["digest"]):
        raise CheckoutRefused("the evidence link names no deal id, or no SHA-256 terms digest")
    if terms["digest"] != terms_digest:
        raise CheckoutRefused("the terms the checkout links are not the signed terms the buyer read")
    return total, link


@dataclass(frozen=True)
class Platform:
    """The buyer's agent platform signing key for AP2 mandates (demo: made per run; its public key rides in ``meta``)."""
    key: object
    kid: str

    @property
    def jwk(self) -> dict:
        return ap2.jwk(self.key.public_key(), self.kid)


def buy(call: Call, offer: Offer, quantity: int, card: dict, agreed_total_cents: int, terms_digest: str,
        platform: Platform | None = None, merchant_keys: list[dict] | None = None, approved: bool = False) -> Purchase:
    """Create the seller's checkout for ``quantity`` of ``offer`` carrying our evidence link (``card``: the buyer's card
    pointer), check what the seller answers against what was agreed (:func:`_verify`), and only then place the order (payment is
    simulated). ``terms_digest`` is the digest of the signed terms the buyer read through ARD.

    Refused, with the checkout cancelled when it can be, whenever the seller's answer differs from the agreement, before the order
    and again on the completed checkout (its id, order and total)."""
    if platform is not None and not merchant_keys:
        raise CheckoutRefused("an AP2 purchase needs the seller's published keys")
    meta = _meta()
    if platform is not None:
        meta["ucp-agent"]["keys"] = [platform.jwk]
    c = call("create_checkout", {"meta": meta, "checkout": {
        "currency": "USD", "line_items": [{"item": {"id": offer.product_id}, "quantity": quantity}], EVIDENCE: {"buyer_card": dict(card)}}})
    cid = c.get("id") if isinstance(c, dict) else None
    try:
        if not isinstance(cid, str) or c.get("status") != "ready_for_complete":
            raise CheckoutRefused(f"{offer.seller} did not open a checkout ready to complete")
        total, link = _verify(c, offer, quantity, card, agreed_total_cents, terms_digest)
        pay = {"payment": {"instruments": [{"id": "instr_1", "handler_id": HANDLER_ID, "type": "simulated", "selected": True}]}}
        if platform is not None:
            try:
                ap2.verify_merchant_authorization(c, merchant_keys)
            except ap2.Ap2Error as exc:
                raise CheckoutRefused(f"the seller's authorisation of this checkout does not verify: {exc}") from None
            if approved is not True:  # a mandate is the person's approval in a signature: none is made without it
                raise NotApproved("the purchase was not approved")
            pay["ap2"] = {"checkout_mandate": ap2.sign_mandate(c, platform.key, platform.kid)}
        done = call("complete_checkout", {"meta": {**meta, "idempotency-key": str(uuid.uuid4())}, "id": cid, "checkout": pay})
        order = done.get("order") if isinstance(done, dict) else None
        if not isinstance(done, dict) or done.get("id") != cid or done.get("status") != "completed" or not isinstance(order, dict) \
                or not isinstance(order.get("id"), str) or order.get("checkout_id") != cid:
            raise CheckoutRefused("the order was not placed for this checkout")
        done_total, done_link = _verify(done, offer, quantity, card, agreed_total_cents, terms_digest)
        if platform is not None:
            try:
                ap2.verify_merchant_authorization(done, merchant_keys)
            except ap2.Ap2Error as exc:
                raise CheckoutRefused(f"the seller's authorisation of the completed checkout does not verify: {exc}") from None
        if done_link != link:
            raise CheckoutRefused("the completed checkout's evidence link is not the one the buyer checked")
        return Purchase(offer.seller, cid, order["id"], done_total, link["deal_id"], link["terms"]["digest"])
    except (CheckoutRefused, NotApproved, KeyError, TypeError, AttributeError, ValueError) as exc:
        if isinstance(cid, str):
            try:
                call("cancel_checkout", {"meta": {**meta, "idempotency-key": str(uuid.uuid4())}, "id": cid})
            except Exception:  # noqa: BLE001 - the refusal is what is reported; a cancel that fails changes nothing paid
                pass
        if isinstance(exc, (CheckoutRefused, NotApproved)):
            raise
        raise CheckoutRefused(f"the seller's answer is not a checkout the buyer can read: {exc!r}") from None
