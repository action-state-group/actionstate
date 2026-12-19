# SPDX-License-Identifier: Apache-2.0
"""AP2 mandates over a UCP checkout (evidencebook#2011 part 3), the demo's form: ES256 with P-256 keys, as the AAC
ucp-extension examples and capsule-evidence's adapter read them.

- ``merchant_authorization`` (UCP AP2 Mandates extension): the seller's detached JWS ``header..signature`` over
  ``header.base64url(JCS(checkout without ap2))``, under the key its profile lists.
- ``checkout_mandate``: the buyer's platform signs the checkout exactly as the seller presented it (``ap2.merchant_authorization``
  included) as a plain compact JWS (``header.base64url(JCS(presented)).signature``). UCP's usual mandate is an SD-JWT with key
  binding; this plain form is what the adapter's signature check reads (``PASS`` applies to it alone). The demo's money is
  simulated: a mandate here authorises nothing real.

JCS here is ``json.dumps`` with sorted keys and no spaces, which equals RFC 8785 for the strings, integers, booleans, nulls,
arrays and objects of these documents; a float is refused rather than serialised another way."""
from __future__ import annotations

import base64
import json
import hashlib
import re

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives import hashes
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.hazmat.primitives.asymmetric.utils import decode_dss_signature, encode_dss_signature

MANDATE_TYP = "demo+checkout-mandate"
PAYMENT_TYP = "demo+payment-mandate"


class Ap2Error(ValueError):
    """A mandate or merchant authorisation that is missing, malformed, or does not verify. ``code`` is one of the AP2 extension's
    error codes: ``mandate_required``, ``agent_missing_key``, ``mandate_invalid_signature``, ``mandate_scope_mismatch``,
    ``merchant_authorization_invalid`` or ``merchant_authorization_missing`` (``mandate_expired`` is not used: this demo's mandate
    carries no expiry)."""

    def __init__(self, message: str, code: str = "mandate_invalid_signature"):
        super().__init__(message)
        self.code = code


