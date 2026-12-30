"""evidencebook-skills#625: a History card (the chat's and the page's) is read from a stamp the witness has taken, so
RUNBOOK steps 8, 13 and 15 never tell the person to ask again in a minute. ``Party.stamp()`` returns when the checkpoint
is cut, not when the witness has taken it; the card waits as the receipt does (``wait_checkpoint``)."""
from __future__ import annotations

import pathlib
import threading

import pytest

import party as pt
import receipt
from test_card_stamp import OwnCard, report


def test_the_card_waits_as_long_as_the_receipt_does():
    assert pt.STAMP_WAIT_S == receipt.PAGE_WAIT_S == 30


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
    path = pages.card_page(Slow(tmp_path, report("withheld")), "Aldermoss Badge Works", rail="simulated", seller=True)
    assert waits == [pt.STAMP_WAIT_S] and path.exists() and "slow" in logged[0]


def test_a_stamp_the_witness_has_not_taken_yet_is_cut_again_until_it_does(monkeypatch):
    """The stamp-not-yet case itself: the first checkpoint is cut and not delivered, the next one is delivered."""
    monkeypatch.setenv("ARD_WITNESS", "public")
    clock = [0.0]
    monkeypatch.setattr(pt.time, "monotonic", lambda: clock[0])
    monkeypatch.setattr(pt.time, "sleep", lambda s: clock.__setitem__(0, clock[0] + s))
    p = pt.Party.__new__(pt.Party)
    p.name, ticks = "x", [{"state": "ticked", "checkpoint": 1, "delivered": []},
                          {"state": "ticked", "checkpoint": 2, "delivered": [2]}]
    p.tick = lambda *a: ticks.pop(0)
    assert p.wait_checkpoint(pt.STAMP_WAIT_S)["delivered"] == [2] and not ticks


def test_with_no_witness_the_wait_ends_at_the_cut_stamp(monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "off")
    p = pt.Party.__new__(pt.Party)
    p.name, ticks = "x", [{"state": "ticked", "checkpoint": 1, "delivered": []}]
    p.tick = lambda *a: ticks.pop(0)  # a second call would raise IndexError: no 30 s of retries
    assert p.wait_checkpoint(pt.STAMP_WAIT_S)["state"] == "ticked"


def test_a_wait_takes_no_stamp_off_the_schedule(monkeypatch):
    """evidencebook#2033: the wait is the cadence's own poll; ``deal tick --now`` is never sent."""
    monkeypatch.setenv("ARD_WITNESS", "public")
    monkeypatch.setattr(pt.time, "sleep", lambda s: None)
    verbs, answers = [], iter([{"state": "not_due"}, {"state": "ticked", "checkpoint": 1, "delivered": [1]}])
    p = pt.Party.__new__(pt.Party)
    p.name, p.dir = "x", pathlib.Path("/nowhere/x")
    p.run = lambda *a: verbs.append(a) or next(answers)
    monkeypatch.setattr(pt.feeds, "stamp", lambda *a: None)
    assert p.wait_checkpoint(1)["checkpoint"] == 1 and verbs == [("tick",), ("tick",)]


def test_a_checkpoint_another_threads_poll_cut_after_the_wait_began_ends_it(monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "public")
    monkeypatch.setattr(pt.time, "sleep", lambda s: None)
    p = pt.Party.__new__(pt.Party)
    p.name = "x"

    def tick(*a):
        p._cut = (pt.time.monotonic(), {"state": "ticked", "checkpoint": 4, "delivered": [4]})
        return {"state": "not_due"}
    p.tick = tick
    assert p.wait_checkpoint(1)["checkpoint"] == 4


def _waited(monkeypatch, tick):
    """``wait_checkpoint`` for a party whose every tick prints ``tick``'s next answer."""
    monkeypatch.setenv("ARD_WITNESS", "public")
    clock = [0.0]
    monkeypatch.setattr(pt.time, "monotonic", lambda: clock[0])
    monkeypatch.setattr(pt.time, "sleep", lambda s: clock.__setitem__(0, clock[0] + s))
    p = pt.Party.__new__(pt.Party)
    p.name, p.tick, p.log = "x", lambda *a: tick(), lambda line: None
    return p.wait_checkpoint(pt.STAMP_WAIT_S)


