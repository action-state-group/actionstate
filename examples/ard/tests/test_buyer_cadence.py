"""Maya's book is checkpointed on the cadence without a manual ``deal tick`` (evidencebook-skills#1207): the buyer's loop
polls the cadence for as long as the window is open, never holds her book or the
loop for a busy payment, and a slow or failing tick never stops it."""
import threading
import time

import pytest

ds = pytest.importorskip("desktop_server")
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
    s.maya, s.ticked_at, s.pay_lock = maya, float("-inf"), threading.Lock()
    return s


def test_the_poll_ticks_her_book_within_a_bounded_time():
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


def test_a_window_idle_for_hours_keeps_ticking(monkeypatch):
    """evidencebook#2033: the stamps follow the schedule however long since her last deal step."""
    m = Maya()
    s = session(m)
    s.tick()
    later = time.monotonic() + 24 * 3600
    monkeypatch.setattr(ds.time, "monotonic", lambda: later)
    s.tick()
    assert len(m.ticks) == 2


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
