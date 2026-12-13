"""judge/calendar_rows.py: the rows a report's calendar reads and the plan that selects them (#747)."""
import contextlib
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

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]
import calendar_rows  # noqa: E402


def result(**cases):
    """A day Result v0 stand-in: {case_id: [verdict, ...]} as `<case>::<n>` claims."""
    return {"claims": [{"id": f"{case}::c{i}", "verdict": v} for case, vs in cases.items() for i, v in enumerate(vs)]}


class DayRows(unittest.TestCase):
    def rows(self, good="met", **cases):
        return calendar_rows.day_rows("2026-10-05", result(**cases), good)

    def test_a_day_yields_one_daily_run_and_one_row_per_case_never_per_requirement(self):
        rows = self.rows(a=["met", "met", "met"], b=["met", "not_met"])
        self.assertEqual([r[0] for r in rows], ["daily_run", "case", "case"])
        self.assertTrue(all(r[1] == "2026-10-05T23:59:59Z" for r in rows))
        self.assertEqual([r[2]["case"] for r in rows[1:]], ["a", "b"])

    def test_a_case_is_not_met_if_any_requirement_is(self):
        self.assertEqual(self.rows(a=["met", "not_met", "not_evaluable"])[1][2]["verdict"], "not_met")

    def test_else_not_evaluable_if_any_could_not_be_judged(self):
        self.assertEqual(self.rows(a=["met", "not_evaluable"])[1][2]["verdict"], "not_evaluable")

    def test_else_the_packs_met_all_word(self):
        self.assertEqual(self.rows(a=["met", "met"])[1][2]["verdict"], "met")
        self.assertEqual(self.rows(good="met_all", a=["met", "met"])[1][2]["verdict"], "met_all")

    def test_out_of_scope_and_not_yet_in_force_never_count_as_met(self):
        self.assertEqual(self.rows(a=["out_of_scope", "not_yet_in_force"])[1][2]["verdict"], "not_evaluable")
        self.assertEqual(self.rows(a=["met", "out_of_scope"])[1][2]["verdict"], "met")
        self.assertEqual(self.rows(a=["not_met", "out_of_scope"])[1][2]["verdict"], "not_met")

    def test_a_day_with_no_claims_still_states_that_it_ran(self):
        self.assertEqual([r[0] for r in self.rows()], ["daily_run"])


class InformationalClaims(unittest.TestCase):
    """capsule-viewer#1044: a claim of a rule the pack marks informational is set aside, as the rollup sets it
    aside (rollup.all_required_met), so the calendar agrees with the Result."""

    def rows(self, claims, informational=frozenset({"info"})):
        result = {"claims": [{"id": f"{case}::{req}", "requirement_ref": req, "verdict": v} for case, req, v in claims]}
        return {r[2]["case"]: r[2]["verdict"] for r in calendar_rows.day_rows("2026-10-05", result, "met", informational)[1:]}

    def test_an_informational_rule_not_met_leaves_the_case_met(self):
        self.assertEqual(self.rows([("a", "must", "met"), ("a", "info", "not_met")]), {"a": "met"})

    def test_a_must_have_miss_still_decides(self):
        self.assertEqual(self.rows([("a", "must", "not_met"), ("a", "info", "met")]), {"a": "not_met"})

    def test_a_case_with_only_informational_results_keeps_its_row_and_reads_not_evaluable(self):
        self.assertEqual(self.rows([("a", "must", "out_of_scope"), ("a", "info", "met")]), {"a": "not_evaluable"})
        self.assertEqual(self.rows([("a", "info", "not_met")]), {"a": "not_evaluable"})

    def test_without_the_set_every_claim_decides_as_before(self):
        self.assertEqual(self.rows([("a", "must", "met"), ("a", "info", "not_met")], frozenset()), {"a": "not_met"})

    def test_a_claim_without_requirement_ref_is_read_by_its_id(self):
        result = {"claims": [{"id": "a::must", "verdict": "met"}, {"id": "a::info", "verdict": "not_met"}]}
        rows = calendar_rows.day_rows("2026-10-05", result, "met", frozenset({"info"}))
        self.assertEqual(rows[1][2]["verdict"], "met")


