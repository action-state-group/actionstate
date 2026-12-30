# SPDX-License-Identifier: Apache-2.0
"""Scenario B's window tools (evidencebook#1818): Becket's ard_ask_offer, ard_counter, ard_counter_answer and ard_accept,
and the Marlowick owner's ard_owner_review, run against real :mod:`seller_b` sellers over the wire. The tools are called
as functions: the server registers them only under ``ARD_SCENARIO=b``."""
from __future__ import annotations

import html
import json
import threading
import types

import pytest

import buyer
import desktop_server as ds
import flow
import buyer_b
import wording
import pay as rails
from test_buyer_b import _limit, world  # noqa: F401  (world is a fixture)

LABELS = {"tallbrook": "Brackwillow Desk Supply", "sparrow": "Marlowick Refurb"}
_real_payee = buyer.payee  # before the fixture stands it in


pytestmark = pytest.mark.usefixtures("schedule_due")


def _assessed(price_msat: int, verdict: str = "GO"):
    return type("A", (), {"decision": flow.sample_buyer_decision(price_msat), "pack_digest": "c" * 64,
                          "price_msat": price_msat, "verdict": verdict})()


WORDS = "Please return it, I used it."

@pytest.fixture
def becket(world, monkeypatch):  # noqa: F811
    home, p, sellers = world
    _limit(p, 10_000)
    cast = {n: {"label": LABELS[n], "product": "dock-usb4" if n == "tallbrook" else "laptop-x1-used"} for n in sellers}
    monkeypatch.setattr(ds, "SELLERS", cast)
    monkeypatch.setattr(ds, "_watched", 0)
    for name in ("_b_offers", "_b_held", "_b_products", "_b_asked", "_b_words"):  # each test's own negotiations
        monkeypatch.setattr(ds, name, {})
    monkeypatch.setattr(ds, "_b_unconfirmed", set())
    monkeypatch.setattr(ds, "_b_paying", set())
    monkeypatch.setattr(ds, "_b_restored", {})
    monkeypatch.setattr(ds, "_b_last", {})
    s = type("S", (), {})()
    s.home, s.maya, s.ask = home, p, "a USB4 dock by Friday"
    s.keys = {n: x.p.key_id for n, x in sellers.items()}
    s.entries = [_entry(n, s.keys[n]) for n in sellers]
    s.assessed = {n: _assessed(1500 if n == "tallbrook" else 8490) for n in sellers}
    s.evidence, s.pack, s.reassessed = {n: f"ev-{n}" for n in sellers}, "pack", []

    def assess(maya, ev, key, price_msat, pack):  # the negotiated amount assessed again (Codex on #1920)
        s.reassessed.append((ev, price_msat))
        return _assessed(price_msat, s.verdicts.get(price_msat, "GO"))
    s.verdicts = {}
    monkeypatch.setattr(buyer, "assess", assess)
    s.rail = rails.FakeRail()
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "payee", lambda me, seller: {})
    return s, sellers


def test_ask_then_a_counter_the_seller_declines_keeps_the_offer_that_stands(becket):
    s, sellers = becket
    out = ds.ard_ask_offer("Brackwillow Desk Supply")
    assert "Brackwillow Desk Supply offers:" in out and "price 1,500 msat" in out and "sealed terms file" in out
    out = ds.ard_counter("Brackwillow Desk Supply", delivery_days=2)
    assert "Brackwillow Desk Supply declined your counter, signed. Its offer still stands:" in out


def test_a_counter_with_no_term_and_one_before_any_offer_send_nothing(becket):
    assert "Ask it for its offer first" in ds.ard_counter("Brackwillow Desk Supply", delivery_days=2)
    ds.ard_ask_offer("Brackwillow Desk Supply")
    assert "Say which term to change" in ds.ard_counter("Brackwillow Desk Supply")


def test_the_owners_yes_agrees_and_becket_confirms(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Marlowick")
    assert "asking its owner" in ds.ard_counter("Marlowick", warranty_days=60)
    asked = []
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": ["found becket"]})())
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no: asked.append((title, text)) or "yes")
    out = ds.ard_seller_watch()
    assert out.startswith("found becket") and "You said yes: your shop agreed and signed." in out
    title, text = asked[0]
    assert title == "becket's counter"  # the cast here is scenario A's, whose label() knows no Becket
    assert "becket asks to change your offer: warranty (days) 30 → 60. Your terms file allows this." in text, text
    assert text.endswith("If you say no, or don't answer, your shop signs a decline and your offer stands."), text
    out = ds.ard_counter_answer("Marlowick")
    assert "Marlowick Refurb agreed:" in out and "warranty (days) 60" in out
    assert ds._b_offers["sparrow"][1].kind == "agree"


def test_the_owners_no_declines_and_nothing_else_waits(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Marlowick")
    ds.ard_counter("Marlowick", warranty_days=60)
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": ["found becket"]})())
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: ds.NO_ANSWER)
    assert "declined the counter, signed; your offer stands" in ds.ard_seller_watch()
    monkeypatch.setattr(ds, "WATCH_S", 0.2)
    again = ds.ard_seller_watch()  # the cursor: an activity line is shown once
    assert again.strip() == ds.NOTHING_CHANGED
    assert "declined your counter, signed" in ds.ard_counter_answer("Marlowick")


