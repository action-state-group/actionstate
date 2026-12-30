# SPDX-License-Identifier: Apache-2.0
"""A seller says the payment row met once the payment's rail record is in its book, delivered or not (#573, Sherlock2:
"only when the rail record of that payment exists"). A stand-in party records what the seller's agent asks of it."""
from __future__ import annotations

import json
import threading

import pytest

import flow
import party as pt
import wire

DEAL = "deal-0123456789abcdef"


class _Party:
    def __init__(self, tmp_path, verdict_proceeds):
        self.dir, self.calls, self.proceeds = tmp_path / "p", [], verdict_proceeds
        (self.dir).mkdir()

    def receive(self, f): self.calls.append(("receive",))
    def received_leg(self, deal_id, amount, ref, rail="", ref_type=""):
        self.calls.append(("received_leg", ref_type))
        return str(self.dir / "leg.json")
    def check(self, *a): return {"proceed": self.proceeds, "check_id": "c", "verdict": "no"}
    def perform(self, deal_id, check, observed, states): self.calls.append(("perform",)); return str(self.dir / "act.json")
    def log(self, line): pass
    def recourse_of(self, deal_id): return {}  # a deal whose opening named no rail

    def statement(self, deal_id, rows):
        self.calls.append(("statement", dict(rows)))
        out = self.dir / "statement.json"
        out.write_text("{}")
        return str(out)


def _agent(tmp_path, name, proceeds):
    a = object.__new__(flow.SellerAgent)
    a.home, a.name, a.party, a.log, a._lock, a.active = tmp_path, name, _Party(tmp_path, proceeds), [], threading.RLock(), 0.0
    return a


@pytest.fixture(autouse=True)
def _wire(monkeypatch):
    monkeypatch.setattr(wire, "hand_to_buyer", lambda home, seller, to, deal_id, kind, f: None)
    monkeypatch.setattr(flow, "paid_line", lambda ref, deal_id: "paid")
    monkeypatch.setattr(flow.SellerAgent, "buyer_of", lambda self, deal_id: "maya")
    monkeypatch.setattr(flow, "delivered_line", lambda *a: "delivered")


def _run(a, tmp_path, ref_type="ln.payment_hash"):
    ref = wire.path(tmp_path, a.name, DEAL, "ref")
    ref.parent.mkdir(parents=True, exist_ok=True)
    ref.write_text(json.dumps({"amount_msat": 1000, "payment_ref": "r"}))
    f = tmp_path / "paid.json"
    f.write_text(json.dumps({"agent_input": {"body": {"leg": "payer_observed"}},
                             "settlement": {"payment_ref": {"type": ref_type, "value": "r"}}}))  # the buyer's payer leg
    a._pay_one(DEAL, f)
    return [c[1] for c in a.party.calls if c[0] == "statement"]


@pytest.mark.parametrize("ref_type", ["ln.payment_hash", "acp.order_id"])
def test_the_payee_leg_names_the_payment_as_the_buyers_leg_does(tmp_path, ref_type):
    a = _agent(tmp_path, "kestrel", True)
    _run(a, tmp_path, ref_type)
    assert [c[1] for c in a.party.calls if c[0] == "received_leg"] == [ref_type]


def test_a_payer_leg_that_cannot_be_read_seals_nothing_and_the_retry_keeps_its_type(tmp_path, monkeypatch):
    a = _agent(tmp_path, "kestrel", True)
    real = pt.payment_ref_type

    def fails(leg):
        raise OSError("read failed")
    monkeypatch.setattr(pt, "payment_ref_type", fails)
    with pytest.raises(OSError):
        _run(a, tmp_path, "acp.order_id")
    assert not any(c[0] == "received_leg" for c in a.party.calls)
    monkeypatch.setattr(pt, "payment_ref_type", real)
    _run(a, tmp_path, "acp.order_id")
    assert [c[1] for c in a.party.calls if c[0] == "received_leg"] == ["acp.order_id"]


def test_a_seller_whose_delivery_record_states_its_row_says_only_the_payment_met(tmp_path):
    a = _agent(tmp_path, "kestrel", True)
    assert _run(a, tmp_path) == [{pt.PAID: "met"}]  # the delivery row keeps the one statement, in its own record


