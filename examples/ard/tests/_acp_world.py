# SPDX-License-Identifier: Apache-2.0
"""The ACP tests' shared stand-in for a seller: a :class:`acp.session.Store` and the pages ``seller_mcp`` serves for it, called in
process as ``call(tool, args)`` and ``ard_get(path)`` the way the buyer's signed MCP calls reach them."""
from __future__ import annotations

import json
import uuid

from acp import evidence, session
from ucp import catalog

import base64  # noqa: E402
import hashlib  # noqa: E402

from cryptography.hazmat.primitives import serialization  # noqa: E402
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey  # noqa: E402

BUYER = "b" * 64
SPKI_PREFIX = bytes.fromhex("302a300506032b6570032100")


def signed_commitment(seller="alder", **over) -> bytes:
    """A seller's ``evidence-commitment/1`` as :func:`commitment.verify` takes it (members as the loop's step 03 writes them, without
    the stapled checkpoint and card), signed by a throwaway key."""
    key = Ed25519PrivateKey.generate()
    raw = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    doc = {"profile": "evidence-commitment/1", "node_id": raw.hex(), "key_id": raw.hex(),
           "spki": base64.b64encode(SPKI_PREFIX + raw).decode(), "issued_at": "2026-12-21T00:00:00Z",
           "ask": {"endpoint": "mailbox://demo"}, "answers": {"subjects": ["standard_history/6"], "derivations": ["history_card/2"]},
           "human_gated": False, "answers_within": "PT1H", "history_cards": [], **over}
    body = json.dumps(doc, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
    sig = base64.urlsafe_b64encode(key.sign(body)).decode().rstrip("=")
    return json.dumps({**doc, "sig": {"alg": "Ed25519", "canon": "jcs", "value": sig}}).encode()


TERMS_DOC = signed_commitment()

TERMS = {"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": hashlib.sha256(TERMS_DOC).hexdigest(),
         "uri": "http://127.0.0.1:1/commitments/alder.json", "document_uri": "http://127.0.0.1:1/commitments/alder.json"}
CARD = {"form": "standard_history/6", "digest_alg": "SHA-256", "digest": "c" * 64, "expected_pin": "a" * 64,
        "uri": "urn:ard:maya:history-card"}
ORIGIN = "127.0.0.1:9"


class World:
    """One seller: its store, its public pages and its records, and a buyer's two calls over them."""

    def __init__(self, notes=None, terms=TERMS, seller="alder", **kw):
        self.notes = [] if notes is None else notes
        self.terms = terms
        self.store = session.Store(catalog.demo_catalogs()[seller], lambda: self.terms, lambda: f"http://{ORIGIN}",
                                   on_order=self.notes.append, **kw)

    def call(self, tool: str, args: dict, caller: str = BUYER) -> dict:
        method = {"acp_create_checkout_session": self.store.create, "acp_get_checkout_session": self.store.get,
                  "acp_update_checkout_session": self.store.update, "acp_complete_checkout_session": self.store.complete,
                  "acp_cancel_checkout_session": self.store.cancel}[tool]
        return method(args, caller)

    def ard_get(self, path: str, caller: str = BUYER) -> str:
        if path == evidence.WELL_KNOWN:
            return json.dumps(evidence.discovery_document(f"http://{ORIGIN}"))
        if path == self.store.profile_path:
            text = self.store.profile_text()
            if text is not None:
                return text
        if path.startswith("/records/") and path.endswith(".json"):
            text = self.store.record_text(path[len("/records/"):-len(".json")], caller)
            if text is not None:
                return text
        raise RuntimeError("no such page")

    def offer(self, product="badges-200"):
        from ucp import shopper
        v = self.store.catalog.variant(product)
        return shopper.Offer(self.store.catalog.seller, product, v["id"], v["title"], v["price_cents"], "USD")

    def create(self, quantity=1, extension=True, product="badges-200", **extra) -> dict:
        req = {"line_items": [{"id": product} for _ in range(quantity)], "currency": "usd", **extra}
        if extension:
            req["capabilities"] = {"extensions": [evidence.NAME]}
        return self.call("acp_create_checkout_session", {"checkout_session": req})

    def complete(self, sid: str, key=None, caller: str = BUYER) -> dict:
        key = key or "k-" + uuid.uuid4().hex
        pay = {"payment_data": {"handler_id": "simulated", "instrument": {
            "type": "simulated", "credential": {"type": "simulated", "token": "simulated-" + key}}}}
        return self.call("acp_complete_checkout_session", {"id": sid, "complete": pay, "idempotency_key": key}, caller)
