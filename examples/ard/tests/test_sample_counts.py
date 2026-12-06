# SPDX-License-Identifier: Apache-2.0
"""A card's sample deals are counted one way everywhere (#814, #816), and two tool texts (#813, #818).

#816: Maya's chat said "11 deals, 1 didn't go as agreed" for Kestrel's card while her received card page said 1 deal,
1 not met, plus 10 sample deals. Both now take the split from ``pages.real_counts``, the page's own rule (the seed's
held-from time and the held count).
#814: a seller's own count line names its sample deals and who made them, so a two-sentence answer that repeats the
count says it too.
#818: opening a seller's card as a page names ard_show_history, never ard_assess, as the step before it.
#813: a card fetched before any deal keeps today's heading until capsule-viewer#923 lands (Sherlock2 said yes to a
listing name, which the vendored viewer cannot draw alone)."""
from __future__ import annotations

import json
import pathlib
import types

import pytest

import buyer
import desktop_server as ds
import flow
import pages
import screens
import wording
from cast import HELD_FROM

from test_received_card_page import CARD, SAMPLE_KEY, verified

AS_OF = "2026-12-03T08:00:00Z"
T = pages._epoch(AS_OF)


def card(of=11, held=10, dnh=1, undecided=0, against=1, waiting=0):
    c = {"derivation": "standard_history/3", "outcomes": {"of": of, "held": held, "did_not_hold": dnh, "undecided": undecided},
         "disputes": {"received": {"of": against, "by_outcome": {"against": against, "open": 0, "for": 0, "split": 0,
                                                                "no_finding": 0, "withdrawn": 0, "of": against},
                                  "by_forum": {"auto": against, "network": 0, "rail": 0, "external": 0, "of": against}},
                     "raised": {"of": 0, "by_outcome": {}}}}
    if waiting:
        c["not_counted"] = {"of": waiting, "shop_preauth": 0, "no_witness_time": waiting}
    return c


# -- the rule: pages.real_counts ---------------------------------------------------------------------

def test_a_card_from_the_held_from_time_on_with_every_sample_held_is_split():
    assert pages.real_counts(card(), AS_OF, 10, T) == {"of": 1, "held": 0, "did_not_hold": 1, "undecided": 0}
    assert pages.real_counts(card(), AS_OF, 10, T - 3600)["of"] == 1  # the card's own minute and later both count


@pytest.mark.parametrize("why, c, at, n, held_from", [
    ("the card is older than the seed's held-from time", card(), AS_OF, 10, T + 60),
    ("the card holds fewer held deals than there are samples (aged out)", card(of=8, held=7), AS_OF, 10, T),
    ("the card counts fewer deals than there are samples", card(of=7, held=7, dnh=0), AS_OF, 10, T),
    ("no sample count", card(), AS_OF, 0, T),
    ("no as-of time", card(), None, 10, T),
    ("counts that are not numbers", {"outcomes": {"of": "11", "held": 10}}, AS_OF, 10, T),
    ("no outcomes", {}, AS_OF, 10, T)])
def test_a_card_that_cannot_hold_every_sample_as_held_is_not_split(why, c, at, n, held_from):
    assert pages.real_counts(c, at, n, held_from) is None, why


@pytest.mark.parametrize("held_from, split", [(pages._epoch(json.loads(CARD.read_text())["extensions"]["x-standard-history/v0"]
                                                            ["as_of"]["anchor_time"]) - 3600, True), (2e9, False)])
def test_the_page_says_the_samples_held_exactly_when_the_rule_splits_the_card(held_from, split):
    """The page and the chat share the rule: the page's ``sample_outcomes`` follows real_counts on the same card."""
    doc = json.loads(CARD.read_text())
    got = pages.received_card_input(CARD, verified(doc), seller="kestrel", deals=[], built_at="2026-12-03T02:00:00Z",
                                    sample_deals=(10, SAMPLE_KEY, held_from))
    rec = doc["records"][0]
    c = doc["disclosures"][rec["capsule_id"]]["agent_input"]
    at = doc["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"]
    assert ("sample_outcomes" in got) is split is (pages.real_counts(c, at, 10, held_from) is not None)


# -- the words: screens.card_line -----------------------------------------------------------------------

def test_the_reported_eleven_deal_card_counts_its_one_real_deal_and_the_samples_apart():
    real = pages.real_counts(card(), AS_OF, 10, T)
    assert screens.card_line(card(), samples=(10, real)) == (
        "1 deal, 1 didn't go as agreed (plus the operator's 10 sample deals, not counted). "
        "Disputes received from other parties, across all counted deals: 1 (1 ruled against them).")
    # the name the page gives the holder, or "them" (#829)
    assert screens.card_line(card(), samples=(10, real), holder="Kestrel Print").endswith("1 (1 ruled against Kestrel Print).")


