"""The weekly run's calibration summaries validate against AAC's calibration-summary/v1.

vectors/skills/calibration-summary-v1.json is a byte copy of agent-action-capsule's
`schemas/judge/calibration-summary-v1.json` at commit `1456285979bd759b7828fd3ccc4a24296074e552`
(main when #74 was fixed), SHA-256 `2801e9e3865b756c8d73a5b7bb75c840db2d07c41626f11863ef9c16d48c752f`.
The schema cannot say k <= n; spec section 8 makes a verifier check it, so the test does.
"""
import hashlib
import json
import pathlib
import sys
import unittest

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]

import jsonschema  # noqa: E402

from calibration_summary import calibration_summaries, checked_tally, clause_groups  # noqa: E402

SCHEMA_PATH = pathlib.Path(__file__).resolve().parents[2] / "vectors" / "skills" / "calibration-summary-v1.json"
SCHEMA_SHA256 = "2801e9e3865b756c8d73a5b7bb75c840db2d07c41626f11863ef9c16d48c752f"
PIN_A, PIN_B = "ab" * 32, "cd" * 32
NOW = "2026-10-25T23:59:59Z"


def report(case, clause, verdict, pin=PIN_A):
    return (f"capsule-{case}", {"case_id": case, "clause_id": clause, "verdict": verdict, "judge_pin_digest": pin})


SELECTED = [report("c1", "a.one", "met"), report("c2", "a.one", "not_met"), report("c3", "a.two", "met"),
            report("c4", "a.two", "met", PIN_B)]


def summaries(tallies):
    return calibration_summaries(SELECTED, tallies, "contract@1.0.0", "2026-W43", NOW)


def scored(selected, rated):
    """The k and n the verb answers for each (pin, clause) group, by the rule capsule-cli owns
    (judge/judge.go): a pair counts only when both labels are met or not_met. A stand-in for the verb in
    these tests; the real one runs in judge/tests/fresh_env.sh."""
    verdict_of = {rid: b["verdict"] for rid, b in selected}
    tallies = {}
    for rid, b in selected:
        tally = tallies.setdefault((b["judge_pin_digest"], b["clause_id"]), [0, 0])
        for r in rated:
            if r["report_id"] == rid and {r["rating"], verdict_of[rid]} <= {"met", "not_met"}:
                tally[1] += 1
                tally[0] += r["rating"] == verdict_of[rid]
    return {key: tuple(v) for key, v in tallies.items()}


