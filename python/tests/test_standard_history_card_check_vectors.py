"""The card checks a staple check runs with nothing but the card (card_form, counts_integral and
denominator, /1 and /3) give Go's accept or refuse verdict on every card of
testdata/staple/card-check.json, which Go writes (standardhistory/card_check_vectors_test.go) and
the Rust crate evidencebook-deal reads too (evidencebook#1624)."""

import json
from pathlib import Path

from evidencebook import standard_history as sh
from evidencebook.request import strict_json

VECTORS = Path(__file__).resolve().parents[2] / "testdata" / "staple" / "card-check.json"
CHECKS = ("card_form", "counts_integral", "denominator")


def test_every_card_has_gos_verdict():
    cases = json.loads(VECTORS.read_text())
    assert {c["derivation"] for c in cases} == {"standard_history/1", "standard_history/3"}
    assert {c["accept"] for c in cases} == {True, False}
    wrong = []
    for case in cases:
        got = sh.check_card(strict_json(case["card"].encode()), derivation=case["derivation"])
        if all(got[name] == "PASS" for name in CHECKS) != case["accept"]:
            wrong.append((case["name"], got))
    assert not wrong
