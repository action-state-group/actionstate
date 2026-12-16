"""judge/run_weekly.py own_records reads the book's own capsules together, in the listing's order (evidencebook#1993):
the weekly run spent minutes in one `capsulectl get` process after another."""
import pathlib
import sys
import threading
import time
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import run_weekly  # noqa: E402


def listing(n):
    return [{"capsule_id": f"c{i}", "record_type": "own_capsule", "appended_at": f"t{i}"} for i in range(n)]


def record(i):
    return {"capsule": {"action_id": f"a{i}"}, "artifacts": [{"name": "payload", "content": {"n": i}}]}


class OwnRecords(unittest.TestCase):
    def read(self, entries, fake_run):
        with mock.patch.object(run_weekly, "list_capsules", lambda ctl, profile: entries), \
                mock.patch.object(run_weekly, "run", fake_run):
            return run_weekly.own_records("ctl", "p")

    def test_reads_are_in_flight_together(self):
        barrier = threading.Barrier(2, timeout=10)  # a serial reader never gets a second read in flight

        def fake_run(ctl, *args):
            i = int(args[-1][1:])
            if i < 2:
                barrier.wait()
            return record(i)

        self.read(listing(6), fake_run)

    def test_result_keeps_the_listings_order_and_skips_other_records(self):
        entries = listing(20)
        entries.insert(3, {"capsule_id": "x", "record_type": "case_bundle"})
        entries.insert(5, {"capsule_id": "", "record_type": "own_capsule"})
        got = self.read(entries, lambda ctl, *a: record(int(a[-1][1:])))
        self.assertEqual([r[0] for r in got], [f"c{i}" for i in range(20)])
        self.assertEqual(got[4], ("c4", "a4", {"n": 4}, "t4"))

    def test_a_capsule_with_no_readable_payload_is_kept_as_empty(self):
        got = self.read(listing(1), lambda ctl, *a: {"capsule": {"action_id": "a0"}, "artifacts": []})
        self.assertEqual(got, [("c0", "a0", {}, "t0")])
        got = self.read(listing(1), lambda ctl, *a: None)
        self.assertEqual(got, [("c0", None, {}, "t0")])

    def test_a_failed_read_is_raised(self):
        def fake_run(ctl, *args):
            if args[-1] == "c3":
                raise run_weekly.EvidenceUnavailable("c3 unreadable")
            return record(int(args[-1][1:]))

        with self.assertRaises(run_weekly.EvidenceUnavailable):
            self.read(listing(8), fake_run)

    def test_a_failure_stops_the_reads_that_have_not_begun(self):
        # c0 is slow and c1 fails at once: the results are taken in order, so without the stop event the other
        # workers read the whole book while c0 is awaited.
        started = []
        lock = threading.Lock()

        def fake_run(ctl, *args):
            with lock:
                started.append(args[-1])
            if args[-1] == "c0":
                time.sleep(0.5)
            if args[-1] == "c1":
                raise run_weekly.EvidenceUnavailable("c1 unreadable")
            return record(int(args[-1][1:]))

        with self.assertRaises(run_weekly.EvidenceUnavailable):
            self.read(listing(400), fake_run)
        self.assertLess(len(started), 30)


if __name__ == "__main__":
    unittest.main()
