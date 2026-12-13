"""The cron skills' day rule over a case shelf (#833), shown with a ticket imported long after its day.

judge/run_daily.py and judge/run_weekly.py run end to end against judge/tests/fake_case_shelf.py, a stand-in
capsulectl whose clock the test sets (FAKE_NOW), so one test can do what a real shelf needs days for:

- a case belongs to the UTC day of its first source row: the daily run for that day judges it, and its
  report says `period: day:<that day>`; the daily run for the day it was imported does not;
- only the weekly blind sample of that day's week can draw its report;
- a Close covers what its book committed in its period, by commit time: the Close for the ticket's own
  day covers none of its records, the Close for its import day covers its root, import record and
  conversation, and the Close for the day its reports were sealed covers those reports. (That is an
  ordinary late import. A backfill commits at the ticket's stated day, so that day's Close does cover its
  records and says how many are backfilled: evidencebook#1325, shown on the real capsulectl by judge/tests/fresh_env.sh.)

The real capsulectl's behaviour behind these rules (commit-time Close windows, `--from/--to` by the first
source row, idempotent publish) is evidencebook's; judge/tests/fresh_env.sh runs the skills on it.

    python3 -m unittest discover -s tests -p 'test_cron_day_rule.py'
"""
import hashlib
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
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
from case_shelf import judge_pin_digest, read_shelf  # noqa: E402
SPEC = ROOT / "packs" / "tau2-airline-policy" / "compiled" / "compiled.json"
JUDGE = f"{sys.executable} {ROOT / 'judge' / 'tests' / 'stub_judge.py'}"

# The historical ticket's conversation happened on HISTORICAL (ISO week 2026-W36) and it was imported on
# IMPORTED (2026-W41); a contemporaneous ticket happened and was imported on IMPORTED. All three days have
# ended by the real clock, which judge/run_daily.py checks before judging.
HISTORICAL, IMPORTED, NEXT = "2026-09-02", "2026-10-07", "2026-10-08"


def ticket(task_id, happened, imported, placed=False):
    """A case book as `book backfill run --case-books` and `book case publish` leave it: root, import
    record (its rows' first source time) and the conversation Capsule, all committed when imported; with
    `placed`, as a dated backfill leaves it (evidencebook#1325): committed at the ticket's own day, each record
    marked placed."""
    at = f"{happened}T14:30:00Z" if placed else f"{imported}T09:00:00Z"
    hexid = lambda kind: hashlib.sha256(f"{kind}-{task_id}".encode()).hexdigest()
    case = f"urn:tau2:airline:task-{task_id}:trial-0"
    conversation = {"case": {"benchmark": "tau2", "domain": "airline", "task_id": str(task_id), "trial": 0},
                    "agent_interaction": {"messages": [{"role": "user", "content": "Cancel my flight."},
                                                       {"role": "assistant", "content": "Done."}]}}
    records = [
        {"capsule_id": hexid("root"), "action_id": f"p/case/{case}#1", "kind": "root", "committed_at": at},
        {"capsule_id": hexid("import"), "action_id": f"p/case/{case}#2", "kind": "import", "committed_at": at,
         "source_earliest": f"{happened}T14:00:00Z"},
        {"capsule_id": hexid("conv"), "action_id": case, "kind": "capsule", "committed_at": at,
         "timestamp": f"{happened}T14:30:00Z", "body": conversation},
    ]
    return case, [dict(r, placed=True) if placed else r for r in records]