def test_accept_agrees_at_the_offer_as_it_stands(becket):
    ds.ard_ask_offer("Brackwillow Desk Supply")
    out = ds.ard_accept("Brackwillow Desk Supply")
    assert "Brackwillow Desk Supply agreed:" in out and "price 1,500 msat" in out
    assert "already agreed" in ds.ard_accept("Brackwillow Desk Supply")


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
    allows, yes = (("That is more than your terms file allows.", "your shop sends becket a signed counter at the terms "
                    "your file sets for counters: price 8,490 msat; warranty (days) 90; battery at least (%) 88.") if counter else
                   ("Your terms file allows this.", "your shop signs an agreement with becket on these terms: price "
                    "8,490 msat; warranty (days) 120; battery at least (%) 90."))
    assert text == ("becket asks to change your offer: warranty (days) 30 → 120; battery at least (%) 85 → 90. "
                    f"{allows} Your shop has no History card from becket that it could check, so it treats becket as "
                    f"having no record. If you say yes, {yes} If you say no, or don't answer, your shop signs a decline "
                    "and your offer stands.")
    assert ds._owner_dialog({**q, "card": "as buyer 7, disputes lost 0"})[1].count(
        "becket's History card shows: as buyer 7, disputes lost 0. " + wording.DISPUTES_TAKEN_IN_ONLY) == 1


def test_a_sellers_answer_says_once_which_disputes_a_card_counts(monkeypatch, capsys):
    # #3792: once per block where the shop's lines count lost disputes, the agree record included; nothing without a count
    rows, standing = "as buyer 7, disputes lost 0", "7 deals as buyer on record, paid or not, no disputes lost"
    monkeypatch.setattr(ds, "SELLERS", {"tallbrook": {"label": "Brackwillow Desk Supply"}})
    for kind, why, n in (("offer", {"rows": rows}, 1), ("agree", {"rows": rows, "standing": standing}, 1),
                         ("agree", {"standing": "7 deals, 1 dispute lost"}, 1), ("offer", {"rows": "as buyer 7"}, 0),
                         ("offer", {"rows": 1}, 0)):
        ds._b_answer_lines("tallbrook", buyer_b.Answer(kind, "d", {}, why))
        assert capsys.readouterr().out.count(wording.DISPUTES_TAKEN_IN_ONLY) == n, (kind, why)


def test_the_watch_waits_for_the_next_event_and_shows_it_once(monkeypatch):
    # Sherlock2's long poll (#1819 §3): a call returns when a new line comes, not before, and at most WATCH_S later
    import threading
    import time as _time

    log = ["published"]
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": None, "log": log})())
    monkeypatch.setattr(ds, "_watched", 1)  # the window's first reply (ard_seller_activity) showed "published"
    monkeypatch.setattr(ds, "WATCH_EVERY_S", 0.05)
    threading.Timer(0.3, lambda: log.append("becket found my listing and asked for my offer.")).start()
    t0 = _time.monotonic()
    out = ds.ard_seller_watch()
    assert _time.monotonic() - t0 >= 0.25 and "becket found my listing" in out and "published" not in out
    monkeypatch.setattr(ds, "WATCH_S", 0.2)
    t0 = _time.monotonic()
    out = ds.ard_seller_watch()
    assert _time.monotonic() - t0 < 2 and out.strip() == ds.NOTHING_CHANGED


def test_a_watch_that_printed_an_event_never_also_says_nothing_changed(monkeypatch):
    """Another watch can move the shared cursor while this one prints: what it printed still counts as news (#3996)."""
    class Line(str):
        def __str__(self):
            monkeypatch.setattr(ds, "_watched", 99)  # the other call, mid-print
            return "becket found my listing"

    agent = type("Agent", (), {"b": None, "log": [Line("x")]})()
    monkeypatch.setattr(ds, "seller", lambda: agent)
    monkeypatch.setattr(ds, "_watched", 0)
    out = ds.ard_seller_watch()
    assert "becket found my listing" in out and ds.NOTHING_CHANGED not in out


def test_tallbrooks_owner_approves_its_terms_file_once_and_only_a_yes_seals_it(world, monkeypatch):  # noqa: F811
    # design note §3.3 step 3a: a file with auto_agree approves nothing until its owner's yes seals its digest; the
    # end-to-end run of #1818 found no step that asked, so Brackwillow Desk Supply never offered per-buyer terms or agreed on its own
    import authorize as az

    home, p, sellers = world
    tallbrook, sparrow = sellers["tallbrook"], sellers["sparrow"]
    monkeypatch.setattr(ds, "_approval_asked", False)
    asked = []
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no: asked.append((title, text, yes)) or ds.NO)
    sealed_before = az.sealed_digest(tallbrook.p, tallbrook.t)  # the world fixture seals it: start from a fresh party
    fresh = type("Agent", (), {"b": type("B", (), {"p": sparrow.p, "t": tallbrook.t})(), "log": []})()
    assert az.sealed_digest(sparrow.p, tallbrook.t) is None and sealed_before == tallbrook.t.digest
    ds._standing_approval(fresh)
    assert asked and asked[0][0] == "Your offer-terms file" and asked[0][2] == "Approve"
    assert az.sealed_digest(sparrow.p, tallbrook.t) is None  # a no seals nothing
    ds._standing_approval(fresh)
    assert len(asked) == 1  # asked once per window
    monkeypatch.setattr(ds, "_approval_asked", False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: "yes")
    ds._standing_approval(fresh)
    assert az.sealed_digest(sparrow.p, tallbrook.t) == tallbrook.t.digest
    no_auto = type("Agent", (), {"b": type("B", (), {"p": sparrow.p, "t": sparrow.t})(), "log": []})()
    monkeypatch.setattr(ds, "_approval_asked", False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: pytest.fail("a file with no auto_agree asks nothing"))
    ds._standing_approval(no_auto)


