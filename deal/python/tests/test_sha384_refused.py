# SPDX-License-Identifier: Apache-2.0
"""A record that declares SHA-384 and carries a SHA-256 id and a good
signature over it is refused (actionstate#4092)."""
from __future__ import annotations

import hashlib
import json
from pathlib import Path

import pytest
from agent_action_capsule.canonical import jcs
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from scitt_cose.cose_sign1 import sign_sign1

from actionstate_deal.v1 import StageError
from actionstate_deal.v1 import sent as v1sent

TESTDATA = Path(__file__).resolve().parents[3] / "testdata" / "deal-v1"
PAIR = next(c["pair"] for c in json.loads((TESTDATA / "decline" / "vectors.json").read_text())["cases"]
            if c["valid"] and c.get("offer") is None)


def signed(extra: dict) -> bytes:
    """``PAIR`` with ``extra`` in its Capsule, under a SHA-256 id and signed again."""
    record = {k: v for k, v in PAIR["record"].items() if k not in ("capsule_id", "signature", "key_id")}
    record.update(extra)
    capsule_id = hashlib.sha256(jcs(record)).hexdigest()
    key = Ed25519PrivateKey.from_private_bytes(bytes(32))
    public = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    pem = key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8,
                            serialization.NoEncryption())
    envelope = sign_sign1(bytes.fromhex(capsule_id), alg="EdDSA", private_key_pem=pem,
                          protected={3: "application/agent-action-capsule-id", 4: public}, unprotected={})
    record.update(capsule_id=capsule_id, signature=envelope.hex(), key_id=public.hex())
    return json.dumps({"record": record, "agent_input": PAIR["agent_input"]}).encode()


def test_the_same_record_signed_again_is_read():
    v1sent.verify_sent(signed({}))


def test_a_record_that_declares_sha384_is_refused():
    with pytest.raises(StageError, match="digest_alg"):
        v1sent.verify_sent(signed({"digest_alg": "SHA-384"}))