class DayRule(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        books = dict([ticket(1, HISTORICAL, IMPORTED), ticket(2, IMPORTED, IMPORTED)])
        self.historical, self.current = sorted(books)
        self.state = self.tmp / "shelf.json"
        self.state.write_text(json.dumps({"books": books, "profile_book": [], "bundles": {}, "closes": {},
                                          "seals": 0}))
        ctl = self.tmp / "capsulectl"
        ctl.write_text(f"#!/bin/sh\nexec {sys.executable} {ROOT / 'judge' / 'tests' / 'fake_case_shelf.py'} \"$@\"\n")
        ctl.chmod(0o755)
        self.ctl = str(ctl)

    def shelf(self):
        return json.loads(self.state.read_text())

    def run_script(self, script, now, *args, code=0, fail=""):
        env = dict(os.environ, FAKE_SHELF=str(self.state), FAKE_NOW=now, FAKE_FAIL=fail)
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / script), "--profile", "p", "--spec", str(SPEC),
                               "--capsulectl", self.ctl, "--out", str(self.tmp / "runs"), *args],
                              capture_output=True, text=True, env=env, stdin=subprocess.DEVNULL)
        self.assertEqual(proc.returncode, code, proc.stdout + proc.stderr)
        return json.loads(proc.stdout)

    def daily(self, day, now):
        return self.run_script("run_daily.py", now, "--judge-cmd", JUDGE, "--judge-model-id", "stub-judge/0",
                               "--date", day)

    def covered(self, case, day):
        """The records the Close of `case` for `day` covers, by kind."""
        book = {r["capsule_id"]: r for r in self.shelf()["books"][case]}
        close = self.shelf()["closes"][f"{case}|day|{day}"]
        return sorted(book[c]["kind"] if book[c]["kind"] != "capsule" else
                      ("report" if "evaluation-report" in book[c]["action_id"] else "conversation")
                      for c in close["covers"])

    def reports_of(self, case):
        return [r for r in self.shelf()["books"][case] if "evaluation-report" in r["action_id"]]

    def test_a_ticket_imported_after_its_day_belongs_to_its_day(self):
        # The cron's run for the import day, the morning after: it judges the ticket of that day only, and
        # closes both books, since both committed their import and conversation that day.
        run = self.daily(IMPORTED, f"{NEXT}T01:00:00Z")
        self.assertEqual(run["cases"], 1)
        self.assertEqual(self.reports_of(self.historical), [])
        (report,) = self.reports_of(self.current)
        self.assertEqual(report["body"]["period"], f"day:{IMPORTED}")
        self.assertEqual(sorted(c["case"] for c in run["closes"]), sorted([self.current, self.historical]))
        for case in (self.current, self.historical):
            self.assertEqual(self.covered(case, IMPORTED), ["conversation", "import", "root"])
        # An ordinary late import commits at its real time, so nothing in these windows is a backfill's stated day:
        # the run log counts three records per window and none backfilled (a backfilled window says so; fresh_env.sh).
        self.assertEqual((run["window_records"], run["window_backfilled"]), (6, 0))
        self.assertTrue(all((c["window_records"], c["window_backfilled"]) == (3, 0) for c in run["closes"]))

        # The backfill's run for the ticket's own day judges it, and its report says that day. That day's
        # Close covers none of its records: its book was made on IMPORTED.
        run = self.daily(HISTORICAL, f"{NEXT}T02:00:00Z")
        self.assertEqual((run["cases"], run["reports_new"]), (1, 1))
        (report,) = self.reports_of(self.historical)
        self.assertEqual(report["body"]["period"], f"day:{HISTORICAL}")
        self.assertEqual(report["committed_at"][:10], NEXT)
        (close,) = run["closes"]
        self.assertEqual(close["case"], self.historical)
        self.assertEqual(self.covered(self.historical, HISTORICAL), [])
        self.assertGreater(close["window"][0], close["window"][1], "an empty window: from after to")
        self.assertEqual((close["window_records"], close["window_backfilled"]), (0, 0))

        # The reports both runs sealed on NEXT are covered by NEXT's Close, sealed by the run for NEXT.
        run = self.daily(NEXT, "2026-10-09T01:00:00Z")
        self.assertEqual(run["cases"], 0)
        self.assertEqual(sorted(c["case"] for c in run["closes"]), sorted([self.current, self.historical]))
        for case in (self.current, self.historical):
            self.assertIn("report", self.covered(case, NEXT))
            self.assertNotIn("conversation", self.covered(case, NEXT))

    def test_a_dated_backfill_closes_on_its_own_day_and_says_it_is_one(self):
        # A ticket whose records were committed at its own day (a dated backfill): that day's Close covers all
        # three records, and the run log says all three are the backfill's, not records committed that day.
        case, book = ticket(3, HISTORICAL, IMPORTED, placed=True)
        shelf = self.shelf()
        shelf["books"] = {case: book}
        self.state.write_text(json.dumps(shelf))
        run = self.daily(HISTORICAL, f"{NEXT}T01:00:00Z")
        (close,) = run["closes"]
        self.assertEqual(close["window"], [1, 3])
        self.assertEqual((close["window_records"], close["window_backfilled"]), (3, 3))
        self.assertEqual((run["window_records"], run["window_backfilled"]), (3, 3))
        self.assertEqual(self.covered(case, HISTORICAL), ["conversation", "import", "root"])
        # a repeat reads the sealed Close and reports the same
        again = self.daily(HISTORICAL, f"{NEXT}T02:00:00Z")
        self.assertEqual((again["window_records"], again["window_backfilled"]), (3, 3))

    def test_only_its_days_week_samples_it(self):
        self.daily(HISTORICAL, f"{NEXT}T01:00:00Z")
        self.daily(IMPORTED, f"{NEXT}T02:00:00Z")
        (historical,) = [r["capsule_id"] for r in self.reports_of(self.historical)]
        (current,) = [r["capsule_id"] for r in self.reports_of(self.current)]
        for day, drawn, not_drawn in ((HISTORICAL, historical, current), (IMPORTED, current, historical)):
            paused = self.run_script("run_weekly.py", f"{NEXT}T03:00:00Z", "--date", day, code=3)
            manifest = next(r["body"] for r in self.shelf()["profile_book"]
                            if r["body"].get("record_type") == "sample-manifest/v1"
                            and r["body"]["period"] == paused["week"])
            self.assertIn(drawn, manifest["selected"])
            self.assertNotIn(not_drawn, manifest["selected"])
            self.assertEqual(manifest["frame_size"], 1)

    def test_a_rerun_writes_nothing_and_an_open_day_is_refused(self):
        first = self.daily(IMPORTED, f"{NEXT}T01:00:00Z")
        before = self.shelf()
        again = self.daily(IMPORTED, f"{NEXT}T05:00:00Z")
        after = self.shelf()
        self.assertEqual(after["books"], before["books"], "a re-run added a record to a case book")
        self.assertEqual(again["reports"], first["reports"])
        self.assertEqual(again["reports_new"], 0)
        self.assertTrue(all(c["already_closed"] for c in again["closes"]))
        # A day that has not ended by the real clock is refused before anything is read or judged.
        seals = after["seals"]
        refused = self.run_script("run_daily.py", f"{NEXT}T05:00:00Z", "--judge-cmd", JUDGE,
                                  "--judge-model-id", "stub-judge/0", "--date", "2999-01-01", code=2)
        self.assertIn("has not ended", refused["evidence_unavailable"])
        self.assertEqual(self.shelf()["seals"], seals)

    def test_a_book_still_being_imported_is_closed_but_not_judged(self):
        # A third ticket of IMPORTED whose import ran but whose conversation is not published yet.
        state = self.shelf()
        case, records = ticket(3, IMPORTED, IMPORTED)
        state["books"][case] = records[:2]
        self.state.write_text(json.dumps(state))
        run = self.daily(IMPORTED, f"{NEXT}T01:00:00Z")
        self.assertEqual(run["cases"], 1)
        self.assertEqual([c["case"] for c in run["cases_not_judged"]], [case])
        self.assertIn(case, [c["case"] for c in run["closes"]])
        self.assertEqual(self.covered(case, IMPORTED), ["import", "root"])

    def test_an_empty_shelf_is_a_day_with_no_cases(self):
        self.state.write_text(json.dumps({"books": {}, "profile_book": [], "bundles": {}, "closes": {}, "seals": 0}))
        run = self.daily(IMPORTED, f"{NEXT}T01:00:00Z")
        self.assertEqual((run["cases"], run["reports"], run["closes"]), (0, [], []))

    def test_a_repeat_keeps_the_window_and_writes_a_missing_bundle(self):
        first = self.daily(IMPORTED, f"{NEXT}T01:00:00Z")
        for close in first["closes"]:
            pathlib.Path(close["bundle"]).unlink()  # a run stopped after the Close, before its bundle
        again = self.daily(IMPORTED, f"{NEXT}T02:00:00Z")
        for before, after in zip(first["closes"], again["closes"]):
            self.assertEqual((after["record_id"], after["window"]), (before["record_id"], before["window"]))
            self.assertTrue(after["already_closed"])
            self.assertTrue(pathlib.Path(after["bundle"]).exists())


    def test_a_bundle_file_of_another_close_is_replaced_not_handed_over(self):
        first = self.daily(IMPORTED, f"{NEXT}T01:00:00Z")
        a, b = first["closes"]
        pathlib.Path(b["bundle"]).write_text(pathlib.Path(a["bundle"]).read_text())
        again = self.daily(IMPORTED, f"{NEXT}T02:00:00Z")
        for close in again["closes"]:
            self.assertEqual(json.loads(pathlib.Path(close["bundle"]).read_text())["root"], close["record_id"])

    def test_a_shelf_over_the_case_set_limit_says_it_must_change(self):
        run = self.run_script("run_daily.py", f"{NEXT}T01:00:00Z", "--judge-cmd", JUDGE, "--judge-model-id",
                              "stub-judge/0", "--date", IMPORTED, code=2, fail="seal-size")
        self.assertIn("cannot run on this profile until the shelf is changed", run["evidence_unavailable"])
        self.assertIn("nothing was judged or closed", run["evidence_unavailable"])
        self.assertEqual(self.reports_of(self.current), [])

    def test_a_case_that_outgrows_its_record_at_the_closing_seal_completes_the_day_and_says_so(self):
        run = self.run_script("run_daily.py", f"{NEXT}T01:00:00Z", "--judge-cmd", JUDGE, "--judge-model-id",
                              "stub-judge/0", "--date", IMPORTED, fail="closing-seal-case-size")
        self.assertEqual(run["reports_new"], 1)
        self.assertEqual(len(run["closes"]), 2)
        self.assertIn("This run's reports and Closes are sealed", run["shelf_over_limit"])
        self.assertIn("cannot run on this profile until the shelf is changed", run["shelf_over_limit"])
        # The next run is refused at its first seal, saying the same.
        again = self.run_script("run_daily.py", f"{NEXT}T02:00:00Z", "--judge-cmd", JUDGE, "--judge-model-id",
                                "stub-judge/0", "--date", IMPORTED, code=2, fail="closing-seal-case-size")
        self.assertIn("cannot run on this profile until the shelf is changed", again["evidence_unavailable"])

    def test_a_shelf_that_cannot_be_listed_stops_the_day(self):
        run = self.run_script("run_daily.py", f"{NEXT}T01:00:00Z", "--judge-cmd", JUDGE, "--judge-model-id",
                              "stub-judge/0", "--date", IMPORTED, code=2, fail="case-list")
        self.assertIn("book", run["evidence_unavailable"])
        self.assertNotIn("closes", run)
        self.assertEqual(self.shelf()["seals"], 0)

    def test_a_report_that_cannot_be_read_stops_the_week_instead_of_shrinking_it(self):
        self.daily(HISTORICAL, f"{NEXT}T01:00:00Z")
        (report,) = self.reports_of(self.historical)
        run = self.run_script("run_weekly.py", f"{NEXT}T03:00:00Z", "--date", HISTORICAL, code=2,
                              fail=f"get:{report['capsule_id']}")
        self.assertIn("get failed", run["evidence_unavailable"])
        self.assertFalse([r for r in self.shelf()["profile_book"]
                          if r["body"].get("record_type") == "sample-manifest/v1"], "a sample was drawn")

    def test_a_report_stamped_with_its_runs_date_is_read_on_its_cases_day(self):
        # Before #833 run_case_set.py stamped a report with the run's --date. Readers place it on its case's
        # day, so a re-run reuses it, and the rollup groups and reruns it on that day.
        self.daily(HISTORICAL, f"{NEXT}T01:00:00Z")
        state = self.shelf()
        (stored,) = [r for r in state["books"][self.historical] if "evaluation-report" in r["action_id"]]
        stored["body"]["period"] = f"day:{NEXT}"
        self.state.write_text(json.dumps(state))
        with mock.patch.dict(os.environ, FAKE_SHELF=str(self.state), FAKE_NOW=f"{NEXT}T02:00:00Z"):
            _, shelf = read_shelf(self.ctl, "p", strict=False)
        (case,) = [c for c in shelf if c.book_case == self.historical]
        (report,) = [b for i, b in case.bodies if i == stored["capsule_id"]]
        self.assertEqual(report["period"], f"day:{HISTORICAL}")
        self.assertEqual(self.daily(HISTORICAL, f"{NEXT}T03:00:00Z")["reports_new"], 0)

    def test_run_case_set_reuse_only_refuses_a_case_no_daily_run_judged(self):
        self.daily(HISTORICAL, f"{NEXT}T01:00:00Z")
        state = self.shelf()
        late, records = ticket(3, HISTORICAL, NEXT)  # imported after the daily run for its day
        state["books"][late] = records
        self.state.write_text(json.dumps(state))
        env = dict(os.environ, FAKE_SHELF=str(self.state), FAKE_NOW=f"{NEXT}T05:00:00Z")
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "p",
                               "--spec", str(SPEC), "--capsulectl", self.ctl, "--out", str(self.tmp / "set"),
                               "--date", HISTORICAL, "--generated-at", f"{HISTORICAL}T23:59:59Z",
                               "--holder-checkpoint-key", "ab" * 32, "--from", HISTORICAL, "--to", HISTORICAL,
                               "--judge-cmd", JUDGE, "--judge-model-id", "stub-judge/0", "--reuse-only"],
                              capture_output=True, text=True, env=env, stdin=subprocess.DEVNULL)
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn(f"--reuse-only judges nothing; run judge/run_daily.py --date {HISTORICAL}", proc.stdout + proc.stderr)
        self.assertEqual([r for r in self.shelf()["books"][late] if "evaluation-report" in r["action_id"]], [])