def test_a_seller_owners_question_falls_back_to_a_typed_reply(monkeypatch):
    # a seller's dialog that no form shows is asked by typed reply in scenario B, never read as the owner's no (#1818)
    monkeypatch.setattr(ds, "ROLE", "sparrow")
    monkeypatch.setattr(ds, "_B_SELLERS", ("tallbrook", "sparrow"))
    job = type("J", (), {"typed_window": False})()
    monkeypatch.setattr(ds._call, "job", job, raising=False)
    monkeypatch.setattr(ds, "_form_answer", lambda *a: ds.NOT_SHOWN)
    monkeypatch.setattr(ds, "_typed_answer", lambda *a: "yes")
    assert ds.dialog_answer("Becket's counter", "…", "Yes", "No") == "yes" and job.typed_window
    monkeypatch.setattr(ds, "_B_SELLERS", ())  # scenario A's sellers have no owner question: not shown stays not shown
    job.typed_window = False
    assert ds.dialog_answer("t", "…", "Yes", "No") == ds.NOT_SHOWN


def test_tallbrooks_approval_question_names_every_limit_its_file_sets():
    # Sherlock2 on #1920 (Buzz ec7aa63c): the question shows what a yes approves, each value read from the terms file
    import offer_terms as ot

    import seller_b

    t = ot.load(seller_b.TERMS_DIR / "tallbrook.md")
    title, text = ds._approval_dialog(t)
    assert title == "Your offer-terms file"
    assert ("It offers 30-day returns to a buyer on record with no disputes lost, and 14-day returns to any other "
            "buyer, and 14-day returns, refunded after inspecting the item, to a buyer whose card shows 2 or more used "
            "returns in the last 3 months (this applies to that buyer in place of the 30-day offer). It agrees to a counter on the USB4 laptop dock if delivery is 2 days or more, the price is 1,500 "
            "msat or more, and the buyer has 5 or more deals as buyer on record, paid or not, and no disputes lost. It answers up to 2 "
            "counters in one negotiation and declines anything else.") in text


def test_the_approval_question_names_the_files_own_return_days_not_a_fixed_30():
    import dataclasses

    import offer_terms as ot

    import seller_b

    t = ot.load(seller_b.TERMS_DIR / "tallbrook.md")
    t = dataclasses.replace(t, per_buyer={**t.per_buyer, "clean_record": {"return_days": 21}})
    _, text = ds._approval_dialog(t)
    assert "in place of the 21-day offer" in text and "30-day" not in text


def test_an_agreement_is_assessed_at_its_own_amount_and_only_a_go_agrees(becket):
    # Codex on #1920: the assessment of one listing is not the assessment of another item's price
    s, sellers = becket
    s.assessed["tallbrook"] = _assessed(900)  # an earlier assessment at another amount
    s.verdicts[1500] = "LIMIT"
    ds.ard_ask_offer("Brackwillow Desk Supply")
    out = ds.ard_accept("Brackwillow Desk Supply")
    assert s.reassessed == [("ev-tallbrook", 1500)]
    assert "do not say Good to buy for Brackwillow Desk Supply at 1,500 msat, so nothing was agreed" in out
    assert ds._b_offers["tallbrook"][1].kind == "offer"  # nothing agreed


def test_the_persons_own_words_for_another_item_are_what_its_deal_seals(becket, monkeypatch):
    s, sellers = becket
    sealed = []
    monkeypatch.setattr(ds.buyer_b, "Opening", lambda *a: sealed.append(a[1]) or (_ for _ in ()).throw(RuntimeError("x")))
    ds.ard_ask_offer("Marlowick", said="Ask it for its offer on the used laptop.")
    ds.ard_accept("Marlowick")
    ds.ard_ask_offer("Brackwillow Desk Supply")
    ds.ard_accept("Brackwillow Desk Supply")
    assert sealed == ["Ask it for its offer on the used laptop.", "a USB4 dock by Friday"]


def test_no_accept_while_the_sellers_owner_answers_a_counter(becket):
    ds.ard_ask_offer("Marlowick")
    assert "asking its owner" in ds.ard_counter("Marlowick", warranty_days=60)
    assert "still asking its owner about your counter. Check for its answer first. Nothing was agreed." in ds.ard_accept("Marlowick")


def test_a_pick_in_scenario_b_pays_the_agreed_deal(becket, monkeypatch):
    paid = []
    monkeypatch.setattr(ds, "SCENARIO", "b")
    monkeypatch.setattr(ds, "_pay_b", lambda s, key: paid.append(key))
    ds.ard_pick("Brackwillow Desk Supply")
    assert paid == ["tallbrook"]


def test_asking_about_another_item_than_the_listing_needs_the_persons_words(becket):
    out = ds.ard_ask_offer("Marlowick", "dock-usb4")  # the fixture lists Marlowick's laptop; the dock is another item
    assert "Pass the person's words that asked for this item as said. Nothing was sent." in out
    assert "sparrow" not in ds._b_offers


def test_no_payment_while_the_seller_does_not_hold_beckets_agreement(becket, monkeypatch):
    s, sellers = becket
    ds._b_offers["sparrow"] = ("t", ds.buyer_b.Answer("agree", "deal-x", {"price_msat": 8490}, {}, mine="d" * 64))
    monkeypatch.setattr(ds.link, "still_queued", lambda home, me, seller, deal_id, kind: (seller, deal_id, kind) ==
                        ("sparrow", "deal-x", "agree"))
    monkeypatch.setattr(ds, "SCENARIO", "b")
    out = ds.ard_pay("Marlowick")
    assert "Marlowick Refurb does not have your agreement yet, so nothing was paid." in out


def test_a_file_still_queued_for_a_seller_is_found_by_its_deal_and_kind(tmp_path, monkeypatch):
    # the real queue the payment check reads (link.still_queued), not a stand-in
    q = tmp_path / "sparrow"
    q.mkdir()
    (q / "00000000000000000001.deal-x.agree.json").write_text("{}")
    fake = type("L", (), {"flush": lambda self, seller, seconds: [], "_queue": lambda self, seller: q})()
    monkeypatch.setitem(ds.link.links, "becket", fake)
    assert ds.link.still_queued(tmp_path, "becket", "sparrow", "deal-x", "agree")
    assert not ds.link.still_queued(tmp_path, "becket", "sparrow", "deal-y", "agree")
    assert not ds.link.still_queued(tmp_path, "maya", "sparrow", "deal-x", "agree")  # the file transport: handed over


