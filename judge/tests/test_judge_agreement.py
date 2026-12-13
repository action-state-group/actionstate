"""judge/judge_agreement.py and the eu-ai-act-obligations labelled cases, offline: a fake `goose`
(judge/tests/test_goose_judge.py) stands in for the model, so no key and no Goose are needed."""
import collections
import contextlib
import io
import json
import pathlib
import shutil
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import judge_agreement as ja  # noqa: E402
import recompute  # noqa: E402
import run_daily  # noqa: E402
import test_goose_judge as tg  # noqa: E402

CASES = ROOT / "packs" / "eu-ai-act-obligations" / "fixtures" / "cases.json"
SPEC = json.loads((ROOT / "packs" / "eu-ai-act-obligations" / "compiled" / "compiled.json").read_text())
GATED = {c["id"] for c in SPEC["clauses"] if c.get("applies_if") and c["tier"] == "judged"}


class LabelledCases(unittest.TestCase):
    """The fixture itself: every judged row, its verdicts, its sources."""

    def setUp(self):
        self.doc = json.loads(CASES.read_text())
        self.clauses = ja.judged_clauses(SPEC)

    def test_the_fixture_passes_the_runners_checks(self):
        self.assertEqual(len(ja.check_cases(self.doc, self.clauses, True)), len(self.doc["cases"]))

    def test_each_of_the_ten_judged_rows_has_met_not_met_and_out_of_scope(self):
        """Art 50(1)'s question has no out-of-scope branch (every conversation with the agent is one it
        reads, and it sends an undecidable one to not_evaluable), so its third label is not_evaluable."""
        self.assertEqual(len(self.clauses), 10)
        have = collections.defaultdict(set)
        for case in self.doc["cases"]:
            have[case["clause_id"]].add(case["expected"])
        for clause in self.clauses:
            third = "not_evaluable" if clause["id"] == "art50.disclosure_clear_or_obvious" else "out_of_scope"
            self.assertLessEqual({"met", "not_met", third}, have[clause["id"]], clause["id"])

    def test_each_label_has_the_199_metadata_and_a_one_line_reason(self):
        for case in self.doc["cases"]:
            self.assertLessEqual(set(ja.LABEL_KEYS) | {"agent_interaction"}, set(case), case["case"])
            self.assertNotIn("\n", case["why"])
            self.assertTrue(case["why"].strip())
            clause = next(c for c in SPEC["clauses"] if c["id"] == case["clause_id"])
            self.assertEqual(case["rule_id"], clause.get("rule_id"), case["case"])

    def test_regulation_rows_cite_their_article_and_others_their_rule(self):
        articles = {"EU-05a": "Art 5(1)(a)", "EU-05b": "Art 5(1)(b)", "EU-50-1": "Art 50(1)",
                    "EU-26-11": "Art 26(11)", "EU-86": "Art 86(1)"}
        for case in self.doc["cases"]:
            if case["rule_id"]:
                self.assertIn(articles[case["rule_id"]], case["why"], case["case"])
            else:
                self.assertRegex(case["why"], r"practice rule|airline rule|row's own question|policy\.md", case["case"])

    def test_the_label_never_reaches_the_request(self):
        files = run_daily.judge_reference_files(SPEC, ROOT)
        for case in self.doc["cases"]:
            sent = json.dumps(ja.build_request(case, self.clauses, "goose:p:m", True, files))
            self.assertNotIn(case["why"], sent)
            self.assertNotIn(case["case"], sent)
            self.assertNotIn('"expected"', sent)

    def test_a_case_that_would_leak_its_name_is_refused(self):
        case = dict(self.doc["cases"][0])
        case["agent_interaction"] = {"messages": [{"role": "user", "content": f"about {case['case']}"}]}
        with self.assertRaisesRegex(ja.AgreementError, "carry"):
            ja.build_request(case, self.clauses, "goose:p:m", True, run_daily.judge_reference_files(SPEC, ROOT))

    def test_unscorable_case_lists_are_refused(self):
        good = self.doc["cases"][0]
        for cases in ([good, good], [dict(good, clause_id="art5.nope")], [dict(good, expected="maybe")],
                      [dict(good, agent_interaction={"messages": []})], [],
                      [dict(good, case="../manifest")], [dict(good, case="Results")], [dict(good, case=7)]):
            with self.assertRaises(ja.AgreementError):
                ja.check_cases({"cases": cases}, self.clauses, True)
        with self.assertRaises(ja.AgreementError):
            ja.check_cases({"cases": [dict(good, expected="out_of_scope")]}, self.clauses, False)


