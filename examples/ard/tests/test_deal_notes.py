# SPDX-License-Identifier: Apache-2.0
"""The demo's own notes about a deal name it in their statement only, never in a correlation member, so a
``{"correlation": <deal id>}`` request does not resolve to them (evidencebook-skills#1175). Each writer seals into a
real node book with capsulectl-deal."""
from __future__ import annotations

import json
import os
from pathlib import Path

import pytest

import buyer
import flow
import party as pt

pytestmark = pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal")

DEAL = "deal-0123456789abcdef"
STAMPED = "2026-11-25T22:25:00Z"
KINDS = (buyer.DEAL_OPENED, buyer.DEAL_WITHDRAWN, flow.DELIVERED_SEEN, buyer.RECEIVED_SAID, flow.CASE,
         flow.RULING_ENTERED, flow.RULING_STAMPED, flow.BOOK_SENT, flow.PROOF_SENT)


def new_maya(home: Path) -> pt.Party:
    return pt.Party(home, "maya").create("node", neutral=True, witness=False)


def a_deal(home: Path) -> buyer.Deal:
    deal = buyer.Deal(DEAL, "kestrel", "k-kestrel", 1000, "offer-1", "lightning", "maya")
    deal.offer_file = str(home / "offer.json")
    return deal


def ruling_arrived(home: Path, monkeypatch) -> None:
    ruling = home / "ruling.json"
    ruling.write_text("{}")
    monkeypatch.setattr(flow.wire, "pending", lambda *_: [(DEAL, ruling)])


def test_no_note_about_a_deal_is_sealed_with_its_id_in_a_correlation_member(tmp_path, monkeypatch):
    maya = new_maya(tmp_path)
    deal = a_deal(tmp_path)
    for name in ("send", "send_json"):
        monkeypatch.setattr(buyer.link, name, lambda *a: None)
    monkeypatch.setattr(buyer.link, "hosted", lambda *a: False)
    monkeypatch.setattr(buyer.link, "withdraw", lambda *a: "withdrawn")

    def no_agreement(*a):
        raise pt.Refused("no agreement")
    monkeypatch.setattr(buyer.link, "wait", no_agreement)
    monkeypatch.setattr(maya, "statement", lambda *a: str(tmp_path / "statement.json"))
    monkeypatch.setattr(maya, "dispute", lambda *a: {"file": str(tmp_path / "dispute.json")})
    monkeypatch.setattr(maya, "receive", lambda *a, **k: {"stamped_at": ""})
    monkeypatch.setattr(buyer.adj, "send_dispute", lambda *a, **k: None)
    monkeypatch.setattr(buyer, "paid", lambda *a: True)
    monkeypatch.setattr(buyer, "_observed", lambda act: "150 of 200")

    with pytest.raises(buyer.NoAgreement):  # the offer is noted, then its withdrawal
        buyer.send_deal(tmp_path, maya, deal, None, lambda *_: None)
    for kind in ("received", "act"):
        f = buyer.wire.path(tmp_path, "maya", DEAL, kind)
        f.parent.mkdir(parents=True, exist_ok=True)
        f.write_text("{}")
    buyer.take_delivery(tmp_path, maya, deal, refresh=False)
    buyer.close_received(tmp_path, maya, deal)
    buyer.dispute(tmp_path, maya, deal, lambda *_: None)

    monkeypatch.setenv("ARD_WITNESS", "public")
    ruling_arrived(tmp_path, monkeypatch)
    monkeypatch.setattr(flow.link, "send", lambda *a: None)
    monkeypatch.setattr(flow.adj, "send_book", lambda *a: tmp_path / "copy.json")
    monkeypatch.setattr(flow.adj, "send_proof_once_witnessed", lambda *a: tmp_path / "copy.json")
    flow.enter_rulings(tmp_path, maya, "buyer", "kestrel", lambda *_: None)  # entered, and the book sent
    monkeypatch.setattr(maya, "receive", lambda *a, **k: {"stamped_at": STAMPED})
    flow.enter_rulings(tmp_path, maya, "buyer", "kestrel", lambda *_: None)  # the stamp, then its proof

    sealed = [n for n in maya.notes() if n["record_type"] in KINDS]
    assert sorted(n["record_type"] for n in sealed) == sorted(KINDS)
    maya.node.checkpoint("goose/node")
    for n in sealed:
        out = tmp_path / "bundle.json"
        out.unlink(missing_ok=True)
        maya.node.bundle("goose/node", n["record_id"], str(out), disclose=True)
        header = json.loads(out.read_text())["disclosures"][n["record_id"]]["agent_input"]
        assert header["statement"]["deal_id"] == DEAL, n["record_type"]
        assert header.get("subject_ref") != DEAL, n["record_type"]
        assert DEAL not in json.dumps(header.get("correlation", {})), n["record_type"]


