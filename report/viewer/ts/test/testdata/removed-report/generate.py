# SPDX-License-Identifier: Apache-2.0
"""Writes verdicts.json: what `capsulectl deal verify --bundle` says of a deal
copy with its report members removed, alone and in pairs (actionstate#4165).

    go -C deal/go build -o /tmp/capsulectl-deal ./cmd/capsulectl-deal
    python3 report/viewer/ts/test/testdata/removed-report/generate.py /tmp/capsulectl-deal

deal-removed-report.test.ts applies each case's removals to the same fixture
and compares the page with the verdict here.
"""

import copy
import itertools
import json
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
FIXTURES = os.path.join(HERE, "..", "..", "..", "..", "tests", "testdata", "receipt")

# A path's step is a member name, "*" (every element of an array) or
# {"capsule_id": id} (that element of an array).
X = ["extensions", "x-deal-report/v0"]
CADENCE = ["extensions", "x-cadence-witness/v0"]
SECTION = ["extensions", "x-deal-v0"]
POINTER = SECTION + ["sealed_report"]
HEADERS = ["records", "*", "evidence_record_header"]
SALE = ["extensions", "x-deal-sale/v0"]
DEAL_TESTDATA = os.path.join(
    HERE, "..", "..", "..", "..", "..", "..", "deal", "go", "internal", "deal", "testdata"
)
# No words for a sale section on a copy whose report holds: it need only not say passed.
NOT_PASSED = "not passed"


def load(base):
    if base.startswith("sale:"):
        path = os.path.join(DEAL_TESTDATA, base[len("sale:") :])
    else:
        path = os.path.join(FIXTURES, base + ".bundle.json")
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def members(base):
    if base == "main-standalone-keep":
        return {
            "report": X,
            "report.record": X + ["record"],
            "report.agent_input": X + ["agent_input"],
            "report.record.signature": X + ["record", "signature"],
            "report.record.key_id": X + ["record", "key_id"],
            "cadence": CADENCE,
            "section": SECTION,
            "sealed_report": POINTER,
            "step headers": HEADERS,
            "disclosures": ["disclosures"],
        }
    report = load(base)["extensions"]["x-deal-v0"]["sealed_report"]
    record = {"capsule_id": report}
    return {
        "report record": ["records", record],
        "report payload": ["disclosures", report, "agent_input"],
        "report signature": ["records", record, "signature"],
        "cadence": CADENCE,
        "section": SECTION,
        "sealed_report": POINTER,
        "step headers": HEADERS,
        "disclosures": ["disclosures"],
    }


def remove(node, path):
    head, rest = path[0], path[1:]
    if isinstance(node, list):
        chosen = [
            i for i, e in enumerate(node) if head == "*" or e.get("capsule_id") == head["capsule_id"]
        ]
        if not rest:
            for i in reversed(chosen):
                del node[i]
        for i in chosen if rest else []:
            remove(node[i], rest)
    elif head in node:
        if rest:
            remove(node[head], rest)
        else:
            del node[head]


def put(node, path, value):
    for step in path[:-1]:
        node = node[step]
    node[path[-1]] = value


def claimed_sale_cases():
    """(base, removed paths, set [path, value] pairs, what the page must do)."""
    keep, buyer = "main-standalone-keep", "main-buyer-keep"
    claim = [SALE, {}]
    empty = [SECTION, {}]
    cases = [
        (keep, [X, CADENCE], [empty, claim], None),
        (keep, [X], [empty, claim], None),
        (keep, [], [claim], NOT_PASSED),
        (keep, [X, CADENCE, SECTION], [claim], NOT_PASSED),
        (buyer, [], [claim], NOT_PASSED),
        (buyer, [CADENCE], [claim], NOT_PASSED),
    ]
    honest = [
        "sale:deal-verify/sale.json",
        "sale:v0-old-copies/sale.json",
        "sale:deal/v0-sale-store/sale-bundle.json",
    ]
    cases += [(base, [], [], None) for base in honest]
    cases += [("sale:deal-verify/sale.json", [SALE], [], None)]
    return cases


def nested(a, b):
    n = min(len(a), len(b))
    return a[:n] == b[:n]


def verify(binary, bundle, home):
    path = os.path.join(home, "case.json")
    with open(path, "w", encoding="utf-8") as f:
        json.dump(bundle, f, ensure_ascii=False)
    p = subprocess.run(
        [binary, "verify", "--bundle", path],
        capture_output=True,
        text=True,
        env=dict(os.environ, HOME=home),
        stdin=subprocess.DEVNULL,
        timeout=60,
    )
    start = p.stdout.find("{")
    out = json.JSONDecoder().raw_decode(p.stdout[start:])[0] if start >= 0 else {}
    if "verdict" not in out:
        # Only verify's own refusal of the input is a result; a crash, a
        # usage error or no output is a failed run, never a row.
        if p.returncode != 2 or out.get("error_class") != "invalid_input" or "bundle" not in out.get("error", ""):
            raise RuntimeError(f"deal verify did not run: exit {p.returncode}: {p.stdout}{p.stderr}")
        return {"verdict": "REFUSED", "exit": p.returncode, "findings": []}
    findings = sorted(
        {f for e in out.get("extensions", []) if e.get("status") == "fail" for f in e.get("findings", [])}
    )
    return {"verdict": out["verdict"], "exit": p.returncode, "findings": findings}


def main():
    binary = os.path.abspath(sys.argv[1])
    cases = []
    with tempfile.TemporaryDirectory() as home:
        for base in ["main-standalone-keep", "main-buyer-keep"]:
            named = members(base)
            picks = [()] + [(n,) for n in named]
            picks += [(a, b) for a, b in itertools.combinations(named, 2) if not nested(named[a], named[b])]
            for pick in picks:
                bundle = copy.deepcopy(load(base))
                for name in pick:
                    remove(bundle, named[name])
                cases.append(
                    {
                        "base": base,
                        "removed": list(pick),
                        "paths": [named[n] for n in pick],
                        **verify(binary, bundle, home),
                    }
                )
        for base, paths, sets, page in claimed_sale_cases():
            bundle = copy.deepcopy(load(base))
            for path in paths:
                remove(bundle, path)
            for path, value in sets:
                put(bundle, path, copy.deepcopy(value))
            case = {
                "base": base,
                "removed": [p[-1] for p in paths],
                "paths": paths,
                "set": sets,
                **verify(binary, bundle, home),
            }
            if page:
                case["page"] = page
            cases.append(case)
    with open(os.path.join(HERE, "verdicts.json"), "w", encoding="utf-8") as f:
        json.dump(cases, f, indent=2)
        f.write("\n")
    print(len(cases), "cases")


if __name__ == "__main__":
    main()