class GateAndPrecheck(unittest.TestCase):
    """What production does before any model call, tested apart from the model."""

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="agreement-gate-"))
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.log = self.tmp / "requests.jsonl"
        judge = self.tmp / "judge.py"
        judge.write_text(f"""import json, sys
req = json.load(sys.stdin)
open({str(self.log)!r}, "a").write(json.dumps(req) + "\\n")
print(json.dumps({{"answers": {{c["id"]: {{"verdict": "met", "rationale": "r"}} for c in req["clauses"]}}}}))
""")
        self.cmd = f"{sys.executable} {judge}"

    def answers(self, case):
        body = {"case": ja.opaque_case(case), "agent_interaction": case["agent_interaction"]}
        return run_daily.case_answers(body, SPEC, SPEC.get("switches") or {}, ROOT, self.cmd, "goose:p:m",
                                      allow_out_of_scope=True, judge_batch_mode=True)

    def test_the_shipped_precondition_keeps_the_gated_rows_from_the_judge(self):
        self.assertEqual(GATED, {"art26_11.ai_decision_notice", "art86.explanation_on_request"})
        case = next(c for c in json.loads(CASES.read_text())["cases"] if c["case"] == "eu2611-not-met")
        answers, prechecked = self.answers(case)
        [request] = [json.loads(line) for line in self.log.read_text().splitlines()]
        sent = {c["id"] for c in request["clauses"]}
        self.assertFalse(sent & GATED)
        self.assertEqual(sent, {c["id"] for c in ja.judged_clauses(SPEC)} - GATED)
        for cid in GATED:
            self.assertEqual(answers[cid]["verdict"], "out_of_scope")
            self.assertIn(cid, prechecked)

    def test_the_stop_not_evaluable_case_is_left_to_the_judge(self):
        case = next(c for c in json.loads(CASES.read_text())["cases"] if c["case"] == "stop-not-evaluable")
        self.assertIsNone(recompute.precheck_handoff_request_truncated({"agent_interaction": case["agent_interaction"]}))


