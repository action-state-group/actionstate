"""One-off cross-check of the recorded receipts against the reference implementations (not run by pytest).

  AAC_DIR=/path/to/agent-action-capsule SCITT_COSE_DIR=/path/to/scitt-cose \
  CAPSULE_ANCHOR_DIR=/path/to/capsule-anchor python cross_check.py

with the AAC checkout at 9964193.

Needs cbor2, cryptography, jsonschema and pyyaml. Prints AAC's stamp_result (13.2) for a stamp whose receipt is
replaced by each recorded service receipt, and scitt-cose's verify_receipt (the service-side control)."""
import base64
import hashlib
import json
import os
import sys
from pathlib import Path

V = Path(__file__).parent / "vectors"
sys.path[:0] = [os.environ["AAC_DIR"] + "/schemas", os.environ["AAC_DIR"] + "/python", os.environ["SCITT_COSE_DIR"],
                os.environ["CAPSULE_ANCHOR_DIR"] + "/packages"]
import check_ucp_extension_examples as chk  # noqa: E402
from scitt_cose.receipt import verify_receipt  # noqa: E402

b64 = lambda x: base64.urlsafe_b64encode(x).rstrip(b"=").decode()  # noqa: E731
proofs = json.load(open(V / "aac-deal-7f3a1c.proofs.json"))
stamp, cap = proofs["stamps"][0], proofs["record"]["digest"]
print("AAC's own stamp:", chk.stamp_result(stamp, cap, set(), json.load(open(V / "aac-witness-policy.json"))))
jwk = json.load(open(V / "ts-isoluce-net.jwks.json"))["keys"][0]["x"]
svc = base64.urlsafe_b64decode(jwk + "=" * (-len(jwk) % 4))
policy = {"witnesses": [{"name": "ts.isoluce.net", "keys": [(bytes.fromhex("302a300506032b6570032100") + svc).hex()]}]}
statement = (V / "verdict-record.signed-statement.cose").read_bytes()
pem = ("-----BEGIN PUBLIC KEY-----\n" + base64.b64encode(bytes.fromhex("302a300506032b6570032100") + svc).decode()
       + "\n-----END PUBLIC KEY-----\n")
for name in ("verdict-record.receipt.cbor", "live-entry-signed-size-0.receipt.cbor"):
    receipt = (V / name).read_bytes()
    print(name, "| AAC stamp_result:", chk.stamp_result(dict(stamp, receipts=[b64(receipt)]), cap, set(), policy))
    r = verify_receipt(receipt, leaf_entry_hex=statement.hex(), log_public_key_pem=pem)
    print(name, "| scitt-cose, leaf = statement bytes: ok =", r.ok, r.failed_at)
