# SPDX-License-Identifier: Apache-2.0
"""Scenario B's sealed terms file and the buyer's signed mandate yes (evidencebook#1818), each sealed into a real node
book with capsulectl-deal and checked the way the other side checks it."""
from __future__ import annotations

import json
import os
from pathlib import Path

import pytest

import authorize as az
import offer_terms as ot
import party as pt

pytestmark = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")

TERMS = Path(__file__).resolve().parents[1] / "scenario_b" / "terms"


@pytest.fixture
def parties(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    becket = pt.Party(tmp_path, "becket").create("node", neutral=True, witness=False)
    tallbrook = pt.Party(tmp_path, "tallbrook").create("node", neutral=True, witness=False)
    return becket, tallbrook


def test_standing_approval_counts_only_under_the_sealed_digest(parties, tmp_path):
    _, tallbrook = parties
    terms = ot.load(TERMS / "tallbrook.md")
    assert az.sealed_digest(tallbrook, terms) is None
    first = az.seal_terms(tallbrook, terms)
    assert az.seal_terms(tallbrook, terms)["record_id"] == first["record_id"]  # once per digest
    assert az.sealed_digest(tallbrook, terms) == terms.digest
    edited = tmp_path / "pack-definition.json"  # the same pack with one rule changed: another digest
    edited.write_bytes(terms.pack.read_bytes().replace(b'"max_rounds":2', b'"max_rounds":3'))
    assert az.sealed_digest(tallbrook, ot.load_pack(edited)) is None


def test_the_seller_takes_the_buyers_yes_for_this_order_and_amount(parties, tmp_path):
    becket, tallbrook = parties
    yes = az.mandate_yes(becket, "o-1", tallbrook.key_id, 1500, 2000, tmp_path / "yes.json")
    assert az.check_mandate(tallbrook, yes, becket.key_id, "o-1", 1500) == ""
    assert "another amount" in az.check_mandate(tallbrook, yes, becket.key_id, "o-1", 1400)
    assert "another order" in az.check_mandate(tallbrook, yes, becket.key_id, "o-2", 1500)
    assert "not signed by the buyer" in az.check_mandate(tallbrook, yes, tallbrook.key_id, "o-1", 1500)


def test_no_no_is_ever_signed(parties, tmp_path):
    becket, tallbrook = parties
    assert az.mandate_yes(becket, "o-1", tallbrook.key_id, 2500, 2000, tmp_path / "yes.json") is None
    assert az.mandate_yes(becket, "o-1", tallbrook.key_id, 1500, None, tmp_path / "yes.json") is None
    assert becket.notes(az.MANDATE_YES) == [] and not (tmp_path / "yes.json").exists()


def test_a_yes_changed_after_signing_does_not_verify(parties, tmp_path):
    becket, tallbrook = parties
    yes = az.mandate_yes(becket, "o-1", tallbrook.key_id, 1500, 2000, tmp_path / "yes.json")
    data = json.loads(yes.read_text())
    for d in data["disclosures"].values():
        d["agent_input"]["statement"]["amount_msat"] = 1000
    yes.write_text(json.dumps(data))
    assert "did not verify" in az.check_mandate(tallbrook, yes, becket.key_id, "o-1", 1000)


def test_a_yes_to_another_seller_is_refused(parties, tmp_path):
    becket, tallbrook = parties
    yes = az.mandate_yes(becket, "o-1", "0" * 64, 1500, 2000, tmp_path / "yes.json")
    assert "another order or seller" in az.check_mandate(tallbrook, yes, becket.key_id, "o-1", 1500)


def test_a_yes_never_says_an_order_fits_a_7_day_limit_already_spent(parties, tmp_path):
    # Sherlock2 on #1920 (Buzz a40f1faf): after the 1,500 msat dock is paid, a 9,000 msat 7-day limit leaves 7,500, so no
    # yes is signed for 8,490; 10,000 leaves 8,500, which covers it. An offer only asked for commits nothing.
    becket, tallbrook = parties
    assert az.mandate_yes(becket, "o-1", tallbrook.key_id, 1500, 10_000, tmp_path / "a.json", 9000) is not None
    assert az.committed(becket) == 0  # a yes alone is not a payment
    az.note_paid(becket, "deal-1", 1500)
    az.note_paid(becket, "deal-1", 1500)  # once per deal
    assert az.committed(becket) == 1500
    assert az.committed(becket, now=__import__("time").time() + 8 * 86400) == 0  # outside the 7 days
    assert az.mandate_yes(becket, "o-2", tallbrook.key_id, 8490, 10_000, tmp_path / "b.json", 9000) is None
    assert az.mandate_yes(becket, "o-2", tallbrook.key_id, 8490, 10_000, tmp_path / "c.json", 10_000) is not None
    assert not az.mandate_covers(10_000, 8490, 9000, 1500) and az.mandate_covers(10_000, 8490, None, 1500)
