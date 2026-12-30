# SPDX-License-Identifier: Apache-2.0
"""A file a reader follows names no package this repository does not ship (actionstate#4445)."""
from __future__ import annotations

import re
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
FOLLOWED = ("AI-BOOTSTRAP.md", "SKILL.md", "README.md")
SKIPPED_DIRS = {".git", "node_modules", "target", ".venv", ".claude"}
# A module to import or a distribution to install. Saying that such a package
# is not needed, or that a format came from it, is not an instruction.
UNSHIPPED = re.compile(r"\bcapsule_(?:compiler|judge)\b|pip install [^\n`]*capsule-(?:compiler|judge)\b")


def _followed_files() -> list[Path]:
    return sorted(
        p
        for name in FOLLOWED
        for p in ROOT.rglob(name)
        if not SKIPPED_DIRS.intersection(p.relative_to(ROOT).parts)
    )


def test_no_followed_file_names_an_unshipped_package() -> None:
    files = _followed_files()
    assert ROOT / "packs" / "airline-engagement" / "AI-BOOTSTRAP.md" in files
    named = [
        f"{path.relative_to(ROOT)}: {found.group(0)}"
        for path in files
        for found in UNSHIPPED.finditer(path.read_text(encoding="utf-8"))
    ]
    assert not named


@pytest.mark.parametrize(
    "line",
    ["runs a judge (`capsule_compiler.judge_agent`)", "from capsule_judge import x", "pip install capsule-compiler"],
)
def test_the_pattern_catches_an_instruction(line: str) -> None:
    assert UNSHIPPED.search(line)
