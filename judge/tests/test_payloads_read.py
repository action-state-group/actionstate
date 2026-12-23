"""judge/capsulectl_calls.py payloads reads capsules together, in the given order (evidencebook#2710)."""
import pathlib
import sys
import threading
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import capsulectl_calls  # noqa: E402


def record(i):
    return {"artifacts": [{"name": "payload", "content": {"n": i}}]}


class Payloads(unittest.TestCase):
    def read(self, ids, fake_run):
        with mock.patch.object(capsulectl_calls, "run", fake_run):
            return capsulectl_calls.payloads("ctl", "p", ids)

    def test_reads_are_in_flight_together_and_keep_the_order(self):
        barrier = threading.Barrier(2, timeout=10)  # a serial reader never gets a second read in flight

        def fake_run(ctl, *args):
            i = int(args[-1])
            if i < 2:
                barrier.wait()
            return record(i)

        got = self.read([str(i) for i in range(30)], fake_run)
        self.assertEqual(got, [{"n": i} for i in range(30)])

    def test_the_first_failed_read_is_raised_and_no_read_starts_after_it(self):
        started = []

        def fake_run(ctl, *args):
            started.append(args[-1])
            raise capsulectl_calls.EvidenceUnavailable("no")

        with self.assertRaises(capsulectl_calls.EvidenceUnavailable):
            self.read([str(i) for i in range(200)], fake_run)
        self.assertLess(len(started), 200)


if __name__ == "__main__":
    unittest.main()
