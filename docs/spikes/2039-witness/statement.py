"""The W1 test statement: a Signed Statement (RFC 9943) whose payload is only the 32-octet checkpoint digest
of a test record's log, under a throwaway test issuer. The issuer key is derived from a public label, is
a test key and protects nothing; the live statement is signed only by a key the service admits."""
import hashlib

import cbor2
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives.serialization import Encoding, PublicFormat

ISSUER = "https://evidencebook.example/eb-2039-test-issuer"
SUBJECT = "eb-2039-witness-spike"
KID = b"eb-2039-test-issuer-1"  # the service looks a kid up as UTF-8 text in its trust-anchor list


def test_issuer_key() -> Ed25519PrivateKey:
    return Ed25519PrivateKey.from_private_bytes(hashlib.sha256(b"evidencebook#2039 test issuer, not a secret").digest())


def public_pem() -> bytes:
    return test_issuer_key().public_key().public_bytes(Encoding.PEM, PublicFormat.SubjectPublicKeyInfo)


def signed_statement(checkpoint_digest: bytes, key: Ed25519PrivateKey | None = None) -> bytes:
    """COSE_Sign1 tag 18, alg Ed25519 (-19, RFC 9864), kid, CWT_Claims {iss, sub}, payload the digest, empty
    unprotected header (so the registered bytes are the submitted bytes)."""
    assert len(checkpoint_digest) == 32
    key = key or test_issuer_key()
    protected = cbor2.dumps({1: -19, 4: KID, 15: {1: ISSUER, 2: SUBJECT}})
    to_sign = cbor2.dumps(["Signature1", protected, b"", checkpoint_digest])
    return cbor2.dumps(cbor2.CBORTag(18, [protected, {}, checkpoint_digest, key.sign(to_sign)]))