class CaseList(unittest.TestCase):
    def test_only_a_cases_array_is_a_shelf(self):
        import capsulectl_calls
        for answer in ({}, {"cases": None}, {"cases": {}}, None, []):
            with mock.patch.object(capsulectl_calls, "run", lambda *a, answer=answer, **k: answer):
                with self.assertRaises(capsulectl_calls.EvidenceUnavailable, msg=repr(answer)):
                    capsulectl_calls.case_books("ctl", "p")
        with mock.patch.object(capsulectl_calls, "run", lambda *a, **k: {"cases": []}):
            self.assertEqual(capsulectl_calls.case_books("ctl", "p"), [])


class JudgePinFile(unittest.TestCase):
    def test_each_call_writes_its_own_pin_file_and_leaves_none(self):
        work = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, work, ignore_errors=True)
        seen = []
        def fake_run(ctl, *args):
            seen.append(args[2])
            return {"judge_pin_digest": hashlib.sha256(pathlib.Path(args[2]).read_bytes()).hexdigest()}
        with mock.patch("case_shelf.run", fake_run):
            a = judge_pin_digest("ctl", {"pack": "a"}, work)
            b = judge_pin_digest("ctl", {"pack": "b"}, work)
        self.assertNotEqual(a, b)
        self.assertNotEqual(seen[0], seen[1])
        self.assertEqual(list(work.iterdir()), [])


