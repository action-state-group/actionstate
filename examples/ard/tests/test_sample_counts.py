# SPDX-License-Identifier: Apache-2.0
"""A card's sample deals are said one way everywhere (#814, #816), and two tool texts (#813, #818).

#816: Maya's chat said "11 deals, 1 didn't go as agreed" for Kestrelwick's card while her received card page said 1 deal,
1 not met, plus 10 sample deals. Both count the card's own totals and add the page's one sample line (Sherlock's ruling
on evidencebook#2422: samples are labelled, never subtracted); ``pages.real_counts`` (the seed's held-from time and the held
count) decides for both whether the line says how many they are.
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
TAIL = "the signed file does not mark which)"
MAY = "(this history may include sample data; the signed file does not mark which deals)"


def card(of=11, held=10, dnh=1, undecided=0, against=1):
    c = {"derivation": "standard_history/6", "outcomes": {"of": of, "held": held, "did_not_hold": dnh, "undecided": undecided},
         "disputes": {"received": {"of": against, "by_outcome": {"against": against, "open": 0, "for": 0, "split": 0,
                                                                "no_finding": 0, "withdrawn": 0, "of": against},
                                  "by_forum": {"auto": against, "network": 0, "rail": 0, "external": 0, "of": against}},
                     "raised": {"of": 0, "by_outcome": {}}}}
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

def test_the_reported_eleven_deal_card_counts_the_cards_totals_and_names_its_samples():
    real = pages.real_counts(card(), AS_OF, 10, T)
    assert screens.card_line(card(), samples=(10, real)) == (
        f"11 deals, 1 didn't go as agreed (10 of these 11 deals are sample data; {TAIL}. "
        "Disputes received from other parties, across all counted deals: 1 (1 ruled against them). " + wording.DISPUTES_TAKEN_IN_ONLY)
    # the name the page gives the holder, or "them" (#829)
    assert screens.card_line(card(), samples=(10, real), holder="Kestrelwick Badge Works").endswith("1 (1 ruled against Kestrelwick Badge Works). " + wording.DISPUTES_TAKEN_IN_ONLY)


def test_a_card_that_cannot_be_split_keeps_its_totals_and_says_only_that_it_may_hold_samples():
    assert screens.card_line(card(), samples=(10, None)) == (
        f"11 deals, 1 didn't go as agreed {MAY}. "
        "Disputes received from other parties, across all counted deals: 1 (1 ruled against them). " + wording.DISPUTES_TAKEN_IN_ONLY)


def test_a_card_of_samples_only_counts_them_and_names_them():
    c = card(of=10, held=10, dnh=0, against=0)
    assert screens.card_line(c, samples=(10, pages.real_counts(c, AS_OF, 10, T))) == (
        f"10 deals, every one went as agreed (10 of these 10 deals are sample data; {TAIL}.")


def test_a_sellers_own_count_names_its_samples_and_who_made_them():
    c = card(of=16, held=16, dnh=0, against=0)
    assert screens.card_line(c, own=True, samples=(15, pages.real_counts(c, AS_OF, 15, T))) == (
        "1 deal, and it was met (plus the operator's 15 sample deals, not counted here; the buyer's page counts them, labelled as sample data).")  # none received: no sentence
    c = card(of=16, held=16, dnh=0, against=1)
    assert screens.card_line(c, own=True, samples=(15, pages.real_counts(c, AS_OF, 15, T))).endswith(
        "labelled as sample data). Disputes received from other parties, across all counted deals: 1 (1 ruled against you). " + wording.DISPUTES_TAKEN_IN_ONLY)


def test_a_sellers_one_sample_deal_is_said_in_the_singular():
    assert wording.sample_deals_not_counted(1) == (
        "(plus the operator's 1 sample deal, not counted here; the buyer's page counts it, labelled as sample data)")


def test_a_sellers_longest_own_count_is_said_whole_with_its_samples():
    """Since #925 a seller's reply says the card's counts whole, outside its own sentences' 25-word limit, so the test
    pins the text, not its length: deals made in this run, one held, one that can still be disputed."""
    c = card(of=12, held=11, dnh=0, undecided=1, against=0)
    first = screens.card_line(c, own=True, samples=(10, pages.real_counts(c, AS_OF, 10, T))).removesuffix(".")
    assert first == "2 deals, 0 not met, 1 not final yet (plus the operator's 10 sample deals, not counted here; the buyer's page counts them, labelled as sample data)"


@pytest.mark.parametrize("samples", [None, (0, None)])
def test_without_a_sample_count_the_line_is_todays(samples):
    assert screens.card_line(card(), samples=samples) == (
        "11 deals, 1 didn't go as agreed. Disputes received from other parties, across all counted deals: 1 "
        "(1 ruled against them). " + wording.DISPUTES_TAKEN_IN_ONLY)


def test_the_sample_clause_says_the_pages_two_sentences():
    """The viewer's own strings, so a change to them in this checkout fails here: the same words, inside the count's
    sentence."""
    page = json.loads((pathlib.Path(__file__).resolve().parents[3]
                       / "report/viewer/ts/src/wording/history-view.en.json").read_text())
    said = {k: v for k, v in _strings(page) if k.startswith("card.sample.")}

    def clause(text):
        first, second = text.rstrip(".").split(". ")
        return f"({first[0].lower() if first.startswith('This') else first[0]}{first[1:]}; {second[0].lower()}{second[1:]})"
    assert wording.sample_clause(10, 11, True) == clause(said["card.sample.of"].format(n=10, of=11))
    assert wording.sample_clause(1, 11, True) == clause(said["card.sample.of.one"].format(n=1, of=11))
    assert wording.sample_clause(10, 11, False) == clause(said["card.sample.may"])


def _strings(node):
    for k, v in node.items():
        if isinstance(v, dict):
            yield from _strings(v)
        else:
            yield k, v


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

def _history(monkeypatch, tmp_path, entry, marker=str(T - 3600), deals=(), keys=(SAMPLE_KEY,), sellers="local"):
    import dnsaid
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, sellers)
    (tmp_path / HELD_FROM).write_text(marker)
    s = types.SimpleNamespace(home=tmp_path, maya=object(), evidence={}, assessed={}, picked={}, entries=[entry], deals=list(deals))
    ev = buyer.Evidence("kestrel")
    ev.card = card()
    (tmp_path / "c.json").write_text(json.dumps({"records": [{"key_id": k} for k in keys]}))  # what the page names the holder by
    ev.read = flow.CardRead(ev.card, "anchor", AS_OF, SAMPLE_KEY, "VALID", "pass", tmp_path / "c.json")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "gather", lambda home, m, e, deals=(): ev)
    monkeypatch.setattr(buyer, "agreed_deals", lambda maya, deals: list(deals))  # the deals given are ones the seller agreed
    monkeypatch.setattr(screens, "check_lines", lambda e: [])
    monkeypatch.setattr(ds.limits, "sealed", lambda m: None)
    return ds.ard_show_history()


def test_marys_chat_counts_a_seeded_sellers_card_as_her_page_does(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works"})
    assert f"History card: 11 deals, 1 didn't go as agreed (10 of these 11 deals are sample data; {TAIL}." in out, out
    assert "across all counted deals: 1 (1 ruled against them)." in out, out  # no deal of hers ties a name to the key


def test_marys_chat_counts_a_hosted_card_that_still_holds_the_samples_as_its_page_does(monkeypatch, tmp_path):
    """The hosted card page shows the card's totals and that it may include sample data, so the chat says the same."""
    import dnsaid
    import link
    monkeypatch.delenv(dnsaid.ENV_DOMAIN, raising=False)
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    monkeypatch.setitem(globals(), "card", lambda base=card: {**base(), "window": {"all": True}})  # the card still holds them
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works", "hosted": True}, sellers="hosted")
    assert f"History card: 11 deals, 1 didn't go as agreed {MAY}." in out, out
    assert "guests' deals" not in out and "These are the seller's own counts." in out and "Not final yet" in out, out


