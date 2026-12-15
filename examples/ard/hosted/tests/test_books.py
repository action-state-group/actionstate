# SPDX-License-Identifier: Apache-2.0
import threading
import time
from pathlib import Path

import pytest

import books as bk
import state
from test_state import make_home

K1, K2, K3 = "a" * 64, "b" * 64, "c" * 64


class FakeAgent:
    def __init__(self, home: Path):
        self.home, self.rounds, self.closed = home, 0, False

    def round(self):
        self.rounds += 1

    def close(self):
        self.closed = True


def provider(tmp_path, store=None, **kw):
    store = store or state.LocalStore(tmp_path / "bucket")
    if store.get("base/alder.tar") is None:
        make_home(tmp_path / "seed")
        state.Book(store, "alder", tmp_path / "seed").publish_base()
    root = kw.pop("root", tmp_path / "inst1")
    kw.setdefault("mode", "fork")  # most of this file tests the per-guest book design
    return bk.BookProvider(store, "alder", root, FakeAgent, **kw), store


def write_deal(home: Path, deal: str):
    def work(h):
        (h / "stage" / "wire" / "alder" / f"{deal}.offer.json").write_text("{}")
    return work


def has(p, key, deal):
    e = p._loaded[key]
    return (e.book.home / "stage" / "wire" / "alder" / f"{deal}.offer.json").is_file()


def short_join_for(monkeypatch, p, stalls):
    """Join only the bounded call ``stalls(fn)`` picks for 0.05 s; every other bounded call (exists, restore, commit, stale) keeps the
    real ROUND_JOIN_S. A short join for all of them wedged the setup on a loaded runner instead of the stall under test (#576).
    Returns the list the picked calls are appended to, so a test can check the wedge came from the stall."""
    real, picked = p._bounded, []

    def bounded(fn, deadline):
        if not stalls(fn):
            return real(fn, deadline)
        picked.append(fn)
        with monkeypatch.context() as m:
            m.setattr(bk, "ROUND_JOIN_S", 0.05)
            return real(fn, deadline)
    monkeypatch.setattr(p, "_bounded", bounded)
    return picked


@pytest.fixture
def release():
    """The event a stalled worker waits on, without a timeout: set when the test ends, pass or fail, so the worker is still blocked
    whenever the request checks it, however slow the machine (#576)."""
    ev = threading.Event()
    yield ev
    ev.set()


def test_two_guests_have_separate_books(tmp_path):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    p.serve(K2, True, write_deal(None, "deal-00000002"))
    assert has(p, K1, "deal-00000001") and not has(p, K1, "deal-00000002")
    assert has(p, K2, "deal-00000002") and not has(p, K2, "deal-00000001")
    assert store.get(f"fork/alder/{K1}.tar") and store.get(f"fork/alder/{K2}.tar")
    assert store.get("base/alder.tar")[1] == 1  # the base is never rewritten


def test_a_key_without_a_book_makes_none_unless_it_binds(tmp_path):
    p, store = provider(tmp_path)
    with pytest.raises(bk.NoBook):
        p.serve(K1, False, lambda h: None)
    assert store.get(f"fork/alder/{K1}.tar") is None


def test_state_survives_a_restart_between_handoffs(tmp_path):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    p2, _ = provider(tmp_path, store, root=tmp_path / "inst2")  # a new instance: nothing loaded
    p2.serve(K1, False, lambda h: None)
    assert has(p2, K1, "deal-00000001")


def test_nothing_is_snapshotted_when_nothing_changed(tmp_path):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    g = store.generation(f"fork/alder/{K1}.tar")
    p.serve(K1, False, lambda h: None)
    assert store.generation(f"fork/alder/{K1}.tar") == g


