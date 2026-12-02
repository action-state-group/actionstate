"""scripts/calendar_rows.py: the rows a report's calendar reads and the plan that selects them (#747)."""
import pathlib
import sys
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
    def test_the_window_is_exactly_the_reports_days_over_the_two_record_types(self):
        plan = calendar_rows.dataset_plan("book-1", 7, "2026-10-05", "2026-10-07", "pack@1", "pack-a")
        population, window, pack = plan["nodes"]
        self.assertEqual(population["params"], {"book_id": "book-1", "through_seq": 7,
                                                "record_types": ["case", "daily_run"]})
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


if __name__ == "__main__":
    unittest.main()
