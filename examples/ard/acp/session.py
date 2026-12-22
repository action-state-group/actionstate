# SPDX-License-Identifier: Apache-2.0
"""A seller's ACP checkout sessions (ACP 2026-04-17) with the evidence_link extension of the note, over its catalog, with a
SIMULATED payment: nothing here moves money, and every amount is cents of US dollars.

The five MCP tools stand in for ACP's REST calls (the demo's transport is its signed MCP endpoint): ``acp_create_checkout_session``,
``acp_update_checkout_session``, ``acp_get_checkout_session``, ``acp_complete_checkout_session`` and ``acp_cancel_checkout_session``.
ACP has no API for reading an order (RFC-ORD section 1) and sends order events instead, which are out of scope here (they wait on
actionstate#2175's capsule records): the buyer reads an order's state by reading the completed session again, whose ``order`` this
store updates when the seller delivers (a demo-only read, said so in RUNBOOK-ACP.md).

A session belongs to the key that created it; any other key is told it does not exist. ``complete`` and ``cancel`` are idempotent
per ``idempotency_key`` (ACP's Idempotency-Key header): the same key with the same request answers what it answered, the same key
with another request is refused."""
from __future__ import annotations

import copy
import datetime
import hashlib
import json
import secrets
import threading
from pathlib import Path
from typing import Callable

from acp import evidence
from ucp import catalog as cat
from ucp import checkout as ucp_checkout
from ucp.catalog import CatalogError

NOT_READY, READY, COMPLETED, CANCELED = "not_ready_for_payment", "ready_for_payment", "completed", "canceled"
HANDLER_ID = "simulated"
MAX_LINES, MAX_QUANTITY = 20, 1000


class SessionError(CatalogError):
    """A request the binding cannot take (JSON-RPC invalid params)."""


def _error(code: str, message: str, kind: str = "invalid_request") -> dict:
    """ACP's error object (``type``, ``code``, ``message``): an answer that is not a session."""
    return {"type": kind, "code": code, "message": message}


def _key(value) -> str:
    if not isinstance(value, str) or not 8 <= len(value) <= 128:
        raise SessionError("idempotency_key is required: a string of 8 to 128 characters")
    return value


def _card_pointer(link) -> dict:
    """The buyer card pointer of a request's evidence_link, in the shape the extension's schema gives it."""
    if not isinstance(link, dict) or set(link) != {"buyer_card"} or not isinstance(link["buyer_card"], dict):
        raise SessionError("the evidence_link of a request carries only buyer_card")
    card = link["buyer_card"]
    if set(card) != {"form", "digest_alg", "digest", "expected_pin", "uri"}:
        raise SessionError("buyer_card is exactly form, digest_alg, digest, expected_pin and uri")
    if (card["digest_alg"] != "SHA-256" or not isinstance(card["form"], str) or not card["form"]
            or not isinstance(card["digest"], str) or not evidence.HEX64.fullmatch(card["digest"])
            or not isinstance(card["expected_pin"], str) or not evidence.HEX64.fullmatch(card["expected_pin"])
            or not isinstance(card["uri"], str) or not card["uri"]):
        raise SessionError("buyer_card needs form, digest_alg SHA-256, a 64-hex digest and expected_pin, and a uri")
    return dict(card)


def _offered(arguments, name: str) -> bool:
    """Whether the request lists the extension by its versioned name; an unversioned name is not this extension's (note section 3)."""
    caps = arguments.get("capabilities")
    listed = caps.get("extensions") if isinstance(caps, dict) else None
    return isinstance(listed, list) and evidence.NAME in listed


