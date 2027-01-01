# SPDX-License-Identifier: Apache-2.0
"""The demo's deal terms pack (evidencebook-skills#948): each seller's file names it, the buyer's signed offer carries its
id, version and definition digest, both agreements are signed over that offer, and a seller takes no offer without it."""
from __future__ import annotations

import json
import os
import threading
import time
from pathlib import Path
from types import SimpleNamespace

import pytest

import cast
import adjudicator as adj
import flow
import party as pt
import seed
import wire
import link
import seller_mcp

ROOT = Path(__file__).resolve().parents[3]
PACK = "ard-demo-deal-terms"
needs_binaries = pytest.mark.skipif(not (os.environ.get("CAPSULECTL_DEAL") and os.environ.get("CAPSULE_ENGINE")),
                                    reason="CAPSULECTL_DEAL and CAPSULE_ENGINE")


def listed() -> dict[str, str]:
    """The reference the pack catalog's own entry means."""
    (e,) = [p for p in json.loads((ROOT / "packs" / "catalog.json").read_text())["packs"] if p["path"] == f"packs/{PACK}"]
    assert (e["scope"], e["label"]) == ("deal", "example")
    return {"terms_pack_id": e["id"], "terms_pack_version": e["version"], "terms_pack_digest": e["definition_digest"]}


def test_both_sellers_name_the_catalogs_pack():
    for name in ("alder", "kestrel"):
        assert cast.SELLERS[name]["terms_pack"] == listed()


GOOD = {"scope": "deal", "contract_ref": "p@0.1.0", "definition_digest": "a" * 64}


@pytest.mark.parametrize("pack,compiled", [
    ("../p", GOOD), (None, GOOD), ("absent", GOOD), ("p", "not json"), ("p", []),
    ("p", {**GOOD, "scope": "admission"}), ("p", {**GOOD, "contract_ref": "q@0.1.0"}),
    ("p", {**GOOD, "contract_ref": "p"}), ("p", {**GOOD, "definition_digest": "short"}),
    ("p", {k: v for k, v in GOOD.items() if k != "definition_digest"}),
])
def test_a_pack_that_cannot_be_read_as_a_deal_pack_names_the_seller_file(tmp_path, monkeypatch, pack, compiled):
    out = tmp_path / "p" / "compiled"
    out.mkdir(parents=True)
    (out / "compiled.json").write_text(compiled if isinstance(compiled, str) else json.dumps(compiled))
    monkeypatch.setattr(cast, "PACKS_DIR", tmp_path)
    with pytest.raises(ValueError, match="alder.yaml: terms_pack"):
        cast.terms_pack_ref(pack, Path("alder.yaml"))


class _Seller:
    """The seller's party, recording what it was asked to seal."""

    def __init__(self, folder: Path):
        self.dir, self.sealed = folder, []

    def receive(self, f):
        self.sealed.append("receive")

    def admit(self, *a):
        self.sealed.append("admit")

    def intent(self, *a):
        self.sealed.append("intent")

    def agree(self, *a):
        self.sealed.append("agree")

    def log(self, line):
        pass


DEAL = "deal-0123456789abcdef"


def _offered(home: Path, owed) -> flow.SellerAgent:
    """A Kestrelwick agent with one offer at its listed price waiting, whose delivery row owes ``owed``."""
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.home, agent.name, agent.log = home, "kestrel", []
    agent.party = _Seller(home / "kestrel")
    agent._lock = threading.Lock()
    offer = {"agent_input": {"body": {"terms": {"item": "x"}, "terms_rows": {"rows": [
        {"id": pt.PAID, "owed": {"amount_minor": cast.SELLERS["kestrel"]["price_msat"]}},
        {"id": pt.DELIVERED, "owed": owed}]}}}}
    wire.store(home, "kestrel", DEAL, "offer", json.dumps(offer).encode())
    return agent


@pytest.mark.parametrize("change", [
    lambda c: None, lambda c: {}, lambda c: {**c, "terms_pack_version": "9.9.9"},
    lambda c: {**c, "terms_pack_digest": "0" * 64}, lambda c: {**c, "extra": "x"},
])
def test_a_seller_takes_no_offer_that_does_not_name_its_pack(tmp_path, change):
    agent = _offered(tmp_path, change(listed()))
    agent._offers()
    assert agent.party.sealed == []
    assert agent.log[-1].endswith(f"an offer that does not cite your deal terms pack exactly ({PACK} 0.1.0): not taken")
    with pytest.raises(pt.Refused, match="the seller did not take the offer: an offer that does not cite"):  # actionstate#4634
        wire.wait(tmp_path, agent.buyer_of(DEAL), DEAL, "agree", 5)
    assert wire.withdraw(tmp_path, "kestrel", DEAL) == "withdrawn"


