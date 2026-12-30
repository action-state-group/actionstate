#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Above the store, checking a carried proof is allowed; building or fetching one is not (actionstate#3939).

A call that builds a proof, opens a log, looks up a record in it, or checks a proof fails unless
proof-calls-allowed.txt names that call for that file. Text is matched, not types: a method value, a
wrapper in another module or a dynamic import is not seen. engine/ keeps its own log and is not read.

Usage: check-proof-calls.py [ROOT [ALLOWED_LIST]]
"""
import os
import pathlib
import re
import sys

SCOPE = ("deal", "report", "plugin", "internal")
SKIPPED_DIRS = {"tests", "target", "node_modules", "dist", "build"}
LOG = "github.com/action-state-group/checkpointed-local-log/go/"
RULES = {
    ".go": (r"\.(?:(?:Inclusion|Consistency|Range)Proof(?:At)?|GetEntry)(?=\()",),
    ".rs": (r"\bcll::(?:mmr|store|log)::[\w:]+(?=\()", r"\buse cll::[\w:{}, ]+",
            r"\.(?:(?:inclusion|consistency|range)_proof(?:_at)?|get_entry)(?=\()"),
    ".py": (r"\.(?:(?:inclusion|consistency|range)_proof(?:_at)?|get_entry)(?=\()",),
}
# Arithmetic on a size and a type conversion: neither builds nor looks anything up.
HARMLESS = re.compile(r"(\.LeafCount|\.LeafFormat|::leaf_count)$")
PY_IMPORT = re.compile(r"^\s*(?:from (cll[\w.]*) import (\([^)]*\)|[^\n#]*)|import (cll[\w.]*))", re.M)
# The log library's packages that build proofs or open a log, under whatever name a file imports them.
GO_IMPORT = re.compile(r'^\s*(?:import\s+)?(?:([\w.]+)\s+)?"' + re.escape(LOG) + r'(mmr|store/[\w/]+)"', re.M)


def calls(path, text):
    """(line number, call) for each finding in one file."""
    rules = RULES[path.suffix]
    if path.suffix == ".go":
        names = {m[1] or m[2].split("/")[-1] for m in GO_IMPORT.finditer(text)}
        if "." in names:
            yield 1, "dot import of the log library"
        if names - {"."}:
            rules += (r"\b(?:" + "|".join(sorted(names - {"."})) + r")\.[A-Z]\w*(?=\()",)
    for n, line in enumerate(text.splitlines(), 1):
        if line.lstrip().startswith(("//", "#")):
            continue
        for rule in rules:
            for call in re.findall(rule, line):
                if not HARMLESS.search(call):
                    yield n, call.strip(" ;")
    if path.suffix == ".py":
        # Every name taken from the log library, so that no short name hides a call.
        for m in PY_IMPORT.finditer(text):
            names = [m[3]] if m[3] else re.findall(r"\w+", re.sub(r"#.*", "", m[2]))
            for name in names:
                yield text.count("\n", 0, m.start()) + 1, "cll:" + name


def sources(root):
    for top in SCOPE:
        for folder, dirs, files in os.walk(root / top):
            dirs[:] = sorted(d for d in dirs if d not in SKIPPED_DIRS and not d.startswith("."))
            for name in sorted(files):
                path = pathlib.Path(folder, name)
                if path.suffix in RULES and not name.endswith("_test.go") and not name.startswith("test_"):
                    yield path


def main(argv):
    here = pathlib.Path(__file__).resolve().parent
    root = pathlib.Path(argv[0]) if argv else here.parent.parent
    listed = pathlib.Path(argv[1]) if len(argv) > 1 else here / "proof-calls-allowed.txt"
    allowed = set()
    for line in listed.read_text().splitlines():
        if line.split("#")[0].strip():
            name, what = line.split("#")[0].split(None, 1)
            allowed |= {(name, call.strip()) for call in what.split(",")}
    used, failed = set(), False
    for path in sources(root):
        name = path.relative_to(root).as_posix()
        for n, call in calls(path, path.read_text(errors="replace")):
            if (name, call) in allowed:
                used.add((name, call))
            else:
                print(f"{name}:{n}: {call}: above the store, only a listed check of a carried proof is allowed")
                failed = True
    for name, call in sorted(allowed - used):
        print(f"{listed.name}: {name} no longer calls {call}: remove it from the list")
        failed = True
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
