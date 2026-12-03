# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#600: a seller's published History card opens as a page in Maya's window. The name on the heading is
tied to a key by Maya's own deal record (Sherlock2): a card signed by another key, or with no deal, gets no name."""
from __future__ import annotations

import hashlib
import json
import pathlib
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


# A real signed card of Kestrel's from a hand run of the demo (11 deals: the 10 sample deals held, 1 real deal ruled against),
# its single record signed by SAMPLE_KEY.
CARD = pathlib.Path(__file__).parent / "fixtures" / "kestrel-card-11-deals.json"
SAMPLE_KEY = json.loads(CARD.read_text())["records"][0]["key_id"]


AS_OF = pages._epoch(json.loads(CARD.read_text())["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"])
HELD_BEFORE = AS_OF - 3600  # the seed's held-from minute, an hour before this card


def card_input(*, sample_deals=(10, SAMPLE_KEY, HELD_BEFORE), **over):
    """The page model of the real card; ``over`` changes capsulectl's answer for it."""
    doc = json.loads(CARD.read_text())
    return pages.received_card_input(CARD, verified(doc, **over), seller="kestrel", deals=[], built_at="2026-12-03T02:00:00Z",
                                     sample_deals=sample_deals)


@pytest.mark.parametrize("held_from", [HELD_BEFORE, AS_OF], ids=["an hour before the card", "the card's own minute"])
def test_on_a_card_from_the_seeds_held_from_time_on_the_samples_are_said_held_so_the_real_deals_are_counted(held_from):
    got = card_input(sample_deals=(10, SAMPLE_KEY, held_from))
    assert got["sample"] == 10 and got["sample_outcomes"] == {"held": 10, "did_not_hold": 0, "undecided": 0}


@pytest.mark.parametrize("why, samples", [
    ("the card is older than the seed's held-from minute", (10, SAMPLE_KEY, AS_OF + 60)),
    ("the card counts fewer held deals than there are samples (they aged out of its window)", (11, SAMPLE_KEY, HELD_BEFORE))])
def test_the_count_is_sent_alone_where_the_card_cannot_hold_every_sample_as_held(why, samples):
    got = card_input(sample_deals=samples)
    assert got["sample"] == samples[0] and "sample_outcomes" not in got, why


@pytest.mark.parametrize("why, kw", [
    ("a hosted seller: no count known", {"sample_deals": None}),
    ("a count of 0", {"sample_deals": (0, SAMPLE_KEY, HELD_BEFORE)}),
    ("another key signed this file", {"sample_deals": (10, "cd" * 32, HELD_BEFORE)}),
    ("capsulectl did not find the card VALID", {"verdict": "INVALID"}),
    ("its producer signature did not pass", {"producer_signatures": {"status": "fail"}})])
def test_no_sample_count_is_sent_for_a_card_that_is_not_the_seeded_sellers_verified_one(why, kw):
    got = card_input(**kw)
    assert "sample" not in got and "sample_outcomes" not in got, why


def test_a_bundle_signed_by_more_than_one_key_gets_no_sample_count(tmp_path):
    two = json.loads(CARD.read_text())
    two["records"] = two["records"] + [{**two["records"][0], "key_id": "cd" * 32}]
    f = tmp_path / "two.json"
    f.write_text(json.dumps(two))
    got = pages.received_card_input(f, verified(two), seller="kestrel", deals=[], built_at="2026-12-03T02:00:00Z",
                                    sample_deals=(10, SAMPLE_KEY, HELD_BEFORE))
    assert "sample" not in got


@pytest.mark.parametrize("signer, sent", [(SAMPLE_KEY, 10), ("cd" * 32, None)],
                         ids=["the file is signed by the key the demo read", "the file the demo read was signed by another key"])
def test_the_card_page_passes_the_count_with_the_signer_maya_read(monkeypatch, signer, sent):
    """received_card_page itself carries the count and ``read.signer`` into the model, not only received_card_input."""
    doc = json.loads(CARD.read_text())
    maya = types.SimpleNamespace(name="maya", verify=lambda f, report_on_fail: verified(doc))
    seen = {}
    monkeypatch.setattr(pages, "history_page", lambda view, title: seen.setdefault("view", view) and "")
    monkeypatch.setattr(pages, "write", lambda *a: pathlib.Path("unused"))
    monkeypatch.setattr(pages, "_sample_boundary", lambda name: HELD_BEFORE)
    pages.received_card_page(maya, types.SimpleNamespace(file=CARD, signer=signer), "kestrel", [], 10)
    assert seen["view"].get("sample") == sent


def test_the_card_page_sends_no_count_without_a_finished_seed(monkeypatch, tmp_path):
    """No sample-held-from in the demo home: received_card_page sends neither the count nor a split."""
    doc = json.loads(CARD.read_text())
    maya = types.SimpleNamespace(name="maya", verify=lambda f, report_on_fail: verified(doc))
    seen = {}
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(pages, "history_page", lambda view, title: seen.setdefault("view", view) and "")
    monkeypatch.setattr(pages, "write", lambda *a: pathlib.Path("unused"))
    pages.received_card_page(maya, types.SimpleNamespace(file=CARD, signer=SAMPLE_KEY), "kestrel", [], 10)
    assert "sample" not in seen["view"] and "sample_outcomes" not in seen["view"]