@pytest.mark.parametrize("words,said", [
    (["$1.00", "$200.00"], "an offer at $1.00, not the listed $200.00: not taken"),
    # the hosted image has no words command: its failure text is not an amount
    (["The viewer's words command could not run, so the amount cannot be shown."] * 2,
     "an offer at another price than the listed one: not taken"),
])
def test_an_offer_at_another_price_is_refused_and_the_buyer_reads_why(tmp_path, monkeypatch, words, said):
    agent = _offered(tmp_path, listed())
    offer = json.loads(wire.path(tmp_path, "kestrel", DEAL, "offer").read_text())
    offer["agent_input"]["body"]["terms_rows"]["rows"][0]["owed"]["amount_minor"] = 1
    wire.store(tmp_path, "kestrel", DEAL, "offer", json.dumps(offer).encode())
    monkeypatch.setattr(flow.screens, "amounts", lambda *m: words)
    monkeypatch.setenv("ARD_TRANSPORT", "mcp")  # handed to the seller's outbox: the buyer has it only through the endpoint
    me = agent.buyer_of(DEAL)
    agent._offers()
    assert agent.party.sealed == [] and not wire.path(tmp_path, me, DEAL, "refused").exists()
    endpoint = seller_mcp.SellerEndpoint(tmp_path, "kestrel", require_signature=False).start()
    try:
        buyer = link.SellerLink(tmp_path, me, lambda seller: endpoint.url)
        with pytest.raises(wire.NotTaken) as refused:  # its wait ends on the refusal, not at its time limit (actionstate#4634)
            buyer.wait("kestrel", DEAL, "agree", 60)
        assert str(refused.value) == f"the seller did not take the offer: {said}"
    finally:
        endpoint.close()


@pytest.mark.parametrize("lost", ["agreed", "hand-over"])
def test_an_offer_already_signed_is_handed_on_after_the_sellers_pack_changed(tmp_path, monkeypatch, lost):
    agent = _offered(tmp_path, listed())
    agent.party.agree = lambda *a: agent.party.sealed.append("agree") or {"file": "agreement.json"}
    handed, failed, mark = [], [], flow.SellerAgent._mark

    def once(what):
        if what == lost and not failed:  # the agreement is signed; what comes after it fails
            failed.append(what)
            raise OSError("disk")

    def marked(self, deal_id, kind, value=""):
        once(kind)
        mark(self, deal_id, kind, value)

    def hand(*a):
        once("hand-over")
        handed.append(a[-2:])
    monkeypatch.setattr(flow.SellerAgent, "_mark", marked)
    monkeypatch.setattr(wire, "hand_to_buyer", hand)
    monkeypatch.setattr(flow, "seller_decision", lambda price: {})
    monkeypatch.setattr(flow, "digest_of", lambda offer: "d")
    monkeypatch.setattr(agent, "buyer_of", lambda deal_id: "maya", raising=False)
    monkeypatch.setattr(agent, "failed", lambda *a: None, raising=False)
    agent._offers()
    assert failed == [lost] and "agree" in agent.party.sealed
    monkeypatch.setitem(cast.SELLERS["kestrel"], "terms_pack", {**listed(), "terms_pack_version": "0.2.0"})
    agent._offers()
    assert handed == [("agree", "agreement.json")] and agent._done(DEAL, "offer")
    assert wire.withdraw(tmp_path, "kestrel", DEAL) == "already_accepted"


def test_an_offer_accepted_before_a_failed_signing_is_signed_after_the_sellers_pack_changed(tmp_path, monkeypatch):
    # acceptance is the single check point: the offer matched this seller's terms when it accepted it
    agent = _offered(tmp_path, listed())
    signed, handed = [], []

    def agree(*a):
        if not signed:
            signed.append("failed")
            raise OSError("not signed")
        return {"file": "agreement.json"}
    agent.party.agree = agree
    monkeypatch.setattr(wire, "hand_to_buyer", lambda *a: handed.append(a[-2:]))
    monkeypatch.setattr(flow, "seller_decision", lambda price: {})
    monkeypatch.setattr(flow, "digest_of", lambda offer: "d")
    monkeypatch.setattr(agent, "buyer_of", lambda deal_id: "maya", raising=False)
    monkeypatch.setattr(agent, "failed", lambda *a: None, raising=False)
    agent._offers()
    assert handed == [] and not agent._done(DEAL, "agreed")
    monkeypatch.setitem(cast.SELLERS["kestrel"], "terms_pack", {**listed(), "terms_pack_version": "0.2.0"})
    agent._offers()
    assert handed == [("agree", "agreement.json")] and agent._done(DEAL, "offer")


