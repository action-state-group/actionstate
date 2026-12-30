"""Steps 8 to 11 of the RUNBOOK need no retyping when the witness is slow (evidencebook-skills#630): the tools wait for
the stamp, and what is still pending after the wait is said as what is pending."""
import re
import threading
import time
from pathlib import Path
from types import SimpleNamespace

import pytest

ds = pytest.importorskip("desktop_server")
import flow  # noqa: E402
import party as pt  # noqa: E402
import receipt  # noqa: E402
import screens  # noqa: E402

ROOT = Path(__file__).resolve().parents[1]
NAMES = {"buyer": "Maya", "seller": "Kestrelwick Badge Works"}
AT = "2026-11-30T12:00:00Z"
ENTERED = "entered it; the entry is time-stamped by witness.example"
PENDING = [{"party": "buyer", "state": "entered", "words": ENTERED, "ruling_witnessed_at": ""},
           {"party": "seller", "state": "entered_unwitnessed", "words": "entered it; the entry is not time-stamped yet",
            "ruling_witnessed_at": ""}]
SETTLED = [{"party": "buyer", "state": "entered", "words": ENTERED, "ruling_witnessed_at": AT},
           {"party": "seller", "state": "entered", "words": ENTERED, "ruling_witnessed_at": AT}]


@pytest.fixture(autouse=True)
def witness_named(monkeypatch):
    # the suite runs with ARD_WITNESS=off (conftest); these tests are about a run whose witness is named (evidencebook#1756)
    monkeypatch.setenv("ARD_WITNESS", "public")


def case(ruled: bool, deal="deal-0123456789abcdef"):
    return {"deal_id": deal, "asked_at": AT, "ruling": {"ruling": "r" * 64, "against": "seller", "value": "not_met"}
            if ruled else None, "decision": None, "answers": ["buyer", "seller"], "parties": NAMES}


@pytest.mark.parametrize("rows,settled", [
    ([], False), (SETTLED[:1], False), (PENDING, False), (SETTLED, True),
    ([SETTLED[0], {**SETTLED[1], "state": "entered_unwitnessed"}], False),
    ([SETTLED[0], {**SETTLED[1], "state": "not_entered"}], False)])
def test_entries_are_settled_only_with_both_books_the_rulings_stamp_and_both_entries_stamped(rows, settled):
    assert flow.entries_settled(rows) is settled


class Adj:
    """An adjudicator whose cases and entries come from the lists given, one per read; the last repeats."""

    def __init__(self, cases, entries):
        self._cases, self._entries, self.reads, self.logged = list(cases), list(entries), 0, []

    def cases(self):
        return self._cases.pop(0) if len(self._cases) > 1 else self._cases[0]

    def entries(self, c, deadline=None):
        self.reads += 1
        got = self._entries.pop(0) if len(self._entries) > 1 else self._entries[0]
        if isinstance(got, Exception):
            raise got
        return got

    @property
    def party(self):
        return self

    def log(self, line):
        self.logged.append(line)


def activity(monkeypatch, a, wait=5.0):
    monkeypatch.setattr(ds, "_adjudicator", lambda: a)
    monkeypatch.setattr(ds, "ENTRY_WAIT_S", wait)
    monkeypatch.setattr(ds, "ENTRY_EVERY_S", 0)
    monkeypatch.setattr(flow, "case_names", lambda c: NAMES)
    return ds.ard_case_activity()


def test_the_entries_wait_for_the_stamps_and_the_first_answer_has_them(monkeypatch):
    a = Adj([[case(True)]], [PENDING, PENDING, SETTLED])
    out = activity(monkeypatch, a)
    assert a.reads == 3
    assert "the ruling was time-stamped by" in out and "Maya: entered it; the entry is time-stamped" in out, out
    assert "not time-stamped yet" not in out


