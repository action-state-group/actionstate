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
# The reader corpus's /6 cases are left out with the /6 names below: this copy alone has /6.
CASES = [(f, c) for f in FILES for c in json.loads((TESTDATA / f).read_text(encoding="utf-8"))["cases"]
         if c["inputs"].get("derivation") != "standard_history/6"]


def run(mod, i: dict, derivation: str):
    card = json.loads(i["card_text"]) if "card_text" in i else i["card"]
    try:
        return mod.check_card(card, policy=i.get("policy"), as_of=i.get("as_of"), deals=i.get("deals"),
                              derivation=derivation)
    except ValueError as e:
        return ("error", str(e))


# standard_history/6 (SH §15) is this copy's alone: agent-action-capsule#992 teaches it to that
# repository's Go and TS readers, not to its Python copy, which this step retires. Every other name
# must still match, and a /6 name appearing there fails this test, so the list is dropped then.
ONLY_HERE = {"standard_history/6", "DERIVATION_6", "COUNTS_ALL", "DELIVERY_PARTS", "RETURN_CONDITIONS",
             "RETURN_PARTS", "RETURN_SIDES", "ROW_KINDS", "ROW_MEMBERS_6", "STATED_BY", "STATED_BY_STATUS"}


def _shared(names) -> list:
    return [n for n in names if n not in ONLY_HERE]


def test_the_names_match() -> None:
    assert ours.PROPERTIES == aac.PROPERTIES and _shared(ours.DERIVATIONS) == list(aac.DERIVATIONS)
    assert _shared(ours.__all__) == list(aac.__all__)
    theirs = sorted(n for n in dir(aac) if not n.startswith("_"))
    assert not ONLY_HERE & set(theirs) and not ONLY_HERE & set(aac.DERIVATIONS)
    assert theirs == sorted(_shared(n for n in dir(ours) if not n.startswith("_")))
    assert ONLY_HERE <= set(dir(ours)) | set(ours.DERIVATIONS)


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
