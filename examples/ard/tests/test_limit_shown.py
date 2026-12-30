# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#331 (carrying #335): the buyer's first turn says the spending limit she set,
and the assessment shows that limit and whether each price fits it, or says none is set and names the pack's limits.
evidencebook-skills#361: that limit is the amount she confirmed when her agent proposed it, sealed with her answer in
her own records (u550); every tool reads the sealed one. The words are general: the non-demo tests use a buyer,
sellers and amounts outside the demo cast. No binary is run."""
from __future__ import annotations

import importlib.util
import json
import threading
import types
from pathlib import Path

import pytest

import limits
import buyer
import screens


def test_a_set_limit_is_shown_as_the_person_set_it():
    assert screens.limit_line(limits.Limits(2000, 3000), [10, 1000]) == (
        "Your spending limits: 2 sat for any one order; 3 sat in total over 7 days. Each payment is checked "
        "against them.")
    # the two limits are separate amounts, and one not set says so (#562)
    assert screens.limit_line(limits.Limits(per_order=2000), [10, 1000]) == (
        "Your spending limit: 2 sat for any one order. You haven't set a 7-day limit, so your total over 7 days isn't "
        "checked.")
    assert screens.limit_line(limits.Limits(weekly=3000), [10, 1000]) == (
        "Your spending limit: 3 sat in total over 7 days. You haven't set a per-order limit, so a single order isn't "
        "checked against a limit of yours.")


def test_no_limit_names_every_limit_of_the_pack_from_the_pack():
    assert screens.limit_line(limits.Limits(), [10000, 10, 1000]) == ("No spending limit is set yet, so only this pack's limits apply: "
                                                          "deals under 10 msat, 1,000 msat or 10,000 msat, depending on the "
                                                          "seller's history.")


@pytest.mark.parametrize("price,want", [
    (2999, " Within your limit of 3,000 msat for one order; your 7-day total is checked at payment."),
    (3000, " Within your limit of 3 sat for one order; your 7-day total is checked at payment."),  # over fails only
])
def test_each_price_is_read_against_the_limit_for_one_order(price, want):
    assert screens.within_limit(price, limits.Limits(3000, 5000)) == want
    assert screens.within_limit(price, limits.Limits()) == ""


@pytest.mark.parametrize("set_,price,want", [
    # Sherlock2's lines by which limits are set (#562): the line claims nothing the checker does not do
    (limits.Limits(2000, 3000), 1000, " Within your limit of 2 sat for one order; your 7-day total is checked at payment."),
    (limits.Limits(per_order=2000), 1000, " Within your limit of 2 sat for one order; your total over 7 days isn't checked."),
    (limits.Limits(weekly=3000), 1000, " No per-order limit of yours; your 7-day total is checked at payment."),
    (limits.Limits(weekly=3000), 9000, " No per-order limit of yours; your 7-day total is checked at payment."),
    (limits.Limits(), 1000, ""),
])
def test_the_assessment_line_by_which_limits_are_set(set_, price, want):
    assert screens.within_limit(price, set_) == want


def test_a_buyer_and_sellers_outside_the_demo_cast():
    """Any personal agent: the lines name no party and carry only the amounts they are given."""
    for line in (screens.limit_line(limits.Limits(750, 900), [5, 50, 500]), screens.limit_line(limits.Limits(), [5, 50, 500]),
                 screens.within_limit(600, limits.Limits(750, 900)), screens.within_limit(750, limits.Limits(750, 900))):
        assert not any(n in line for n in ("Maya", "Aldermoss", "Kestrelwick", "3,000", "badges"))
    assert "under 5 msat, 50 msat or 500 msat" in screens.limit_line(limits.Limits(), [500, 5, 50])


def test_the_pack_limits_come_from_the_pack():
    import desktop_server as ds
    import pack as packs
    p = packs.starting()
    assert ds._ceilings(p) == [p.ceiling_msat(t["id"]) for t in p.tiers()] and len(ds._ceilings(p)) == len(p.tiers())


class Book:
    """A buyer's own records, as limits.seal and limits.sealed use them (party.Party.note and notes)."""
    name = "rin"

    def __init__(self):
        self.records = []

    def note(self, record_type, statement, **kw):
        self.records.append({"type": record_type, "statement": statement})

    def notes(self, record_type=""):
        return [n for n in self.records if not record_type or n["type"] == record_type]

    def approve(self, deal_id, check, choice, said, shown=None):
        self.records.append({"type": "approval", "statement": {"choice": choice, "said": said}, "shown": shown})


def test_no_limit_until_the_person_confirms_one():
    book = Book()
    assert limits.sealed(book) == limits.Limits() and not limits.sealed(book)  # a proposal she has not answered sets nothing
    for bad in (0, -5, True, "4500", 45.0):
        with pytest.raises(limits.LimitError):
            limits.seal(book, bad, "Set your spending limit?\nAnswer: Set limit", limits.PER_ORDER)
    with pytest.raises(limits.LimitError):
        limits.seal(book, 4500, "  ", limits.WEEKLY)
    with pytest.raises(limits.LimitError):
        limits.seal(book, 4500, "Set it?\nAnswer: Set limit", "daily")
    assert book.records == []
    said = "Set your per-order limit to 4,500 msat?\nAnswer: Set limit"
    limits.seal(book, 4500, said, limits.PER_ORDER)
    assert limits.sealed(book) == limits.Limits(per_order=4500)  # the other limit is not set by it
    assert book.records[-1]["statement"] == {"period": "per_order", "limit_msat": 4500, "said": said}
    limits.seal(book, 6000, "Set your 7-day limit to 6,000 msat?\nAnswer: Set limit", limits.WEEKLY)
    assert limits.sealed(book) == limits.Limits(4500, 6000)
    limits.seal(book, 750, "Set your per-order limit to 750 msat?\nAnswer: Set limit", limits.PER_ORDER)
    assert limits.sealed(book) == limits.Limits(750, 6000)  # a later confirmed limit replaces its own period only


def test_a_book_from_before_the_two_limits_holds_one_figure_for_both():
    """#562: a record with no period is both limits at its figure; a period-specific record after it changes only its
    own; folded in the book's order."""
    book = Book()
    book.note(limits.LIMIT_SET, {"limit_msat": 3000, "said": "Set your spending limit to 3,000 msat?\nAnswer: Set limit"})
    assert limits.sealed(book) == limits.Limits(3000, 3000)
    limits.seal(book, 2000, "Set your per-order limit to 2,000 msat?\nAnswer: Set limit", limits.PER_ORDER)
    assert limits.sealed(book) == limits.Limits(2000, 3000)
    limits.seal(book, 5000, "Set your 7-day limit to 5,000 msat?\nAnswer: Set limit", limits.WEEKLY)
    assert limits.sealed(book) == limits.Limits(2000, 5000)
    # one figure given to seal with no period: both limits, two records with the same words
    other = Book()
    limits.seal(other, 1200, "Set it?\nAnswer: Set limit")
    assert limits.sealed(other) == limits.Limits(1200, 1200) and len(other.records) == 2