def test_a_refused_read_in_the_wait_is_tried_again_and_logged(monkeypatch):
    """Codex's round 1: pending, then capsulectl refuses once, then settled: the wait goes on and prints the lines."""
    a = Adj([[case(True)]], [PENDING, pt.Refused("capsulectl did not finish in 90s"), SETTLED])
    out = activity(monkeypatch, a)
    assert "Maya: entered it; the entry is time-stamped" in out and len(a.logged) == 1, out


def test_a_read_that_stays_refused_says_so_and_names_the_log(monkeypatch):
    a = Adj([[case(True)]], [pt.Refused("capsulectl did not finish in 90s")])
    out = activity(monkeypatch, a, wait=0)
    assert "the entries could not be read just now; the cause is in this window's log" in out
    assert "ask" not in out.lower() and a.logged


def test_a_ruling_still_on_its_way_is_waited_for_by_the_entries_too(monkeypatch):
    """Codex's plan review: step 9's wait can end before the ruling is sealed; step 11 must not answer 'no ruling yet'."""
    a = Adj([[case(False)], [case(False)], [case(True)]], [SETTLED])
    out = activity(monkeypatch, a)
    assert "no ruling yet" not in out and "Maya: entered it" in out, out


def test_a_stamp_that_never_comes_says_what_is_pending_and_promises_no_retry(monkeypatch):
    a = Adj([[case(True)]], [PENDING])
    out = activity(monkeypatch, a, wait=0)
    assert "the ruling is not time-stamped yet" in out and "the entry is not time-stamped yet" in out, out
    assert "ask" not in out.lower() and "once it has" not in out and "show once" not in out


def test_no_case_asked_and_no_ruling_answers_at_once(monkeypatch):
    a = Adj([[{**case(False), "asked_at": ""}]], [SETTLED])
    assert activity(monkeypatch, a).strip() == "no ruling yet" and a.reads == 0


def test_a_case_that_needs_a_person_is_not_waited_for(monkeypatch):
    decision = {"needs_person": "the seller's latest statement says met", "answers": case(False)["answers"]}
    a = Adj([[{**case(False), "decision": decision}]], [SETTLED])
    slept = []

    def sleep(seconds):
        slept.append(seconds)
        raise AssertionError("waited for a case that needs a person")
    monkeypatch.setattr(ds, "time", SimpleNamespace(monotonic=lambda: 0.0, sleep=sleep))
    assert activity(monkeypatch, a, wait=100).strip() == "no ruling yet" and not slept


def test_the_case_view_waits_for_a_missing_answer(monkeypatch):
    seen = []

    class A:
        def cases(self):
            seen.append(1)
            return [{**case(len(seen) > 2), "answers": ["buyer"]}]
    monkeypatch.setattr(ds.time, "sleep", lambda s: None)
    out = ds._settle(A(), A().cases())
    assert out[0]["ruling"] and len(seen) >= 3


class SellerParty:
    def __init__(self, fail=None):
        self.calls, self.logged, self.fail = [], [], fail
        self.dir = Path("/nonexistent")

    def wait_checkpoint(self, seconds=0, say=None, witness=True, until=None):
        self.calls.append(seconds)
        if self.fail:
            raise self.fail
        return {}

    def log(self, line):
        self.logged.append(line)

    def notes(self, kind):
        return []

    def card_bundle(self, shared):
        return "card.json"


@pytest.mark.parametrize("fail", [None, pt.WitnessSlow("the witness took no stamp within 30 s")])
def test_the_seller_activity_waits_for_a_stamp_before_it_reads_and_a_slow_one_never_hides_the_card(monkeypatch, fail):
    sel = flow.SellerAgent.__new__(flow.SellerAgent)
    import threading
    sel.log, sel._lock, sel.label, sel.name, sel.home = [], threading.Lock(), "Kestrelwick Badge Works", "kestrel", Path("/x")
    sel.party = SellerParty(fail)
    order = []
    monkeypatch.setattr(ds, "seller", lambda: sel)
    monkeypatch.setattr(flow, "rulings_entered", lambda p: order.append("rulings") or {})
    monkeypatch.setattr(flow, "read_card", lambda b: order.append("card") or (
        {"outcomes": {"of": 10, "held": 10, "did_not_hold": 0, "undecided": 0}}, {"anchor_time": AT}, None))
    sel.party.wait_checkpoint = (lambda f: lambda seconds=0, say=None, witness=True, until=None: order.append("stamp") or f(seconds))(
        sel.party.wait_checkpoint)
    out = ds.ard_seller_activity()
    assert order[0] == "stamp" and order.index("stamp") < order.index("rulings") < order.index("card"), order
    assert sel.party.calls == [pt.STAMP_WAIT_S]
    assert "your History card, as of your checkpoint at" in out
    assert bool(sel.party.logged) is bool(fail)


