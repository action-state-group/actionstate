#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Which Go test packages read a changed file of another module by a relative path (actionstate#3933).

The Go import graph does not see such a read, so scripts/pre-push.sh would run no test for it. This reads each
module's _test.go files for paths that start with "..", as one string or as a run of string arguments, resolves them
from the test's folder and prints "MODULE PACKAGE" for each package whose path covers a changed file.

Usage: python3 scripts/go-test-reads.py < changed-paths   (paths from the repository root, run there)
"""
from __future__ import annotations

import fnmatch
import posixpath
import re
import subprocess
import sys

MODULES = ("test/interop", "plugin/go", "deal/go", "report/go", "internal/plugin", "judge/go")
LITERAL = re.compile(r'"(\.\./[^"\n]*)"')
# A run of string arguments from "..": filepath.Join, or a helper that joins what it is given.
JOIN = re.compile(r'"\.\."((?:\s*,\s*"[^"\n]*")+)')
# A Go file or a module file reaches other packages through the import graph, not through a test's read.
IMPORTED = re.compile(r"(\.go|(^|/)go\.(mod|sum))$")


def references(source: str, folder: str):
    """The repository paths (or globs) a test file in *folder* names with a relative path."""
    found = LITERAL.findall(source)
    found += ["/".join(["..", *re.findall(r'"([^"\n]*)"', rest)]) for rest in JOIN.findall(source)]
    for ref in found:
        path = posixpath.normpath(posixpath.join(folder, ref))
        if path != "." and not path.startswith(".."):
            yield path


def covers(ref: str, path: str) -> bool:
    if ref in MODULES:  # `go -C` builds that module; it does not read its files
        return False
    if ref == path:
        return True
    if IMPORTED.search(path):  # only a read of this very file counts for one
        return False
    if "*" in ref:
        return fnmatch.fnmatchcase(path, ref) or fnmatch.fnmatchcase(path, ref + "/*")
    # A folder a test reads from. One name alone (testdata, packs) says too little about which files it reads.
    return "/" in ref and path.startswith(ref + "/")


def main() -> int:
    changed = [p for p in sys.stdin.read().splitlines() if p]
    if not changed:
        return 0
    tests = subprocess.run(["git", "ls-files", "-z", "--", *(f"{m}/*_test.go" for m in MODULES)],
                           capture_output=True, check=True, text=True).stdout.split("\0")
    selected = set()
    for test in filter(None, tests):
        module = next(m for m in MODULES if test.startswith(m + "/"))
        folder = posixpath.dirname(test)
        # What a module holds is race-packages.sh's to map.
        outside = [p for p in changed if not p.startswith(module + "/")]
        try:
            with open(test, encoding="utf-8", errors="replace") as fh:
                source = fh.read()
        except FileNotFoundError:  # deleted and not yet committed
            continue
        if any(covers(ref, p) for ref in references(source, folder) for p in outside):
            selected.add((module, "./" + posixpath.relpath(folder, module)))
    for module, package in sorted(selected):
        print(module, package)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
