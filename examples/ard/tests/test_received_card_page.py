# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#600: a seller's published History card opens as a page in Maya's window. The name on the heading is
tied to a key by Maya's own deal record (Sherlock2): a card signed by another key, or with no deal, gets no name."""
from __future__ import annotations

import hashlib
import html
import json
import pathlib
import re
import types

import pytest

import pages
import screens
import wording

KEY = "ab" * 32


def deals(seller="alder", key=KEY):
    return [types.SimpleNamespace(seller=seller, seller_key=key)]


def test_a_card_signed_by_the_key_of_marys_deal_with_that_seller_is_headed_by_its_name():
    assert pages.received_holder_name(KEY, "alder", deals()) == "Aldermoss Badge Works"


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
    assert got["holder"] == {"name": "Aldermoss Badge Works"}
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
    assert "<title>History · Aldermoss Badge Works</title>" in named and "<title>History card</title>" in plain
    assert "Aldermoss Badge Works" not in plain


def test_a_received_pages_time_is_its_cards_not_the_time_it_was_drawn(monkeypatch, tmp_path):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(BUNDLE))
    maya = types.SimpleNamespace(name="maya", verify=lambda *a, **k: verified(BUNDLE))
    seen = {}
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages, "history_page", lambda view, title, lag=None: seen.update(view) or "page")
    pages.received_card_page(maya, types.SimpleNamespace(file=f, signer=KEY), "alder", deals())
    assert seen["built_at"] == BUNDLE["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"]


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
    assert "<title>History card</title>" in text and "Aldermoss Badge Works" not in text


# A real signed card of Kestrelwick's from a hand run of the demo (11 deals: the 10 sample deals held, 1 real deal ruled against),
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
    ("no count known", {"sample_deals": None}),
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


# -- #1047: a hosted seller's card has no seed record here, so its own window says whether it counts the samples ----

def hosted_input(*, card=None, as_of=None) -> dict:
    """The page model of the real card as a hosted seller's; ``card`` and ``as_of`` change those members of it."""
    doc = json.loads(CARD.read_text())
    doc["disclosures"][doc["records"][0]["capsule_id"]]["agent_input"].update(card or {})
    doc["extensions"]["x-standard-history/v0"]["as_of"].update(as_of or {})
    return doc


def hosted_view(tmp_path, **kw) -> dict:
    n = kw.pop("n", 10)
    doc = hosted_input(**kw)
    f = tmp_path / "card.json"
    f.write_text(json.dumps(doc))
    return pages.received_card_input(f, verified(doc), seller="kestrel", deals=[], built_at="2026-12-03T02:00:00Z",
                                     sample_deals=(n, SAMPLE_KEY, None))


def times(first: str, anchor: str, since: str | None = None, months: int = 3) -> dict:
    return {"as_of": {"first_checkpoint_time": first, "anchor_time": anchor},
            "card": {"since": since or first[:7], "window": {"months": months}}}


@pytest.mark.parametrize("kw", [
    {},
    {"card": {"window": {"all": True}}},
    times("2026-12-03T06:52:00Z", "2027-03-03T06:52:00Z"),  # the window starts at the first checkpoint itself
    times("2027-02-28T12:00:00Z", "2027-05-31T12:00:00Z"),  # May 31 back 3 months is February's last day
], ids=["the real card", "a window of everything", "the window's first instant", "a shorter month's last day"])
def test_a_hosted_card_that_still_counts_the_samples_gets_the_count_and_never_a_split(tmp_path, kw):
    got = hosted_view(tmp_path, **kw)
    assert got["sample"] == 10 and "sample_outcomes" not in got


@pytest.mark.parametrize("kw", [
    times("2026-12-03T06:52:00Z", "2027-03-03T06:52:01Z"),
    times("2027-02-28T11:59:59Z", "2027-05-31T12:00:00Z"),
    {**times("2026-12-03T06:52:00Z", "2027-03-03T06:52:01Z"), "card": {"since": "2026-12", "window": {"months": 3}, "outcomes": {"of": 3}}},
], ids=["a second past the window", "just before a shorter month's last day", "fewer deals than samples"])
def test_a_hosted_card_whose_window_has_passed_the_samples_gets_no_count(tmp_path, kw):
    got = hosted_view(tmp_path, **kw)
    assert "sample" not in got and "sample_outcomes" not in got