def test_the_seller_activity_waits_for_the_rulings_stamp_to_arrive(monkeypatch):
    """Codex's round 1: a taken checkpoint does not bring the adjudicator's stamped ruling; the tool waits for it."""
    import threading
    sel = flow.SellerAgent.__new__(flow.SellerAgent)
    sel.log, sel._lock, sel.label, sel.name, sel.home = [], threading.Lock(), "Kestrelwick Badge Works", "kestrel", Path("/x")
    sel.party = SellerParty()
    reads = []

    def rulings(p):
        reads.append(1)
        return {"deal-fedcba9876543210": AT if len(reads) >= 3 else ""}
    monkeypatch.setattr(ds, "seller", lambda: sel)
    monkeypatch.setattr(ds, "ENTRY_EVERY_S", 0)
    monkeypatch.setattr(flow, "rulings_entered", rulings)
    monkeypatch.setattr(pt, "witnessed", lambda: True)  # with no witness no stamp is waited for (#1135)
    monkeypatch.setattr(receipt, "read_report", lambda p, d, until=None: {"report": {"rows": []}})
    monkeypatch.setattr(screens, "ruled_for_seller", lambda rep, stamped, rec: [f"stamped at {stamped!r}"])
    monkeypatch.setattr(flow, "delivery_record", lambda p, d: None)
    monkeypatch.setattr(flow, "read_card", lambda b: (
        {"outcomes": {"of": 10, "held": 10, "did_not_hold": 0, "undecided": 0}}, {"anchor_time": AT}, None))
    out = ds.ard_seller_activity()
    assert len(reads) == 3 and f"stamped at {AT!r}" in out, out


def test_the_runbook_steps_8_to_11_never_tell_the_presenter_to_ask_again():
    """The closed-Kestrelwick scenario's deadline wait (two minutes after the request) is its own demonstration, not
    recovery typing, so only the Runs 8 to 11 text is read."""
    text = (ROOT / "RUNBOOK.md").read_text()
    parts = [text[text.index("### Run 8."):text.index("### Run 12.")]]
    for part in parts:
        # "when you ask again" (the seller list does not update on its own) is how the window works, not a retry
        assert not re.search(r"wait a minute|ask the same question again|ask `Show my History card\.` again|"
                             r"ask again a minute later|and ask again", part), re.findall(r".{40}(?:wait a minute|and ask again).{20}", part)


def test_no_runbook_line_promises_a_later_read_or_a_page_asked_for_again():
    """Sherlock2 on PR 650: the passive form of the same promise, and step 15's page line, go too."""
    text = (ROOT / "RUNBOOK.md").read_text()
    for phrase in ("the next time it is read it counts it", "ask for the page again a minute later",
                   "about 45 seconds", "wait and ask again"):
        assert phrase not in text, phrase


