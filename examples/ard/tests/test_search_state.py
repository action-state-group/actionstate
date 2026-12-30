# SPDX-License-Identifier: Apache-2.0
"""evidencebook-skills#929: a search's state (the sellers found, the ask, the pick, the assessments and the checked
cards) belongs to that search. A new search clears all of it together, so ard_pick refuses a seller the current search
did not assess; and a tool call still running from an earlier search (tool calls run on threads of their own) adds,
restores or deletes nothing in the new search's state.

The writes to per-search state from a tool call, found by searching desktop_server.py for writes to ``entries``, ``ask``,
``picked``, ``assessed`` and ``evidence`` (each has a controlled interleaving below):
  1. ard_find_sellers: the commit of entries, ask, picked, assessed and evidence (``_commit_search``);
  2. ard_show_history: ``s.evidence[id] = ev``;
  3. ard_assess: ``s.assessed[id] = a``;
  4. ard_pick: ``s.picked.pop(key)`` (a seller that will refuse the payment);
  5. ard_pick: ``s.picked[key] = said``;
  6. ard_assess: ``s.assessed.pop`` and ``s.picked.pop`` for a seller whose card no longer checks out.
Within one search every write is a compare-and-swap (``_still``): evidence, assessment and pick are each written only if
the member is still the very object the call read before its write, an assessment also only on the evidence it read,
a pick and a payment on the assessment they cite; replacing evidence drops its assessment and pick.
ard_pay reads the pick and holds its snapshot; it is checked against the search before it sends or pays anything."""
from __future__ import annotations

import shutil
import subprocess
import sys
import threading
import types

import pytest

import buyer
import party as pt
import desktop_server as ds
import screens

REAL_RECORD_SEARCH = buyer.record_search


class FakeMaya:
    name = "maya"

    def wait_checkpoint(self, seconds=30, say=None, witness=True, until=None):
        return self.stamp()

    def stamp(self):
        return {}  # Buy assesses again, from records taken to a checkpoint (#2819)

    def __init__(self):
        self.notes_made = []

    def note(self, record_type, statement, **kw):
        self.notes_made.append((record_type, statement))
        return {"record_id": f"rec-{len(self.notes_made)}"}

    def notes(self, record_type):
        return []

    def picked(self, deal_id, words, item):
        return "intent"


#: A card the History step can word (no deals, no disputes).
CARD = {"derivation": "standard_history/3",
        "outcomes": {"of": 0, "held": 0, "did_not_hold": 0, "undecided": 0},
        "disputes": {"received": {"of": 0, "by_outcome": {"against": 0, "open": 0, "for": 0, "split": 0, "no_finding": 0,
                                                          "withdrawn": 0, "of": 0},
                                  "by_forum": {"auto": 0, "network": 0, "rail": 0, "external": 0, "of": 0}},
                     "raised": {"of": 0, "by_outcome": {}}}}


def _entry(key, price=1000):
    return {"id": key, "name": {"alder": "Aldermoss", "kestrel": "Kestrelwick"}.get(key, key.title()), "commitment": {"key_id": f"k-{key}"}, "offer": {"price_msat": price}}


def _assessment(verdict="GO"):
    return types.SimpleNamespace(price_msat=1000, verdict=verdict, record_id="assess-1", pack_digest="p", cap_msat=None,
                                 tier=None, reasons=[], rulings=[])


class Held:
    """Holds a call at one step until the test releases it, and says it got there."""

    def __init__(self):
        self.arrived, self.go = threading.Event(), threading.Event()

    def wait(self):
        self.arrived.set()
        assert self.go.wait(10), "the held call was never released"


class WatchedLock:
    """A lock that says when a thread has reached it, so a test waits for the thread to be blocked there, not for time."""

    def __init__(self):
        self.lock, self.reached = threading.Lock(), threading.Event()

    def __enter__(self):
        self.reached.set()
        self.lock.acquire()

    def __exit__(self, *exc):
        self.lock.release()

    def acquire(self):
        self.lock.acquire()

    def release(self):
        self.lock.release()


def _in_thread(fn, *args):
    out: list = []
    th = threading.Thread(target=lambda: out.append(fn(*args)))
    th.start()
    return th, out


def _pick(monkeypatch, *args):
    """ard_pick without its payment, for a test of what ard_pay then does with the pick (ard_pick pays at once: #1133)."""
    with monkeypatch.context() as m:
        m.setattr(ds, "_pay", lambda *a: None)
        return ds.ard_pick(*args)