def _open_windows():
    spec = importlib.util.spec_from_file_location("open_windows", Path(__file__).resolve().parents[1] / "goose" /
                                                  "open-windows.py")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def test_the_buyers_first_turn_asks_for_her_limit_only_and_her_recipe_names_no_amount():
    ow = _open_windows()
    maya = ow.PARTIES["maya"]
    assert "ard_show_limit" in maya["prompt"] and "spending limit" in maya["prompt"] and "card" not in maya["prompt"].split(". Do not search")[0]
    assert "msat" not in maya["facts"]  # what she will pay, and so her limit, comes in her own words (#361)


def test_only_a_seller_that_can_be_paid_gets_the_limit_words(monkeypatch, capsys):
    """Claude's round 1: a LIMIT or NO seller pays nothing, so its line says nothing about the limit."""
    import desktop_server as ds
    import buyer
    import pack as packs
    s = type("S", (), {})()
    s.entries = [{"id": "kestrel", "name": "Seller One", "commitment": {"key_id": "k"}, "offer": {"price_msat": 1000}},
                 {"id": "alder", "name": "Seller Two", "commitment": {"key_id": "k"}, "offer": {"price_msat": 400}}]
    s.evidence = {e["id"]: buyer.Evidence(e["id"], card={"outcomes": {}}) for e in s.entries}
    s.assessed, s.picked, s.maya, s.pack = {}, {}, Book(), packs.starting()
    limits.seal(s.maya, 500, "Set your spending limit to 500 msat?\nAnswer: Set limit")
    verdicts = {1000: "LIMIT", 400: "GO"}
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "assess", lambda m, ev, key, price, p: type("A", (), {
        "verdict": verdicts[price], "tier": None, "price_msat": price, "reasons": [], "cap_msat": 10, "own": buyer.Own()})())
    monkeypatch.setattr(ds.screens, "decision_line", lambda a, ev, ceiling=None, limit=None, limits=None: f"{a.verdict}: line")
    out = ds.ard_assess()  # the tool returns what it printed
    one = next(line for line in out.splitlines() if "Seller One" in line)
    two = next(line for line in out.splitlines() if "Seller Two" in line)
    assert "limit" not in one.lower().replace("limit: line", "")
    assert two.endswith("GO: line. Within your limit of 500 msat for one order; your 7-day total is checked at payment.")


@pytest.mark.parametrize("verdict,price,set_,over", [
    ("GO", 1500, limits.Limits(per_order=1500), False),  # at the limit: within it, as within_limit says
    ("GO", 1501, limits.Limits(per_order=1500), True),
    ("GO", 2000, limits.Limits(per_order=1500, weekly=3000), True),
    ("GO", 2000, limits.Limits(weekly=3000), False),  # no per-order limit of hers
    ("GO", 2000, limits.Limits(), False),
    ("LIMIT", 2000, limits.Limits(per_order=1500), False),  # not the pack's GO: its own line speaks
    ("NO", 2000, limits.Limits(per_order=1500), False),
])
def test_a_go_over_her_per_order_limit_is_not_good_to_buy_1229(verdict, price, set_, over):
    a = types.SimpleNamespace(verdict=verdict, price_msat=price)
    line = screens.over_limit_line(a, set_)
    assert bool(line) is over
    if over:
        said, limit = screens.amounts(price, set_.per_order)
        assert line == (f"Needs your OK: this seller's history supports the order, but {said} is over your "
                        f"limit of {limit} for one order, so the order would wait for your OK at payment.")
        assert "Good to buy" not in line
    assert "Needs your OK" not in "".join(screens.VERDICT_WORDS.values())  # her limit, not a fourth verdict of the pack's


def test_ard_assess_says_needs_your_ok_for_a_go_over_her_limit_and_the_seller_stays_pickable_1229(monkeypatch):
    """Run 4 of the hand run: the assessment must not say "Good to buy" for the order the payment step holds; the sealed
    assessment is still GO, so ard_pick and the other-seller offer still allow it (the payment question is the gate)."""
    import desktop_server as ds
    import buyer
    import pack as packs
    s = type("S", (), {})()
    s.entries = [{"id": "kestrel", "name": "Seller One", "commitment": {"key_id": "k"}, "offer": {"price_msat": 1000}},
                 {"id": "alder", "name": "Seller Two", "commitment": {"key_id": "k"}, "offer": {"price_msat": 2000}}]
    s.evidence = {e["id"]: buyer.Evidence(e["id"], card={"outcomes": {}}) for e in s.entries}
    s.assessed, s.picked, s.maya, s.pack, s.deals = {}, {}, Book(), packs.starting(), []
    limits.seal(s.maya, 1500, "Set your spending limit to 1,500 msat?\nAnswer: Set limit", "per_order")
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "assess", lambda m, ev, key, price, p: type("A", (), {
        "verdict": "GO", "tier": None, "price_msat": price, "reasons": [], "cap_msat": None, "own": buyer.Own()})())
    out = ds.ard_assess()
    one = next(line for line in out.splitlines() if "Seller One" in line)
    two = next(line for line in out.splitlines() if "Seller Two" in line)
    assert "Good to buy" in one and "Needs your OK" not in one
    assert "Needs your OK" in two and "Good to buy" not in two
    assert ds.usable_other(s, "kestrel")  # Seller Two's sealed verdict is still GO: it can be picked
    assert "said good to buy or needs your ok" in " ".join(ds._PAY.lower().split())


def test_a_go_seller_with_an_open_dispute_gets_the_line_under_it(monkeypatch):
    """Codex on #443: through ard_assess itself, the open-disputes line follows a GO with open disputes on its card,
    and never a GO with none nor a seller that is not GO."""
    import desktop_server as ds
    import buyer
    import pack as packs
    open1 = {"outcomes": {}, "disputes": {"received": {
        "of": 1, "by_outcome": {"open": 1, "against": 0, "for": 0, "split": 0, "no_finding": 0, "withdrawn": 0, "of": 1},
        "by_forum": {"auto": 1, "network": 0, "rail": 0, "external": 0, "of": 1}}}}
    s = type("S", (), {})()
    s.entries = [{"id": "kestrel", "name": "Kestrelwick Badge Works", "commitment": {"key_id": "k"}, "offer": {"price_msat": 1000}},
                 {"id": "alder", "name": "Aldermoss Badge Works", "commitment": {"key_id": "k"}, "offer": {"price_msat": 2000}},
                 {"id": "third", "name": "Third Seller", "commitment": {"key_id": "k"}, "offer": {"price_msat": 3000}}]
    cards = {"kestrel": open1, "alder": {"outcomes": {}}, "third": open1}
    s.evidence = {e["id"]: buyer.Evidence(e["id"], card=cards[e["id"]]) for e in s.entries}
    s.assessed, s.picked, s.maya, s.pack, s.deals = {}, {}, Book(), packs.starting(), []
    verdicts = {1000: "GO", 2000: "GO", 3000: "LIMIT"}
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(buyer, "assess", lambda m, ev, key, price, p: type("A", (), {
        "verdict": verdicts[price], "tier": None, "price_msat": price, "reasons": [], "cap_msat": 10, "own": buyer.Own()})())
    monkeypatch.setattr(ds.screens, "decision_line", lambda a, ev, ceiling=None, limit=None, limits=None: f"{a.verdict}: line")
    out = ds.ard_assess()
    assert "Kestrelwick Badge Works's card says: Disputes received from other parties, across all counted deals: 1 (1 still open)." in out
    lines = out.splitlines()
    k = next(i for i, line in enumerate(lines) if line.strip().startswith("Kestrelwick Badge Works ") and "GO: line" in line)
    assert lines[k + 1].strip().startswith("Kestrelwick Badge Works's card says: Disputes received")
    assert "Aldermoss Badge Works has" not in out and "Third Seller has" not in out


