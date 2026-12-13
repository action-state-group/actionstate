"""Maya's book is checkpointed on the cadence without a manual ``deal tick`` (evidencebook-skills#1207): the buyer's loop
polls the cadence while a deal step is recent, stops when idle, starts again on a payment, never holds her book or the
loop for a busy payment, and a slow or failing tick never stops it."""
import threading
import time

import pytest

ds = pytest.importorskip("desktop_server")
import flow  # noqa: E402
import party as pt  # noqa: E402


class Maya:
    def __init__(self, fail=False):
        self.ticks, self.fail = [], fail

    def tick(self, deadline=None):
        self.ticks.append(deadline)
        if self.fail:
            raise pt.Refused("capsulectl-deal tick did not finish in time")
        return {}


def session(maya):
    s = object.__new__(ds.Session)
    s.maya, s.active, s.ticked_at, s.pay_lock = maya, time.monotonic(), float("-inf"), threading.Lock()
    return s


def test_a_recent_deal_step_ticks_her_book_within_a_bounded_time():
    m = Maya()
    s = session(m)
    before = time.monotonic()
    s.tick()
    assert len(m.ticks) == 1 and m.ticks[0] <= time.monotonic() + ds.TICK_WAIT_S and m.ticks[0] > before


def test_the_cadence_is_polled_no_more_often_than_the_poll_interval():
    m = Maya()
    s = session(m)
    s.tick()
    s.tick()
    assert len(m.ticks) == 1
    s.ticked_at -= ds.TICK_POLL_S
    s.tick()
    assert len(m.ticks) == 2


def test_a_fresh_boot_with_a_small_monotonic_clock_does_not_count_as_a_recent_write(monkeypatch):
    m = Maya()
    s = session(m)
    s.active = 10.0
    monkeypatch.setattr(ds.time, "monotonic", lambda: 10.0 + flow.ROUTINE_TICKS_S + 1)
    s.tick()
    assert m.ticks == []


def test_an_idle_window_stops_ticking_and_a_deal_step_starts_it_again():
    m = Maya()
    s = session(m)
    s.active -= flow.ROUTINE_TICKS_S + 1
    s.tick()
    assert m.ticks == []
    m.wrote_at = time.monotonic()  # a write to her book (Party.run of a WRITING verb)
    s.tick()
    assert len(m.ticks) == 1


def test_a_failed_tick_is_logged_by_the_cadence_thread_which_goes_on():
    m = Maya(fail=True)
    m.log = lambda line: m.logged.append(line)
    m.logged = []
    s = session(m)

    class Stop(Exception):
        pass
    sleeps = []

    def sleep(_):
        sleeps.append(1)
        if len(sleeps) == 1:
            s.ticked_at -= ds.TICK_POLL_S  # the next poll is due
            m.fail = False
        else:
            raise Stop
    ds.time, real = type("T", (), {"monotonic": time.monotonic, "sleep": staticmethod(sleep)}), ds.time
    try:
        with pytest.raises(Stop):
            s._cadence()
    finally:
        ds.time = real
    assert len(m.ticks) == 2 and m.logged and "keeping your book's checkpoints" in m.logged[0]


@pytest.mark.parametrize("verb,restarts", [("statement", True), ("receive", True), ("dispute", True), ("report", False),
                                            ("tick", False), ("history", False),
                                            ("admit", True), ("check", True), ("ruling", True)])
def test_a_write_to_her_book_by_any_step_restarts_the_cadence_and_a_read_does_not(verb, restarts):
    """A late delivery, a seller's statement or a dispute is a write like a payment's: the party sees the verb, not the caller."""
    p = object.__new__(pt.Party)
    p._lock = threading.Lock()
    p.ctl = type("C", (), {"run": staticmethod(lambda *a: {})})()
    p.run(verb)
    assert (p.wrote_at > 0) is restarts


def test_a_slow_tick_is_over_by_its_deadline_through_the_timed_path():
    """Party.tick(deadline) goes through run_by, which gives up waiting for the book's lock at the deadline."""
    p = object.__new__(pt.Party)
    p._lock = threading.Lock()
    p.run = lambda *a: pytest.fail("the unbounded run was used")
    p._fed = lambda tick, kind: tick
    p._lock.acquire()  # a payment holds her book
    t0 = time.monotonic()
    with pytest.raises(pt.Refused):
        p.tick(time.monotonic() + 0.2)
    assert time.monotonic() - t0 < 2


def test_a_refused_write_and_a_read_only_form_do_not_restart_the_cadence():
    p = object.__new__(pt.Party)
    p._lock = threading.Lock()

    def refuse(*a):
        raise pt.Refused("refused")
    p.ctl = type("C", (), {"run": staticmethod(refuse)})()
    with pytest.raises(pt.Refused):
        p.run("receive")
    assert p.wrote_at == float("-inf")
    p.ctl = type("C", (), {"run": staticmethod(lambda *a: {})})()
    p.run("ruling", "entries")
    p.run("report")
    assert p.wrote_at == float("-inf")
    p.run("report", "--share")
    assert p.wrote_at > 0
