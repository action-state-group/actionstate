"""The demo's sellers carry their coined names wherever a person sees them (actionstate#4281)."""
from __future__ import annotations

import re
from pathlib import Path

import desktop_server
import pytest

ARD = Path(__file__).resolve().parents[1]
REPO = ARD.parents[1]
#: The old display names, as words. The lower-case ids (``alder``, ``kestrel``, ``tallbrook``, ``sparrow``) stay: published
#: packs, services and command arguments use them.
OLD = re.compile(r"\b(Alder|Kestrel|Tallbrook|Sparrow)\b")


def shown_files() -> list[Path]:
    kept = {".py", ".md", ".yaml", ".yml", ".sh", ".json", ".html", ".txt"}
    files = [p for p in ARD.rglob("*") if p.is_file() and p.suffix in kept
             and "tests" not in p.relative_to(ARD).parts
             and not any(part.startswith(".") or part == "__pycache__" for part in p.relative_to(ARD).parts)]
    return [*files, REPO / "docs/contributing/jump-start.md"]


def test_no_old_display_name_in_the_demo():
    files = shown_files()
    assert any(p.name == "RUNBOOK.md" for p in files)
    found = [f"{p.relative_to(REPO)}:{n}: {line.strip()[:120]}" for p in files
             for n, line in enumerate(p.read_text(encoding="utf-8").splitlines(), 1) if OLD.search(line)]
    assert found == []


@pytest.mark.parametrize("said,key", [("Aldermoss Badge Works", "alder"), ("Kestrelwick", "kestrel"),
                                      ("Brackwillow Desk Supply", "tallbrook"), ("Marlowick Refurb", "sparrow")])
def test_a_coined_name_finds_its_seller(said, key):
    """The tools take the seller by the name a person reads, and still by its id."""
    if key not in desktop_server.SELLERS:
        pytest.skip("the other story's cast")
    assert desktop_server._seller_key(said) == key
    assert desktop_server._seller_key(key) == key