AGED = {"as_of": {"first_checkpoint_time": "2026-12-03T06:52:00Z", "anchor_time": "2027-03-03T06:52:01Z"},
        "card": {"window": {"months": 3}, "since": "2026-12"}}  # the window starts a second after the first checkpoint
HOLDS = {"as_of": {}, "card": {"window": {"all": True}}}
UNSURE = {"as_of": {}, "card": {"window": {}}}  # a card the demo cannot read: fail closed


@pytest.mark.parametrize("case, hidden", [(HOLDS, True), (UNSURE, True), (AGED, False)], ids=["holds the samples", "unreadable", "aged out"])
def test_the_terminal_run_prints_a_hosted_card_as_the_chat_does(monkeypatch, capsys, tmp_path, case, hidden):
    import demo
    import dnsaid
    import link
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "hosted")
    monkeypatch.delenv(dnsaid.ENV_DOMAIN, raising=False)
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    ev = buyer.Evidence("kestrel")
    ev.card = {**card(), **case["card"]}
    ev.read = flow.CardRead(ev.card, "anchor", AS_OF, SAMPLE_KEY, "VALID", "pass", tmp_path / "c.json", case["as_of"])
    monkeypatch.setattr(buyer, "gather", lambda *a, **k: ev)
    monkeypatch.setattr(buyer, "agreed_deals", lambda maya, deals: [])
    monkeypatch.setattr(buyer, "deals_from_notes", lambda maya: [])
    monkeypatch.setattr(buyer, "assess", lambda *a: types.SimpleNamespace(tier=None))
    monkeypatch.setattr(screens, "check_lines", lambda e: [])
    monkeypatch.setattr(screens, "decision_line", lambda *a: "GO")
    run = demo.Script.__new__(demo.Script)
    run.home, run.maya, run.pack, run.keys = tmp_path, object(), None, {"kestrel": SAMPLE_KEY}
    run.entries = [{"id": "kestrel", "name": "Kestrelwick Badge Works", "hosted": True, "offer": {"price_msat": 1}}]
    run.assess("step")
    out = capsys.readouterr().out
    assert ("may include sample data" in out) is hidden, out
    assert "11 deals" in out and ("guests' deals" in out) is not hidden, out
    assert ("sample deals are older than the card's window" in out) is not hidden, out