def test_an_older_card_with_a_sample_count_and_no_outcome_counts_says_no_count():
    """As the page: no deal count and no outcome counts, only that they are not shown and why."""
    assert screens.card_line(card(), samples=(10, None)) == (
        "Outcome counts not shown: this history includes the operator's 10 sample deals. "
        "Dispute counts not shown: this history includes sample deals.")  # Sherlock2, ops u571 point 2
    assert "11 deals" not in screens.card_line(card(), samples=(10, None))


def test_a_card_of_samples_only_says_no_deals_yet_and_the_samples():
    c = card(of=10, held=10, dnh=0, against=0)
    assert screens.card_line(c, samples=(10, pages.real_counts(c, AS_OF, 10, T))) == (
        "No deals yet (plus the operator's 10 sample deals, not counted), and no disputes.")


def test_a_deal_waiting_for_a_time_stamp_is_still_said_beside_the_samples():
    c = card(of=10, held=10, dnh=0, against=0, waiting=1)
    assert screens.card_line(c, samples=(10, pages.real_counts(c, AS_OF, 10, T))) == (
        "No deals counted yet: 1 deal waiting for a time-stamp (plus the operator's 10 sample deals, not counted), "
        "and no disputes.")
    assert screens.card_line(c, samples=(10, None)) == (  # no dispute received: no dispute sentence (u571)
        "Outcome counts not shown: this history includes the operator's 10 sample deals. "
        "1 more deal not counted yet: waiting for a time-stamp.")


def test_a_sellers_own_count_names_its_samples_and_who_made_them():
    c = card(of=16, held=16, dnh=0, against=0)
    assert screens.card_line(c, own=True, samples=(15, pages.real_counts(c, AS_OF, 15, T))) == (
        "1 deal · you fell short on none (plus the operator's 15 sample deals, not counted).")  # none received: no sentence
    c = card(of=16, held=16, dnh=0, against=1)
    assert screens.card_line(c, own=True, samples=(15, pages.real_counts(c, AS_OF, 15, T))).endswith(
        "not counted). Disputes received from other parties, across all counted deals: 1 (1 ruled against you).")


def test_a_sellers_longest_own_count_with_its_samples_fits_a_25_word_sentence():
    """Codex round 2: the seller recipe allows sentences of at most 25 words and asks for counts in the tools' words, so
    the count sentence with its samples must fit: deals made in this run, one held, one that can still be disputed."""
    c = card(of=12, held=11, dnh=0, undecided=1, against=0)
    first = screens.card_line(c, own=True, samples=(10, pages.real_counts(c, AS_OF, 10, T))).removesuffix(".")
    assert first == ("2 deals · you did not fall short on the 1 decided deal · 1 can still be disputed (plus the operator's "
                     "10 sample deals, not counted)")
    assert len([w for w in first.split() if w != "·"]) <= 25, first


@pytest.mark.parametrize("samples", [None, (0, None)])
def test_without_a_sample_count_the_line_is_todays(samples):
    assert screens.card_line(card(), samples=samples) == (
        "11 deals, 1 didn't go as agreed. Disputes received from other parties, across all counted deals: 1 "
        "(1 ruled against them).")


def test_the_words_are_wordings():
    assert wording.sample_deals_not_counted(1) == "(plus the operator's 1 sample deal, not counted)"
    assert wording.outcomes_not_shown(1).endswith("includes the operator's 1 sample deal")


# -- where the count comes from: desktop_server._samples ------------------------------------------------

@pytest.mark.parametrize("marker, sellers, want", [
    ("1796290000", "local", (10, 1796290000.0)),
    (None, "local", None),  # no finished seed
    ("not a time", "local", None),  # an unreadable record: no count, the card still shows
    ("1796290000", "hosted", None)],  # a hosted seller's sample history is its own
    ids=["seeded", "no seed", "unreadable", "hosted"])
def test_the_sample_count_is_known_only_for_a_seller_seeded_here(monkeypatch, tmp_path, marker, sellers, want):
    import dnsaid
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, sellers)
    if marker is not None:
        (tmp_path / HELD_FROM).write_text(marker)
    assert ds._samples("kestrel") == want


# -- Maya's chat (#816) -----------------------------------------------------------------------------------

def _history(monkeypatch, tmp_path, entry, marker=str(T - 3600), deals=(), keys=(SAMPLE_KEY,)):
    import dnsaid
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "local")
    (tmp_path / HELD_FROM).write_text(marker)
    s = types.SimpleNamespace(home=tmp_path, maya=object(), evidence={}, entries=[entry], deals=list(deals))
    ev = buyer.Evidence("kestrel")
    ev.card = card()
    (tmp_path / "c.json").write_text(json.dumps({"records": [{"key_id": k} for k in keys]}))  # what the page names the holder by
    ev.read = flow.CardRead(ev.card, "anchor", AS_OF, SAMPLE_KEY, "VALID", "pass", tmp_path / "c.json")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "gather", lambda home, m, e: ev)
    monkeypatch.setattr(screens, "check_lines", lambda e: [])
    monkeypatch.setattr(ds.limits, "sealed", lambda m: None)
    return ds.ard_show_history()