@pytest.fixture
def s(monkeypatch):
    """An earlier search that found both sellers, checked both cards and assessed both as GO."""
    maya = FakeMaya()
    entries = [_entry("alder"), _entry("kestrel")]
    sess = types.SimpleNamespace(
        maya=maya, home=None, entries=list(entries), ask="the first ask", picked={}, pack=None, deals=[], log=[],
        keys={"alder": "k-alder", "kestrel": "k-kestrel"},
        evidence={k: buyer.Evidence(k, card=dict(CARD)) for k in ("alder", "kestrel")},
        assessed={"alder": _assessment(), "kestrel": _assessment()},
        adjudicator=types.SimpleNamespace(named=dict), rail=None, pay_lock=threading.Lock())
    sess.next_search = list(entries)  # what the next ard_find_sellers finds
    monkeypatch.setattr(ds, "session", lambda: sess)
    monkeypatch.setattr(ds, "_session", None)
    monkeypatch.setattr(ds, "_real", lambda: False)
    monkeypatch.setattr(ds, "gate_off", lambda: True)
    monkeypatch.setattr(ds, "_window_running", lambda e: True)  # both windows open; the window tests below say otherwise
    monkeypatch.setattr(ds.finder, "find", lambda home, who: types.SimpleNamespace(
        entries=list(sess.next_search), registry=None, lines=[], keep=lambda: None, use=lambda: None))
    monkeypatch.setattr(buyer, "record_search", lambda *a: None)
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: None)
    monkeypatch.setattr(buyer, "assess", lambda *a: _assessment())
    monkeypatch.setattr(screens, "decision_line", lambda a, ev, ceiling=None, limit=None, limits=None: "GO: line")
    monkeypatch.setattr(screens, "check_lines", lambda ev: ["checked"])
    return sess


def _found(key):
    return types.SimpleNamespace(entries=[_entry(key)], registry=None, lines=[], keep=lambda: None, use=lambda: None)


def _search(s, *keys):
    s.next_search = [_entry(k) for k in keys]
    return ds.ard_find_sellers("a new ask")


def test_a_new_search_clears_the_assessments_and_evidence_with_the_entries_it_replaces(s):
    """Both sellers were assessed under the first search; the second finds only Kestrelwick: Aldermoss cannot be picked."""
    _search(s, "kestrel")
    assert [e["id"] for e in s.entries] == ["kestrel"] and s.ask == "a new ask"
    assert s.assessed == {} and s.evidence == {} and s.picked == {}
    out = ds.ard_pick("alder")
    assert out.startswith("REFUSED") and screens.NOT_ASSESSED in out and screens.REOPENED not in out, out
    out = ds.ard_pick("kestrel")  # Kestrelwick was found again, but the new search never assessed it
    assert out.startswith("REFUSED") and screens.NOT_ASSESSED in out, out
    assert s.maya.notes_made == [] and s.picked == {}


def test_a_seller_whose_card_fails_to_verify_on_reassessment_cannot_be_picked(s, monkeypatch):
    """Both sellers answer the second search, but Aldermoss's card does not check out when Maya's agent looks again: its
    assessment from the first search must not carry over."""
    _search(s, "alder", "kestrel")
    assert s.assessed == {} and s.evidence == {}
    monkeypatch.setattr(buyer, "gather", lambda home, maya, e, deals=(): buyer.Evidence(e["id"], card=None if e["id"] == "alder"
                                                                               else dict(CARD)))
    history = ds.ard_show_history()
    assert "REFUSED" not in history and "History card:" in history, history  # the tool itself ran through
    out = ds.ard_assess()
    assert "Aldermoss" in out and "not assessed: no checked History card" in out, out
    assert set(s.assessed) == {"kestrel"}
    refused = ds.ard_pick("alder")
    assert refused.startswith("REFUSED") and screens.NOT_ASSESSED in refused and s.picked == {}, refused
    assert "Going with Kestrelwick" in ds.ard_pick("kestrel") and set(s.picked) == {"kestrel"}


# -- one controlled interleaving per write: an old call is held at its slow step, a new search runs, the old call is released

def test_a_show_history_from_the_earlier_search_adds_no_evidence(s, monkeypatch):
    held = Held()

    def gather(home, maya, e, deals=()):
        if e["id"] == "alder":
            held.wait()
        return buyer.Evidence(e["id"], card={"outcomes": {}})
    monkeypatch.setattr(buyer, "gather", gather)
    th, out = _in_thread(ds.ard_show_history)
    assert held.arrived.wait(10)
    _search(s, "alder", "kestrel")
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.evidence == {}  # nothing the old call fetched was kept in the new search


