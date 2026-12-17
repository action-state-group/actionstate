# SPDX-License-Identifier: Apache-2.0
"""A seller's UCP checkout (``dev.ucp.shopping.checkout``, 2026-08-25) over its catalog, with our evidence link
(``org.agentactioncapsule.shopping.evidence_link``) and a SIMULATED payment: nothing here moves money, and every amount is
US dollars in cents (evidencebook#2011 part 2).

The five MCP tools are ``create_checkout``, ``get_checkout``, ``update_checkout``, ``complete_checkout`` and
``cancel_checkout``. A request the binding cannot take is JSON-RPC -32602 (:class:`CheckoutError`); a checkout that does not
exist, or a state that does not allow the call, is a UCP message with ``ucp.status: "error"`` (:func:`_error`).

Known gap, owned by part 4 (the linked record, evidencebook#2032): the evidence link's ``terms`` points at the seller's signed
commitment document as served (``digest`` is the SHA-256 of those octets), not yet at an AAC capsule sealing the terms, and
a demo seller on this computer serves over HTTP, where the extension's schema asks for HTTPS (UCP's HTTPS requirement is
open point 3.2 of the design note)."""
from __future__ import annotations

import copy
import json
import re
import secrets
import threading
import uuid
from typing import Callable

from ucp import ap2
from ucp import catalog as cat
from ucp.catalog import CatalogError

CAP_CHECKOUT = "dev.ucp.shopping.checkout"
CAP_AP2 = "dev.ucp.common.payment.ap2_mandate"
CAP_EVIDENCE = "org.agentactioncapsule.shopping.evidence_link"
EVIDENCE_VERSION = "2026-12-06"
HANDLER = "com.evidencebook.demo.simulated_payment"
HANDLER_ID = "simulated"
MAX_LINES = 20
MAX_QUANTITY = 1000
HEX64 = re.compile(r"[0-9a-f]{64}")
INCOMPLETE, READY, COMPLETED, CANCELED = "incomplete", "ready_for_complete", "completed", "canceled"


class CheckoutError(CatalogError):
    """A request the binding cannot take (JSON-RPC invalid params)."""


def capabilities(with_ap2: bool = False) -> dict:
    """The capabilities this module adds to a seller's profile (:func:`ucp.profile.business_profile`'s ``extra_capabilities``)."""
    v = cat.VERSION
    caps = {CAP_CHECKOUT: [{"version": v, "spec": f"https://ucp.dev/{v}/specification/shopping/checkout",
                            "schema": f"https://ucp.dev/{v}/schemas/shopping/checkout.json"}],
            CAP_EVIDENCE: [{"version": EVIDENCE_VERSION, "extends": CAP_CHECKOUT,
                            "spec": "https://github.com/action-state-group/agent-action-capsule/blob/main/docs/ucp-extension.md",
                            "schema": f"https://agentactioncapsule.org/ucp/{EVIDENCE_VERSION}/schemas/evidence_link.json"}]}
    if with_ap2:
        caps[CAP_AP2] = [{"version": v, "extends": CAP_CHECKOUT, "spec": f"https://ucp.dev/{v}/specification/payment/extensions/ap2-mandates",
                          "schema": f"https://ucp.dev/{v}/schemas/common/payment_ap2_mandate.json"}]
    return caps


def _error(code: str, content: str, severity: str = "unrecoverable") -> dict:
    return {"ucp": {"version": cat.VERSION, "status": "error"},
            "messages": [{"type": "error", "code": code, "content": content, "severity": severity}]}


def _meta(arguments) -> dict:
    if not isinstance(arguments, dict):
        raise CheckoutError("a request is a JSON object")
    meta = arguments.get("meta")
    agent = meta.get("ucp-agent") if isinstance(meta, dict) else None
    if not isinstance(agent, dict) or not isinstance(agent.get("profile"), str) or not agent["profile"]:
        raise CheckoutError("meta.ucp-agent.profile is required")
    return arguments


