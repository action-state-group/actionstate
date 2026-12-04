"""scripts/calendar_rows.py: the rows a report's calendar reads and the plan that selects them (#747)."""
import os
import pathlib
import shutil
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / "scripts"))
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
    def test_each_row_is_one_append_and_the_last_ones_book_position_is_returned(self):
        calls = []

        def run(ctl, *args):
            calls.append(args)
            return {"book_id": "b", "seq": len(calls)}

        rows = calendar_rows.day_rows("2026-10-05", result(a=["met"]))
        out = calendar_rows.append_rows(run, "capsulectl", "p", rows, "pack-a")
        self.assertEqual(out, {"book_id": "b", "seq": 2})
        self.assertEqual(calls[0][:4], ("book", "record", "append", "daily-run"))
        self.assertEqual(calls[1][:4], ("book", "record", "append", "case"))
        self.assertIn("--case-id", calls[1])
        self.assertEqual(calls[0][calls[0].index("--pack") + 1], "pack-a")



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
    """current_book and appends_adjudications against a stand-in capsulectl that answers as told."""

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

    def test_the_kind_is_read_from_the_flag_list_not_a_parents_description(self):
        own = "Usage:\n  capsulectl book record append adjudication [flags]\n\nFlags:\n      --rating-capsule-id string   The rating\n"
        parent = ("Available Commands:\n  adjudication  Append an adjudication row: ... in the rating --rating-capsule-id "
                  "this book holds\n  case  Append a case row\n")
        self.assertTrue(calendar_rows.appends_adjudications(self.ctl(0, own)))
        self.assertFalse(calendar_rows.appends_adjudications(self.ctl(0, parent)))

    def test_a_probe_that_fails_stops_the_run(self):
        with self.assertRaises(calendar_rows.capsulectl_calls.EvidenceUnavailable):
            calendar_rows.appends_adjudications(self.ctl(1, stderr="plugin capsulectl-book failed to load"))


def shell_quote(text):
    """`text` as one single-quoted shell word."""
    return "'" + text.replace("'", "'\\''") + "'"


class AdjudicationAppend(unittest.TestCase):
    def test_the_row_names_the_report_and_rating_and_passes_no_agreement(self):
        calls = []
        def run(capsulectl, *args):
            calls.append(args)
            return {"book_id": "b", "seq": 1}
        calendar_rows.append_rows(run, "ctl", "p", [(calendar_rows.ADJUDICATION, "2026-12-01T09:30:00Z",
                                                     {"report_digest": "r" * 64, "rating_capsule_id": "g" * 64})], "pk")
        self.assertEqual(calls, [("book", "record", "append", "adjudication", "--at", "2026-12-01T09:30:00Z",
                                  "--report-digest", "r" * 64, "--rating-capsule-id", "g" * 64, "--pack", "pk",
                                  "--profile", "p")])


if __name__ == "__main__":
    unittest.main()
