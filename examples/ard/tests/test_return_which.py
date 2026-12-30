"""A return with more than one bought item asks which one; it never picks (scenario B hand run of 2026-12-25, Run 16:
"Used. Return it." sent Marlowick Refurb's laptop back instead of the dock, and a sealed return cannot be undone)."""

from __future__ import annotations

import types

import pytest

import buyer
import buyer_b
import desktop_server as ds

DOCK = ("Brackwillow Desk Supply", "USB4 laptop dock", "deal-aaaaaaaa-1")
LAPTOP = ("Marlowick Refurb", "Used business laptop", "deal-bbbbbbbb-2")
DOCK_AGAIN = ("Brackwillow Desk Supply", "USB4 laptop dock", "deal-cccccccc-3")


@pytest.mark.parametrize("named,want", [
    ("The Brackwillow Desk Supply dock.", 0),
    ("the dock", 0),
    ("Brackwillow Desk Supply", 0),
    ("the laptop dock", 0),
    ("the laptop", 1),
    ("Marlowick Refurb's one", 1),
    ("deal bbbbbbbb", 1),
    ("", None),
    ("it", None),
    ("that one, please", None),
    ("the dock from Marlowick", None),  # seller and item disagree
    ("the dock or the laptop", None),
    ("not the laptop", None),
    ("don't send the laptop", None),
    ("Keep the laptop", None),
    ("dock, laptop", None),
    ("dock & laptop", None),
    ("dock/laptop", None),
    ("laptop / dock", None),
    ("dock laptop", None),
    ("- laptop\n- dock", None),
    ("the laptop-dock", 0),
    ("Used. Return the Brackwillow Desk Supply dock.", 0),
    ("the used business laptop", 1),
    ("the USB4 laptop", None),  # a word of the dock's title
    ("the USB4 one and the laptop", None),
    ("the business dock", None),
    ("the used one and the dock", None),
    ("the Brackwillow Desk Supply one and that dock", None),
    ("the USB4 dock", 0),
])
def test_which_return_picks_only_a_single_match(named, want):
    assert buyer_b.which_return([DOCK, LAPTOP], named) == want


def test_two_deals_that_read_the_same_are_told_apart_by_id_only():
    deals = [DOCK, DOCK_AGAIN]
    assert buyer_b.which_return(deals, "the Brackwillow Desk Supply dock") is None
    assert buyer_b.which_return(deals, "the dock cccccccc") == 1
    question = buyer_b.which_question(deals)
    assert "(deal aaaaaaaa)" in question and "(deal cccccccc)" in question


@pytest.mark.parametrize("named", ["the USB4 laptop", "the USB4 one and the laptop", "the business dock"])
def test_a_title_word_the_item_lacks_picks_nothing_with_two_of_one_title(named):
    assert buyer_b.which_return([DOCK, LAPTOP, DOCK_AGAIN], named) is None


def test_the_question_names_each_item_and_seller():
    assert buyer_b.which_question([DOCK, LAPTOP]) == (
        "Nothing was returned. Which one should go back: the USB4 laptop dock from Brackwillow Desk Supply, "
        "or the Used business laptop from Marlowick Refurb? Say which one")


@pytest.fixture
def two_paid(monkeypatch):
    sent = []
    deal = lambda seller, deal_id, product: types.SimpleNamespace(seller=seller, deal_id=deal_id, product=product, price_msat=1)
    s = types.SimpleNamespace(home=None, maya=types.SimpleNamespace(), deals=[
        deal("tallbrook", DOCK[2], "dock-usb4"), deal("sparrow", LAPTOP[2], "laptop-x1-used")])
    s.latest = lambda key: next((d for d in reversed(s.deals) if d.seller == key), None)
    returned: set[str] = set()
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "SELLERS", {"tallbrook": {"label": "Brackwillow Desk Supply", "product": "dock-usb4"},
                                        "sparrow": {"label": "Marlowick Refurb", "product": "laptop-x1-used"}})
    monkeypatch.setattr(buyer, "payee", lambda me, seller: {})
    monkeypatch.setattr(buyer_b, "_noted", lambda p, kind, deal_id: {"deal_id": deal_id} if deal_id in returned else None)
    monkeypatch.setattr(buyer_b, "return_item", lambda home, p, d, *a, **k: sent.append((d.deal_id, k["said"])))
    return s, sent, returned