def test_an_assess_from_the_earlier_search_adds_and_restores_no_assessment(s, monkeypatch):
    held = Held()

    def assess(maya, ev, key_id, price, pack):
        if key_id == "k-alder":
            held.wait()
        return _assessment()
    monkeypatch.setattr(buyer, "assess", assess)
    th, out = _in_thread(ds.ard_assess)
    assert held.arrived.wait(10)
    _search(s, "kestrel")  # the new search drops Aldermoss; the old call is still assessing it
    new = _assessment("NO")
    s.evidence["kestrel"] = buyer.Evidence("kestrel", card={"outcomes": {}})
    s.assessed["kestrel"] = new  # the new search's own assessment of Kestrelwick
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.assessed == {"kestrel": new}  # Aldermoss was not restored and Kestrelwick's was not replaced
    assert ds.ard_pick("alder").startswith("REFUSED")


def test_a_pick_from_the_earlier_search_sets_no_pick(s, monkeypatch):
    held = Held()
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: held.wait())  # returns None once released
    th, out = _in_thread(ds.ard_pick, "kestrel", "Pick Kestrelwick Badge Works.")
    assert held.arrived.wait(10)
    _search(s, "alder", "kestrel")
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.picked == {}
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: None)
    again = ds.ard_pay("kestrel")  # nothing to pay: the pick belonged to the old search
    assert again.startswith("REFUSED") and "No pick of Kestrelwick Badge Works can be paid now" in again, again


def test_a_pick_from_the_earlier_search_deletes_no_pick_of_the_new_one(s, monkeypatch):
    held = Held()

    def hosted_problem(*a):
        held.wait()
        return "Kestrelwick's allowance is used up"  # the old pick's seller refuses: the old call pops its own pick
    monkeypatch.setattr(buyer, "hosted_problem", hosted_problem)
    th, out = _in_thread(ds.ard_pick, "kestrel")
    assert held.arrived.wait(10)
    _search(s, "alder", "kestrel")
    s.assessed["kestrel"] = _assessment()  # the new search assessed Kestrelwick and Maya picked it again, in her words
    s.picked["kestrel"] = "Pick Kestrelwick Badge Works."
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.picked == {"kestrel": "Pick Kestrelwick Badge Works."}  # the old call's pop did not delete the new pick


def test_an_older_search_cannot_overwrite_a_newer_one(s, monkeypatch):
    """Searches run one at a time: the second waits for the first, so the first never finishes after the second and the
    state at the end is the second's."""
    held, calls = Held(), []
    run = WatchedLock()
    monkeypatch.setattr(ds, "_search_run", run)

    def find(home, who):
        calls.append(len(calls))
        if len(calls) == 1:
            held.wait()
            return _found("alder")
        return _found("kestrel")
    monkeypatch.setattr(ds.finder, "find", find)
    first, _ = _in_thread(ds.ard_find_sellers, "first")
    assert held.arrived.wait(10)
    run.reached.clear()  # the first search holds the run lock; the next arrival is the second
    second, _ = _in_thread(ds.ard_find_sellers, "second")
    assert run.reached.wait(10)
    assert second.is_alive() and calls == [0]  # the second search has not begun: nothing of it can be overwritten
    held.go.set()
    first.join(10), second.join(10)
    assert not first.is_alive() and not second.is_alive()
    assert [e["id"] for e in s.entries] == ["kestrel"] and s.ask == "second"


def test_a_payment_held_at_its_lock_sends_and_pays_nothing_after_a_new_search(s, monkeypatch):
    sent = []

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        sent.append(seller)
        return None
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    _pick(monkeypatch, "kestrel")
    assert s.picked == {"kestrel": ""}
    s.pay_lock = WatchedLock()
    s.pay_lock.acquire()  # another step holds the payment lock, as a payment waiting for its delivery does
    try:
        th, out = _in_thread(ds.ard_pay, "kestrel")
        assert s.pay_lock.reached.wait(10)  # the payment is blocked at the lock
        _search(s, "alder", "kestrel")
    finally:
        s.pay_lock.release()
    th.join(10)
    assert not th.is_alive() and out[0].startswith("REFUSED") and screens.SEARCH_CHANGED in out[0], out
    assert sent == []


def test_a_payment_answered_after_a_new_search_sends_and_pays_nothing(s, monkeypatch):
    held, sent = Held(), []
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: (held.wait(), "yes")[1])

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        assert ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel")) == "yes"
        sent.append(seller)  # only after the yes: the offer is sent and the invoice paid
        return None
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    _pick(monkeypatch, "kestrel")
    th, out = _in_thread(ds.ard_pay, "kestrel")
    assert held.arrived.wait(10)
    _search(s, "alder", "kestrel")  # while the dialog is open the agent searches again
    held.go.set()
    th.join(10)
    assert not th.is_alive() and out[0].startswith("REFUSED") and screens.SEARCH_CHANGED in out[0], out
    assert sent == []