class CloseFolders(unittest.TestCase):
    def test_two_case_ids_with_one_readable_name_get_two_folders(self):
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        import run_daily
        base = pathlib.Path("closes")
        self.assertNotEqual(run_daily.close_dir(base, "a:b"), run_daily.close_dir(base, "a_b"))


class ShelfLock(unittest.TestCase):
    def test_a_second_run_waits_for_the_first(self):
        tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, tmp, ignore_errors=True)
        env = dict(os.environ, XDG_STATE_HOME=str(tmp))
        hold = ("import sys, time; sys.path.insert(0, sys.argv[1]); import case_shelf\n"
                "with case_shelf.shelf_lock('p'):\n    print('held', flush=True); time.sleep(1.5)")
        first = subprocess.Popen([sys.executable, "-c", hold, str(ROOT / "judge")], env=env,
                                 stdout=subprocess.PIPE, text=True)
        self.addCleanup(first.wait)
        self.assertEqual(first.stdout.readline().strip(), "held")
        probe = ("import fcntl, sys, pathlib, hashlib\n"
                 "p = pathlib.Path(sys.argv[1]) / 'evidencebook-skills' / 'locks' / "
                 "(hashlib.sha256(b'p').hexdigest()[:32] + '.lock')\n"
                 "f = open(p, 'a')\n"
                 "try:\n    fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB); print('free')\n"
                 "except BlockingIOError:\n    print('busy')")
        out = subprocess.run([sys.executable, "-c", probe, str(tmp)], capture_output=True, text=True, check=True)
        self.assertEqual(out.stdout.strip(), "busy")
        first.stdout.close()


if __name__ == "__main__":
    unittest.main()
