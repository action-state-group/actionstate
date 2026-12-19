"""A deal pack's judged rows and `ask:` in the public pack-source schema (evidencebook#1724): good sources pass
and each bad one fails naming the row, both by the JSON schema and by compiler/deal_pack.py.

    python3 -m unittest discover -s compiler/tests -p 'test_pack_source_schema_judged.py'
"""
import copy
import pathlib
import sys
import unittest
import unittest.mock

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
for sub in ("compiler", "compiler/evaluators", "compiler/studio", "compiler/tests", "judge/judges"):
    sys.path.insert(0, str(ROOT / sub))

import case_eval  # noqa: E402
import deal_pack  # noqa: E402
import pack_compile  # noqa: E402
import pack_schema  # noqa: E402
import test_pack_compile as tpc  # noqa: E402

BASE = yaml.safe_load((ROOT / "packs" / "sticker-sale" / "pack-source.yaml").read_text())
JUDGED = {"id": "matched_description", "statement": "The goods were as described.", "tier": "judged",
          "proves": ["description"], "ask": {"derivation": "photos_of_goods"}}


def judged_pack(**row_changes):
    src = copy.deepcopy(BASE)
    src["judge"] = {"model_id": "jev-1.13.0"}
    row = dict(JUDGED, **row_changes)
    src["rows"].append({k: v for k, v in row.items() if v is not None})
    return src


class JudgedRows(unittest.TestCase):
    def both(self, src):
        return pack_schema.schema_issues(src), deal_pack.validate_deal(src)

    def test_the_shipped_recomputed_pack_still_passes_both(self):
        self.assertEqual(self.both(BASE), ([], []))

    def test_a_judged_row_with_a_judge_and_an_ask_passes_both(self):
        self.assertEqual(self.both(judged_pack()), ([], []))
        src = judged_pack()
        src["judge"]["min_confidence"] = 0.8
        src["sample_policy"] = {"sales": 5, "seed": "rehearsal"}
        self.assertEqual(self.both(src), ([], []))

    def test_the_judged_row_compiles_with_the_judge_in_the_digest(self):
        with_judge = deal_pack.compiled(judged_pack())
        other = judged_pack()
        other["judge"] = {"model_id": "another-model"}
        self.assertEqual(with_judge["judge"], {"model_id": "jev-1.13.0"})
        self.assertNotEqual(with_judge["definition_digest"], deal_pack.compiled(other)["definition_digest"])
        # a recomputed pack's digest does not move
        self.assertNotIn("judge", deal_pack.compiled(BASE))

    def test_a_judged_row_with_a_check_fails_naming_the_row(self):
        schema, deal = self.both(judged_pack(check="price_as_offered"))
        self.assertTrue(schema)
        self.assertTrue(any("matched_description" in i and "check" in i for i in deal), deal)

    def test_a_recomputed_row_with_an_ask_fails_naming_the_row(self):
        src = copy.deepcopy(BASE)
        src["rows"][0]["ask"] = {"derivation": "q"}
        schema, deal = self.both(src)
        self.assertTrue(schema)
        self.assertTrue(any("paid_before_delivered" in i and "ask" in i for i in deal), deal)

    def test_a_malformed_ask_fails_naming_the_row(self):
        for bad in ({"derivation": ""}, {"other": "x"}, "photos"):
            schema, deal = self.both(judged_pack(ask=bad))
            self.assertTrue(schema, bad)
            self.assertTrue(any("matched_description" in i and "ask" in i for i in deal), (bad, deal))

    def test_a_judged_row_with_no_fields_to_read_fails(self):
        schema, deal = self.both(judged_pack(proves=[]))
        self.assertTrue(schema)
        self.assertTrue(any("matched_description" in i and "proves" in i for i in deal), deal)

    def test_a_judged_row_without_a_judge_fails_and_a_judge_without_a_judged_row_fails(self):
        src = judged_pack()
        del src["judge"]
        self.assertTrue(any("judge" in i for i in deal_pack.validate_deal(src)))
        extra = copy.deepcopy(BASE)
        extra["judge"] = {"model_id": "jev-1.13.0"}
        self.assertTrue(any("judge" in i for i in deal_pack.validate_deal(extra)))

    def test_a_bad_sample_policy_or_confidence_fails(self):
        for change in ({"sample_policy": {"sales": 0, "seed": "s"}}, {"sample_policy": {"sales": 3}},
                       {"judge": {"model_id": "m", "min_confidence": 2}}):
            src = judged_pack()
            src.update(change)
            schema, deal = self.both(src)
            self.assertTrue(schema and deal, change)

    def test_the_evidence_contract_names_the_judged_row_as_model_assisted(self):
        reqs = {r["id"]: r for r in deal_pack.from_deal(judged_pack())["requirements"]}
        self.assertEqual(reqs["matched_description"]["backward_verdict"], "MODEL-ASSISTED")
        self.assertEqual(reqs["paid_before_delivered"]["backward_verdict"], "DETERMINISTIC")


