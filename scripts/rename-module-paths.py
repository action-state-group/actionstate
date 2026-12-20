#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Rename every company Go module path to its actionstate path (evidencebook#1294).

The table is docs/design/module-paths.md section 1. Run from the repository root:

    scripts/rename-module-paths.py            # apply, rerunnable
    scripts/check-module-paths.sh             # fails on any old path left

What it does, in order, and what it leaves alone:

1. Moves the folder `capsulectl/` to `plugin/go/` (the launcher module's new home,
   Sherlock2's ruling on #1294), when `capsulectl/go.mod` still exists.
2. Rewrites, in every tracked text file outside the excluded ones, the Go module path
   strings in MODULE_PATHS and the folder references in DIR_REFS.
3. In each go.mod and go.sum, drops the pins of this repository's own modules (their
   old pseudo-versions name commits that do not hold the new path) and requires the new
   path at PLACEHOLDER; `--pins <sha>` or a later bump replaces it once the repository
   is renamed and the proxy serves the new paths.

Left alone, on purpose: the root package `github.com/action-state-group/evidencebook`
(its removal is capsule-evidence#537's, and it holds deal code until then),
`capsule-viewer/go` (its import is evidencebook#1629), tag prefixes such as
`capsulectl/v*` and `report/v*` (the release lane's), and history files.
"""
import os
import re
import subprocess
import sys

ORG = "github.com/action-state-group/"

# Longest first, so a path is never rewritten by its prefix.
MODULE_PATHS = [
    # Two root-module internals that deal/go and the shelf interop program import: the
    # root module's path prefix no longer covers deal/go, so Go's internal rule refuses
    # them; they become ordinary packages of the root module (see PKG_MOVES), which
    # leaves with the root package to capsule-evidence (#537).
    (ORG + "evidencebook/internal/detrand", ORG + "evidencebook/detrand"),
    (ORG + "evidencebook/internal/shelfscript", ORG + "evidencebook/shelfscript"),
    (ORG + "evidencebook/capsulectl", ORG + "actionstate/plugin/go"),
    (ORG + "evidencebook/deal/go", ORG + "actionstate/deal/go"),
    (ORG + "evidencebook/report/go", ORG + "actionstate/report/go"),
    (ORG + "evidencebook/internal/plugin", ORG + "actionstate/internal/plugin"),
    (ORG + "capsule-engine/go", ORG + "actionstate/engine/go"),
    (ORG + "evidencebook-skills/tests/aacverify", ORG + "actionstate/judge/tests/aacverify"),
]

PKG_MOVES = [
    ("internal/detrand", "detrand"),
    ("internal/shelfscript", "shelfscript"),
]

# Relative paths inside the moved packages that climb to the repository root: the packages
# now sit one directory higher.
MOVED_PKG_FILES = ("detrand/", "shelfscript/")

# Command lines that name a moved package by directory.
TEXT_REPLACEMENTS = [
    ("go test -run TestShelfVectors ./internal/shelfscript",
     "go test -run TestShelfVectors ./shelfscript"),
]

# Folder references to the moved launcher module: a path that starts at a word boundary
# (not after a letter, digit, dot, slash or hyphen) and names a child of capsulectl/.
DIR_CHILD = r"(?:go\.mod|go\.sum|scripts|testdata|cmd|internal|docs|examples|RELEASING\.md|README\.md|SKILL\.md|BACKFILL\.md|AGENTS\.md|CHANGELOG-deal\.md)"
# Preceded by a slash is fine (`../capsulectl/`, `${{ github.workspace }}/capsulectl/`);
# capsule-evidence's own capsulectl/ folder is not ours.
DIR_REF = re.compile(r"(?<!capsule-evidence/)(?<![A-Za-z0-9_-])capsulectl/(" + DIR_CHILD + r")")

PLACEHOLDER = "v0.0.0-00010101000000-000000000000"

# Files whose text is history or this tool itself.
EXCLUDE_PREFIXES = ("changelog.d/", "docs/design/module-paths.md", "release-set/")
EXCLUDE_NAMES = ("CHANGELOG.md", "CHANGELOG-deal.md")
EXCLUDE_FILES = (
    "scripts/rename-module-paths.py",
    "scripts/check-module-paths.sh",
    "scripts/test-rename-module-paths.sh",
)


def git(*args):
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout


def tracked_text_files():
    out = []
    for p in git("ls-files", "-z").split("\0"):
        if not p or p in EXCLUDE_FILES or p.startswith(EXCLUDE_PREFIXES):
            continue
        if os.path.basename(p) in EXCLUDE_NAMES or not os.path.isfile(p):
            continue
        out.append(p)
    return out


def read(p):
    try:
        with open(p, encoding="utf-8") as f:
            return f.read()
    except (UnicodeDecodeError, OSError):
        return None


def move_launcher():
    if os.path.exists("capsulectl/go.mod") and not os.path.exists("plugin/go"):
        os.makedirs("plugin", exist_ok=True)
        git("mv", "capsulectl", "plugin/go")
        return True
    return False


def move_packages():
    for old, new in PKG_MOVES:
        if os.path.isdir(old) and not os.path.exists(new):
            git("mv", old, new)


def module_dirs():
    return [os.path.dirname(p) or "." for p in git("ls-files", "go.mod", "**/go.mod").split("\n") if p]


def own_modules():
    """The module paths of this repository's own go.mod files, after the rename."""
    paths = set()
    for d in module_dirs():
        m = re.search(r"^module (\S+)", read(os.path.join(d, "go.mod")) or "", re.M)
        if m and m.group(1).startswith(ORG + "actionstate/"):
            paths.add(m.group(1))
    return paths


def add_missing_requires(own_new):
    """A module that now imports another of this repository's modules must require it."""
    mods = {}
    for d in module_dirs():
        text = read(os.path.join(d, "go.mod"))
        m = re.search(r"^module (\S+)", text or "", re.M)
        if m:
            mods[d] = (m.group(1), text)
    for d, (path, text) in mods.items():
        nested = [o for o in mods if o != d and (o + "/").startswith(d + "/" if d != "." else "")]
        wanted = set()
        for f in git("ls-files", "--", d if d != "." else ".").split("\n"):
            if not f.endswith(".go") or any(f.startswith(n + "/") for n in nested if n != "."):
                continue
            src = read(f) or ""
            for other in own_new:
                if other != path and re.search(r'"' + re.escape(other) + r'[/"]', src):
                    wanted.add(other)
        add = [o for o in sorted(wanted) if not re.search(r"^\s*(require\s+)?" + re.escape(o) + r"\s", text, re.M)]
        if add:
            text = text.rstrip("\n") + "\n\nrequire (\n" + "".join(f"\t{o} {PLACEHOLDER}\n" for o in add) + ")\n"
            with open(os.path.join(d, "go.mod"), "w", encoding="utf-8") as f:
                f.write(text)


def rewrite_modfile(text, own_new_paths):
    """Drop pins of this repository's own modules and require them at PLACEHOLDER."""
    lines = []
    for line in text.split("\n"):
        m = re.match(r"^(\s*(?:require\s+)?)(\S+)\s+(v\S+)(.*)$", line)
        if m and m.group(2) in own_new_paths and m.group(3) != PLACEHOLDER:
            line = f"{m.group(1)}{m.group(2)} {PLACEHOLDER}{m.group(4)}"
        lines.append(line)
    return "\n".join(lines)


def main():
    own_new = {new for _, new in MODULE_PATHS if new.startswith(ORG + "actionstate/")}
    if not os.path.isdir(".git") and not os.path.isfile(".git"):
        sys.exit("run from the repository root")
    moved = move_launcher()
    move_packages()
    changed = 0
    for p in tracked_text_files():
        if p.startswith("capsulectl/"):
            continue  # moved above; a leftover tracked file here is reported by the check
        text = read(p)
        if text is None:
            continue
        new = text
        for old, repl in MODULE_PATHS:
            new = new.replace(old, repl)
        new = DIR_REF.sub(r"plugin/go/\1", new)
        if p.startswith(MOVED_PKG_FILES) and p.endswith(".go"):
            new = new.replace('"..", "..", "testdata"', '"..", "testdata"').replace("../../testdata", "../testdata")
        for old_t, new_t in TEXT_REPLACEMENTS:
            new = new.replace(old_t, new_t)
        base = os.path.basename(p)
        if base == "go.mod":
            new = rewrite_modfile(new, own_new)
        elif base == "go.sum":
            new = "\n".join(
                l for l in new.split("\n")
                if not (l.split(" ")[0] in own_new)
            )
        if new != text:
            with open(p, "w", encoding="utf-8") as f:
                f.write(new)
            changed += 1
    add_missing_requires(own_modules())
    print(f"rename-module-paths: moved launcher folder: {moved}; files rewritten: {changed}")


if __name__ == "__main__":
    main()
