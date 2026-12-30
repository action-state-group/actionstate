# SPDX-License-Identifier: Apache-2.0
"""A seller's listing name that cannot be shown refuses that seller only (evidencebook-skills#967); a deal counts as agreed
only once Maya's own book accepted the seller's agreement (#974); a hosted payment names the seller's DNS-AID name (#757).
The #974 and payee tests run the real capsulectl-deal (``CAPSULECTL_DEAL``)."""
from __future__ import annotations

import hashlib
import io
import json
import os
import sqlite3
import types
from pathlib import Path

import pytest

import buyer
from cast import SELLERS
import desktop_server as ds
import discovery
import finder
import flow
import link
import party as pt
import screens

BAD_NAMES = {"lone surrogate": "\ud800", "null": None, "blank": "   ", "text-direction control": "Al‮der"}
NEEDS_CTL = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")


class StrictMaya:
    """Keeps notes as a book would: only what encodes as UTF-8."""
    name = "maya"

    def __init__(self):
        self.made = []

    def note(self, record_type, statement, **kw):
        json.dumps(statement, ensure_ascii=False).encode()
        self.made.append((record_type, statement))
        return {"record_id": f"rec-{len(self.made)}"}

    def notes(self, record_type=""):
        return []


def _found(bad):
    entry = {"displayName": bad, "x-demo-offer": {"item": "200 badges", "price_msat": 1000}}
    return [{"id": "alder", "name": bad, "entry": entry, "registry": {"displayName": bad}, "checks": [],
             "commitment": {"key_id": "k-alder"}, "offer": {"price_msat": 1000}},
            {"id": "kestrel", "name": "Kestrelwick Badge Works", "entry": {"displayName": "Kestrelwick Badge Works"},
             "registry": {"displayName": "Kestrelwick Badge Works"}, "checks": [], "commitment": {"key_id": "k-kestrel"},
             "offer": {"price_msat": 1000}}]


@pytest.mark.parametrize("bad", BAD_NAMES.values(), ids=BAD_NAMES.keys())
def test_one_unshowable_listing_name_refuses_that_seller_and_lists_the_others(tmp_path, monkeypatch, bad):
    maya = StrictMaya()
    sess = types.SimpleNamespace(maya=maya, home=tmp_path, entries=[], ask="", picked={}, assessed={}, evidence={},
                                 pack=None, deals=[], keys={}, log=[])
    monkeypatch.setenv("ARD_TRANSPORT", "wire")
    monkeypatch.setattr(ds, "session", lambda: sess)
    monkeypatch.setattr(ds, "_home", lambda: tmp_path)
    monkeypatch.setattr(finder.ard, "lookup", lambda *a: _found(bad))
    monkeypatch.setattr(ds, "_window_running", lambda e: True)  # the sellers' windows are open
    said = ds.ard_find_sellers("200 badges")
    assert f"listing refused: {screens.UNSHOWABLE_NAME}" in said and "found: alder" in said, said
    assert "found: Kestrelwick Badge Works" in said and "listing checks out" in said, said
    assert [s["passed"] for _, s in maya.made if "passed" in s] == [False, True]
    monkeypatch.setattr(buyer, "gather", lambda home, who, e, deals=(): buyer.Evidence(e["id"]))
    history = ds.ard_show_history()
    assert "alder" in history and "Kestrelwick Badge Works" in history, history
    shown = ds.ard_show_listing("alder")
    assert screens.UNSHOWABLE_NAME in shown, shown
    for text in (said, history, shown):
        text.encode()
        assert "‮" not in text and "None" not in text


def test_a_dns_aid_listing_that_leaves_its_name_out_is_refused():
    entries = [{"id": "alder", "name": "alder", "entry": {}, "registry": None, "commitment": {}},
               {"id": "kestrel", "name": "Kestrelwick Badge Works", "entry": {"displayName": "Kestrelwick Badge Works"}, "registry": None,
                "commitment": {}}]
    finder._refuse_unshowable_names(entries)
    assert entries[0]["problem"] == screens.UNSHOWABLE_NAME and "commitment" not in entries[0]
    assert "problem" not in entries[1]