def test_marys_chat_counts_a_seeded_sellers_card_as_her_page_does(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print"})
    assert "History card: 1 deal, 1 didn't go as agreed (plus the operator's 10 sample deals, not counted)." in out, out
    assert "11 deals" not in out
    assert "across all counted deals: 1 (1 ruled against them)." in out, out  # no deal of hers ties a name to the key


def test_marys_chat_names_the_holder_when_her_deal_ties_the_name_to_the_signing_key(monkeypatch, tmp_path):
    deal = types.SimpleNamespace(seller="kestrel", seller_key=SAMPLE_KEY)  # pages.received_holder_name's rule (#829)
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print"}, deals=[deal])
    assert f"1 (1 ruled against {pages.seller_label('kestrel')})." in out, out
    # the page names no holder of a card with a second signing key: neither does the chat
    two = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print"}, deals=[deal], keys=(SAMPLE_KEY, "another key"))
    assert "ruled against them" in two and "sample deals" not in two, two  # and no samples counted, as the page counts none
    other = types.SimpleNamespace(seller="kestrel", seller_key="someone else")
    assert "ruled against them" in _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print"}, deals=[other])


def test_marys_chat_says_no_count_for_a_card_older_than_the_seeds_held_from_time(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print"}, marker=str(T + 60))
    assert "History card: Outcome counts not shown: this history includes the operator's 10 sample deals" in out and "11 deals" not in out


def test_a_hosted_sellers_card_keeps_todays_count(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print", "hosted": True})
    assert "History card: 11 deals, 1 didn't go as agreed." in out and "plus 10 sample deals" not in out


# -- a seller's own card (#814) ---------------------------------------------------------------------------

def test_a_sellers_own_card_line_names_its_sample_deals(monkeypatch, tmp_path):
    import dnsaid
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "local")
    (tmp_path / HELD_FROM).write_text(str(T - 3600))
    p = types.SimpleNamespace(wait_checkpoint=lambda seconds=0, say=None: {}, card_bundle=lambda shared: "card.json",
                              log=lambda line: None, dir=tmp_path, notes=lambda kind="": [])
    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_own", lambda: (p, "Alder Print Co."))
    monkeypatch.setattr(flow, "read_card", lambda b: (card(of=15, held=15, dnh=0, against=0), {"anchor_time": AS_OF}, None))
    monkeypatch.setattr(flow, "deals_made", lambda party: 0)
    out = ds.ard_show_card()
    assert out.splitlines()[1].strip() == (
        "No deals yet (plus the operator's 15 sample deals, not counted), and no disputes."), out
    assert "REFUSED" not in out, out  # a seller's card also reads its own kept disputes (#826)


def test_a_sellers_activity_card_line_names_its_sample_deals(monkeypatch, tmp_path):
    """The activity tool's own card line (the first answer's), not only ard_show_card's."""
    import dnsaid
    from test_seller_voice import _Agent
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "local")
    (tmp_path / HELD_FROM).write_text(str(T - 3600))
    agent = _Agent(tmp_path)
    (tmp_path / "kestrel").mkdir()
    monkeypatch.setattr(ds, "ROLE", "kestrel")
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(flow, "read_card", lambda b: (card(of=10, held=10, dnh=0, against=0), {"anchor_time": AS_OF}, None))
    out = ds.ard_seller_activity()
    line = next(x for x in out.splitlines() if x.startswith("your History card"))
    assert line.endswith(": No deals yet (plus the operator's 10 sample deals, not counted), and no "
                         "disputes."), line


# -- #818: opening a card as a page ------------------------------------------------------------------------

def test_opening_a_sellers_card_as_a_page_names_the_history_step_and_no_assessment(monkeypatch):
    doc = ds.ard_open_card_page.__doc__
    assert "ard_show_history" in doc and "ard_assess" not in doc and "run no assessment and repeat none" in doc
    assert "answer with this tool's line only" in doc
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(evidence={}, deals=[]))
    out = ds.ard_open_card_page("kestrel")
    assert out.startswith("REFUSED") and "call ard_show_history first" in out and "ard_assess" not in out


