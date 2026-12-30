# SPDX-License-Identifier: Apache-2.0
"""A seller's UCP checkout (``dev.ucp.shopping.checkout``, 2026-08-25) over its catalog, with our evidence link
(``org.agentactioncapsule.shopping.evidence_link``) and a SIMULATED payment: nothing here moves money, and every amount is
US dollars in cents (evidencebook#2011 part 2).

The five MCP tools are ``create_checkout``, ``get_checkout``, ``update_checkout``, ``complete_checkout`` and
``cancel_checkout``. A request the binding cannot take is JSON-RPC -32602 (:class:`CheckoutError`); a checkout that does not
exist, or a state that does not allow the call, is a UCP message with ``ucp.status: "error"`` (:func:`_error`).

The evidence link's ``terms`` names a ``commerce.terms`` capsule over the seller's signed commitment document
(:mod:`ucp.capsules`). A demo seller on this computer serves over HTTP, so the ``https`` URIs the links carry name records
and are not pages (UCP's HTTPS requirement is open point 3.2 of the design note)."""
from __future__ import annotations

import contextlib
import copy
import datetime
import fcntl
import json
import os
import re
import secrets
import sys
import threading
import uuid
from pathlib import Path
from typing import Callable

from ucp import ap2
from ucp import capsules
from ucp import catalog as cat
from ucp import signed as sig
from ucp.catalog import CatalogError

CAP_CHECKOUT = "dev.ucp.shopping.checkout"
CAP_ORDER = "dev.ucp.shopping.order"
CAP_AP2 = "dev.ucp.common.payment.ap2_mandate"
CAP_DISCOUNT = "dev.ucp.shopping.discount"
CAP_EVIDENCE = "org.agentactioncapsule.shopping.evidence_link"
CARD_FORM, EVIDENCE_VERSION = capsules.CARD_FORM, capsules.EVIDENCE_VERSION
TERMS_NAME = "terms-standing"  # the record name of a seller's standing terms capsule
HANDLER = "com.evidencebook.demo.simulated_payment"
HANDLER_ID = "simulated"
MAX_LINES = 20
MAX_QUANTITY = 1000
HEX64 = re.compile(r"[0-9a-f]{64}")
RECORDS = "/records"  # where a seller serves an order record, through its ard_get
DEAL_ID = re.compile(r"deal-[0-9a-f]{12,32}")  # a deal id: the checkout's own (12 hex) or the offer stage's (16 hex)
INCOMPLETE, READY, COMPLETED, CANCELED = "incomplete", "ready_for_complete", "completed", "canceled"


def order_id(prefix: str) -> str:
    """A new order number of letters only: seven digits in a row read as a phone number, which a deal record may not carry
    (evidencebook#4158). They are hex letters: the delivery record's address, made from it, is read as 12 hex characters."""
    return prefix + "".join(secrets.choice("abcdef") for _ in range(12))


class CheckoutError(CatalogError):
    """A request the binding cannot take (JSON-RPC invalid params)."""


def codes_path(home, seller: str) -> Path:
    """Where a seller's agreed-price codes are kept: the seller's window (:mod:`seller_b`) issues one when it agrees a counter-offer,
    and the endpoint's checkout store, in the stage process, takes it, so the codes are a file in the seller's home."""
    return Path(home).expanduser() / f".ucp-codes-{seller}.json"


