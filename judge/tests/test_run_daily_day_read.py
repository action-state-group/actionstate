"""judge/run_daily.py reads a case book's records only when its day needs them (evidencebook#2477).

A report runs run_daily.py once per day of its period, and each run used to read every record of every book, even on
a day no case falls on. read_day_shelf skips the books that day does not need; the run's output and what it writes
stay what the full read gave, and a report reads every book of its period once, strictly, first (`--check-shelf`).
Over judge/tests/fake_case_shelf.py, as judge/tests/test_cron_day_rule.py runs the cron skills.

    python3 -m unittest discover -s tests -p 'test_run_daily_day_read.py'
"""
import contextlib
import datetime
import hashlib
import io
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge"), str(ROOT / "judge" / "tests")]
import run_daily  # noqa: E402
from case_shelf import read_shelf  # noqa: E402
from test_cron_day_rule import HISTORICAL, IMPORTED, JUDGE, NEXT, SPEC, ticket  # noqa: E402

EMPTY_DAY = "2026-09-15"  # no case's first source row, and no record committed on it
CONV_DAY = "2026-09-20"   # only a conversation Capsule was committed on it
FAKE = ROOT / "judge" / "tests" / "fake_case_shelf.py"


def late_conversation_ticket(task_id):
    """A book whose source row is on 2026-08-01 and whose import was committed 2026-08-02, but whose conversation
    Capsule was committed on CONV_DAY: that day's Close covers only that record, and only reading the book finds it."""
    case, records = ticket(task_id, "2026-08-01", "2026-08-02")
    for record in records:
        if record["kind"] == "capsule":
            record["committed_at"] = f"{CONV_DAY}T08:00:00Z"
    return case, records


