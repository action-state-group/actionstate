# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#1074 (Sherlock2's ruling, option c): before any dispute, a seller whose own signed delivery record
states the delivery not met still counts "not final yet" on its card and still assesses as the pack decides; the buyer is
also told, in one plain line, that the seller's own record says not met and that it is not final until its window ends.
No binary is run: the report rows are capsulectl-shaped dicts, the book and the evaluator are stand-ins (the pack is the demo's own, as in test_limit_shown.py)."""
from __future__ import annotations

import types

import pytest

import buyer
import flow
import pack as packs
import party as pt

NOT_MET_BY_SELLER = {"id": pt.DELIVERED, "status": "waiting", "value": "not_met",
                     "relied_on": [{"record": "r", "side": "seller"}]}
LINE = "Kestrelwick Badge Works's own delivery record says not met. It is not final until its 7-day window ends."


class Maya:
    """Her book: one deal with the seller, and the report of it as capsulectl gives it."""
    name = "maya"

    def __init__(self, rows, refuse_first=False, refuse_always=False, stamp_fails=False):
        self.rows, self.refuse, self.always, self.stamp_fails, self.stamps = rows, refuse_first, refuse_always, stamp_fails, 0

    def notes(self, kind=""):
        return []

    def deals(self):
        return [{"deal_id": "deal-1", "version": "x-deal-v1", "counterparty_key": "k"}]

    def wait_checkpoint(self, seconds=30, say=None, witness=True, until=None):
        return self.stamp()

    def stamp(self):
        """A checkpoint now; a refused report is readable after it (a buyer's book, until one is cut)."""
        self.stamps += 1
        if self.stamp_fails:
            raise pt.Refused("the witness is not reachable")
        self.always = False
        return {}

    def log(self, text):
        pass

    def report(self, deal_id):
        if self.always:
            raise pt.Refused("capsulectl: the book has records after its last checkpoint")
        if self.refuse:
            self.refuse = False
            raise pt.Refused("records after the last checkpoint")
        return {"report": {"settled": False, "rows": self.rows}}


@pytest.fixture
def seller_record(monkeypatch):
    """What the seller's own signed record in her files says (:func:`flow.delivery_record`)."""
    def say(states_not_met):
        monkeypatch.setattr(flow, "delivery_record",
                            lambda p, deal_id: flow.DeliveryRecord("150 of 200 badges", states_not_met))
    return say


def test_the_lines_days_are_the_demos_dispute_days(monkeypatch):
    """Sherlock2's note on #1118: the number is read from wording.DISPUTE_DAYS, as the hosted after-deal message reads it."""
    import wording
    monkeypatch.setattr(wording, "DISPUTE_DAYS", 3)
    assert buyer.screens.seller_not_met_line("Kestrelwick Badge Works").endswith("until its 3-day window ends.")


def test_the_sellers_own_not_met_inside_its_window_is_noted(seller_record):
    seller_record(True)
    assert buyer.own_history(Maya([NOT_MET_BY_SELLER]), "k").stated_not_met == ["deal-1"]


@pytest.mark.parametrize("row", [
    {**NOT_MET_BY_SELLER, "status": "uncontested"},      # the window is over: the card counts it didn't go as agreed
    {**NOT_MET_BY_SELLER, "status": "agreed_so_far"},    # she said it too: not the seller's word alone
    {**NOT_MET_BY_SELLER, "status": "in_dispute"},
    {**NOT_MET_BY_SELLER, "value": "met"},
    {**NOT_MET_BY_SELLER, "id": pt.PAID},
    {**NOT_MET_BY_SELLER, "relied_on": [{"record": "r", "side": "buyer"}]},  # only she said it
    {**NOT_MET_BY_SELLER, "relied_on": [{"record": "r", "side": "buyer"}, {"record": "q", "side": "seller"}]},  # no one side
    {k: v for k, v in NOT_MET_BY_SELLER.items() if k != "relied_on"},  # the report names no one who spoke
    {"id": pt.DELIVERED, "status": "waiting", "value": "not_met", "ruling": {"final": True, "value": "not_met",
                                                                            "against": "seller"}, "relied_on": [{"side": "buyer"}]},
])
def test_nothing_is_noted_unless_the_seller_alone_states_not_met_inside_the_window(seller_record, row):
    seller_record(True)
    assert buyer.own_history(Maya([row]), "k").stated_not_met == []


def test_a_record_that_does_not_state_the_row_not_met_is_not_noted(seller_record):
    seller_record(False)
    assert buyer.own_history(Maya([NOT_MET_BY_SELLER]), "k").stated_not_met == []


def test_a_buyers_book_with_records_after_its_last_checkpoint_is_noted_after_a_checkpoint_and_nothing_else_moves(seller_record):
    """The hand run of #1074: right after her step Maya's report is refused (nothing cuts her checkpoints before a dispute),
    so the line takes one and reads again; the verdict's own inputs stay what they were (the deal is not counted settled)."""
    seller_record(True)
    maya = Maya([NOT_MET_BY_SELLER], refuse_always=True)
    own = buyer.own_history(maya, "k")
    assert own.stated_not_met == ["deal-1"] and maya.stamps == 1
    assert (own.deals, own.settled, own.rulings) == (1, 0, [])


def test_no_checkpoint_is_taken_for_a_deal_whose_seller_does_not_state_not_met(seller_record):
    seller_record(False)
    maya = Maya([NOT_MET_BY_SELLER], refuse_always=True)
    assert buyer.own_history(maya, "k").stated_not_met == [] and maya.stamps == 0


def test_a_checkpoint_that_cannot_be_taken_leaves_the_line_out_without_failing_the_assessment(seller_record):
    seller_record(True)
    own = buyer.own_history(Maya([NOT_MET_BY_SELLER], refuse_always=True, stamp_fails=True), "k")
    assert own.stated_not_met == [] and own.deals == 1


def _assess(monkeypatch, own, verdict="GO"):
    import desktop_server as ds
    cards = {"outcomes": {}}
    s = types.SimpleNamespace(entries=[{"id": "kestrel", "name": "Kestrelwick Badge Works", "commitment": {"key_id": "k"},
                                        "offer": {"price_msat": 1000}}], assessed={}, picked={}, pack=packs.starting())
    s.evidence = {"kestrel": buyer.Evidence("kestrel", card=cards)}
    s.maya = types.SimpleNamespace(name="rin", records=[], note=lambda *a, **k: None, notes=lambda kind="": [])
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "assess", lambda m, ev, key, price, p: types.SimpleNamespace(
        verdict=verdict, tier=None, price_msat=price, reasons=[], cap_msat=10, own=own))
    monkeypatch.setattr(ds.screens, "decision_line", lambda a, ev, ceiling=None, limit=None, limits=None: f"{a.verdict}: line")
    return ds.ard_assess()


@pytest.mark.parametrize("verdict", ["GO", "LIMIT"])
def test_the_assessment_says_the_line_under_the_seller_and_keeps_its_verdict(monkeypatch, verdict):
    out = _assess(monkeypatch, buyer.Own(deals=1, stated_not_met=["deal-1"]), verdict).splitlines()
    k = next(i for i, line in enumerate(out) if line.strip().startswith("Kestrelwick Badge Works ") and f"{verdict}: line" in line)
    assert out[k + 1].strip() == LINE


def test_the_assessment_says_nothing_of_it_when_the_seller_has_not_stated_it(monkeypatch):
    assert "own delivery record" not in _assess(monkeypatch, buyer.Own(deals=1))


def test_the_buyers_agent_is_told_to_say_the_line():
    import desktop_server as ds
    assert "its own delivery record says not met" in ds.ard_assess.__doc__