class CodeBook:
    """The agreed-price codes of one seller: ``code -> grant`` (:meth:`Store.issue_code`), in memory, or in a JSON file two processes
    share (``path``): every read-and-change holds an exclusive lock on the file, so a code is issued once and spent once."""

    def __init__(self, path: Path | None = None):
        self.path, self._mem, self._lock = Path(path) if path else None, {}, threading.RLock()

    @contextlib.contextmanager
    def edit(self):
        """The grants as a dict to read and change; what it holds when the block ends is kept."""
        with self._lock:
            if self.path is None:
                yield self._mem
                return
            fd = os.open(f"{self.path}.lock", os.O_RDWR | os.O_CREAT, 0o600)  # the lock outlives each replacement of the book
            with os.fdopen(fd, "r+") as lock:
                fcntl.flock(lock, fcntl.LOCK_EX)
                try:
                    data = json.loads(Path(self.path).read_text() or "{}")
                except FileNotFoundError:
                    data = {}
                yield data
                tmp = f"{self.path}.tmp"
                with os.fdopen(os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:  # whole, then renamed
                    f.write(json.dumps(data, sort_keys=True))
                    f.flush()
                    os.fsync(f.fileno())
                os.replace(tmp, self.path)


def issue_code(book: CodeBook, catalog: cat.Catalog, caller: str | None, item: str, quantity: int, agreed_cents: int,
               deal_id: str) -> str:
    """The code that carries a price agreed in a negotiation: the seller issues it when it agrees to a counter-offer, and the
    buyer submits it to ``create_checkout`` (UCP's discount extension: ``checkout.discounts.codes``). It is bound to the key that
    will use it (``caller``, the signer of the checkout request), the item, the quantity, the agreed total in cents (at most the
    list total) and the deal id the seller assigns the checkout when the code is applied; it works for ONE checkout, once."""
    v = catalog.variant(item) if isinstance(item, str) else None
    if v is None:
        raise CheckoutError(f"{catalog.seller} has no item {item!r}")
    if type(quantity) is not int or not 1 <= quantity <= MAX_QUANTITY:
        raise CheckoutError(f"the quantity is an integer from 1 to {MAX_QUANTITY}")
    if type(agreed_cents) is not int or not 0 < agreed_cents <= v["price_cents"] * quantity:
        raise CheckoutError("the agreed total is a whole number of cents above 0 and at most the list total")
    if not isinstance(deal_id, str) or not DEAL_ID.fullmatch(deal_id):
        raise CheckoutError("the deal id is deal- and 12 to 32 lower-case hex digits")
    with book.edit() as grants:
        for old, g in grants.items():
            if g["deal_id"] == deal_id:
                if g["checkout"] is None and (g["caller"], g["item"], g["quantity"], g["agreed"]) == (caller, v["product_id"], quantity, agreed_cents):
                    return old  # a retry after an agreement that failed to go out: the same unused code
                raise CheckoutError("this deal already has a code or a checkout")
        code = "AGREED-" + secrets.token_hex(8).upper()
        grants[code] = {"caller": caller, "item": v["product_id"], "quantity": quantity, "agreed": agreed_cents,
                        "deal_id": deal_id, "checkout": None}
        return code


def capabilities(with_ap2: bool = False, config: dict | None = None) -> dict:
    """The capabilities this module adds to a seller's profile (:func:`ucp.profile.business_profile`'s ``extra_capabilities``).
    ``config`` is the evidence link's own (:meth:`Store.profile_config`)."""
    v = cat.VERSION
    caps = {CAP_CHECKOUT: [{"version": v, "spec": f"https://ucp.dev/{v}/specification/shopping/checkout",
                            "schema": f"https://ucp.dev/{v}/schemas/shopping/checkout.json"}],
            CAP_ORDER: [{"version": v, "spec": f"https://ucp.dev/{v}/specification/shopping/order",
                         "schema": f"https://ucp.dev/{v}/schemas/shopping/order.json"}],
            CAP_EVIDENCE: [{"version": EVIDENCE_VERSION, "extends": [CAP_CHECKOUT, CAP_ORDER],
                            "spec": "https://github.com/action-state-group/agent-action-capsule/blob/main/docs/interop/ucp-extension.md",
                            "schema": f"https://agentactioncapsule.org/ucp/{EVIDENCE_VERSION}/schemas/evidence_link.json"}]}
    if config is not None:
        caps[CAP_EVIDENCE][0]["config"] = config
    caps[CAP_DISCOUNT] = [{"version": v, "extends": CAP_CHECKOUT, "spec": f"https://ucp.dev/{v}/specification/shopping/discount",
                           "schema": f"https://ucp.dev/{v}/schemas/shopping/discount.json"}]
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
    """One seller's checkouts, orders and records, in memory (a demo seller restarts clean). ``terms`` is the seller's signed
    commitment document as served (its octets), or a function that returns them (read when a checkout asks, so a seller whose
    terms are not signed yet is not stopped); the store seals the standing ``commerce.terms`` capsule over it.

    A checkout belongs to the key that created it (``caller``, the signer of the request; None where requests are not signed):
    any other caller is told it does not exist. ``complete`` and ``cancel`` are idempotent per ``meta.idempotency-key``: the
    same key with the same request answers what it answered, the same key with another request is refused."""

    def __init__(self, catalog: cat.Catalog, terms: bytes | Callable[[], bytes | None] | None = None,
                 orders_url: str = "https://demo-seller.invalid/orders", signing: tuple | None = None,
                 require_mandate: bool = False, on_order: Callable[[dict], None] | None = None, codes: CodeBook | None = None,
                 deliveries: Path | None = None, origin: str | Callable[[], str] = "https://demo-seller.invalid",
                 records: capsules.Signer | None = None, signed: Callable[[], dict | None] = lambda: None,
                 signatures: Path | None = None):
        """``signed`` answers the verified signature of the request being served (:func:`ucp.signed.kept`), None where it has
        none; with ``signatures``, a directory, each placed order's requests are kept there as ``<order id>.json``.

        ``origin`` is the seller's public origin, under which the links name the records (``https``); ``records`` seals them.

        ``on_order(note)`` is called once for each order this store places (never for a refused, cancelled or repeated request),
        with ``order_id``, ``deal_id`` (None without an evidence link), ``lines`` (``[title, quantity]`` pairs) and ``total`` in
        cents; it must not raise: the order stands whatever the notice does. ``signing`` is the seller's AP2 key, ``(private key, kid)``: every answer then carries ``ap2.merchant_authorization``.
        ``require_mandate`` makes ``complete_checkout`` refuse an order without a checkout mandate that the platform's key signed
        over the checkout as presented."""
        self.catalog, self.terms, self.orders_url = catalog, terms, orders_url.rstrip("/")
        if require_mandate and signing is None:
            raise ValueError("a seller that requires a mandate needs its AP2 signing key")
        self.signing, self.require_mandate, self.on_order = signing, require_mandate, on_order
        self._deliveries_path = deliveries
        self._delivered: dict[str, str] = {}  # order id -> when, for a store with no deliveries file
        self._placed_with: dict[str, str] = {}
        self._completed: dict[str, dict] = {}  # checkout id -> the completion's answer, as the deal capsule commits to it
        self.origin, self.records = origin, records or capsules.Signer(catalog.seller, f"{catalog.seller}-records")
        self._served: dict[str, tuple[str, str]] = {}  # record name -> (its deal id, the JSON text as served)
        self._terms_capsules: dict[str, dict] = {}  # capsule id -> the standing terms capsule
        self._terms_sealed: tuple[bytes, dict] | None = None
        self._deals: dict[str, tuple[str, dict]] = {}  # order id -> (deal id, its deal capsule)
        self._entries: dict[str, dict] = {}  # order id -> the delivery entry's link
        self._checkout_of_deal: dict[str, str] = {}  # deal id -> the checkout that carries it
        self._codes = codes or CodeBook()  # an agreed price's single-use codes (:func:`issue_code`)
        self._platform: dict[str, list[dict]] = {}
        self.merchant_jwk = ap2.jwk(signing[0].public_key(), signing[1]) if signing else None
        self._checkouts: dict[str, dict] = {}
        self._owners: dict[str, str | None] = {}
        self._orders: dict[str, dict] = {}
        self._idem: dict[tuple, tuple[str, dict]] = {}
        self._signed, self._signatures = signed, signatures
        self._asked: dict[str, dict] = {}  # checkout id -> what is kept of its last create or update request
        self._lock = threading.RLock()

    # -- the seller's records --------------------------------------------------------------------------------------

    def _record_uri(self, name: str) -> str:
        origin = self.origin() if callable(self.origin) else self.origin
        return f"{origin}{RECORDS}/{name}.json"

    def _terms_link(self) -> dict | None:
        """The link to the standing terms capsule over the commitment document as it is now, or None without one."""
        octets = self.terms() if callable(self.terms) else self.terms
        if not octets:
            return None
        with self._lock:
            if self._terms_sealed is None or self._terms_sealed[0] != octets:
                capsule = self.records.terms(json.loads(octets))
                self._terms_sealed = (octets, capsule)
                self._terms_capsules[capsule["capsule_id"]] = capsule
            capsule = self._terms_sealed[1]
        uri = self._record_uri(TERMS_NAME)
        return {**capsules.link(capsule, uri),
                "document_uri": uri[:-len(f"{RECORDS}/{TERMS_NAME}.json")] + f"/commitments/{self.catalog.seller}.json"}

    def profile_config(self) -> dict | None:
        """The evidence link's config in the seller's profile; None while the seller has no signed terms."""
        terms = self._terms_link()
        return None if terms is None else {"record_kids": [self.records.kid], "card_forms": [CARD_FORM], "sealed_terms": terms}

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
        if "discounts" in c:
            caps[CAP_DISCOUNT] = [{"version": cat.VERSION, "extends": CAP_CHECKOUT}]
        if self.signing:
            caps[CAP_AP2] = [{"version": cat.VERSION}]
        handler = {HANDLER: [{"id": HANDLER_ID, "version": cat.VERSION, "available_instruments": [{"type": "simulated"}]}]}
        out = {"ucp": {"version": cat.VERSION, "status": "success", "capabilities": caps, "payment_handlers": handler}}
        out.update(c)
        if messages:
            out["messages"] = messages
        out = copy.deepcopy(out)
        return ap2.merchant_authorize(out, *self.signing) if self.signing else out

    # -- an agreed price: a single-use code (design note 3.1, evidencebook#2030) ----------------------------------------

    def issue_code(self, caller: str | None, item: str, quantity: int, agreed_cents: int, deal_id: str) -> str:
        """:func:`issue_code` into this store's code book."""
        with self._lock:
            if deal_id in self._checkout_of_deal:
                raise CheckoutError("this deal already has a code or a checkout")
            return issue_code(self._codes, self.catalog, caller, item, quantity, agreed_cents, deal_id)

    def _apply_code(self, code, caller, lines: list[dict], link, cid: str) -> tuple[dict | None, list[dict]]:
        """(the code's grant, the messages) for a checkout request that submitted ``code``, spending it on checkout ``cid``: the grant
        is None, with a UCP message saying why, when the code does not apply (the checkout is then priced at the list, which the
        buyer refuses). The check and the spending are one change of the code book."""
        def no(why: str, content: str) -> tuple[None, list[dict]]:
            return None, [{"type": "warning", "code": why, "content": content, "severity": "recoverable"}]
        with self._codes.edit() as grants:
            g = grants.get(code) if isinstance(code, str) else None
            if g is None:
                return no("discount_code_invalid", "this code is not one this seller issued")
            if g["checkout"] is not None:
                return no("discount_code_used", "this code was used for a checkout already")
            if link is None:
                return no("discount_code_not_applicable", "an agreed price applies to a checkout that carries the evidence link")
            if g["caller"] != caller or len(lines) != 1 or lines[0]["quantity"] != g["quantity"] \
                    or self.catalog.variant(lines[0]["item"]["id"])["product_id"] != g["item"]:
                return no("discount_code_not_applicable", "this code is for another buyer, item or quantity")
            g["checkout"] = cid
            return dict(g), []

    # -- the tools ------------------------------------------------------------------------------------------------

    def create_checkout(self, arguments, caller: str | None = None) -> dict:
        """A checkout for the request's lines. With ``meta.idempotency-key`` a retry gets the first answer (and the code it spent)."""
        a = _meta(arguments)
        with self._lock:  # a retry racing the first request waits for it, so one key spends one code and opens one checkout
            if "idempotency-key" in a["meta"]:
                _idempotency_key(a)
                return self._once("create", a, caller, lambda: self._create(arguments, caller), a["meta"].get("ucp-agent"))
            return self._create(arguments, caller)

    def _create(self, arguments, caller: str | None = None) -> dict:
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
        disc = co.get("discounts")
        if disc is not None and not (isinstance(disc, dict) and set(disc) == {"codes"} and isinstance(disc["codes"], list)
                                     and len(disc["codes"]) == 1 and isinstance(disc["codes"][0], str)):
            raise CheckoutError("checkout.discounts is {codes: [one code]}")
        # a platform with no card sends no member (an empty one is not a request the extension allows); it asks for the
        # records by naming the capability in its ``meta``, the demo's stand-in for its profile's own list
        named = arguments["meta"]["ucp-agent"].get("capabilities", [])
        if not (isinstance(named, list) and all(isinstance(n, str) for n in named)):
            raise CheckoutError("meta.ucp-agent.capabilities is a list of names")
        if link is not None or CAP_EVIDENCE in named:
            card = None if link is None else _buyer_card(link)
            terms = self._terms_link()
            if not terms:
                raise CheckoutError("this seller has no signed terms to link; send no evidence link")
            c[CAP_EVIDENCE] = {"deal_id": "deal-" + c["id"][4:], "terms": dict(terms), **({} if card is None else {"buyer_card": card})}
        with self._lock:
            messages: list[dict] = []
            if disc is not None:
                code = disc["codes"][0]
                grant, messages = self._apply_code(code, caller, lines, c.get(CAP_EVIDENCE), c["id"])
                c["discounts"] = {"codes": [code]}
                if grant is not None:
                    c[CAP_EVIDENCE]["deal_id"] = grant["deal_id"]  # assigned when the code is applied: the deal's own id
                    cut = lines[0]["totals"][-1]["amount"] - grant["agreed"]
                    c["totals"] = [{"type": "subtotal", "amount": lines[0]["totals"][-1]["amount"]}]
                    if cut:
                        c["totals"].append({"type": "discount", "display_text": "Agreed price", "amount": -cut})
                    c["totals"].append({"type": "total", "amount": grant["agreed"]})
                    c["discounts"]["applied"] = [{"code": code, "title": "Agreed price", "amount": cut}]
            self._checkouts[c["id"]] = c
            self._owners[c["id"]] = caller
            self._platform[c["id"]] = keys
            self._asked[c["id"]] = sig.kept("create_checkout", self._signed())
            if CAP_EVIDENCE in c:
                self._checkout_of_deal[c[CAP_EVIDENCE]["deal_id"]] = c["id"]
            return self._view(c, messages)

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
            if c is None:
                return _error("not_found", "no such checkout")
            return self._answer(c)

    def _answer(self, c: dict) -> dict:
        """``c`` as an answer now: for a completed one, the answer that placed its order, signature included, which its deal
        capsule commits to (an ES256 signature made again would differ)."""
        done = self._completed.get(c["id"])
        return copy.deepcopy(done) if done is not None else self._view(c)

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
                self._asked[c["id"]] = sig.kept("update_checkout", self._signed())
            return self._view(c)

    def _once(self, tool: str, a: dict, caller, run: Callable[[], dict], agent=None) -> dict:
        """``run()`` once per (caller, tool, idempotency key): a retry gets the first answer, another request under the key is refused.
        ``agent`` is the part of ``meta`` the request is also held to (``create_checkout``: the platform's profile and keys)."""
        key = _idempotency_key(a)
        fp = json.dumps({**{k: v for k, v in a.items() if k != "meta"}, "agent": agent}, sort_keys=True, default=str)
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
            return self._answer(c)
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
        token = (chosen[0].get("credential") or {}).get("token") if isinstance(chosen[0].get("credential"), dict) else None
        if self.require_mandate:  # the simulated payment handler's own check: the second mandate, bound to the first
            try:
                ap2.verify_payment_mandate(token, self._platform.get(c["id"], []), self._view(c), mandate, chosen[0]["id"])
            except ap2.Ap2Error as exc:
                return _error(exc.code, f"this seller's payment handler moves money only on a payment mandate its platform signed: {exc}",
                              "recoverable")
        oid = order_id("ord_")
        order = {"id": oid, "checkout_id": c["id"], "permalink_url": f"{self.orders_url}/{oid}"}
        self._orders[oid] = {**order, "total": c["totals"][-1]["amount"], "currency": "USD"}
        c["status"], c["order"] = COMPLETED, order
        done = self._view(c)  # the answer itself is what the deal capsule commits to
        if CAP_EVIDENCE in c:
            self._seal_deal(c, order, done, mandate if isinstance(mandate, str) else None)
        self._completed[c["id"]] = copy.deepcopy(done)
        if self._signatures is not None:
            self._keep_signatures(oid, [self._asked[c["id"]], sig.kept("complete_checkout", self._signed())])
        if mandate is not None:
            self._placed_with[c["id"]] = mandate
        if self.on_order is not None:
            self.on_order({"order_id": oid, "deal_id": (c.get(CAP_EVIDENCE) or {}).get("deal_id"),
                           "lines": [[li["item"]["title"], li["quantity"]] for li in c["line_items"]],
                           "total": c["totals"][-1]["amount"],
                           # a seller-issued agreed-price code was applied: the seller agreed the deal this order is on (what
                           # the seller's line says of its History card rests on this, not on a count the card may not show yet)
                           "agreed": bool((c.get("discounts") or {}).get("applied"))})
        return done

    def _keep_signatures(self, oid: str, requests: list[dict]) -> None:
        """Write the order's kept requests, whole. The order stands if the file cannot be written; the seller is told."""
        try:
            self._signatures.mkdir(mode=0o700, parents=True, exist_ok=True)
            path = self._signatures / f"{oid}.json"
            fd = os.open(path.with_suffix(".tmp"), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
            with os.fdopen(fd, "w") as f:
                json.dump({"order_id": oid, "requests": requests}, f, indent=2, sort_keys=True)
            os.replace(path.with_suffix(".tmp"), path)
        except OSError as exc:
            print(f"order {oid}: its signatures were not kept: {exc}", file=sys.stderr)

    # -- the order and its records (part 4) --------------------------------------------------------------------------

    def _serve(self, name: str, deal_id: str, value: dict) -> None:
        self._served[name] = (deal_id, json.dumps(value, sort_keys=True, indent=2))

    def _seal_deal(self, c: dict, order: dict, done: dict, mandate: str | None) -> None:
        """Seal the deal's capsule, and keep which checkout and order the deal is (``<deal id>-ids``, for :mod:`ucp.show`)."""
        deal_id, terms = c[CAP_EVIDENCE]["deal_id"], self._terms_capsules[c[CAP_EVIDENCE]["terms"]["digest"]]
        capsule = self.records.deal(deal_id, done, terms, mandate)
        self._serve(deal_id, deal_id, capsule)
        self._serve(f"{deal_id}-ids", deal_id, {"deal_id": deal_id, "checkout_id": c["id"], "order_id": order["id"]})
        self._deals[order["id"]] = (deal_id, capsule)

    def record_text(self, name: str, caller: str | None = None) -> str | None:
        """A record as served at ``/records/<name>.json``: the standing terms to anyone; a deal's to the key that opened its
        checkout only."""
        with self._lock:
            if name == TERMS_NAME:
                return json.dumps(self._terms_sealed[1], sort_keys=True, indent=2) if self._terms_link() else None
            deal_id, text = self._served.get(name, (None, None))
            cid = self._checkout_of_deal.get(deal_id)
            if cid is None or self._owners.get(cid, object()) != caller:
                return None
            return text

    def get_order(self, arguments, caller: str | None = None) -> dict:
        """The order (UCP order, 2026-08-25) with our evidence link: the deal id, the deal capsule and, once delivered, the
        delivery's entry capsule."""
        a = _meta(arguments)
        ident = a.get("id")
        if not isinstance(ident, str) or not ident:
            raise CheckoutError("the request names an order id")
        with self._lock:
            known = self._orders.get(ident)
            c = self._checkouts.get(known["checkout_id"]) if known else None
            if c is None or self._owners.get(c["id"]) != caller:
                return _error("not_found", "no such order")
            order = {"ucp": {"version": cat.VERSION, "status": "success", "capabilities": {CAP_ORDER: [{"version": cat.VERSION}]}},
                     "id": ident, "checkout_id": c["id"], "permalink_url": known["permalink_url"], "currency": "USD",
                     "line_items": [{"id": li["id"], "item": copy.deepcopy(li["item"]),
                                     "quantity": {"original": li["quantity"], "total": li["quantity"], "fulfilled": 0},
                                     "totals": copy.deepcopy(li["totals"]), "status": "processing"} for li in c["line_items"]],
                     "fulfillment": {}, "totals": copy.deepcopy(c["totals"])}
            at = (read_deliveries(self._deliveries_path) if self._deliveries_path is not None else self._delivered).get(ident)
            if at is not None:  # the seller delivered (simulated): every line fulfilled, one append-only delivered event
                for line in order["line_items"]:
                    line["quantity"]["fulfilled"], line["status"] = line["quantity"]["total"], "fulfilled"
                order["fulfillment"] = {"events": [{"id": "evt_" + ident.removeprefix("ord_"), "occurred_at": at, "type": "delivered",
                                                    "line_items": [{"id": line["id"], "quantity": line["quantity"]["total"]}
                                                                   for line in order["line_items"]],
                                                    "tracking_number": "DEMO-" + ident.removeprefix("ord_"), "carrier": "Demo Courier",
                                                    "description": "Delivered (simulated: nothing was shipped)"}]}
            if ident in self._deals:
                deal_id, deal = self._deals[ident]
                order["ucp"]["capabilities"][CAP_EVIDENCE] = [{"version": EVIDENCE_VERSION}]
                order[CAP_EVIDENCE] = {"deal_id": deal_id, "deal": capsules.link(deal, self._record_uri(deal_id))}
                for event in order["fulfillment"].get("events", []):
                    if ident not in self._entries:  # sealed once, over the event as first shown
                        name = f"{deal_id}-{event['id']}"
                        entry = self.records.entry(deal_id, event, deal)
                        self._serve(name, deal_id, entry)
                        self._entries[ident] = {"target": {"kind": "fulfillment_event", "id": event["id"]},
                                                "record": capsules.link(entry, self._record_uri(name))}
                    order[CAP_EVIDENCE]["records"] = [copy.deepcopy(self._entries[ident])]
            return order

    def deliver(self, order_id: str, at: str | None = None) -> bool:
        """The seller delivers ``order_id`` (SIMULATED), once; False for an order this store did not place or one already delivered."""
        with self._lock:
            if order_id not in self._orders:
                return False
            if self._deliveries_path is not None:
                if order_id in read_deliveries(self._deliveries_path):
                    return False
                note_delivery(self._deliveries_path, order_id, at)
            elif order_id in self._delivered:
                return False
            else:
                self._delivered[order_id] = at or datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
            return True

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
    """Add the five checkout tools and ``get_order`` of ``store`` to an MCP server; ``caller()`` is the key that signed the request being served."""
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
    def get_order(meta: dict, id: str) -> dict:
        """Get an order placed through complete_checkout, with its evidence link."""
        return answer(store.get_order, {"meta": meta, "id": id})

    @server.tool()
    def cancel_checkout(meta: dict, id: str) -> dict:
        """Cancel a checkout session."""
        return answer(store.cancel_checkout, {"meta": meta, "id": id})


# -- what the seller's owner is told (evidencebook#2108) -------------------------------------------------------------

def signatures_path(home, seller: str) -> Path:
    """Where a seller keeps the signatures of the requests that placed its orders (:mod:`ucp.signed`)."""
    return Path(home).expanduser() / f".ucp-signatures-{seller}"


def orders_path(home, seller: str) -> Path:
    """Where a seller's placed orders are noted, one JSON line each. The endpoint runs in the stage process and the
    seller's window in another, and the window can be closed and reopened, so the notice is a file in the seller's home."""
    return Path(home).expanduser() / f".ucp-orders-{seller}.jsonl"


def note_order(path: Path, note: dict) -> None:
    """Append one order's notice, whole, so a reader never sees half a line."""
    data = (json.dumps(note, sort_keys=True) + "\n").encode()
    fd = os.open(path, os.O_WRONLY | os.O_APPEND | os.O_CREAT, 0o600)
    with os.fdopen(fd, "ab") as f:  # a buffered file writes all of data, where one os.write may stop short
        f.write(data)
        f.flush()
        os.fsync(f.fileno())


def deliveries_path(home, seller: str) -> Path:
    """Where the seller's window notes the orders it shipped, one JSON line each (the window and the endpoint are two processes)."""
    return Path(home).expanduser() / f".ucp-deliveries-{seller}.jsonl"


def note_delivery(path: Path, order_id: str, at: str | None = None) -> None:
    """The seller delivered ``order_id`` (SIMULATED: nothing is shipped). Written whole, like an order notice; the first notice of an
    order is the delivery, a later one changes nothing."""
    note_order(path, {"order_id": order_id, "at": at or datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")})


def read_deliveries(path: Path) -> dict[str, str]:
    """Order id to the time it was delivered, from the first notice of each; a line that is not a notice is skipped."""
    try:
        text = Path(path).read_text()
    except FileNotFoundError:
        return {}
    out: dict[str, str] = {}
    for line in text.splitlines():
        try:
            n = json.loads(line)
        except ValueError:
            continue
        if isinstance(n, dict) and isinstance(n.get("order_id"), str) and isinstance(n.get("at"), str):
            out.setdefault(n["order_id"], n["at"])
    return out


def read_orders(path: Path) -> list[dict]:
    """The orders noted so far, oldest first; a line that is not a notice is skipped."""
    try:
        text = Path(path).read_text()
    except FileNotFoundError:
        return []
    out = []
    for line in text.splitlines():
        try:
            note = json.loads(line)
        except ValueError:
            continue
        if _is_notice(note):
            out.append(note)
    return out


def _is_notice(note) -> bool:
    """A line that :func:`note_order` could have written: a reader renders every notice, so one of another shape is skipped here."""
    return (isinstance(note, dict) and isinstance(note.get("order_id"), str)
            and (note.get("deal_id") is None or isinstance(note["deal_id"], str))
            and (note.get("agreed") is None or type(note["agreed"]) is bool)  # absent in a notice noted before this field: unknown
            and type(note.get("total")) is int
            and isinstance(note.get("lines"), list)
            and all(isinstance(l, list) and len(l) == 2 and isinstance(l[0], str) and type(l[1]) is int for l in note["lines"]))