class DayRead(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        self.books = dict([ticket(1, HISTORICAL, IMPORTED), ticket(2, IMPORTED, IMPORTED), late_conversation_ticket(3)])
        self.late = next(c for c in self.books if "task-3" in c)
        self.state = {"books": self.books, "profile_book": [], "bundles": {}, "closes": {}, "seals": 0}
        self.calls = self.tmp / "calls.log"

    def ctl(self, state_file):
        ctl = self.tmp / f"capsulectl-{state_file.stem}"
        ctl.write_text(f"#!/bin/sh\necho \"$@\" >> {self.calls}\nexec {sys.executable} {FAKE} \"$@\"\n")
        ctl.chmod(0o755)
        return str(ctl)

    def daily(self, name, day, full_read):
        """run_daily.main over a copy of the shelf, with the day's read or the whole shelf's read (what the run did
        before). Returns (its printed log with its out folder blanked, the shelf it left behind, its run.json bytes)."""
        folder = self.tmp / name
        folder.mkdir()
        shelf = folder / "shelf.json"
        shelf.write_text(json.dumps(self.state))
        out = folder / "runs"
        env = dict(FAKE_SHELF=str(shelf), FAKE_NOW=f"{NEXT}T01:00:00Z", FAKE_FAIL="", XDG_STATE_HOME=str(folder / "state"))
        argv = ["--profile", "p", "--spec", str(SPEC), "--capsulectl", self.ctl(shelf), "--out", str(out),
                "--judge-cmd", JUDGE, "--judge-model-id", "stub-judge/0", "--date", day]
        patches = [mock.patch.dict(os.environ, env)]
        if full_read:
            patches.append(mock.patch.object(run_daily, "read_day_shelf",
                                             lambda ctl, profile, d: read_shelf(ctl, profile, "all", "none", None, strict=False)))
        buffer = io.StringIO()
        with contextlib.ExitStack() as stack, contextlib.redirect_stdout(buffer):
            for p in patches:
                stack.enter_context(p)
            code = run_daily.main(argv)
        self.assertEqual(code, 0, buffer.getvalue())
        run_json = (out / f"day-{day}" / "run.json").read_text().replace(str(out), "OUT")
        return buffer.getvalue().replace(str(out), "OUT"), json.loads(shelf.read_text()), run_json

    def test_every_day_writes_what_the_full_read_wrote(self):
        # A day of a case, the import day (a Close for every book), a day only a conversation Capsule was committed
        # on, a day after all of them, and a day nothing falls on.
        for day in (HISTORICAL, IMPORTED, CONV_DAY, NEXT, EMPTY_DAY):
            with self.subTest(day=day):
                full = self.daily(f"full-{day}", day, True)
                skipped = self.daily(f"skip-{day}", day, False)
                self.assertEqual(skipped, full)

    def days(self, name, first, last, one_process, fail=""):
        """run_daily.main over a copy of the shelf for the days first..last: one `--through` run, or one run per day
        (what report.sh did), stopping at the first that fails. Returns (exit code, stdout, the shelf after, every day's
        run.json, the capsulectl calls)."""
        folder = self.tmp / name
        folder.mkdir()
        shelf = folder / "shelf.json"
        shelf.write_text(json.dumps(self.state))
        out = folder / "runs"
        self.calls.write_text("")
        env = dict(FAKE_SHELF=str(shelf), FAKE_NOW=f"{NEXT}T01:00:00Z", FAKE_FAIL=fail, XDG_STATE_HOME=str(folder / "state"))
        base = ["--profile", "p", "--spec", str(SPEC), "--capsulectl", self.ctl(shelf), "--out", str(out),
                "--judge-cmd", JUDGE, "--judge-model-id", "stub-judge/0"]
        buffer, errors = io.StringIO(), io.StringIO()
        with mock.patch.dict(os.environ, env), contextlib.redirect_stdout(buffer), contextlib.redirect_stderr(errors):
            if one_process:
                code = run_daily.main(base + ["--date", first, "--through", last])
            else:
                code, day = 0, datetime.date.fromisoformat(first)
                while not code and day <= datetime.date.fromisoformat(last):
                    code = run_daily.main(base + ["--date", str(day)])
                    day += datetime.timedelta(days=1)
        runs = {p.parent.name: p.read_text().replace(str(out), "OUT") for p in sorted(out.glob("day-*/run.json"))}
        calls = [l for l in self.calls.read_text().splitlines()]
        self.stderr = errors.getvalue()
        return code, buffer.getvalue().replace(str(out), "OUT"), json.loads(shelf.read_text()), runs, calls

    def test_one_process_for_a_range_writes_what_a_process_per_day_wrote(self):
        # Days with and without a case or a Close, the import day, and a range that ends on a day that has not ended
        # (the second day is refused, as its own run was, and the run stops there).
        for first, last in (("2026-09-18", "2026-09-21"), ("2026-10-06", "2026-10-07"), (HISTORICAL, HISTORICAL),
                            (IMPORTED, NEXT)):
            with self.subTest(first=first, last=last):
                many = self.days(f"many-{first}", first, last, False)
                one = self.days(f"one-{first}", first, last, True)
                self.assertEqual(one[:4], many[:4])
                pins = lambda calls: len([c for c in calls if c.startswith("judge pin")])
                self.assertEqual(pins(one[4]), 1)
                self.assertGreaterEqual(pins(many[4]), pins(one[4]))
                if first != last and last != NEXT:
                    self.assertGreater(pins(many[4]), 1, "a process per day resolves the pin each time")
        failed = self.days("refused", IMPORTED, NEXT, True)
        self.assertEqual(failed[0], 2)
        self.assertEqual(list(failed[3]), [f"day-{IMPORTED}"])

    def test_a_day_that_fails_stops_the_range_and_is_named(self):
        # 2026-09-20 reads the book whose conversation was committed that day; its record cannot be read.
        conv = hashlib.sha256(b"conv-3").hexdigest()
        code, stdout, _, runs, _ = self.days("failing", "2026-09-19", "2026-09-22", True, fail=f"get:{conv}")
        self.assertEqual(code, 2)
        self.assertEqual(list(runs), ["day-2026-09-19"], "the days after the failed one were not run")
        self.assertIn("get failed", stdout)
        self.assertIn("2026-09-20", self.stderr)
        # The same range, a process per day, stops the same way.
        many = self.days("failing-many", "2026-09-19", "2026-09-22", False, fail=f"get:{conv}")
        self.assertEqual((many[0], many[1], list(many[3])), (code, stdout, list(runs)))

    def test_the_spec_and_the_pin_are_read_once_for_the_range(self):
        reads = []
        real = pathlib.Path.read_text
        with mock.patch.object(pathlib.Path, "read_text",
                               lambda self, *a, **k: (reads.append(self) if self == SPEC else None, real(self, *a, **k))[1]):
            self.days("spec-once", "2026-09-18", "2026-09-21", True)
        self.assertEqual(len(reads), 1, "a spec changed between two days is not judged under the first day's pin")

    def test_check_shelf_passes_a_period_no_case_falls_in_and_leaves_that_report_to_run_case_set(self):
        proc, _ = self.check_shelf("", ("2026-01-01", "2026-01-31"))
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(json.loads(proc.stdout)["cases"], 0)

    def test_a_book_whose_conversation_alone_was_committed_on_the_day_still_gets_its_close(self):
        log, shelf, _ = self.daily("conv", CONV_DAY, False)
        self.assertEqual([c["case"] for c in json.loads(log)["closes"]], [self.late])
        covered = shelf["closes"][f"{self.late}|day|{CONV_DAY}"]["covers"]
        self.assertEqual(len(covered), 1)

    def test_a_day_no_case_falls_on_reads_no_conversation_or_report(self):
        self.daily("empty", EMPTY_DAY, False)
        bundles = {line.split()[-1] for line in self.calls.read_text().splitlines() if line.startswith("get ")}
        shelf = json.loads((self.tmp / "empty" / "shelf.json").read_text())
        self.assertLessEqual(bundles, set(shelf["bundles"]), "only the books' bundles were read")
        # The full read of the same day reads every record of every book.
        self.calls.write_text("")
        self.daily("empty-full", EMPTY_DAY, True)
        self.assertGreater(len([l for l in self.calls.read_text().splitlines() if l.startswith("get ")]), len(bundles))

    def check_shelf(self, fail, period=("2026-08-01", "2026-10-31")):
        shelf = self.tmp / "check.json"
        shelf.write_text(json.dumps(self.state))
        env = dict(os.environ, FAKE_SHELF=str(shelf), FAKE_NOW=f"{NEXT}T01:00:00Z", FAKE_FAIL=fail,
                   XDG_STATE_HOME=str(self.tmp / "state"))
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / "run_daily.py"), "--check-shelf", "--profile", "p",
                               "--capsulectl", self.ctl(shelf), "--from", period[0], "--to", period[1]],
                              capture_output=True, text=True, env=env, stdin=subprocess.DEVNULL)
        return proc, json.loads(shelf.read_text())

    def test_check_shelf_fails_on_one_unreadable_record_of_a_book_that_is_not_of_a_day(self):
        conv_of_task_2 = hashlib.sha256(b"conv-2").hexdigest()
        proc, shelf = self.check_shelf(f"get:{conv_of_task_2}")
        self.assertEqual(proc.returncode, 2, proc.stdout + proc.stderr)
        self.assertIn("get failed", json.loads(proc.stdout)["evidence_unavailable"])
        self.assertEqual({k: v for k, v in shelf.items() if k in ("closes",)}, {"closes": {}}, "nothing was closed")

    def test_check_shelf_passes_a_readable_shelf_and_a_day_run_does_not_read_the_off_day_book(self):
        proc, _ = self.check_shelf("")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertEqual(json.loads(proc.stdout)["cases"], 3)
        # The day's own run reads only the books it needs: task 2's conversation is unreadable, and EMPTY_DAY
        # does not touch it (the report's check-shelf is what fails on it, above).
        shelf = self.tmp / "off.json"
        shelf.write_text(json.dumps(self.state))
        env = dict(os.environ, FAKE_SHELF=str(shelf), FAKE_NOW=f"{NEXT}T01:00:00Z",
                   FAKE_FAIL=f"get:{hashlib.sha256(b'conv-2').hexdigest()}", XDG_STATE_HOME=str(self.tmp / "state"))
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / "run_daily.py"), "--profile", "p", "--spec", str(SPEC),
                               "--capsulectl", self.ctl(shelf), "--out", str(self.tmp / "o"), "--judge-cmd", JUDGE,
                               "--judge-model-id", "stub-judge/0", "--date", EMPTY_DAY],
                              capture_output=True, text=True, env=env, stdin=subprocess.DEVNULL)
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