def test_a_losing_instance_answers_unavailable_and_reloads(tmp_path):
    store = state.LocalStore(tmp_path / "bucket")
    a, _ = provider(tmp_path, store, root=tmp_path / "A")
    b, _ = provider(tmp_path, store, root=tmp_path / "B")
    a.serve(K1, True, write_deal(None, "deal-00000001"))
    b.serve(K1, False, lambda h: None)  # B loads generation 1
    a.serve(K1, False, write_deal(None, "deal-00000002"))  # A writes generation 2
    # B's next request first sees the object changed and reloads, so it serves A's state, never a stale one
    b.serve(K1, False, lambda h: None)
    assert has(b, K1, "deal-00000002")
    # a write racing past the stale check loses at the snapshot: nothing is acknowledged
    e = b._loaded[K1]
    a.serve(K1, False, write_deal(None, "deal-00000003"))
    orig = e.book.stale
    e.book.stale = lambda: False  # B believes it is current
    with pytest.raises(bk.Unavailable):
        b.serve(K1, False, write_deal(None, "deal-00000004"))
    e.book.stale = orig
    b.serve(K1, False, lambda h: None)  # the next request loads what is committed
    assert has(b, K1, "deal-00000003") and not has(b, K1, "deal-00000004")  # reloaded, B's write discarded


def test_eviction_is_lossless_and_bounded(tmp_path, monkeypatch):
    monkeypatch.setattr(bk, "MAX_LOADED", 2)
    t = [0.0]
    p, store = provider(tmp_path, clock=lambda: t[0])
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    t[0] = 1
    p.serve(K2, True, write_deal(None, "deal-00000002"))
    with pytest.raises(bk.Busy):  # nobody has been idle for EVICT_IDLE_S yet
        p.serve(K3, True, write_deal(None, "deal-00000003"))
    t[0] = 1000
    p.serve(K3, True, write_deal(None, "deal-00000003"))
    assert K1 not in p._loaded and len(p._loaded) == 2
    p.serve(K1, False, lambda h: None)  # K1 comes back from the bucket with its deal
    assert has(p, K1, "deal-00000001")


def test_new_book_gate_refuses_a_new_guest_but_not_a_returning_one(tmp_path):
    allowed = [True]
    p, _ = provider(tmp_path, new_book_allowed=lambda addr: allowed[0])
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    allowed[0] = False
    with pytest.raises(bk.Busy):
        p.serve(K2, True, write_deal(None, "deal-00000002"))
    p.serve(K1, True, write_deal(None, "deal-00000005"))  # K1 has a book: not a new one


def test_a_busy_book_answers_busy(tmp_path, monkeypatch):
    monkeypatch.setattr(bk, "LOCK_WAIT_S", 0.05)
    p, _ = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    started, release = threading.Event(), threading.Event()

    def slow(h):
        started.set()
        release.wait(5)
    t = threading.Thread(target=lambda: p.serve(K1, False, slow))
    t.start()
    started.wait(5)
    with pytest.raises(bk.Busy):
        p.serve(K1, False, lambda h: None)
    release.set()
    t.join()


def test_a_stalled_round_wedges_the_instance(tmp_path, monkeypatch, release):
    stopped = []
    p, _ = provider(tmp_path, on_wedged=lambda: stopped.append(1))
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    stall = p._loaded[K1].agent.round = lambda: release.wait()
    picked = short_join_for(monkeypatch, p, lambda fn: fn is stall)
    with pytest.raises(bk.Wedge):  # answered as an error (503), then the instance exits
        p.serve(K1, False, lambda h: None)
    assert stopped == [1] and picked == [stall]
    with pytest.raises(bk.Unavailable):
        p.serve(K2, True, write_deal(None, "deal-00000002"))  # a wedged instance serves nothing


def test_two_first_calls_for_one_new_key_make_one_book(tmp_path):
    p, store = provider(tmp_path)
    errs = []

    def go(deal):
        try:
            p.serve(K1, True, write_deal(None, deal))
        except Exception as exc:  # noqa: BLE001
            errs.append(exc)
    ts = [threading.Thread(target=go, args=(f"deal-0000000{i}",)) for i in (1, 2)]
    [t.start() for t in ts]
    [t.join() for t in ts]
    assert not errs and has(p, K1, "deal-00000001") and has(p, K1, "deal-00000002")
    assert len(p._loaded) == 1


