# SPDX-License-Identifier: Apache-2.0
"""The pieces of the note that are documents: the extension's name and declaration (sections 3, 5), the discovery document
(section 3), the evidence profile and how it is checked (section 4), and the Ed25519 key that signs the seller's records.

Demo form, stated in RUNBOOK-ACP.md: the demo sellers serve over HTTP on this computer, so the profile's and the terms' addresses are
not the HTTPS ones the extension's schema asks for, and the terms are the seller's signed commitment as served, not an AAC capsule
(actionstate#2175: no maker of the capsules exists yet)."""
from __future__ import annotations

import base64
import functools
import ipaddress
import json
import re
import secrets
from pathlib import Path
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


def discovery_document(api_base_url: str) -> dict:
    """``/.well-known/acp.json`` (ACP's ``DiscoveryResponse``): it names the extension by name and links only, and nothing about the
    merchant (RFC-DISC 7.1, 7.4). ``api_base_url`` is where the checkout tools are: the demo's transport is MCP, so it is the seller's MCP
    endpoint, and the document says ``mcp``."""
    return {"protocol": {"name": "acp", "version": "2026-04-17", "supported_versions": ["2026-04-17"]},
            "api_base_url": api_base_url, "transports": ["mcp"],
            "capabilities": {"services": ["checkout"], "extensions": [{"name": NAME, "spec": SPEC, "schema": SCHEMA}]}}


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
    if signature["kid"] not in profile["config"]["record_kids"] or entry is None or entry.get("kty") != "OKP":  # the demo checks Ed25519 only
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


# The extension's own JSON Schemas (``schemas/``, unmodified copies from agent-action-capsule at e9dbfe3f, README there) decide what a
# profile and a session's member are; nothing here restates them. jsonschema comes with the demo's ``mcp`` pin.
_SCHEMAS = Path(__file__).parent / "schemas"
# RFC 3986: unreserved, reserved and percent-encoded octets only (so no space, control character, DEL, ``|`` or backslash)
_URI_CHARS = re.compile(r"(?:[A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=]|%[0-9A-Fa-f]{2})*")


def _parse(value: str):
    """``urlsplit`` of an address, or ValueError: only RFC 3986 characters (valid %-escapes included), a host and a valid port
    for http(s). The one parse every address check here uses."""
    if not _URI_CHARS.fullmatch(value):
        raise ValueError("not an address")
    p = urlsplit(value)
    p.port  # noqa: B018 - a malformed port raises ValueError
    if not p.scheme or (p.scheme in ("http", "https") and not p.hostname):
        raise ValueError("not an address")
    return p


def _local_http(value: str) -> bool:
    """Whether ``value`` is an HTTP address on this computer: the demo's sellers, the one exception to the schemas' ``https://``."""
    try:
        p = _parse(value)
        host = p.hostname
        return (p.scheme == "http" and p.username is None and host is not None
                and (host == "localhost" or ipaddress.ip_address(host).is_loopback))
    except ValueError:
        return False


def _https(x, parent: str | None = None, key: str | None = None):
    """The demo's own addresses as HTTPS ones, the one exception to the schemas (module doc): HTTP on this computer anywhere, and
    Maya's ``urn:ard:`` card address in a ``buyer_card`` only. Any other address is left as it is and fails the schemas' ``^https://``."""
    if isinstance(x, dict):
        return {k: _https(v, key, k) for k, v in x.items()}
    if isinstance(x, list):
        return [_https(v, parent, key) for v in x]
    if isinstance(x, str):
        if _local_http(x):
            return "https://" + x[len("http://"):]
        if x.startswith("urn:ard:") and parent == "buyer_card" and key == "uri":
            return "https://buyer.example/" + x[len("urn:ard:"):].replace(":", "/")
    return x


@functools.lru_cache(maxsize=None)
def _validator(name: str):
    import jsonschema
    from referencing import Registry, Resource
    docs = [json.loads((_SCHEMAS / f).read_text()) for f in ("acp-extension-v1.json", "ucp-extension-v1.json")]
    registry = Registry().with_resources([(d["$id"], Resource.from_contents(d)) for d in docs])
    formats = jsonschema.FormatChecker(formats=())

    @formats.checks("uri", raises=ValueError)
    def _uri(value):  # the schemas' ``format: uri`` (jsonschema ships no checker without an extra package): an address that parses
        _parse(value)
        return True
    return jsonschema.Draft202012Validator({"$ref": f"{docs[0]['$id']}#/$defs/{name}"}, registry=registry, format_checker=formats)


def _check(name: str, instance, what: str) -> None:
    try:
        first = next(iter(sorted(_validator(name).iter_errors(_https(instance)), key=lambda e: list(map(str, e.absolute_path)))), None)
    except Exception as exc:  # noqa: BLE001 - an instance the validator cannot even walk is not valid
        raise ProfileError(f"{what} does not check ({type(exc).__name__})") from None
    if first is not None:
        raise ProfileError(f"{what} does not match the extension's schema: {'/'.join(map(str, first.absolute_path)) or '<root>'}: "
                           f"{first.message[:100]}")


def check_member(link) -> dict:
    """A session's ``evidence_link`` against the extension's ``session_member`` schema, or ProfileError."""
    _check("session_member", link, "the evidence_link")
    return link


def check_profile(doc, url: str | None = None) -> dict:
    """``doc`` as the evidence profile it must be (the extension's ``evidence_profile`` schema), or ProfileError. What a schema cannot
    say is checked here: ``record_kids`` name entries of ``keys``, and ``url`` (when given) carries the 128-bit token."""
    _check("evidence_profile", doc, "the evidence profile")
    if not set(doc["config"]["record_kids"]) <= {k["kid"] for k in doc["keys"]}:
        raise ProfileError("record_kids names entries of keys")
    if url is not None:
        try:
            path = _parse(url).path
        except ValueError:
            raise ProfileError("the profile's address is not an address") from None
        if not PROFILE_PATH.fullmatch(path):
            raise ProfileError("the profile's address does not carry a 128-bit random token")
    return doc