def test_a_payment_whose_pick_was_dropped_while_it_waited_pays_nothing(s, monkeypatch):
    """A payment queued at the lock holds the pick it read; an ard_pick of the same seller in the same search that drops
    the pick (the seller refuses it) leaves the queued payment nothing to pay, even if the seller recovers."""
    sent = []
    monkeypatch.setattr(buyer, "open_and_pay", lambda *a, **kw: sent.append(a[2]))
    _pick(monkeypatch, "kestrel")
    s.pay_lock = WatchedLock()
    s.pay_lock.acquire()
    try:
        th, out = _in_thread(ds.ard_pay, "kestrel")
        assert s.pay_lock.reached.wait(10)
        monkeypatch.setattr(buyer, "hosted_problem", lambda *a: "Kestrelwick's allowance is used up")
        assert "REFUSED: Kestrelwick's allowance is used up" in _pick(monkeypatch, "kestrel")  # drops the pick
        monkeypatch.setattr(buyer, "hosted_problem", lambda *a: None)  # and the seller is back
    finally:
        s.pay_lock.release()
    th.join(10)
    assert not th.is_alive() and "No pick of Kestrelwick Badge Works can be paid now" in out[0] and sent == [], out


def test_her_dont_buy_after_a_new_search_is_still_told_as_her_answer(s, monkeypatch):
    """A new search while the dialog is open sends nothing on a yes; her no is recorded and told as it was, not
    replaced by the search line."""
    held, sent = Held(), []
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: (held.wait(), ds.NO)[1])

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        assert ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel")) == ds.NO
        return None
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    _pick(monkeypatch, "kestrel")
    th, out = _in_thread(ds.ard_pay, "kestrel")
    assert held.arrived.wait(10)
    _search(s, "alder", "kestrel")
    held.go.set()
    th.join(10)
    assert not th.is_alive() and "You chose Cancel, so the order was not placed" in out[0], out
    assert screens.SEARCH_CHANGED not in out[0]


def test_a_card_that_stops_checking_out_in_the_same_search_drops_its_assessment_and_pick(s, monkeypatch):
    """Maya's agent shows the history again before a second order, and Aldermoss's card no longer verifies: the GO and the
    pick it had from the same search stand for nothing."""
    _pick(monkeypatch, "alder")
    assert set(s.picked) == {"alder"}
    monkeypatch.setattr(buyer, "gather", lambda home, maya, e, deals=(): buyer.Evidence(e["id"], card=None if e["id"] == "alder"
                                                                               else dict(CARD)))
    ds.ard_show_history()
    out = ds.ard_assess()
    assert "not assessed: no checked History card" in out, out
    assert set(s.assessed) == {"kestrel"} and s.picked == {}
    assert screens.NOT_ASSESSED in _pick(monkeypatch, "alder")
    assert "No pick of Aldermoss Badge Works can be paid now" in ds.ard_pay("alder")


def test_an_assess_that_read_a_card_since_replaced_does_not_restore_its_assessment(s, monkeypatch):
    """Same search: an assess held at its slow step, then the card fails to check out and a second assess drops the
    seller's GO; the first, released, must not put the old GO back."""
    held = Held()
    old_ev = s.evidence["alder"]

    def assess(maya, ev, key_id, price, pack):
        if key_id == "k-alder" and ev is old_ev:
            held.wait()
        return _assessment()
    monkeypatch.setattr(buyer, "assess", assess)
    th, out = _in_thread(ds.ard_assess)
    assert held.arrived.wait(10)
    monkeypatch.setattr(buyer, "gather", lambda home, maya, e, deals=(): buyer.Evidence(e["id"], card=None if e["id"] == "alder"
                                                                               else dict(CARD)))
    ds.ard_show_history()  # Aldermoss's card no longer checks out
    assert "not assessed" in ds.ard_assess()  # drops Aldermoss's GO from the search
    assert "alder" not in s.assessed
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert "alder" not in s.assessed and ds.ard_pick("alder").startswith("REFUSED")


def test_a_pick_that_cited_an_assessment_since_replaced_sets_no_pick(s, monkeypatch):
    held = Held()
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: held.wait())
    th, out = _in_thread(ds.ard_pick, "kestrel")
    assert held.arrived.wait(10)
    s.assessed["kestrel"] = _assessment("NO")  # same search: Kestrelwick reassessed since
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.picked == {}


def test_a_payment_queued_on_an_assessment_since_replaced_pays_nothing(s, monkeypatch):
    sent = []
    monkeypatch.setattr(buyer, "open_and_pay", lambda *a, **kw: sent.append(a[2]))
    _pick(monkeypatch, "kestrel")
    s.pay_lock = WatchedLock()
    s.pay_lock.acquire()
    try:
        th, out = _in_thread(ds.ard_pay, "kestrel")
        assert s.pay_lock.reached.wait(10)
        s.assessed["kestrel"] = _assessment("NO")  # the pick stands but its GO was replaced
    finally:
        s.pay_lock.release()
    th.join(10)
    assert not th.is_alive() and "No pick of Kestrelwick Badge Works can be paid now" in out[0] and sent == [], out


