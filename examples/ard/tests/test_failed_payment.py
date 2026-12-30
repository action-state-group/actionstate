"""A payment that fails after both sides signed (#3228): the deal's page says it failed, and the History card, unchanged,
counts the deal as undecided (Sherlock's answer)."""

import os
import time
from pathlib import Path

import pytest

import buyer_b as bb
import flow
import offer_terms as ot
import pay as rails
from tests.test_buyer_b import _limit, _opening, world  # noqa: F401

pytestmark = [pytest.mark.skipif(not os.environ.get("CAPSULECTL_DEAL"), reason="CAPSULECTL_DEAL names capsulectl-deal"),
              pytest.mark.usefixtures("schedule_due")]  # a whole flow on real books (tests/conftest.py)


def test_a_failed_payment_is_on_the_page_and_the_card_counts_the_deal_undecided(world, monkeypatch):  # noqa: F811
    home, becket, sellers = world
    _limit(becket, 100_000)
    key = sellers["tallbrook"].p.key_id
    thread, opening = bb.ask_offer(home, becket, "tallbrook", key, "dock-usb4", 1500, seconds=30)
    agreed = bb.accept(home, becket, "tallbrook", key, thread, opening, _opening(1500, "Brackwillow Desk Supply"), seconds=30)
    deal = bb.agreed_deal("tallbrook", key, agreed, rails.FakeRail.SEALED, becket.name)

    def fails(self, invoice):
        raise rails.PaymentFailed("status failed")

    monkeypatch.setattr(rails.FakeRail, "pay_invoice", fails)
    with pytest.raises(rails.PaymentFailed):
        bb.pay_agreed(home, becket, deal, "USB4 laptop dock", "Brackwillow Desk Supply", rails.FakeRail(), "Pay?", lambda q: "yes",
                      simulated=True, payee={})
    # a checkpoint states its time to the minute and a card counts the deals agreed by then: wait out this minute
    time.sleep(61 - time.time() % 60)
    becket.stamp()  # a report and a card rest on a checkpoint
    page = becket.tmp("page.html")
    becket.run("report", "--deal", deal.deal_id, "--html", page)
    # the payer's own leg, which the page shows as "Recorded as failed"
    assert '"sealer_role":"payer","status":"failed"' in Path(page).read_text()
    card, _, _ = flow.read_card(becket.card_bundle(shared=True))
    assert card["outcomes"] == {"of": 1, "held": 0, "did_not_hold": 0, "undecided": 1}
    # agreed and not paid: the seller's line counts it as a deal as buyer, "paid or not", never a purchase (#3717)
    line = ot.standing_line(ot.record_of(card, "verified"), 3)
    assert line == "1 deal as buyer on record in the last 3 months, paid or not, no disputes lost"