@pytest.mark.parametrize("limit,want", [(limits.Limits(2000, 4500), "Your spending limits: 2,000 msat for any one order; 4,500 msat in total over 7 days"),
                                        (limits.Limits(per_order=2000), "Your spending limit: 2 sat for any one order. You haven't set a 7-day limit"),
                                        (limits.Limits(), "No spending limit is set yet, so only this pack's limits apply")])
def test_the_limit_tool_says_her_limit_and_opens_no_page(monkeypatch, limit, want):
    """The buyer's first turn (#1011): the limit alone, from the sealed record, for a buyer outside the demo cast."""
    import desktop_server as ds
    import pack as packs
    import pages
    s = type("S", (), {"deals": [], "pack": packs.starting()})()
    s.maya = rin = Book()
    for period in limits.PERIODS:
        if limit.get(period) is not None:
            limits.seal(rin, limit.get(period), f"Set your {period} limit to {limit.get(period):,} msat?\nAnswer: Set limit", period)
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(pages, "open_page", lambda path: pytest.fail("the limit tool opens no page"))
    out = ds.ard_show_limit()
    assert want in out and len(out.splitlines()) == 1 and "History card" not in out and "REFUSED" not in out, out


def test_the_limit_the_person_confirms_drives_her_card_assessment_and_held_order_question(monkeypatch):
    """evidencebook-skills#361: step 2's amount, proposed in chat and confirmed by her click in the limit dialog, is the
    one her card, the assessment, the payment check, her sealed intent and the held-order question use. A buyer,
    sellers, an ask and an amount outside the demo cast (4,500 msat, not 3,000), so nothing in code supplies them."""
    import threading
    import types

    import buyer
    import desktop_server as ds
    import pack as packs

    rin = Book()
    s = types.SimpleNamespace(maya=rin, pack=packs.starting(), log=[], deals=[], declined={}, picked={},
                              ask="", home=None, pay_lock=threading.Lock(),
                              entries=[{"id": "alder", "name": "Seller Two", "commitment": {"key_id": "k"},
                                        "offer": {"price_msat": 5000}}])
    s.evidence = {"alder": buyer.Evidence("alder", card={"outcomes": {}})}
    s.assessed, s.keys = {}, {"alder": "k"}
    s.adjudicator = types.SimpleNamespace(named=lambda: {})
    s.rail = types.SimpleNamespace(SEALED="simulated", checked_invoice=lambda msat: types.SimpleNamespace(payment_hash="h"))
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_session", None)
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "_window_running", lambda e: True)  # the sellers' windows are open
    a = types.SimpleNamespace(verdict="GO", tier=None, price_msat=5000, reasons=[], cap_msat=None, own=buyer.Own())
    monkeypatch.setattr(buyer, "assess", lambda *args: a)
    monkeypatch.setattr(ds.screens, "decision_line", lambda a, ev, ceiling=None, limit=None, limits=None: "GO: line")
    import re
    assert not re.search(r"\d{2,}|\d\s*msat", ds.ard_set_limit.__doc__)  # the tool's words carry no amount (#331); "7 days" is a period

    # her ask, in her own words, and the amount proposed in chat but not yet confirmed: no limit
    monkeypatch.setattr(ds.ard, "lookup", lambda *args: s.entries)
    monkeypatch.setattr(buyer, "record_search", lambda *args: None)
    # #572: with no amount passed, the search only says no limit is set (no question text in the tool result)
    found = ds.ard_find_sellers("Rin here: 30 lanyards by Monday, under 4,500 msat.")
    assert found.endswith("\n\n" + ds.no_limit_yet(s)) and "ask Maya" not in found
    assert "so the default limits apply: deals under" in found and "pack" not in found.split("\n\n")[-1]  # Sherlock2
    # a new search clears the last search's evidence (#929): her cards are fetched for this one
    s.evidence = {"alder": buyer.Evidence("alder", card={"outcomes": {}})}
    unset = ds.ard_assess()
    assert "No spending limit is set yet" in unset and "Never add up" not in unset
    dialogs = []

    def answer(how):
        return lambda title, text, yes, no="Cancel": dialogs.append((title, text, yes)) or how
    for how, said in ((ds.NO, "You chose Cancel"), (ds.NO_ANSWER, "You didn't answer in time")):
        monkeypatch.setattr(ds, "dialog_answer", answer(how))
        out = ds.ard_set_limit(4500)  # an amount with no period is the per-order limit (#562)
        assert out.startswith(f"REFUSED: {said}, so no per-order limit was set") and not limits.sealed(rin)
    assert dialogs[-1] == ("Set your per-order limit", "Set your per-order limit to 4,500 msat? An order that costs more "
                           "waits for your OK.", "Set limit")
    assert ds.ard_set_limit(0).startswith("REFUSED: a spending limit is a whole number")
    assert ds.ard_set_limit().startswith("REFUSED: pass the amount the person named")

    # #572: with an amount passed and no limit set, the search opens the Set limit dialog itself; a no keeps the search
    # and is a line, not a refusal; the person's yes seals it
    dialogs.clear()
    for how, said in ((ds.NO, "You chose Cancel"), (ds.NO_ANSWER, "You didn't answer in time")):
        monkeypatch.setattr(ds, "dialog_answer", answer(how))
        out = ds.ard_find_sellers("Rin here: 30 lanyards by Monday, under 4,500 msat.", 4500)
        assert "found: Seller Two" in out and f"{said}, so no per-order limit was set. {ds.no_limit_yet(s)}" in out
        assert "REFUSED" not in out and not limits.sealed(rin)
    assert [d[0] for d in dialogs] == ["Set your per-order limit"] * 2
    assert ds.ard_find_sellers("x", 0).startswith("REFUSED: a spending limit is a whole number")
    # another step holds the lock (a payment, or an unanswered dialog): no question queues behind it (Codex, #572)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a, **k: pytest.fail("asked while another step waits"))
    monkeypatch.setattr(ds, "LIMIT_LOCK_WAIT_S", 0.1)
    with s.pay_lock:
        out = ds.ard_find_sellers("Rin here: 30 lanyards by Monday, under 4,500 msat.", 4500)
        assert "Another step is still running or waiting for your answer, so no spending limit was asked." in out
        assert "REFUSED" not in out
        assert ds.ard_set_limit(4500).startswith("REFUSED: Another step is still running or waiting for your answer")
    # a short step (the delivery loop) that lets go within the wait does not cost the person the question
    import threading as _th
    monkeypatch.setattr(ds, "LIMIT_LOCK_WAIT_S", 5.0)
    s.pay_lock.acquire()
    _th.Timer(0.3, s.pay_lock.release).start()
    monkeypatch.setattr(ds, "dialog_answer", answer(ds.NO))
    assert "You chose Cancel, so no per-order limit was set" in ds.ard_find_sellers("Rin here: 30 lanyards by Monday, under 4,500 msat.", 4500)

    # her clicks: each limit sealed with the words she saw for it, and every tool reads them; never while a payment holds
    # the lock. Two amounts, two dialogs: her yes to the first and her no to the second set only the first (#562)
    sealing = limits.seal
    monkeypatch.setattr(limits, "seal", lambda *args: (s.pay_lock.locked() or pytest.fail("sealed outside the lock"))
                        and sealing(*args))
    dialogs.clear()
    replies = iter(["yes", ds.NO])
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no="Cancel":
                        dialogs.append((title, text, yes)) or next(replies))
    out = ds.ard_set_limit(4500, 4800)
    assert [d[0] for d in dialogs] == ["Set your per-order limit", "Set your 7-day limit"]
    assert dialogs[1][1] == ("Set your 7-day limit to 4,800 msat? An order that would take your 7-day total past it "
                             "waits for your OK.")
    assert out == ("You chose Cancel, so no 7-day limit was set.\n"
                   "Your spending limit: 4,500 msat for any one order. You haven't set a 7-day limit, so your total over 7 days "
                   "isn't checked.")
    assert limits.sealed(rin) == limits.Limits(per_order=4500)
    # the search proposes only a limit that is not set: the per-order one is never asked again, and never changed
    dialogs.clear()
    monkeypatch.setattr(ds, "dialog_answer", answer("yes"))
    out = ds.ard_find_sellers(s.ask, 9000, 4800)
    assert [d[0] for d in dialogs] == ["Set your 7-day limit"] and limits.sealed(rin) == limits.Limits(4500, 4800)
    assert out.endswith("Your spending limits: 4,500 msat for any one order; 4,800 msat in total over 7 days. Each payment "
                        "is checked against them.")
    # one yes sets one limit and nothing more (#413): said in the tool's description, never in its result (#642)
    for tool in (ds.ard_set_limit, ds.ard_find_sellers):  # both ask the limit dialog
        assert "wait for their next request" in " ".join(tool.__doc__.split())
    assert "wait for her next request" not in out
    assert ds.NO_LIMIT_TO_SET not in ds.ard_find_sellers(s.ask)  # set: no question again
    before = len(dialogs)
    ds.ard_find_sellers(s.ask, 9000, 9500)  # both are set: the search never asks again, and never changes them
    assert len(dialogs) == before and limits.sealed(rin) == limits.Limits(4500, 4800)
    # evidencebook-skills#589: a Cancel on a limit she already has changes nothing, and the line says which one stands
    for how, said in ((ds.NO, "You chose Cancel"), (ds.NO_ANSWER, "You didn't answer in time")):
        monkeypatch.setattr(ds, "dialog_answer", answer(how))
        out = ds.ard_set_limit(5000)  # per-order is set at 4,500: the one dialog is refused
        assert out.startswith(f"REFUSED: {said}, so your per-order limit stays at 4,500 msat") and "no per-order" not in out
        assert limits.sealed(rin) == limits.Limits(4500, 4800)
        out = ds.ard_set_limit(5000, 5200)  # both cancelled: each line names the figure that stands
        assert f"{said}, so your per-order limit stays at 4,500 msat" in out
        assert f"{said}, so your 7-day limit stays at 4,800 msat" in out and "was set" not in out
    assert limits.sealed(rin) == limits.Limits(4500, 4800)
    statements = [n["statement"] for n in rin.notes(limits.LIMIT_SET)]
    assert [(st["period"], st["limit_msat"]) for st in statements] == [("per_order", 4500), ("weekly", 4800)]
    assert statements[0]["said"].endswith("waits for your OK.\nAnswer: Set limit")
    assert "Set your 7-day limit to 4,800 msat?" in statements[1]["said"]
    s.evidence = {"alder": buyer.Evidence("alder", card={"outcomes": {}})}  # the last search's were cleared (#929)
    assessed = ds.ard_assess()
    assert "Your spending limits: 4,500 msat for any one order; 4,800 msat" in assessed
    # the 7-day total is the payment check's to say (#415's hand run): the instruction is in the tool's description, and
    # no line of its result is an instruction for the agent that it would repeat to the person (#642)
    assert "Never add up" not in assessed and "yourself" not in assessed
    assert "Never add up prices or payments against the limit yourself" in ds.ard_assess.__doc__
    assert assessed.splitlines()[-1].endswith("Needs your OK: this seller's history supports the order, but 5,000 msat is over "
                                              "your limit of 4,500 msat for one order, so the order would wait for your OK at "
                                              "payment.")  # not "Good to buy" for an order the payment step holds (action-state-group/evidencebook#1843)

    # the payment: the Everyday Rules pinned with both, her intent sealed with the per-order one and her own ask
    pinned, intents = [], []
    monkeypatch.setattr(buyer.limits, "pin", lambda maya, limit: pinned.append(limit))
    monkeypatch.setattr(buyer.limits, "unpin", lambda maya: pytest.fail("a confirmed limit is never unpinned"))

    def draft(maya, seller, key, chosen, adjudicator, rail="lightning", me="maya", limit=None, request="", picked=""):
        intents.append((limit, request))
        return buyer.Deal("deal-0123456789abcdef", seller, key, chosen.price_msat, "o", rail, me)
    monkeypatch.setattr(buyer, "draft_deal", draft)
    monkeypatch.setattr(buyer, "cancel_draft", lambda *args, **k: None)
    # as capsulectl's deal check prints them: capsule-engine's disposition (#347) and capsulectl's words (evidencebook#1241)
    order = {"id": "r05-spending-limits#per_purchase", "check": "caps/5.1.0", "verdict": "fail", "disposition": "ask",
             "limit": 4500, "value": 5000, "words": "over your 4,500 msat per-order limit"}
    week = {"id": "r05-spending-limits#7d", "check": "caps/5.1.0", "verdict": "fail", "disposition": "ask", "limit": 4800,
            "value": 5000, "words": "over your 4,800 msat 7-day limit: 5,000 msat in 7 days with this order"}
    monkeypatch.setattr(buyer, "check_payment", lambda *args: {
        "check_id": "c", "verdict": "pause", "proceed": False,
        "rules": {"status": "evaluated", "verdict": "escalate", "findings": [order, week]}})
    s.assessed, s.picked = {"alder": a}, {"alder": ""}
    monkeypatch.setattr(ds, "dialog_answer", answer("no"))
    out = ds.ard_pay("alder")
    assert pinned == [limits.Limits(4500, 4800)] and intents == [(4500, "Rin here: 30 lanyards by Monday, under 4,500 msat.")]
    title, text, _ = dialogs[-1]
    assert title == "The Everyday Rules held this order for your OK"
    assert "Over your 4,500 msat per-order limit" in text
    assert "Over your 4,800 msat 7-day limit: 5,000 msat in 7 days with this order" in text  # each with its own figure
    assert "nothing was paid" in out and rin.notes("approval")[-1]["statement"]["choice"] == "hold"


