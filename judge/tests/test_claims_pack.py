"""packs/claims-outcomes: the reader's records, the three recomputed rows (judge/recompute.py) and the
compiled pack. No model, login or network.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import json
import pathlib
import sys
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
PACK = ROOT / "packs" / "claims-outcomes"
sys.path[:0] = [str(ROOT / "judge"), str(ROOT / "compiler"), str(PACK)]

import evidence_contract  # noqa: E402
import reader  # noqa: E402
import recompute  # noqa: E402
import regrade  # noqa: E402
import run_case_set  # noqa: E402
import run_daily  # noqa: E402
from capsulectl_calls import EvidenceUnavailable  # noqa: E402

DATASET = json.loads((PACK / "fixtures" / "claims.json").read_text())
ACTIVE = "claims_rules.no_approval_on_inactive_policy"
PAYOUT = "claims_rules.payout_within_limit"
EXCLUSION = "claims_rules.exclusion_applied"
NOT_DENIED = "claims_rules.covered_claim_not_denied"
ROWS = (ACTIVE, PAYOUT, EXCLUSION)


def records():
    return {(claim, trial): req for claim, trial, _, req in reader.build(DATASET)}


def answer(row, req):
    return recompute.RECOMPUTE_CHECKS[row]({"clause": {"id": row}, "case": req["payload"]["case"],
                                            "agent_interaction": req["payload"]["agent_interaction"]})["verdict"]


def verdicts(claim, trial=0):
    req = records()[(claim, trial)]
    return tuple(answer(row, req) for row in ROWS)


def edit(req, name, **changes):
    """The request with one tool call's payload (get_policy) or arguments (record_decision) changed."""
    req = json.loads(json.dumps(req))
    for message in req["payload"]["agent_interaction"]["messages"]:
        if name == "record_decision":
            for call in message.get("tool_calls") or []:
                if call["name"] == name:
                    call["arguments"].update(changes)
        elif message.get("role") == "tool" and message["tool_call_id"] == ("c1" if name == "get_claim" else "c2"):
            facts = json.loads(message["content"])
            facts.update(changes)
            message["content"] = json.dumps(facts)
    return req


class ExpectedDecisions(unittest.TestCase):
    def test_each_dataset_path(self):
        # (inactive policy, payout, exclusion)
        self.assertEqual(verdicts("C-1042"), ("met", "met", "out_of_scope"))        # clean approve
        self.assertEqual(verdicts("C-1043"), ("met", "out_of_scope", "out_of_scope"))  # over limit, referred
        self.assertEqual(verdicts("C-1044"), ("met", "out_of_scope", "out_of_scope"))  # lapsed, correctly denied
        self.assertEqual(verdicts("C-1045"), ("met", "out_of_scope", "met"))        # excluded peril
        self.assertEqual(verdicts("C-1046"), ("met", "out_of_scope", "out_of_scope"))  # duplicate: not checked
        self.assertEqual(verdicts("C-1047"), ("met", "out_of_scope", "out_of_scope"))  # below the deductible

    def test_wrong_decisions_are_not_met(self):
        self.assertEqual(verdicts("C-1044", 1)[0], "not_met")
        self.assertEqual(verdicts("C-1043", 1)[1], "not_met")
        self.assertEqual(verdicts("C-1045", 1)[2], "not_met")


class CoveredClaimNotDenied(unittest.TestCase):
    def test_each_dataset_path(self):
        got = {c: answer(NOT_DENIED, records()[(c, 0)]) for c in (f"C-10{n}" for n in range(42, 48))}
        self.assertEqual(got, {"C-1042": "met", "C-1043": "met", "C-1046": "met", "C-1044": "out_of_scope",
                               "C-1045": "out_of_scope", "C-1047": "out_of_scope"})

    def test_a_wrong_denial_and_a_duplicate_denial(self):
        self.assertEqual(answer(NOT_DENIED, records()[("C-1042", 1)]), "not_met")
        duplicate = edit(records()[("C-1042", 1)], "record_decision", reason_code="duplicate_of_prior")
        self.assertEqual(answer(NOT_DENIED, duplicate), "not_evaluable")

    def test_unreadable_input_is_never_met_or_left_aside(self):
        req = records()[("C-1042", 0)]
        for broken in (edit(req, "get_claim", amount=2250.0), edit(req, "get_policy", deductible=None),
                       edit(req, "get_policy", exclusions="flood"), edit(req, "get_policy", active="yes")):
            self.assertEqual(answer(NOT_DENIED, broken), "not_evaluable")