def test_a_pack_folder_may_have_an_underscore(tmp_path, monkeypatch):
    out = tmp_path / "badge_sale" / "compiled"
    out.mkdir(parents=True)
    (out / "compiled.json").write_text(json.dumps({**GOOD, "contract_ref": "badge_sale@0.1.0"}))
    monkeypatch.setattr(cast, "PACKS_DIR", tmp_path)
    assert cast.terms_pack_ref("badge_sale", Path("alder.yaml"))["terms_pack_id"] == "badge_sale"


def test_a_refusal_stopped_before_the_release_is_read_again(tmp_path, monkeypatch):
    agent = _offered(tmp_path, None)
    real, calls = wire.release, []

    def fails_once(*a):
        calls.append(a)
        if len(calls) == 1:
            raise OSError("disk")
        real(*a)
    monkeypatch.setattr(wire, "release", fails_once)
    monkeypatch.setattr(agent, "failed", lambda *a: None, raising=False)
    agent._offers()
    agent._offers()
    assert len(calls) == 2 and agent.party.sealed == []
    assert wire.withdraw(tmp_path, "kestrel", DEAL) == "withdrawn"


def _record_sealing(monkeypatch):
    """Every offer and agreement the parties seal from here on, from the files their verbs write."""
    offers, agreements = [], {}
    real_offer, real_agree = pt.Party.offer, pt.Party.agree

    def offer(self, *a, **k):
        o = real_offer(self, *a, **k)
        offers.append((o["offer"], json.loads(Path(o["file"]).read_text())["agent_input"]["body"]))
        return o

    def agree(self, *a, **k):
        done = real_agree(self, *a, **k)
        agreements[self.name] = json.loads(Path(done["file"]).read_text())["record"]["payload"]["body"]
        return done
    monkeypatch.setattr(pt.Party, "offer", offer)
    monkeypatch.setattr(pt.Party, "agree", agree)
    return offers, agreements


def _agreed_over_the_pack(offers, agreements, sides):
    ((digest, body),) = offers
    assert {r["id"]: r["owed"] for r in body["terms_rows"]["rows"]}[pt.DELIVERED] == listed()
    assert "conditions" not in body["terms"]
    assert set(agreements) == sides
    assert {a["offer"]["digest"] for a in agreements.values()} == {digest}
    assert len({a["rows_digest"] for a in agreements.values()}) == 1


@needs_binaries
@pytest.mark.parametrize("seller", ["alder", "kestrel"])
def test_both_sides_of_a_sample_deal_agree_over_the_offer_that_names_the_pack(tmp_path, monkeypatch, seller):
    # the sample deal is the local seed's and the hosted seed's (hosted/server.py seed_one calls seed.sample_deal)
    import adjudicator as adj
    import seed

    monkeypatch.setenv("ARD_WITNESS", "off")
    offers, agreements = _record_sealing(monkeypatch)
    named = adj.Adjudicator(tmp_path).create().named()
    s = pt.Party(tmp_path, seller).create("node", neutral=True, witness=False)
    b = pt.Party(tmp_path, "sample-buyer").create("person", neutral=True, witness=False)
    try:
        seed.sample_deal(b, s, cast.SELLERS[seller]["price_msat"], named, int(time.time()) + seed.MAKE_S)
    finally:
        s.close()
        b.close()
    _agreed_over_the_pack(offers, agreements, {seller, "sample-buyer"})