def test_a_scripted_payment_reads_the_confirmed_limit_too(monkeypatch):
    """Codex's plan review: every entry to a payment reads the limit she confirmed, not only the window's tool."""
    import buyer
    book = Book()
    limits.seal(book, 750, "Set your spending limit to 750 msat?\nAnswer: Set limit")
    pinned = []
    monkeypatch.setattr(buyer.limits, "pin", lambda maya, limit: pinned.append(limit) or pytest.fail("stop here"))
    with pytest.raises(BaseException):
        buyer.open_and_pay(None, book, "alder", "k", None, {}, None, "Pay?", lambda q: "no", print, simulated=True)
    assert pinned == [limits.Limits(750, 750)]


def _held_pay(monkeypatch, how, hold=True, approved=False, other="GO"):
    """ard_pay on an order the Everyday Rules hold, its question answered ``how``: the over-limit run of the RUNBOOK's
    spending-limit section (three reasons), as Steven's hand run of 2026-11-26 reached it. With ``hold=False``, the same
    order's plain payment question, no rule holding it. ``ds.session().asked`` lists every dialog opened. ``other``: the other seller's assessed verdict, or None when it was
    not assessed (#926)."""
    import threading
    import types

    import buyer
    import desktop_server as ds

    held = limits.Held(reasons=["over your 2,000 msat 7-day limit: 3,000 msat in 7 days with this order",
                                "no earlier payment to this merchant from this profile",
                                "the payment is not refundable"], limits={"weekly": (2000, 3000)})
    s = types.SimpleNamespace(maya=types.SimpleNamespace(notes=lambda kind: []), home=None, keys={"alder": "k"}, adjudicator=types.SimpleNamespace(named=dict),
                              rail=None, ask="", picked={"alder": ""}, pay_lock=threading.Lock(), log=[],
                              assessed={"alder": types.SimpleNamespace(price_msat=2000), **({"kestrel": types.SimpleNamespace(
                                  price_msat=1000, verdict=other)} if other else {})}, asked=[])
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_session", None)
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: s.asked.append(a[0]) or how)

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        if hold:
            ask(buyer.Question(screens.HELD_TITLE, "text", "Buy anyway", "Don't buy", held))
        else:
            ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel"))
        if approved:  # the person approved: the deal is made and paid; its delivery is then refused, which ends the call early
            return (types.SimpleNamespace(seller="alder"), types.SimpleNamespace(invoice_msat=2000, status="paid", fee_msat=0))
        return None

    def await_delivery(*a):
        raise ds.pt.Refused("no delivery in this test")
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    monkeypatch.setattr(buyer, "await_delivery", await_delivery)
    s.deals = []
    return ds.ard_pay("alder"), held