@pytest.mark.parametrize("kw", [
    times("2026-12-31T00:00:00Z", "2027-03-15T00:00:00Z", since="2026-11"),
    {"n": 12},
    {"card": {"window": {}}},
    {**times("2026-12-03T06:52:00Z", "2027-03-03T06:52:01Z"), "card": {"since": "2026-12", "window": {"months": True}}},
    {"card": {"window": {"months": "3"}}},
    {"card": {"outcomes": None}},
    {"card": {"since": None}},
    {"as_of": {"first_checkpoint_time": None}},
    {"as_of": {"anchor_time": "not a time"}},
    times("2026-12-03", "2026-12-04T00:00:00Z"),
    times("2026-12-03T06:52:00Z", "2026-12-03T06:00:00Z"),
    {"as_of": {"anchor_time": "2027-1-3T6:52:0Z"}},
    {"as_of": {"anchor_time": "2027-02-30T00:00:00Z"}},
], ids=["a first checkpoint outside the signed month", "fewer deals than samples", "no window",
        "a window that is not a number", "a window of True months", "no outcomes", "no since", "no first checkpoint", "no anchor time", "a date alone",
        "a first checkpoint after the anchor", "no leading zeros", "a day that does not exist"])
def test_a_hosted_card_the_demo_cannot_read_still_says_it_includes_samples(tmp_path, kw):
    """Fail closed (Sherlock2, #1056): only a window shown to have passed the samples brings the totals back."""
    n = kw.get("n", 10)
    got = hosted_view(tmp_path, **kw)
    assert got["sample"] == n and "sample_outcomes" not in got


@pytest.mark.parametrize("doc", [{}, {"records": []}, {"records": "x"}, {"records": [{}], "extensions": []},
                                 {"records": [{"capsule_id": "c"}], "disclosures": {"c": {"agent_input": {"window": {"months": 3}}}},
                                  "extensions": {"x-standard-history/v0": {"as_of": ["not", "a", "dict"]}}}])
def test_a_malformed_hosted_bundle_says_the_samples_may_remain_and_never_raises(doc):
    assert pages._hosted_samples_may_remain(doc, 10) is True


def test_a_hosted_card_with_two_signing_keys_still_says_it_includes_samples(tmp_path):
    doc = hosted_input()
    doc["records"].append({**doc["records"][0], "key_id": "another key"})
    f = tmp_path / "card.json"
    f.write_text(json.dumps(doc))
    got = pages.received_card_input(f, verified(doc), seller="kestrel", deals=[], built_at="2026-12-03T02:00:00Z",
                                    sample_deals=(10, SAMPLE_KEY, None))
    assert got["sample"] == 10


def test_a_hosted_sellers_opened_page_says_it_includes_sample_deals_and_shows_no_totals(monkeypatch, tmp_path):
    """From Maya's tool to the drawn page, on a home with no sample-held-from (the hosted path makes none)."""
    import desktop_server as ds
    import dnsaid
    import link
    from test_history_page import _drawn_dom
    doc = json.loads(CARD.read_text())
    page = tmp_path / "page.html"
    monkeypatch.setenv("ARD_HOME", str(tmp_path))
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "hosted")
    monkeypatch.delenv(dnsaid.ENV_DOMAIN, raising=False)
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)
    maya = types.SimpleNamespace(name="maya", verify=lambda f, report_on_fail: verified(doc))
    read = types.SimpleNamespace(file=CARD, signer=SAMPLE_KEY)
    s = types.SimpleNamespace(home=tmp_path, maya=maya, evidence={"kestrel": types.SimpleNamespace(read=read, listing=None)},
                              deals=[])
    monkeypatch.setattr(ds, "ROLE", "maya")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr("buyer.agreed_deals", lambda maya, deals: [])
    monkeypatch.setattr(pages, "write", lambda name, kind, text: (page.write_text(text, encoding="utf-8"), page)[1])
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    assert ds.ard_open_card_page("kestrel").endswith("opened in the browser.")
    view = json.loads(re.search(r'id="history-input">(.*?)</script>', page.read_text(), re.S).group(1))
    assert view["sample"] == 10 and "sample_outcomes" not in view
    dom = _drawn_dom(page, tmp_path)
    text = " ".join(html.unescape(re.sub(r"<[^>]+>", " ", re.search(r"<body>(.*)</body>", dom, re.S).group(1)
                                         .split("<script", 1)[0])).split())
    assert "This history may include sample data. The signed file does not mark which deals." in text, text
    assert "Includes sample data" in text and "11 counted deals" in text and "Disputes received" in text, text


