"""How a hosted seller is paid (evidencebook#4161): its listing offers a test payment of the card kind, marked as a test in the
offer's own terms; it records every payment as simulated; and no order number of the demo reads as a phone number."""
from __future__ import annotations

import json
import re
import sys
import types
from pathlib import Path

import pytest

import ard
import flow
import wire
from acp import session
from ucp import checkout

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "hosted"))


def test_the_hosted_listing_says_the_payment_is_a_test(tmp_path):
    import server

    commitments = tmp_path / "base" / "stage" / "commitments"
    commitments.mkdir(parents=True)
    (commitments / "kestrel.json").write_text(json.dumps({"lcap": {}, "org.agentactioncapsule": {}}))
    offer = json.loads(server.base_pages(tmp_path, "kestrel", "https://kestrel.example")(ard.WELL_KNOWN))["entries"][0]["x-demo-offer"]
    assert (offer["payment"]["rail"], offer["payment"]["refundable"]) == ("card", True)
    assert offer["payment"]["conditions"] == {"test_payment": "yes"} and offer["payment"]["record_rail"] == "simulated"


def test_a_hosted_scenario_b_seller_offers_no_test_payment(tmp_path, monkeypatch):
    """It takes no buyer's offer and serves no checkout, so no order number to pay under."""
    import cast
    import server

    monkeypatch.setattr(cast, "SCENARIO", "b")
    monkeypatch.setattr(flow, "SCENARIO", "b")
    commitments = tmp_path / "base" / "stage" / "commitments"
    commitments.mkdir(parents=True)
    (commitments / "kestrel.json").write_text(json.dumps({"lcap": {}, "org.agentactioncapsule": {}}))
    doc = json.loads(server.base_pages(tmp_path, "kestrel", "https://kestrel.example")(ard.WELL_KNOWN))
    assert "payment" not in doc["entries"][0]["x-demo-offer"]
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.hosted = True
    assert agent.recourse() == {}


def test_a_stopped_write_of_the_terms_leaves_the_old_ones(tmp_path, monkeypatch):
    party = flow.pt.Party.__new__(flow.pt.Party)
    party.dir = tmp_path
    party._record_terms("deal-1", rail="card", refundable=True)

    def stopped(*a):
        raise KeyboardInterrupt

    monkeypatch.setattr(wire.os, "replace", stopped)
    with pytest.raises(KeyboardInterrupt):
        party._record_terms("deal-1", item="badges")
    assert party.recourse_of("deal-1") == {"rail": "card", "refundable": True}
    party._terms_file("deal-1").write_text('{"rail": "ca')  # one an earlier version left cut off
    assert party.recourse_of("deal-1") == {}
    monkeypatch.undo()
    party._record_terms("deal-1", item="badges")  # what the next check does: it goes on, with what it knows
    assert party.deal_terms("deal-1") == {"item": "badges"}


def test_a_seller_on_the_buyers_own_computer_lists_no_test_payment():
    from cast import SELLERS

    assert "payment" not in ard.entry("kestrel", SELLERS["kestrel"], {"lcap": {}}, "http://127.0.0.1:1")["x-demo-offer"]


@pytest.mark.parametrize("hosted, said, rail", [(True, False, "simulated"), (True, True, "simulated"), (False, False, ""), (False, True, "simulated")])
def test_a_hosted_seller_records_every_payment_as_simulated(tmp_path, monkeypatch, hosted, said, rail):
    deal, sealed = "deal-0000000000000001", {}

    class Stop(Exception):
        pass

    def received_leg(deal_id, amount, ref, **kw):
        sealed.update(kw)
        raise Stop

    wire.send_json(tmp_path, "kestrel", deal, "ref", {"amount_msat": 20000, "payment_ref": "ord_x", **({"simulated": True} if said else {})})
    monkeypatch.setattr(flow.pt, "payment_ref_type", lambda f: "ucp.order_id")
    agent = flow.SellerAgent.__new__(flow.SellerAgent)
    agent.home, agent.name, agent.hosted, agent.b = tmp_path, "kestrel", hosted, None
    agent.party = types.SimpleNamespace(received_leg=received_leg)
    agent.delivery, agent.buyer_of, agent._done = lambda d: {}, lambda d: "maya", lambda d, step: True
    agent._step = lambda d, step, do: do()
    with pytest.raises(Stop):
        agent._pay_one(deal, tmp_path / "leg.json")
    assert sealed["rail"] == rail
    assert agent.recourse() == ({"rail": "card", "refundable": True} if hosted else {})


def test_order_numbers_never_read_as_a_phone_number():
    for prefix in ("ord_", "ord_acp_"):
        ids = {checkout.order_id(prefix) for _ in range(50)}
        assert len(ids) == 50 and all(re.fullmatch(prefix + "[a-f]{12}", i) for i in ids)
    assert session.ucp_checkout.order_id is checkout.order_id