def test_buy_anyway_on_a_held_order_has_maya_tell_every_reason_too(monkeypatch):
    """#591: the skill asks for the reasons after an approval as well, and the approved answer carried them only inside one
    sentence, so the agent left them out: the answer now has the reason lines, in order, each on its own line."""
    import desktop_server as ds

    out, held = _held_pay(monkeypatch, "yes", approved=True)
    assert screens.rules_approved(held.over_limit) in out
    assert "\n".join([ds.HELD_REASONS] + screens.reason_lines(held.reasons)) in out
    assert "REFUSED" not in out and "Tell the person" not in out  # no line for the agent in the result (#1146)
    assert "when she approved a held order" in ds._PAY.lower()


@pytest.mark.parametrize("how", ["no", "no_answer", "not_shown"])
def test_a_held_order_not_approved_shows_each_reason_once(monkeypatch, how):
    """#1081: the result showed every reason twice, inside the hold's sentence and again one per line. Don't buy, no
    reply and a question that could not be shown all list each reason once, as its own line, then the closing sentence."""
    import desktop_server as ds

    out, held = _held_pay(monkeypatch, getattr(ds, how.upper()))
    assert len(held.reasons) == 3
    for reason in held.reasons:
        assert out.lower().count(reason.lower()) == 1, (reason, out)
    assert "; " not in out.split(ds.HELD_REASONS)[0]  # no inline list in the hold's sentence
    assert "\n".join(screens.reason_lines(held.reasons)) in out and out.rstrip().endswith("again, or choose the other seller.")


def test_dont_buy_on_a_held_order_tells_maya_the_holds_own_sentence(monkeypatch):
    """evidencebook-skills#412: Don't buy on an order over the limit reached Maya as "this step was refused (the reason
    is in agent.log)", since the refusal ran past the raw-output guard's 400 characters (#327). She
    reads the hold's own sentence whole: the rule and that nothing was paid; then every reason with the limit, once, one per
    line (#1081); then what to offer next, never a limit change (#414)."""
    import desktop_server as ds

    out, held = _held_pay(monkeypatch, ds.NO)
    assert "agent.log" not in out
    # #932: her own Don't buy is an answer, not a refusal: the reply starts with the hold's sentence, no status word
    assert out.startswith(screens.HELD_NOT_APPROVED + " You chose Don't buy, so nothing was "
                          "sent to Aldermoss Badge Works.\n" + ds.HELD_REASONS) and "REFUSED" not in out  # one period after "Co." (the hand run of #415)
    assert "over your 2,000 msat 7-day limit: 3,000 msat in 7 days with this order" in out.lower()  # on its own line, capitalised
    # #591: the refusal has Maya say each reason on its own line, as the dialog listed it, then the sentence on its own line
    lines = "\n".join([ds.HELD_REASONS] + screens.reason_lines(held.reasons))
    assert ("\n" + lines + "\nSay if you want to order from Aldermoss Badge Works again, or choose the other seller.") in out
    assert len(held.reasons) == 3 and "No earlier payment to this merchant from this profile" in lines
    assert "in one statement" not in out  # the old instruction made the agent leave the reasons out
    assert "Nothing was paid." not in out  # the hold's own sentence says it: not twice (Sherlock2 on #590)
    assert "Want me to order again" not in out and "Ask Maya" not in out
    # #642: what the agent does is ard_pay's description; the result carries no instruction it would repeat to Maya
    for instruction in ("Never offer to change her spending limit", "call ard_pay again", "Do not retry", "Tell the person"):
        assert instruction not in out
        assert instruction.lower() in ds._PAY.lower()

    # her ask for the order again, then the payment again: the dialog opens at once, with no question in chat first (#584:
    # the dialog is the one confirmation; before it the next call refused and had the agent ask her)
    again = ds.ard_pay("alder")
    assert ds.session().asked == [screens.HELD_TITLE, screens.HELD_TITLE]
    assert again.startswith(screens.HELD_NOT_APPROVED) and "REFUSED" not in again