class Store:
    """One seller's sessions and orders, in memory (a demo seller restarts clean). ``terms()`` is the seller's signed standing terms
    (the ``terms`` reference of the evidence link) or None while it has none; ``base_url()`` is the address the seller's pages are
    named at (the profile's URL is ``base_url() + profile_path``)."""

    def __init__(self, catalog: cat.Catalog, terms: Callable[[], dict | None], base_url: Callable[[], str],
                 card_forms: tuple[str, ...] = ("standard_history/6",), on_order: Callable[[dict], None] | None = None,
                 deliveries: Path | None = None, key=None):
        self.catalog, self._terms, self._base = catalog, terms, base_url
        self.card_forms, self.on_order = list(card_forms), on_order
        self._deliveries_path = deliveries
        self._delivered: dict[str, str] = {}
        self._key = key or evidence.new_key()
        self.profile_path = evidence.new_profile_path()
        self._keys = [evidence.jwk(self._key)]
        self._sessions: dict[str, dict] = {}
        self._owners: dict[str, str | None] = {}
        self._records: dict[str, str] = {}  # deal id -> the order record as served (JSON text)
        self._deal_session: dict[str, str] = {}
        self._orders: dict[str, str] = {}  # order id -> session id
        self._idem: dict[tuple, tuple[str, dict]] = {}
        self._lock = threading.RLock()

    # -- the seller's public pages ------------------------------------------------------------------------------------------

    def profile_url(self) -> str:
        return self._base().rstrip("/") + self.profile_path

    def profile_text(self) -> str | None:
        """The evidence profile, or None while the seller has no signed terms to name in it."""
        terms = self._terms()
        if not terms:
            return None
        return json.dumps(evidence.evidence_profile(self._keys, terms, self.card_forms), indent=2, sort_keys=True)

    # -- building a session -----------------------------------------------------------------------------------------------

    def _lines(self, items) -> list[dict]:
        """The session's lines from the request's ``line_items``. ACP 2026-04-17's request item (``Item``) has no quantity member, so a
        quantity is the item listed that many times: the same item, repeated, is one line of that quantity."""
        if not isinstance(items, list) or not items or len(items) > MAX_QUANTITY * MAX_LINES:
            raise SessionError("line_items is a non-empty list of items")
        counts: dict[str, int] = {}
        for n, li in enumerate(items, 1):
            if not isinstance(li, dict) or set(li) - {"id", "name", "unit_amount"}:
                raise SessionError(f"item {n} is an id (and optionally a name and unit_amount): ACP's item has no quantity member")
            if not isinstance(li.get("id"), str) or not cat.ID.fullmatch(li["id"]):
                raise SessionError(f"item {n} names no item id")
            counts[li["id"]] = counts.get(li["id"], 0) + 1
        if len(counts) > MAX_LINES or max(counts.values()) > MAX_QUANTITY:
            raise SessionError(f"at most {MAX_LINES} items, each listed at most {MAX_QUANTITY} times")
        out = []
        for n, (ident, qty) in enumerate(counts.items(), 1):
            v = self.catalog.variant(ident)
            if v is None:
                raise SessionError(f"line {n}: {self.catalog.seller} has no item {ident!r}")
            sub = v["price_cents"] * qty
            out.append({"id": f"li_{n}", "item": {"id": ident, "name": v["title"], "unit_amount": v["price_cents"]}, "quantity": qty,
                        "totals": [{"type": "subtotal", "display_text": "Subtotal", "amount": sub},
                                   {"type": "total", "display_text": "Total", "amount": sub}]})
        return out

    def _view(self, s: dict) -> dict:
        """The session as an answer: a copy, taken under the lock, with the extension's declaration when it is active."""
        out = copy.deepcopy({k: v for k, v in s.items() if not k.startswith("_")})
        out["capabilities"] = {"extensions": [evidence.declaration()]} if s["_active"] else {}  # always present: ACP requires it
        return out

    def create(self, arguments, caller: str | None = None) -> dict:
        req = arguments.get("checkout_session")
        if not isinstance(req, dict):
            raise SessionError("create needs a checkout_session object")
        if str(req.get("currency", "")).lower() != "usd":
            raise SessionError("this seller prices in USD; currency must be usd")
        lines = self._lines(req.get("line_items"))
        total = sum(li["totals"][-1]["amount"] for li in lines)
        sid = "cs_" + secrets.token_hex(6)
        s = {"id": sid, "status": READY, "currency": "usd", "line_items": lines,
             "totals": [{"type": "subtotal", "display_text": "Subtotal", "amount": total},
                        {"type": "total", "display_text": "Total", "amount": total}],
             "fulfillment_options": [], "messages": [], "links": [], "_active": _offered(req, evidence.NAME), "_card": None}
        if s["_active"]:
            terms = self._terms()
            if not terms:
                raise SessionError("this seller has no signed terms to link; do not list the evidence extension")
            s["links"] = [{"type": "terms_of_use", "url": terms["document_uri"]}]
            s["evidence_link"] = {"profile": self.profile_url(), "deal_id": "deal-" + sid[3:], "terms": dict(terms)}
            if "evidence_link" in req:
                self._offer_card(s, _card_pointer(req["evidence_link"]))
        with self._lock:
            self._sessions[sid], self._owners[sid] = s, caller
            if s["_active"]:
                self._deal_session[s["evidence_link"]["deal_id"]] = sid
            return self._view(s)

    def _offer_card(self, s: dict, card: dict) -> None:
        """Echo the buyer's card pointer when the profile lists its form; otherwise it is ignored, as a card the seller cannot read is
        (note section 5): the session goes on with no card."""
        if card["form"] in self.card_forms:
            s["evidence_link"]["buyer_card"] = card
            s["_card"] = card
        else:
            s["evidence_link"].pop("buyer_card", None)
            s["_card"] = None

    def _find(self, arguments, caller) -> dict | None:
        sid = arguments.get("id")
        if not isinstance(sid, str) or not sid:
            raise SessionError("the request names a session id")
        s = self._sessions.get(sid)
        return s if s is not None and self._owners.get(sid) == caller else None

    def get(self, arguments, caller: str | None = None) -> dict:
        with self._lock:
            s = self._find(arguments, caller)
            return _error("not_found", "no such checkout session") if s is None else self._view_with_order(s)

    def update(self, arguments, caller: str | None = None) -> dict:
        upd = arguments.get("update")
        if not isinstance(upd, dict) or set(upd) - {"evidence_link"}:
            raise SessionError("update carries only evidence_link")
        with self._lock:
            s = self._find(arguments, caller)
            if s is None:
                return _error("not_found", "no such checkout session")
            if s["status"] not in (READY, NOT_READY):
                return _error("invalid_state", f"the session is {s['status']}")
            if "evidence_link" in upd and s["_active"]:
                self._offer_card(s, _card_pointer(upd["evidence_link"]))
            return self._view(s)

    # -- completing -------------------------------------------------------------------------------------------------------

    def _once(self, tool: str, a: dict, caller, run: Callable[[], dict]) -> dict:
        """``run()`` once per (caller, tool, idempotency key): a retry gets the first answer, another request under the key is refused."""
        key = _key(a.get("idempotency_key"))
        fp = json.dumps({k: v for k, v in a.items() if k != "idempotency_key"}, sort_keys=True, default=str)
        seen = self._idem.get((caller, tool, key))
        if seen is not None:
            if seen[0] != fp:
                return _error("idempotency_conflict", "this idempotency key was used for a different request")
            return copy.deepcopy(seen[1])
        got = run()
        self._idem[(caller, tool, key)] = (fp, copy.deepcopy(got))
        return got

    def complete(self, arguments, caller: str | None = None) -> dict:
        with self._lock:
            s = self._find(arguments, caller)
            pay = arguments.get("complete")
            if not isinstance(pay, dict) or set(pay) - {"payment_data"} or not isinstance(pay.get("payment_data"), dict):
                raise SessionError("complete carries payment_data")
            _key(arguments.get("idempotency_key"))
            if s is None:
                return _error("not_found", "no such checkout session")
            return self._once("complete", arguments, caller, lambda: self._complete(s, pay["payment_data"]))

    def _complete(self, s: dict, pay: dict) -> dict:
        if s["status"] != READY:
            return _error("invalid_state", f"the session is {s['status']}")
        inst = pay.get("instrument")
        cred = inst.get("credential") if isinstance(inst, dict) else None
        if (pay.get("handler_id") != HANDLER_ID or not isinstance(inst, dict) or inst.get("type") != "simulated"
                or not isinstance(cred, dict) or cred.get("type") != "simulated" or not isinstance(cred.get("token"), str)):
            return _error("payment_required", f"payment_data uses the {HANDLER_ID} handler with a simulated instrument and credential "
                                              "(payment is simulated)")
        oid = "ord_acp_" + secrets.token_hex(6)
        order = {"id": oid, "checkout_session_id": s["id"], "permalink_url": f"{self._base().rstrip('/')}/orders/{oid}"}
        s["status"], s["_order"] = COMPLETED, order
        if s["_active"]:
            order["evidence_link"] = {"deal_id": s["evidence_link"]["deal_id"]}
            self._seal_record(s, order)
        self._orders[oid] = s["id"]
        total = s["totals"][-1]["amount"]
        if self.on_order is not None:
            self.on_order({"order_id": oid, "deal_id": s["evidence_link"]["deal_id"] if s["_active"] else None,
                           "lines": [[li["item"]["name"], li["quantity"]] for li in s["line_items"]], "total": total,
                           "agreed": False, "protocol": "acp"})
        return self._view_with_order(s)

    def _view_with_order(self, s: dict) -> dict:
        out = self._view(s)
        order = s.get("_order")
        if order is not None:
            out["order"] = copy.deepcopy(order)
            at = (ucp_checkout.read_deliveries(self._deliveries_path) if self._deliveries_path is not None else self._delivered).get(order["id"])
            if at is not None:  # the seller delivered (SIMULATED): one append-only delivered event (RFC-ORD 4.4)
                n = order["id"].removeprefix("ord_acp_")
                out["order"]["fulfillments"] = [{"id": "ful_" + n, "type": "shipping", "status": "delivered",
                                                 "events": [{"id": "evt_" + n, "type": "delivered", "occurred_at": at,
                                                             "description": "Delivered (simulated: nothing was shipped)"}]}]
        return out

    def _seal_record(self, s: dict, order: dict) -> None:
        """The seller's record of this order: what was bought, for how much, under which deal and terms (and the buyer card, when it
        read one), signed by the seller's record key (EdDSA over the JCS of the record). Demo form: an AAC capsule sealing it replaces
        this record once a maker exists (actionstate#2175)."""
        link = s["evidence_link"]
        record = {"type": "demo-order-record", "deal_id": link["deal_id"], "order_id": order["id"], "checkout_id": s["id"],
                  "currency": "USD", "total": s["totals"][-1]["amount"],
                  "line_items": [{"item": li["item"]["id"], "quantity": li["quantity"], "unit_price": li["item"]["unit_amount"]}
                                 for li in s["line_items"]],
                  "terms_digest": link["terms"]["digest"]}
        if s["_card"] is not None:
            record["buyer_card_digest"] = s["_card"]["digest"]
        self._records[link["deal_id"]] = json.dumps({"record": record, "signature": evidence.sign(record, self._key)},
                                                    sort_keys=True, indent=2)

    def record_text(self, deal_id: str, caller: str | None = None) -> str | None:
        """The order record of ``deal_id`` as served at ``/records/<deal_id>.json``, to the key that opened the session only."""
        with self._lock:
            sid = self._deal_session.get(deal_id) if isinstance(deal_id, str) else None
            if sid is None or self._owners.get(sid, object()) != caller:
                return None
            return self._records.get(deal_id)

    def cancel(self, arguments, caller: str | None = None) -> dict:
        with self._lock:
            s = self._find(arguments, caller)
            _key(arguments.get("idempotency_key"))
            if s is None:
                return _error("not_found", "no such checkout session")

            def run() -> dict:
                if s["status"] == COMPLETED:
                    return _error("invalid_state", "the session is completed")
                s["status"] = CANCELED
                return self._view(s)
            return self._once("cancel", arguments, caller, run)

    def deliver(self, order_id: str, at: str | None = None) -> bool:
        """The seller delivers ``order_id`` (SIMULATED), once; False for an order this store did not place or one already delivered."""
        with self._lock:
            if order_id not in self._orders:
                return False
            if self._deliveries_path is not None:
                if order_id in ucp_checkout.read_deliveries(self._deliveries_path):
                    return False
                ucp_checkout.note_delivery(self._deliveries_path, order_id, at)
            elif order_id in self._delivered:
                return False
            else:
                self._delivered[order_id] = at or datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
            return True