def test_a_delivery_held_by_the_sellers_own_check_still_says_the_payment_met(tmp_path):
    a = _agent(tmp_path, "alder", False)
    assert _run(a, tmp_path) == [{pt.PAID: "met"}]
    assert not any(c[0] == "perform" for c in a.party.calls)


def test_a_delivered_deal_says_both_rows_met_for_a_seller_that_states_nothing_of_its_own(tmp_path):
    a = _agent(tmp_path, "alder", True)
    assert _run(a, tmp_path) == [{pt.PAID: "met", pt.DELIVERED: "met"}]


def test_a_payment_statement_that_failed_to_go_out_for_a_held_delivery_is_sent_next_round(tmp_path, monkeypatch):
    a, handed = _agent(tmp_path, "alder", False), []

    def hand(home, seller, to, deal_id, kind, f):
        if kind == "statement":
            handed.append(kind)
            if len(handed) == 1:
                raise OSError("the buyer's folder is not there")
    monkeypatch.setattr(wire, "hand_to_buyer", hand)
    with pytest.raises(OSError):
        _run(a, tmp_path)
    assert _run(a, tmp_path) == [{pt.PAID: "met"}]  # one statement made once; the retry only hands it over again
    assert len(handed) == 2
    _run(a, tmp_path)
    assert len(handed) == 2  # handed once it is there, not again every round


def test_a_hosted_seller_ships_in_full_and_says_both_rows_met_where_the_local_kestrel_ships_short(tmp_path, monkeypatch):
    """#693 (Sherlock2, 2026-12-01): a hosted guest cannot dispute, so every hosted seller ships 200 of 200; the local run keeps
    Kestrelwick's short delivery and the statement its dispute rests on (RUNBOOK.md Run 6)."""
    performed = []
    monkeypatch.setattr(_Party, "perform", lambda self, deal_id, check, observed, states: performed.append((observed, states)) or
                        str(self.dir / "act.json"))
    a = _agent(tmp_path, "kestrel", True)
    a.hosted = True
    assert _run(a, tmp_path) == [{pt.PAID: "met", pt.DELIVERED: "met"}]
    assert performed == [("delivered:badges_200_of_200", {})]
    (tmp_path / "local").mkdir()
    local = _agent(tmp_path / "local", "kestrel", True)
    assert _run(local, tmp_path / "local") == [{pt.PAID: "met"}]
    assert performed[1] == ("partial:badges_150_of_200", {pt.DELIVERED: "not_met"})


def test_a_hosted_sellers_delivery_check_names_the_way_to_pay_the_deal_was_opened_with(tmp_path, monkeypatch):
    """#4161: its own rules read the same rail and refund at the delivery as at the agreement; a local seller's check is as before."""
    asked = []
    monkeypatch.setattr(_Party, "recourse_of", lambda self, deal_id: {"rail": "card", "refundable": True})
    monkeypatch.setattr(_Party, "check", lambda self, *a, **recourse: asked.append(recourse) or {"proceed": True, "check_id": "c"})
    hosted = _agent(tmp_path, "kestrel", True)
    hosted.hosted = True
    _run(hosted, tmp_path)
    (tmp_path / "local").mkdir()
    _run(_agent(tmp_path / "local", "kestrel", True), tmp_path / "local")
    assert asked == [{"rail": "card", "refundable": True}, {}]


def test_a_hosted_seller_resumed_after_an_earlier_build_sealed_a_short_delivery_keeps_what_that_record_says(tmp_path, monkeypatch):
    """A hosted book restored with a short delivery record sealed before #693, its statement not yet sent: the statement and the
    activity line follow the record as sealed (only the payment met), not this build's full ship."""
    said = []
    monkeypatch.setattr(flow, "delivered_line", lambda shipped, not_met, deal_id: said.append((shipped, not_met)) or "delivered")
    a = _agent(tmp_path, "kestrel", True)
    a.hosted = True
    act = tmp_path / "sealed-act.json"
    act.write_text(json.dumps({"act": "commit", "observed": "partial:badges_150_of_200",
                               "statements": [{"row": pt.DELIVERED, "value": "not_met"}]}))
    (a.party.dir / "handled").mkdir()
    (a.party.dir / "handled" / f"{DEAL}.act").write_text(str(act))
    assert _run(a, tmp_path) == [{pt.PAID: "met"}]
    assert not any(c[0] == "perform" for c in a.party.calls)  # the sealed record is not made again
    assert said == [("150 of 200 badges", True)]
