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
   path at PLACEHOLDER; `--pin actionstate/<module>=<version>` sets a merged commit's pseudo-version once the
   repository is renamed and the proxy serves the new paths.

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
    (ORG + "evidencebook/capsulectl", ORG + "actionstate/plugin/go"),
    (ORG + "evidencebook/deal/go", ORG + "actionstate/deal/go"),
    (ORG + "evidencebook/report/go", ORG + "actionstate/report/go"),
    (ORG + "evidencebook/internal/plugin", ORG + "actionstate/internal/plugin"),
    (ORG + "capsule-engine/go", ORG + "actionstate/engine/go"),
    (ORG + "evidencebook-skills/tests/aacverify", ORG + "actionstate/judge/tests/aacverify"),
    (ORG + "capsule-viewer/go", ORG + "actionstate/report/viewer/go"),
    (ORG + "evidencebook/judge/go", ORG + "actionstate/judge/go"),
    (ORG + "evidencebook/test/interop", ORG + "actionstate/test/interop"),
]

# Command lines that name a moved package by directory.
TEXT_REPLACEMENTS = []

# Folder references to the moved launcher module: a path that starts at a word boundary
# (not after a letter, digit, dot, slash or hyphen) and names a child of capsulectl/.
DIR_CHILD = r"(?:go\.mod|go\.sum|scripts|testdata|cmd|internal|docs|examples|RELEASING\.md|README\.md|SKILL\.md|BACKFILL\.md|AGENTS\.md|CHANGELOG-deal\.md)"
# Preceded by a slash is fine (`../capsulectl/`, `${{ github.workspace }}/capsulectl/`);
# capsule-evidence's own capsulectl/ folder is not ours.
DIR_REF = re.compile(r"(?<!skills/)(?<!main/)(?<!capsule-evidence/)(?<![A-Za-z0-9_-])capsulectl/(" + DIR_CHILD + r")")

# A path built from elements (`filepath.Join("..", "..", "capsulectl", "scripts")`) names the
# folder as its own element.
JOIN_REF = re.compile(r'(\"\.\.\",\s*)\"capsulectl\"')

# Tests whose vocabulary scan reads the module path of an import line as a product name.
FILE_REPLACEMENTS = {
    # The launcher folder is one level deeper: the scripts that find the repository root climb one more,
    # and the staging folder name main_viewer.sh creates stays "capsulectl" (it is not a repository path).
    "plugin/go/scripts/release-build.sh": [
        ("ROOT=$(cd .. && pwd)", "ROOT=$(cd ../.. && pwd)"),
        ("$RELEASE_BUILD_MODFILES/plugin/go/go.mod", "$RELEASE_BUILD_MODFILES/capsulectl/go.mod"),
    ],
    "plugin/go/scripts/check-core-pins.sh": [
        ('$(dirname "$0")/../..', '$(dirname "$0")/../../..'),
        ("MODULES=(capsulectl:capsulectl ", "MODULES=(plugin/go:capsulectl "),
    ],
    "plugin/go/scripts/test-check-core-pins.sh": [
        ('"$here/../.."', '"$here/../../.."'),
        ("for m in capsulectl deal/go ", "for m in plugin/go deal/go "),
    ],
    "plugin/go/scripts/test.sh": [
        ('$(dirname "$0")/../..', '$(dirname "$0")/../../..'),
        ("${CAPSULE_TEST_MODULE:-capsulectl}", "${CAPSULE_TEST_MODULE:-plugin/go}"),
    ],
    "deal/go/codes_test.go": [
        ('if strings.HasPrefix(strings.TrimSpace(line), "//") {',
         'if strings.HasPrefix(strings.TrimSpace(line), "//") || strings.Contains(line, "github.com/action-state-group/") {'),
    ],
}

# The launcher module now sits one directory deeper, so a relative path that climbs out of
# it needs one more `../`.
UP_QUOTED = re.compile(r'"((?:\.\./)+)')
UP_JOIN = re.compile(r'"\.\.",(?:\s*"\.\.",)*')

PLACEHOLDER = "v0.0.0-00010101000000-000000000000"
PINS = {}