def test_polling_does_not_grow_the_book(tmp_path):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    home = p._loaded[K1].book.home
    tmp = home / "alder" / "tmp"
    tmp.mkdir(parents=True, exist_ok=True)
    old = tmp / "0123456789ab-card-shared.json"
    marker_target = tmp / "0123456789ab-agree.json"  # a verb's output that a step marker names: never deleted
    old.write_text("{}")
    marker_target.write_text("{}")
    import os
    os.utime(old, (1, 1))
    os.utime(marker_target, (1, 1))
    g = store.generation(f"fork/alder/{K1}.tar")
    for _ in range(5):
        (tmp / f"{time.time_ns() % 10**12:012x}-card-shared.json").write_text("{}")  # what each publication leaves
        p.serve(K1, False, lambda h: None)
    assert not old.exists() and marker_target.exists()  # an old card bundle is deleted, a marker's file is not
    assert store.generation(f"fork/alder/{K1}.tar") == g  # and tmp churn alone is not a state change


def test_shared_mode_gives_every_key_one_book(tmp_path):
    p, store = provider(tmp_path, mode="shared")
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    p.serve(K2, False, write_deal(None, "deal-00000002"))
    assert len(p._loaded) == 1 and store.get("live/alder.tar")
    assert has(p, "shared", "deal-00000001") and has(p, "shared", "deal-00000002")


def test_the_mode_is_validated(tmp_path):
    with pytest.raises(ValueError):
        provider(tmp_path, mode="both")


def test_a_book_is_never_evicted_between_being_picked_and_locked(tmp_path, monkeypatch):
    monkeypatch.setattr(bk, "MAX_LOADED", 1)
    t = [0.0]
    p, store = provider(tmp_path, clock=lambda: t[0])
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    t[0] = 1000  # K1 is long idle
    name, e = p._pin(K1)  # a request for K1 has picked its book but not yet locked it
    with pytest.raises(bk.Busy, match="^busy"):
        p.serve(K2, True, write_deal(None, "deal-00000002"))  # eviction skips the pinned book
    assert p._loaded[K1] is e
    p._unpin(name, e)


def test_a_failed_snapshot_is_committed_by_the_next_request_and_acknowledged_by_none_before(tmp_path, monkeypatch):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    real = store.put
    store.put = lambda *a, **k: (_ for _ in ()).throw(OSError("upload failed"))
    with pytest.raises(bk.CommitFailed):  # the guest is not told it worked
        p.serve(K1, False, write_deal(None, "deal-00000002"))
    store.put = real
    p.serve(K1, False, lambda h: None)  # the next request commits what the failed one left (a retry of the write is idempotent)
    p2, _ = provider(tmp_path, store, root=tmp_path / "inst2")
    p2.serve(K1, False, lambda h: None)
    assert has(p2, K1, "deal-00000001") and has(p2, K1, "deal-00000002")


def test_a_book_over_its_byte_budget_is_refused_and_not_stored(tmp_path, monkeypatch):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    monkeypatch.setattr(bk, "MAX_BOOK_BYTES", 10)
    g = store.generation(f"fork/alder/{K1}.tar")
    with pytest.raises(state.TooLarge):
        p.serve(K1, False, write_deal(None, "deal-00000002"))
    assert store.generation(f"fork/alder/{K1}.tar") == g


def test_an_expired_book_is_not_remade_by_a_call_that_continues_a_deal(tmp_path):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    (tmp_path / "bucket" / f"fork__alder__{K1}.tar").unlink()  # the lifecycle rule deleted it
    (tmp_path / "bucket" / f"fork__alder__{K1}.tar.gen").unlink()
    with pytest.raises(bk.NoBook):
        p.serve(K1, False, lambda h: None)
    p.serve(K1, True, write_deal(None, "deal-00000009"))  # a new binding call starts a new book from the base
    assert has(p, K1, "deal-00000009") and not has(p, K1, "deal-00000001")