def _tick(**row):
    return {"state": "ticked", "checkpoint": 5, "delivered": [], "pending": [{"checkpoint": 1, **row}]}


BACKOFF = _tick(reason="witness_timeout", not_tried_this_run=True)
BUDGET = _tick(reason="not_attempted", not_tried_this_run=True)  # never sent yet: this run's time ran out
FAILED = _tick(reason="witness_timeout")  # sent this run, and not taken


def test_a_stamp_that_only_waits_for_its_next_try_does_not_blame_a_slow_witness(monkeypatch):
    """#692: the log said the witness took no stamp while nothing was being sent to it."""
    with pytest.raises(pt.WitnessWaiting, match="waits for its next try"):
        _waited(monkeypatch, lambda: BACKOFF)
    assert not issubclass(pt.WitnessWaiting, pt.WitnessSlow)


#: an older checkpoint delivered this run, then the next one (tried before) skipped for want of time
SENT_THEN_SKIPPED = {**BACKOFF, "delivered": [1]}


@pytest.mark.parametrize("ticks", [[BUDGET], [FAILED], [FAILED, BACKOFF], [SENT_THEN_SKIPPED]],
                         ids=["budget spent", "a failed try", "mixed", "one delivered, then out of time"])
def test_a_wait_that_sent_or_may_still_send_is_a_slow_witness(monkeypatch, ticks):
    left = list(ticks)
    with pytest.raises(pt.WitnessSlow):
        _waited(monkeypatch, lambda: left.pop(0) if len(left) > 1 else left[0])


def _clocked(monkeypatch):
    monkeypatch.setenv("ARD_WITNESS", "public")
    clock = [0.0]
    monkeypatch.setattr(pt.time, "monotonic", lambda: clock[0])
    monkeypatch.setattr(pt.time, "sleep", lambda s: clock.__setitem__(0, clock[0] + s))
    p = pt.Party.__new__(pt.Party)
    p.name, p.log = "x", lambda line: None
    return p, clock


@pytest.mark.parametrize("bound", ["until", "deadline"])
def test_a_callers_own_bound_ends_the_wait_and_its_polls(monkeypatch, bound):
    """A request's end (hosted) or an answer's bound (the desktop's activity) is not passed by a cadence interval."""
    p, clock = _clocked(monkeypatch)
    polls = []
    p.tick = lambda deadline=None: polls.append(deadline) or {"state": "not_due"}
    if bound == "deadline":
        p.deadline = 10.0
    with pytest.raises(pt.WitnessWaiting):
        p.wait_checkpoint(30, **({"until": 10.0} if bound == "until" else {}))
    assert clock[0] == 10.0 and set(polls) == {10.0}


def test_a_delivery_another_threads_poll_saw_later_ends_the_wait(monkeypatch):
    p, _ = _clocked(monkeypatch)
    answers = iter([{"state": "ticked", "checkpoint": 3, "delivered": []}])

    def tick():
        out = next(answers, None)
        if out is None:  # another thread's poll delivered checkpoint 3; this one's own finds nothing due
            p._delivered, out = 3, {"state": "not_due"}
        return out
    p.tick = tick
    assert p.wait_checkpoint(5)["state"] == "not_due"


def test_a_party_whose_window_is_closing_waits_no_longer(monkeypatch):
    p, _ = _clocked(monkeypatch)
    p.stopping = threading.Event()
    p.stopping.set()
    p.tick = lambda: pytest.fail("polled after the stop")
    with pytest.raises(pt.Refused, match="closing"):
        p.wait_checkpoint(30)


def test_a_bound_already_passed_polls_and_pauses_no_more(monkeypatch):
    p, clock = _clocked(monkeypatch)
    p.tick = lambda deadline=None: pytest.fail("polled past the bound")
    with pytest.raises(pt.WitnessWaiting, match="no time was left"):
        p.wait_checkpoint(30, until=0.0)
    assert clock[0] == 0.0