def test_a_declined_payment_no_rule_held_is_told_as_a_statement_and_the_next_call_opens_the_dialog(monkeypatch):
    """#584: no declined guard before the dialog. After Cancel the agent says nothing was paid and may be asked again;
    the next call opens the one dialog at once, and no refusal hands the agent a question to put to her first."""
    import desktop_server as ds

    out, _ = _held_pay(monkeypatch, ds.NO, hold=False)
    assert "agent.log" not in out and 'Say if you want to order from Aldermoss Badge Works again, or choose the other seller.' in out
    assert "\nNothing was paid. Say if" in out and "Tell the person" not in out  # no hold, no reasons to list
    assert "?" not in out and "confirm with her first" not in out
    again = ds.ard_pay("alder")
    assert ds.session().asked == ["Approve this payment", "Approve this payment"]
    assert "did not approve the last payment" not in again and "opens no dialog" not in again


@pytest.mark.parametrize("hold", [True, False])
def test_an_unanswered_dialog_retries_through_the_dialog_not_a_chat_question(monkeypatch, hold):
    import desktop_server as ds

    out, _ = _held_pay(monkeypatch, ds.NO_ANSWER, hold=hold)
    assert "Say if you want to order from Aldermoss Badge Works again, or choose the other seller." in out
    assert ("Nothing was paid. Say if" in out) == (not hold)
    assert "call ard_pay again" not in out
    assert "confirm with her first" not in out and "Ask Maya" not in out
    assert "Never say she declined it." not in out and "never say she declined it" in ds._PAY.lower()


def test_a_held_order_nobody_answered_is_never_called_a_decline(monkeypatch):
    import desktop_server as ds

    out, held = _held_pay(monkeypatch, ds.NO_ANSWER)
    assert screens.HELD_NOT_APPROVED in out and "You didn't answer in time" in out
    assert out.startswith(screens.HELD_NOT_APPROVED) and "REFUSED" not in out  # #932: a timeout is no refusal either
    assert "\n".join(screens.reason_lines(held.reasons)) in out  # #591: the reasons too, none of it a decline
    assert "Never say she declined it." not in out and "order again" not in out


def test_only_dont_buy_and_a_timeout_on_a_held_order_drop_the_status_word(monkeypatch):
    """#932: ordinary Cancel, a question that could not be shown, and a real tool error keep the REFUSED: status."""
    import desktop_server as ds

    out, _ = _held_pay(monkeypatch, ds.NO, hold=False)  # ordinary Cancel
    assert out.startswith("REFUSED: You chose Cancel, so the order was not placed"), out
    out, held = _held_pay(monkeypatch, ds.NOT_SHOWN)  # a held order whose question never reached her
    assert out.startswith("REFUSED: " + screens.HELD_NOT_APPROVED + " The question could not be shown"), out
    out, _ = _held_pay(monkeypatch, ds.NO_ANSWER, hold=False)  # ordinary timeout, no hold
    assert out.startswith("REFUSED: no answer in time"), out
    # a real error (here the pick refusing an unknown seller) is still a refusal, and the agent's text is the same Said text
    assert ds.ard_pay("nobody").startswith("REFUSED: unknown seller")


def test_a_refusal_the_demo_writes_stays_whole_and_raw_output_still_does_not(tmp_path, monkeypatch):
    import desktop_server as ds

    monkeypatch.setenv("ARD_HOME", str(tmp_path))  # the raw refusals go to this home's agent.log, not a real demo's

    long = "The Everyday Rules held this order for your OK, and nothing was paid: " + "a reason; " * 60
    assert ds._refusal(ds.Said(long)) == long
    assert ds._refusal(RuntimeError(long)) == "this step was refused (the reason is in agent.log)"
    assert ds._refusal(RuntimeError('capsulectl: {"error": "x"}')).startswith("this step was refused")


def test_the_limit_tool_never_offers_a_limit_on_its_own():
    """#414: after Don't buy, Maya's agent offered to raise the limit. Its description says it changes only on the
    person's own ask."""
    import desktop_server as ds

    doc = " ".join(ds.ard_set_limit.__doc__.split())
    assert "Never propose a new or higher limit yourself, after a held order included" in doc


def test_a_second_limit_that_cannot_be_saved_still_says_what_stands(monkeypatch):
    """Codex's round 1 on #562: the per-order yes is sealed, the 7-day seal fails: the person is told which limit stands."""
    import threading
    import types

    import desktop_server as ds
    import pack as packs

    rin = Book()
    s = types.SimpleNamespace(maya=rin, pack=packs.starting(), pay_lock=threading.Lock())
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "gate_off", lambda: True)
    sealing = limits.seal

    def seal(maya, amount, said, period=None):
        if period == "weekly":
            raise OSError("disk full")
        sealing(maya, amount, said, period)
    monkeypatch.setattr(limits, "seal", seal)
    out = ds.ard_set_limit(2000, 3000)
    assert out.startswith("REFUSED: your answer for the 7-day limit could not be saved, so it was not set. Your spending "
                          "limit: 2 sat for any one order.")
    assert limits.sealed(rin) == limits.Limits(per_order=2000)  # the first yes stands, and the line says so


@pytest.mark.parametrize("hold", [True, False])
@pytest.mark.parametrize("how", ["NO", "NO_ANSWER"])
@pytest.mark.parametrize("other,offered", [("GO", True), ("NO", False), ("LIMIT", False), (None, False)])
def test_the_other_seller_is_offered_after_a_declined_payment_only_when_it_is_a_go(monkeypatch, other, offered, how, hold):
    """#926: after Don't buy, Cancel or no answer Maya offered the other seller even when its assessment was NO, a seller
    ard_pick refuses (only GO proceeds; an unassessed seller cannot be picked). Sherlock2's wording: GO keeps the
    sentence; NO, LIMIT or no assessment gives the plain one, naming no other seller."""
    import desktop_server as ds

    out, _ = _held_pay(monkeypatch, getattr(ds, how), hold=hold, other=other)
    again = "Say if you want to order from Aldermoss Badge Works again"
    assert (f"{again}, or choose the other seller." in out) == offered
    assert (f"{again}." in out) == (not offered)
    assert "other seller" not in out.replace(", or choose the other seller", "") or offered
    assert ("Nothing was paid. Say if" in out) == (not hold)