def test_an_exception_in_the_round_is_not_acknowledged_or_stored(tmp_path):
    p, store = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    g = store.generation(f"fork/alder/{K1}.tar")

    def boom():
        raise RuntimeError("step blew up")
    p._loaded[K1].agent.round = boom
    with pytest.raises(RuntimeError):
        p.serve(K1, False, write_deal(None, "deal-00000002"))
    assert store.generation(f"fork/alder/{K1}.tar") == g  # the partial write was not committed


def test_a_wedged_instance_keeps_its_lock_and_serves_nothing_more(tmp_path, monkeypatch, release):
    monkeypatch.setattr(bk, "LOCK_WAIT_S", 0.05)
    p, store = provider(tmp_path, on_wedged=lambda: None)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    stall = p._loaded[K1].agent.round = lambda: release.wait()
    picked = short_join_for(monkeypatch, p, lambda fn: fn is stall)
    with pytest.raises(bk.Wedge):
        p.serve(K1, False, lambda h: None)
    assert picked == [stall]
    e = p._loaded[K1]
    assert e.lock.locked() and e.agent is not None  # nothing was closed or wiped under the live worker
    with pytest.raises(bk.Unavailable):
        p.serve(K1, False, lambda h: None)


def test_a_stalled_load_wedges_instead_of_outliving_the_request(tmp_path, monkeypatch, release):
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()

    class Slow(FakeAgent):
        def __init__(self, home):
            release.wait()
            super().__init__(home)
    p = bk.BookProvider(store, "alder", tmp_path / "i", Slow, mode="fork", on_wedged=lambda: None)
    # the agent is built in a lambda that calls make_agent: only that call is joined short, so restore and the first commit are not
    picked = short_join_for(monkeypatch, p, lambda fn: "make_agent" in getattr(getattr(fn, "__code__", None), "co_names", ()))
    with pytest.raises(bk.Wedge):
        p.serve(K1, True, write_deal(None, "deal-00000001"))
    assert len(picked) == 1 and p.wedged


def test_a_failed_first_request_refunds_the_allowance(tmp_path):
    charged = []
    p, store = provider(tmp_path, new_book_allowed=lambda a: charged.append(a) or True,
                        new_book_refund=lambda a: charged.remove(a))
    store.put = lambda *a, **k: (_ for _ in ()).throw(OSError("upload failed"))
    with pytest.raises(bk.CommitFailed):
        p.serve(K1, True, write_deal(None, "deal-00000001"), "9.9.9.9")
    assert charged == []  # nothing charged for a book that was never stored

def test_a_request_that_finds_the_instance_wedged_after_waiting_releases_the_lock(tmp_path):
    p, _ = provider(tmp_path, on_wedged=lambda: None)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    e = p._loaded[K1]
    e.lock.acquire()
    result = []
    t = threading.Thread(target=lambda: result.append(_serve_catch(p)))
    t.start()
    time.sleep(0.1)
    p.wedged = True  # set while the second request waits for the lock
    e.lock.release()
    t.join(5)
    assert isinstance(result[0], bk.Unavailable) and not e.lock.locked()


def _serve_catch(p):
    try:
        return p.serve(K1, False, lambda h: None)
    except Exception as exc:  # noqa: BLE001
        return exc


def test_no_work_starts_once_the_deadline_has_passed(tmp_path, monkeypatch):
    p, _ = provider(tmp_path)
    p.serve(K1, True, write_deal(None, "deal-00000001"))
    monkeypatch.setattr(bk, "REQUEST_S", -1)
    with pytest.raises(bk.Unavailable):
        p.serve(K1, False, lambda h: None)
    assert not p.wedged  # nothing was running: this is not a wedge