class CalibrationSummaryMatchesSchema(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        raw = SCHEMA_PATH.read_bytes()
        assert hashlib.sha256(raw).hexdigest() == SCHEMA_SHA256, "the schema copy is not the pinned AAC file"
        cls.validator = jsonschema.Draft202012Validator(json.loads(raw), format_checker=jsonschema.FormatChecker())

    def assert_valid(self, record):
        errors = sorted(self.validator.iter_errors(record), key=str)
        self.assertEqual(errors, [], [e.message for e in errors])
        for clause in record["clauses"]:
            for member in ("agreement", "drift"):
                self.assertLessEqual(clause[member]["k"], clause[member]["n"], f"{clause['clause_ref']} {member}")

    def test_every_record_validates_and_k_does_not_exceed_n(self):
        rated = [{"report_id": "capsule-c1", "rating": "met"}, {"report_id": "capsule-c2", "rating": "met"},
                 {"report_id": "capsule-c3", "rating": "not_met"}, {"report_id": "capsule-c4", "rating": "met"}]
        records = summaries(scored(SELECTED, rated))
        self.assertEqual(len(records), 2, "one record per judge pin")
        for record in records:
            self.assert_valid(record)

    def test_agreement_is_counted_per_clause_and_pin(self):
        rated = [{"report_id": "capsule-c1", "rating": "met"}, {"report_id": "capsule-c2", "rating": "met"},
                 {"report_id": "capsule-c3", "rating": "not_met"}, {"report_id": "capsule-c4", "rating": "met"}]
        a, b = summaries(scored(SELECTED, rated))
        self.assertEqual(a["judge_pin"], {"type": "judge_pin", "digest_alg": "SHA-256", "digest": PIN_A,
                                          "citation_purpose": "calibrates"})
        self.assertEqual([(c["clause_ref"], c["agreement"]) for c in a["clauses"]],
                         [("a.one", {"k": 1, "n": 2}), ("a.two", {"k": 0, "n": 1})])
        self.assertEqual([(c["clause_ref"], c["agreement"]) for c in b["clauses"]], [("a.two", {"k": 1, "n": 1})])

    def test_a_drawn_case_without_a_rating_is_not_in_n(self):
        a, _ = summaries(scored(SELECTED, [{"report_id": "capsule-c1", "rating": "met"}]))
        self.assert_valid(a)
        self.assertEqual([(c["clause_ref"], c["agreement"]) for c in a["clauses"]],
                         [("a.one", {"k": 1, "n": 1}), ("a.two", {"k": 0, "n": 0})])

    def test_drift_is_unmeasured_not_zero_drift(self):
        for record in summaries(scored(SELECTED, [{"report_id": "capsule-c1", "rating": "met"}])):
            self.assertTrue(all(c["drift"] == {"k": 0, "n": 0} for c in record["clauses"]))

    def test_no_rate_and_no_member_the_schema_lacks(self):
        for record in summaries(scored(SELECTED, [{"report_id": "capsule-c1", "rating": "met"}])):
            self.assertEqual(set(record), {"record_version", "record_id", "epistemic_type", "computed_at", "judge_pin", "clauses"})
            self.assertFalse([k for c in record["clauses"] for m in ("agreement", "drift") for k in c[m]
                              if k not in ("k", "n")], "k and n only, never a rate")

    def test_not_evaluable_and_out_of_scope_ratings_are_in_neither_k_nor_n(self):
        rated = [{"report_id": "capsule-c1", "rating": "met"}, {"report_id": "capsule-c2", "rating": "not_evaluable"},
                 {"report_id": "capsule-c3", "rating": "out_of_scope"}]
        a, _ = summaries(scored(SELECTED, rated))
        self.assertEqual([(c["clause_ref"], c["agreement"]) for c in a["clauses"]],
                         [("a.one", {"k": 1, "n": 1}), ("a.two", {"k": 0, "n": 0})])

    def test_a_judge_verdict_that_is_not_met_or_not_met_is_in_neither_k_nor_n(self):
        selected = [report("c1", "a.one", "met"), report("c5", "a.one", "not_evaluable")]
        rated = [{"report_id": "capsule-c1", "rating": "met"}, {"report_id": "capsule-c5", "rating": "met"}]
        a, = calibration_summaries(selected, scored(selected, rated), "contract@1.0.0", "2026-W43", NOW)
        self.assertEqual([(c["clause_ref"], c["agreement"]) for c in a["clauses"]], [("a.one", {"k": 1, "n": 1})])

    def test_a_pin_with_no_scored_pair_reads_zero_of_zero(self):
        selected = [report("c1", "a.one", "not_evaluable")]
        record, = calibration_summaries(selected, {}, "contract@1.0.0", "2026-W43", NOW)
        self.assertEqual(record["clauses"][0]["agreement"], {"k": 0, "n": 0})

    def test_two_reports_of_one_case_pair_each_with_its_own_rating(self):
        # One case, two clauses, opposite verdicts (#841): a rating pairs with the report it rates, never with
        # every report of its case, and an unrated report of the case is in no n.
        selected = [report("c1", "a.one", "met"), ("capsule-c1-b", {"case_id": "c1", "clause_id": "a.two",
                                                                     "verdict": "not_met", "judge_pin_digest": PIN_A}),
                    ("capsule-c1-c", {"case_id": "c1", "clause_id": "a.three", "verdict": "met", "judge_pin_digest": PIN_A})]
        rated = [{"report_id": "capsule-c1", "rating": "met"}, {"report_id": "capsule-c1-b", "rating": "met"}]
        a, = calibration_summaries(selected, scored(selected, rated), "contract@1.0.0", "2026-W43", NOW)
        self.assertEqual([(c["clause_ref"], c["agreement"]) for c in a["clauses"]],
                         [("a.one", {"k": 1, "n": 1}), ("a.three", {"k": 0, "n": 0}), ("a.two", {"k": 0, "n": 1})])

    def test_an_empty_sample_seals_no_summary(self):
        self.assertEqual(calibration_summaries([], {}, "contract@1.0.0", "2026-W43", NOW), [])

    def test_record_ids_are_unique_per_pin_and_week(self):
        a, b = summaries({})
        self.assertNotEqual(a["record_id"], b["record_id"])
        self.assertIn("2026-W43", a["record_id"])
        self.assertEqual(a["record_id"], calibration_summaries(SELECTED, {}, "contract@1.0.0", "2026-W43", NOW)[0]["record_id"])


class RawFilesForTheVerb(unittest.TestCase):
    """No label filter stays here: the verb decides which pairs count (capsule-cli#702)."""

    def test_every_report_and_rating_goes_in_unfiltered_per_pin_and_clause(self):
        selected = [report("c1", "a.one", "met"), report("c2", "a.one", "not_evaluable"), report("c3", "a.two", "met"),
                    report("c4", "a.two", "met", PIN_B)]
        rated = [{"report_id": "capsule-c1", "rating": "met"}, {"report_id": "capsule-c2", "rating": "met"},
                 {"report_id": "capsule-c3", "rating": "out_of_scope"}, {"report_id": "capsule-zz", "rating": "met"}]
        groups = clause_groups(selected, rated)
        self.assertEqual(list(groups), [(PIN_A, "a.one"), (PIN_A, "a.two"), (PIN_B, "a.two")])
        reports, ratings = groups[(PIN_A, "a.one")]
        self.assertEqual([r["case_id"] for r in reports], ["capsule-c1", "capsule-c2"], "the not_evaluable verdict is sent")
        self.assertEqual(ratings, [{"case_id": "capsule-c1", "rating": "met"}, {"case_id": "capsule-c2", "rating": "met"}])
        self.assertEqual(groups[(PIN_A, "a.two")][1], [{"case_id": "capsule-c3", "rating": "out_of_scope"}],
                         "the out_of_scope rating is sent")
        self.assertEqual(groups[(PIN_B, "a.two")][1], [], "a rating of a report that was not drawn is not sent")

    def test_two_reports_of_one_case_in_one_group_keep_distinct_case_ids(self):
        selected = [("capsule-x", {"case_id": "c1", "clause_id": "a.one", "verdict": "met", "judge_pin_digest": PIN_A}),
                    ("capsule-y", {"case_id": "c1", "clause_id": "a.one", "verdict": "not_met", "judge_pin_digest": PIN_A})]
        reports, ratings = clause_groups(selected, [{"report_id": "capsule-x", "rating": "met"},
                                                    {"report_id": "capsule-y", "rating": "met"}])[(PIN_A, "a.one")]
        self.assertEqual([r["case_id"] for r in reports], ["capsule-x", "capsule-y"])
        self.assertEqual([r["case_id"] for r in ratings], ["capsule-x", "capsule-y"])

    REPORTS = [{"case_id": f"r{i}"} for i in range(3)]
    RATINGS = [{"case_id": f"r{i}"} for i in range(3)]

    def answer(self, **entry):
        counts = {"evaluated_count": 3, "rated_count": 3, "scored_count": 3, "agreement_count": 0,
                  "not_evaluable_count": 0, "out_of_scope_count": 0, "unrecognized_label_count": 0}
        return {"pins": [{"judge_pin_digest": PIN_A, **counts, **entry}]}

    def tally(self, answer, pin=PIN_A, reports=None, ratings=None):
        return checked_tally(answer, pin, "a.one", self.REPORTS if reports is None else reports,
                             self.RATINGS if ratings is None else ratings)

    def test_a_scored_answer_gives_k_n_and_the_excluded_counts(self):
        tally, excluded = self.tally(self.answer(scored_count=2, agreement_count=1, not_evaluable_count=1))
        self.assertEqual(tally, (1, 2))
        self.assertEqual(excluded, {"not_evaluable_count": 1, "out_of_scope_count": 0, "unrecognized_label_count": 0})

    def test_a_group_with_nothing_scored_is_zero_of_zero(self):
        self.assertEqual(self.tally(self.answer(scored_count=0, agreement_count=0, out_of_scope_count=3))[0], (0, 0))

    def test_an_answer_without_scored_count_is_refused_not_read_through_rated_count(self):
        answer = self.answer(agreement_count=1)
        del answer["pins"][0]["scored_count"]
        with self.assertRaisesRegex(ValueError, "a.one.*scored_count"):
            self.tally(answer)

    def test_an_unusable_answer_is_refused(self):
        for answer in (None, {}, {"pins": []}, self.answer(agreement_count=4),
                       self.answer(scored_count="3"), self.answer(scored_count=-1, not_evaluable_count=4),
                       self.answer(scored_count=2, not_evaluable_count=-1, agreement_count=0, out_of_scope_count=2),
                       self.answer(evaluated_count=2), self.answer(rated_count=2, scored_count=2),
                       self.answer(scored_count=2),  # rated 3 is not scored 2 plus nothing excluded
                       {"pins": self.answer()["pins"] * 2}):
            with self.subTest(answer=answer), self.assertRaises(ValueError):
                self.tally(answer)
        with self.assertRaises(ValueError):
            self.tally(self.answer(), pin=PIN_B)

    def test_an_answer_that_scores_more_than_was_sent_is_refused(self):
        # One report and one rating sent; the answer scores two pairs.
        with self.assertRaises(ValueError):
            self.tally(self.answer(evaluated_count=1, rated_count=1, scored_count=2, agreement_count=2),
                       reports=self.REPORTS[:1], ratings=self.RATINGS[:1])


if __name__ == "__main__":
    unittest.main()