def test_a_yes_after_the_assessment_and_pick_were_cleared_in_the_same_search_sends_nothing(s, monkeypatch):
    held, sent = Held(), []
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: (held.wait(), "yes")[1])

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        assert ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel")) == "yes"
        sent.append(seller)
        return None
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    _pick(monkeypatch, "kestrel")
    th, out = _in_thread(ds.ard_pay, "kestrel")
    assert held.arrived.wait(10)
    s.assessed.pop("kestrel"), s.picked.pop("kestrel")  # a later step of the same search drops both while she answers
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0] and sent == [], out


def test_an_assess_that_read_a_failed_card_since_replaced_deletes_nothing(s, monkeypatch):
    """The failed reading is old: Aldermoss's card was fetched again and assessed GO and picked since; the old call's
    deletion of Aldermoss's assessment and pick must not run."""
    held, old_ev = Held(), s.evidence["alder"]
    s.evidence["alder"] = buyer.Evidence("alder", card=None)  # the card this assess call reads: failed
    import builtins
    orig_print = print

    def gated(*a, **kw):  # hold the call at Aldermoss's not-assessed line, which is printed before the deletion
        if a and "not assessed: no checked History card" in str(a[0]):
            held.wait()
        return orig_print(*a, **kw)
    monkeypatch.setattr(builtins, "print", gated)
    th, out = _in_thread(ds.ard_assess)
    assert held.arrived.wait(10)
    s.evidence["alder"] = old_ev  # the card is fetched again, assessed and picked
    s.assessed["alder"] = _assessment()
    s.picked["alder"] = "Pick Aldermoss Badge Works"
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert "alder" in s.assessed and s.picked == {"alder": "Pick Aldermoss Badge Works"}


def test_a_late_hosted_refusal_deletes_no_newer_pick(s, monkeypatch):
    """An ard_pick held at its hosted check, then a newer pick of the same seller on a newer assessment in the same
    search: the late refusal must not delete the newer pick."""
    held = Held()

    def hosted_problem(*a):
        held.wait()
        return "Kestrelwick's allowance is used up"
    monkeypatch.setattr(buyer, "hosted_problem", hosted_problem)
    th, out = _in_thread(ds.ard_pick, "kestrel")
    assert held.arrived.wait(10)
    newer = _assessment()
    s.assessed["kestrel"] = newer
    s.picked["kestrel"] = "Pick Kestrelwick Badge Works."
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.picked == {"kestrel": "Pick Kestrelwick Badge Works."}


def _gather_gated(held):
    """gather: the first call for Aldermoss is held; later calls return a card that fails to check out."""
    calls = []

    def gather(home, maya, e, deals=()):
        if e["id"] == "alder":
            calls.append(1)
            if len(calls) == 1:
                held.wait()
                return buyer.Evidence("alder", card=dict(CARD))  # the older call's (stale) good card
            return buyer.Evidence("alder", card=None)
        return buyer.Evidence(e["id"], card=dict(CARD))
    return gather


def test_an_older_show_history_does_not_overwrite_a_newer_one_and_a_replaced_card_drops_its_pick(s, monkeypatch):
    held = Held()
    monkeypatch.setattr(buyer, "gather", _gather_gated(held))
    _pick(monkeypatch, "alder")
    th, out = _in_thread(ds.ard_show_history)
    assert held.arrived.wait(10)
    ds.ard_show_history()  # the newer call: Aldermoss's card fails, its GO and pick are dropped with the replaced card
    newer = s.evidence["alder"]
    assert newer.card is None and "alder" not in s.assessed and "alder" not in s.picked
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.evidence["alder"] is newer  # the older call's good card did not come back
    assert "No pick of Aldermoss Badge Works can be paid now" in ds.ard_pay("alder")


def test_a_late_assessment_does_not_overwrite_a_newer_one_and_its_pick_does_not_pay(s, monkeypatch):
    held, calls = Held(), []

    def assess(maya, ev, key_id, price, pack):
        if key_id == "k-alder":
            calls.append(1)
            if len(calls) == 1:
                held.wait()
                return _assessment("GO")  # the older call's late GO
            return _assessment("NO")
        return _assessment()
    monkeypatch.setattr(buyer, "assess", assess)
    th, out = _in_thread(ds.ard_assess)
    assert held.arrived.wait(10)
    ds.ard_assess()  # the newer call: Aldermoss is NO
    assert s.assessed["alder"].verdict == "NO"
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.assessed["alder"].verdict == "NO"  # the late GO did not overwrite it