@pytest.mark.parametrize("bad", BAD_NAMES.values(), ids=BAD_NAMES.keys())
def test_the_stand_in_registry_answers_for_the_other_sellers(monkeypatch, bad):
    def served(url, **kw):
        entry = {"identifier": url, "displayName": bad if "one" in url else "Good Seller", "description": "badges",
                 "type": "t", "url": url}
        return io.BytesIO(json.dumps({"entries": [entry]}).encode())
    monkeypatch.setattr(discovery.urllib.request, "urlopen", served)
    registry = discovery.StandInRegistry.__new__(discovery.StandInRegistry)
    registry.origins, registry.url = ["http://one", "http://two"], "http://registry"
    got = json.loads(registry.post("/search", json.dumps({"query": {"text": "badges"}}).encode()))["results"]
    assert len(got) == 2


# -- the real capsulectl-deal ------------------------------------------------------------------------


@pytest.fixture
def books(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    monkeypatch.setattr(pt, "witnessed", lambda: False)
    maya = pt.Party(tmp_path, "maya").create("person")
    seller = pt.Party(tmp_path, "kestrel").create("node", neutral=True)
    judge = pt.Party(tmp_path, "judge").create("node")
    named = {"key_id": judge.key_id, "rules_digest": "2" * 64, "rules_url": "http://127.0.0.1:1/rules"}
    return tmp_path, maya, seller, named


def _sellers_agreement(seller, offer):
    deal_id = offer["deal_id"]
    seller.receive(offer["file"])
    seller.admit(deal_id, flow.seller_decision(1000))
    seller.intent(deal_id, "sell badges at the listed price", "service", ["commit"], None, "the buyer")
    return seller.agree(offer["offer"])["file"]


@NEEDS_CTL
@pytest.mark.parametrize("answer", ["agreement", "changed agreement", "decline"])
def test_after_a_reopen_only_an_agreement_her_book_accepted_counts(books, monkeypatch, answer):
    home, maya, seller, named = books
    offer = maya.offer(seller.key_id, "200 badges", 1000, "1" * 64, named, SELLERS["kestrel"]["terms_pack"])
    deal = buyer.Deal(offer["deal_id"], "kestrel", seller.key_id, 1000, offer["offer"], "simulated",
                      offer_file=offer["file"])
    deal.intent = maya.intent(deal.deal_id, "200 badges", "purchase", ["pay"], None, "Kestrelwick Badge Works")
    if answer == "decline":
        seller.receive(offer["file"])
        file = seller.tmp("decline.json")
        seller.run("offer", "decline", offer["offer"], "--out", file)
    else:
        file = _sellers_agreement(seller, offer)
    if answer == "changed agreement":  # signed words changed on the way: her book refuses it
        changed = home / "changed.json"
        changed.write_text(open(file).read().replace('"seq":1', '"seq":2'))
        assert changed.read_text() != open(file).read()
        file = str(changed)
    monkeypatch.setattr(link, "send_json", lambda *a: None)
    monkeypatch.setattr(link, "send", lambda *a: None)
    monkeypatch.setattr(link, "wait", lambda *a: file)
    chosen = types.SimpleNamespace(decision=flow.sample_buyer_decision(1000))
    if answer == "agreement":
        buyer.send_deal(home, maya, deal, chosen, lambda *_: None)
    else:
        with pytest.raises(pt.Refused):
            buyer.send_deal(home, maya, deal, chosen, lambda *_: None)
    reopened = pt.Party(home, "maya")
    [loaded] = buyer.deals_from_notes(reopened)
    counts = answer == "agreement"
    assert (buyer.agreed_deals(reopened, [loaded]) == [loaded]) is counts
    assert buyer.has_deal_with(reopened, "kestrel", seller.key_id) is counts


@NEEDS_CTL
def test_hosted_sellers_under_one_domain_stay_different_parties(books, monkeypatch):
    """Sherlock2's acceptance (buzz ca9c028b): after an Aldermoss intent the Kestrelwick check seals first_time true, and the
    same seller twice false. The payee is the DNS-AID name, which the dialog's card prints."""
    home, maya, seller, named = books
    monkeypatch.setattr(link, "hosted", lambda me, name: True)
    monkeypatch.setenv("ARD_DNSAID_DOMAIN", "yzhang.io")
    chosen = types.SimpleNamespace(verdict="GO", price_msat=1000, pack_digest="1" * 64, cap_msat=None)

    def checked(name):
        deal = buyer.draft_deal(maya, name, seller.key_id, chosen, named, rail="simulated")
        return buyer.check_payment(maya, deal, "a" * 64)

    checked("alder")
    first = checked("kestrel")
    assert first["recipient"]["first_time"] is True
    assert "kestrel.yzhang.io" in first["card"] and "kestrel.test" not in first["card"]
    assert checked("kestrel")["recipient"]["first_time"] is False


def test_a_seller_on_this_computer_keeps_its_test_domain(monkeypatch):
    monkeypatch.setattr(link, "hosted", lambda me, name: False)
    assert buyer.payee("maya", "kestrel") == {"domain": "kestrel.test"}


def test_the_terminal_demo_prints_no_pick_line_above_a_refused_hosted_deal(tmp_path, monkeypatch, capsys):
    import demo
    monkeypatch.setattr(buyer, "seal_pick", lambda *a: None)
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: "This demo seller takes no more deals from you")
    run = types.SimpleNamespace(maya=None, home=tmp_path, keys={"kestrel": "k"}, real=False)
    made = {"kestrel": types.SimpleNamespace(verdict="GO", price_msat=1000)}
    assert demo.Script.buy(run, made, "kestrel") is None
    said = capsys.readouterr().out
    assert said == "REFUSED: This demo seller takes no more deals from you\n", said