# Files whose text is history or this tool itself.
# The viewer's sources and the pages built from them carry old folder names in comments that ship inside pinned page
# bytes (goldens, the page runtime's digest): changing them is the viewer's release, not this rename.
EXCLUDE_PREFIXES = ("changelog.d/", "docs/design/module-paths.md", "release-set/", "report/viewer/",
                    "examples/tau2-live/sample/", "examples/tau2-live/range/fixture/", "examples/tau2-live/README.md", "plugin/go/testdata/presentation/", "capsulectl/testdata/presentation/")
EXCLUDE_NAMES = ("CHANGELOG.md", "CHANGELOG-deal.md")
EXCLUDE_FILES = (
    ".github/test_release_plan.py",  # its fixture is a module not yet renamed, on purpose
    "scripts/release_set_drift.py",  # holds the old and the new path of a renamed module side by side
    "scripts/test_release_set_drift.py",
    "examples/ard/main_viewer.sh",  # holds the viewer's old and new module path side by side until the importers move
    "examples/ard/tests/test_viewer_modfile.py",
    "judge/tests/test_install_capsulectl_shared_module.py",  # its fixture is a launcher on the old path, on purpose
    "scripts/rename-module-paths.py",
    "scripts/check-module-paths.sh",
    "scripts/test-rename-module-paths.sh",
)


def git(*args):
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout


def tracked_text_files(only=None):
    out = []
    # The viewer's own module is the one rename that works inside report/viewer/, whose text the other renames leave alone.
    prefixes = tuple(x for x in EXCLUDE_PREFIXES if x != "report/viewer/") + ("report/viewer/docs/design/",) \
        if only is not None and only.startswith("report/viewer/") else EXCLUDE_PREFIXES
    for p in git("ls-files", "-z").split("\0"):
        if not p or p in EXCLUDE_FILES or p.startswith(prefixes):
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


def deepen(path, text):
    """Add one `../` to the relative climbs of a moved Go file that leave plugin/go."""
    depth = path.count("/") - 2  # directories below plugin/go
    def quoted(m):
        n = m.group(1).count("../")
        return '"' + ("../" * (n + 1) if n > depth else m.group(1))
    def joined(m):
        n = m.group(0).count('"..",')
        return m.group(0) + ' ".."' + "," if n > depth else m.group(0)
    return UP_JOIN.sub(joined, UP_QUOTED.sub(quoted, text))


def move_launcher():
    if os.path.exists("capsulectl/go.mod") and not os.path.exists("plugin/go"):
        os.makedirs("plugin", exist_ok=True)
        git("mv", "capsulectl", "plugin/go")
        return True
    return False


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


RELEASED_INSTALL_LINE = re.compile(r"(?m)^.*(?:go install \S*|capsulectl-deal)@v\d.*$")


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
                if other != path and re.search(r'(?m)^\s*(?:import\s+)?(?:[\w.]+\s+)?"' + re.escape(other) + r'(?:/[^"]*)?"\s*$', src):
                    wanted.add(other)
        add = [o for o in sorted(wanted) if not re.search(r"^\s*(require\s+)?" + re.escape(o) + r"\s", text, re.M)]
        if add:
            text = text.rstrip("\n") + "\n\nrequire (\n" + "".join(f"\t{o} {PLACEHOLDER}\n" for o in add) + ")\n"
            with open(os.path.join(d, "go.mod"), "w", encoding="utf-8") as f:
                f.write(text)


def rewrite_modfile(text):
    """A requirement of one of this repository's own modules at its OLD path names a commit
    that does not hold the new path: require the new path at PLACEHOLDER. Requirements already
    at a new path (a resolved pin from an earlier run) are left alone."""
    old_to_new = dict(MODULE_PATHS)
    lines = []
    for line in text.split("\n"):
        m = re.match(r"^(\s*(?:require\s+)?)(\S+)\s+(v\S+)(.*)$", line)
        if m and m.group(2) in old_to_new:
            line = f"{m.group(1)}{old_to_new[m.group(2)]} {PLACEHOLDER}{m.group(4)}"
        lines.append(line)
    return "\n".join(lines)