def _platform_keys(meta: dict) -> list[dict]:
    """The platform's signing keys the request carries in ``meta["ucp-agent"]["keys"]``: the demo's stand-in for fetching the
    platform's profile at its URL, which a seller on this computer does not do. They are checked and kept with the checkout, under the
    signer of the request that created it."""
    keys = meta["ucp-agent"].get("keys", [])
    if not isinstance(keys, list) or len(keys) > 2:
        raise CheckoutError("meta.ucp-agent.keys is a list of at most 2 keys")
    try:
        for k in keys:
            ap2.public_of(k)
    except ap2.Ap2Error as exc:
        raise CheckoutError(f"meta.ucp-agent.keys: {exc}") from None
    return [dict(k) for k in keys]


def _buyer_card(link) -> dict:
    """The buyer's card pointer of an evidence link, checked in the shape the extension's schema gives it."""
    if not isinstance(link, dict) or not isinstance(link.get("buyer_card"), dict):
        raise CheckoutError(f"{CAP_EVIDENCE} carries a buyer_card object")
    if set(link) != {"buyer_card"}:
        raise CheckoutError(f"{CAP_EVIDENCE} of a request carries only the buyer_card")
    card = link["buyer_card"]
    if set(card) != {"form", "digest_alg", "digest", "expected_pin", "uri"}:
        raise CheckoutError("buyer_card is exactly form, digest_alg, digest, expected_pin and uri")
    if (card.get("digest_alg") != "SHA-256" or not isinstance(card.get("form"), str) or not card["form"]
            or not isinstance(card.get("digest"), str) or not HEX64.fullmatch(card["digest"])
            or not isinstance(card.get("expected_pin"), str) or not HEX64.fullmatch(card["expected_pin"])
            or not isinstance(card.get("uri"), str) or not card["uri"]):
        raise CheckoutError("buyer_card needs form, digest_alg SHA-256, a 64-hex digest and expected_pin, and a uri")
    return dict(card)


def _instruments(pay) -> list[dict]:
    """The payment's instruments, every one well formed (``id``, ``handler_id`` and ``type`` strings, ``selected`` a boolean);
    ``[]`` for no payment at all. One malformed instrument refuses the request: it is not read around."""
    if pay is None:
        return []
    insts = pay.get("instruments") if isinstance(pay, dict) and set(pay) == {"instruments"} else None
    if not isinstance(insts, list) or len(insts) > 5:
        raise CheckoutError("payment is {instruments: [...]} with up to 5 instruments")
    for i in insts:
        if not (isinstance(i, dict) and all(isinstance(i.get(k), str) and i[k] for k in ("id", "handler_id", "type"))
                and isinstance(i.get("selected"), bool)):
            raise CheckoutError("an instrument has an id, a handler_id and a type (strings) and selected (true or false)")
    return insts


def _idempotency_key(a: dict) -> str:
    key = a["meta"].get("idempotency-key")
    try:
        if not isinstance(key, str) or str(uuid.UUID(key)) != key.lower():
            raise ValueError
    except ValueError:
        raise CheckoutError("meta.idempotency-key is required: a UUID") from None
    return key.lower()