def test_a_card_refused_when_last_fetched_can_be_opened_once_a_later_fetch_checks_it(monkeypatch, tmp_path):
    """Codex round 2: a seller that had published no card when Maya looked leaves ev.read None; once it publishes, a
    later request still reaches its page through one ard_show_history, which the refusal names (once per answer)."""
    ev = types.SimpleNamespace(read=None)
    s = types.SimpleNamespace(maya=object(), evidence={"kestrel": ev}, deals=[])
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a: tmp_path / "p.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    out = ds.ard_open_card_page("kestrel")
    assert out.startswith("REFUSED") and "call ard_show_history first" in out
    ev.read = types.SimpleNamespace(signer=SAMPLE_KEY, file=tmp_path / "c.json")  # the later ard_show_history checked it
    assert ds.ard_open_card_page("kestrel") == "Kestrel Print's History card page opened in the browser."
    doc = " ".join(ds.ard_open_card_page.__doc__.split())
    assert "once more" in doc and "make no further call in that answer" in doc
    assert "say only \"That card's page can't be opened right now.\"" in doc  # Codex round 3, Sherlock2's words


def test_a_fetched_card_opens_with_the_page_line_alone(monkeypatch, tmp_path):
    read = types.SimpleNamespace(signer=SAMPLE_KEY, file=tmp_path / "c.json")
    s = types.SimpleNamespace(maya=object(), evidence={"kestrel": types.SimpleNamespace(read=read)}, deals=[])
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a: tmp_path / "p.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    assert ds.ard_open_card_page("kestrel") == "Kestrel Print's History card page opened in the browser."


# -- #813: today's pre-deal heading, until capsule-viewer#923 ---------------------------------------------

def test_a_card_fetched_before_any_deal_keeps_the_history_card_heading(monkeypatch):
    """Sherlock2 said yes to "History · Kestrel Print (name from its ARD listing, not checked)" (buzz 98d6d28e), but the
    vendored viewer's holder name also rewrites "Signed by key" and "As its holder reported.", which she keeps; until
    capsule-viewer#923, a card with no deal of Maya's has no name and the browser title says "History card"."""
    doc = json.loads(CARD.read_text())
    maya = types.SimpleNamespace(name="maya", verify=lambda f, report_on_fail: verified(doc))
    seen = {}
    monkeypatch.setattr(pages, "history_page", lambda view, title: seen.update(view=view, title=title) or "")
    monkeypatch.setattr(pages, "write", lambda *a: pathlib.Path("unused"))
    pages.received_card_page(maya, types.SimpleNamespace(file=CARD, signer=SAMPLE_KEY), "kestrel", [], None)
    assert seen["view"]["holder"] == {} and seen["title"] == "History card"


# -- PR 825's hand run, P3 2: the sample deals are said once ---------------------------------------------

def test_marys_card_says_its_sample_deals_once(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print"})
    assert "(plus the operator's 10 sample deals, not counted)" in out and "Its first 10 deals" not in out, out
    assert "These are the seller's own counts." in out


def test_a_hosted_sellers_card_keeps_its_sample_note(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrel Print", "hosted": True})
    assert "Its first 10 deals are sample history the operator made before this run." in out


@pytest.mark.parametrize("made, want", [
    (0, "No deal has been made in this run yet."),
    (1, "That deal was made in this run (simulated payment, no money moved)."),
    (2, "Those 2 deals were made in this run (simulated payment, no money moved).")])
def test_a_sellers_note_under_a_count_that_names_the_samples_says_only_this_runs_deals(made, want):
    """Sherlock2's words, PR 825 round 2."""
    assert screens.own_sample_note("kestrel", made, False, counted=True) == want
    assert screens.own_sample_note("kestrel", 1, True, counted=True) == "That deal was made in this run on the real Lightning rail."
    assert screens.own_sample_note("kestrel", made, False).startswith("Your first 10 deals are sample history")  # as before


def test_a_sellers_card_says_its_sample_deals_once(monkeypatch, tmp_path):
    import dnsaid
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "local")
    (tmp_path / HELD_FROM).write_text(str(T - 3600))
    p = types.SimpleNamespace(wait_checkpoint=lambda seconds=0, say=None: {}, card_bundle=lambda shared: "card.json",
                              log=lambda line: None, dir=tmp_path, notes=lambda kind="": [])
    monkeypatch.setattr(ds, "ROLE", "alder")
    monkeypatch.setattr(ds, "_own", lambda: (p, "Alder Print Co."))
    monkeypatch.setattr(flow, "read_card", lambda b: (card(of=15, held=15, dnh=0, against=0), {"anchor_time": AS_OF}, None))
    monkeypatch.setattr(flow, "deals_made", lambda party: 0)
    out = ds.ard_show_card()
    assert out.splitlines()[2].strip() == "No deal has been made in this run yet." and "Your first 15" not in out, out
    assert "REFUSED" not in out, out  # a seller's card also reads its own kept disputes (#826)
