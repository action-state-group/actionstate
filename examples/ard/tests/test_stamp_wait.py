"""evidencebook-skills#625: a History card (the chat's and the page's) is read from a stamp the witness has taken, so
RUNBOOK steps 8, 13 and 15 never tell the person to ask again in a minute. ``Party.stamp()`` returns when the checkpoint
is cut, not when the witness has taken it; the card waits as the receipt does (``wait_checkpoint``)."""
from __future__ import annotations

import pytest

import party as pt
import receipt
from test_card_stamp import OwnCard, report


def test_the_card_waits_as_long_as_the_receipt_does():
    assert pt.STAMP_WAIT_S == receipt.PAGE_WAIT_S == 30


def _tool(monkeypatch, party, role="maya"):
    import desktop_server as ds
    import flow

    monkeypatch.setattr(ds, "ROLE", role)
    monkeypatch.setattr(ds, "_own", lambda: (party, "Maya"))
    monkeypatch.setattr(ds, "session", lambda: type("S", (), {"deals": [], "pack": None})())
    monkeypatch.setattr(ds, "_ceilings", lambda pack: {})
    monkeypatch.setattr(ds.screens, "limit_line", lambda *a: "limit")
    monkeypatch.setattr(ds.packs, "starting", lambda: None)
    monkeypatch.setattr(flow, "read_card", lambda b: ({"outcomes": {"of": 2, "held": 2, "did_not_hold": 0}},
                                                      {"anchor_time": "2026-11-25T22:00:00Z"}, None))
    return ds


class Maya:
    """A buyer's party that records the order of its calls."""

    def __init__(self, wait):
        self.calls, self.wait, self.logged = [], wait, []
        self.dir = None

    def wait_checkpoint(self, seconds=0, say=None):
        self.calls.append(("wait_checkpoint", seconds))
        return self.wait()

    def stamp(self):  # the card must not stop at the cut: a bare stamp is not the witness's
        self.calls.append(("stamp",))

    def card_bundle(self, shared):
        self.calls.append(("card_bundle", shared))
        return "card.json"

    def log(self, line):
        self.logged.append(line)

    def notes(self, record_type=""):
        return []  # no spending limit sealed


def test_the_card_is_read_after_the_witness_took_the_stamp(monkeypatch):
    p = Maya(lambda: {"state": "ticked"})
    out = _tool(monkeypatch, p).ard_show_card()
    assert p.calls == [("wait_checkpoint", pt.STAMP_WAIT_S), ("card_bundle", True)], p.calls
    assert "ask again" not in out and "Your own History card, as of your checkpoint at" in out and "Maya" not in out


def test_a_witness_that_takes_no_stamp_in_time_still_shows_the_card_and_the_log_says_why(monkeypatch):
    def slow():
        raise pt.WitnessSlow("Action State's witness took no stamp within 30 s")
    p = Maya(slow)
    out = _tool(monkeypatch, p).ard_show_card()
    assert [c[0] for c in p.calls] == ["wait_checkpoint", "card_bundle"]  # read from the last checkpoint, not refused
    assert "took no stamp" in p.logged[0] and "ask again" not in out


def test_the_card_page_waits_for_the_witness_then_draws_and_a_slow_witness_still_draws(monkeypatch, tmp_path):
    import pages

    monkeypatch.setattr(pages, "home", lambda: tmp_path)
    monkeypatch.setitem(pages.SAMPLE_DEALS, "alder", 1)
    (tmp_path / "sample-held-from").write_text(str(int(pages._when("2026-11-25T18:00:00Z").timestamp())))
    waits, logged = [], []

    class Slow(OwnCard):
        def wait_checkpoint(self, seconds=0, say=None):
            waits.append(seconds)
            raise pt.WitnessSlow("slow")

        def log(self, line):
            logged.append(line)
    path = pages.card_page(Slow(tmp_path, report("withheld")), "Alder Print Co.", rail="simulated", seller=True)
    assert waits == [pt.STAMP_WAIT_S] and path.exists() and "slow" in logged[0]


def test_the_receipt_line_for_a_stamp_the_witness_has_not_taken_promises_no_retry(monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "public")
    line = receipt.witness_line({"status": "withheld", "reason": "no witness receipt is held for this checkpoint yet"},
                                "Maya")
    assert "ask again" not in line and line.endswith("has not taken Maya's latest stamp.")


def test_a_stamp_the_witness_has_not_taken_yet_is_cut_again_until_it_does(monkeypatch):
    """The stamp-not-yet case itself: the first checkpoint is cut and not delivered, the next one is delivered."""
    monkeypatch.setenv("ARD_WITNESS", "public")
    clock = [0.0]
    monkeypatch.setattr(pt.time, "monotonic", lambda: clock[0])
    monkeypatch.setattr(pt.time, "sleep", lambda s: clock.__setitem__(0, clock[0] + s))
    p = pt.Party.__new__(pt.Party)
    p.name, ticks = "x", [{"state": "ticked", "checkpoint": 1, "delivered": []},
                          {"state": "ticked", "checkpoint": 2, "delivered": [2]}]
    p.stamp = lambda *a: ticks.pop(0)
    assert p.wait_checkpoint(pt.STAMP_WAIT_S)["delivered"] == [2] and not ticks


def test_a_sellers_card_waits_for_the_stamp_too(monkeypatch):
    p = Maya(lambda: {"state": "ticked"})
    ds = _tool(monkeypatch, p, role="kestrel")
    monkeypatch.setattr(ds.flow, "deals_made", lambda party: 0)
    monkeypatch.setattr(ds, "_real", lambda: False)
    out = ds.ard_show_card()
    assert p.calls[0] == ("wait_checkpoint", pt.STAMP_WAIT_S) and out.startswith("Your own History card"), out
    assert "REFUSED" not in out, out  # a seller's card also reads its own kept disputes (#826)


def test_with_no_witness_the_wait_ends_at_the_cut_stamp(monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    p = pt.Party.__new__(pt.Party)
    p.name, ticks = "x", [{"state": "ticked", "checkpoint": 1, "delivered": []}]
    p.stamp = lambda *a: ticks.pop(0)  # a second call would raise IndexError: no 30 s of retries
    assert p.wait_checkpoint(pt.STAMP_WAIT_S)["state"] == "ticked"


def test_the_first_checkpoint_of_a_wait_is_the_steps_and_each_one_cut_again_is_a_retry(monkeypatch):  # #728
    kinds, ticks = [], iter([{"state": "ticked", "checkpoint": 1, "delivered": []},
                             {"state": "ticked", "checkpoint": 2, "delivered": []},
                             {"state": "ticked", "checkpoint": 3, "delivered": [3]}])
    monkeypatch.setattr(pt, "witnessed", lambda: True)
    monkeypatch.setattr(pt.time, "sleep", lambda s: None)

    class P:
        def stamp(self, kind="deal"):
            kinds.append(kind)
            return next(ticks)

        def log(self, line):
            pass
    pt.Party.wait_checkpoint(P(), 600)
    assert kinds == ["deal", "retry", "retry"], kinds
