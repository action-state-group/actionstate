# SPDX-License-Identifier: Apache-2.0
"""The pieces of the note that are documents: the extension's name and declaration (sections 3, 5), the discovery document
(section 3), the evidence profile and how it is checked (section 4), and the Ed25519 key that signs the seller's records.

Demo form, stated in RUNBOOK-ACP.md: the demo sellers serve over HTTP on this computer, so the profile's and the terms' addresses are
not the HTTPS ones the extension's schema asks for, and the terms are the seller's signed commitment as served, not an AAC capsule
(actionstate#2175: no maker of the capsules exists yet)."""
from __future__ import annotations

import base64
import json
import re
import secrets
from urllib.parse import urlsplit

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric import ed25519

from ucp import ap2

NAME = "org.agentactioncapsule.evidence_link@2026-12-22"
UNVERSIONED = "org.agentactioncapsule.evidence_link"
SCHEMA = "https://agentactioncapsule.org/acp/2026-12-22/schemas/evidence_link.json"
SPEC = "https://github.com/action-state-group/agent-action-capsule/blob/main/docs/interop/acp-extension.md"
EXTENDS = ["$.CheckoutSessionCreateRequest.evidence_link", "$.CheckoutSessionUpdateRequest.evidence_link",
           "$.CheckoutSession.evidence_link", "$.Order.evidence_link"]
WELL_KNOWN = "/.well-known/acp.json"
PROFILE_DIR = "/acp/evidence-profiles/"
PROFILE_PATH = re.compile(re.escape(PROFILE_DIR) + r"ep_[0-9a-f]{32}\.json")
KID = "records-demo"
HEX64 = re.compile(r"[0-9a-f]{64}")


class ProfileError(ValueError):
    """An evidence profile (or a record's signature) that does not check."""


class KeyNotListed(ProfileError):
    """The record's key is not one the profile (as fetched now) names: the record is unattributed, not forged."""


class BadSignature(ProfileError):
    """The record's key is listed but its signature does not verify."""


def declaration() -> dict:
    """The entry every session response carries in ``capabilities.extensions`` (note section 3)."""
    return {"name": NAME, "extends": list(EXTENDS), "schema": SCHEMA, "spec": SPEC}


def discovery_document() -> dict:
    """``/.well-known/acp.json``: it names the extension by name and links only, and nothing about the merchant (RFC-DISC 7.1, 7.4)."""
    return {"protocol": {"name": "acp", "version": "2026-04-17", "supported_versions": ["2026-04-17"]},
            "transports": ["mcp-demo"], "capabilities": {"services": ["checkout"],
                                                          "extensions": [{"name": NAME, "spec": SPEC, "schema": SCHEMA}]}}


def new_profile_path() -> str:
    """An address of 128 random bits, nothing derived from the seller (note section 4)."""
    return f"{PROFILE_DIR}ep_{secrets.token_hex(16)}.json"


# -- the record key ---------------------------------------------------------------------------------------------------

def new_key() -> ed25519.Ed25519PrivateKey:
    return ed25519.Ed25519PrivateKey.generate()


def jwk(key, kid: str = KID) -> dict:
    """The public JWK (OKP Ed25519) of a private or public key."""
    pub = key.public_key() if isinstance(key, ed25519.Ed25519PrivateKey) else key
    from cryptography.hazmat.primitives import serialization
    raw = pub.public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    return {"kid": kid, "kty": "OKP", "crv": "Ed25519", "x": ap2.b64u(raw), "use": "sig", "alg": "EdDSA"}


def sign(record: dict, key: ed25519.Ed25519PrivateKey, kid: str = KID) -> dict:
    """A detached signature over the JCS form of ``record``."""
    return {"kid": kid, "alg": "EdDSA", "sig": ap2.b64u(key.sign(ap2.jcs(record)))}


def verify(record: dict, signature, profile: dict) -> str:
    """Check ``signature`` over ``record`` against the key of ``profile`` that its ``record_kids`` name; the kid on success."""
    if not isinstance(signature, dict) or signature.get("alg") != "EdDSA" or not isinstance(signature.get("kid"), str):
        raise BadSignature("the record carries no EdDSA signature")
    entry = next((k for k in profile["keys"] if k.get("kid") == signature["kid"]), None)
    if signature["kid"] not in profile["config"]["record_kids"] or entry is None:
        raise KeyNotListed(f"the record's key {signature['kid']!r} is not one of the profile's record keys")
    try:
        pub = ed25519.Ed25519PublicKey.from_public_bytes(ap2.b64u_decode(entry["x"]))
        pub.verify(ap2.b64u_decode(signature["sig"]), ap2.jcs(record))
    except (InvalidSignature, ValueError, KeyError, TypeError):
        raise BadSignature("the record's signature does not verify under the profile's key") from None
    return signature["kid"]


# -- the evidence profile ---------------------------------------------------------------------------------------------

def evidence_profile(keys: list[dict], terms: dict, card_forms: list[str]) -> dict:
    """The seller's evidence profile (note section 4): its record keys and configuration, nothing else."""
    return {"type": "evidence-profile/1", "keys": list(keys),
            "config": {"record_kids": [k["kid"] for k in keys], "card_forms": list(card_forms), "sealed_terms": dict(terms)}}


def _terms_ref_ok(t) -> bool:
    return (isinstance(t, dict) and t.get("type") == "agent-action-capsule" and t.get("digest_alg") == "SHA-256"
            and isinstance(t.get("digest"), str) and HEX64.fullmatch(t["digest"]) is not None
            and isinstance(t.get("uri"), str) and isinstance(t.get("document_uri"), str))


def check_profile(doc, url: str | None = None) -> dict:
    """``doc`` as the profile it must be, or ProfileError. ``url`` (when given) is checked to carry the 128-bit token."""
    if not isinstance(doc, dict) or set(doc) != {"type", "keys", "config"} or doc["type"] != "evidence-profile/1":
        raise ProfileError("not an evidence-profile/1 with exactly type, keys and config")
    keys, cfg = doc["keys"], doc["config"]
    if not isinstance(keys, list) or not keys or not all(isinstance(k, dict) and isinstance(k.get("kid"), str) for k in keys):
        raise ProfileError("keys is a non-empty list of keys with a kid")
    for k in keys:
        if k.get("kty") != "OKP" or k.get("crv") != "Ed25519" or "d" in k or not isinstance(k.get("x"), str):
            raise ProfileError("a profile key is a public Ed25519 key (OKP)")  # ML-DSA keys are not used by the demo
    if not isinstance(cfg, dict) or not set(cfg) <= {"record_kids", "card_forms", "sealed_terms", "history_card", "evidence_requests"}:
        raise ProfileError("config holds record_kids, card_forms, sealed_terms, history_card and evidence_requests only")
    kids = cfg.get("record_kids")
    if (not isinstance(kids, list) or not kids or len(set(kids)) != len(kids)
            or not set(kids) <= {k["kid"] for k in keys}):
        raise ProfileError("record_kids names entries of keys")
    if not _terms_ref_ok(cfg.get("sealed_terms")):
        raise ProfileError("config.sealed_terms is a terms reference")
    forms = cfg.get("card_forms", [])
    if not isinstance(forms, list) or not all(isinstance(f, str) and f for f in forms):
        raise ProfileError("card_forms is a list of form names")
    if url is not None and not PROFILE_PATH.fullmatch(urlsplit(url).path):
        raise ProfileError("the profile's address does not carry a 128-bit random token")
    return doc