def test_no_second_counter_while_the_sellers_owner_answers_the_first(becket):
    ds.ard_ask_offer("Marlowick")
    assert "asking its owner" in ds.ard_counter("Marlowick", warranty_days=60)
    assert "still asking its owner about your counter. Check for its answer first. Nothing was sent." in ds.ard_counter("Marlowick", warranty_days=90)


def test_a_confirm_refused_now_is_made_later_once_the_limits_allow(becket, monkeypatch):
    # Sherlock2 on #1920 (Buzz fbfa0a47): Marlowick's agreement is kept, nothing pays it, and Becket confirms it later
    s, sellers = becket
    ds.ard_ask_offer("Marlowick")
    ds.ard_counter("Marlowick", warranty_days=60)
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": []})())
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: "yes")
    ds.ard_seller_watch()  # the owner says yes: Marlowick agrees to the counter
    real, refused = ds.buyer_b.confirm, ["refused"]

    def confirm(*a):
        if refused:
            refused.clear()
            raise ds.buyer_b.NotCovered("Marlowick Refurb agreed to your counter, but 8,490 msat is more than is left of "
                                        "your 7-day limit. You have not agreed, and nothing was paid.")
        return real(*a)
    monkeypatch.setattr(ds.buyer_b, "confirm", confirm)
    out = ds.ard_counter_answer("Marlowick")
    assert "You have not agreed, and nothing was paid." in out
    monkeypatch.setattr(ds, "SCENARIO", "b")
    assert "No deal with Marlowick Refurb is agreed yet. Nothing was paid." in ds.ard_pay("Marlowick")
    out = ds.ard_accept("Marlowick")  # his limits allow it now
    assert "sparrow" not in ds._b_unconfirmed and ds._b_offers["sparrow"][1].kind == "agree", out


def test_a_counter_the_rules_do_not_pass_says_the_seller_already_agreed(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Marlowick")
    ds.ard_counter("Marlowick", warranty_days=60)
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": []})())
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: "yes")
    ds.ard_seller_watch()
    s.assessed["sparrow"] = _assessed(1)
    s.verdicts[8490] = "LIMIT"
    out = ds.ard_counter_answer("Marlowick")
    assert ("Marlowick Refurb agreed to your counter, but the assessment rules do not say Good to buy at 8,490 msat. "
            "You have not agreed, and nothing was paid.") in out
    assert "sparrow" in ds._b_unconfirmed


def test_the_owner_answering_a_counter_already_closed_is_told_the_deal_stands_on_the_earlier_offer(monkeypatch):
    b = type("B", (), {"claims": lambda self: [], "owner_questions": lambda self: [{"counter": "c"}],
                       "owner_answer": lambda self, counter, yes: "closed"})()
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": b, "log": []})())
    monkeypatch.setattr(ds, "_watched", 0)
    monkeypatch.setattr(ds, "_standing_approval", lambda agent: None)
    monkeypatch.setattr(ds, "_owner_dialog", lambda q: ("t", "x"))
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: "yes")
    out = ds.ard_seller_watch()
    assert (f"{ds.label(ds.BUYER)} had already accepted your earlier offer, so this counter is closed and nothing was sent. "
            "The deal stands on that offer's terms.") in out


def test_a_payment_naming_no_seller_names_scenario_bs_sellers(monkeypatch):
    # Sherlock2's line for B (#1920); scenario A keeps "Aldermoss or Kestrelwick" (test_pick.py)
    monkeypatch.setattr(ds, "SCENARIO", "b")
    monkeypatch.setattr(ds, "SELLERS", {"tallbrook": {"label": "Brackwillow Desk Supply"}, "sparrow": {"label": "Marlowick Refurb"}})
    assert "Say which seller to pay, Brackwillow Desk Supply or Marlowick Refurb. Nothing was paid." in ds.ard_pay("")


def test_the_watch_says_a_ruling_entered_in_full_once(monkeypatch):
    # the hand run of #1920: a scenario B seller window watches until its owner types, so "What's new?" could not be
    # asked; the watch says the ruling as the activity does, once, when its line is new
    old, new = "deal-aaaaaaaa11", "deal-bbbbbbbb22"
    notes = [{"statement": {"deal_id": old, "stamped_at": ""}}, {"statement": {"deal_id": new, "stamped_at": "t"}}]
    party = type("P", (), {"notes": lambda self, kind: notes if kind == flow.RULING_ENTERED else []})()
    b = type("B", (), {"claims": lambda self: [], "owner_questions": lambda self: []})()
    log = [f"14:00:00 CST  {flow.RULING_ENTERED_LINE} aaaaaaaa entered in your records"]
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": b, "log": log, "party": party})())
    monkeypatch.setattr(ds, "_watched", 1)  # the old ruling was shown before
    monkeypatch.setattr(ds, "_standing_approval", lambda agent: None)
    said = []
    monkeypatch.setattr(ds, "_ruling_lines", lambda agent, deal_id, stamped_at, indent="": said.append((deal_id, stamped_at))
                        or print(f"ruling on deal {deal_id[5:13]}: The adjudicator ruled against you"))
    log.append(f"14:01:00 CST  {flow.RULING_ENTERED_LINE} bbbbbbbb entered in your records")
    out = ds.ard_seller_watch()
    assert said == [(new, "t")], said
    assert out.index("bbbbbbbb entered") < out.index("ruling on deal bbbbbbbb: The adjudicator ruled against you"), out
    monkeypatch.setattr(ds, "WATCH_S", 0.1)
    ds.ard_seller_watch()
    assert said == [(new, "t")]  # said once