def test_a_book_with_the_older_notes_is_reopened_and_nothing_is_sent_again(tmp_path, monkeypatch):
    """Notes sealed before #1175 carry the deal id in ``subject_ref`` too; the readers go by the statement."""
    maya = new_maya(tmp_path)
    for kind, statement in (
            (buyer.DEAL_OPENED, {"deal_id": DEAL, "seller": "k-kestrel", "seller_name": "kestrel", "price_msat": 1000,
                                 "offer": "offer-1", "rail": "lightning", "me": "maya"}),
            (flow.DELIVERED_SEEN, {"deal_id": DEAL, "observed": "150 of 200"}),
            (buyer.RECEIVED_SAID, {"deal_id": DEAL}),
            (flow.CASE, {"deal_id": DEAL}),
            (flow.RULING_ENTERED, {"deal_id": DEAL, "stamped_at": ""}),
            (flow.RULING_STAMPED, {"deal_id": DEAL, "stamped_at": STAMPED}),
            (flow.BOOK_SENT, {"deal_id": DEAL, "copy": str(tmp_path / "copy.json")}),
            (flow.PROOF_SENT, {"deal_id": DEAL, "copy": str(tmp_path / "copy.json")})):
        maya.note(kind, statement, subject_ref=DEAL)
    gone = "deal-fedcba9876543210"  # a second deal, with another seller, whose offer was withdrawn
    maya.note(buyer.DEAL_OPENED, {"deal_id": gone, "seller": "k-alder", "seller_name": "alder", "price_msat": 1000,
                                  "offer": "offer-2", "rail": "lightning", "me": "maya"}, subject_ref=gone)
    maya.note(buyer.DEAL_WITHDRAWN, {"deal_id": gone}, subject_ref=gone)

    again = pt.Party(tmp_path, "maya")
    deal, withdrawn = buyer.deals_from_notes(again)
    assert (deal.deal_id, withdrawn.deal_id) == (DEAL, gone)
    with monkeypatch.context() as m:  # both sellers hosted: only the one with a live deal is still asked
        m.setattr(buyer.link, "hosted", lambda *a: True)
        m.setattr(buyer.link, "queued", lambda *a: False)
        assert buyer.hosted_sellers_awaited(again, {}, 0.0) == ["kestrel"]
    assert buyer.take_delivery(tmp_path, again, deal, refresh=False) == "150 of 200"
    assert buyer.received_said(again, deal) and buyer.disputed(again, deal)
    assert flow.rulings_entered(again) == {DEAL: STAMPED}

    monkeypatch.setenv("ARD_WITNESS", "public")
    ruling_arrived(tmp_path, monkeypatch)
    for owner, name in ((flow.adj, "send_book"), (flow.adj, "send_proof_once_witnessed"), (flow.link, "send")):
        monkeypatch.setattr(owner, name, lambda *a, name=name: pytest.fail(f"{name} ran again"))
    before = len(again.notes())
    assert flow.enter_rulings(tmp_path, again, "buyer", "kestrel", pytest.fail) == []
    assert len(again.notes()) == before


def test_a_reopened_window_takes_each_scenario_b_deals_product_back_from_its_note(tmp_path, monkeypatch):
    """evidencebook#2146: the product is noted with the deal, so a return after a restart names the deal's item."""
    import types
    import desktop_server as ds
    maya = new_maya(tmp_path)
    monkeypatch.setattr(ds, "_b_products", {})
    maya.note(buyer.DEAL_OPENED, {"deal_id": DEAL, "seller": "k-sparrow", "seller_name": "sparrow", "price_msat": 1000,
                                  "offer": "", "rail": "simulated", "me": "maya", "product": "laptop-x1-used"})
    maya.note(buyer.DEAL_OPENED, {"deal_id": "deal-" + "b" * 16, "seller": "k-alder", "seller_name": "alder", "price_msat": 1000,
                                  "offer": "o", "rail": "simulated", "me": "maya"})  # an older note: no product
    deals = [types.SimpleNamespace(deal_id=DEAL), types.SimpleNamespace(deal_id="deal-" + "b" * 16)]
    ds._restore_b_products(maya, deals)
    assert deals[0].product == "laptop-x1-used" and not hasattr(deals[1], "product")
    assert ds._b_products == {"sparrow": "laptop-x1-used"}  # the older note, with no product, restores nothing


def test_two_deals_with_one_seller_keep_their_own_items_after_a_restart(tmp_path, monkeypatch):
    import types
    import desktop_server as ds
    maya = new_maya(tmp_path)
    monkeypatch.setattr(ds, "_b_products", {})
    other = "deal-" + "c" * 16
    for deal_id, product in ((DEAL, "laptop-x1-used"), (other, "dock-usb4")):
        maya.note(buyer.DEAL_OPENED, {"deal_id": deal_id, "seller": "k-sparrow", "seller_name": "sparrow", "price_msat": 1000,
                                      "offer": "", "rail": "simulated", "me": "maya", "product": product})
    deals = [types.SimpleNamespace(deal_id=DEAL), types.SimpleNamespace(deal_id=other)]
    ds._restore_b_products(maya, deals)
    assert [d.product for d in deals] == ["laptop-x1-used", "dock-usb4"] and ds._b_products == {"sparrow": "dock-usb4"}