# -- #1056: the chat and the page say the same of a hosted card's samples ----------------------------------

def hosted_read(tmp_path, **kw):
    """The same bundle the page is built from, read the way Maya's chat reads it (flow.fetch_card)."""
    import flow
    doc = hosted_input(**kw)
    reader = types.SimpleNamespace(tmp=lambda name: str(tmp_path / name), verify=lambda f, report_on_fail: verified(doc))
    with pytest.MonkeyPatch.context() as m:  # the fixture is a real, signed /3 card: read it as its own kind
        m.setattr(flow.pt, "CARD_DERIVATION", "standard_history/3")
        return flow.fetch_card(tmp_path, reader, "kestrel", SAMPLE_KEY, remote=lambda: json.dumps(doc).encode())


def own_zone(monkeypatch):
    import dnsaid
    import link
    monkeypatch.setenv(dnsaid.ENV_SELLERS, "hosted")
    monkeypatch.delenv(dnsaid.ENV_DOMAIN, raising=False)
    monkeypatch.setattr(link, "hosted", lambda me, seller: True)


@pytest.mark.parametrize("kw, state", [
    ({}, "hidden"),
    (times("2026-12-03T06:52:00Z", "2027-03-03T06:52:00Z"), "hidden"),
    (times("2026-12-03T06:52:00Z", "2027-03-03T06:52:01Z"), "aged"),
    ({"card": {"window": {}}}, "hidden"),
    ({"as_of": {"anchor_time": "not a time"}}, "hidden"),
], ids=["the real card", "the window's first instant", "a second past the window", "no window", "no anchor time"])
def test_the_chat_and_the_page_agree_on_a_hosted_cards_samples(monkeypatch, tmp_path, kw, state):
    own_zone(monkeypatch)
    got = pages.hosted_chat_samples(hosted_read(tmp_path, **kw), "kestrel")
    assert got == (((10, None), "hidden") if state == "hidden" else (None, "aged"))
    assert ("sample" in hosted_view(tmp_path, **kw)) is (state == "hidden")


def test_another_deployments_seller_has_no_sample_count(monkeypatch, tmp_path):
    import dnsaid
    own_zone(monkeypatch)
    monkeypatch.setenv(dnsaid.ENV_DOMAIN, "example.org")
    assert pages.hosted_chat_samples(hosted_read(tmp_path), "kestrel") == (None, "other")


def test_a_hosted_card_line_with_samples_says_its_totals_and_that_it_may_hold_samples(tmp_path):
    line = screens.card_line(hosted_read(tmp_path).card, samples=(10, None))
    assert "11 deals" in line and "(this history may include sample data; the signed file does not mark which deals)" in line, line
    signed = screens.signed_line("Kestrelwick Badge Works", "kestrel", True, hosted=True, own_deal=True, counted=True, samples="hidden")
    assert signed == (f"Signed by Kestrelwick Badge Works and {screens.WITNESS_LINE} These are the seller's own counts. "
                      f"{wording.HOSTED_NOT_FINAL_NOTE}")


# -- #813: before any deal, the name from the seller's ARD listing -----------------------------------------

LISTED = "History · Kestrelwick Badge Works (name from its ARD listing, not checked)"
SHORT_KEY = f"{SAMPLE_KEY[:8]}…{SAMPLE_KEY[-4:]}"
PLAIN_SIGNER = f"Signed by key {SHORT_KEY}"
# capsule-viewer#1090: the key the listing named, in the chat's words for its source
LISTED_SIGNER = f"{PLAIN_SIGNER}, the key Kestrelwick Badge Works's ARD listing named when this card was received"


