# SPDX-License-Identifier: Apache-2.0
"""evidencebook#3630: a commitment as a stranger meets it. Its sharing rules are at the address as written, read from the
commitment's own URL; the words drawn from it say when it was signed, that its time limit is only a promise, and what each item
it names is, and never that it is current or valid."""
from __future__ import annotations

import hashlib
import json
from urllib.parse import urljoin

import pytest

import ard
import wording
from acp import demo as acp_demo
from cast import SELLERS
from hosted import server
from _acp_world import World
from test_acp_demo import _demo as acp_demo_at, _found as found
from test_static_listing import ORIGIN, built, sellers, signed_commitment  # noqa: F401


def _policy_matches(url: str, read) -> None:
    doc = json.loads(read(url))
    policy = read(urljoin(url, doc["lcap"]["policy_uri"]))
    assert "sha256:" + hashlib.sha256(policy).hexdigest() == "sha256:" + doc["lcap"]["policy_digest"]


def test_a_built_listings_policy_is_at_the_address_as_written(sellers):  # noqa: F811
    files = built(sellers)
    for e in json.loads(files[".well-known/ard.json"])["entries"]:
        _policy_matches(e["url"], lambda url: files[url.removeprefix(ORIGIN + "/")])


def test_a_hosted_sellers_policy_is_at_the_address_as_written(tmp_path):
    policy = b'{"seller": "alder"}'
    commitments = tmp_path / "base" / "stage" / "commitments"
    (commitments / "policies").mkdir(parents=True)
    octets = signed_commitment(policy)
    (commitments / "alder.json").write_bytes(octets)
    (commitments / json.loads(octets)["lcap"]["policy_uri"]).write_bytes(policy)
    get = server.base_pages(tmp_path, "alder", "https://alder.invalid")
    listed = json.loads(get(ard.WELL_KNOWN))["entries"][0]
    _policy_matches(listed["url"], lambda url: get(url.removeprefix("https://alder.invalid")))


@pytest.mark.parametrize("name", sorted(SELLERS))
def test_every_item_a_demo_seller_discloses_has_its_two_lines(name):
    for item in SELLERS[name]["discloses"]["subjects"] + SELLERS[name]["discloses"]["derivations"]:
        assert len(wording.COMMITMENT_ITEMS[item]) == 2


#: The spec table's rows as written there (agent-action-capsule evidence-commitment-words-v0.md), so a changed word here fails.
ROWS = {
    "checkpoints": "You can ask for signed snapshots of one log, with any outside receipts for them. No records. The seller may refuse. Once checked, an answer shows what the log committed to. It does not show what any record says, or that everything was recorded.",
    "history_card/2": "You can ask for a sample of signed snapshots of one log, with any outside receipts, each after the first with a proof that it extends the one listed before. No record content. The seller may refuse. Once checked, it shows the listed snapshots are one history. It does not show what happened in any deal, or that everything was recorded.",
    "standard_history/6": "You can ask for one History card: counts from one log, over a stated time window, of how its deals turned out and their disputes, the returns the seller made as a buyer, and the deliveries it owed as a seller. No names or items; money appears only as size ranges. The seller may refuse. The counts are the seller's own. They are recomputed only by someone given the records behind them. The card does not show what happened in any one deal, or that everything was recorded.",
    "full_history": "You can ask for every original record of one log, up to the snapshot the answer names. The seller may refuse. Once checked against that snapshot, an answer shows what the log held up to it. It does not show that a record is true, or that everything was recorded.",
}


@pytest.mark.parametrize("duration,words", [("PT1H", "1 hour"), ("PT24H", "24 hours"), ("P2D", "2 days"), ("PT90S", "90 seconds"),
                                            ("P1DT2H", "1 day and 2 hours"), ("P1DT2H30M", "1 day, 2 hours and 30 minutes"),
                                            ("P1W", "P1W"), ("P1DT", "P1DT"), ("PT", "PT"), ("PT0H", "PT0H"), ("P0DT0S", "P0DT0S"), ("PT1H0M", "1 hour"), ("P", "P"), ("soon", "soon")])
def test_the_time_limit_in_words(duration, words):
    assert wording.commitment_within(duration) == words


def test_the_lines_are_the_spec_tables():
    assert {k: " ".join(v) for k, v in wording.COMMITMENT_ITEMS.items()} == ROWS


def test_the_signed_demo_terms_are_shown_with_the_words():
    shown = []
    w = World()
    acp_demo_at(w, lambda text: shown.append(text) or True).buy(found(w), 1)
    assert "Signed on " in shown[0] and wording.COMMITMENT_PROMISE in shown[0]
    assert f"\n- history_card/2: {ROWS['history_card/2']}" in shown[0]


def test_the_words_of_a_commitment(monkeypatch):
    import commitment
    monkeypatch.setattr(commitment, "verify", lambda doc: None)
    doc = {"key_id": "ab" * 32, "issued_at": "2026-12-26T12:00:00Z", "answers_within": "PT1H",
           "answers": {"subjects": ["checkpoints"], "derivations": ["history_card/2", "unheard_of/1"]}}
    words = acp_demo.commitment_words(json.dumps(doc).encode(), "Aldermoss Badge Works")
    assert "within 1 hour (Its own promise. Nothing enforces it.)" in words
    assert "Signed on 2026-12-26. No newer one was found here." in words
    for item in ("checkpoints", "history_card/2"):
        get, shows = wording.COMMITMENT_ITEMS[item]
        assert f"\n- {item}: {get} {shows}" in words
    assert "\n- unheard_of/1: No plain description of this item." in words
    assert "current" not in words.lower() and "valid" not in words.lower()
