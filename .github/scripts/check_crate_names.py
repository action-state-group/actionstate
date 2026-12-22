# SPDX-License-Identifier: Apache-2.0
"""Show that each crate awaiting its owner's first publish has its name free on crates.io today.

Usage: python .github/scripts/check_crate_names.py [--crates-url URL]

Exits 1 when a name is taken by another owner or crates.io cannot be read; a name that already carries this
repository's crate is left to the plan's source check (docs/design/one-release.md 2.5). The same check runs
inside `release_plan.py plan`; this is the standalone form the owner's by-hand step quotes.
"""
import argparse
import datetime
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
import release_plan


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--crates-url", default=release_plan.Registries.crates)
    parser.add_argument("--repo", type=Path, default=Path("."))
    args = parser.parse_args(argv)
    try:
        packages = release_plan.load_packages(args.repo)
        regs = release_plan.Registries(crates=args.crates_url)
        problems, lines = release_plan.crate_name_problems(packages, regs, "", None, datetime.date.today().isoformat())
    except release_plan.PlanError as exc:
        print(f"refused: {exc}", file=sys.stderr)
        return 1
    print("\n".join(lines))
    for problem in problems:
        print(f"refused: {problem}", file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