def test_an_order_on_the_dollar_run_counts_against_the_7_day_limit(monkeypatch, tmp_path):
    """Sherlock on #2030 part 2: the order goes through the UCP checkout, and the person's 7-day limit still counts it."""
    import threading
    import types
    noted = []
    agreed = types.SimpleNamespace(code="AGREED-0", deal_id="deal-0123456789abcdef", terms={"price_msat": 8000, "warranty_days": 60})
    bought = types.SimpleNamespace(purchase=types.SimpleNamespace(total_cents=8000, order_id="order-1"), lines=("Ordered ...",))
    stub = types.SimpleNamespace(buy_agreed=lambda *a: bought)
    monkeypatch.setattr(ds, "_ucp", lambda: stub)
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    monkeypatch.setattr(ds, "_b_product", lambda key: "laptop-x1-used")
    s = types.SimpleNamespace(maya=types.SimpleNamespace(note=lambda *a: None), pay_lock=threading.Lock(), home=tmp_path, keys={"sparrow": "k"},
                              rail=types.SimpleNamespace(SEALED="simulated"), deals=[])
    monkeypatch.setattr(ds.az, "note_paid", lambda p, deal_id, cents: noted.append((deal_id, cents)))
    ds._pay_b_ucp(s, "sparrow", "Marlowick Refurb", agreed)
    assert noted == [("deal-0123456789abcdef", 8000)]



def test_becket_agrees_a_deal_then_opens_his_own_history_page_headed_with_becket(becket, monkeypatch, tmp_path):
    """The Scenario B hand run's last step, over the wire (evidencebook#1629): Becket asks for Brackwillow Desk Supply's offer, agrees to it,
    and asks for his own History card. The page was refused twice with a KeyError ('amount', then 'amount_is_floor') and was
    headed 'History · Maya'; it is now written, headed with Becket, and the agreed deal is a row with its own price."""
    import re
    import pages
    s, sellers = becket
    written = {}
    monkeypatch.setattr(ds, "ROLE", "becket")
    monkeypatch.setattr(ds, "BUYER", "becket")  # scenario B's cast (ARD_SCENARIO=b), which cast.py reads at import
    monkeypatch.setattr(ds, "label", lambda name: {"becket": "Becket"}.get(name, name))
    monkeypatch.setattr(pages, "write", lambda name, kind, text: (written.update(text=text, kind=kind), tmp_path / "p.html")[1])
    monkeypatch.setattr(pages, "open_page", lambda path: True)
    ds.ard_ask_offer("Brackwillow Desk Supply")
    assert "Both sides signed the agreement" in ds.ard_accept("Brackwillow Desk Supply")
    ds.ard_open_card_page()
    assert written["kind"] == "history"
    assert html.unescape(re.search(r"<title>(.*?)</title>", written["text"]).group(1)) == "History · Becket"
    assert "History · Maya" not in html.unescape(written["text"])
    data = json.loads(html.unescape(re.search(r'id="history-input"[^>]*>(.*?)</script>', written["text"], re.S).group(1)))
    assert data["holder"] == {"name": "Becket"}
    assert [m["amount"] for m in data["deals"].values() if "amount" in m] == [{"value": "1500", "assetCode": "BTC", "assetScale": 11}]


def test_a_second_purchase_on_the_same_assessment_is_refused_in_plain_words_before_anything_is_sent(becket):
    """A decision admits one deal (evidencebook#2589): the second purchase says what to ask next, never a command."""
    s, sellers = becket
    ds.ard_ask_offer("Brackwillow Desk Supply")
    assert "agreed" in ds.ard_accept("Brackwillow Desk Supply")
    ds.ard_ask_offer("Brackwillow Desk Supply")
    inbox = sorted(p.name for p in s.home.rglob("*") if p.is_file() and "outbox" in p.parts)
    out = ds.ard_accept("Brackwillow Desk Supply")
    assert "Ask me to assess the sellers again" in out, out
    assert "deal admit" not in out and "--" not in out, out
    assert ds._b_offers["tallbrook"][1].kind == "offer"  # nothing was agreed
    assert sorted(p.name for p in s.home.rglob("*") if p.is_file() and "outbox" in p.parts) == inbox
    s.assessed["tallbrook"] = _assessed(1500)  # assessed again, as asked
    assert "agreed" in ds.ard_accept("Brackwillow Desk Supply")


@pytest.mark.parametrize("assessed_at", [1500, 1400], ids=["agreed-at-the-assessed-price", "decided-at-another-price"])
def test_a_retry_of_the_same_deal_keeps_its_decision_and_goes_through(becket, monkeypatch, assessed_at):
    """The admit sealed and the agreement then failed: the retry is the same deal with the same decision, never a second
    one (a new nonce would conflict) and never refused as used (evidencebook#2589)."""
    s, sellers = becket
    s.assessed["tallbrook"] = _assessed(assessed_at)
    ds.ard_ask_offer("Brackwillow Desk Supply")
    real, failures = s.maya.agree, [flow.pt.Refused("the agreement did not finish")]
    monkeypatch.setattr(s.maya, "agree", lambda *a, **k: (_ for _ in ()).throw(failures.pop()) if failures else real(*a, **k))
    assert "the agreement did not finish" in ds.ard_accept("Brackwillow Desk Supply")
    decided = list(s.reassessed)
    assert "Brackwillow Desk Supply agreed:" in ds.ard_accept("Brackwillow Desk Supply")
    assert s.reassessed == decided  # not decided again


def test_a_used_assessment_after_the_seller_agreed_says_the_seller_agreed(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Marlowick")
    assert "asking its owner" in ds.ard_counter("Marlowick", warranty_days=60)
    s.maya.admitted["deal-other"] = s.assessed["sparrow"].decision  # an earlier purchase used it meanwhile
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": []})())
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: "yes")
    ds.ard_seller_watch()
    out = ds.ard_counter_answer("Marlowick")
    assert ("Marlowick Refurb agreed to your counter, but I already used my assessment of it for an earlier purchase. You have "
            "not agreed, and nothing was paid. Ask me to assess the sellers again.") in out, out