def drawn_card(monkeypatch, tmp_path, *, listing, deals=(), outcomes=None) -> dict:
    """The page :func:`pages.received_card_page` writes for the real card, drawn by the vendored script in headless Chrome:
    its heading, its tab title and its whole text. ``outcomes`` replaces the card's own."""
    from test_history_page import _drawn_dom
    doc = json.loads(CARD.read_text())
    if outcomes:
        doc["disclosures"][doc["records"][0]["capsule_id"]]["agent_input"]["outcomes"].update(outcomes)
    bundle, page = tmp_path / "card.json", tmp_path / "page.html"
    bundle.write_text(json.dumps(doc))
    monkeypatch.delenv("ARD_VIEWER_MAIN", raising=False)
    monkeypatch.setenv("ARD_DEMO_DIR", str(tmp_path / "none"))
    monkeypatch.setattr(pages, "_sample_boundary", lambda name: HELD_BEFORE)
    monkeypatch.setattr(pages, "write", lambda name, kind, text: (page.write_text(text, encoding="utf-8"), page)[1])
    maya = types.SimpleNamespace(name="maya", verify=lambda f, report_on_fail: verified(doc))
    pages.received_card_page(maya, types.SimpleNamespace(file=bundle, signer=SAMPLE_KEY), "kestrel", list(deals), 10, listing)
    dom = _drawn_dom(page, tmp_path)

    def words(pattern):
        found = re.search(pattern, dom, re.S)
        return html.unescape(re.sub(r"<[^>]+>", "", found.group(1))) if found else None
    return {"heading": words(r'<h1 class="cvh-title">(.*?)</h1>'), "tab": words(r"<title>(.*?)</title>"),
            "signer": words(r'data-history="signer">(.*?)</span>\s*<span class="cvh-shared-stamp"'),
            "counts": words(r'data-history="top-line"[^>]*>(.*?)</p>'), "text": words(r"<body>(.*)</body>")}


def test_before_any_deal_a_card_signed_by_the_listed_key_is_headed_with_the_listing_name(monkeypatch, tmp_path):
    got = drawn_card(monkeypatch, tmp_path, listing=("Kestrelwick Badge Works", SAMPLE_KEY))
    assert got["heading"] == LISTED and got["tab"] == LISTED
    assert got["signer"] == LISTED_SIGNER and "As its holder reported." in got["text"]


@pytest.mark.parametrize("listing", [None, ("Kestrelwick Badge Works", KEY)], ids=["no listing", "the listing names another key"])
def test_a_card_whose_signer_is_not_the_listed_key_gets_no_listing_name(monkeypatch, tmp_path, listing):
    """The second case is also a card swapped in after a good fetch: valid, but not signed by the key the listing named."""
    got = drawn_card(monkeypatch, tmp_path, listing=listing)
    assert got["heading"] == "History card" and got["tab"] == "History card" and "Kestrelwick Badge Works" not in got["text"]
    assert got["signer"] == PLAIN_SIGNER


def test_after_a_deal_the_name_from_mayas_own_record_wins(monkeypatch, tmp_path):
    got = drawn_card(monkeypatch, tmp_path, listing=("Kestrelwick Listed", SAMPLE_KEY), deals=deals("kestrel", SAMPLE_KEY))
    assert got["heading"] == "History · Kestrelwick Badge Works" and got["tab"] == got["heading"]
    assert "ARD listing" not in got["text"] and "Kestrelwick Listed" not in got["text"]
    # viewer 0.43.1 says under the heading that the name is Maya's record's, not the signed card's
    assert got["signer"] == (f"{PLAIN_SIGNER}. The signed card does not carry the name Kestrelwick Badge Works; "
                             "that comes from this page's own record.")


def test_the_page_model_gives_the_listings_key_with_its_name_and_only_with_it():
    doc = json.loads(CARD.read_text())

    def got(listing, **kw):
        return pages.received_card_input(CARD, verified(doc), seller="kestrel", deals=kw.get("deals", []),
                                         built_at="2026-12-03T02:00:00Z", listing=listing)["holder"]
    assert got(("Kestrelwick Badge Works", SAMPLE_KEY)) == {"listed_name": "Kestrelwick Badge Works", "listed_key": SAMPLE_KEY}
    assert got(("Kestrelwick Badge Works", KEY)) == got(("  ", SAMPLE_KEY)) == got(None) == {}
    assert got(("Kestrelwick Badge Works", SAMPLE_KEY), deals=deals("kestrel", SAMPLE_KEY)) == {"name": "Kestrelwick Badge Works"}