def _seller_agent(seller, monkeypatch):
    """A seller's agent on ``seller``'s book, and what it hands to the buyer."""
    handed = []
    monkeypatch.setattr(flow.wire, "hand_to_buyer", lambda *a: handed.append(a))
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.home, agent.name, agent.party = seller.dir.parent, "kestrel", seller
    agent.say, agent.buyer_of = lambda line: None, lambda deal_id: "maya"
    return agent, handed


@NEEDS_CTL
@pytest.mark.parametrize("price", [1000, 2000])  # the two listed prices (catalog.yaml)
def test_a_seller_taking_an_offer_seals_an_admit_under_the_demo_seller_pack(books, monkeypatch, price):
    """#947: through the seller's own offer handling, its sealed admit record cites ``packs/ard-demo-seller``."""
    _, maya, seller, named = books
    digest = hashlib.sha256(flow.SELLER_PACK.read_bytes()).hexdigest()
    assert flow.seller_decision(price)["pack"] == {"id": "demo/ard_seller_admission/1.0.0", "digest": digest}
    agent, handed = _seller_agent(seller, monkeypatch)
    offer = maya.offer(seller.key_id, "200 badges", price, "1" * 64, named, SELLERS["kestrel"]["terms_pack"])
    agent._take_offer(offer["deal_id"], Path(offer["file"]), seller, price)
    book = sqlite3.connect(seller.dir / "deal" / "deal.db")  # no verb prints an admit record
    try:
        (sealed,), = book.execute("SELECT payload FROM deal_v1_admits").fetchall()
    finally:
        book.close()
    body = json.loads(sealed)["body"]
    assert (body["pack_digest"], body["outcome"]) == (digest, "GO"), body
    assert len(handed) == 1  # its agreement went to the buyer


@pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names capsule-engine")
def test_an_offer_above_the_seller_packs_tier_is_not_admitted():
    under, over = flow.seller_decision(9_999_999), flow.seller_decision(10_000_000)  # the ceiling is 10,000 sat
    assert (under["verdict"], under["admits_deal"]) == ("GO", True)
    assert (over["verdict"], over["admits_deal"]) == ("LIMIT", False)


@NEEDS_CTL
def test_a_seller_offered_more_than_its_pack_admits_seals_no_admit_and_sends_no_agreement(books, monkeypatch):
    _, maya, seller, named = books
    agent, handed = _seller_agent(seller, monkeypatch)
    offer = maya.offer(seller.key_id, "200 badges", 10_000_000, "1" * 64, named, SELLERS["kestrel"]["terms_pack"])
    with pytest.raises(pt.Refused):
        agent._take_offer(offer["deal_id"], Path(offer["file"]), seller, 10_000_000)
    book = sqlite3.connect(seller.dir / "deal" / "deal.db")
    try:
        assert book.execute("SELECT count(*) FROM deal_v1_admits").fetchone() == (0,)
    finally:
        book.close()
    assert not handed