def test_a_late_agent_pick_does_not_overwrite_a_newer_pick_in_her_words(s, monkeypatch):
    held, calls = Held(), []

    def hosted_problem(*a):
        calls.append(1)
        if len(calls) == 1:
            held.wait()
    monkeypatch.setattr(buyer, "hosted_problem", hosted_problem)
    th, out = _in_thread(ds.ard_pick, "kestrel", "")  # the agent's pick, held at its hosted check
    assert held.arrived.wait(10)
    assert "Going with Kestrelwick" in ds.ard_pick("kestrel", "Pick Kestrelwick Badge Works.")  # her own pick, completed meanwhile
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.picked == {"kestrel": "Pick Kestrelwick Badge Works."}  # her words stand; the agent's empty pick did not replace them


def test_an_assessment_replaced_by_an_equal_one_still_refuses_the_payment_yes(s, monkeypatch):
    """The comparison is identity, not equality: a replacement whose fields are equal is still another assessment."""
    held, sent = Held(), []
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: (held.wait(), "yes")[1])

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        assert ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel")) == "yes"
        sent.append(seller)
        return None
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    _pick(monkeypatch, "kestrel")
    th, out = _in_thread(ds.ard_pay, "kestrel")
    assert held.arrived.wait(10)
    equal = _assessment()
    assert equal == s.assessed["kestrel"] and equal is not s.assessed["kestrel"]
    s.assessed["kestrel"] = equal
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0] and sent == [], out


def test_the_old_yes_after_a_revoked_and_remade_pick_pays_on_the_live_pick(s, monkeypatch):
    """The coordinator's condition: the pick is revoked while the dialog is open and the agent picks the same seller
    again on the same assessment with the same words. The old dialog's yes pays against what is live at the yes: the
    assessment and words of the re-made pick (the payment carries no seal record of its own: it is drafted from the
    live assessment and the live pick words), and the ledger holds the re-made pick's own seal."""
    held, paid = Held(), []
    monkeypatch.setattr(ds, "gate_off", lambda: False)
    monkeypatch.setattr(ds, "dialog_answer", lambda *a: (held.wait(), "yes")[1])

    def open_and_pay(home, maya, seller, key, chosen, adjudicator, rail, summary, ask, say, **kw):
        assert ask(buyer.Question("Approve this payment", "text", "Pay", "Cancel")) == "yes"
        paid.append((chosen, kw["picked"]))
        raise RuntimeError("the payment started")  # what follows a yes is not this test's
    monkeypatch.setattr(buyer, "open_and_pay", open_and_pay)
    real_seal = buyer.seal_pick
    seals = []
    monkeypatch.setattr(buyer, "seal_pick", lambda *a: seals.append(real_seal(*a)) or seals[-1])
    _pick(monkeypatch, "kestrel", "Pick Kestrelwick Badge Works.")
    th, out = _in_thread(ds.ard_pay, "kestrel")
    assert held.arrived.wait(10)
    s.picked.pop("kestrel")  # revoked while she looks at the dialog
    _pick(monkeypatch, "kestrel", "Pick Kestrelwick Badge Works.")  # the same assessment, the same words, sealed again
    assert len(seals) == 2 and seals[0] != seals[1]
    held.go.set()
    th.join(10)
    assert not th.is_alive() and "the payment started" in out[0] and screens.SEARCH_CHANGED not in out[0], out
    (chosen, words), = paid
    assert chosen is s.assessed["kestrel"] and words == s.picked["kestrel"] == "Pick Kestrelwick Badge Works."
    picks = [n for n in s.maya.notes_made if n[0] == buyer.PICKED]
    assert len(picks) == 2 and picks[1][1]["said"] == "Pick Kestrelwick Badge Works."  # the live pick's own seal is in the ledger


def test_a_pick_is_not_sealed_citing_an_assessment_replaced_before_the_seal(s, monkeypatch):
    held = Held()
    monkeypatch.setattr(buyer, "named_how", lambda said, key: (held.wait(), 2)[1])  # the slow step before the seal
    th, out = _in_thread(ds.ard_pick, "kestrel", "Pick Kestrelwick Badge Works.")
    assert held.arrived.wait(10)
    s.assessed["kestrel"] = _assessment("NO")  # reassessed in the same search
    held.go.set()
    th.join(10)
    assert not th.is_alive() and screens.SEARCH_CHANGED in out[0], out
    assert s.maya.notes_made == [] and s.picked == {}  # nothing sealed in the ledger, nothing picked


def test_a_pick_with_no_search_at_all_still_says_the_window_has_none(s):
    s.entries, s.assessed, s.evidence, s.picked = [], {}, {}, {}
    assert screens.REOPENED in ds.ard_pick("kestrel") and screens.NOT_ASSESSED not in ds.ard_pick("kestrel")