@needs_binaries
@pytest.mark.parametrize("seller", ["alder", "kestrel"])
def test_a_live_buy_is_agreed_by_both_over_the_offer_that_names_the_pack(tmp_path, monkeypatch, seller):
    import adjudicator as adj
    import buyer

    monkeypatch.setenv("ARD_WITNESS", "off")
    offers, agreements = _record_sealing(monkeypatch)
    price = cast.SELLERS[seller]["price_msat"]
    named = adj.Adjudicator(tmp_path).create().named()
    s = pt.Party(tmp_path, seller).create("node", neutral=True, witness=False)
    maya = pt.Party(tmp_path, "maya").create("person", neutral=True, witness=False)
    agent = flow.SellerAgent.__new__(flow.SellerAgent)  # the seller's own steps, without its listing and card
    agent.home, agent.name, agent.party, agent.log, agent._lock = tmp_path, seller, s, [], threading.Lock()
    stop = threading.Event()

    def take_offers():
        while not stop.is_set():
            agent._offers()
            stop.wait(0.2)
    thread = threading.Thread(target=take_offers)
    thread.start()
    try:
        decision = flow.sample_buyer_decision(price)
        chosen = SimpleNamespace(verdict="GO", price_msat=price, pack_digest=decision["pack"]["digest"], cap_msat=None,
                                 decision=decision)
        deal = buyer.draft_deal(maya, seller, s.key_id, chosen, named)
        asked = json.dumps(buyer.check_payment(maya, deal, "a" * 64))
        assert "terms pack" not in asked and PACK not in asked
        buyer.send_deal(tmp_path, maya, deal, chosen, lambda *_: None)
        stop.set()
        thread.join()
        agent._agreements()
        assert agent._done(deal.deal_id, "agree"), agent.log
    finally:
        stop.set()
        thread.join()
        s.close()
        maya.close()
    _agreed_over_the_pack(offers, agreements, {seller, "maya"})


def test_a_sample_deal_can_end_in_a_used_return_both_sides_recorded(tmp_path, monkeypatch):
    # the backfilled history's one used return (#1818 Act 3): the card then counts it as used by both sides
    monkeypatch.setenv("ARD_WITNESS", "off")
    mk = lambda n: pt.Party(tmp_path, n).create("node", neutral=True, witness=False)
    b, s, judge = mk("becket"), mk("sample-seller-becket"), mk("adjudicator")
    named = {"key_id": judge.key_id, "rules_digest": adj.rules_digest(), "rules_url": adj.rules_url()}
    seed.sample_deal(b, s, 0, named, int(time.time()) + seed.MAKE_S, "Sample purchase", "sample history", returned=True)
    seed.sample_deal(b, s, 0, named, int(time.time()) + seed.MAKE_S, "Sample purchase", "sample history")
    b.stamp()
    card, _, _ = flow.read_card(b.card_bundle(shared=True))
    assert card["returns"]["used_both"] == 1 and card["returns"]["of"] == 1, card["returns"]


def test_a_buyers_wait_for_anything_but_the_agreement_ignores_a_refusal(tmp_path):
    wire.store(tmp_path, "maya", DEAL, "refused", b'{"reason": "one\\ntwo\\u0007"}')
    with pytest.raises(pt.Refused, match="no paid from the other side"):
        wire.wait(tmp_path, "maya", DEAL, "paid", 0.1)
    with pytest.raises(pt.Refused, match="did not take the offer: one two$"):
        wire.wait(tmp_path, "maya", DEAL, "agree", 5)


def test_a_refusal_once_kept_stands_when_the_step_is_tried_again(tmp_path, monkeypatch):
    agent = _offered(tmp_path, {})
    released, real = [], wire.release
    monkeypatch.setattr(wire, "release", lambda *a: released.append(True) or real(*a))

    def stopped(*a):
        assert released, "the offer is released before the buyer is told"
        raise OSError("stopped")

    monkeypatch.setattr(wire, "hand_json", stopped)
    wire.store(tmp_path, "kestrel", DEAL, "from", b'{"buyer": "maya-b"}')
    with pytest.raises(OSError):
        agent._take_offer(DEAL, wire.path(tmp_path, "kestrel", DEAL, "offer"), agent.party, cast.SELLERS["kestrel"]["price_msat"])
    monkeypatch.undo()
    wire.path(tmp_path, "kestrel", DEAL, "from").unlink()  # the recipient is the one kept with the refusal
    monkeypatch.setattr(wire, "claim", lambda *a: pytest.fail("a refused offer is not claimed again"))
    wire.store(tmp_path, "kestrel", DEAL, "offer", json.dumps({"agent_input": {"body": {"terms": {"item": "x"}, "terms_rows": {"rows": [
        {"id": pt.PAID, "owed": {"amount_minor": cast.SELLERS["kestrel"]["price_msat"]}},
        {"id": pt.DELIVERED, "owed": listed()}]}}}}).encode())  # the offer would be taken now
    agent._offers()
    assert agent.party.sealed == []
    with pytest.raises(wire.NotTaken, match="does not cite"):
        wire.wait(tmp_path, "maya-b", DEAL, "agree", 5)
