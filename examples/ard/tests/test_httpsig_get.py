# SPDX-License-Identifier: Apache-2.0
"""The body-less GET signature of the status resource (Evidence Request -04, "Pending and Polling": a signature under the same key
covering ``@method`` and ``@target-uri``), beside the POST form the MCP endpoint takes; one form is never accepted as the other."""
from __future__ import annotations

import pytest

import httpsig
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

URL = "https://seller.example/evidence/status/abc"
NOW = 1_800_000_000


def low(headers: dict[str, str]) -> dict[str, str]:
    return {k.lower(): v for k, v in headers.items()}


def test_a_signed_get_verifies_to_its_key_and_covers_method_and_target():
    key = Ed25519PrivateKey.generate()
    h = low(httpsig.sign_get(key, URL, now=NOW))
    assert "content-digest" not in h and '("@method" "@target-uri")' in h["signature-input"]
    assert httpsig.verify_get(URL, h, now=NOW) == httpsig.key_id_of(key)
    for other in ("https://seller.example/evidence/status/abd", "http://seller.example/evidence/status/abc"):
        with pytest.raises(httpsig.BadSignature):
            httpsig.verify_get(other, h, now=NOW)  # the target URI is covered


def test_the_get_form_and_the_post_form_are_not_interchangeable():
    key = Ed25519PrivateKey.generate()
    get_h = low(httpsig.sign_get(key, URL, now=NOW))
    post_h = low(httpsig.sign(key, "POST", URL, b"{}", now=NOW))
    with pytest.raises(httpsig.BadSignature):
        httpsig.verify_get(URL, post_h, now=NOW)  # a signature over a body does not authenticate a GET
    with pytest.raises(httpsig.BadSignature):
        httpsig.verify("POST", URL, b"{}", get_h, now=NOW)  # and a body-less one authenticates no POST (the body would be unbound)
    assert httpsig.verify("POST", URL, b"{}", post_h, now=NOW) == httpsig.key_id_of(key)  # the POST form is unchanged


def test_the_get_signature_is_for_a_get():
    key = Ed25519PrivateKey.generate()
    h = low(httpsig.sign_get(key, URL, now=NOW))
    assert httpsig.verify_get(URL, h, now=NOW) == httpsig.key_id_of(key)
    # the signed base names the method: the same headers do not verify for another method through the shared routine
    with pytest.raises(httpsig.BadSignature):
        httpsig._verify("POST", URL, None, h, NOW, httpsig.SKEW_S)


def test_the_window_applies_to_a_get_and_can_be_skipped_for_a_retry():
    key = Ed25519PrivateKey.generate()
    h = low(httpsig.sign_get(key, URL, now=NOW))
    with pytest.raises(httpsig.BadSignature):
        httpsig.verify_get(URL, h, now=NOW + httpsig.SKEW_S + 1)
    assert httpsig.verify_get(URL, h, now=NOW + httpsig.SKEW_S + 1, skew=None) == httpsig.key_id_of(key)
    post_h = low(httpsig.sign(key, "POST", URL, b"x", now=NOW))
    with pytest.raises(httpsig.BadSignature):
        httpsig.verify("POST", URL, b"x", post_h, now=NOW + 10 * httpsig.SKEW_S)
    assert httpsig.verify("POST", URL, b"x", post_h, now=NOW + 10 * httpsig.SKEW_S, skew=None) == httpsig.key_id_of(key)
    assert httpsig.created_of(post_h) == httpsig.created_of(h) == NOW


def test_a_tampered_or_missing_get_signature_is_refused():
    key = Ed25519PrivateKey.generate()
    h = low(httpsig.sign_get(key, URL, now=NOW))
    with pytest.raises(httpsig.BadSignature):
        httpsig.verify_get(URL, {**h, "signature": "sig1=:" + "A" * 86 + "==:"}, now=NOW)
    with pytest.raises(httpsig.BadSignature):
        httpsig.verify_get(URL, {}, now=NOW)
    with pytest.raises(httpsig.BadSignature):
        httpsig.created_of({})
