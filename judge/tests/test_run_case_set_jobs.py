"""judge/run_case_set.py --jobs: cases are judged and sealed together, results taken in the shelf's order (#1080, #817, #830)."""
import argparse
import pathlib
import sys
import tempfile
import threading
import time
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import run_case_set  # noqa: E402
from capsulectl_calls import EvidenceUnavailable  # noqa: E402


class Case:
    def __init__(self, n):
        self.book_case, self.conv_id, self.day = f"book{n}", f"conv{n}", "2025-11-03"
        self.conv = {"case": {"id": f"c{n}"}}
        self.bodies = [(f"conv{n}", self.conv)]


def collect_with(jobs, judge, n=4):
    shelf = [Case(i) for i in range(n)]
    args = argparse.Namespace(profile="p", reuse_only=False, jobs=jobs, cases="all", payloads="none", period=None,
                              judge_cmd="j", judge_timeout=1)
    spec = {"contract": "c", "clauses": []}
    with mock.patch.object(run_case_set, "effective_model_id", return_value="m"), \
            mock.patch.object(run_case_set, "build_pin_input", return_value={}), \
            mock.patch.object(run_case_set, "describe_judge", return_value="d"), \
            mock.patch.object(run_case_set, "judge_pin_digest", return_value="pin"), \
            mock.patch.object(run_case_set, "require_pin_for_judged_clauses"), \
            mock.patch.object(run_case_set, "run", return_value={"Operator": "op"}), \
            mock.patch.object(run_case_set, "read_shelf", return_value=({}, shelf)), \
            mock.patch.object(run_case_set, "case_id_of", side_effect=lambda c: c["id"]), \
            mock.patch.object(run_case_set, "judge_case", side_effect=judge), \
            mock.patch.object(run_case_set, "seal_set", return_value={"cases": [{"case": f"book{i}", "record": f"rec{i}"} for i in range(n)]}):
        return run_case_set.collect("ctl", args, spec, "work")


def judge_args(ctl, profile, book_case, *rest):
    return book_case


class Jobs(unittest.TestCase):
    def test_cases_are_judged_at_the_same_time(self):
        barrier = threading.Barrier(2, timeout=10)  # a serial run never gets a second case in flight

        def judge(*a):
            barrier.wait()
            return []

        collect_with(2, judge)

    def test_results_keep_the_shelf_order_and_count(self):
        def judge(ctl, profile, book_case, *rest):
            return [(f"new-{book_case}", {"b": book_case})]

        for jobs in (1, 3):
            _final, _records, bodies, _pin, _pin_input, _days, sealed, _conv = collect_with(jobs, judge)
            self.assertEqual([i for i, _ in bodies],
                             [x for n in range(4) for x in (f"conv{n}", f"new-book{n}")], jobs)
            self.assertEqual(sealed, 4)

    def test_the_first_case_s_failure_is_the_one_raised(self):
        def judge(ctl, profile, book_case, *rest):
            raise EvidenceUnavailable(f"failed {book_case}")

        with self.assertRaisesRegex(EvidenceUnavailable, "failed book0"):
            collect_with(3, judge)

    def test_a_failure_starts_no_case_that_has_not_begun(self):
        started = []

        def judge(ctl, profile, book_case, *rest):
            started.append(book_case)
            if book_case == "book0":
                raise EvidenceUnavailable("failed book0")
            time.sleep(0.3)  # a case under way finishes; the next ones must see the stop
            return []

        with self.assertRaisesRegex(EvidenceUnavailable, "failed book0"):
            collect_with(2, judge, n=8)
        self.assertLessEqual(set(started), {"book0", "book1"}, started)  # book1 may or may not have begun; the other six never do

    def test_jobs_must_be_a_whole_number_of_one_or_more(self):
        for bad in ("0", "-1", "two", ""):
            with self.assertRaises(argparse.ArgumentTypeError, msg=bad):
                run_case_set._jobs(bad)
        self.assertEqual(run_case_set._jobs("4"), 4)


class Together(unittest.TestCase):
    def test_cases_judged_together_never_share_a_request_file_or_a_reference_snapshot(self):
        # Two conversations whose ids share their first 16 characters: each publishes its own request file.
        names = []
        spec = {"contract": "c", "clauses": [{"id": "k" * 300}]}  # a long clause id must not overrun a file name
        with mock.patch.object(run_case_set, "current_reports", return_value={}), \
                mock.patch.object(run_case_set, "reference_snapshot", return_value=({}, {})), \
                mock.patch.object(run_case_set, "case_answers", return_value=({"k" * 300: {}}, set())), \
                mock.patch.object(run_case_set, "build_report", return_value={}), \
                mock.patch.object(run_case_set, "seal_request", return_value={}), \
                mock.patch.object(run_case_set, "judge_reference_files", return_value={}), \
                mock.patch.object(run_case_set, "case_id_of", return_value="c"), \
                mock.patch.object(run_case_set, "publish_into_case", side_effect=lambda *a: names.append(a[-1]) or "id"):
            for conv in ("0123456789abcdef-1", "0123456789abcdef-2"):
                run_case_set.judge_case("ctl", "p", "book", conv, {"case": {}}, [], spec, {}, "pin", {}, "j", "m",
                                        "2025-11-03", "op", "work", ROOT, 1)
        self.assertEqual(len(set(names)), 2, names)
        self.assertTrue(all(len(n) < 100 for n in names), names)

    def test_one_snapshot_of_the_reference_files_is_taken_by_all(self):
        real = run_case_set.hashlib.sha256

        def slow(data=b""):
            time.sleep(0.05)  # widens the window between a miss and the store
            return real(data)

        with tempfile.TemporaryDirectory() as tmp:
            ref = pathlib.Path(tmp) / "policy.md"
            ref.write_text("policy")
            work = pathlib.Path(tmp) / "work"
            results = []
            run_case_set._SNAPSHOTS.clear()
            with mock.patch.object(run_case_set.hashlib, "sha256", slow):
                threads = [threading.Thread(target=lambda: results.append(run_case_set.reference_snapshot({"policy": str(ref)}, work)))
                           for _ in range(6)]
                for t in threads:
                    t.start()
                for t in threads:
                    t.join()
            self.assertEqual(len({r[0]["policy"] for r in results}), 1, results)
            self.assertEqual(len(list(work.glob("reference-files-*"))), 1)


if __name__ == "__main__":
    unittest.main()
