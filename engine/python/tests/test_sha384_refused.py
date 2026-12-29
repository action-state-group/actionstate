# SPDX-License-Identifier: Apache-2.0
"""A record that declares SHA-384 and carries a SHA-256 id is refused
(actionstate#4092), by ``verify`` and by the signature check."""
from __future__ import annotations

import hashlib
import json

from agent_action_capsule.canonical import jcs
from agent_action_capsule.producer_envelope import verify_record_signature
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from scitt_cose.cose_sign1 import sign_sign1
from test_cli_bundle import FIXTURE_LEDGER

from capsule_engine.cli.main import main

RECORD = json.loads(FIXTURE_LEDGER.read_text().splitlines()[0])


def signed(extra: dict) -> dict:
    """``RECORD`` with ``extra``, under a SHA-256 id and signed over it."""
    record = {k: v for k, v in RECORD.items() if k not in ("capsule_id", "signature", "key_id")}
    record.update(extra)
    capsule_id = hashlib.sha256(jcs(record)).hexdigest()
    key = Ed25519PrivateKey.from_private_bytes(bytes(32))
    public = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    pem = key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8,
                            serialization.NoEncryption())
    envelope = sign_sign1(bytes.fromhex(capsule_id), alg="EdDSA", private_key_pem=pem,
                          protected={3: "application/agent-action-capsule-id", 4: public}, unprotected={})
    record.update(capsule_id=capsule_id, signature=envelope.hex(), key_id=public.hex())
    return record


def verify(tmp_path, record: dict) -> int:
    path = tmp_path / "bundle.json"
    path.write_text(json.dumps({"records": [record]}))
    return main(["verify", "--bundle", str(path)])


def test_the_same_record_signed_again_verifies(tmp_path):
    record = signed({})
    assert verify(tmp_path, record) == 0
    assert verify_record_signature(record, None)[0] == "authored"


def test_a_record_that_declares_sha384_is_refused(tmp_path, capsys):
    record = signed({"digest_alg": "SHA-384"})
    assert verify(tmp_path, record) == 1
    assert "digest_alg" in capsys.readouterr().out
    assert verify_record_signature(record, None)[0] == "invalid"