def test_a_vague_return_asks_and_sends_nothing_however_often(two_paid):
    _, sent, _ = two_paid
    for item in ("", "it", "that one"):
        for seller in ("Marlowick Refurb", "Brackwillow Desk Supply"):  # whichever the agent guesses
            out = ds.ard_return_item(seller, "used", "Used. Return it.", item)
            assert out.startswith("REFUSED:") and "USB4" in out and "Marlowick Refurb" in out and "Which one" in out, out
    assert not sent


def test_naming_the_item_returns_that_deal(two_paid):
    _, sent, _ = two_paid
    out = ds.ard_return_item("Brackwillow Desk Supply", "used", "Used. Return it.", "The Brackwillow Desk Supply dock.")
    assert not out.startswith("REFUSED:"), out
    assert sent == [(DOCK[2], "Used. Return it.")]  # the condition words reach the record unchanged


def test_no_seller_named_asks_which_item(two_paid):
    _, sent, _ = two_paid
    out = ds.ard_return_item("", "used", "Used. Return it.")
    assert out.startswith("REFUSED:") and "Which one should go back" in out and "unknown seller" not in out, out
    assert not sent


def test_no_seller_named_returns_the_named_item(two_paid):
    _, sent, _ = two_paid
    out = ds.ard_return_item("", "used", "Used. Return it.", "The Brackwillow Desk Supply dock.")
    assert not out.startswith("REFUSED:"), out
    assert sent == [(DOCK[2], "Used. Return it.")]


def test_no_seller_named_returns_the_only_item(two_paid):
    s, sent, _ = two_paid
    del s.deals[1]
    out = ds.ard_return_item(" ", "used", "Used. Return it.")
    assert not out.startswith("REFUSED:"), out
    assert sent == [(DOCK[2], "Used. Return it.")]


def test_no_seller_named_and_nothing_bought(two_paid):
    s, sent, _ = two_paid
    s.deals.clear()
    out = ds.ard_return_item("", "used", "Used. Return it.")
    assert "No deal is paid in this window" in out, out
    assert not sent


def test_a_seller_argument_that_disagrees_with_the_named_item_is_asked_again(two_paid):
    _, sent, _ = two_paid
    assert ds.ard_return_item("Marlowick Refurb", "used", "Used. Return it.", "the dock").startswith("REFUSED:")
    assert not sent


def test_after_one_item_went_back_the_other_still_needs_its_name(two_paid):
    _, sent, returned = two_paid
    returned.add(DOCK[2])
    out = ds.ard_return_item("Marlowick Refurb", "used", "Used. Return it.")  # a repeated call must not take the laptop
    assert out.startswith("REFUSED:") and "USB4" not in out and "Used business laptop from Marlowick Refurb" in out, out
    assert not sent


def test_when_everything_went_back_there_is_no_question(two_paid):
    _, sent, returned = two_paid
    returned.update({DOCK[2], LAPTOP[2]})
    out = ds.ard_return_item("Brackwillow Desk Supply", "used", "Used. Return it.")
    assert out == "REFUSED: Nothing was returned. Every item bought here was already returned.", out
    assert not sent


def test_two_items_from_one_seller_are_told_apart(two_paid):
    s, sent, _ = two_paid
    s.deals[0].seller = "sparrow"  # Marlowick sold the dock first, then the laptop
    ds.ard_return_item("Marlowick Refurb", "used", "Used. Return it.", "the dock")
    assert sent == [(DOCK[2], "Used. Return it.")]  # the earlier deal, not the seller's latest


def test_the_only_item_bought_needs_no_name(two_paid):
    s, sent, _ = two_paid
    del s.deals[1]
    ds.ard_return_item("Brackwillow Desk Supply", "used", "Used. Return it.")
    assert sent == [(DOCK[2], "Used. Return it.")]
