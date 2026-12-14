"""The weekly run's human ratings validate against AAC's human-rating/v1.

vectors/skills/human-rating-v1.json is a byte copy of agent-action-capsule's
`schemas/judge/human-rating-v1.json` at commit `2821c56d40325fecfb767881960083e018b0c249`,
SHA-256 `7f10ba6bdaf9e772aa4253ff9ad192865b9dac2bd3dfbcee4b69c8880e9f2b0d`.
"""
import hashlib
import json
import pathlib
import sys
import unittest

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]

import jsonschema  # noqa: E402

from human_rating import counted_cases, human_rating_record, statements  # noqa: E402

SCHEMA_PATH = pathlib.Path(__file__).resolve().parents[2] / "vectors" / "skills" / "human-rating-v1.json"
SCHEMA_SHA256 = "7f10ba6bdaf9e772aa4253ff9ad192865b9dac2bd3dfbcee4b69c8880e9f2b0d"
REPORT = "ab" * 32
RATER = {"role": "airline support lead", "qualification": "ten years in airline support", "stated_by": "rater"}


class HumanRatingMatchesSchema(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        raw = SCHEMA_PATH.read_bytes()
        assert hashlib.sha256(raw).hexdigest() == SCHEMA_SHA256, "the schema copy is not the pinned AAC file"
        cls.validator = jsonschema.Draft202012Validator(json.loads(raw), format_checker=jsonschema.FormatChecker())

    def record(self, label="met"):
        return human_rating_record("case-1", "2026-W43", REPORT, label, "rater:expert-7", "2026-10-25T23:59:59Z", RATER)

    def test_every_label_validates(self):
        for label in ("met", "not_met", "not_evaluable", "out_of_scope"):
            errors = sorted(self.validator.iter_errors(self.record(label)), key=str)
            self.assertEqual(errors, [], [e.message for e in errors])

    def test_the_case_is_pinned_to_the_audited_report(self):
        record = self.record()
        self.assertEqual(record["case"], {"type": "clause-report/v1", "digest_alg": "SHA-256", "digest": REPORT,
                                          "citation_purpose": "rated_case"})
        self.assertTrue(record["blind"])
        self.assertEqual(record["rater_ref"], "rater:expert-7")

    def test_no_member_the_schema_lacks(self):
        self.assertEqual(set(self.record()), {"record_version", "record_id", "epistemic_type", "rated_at", "blind",
                                              "rater_ref", "rater", "case", "label"})

    def test_a_statement_is_per_cited_rating_and_an_older_one_has_none(self):
        older = {k: v for k, v in self.record().items() if k != "rater"}
        self.assertEqual(sorted(self.validator.iter_errors(older), key=str), [])
        self.assertEqual(statements([older]), [{"rater_ref": "rater:expert-7", "rater": None, "ratings": 1}])

    def test_a_case_counts_only_when_rating_and_verdict_are_both_met_or_not_met(self):
        selected = [(f"r-{c}", {"case_id": c, "verdict": v}) for c, v in
                    (("a", "met"), ("b", "not_met"), ("c", "met"), ("d", "met"), ("e", "not_evaluable"), ("f", "out_of_scope"))]
        rated = [{"report_id": f"r-{c}", "rating": r} for c, r in
                 (("a", "met"), ("b", "met"), ("c", "not_evaluable"), ("d", "out_of_scope"), ("e", "met"), ("f", "met"))]
        self.assertEqual(counted_cases(selected, rated), {"r-a", "r-b"},
                         "a rating not_evaluable/out_of_scope, or a judge verdict that is, is in neither k nor n")

    def test_two_reports_of_one_case_count_apart_and_get_two_record_ids(self):
        # #841: one case drawn twice (two clauses) is two ratings, each pinned to its own report.
        selected = [("r-1", {"case_id": "a", "verdict": "met"}), ("r-2", {"case_id": "a", "verdict": "not_met"})]
        rated = [{"report_id": "r-1", "rating": "met"}, {"report_id": "r-2", "rating": "not_evaluable"}]
        self.assertEqual(counted_cases(selected, rated), {"r-1"})
        one, two = (human_rating_record("a", "2026-W43", rid, "met", "rater:expert-7", "2026-10-25T23:59:59Z", RATER)
                    for rid in ("ab" * 32, "cd" * 32))
        self.assertNotEqual(one["record_id"], two["record_id"])
        self.assertTrue(one["record_id"].endswith("ab" * 32))

if __name__ == "__main__":
    unittest.main()
