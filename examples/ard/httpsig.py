# SPDX-License-Identifier: Apache-2.0
"""HTTP message signatures (RFC 9421, the one profile this demo needs) for the buyer-to-seller MCP calls.

The buyer signs every HTTP request with its own deal key (the Ed25519 key its capsulectl records are signed under, whose
``key_id`` is that public key in hex: evidencebook ``signer.go`` ``KeyID``). The request carries the key itself as the
signature's ``keyid``, so a seller verifies it with nothing but the request; :mod:`seller_mcp` then binds that key to
the deal by the ``key_id`` inside the buyer's offer.

What is signed: ``@method``, ``@target-uri`` and ``content-digest`` (SHA-256 of the body), with ``created`` (a request
older or newer than :data:`SKEW_S` is refused) and ``keyid``. The body-less GET form (:func:`sign_get`, :func:`verify_get`: the
status resource of a deferred evidence request, Evidence Request -04 "Requester Authentication") covers ``@method`` and
``@target-uri`` only; a signature of one form is never accepted as the other. Nothing here decides who may do what: it only says
which key made the request."""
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
GET_COMPONENTS = '("@method" "@target-uri")'
_INPUT_GET = re.compile(r'sig1=\("@method" "@target-uri"\);created=(\d{1,12});keyid="([0-9a-f]{64})";alg="ed25519"')
_INPUT = re.compile(r'sig1=\("@method" "@target-uri" "content-digest"\);created=(\d{1,12});keyid="([0-9a-f]{64})";alg="ed25519"')


class BadSignature(Exception):
    """The request carries no valid signature (the reason is in the message, for the seller's log)."""


def digest_of(body: bytes) -> str:
    return "sha-256=:" + base64.b64encode(hashlib.sha256(body).digest()).decode() + ":"


def _base(method: str, target_uri: str, content_digest: str | None, params: str) -> bytes:
    cd = "" if content_digest is None else f'"content-digest": {content_digest}\n'
    return (f'"@method": {method.upper()}\n"@target-uri": {target_uri}\n{cd}"@signature-params": {params}').encode()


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


def created_of(headers: dict[str, str]) -> int:
    """The ``created`` of a signature that :func:`verify` accepted (either form)."""
    m = _INPUT.fullmatch(headers.get("signature-input", "")) or _INPUT_GET.fullmatch(headers.get("signature-input", ""))
    if not m:
        raise BadSignature("the request is not signed in the form this endpoint takes")
    return int(m.group(1))


def sign_get(private: Ed25519PrivateKey, target_uri: str, now: int | None = None) -> dict[str, str]:
    """The headers that sign a body-less GET (``@method`` and ``@target-uri`` only): ``Signature-Input`` and ``Signature``."""
    params = f'{GET_COMPONENTS};created={int(time.time() if now is None else now)};keyid="{key_id_of(private)}";alg="ed25519"'
    sig = private.sign(_base("GET", target_uri, None, params))
    return {"Signature-Input": f"{LABEL}={params}", "Signature": f"{LABEL}=:{base64.b64encode(sig).decode()}:"}


def verify_get(target_uri: str, headers: dict[str, str], now: int | None = None, skew: int | None = SKEW_S) -> str:
    """The signer's key_id of a GET signed by :func:`sign_get` (a POST-form signature is refused); see :func:`verify`."""
    return _verify("GET", target_uri, None, headers, now, skew)


def verify(method: str, target_uri: str, body: bytes, headers: dict[str, str], now: int | None = None,
           skew: int | None = SKEW_S) -> str:
    """The signer's key_id (64 hex) when the request's signature verifies under the key it names; else raises
    :class:`BadSignature`. ``headers`` has lower-case names. ``skew=None`` skips the ``created`` window only (a retry of a request
    already answered is judged by its digest, not by the clock: Evidence Request -04 "Retries and Replay")."""
    return _verify(method, target_uri, body, headers, now, skew)


def verify_digest(method: str, target_uri: str, headers: dict[str, str], body: bytes | None = None) -> str:
    """:func:`verify` of a kept request, with no time window: without ``body`` the signature is checked over the content digest
    alone, which says nothing about any body; with it, the digest must be its own."""
    return _verify(method, target_uri, body, headers, None, None, digest_only=True)


def _verify(method: str, target_uri: str, body: bytes | None, headers: dict[str, str], now: int | None, skew: int | None,
            digest_only: bool = False) -> str:
    sig_input, sig, cd = headers.get("signature-input", ""), headers.get("signature", ""), headers.get("content-digest", "")
    get_form = body is None and not digest_only
    m = (_INPUT_GET if get_form else _INPUT).fullmatch(sig_input)
    s = re.fullmatch(r"sig1=:([A-Za-z0-9+/]+={0,2}):", sig)
    if not m or not s or (not get_form and not cd):
        raise BadSignature("the request is not signed in the form this endpoint takes")
    created, keyid = int(m.group(1)), m.group(2)
    if skew is not None and abs((time.time() if now is None else now) - created) > skew:
        raise BadSignature("the signature's time is too far from this computer's")
    if not get_form and body is not None and cd != digest_of(body):
        raise BadSignature("the content digest is not the body's")
    try:
        Ed25519PublicKey.from_public_bytes(bytes.fromhex(keyid)).verify(
            base64.b64decode(s.group(1)), _base(method, target_uri, None if get_form else cd, sig_input[len(LABEL) + 1:]))
    except (InvalidSignature, ValueError):
        raise BadSignature("the signature does not verify under the key it names") from None
    return keyid