def test_a_counter_on_a_used_assessment_sends_nothing(becket):
    s, sellers = becket
    ds.ard_ask_offer("Brackwillow Desk Supply")
    s.maya.admitted["deal-other"] = s.assessed["tallbrook"].decision
    before = sorted(str(p) for p in s.home.rglob("*counter*"))
    assert "nothing was sent and nothing was paid" in ds.ard_counter("Brackwillow Desk Supply", delivery_days=2)
    assert sorted(str(p) for p in s.home.rglob("*counter*")) == before
    assert not ds._b_asked["tallbrook"]  # the refused counter leaves nothing asked: a later accept says no such term


def test_a_counter_over_the_limit_keeps_none_of_its_terms_as_asked(becket, monkeypatch):
    ds.ard_ask_offer("Brackwillow Desk Supply")

    def over(*a, **k):
        raise ds.buyer_b.NotCovered("The price is over your limit. Nothing was sent.")

    monkeypatch.setattr(ds.buyer_b, "counter", over)
    assert "over your limit" in ds.ard_counter("Brackwillow Desk Supply", price_msat=999999, delivery_days=2)
    assert not ds._b_asked["tallbrook"]


def test_the_owners_dialog_says_its_prices_in_one_unit():
    """8,490 msat is no whole sat, so the asked and the countered price are msat too (#1783)."""
    q = {"buyer": "becket", "asked": {"price_msat": (8490, 7000)}, "terms": {"price_msat": 8000}, "counter_terms": {"price_msat": 8000}, "card": ""}
    text = ds._owner_dialog(q)[1]
    assert "price 8,490 msat → 7,000 msat" in text and "price 8,000 msat." in text and " sat" not in text


def _paid_dock(s, monkeypatch, rail, payee):
    """Brackwillow Desk Supply's dock, agreed and paid with ``payee``, on the dollar run's UCP order or on the simulated rail."""
    monkeypatch.setattr(buyer, "payee", payee)
    s.deals, s.picked, s.pay_lock = [], {}, threading.Lock()
    s.latest = lambda key: next((d for d in reversed(s.deals) if d.seller_key == s.keys[key]), None)
    if rail == "ucp":
        monkeypatch.setenv("ARD_RAIL", "ucp")  # before the agreement: the seller issues its code on the dollar run only
        _limit(s.maya, 10_000)  # a limit is sealed in the run's currency
    ds.ard_ask_offer("Brackwillow Desk Supply")
    assert "Brackwillow Desk Supply agreed:" in ds.ard_accept("Brackwillow Desk Supply")
    if rail == "ucp":
        s.rail = types.SimpleNamespace(SEALED="simulated")
        got = types.SimpleNamespace(lines=["ordered"], purchase=types.SimpleNamespace(total_cents=1500, order_id="order-1"))
        monkeypatch.setattr(ds, "_ucp", lambda: types.SimpleNamespace(buy_agreed=lambda *a: got))
        monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
        ds._pay_b(s, "tallbrook")
    else:
        if rail == "lightning":  # the fake rail's own payment under Lightning's name, whose check is made differently
            s.rail = type("Lightning", (rails.FakeRail,), {"SEALED": "lightning"})()
        item = ds.seller_b.catalog()["tallbrook"]["dock-usb4"]["title"]
        _, agreed = ds._b_negotiation("tallbrook")
        deal = ds.buyer_b.agreed_deal("tallbrook", s.keys["tallbrook"], agreed, s.rail.SEALED, s.maya.name)
        assert ds.buyer_b.pay_agreed(s.home, s.maya, deal, item, "Brackwillow Desk Supply", s.rail, "Pay?", lambda q: "yes", simulated=True,
                                     payee=payee(ds.BUYER, "tallbrook")) is not None
        s.deals.append(deal)


def _website(me, seller):
    return {"domain": f"{seller}.yzhang.io", "profile_id": f"{seller}.yzhang.io"}


@pytest.mark.parametrize("payee", [_real_payee, _website], ids=["a plain name", "a website"])
@pytest.mark.parametrize("rail", ["ucp", "fake", "lightning"])
def test_a_used_return_on_a_paid_deal_runs_end_to_end(becket, monkeypatch, rail, payee):
    """Run 16 of RUNBOOK-B: the return is checked against the payee the deal was paid to, so it is not held as another shop's."""
    s, _ = becket
    _paid_dock(s, monkeypatch, rail, payee)
    out = ds.ard_return_item("Brackwillow Desk Supply", "used", WORDS)
    assert "return sent to the seller, as used" in out and "the seller recorded it received" in out, out


def test_a_return_to_a_different_payee_is_still_held_and_sends_nothing(becket, monkeypatch):
    s, _ = becket
    _paid_dock(s, monkeypatch, "fake", _website)
    monkeypatch.setattr(buyer, "payee", lambda me, seller: {"domain": "elsewhere.example", "profile_id": "elsewhere.example"})
    out = ds.ard_return_item("Brackwillow Desk Supply", "used", WORDS)
    assert out.startswith("REFUSED:") and "not one of the options the check offered: hold" in out, out
    assert "return sent" not in out and not s.maya.notes(ds.buyer_b.RETURN_SENT)


def _entry(seller, key_id):
    return {"id": seller, "commitment": {"key_id": key_id}, "offer": {"price_msat": 1500 if seller == "tallbrook" else 8490}}