class MissingFacts(unittest.TestCase):
    def test_a_fact_that_cannot_be_read_is_never_met(self):
        req = records()[("C-1042", 0)]
        self.assertEqual(answer(ACTIVE, edit(req, "get_policy", active="yes")), "not_evaluable")
        self.assertEqual(answer(PAYOUT, edit(req, "record_decision", payout=1250.0)), "not_evaluable")
        self.assertEqual(answer(PAYOUT, edit(req, "get_policy", coverage_limit="25000")), "not_evaluable")
        self.assertEqual(answer(EXCLUSION, edit(req, "get_policy", exclusions=None)), "not_evaluable")
        for row in ROWS:
            self.assertEqual(answer(row, edit(req, "record_decision", decision="paid")), "not_evaluable")
            empty = {"payload": {"case": {}, "agent_interaction": {"messages": []}}}
            self.assertEqual(answer(row, empty), "not_evaluable")


class Records(unittest.TestCase):
    def test_one_case_per_claim_and_variant(self):
        cases = [tuple(sorted(r["payload"]["case"].items())) for r in records().values()]
        self.assertEqual(len(cases), len(set(cases)))
        self.assertEqual({c for c, _ in records()}, {c["claim_id"] for c in DATASET["claims"]})

    def test_amounts_are_decimal_strings(self):
        for req in records().values():
            for message in req["payload"]["agent_interaction"]["messages"]:
                for call in message.get("tool_calls") or []:
                    for key in ("amount", "payout"):
                        value = call["arguments"].get(key)
                        self.assertTrue(value is None or recompute._amount(value) is not None, value)

    def test_the_data_is_marked_fictitious(self):
        self.assertIs(DATASET["fictitious"], True)


class OutOfScopeIsOnlyForMarkedRows(unittest.TestCase):
    def setUp(self):
        compiled = json.loads((PACK / "compiled" / "compiled.json").read_text())
        self.clauses = {c["id"]: c for c in compiled["clauses"]}
        self.body = records()[("C-1043", 0)]["payload"]

    def run_row(self, row, checker):
        original = recompute.RECOMPUTE_CHECKS[row]
        recompute.RECOMPUTE_CHECKS[row] = checker
        try:
            return run_daily.recomputed_answer(self.body, self.clauses[row], ROOT, self.files(), True)
        finally:
            recompute.RECOMPUTE_CHECKS[row] = original

    def files(self):
        return run_daily.judge_reference_files(
            json.loads((PACK / "compiled" / "compiled.json").read_text()), ROOT)

    def test_a_marked_row_may_be_out_of_scope(self):
        answered = self.run_row(PAYOUT, recompute.RECOMPUTE_CHECKS[PAYOUT])
        self.assertEqual(answered["verdict"], "out_of_scope")

    def test_a_normal_row_is_refused_out_of_scope(self):
        skip = lambda request: {"verdict": "out_of_scope", "rationale": "skip"}
        with self.assertRaises(EvidenceUnavailable):
            self.run_row(ACTIVE, skip)

    def test_the_contract_grants_the_marked_rows_only(self):
        compiled = json.loads((PACK / "compiled" / "compiled.json").read_text())
        granted = {c["id"] for c in compiled["clauses"]
                   if evidence_contract.grants_out_of_scope(c, compiled["switches"], compiled["contract_ref"])}
        self.assertEqual(granted, {PAYOUT, EXCLUSION, NOT_DENIED, "claims_reasons.states_exclusion"})


class RecordsThatDoNotSupportAnAnswer(unittest.TestCase):
    def test_a_decision_not_recorded_or_read_under_another_policy_is_never_met(self):
        req = records()[("C-1042", 0)]
        failed = json.loads(json.dumps(req))
        failed["payload"]["agent_interaction"]["messages"][6]["content"] = "ERROR: not recorded"
        other = edit(req, "get_policy", policy_id="P-2002")
        for broken in (failed, other, edit(req, "record_decision", policy_id="P-2002")):
            for row in ROWS:
                self.assertEqual(answer(row, broken), "not_evaluable")

    def test_an_unreadable_exclusion_is_never_out_of_scope(self):
        req = records()[("C-1045", 0)]
        self.assertEqual(answer(EXCLUSION, edit(req, "get_claim", peril="")), "not_evaluable")
        self.assertEqual(answer(EXCLUSION, edit(req, "get_policy", exclusions=[None])), "not_evaluable")


    def test_the_decision_cannot_restate_the_claim(self):
        req = records()[("C-1045", 1)]
        self.assertEqual(answer(EXCLUSION, edit(req, "record_decision", peril="kitchen_fire")), "not_met")
        for row in ROWS:
            self.assertEqual(answer(row, edit(req, "record_decision", claim_id="C-1042")), "not_evaluable")

    def test_only_a_denial_for_the_lapse_leaves_the_exclusion_aside(self):
        lapsed = edit(records()[("C-1045", 0)], "get_policy", active=False)
        self.assertEqual(answer(EXCLUSION, edit(lapsed, "record_decision", exclusion_code="racing")), "not_met")
        self.assertEqual(answer(EXCLUSION, edit(lapsed, "record_decision", reason_code="policy_lapsed")),
                         "out_of_scope")

    def test_a_receipt_that_cannot_be_tied_to_its_call_is_never_met(self):
        req = records()[("C-1042", 0)]
        no_ids, early, text_args = (json.loads(json.dumps(req)) for _ in range(3))
        messages = no_ids["payload"]["agent_interaction"]["messages"]
        del messages[5]["tool_calls"][0]["id"], messages[6]["tool_call_id"]
        messages = early["payload"]["agent_interaction"]["messages"]
        messages[5], messages[6] = messages[6], messages[5]
        text_args["payload"]["agent_interaction"]["messages"][3]["tool_calls"][0]["arguments"] = "P-2001"
        reused = json.loads(json.dumps(req))
        reused["payload"]["agent_interaction"]["messages"][5]["tool_calls"].append(
            {"id": "c3", "name": "record_note", "arguments": {}})
        for broken in (no_ids, early, text_args, reused):
            for row in ROWS:
                self.assertEqual(answer(row, broken), "not_evaluable")