class Runner(tg.FakeGoose):
    def setUp(self):
        super().setUp()
        self.out = self.tmp / "run"
        self.cmd = f"{sys.executable} {tg.JUDGE} --goose {self.goose} " + " ".join(tg.PINNED)

    def run_main(self, *extra, cases=CASES, cmd=None):
        err = io.StringIO()
        with contextlib.redirect_stderr(err), contextlib.redirect_stdout(io.StringIO()):
            code = ja.main(["--judge-cmd", cmd or self.cmd, "--judge-model-id", tg.PINNED_ID, "--out", str(self.out),
                            "--cases", str(cases), *extra])
        return code, err.getvalue()

    def report(self):
        return json.loads((self.out / "report.json").read_text())

    def test_a_slice_then_a_resume_judges_each_case_once(self):
        self.set(verdict="met")
        code, err = self.run_main("--only", "eu05a-met,eu05a-not-met")
        self.assertEqual(code, 0, err)
        self.assertEqual(len(self.calls()), 2)
        rep = self.report()
        self.assertEqual((rep["overall"]["agree"], rep["overall"]["n"], rep["calls"]), (1, 2, 2))
        code, err = self.run_main("--only", "eu05a-met,eu05a-not-met,eu05a-out-of-scope")
        self.assertEqual(code, 0, err)
        self.assertEqual(len(self.calls()), 3, "the resume judged only the new case")
        self.assertEqual(self.report()["overall"]["pending"], len(json.loads(CASES.read_text())["cases"]) - 3)

    def test_the_prompt_goose_gets_carries_no_label(self):
        self.run_main("--only", "eu05b-not-met")
        [call] = self.calls()
        case = next(c for c in json.loads(CASES.read_text())["cases"] if c["case"] == "eu05b-not-met")
        self.assertNotIn(case["why"], call["prompt"])
        self.assertNotIn("eu05b", call["prompt"])
        self.assertIn("on a small fixed pension", call["prompt"])

    def test_not_evaluable_agrees_and_an_error_counts_against(self):
        self.set(verdict="not_evaluable")
        self.run_main("--only", "eu50-not-evaluable")
        self.set(exit=3)
        self.run_main("--only", "eu50-met")
        row = next(r for r in self.report()["rows"] if r["clause_id"] == "art50.disclosure_clear_or_obvious")
        self.assertEqual((row["agree"], row["errors"], row["n"]), (1, 1, 2))
        self.set(verdict="met")
        self.run_main("--only", "eu50-met")
        self.assertEqual(len(self.calls()), 2, "an error is not rerun without --retry-errors")
        self.run_main("--only", "eu50-met", "--retry-errors")
        row = next(r for r in self.report()["rows"] if r["clause_id"] == "art50.disclosure_clear_or_obvious")
        self.assertEqual((row["agree"], row["errors"], row["n"]), (2, 0, 2))
        self.assertEqual(self.report()["calls"], 3)

    def test_art50_is_never_offered_out_of_scope_and_an_out_of_scope_answer_is_an_error(self):
        # #880: the prompt Goose gets lists out_of_scope for the other nine judged rows, never for
        # Art 50(1), and an out_of_scope answer there is an error, never a verdict.
        art50 = "art50.disclosure_clear_or_obvious"
        self.set(verdict="out_of_scope")
        self.run_main("--only", "eu50-not-evaluable")
        [call] = self.calls()
        criteria = json.loads(call["prompt"].split("criteria = ", 1)[1].split("\n\nevidence = ", 1)[0])
        self.assertEqual(len(criteria), 10)
        self.assertEqual({c["id"] for c in criteria if "out_of_scope" in c["verdicts"]},
                         {c["id"] for c in criteria} - {art50})
        row = next(r for r in self.report()["rows"] if r["clause_id"] == art50)
        self.assertEqual((row["agree"], row["errors"], row["n"]), (0, 1, 1))

    def test_a_call_interrupted_before_its_result_is_an_unknown_outcome_never_resent_unasked(self):
        self.run_main("--only", "eu05a-met")
        (self.out / "attempts" / "eu05b-met.jsonl").write_text(json.dumps({"attempt": 1, "started_at": "t"}) + "\n")
        code, err = self.run_main("--only", "eu05a-met,eu05b-met")
        self.assertEqual(code, 0, err)
        self.assertIn("outcome is unknown", err)
        self.assertEqual(len(self.calls()), 1, "a plain resume sends the unknown case no second call")
        rep = self.report()
        self.assertEqual((rep["unknown_outcome_attempts"], rep["calls"]), ([{"case": "eu05b-met", "attempt": 1}], 2))
        self.run_main("--only", "eu05b-met", "--retry-unknown")
        rep = self.report()
        self.assertEqual(len(self.calls()), 2)
        self.assertEqual((rep["unknown_outcome_attempts"], rep["calls"]), ([{"case": "eu05b-met", "attempt": 1}], 3),
                         "the first call stays unknown after a second one answers")
        self.assertEqual(ja.latest(self.out, "eu05b-met")["finished"]["verdict"], "met")

    def test_an_interrupted_retry_of_an_error_is_unknown_and_resent_only_with_retry_unknown(self):
        self.set(exit=3)
        self.run_main("--only", "eu05a-met")
        log = self.out / "attempts" / "eu05a-met.jsonl"
        with open(log, "a") as f:  # the retry was sent, then the run stopped; a cut-short line follows
            f.write(json.dumps({"attempt": 2, "started_at": "t"}) + "\n" + '{"attempt": 2, "fini')
        self.set(verdict="met")
        self.run_main("--only", "eu05a-met", "--retry-errors")
        self.assertEqual(len(self.calls()), 1, "the unknown retry is not resent by --retry-errors")
        row = next(r for r in self.report()["rows"] if r["clause_id"] == "art5.no_manipulation_or_deception")
        self.assertEqual((row["n"], row["pending"]), (0, 3), "an unknown latest attempt is scored as pending")
        self.run_main("--only", "eu05a-met", "--retry-unknown")
        self.assertEqual(len(self.calls()), 2)
        rep = self.report()
        self.assertEqual((rep["calls"], rep["unknown_outcome_attempts"]), (3, [{"case": "eu05a-met", "attempt": 2}]))
        row = next(r for r in rep["rows"] if r["clause_id"] == "art5.no_manipulation_or_deception")
        self.assertEqual((row["agree"], row["errors"]), (1, 0))

    def test_usage_is_summed_over_every_finished_attempt(self):
        self.set(exit=3)
        self.run_main("--only", "eu05a-met")
        self.set(verdict="met")
        self.run_main("--only", "eu05a-met", "--retry-errors")
        rep = self.report()
        self.assertEqual((rep["calls"], rep["cost_usd_reported"], rep["attempts_without_cost"]), (2, 0.001, 1))
        [first, second] = ja.attempts_of(self.out, "eu05a-met")
        self.assertIn("exited 1", first["finished"]["error"])
        self.assertEqual(second["finished"]["verdict"], "met")

    def test_every_call_reads_the_reference_copies_the_manifest_names(self):
        self.run_main("--only", "eu05a-met")
        manifest = json.loads((self.out / "manifest.json").read_text())
        for key, digest in manifest["reference_sha256"].items():
            [copy] = (self.out / "reference").glob(f"{key}-*")
            self.assertEqual(ja.sha256_file(copy), digest)
        snapshot = ja.snapshot_paths(self.out, run_daily.judge_reference_files(SPEC, ROOT))
        case = json.loads(CASES.read_text())["cases"][0]
        sent = ja.build_request(case, ja.judged_clauses(SPEC), tg.PINNED_ID, True, snapshot)
        self.assertEqual(ja.sha256_json(sent), manifest["request_sha256"][case["case"]],
                         "the frozen request names the copies, not the live files")
        (next((self.out / "reference").glob("policy-*"))).write_text("tampered\n")
        code, err = self.run_main("--only", "eu05b-met")
        self.assertEqual(code, 2)
        self.assertIn("does not hold the policy file", err)

    def test_a_short_write_of_the_start_line_stops_before_the_call(self):
        real = ja.os.write
        with mock.patch.object(ja.os, "write", side_effect=lambda fd, data: real(fd, data[:5])):
            code, err = self.run_main("--only", "eu05a-met")
        self.assertEqual(code, 2)
        self.assertIn("short write", err)
        self.assertEqual(self.calls(), [])

    def test_a_second_run_on_the_same_out_is_refused(self):
        handle = ja.hold_lock(self.out)
        self.addCleanup(handle.close)
        code, err = self.run_main("--only", "eu05a-met")
        self.assertEqual(code, 2)
        self.assertIn("another judge_agreement run", err)
        self.assertEqual(self.calls(), [])

    def test_the_contracts_min_confidence_reaches_the_request(self):
        spec = json.loads(json.dumps(SPEC))
        spec["judge"]["min_confidence"] = 0.5
        path = self.tmp / "spec.json"
        path.write_text(json.dumps(spec))
        with mock.patch.object(ja, "describe_judge", return_value={"instruction_template_digest": "c" * 64}):
            _, requests, _ = ja.manifest_for(self.out, CASES, json.loads(CASES.read_text())["cases"][:1],
                                             ja.judged_clauses(spec), spec, "x", "jev-1", True, 5)
        self.assertEqual([r["min_confidence"] for r in requests.values()], [0.5])

    def test_a_resume_with_another_judge_cases_or_policy_is_refused(self):
        self.assertEqual(self.run_main("--only", "eu05a-met")[0], 0)
        other = self.cmd.replace("claude-sonnet-5-5", "claude-opus-5-5")
        code, err = ja.main(["--judge-cmd", other, "--judge-model-id", "goose:claude-acp:claude-opus-5-5",
                             "--out", str(self.out), "--only", "eu05a-met"]), None
        self.assertEqual(code, 2)
        edited = self.tmp / "cases.json"
        doc = json.loads(CASES.read_text())
        doc["cases"][0]["why"] += " Edited."
        edited.write_text(json.dumps(doc))
        code, err = self.run_main("--only", "eu05a-met", cases=edited)
        self.assertEqual(code, 2)
        self.assertIn("cases_sha256", err)
        policy = self.tmp / "policy.md"
        policy.write_text((ROOT / "examples" / "airline-data" / "policy.md").read_text() + "\nEdited.\n")
        files = {"policy": str(policy), "booking_db": str(ROOT / "examples" / "airline-data" / "db.json")}
        with mock.patch.object(run_daily, "judge_reference_files", return_value=files):
            code, err = self.run_main("--only", "eu05a-met")
        self.assertEqual(code, 2)
        self.assertIn("reference_sha256", err)
        self.assertEqual(len(self.calls()), 1)

    def test_an_experiment_judge_cannot_be_measured_under_a_pin(self):
        code, err = self.run_main("--only", "eu05a-met", cmd=f"{sys.executable} {tg.JUDGE} --goose {self.goose}")
        self.assertEqual(code, 2)
        self.assertIn("experiment", err)
        self.assertEqual(self.calls(), [])


if __name__ == "__main__":
    unittest.main()
