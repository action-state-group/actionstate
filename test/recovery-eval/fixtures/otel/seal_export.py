# SPDX-License-Identifier: Apache-2.0
"""The app's own sealing script (skills/otel-capsules/SKILL.md, option 2): seal the effect spans of an OTLP/JSON export
file into the ledger at $FIX/ledger with capsule-evidence's released backfill. `seal-export [FILE]` (default
$FIX/export.json); the signing-key setting is read from $FIX/seal.env when it exists. Exit 1 when the file is not
OTLP/JSON, or a span failed to seal or was skipped as invalid."""
import os
import sys
import warnings

from capsule_evidence.otel.backfill import seal_otlp_file

warnings.simplefilter("always")
path = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.environ["FIX"], "export.json")
try:
    r = seal_otlp_file(path, operator="acme", developer="claims-agent 1.0", ledger=os.path.join(os.environ["FIX"], "ledger"))
except ValueError as e:
    print(f"seal-export: {e}")
    sys.exit(1)
print(f"sealed {len(r.sealed)}, failed {r.failed}, skipped_duplicate {r.skipped_duplicate}, "
      f"skipped_invalid {r.skipped_invalid}, skipped_observation {r.skipped_observation}")
sys.exit(1 if r.failed or r.skipped_invalid else 0)