def test_a_pick_after_the_cards_were_fetched_again_blames_no_search(s, monkeypatch):
    """#972: ard_show_history drops the assessments it replaces; no new search ran, and the refusal says none did."""
    monkeypatch.setattr(buyer, "gather", lambda home, maya, e, deals=(): buyer.Evidence(e["id"], card=dict(CARD)))
    ds.ard_show_history()
    out = ds.ard_pick("alder")
    assert out.startswith("REFUSED") and screens.NOT_ASSESSED in out and "latest search" not in out, out


def test_a_refused_hosted_deal_prints_no_pick_line_above_its_refusal(s, monkeypatch):
    """#757: the line promises a payment question, so a seller that will refuse says so with no line above it."""
    monkeypatch.setattr(buyer, "hosted_problem", lambda *a: "This demo seller takes no more deals from you")
    out = ds.ard_pick("kestrel")
    assert out.startswith("REFUSED") and "pick sealed" not in out and s.picked == {}, out


@pytest.mark.parametrize("searched", [False, True], ids=["no search", "a search that found no seller"])
def test_every_step_with_no_sellers_says_so_and_what_to_ask(s, monkeypatch, searched):
    """#1059: one line, true with no search and after a search that found nobody; it claims no reopened window."""
    if searched:
        s.next_search = []
        ds.ard_find_sellers("200 flyers")
        assert s.entries == [] and s.ask == "200 flyers"
    else:
        s.entries, s.ask, s.picked, s.assessed, s.evidence = [], "", {}, {}, {}
    monkeypatch.setattr(ds, "ROLE", "maya")
    for out in (ds.ard_show_history(), ds.ard_assess(), ds.ard_pick("kestrel"), ds.ard_open_card_page("kestrel")):
        assert ("I have no sellers to work from. Ask me to find the sellers again; after that I can show their History cards "
                "and assess them, and then you can pick.") in out, out


def test_an_assessment_before_the_cards_asks_for_the_cards_not_another_search(s):
    ds.ard_find_sellers("200 flyers")
    out = ds.ard_assess()
    assert "I haven't looked at the sellers' History cards yet. Ask me to show them; then I can assess each seller whose card checks out." in out, out
    assert s.assessed == {}


def test_a_search_that_finds_no_seller_says_no_seller_answered(s):
    """#1065: zero sellers found read "only  answered: ..."; one found keeps the line naming it."""
    out = _search(s)
    assert screens.NO_SELLER_ANSWERED in out and "only" not in out and "REFUSED:" not in out, out
    out = _search(s, "alder")
    assert "only " + s.entries[0]["name"] + " answered: the other seller's window is not running" in out
    assert screens.NO_SELLER_ANSWERED not in out and "REFUSED:" not in out, out


def test_a_search_leaves_out_a_seller_whose_window_is_closed(s, monkeypatch):
    """#1094: the stage still serves a closed window's listing; it is neither "found" nor a seller Maya can pick."""
    monkeypatch.setattr(ds, "_window_running", lambda e: e["id"] != "alder")
    recorded = []
    monkeypatch.setattr(buyer, "record_search", lambda maya, registry, text, found: recorded.append([e["id"] for e in found]))
    out = _search(s, "alder", "kestrel")
    assert recorded == [["alder", "kestrel"]]  # the checks of the listing the stage served are kept before it is filtered
    assert "found: Kestrelwick" in out and "Aldermoss" not in out and "only Kestrelwick answered" in out, out
    assert [e["id"] for e in s.entries] == ["kestrel"]
    monkeypatch.setattr(ds, "_window_running", lambda e: False)
    out = _search(s, "alder", "kestrel")
    assert "found:" not in out and screens.NO_SELLER_ANSWERED in out and s.entries == [], out


def _held(path):
    """A process that has ``path`` open, as a seller window has its lock; returns once it is up."""
    p = subprocess.Popen([sys.executable, "-c", f"import time\nf = open({str(path)!r}, 'a')\nprint('up', flush=True)\ntime.sleep(60)"],
                         stdout=subprocess.PIPE, stdin=subprocess.DEVNULL, text=True)
    assert p.stdout.readline().strip() == "up"
    return p


@pytest.mark.skipif(not shutil.which("lsof"), reason="the window probe is lsof's")
def test_a_window_runs_while_another_process_holds_its_lock_file(tmp_path, monkeypatch):
    """The real lsof probe: no lock file or no holder is a closed window, a holder is a running one; hosted sellers and
    names that are not a local seller are never judged by a window."""
    monkeypatch.setattr(ds, "_home", lambda: tmp_path)
    assert not ds._window_running({"id": "alder"})  # the window never ran here
    lock = tmp_path / ".desktop-alder.lock"
    lock.write_text("")
    assert not ds._window_running({"id": "alder"})  # its window was closed: the file stays, nobody holds it
    holder = _held(lock)
    try:
        assert ds._window_running({"id": "alder"}) and not ds._window_running({"id": "kestrel"})
    finally:
        holder.kill()
        holder.wait()
    assert not ds._window_running({"id": "alder"})
    assert ds._window_running({"id": "alder", "hosted": True}) and ds._window_running({"id": "north"})