def test_a_failed_request_cannot_remove_an_entry_another_request_loaded(tmp_path):
    p, _ = provider(tmp_path)
    name, e = p._pin(K1)       # a first request pins the new entry, which has no agent yet
    name2, e2 = p._pin(K1)     # a second request pins it too, loads it and finishes successfully
    assert e is e2
    e.agent = FakeAgent(Path("."))
    p._unpin(name2, e2)
    p._unpin(name, e)          # the first (failed) request's pin is the last: the loaded entry stays
    assert p._loaded.get(K1) is e


def test_what_building_the_agent_stamped_is_committed_even_if_the_request_then_fails(tmp_path):
    """A cold instance's agent stamps at construction (the witness's chain moves on). If a refused request then threw that away, the
    book would be behind the witness for good: the stamp is committed before the work runs."""
    class Stamps(FakeAgent):
        def __init__(self, home):
            super().__init__(home)
            (home / "alder" / "stamped-at-construction").write_text("checkpoint 137")
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()
    p = bk.BookProvider(store, "alder", tmp_path / "i1", Stamps, mode="shared")

    def refused(h):
        raise ValueError("refused")
    with pytest.raises(ValueError):
        p.serve(K1, True, refused)
    p2 = bk.BookProvider(store, "alder", tmp_path / "i2", FakeAgent, mode="shared")  # the next instance
    p2.serve(K1, False, lambda h: None)
    assert (p2._loaded["shared"].book.home / "alder" / "stamped-at-construction").read_text() == "checkpoint 137"


def test_a_book_that_could_not_be_saved_after_a_stamp_is_kept_and_committed_by_the_next_request(tmp_path):
    """The agent's construction stamped (the witness's chain moved on) and the bucket refused the write: throwing the book away would
    put it behind the witness for good. It is kept, and committed first by the next request."""
    class Stamps(FakeAgent):
        def __init__(self, home):
            super().__init__(home)
            (home / "alder" / "stamped-at-construction").write_text("checkpoint 137")
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()
    p = bk.BookProvider(store, "alder", tmp_path / "i1", Stamps, mode="shared")
    real, calls = store.put, []

    def flaky(*a, **k):  # the claim (the first write) goes through; the write after the stamp does not
        calls.append(1)
        if len(calls) > 1:
            raise OSError("bucket down")
        return real(*a, **k)
    store.put = flaky
    with pytest.raises(bk.CommitFailed):
        p.serve(K1, True, lambda h: None)
    assert p._loaded["shared"].dirty and (p._loaded["shared"].book.home / "alder" / "stamped-at-construction").is_file()  # kept
    store.put = real  # the bucket is back
    p.serve(K1, False, lambda h: None)  # the next request commits it first
    p2 = bk.BookProvider(store, "alder", tmp_path / "i2", FakeAgent, mode="shared")
    p2.serve(K1, False, lambda h: None)
    assert (p2._loaded["shared"].book.home / "alder" / "stamped-at-construction").read_text() == "checkpoint 137"


def test_a_lost_race_still_reloads_what_the_other_instance_wrote(tmp_path):
    """Only a lost race wipes the book: a commit that fails for another reason keeps it (the test above)."""
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()
    a = bk.BookProvider(store, "alder", tmp_path / "A", FakeAgent, mode="shared")
    a.serve(K1, True, write_deal(None, "deal-00000001"))
    assert not a._loaded["shared"].dirty


