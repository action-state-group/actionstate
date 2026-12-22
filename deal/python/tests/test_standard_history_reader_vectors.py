# SPDX-License-Identifier: BSD-3-Clause
"""The standard history reader vectors (``vectors/standard-history-reader/``).

Every case runs ``actionstate_deal.standard_history_card.check_card`` from its inputs, read with
the standard ``json`` module (so ``2.0`` stays a float), and compares the whole ``expected``
block, or expects ``ValueError`` where the case says ``error``. The test regenerates the set and
requires it byte-identical to the committed files. ``standardhistory/`` runs the same cases in Go, and capsule-viewer's TypeScript checker covers
them in its own repository.
"""
from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

import pytest

from actionstate_deal import standard_history_card as sh

ROOT = Path(__file__).resolve().parents[3]
VECTORS = ROOT / "testdata" / "standard-history-reader"
GENERATOR = ROOT / "python" / "scripts" / "generate_standard_history_reader_vectors.py"
DATA = json.loads((VECTORS / "vectors.json").read_text(encoding="utf-8"))
CASES = DATA["cases"]


def _check(c: dict) -> dict:
    i = c["inputs"]
    card = json.loads(i["card_text"]) if "card_text" in i else i["card"]
    return sh.check_card(card, policy=i.get("policy"), as_of=i.get("as_of"), deals=i.get("deals"),
                         derivation=i["derivation"])


def test_header():
    assert DATA["spec"] == "spec/standard-history-v0.md"
    assert DATA["properties"] == list(sh.PROPERTIES)
    assert DATA["count"] == len(CASES)
    assert all("derivation" in c["inputs"] for c in CASES)


@pytest.mark.parametrize("c", CASES, ids=[c["id"] for c in CASES])
def test_case(c):
    if c["expected"].get("error"):
        with pytest.raises(ValueError):
            _check(c)
        return
    got = _check(c)
    assert list(got) == list(sh.PROPERTIES)
    assert got == c["expected"]["properties"]
    assert sh.is_standard(got) is c["expected"]["standard"]
    assert [k for k in sh.PROPERTIES if got[k] == "FAIL"] == c["expected"]["fails"]


def test_every_token_and_both_outcomes_are_covered():
    tokens = {c["inputs"]["derivation"] for c in CASES}
    assert set(sh.DERIVATIONS) <= tokens
    assert any(c["expected"].get("error") for c in CASES)
    assert any(not c["expected"].get("error") for c in CASES)


def test_generator_reproduces_the_committed_files(tmp_path):
    subprocess.run([sys.executable, str(GENERATOR), "--out", str(tmp_path)], check=True,
                   cwd=GENERATOR.parent)
    for name in ("vectors.json", "manifest.json"):
        assert (tmp_path / name).read_bytes() == (VECTORS / name).read_bytes(), name