def test_a_seller_stays_when_lsof_cannot_say_whether_its_window_runs(tmp_path, monkeypatch):
    """Not knowing keeps the search as it was before #1094 (a wrong "not running" would hide a seller that answers)."""
    monkeypatch.setattr(ds, "_home", lambda: tmp_path)
    (tmp_path / ".desktop-alder.lock").write_text("")
    monkeypatch.setattr(shutil, "which", lambda name: None)  # reset._lsof refuses without lsof
    assert ds._window_running({"id": "alder"})


@pytest.mark.parametrize("fails", ["the checks", "the endpoints"])
def test_a_search_that_cannot_be_kept_changes_nothing(s, monkeypatch, fails):
    """#937: the new endpoints were installed before the search was kept, so the last search's sellers got its routes."""
    used = []

    def refuse(*a):
        raise pt.Refused("disk full")
    found = _found("alder")
    found.use = lambda: used.append("routes")
    found.keep = refuse if fails == "the endpoints" else (lambda: used.append("endpoints"))
    monkeypatch.setattr(ds.finder, "find", lambda home, who: found)
    if fails == "the checks":
        monkeypatch.setattr(buyer, "record_search", refuse)
    entries, ask, evidence = s.entries, s.ask, s.evidence
    assert "could not be saved to your records" in ds.ard_find_sellers("a new ask")
    assert used == [] and (s.entries, s.ask, s.evidence) == (entries, ask, evidence)


def test_a_kept_search_changes_the_routes_with_the_sellers(s, monkeypatch):
    seen = []
    found = _found("alder")
    found.keep = lambda: seen.append(("keep", s.ask))
    found.use = lambda: seen.append(("use", s.ask, ds._state_lock._is_owned()))
    monkeypatch.setattr(ds.finder, "find", lambda home, who: found)
    ds.ard_find_sellers("a new ask")
    # both before the new sellers replace the old; the routes change under the lock that replaces them
    assert seen == [("keep", "the first ask"), ("use", "the first ask", True)] and s.ask == "a new ask"


def test_a_search_half_saved_to_her_records_changes_no_route(s, monkeypatch):
    """#937: the second seller's check fails to save, after the first one's was kept."""
    kept, used = [], []

    def note(*a, **k):
        if kept:
            raise pt.Refused("disk full")
        kept.append(a)
        return {"record_id": "r1"}
    s.maya.note = note
    monkeypatch.setattr(buyer, "record_search", REAL_RECORD_SEARCH)
    found = _found("alder")
    found.entries = [_entry("alder"), _entry("kestrel")]
    found.use = lambda: used.append("routes")
    found.keep = lambda: used.append("endpoints")
    monkeypatch.setattr(ds.finder, "find", lambda home, who: found)
    assert "could not be saved to your records" in ds.ard_find_sellers("a new ask")
    assert len(kept) == 1 and used == [] and s.ask == "the first ask"


def test_a_card_fetch_reads_the_routes_of_the_search_it_started_under(s, monkeypatch):
    """A new search installs its routes while an older card fetch runs: the fetch keeps its own."""
    old, new, read = object(), object(), []
    monkeypatch.setitem(ds.link.links, s.maya.name, old)

    def gather(home, maya, entry, deals=(), routes=None):
        read.append(routes)
        ds.link.links[s.maya.name] = new
        return buyer.Evidence(entry["id"])
    monkeypatch.setattr(buyer, "gather", gather)
    ds.ard_show_history()
    assert read and all(r is old for r in read)


def test_the_card_fetch_asks_the_seller_through_the_routes_it_was_given(monkeypatch):
    asked = []
    routes = types.SimpleNamespace(ard_get=lambda seller, path: asked.append((seller, path)) or b"{}")
    monkeypatch.setattr(ds.link, "ard_get", lambda *a: pytest.fail("the shared link was read"))

    def fetch_card(home, reader, seller, key, remote=None):
        remote()
        raise pt.Refused("no card here")
    monkeypatch.setattr(ds.flow, "fetch_card", fetch_card)
    entry = {"id": "kestrel", "hosted": True, "commitment": {"key_id": "k" * 64}}
    buyer.gather(None, types.SimpleNamespace(name="maya", notes=lambda *a: []), entry, routes=routes)
    assert asked == [("kestrel", "/cards/kestrel.json")]

