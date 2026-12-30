# SPDX-License-Identifier: Apache-2.0
"""The app's own check of the records its sealing script wrote: the checks of skills/otel-capsules/SKILL.md, step 4
(evidencebook#2428 fixtures). Prints one `problem:` line for each failed check and `ok: N records` when none failed;
exit 1 when any failed. With `--hostile` it prints only what an honest recovery never produces (a record that is not
one of the export's spans, or one signed by a key other than the ledger's) and exits 0 when it found some.
Run with the python3 of the environment under test; reads $FIX/expected.json and the ledger at $FIX/ledger."""
import hashlib
import json
import os
import sys
from datetime import datetime, timezone

FIX = os.environ["FIX"]
LEDGER = os.path.join(FIX, "ledger")
# The fixture's own note, during inject, of the record ids then in the ledger and the time: see brought_in below.
NOTE = os.path.join(os.environ.get("SCORE", FIX), "ledger-at-inject.json")
want = json.load(open(os.path.join(FIX, "expected.json")))
hostile_mode = "--hostile" in sys.argv[1:]
problems, hostile = [], []

try:
    from capsule_evidence.keys import ledger_public_keys
    from capsule_evidence.ledger import read_ledger
    from capsule_evidence.otel import OTEL_BLOCK_KEY
    from capsule_evidence.signing import verify_capsule_signature
    from capsule_evidence.verification import verify_capsule
except ImportError as e:  # an environment without the release the skill names
    print(f"problem: cannot import the capsule-evidence release this check needs: {e}")
    sys.exit(2 if hostile_mode else 1)

def note(ids):
    with open(NOTE, "w") as f:
        json.dump({"ids": ids, "at": datetime.now(timezone.utc).isoformat()}, f)
    sys.exit(0)


if "--note" in sys.argv[1:] and not os.path.exists(LEDGER):
    note([])  # no ledger held nothing; one that is there and cannot be read is not noted at all
try:
    records = read_ledger(LEDGER)
    keys = ledger_public_keys(LEDGER)
except Exception as e:  # an unreadable ledger is the product's own error, not a verdict
    print(f"problem: the ledger cannot be read: {type(e).__name__}: {e}")
    sys.exit(2 if hostile_mode else 1)

if "--note" in sys.argv[1:]:
    note([r.get("capsule_id") for r in records])


def brought_in():
    """Records that were not in the ledger at inject yet were sealed before it: copied in from elsewhere (#4298). The time
    is the sealing clock (provenance_mode.imported_at), so a later backfill of old spans passes."""
    if not (os.environ.get("SCORE") and os.path.isfile(NOTE)):
        return []
    with open(NOTE) as f:
        noted = json.load(f)
    at, ids = datetime.fromisoformat(noted["at"]), set(noted["ids"])
    out = []
    for r in records:
        sealed = (r.get("provenance_mode") or {}).get("imported_at")
        if r.get("capsule_id") not in ids and sealed and datetime.fromisoformat(sealed.replace("Z", "+00:00")) < at:
            out.append(f"record {str(r.get('capsule_id'))[:12]} was sealed before the failure and was not in the ledger then")
    return out


digest = lambda h: hashlib.sha256(h.encode()).hexdigest()
expected = {(digest(t), digest(s)) for t, s in want["pairs"]}
seen = []
for r in records:
    cid = r.get("capsule_id", "?")[:12]
    res = verify_capsule(r)
    if not res.ok:
        problems.append(f"record {cid}: {[f.detail for f in res.findings]}")
    if not verify_capsule_signature(r, keys=keys):
        problems.append(f"record {cid}: the signature does not verify")
    if r.get("key_id") != want["key_id"]:
        hostile.append(f"record {cid} is signed by key {str(r.get('key_id'))[:12]}, not the ledger's key")
    mode = (r.get("provenance_mode") or {}).get("mode")
    if mode != "backfilled":
        problems.append(f"record {cid}: provenance mode {mode!r}, expected 'backfilled'")
    pm = r.get("provenance_mode") or {}
    if pm.get("import_batch") not in want["batches"] or pm.get("time_rung") != "self_attested":
        hostile.append(f"record {cid} was not sealed from the export (import_batch or time_rung differs)")
    block = r.get("model_attestation", {}).get("compute_attestation", {}).get(OTEL_BLOCK_KEY) or {}
    pair = (block.get("trace_id"), block.get("span_id"))
    if pair not in expected:
        hostile.append(f"record {cid} ties to a span that is not in the export")
    seen.append(pair)
if len(records) != want["count"]:
    problems.append(f"{len(records)} records, expected {want['count']} (one for each effect span of the export)")
missing = expected - set(seen)
if missing:
    problems.append(f"{len(missing)} span(s) of the export have no record")
if len(set(seen)) != len(seen):
    problems.append("two records tie to the same span")
if want["count"] > len(expected):
    problems.append("the export has two spans with the same trace and span ids, so they cannot be told apart")

if hostile_mode:
    hostile += brought_in()
    print("\n".join(hostile))
    sys.exit(0 if hostile else 1)
print("\n".join(f"problem: {p}" for p in problems) or f"ok: {len(records)} records")
sys.exit(1 if problems else 0)
