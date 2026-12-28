#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""leak_lint.py before a push (actionstate#3872): the committed tree, and each pushed commit's added lines, file
paths and message, against the same term list and rules.

The list comes from LEAK_LINT_TERMS, or from the file LEAK_LINT_TERMS_FILE names, which must be outside the
repository. A hit is reported as a file and a line: never the matched word, the line's text or its class.

Usage: python3 .github/leak_lint_push.py [BASE=origin/main]
Exit 0 = nothing found, or no list (said so); 1 = found; 2 = the list or git cannot be read.
"""
from __future__ import annotations

import os
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import leak_lint  # noqa: E402

NOT_RUN = "word check not run: no list on this machine"
HUNK = re.compile(r"^@@ -\S+ \+(\d+)(?:,\d+)? @@")


def git(root: Path, *args: str) -> str:
    out = subprocess.run(["git", "-c", "core.quotePath=false", *args], cwd=root, capture_output=True)
    if out.returncode != 0:
        print(f"ERROR word check: git {args[0]} failed", file=sys.stderr)
        raise SystemExit(2)
    return out.stdout.decode("utf-8", errors="replace")


def terms_for(root: Path) -> dict[str, tuple[str, ...]] | None:
    """The term list, or None when this machine names none."""
    if not os.environ.get("LEAK_LINT_TERMS", "").strip():
        named = os.environ.get("LEAK_LINT_TERMS_FILE", "").strip()
        if not named:
            return None
        path = Path(named).expanduser().resolve()
        if path.is_relative_to(root.resolve()):
            print("ERROR word check: LEAK_LINT_TERMS_FILE must name a file outside the repository", file=sys.stderr)
            raise SystemExit(2)
        try:
            os.environ["LEAK_LINT_TERMS"] = path.read_text(encoding="utf-8")
        except (OSError, UnicodeDecodeError):
            print("ERROR word check: the file LEAK_LINT_TERMS_FILE names cannot be read", file=sys.stderr)
            raise SystemExit(2) from None
    return leak_lint.load_terms()


def found(line: str, terms: dict[str, tuple[str, ...]], name: str = "") -> bool:
    try:
        bracket, classes = leak_lint.classify(line, terms, name)
    except ValueError:  # a malformed lockfile URL: leak_lint fails closed, so does this
        return True
    return bracket or bool(classes)


def shown(path: str, terms: dict[str, tuple[str, ...]]) -> str:
    return "(a file whose path holds a listed word)" if found(path, terms) else path


def tree_hits(root: Path, terms: dict[str, tuple[str, ...]]) -> list[str]:
    bracket_only, term_hits = leak_lint.scan(root, terms)
    hits = []
    for entry in bracket_only + term_hits:
        m = re.match(r"(.*?):(\d+):", entry)
        hits.append(f"{shown(m.group(1), terms)}:{m.group(2)}")
    return hits


def commit_hits(root: Path, base: str, terms: dict[str, tuple[str, ...]]) -> list[str]:
    allow = leak_lint._load_allowlist(root)
    hits = []
    for sha in git(root, "rev-list", "--reverse", f"{base}..HEAD").split():
        where = f"commit {sha[:9]}"
        for i, line in enumerate(git(root, "log", "-1", "--format=%B", sha).splitlines(), start=1):
            if found(line, terms):
                hits.append(f"{where} message:{i}")
        diff = git(root, "show", "--format=", "--diff-merges=first-parent", "--no-renames", "--no-ext-diff",
                   "--no-textconv", "--text", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "-U0", sha)
        path, number, in_hunk = "", 0, False
        for line in diff.split("\n"):
            if line.startswith("diff --git "):
                in_hunk = False
                # A new file's path is checked too: an empty or binary file has no line to report.
                if found(line, terms):
                    hits.append(f"{where} a changed file's path")
            elif not in_hunk and line.startswith("+++ "):
                path = line[4:].rstrip("\t").removeprefix("b/")
            elif m := HUNK.match(line):
                number, in_hunk = int(m.group(1)), True
            elif in_hunk and line.startswith("+"):
                name = path.rsplit("/", 1)[-1]
                if name not in leak_lint.SELF_NAMES and line[1:].strip() not in allow and found(line[1:], terms, name):
                    hits.append(f"{where} {shown(path, terms)}:{number}")
                number += 1
    return hits


def main(argv: list[str] | None = None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    root = Path(".")
    terms = terms_for(root)
    if terms is None:
        print(NOT_RUN)
        return 0
    hits = tree_hits(root, terms) + commit_hits(root, argv[0] if argv else "origin/main", terms)
    for h in hits:
        print(f"FAIL word check: {h}")
    if hits:
        return 1
    print("word check: nothing found")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
