#!/usr/bin/env python3
"""Check the vector sets moved from agent-action-capsule (agent-action-capsule#853).

For each set under testdata/: every file its SHA256SUMS lists matches and no
file is unlisted, the case count equals the one recorded here (the counts of
agent-action-capsule's VECTORS.md at the commit the sets were copied from), and
VECTORS.md has a row for the set. Prints one table row per set and exits
nonzero on any mismatch, a missing set or a zero count.
"""
import hashlib
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TESTDATA = ROOT / "testdata"

# set -> case count at agent-action-capsule 8fc903a2719bd2ef2c39d7690021994dd8d38040
# (personal-history-basic-v0 at c37f241b).
EXPECTED = {
    "judgment": 5,
    "deal-reconcile-v0": 14,
    "evidence-dataset": 32,
    "viewer-core-text": 24,
    "history-frame-v0": 18,
    "standard-history-v0": 103,
    "standard-history-reader": 28,
    "card-registration-v0": 49,
    "personal-history-outcome-v0": 29,
    "personal-history-basic-v0": 23,
    "inference-service-history-v0": 27,
    "inference-service-history-v0-interop-v1": 28,
    "inference-service-history-verdicts-v0": 46,
    "inference-service-history-v1": 13,
    "inference-service-history-v2": 28,
    "inference-service-history-v2-base": 28,
    "inference-service-history-v3": 19,
    "judge": 25,
}


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


def count(name, d):
    """The set's case count, read from its own files."""
    if name == "evidence-dataset":
        return len(load(d / "cases.json"))
    if name == "judge":
        # No manifest: one record per JSON file, in a directory per record type.
        return len(list(d.rglob("*.json")))
    return sum(f["count"] for f in load(d / "manifest.json")["files"])


def check_manifest_counts(d):
    """A manifest's count for a JSON file that lists its cases must equal the cases."""
    problems = []
    manifest = d / "manifest.json"
    if not manifest.is_file():
        return problems
    for entry in load(manifest).get("files", []):
        path = d / entry["path"]
        if not path.is_file():
            problems.append(f"{entry['path']} is listed in the manifest and missing")
            continue
        if path.suffix != ".json":
            continue
        doc = load(path)
        cases = doc.get("cases") if isinstance(doc, dict) else doc if isinstance(doc, list) else None
        if path.name == "core-text.json":
            # viewer-core-text: the banner states and the check lines are its cases.
            cases = doc["banner"] + doc["check_lists"]["lines"]
        if isinstance(cases, list) and len(cases) != entry["count"]:
            problems.append(f"{entry['path']} lists {len(cases)} cases, its manifest says {entry['count']}")
    return problems


def check_sums(d):
    sums = d / "SHA256SUMS"
    if not sums.is_file():
        return ["no SHA256SUMS"]
    problems = []
    listed = {}
    for line in sums.read_text().splitlines():
        digest, _, rel = line.partition("  ")
        listed[rel] = digest
    on_disk = {p.relative_to(d).as_posix() for p in d.rglob("*") if p.is_file()} - {"SHA256SUMS"}
    for rel in sorted(set(listed) ^ on_disk):
        problems.append(f"SHA256SUMS and the directory disagree on {rel}")
    for rel, digest in listed.items():
        f = d / rel
        if f.is_file() and hashlib.sha256(f.read_bytes()).hexdigest() != digest:
            problems.append(f"{rel} does not match its SHA256SUMS line")
    return problems


def main():
    index = (ROOT / "VECTORS.md").read_text(encoding="utf-8")
    failed = False
    total = 0
    print("| set | cases | recorded | SHA256SUMS | VECTORS.md |")
    print("|---|---|---|---|---|")
    for name, want in EXPECTED.items():
        d = TESTDATA / name
        problems = []
        got = 0
        if not d.is_dir():
            problems.append("set missing")
        else:
            got = count(name, d)
            problems += check_sums(d)
            problems += check_manifest_counts(d)
        if got == 0 or got != want:
            problems.append(f"case count {got}, recorded {want}")
        row = next((line for line in index.splitlines() if line.startswith(f"| `testdata/{name}/`")), "")
        if not row:
            problems.append("no VECTORS.md row")
        elif f", {want} |" not in row:
            problems.append(f"the VECTORS.md row does not say {want} cases")
        total += got
        failed = failed or bool(problems)
        print(f"| {name} | {got} | {want} | {'ok' if not any('SHA256' in p or 'match' in p for p in problems) else 'FAIL'} | {'ok' if not any('VECTORS.md' in p for p in problems) else 'FAIL'} |")
        for p in problems:
            print(f"  FAIL {name}: {p}", file=sys.stderr)
    print(f"\n{len(EXPECTED)} sets, {total} cases")
    if total != sum(EXPECTED.values()):
        failed = True
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
