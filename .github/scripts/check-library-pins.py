#!/usr/bin/env python3
"""One version of each of our libraries across the repository (actionstate#2915).

Two checks, over the files git tracks:
  - README.md and docs/GUIDE.md `go get` the capsule-evidence store at the version
    deal/go/go.mod requires, the released one the repository builds on;
  - every go.mod, and every Cargo.lock, holds one version of each library, the
    highest one present. A lagging file is listed in EXCEPTIONS with its reason
    and the issue that ends it; an exception nothing needs any more fails too.

Usage: check-library-pins.py [REPOSITORY]
"""

import json
import os
import re
import subprocess
import sys
import tempfile

GO_LIBRARIES = {
    "github.com/action-state-group/agent-action-capsule/go": "agent-action-capsule",
    "github.com/action-state-group/capsule-evidence/go": "capsule-evidence",
    "github.com/action-state-group/checkpointed-local-log/go": "checkpointed-local-log",
}
RUST_LIBRARIES = ("agent-action-capsule", "capsule-evidence-artifact", "capsule-evidence-store", "checkpointed-local-log")

LAG = "moving it changes shipped pack or page bytes, a change of its own (actionstate#3517)"
LOCK = "comes with the pinned capsule-evidence crates (actionstate#3518)"
# (file, library, version): why it may stay behind.
EXCEPTIONS = {
    ("engine/go/go.mod", "agent-action-capsule", "0.28.0"): LAG,
    ("engine/go/go.mod", "capsule-evidence", "0.8.0"): LAG,
    ("engine/go/go.mod", "checkpointed-local-log", "0.6.0"): LAG,
    ("report/viewer/go/go.mod", "agent-action-capsule", "0.34.0"): LAG,
    ("report/viewer/go/go.mod", "checkpointed-local-log", "0.10.0"): LAG,
}

DOCS = ("README.md", "docs/GUIDE.md")
DOC_PIN = re.compile(r"^[ \t]*go get github\.com/action-state-group/capsule-evidence/go/store@v([0-9][0-9A-Za-z.+-]*)", re.M)


def version_key(version):
    """A version's place in SemVer's order."""
    release, _, pre = version.split("+")[0].partition("-")
    # A release sorts after its own pre-releases and pseudo-versions; their identifiers
    # compare one by one, numbers as numbers and before words.
    ids = [(0, int(i), "") if i.isdigit() else (1, 0, i) for i in pre.split(".")] if pre else []
    return tuple(int(n) for n in release.split(".")), pre == "", ids


def go_pins(text):
    """What a go.mod requires, as Go itself reads it."""
    with tempfile.TemporaryDirectory() as folder:
        path = os.path.join(folder, "go.mod")
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        mod = subprocess.run(["go", "mod", "edit", "-json", path], check=True, capture_output=True, text=True).stdout
    for need in json.loads(mod).get("Require") or []:
        if need["Path"] in GO_LIBRARIES:
            yield GO_LIBRARIES[need["Path"]], need["Version"].removeprefix("v")


def lock_pins(text):
    for name, version in re.findall(r'^name = "([^"]+)"\nversion = "([^"]+)"', text, re.M):
        if name in RUST_LIBRARIES:
            yield name, version


def check(files, exceptions):
    """The findings over files, {path: text}."""
    findings, used = [], set()
    for suffix, pins in (("go.mod", go_pins), ("Cargo.lock", lock_pins)):
        found = [
            (path, library, version)
            for path, text in sorted(files.items())
            if os.path.basename(path) == suffix
            for library, version in pins(text)
        ]
        newest = {}
        for _, library, version in found:
            if library not in newest or version_key(version) > version_key(newest[library]):
                newest[library] = version
        for pin in found:
            path, library, version = pin
            if version == newest[library]:
                continue
            if pin in exceptions:
                used.add(pin)
            else:
                findings.append(f"{path}: {library} {version}, the repository is on {newest[library]}")
    for path, library, version in sorted(set(exceptions) - used):
        findings.append(f"exception no longer needed: {path} {library} {version}; remove it")

    released = [v for library, v in go_pins(files.get("deal/go/go.mod", "")) if library == "capsule-evidence"]
    if not released:
        return findings + ["deal/go/go.mod requires no capsule-evidence/go"]
    for path in DOCS:
        pins = DOC_PIN.findall(files.get(path, ""))
        if not pins:
            findings.append(f"{path}: no capsule-evidence/go/store pin found")
        for version in pins:
            if version != released[0]:
                findings.append(f"{path}: go get capsule-evidence/go/store@v{version}, deal/go/go.mod requires v{released[0]}")
    return findings


def tracked(root):
    names = subprocess.run(["git", "-C", root, "ls-files", "-z"], check=True, capture_output=True, text=True).stdout
    files = {}
    for path in names.split("\0"):
        if path in DOCS or os.path.basename(path) in ("go.mod", "Cargo.lock"):
            with open(os.path.join(root, path), encoding="utf-8") as f:
                files[path] = f.read()
    return files


def main(argv):
    root = argv[1] if len(argv) > 1 else "."
    findings = check(tracked(root), EXCEPTIONS)
    for finding in findings:
        print(f"::error::{finding}")
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
