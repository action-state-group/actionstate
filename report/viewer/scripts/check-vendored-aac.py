#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Check that every vendored agent-action-capsule file still matches AAC.

capsule-viewer keeps byte copies of agent-action-capsule files its tests and
checkers read (AAC#379):

- ts/test/testdata/aac-vectors/: files under AAC's vectors/, at their path
  below vectors/, each a row of that directory's README table;
- schemas/vendor/agent-action-capsule/: AAC files at their AAC path, each a
  row of schemas/README.md's vendor table.

The viewer-core-text/ directory there, the shared display cases, moved to
evidencebook (testdata/viewer-core-text/): with --evidencebook PATH it is
compared with that checkout at EVIDENCEBOOK_REV.

Each agent-action-capsule copy is compared with the same file there:

- with --rev REV, at that revision of the checkout (CI passes VENDORED_REV,
  the revision the copies were last taken at, printed by --print-rev): a
  difference fails, since the copy is not what it says it is;
- without it, in the checkout's working tree (CI uses a fresh clone of main,
  in a step that only warns): a difference means AAC has moved on, so the
  copy is due to be re-vendored with the change that adapts to it. That waits
  for the AAC release capsule-viewer pins, since the pinned package's words
  and these copies must agree.

VENDORED_REV is this script's own pin, not scripts/check-moved-spec.py's
AAC_REV: the moved spec text is compared with the revision it moved from,
which never changes, while the copies are re-vendored with each AAC release
capsule-viewer pins, so their revision moves with that pin.

Usage:
    python3 scripts/check-vendored-aac.py --aac PATH [--rev REV]
    python3 scripts/check-vendored-aac.py --print-rev    # print VENDORED_REV
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
# agent-action-capsule main at the ts 0.8.0 release (#400's merge, b646f94).
VENDORED_REV = "441ffae45d9586086ad72c0571ede3240ebd64ad"
# evidencebook#1567's merge: the display cases as capsule-viewer reads them.
EVIDENCEBOOK_REV = "c4877fb2820f84763cfeca1c75a63ece782706b2"
ROW = re.compile(r"^\| `([^`]+)` \|")


def rows(readme: Path) -> list[str]:
    return [m.group(1) for line in readme.read_text("utf8").splitlines() if (m := ROW.match(line))]


def inventory() -> list[tuple[Path, str]]:
    """(local copy, path in agent-action-capsule) for every vendored file."""
    pairs: list[tuple[Path, str]] = []
    vectors = REPO / "ts" / "test" / "testdata" / "aac-vectors"
    for path in rows(vectors / "README.md"):
        pairs.append((vectors / path, f"vectors/{path}"))
    vendor = REPO / "schemas" / "vendor" / "agent-action-capsule"
    for path in rows(REPO / "schemas" / "README.md"):
        if path.startswith(("schemas/", "vectors/")):
            pairs.append((vendor / path, path))
    return pairs


def display_cases(checkout: Path) -> list[str]:
    """The vendored display cases that differ from evidencebook at EVIDENCEBOOK_REV."""
    differing = []
    for file in sorted((REPO / "ts" / "test" / "testdata" / "aac-vectors" / "viewer-core-text").iterdir()):
        shown = subprocess.run(
            ["git", "-C", str(checkout), "show", f"{EVIDENCEBOOK_REV}:testdata/viewer-core-text/{file.name}"],
            capture_output=True,
            check=False,
        )
        if shown.returncode != 0 or shown.stdout != file.read_bytes():
            differing.append(f"{file.relative_to(REPO)} differs from evidencebook {EVIDENCEBOOK_REV}")
    return differing


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--aac", type=Path, help="an agent-action-capsule checkout")
    parser.add_argument("--rev", help="compare with this revision instead of the working tree")
    parser.add_argument("--print-rev", action="store_true", help="print VENDORED_REV and exit (CI fetches it)")
    parser.add_argument("--evidencebook", type=Path, help="an evidencebook checkout holding the display cases' revision")
    parser.add_argument("--print-evidencebook-rev", action="store_true", help="print EVIDENCEBOOK_REV and exit")
    args = parser.parse_args()
    if args.print_evidencebook_rev:
        print(EVIDENCEBOOK_REV)
        return 0
    if args.evidencebook is not None:
        differing = display_cases(args.evidencebook)
        for line in differing:
            print(line, file=sys.stderr)
        if differing:
            return 1
    if args.print_rev:
        print(VENDORED_REV)
        return 0
    if args.aac is None:
        parser.error("--aac is required")

    def theirs(aac_path: str) -> bytes | None:
        if args.rev is None:
            path = args.aac / aac_path
            return path.read_bytes() if path.is_file() else None
        shown = subprocess.run(
            ["git", "-C", str(args.aac), "show", f"{args.rev}:{aac_path}"],
            capture_output=True,
            check=False,
        )
        return shown.stdout if shown.returncode == 0 else None

    stale = []
    pairs = inventory()
    for local, aac_path in pairs:
        upstream = theirs(aac_path)
        if upstream is None:
            stale.append(f"{aac_path}: not in agent-action-capsule")
        elif not local.is_file():
            stale.append(f"{local.relative_to(REPO)}: listed but missing here")
        elif local.read_bytes() != upstream:
            stale.append(f"{local.relative_to(REPO)}: differs from agent-action-capsule {aac_path}")
    if stale:
        print("Vendored agent-action-capsule files are stale; re-vendor them:", file=sys.stderr)
        for line in stale:
            print(f"  {line}", file=sys.stderr)
        return 1
    where = f"{args.aac} at {args.rev}" if args.rev else str(args.aac)
    print(f"OK: {len(pairs)} vendored agent-action-capsule files match {where}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