def main():
    import argparse
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--pin", action="append", default=[], metavar="MODULE=VERSION",
                    help="require this renamed module at a merged commit's pseudo-version")
    ap.add_argument("--also", action="append", default=[], metavar="DIR",
                    help="with --only: also rewrite, inside the renamed module, the paths of this module folder "
                         "(one an earlier stage already renamed); repeatable")
    ap.add_argument("--only", metavar="DIR",
                    help="rename one module only (for example engine/go): its folder's files and its own path; "
                         "its importers elsewhere keep the old path until their own stage")
    args = ap.parse_args()
    if args.also and args.only is None:
        sys.exit("--also needs --only")
    if args.only is not None:
        if args.only in ("", "plugin/go") or any(w in ("", "plugin/go") for w in args.also):
            sys.exit("--only and --also take a module folder other than plugin/go; the launcher module renames with its folder move in the full run")
        global MODULE_PATHS
        wanted = [args.only, *args.also]
        unknown = [w for w in wanted if not any(n.endswith("/actionstate/" + w) for _, n in MODULE_PATHS)]
        if unknown:
            sys.exit(f"no module of the folder {unknown[0]} in the table (before any file is written)")
        MODULE_PATHS = [(o, n) for o, n in MODULE_PATHS if any(n.endswith("/actionstate/" + w) for w in wanted)]
    for pin in args.pin:
        mod, _, ver = pin.partition("=")
        PINS[mod if mod.startswith(ORG) else ORG + mod] = ver
    own_new = {new for _, new in MODULE_PATHS}
    if not os.path.isdir(".git") and not os.path.isfile(".git"):
        sys.exit("run from the repository root")
    moved = False if args.only is not None else move_launcher()
    changed = 0
    rewritten_go = []
    for p in tracked_text_files(args.only):
        # one module of a nested tree (report/viewer/go) takes its own folder; the others their top-level folder
        scope = args.only + "/" if args.only is not None and args.only.startswith("report/viewer/") else \
            (args.only.split("/")[0] + "/" if args.only is not None else "")
        if not p.startswith(scope):
            continue
        if p.startswith("capsulectl/") and args.only is None:
            continue  # moved above; a leftover tracked file here is reported by the check
        text = read(p)
        if text is None:
            continue
        new = text
        base = os.path.basename(p)
        if base == "go.mod":
            new = rewrite_modfile(new)
        elif base == "go.sum":
            old_paths = {o for o, _ in MODULE_PATHS}
            new = "\n".join(l for l in new.split("\n") if l.split(" ")[0] not in old_paths)
        # A released tag is installed under the path its go.mod declared then (`go install <old path>@v0.1.4`): not renamed.
        kept = []
        def mask(m):
            kept.append(m.group(0))
            return f"\0kept{len(kept) - 1}\0"
        new = RELEASED_INSTALL_LINE.sub(mask, new)
        for old, repl in MODULE_PATHS:
            new = new.replace(old, repl)
        if args.only is None:  # the folder references follow the launcher's move, which --only never does
            new = DIR_REF.sub(r"plugin/go/\1", new)
            new = JOIN_REF.sub(r'\1"plugin", "go"', new)
        for old_t, new_t in FILE_REPLACEMENTS.get(p, []):
            if old_t in new_t and new_t in new:
                continue  # already applied: the new text contains the old, so a rerun must not add to it
            new = new.replace(old_t, new_t)
        if moved and p.startswith("plugin/go/") and p.endswith(".go"):
            new = deepen(p, new)
        for old_t, new_t in TEXT_REPLACEMENTS:
            new = new.replace(old_t, new_t)
        if base == "go.mod":
            for dep, ver in PINS.items():
                new = re.sub(r"(?m)^(\s*(?:require\s+)?)" + re.escape(dep) + r" v\S+", r"\g<1>" + dep + " " + ver, new)
        for i, line in enumerate(kept):
            new = new.replace(f"\0kept{i}\0", line)
        if new != text:
            with open(p, "w", encoding="utf-8") as f:
                f.write(new)
            changed += 1
            if p.endswith(".go"):
                rewritten_go.append(p)
    if args.only is None:
        add_missing_requires(own_modules())
    # A new path sorts differently among the imports of a file: gofmt keeps the check's format step green.
    if rewritten_go:
        subprocess.run(["gofmt", "-w", *rewritten_go], check=True)
    print(f"rename-module-paths: moved launcher folder: {moved}; files rewritten: {changed}")


if __name__ == "__main__":
    main()