class Store:
    """One seller's checkouts and orders, in memory (a demo seller restarts clean). ``terms`` is the seller's signed standing
    terms as the evidence link points to them (``type``, ``digest_alg``, ``digest``, ``uri`` and ``document_uri``), or a function
    that returns them (read when a checkout asks, so a seller whose terms are not signed yet is not stopped).

    A checkout belongs to the key that created it (``caller``, the signer of the request; None where requests are not signed):
    any other caller is told it does not exist. ``complete`` and ``cancel`` are idempotent per ``meta.idempotency-key``: the
    same key with the same request answers what it answered, the same key with another request is refused."""

    def __init__(self, catalog: cat.Catalog, terms: dict | Callable[[], dict | None] | None = None,
                 orders_url: str = "https://demo-seller.invalid/orders", signing: tuple | None = None,
                 require_mandate: bool = False):
        """``signing`` is the seller's AP2 key, ``(private key, kid)``: every answer then carries ``ap2.merchant_authorization``.
        ``require_mandate`` makes ``complete_checkout`` refuse an order without a checkout mandate that the platform's key signed
        over the checkout as presented."""
        self.catalog, self.terms, self.orders_url = catalog, terms, orders_url.rstrip("/")
        if require_mandate and signing is None:
            raise ValueError("a seller that requires a mandate needs its AP2 signing key")
        self.signing, self.require_mandate = signing, require_mandate
        self._placed_with: dict[str, str] = {}
        self._platform: dict[str, list[dict]] = {}
        self.merchant_jwk = ap2.jwk(signing[0].public_key(), signing[1]) if signing else None
        self._checkouts: dict[str, dict] = {}
        self._owners: dict[str, str | None] = {}
        self._orders: dict[str, dict] = {}
        self._idem: dict[tuple, tuple[str, dict]] = {}
        self._lock = threading.RLock()

    # -- building a checkout --------------------------------------------------------------------------------------

    def _lines(self, items) -> list[dict]:
        if not isinstance(items, list) or not items or len(items) > MAX_LINES:
            raise CheckoutError(f"line_items is a list of 1 to {MAX_LINES} lines")
        out = []
        for n, li in enumerate(items, 1):
            item = li.get("item") if isinstance(li, dict) else None
            ident = item.get("id") if isinstance(item, dict) else None
            qty = li.get("quantity") if isinstance(li, dict) else None
            if not isinstance(ident, str) or not cat.ID.fullmatch(ident):
                raise CheckoutError(f"line {n} names no item id")
            if isinstance(qty, bool) or not isinstance(qty, int) or not 1 <= qty <= MAX_QUANTITY:
                raise CheckoutError(f"line {n} quantity is an integer from 1 to {MAX_QUANTITY}")
            v = self.catalog.variant(ident)
            if v is None:
                raise CheckoutError(f"line {n}: {self.catalog.seller} has no item {ident!r}")
            sub = v["price_cents"] * qty
            out.append({"id": f"li_{n}", "item": {"id": ident, "title": v["title"], "price": v["price_cents"]}, "quantity": qty,
                        "totals": [{"type": "subtotal", "amount": sub}, {"type": "total", "amount": sub}]})
        return out

    @staticmethod
    def _totals(lines: list[dict]) -> list[dict]:
        sub = sum(li["totals"][0]["amount"] for li in lines)
        return [{"type": "subtotal", "amount": sub}, {"type": "total", "amount": sub}]

    def _view(self, c: dict, messages: list | None = None) -> dict:
        """The checkout as an answer: the stored record with the UCP envelope on it, a copy (taken under the lock, so an answer is
        one state of the checkout, never the stored dict), authorised by the seller's key when it has one."""
        caps = {CAP_CHECKOUT: [{"version": cat.VERSION}]}
        if CAP_EVIDENCE in c:
            caps[CAP_EVIDENCE] = [{"version": EVIDENCE_VERSION}]
        if self.signing:
            caps[CAP_AP2] = [{"version": cat.VERSION}]
        handler = {HANDLER: [{"id": HANDLER_ID, "version": cat.VERSION, "available_instruments": [{"type": "simulated"}]}]}
        out = {"ucp": {"version": cat.VERSION, "status": "success", "capabilities": caps, "payment_handlers": handler}}
        out.update(c)
        if messages:
            out["messages"] = messages
        out = copy.deepcopy(out)
        return ap2.merchant_authorize(out, *self.signing) if self.signing else out

    # -- the tools ------------------------------------------------------------------------------------------------

    def create_checkout(self, arguments, caller: str | None = None) -> dict:
        co = _meta(arguments).get("checkout")
        keys = _platform_keys(arguments["meta"])
        if not isinstance(co, dict):
            raise CheckoutError("create_checkout needs a checkout object")
        if "id" in co:
            raise CheckoutError("the checkout object of a request carries no id")
        if co.get("currency") != "USD":
            raise CheckoutError("this seller prices in USD; checkout.currency must be USD")
        lines = self._lines(co.get("line_items"))
        c = {"id": "chk_" + secrets.token_hex(6), "status": READY, "currency": "USD", "line_items": lines,
             "totals": self._totals(lines), "links": []}
        link = co.get(CAP_EVIDENCE)
        if link is not None:
            card = _buyer_card(link)
            terms = self.terms() if callable(self.terms) else self.terms
            if not terms:
                raise CheckoutError("this seller has no signed terms to link; send no evidence link")
            c[CAP_EVIDENCE] = {"deal_id": "deal-" + c["id"][4:], "terms": dict(terms), "buyer_card": card}
        with self._lock:
            self._checkouts[c["id"]] = c
            self._owners[c["id"]] = caller
            self._platform[c["id"]] = keys
            return self._view(c)

    def _find(self, arguments, caller):
        """(arguments, the caller's checkout or None); a checkout of another key is None."""
        a = _meta(arguments)
        ident = a.get("id")
        if not isinstance(ident, str) or not ident:
            raise CheckoutError("the request names a checkout id")
        c = self._checkouts.get(ident)
        return a, (c if c is not None and self._owners.get(ident) == caller else None)

    def get_checkout(self, arguments, caller: str | None = None) -> dict:
        with self._lock:
            _, c = self._find(arguments, caller)
            return _error("not_found", "no such checkout") if c is None else self._view(c)

    def update_checkout(self, arguments, caller: str | None = None) -> dict:
        with self._lock:
            a, c = self._find(arguments, caller)
            co = a.get("checkout")
            if not isinstance(co, dict):
                raise CheckoutError("update_checkout needs a checkout object")
            if "id" in co:
                raise CheckoutError("the checkout object of a request carries no id")
            if CAP_EVIDENCE in co:
                raise CheckoutError("the evidence link is set when the checkout is created, not updated")
            if "line_items" not in co or set(co) - {"line_items", "currency"}:
                raise CheckoutError("update_checkout carries line_items (and may carry currency)")
            if c is None:
                return _error("not_found", "no such checkout")
            if c["status"] in (COMPLETED, CANCELED):
                return _error("invalid_state", f"the checkout is {c['status']}")
            if "currency" in co and co["currency"] != "USD":
                raise CheckoutError("this seller prices in USD; checkout.currency must be USD")
            if "line_items" in co and CAP_EVIDENCE in c:
                # the link records this deal's terms and card for these lines: another purchase is another checkout, and the
                # buyer's check of the lines before it pays can never be overtaken by a change
                return _error("invalid_state", "a checkout linked to a deal is fixed; cancel it and create another", "recoverable")
            if "line_items" in co:
                c["line_items"] = self._lines(co["line_items"])
                c["totals"] = self._totals(c["line_items"])
            return self._view(c)

    def _once(self, tool: str, a: dict, caller, run: Callable[[], dict]) -> dict:
        """``run()`` once per (caller, tool, idempotency key): a retry gets the first answer, another request under the key is refused."""
        key = _idempotency_key(a)
        fp = json.dumps({k: v for k, v in a.items() if k != "meta"}, sort_keys=True, default=str)
        seen = self._idem.get((caller, tool, key))
        if seen is not None:
            if seen[0] != fp:
                return _error("idempotency_conflict", "this idempotency key was used for a different request", "recoverable")
            return copy.deepcopy(seen[1])
        got = run()
        self._idem[(caller, tool, key)] = (fp, copy.deepcopy(got))
        return got

    def complete_checkout(self, arguments, caller: str | None = None) -> dict:
        """Place the order with the simulated payment (the payment is in ``checkout.payment``, as the MCP binding has it)."""
        with self._lock:
            a, c = self._find(arguments, caller)
            co = a.get("checkout")
            if not isinstance(co, dict) or "id" in co or set(co) - {"payment", "ap2"}:
                raise CheckoutError("complete_checkout needs a checkout object that carries the payment, and no id")
            if "ap2" in co and not (isinstance(co["ap2"], dict) and set(co["ap2"]) == {"checkout_mandate"}):
                raise CheckoutError("checkout.ap2 is {checkout_mandate}")
            if not isinstance(co.get("payment"), dict):
                raise CheckoutError("complete_checkout carries the payment")
            _instruments(co["payment"])
            _idempotency_key(a)
            if c is None:
                return _error("not_found", "no such checkout")
            return self._once("complete", a, caller, lambda: self._complete(c, co))

    def _complete(self, c: dict, co: dict) -> dict:
        mandate = (co.get("ap2") or {}).get("checkout_mandate")
        if c["status"] == COMPLETED:
            # a new request on a placed order is answered only for the mandate that placed it (never as a read that skips the check)
            if self.require_mandate and mandate != self._placed_with.get(c["id"]):
                return _error("mandate_required" if mandate is None else "mandate_scope_mismatch",
                              "this checkout was placed on another mandate", "recoverable")
            return self._view(c)
        if c["status"] != READY:
            return _error("invalid_state", f"the checkout is {c['status']}")
        if self.require_mandate:
            try:
                ap2.verify_mandate(mandate, self._platform.get(c["id"], []), self._view(c), [self.merchant_jwk])
            except ap2.Ap2Error as exc:
                return _error(exc.code, f"this seller places an order only on a checkout mandate its platform signed: {exc}", "recoverable")
        chosen = [i for i in _instruments(co.get("payment")) if i["selected"]]
        if not (len(chosen) == 1 and chosen[0]["handler_id"] == HANDLER_ID and chosen[0]["type"] == "simulated"):
            return self._view(c, [{"type": "error", "code": "payment_required", "severity": "recoverable",
                                   "content": f"select one instrument of the {HANDLER_ID} handler (payment is simulated)"}])
        oid = "ord_" + secrets.token_hex(6)
        order = {"id": oid, "checkout_id": c["id"], "permalink_url": f"{self.orders_url}/{oid}"}
        self._orders[oid] = {**order, "total": c["totals"][-1]["amount"], "currency": "USD"}
        c["status"], c["order"] = COMPLETED, order
        if mandate is not None:
            self._placed_with[c["id"]] = mandate
        return self._view(c)

    def cancel_checkout(self, arguments, caller: str | None = None) -> dict:
        with self._lock:
            a, c = self._find(arguments, caller)
            _idempotency_key(a)
            if c is None:
                return _error("not_found", "no such checkout")
            return self._once("cancel", a, caller, lambda: self._cancel(c))

    def _cancel(self, c: dict) -> dict:
        if c["status"] == COMPLETED:
            return _error("invalid_state", "the checkout is completed")
        c["status"] = CANCELED
        return self._view(c)