def test_a_listing_key_spelled_in_upper_case_is_sent_in_the_lower_case_the_viewer_takes(tmp_path):
    """The viewer refuses a page whose ``holder.listed_key`` is not lower-case hex."""
    upper = {**BUNDLE, "records": [{"key_id": KEY.upper()}]}
    f = tmp_path / "card.json"
    f.write_text(json.dumps(upper))
    got = pages.received_card_input(f, verified(upper), seller="kestrel", deals=[], built_at="2026-12-03T02:00:00Z",
                                    listing=("Kestrelwick Badge Works", KEY.upper()))
    assert got["holder"] == {"listed_name": "Kestrelwick Badge Works", "listed_key": KEY}


@pytest.mark.parametrize("name", [42, None, "", "  ", "\U0001F980" * 101, "\ud800", "Kestrelwick\u202e", "\u2067Kestrel"],
                         ids=["a number", "none", "empty", "blank", "past 200 UTF-16 units", "a lone surrogate",
                              "a direction override", "a direction isolate"])
def test_a_listing_name_that_cannot_head_the_page_is_left_out(name):
    assert pages.listed_holder_name(SAMPLE_KEY, (name, SAMPLE_KEY)) is None


def test_a_listing_name_of_just_200_utf16_units_is_kept(monkeypatch, tmp_path):
    name = "\U0001F980" * 100
    got = drawn_card(monkeypatch, tmp_path, listing=(name, SAMPLE_KEY))
    assert got["heading"] == f"History · {name} (name from its ARD listing, not checked)"


@pytest.mark.parametrize("doc, over", [
    (BUNDLE, {"verdict": "INVALID"}), (BUNDLE, {"producer_signatures": {"status": "fail"}}),
    (BUNDLE, {"producer_signatures": None}), ({**BUNDLE, "records": [{"key_id": KEY}, {"key_id": "cd" * 32}]}, {})],
    ids=["invalid", "signature failed", "signature not reported", "two signing keys"])
def test_a_card_that_does_not_verify_under_one_key_gets_no_listing_name(tmp_path, doc, over):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(doc))
    got = pages.received_card_input(f, verified(doc, **over), seller="alder", deals=[], built_at="2026-11-30T19:00:00Z",
                                    listing=("Aldermoss Badge Works", KEY))
    assert got["holder"] == {} and got["surface"] == "neutral"


# -- #828: one card, one count, on the page and in the chat -----------------------------------------------

@pytest.mark.parametrize("outcomes, headline", [
    ({"held": 11, "did_not_hold": 0}, "11 of 11 counted deals met their terms"),
    ({"held": 10, "did_not_hold": 1}, "10 of 11 counted deals met their terms")], ids=["went as agreed", "didn't"])
def test_the_chat_counts_a_card_with_samples_as_its_page_does(monkeypatch, tmp_path, outcomes, headline):
    import screens
    got = drawn_card(monkeypatch, tmp_path, listing=None, outcomes=outcomes)
    doc = json.loads(CARD.read_text())
    card = doc["disclosures"][doc["records"][0]["capsule_id"]]["agent_input"]
    card["outcomes"].update(outcomes)
    real = pages.real_counts(card, doc["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"], 10, HELD_BEFORE)
    line = screens.card_line(card, samples=(10, real))
    sample = "10 of these 11 deals are sample data. The signed file does not mark which."
    assert headline in got["text"] and sample in got["text"], got["text"]
    assert line.startswith("11 deals") and "(10 of these 11 deals are sample data; the signed file does not mark which)" in line, line


@pytest.mark.parametrize("records", [[None], "x", {"a": 1}, None, [{"key_id": ["unhashable"]}], [{"key_id": {}}]],
                         ids=["non-object", "string", "object", "null", "list key", "object key"])
@pytest.mark.parametrize("verdict", ["VALID", "INVALID"])
def test_a_card_with_a_malformed_records_list_is_refused_and_never_a_traceback(tmp_path, records, verdict):
    doc = {**BUNDLE, "records": records}
    f = tmp_path / "card.json"
    f.write_text(json.dumps(doc))
    with pytest.raises(pages.pt.Refused, match="records can't be read"):
        pages.received_card_input(f, verified(doc, verdict=verdict), seller="alder", deals=deals(), built_at="2026-11-30T19:00:00Z")


