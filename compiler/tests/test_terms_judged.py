"""A deal pack's judged rows through the `terms` verbs (evidencebook#1724): the sample-first and no-raw-rows
rules, four labelled sales run as fixtures, `ask:`, the judge named by `compare`, and what `publish` keeps back.

    python3 -m unittest discover -s compiler/tests -p 'test_terms_judged.py'
"""
import contextlib
import copy
import io
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
import unittest.mock

import jsonschema
import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
for sub in ("compiler", "compiler/studio", "compiler/evaluators"):
    sys.path.insert(0, str(ROOT / sub))

import case_eval  # noqa: E402
import terms  # noqa: E402
import two_case  # noqa: E402

BASE = yaml.safe_load((ROOT / "packs" / "sticker-sale" / "pack-source.yaml").read_text())
TRADES = json.loads((ROOT / "vectors" / "skills" / "sticker-sale" / "trades.json").read_text())["trades"]
GENERATED = "2026-11-04T12:00:00Z"
SECRET = "buyer@example.invalid"


def judged_source(**top):
    src = copy.deepcopy(BASE)
    src["judge"] = {"model_id": "jev-1.13.0"}
    src["rows"].append({"id": "matched_description", "statement": "The goods were as described.", "tier": "judged",
                        "proves": ["description"], "ask": {"derivation": "photos_of_goods"}})
    src.update(top)
    return src


def sales():
    return [dict(t, description=f"sticker {t['deal_id']}", buyer_email=SECRET) for t in TRADES]


class Recorder:
    """A judge stand-in that records every request it is sent and answers from `verdict`."""
    def __init__(self, verdict=lambda request: "met"):
        self.requests, self.verdict = [], verdict

    def __call__(self, request):
        self.requests.append(request)
        return {"verdict": self.verdict(request)}


def call(*argv):
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        code = terms.main([str(a) for a in argv])
    return code, json.loads(out.getvalue()), err.getvalue()


class Workspace(unittest.TestCase):
    def setUp(self):
        # publish refuses an ambient CAPSULECTL_PLUGIN_ROOTS that leaves out the user root (#1224)
        patcher = unittest.mock.patch.dict("os.environ")
        patcher.start()
        self.addCleanup(patcher.stop)
        os.environ.pop("CAPSULECTL_PLUGIN_ROOTS", None)
        os.environ["TYPESAFE_API_KEY"] = "test-key"  # the judge is a recorder; the plan line only needs a key to be present
        os.environ.pop("OPENROUTER_API_KEY", None)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.dir = pathlib.Path(self.tmp.name)
        self.src = self.dir / "pack-source.yaml"
        self.write(judged_source())
        self.deals = self.dir / "sales.json"
        self.deals.write_text(json.dumps(sales()))
        self.ws = self.dir / "ws"

    def write(self, source):
        self.src.write_text(yaml.safe_dump(source, sort_keys=False))

    def run_terms(self, *extra, recorder=None):
        argv = ["run", self.src, "--deals", self.deals, "--dry-run", "--workspace", self.ws, "--generated-at", GENERATED, *extra]
        if recorder is None:
            return call(*argv)
        with unittest.mock.patch.object(case_eval, "pinned_judge", return_value=(recorder, {"route": "test"}, None)):
            return call(*argv)