def test_the_timeout_text_offers_the_other_seller_only_after_a_go_assessment():
    import desktop_server as ds

    pay = " ".join(ds._PAY.split())
    assert ('say "The approval timed out, so nothing was paid. Say if you want to order from <the seller> again." and, only '
            'when the most recent ard_assess line for the other seller said Good to buy or Needs your OK, end it "again, or choose '
            'the other seller." instead') in pay
    # both ways out of the payment (the client's timeout, and the order's refusal): the same seller again is ard_pay, the
    # other seller is ard_pick first, since ard_pay refuses a seller with no pick
    assert pay.count("if she chooses the other seller, call ard_pick for it first") == 2
    assert "if she asks for the order, call ard_pay again" not in pay


class _Stop(Exception):
    """Raised by the stubbed send, so a test ends the payment right after the approval was sealed."""


def _hold_answered(monkeypatch, how, shows=False, held=True):
    """buyer.open_and_pay on an order the rules hold, the question answered ``how`` ("yes", "no" or None for no answer):
    the question it asks and the approval records it seals in the buyer's own book (#927)."""
    import types

    import buyer
    book, asked = Book(), []
    monkeypatch.setattr(buyer.limits, "sealed", lambda maya: limits.Limits(None, 1000) if held else limits.Limits())
    monkeypatch.setattr(buyer.limits, "pin", lambda *a: None)
    monkeypatch.setattr(buyer.limits, "unpin", lambda *a: None)
    monkeypatch.setattr(buyer, "draft_deal", lambda *a, **k: buyer.Deal("deal-0123456789abcdef", "alder", "k", 2000, "o", "x", "rin"))
    monkeypatch.setattr(buyer, "cancel_draft", lambda *a, **k: None)
    monkeypatch.setattr(buyer.feeds, "payment", lambda *a, **k: None)
    monkeypatch.setattr(buyer, "send_deal", lambda *a, **k: (_ for _ in ()).throw(_Stop()))
    ask_finding = {"id": "r05-spending-limits#7d", "check": "caps/5.1.0", "verdict": "fail", "disposition": "ask",
                   "limit": 1000, "value": 2000, "words": "over your 1,000 msat 7-day limit: 2,000 msat in 7 days with this order"}
    monkeypatch.setattr(buyer, "check_payment", lambda *a: {
        "check_id": "c", "verdict": "pause", "proceed": False, "card": "the card",
        "rules": {"status": "evaluated", "verdict": "escalate" if held else "pass", "findings": [ask_finding] if held else []}})
    rail = types.SimpleNamespace(SEALED="x", checked_invoice=lambda msat: types.SimpleNamespace(payment_hash="h"))

    def ask(q):
        asked.append(q)
        q.shown = shows
        return how
    try:
        buyer.open_and_pay(None, book, "alder", "k", types.SimpleNamespace(price_msat=2000), {}, rail, "Pay?", ask, print,
                           simulated=True, said=lambda w: w)
    except _Stop:
        pass
    return asked[0], book.notes("approval")


def test_a_held_orders_question_says_where_the_answer_is_kept_and_only_an_answer_is_kept(monkeypatch):
    """#927: the question said "Your answer is saved on the receipt." and Maya "will show on its receipt", but the receipt
    page shows no approval. The answer is sealed in her own records of the deal (Sherlock2's option A); with no answer
    nothing is sealed."""
    foot = "Your answer is saved in your own records of this deal."
    for how, choice, answer_word in (("yes", "proceed", "Buy anyway"), ("no", "hold", "Don't buy")):
        q, approvals = _hold_answered(monkeypatch, how)
        assert q.text.split("\n\nSaved with your answer:")[0].endswith(foot) and "receipt" not in q.text
        assert [a["statement"]["choice"] for a in approvals] == [choice]
        said = approvals[0]["statement"]["said"]
        assert foot in said and said.endswith(f"Answer: {answer_word}")  # the words sealed are the words she saw
    q, approvals = _hold_answered(monkeypatch, None)
    assert approvals == [] and "receipt" not in q.text  # no answer: no record, so no word says one is kept after it
    # after Buy anyway Maya says it too, and promises nothing of the page
    said = screens.rules_approved(over_limit=False)
    assert said == ("You approved this held order. Paying now. "
                    "Your approval is saved in your own records of this deal.") and "receipt" not in said


@pytest.mark.parametrize("held,yes,no", [(True, "Buy anyway", "Don't buy"), (False, "Pay", "Cancel")])
@pytest.mark.parametrize("how,choice", [("yes", "proceed"), ("no", "hold")])
def test_an_approval_takes_the_labels_of_the_buttons_that_were_shown(monkeypatch, held, yes, no, how, choice):
    """evidencebook#1569: the record states the buttons the person saw, not the card's own option labels."""
    q, approvals = _hold_answered(monkeypatch, how, shows=True, held=held)
    assert (q.yes, q.no) == (yes, no)
    assert [(a["statement"]["choice"], a["shown"]) for a in approvals] == [(choice, {"hold": no, "proceed": yes})]


def test_an_answer_given_without_showing_the_buttons_names_no_labels(monkeypatch):
    """A test callback, ARD_APPROVAL=none and --auto answer without showing a button: the record must not claim one."""
    _q, approvals = _hold_answered(monkeypatch, "yes")
    assert [a["shown"] for a in approvals] == [None]


@pytest.mark.parametrize("help_text,code,sealed", [(b"--shown-options string", 0, True), (b"--shown-card string", 0, False),
                                                    (b"--shown-options string", 1, False), (b"\xff --shown-options", 0, True),
                                                    (None, 0, False)])
def test_the_labels_go_only_to_a_capsulectl_that_takes_them(monkeypatch, tmp_path, help_text, code, sealed):
    """No release up to v0.1.11 has ``--shown-options``, and a flag it refuses would break the held payment."""
    import party as pt

    def run(cmd, **kw):
        if help_text is None:
            raise OSError("cannot run")
        assert not kw.get("text")  # undecodable help must not raise
        return types.SimpleNamespace(returncode=code, stdout=help_text, stderr=b"")
    monkeypatch.setattr(pt.subprocess, "run", run)
    p = pt.Party.__new__(pt.Party)
    ran = []
    p.ctl = types.SimpleNamespace(binary="capsulectl-deal")
    monkeypatch.setattr(p, "run", lambda *a: ran.append(a) or {}, raising=False)
    monkeypatch.setattr(p, "write", lambda name, text: str(tmp_path / name), raising=False)
    p.approve("deal-0123456789abcdef", {"check_id": "c", "card": "card"}, "proceed", "said", shown={"proceed": "Buy anyway"})
    assert ("--shown-options" in ran[0]) is sealed
    if sealed:
        assert json.loads(ran[0][ran[0].index("--shown-options") + 1]) == {"proceed": "Buy anyway"}


@pytest.mark.parametrize("how,off,shown", [("yes", False, True), ("no", False, True), ("no_answer", False, False),
                                            ("not_shown", False, False), ("yes", True, False)])
