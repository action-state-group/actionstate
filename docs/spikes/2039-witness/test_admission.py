"""The test statement against the service's own registration policy (policy.py and cose.py of
Laurent-Lemonnier/dps-scitt-decision-layer, interop/registration-vectors/service, commit c2323c0), called as
a function with our test issuer as the only trust anchor: no HTTP request, no log. Set DPS_SERVICE_DIR to
that checkout's interop/registration-vectors/service; without it these tests skip."""
import base64
import hashlib
import json
import os
import sys
from pathlib import Path

import pytest

import statement

SERVICE = os.environ.get("DPS_SERVICE_DIR")
pytestmark = pytest.mark.skipif(not SERVICE, reason="DPS_SERVICE_DIR not set")


@pytest.fixture
def policy(tmp_path):
    sys.path.insert(0, SERVICE)
    from scitt import policy as p
    f = tmp_path / "anchors.json"
    f.write_text(json.dumps([{"kid": statement.KID.decode(), "holder": "eb-2039 test issuer",
                              "public_key_pem": statement.public_pem().decode()}]))
    yield p, p.TrustAnchors(str(f))
    sys.path.remove(SERVICE)


# The test record: AAC's own deal record and the checkpoint of its log (vectors/ucp-extension, 9964193); the
# statement's payload is that checkpoint's digest, the 32 octets a stamp's receipt must be over (AAC 6.2.2).
_STAMP = json.load(open(Path(__file__).parent / "vectors" / "aac-deal-7f3a1c.proofs.json"))["stamps"][0]
DIGEST = hashlib.sha256(base64.urlsafe_b64decode(_STAMP["checkpoint"] + "=" * (-len(_STAMP["checkpoint"]) % 4))).digest()


def test_statement_is_admitted_and_registered_unchanged(policy):
    p, anchors = policy
    raw = statement.signed_statement(DIGEST)
    registered, meta = p.evaluate(raw, anchors, "reject")
    assert registered == raw and meta["issuer_verified"] and meta["iss"] == statement.ISSUER


def test_unenrolled_issuer_is_refused(policy):
    p, _ = policy
    raw = statement.signed_statement(DIGEST)
    with pytest.raises(p.Rejected, match="no configured trust anchor"):
        p.evaluate(raw, p.TrustAnchors(None), "reject")
