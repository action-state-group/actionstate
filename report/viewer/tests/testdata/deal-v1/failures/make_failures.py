#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Writes the four edited copies of ../buyer-paid/keep-copy.bundle.json (capsule-viewer#557).

    python3 make_failures.py <out-dir>

Each edit is one change to the sealed buyer-paid copy; `capsulectl deal verify --bundle <file>` was then run on the
result and its printed answer is kept beside it (<name>.verify.json). The edits are deterministic.
"""

import copy
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
base = json.load(open(os.path.join(HERE, "..", "buyer-paid", "keep-copy.bundle.json")))
out = sys.argv[1] if len(sys.argv) > 1 else HERE


def write(name, bundle):
    with open(os.path.join(out, name + ".bundle.json"), "w") as f:
        json.dump(bundle, f, separators=(",", ":"), sort_keys=True)
        f.write("\n")


# 1. One sealed step edited after sealing: the payment record's amount changed from 4500 to 450 minor units.
t = copy.deepcopy(base)
paid = next(r for r in t["records"] if r.get("settlement"))
paid["settlement"]["amount"]["value"] = "450"
write("tampered", t)

# 2. A step missing: the payment record (step 2 of 3) is dropped and its digest is also removed from the
#    completeness certificate, so the copy hides the gap instead of leaving a dangling reference.
g = copy.deepcopy(base)
gone = next(r for r in g["records"] if r.get("settlement"))["capsule_id"]
g["records"] = [r for r in g["records"] if r["capsule_id"] != gone]
g["completeness_certificate"]["body_digests"] = [
    d for d in g["completeness_certificate"]["body_digests"] if d != gone
]
write("missing-step", g)

# 2b. The same step dropped without touching the certificate: graph_closure and per_record_membership fail but
#     interval_coverage passes, so the verifier names no cause (the page says so, never "missing").
d = copy.deepcopy(base)
d["records"] = [r for r in d["records"] if r["capsule_id"] != gone]
write("dropped-step", d)

# 3. The other side's signed agreement: one hex digit of the counterparty half's first record signature is changed.
h = copy.deepcopy(base)
rec = h["extensions"]["x-deal-v1-counterparty-half"]["bundle"]["records"][0]
sig = rec["signature"]
rec["signature"] = sig[:-2] + ("00" if sig[-2:] != "00" else "11")
write("failed-countersign", h)