def register_tools(server, store: Store, caller: Callable[[], str | None] = lambda: None) -> None:
    """Add the five session tools of ``store`` to an MCP server; ``caller()`` is the key that signed the request being served."""
    def answer(method, arguments):
        try:
            return method(arguments, caller())
        except (CatalogError, ValueError, TypeError, KeyError) as exc:
            from mcp.shared.exceptions import MCPError

            raise MCPError(code=-32602, message=str(exc)) from None

    @server.tool()
    def acp_create_checkout_session(checkout_session: dict) -> dict:
        """Create an ACP checkout session (the demo's stand-in for POST /checkout_sessions)."""
        return answer(store.create, {"checkout_session": checkout_session})

    @server.tool()
    def acp_get_checkout_session(id: str) -> dict:
        """Get an ACP checkout session; once completed it carries the order."""
        return answer(store.get, {"id": id})

    @server.tool()
    def acp_update_checkout_session(id: str, update: dict) -> dict:
        """Update an ACP checkout session (the evidence_link's buyer card)."""
        return answer(store.update, {"id": id, "update": update})

    @server.tool()
    def acp_complete_checkout_session(id: str, complete: dict, idempotency_key: str) -> dict:
        """Place the order: ``complete.payment_data`` holds the simulated instrument."""
        return answer(store.complete, {"id": id, "complete": complete, "idempotency_key": idempotency_key})

    @server.tool()
    def acp_cancel_checkout_session(id: str, idempotency_key: str) -> dict:
        """Cancel an ACP checkout session."""
        return answer(store.cancel, {"id": id, "idempotency_key": idempotency_key})
