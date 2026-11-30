# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#600: a seller's published History card opens as a page in Maya's window. The name on the heading is
tied to a key by Maya's own deal record (Sherlock2): a card signed by another key, or with no deal, gets no name."""
from __future__ import annotations

import hashlib
import json
import types

import pytest

import pages

KEY = "ab" * 32


def deals(seller="alder", key=KEY):
    return [types.SimpleNamespace(seller=seller, seller_key=key)]


def test_a_card_signed_by_the_key_of_marys_deal_with_that_seller_is_headed_by_its_name():
    assert pages.received_holder_name(KEY, "alder", deals()) == "Alder Print Co."


@pytest.mark.parametrize("signer, held", [("cd" * 32, deals()), (KEY, deals("kestrel")), (KEY, []), ("cd" * 32, [])],
                         ids=["another key", "a deal with another seller", "no deal", "no deal, another key"])
def test_a_card_whose_key_her_deal_does_not_give_has_no_name(signer, held):
    assert pages.received_holder_name(signer, "alder", held) is None


BUNDLE = {"extensions": {"x-standard-history/v0": {"as_of": {"anchor_time": "2026-11-30T18:00:00Z"}}}, "records": [{"key_id": KEY}]}


def verified(doc, **over):
    text = pages._canonical(doc)
    out = {"verdict": "VALID", "bundle_digest": hashlib.sha256(text.encode()).hexdigest(),
           "producer_signatures": {"status": "pass"}, "checkpoint": {"status": "pass"},
           "reader_witnesses": {"status": "pass"}}
    return {**out, **over}


def test_the_page_model_carries_the_signed_card_and_capsulectls_answer_and_no_rows(tmp_path):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(BUNDLE))
    got = pages.received_card_input(f, verified(BUNDLE), seller="alder", deals=deals(), built_at="2026-11-30T19:00:00Z")
    assert got["reader"] == "recipient" and got["audience"] == {"kind": "shared"} and got["rows"] == [] and got["checks"] == []
    assert got["holder"] == {"name": "Alder Print Co."}
    m = got["machine"]
    assert m["text"] == pages._canonical(BUNDLE) and m["verify"]["bundle_digest"] == hashlib.sha256(m["text"].encode()).hexdigest()
    assert m["verify"]["checks"] == {"producer_signatures": "pass", "checkpoint": "pass", "witnesses": "pass"}
    assert m["verify"]["witness"]["at"] == "2026-11-30T18:00:00Z"  # a passed witness check names its time


def test_no_name_leaves_the_holder_without_one_and_a_withheld_witness_names_no_witness(tmp_path):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(BUNDLE))
    got = pages.received_card_input(f, verified(BUNDLE, reader_witnesses={"status": "withheld"}), seller="alder", deals=[], built_at="2026-11-30T19:00:00Z")
    assert got["holder"] == {} and got["machine"]["verify"]["checks"]["witnesses"] == "withheld"
    assert "witness" not in got["machine"]["verify"]
    none = pages.received_card_input(f, verified(BUNDLE, reader_witnesses=None), seller="alder", deals=[], built_at="2026-11-30T19:00:00Z")
    assert "witnesses" not in none["machine"]["verify"]["checks"]  # no receipt carried: nothing is claimed


def test_a_file_that_is_not_the_bundle_capsulectl_verified_gets_no_page(tmp_path):
    f = tmp_path / "card.json"
    f.write_text(json.dumps({**BUNDLE, "extra": 1}))
    with pytest.raises(pages.pt.Refused, match="not the file capsulectl verified"):
        pages.received_card_input(f, verified(BUNDLE), seller="alder", deals=[], built_at="2026-11-30T19:00:00Z")


def test_the_name_follows_the_signer_of_the_file_that_is_drawn_not_a_key_read_before(tmp_path):
    # the card file Maya fetched is replaced by a valid card of another key: it must not borrow the first seller's name
    other = {**BUNDLE, "records": [{"key_id": "cd" * 32}]}
    f = tmp_path / "card.json"
    f.write_text(json.dumps(other))
    got = pages.received_card_input(f, verified(other), seller="alder", deals=deals(), built_at="2026-11-30T19:00:00Z")
    assert got["holder"] == {}


def test_the_browser_title_names_the_seller_only_when_the_heading_does(monkeypatch, tmp_path):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(BUNDLE))
    maya = types.SimpleNamespace(name="maya", verify=lambda *a, **k: verified(BUNDLE))
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages, "viewer_script", lambda: "")
    read = types.SimpleNamespace(file=f, signer=KEY)
    named = pages.received_card_page(maya, read, "alder", deals()).read_text()
    plain = pages.received_card_page(maya, read, "alder", []).read_text()
    assert "<title>History · Alder Print Co.</title>" in named and "<title>History card</title>" in plain
    assert "Alder Print Co." not in plain


@pytest.mark.parametrize("over, why", [
    ({"verdict": "INVALID"}, "an INVALID card's key id is only what its file claims"),
    ({"producer_signatures": {"status": "fail"}}, "its producer signature did not pass"),
    ({"producer_signatures": None}, "capsulectl did not report the producer signature")])
def test_a_card_capsulectl_did_not_find_valid_with_its_signature_passing_is_never_named(tmp_path, over, why):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(BUNDLE))
    got = pages.received_card_input(f, verified(BUNDLE, **over), seller="alder", deals=deals(), built_at="2026-11-30T19:00:00Z")
    assert got["holder"] == {}, why


def test_a_bundle_with_records_of_more_than_one_key_is_not_named(tmp_path):
    two = {**BUNDLE, "records": [{"key_id": KEY}, {"key_id": "cd" * 32}]}
    f = tmp_path / "card.json"
    f.write_text(json.dumps(two))
    assert pages.received_card_input(f, verified(two), seller="alder", deals=deals(), built_at="2026-11-30T19:00:00Z")["holder"] == {}


def test_an_invalid_card_claiming_the_deals_key_gets_no_name_in_its_heading_or_its_browser_title(monkeypatch, tmp_path):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(BUNDLE))
    maya = types.SimpleNamespace(name="maya", verify=lambda *a, **k: verified(BUNDLE, verdict="INVALID", producer_signatures={"status": "fail"}))
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages, "viewer_script", lambda: "")
    text = pages.received_card_page(maya, types.SimpleNamespace(file=f, signer=KEY), "alder", deals()).read_text()
    assert "<title>History card</title>" in text and "Alder Print Co." not in text