class RowsTag(unittest.TestCase):
    def test_the_tag_is_the_ref_and_a_digest_of_the_rows_and_changes_with_them(self):
        a = calendar_rows.day_rows("2026-10-05", result(x=["met"]))
        b = calendar_rows.day_rows("2026-10-05", result(x=["not_met"]))
        self.assertRegex(calendar_rows.rows_tag("p@1", a), r"^p@1\+[0-9a-f]{16}$")
        self.assertEqual(calendar_rows.rows_tag("p@1", a), calendar_rows.rows_tag("p@1", list(a)))
        self.assertNotEqual(calendar_rows.rows_tag("p@1", a), calendar_rows.rows_tag("p@1", b))

    def test_the_whole_scope_is_digested_with_the_rows(self):
        a = calendar_rows.day_rows("2026-10-05", result(x=["met"]))
        self.assertRegex(calendar_rows.rows_tag("p@1", a, "0123456789abcdef"), r"^p@1\+[0-9a-f]{16}$")
        # Two case sets, or two windows' books, that share a prefix still give two tags (#916): rows sealed under
        # one never stand for the other's.
        self.assertNotEqual(calendar_rows.rows_tag("p@1", a, "urn:evidencebook:case-set:aaaa"),
                            calendar_rows.rows_tag("p@1", a, "urn:evidencebook:case-set:bbbb"))
        self.assertNotEqual(calendar_rows.rows_tag("p@1", a, ""), calendar_rows.rows_tag("p@1", a))
        # One case set (the case-set path's scope) whose rows read otherwise, as before an informational rule was set
        # aside, gets another tag, so its older rows never join the new ones.
        b = calendar_rows.day_rows("2026-10-05", result(x=["not_met"]))
        self.assertNotEqual(calendar_rows.rows_tag("p@1", a, "0123456789abcdef"),
                            calendar_rows.rows_tag("p@1", b, "0123456789abcdef"))


def rows_answer(book, receipts=None, returncode=0, stdout=None, stderr=""):
    """subprocess.run for `book record append rows`: reads the JSON Lines file the call names into `book`
    (a repeat adds nothing) and answers as capsulectl does, or with what is given."""
    def run(argv, **_):
        lines = [json.loads(l) for l in _["input"].splitlines()]
        run.calls.append((argv, lines))
        out = []
        for line in lines:
            held = line in book
            if not held:
                book.append(line)
            out.append({"book_id": "b", "seq": book.index(line) + 1, "already_recorded": held})
        text = stdout if stdout is not None else json.dumps({"rows": out if receipts is None else receipts})
        return subprocess.CompletedProcess(argv, returncode, text, stderr)
    run.calls = []
    return run


# `book report build --help` of a capsulectl that takes --charts, as cobra lists the flag.
CHARTS_HELP = "Flags:\n      --charts string   A JSON list of view entries\n      --out string\n"


class RerunOverOldRows(unittest.TestCase):
    """report.sh's calendar (main) over a book that already holds this report's rows from before #1044, tagged by
    the contract_ref alone and counting an informational claim: the plan selects only this run's rows, so each
    case is counted once, and a second identical run selects the same rows again."""

    def setUp(self):
        self.dir = pathlib.Path(tempfile.mkdtemp(prefix="calendar-rows-rerun-"))
        self.addCleanup(shutil.rmtree, self.dir, True)
        spec = {"contract": "airline-support-outcomes/v1", "contract_ref": "airline-support-outcomes@9",
                "clauses": [{"id": "must"}, {"id": "info", "requirement_tier": "informational"}]}
        (self.dir / "spec.json").write_text(json.dumps(spec))
        day = {"claims": [{"id": "a::must", "requirement_ref": "must", "verdict": "met"},
                          {"id": "a::info", "requirement_ref": "info", "verdict": "not_met"},
                          {"id": "b::must", "requirement_ref": "must", "verdict": "not_met"}]}
        (self.dir / "day.json").write_text(json.dumps(day))
        # The book: an old run's rows, tagged by the bare contract_ref, with case a not met.
        self.book = [{"type": "daily-run", "pack": "airline-support-outcomes@9"},
                     {"type": "case", "case_id": "a", "verdict": "not_met", "pack": "airline-support-outcomes@9"},
                     {"type": "case", "case_id": "b", "verdict": "not_met", "pack": "airline-support-outcomes@9"}]

    def run_main(self):
        argv = ["--profile", "p", "--spec", str(self.dir / "spec.json"), "--capsulectl", "true", "--first",
                "2026-10-05", "--last", "2026-10-05", "--plan-out", str(self.dir / "plan.json"),
                "--day-result", f"2026-10-05={self.dir / 'day.json'}"]
        with mock.patch.object(calendar_rows.subprocess, "run", rows_answer(self.book)), \
                mock.patch.object(calendar_rows, "_help", return_value=CHARTS_HELP + "      --file string\n"), \
                mock.patch.object(calendar_rows, "current_book", return_value="b"):
            self.assertEqual(calendar_rows.main(argv), 0)
        plan = json.loads((self.dir / "plan.json").read_text())
        tag = plan["nodes"][2]["params"]["where"][0]["equal"]
        return {r["case_id"]: r["verdict"] for r in self.book[:plan["nodes"][0]["params"]["through_seq"]]
                if r["pack"] == tag and r["type"] == "case"}

    def test_each_case_is_counted_once_with_the_informational_claim_set_aside(self):
        self.assertEqual(self.run_main(), {"a": "met", "b": "not_met"})
        self.assertEqual(self.run_main(), {"a": "met", "b": "not_met"}, "a second run selects the same rows")
        self.assertEqual(len(self.book), 6, "the second run appends nothing new")