class SampleFirstAndNoRawRows(Workspace):
    def test_without_consent_no_judge_is_reached_and_every_judged_row_is_undecided(self):
        recorder = Recorder()
        with unittest.mock.patch.object(case_eval, "pinned_judge", return_value=(recorder, {}, None)) as pinned:
            code, res, err = call("run", self.src, "--deals", self.deals, "--dry-run", "--workspace", self.ws,
                                  "--generated-at", GENERATED)
        self.assertEqual(code, 0, res)
        self.assertEqual((recorder.requests, pinned.call_count), ([], 0))
        self.assertEqual((res["judge"]["calls_made"], res["judge"]["sales_sent"], res["judge"]["sent"]), (0, 0, []))
        self.assertEqual(res["judge"]["planned"]["sales_sent"], 5)  # what a run with consent would send, never what this one did
        self.assertFalse(res["judge"]["consent"])
        self.assertNotIn("asks", res)  # nobody asked the judge, so nothing was found insufficient
        self.assertEqual(len(res["could_not_decide"]), 10)  # every sale's judged row
        self.assertEqual(err, "")

    def test_with_consent_the_plan_is_said_first_and_only_the_sample_is_sent(self):
        recorder = Recorder()
        code, res, err = self.run_terms("--judge", "live", recorder=recorder)
        self.assertEqual(code, 0, res)
        self.assertIn("sending 5 of 10 sales to the judge: 5 model calls", err)  # the default sample
        self.assertEqual(len(recorder.requests), 5)
        self.assertEqual(res["judge"]["sales_sent"], 5)
        self.assertEqual(len(res["judge"]["sent"]), 5)
        decided = [d for d, rows in terms.by_deal(json.loads(pathlib.Path(res["result"]).read_text())).items()
                   if rows["matched_description"] == "met"]
        self.assertEqual(sorted(decided), sorted(res["judge"]["sent"]))

    def test_the_judge_reads_only_the_fields_the_row_names(self):
        recorder = Recorder()
        self.run_terms("--judge", "live", recorder=recorder)
        for request in recorder.requests:
            self.assertEqual(list(request["disclosed_facts"]), ["description"])
            self.assertNotIn(SECRET, json.dumps(request))

    def test_the_packs_sample_policy_and_all_sales_set_how_many_are_sent(self):
        self.write(judged_source(sample_policy={"sales": 2, "seed": "s"}))
        recorder = Recorder()
        self.run_terms("--judge", "live", recorder=recorder)
        self.assertEqual(len(recorder.requests), 2)
        again = Recorder()
        self.run_terms("--judge", "live", recorder=again)
        self.assertEqual([r["disclosed_facts"] for r in recorder.requests], [r["disclosed_facts"] for r in again.requests])
        everything = Recorder()
        self.run_terms("--judge", "live", "--all-sales", recorder=everything)
        self.assertEqual(len(everything.requests), 10)

    def test_an_unreachable_judge_sends_nothing_and_says_why(self):
        with unittest.mock.patch.dict("os.environ", {}, clear=True):
            code, res, err = self.run_terms("--judge", "live")
        self.assertEqual(code, 0, res)
        self.assertIn("no sale is sent: the judge has no key", err)
        self.assertNotIn("sending", err)  # the plan line promises a send only when one can happen
        self.assertEqual((res["judge"]["calls_made"], res["judge"]["sales_sent"]), (0, 0))
        self.assertIn("TYPESAFE_API_KEY", res["judge"]["reason"])
        self.assertNotIn("asks", res)

    def test_a_missing_jevals_package_says_how_to_install_it_not_a_traceback(self):
        mods = {"jev_judge": None, "jevals": None}
        with unittest.mock.patch.dict("os.environ", {"TYPESAFE_API_KEY": "k"}), \
                unittest.mock.patch.dict("sys.modules", {k: v for k, v in mods.items()}):
            sys.modules.pop("jev_judge", None)
            judge, record, why = case_eval.pinned_judge(judged_source(), {"TYPESAFE_API_KEY": "k"})
        self.assertIsNone(judge)
        self.assertIn("pip install jevals==0.1.4", why)
        self.assertNotIn("Traceback", why)

    def test_a_labelled_case_reads_in_the_four_words(self):
        answers = iter(["met", "not_evaluable", "not_met"])
        report = case_eval.run_labeled(judged_source(), [
            {"row": "matched_description", "id": "a", "expect": "met", "input": {"description": "x"}},
            {"row": "matched_description", "id": "b", "expect": "met", "input": {"description": "x"}},
            {"row": "matched_description", "id": "c", "expect": "not_met", "input": {"description": "x"}}],
            {}, consent=True, judge=lambda r: {"verdict": next(answers)})[0]
        self.assertEqual(report["summary"], ["a: you labelled it met; the judge said met",
                                             "b: you labelled it met; the judge could not decide",
                                             "c: you labelled it missed; the judge said missed"])
        for line in report["summary"]:
            self.assertNotIn("not_", line)

    def test_the_result_marks_a_judged_row_judged_and_the_others_recomputed(self):
        _, res, _ = self.run_terms("--judge", "live", recorder=Recorder())
        result = json.loads(pathlib.Path(res["result"]).read_text())
        tiers = {c["id"].rpartition("::")[2]: c.get("tier") for c in result["claims"]}
        self.assertEqual(tiers["matched_description"], "judged")
        self.assertEqual(tiers["price_as_offered"], "recomputed")


