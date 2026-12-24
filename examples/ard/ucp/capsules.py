# SPDX-License-Identifier: Apache-2.0
"""The AAC capsules a demo seller seals for one UCP purchase (actionstate#2175): ``commerce.terms`` (its standing terms),
``commerce.deal`` (the completed checkout) and ``commerce.order_entry`` (a fulfillment event), shaped as
agent-action-capsule's ``docs/interop/ucp-extension.md`` (2026-12-16) section 6 gives them and signed with the seller's
Ed25519 record key, which its profile names in ``config.record_kids``.

The links that name them carry ``https://`` URIs under the seller's configured public origin, as the extension asks. A buyer
reads them by path through the seller's ``ard_get``: on this computer the demo seller serves HTTP, so such a URI names a record
and is not a page to open."""
from __future__ import annotations

import base64
import datetime

from agent_action_capsule.canonical import compute_capsule_id, json_digest
from agent_action_capsule.media_types import CAPSULE_ID_MEDIA_TYPE
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from scitt_cose.cose_sign1 import sign_sign1

TERMS, DEAL, ENTRY = "commerce.terms", "commerce.deal", "commerce.order_entry"
CHECKOUT_TYPE, MANDATE_TYPE = "ucp.checkout", "ap2.checkout_mandate"
EVIDENCE_VERSION = "2026-12-16"  # the evidence link extension's
CARD_FORM = "standard_history/6"  # the buyer card form a seller reads


def now() -> str:
    return datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def cite(capsule: dict) -> dict:
    """The typed reference one record makes to another."""
    return typed("agent-action-capsule", capsule["capsule_id"])


def typed(kind: str, digest: str) -> dict:
    """A typed reference to what a deal commits to: its terms capsule, the protocol object, the approval proof."""
    return {"type": kind, "digest_alg": "SHA-256", "digest": digest, "citation_purpose": "acted_on"}


def link(capsule: dict, uri: str) -> dict:
    """A reference a UCP object carries: the capsule's id and where it is served."""
    return {"type": "agent-action-capsule", "digest_alg": "SHA-256", "digest": capsule["capsule_id"], "uri": uri}


def body(operator: str, action_id: str, effect: dict, references: list[dict] | None, at: str) -> dict:
    """A record before it is identified and signed: every member a seller made with this kit writes, and no other. The
    buyer (:mod:`ucp.shopper`) rebuilds it from what it knows of the purchase and accepts only an equal record."""
    record = {"spec_version": "draft-mih-scitt-agent-action-capsule-05", "format_version": "4", "canonicalization_id": "jcs",
              "action_id": action_id, "action_type": "fyi", "operator": operator, "developer": f"{operator}/orders@1",
              "timestamp": at,
              "assurance": {"effect_mode": "confirmed", "attestation_mode": "self_attested", "ledger_mode": "standalone"},
              "disposition": {"verdict_class": "executed", "decision": "accept", "approver": "policy", "human_disposed": False},
              "effect": {"status": "confirmed", "effect_attestation": "runtime_claimed", **effect}}
    if references:
        record["references"] = references
    return record


class Signer:
    """One seller's record key and name: it seals each capsule. ``operator`` is the seller's name in the records."""

    def __init__(self, operator: str, kid: str, key: Ed25519PrivateKey | None = None):
        self.operator, self.kid, self._key = operator, kid, key or Ed25519PrivateKey.generate()
        self.public = self._key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)

    def jwk(self) -> dict:
        """The record key as the profile's ``keys[]`` lists it."""
        x = base64.urlsafe_b64encode(self.public).rstrip(b"=").decode("ascii")
        return {"kid": self.kid, "kty": "OKP", "crv": "Ed25519", "x": x, "use": "sig", "alg": "EdDSA"}

    def _seal(self, action_id: str, effect: dict, references: list[dict] | None = None, at: str | None = None) -> dict:
        record = body(self.operator, action_id, effect, references, at or now())
        record["capsule_id"] = compute_capsule_id(record)
        pem = self._key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8, serialization.NoEncryption())
        record["signature"] = sign_sign1(bytes.fromhex(record["capsule_id"]), alg="EdDSA", private_key_pem=pem,
                                         protected={3: CAPSULE_ID_MEDIA_TYPE, 4: self.public}, unprotected={}).hex()
        record["key_id"] = self.public.hex()
        return record

    def terms(self, document: dict, at: str | None = None) -> dict:
        """The seller's standing terms: a commitment to the terms document as served."""
        return self._seal("terms-standing", {"type": TERMS, "response_digest": json_digest(document)}, at=at)

    def deal(self, deal_id: str, completed: dict, terms: dict, mandate: str | None = None) -> dict:
        """The deal: ``completed`` is the completed checkout exactly as the seller answered it."""
        digest = json_digest(completed)
        refs = [cite(terms), typed(CHECKOUT_TYPE, digest)]
        if mandate is not None:
            refs.append(typed(MANDATE_TYPE, json_digest(mandate)))
        return self._seal(deal_id, {"type": DEAL, "external_ref": deal_id, "response_digest": digest}, refs)

    def entry(self, deal_id: str, entry: dict, deal: dict) -> dict:
        """One fulfillment event, exactly as the order shows it."""
        return self._seal(f"{deal_id}-{entry['id']}", {"type": ENTRY, "external_ref": deal_id,
                                                       "response_digest": json_digest(entry)}, [cite(deal)])