def test_the_seller_tool_has_one_bound_for_the_checkpoint_and_the_rulings_stamp(monkeypatch):
    """Sherlock2 on PR 650: the checkpoint wait and the stamp wait share ENTRY_WAIT_S, so a ruling whose stamp never
    comes ends the whole tool at the bound, not a bound after the checkpoint wait."""
    import threading
    assert ds.ENTRY_WAIT_S >= 60 > 46  # above the 46 s the witness took under load (#370)
    clock = SimpleNamespace(now=0.0)
    sel = flow.SellerAgent.__new__(flow.SellerAgent)
    sel.log, sel._lock, sel.label, sel.name, sel.home = [], threading.Lock(), "Kestrelwick Badge Works", "kestrel", Path("/x")
    sel.party = SellerParty()
    sel.party.wait_checkpoint = lambda seconds=0, say=None, witness=True, until=None: clock.__setattr__("now", clock.now + 30) or {}
    monkeypatch.setattr(ds, "time", SimpleNamespace(monotonic=lambda: clock.now,
                                                    sleep=lambda s: clock.__setattr__("now", clock.now + max(s, 1))))
    monkeypatch.setattr(ds, "seller", lambda: sel)
    monkeypatch.setattr(flow, "rulings_entered", lambda p: {"deal-fedcba9876543210": ""})
    monkeypatch.setattr(receipt, "read_report", lambda p, d, until=None: {"report": {"rows": []}})
    monkeypatch.setattr(screens, "ruled_for_seller", lambda rep, stamped, rec: ["ruled"])
    monkeypatch.setattr(flow, "delivery_record", lambda p, d: None)
    monkeypatch.setattr(flow, "read_card", lambda b: (
        {"outcomes": {"of": 10, "held": 10, "did_not_hold": 0, "undecided": 0}}, {"anchor_time": AT}, None))
    ds.ard_seller_activity()
    assert clock.now <= ds.ENTRY_WAIT_S + 1, clock.now


def test_the_seller_activity_waits_for_a_ruling_that_arrived_to_be_entered(monkeypatch):
    """evidencebook-skills#1127: the ruling file is here but the window's agent enters it a moment later."""
    import threading
    sel = flow.SellerAgent.__new__(flow.SellerAgent)
    sel.log, sel._lock, sel.label, sel.name, sel.home = [], threading.Lock(), "Kestrelwick Badge Works", "kestrel", Path("/x")
    sel.party = SellerParty()
    sel.party.name = "kestrel"
    reads = []

    def rulings(p):
        reads.append(1)
        return {"deal-fedcba9876543210": AT} if len(reads) >= 3 else {}
    monkeypatch.setattr(flow.wire, "pending", lambda home, name, kind: [("deal-fedcba9876543210", Path("/x/r"))])
    monkeypatch.setattr(ds, "seller", lambda: sel)
    monkeypatch.setattr(ds, "ENTRY_EVERY_S", 0)
    monkeypatch.setattr(flow, "rulings_entered", rulings)
    monkeypatch.setattr(receipt, "read_report", lambda p, d, until=None: {"report": {"rows": []}})
    monkeypatch.setattr(screens, "ruled_for_seller", lambda rep, stamped, rec: ["ruled"])
    monkeypatch.setattr(flow, "delivery_record", lambda p, d: None)
    monkeypatch.setattr(flow, "read_card", lambda b: (
        {"outcomes": {"of": 10, "held": 10, "did_not_hold": 0, "undecided": 0}}, {"anchor_time": AT}, None))
    out = ds.ard_seller_activity()
    assert len(reads) >= 3 and "ruling on deal fedcba98: ruled" in out, out


def test_the_activity_skips_the_stamp_wait_when_an_arrived_ruling_never_enters(monkeypatch):
    """The wait for entry and the checkpoint share one bound (#1127)."""
    import threading
    sel = flow.SellerAgent.__new__(flow.SellerAgent)
    sel.log, sel._lock, sel.label, sel.name, sel.home = [], threading.Lock(), "Kestrelwick Badge Works", "kestrel", Path("/x")
    sel.party = SellerParty()
    sel.party.name = "kestrel"
    monkeypatch.setattr(flow.wire, "pending", lambda home, name, kind: [("deal-fedcba9876543210", Path("/x/r"))])
    monkeypatch.setattr(ds, "seller", lambda: sel)
    monkeypatch.setattr(ds, "ENTRY_EVERY_S", 0)
    monkeypatch.setattr(ds, "ENTRY_WAIT_S", 1)  # less than one stamp try: no stamp is started
    monkeypatch.setattr(flow, "rulings_entered", lambda p: {})
    monkeypatch.setattr(flow, "await_entry", lambda *a: None)
    monkeypatch.setattr(flow, "read_card", lambda b: (
        {"outcomes": {"of": 10, "held": 10, "did_not_hold": 0, "undecided": 0}}, {"anchor_time": AT}, None))
    out = ds.ard_seller_activity()
    assert sel.party.calls == [] and "your History card" in out, out