def register_tools(server, store: Store, caller: Callable[[], str | None] = lambda: None) -> None:
    """Add the five checkout tools of ``store`` to an MCP server; ``caller()`` is the key that signed the request being served."""
    def answer(method, arguments):
        try:
            return method(arguments, caller())
        except (CatalogError, ValueError, TypeError, KeyError) as exc:
            from mcp.shared.exceptions import MCPError

            raise MCPError(code=-32602, message=str(exc)) from None

    @server.tool()
    def create_checkout(meta: dict, checkout: dict) -> dict:
        """Create a checkout session (UCP checkout)."""
        return answer(store.create_checkout, {"meta": meta, "checkout": checkout})

    @server.tool()
    def get_checkout(meta: dict, id: str) -> dict:
        """Get a checkout session."""
        return answer(store.get_checkout, {"meta": meta, "id": id})

    @server.tool()
    def update_checkout(meta: dict, id: str, checkout: dict) -> dict:
        """Update a checkout session."""
        return answer(store.update_checkout, {"meta": meta, "id": id, "checkout": checkout})

    @server.tool()
    def complete_checkout(meta: dict, id: str, checkout: dict) -> dict:
        """Place the order: ``checkout.payment`` holds the instruments (the payment is simulated)."""
        return answer(store.complete_checkout, {"meta": meta, "id": id, "checkout": checkout})

    @server.tool()
    def cancel_checkout(meta: dict, id: str) -> dict:
        """Cancel a checkout session."""
        return answer(store.cancel_checkout, {"meta": meta, "id": id})