class DatasetPlan(unittest.TestCase):
    def test_the_window_is_exactly_the_reports_days_over_the_three_record_types(self):
        plan = calendar_rows.dataset_plan("book-1", 7, "2026-10-05", "2026-10-07", "pack@1", "pack-a")
        population, window, pack = plan["nodes"]
        self.assertEqual(population["params"], {"book_id": "book-1", "through_seq": 7,
                                                "record_types": ["case", "daily_run", "adjudication"]})
        self.assertEqual(window["params"], {"field": "event_time_claim", "from": "2026-10-05", "to": "2026-10-07"})
        self.assertEqual(window["inputs"], [{"by": "node", "node_id": "population"}])
        self.assertEqual(pack["params"], {"where": [{"field": "statement.pack", "equal": "pack-a"}]})
        self.assertEqual(pack["inputs"], [{"by": "node", "node_id": "window"}])

    def test_the_planner_id_matches_the_plan_irs_pattern(self):
        # agent-action-capsule go/evidenceplan/evidence-plan-ir-v0.json, PlanHeader.planner_id: capsulectl
        # refuses a plan whose id does not match it at `book result build --plan`.
        header = calendar_rows.dataset_plan("b", 1, "2026-10-05", "2026-10-07", "p@1", "pack-a")["header"]
        self.assertRegex(header["planner_id"], r"^(local|remote):[A-Za-z0-9][A-Za-z0-9_-]*$")
        self.assertRegex(header["created_at"], r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$")

    def test_another_pack_gives_another_plan(self):
        a = calendar_rows.dataset_plan("b", 1, "2026-10-05", "2026-10-07", "p@1", "pack-a")
        self.assertNotEqual(a, calendar_rows.dataset_plan("b", 1, "2026-10-05", "2026-10-07", "p@1", "pack-b"))

    def test_the_same_inputs_give_the_same_plan_and_a_bad_day_is_refused(self):
        a = calendar_rows.dataset_plan("b", 1, "2026-10-05", "2026-10-07", "p@1", "pack-a")
        self.assertEqual(a, calendar_rows.dataset_plan("b", 1, "2026-10-05", "2026-10-07", "p@1", "pack-a"))
        with self.assertRaises(ValueError):
            calendar_rows.dataset_plan("b", 1, "2026-10-05", "2026-13-07", "p@1", "pack-a")


class AppendRows(unittest.TestCase):
    ROWS = calendar_rows.day_rows("2026-10-05", result(a=["met"]))

    def append(self, answer, rows=ROWS):
        with mock.patch.object(calendar_rows.subprocess, "run", answer):
            return calendar_rows.append_rows("capsulectl", "p", rows, "pack-a")

    def test_every_row_goes_in_one_call_and_the_receipts_come_back_in_row_order(self):
        book = []
        answer = rows_answer(book)
        out = self.append(answer)
        self.assertEqual([(a["book_id"], a["seq"]) for a in out], [("b", 1), ("b", 2)])
        ((argv, lines),) = answer.calls
        self.assertEqual(argv[1:5], ["book", "record", "append", "rows"])
        self.assertEqual(argv[-2:], ["--profile", "p"])
        self.assertEqual(lines, [
            {"type": "daily-run", "at": "2026-10-05T23:59:59Z", "pack": "pack-a", "judgment": self.ROWS[0][2]["judgment"]},
            {"type": "case", "at": "2026-10-05T23:59:59Z", "pack": "pack-a", "case_id": "a", "verdict": "met"}])
        again = self.append(rows_answer(book))
        self.assertEqual([a["already_recorded"] for a in again], [True, True])
        self.assertEqual(len(book), 2, "a rerun writes no row twice")

    def test_no_row_makes_no_call(self):
        answer = rows_answer([])
        self.assertEqual(self.append(answer, []), [])
        self.assertEqual(answer.calls, [])

    def test_anything_but_a_whole_set_of_receipts_stops_the_run(self):
        unrelated = json.dumps({"rows": [{"book_id": "b", "seq": 1, "already_recorded": True}],
                                "failed": {"line": 0, "error": "the checkpoint failed"}})
        partial = json.dumps({"rows": [{"book_id": "b", "seq": 1}], "failed": {"line": 2, "error": "locked"}})
        whole = [{"book_id": "b", "seq": 1}, {"book_id": "b", "seq": 2}]
        for answer, said in (
                (rows_answer([], stdout=partial, returncode=1, stderr="locked"), "line 2: locked"),
                (rows_answer([], stdout=unrelated, returncode=1), "rows exited 1: the checkpoint failed; of 2 row(s), 0 written by this call and 1 held already"),
                (rows_answer([], returncode=1, stderr="the checkpoint failed"), "the checkpoint failed"),
                (rows_answer([], stdout=json.dumps({"error": "line 1: bad; nothing was written"}), returncode=2),
                 "nothing was written"),
                (rows_answer([], stdout="", returncode=2, stderr="plugin failed to load"), "plugin failed to load"),
                (rows_answer([], stdout="not json"), "no receipt for each"),
                (rows_answer([], receipts=whole[:1]), "no receipt for each"),
                (rows_answer([], receipts=[{"book_id": "b"}, {"seq": 2}]), "no receipt for each")):
            with self.assertRaises(calendar_rows.capsulectl_calls.EvidenceUnavailable) as e:
                self.append(answer)
            self.assertIn(said, str(e.exception))


class PlanBook(unittest.TestCase):
    """The book the dataset plan reads (#862): the current window, through the highest seq of the rows in it."""

    def test_a_windowed_store_reads_its_current_window(self):
        appended = [{"book_id": "b/2026-12", "seq": 4}, {"book_id": "b/2026-12", "seq": 9}]
        self.assertEqual(calendar_rows.plan_book("b/2026-12", appended), ("b/2026-12", 9, 0))

    def test_a_row_held_in_an_earlier_window_is_counted_never_mixed_into_through_seq(self):
        appended = [{"book_id": "b/2026-11", "seq": 50}, {"book_id": "b/2026-12", "seq": 3}]
        self.assertEqual(calendar_rows.plan_book("b/2026-12", appended), ("b/2026-12", 3, 1))

    def test_no_row_in_the_current_window_gives_no_book(self):
        self.assertEqual(calendar_rows.plan_book("b/2026-12", [{"book_id": "b/2026-11", "seq": 5}]), (None, None, 1))

    def test_a_store_without_windows_reads_its_one_book(self):
        self.assertEqual(calendar_rows.plan_book(None, [{"book_id": "b", "seq": 2}, {"book_id": "b", "seq": 7}]),
                         ("b", 7, 0))

    def test_a_store_without_windows_whose_rows_name_two_books_stops(self):
        with self.assertRaises(calendar_rows.capsulectl_calls.EvidenceUnavailable):
            calendar_rows.plan_book(None, [{"book_id": "a", "seq": 1}, {"book_id": "b", "seq": 2}])


class CapsulectlProbes(unittest.TestCase):
    """current_book against a stand-in capsulectl that answers as told."""

    def ctl(self, code, stdout="", stderr=""):
        folder = pathlib.Path(tempfile.mkdtemp(prefix="calendar-rows-test-"))
        self.addCleanup(shutil.rmtree, folder, True)
        script = folder / "capsulectl"
        script.write_text(f"#!/bin/sh\nprintf '%s' {shell_quote(stdout)}\nprintf '%s' {shell_quote(stderr)} >&2\nexit {code}\n")
        os.chmod(script, 0o755)
        return str(script)

    def test_current_book_is_the_newest_window(self):
        listed = '{"windows":[{"log_id":"b/2026-11"},{"log_id":"b/2026-12"}]}'
        self.assertEqual(calendar_rows.current_book(self.ctl(0, listed), "p"), "b/2026-12")

    def test_a_store_not_split_by_window_has_no_current_window(self):
        self.assertIsNone(calendar_rows.current_book(
            self.ctl(2, stderr="this profile's book store is not split by window: `book window init` creates one"), "p"))

    def test_any_other_window_list_failure_or_reply_stops_the_run(self):
        for ctl in (self.ctl(1, stderr="store locked"), self.ctl(0, "not json"), self.ctl(0, '{"windows":[]}'),
                    self.ctl(0, '{"windows":[{"log_id":null}]}'), self.ctl(0, '{"windows":[{"log_id":""}]}')):
            with self.assertRaises(calendar_rows.capsulectl_calls.EvidenceUnavailable):
                calendar_rows.current_book(ctl, "p")


def shell_quote(text):
    """`text` as one single-quoted shell word."""
    return "'" + text.replace("'", "'\\''") + "'"


class AdjudicationAppend(unittest.TestCase):
    def test_the_row_names_the_report_and_rating_and_passes_no_agreement(self):
        answer = rows_answer([])
        with mock.patch.object(calendar_rows.subprocess, "run", answer):
            calendar_rows.append_rows("ctl", "p", [(calendar_rows.ADJUDICATION, "2026-12-01T09:30:00Z",
                                                    {"report_digest": "r" * 64, "rating_capsule_id": "g" * 64})], "pk")
        self.assertEqual([lines for _, lines in answer.calls],
                         [[{"type": "adjudication", "at": "2026-12-01T09:30:00Z", "pack": "pk",
                            "report_digest": "r" * 64, "rating_capsule_id": "g" * 64}]])


class CalendarOrStop(unittest.TestCase):
    """#916: a pack that declares a calendar view gets its calendar or the run stops, naming the release that
    draws it; a pack without one is untouched (Sherlock2, evidencebook-skills#916)."""

    def setUp(self):
        self.dir = pathlib.Path(tempfile.mkdtemp(prefix="calendar-or-stop-"))
        self.addCleanup(shutil.rmtree, self.dir, True)
        self.spec = self.dir / "spec.json"
        self.spec.write_text(json.dumps({"contract": "airline-support-outcomes/v1",
                                         "contract_ref": "airline-support-outcomes@9", "clauses": [{"id": "c1"}]}))
        self.plain = self.dir / "plain.json"
        self.plain.write_text(json.dumps({"contract": "stub-pack", "clauses": [{"id": "c1"}]}))
        (self.dir / "day.json").write_text(json.dumps({"claims": [{"id": "a::c1", "verdict": "met"}]}))

    def helps(self, append=True, charts=True):
        def help_(ctl, *verb):
            if verb == ("book", "record", "append", "rows"):
                # One without the verb prints `append`'s own help, which names no --file flag.
                return "Flags:\n      --file string\n" if append else "Usage:\n  capsulectl book record append [command]\n"
            return CHARTS_HELP if charts else "Flags:\n      --out string   (--charts is not here)\n"
        return mock.patch.object(calendar_rows, "_help", help_)

    def test_a_pack_with_no_calendar_view_needs_nothing_of_capsulectl(self):
        with self.helps(append=False, charts=False):
            self.assertIsNone(calendar_rows.preflight(self.plain, "ctl"))

    def test_a_capsulectl_without_the_batch_append_is_refused_naming_the_release(self):
        with self.helps(append=False), self.assertRaises(calendar_rows.CalendarUnavailable) as e:
            calendar_rows.preflight(self.spec, "ctl")
        self.assertIn("no `book record append rows`", str(e.exception))
        self.assertIn("capsulectl v0.1.7", str(e.exception))
        self.assertIn("Days not recorded", str(e.exception))

    def test_a_build_without_charts_is_refused_even_when_a_description_names_the_flag(self):
        with self.helps(charts=False), self.assertRaises(calendar_rows.CalendarUnavailable) as e:
            calendar_rows.preflight(self.spec, "ctl")
        self.assertIn("has no --charts", str(e.exception))

    def test_a_capsulectl_that_draws_it_passes(self):
        with self.helps():
            self.assertEqual(calendar_rows.preflight(self.spec, "ctl"), ("airline-support-outcomes", "met"))

    def test_the_two_older_viewer_refusals_stop_the_run_and_others_are_the_builds_own(self):
        for text in ("charts[0]: the filled view is refused: view-window-not-months: 2026-10-01 to 2026-10-07",
                     "chart-unsupported-member: /usermeta/capsule/values must be a list of groups"):
            stop = calendar_rows.old_viewer_refusal(text)
            self.assertIsInstance(stop, calendar_rows.CalendarUnavailable, text)
            self.assertIn("capsulectl v0.1.7", str(stop))
        self.assertIsNone(calendar_rows.old_viewer_refusal("chart-unsupported-member: /usermeta/capsule/x-other"))

    def main(self, *extra, appended=None, books=("b", "b")):
        """calendar_rows.main over one day; `books` are current_book's answers before and after the append, and
        `appended` overrides a row's receipt by its 1-based place. Returns (exit, the lines of each call)."""
        calls = []

        def run(argv, **kwargs):
            lines = [json.loads(l) for l in kwargs["input"].splitlines()]
            calls.append(lines)
            rows = [(appended or {}).get(n, {"book_id": books[1], "seq": n}) for n in range(1, len(lines) + 1)]
            return subprocess.CompletedProcess(argv, 0, json.dumps({"rows": rows}), "")
        argv = ["--profile", "p", "--spec", str(self.spec), "--capsulectl", "ctl", "--first", "2026-10-05",
                "--last", "2026-10-05", "--plan-out", str(self.dir / "plan.json"), *extra]
        with self.helps(), mock.patch.object(calendar_rows.subprocess, "run", run), \
                mock.patch.object(calendar_rows, "current_book", side_effect=list(books)):
            return calendar_rows.main(argv), calls

    def test_exit_3_only_for_a_pack_without_a_calendar_view_and_4_when_capsulectl_cannot_draw_it(self):
        with self.helps():
            self.assertEqual(calendar_rows.main(["--profile", "p", "--spec", str(self.plain), "--capsulectl", "c",
                                                 "--first", "2026-10-05", "--last", "2026-10-05",
                                                 "--plan-out", str(self.dir / "plan.json")]), 3)
        with self.helps(append=False):
            self.assertEqual(calendar_rows.main(["--profile", "p", "--spec", str(self.spec), "--capsulectl", "c",
                                                 "--first", "2026-10-05", "--last", "2026-10-05",
                                                 "--plan-out", str(self.dir / "plan.json")]), 4)
        self.assertFalse((self.dir / "plan.json").exists())

    def test_a_calendar_pack_with_no_day_to_record_stops(self):
        rc, calls = self.main()
        self.assertEqual(rc, 1)
        self.assertEqual(calls, [])
        self.assertFalse((self.dir / "plan.json").exists())

    def test_rows_split_across_two_books_stop_the_run(self):
        # The window rolled after the first row: the daily_run row is in the old book, the case row in the new.
        rc, _ = self.main("--day-result", f"2026-10-05={self.dir / 'day.json'}",
                          appended={1: {"book_id": "old", "seq": 7}}, books=("old", "new"))
        self.assertEqual(rc, 1)
        self.assertFalse((self.dir / "plan.json").exists())

    def test_a_roll_before_the_first_append_stops_the_run(self):
        # Every row is in the new book, but under a tag naming the old one: a rerun there would seal them again.
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            rc, _ = self.main("--day-result", f"2026-10-05={self.dir / 'day.json'}", books=("old", "new"))
        self.assertEqual(rc, 1)
        self.assertIn("rolled before the calendar rows were appended", err.getvalue())
        self.assertNotIn("held in another book", err.getvalue())
        self.assertFalse((self.dir / "plan.json").exists())

    def test_the_plan_reads_every_row_and_the_tag_names_the_book(self):
        day = f"2026-10-05={self.dir / 'day.json'}"
        rc, calls = self.main("--day-result", day, books=("w2", "w2"))
        self.assertEqual(rc, 0)
        plan = json.loads((self.dir / "plan.json").read_text())
        self.assertEqual(plan["nodes"][0]["params"]["book_id"], "w2")
        self.assertEqual(plan["nodes"][0]["params"]["through_seq"], 2)
        # A rerun after the window rolled tags its rows with the new book, so they are sealed afresh there.
        self.assertEqual(len(calls), 1, "one call for every row")
        _, again = self.main("--day-result", day, books=("w3", "w3"))
        self.assertNotEqual(again[0][0]["pack"], calls[0][0]["pack"])

if __name__ == "__main__":
    unittest.main()
