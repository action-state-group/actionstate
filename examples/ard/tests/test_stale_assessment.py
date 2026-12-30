# SPDX-License-Identifier: Apache-2.0
"""An earlier GO is not picked or paid on after a failed reassessment, or when an assessment made at Buy no longer says
GO (#2819). The real tools run up to the payment question; a stand-in pays only if the answer comes back. No binary is
run."""
from __future__ import annotations

import types

import pytest

import buyer
import desktop_server as ds
from test_pick import session  # noqa: F401 -- the fixture
from test_search_state import _assessment as _ready, s  # noqa: F401 -- the fixture


@pytest.fixture
def assessed(session, monkeypatch):  # noqa: F811
    """Both sellers assessed GO. ``now`` is what an assessment made at Buy answers; ``sent`` is what was paid."""
    sent, now = [], {"verdict": "GO", "adverse": False, "prices": []}
    session.evidence = {key: object() for key in session.assessed}
    session.keys = {key: key for key in session.assessed}
    session.pack = None
    session.maya.wait_checkpoint = lambda *a, **k: {}

    def assess(maya, ev, seller_key, price_msat, pack):
        now["prices"].append(price_msat)
        rulings = [{"adverse": True}] if now["adverse"] else []
        return types.SimpleNamespace(verdict=now["verdict"], own=types.SimpleNamespace(rulings=rulings))
    monkeypatch.setattr(buyer, "assess", assess)

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel"))
        sent.append(seller)
        return types.SimpleNamespace(), types.SimpleNamespace(invoice_msat=1000, status="paid", fee_msat=0)
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    return session, now, sent


@pytest.fixture
def scenario_b(assessed, monkeypatch):
    """The same, with the deal with Kestrelwick agreed at 900 msat, paid by :func:`desktop_server._pay_b`."""
    s, now, sent = assessed
    agreed = types.SimpleNamespace(kind="agree", mine=False, deal_id="deal-1")
    monkeypatch.setattr(ds, "SCENARIO", "b")
    monkeypatch.setattr(ds, "_seller_key", lambda seller: seller)
    monkeypatch.setattr(ds, "_b_offers", {"kestrel": ("thread", agreed)})
    monkeypatch.setattr(ds, "_b_product", lambda key: "p")
    monkeypatch.setattr(ds, "_b_unconfirmed", set())
    monkeypatch.setattr(ds.seller_b, "catalog", lambda: {"kestrel": {"p": {"title": "badges"}}})
    monkeypatch.setattr(ds.buyer_b, "agreed_deal", lambda *a: types.SimpleNamespace(price_msat=900))
    monkeypatch.setattr(buyer, "payee", lambda *a: {})
    monkeypatch.delenv("ARD_RAIL", raising=False)
    s.rail = types.SimpleNamespace(SEALED="sim")

    def pay_agreed(home, maya, deal, item, name, rail, summary, ask, **kw):
        ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel"))
        sent.append(name)
    monkeypatch.setattr(ds.buyer_b, "pay_agreed", pay_agreed)
    return s, now, sent


def test_a_seller_still_good_at_buy_is_paid(assessed):
    _, now, sent = assessed
    ds.ard_pick("kestrel")
    assert sent == ["kestrel"] and now["prices"] == [1000]


@pytest.mark.parametrize("adverse, said", [(True, "A ruling against Kestrelwick Badge Works reached my records"),
                                           (False, "no longer say Good to buy for Kestrelwick Badge Works")])
def test_a_seller_no_longer_good_at_buy_is_not_paid_and_is_dropped(assessed, adverse, said):
    s, now, sent = assessed
    now.update(verdict="NO-GO", adverse=adverse)
    out = ds.ard_pick("kestrel")
    assert said in out and "nothing was paid" in out and sent == [], out
    assert "kestrel" not in s.assessed and "kestrel" not in s.picked and "alder" in s.assessed


def test_records_that_cannot_be_read_at_buy_pay_nothing_and_leave_no_go(assessed, monkeypatch):
    s, _, sent = assessed

    def refuse():
        raise ds.pt.Refused("capsulectl: no")
    monkeypatch.setattr(s.maya, "wait_checkpoint", lambda *a, **k: refuse(), raising=False)
    out = ds.ard_pick("kestrel")
    assert "I could not check my records on Kestrelwick Badge Works again" in out and sent == [], out
    assert "kestrel" not in s.assessed and "kestrel" not in s.picked
    assert ds.ard_pick("kestrel").startswith("REFUSED") and sent == []


def test_in_scenario_b_the_agreed_price_is_assessed_at_buy(scenario_b):
    _, now, sent = scenario_b
    now["verdict"] = "NO-GO"
    out = ds.ard_pay("kestrel")
    assert "nothing was paid" in out and sent == [] and now["prices"] == [900], out
    now["verdict"] = "GO"
    ds.ard_pay("kestrel")
    assert sent == ["Kestrelwick Badge Works"]


def test_a_reassessment_that_fails_leaves_no_go_to_pick(s, monkeypatch):  # noqa: F811
    s.picked["alder"] = ""

    def assess(maya, ev, key_id, price, pack):
        if key_id == "k-alder":
            raise ds.pt.Refused("capsule-engine: no decision")
        return _ready()
    monkeypatch.setattr(buyer, "assess", assess)
    assert "capsule-engine: no decision" in ds.ard_assess()
    assert "alder" not in s.assessed and "alder" not in s.picked
    assert "kestrel" in s.assessed  # the seller not reached keeps its own
    assert ds.ard_pick("alder").startswith("REFUSED")