def test_a_card_with_no_records_member_is_refused(tmp_path):
    doc = {"extensions": BUNDLE["extensions"]}
    f = tmp_path / "card.json"
    f.write_text(json.dumps(doc))
    with pytest.raises(pages.pt.Refused):
        pages.received_card_input(f, verified(doc, verdict="INVALID"), seller="alder", deals=[], built_at="2026-11-30T19:00:00Z")


@pytest.mark.parametrize("key", [None, 5], ids=["null", "number"])
def test_a_readable_invalid_card_with_an_odd_key_id_still_gets_its_unnamed_page(tmp_path, key):
    doc = {**BUNDLE, "records": [{"key_id": key}]}
    f = tmp_path / "card.json"
    f.write_text(json.dumps(doc))
    assert pages.received_card_input(f, verified(doc, verdict="INVALID"), seller="alder", deals=deals(),
                                     built_at="2026-11-30T19:00:00Z")["holder"] == {}


# a real card: signed 2026-12-03T01:44:50Z, anchored on the checkpoint it names, cut to 01:44:00Z
REAL = json.loads((pathlib.Path(__file__).parent / "fixtures" / "kestrel-card-11-deals.json").read_text())
SIGNER = REAL["records"][0]["key_id"]
LATER = pages._epoch("2026-12-03T01:46:00Z")


@pytest.mark.parametrize("opened, key, want", [
    ("2026-12-03T01:46:00Z", SIGNER, True), ("2026-12-03T01:45:21Z", SIGNER, True), ("2026-12-03T01:45:19Z", SIGNER, False),
    ("2026-12-03T01:40:00Z", SIGNER, False), ("2026-12-03T01:44:30Z", SIGNER, False),
    ("2026-12-03T01:46:00Z", "cd" * 32, False), (None, SIGNER, False)],
    ids=["later", "31 s after signing", "29 s after signing", "earlier", "same minute", "another key", "no time"])
def test_a_card_predates_only_a_deal_opened_after_it_was_signed(opened, key, want):
    assert pages.card_predates(REAL, [(key, pages._epoch(opened))]) is want


def test_a_deal_a_minute_after_the_anchor_checkpoint_predates_even_if_the_card_was_cut_later():
    doc = json.loads(json.dumps(REAL))
    doc["records"][0]["timestamp"] = "2026-12-03T03:00:00Z"
    assert pages.card_predates(doc, [(SIGNER, LATER)])
    doc["extensions"]["x-standard-history/v0"]["as_of"]["anchor_time"] = "2027-01-01T00:00:00Z"  # unsigned: not read
    assert pages.card_predates(doc, [(SIGNER, LATER)])
    doc["extensions"]["x-standard-history/v0"]["as_of"]["checkpoint"] += "00"  # not the checkpoint the card names
    assert not pages.card_predates(doc, [(SIGNER, LATER)])


def test_the_page_hands_over_the_card_it_drew_only_when_it_checks_out(monkeypatch, tmp_path):
    f = tmp_path / "card.json"
    f.write_text(json.dumps(BUNDLE))
    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setattr(pages, "viewer_script", lambda: "")
    read = types.SimpleNamespace(file=f, signer=KEY)
    for verdict, want in (("VALID", [BUNDLE]), ("INVALID", [])):
        maya = types.SimpleNamespace(name="maya", verify=lambda *a, **k: verified(BUNDLE, verdict=verdict))
        got = []
        pages.received_card_page(maya, read, "alder", [], on_drawn=got.append)
        assert got == want


@pytest.mark.parametrize("order", [1, -1], ids=["unreadable first", "unreadable last"])
def test_one_deal_with_no_readable_time_does_not_hide_another(order):
    assert pages.card_predates(REAL, [(SIGNER, None), (SIGNER, LATER)][::order])


def test_a_card_with_two_signing_keys_is_never_called_older():
    doc = json.loads(json.dumps(REAL))
    doc["records"].append({"key_id": "cd" * 32})
    assert not pages.card_predates(doc, [(SIGNER, LATER)])
