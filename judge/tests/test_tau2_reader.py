"""demo/quickstart/tau2_reader.py: one seal request per task, for the trial asked for, with its
backfilled provenance, its book id and its person.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import contextlib
import io
import json
import pathlib
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "demo" / "quickstart"))

import tau2_reader  # noqa: E402

IMPORTED_AT = "2026-12-01T00:00:00Z"


def run_reader(d, results, *extra):
    """rows then cases, as the pipelines run them (the import pass between them is capsulectl's);
    returns the seal requests by file name and the plan."""
    (d / "results.json").write_text(json.dumps(results))
    with contextlib.redirect_stdout(io.StringIO()):
        tau2_reader.main(["rows", "--results", str(d / "results.json"), "--out", str(d / "out"), *extra])
        tau2_reader.main(["cases", "--plan", str(d / "out"), "--import-batch", "backfill:test#1",
                          "--imported-at", IMPORTED_AT])
    plan = json.loads((d / "out" / "plan.json").read_text())
    return {p.name: json.loads(p.read_text()) for p in sorted((d / "out" / "requests").glob("task-*.json"))}, plan


def _sim(task_id, trial):
    return {"id": f"sim-{task_id}-{trial}", "task_id": task_id, "trial": trial,
            "timestamp": f"2025-06-05T14:1{trial}:05Z",
            "messages": [{"role": "user", "content": f"task {task_id} trial {trial}"}]}


def _task(task_id, known_info):
    return {"id": task_id, "user_scenario": {"instructions": {"known_info": known_info}}}


RESULTS = {"info": {"environment_info": {"domain_name": "airline"}},
           "tasks": [_task("1", "You are Emma Kim.\nYour user id is emma_kim_9957."),
                     _task("2", "Your user id is: 'raj_sanchez_7340'.")],
           "simulations": [_sim(t, n) for t in ("1", "2") for n in (0, 1)]}


class Trial(unittest.TestCase):
    def _run(self, *extra):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        return run_reader(d, RESULTS, *extra)[0]

    def test_default_is_trial_zero(self):
        out = self._run()
        self.assertEqual(sorted(out), ["task-1.json", "task-2.json"])
        self.assertEqual({r["payload"]["case"]["trial"] for r in out.values()}, {0})

    def test_trial_one_seals_each_task_s_trial_one_run(self):
        out = self._run("--trial", "1")
        self.assertEqual(sorted(out), ["task-1.json", "task-2.json"])
        for name, request in out.items():
            self.assertEqual(request["payload"]["case"]["trial"], 1)
            self.assertTrue(request["capsule"]["ActionID"].endswith(":trial-1"))
            self.assertIn("trial 1", request["payload"]["agent_interaction"]["messages"][0]["content"])

    def test_a_trial_the_file_does_not_hold_is_refused(self):
        with self.assertRaisesRegex(SystemExit, "no trial-7 simulations"):
            self._run("--trial", "7")

    def test_a_negative_trial_is_refused(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            self._run("--trial", "-1")


class CaseModel(unittest.TestCase):
    """--case-model names the agent model in the case, so two agents' runs of one
    task and trial are two cases with two case ids."""

    def _run(self, results, *extra):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        return run_reader(d, results, *extra)[0]

    def test_default_case_has_no_model_and_the_old_id(self):
        sys.path.insert(0, str(ROOT / "scripts"))
        from capsulectl_calls import case_id_of
        out = self._run(dict(RESULTS, info=dict(RESULTS["info"], agent_info={"llm": "agent-a"})))
        case = out["task-1.json"]["payload"]["case"]
        self.assertNotIn("agent_model", case)
        self.assertEqual(case_id_of(case), "tau2:airline:task-1:trial-0")
        self.assertEqual(out["task-1.json"]["capsule"]["ActionID"], "urn:tau2:airline:task-1:trial-0")

    def test_case_model_puts_the_agent_in_case_id_and_action_id(self):
        sys.path.insert(0, str(ROOT / "scripts"))
        from capsulectl_calls import case_id_of
        ids = set()
        for llm in ("agent-a", "agent-b"):
            out = self._run(dict(RESULTS, info=dict(RESULTS["info"], agent_info={"llm": llm})), "--case-model")
            request = out["task-1.json"]
            self.assertEqual(request["payload"]["case"]["agent_model"], llm)
            self.assertEqual(request["capsule"]["ActionID"], f"urn:tau2:airline:{llm}:task-1:trial-0")
            ids.add(case_id_of(request["payload"]["case"]))
        self.assertEqual(ids, {"tau2:airline:agent-a:task-1:trial-0", "tau2:airline:agent-b:task-1:trial-0"})

    def test_case_model_without_an_agent_llm_is_refused(self):
        with self.assertRaisesRegex(SystemExit, "names no agent_info.llm"):
            self._run(RESULTS, "--case-model")

    def test_case_id_refuses_a_model_with_a_colon_or_a_slash(self):
        sys.path.insert(0, str(ROOT / "scripts"))
        from capsulectl_calls import case_id_of
        for model in ("a:b", "openai/gpt-4.1", "", "anthropic.claude-3-v1:0"):
            with self.assertRaisesRegex(ValueError, r"\[A-Za-z0-9\._-\]\+"):
                case_id_of({"benchmark": "tau2", "domain": "airline", "task_id": "1", "trial": 0,
                            "agent_model": model})

    def test_a_model_every_reader_would_refuse_is_refused_before_anything_is_written(self):
        # The book is append-only: a model that can't go in a case id is refused by `rows`,
        # before a plan or a seal request exists, not when the case is read.
        for llm in ("anthropic.claude-3-5-sonnet-20240620-v1:0", "openai/gpt-4.1"):
            d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
            with self.assertRaises(SystemExit) as cm:
                run_reader(d, dict(RESULTS, info=dict(RESULTS["info"], agent_info={"llm": llm})), "--case-model")
            self.assertIn("can't go in a case id", str(cm.exception.code))
            self.assertIn(repr(llm), str(cm.exception.code))
            self.assertFalse((d / "out").exists())

    def test_a_rejected_case_model_leaves_the_prior_request_files_in_place(self):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        good = dict(RESULTS, info=dict(RESULTS["info"], agent_info={"llm": "gpt-4.1-2025-04-14"}))
        run_reader(d, good, "--case-model")
        before = {p.name: p.read_text() for p in (d / "out" / "requests").glob("task-*.json")}
        self.assertEqual(sorted(before), ["task-1.json", "task-2.json"])
        bad = dict(RESULTS, info=dict(RESULTS["info"], agent_info={"llm": "openai/gpt-4.1"}))
        (d / "bad.json").write_text(json.dumps(bad))
        with self.assertRaises(SystemExit), contextlib.redirect_stdout(io.StringIO()):
            tau2_reader.main(["rows", "--results", str(d / "bad.json"), "--out", str(d / "out"), "--case-model"])
        self.assertEqual({p.name: p.read_text() for p in (d / "out" / "requests").glob("task-*.json")}, before)

    def test_a_model_without_a_colon_or_a_slash_is_sealed(self):
        out = self._run(dict(RESULTS, info=dict(RESULTS["info"], agent_info={"llm": "gpt-4.1-2025-04-14"})),
                        "--case-model")
        self.assertEqual(out["task-1.json"]["payload"]["case"]["agent_model"], "gpt-4.1-2025-04-14")


class Backfilled(unittest.TestCase):
    """What the reader hands capsulectl: provenance, the ticket's book id, its person."""

    def _plan(self, results=RESULTS, *extra):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        return run_reader(d, results, *extra)

    def test_every_request_declares_backfilled_provenance(self):
        out, plan = self._plan()
        for conv in plan["conversations"]:
            mode = out[f"task-{conv['task_id']}.json"]["provenance_mode"]
            self.assertEqual(mode["mode"], "backfilled")
            self.assertEqual(mode["source_asserted_at"], conv["host_time"])
            self.assertEqual((mode["import_batch"], mode["imported_at"], mode["time_rung"]),
                             ("backfill:test#1", IMPORTED_AT, "self_attested"))
            self.assertEqual(mode["source_ref"]["type"], "tau2-simulation")

    def test_the_book_id_is_the_capsule_action_id(self):
        out, plan = self._plan()
        for conv in plan["conversations"]:
            self.assertEqual(conv["book_id"], out[f"task-{conv['task_id']}.json"]["capsule"]["ActionID"])
        self.assertEqual({c["book_id"] for c in plan["conversations"]}, {"urn:tau2:airline:task-1:trial-0",
                                                                         "urn:tau2:airline:task-2:trial-0"})

    def test_the_person_is_the_user_id_the_task_states(self):
        _, plan = self._plan()
        self.assertEqual({c["task_id"]: c["person"] for c in plan["conversations"]},
                         {"1": "emma_kim_9957", "2": "raj_sanchez_7340"})
        self.assertNotIn("person_note", plan["conversations"][0])

    def test_a_task_naming_no_user_has_no_person_never_a_guess(self):
        results = dict(RESULTS, tasks=[_task("1", "You are Emma Kim."), _task("2", None)])
        _, plan = self._plan(results)
        for conv in plan["conversations"]:
            self.assertIsNone(conv["person"])
            self.assertEqual(conv["person_note"], "no person named")

    def test_user_id_forms_the_airline_file_uses(self):
        for known, want in (("Your user id is: anya_garcia_5901.", "anya_garcia_5901"),
                            ("Your user id is 'daiki_muller_1116'.", "daiki_muller_1116"),
                            ("Your user id is  anya_garcia_5901.\n\nYour reservation id is 3RK2T9.", "anya_garcia_5901")):
            self.assertEqual(tau2_reader.person_of(_task("0", known)), (want, None))

    def test_every_airline_task_in_the_shipped_file_names_a_person_in_its_user_db(self):
        data = json.loads((ROOT / "airline-data" / "claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json")
                          .read_text())
        users = json.loads((ROOT / "airline-data" / "db.json").read_text())["users"]
        people = [tau2_reader.person_of(t)[0] for t in data["tasks"]]
        self.assertEqual(len(people), 50)
        self.assertTrue(all(p in users for p in people), people)

    def test_a_rerun_clears_requests_of_tasks_no_longer_chosen(self):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        run_reader(d, RESULTS)
        run_reader(d, RESULTS, "--tasks", "2")
        self.assertEqual([p.name for p in (d / "out" / "requests").glob("task-*.json")], ["task-2.json"])

    def test_a_negative_trial_is_refused(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            self._plan(RESULTS, "--trial", "-1")


if __name__ == "__main__":
    unittest.main()