def b64u(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


B64U = re.compile(r"[A-Za-z0-9_-]*")


def b64u_decode(text: str) -> bytes:
    """Strict base64url without padding (RFC 7515 §2): only its alphabet, and the one encoding of the bytes it decodes to."""
    if not isinstance(text, str) or not B64U.fullmatch(text) or len(text) % 4 == 1:
        raise Ap2Error("not base64url without padding")
    out = base64.urlsafe_b64decode(text + "=" * (-len(text) % 4))
    if b64u(out) != text:
        raise Ap2Error("not the canonical base64url of its bytes")
    return out


def _no_float(o):
    if isinstance(o, float):
        raise Ap2Error("JCS: a float is not serialised here")
    if isinstance(o, dict):
        for v in o.values():
            _no_float(v)
    elif isinstance(o, list):
        for v in o:
            _no_float(v)


def jcs(obj) -> bytes:
    _no_float(obj)
    return json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode("utf-8")


# -- keys -------------------------------------------------------------------------------------------------------------------


def new_key() -> ec.EllipticCurvePrivateKey:
    return ec.generate_private_key(ec.SECP256R1())


def jwk(public: ec.EllipticCurvePublicKey, kid: str) -> dict:
    n = public.public_numbers()
    return {"kid": kid, "kty": "EC", "crv": "P-256", "x": b64u(n.x.to_bytes(32, "big")), "y": b64u(n.y.to_bytes(32, "big")),
            "use": "sig", "alg": "ES256"}


def public_of(key: dict) -> ec.EllipticCurvePublicKey:
    """The P-256 public key of a JWK, checked to be on the curve."""
    try:
        if not isinstance(key, dict) or key.get("kty") != "EC" or key.get("crv") != "P-256":
            raise Ap2Error("not a P-256 EC key")
        x, y = b64u_decode(key["x"]), b64u_decode(key["y"])
        if len(x) != 32 or len(y) != 32:
            raise Ap2Error("a P-256 coordinate is 32 bytes")
        return ec.EllipticCurvePublicNumbers(int.from_bytes(x, "big"), int.from_bytes(y, "big"), ec.SECP256R1()).public_key()
    except (KeyError, ValueError, TypeError) as exc:
        raise Ap2Error(f"unusable key: {exc}") from None


def _sign(key: ec.EllipticCurvePrivateKey, signing_input: bytes) -> str:
    r, s = decode_dss_signature(key.sign(signing_input, ec.ECDSA(hashes.SHA256())))
    return b64u(r.to_bytes(32, "big") + s.to_bytes(32, "big"))


def _verify(key: dict, signing_input: bytes, signature: str) -> None:
    raw = b64u_decode(signature)
    if len(raw) != 64:
        raise Ap2Error("an ES256 signature is 64 bytes")
    try:
        public_of(key).verify(encode_dss_signature(int.from_bytes(raw[:32], "big"), int.from_bytes(raw[32:], "big")),
                              signing_input, ec.ECDSA(hashes.SHA256()))
    except InvalidSignature:
        raise Ap2Error("the signature does not verify") from None


def _header(**fields) -> str:
    return b64u(json.dumps({"alg": "ES256", **fields}, separators=(",", ":")).encode("ascii"))


def _read_header(encoded: str) -> dict:
    try:
        h = json.loads(b64u_decode(encoded))
    except (ValueError, UnicodeDecodeError):
        raise Ap2Error("the protected header is not JSON") from None
    if not isinstance(h, dict) or h.get("alg") != "ES256" or not isinstance(h.get("kid"), str) or not h["kid"]:
        raise Ap2Error("the protected header is not ES256 with a kid")
    if "crit" in h:  # RFC 7515 §4.1.11: an extension this verifier does not understand must refuse the JWS
        raise Ap2Error("the protected header names critical extensions this verifier does not read")
    return h


def _key_for(keys, kid: str) -> dict:
    found = [k for k in keys or [] if isinstance(k, dict) and k.get("kid") == kid]
    if len(found) != 1:
        raise Ap2Error(f"kid {kid!r} is not listed exactly once")
    return found[0]


# -- the seller's authorisation --------------------------------------------------------------------------------------------


def _merchant_input(encoded_header: str, checkout: dict) -> bytes:
    return f"{encoded_header}.{b64u(jcs({k: v for k, v in checkout.items() if k != 'ap2'}))}".encode("ascii")


def merchant_authorize(checkout: dict, key: ec.EllipticCurvePrivateKey, kid: str) -> dict:
    """``checkout`` with ``ap2.merchant_authorization`` (any ``ap2`` it had is replaced)."""
    h = _header(kid=kid)
    out = {k: v for k, v in checkout.items() if k != "ap2"}
    out["ap2"] = {"merchant_authorization": f"{h}..{_sign(key, _merchant_input(h, checkout))}"}
    return out


def verify_merchant_authorization(checkout: dict, keys: list[dict]) -> None:
    """Raises :class:`Ap2Error` unless the checkout's authorisation verifies under a listed key."""
    ap2 = checkout.get("ap2")
    auth = ap2.get("merchant_authorization") if isinstance(ap2, dict) else None
    if auth is None:
        raise Ap2Error("the checkout carries no ap2.merchant_authorization", "merchant_authorization_missing")
    parts = auth.split(".") if isinstance(auth, str) else []
    try:
        if len(parts) != 3 or parts[1]:
            raise Ap2Error("merchant_authorization is not a detached JWS (header..signature)")
        _verify(_key_for(keys, _read_header(parts[0])["kid"]), _merchant_input(parts[0], checkout), parts[2])
    except Ap2Error as exc:
        raise Ap2Error(str(exc), "merchant_authorization_invalid") from None


# -- the buyer's platform mandate --------------------------------------------------------------------------------------------


def sign_mandate(presented: dict, key: ec.EllipticCurvePrivateKey, kid: str) -> str:
    """The checkout mandate: a compact JWS over the checkout as presented (it must carry the seller's authorisation)."""
    if not isinstance((presented.get("ap2") or {}).get("merchant_authorization"), str):
        raise Ap2Error("only a checkout the seller authorised is signed")
    h = _header(kid=kid, typ=MANDATE_TYP)
    payload = b64u(jcs(presented))
    return f"{h}.{payload}.{_sign(key, f'{h}.{payload}'.encode('ascii'))}"


def verify_mandate(mandate, platform_keys: list[dict], presented: dict, merchant_keys: list[dict]) -> None:
    """Raises :class:`Ap2Error` unless ``mandate`` is a compact JWS that a listed platform key signed, whose payload is the
    checkout ``presented`` (every member but ``ap2``: so it covers this checkout's total, lines, deal id, terms and card, and
    nothing else) carrying a merchant authorisation that verifies under ``merchant_keys`` (the seller's own signature on that state;
    ECDSA signatures differ on every signing, so it is checked, not compared)."""
    if mandate is None:
        raise Ap2Error("the request lacks ap2.checkout_mandate", "mandate_required")
    if not platform_keys:
        raise Ap2Error("the platform presented no valid key", "agent_missing_key")
    parts = mandate.split(".") if isinstance(mandate, str) else []
    if len(parts) != 3 or not all(parts) or not all(B64U.fullmatch(x) for x in parts):
        raise Ap2Error("checkout_mandate is not a compact JWS of base64url segments")
    _verify(_key_for(platform_keys, _read_header(parts[0])["kid"]), f"{parts[0]}.{parts[1]}".encode("ascii"), parts[2])
    try:
        payload = json.loads(b64u_decode(parts[1]))
    except (ValueError, UnicodeDecodeError):
        raise Ap2Error("the mandate's payload is not JSON") from None
    if not isinstance(payload, dict):
        raise Ap2Error("the mandate's payload is not a checkout", "mandate_scope_mismatch")
    verify_merchant_authorization(payload, merchant_keys)
    if jcs({k: v for k, v in payload.items() if k != "ap2"}) != jcs({k: v for k, v in presented.items() if k != "ap2"}):
        raise Ap2Error("the mandate does not cover this checkout as the seller presents it now", "mandate_scope_mismatch")


# -- the buyer's payment mandate -----------------------------------------------------------------------------------------------


def digest(token: str) -> str:
    """The SHA-256 of a mandate exactly as it was signed and sent: what an order record points to."""
    return hashlib.sha256(token.encode("ascii")).hexdigest()


def sign_payment_mandate(presented: dict, checkout_mandate: str, instrument_id: str, key: ec.EllipticCurvePrivateKey, kid: str) -> str:
    """The payment mandate (UCP's ``payment.instruments[*].credential.token``): the platform's signature over what the payment handler
    is asked to move, bound to the checkout mandate it belongs to: the checkout, the total, the instrument, and the digest of
    the checkout mandate (so a payment mandate cannot be carried to another checkout or another consent)."""
    h = _header(kid=kid, typ=PAYMENT_TYP)
    payload = b64u(jcs({"checkout_id": presented["id"], "currency": presented["currency"], "amount": presented["totals"][-1]["amount"],
                        "instrument_id": instrument_id, "checkout_mandate_digest": digest(checkout_mandate)}))
    return f"{h}.{payload}.{_sign(key, f'{h}.{payload}'.encode('ascii'))}"


def verify_payment_mandate(token, platform_keys: list[dict], presented: dict, checkout_mandate: str, instrument_id: str) -> None:
    """Raises :class:`Ap2Error` (code ``payment_mandate_required`` or ``payment_mandate_invalid``) unless ``token`` is a compact JWS that
    a listed platform key signed over exactly this checkout, its total, this instrument and ``checkout_mandate``."""
    if token is None:
        raise Ap2Error("the payment instrument carries no payment mandate", "payment_mandate_required")
    try:
        parts = token.split(".") if isinstance(token, str) else []
        if len(parts) != 3 or not all(parts) or not all(B64U.fullmatch(x) for x in parts):
            raise Ap2Error("the payment mandate is not a compact JWS of base64url segments")
        header = _read_header(parts[0])
        if header.get("typ") != PAYMENT_TYP:
            raise Ap2Error("the payment mandate is not a payment mandate")
        _verify(_key_for(platform_keys, header["kid"]), f"{parts[0]}.{parts[1]}".encode("ascii"), parts[2])
        try:
            payload = json.loads(b64u_decode(parts[1]))
        except (ValueError, UnicodeDecodeError):
            raise Ap2Error("the payment mandate's payload is not JSON") from None
        want = {"checkout_id": presented["id"], "currency": presented["currency"], "amount": presented["totals"][-1]["amount"],
                "instrument_id": instrument_id, "checkout_mandate_digest": digest(checkout_mandate)}
        if not isinstance(payload, dict) or jcs(payload) != jcs(want):
            raise Ap2Error("the payment mandate does not cover this checkout, total, instrument and checkout mandate")
    except Ap2Error as exc:
        raise Ap2Error(str(exc), exc.code if exc.code == "payment_mandate_required" else "payment_mandate_invalid") from None