class AskAndCompare(Workspace):
    def test_only_a_row_the_judge_itself_found_insufficient_asks_the_counterparty(self):
        # the judge answers not_evaluable for the sales it is shown with an even description number, met for the rest
        recorder = Recorder(lambda r: "not_evaluable" if int(r["disclosed_facts"]["description"][-2:]) % 2 == 0 else "met")
        code, res, _ = self.run_terms("--judge", "live", recorder=recorder)
        asked = sorted(a["deal"] for a in res["asks"])
        self.assertEqual(asked, sorted(d for d in res["judge"]["sent"] if int(d[-2:]) % 2 == 0))
        self.assertTrue(asked and len(asked) < len(res["judge"]["sent"]))
        self.assertEqual({a["ask"] for a in res["asks"]}, {"counterparty"})
        self.assertEqual({a["derivation"] for a in res["asks"]}, {"photos_of_goods"})
        self.assertTrue((pathlib.Path(res["run"]) / "asks.json").exists())
        # the five sales never sent are undecided too, and none of them asks
        self.assertEqual(len(res["could_not_decide"]), 10 - len([d for d in res["judge"]["sent"] if int(d[-2:]) % 2 == 1]))
        self.assertIsNone(case_eval.ask_for({"id": "r", "ask": {"derivation": "x"}}, "met", "d", "counterparty"))
        self.assertIsNone(case_eval.ask_for({"id": "r"}, "not_evaluable", "d", "counterparty"))
        self.assertEqual(case_eval.ask_for({"id": "r", "ask": {"derivation": "x"}}, "not_evaluable", "d", "principal")["ask"], "principal")

    def test_compare_says_the_judge_changed_before_any_row(self):
        _, first, _ = self.run_terms("--judge", "live", recorder=Recorder())
        other = copy.deepcopy(judged_source())
        other["judge"] = {"model_id": "jev-1.13.1"}
        self.write(other)
        recorder = Recorder()
        with unittest.mock.patch.object(case_eval, "pinned_judge",
                                        return_value=(recorder, {"route": "test", "instruction_template_digest": "d2"}, None)):
            _, second, _ = call("run", self.src, "--deals", self.deals, "--dry-run", "--workspace", self.ws,
                                "--generated-at", GENERATED, "--judge", "live")
        code, res, _ = call("compare", first["run"], second["run"], "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        self.assertTrue(res["judge_changed"])
        self.assertTrue(res["summary"][0].startswith("judge changed: jev-1.13.0 via test before, jev-1.13.1 via test after"), res["summary"])

    def test_compare_of_two_runs_by_one_judge_says_nothing_of_it(self):
        _, a, _ = self.run_terms("--judge", "live", recorder=Recorder())
        _, b, _ = self.run_terms("--judge", "live", recorder=Recorder())
        _, res, _ = call("compare", a["run"], b["run"], "--workspace", self.ws)
        self.assertFalse(res["judge_changed"])
        self.assertFalse(res["summary"][0].startswith("judge changed"))


class SamplesAndAttribution(Workspace):
    def test_a_compare_of_two_samples_counts_only_the_sales_both_sent_and_says_the_coverage(self):
        _, small, _ = self.run_terms("--judge", "live", recorder=Recorder())
        _, big, _ = self.run_terms("--judge", "live", "--all-sales", recorder=Recorder())
        code, res, _ = call("compare", small["run"], big["run"], "--workspace", self.ws)
        row = next(r for r in res["rows"] if r["row"] == "matched_description")
        # the same terms and model: more sales judged is not an improvement
        self.assertEqual((row["improved"], row["regressed"], row["tied"]), (0, 0, 5))
        self.assertEqual(row["judged_sales"], {"before": 5, "after": 10, "compared": 5})
        self.assertIn("compared on 5 sales both runs covered (5 before, 10 after)", " ".join(res["summary"]))

    def test_a_failed_judge_call_is_coverage_not_a_regression(self):
        _, first, _ = self.run_terms("--judge", "live", "--all-sales", recorder=Recorder())
        def breaks(request):
            raise ValueError("backend down")
        _, second, _ = self.run_terms("--judge", "live", "--all-sales", recorder=breaks)
        self.assertIn("failures", second["judge"])
        code, res, _ = call("compare", first["run"], second["run"], "--workspace", self.ws)
        row = next(r for r in res["rows"] if r["row"] == "matched_description")
        self.assertEqual((row["result"], row["regressed"], row["judged_sales"]["compared"]), ("Incomparable", 0, 0))

    def test_a_row_that_changes_tier_is_compared_where_each_side_decided_it(self):
        _, judged, _ = self.run_terms("--judge", "live", "--all-sales", recorder=Recorder(lambda r: "not_met"))
        recomputed = judged_source()
        recomputed["rows"] = [r for r in recomputed["rows"] if r["id"] != "matched_description"] + [
            {"id": "matched_description", "statement": "The accepted price matched the price offered.", "tier": "recomputed",
             "check": "price_as_offered", "proves": ["offered_price", "accepted_price"]}]
        del recomputed["judge"]
        self.write(recomputed)
        _, after, _ = call("run", self.src, "--deals", self.deals, "--dry-run", "--workspace", self.ws, "--generated-at", GENERATED)
        _, res, _ = call("compare", judged["run"], after["run"], "--workspace", self.ws)
        row = next(r for r in res["rows"] if r["row"] == "matched_description")
        self.assertEqual(row["judged_sales"], {"before": 10, "after": 10, "compared": 10})
        self.assertEqual(row["improved"], 9)  # 9 of 10 sales met the recomputed row; the judge said not_met for all

    def test_the_sample_policy_is_part_of_the_packs_digest(self):
        a = judged_source(sample_policy={"sales": 2, "seed": "s"})
        b = judged_source(sample_policy={"sales": 2, "seed": "t"})
        import deal_pack
        self.assertNotEqual(deal_pack.definition_digest(a), deal_pack.definition_digest(b))
        self.assertEqual(deal_pack.definition_digest(judged_source()), deal_pack.definition_digest(judged_source()))

    def test_the_openrouter_route_does_not_claim_the_pinned_patch_version(self):
        import jev_judge
        for backend, pinned in ((object.__new__(jev_judge.OpenRouterBackend), False), (object(), True)):
            with unittest.mock.patch.object(jev_judge, "resolve_backend", return_value=backend), \
                    unittest.mock.patch.object(jev_judge, "backend_kind", return_value="jev"):
                judge, record, why = case_eval.pinned_judge(judged_source(), {"TYPESAFE_API_KEY": "k"})
            self.assertIsNone(why)
            self.assertEqual(record["model"] == jev_judge.PINNED_MODEL, pinned, record)
            self.assertEqual("patch build not pinned" in record["model"], not pinned)


class ReadinessCountsOnlyRunnableLabels(unittest.TestCase):
    def test_labels_without_the_fields_the_row_reads_do_not_make_a_term_checkable(self):
        import readiness
        term = {"id": "matched_description", "tier": "judged", "reads": ["description"], "from": "pack", "check": None}
        labels = {"matched_description": [{"deal_id": f"s{i}", "met": True, "input": {"other": 1}} for i in range(4)]}
        status, detail, _ = readiness.status_of(term, {"description"}, readiness.labelled(labels, "matched_description"), None, 10,
                                                readiness.labelled(labels, "matched_description", ["description"]))
        self.assertEqual(status, "needs examples")
        labels = {"matched_description": [{"deal_id": f"s{i}", "met": True, "input": {"description": "x"}} for i in range(4)]}
        status, _, _ = readiness.status_of(term, {"description"}, 4, None, 10, readiness.labelled(labels, "matched_description", ["description"]))
        self.assertEqual(status, "checkable now")
        dup = {"matched_description": labels["matched_description"] + [dict(labels["matched_description"][0])]}
        problems = two_case.row_labels("matched_description", ["description"], dup["matched_description"])[1]
        status, detail, _ = readiness.status_of(term, {"description"}, 4, None, 10,
                                                readiness.labelled(dup, "matched_description", ["description"]), problems[0])
        self.assertEqual(status, "needs examples")  # four valid labels and a duplicate: terms test would refuse the set
        self.assertIn("twice", detail)
        candidate = dict(term, **{"from": "candidate"})
        self.assertEqual(readiness.status_of(candidate, {"description"}, 4, None, 10, 4)[0], "needs examples")


class LabelledFixtures(Workspace):
    def fixtures(self, cases):
        """cases: [{id, expect, input}] written as the row's labels in labels.json."""
        labels = {}
        for c in cases:
            labels.setdefault(c.get("row", "matched_description"), []).append(
                {"deal_id": c["id"], "met": c["expect"] == "met", "input": c["input"]})
        (self.dir / "labels.json").write_text(json.dumps(labels))

    @staticmethod
    def four(expects=("met", "met", "not_met", "not_met")):
        return [{"row": "matched_description", "id": f"sale-{i}", "expect": e, "input": {"description": f"d{i}"}}
                for i, e in enumerate(expects)]

    def read(self, cases):
        self.fixtures(cases)
        return two_case.read_labeled(self.src, judged_source())

    def test_four_labelled_sales_with_repeated_verdicts_are_four_cases(self):
        cases, issues = self.read(self.four())
        self.assertEqual((len(cases), issues), (4, []))
        self.assertEqual(self.read(self.four(("met",) * 4))[1], [])

    def test_too_few_labels_a_repeated_sale_no_input_a_foreign_row_and_a_missing_file_are_refused_by_name(self):
        self.assertTrue(any("matched_description" in i and "3 labelled" in i for i in self.read(self.four()[:3])[1]))
        dup = self.four()
        dup[1]["id"] = dup[0]["id"]
        self.assertTrue(any("twice" in i for i in self.read(dup)[1]))
        bare = self.four()
        bare[0]["input"] = {"unrelated": 1}
        self.assertTrue(any("has no input" in i for i in self.read(bare)[1]))
        foreign = self.four() + [{"row": "price_as_offered", "id": "x", "expect": "met", "input": {"a": 1}}]
        self.assertTrue(any("price_as_offered" in i and "not a judged row" in i for i in self.read(foreign)[1]))
        (self.dir / "labels.json").unlink()
        self.assertTrue(any("is missing" in i for i in two_case.read_labeled(self.src, judged_source())[1]))

    def test_all_four_run_and_a_failing_fourth_fails_the_row(self):
        cases = self.read(self.four())[0]
        said = {"d0": "met", "d1": "met", "d2": "not_met", "d3": "not_met"}
        good = case_eval.run_labeled(judged_source(), cases, {}, consent=True,
                                     judge=Recorder(lambda r: said[r["disclosed_facts"]["description"]]))
        self.assertEqual((good[0]["executed"], good[0]["passed"]), (4, True))
        said["d3"] = "met"
        bad = case_eval.run_labeled(judged_source(), cases, {}, consent=True,
                                    judge=Recorder(lambda r: said[r["disclosed_facts"]["description"]]))
        self.assertEqual((bad[0]["executed"], bad[0]["passed"]), (4, False))
        self.assertEqual([c["ok"] for c in bad[0]["cases"]], [True, True, True, False])

    def test_terms_test_runs_them_only_with_consent_and_never_reports_an_unrun_row_as_passed(self):
        self.fixtures(self.four())
        code, res, _ = call("test", self.src)
        self.assertEqual((code, res["passed"]), (terms.UNRUN, None), res)
        recorder = Recorder(lambda r: "met" if r["disclosed_facts"]["description"] in ("d0", "d1") else "not_met")
        with unittest.mock.patch.object(case_eval, "pinned_judge", return_value=(recorder, {}, None)):
            code, res, _ = call("test", self.src, "--judge", "live")
        self.assertEqual((code, res["passed"]), (0, True), res)
        self.assertEqual(len(recorder.requests), 4)
        self.assertEqual(res["executed"], 2 * 3 + 4)  # the three recomputed rows' two cases, and the four labelled sales


class PublishAndChecker(Workspace):
    def published(self):
        (self.dir / "fixtures").mkdir(exist_ok=True)
        (self.dir / "fixtures" / "two-case.json").write_text("{}")
        (self.dir / "labels.json").write_text("{}")
        code, res, _ = call("publish", self.src, "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        return res

    def test_the_published_folder_holds_no_labels_or_fixtures(self):
        res = self.published()
        folder = pathlib.Path(res["checker"]).parent
        self.assertEqual(sorted(p.name for p in folder.iterdir() if p.suffix in (".json", ".yaml") and not p.name.startswith("rules-checker")),
                         ["compiled.json", "pack-source.yaml"])
        names = " ".join(p.name for p in folder.rglob("*"))
        self.assertNotIn("labeled", names)
        self.assertNotIn("labels", names)
        self.assertNotIn("fixtures", names)

    def test_the_checker_reads_a_judged_row_as_not_applicable_and_its_result_fits_the_shipped_schema(self):
        res = self.published()
        pin = json.loads(pathlib.Path(res["rules_checker_pin"]).read_text())
        sys.path.insert(0, str(ROOT / "compiler" / "tests"))
        import test_terms_studio as t  # noqa: E402
        proc = subprocess.run([str(res["checker"]), *pin["command"][1:]], input=json.dumps(t.check_input("d1", 100, 100)),
                              capture_output=True, text=True)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        result = json.loads(proc.stdout)
        findings = {f["id"]: f for f in result["findings"]}
        self.assertEqual(findings["matched_description"]["verdict"], "not_applicable")
        self.assertNotIn("tier", findings["matched_description"])
        self.assertEqual((result["verdict"], result["tier"]), ("allow", "recomputed"))
        schema = json.loads((ROOT / "deal" / "go" / "internal" / "deal" / "assets" / "external-check-result-v0.schema.json").read_text())
        self.assertEqual([e.message for e in jsonschema.Draft202012Validator(schema).iter_errors(result)], [])


if __name__ == "__main__":
    unittest.main()