def report_source(ask=None, tier="judged"):
    src = tpc.minimal_source()
    crit = src["checks"][0]["criteria"][0]
    crit["tier"] = tier
    if ask is not None:
        crit["ask"] = ask
    return src


class AskOnReportAndConductRows(unittest.TestCase):
    """`ask:` on a judged criterion of a report or conduct pack: it reaches the compiled clause, and a judge that
    could not decide hands the principal the Evidence Request it names."""

    def test_a_judged_criterion_may_ask_and_the_compiled_clause_carries_it(self):
        src = report_source({"derivation": "the_signed_log"})
        self.assertEqual(pack_schema.schema_issues(src), [])
        self.assertEqual(pack_compile.validate_source(src), [])
        clause = {c["id"]: c for c in pack_compile.build_clauses(src)}["a.one"]
        self.assertEqual(clause["ask"], {"derivation": "the_signed_log"})
        self.assertNotIn("ask", {c["id"]: c for c in pack_compile.build_clauses(src)}["a.two"])

    def test_a_malformed_ask_or_one_on_a_recomputed_criterion_fails_naming_the_criterion(self):
        for bad in ({"derivation": ""}, {"x": 1}, "log"):
            issues = pack_compile.validate_source(report_source(bad))
            self.assertTrue(any("criteria[0].ask" in i for i in issues), (bad, issues))
        recomputed = report_source({"derivation": "d"}, tier="recomputed")
        recomputed["checks"][0]["criteria"][0]["fold_id"] = "some_fold"
        self.assertTrue(any("criteria[0].ask is for a judged criterion" in i for i in pack_compile.validate_source(recomputed)))

    def test_a_judge_that_cannot_decide_hands_the_principal_the_request_and_a_decided_row_none(self):
        import jev_judge
        src = report_source({"derivation": "the_signed_log"})
        src["judge"]["model_id"] = jev_judge.PINNED_MODEL
        cases = [{"row": "a.one", "case": c, "input": {"conversation": [{"role": "user", "text": "hi"}]}}
                 for c in ("met", "not_met")]
        for answered, expected in (("not_evaluable", {"row": "a.one", "deal": "a.one", "derivation": "the_signed_log", "ask": "principal"}),
                                   ("pass", None)):
            with unittest.mock.patch.object(jev_judge, "resolve_backend", return_value=object()), \
                    unittest.mock.patch.object(jev_judge, "backend_kind", return_value="jev"), \
                    unittest.mock.patch.object(jev_judge, "judge", return_value={"verdict": answered, "rationale": "r"}):
                (row,) = case_eval.run_judged("after_the_fact", src, cases, {"TYPESAFE_API_KEY": "k"})
            self.assertEqual(row.get("evidence_request"), expected, row)


if __name__ == "__main__":
    unittest.main()