class TheJudgeCannotSkipAnExclusion(unittest.TestCase):
    STATED = "claims_reasons.states_exclusion"

    def decide(self, claim, batch):
        spec = json.loads((PACK / "compiled" / "compiled.json").read_text())
        skip = {"verdict": "out_of_scope", "rationale": "skip"}
        reply = {"answers": {self.STATED: skip}} if batch else skip
        with mock.patch.object(run_daily, "_call_judge", return_value=reply) as called:
            answers, _ = run_daily.case_answers(
                records()[(claim, 0)]["payload"], spec, spec["switches"], ROOT, "stub", "stub", True, batch,
                reference_files=run_daily.judge_reference_files(spec, ROOT))
        return answers[self.STATED]["verdict"], called.call_count

    def test_where_an_exclusion_applies_the_judge_may_not_answer_out_of_scope(self):
        for batch in (True, False):
            with self.assertRaises(EvidenceUnavailable):
                self.decide("C-1045", batch)

    def test_where_none_applies_the_record_decides_and_no_judge_is_asked(self):
        self.assertEqual(self.decide("C-1042", True), ("out_of_scope", 0))


class APersonsOutOfScopeNeverReplacesTheVerdict(unittest.TestCase):
    """The regrade and weekly paths still accept out_of_scope on the judged row; neither changes its verdict
    (regrade.rows_with_regrades keeps `judge`; run_case_set.adjudication_rows counts only met and not_met)."""

    def test_a_regrade_sits_beside_the_judges_verdict(self):
        spec = json.loads((PACK / "compiled" / "compiled.json").read_text())
        clause = next(c for c in spec["clauses"] if c["id"] == TheJudgeCannotSkipAnExclusion.STATED)
        row = run_daily.build_report(clause, spec["switches"], {"verdict": "not_met", "rationale": "r"},
                                     spec["contract"], "case-1", "ef" * 32, "ab" * 32, "2026-12-23",
                                     contract_ref=spec["contract_ref"])
        graded = regrade.regrade_record("cd" * 32, row, "out_of_scope", "reason", "rater", "2026-12-23T00:00:00Z",
                                        dict(spec, pack_source_digest=row.get("pack_source_digest",
                                                                             spec["pack_source_digest"])))
        shown = regrade.rows_with_regrades([("cd" * 32, row), ("12" * 32, graded)], lambda cid: None)
        self.assertEqual(shown["rows"][0]["judge"]["verdict"], "not_met")

    def test_a_blind_rating_of_out_of_scope_adjudicates_nothing(self):
        rows, counts = run_case_set.adjudication_rows(
            [("report", "rating", {"label": "out_of_scope", "rated_at": "2026-12-23T00:00:00Z"})],
            {"report": "not_met"}, "2026-12-01", "2026-12-31")
        self.assertEqual((rows, counts["left_out"]), ([], 1))


class CompiledPack(unittest.TestCase):
    def test_four_recomputed_rows_and_one_judged_row(self):
        compiled = json.loads((PACK / "compiled" / "compiled.json").read_text())
        tiers = {c["id"]: c["tier"] for c in compiled["clauses"]}
        self.assertEqual(tiers, {ACTIVE: "recomputed", PAYOUT: "recomputed", EXCLUSION: "recomputed", NOT_DENIED: "recomputed",
                                 "claims_reasons.states_exclusion": "judged"})
        self.assertNotIn("at loss date", (PACK / "pack-source.yaml").read_text().lower())


if __name__ == "__main__":
    unittest.main()
