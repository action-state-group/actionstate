# SPDX-License-Identifier: BSD-3-Clause
"""TEMPORARY (evidencebook#1623, dropped in the Standard History step 2 part 3): ``evidencebook.standard_history``
is a copy of agent-action-capsule's ``agent_action_capsule.standard_history``. Every vector runs through both
and the results, errors and rebuilt cards must be equal. CI's company-specs job runs this again with
agent-action-capsule's main on the path."""
from __future__ import annotations

import json
from pathlib import Path

import pytest
from agent_action_capsule import standard_history as aac

from evidencebook import standard_history as ours

TESTDATA = Path(__file__).resolve().parents[2] / "testdata"
FILES = [f"standard-history-v0/vectors{s}.json" for s in ("", "-2", "-3", "-4", "-5")] + [
    "standard-history-reader/vectors.json"]
CASES = [(f, c) for f in FILES for c in json.loads((TESTDATA / f).read_text(encoding="utf-8"))["cases"]]


def run(mod, i: dict, derivation: str):
    card = json.loads(i["card_text"]) if "card_text" in i else i["card"]
    try:
        return mod.check_card(card, policy=i.get("policy"), as_of=i.get("as_of"), deals=i.get("deals"),
                              derivation=derivation)
    except ValueError as e:
        return ("error", str(e))


def test_the_names_match() -> None:
    assert ours.PROPERTIES == aac.PROPERTIES and ours.DERIVATIONS == aac.DERIVATIONS
    assert ours.__all__ == aac.__all__
    assert sorted(n for n in dir(aac) if not n.startswith("_")) == sorted(n for n in dir(ours) if not n.startswith("_"))


@pytest.mark.parametrize("f,c", CASES, ids=[f"{f}/{c['id']}" for f, c in CASES])
def test_case(f: str, c: dict) -> None:
    i = c["inputs"]
    # An explicit empty token is an input the reader vectors test, so only an absent one defaults.
    derivation = i["derivation"] if "derivation" in i else "standard_history/1"
    got = run(ours, i, derivation)
    want = run(aac, i, derivation)
    assert got == want
    if isinstance(got, dict):
        assert list(got) == list(want) and ours.is_standard(got) == aac.is_standard(want)
    card = i.get("card")
    if isinstance(got, dict) and ours.is_standard(got) and card and i.get("policy") and i.get("as_of") and i.get("deals") is not None:
        a = i["as_of"]
        kw = dict(holder_kind=card["holder_kind"], controller_class=card["controller_class"], anchor=a["anchor"],
                  anchor_time=a["anchor_time"], first_checkpoint_time=a["first_checkpoint_time"],
                  policy=i["policy"], deals=i["deals"], derivation=derivation,
                  coverage_start_time=a.get("coverage_start_time"))
        assert ours.derive_card(**kw) == aac.derive_card(**kw)