def test_the_generation_is_claimed_before_the_agent_stamps(tmp_path):
    """Two cold instances restore the same generation: the one that loses the claim must never have stamped, or the witness could take
    its chain while the bucket keeps the other's."""
    built = []

    class Stamps(FakeAgent):
        def __init__(self, home):
            super().__init__(home)
            built.append(home)
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()
    a = bk.BookProvider(store, "alder", tmp_path / "A", Stamps, mode="shared")
    b = bk.BookProvider(store, "alder", tmp_path / "B", Stamps, mode="shared")
    entry_b = b._pin(K1)[1]
    restore = entry_b.book.restore

    def restore_then_a_claims():
        which = restore()  # B restored the base ...
        a.serve(K1, True, lambda h: None)  # ... and before B's claim, A claimed the book and stamped
        return which
    entry_b.book.restore = restore_then_a_claims
    n_before = len(built)
    with pytest.raises(bk.Unavailable):
        b._locked(K1, True, lambda h: None, "", entry_b, b.clock() + 100)
    assert len(built) == n_before + 1  # only A's agent was built: B lost the claim and never built its own, so it never stamped


def test_a_dirty_book_whose_generation_another_instance_took_is_reloaded_not_retried_for_ever(tmp_path):
    class Stamps(FakeAgent):
        def __init__(self, home):
            super().__init__(home)
            (home / "alder" / "stamped").write_text("x")
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()
    a = bk.BookProvider(store, "alder", tmp_path / "A", Stamps, mode="shared")
    real, calls = store.put, []

    def flaky(*x, **k):
        calls.append(1)
        if len(calls) > 1:
            raise OSError("down")
        return real(*x, **k)
    store.put = flaky
    with pytest.raises(bk.CommitFailed):
        a.serve(K1, True, lambda h: None)
    store.put = real
    b = bk.BookProvider(store, "alder", tmp_path / "B", FakeAgent, mode="shared")
    b.serve(K1, True, write_deal(None, "deal-00000001"))  # another instance commits meanwhile
    a.serve(K1, False, lambda h: None)  # a's dirty commit loses: it reloads b's book and carries on
    assert not a._loaded["shared"].dirty and (a._loaded["shared"].book.home / "stage" / "wire" / "alder" / "deal-00000001.offer.json").is_file()


def test_a_refused_stamp_is_not_committed_and_the_instance_reloads_the_bucket(tmp_path):
    """The witness refuses this book's checkpoint (it forked from the witness's chain): 503, nothing committed, the book the bucket holds is
    what the next request sees."""
    store = state.LocalStore(tmp_path / "bucket")
    make_home(tmp_path / "seed")
    state.Book(store, "alder", tmp_path / "seed").publish_base()

    class Refuses(FakeAgent):
        def round(self):
            if (self.home / "alder" / "marker").exists():
                raise bk.StampRefused("refused")
    a = bk.BookProvider(store, "alder", tmp_path / "A", Refuses, mode="shared")
    a.serve(K1, True, write_deal(None, "deal-00000001"))  # committed
    gen = a._loaded["shared"].book.gen

    def work(h):
        (h / "alder" / "marker").write_text("x")
        write_deal(None, "deal-00000002")(h)
    with pytest.raises(bk.StampRefused):
        a.serve(K1, False, work)
    b = bk.BookProvider(store, "alder", tmp_path / "B", FakeAgent, mode="shared")
    b.serve(K1, False, lambda h: None)
    assert gen  # (the first commit stored the book)
    wire = b._loaded["shared"].book.home / "stage" / "wire" / "alder"
    assert (wire / "deal-00000001.offer.json").is_file() and not (wire / "deal-00000002.offer.json").exists()  # the refused write was never stored


def test_what_then_finds_after_the_commit_is_raised_and_the_book_stays_committed(tmp_path):
    p, store = provider(tmp_path)
    with pytest.raises(ValueError, match="rejected leg"):
        p.serve(K1, True, write_deal(None, "deal-00000001"), then=lambda home: ValueError("rejected leg"))
    p2, _ = provider(tmp_path, store, root=tmp_path / "inst2")
    p2.serve(K1, False, lambda h: None)
    assert has(p2, K1, "deal-00000001")  # the round was committed before it was reported: nothing is lost or retried
    assert p.serve(K1, False, lambda h: "ok", then=lambda home: None) == "ok"
