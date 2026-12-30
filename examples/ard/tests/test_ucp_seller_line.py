# SPDX-License-Identifier: Apache-2.0
"""evidencebook#2108: the seller's window tells its owner of each UCP order the seller's endpoint placed, once per order, in words
that say "placed" (not paid), that the payment is simulated and what the History card does with it (an order on a deal the seller
agreed is counted once with that deal, after both signatures and the time-stamp; an order with no agreement signed by both sides
is not counted); the window then marks the
order delivered (simulated) once, and the buyer's order check then says the seller marked it (evidencebook#2011 group 4)."""
from __future__ import annotations

import types

import pytest

from test_ucp_checkout import COMMITMENT, _read
from test_ucp_order import CARD, KEY, KID, PLAT, TERMS
from test_ucp_tools import _ep, desk  # noqa: F401 - the fixture
from ucp import catalog, checkout, shopper


CARD_SAYS_NONE = "does not count this order"
CARD_SAYS_ONCE = ("This order is on a deal you agreed. Your History card counts that deal once, after your shop has both "
                  "signatures and the card's next checkpoint covers it.")
NO_AGREEMENT = "Your History card does not count this order: there is no agreement signed by both sides."


def _store(notes):
    return checkout.Store(catalog.catalogs()["alder"], COMMITMENT, signing=(KEY, KID), require_mandate=True, on_order=notes.append)


def _buy(st, quantity=2, approved=True):
    call = lambda tool, args: getattr(st, tool)(args, "1" * 64)  # noqa: E731
    v = st.catalog.variant("badges-200")
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")
    return call, offer, shopper.buy(call, offer, quantity, CARD, 48000, TERMS["digest"], PLAT, [st.merchant_jwk, st.records.jwk()], approved=approved, read=_read(st))


def test_one_notice_for_each_placed_order_with_what_was_bought():
    notes = []
    st = _store(notes)
    _, offer, p = _buy(st)
    assert len(notes) == 1
    n = notes[0]
    assert n["order_id"] == p.order_id and n["deal_id"] == p.deal_id and n["total"] == p.total_cents
    assert n["lines"] == [[offer.title, 2]]


def test_a_retried_completion_adds_no_second_notice():
    notes, seen = [], []
    st = _store(notes)
    v = st.catalog.variant("badges-200")
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")

    def call(tool, args):
        if tool == "complete_checkout":
            seen.append(args)
        return getattr(st, tool)(args, "1" * 64)
    p = shopper.buy(call, offer, 2, CARD, 48000, TERMS["digest"], PLAT, [st.merchant_jwk, st.records.jwk()], approved=True, read=_read(st))
    assert len(notes) == 1 and seen
    again = call("complete_checkout", seen[-1])  # the buyer's agent asks again, the same request
    assert again["order"]["id"] == p.order_id and len(notes) == 1  # the order stands, the owner is told once


def test_a_cancelled_or_unapproved_checkout_adds_no_notice():
    notes = []
    st = _store(notes)
    with pytest.raises(shopper.NotApproved):
        _buy(st, approved=False)
    assert notes == []


def test_the_notices_are_read_back_whole_and_skip_a_bad_line(tmp_path):
    path = checkout.orders_path(tmp_path, "kestrel")
    assert checkout.read_orders(path) == []  # no file yet
    checkout.note_order(path, {"order_id": "ord_a", "lines": [["badges", 1]], "total": 100})
    with open(path, "a") as f:
        f.write("not json\n[1]\n")
    checkout.note_order(path, {"order_id": "ord_b", "lines": [], "total": 0})
    assert [n["order_id"] for n in checkout.read_orders(path)] == ["ord_a", "ord_b"]  # a second reader (a reopened window) sees both


def test_the_line_says_placed_simulated_and_that_the_card_does_not_count_it(desk, tmp_path):
    checkout.note_order(checkout.orders_path(tmp_path, "kestrel"),
                        {"order_id": "ord_1", "deal_id": "deal-aabbccddeeff", "lines": [["conference badges", 2]], "total": 40000})
    line, = desk._ucp_order_lines(types.SimpleNamespace(home=tmp_path, name="kestrel"))
    assert "Order placed" in line and "2 x conference badges" in line and "$400.00" in line and "ord_1" in line
    assert "deal-aabbccddeeff" in line and "evidence link" in line and "simulated" in line and CARD_SAYS_NONE not in line  # no `agreed`: unknown
    assert "History card" not in line  # a notice noted before the endpoint recorded `agreed` says nothing of the card
    assert "paid" not in line.replace("The payment is simulated", "") and "Your shop marked the order delivered; the delivery is simulated too, so nothing was shipped." in line


