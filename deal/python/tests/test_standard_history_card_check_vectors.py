"""The card checks a staple check runs with nothing but the card (card_form, counts_integral and
denominator, /1 and /3) give Go's results on every card of
testdata/staple/card-check.json, which Go writes (standardhistory/card_check_vectors_test.go) and
the Rust crate actionstate-deal reads too (evidencebook#1624)."""

import json
from pathlib import Path

from actionstate_deal import standard_history_card as sh
from capsule_evidence_store.request import strict_json

VECTORS = Path(__file__).resolve().parents[3] / "testdata" / "staple" / "card-check.json"
CHECKS = ("card_form", "counts_integral", "denominator")


def test_every_card_has_gos_results():
    cases = json.loads(VECTORS.read_text())
    assert {c["derivation"] for c in cases} == {"standard_history/1", "standard_history/3"}
    assert {c["accept"] for c in cases} == {True, False}
    wrong = []
    for case in cases:
        got = sh.check_card(strict_json(case["card"].encode()), derivation=case["derivation"])
        properties = {name: got[name] for name in CHECKS}
        accept = all(status == "PASS" for status in properties.values())
        if properties != {name: case[name] for name in CHECKS} or accept != case["accept"]:
            wrong.append((case["name"], got))
    assert not wrong
