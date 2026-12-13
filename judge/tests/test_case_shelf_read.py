"""judge/case_shelf.py read_case reads a case's records together, in the records' order (#1080, #817, #830):
the obligations-report job spent most of its time in one `capsulectl get` process after another."""
import pathlib
import sys
import threading
import time
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import case_shelf  # noqa: E402
from case_shelf import REPORT_ACTION, NotJudgeable, read_case  # noqa: E402

CONV = {"case": {"id": "c1"}, "time": "2025-11-03T10:00:00Z"}


def bundle(n_reports):
    records = [{"capsule_id": "conv", "action_id": "p/conversation", "provenance_mode": {"source_asserted_at": "2025-11-03T10:00:00Z"}},
               {"capsule_id": "root", "action_id": "p/case/c1#1"}]
    records += [{"capsule_id": f"r{i}", "action_id": f"{REPORT_ACTION}c1:{i}"} for i in range(n_reports)]
    return {"records": records}


def bodies_of(n_reports):
    out = {"conv": CONV}
    out.update({f"r{i}": {"clause_id": str(i)} for i in range(n_reports)})
    return out


class ReadCase(unittest.TestCase):
    def test_records_are_read_at_the_same_time(self):
        # Two reads must be in flight together, or the barrier times out: a serial reader fails here.
        barrier = threading.Barrier(2, timeout=10)
        bodies = bodies_of(6)

        def fake_payload(ctl, profile, capsule_id):
            if capsule_id in ("r0", "r1"):  # the first two must be in flight together
                barrier.wait()
            return bodies[capsule_id]

        with mock.patch.object(case_shelf, "payload", fake_payload), mock.patch.object(case_shelf, "READ_WORKERS", 2, create=True):
            read_case("ctl", "p", "c1", bundle(6))

    def test_the_result_keeps_the_records_order_and_skips_the_book_s_own_records(self):
        bodies = bodies_of(20)
        asked = []

        def fake_payload(ctl, profile, capsule_id):
            asked.append(capsule_id)
            return bodies[capsule_id]

        with mock.patch.object(case_shelf, "payload", fake_payload):
            conv_id, conv, got, _day = read_case("ctl", "p", "c1", bundle(20))
        self.assertEqual(conv_id, "conv")
        self.assertEqual([i for i, _ in got], [f"r{i}" for i in range(20)] + ["conv"])
        self.assertNotIn("root", asked)  # a record of the book itself is never read

    def test_a_failed_read_is_raised(self):
        def fake_payload(ctl, profile, capsule_id):
            if capsule_id == "r3":
                raise case_shelf.EvidenceUnavailable("get failed")
            return bodies_of(6)[capsule_id]

        with mock.patch.object(case_shelf, "payload", fake_payload):
            with self.assertRaises(case_shelf.EvidenceUnavailable):
                read_case("ctl", "p", "c1", bundle(6))

    def test_a_failure_starts_no_read_that_has_not_begun(self):
        # Two workers: "conv" is slow and r0 fails at once, while "conv" is still out. The reads queued behind r0 must not start,
        # though the caller only sees r0's failure after "conv" returns (results come back in the records' order).
        asked, lock = [], threading.Lock()
        failed = threading.Event()

        def fake_payload(ctl, profile, capsule_id):
            with lock:
                asked.append(capsule_id)
            if capsule_id == "conv":
                failed.wait(5)
                time.sleep(0.3)  # r1 and r2 would have started by now, had they not seen the stop
                return CONV
            if capsule_id == "r0":
                failed.set()
                raise case_shelf.EvidenceUnavailable("get failed")
            return {"clause_id": capsule_id}

        with mock.patch.object(case_shelf, "payload", fake_payload), mock.patch.object(case_shelf, "READ_WORKERS", 2, create=True):
            with self.assertRaises(case_shelf.EvidenceUnavailable):
                read_case("ctl", "p", "c1", bundle(6))
        self.assertEqual(sorted(asked), ["conv", "r0"], asked)

    def test_a_book_with_no_conversation_is_not_judgeable(self):
        with mock.patch.object(case_shelf, "payload", lambda ctl, profile, cid: {"clause_id": "x"}):
            with self.assertRaises(NotJudgeable):
                read_case("ctl", "p", "c1", {"records": [{"capsule_id": "r0", "action_id": f"{REPORT_ACTION}c1:0"}]})


class ReadShelfDays(unittest.TestCase):
    """read_shelf with `days` (the weekly sample's week) reads no record of a book on another day (#817)."""

    def read(self, unreadable=None, days=("2025-11-03",)):
        asked = []

        def fake_bundle(ctl, profile, record):
            day = {"in": "2025-11-03", "out": "2025-11-10"}[record]
            return {"records": [{"capsule_id": f"{record}-conv", "action_id": "p/conversation"}],
                    "disclosures": {"i": {"agent_input": {"record_type": "backfill_import", "statement": {
                        "source_time_span": {"earliest": f"{day}T10:00:00Z"}}}}}}

        def fake_payload(ctl, profile, capsule_id):
            asked.append(capsule_id)
            if capsule_id == f"{unreadable}-conv":
                raise case_shelf.EvidenceUnavailable("get failed")
            return CONV

        sealed = {"cases": [{"case": "a", "record": "in"}, {"case": "b", "record": "out"}]}
        with mock.patch.object(case_shelf, "seal_set", lambda *a: sealed), mock.patch.object(case_shelf, "bundle_of", fake_bundle), \
                mock.patch.object(case_shelf, "payload", fake_payload):
            _, shelf = case_shelf.read_shelf("ctl", "p", "all", "none", "2025-11", strict=False, days=set(days) if days else None)
        return [c.book_case for c in shelf], asked

    def test_only_the_days_books_are_read(self):
        self.assertEqual(self.read(), (["a"], ["in-conv"]))

    def test_without_days_every_book_is_read(self):
        self.assertEqual(self.read(days=None), (["a", "b"], ["in-conv", "out-conv"]))

    def test_an_unreadable_record_outside_the_days_does_not_stop_the_read(self):
        self.assertEqual(self.read(unreadable="out"), (["a"], ["in-conv"]))

    def test_an_unreadable_record_inside_the_days_stops_it(self):
        with self.assertRaises(case_shelf.EvidenceUnavailable):
            self.read(unreadable="in")


if __name__ == "__main__":
    unittest.main()