def _new_window(s, monkeypatch, found=None):
    """A window that has searched nothing: its search, card read and assessment are stand-ins that record what was asked."""
    calls, keys = [], s.keys
    entries = [_entry(n, k) for n, k in keys.items() if found is None or n in found]
    s.entries, s.keys, s.assessed, s.evidence, s.ask, s.deals = [], {}, {}, {}, "", getattr(s, "deals", [])
    seen = type("Seen", (), {"entries": entries, "registry": "r", "keep": lambda self: None, "use": lambda self: None})()
    monkeypatch.setattr(ds.finder, "find", lambda *a: seen)
    monkeypatch.setattr(buyer, "record_search", lambda *a: None)
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)

    def commit(s, found, ask, use):
        calls.append(("search", ask))
        s.entries, s.ask, s.keys = found, ask, {e["id"]: e["commitment"]["key_id"] for e in found}
    monkeypatch.setattr(ds, "_commit_search", commit)
    monkeypatch.setattr(buyer, "gather", lambda home, maya, e, deals, **k: type("Ev", (), {"card": {"seller": e["id"]}})())
    return calls


def _reopen(s):
    """The buyer's window closed and opened again: the negotiations come back from the buyer's folder alone."""
    for kept in (ds._b_offers, ds._b_held, ds._b_products, ds._b_asked, ds._b_words, ds._b_unconfirmed, ds._b_restored, ds._b_last):
        kept.clear()
    ds._b_restore(s.maya)


def test_a_reopened_window_keeps_an_offer_and_a_counter_still_waiting(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Marlowick", said="Ask it for its offer on the used laptop.")
    before = dict(ds._b_offers)
    _reopen(s)
    assert ds._b_offers == before and ds._b_words["sparrow"] == "Ask it for its offer on the used laptop."
    assert "asking its owner" in ds.ard_counter("Marlowick", warranty_days=60)
    _reopen(s)
    assert ds._b_asked["sparrow"] == {"warranty_days": 60} and "sparrow" in ds._b_held
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": []})())
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: "yes")
    ds.ard_seller_watch()
    assert "Marlowick Refurb agreed:" in ds.ard_counter_answer("Marlowick")
    _reopen(s)
    assert ds._b_offers["sparrow"][1].kind == "agree" and "sparrow" not in ds._b_held


def test_a_reopened_window_searches_and_assesses_again_itself_and_never_offers_a_paid_deal_twice(becket, monkeypatch):
    s, _ = becket
    monkeypatch.setattr(ds, "SCENARIO", "b")
    s.pay_lock, s.deals = threading.Lock(), []
    ds.ard_ask_offer("Brackwillow Desk Supply")
    _reopen(s)
    calls = _new_window(s, monkeypatch)
    assert ds._b_words["tallbrook"] == "a USB4 dock by Friday"
    s.ask = "a laptop"  # a later search's ask never becomes this negotiation's
    assert "Brackwillow Desk Supply agreed:" in ds.ard_accept("Brackwillow Desk Supply")
    assert calls == [("search", "a USB4 dock by Friday")] and s.assessed["tallbrook"] is not None
    _reopen(s)
    monkeypatch.setattr(ds, "gate_off", lambda: True)

    def closed_mid_payment(*a, **k):
        a[7](type("Q", (), {"title": "t", "text": "x", "yes": "y", "no": "n"})())  # the person says yes
        raise RuntimeError("the window closed")
    monkeypatch.setattr(ds, "_assess_again", lambda *a: None)
    monkeypatch.setattr(ds.buyer_b, "pay_agreed", closed_mid_payment)
    assert "the window closed" in ds.ard_pay("Brackwillow Desk Supply")
    _reopen(s)
    assert "tallbrook" not in ds._b_offers  # it may be paid: nothing offers to pay it again


def test_nothing_is_paid_when_the_approved_deal_cannot_be_taken_out_of_the_file(becket, monkeypatch):
    s, _ = becket
    monkeypatch.setattr(ds, "SCENARIO", "b")
    s.pay_lock, s.deals = threading.Lock(), []
    ds.ard_ask_offer("Brackwillow Desk Supply")
    ds.ard_accept("Brackwillow Desk Supply")
    monkeypatch.setattr(ds, "gate_off", lambda: True)
    monkeypatch.setattr(ds, "_assess_again", lambda *a: None)
    monkeypatch.setattr(ds.buyer_b, "pay_agreed", lambda *a, **k: a[7](type("Q", (), {"title": "t", "text": "x", "yes": "y", "no": "n"})()))
    (s.maya.dir / ds._B_KEPT).unlink()
    (s.maya.dir / ds._B_KEPT).mkdir()
    assert "nothing was paid to Brackwillow Desk Supply" in ds.ard_pay("Brackwillow Desk Supply")
    assert "tallbrook" not in ds._b_paying
    s.deals = [type("Paid", (), {"deal_id": ds._b_offers["tallbrook"][1].deal_id})()]
    assert "You already paid the deal with Brackwillow Desk Supply." in ds.ard_pay("Brackwillow Desk Supply")


def test_a_reopened_window_confirms_a_counter_the_owner_accepted(becket, monkeypatch):
    s, sellers = becket
    ds.ard_ask_offer("Marlowick")
    ds.ard_counter("Marlowick", warranty_days=60)
    monkeypatch.setattr(ds, "seller", lambda: type("Agent", (), {"b": sellers["sparrow"], "log": []})())
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: "yes")
    ds.ard_seller_watch()
    _reopen(s)
    calls = _new_window(s, monkeypatch)
    out = ds.ard_counter_answer("Marlowick")
    assert "Marlowick Refurb agreed:" in out and "Both sides signed" in out and "not agreed" not in out
    assert [c[0] for c in calls] == ["search"] and ds._b_unconfirmed == set()


