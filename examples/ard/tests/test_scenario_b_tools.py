# SPDX-License-Identifier: Apache-2.0
"""Scenario B's window tools (evidencebook#1818): Becket's ard_ask_offer, ard_counter, ard_counter_answer and ard_accept,
and the Sparrow owner's ard_owner_review, run against real :mod:`seller_b` sellers over the wire. The tools are called
as functions: the server registers them only under ``ARD_SCENARIO=b``."""
from __future__ import annotations

import pytest

import buyer
import desktop_server as ds
import flow
import pay as rails
from test_buyer_b import _limit, world  # noqa: F401  (world is a fixture)

LABELS = {"summit": "Summit", "sparrow": "Sparrow Refurb"}


@pytest.fixture
def becket(world, monkeypatch):  # noqa: F811
    home, p, sellers = world
    _limit(p, 10_000)
    cast = {n: {"label": LABELS[n], "product": "dock-usb4" if n == "summit" else "laptop-x1-used"} for n in sellers}
    monkeypatch.setattr(ds, "SELLERS", cast)
    monkeypatch.setattr(ds, "_watched", 0)
    for name in ("_b_offers", "_b_held", "_b_products"):  # each test's own negotiations
        monkeypatch.setattr(ds, name, {})
    s = type("S", (), {})()
    s.home, s.maya, s.ask = home, p, "a USB4 dock by Friday"
    s.keys = {n: x.p.key_id for n, x in sellers.items()}
    s.assessed = {n: type("A", (), {"decision": flow.sample_buyer_decision(8490), "pack_digest": "c" * 64})()
                  for n in sellers}
    s.rail = rails.FakeRail()
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "payee", lambda me, seller: {})
    return s, sellers


def test_ask_then_a_counter_the_seller_declines_keeps_the_offer_that_stands(becket):
    s, sellers = becket
    out = ds.ard_ask_offer("Summit")
    assert "Summit offers:" in out and "price (msat) 1,500" in out and "sealed terms file" in out
    out = ds.ard_counter("Summit", delivery_days=2)
    assert "Summit declined your counter, signed. Its offer still stands:" in out


def test_a_counter_with_no_term_and_one_before_any_offer_send_nothing(becket):
    assert "Ask it for its offer first" in ds.ard_counter("Summit", delivery_days=2)
    ds.ard_ask_offer("Summit")
    assert "Say which term to change" in ds.ard_counter("Summit")


def test_the_owners_yes_agrees_and_becket_confirms(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Sparrow")
    assert "asking its owner" in ds.ard_counter("Sparrow", warranty_days=60)
    asked = []
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": ["found becket"]})())
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no: asked.append((title, text)) or "yes")
    out = ds.ard_seller_watch()
    assert out.startswith("found becket") and "You said yes: your shop agreed and signed." in out
    title, text = asked[0]
    assert title == "becket's counter"  # the cast here is scenario A's, whose label() knows no Becket
    assert "becket asks to change your offer: warranty (days) 30 → 60. Your terms file allows this." in text, text
    assert text.endswith("If you say no, or don't answer, your shop signs a decline and your offer stands."), text
    out = ds.ard_counter_answer("Sparrow")
    assert "Sparrow Refurb agreed:" in out and "warranty (days) 60" in out
    assert ds._b_offers["sparrow"][1].kind == "agree"


def test_the_owners_no_declines_and_nothing_else_waits(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Sparrow")
    ds.ard_counter("Sparrow", warranty_days=60)
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": ["found becket"]})())
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: ds.NO_ANSWER)
    assert "declined the counter, signed; your offer stands" in ds.ard_seller_watch()
    again = ds.ard_seller_watch()  # the cursor: an activity line is shown once
    assert "No counter is waiting for your yes." in again and "found becket" not in again
    assert "declined your counter, signed" in ds.ard_counter_answer("Sparrow")


def test_accept_agrees_at_the_offer_as_it_stands(becket):
    ds.ard_ask_offer("Summit")
    out = ds.ard_accept("Summit")
    assert "Summit agreed:" in out and "price (msat) 1,500" in out
    assert "already agreed" in ds.ard_accept("Summit")


def test_the_claim_dialog_says_sherlock2s_words_with_the_records_numbers():
    c = {"deal_id": "deal-1", "buyer": "becket", "reads_pct": 70, "shipped_pct": 91, "floor_pct": 88, "days": 90}
    title, text = ds._claim_dialog(c)
    assert text == ("becket says the battery now reads 70%. You shipped it at 91% and agreed it would stay at 88% or "
                    "above for 90 days. Accept the claim? If you say yes, you sign that the warranty was not met, and "
                    "the adjudicator can rule against you on that.")


@pytest.mark.parametrize("counter", [False, True])
def test_the_owners_counter_dialog_says_sherlock2s_words(counter):
    # Sherlock2 on #1920 (Buzz 45cda9fa): each change from and to, what the file allows, the card line, what yes signs
    q = {"buyer": "becket", "asked": {"warranty_days": [30, 120], "battery_min_pct": [85, 90]}, "card": "",
         "counter_terms": counter, "terms": {"price_msat": 8490, "warranty_days": 90 if counter else 120,
                                             "battery_min_pct": 88 if counter else 90}}
    title, text = ds._owner_dialog(q)
    allows, yes = (("That is more than your terms file allows.", "your shop sends becket a signed counter at the most "
                    "your file allows: price (msat) 8,490; warranty (days) 90; battery at least (%) 88.") if counter else
                   ("Your terms file allows this.", "your shop signs an agreement with becket on these terms: price "
                    "(msat) 8,490; warranty (days) 120; battery at least (%) 90."))
    assert text == ("becket asks to change your offer: warranty (days) 30 → 120; battery at least (%) 85 → 90. "
                    f"{allows} Your shop has no History card from becket that it could check, so it treats becket as "
                    f"having no record. If you say yes, {yes} If you say no, or don't answer, your shop signs a decline "
                    "and your offer stands.")
    assert ds._owner_dialog({**q, "card": "bought 7, disputes lost 0"})[1].count(
        "becket's History card shows: bought 7, disputes lost 0.") == 1