def test_an_order_without_an_evidence_link_says_so(desk, tmp_path):
    checkout.note_order(checkout.orders_path(tmp_path, "alder"), {"order_id": "ord_2", "lines": [["badges", 1]], "total": 100})
    line, = desk._ucp_order_lines(types.SimpleNamespace(home=tmp_path, name="alder"))
    assert "carries no evidence link" in line


def test_a_real_purchase_reaches_the_sellers_file_once(desk, monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    out = desk.ard_ucp_buy("kestrel", 2)
    assert "Ordered 2" in out
    lines = desk._ucp_order_lines(types.SimpleNamespace(home=tmp_path, name="kestrel"))
    assert len(lines) == 1 and "Order placed" in lines[0] and "evidence link (deal deal-" in lines[0]
    assert desk._ucp_order_lines(types.SimpleNamespace(home=tmp_path, name="alder")) == []  # only the seller that was bought from
    assert len(_ep(desk, "kestrel").checkout._orders) == 1
    assert "nothing shows it" not in out and "tells its owner" in out


def test_the_watch_tells_each_order_once_and_a_reopened_window_tells_it_again(desk, tmp_path, monkeypatch):
    agent = types.SimpleNamespace(home=tmp_path, name="kestrel", log=[], b=None)
    monkeypatch.setattr(desk, "seller", lambda: agent)
    monkeypatch.setattr(desk, "_standing_approval", lambda a: None)
    monkeypatch.setattr(desk, "WATCH_S", 0.3)
    monkeypatch.setattr(desk, "_watched", 0)
    monkeypatch.setattr(desk, "_ucp_orders_seen", 0)
    assert "Order placed" not in desk.ard_seller_watch()  # nothing yet: the watch waits, then returns
    checkout.note_order(checkout.orders_path(tmp_path, "kestrel"),
                        {"order_id": "ord_9", "deal_id": "deal-001122334455", "lines": [["conference badges", 2]], "total": 40000})
    first = desk.ard_seller_watch()
    assert first.count("Order placed") == 1 and "ord_9" in first
    assert "Order placed" not in desk.ard_seller_watch()  # shown once
    monkeypatch.setattr(desk, "_ucp_orders_seen", 0)  # a window reopened: a new process, the file still holds the order
    assert desk.ard_seller_watch().count("Order placed") == 1


def test_a_notice_of_another_shape_is_skipped_and_the_next_order_still_shows(tmp_path):
    path = checkout.orders_path(tmp_path, "kestrel")
    for bad in ({"order_id": "bad", "lines": None, "total": 1}, {"order_id": "bad2", "lines": [["x"]], "total": 1},
                {"order_id": "bad3", "lines": [], "total": "7"}, {"order_id": "bad4", "lines": [], "total": 1, "deal_id": 5}):
        checkout.note_order(path, bad)
    checkout.note_order(path, {"order_id": "ord_ok", "deal_id": None, "lines": [["badges", 1]], "total": 100})
    assert [n["order_id"] for n in checkout.read_orders(path)] == ["ord_ok"]


def test_a_short_write_does_not_cut_a_notice(tmp_path, monkeypatch):
    real = checkout.os.write
    monkeypatch.setattr(checkout.os, "write", lambda fd, data: real(fd, data[:5]))  # one os.write stops short
    path = checkout.orders_path(tmp_path, "kestrel")
    for n in ("ord_a", "ord_b"):
        checkout.note_order(path, {"order_id": n, "lines": [["badges", 1]], "total": 100})
    assert [n["order_id"] for n in checkout.read_orders(path)] == ["ord_a", "ord_b"]


def test_two_watches_at_once_tell_an_order_once(desk, tmp_path, monkeypatch):
    import threading

    agent = types.SimpleNamespace(home=tmp_path, name="kestrel", log=[], b=None)
    monkeypatch.setattr(desk, "seller", lambda: agent)
    monkeypatch.setattr(desk, "_standing_approval", lambda a: None)
    monkeypatch.setattr(desk, "WATCH_S", 0.3)
    monkeypatch.setattr(desk, "_watched", 0)
    monkeypatch.setattr(desk, "_ucp_orders_seen", 0)
    checkout.note_order(checkout.orders_path(tmp_path, "kestrel"),
                        {"order_id": "ord_1", "deal_id": None, "lines": [["badges", 1]], "total": 100})
    real, gate = desk._ucp_order_lines, threading.Barrier(2)

    def slow(a):  # both calls read before either moves the cursor
        got = real(a)
        try:
            gate.wait(timeout=0.5)
        except threading.BrokenBarrierError:
            pass
        return got
    monkeypatch.setattr(desk, "_ucp_order_lines", slow)
    outs = []
    ts = [threading.Thread(target=lambda: outs.append(desk.ard_seller_watch())) for _ in range(2)]
    [t.start() for t in ts]
    [t.join() for t in ts]
    assert "".join(outs).count("Order placed") == 1


def test_kestrels_window_has_the_watch_tool_in_the_ucp_setup(monkeypatch):
    """#2108: ``ard_seller_watch`` shows the line, so the sellers' windows of scenario A (the UCP runbook's four) have it."""
    import os
    import subprocess
    import sys
    from pathlib import Path

    ard = Path(__file__).resolve().parents[1]
    probe = ("import anyio, desktop_server as ds\nfrom mcp.client.client import Client\n"
             "async def run():\n    async with Client(ds.server, mode='legacy') as c:\n        return sorted(t.name for t in (await c.list_tools()).tools)\n"
             "print(' '.join(anyio.run(run)))")
    for role in ("kestrel", "alder"):
        env = {k: v for k, v in os.environ.items() if k not in ("ARD_SCENARIO",)} | {"ARD_ROLE": role}
        out = subprocess.run([sys.executable, "-c", probe], cwd=ard, env=env, capture_output=True, text=True, timeout=120)
        assert out.returncode == 0, out.stderr[-600:]
        assert "ard_seller_watch" in out.stdout.split() and "ard_seller_activity" in out.stdout.split()


def test_the_window_ships_each_order_once_and_the_endpoint_then_shows_the_delivery(desk, monkeypatch, tmp_path):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    assert "Ordered 2" in desk.ard_ucp_buy("kestrel", 2)
    assert "Kestrelwick Badge Works has not marked order ord_" in desk.ard_ucp_order("kestrel")
    agent = types.SimpleNamespace(home=tmp_path, name="kestrel")
    desk._ucp_order_lines(agent)  # the seller's window tells its owner and ships
    assert len(checkout.read_deliveries(checkout.deliveries_path(tmp_path, "kestrel"))) == 1
    out = desk.ard_ucp_order("kestrel")
    assert "Kestrelwick Badge Works marked order ord_" in out and "as delivered. The delivery is simulated: nothing was shipped." in out
    assert "still match this purchase" in out and "simulated" in out
    desk._ucp_order_lines(agent)
    assert len(checkout.read_deliveries(checkout.deliveries_path(tmp_path, "kestrel"))) == 1  # shipped once


def test_an_order_not_placed_in_this_run_is_not_read(desk):
    said = desk.ard_ucp_order("alder")
    assert "This window has no order with alder since it was opened" in said and "before a restart cannot be read here" in said


def test_a_closed_window_is_not_a_mismatch_the_check_could_not_be_made(desk, monkeypatch):
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    assert "Ordered 2" in desk.ard_ucp_buy("kestrel", 2)
    monkeypatch.setattr(desk, "_window_running", lambda entry, strict=False: False)
    out = desk.ard_ucp_order("kestrel")
    assert "could not be checked just now (its window is not running)" in out and "Try again when Kestrelwick Badge Works's window is open" in out
    assert "does NOT match" not in out


def test_a_check_that_cannot_be_made_after_the_order_says_so_and_accuses_no_one(desk, monkeypatch):
    from ucp import shopper as sh
    monkeypatch.setenv("ARD_APPROVAL", "none")
    monkeypatch.setattr(sh, "check_order", lambda *a, **k: (_ for _ in ()).throw(OSError("connection reset")))
    desk.ard_ucp_find("badges")
    out = desk.ard_ucp_buy("kestrel", 2)
    assert "Ordered 2" in out and "its linked record could not be checked (OSError: connection reset). Ask about the order again" in out
    assert "does NOT match" not in out


def test_a_lost_order_answer_is_remembered_not_denied(desk, monkeypatch):
    from ucp import shopper as sh
    monkeypatch.setenv("ARD_APPROVAL", "none")
    monkeypatch.setattr(sh, "buy", lambda *a, **k: (_ for _ in ()).throw(sh.OrderUnknown("no answer")))
    desk.ard_ucp_find("badges")
    assert "may have been placed" in desk.ard_ucp_buy("kestrel", 2)
    out = desk.ard_ucp_order("kestrel")
    assert "may have been placed: its answer was lost" in out and "This window has no order" not in out


def test_a_first_order_that_stands_does_not_hide_a_second_whose_answer_was_lost(desk, monkeypatch):
    from ucp import shopper as sh
    monkeypatch.setenv("ARD_APPROVAL", "none")
    desk.ard_ucp_find("badges")
    assert "Ordered 2" in desk.ard_ucp_buy("kestrel", 2)
    real = sh.buy
    monkeypatch.setattr(sh, "buy", lambda *a, **k: (_ for _ in ()).throw(sh.OrderUnknown("no answer")))
    desk.ard_ucp_find("badges")
    assert "may have been placed" in desk.ard_ucp_buy("kestrel", 1)
    monkeypatch.setattr(sh, "buy", real)
    out = desk.ard_ucp_order("kestrel")
    assert "may have been placed: its answer was lost" in out and "has not marked order ord_" in out


def test_an_order_with_no_code_is_noted_not_agreed_and_its_line_says_no_agreement(desk, tmp_path):
    notes = []
    _buy(_store(notes))
    assert notes[0]["agreed"] is False
    checkout.note_order(checkout.orders_path(tmp_path, "kestrel"), notes[0])
    line, = desk._ucp_order_lines(types.SimpleNamespace(home=tmp_path, name="kestrel"))
    assert line.endswith(NO_AGREEMENT) and "counts that deal once" not in line


def test_an_order_placed_with_the_sellers_agreed_price_code_is_noted_agreed_and_its_line_says_the_deal_counts_once(desk, tmp_path):
    notes = []
    st = _store(notes)
    v = st.catalog.variant("badges-200")
    deal = "deal-0123456789ab"
    code = checkout.issue_code(st._codes, st.catalog, "1" * 64, "badges-200", 1, v["price_cents"] - 1000, deal)
    call = lambda tool, args: getattr(st, tool)(args, "1" * 64)  # noqa: E731
    offer = shopper.Offer("alder", "badges-200", "badges-200-default", v["title"], v["price_cents"], "USD")
    p = shopper.buy(call, offer, 1, CARD, v["price_cents"] - 1000, TERMS["digest"], PLAT, [st.merchant_jwk, st.records.jwk()], approved=True,
                    agreement=shopper.Agreement(code, deal), read=_read(st))
    assert p.deal_id == deal and notes[0]["agreed"] is True and notes[0]["deal_id"] == deal
    checkout.note_order(checkout.orders_path(tmp_path, "kestrel"), notes[0])
    line, = desk._ucp_order_lines(types.SimpleNamespace(home=tmp_path, name="kestrel"))
    assert line.endswith(CARD_SAYS_ONCE) and NO_AGREEMENT not in line


def test_a_notice_written_twice_gives_one_line(desk, tmp_path):
    note = {"order_id": "ord_dup", "deal_id": None, "lines": [["badges", 1]], "total": 100, "agreed": False}
    for _ in range(2):
        checkout.note_order(checkout.orders_path(tmp_path, "kestrel"), note)
    assert len(desk._ucp_order_lines(types.SimpleNamespace(home=tmp_path, name="kestrel"))) == 1


def test_a_notice_whose_agreed_is_not_a_boolean_is_skipped(tmp_path):
    path = checkout.orders_path(tmp_path, "kestrel")
    checkout.note_order(path, {"order_id": "bad", "lines": [], "total": 1, "agreed": "yes"})
    checkout.note_order(path, {"order_id": "ok", "lines": [], "total": 1, "agreed": True})
    assert [n["order_id"] for n in checkout.read_orders(path)] == ["ok"]
