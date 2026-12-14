# SPDX-License-Identifier: Apache-2.0
"""HTTP message signatures (RFC 9421, the one profile this demo needs) for the buyer-to-seller MCP calls.

The buyer signs every HTTP request with its own deal key (the Ed25519 key its capsulectl records are signed under, whose
``key_id`` is that public key in hex: evidencebook ``signer.go`` ``KeyID``). The request carries the key itself as the
signature's ``keyid``, so a seller verifies it with nothing but the request; :mod:`seller_mcp` then binds that key to
the deal by the ``key_id`` inside the buyer's offer.

What is signed: ``@method``, ``@target-uri`` and ``content-digest`` (SHA-256 of the body), with ``created`` (a request
older or newer than :data:`SKEW_S` is refused) and ``keyid``. Nothing here decides who may do what: it only says which key
made the request."""
from __future__ import annotations

import base64
import hashlib
import re
import time

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey

SKEW_S = 300
LABEL = "sig1"
COMPONENTS = '("@method" "@target-uri" "content-digest")'
_INPUT = re.compile(r'sig1=\("@method" "@target-uri" "content-digest"\);created=(\d{1,12});keyid="([0-9a-f]{64})";alg="ed25519"')


class BadSignature(Exception):
    """The request carries no valid signature (the reason is in the message, for the seller's log)."""


def digest_of(body: bytes) -> str:
    return "sha-256=:" + base64.b64encode(hashlib.sha256(body).digest()).decode() + ":"


def _base(method: str, target_uri: str, content_digest: str, params: str) -> bytes:
    return (f'"@method": {method.upper()}\n"@target-uri": {target_uri}\n"content-digest": {content_digest}\n'
            f'"@signature-params": {params}').encode()


def key_id_of(private: Ed25519PrivateKey) -> str:
    from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat
    return private.public_key().public_bytes(Encoding.Raw, PublicFormat.Raw).hex()


def private_from_seed(seed_hex: str) -> Ed25519PrivateKey:
    return Ed25519PrivateKey.from_private_bytes(bytes.fromhex(seed_hex.strip()))


def sign(private: Ed25519PrivateKey, method: str, target_uri: str, body: bytes, now: int | None = None) -> dict[str, str]:
    """The headers that make this request signed: ``Content-Digest``, ``Signature-Input`` and ``Signature``."""
    cd = digest_of(body)
    params = f'{COMPONENTS};created={int(time.time() if now is None else now)};keyid="{key_id_of(private)}";alg="ed25519"'
    sig = private.sign(_base(method, target_uri, cd, params))
    return {"Content-Digest": cd, "Signature-Input": f"{LABEL}={params}",
            "Signature": f"{LABEL}=:{base64.b64encode(sig).decode()}:"}


def verify(method: str, target_uri: str, body: bytes, headers: dict[str, str], now: int | None = None) -> str:
    """The signer's key_id (64 hex) when the request's signature verifies under the key it names; else raises
    :class:`BadSignature`. ``headers`` has lower-case names."""
    sig_input, sig, cd = headers.get("signature-input", ""), headers.get("signature", ""), headers.get("content-digest", "")
    m = _INPUT.fullmatch(sig_input)
    s = re.fullmatch(r"sig1=:([A-Za-z0-9+/]+={0,2}):", sig)
    if not m or not s or not cd:
        raise BadSignature("the request is not signed in the form this endpoint takes")
    created, keyid = int(m.group(1)), m.group(2)
    if abs((time.time() if now is None else now) - created) > SKEW_S:
        raise BadSignature("the signature's time is too far from this computer's")
    if cd != digest_of(body):
        raise BadSignature("the content digest is not the body's")
    try:
        Ed25519PublicKey.from_public_bytes(bytes.fromhex(keyid)).verify(
            base64.b64decode(s.group(1)), _base(method, target_uri, cd, sig_input[len(LABEL) + 1:]))
    except (InvalidSignature, ValueError):
        raise BadSignature("the signature does not verify under the key it names") from None
    return keyid