def test_the_wait_is_not_stretched_by_the_pause_between_reads(monkeypatch):
    a = Adj([[case(True)]], [PENDING])
    monkeypatch.setattr(ds, "_adjudicator", lambda: a)
    monkeypatch.setattr(ds, "ENTRY_WAIT_S", 0.2)
    monkeypatch.setattr(ds, "ENTRY_EVERY_S", 30)
    monkeypatch.setattr(flow, "case_names", lambda c: NAMES)
    began = time.monotonic()
    out = ds.ard_case_activity()
    assert time.monotonic() - began < 5 and a.reads == 1 and "could not be read" not in out, out


def _slow_party(tmp_path):
    """A party whose capsulectl-deal hangs on ``ruling`` and answers anything else."""
    p = pt.Party(tmp_path, "adjudicator")
    binary = tmp_path / "capsulectl-deal"
    binary.write_text('#!/bin/sh\ncase "$*" in *ruling*) exec sleep 30;; esac\necho \'{"ok": true}\'\n')
    binary.chmod(0o755)
    p.ctl.binary = str(binary)
    return p


@pytest.mark.parametrize("held_s", [0.0, 0.8])
def test_a_slow_read_ends_at_the_deadline_and_leaves_the_lock_free(tmp_path, held_s):
    """evidencebook-skills#1192: also when waiting for the lock used most of the time."""
    p = _slow_party(tmp_path)
    holding = threading.Event()

    def hold():
        with p._lock:
            holding.set()
            time.sleep(held_s)

    other = threading.Thread(target=hold)
    other.start()
    holding.wait()
    began = time.monotonic()
    with pytest.raises(pt.Refused, match="did not finish in time"):
        p.run_by(began + 1.2, "ruling", "entries")
    assert time.monotonic() - began < 4
    other.join()
    assert p.run("deal", "list") == {"ok": True}  # a ruling can still be sent


def test_a_lock_held_past_the_deadline_refuses_without_running(tmp_path):
    p = _slow_party(tmp_path)
    release, holding = threading.Event(), threading.Event()

    def hold():
        with p._lock:
            holding.set()
            release.wait(10)

    other = threading.Thread(target=hold)
    other.start()
    holding.wait()
    began = time.monotonic()
    with pytest.raises(pt.Refused, match="did not finish in time"):
        p.run_by(began + 0.3, "ruling", "entries")
    assert time.monotonic() - began < 3
    release.set()
    other.join()


def test_a_slow_case_does_not_hide_what_another_case_read(monkeypatch):
    """The slow case comes first: it uses only its share of the wait, and the other case's entries are still shown."""
    slow, quick = case(True, "deal-aaaaaaaaaaaa"), case(True, "deal-bbbbbbbbbbbb")

    class Two(Adj):
        def entries(self, c, deadline=None):
            self.reads += 1
            if c["deal_id"] == slow["deal_id"]:
                time.sleep(max(0.0, deadline - time.monotonic()))
                raise pt.Refused("capsulectl-deal ruling did not finish in time")
            assert deadline - time.monotonic() > 0.05, "the quick case was left no time"
            return SETTLED

    out = activity(monkeypatch, Two([[slow, quick]], [SETTLED]), wait=0.6)
    assert "deal aaaaaaaa: the entries could not be read just now" in out and "Maya: entered it" in out, out