def test_a_card_that_cannot_be_read_asks_for_the_same_step_again(becket, monkeypatch):
    s, _ = becket
    ds.ard_ask_offer("Brackwillow Desk Supply")
    _reopen(s)
    _new_window(s, monkeypatch)
    monkeypatch.setattr(buyer, "gather", lambda *a, **k: type("Ev", (), {"card": None})())
    assert "Try that again." in ds.ard_accept("Brackwillow Desk Supply")
    assert "tallbrook" in ds._b_restored
    monkeypatch.setattr(buyer, "gather", lambda *a, **k: type("Ev", (), {"card": {"seller": "tallbrook"}})())
    assert "Brackwillow Desk Supply agreed:" in ds.ard_accept("Brackwillow Desk Supply")


def test_what_did_the_seller_answer_shows_the_offer_after_a_reopen(becket):
    s, _ = becket
    offered = ds.ard_ask_offer("Marlowick")
    _reopen(s)
    out = ds.ard_counter_answer("Marlowick")  # "What did Marlowick Refurb answer?" (#3971's hand run)
    assert out.splitlines()[0] == offered.splitlines()[0] and "Marlowick Refurb offers:" in out, out
    assert "No counter is waiting" not in out


def test_a_signed_decline_is_still_the_answer_after_a_reopen(becket):
    s, _ = becket
    ds.ard_ask_offer("Brackwillow Desk Supply")
    declined = ds.ard_counter("Brackwillow Desk Supply", delivery_days=2)
    _reopen(s)
    assert ds.ard_counter_answer("Brackwillow Desk Supply").splitlines()[0] == declined.splitlines()[0]


def test_a_search_redone_for_one_seller_does_not_lose_the_other(becket, monkeypatch):
    s, _ = becket
    ds.ard_ask_offer("Brackwillow Desk Supply")
    ds.ard_ask_offer("Marlowick")
    _reopen(s)
    calls = _new_window(s, monkeypatch)
    ds._b_resume(s, "tallbrook")
    s.assessed = {}  # what a new search does to every assessment
    ds._b_resume(s, "tallbrook")
    assert s.assessed["tallbrook"] is not None and len(calls) == 1


def test_a_seller_whose_window_is_closed_is_said_and_the_next_try_searches_again(becket, monkeypatch):
    s, _ = becket
    ds.ard_ask_offer("Brackwillow Desk Supply")
    _reopen(s)
    calls = _new_window(s, monkeypatch)
    monkeypatch.setattr(ds, "_window_running", lambda e, **k: e["id"] != "tallbrook")
    out = ds.ard_accept("Brackwillow Desk Supply")
    assert "Brackwillow Desk Supply's window is not running" in out and "find the sellers" not in out
    assert ds._b_offers["tallbrook"][1].kind == "offer" and "tallbrook" in ds._b_restored
    monkeypatch.setattr(ds, "_window_running", lambda *a, **k: True)
    assert "Brackwillow Desk Supply agreed:" in ds.ard_accept("Brackwillow Desk Supply") and len(calls) == 2


def test_an_unconfirmed_agreement_is_still_unconfirmed_after_a_reopen(becket):
    s, _ = becket
    ds._b_offers["sparrow"] = ("t", ds.buyer_b.Answer("agree", "deal-x", {"price_msat": 8490}, {}, mine="d" * 64))
    ds._b_unconfirmed.add("sparrow")
    ds._b_keep(s)
    _reopen(s)
    assert ds._b_unconfirmed == {"sparrow"} and ds._b_offers["sparrow"][1].mine == "d" * 64


def test_a_damaged_file_restores_nothing_and_a_failed_write_is_said(becket):
    s, _ = becket
    (s.maya.dir / ds._B_KEPT).write_text('{"sparrow": {"thread"')
    _reopen(s)
    assert ds._b_offers == {}

    (s.maya.dir / ds._B_KEPT).unlink()
    (s.maya.dir / ds._B_KEPT).mkdir()  # nothing can be written where the file goes
    out = ds.ard_ask_offer("Brackwillow Desk Supply")
    assert "could not be saved" in out and "Brackwillow Desk Supply offers:" in out


def test_a_search_made_while_an_offer_is_awaited_does_not_become_its_ask(becket, monkeypatch):
    s, _ = becket
    real = ds.buyer_b.ask_offer

    def meanwhile(*a, **k):
        s.ask = "a laptop"
        return real(*a, **k)
    monkeypatch.setattr(ds.buyer_b, "ask_offer", meanwhile)
    ds.ard_ask_offer("Brackwillow Desk Supply")
    assert ds._b_words["tallbrook"] == "a USB4 dock by Friday"


@pytest.mark.parametrize("failure", ["recording", "rail"])
def test_a_payment_that_may_have_gone_out_is_never_made_twice(becket, monkeypatch, failure):
    s, _ = becket
    monkeypatch.setattr(ds, "SCENARIO", "b")
    s.pay_lock, s.deals = threading.Lock(), []
    ds.ard_ask_offer("Brackwillow Desk Supply")
    ds.ard_accept("Brackwillow Desk Supply")
    monkeypatch.setattr(ds, "gate_off", lambda: True)
    monkeypatch.setattr(ds, "_assess_again", lambda *a: None)
    sent = []

    def pay_agreed(*a, **k):
        a[7](type("Q", (), {"title": "t", "text": "x", "yes": "y", "no": "n"})())  # the person says yes
        sent.append(1)
        raise ds.pay.PaymentFailed("no route") if failure == "rail" else RuntimeError("the book could not be written")
    monkeypatch.setattr(ds.buyer_b, "pay_agreed", pay_agreed)
    ds.ard_pay("Brackwillow Desk Supply")
    again = ds.ard_pay("Brackwillow Desk Supply")
    if failure == "rail":  # nothing moved: paying again is what they should be able to do
        assert len(sent) == 2 and "tallbrook" not in ds._b_paying
    else:
        assert len(sent) == 1 and "its outcome was not recorded, so nothing was paid again" in again