def test_marys_chat_names_the_holder_when_her_deal_ties_the_name_to_the_signing_key(monkeypatch, tmp_path):
    deal = types.SimpleNamespace(seller="kestrel", seller_key=SAMPLE_KEY)  # pages.received_holder_name's rule (#829)
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works"}, deals=[deal])
    assert f"1 (1 ruled against {pages.seller_label('kestrel')})." in out, out
    # the page names no holder of a card with a second signing key: neither does the chat
    two = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works"}, deals=[deal], keys=(SAMPLE_KEY, "another key"))
    assert "ruled against them" in two and "sample data" not in two, two  # and no samples counted, as the page counts none
    other = types.SimpleNamespace(seller="kestrel", seller_key="someone else")
    assert "ruled against them" in _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works"}, deals=[other])


def test_marys_chat_names_no_number_of_samples_for_a_card_older_than_the_seeds_held_from_time(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works"}, marker=str(T + 60))
    assert f"History card: 11 deals, 1 didn't go as agreed {MAY}." in out, out


def test_a_sellers_one_undecided_deal_beside_its_samples_says_it_is_not_final():
    # #1084: Kestrelwick shipped 150 of 200, no dispute yet: the sample deals are not decided deals of its own
    c = card(of=11, held=10, dnh=0, against=0, undecided=1)
    assert screens.card_line(c, own=True, samples=(10, pages.real_counts(c, AS_OF, 10, T))) == (
        "1 deal, not final yet "
        "(plus the operator's 10 sample deals, not counted here; the buyer's page counts them, labelled as sample data).")


def test_a_hosted_sellers_card_keeps_todays_count(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works", "hosted": True})
    assert "History card: 11 deals, 1 didn't go as agreed." in out and "sample data" not in out


# -- a seller's own card (#814) ---------------------------------------------------------------------------

def test_a_sellers_activity_card_line_names_its_sample_deals(monkeypatch, tmp_path):
    """The activity tool's own card line (the first answer's), before any request for the card."""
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
    assert line.endswith(": No deals in the window (plus the operator's 10 sample deals, not counted here; the buyer's page counts them, labelled as sample data), and no "
                         "disputes. " + wording.DISPUTES_TAKEN_IN_ONLY), line


# -- #818: opening a card as a page ------------------------------------------------------------------------

def test_opening_a_sellers_card_as_a_page_names_the_history_step_and_no_assessment(monkeypatch):
    doc = " ".join(ds.ard_open_card_page.__doc__.split())
    assert "ard_show_history" in doc and "ard_assess" not in doc and "assess only when the person's message asks for it" in doc
    assert "Answer with this tool's line only" in doc and "Showing a card again opens the one already checked" in doc
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(evidence={}, entries=[{"id": "kestrel"}], deals=[]))
    out = ds.ard_open_card_page("kestrel")
    assert out.startswith("REFUSED") and "call ard_show_history first" in out and "ard_assess" not in out


def test_a_request_to_show_the_cards_and_then_assess_opens_each_page_between_fetch_and_assessment():
    """#1095: Run 13's "Order 200 more badges. Show me each seller's History card again, then assess both." put the cards'
    text in chat (ard_show_history, ard_assess) and opened no page. The fetch says it is not the answer, and the order
    after it is fetch once, a page for each seller, then the assessment, with no pick or payment."""
    fetch = " ".join(ds.ard_show_history.__doc__.split())
    assert "a person sees a card then only as its page (ard_open_card_page)" in fetch
    assert "call this once, then ard_open_card_page once for each seller, then ard_assess" in fetch
    assert "call no pick or payment tool in that answer" in fetch and "and show it" not in fetch
    page = " ".join(ds.ard_open_card_page.__doc__.split())
    assert "right after that fetch open each card's page: the fetch's lines are not the answer" in page
    assert "no fetch or retry for it" in page and "any assessment the message asked for still follows" in page
    assess = " ".join(ds.ard_assess.__doc__.split())
    assert "their pages open before this runs: say the verdicts and their reasons, not the cards' counts" in assess
    skill = " ".join((pathlib.Path(__file__).resolve().parents[3] / "skills/buy-with-evidence/SKILL.md").read_text().split())
    assert ("call `ard_show_history` once, then `ard_open_card_page` once for each seller, then `ard_assess`, in that order; "
            "the fetch's lines are not the answer") in skill
    assert "You call no `ard_pick` or `ard_pay` in that answer" in skill
    assert "A card whose page is refused after the fetch is not fetched or retried again: open the other, then assess." in skill
    assert "the card's counts and the rulings under it stay on the pages" in skill
    root = pathlib.Path(__file__).resolve().parents[3]
    windows = (root / "examples/ard/goose/open-windows.py").read_text().replace('"\n                  "', "")
    assert ("when I also ask you to assess or order again, say the assessment's verdicts and reasons after the page lines, with no card counts; "
            "the rule below to say every count as printed never brings a card's counts into the chat") in " ".join(windows.split())
    assert "a card's text in chat is a defect" in (root / "examples/ard/RUNBOOK.md").read_text()


def test_a_card_refused_when_last_fetched_can_be_opened_once_a_later_fetch_checks_it(monkeypatch, tmp_path):
    """Codex round 2: a seller that had published no card when Maya looked leaves ev.read None; once it publishes, a
    later request still reaches its page through one ard_show_history, which the refusal names (once per answer)."""
    ev = types.SimpleNamespace(read=None, listing=None)
    s = types.SimpleNamespace(home=tmp_path, maya=object(), evidence={"kestrel": ev}, entries=[{"id": "kestrel"}], deals=[])
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a, **k: tmp_path / "p.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    out = ds.ard_open_card_page("kestrel")
    assert out.startswith("REFUSED") and "call ard_show_history first" in out
    ev.read = types.SimpleNamespace(signer=SAMPLE_KEY, file=tmp_path / "c.json")  # the later ard_show_history checked it
    assert ds.ard_open_card_page("kestrel") == "Kestrelwick Badge Works's History card page opened in the browser."
    doc = " ".join(ds.ard_open_card_page.__doc__.split())
    assert "once more" in doc and "at most once in one answer" in doc and "make no further call for that card" in doc and "other card they asked for is still opened" in doc
    assert "say only \"That card's page can't be opened right now.\"" in doc  # Codex round 3, Sherlock2's words
    assert "If this tool still says the card has not been fetched and checked, make no further call for that card" in doc  # a write failure is read as the tool gives it
    assert "still call this tool and say its line" in doc


def test_a_fetched_card_opens_with_the_page_line_alone(monkeypatch, tmp_path):
    read = types.SimpleNamespace(signer=SAMPLE_KEY, file=tmp_path / "c.json")
    s = types.SimpleNamespace(home=tmp_path, maya=object(), evidence={"kestrel": types.SimpleNamespace(read=read, listing=None)}, deals=[])
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "received_card_page", lambda *a, **k: tmp_path / "p.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    assert ds.ard_open_card_page("kestrel") == "Kestrelwick Badge Works's History card page opened in the browser."


# -- PR 825's hand run, P3 2: the sample deals are said once ---------------------------------------------

def test_marys_card_says_its_sample_deals_once(monkeypatch, tmp_path):
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works"})
    assert out.count("sample data") == 1 and "Its first 10 deals" not in out, out
    assert "These are the seller's own counts." in out


def test_a_hosted_card_of_another_deployment_claims_no_sample_deals(monkeypatch, tmp_path):
    """The sellers here are not this demo's own hosted ones (a local run), so this demo made no samples for the card."""
    out = _history(monkeypatch, tmp_path, {"id": "kestrel", "name": "Kestrelwick Badge Works", "hosted": True})
    assert "sample" not in out and "guests' deals" not in out and "Not final yet" in out, out


@pytest.mark.parametrize("made, want", [
    (0, "No deal has been made in this run yet."),
    (1, "That deal was made in this run (simulated payment, no money moved)."),
    (2, "Those 2 deals were made in this run (simulated payment, no money moved).")])
def test_a_sellers_note_under_a_count_that_names_the_samples_says_only_this_runs_deals(made, want):
    """Sherlock2's words, PR 825 round 2."""
    assert screens.own_sample_note("kestrel", made, False, counted=True) == want
    assert screens.own_sample_note("kestrel", 1, True, counted=True) == "That deal was made in this run on the real Lightning rail."
    assert screens.own_sample_note("kestrel", made, False).startswith("Your first 10 deals are sample history")  # as before


def test_one_sellers_card_refused_does_not_keep_the_others_page_from_opening(monkeypatch):
    import pages
    s = types.SimpleNamespace(maya=object(), deals=[], entries=[{"id": "alder"}, {"id": "kestrel"}], evidence={
        "alder": types.SimpleNamespace(read=object(), listing=None), "kestrel": types.SimpleNamespace(read=None, listing=None)})
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_samples", lambda key: None)
    monkeypatch.setattr(ds.buyer, "agreed_deals", lambda *a: [])
    monkeypatch.setattr(pages, "received_card_page", lambda *a, **kw: "page.html")
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    assert ds.ard_open_card_page("kestrel").startswith("REFUSED")
    assert ds.ard_open_card_page("alder") == "Aldermoss Badge Works's History card page opened in the browser."


def test_a_window_with_no_search_answers_a_card_page_request_with_the_next_step(monkeypatch):
    """#1055: a window opened again has no search, so ard_show_history cannot fetch the card either."""
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: types.SimpleNamespace(evidence={}, entries=[], deals=[]))
    assert ds.ard_open_card_page("alder") == screens.REOPENED  # no "REFUSED:" for Maya to read out