def test_the_window_marks_the_buttons_shown_only_when_a_dialog_was_answered(monkeypatch, how, off, shown):
    import buyer
    import desktop_server as ds

    asked = []

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        q = buyer.Question("Approve this payment", "text", "Pay", "Cancel")
        ask(q)
        asked.append(q.shown)
        return None
    s = types.SimpleNamespace(maya=types.SimpleNamespace(notes=lambda kind: []), home=None, keys={"alder": "k"}, adjudicator=types.SimpleNamespace(named=dict),
                              rail=None, ask="", picked={"alder": ""}, pay_lock=threading.Lock(), log=[],
                              assessed={"alder": types.SimpleNamespace(price_msat=2000)}, asked=[], deals=[])
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "_session", None)
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(ds, "gate_off", lambda: off)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: how)
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    ds.ard_pay("alder")
    assert asked == [shown]


@pytest.mark.parametrize("auto,shown", [(True, False), (False, True)])
def test_the_terminal_marks_the_buttons_shown_only_without_auto(monkeypatch, auto, shown):
    import buyer
    import demo

    monkeypatch.setattr("builtins.input", lambda *a: "y")
    q = buyer.Question("Approve this payment", "text", "Pay", "Cancel")
    assert demo.Script.answer(types.SimpleNamespace(auto=auto), q) == "yes"
    assert q.shown is shown


def test_every_amount_of_an_assessment_line_is_in_one_unit():
    """The pack's cap, the price and her limit share a line, so one unit (#1783): a price of 1,500 msat makes all msat."""
    assert screens.within_limit(1500, limits.Limits(10000, 20000), 100000).startswith(" Within your limit of 10,000 msat ")
    a = types.SimpleNamespace(verdict="GO", price_msat=1500)
    ev = buyer.Evidence("kestrel", card=None)
    assert screens.decision_line(a, ev, 100000, 10000) == "Good to buy: 1,500 msat is within this pack's limit for it (allows deals under 100,000 msat)"


def test_a_replaced_limit_keeps_the_purchases_unit(monkeypatch):
    """#1783: her limit of 1,500 msat replaced by 3,000 msat stays in msat, asked and then said: one unit, never back."""
    import types

    import desktop_server as ds
    import pack as packs

    rin = Book()
    limits.seal(rin, 1500, "Set your per-order limit to 1,500 msat?\nAnswer: Set limit", limits.PER_ORDER)
    s = types.SimpleNamespace(maya=rin, pay_lock=threading.Lock(), log=[], pack=packs.starting())
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    asked = []
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no="Cancel": asked.append(text) or "yes")
    out = ds.ard_set_limit(3000)
    assert asked[0].startswith("Set your per-order limit to 3,000 msat?"), asked
    assert "Your spending limit: 3,000 msat for any one order." in out, out


def test_a_kept_limit_sets_the_unit_of_the_next_question(monkeypatch):
    """#1783: she keeps 1,500 msat per order (No to 3,000), so the 7-day question for 6,000 msat is asked in msat."""
    import types

    import desktop_server as ds
    import pack as packs

    rin = Book()
    limits.seal(rin, 1500, "Set your per-order limit to 1,500 msat?\nAnswer: Set limit", limits.PER_ORDER)
    s = types.SimpleNamespace(maya=rin, pay_lock=threading.Lock(), log=[], pack=packs.starting())
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    asked, replies = [], iter([ds.NO, "yes"])
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no="Cancel": asked.append(text) or next(replies))
    ds.ard_set_limit(3000, 6000)
    assert asked[1].startswith("Set your 7-day limit to 6,000 msat?"), asked


def test_one_unit_holds_through_the_questions_and_the_offer_after_a_declined_limit(monkeypatch):
    """#1783, the tester's run: 1,500 and 3,000 msat named, both declined: the 7-day question and a later line of one
    amount (the offer sent) stay in msat."""
    import types

    import desktop_server as ds
    import pack as packs
    import party as pt

    rin = Book()
    s = types.SimpleNamespace(maya=rin, pay_lock=threading.Lock(), log=[], pack=packs.starting())
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    asked = []
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no="Cancel": asked.append(text) or ds.NO)
    ds.ard_set_limit(1500, 3000)
    assert asked[1].startswith("Set your 7-day limit to 3,000 msat?"), asked
    assert pt.money(1000) == "1,000 msat"


def test_a_standing_limit_and_the_sellers_prices_hold_the_unit(monkeypatch):
    """#1783: 2,000 msat stands, 1,500 is declined, the next question stays in msat; so do two prices with no limit."""
    import types

    import desktop_server as ds
    import pack as packs
    import party as pt

    rin = Book()
    limits.seal(rin, 2000, "Set your per-order limit to 2 sat?\nAnswer: Set limit", limits.PER_ORDER)
    s = types.SimpleNamespace(maya=rin, pay_lock=threading.Lock(), log=[], pack=packs.starting())
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    asked = []
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no="Cancel": asked.append(text) or ds.NO)
    ds.ard_set_limit(1500, 3000)
    assert asked[1].startswith("Set your 7-day limit to 3,000 msat?"), asked
    import feeds
    feeds._PURCHASE = ()
    feeds.count_in(1000, 1500)
    assert (pt.money(1000), pt.money(3000)) == ("1,000 msat", "3,000 msat")


def test_a_search_that_names_no_limit_keeps_the_unit_of_the_declined_ones(monkeypatch):
    """#1783, the Desktop run: 1,500 and 3,000 msat declined, then a new search with no limit named: its prices and the
    payment's stay in msat, though each price is a whole number of sats."""
    import types

    import desktop_server as ds
    import pack as packs

    rin = Book()
    s = types.SimpleNamespace(maya=rin, pack=packs.starting(), log=[], deals=[], declined={}, picked={}, ask="", home=None,
                              pay_lock=threading.Lock(), evidence={}, assessed={}, keys={},
                              entries=[{"id": "alder", "name": "Seller Two", "commitment": {"key_id": "k"},
                                        "offer": {"price_msat": 1000}}])
    monkeypatch.setattr(ds, "session", lambda: s)
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "_window_running", lambda e: True)
    monkeypatch.setattr(ds.ard, "lookup", lambda *args: s.entries)
    monkeypatch.setattr(buyer, "record_search", lambda *args: None)
    monkeypatch.setattr(ds, "dialog_answer", lambda title, text, yes, no="Cancel": ds.NO)
    ds.ard_set_limit(1500, 3000)
    out = ds.ard_find_sellers("Rin here: 30 lanyards by Monday.")
    assert "1,000 msat" in out and "1 sat" not in out, out
    assert screens.search_price(1000, limits.sealed(rin)) == "1,000 msat"


def test_a_band_quoted_beside_an_msat_limit_takes_msat():
    """Sherlock on #1783: the pack's band and the price, both whole sats, beside a limit that is not, read in msat."""
    a = types.SimpleNamespace(verdict="GO", price_msat=1000)
    ev = buyer.Evidence("kestrel", card=None)
    limit = limits.Limits(per_order=1500)
    assert screens.decision_line(a, ev, 10000, 1500, limit) == (
        "Good to buy: 1,000 msat is within this pack's limit for it (allows deals under 10,000 msat)")
    assert screens.within_limit(1000, limit, 10000).startswith(" Within your limit of 1,500 msat ")
