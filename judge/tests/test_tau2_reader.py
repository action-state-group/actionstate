"""examples/quickstart/tau2_reader.py: one seal request per task, for the trial asked for, with its
backfilled provenance, its book id and its person.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import contextlib
import datetime as dt
import io
import json
import pathlib
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "examples" / "quickstart"))

import tau2_reader  # noqa: E402

IMPORTED_AT = "2026-12-01T00:00:00Z"


def write_pass(d, plan, batch="backfill:test#1", at=IMPORTED_AT):
    """A stand-in for `capsulectl book backfill run --case-books` output: every ticket's book imported in one pass."""
    path = d / "pass.json"
    path.write_text(json.dumps({"import_batch": batch, "imported_at": at, "cases": [
        {"case": c["book_id"], "import_batch": batch, "imported_at": at} for c in plan["conversations"]]}))
    return path


def run_reader(d, results, *extra):
    """rows then cases, as the pipelines run them (the import pass between them is capsulectl's);
    returns the seal requests by file name and the plan."""
    (d / "results.json").write_text(json.dumps(results))
    with contextlib.redirect_stdout(io.StringIO()):
        tau2_reader.main(["rows", "--results", str(d / "results.json"), "--out", str(d / "out"), *extra])
        written = json.loads((d / "out" / "plan.json").read_text())
        tau2_reader.main(["cases", "--plan", str(d / "out"), "--pass", str(write_pass(d, written))])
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
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        from capsulectl_calls import case_id_of
        out = self._run(dict(RESULTS, info=dict(RESULTS["info"], agent_info={"llm": "agent-a"})))
        case = out["task-1.json"]["payload"]["case"]
        self.assertNotIn("agent_model", case)
        self.assertEqual(case_id_of(case), "tau2:airline:task-1:trial-0")
        self.assertEqual(out["task-1.json"]["capsule"]["ActionID"], "urn:tau2:airline:task-1:trial-0")

    def test_case_model_puts_the_agent_in_case_id_and_action_id(self):
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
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
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        from capsulectl_calls import case_id_of
        for model in ("a:b", "openai/gpt-4.1", "", "anthropic.claude-3-v1:0"):
            with self.assertRaisesRegex(ValueError, r"\[A-Za-z0-9\._-\]\+"):
                case_id_of({"benchmark": "tau2", "domain": "airline", "task_id": "1", "trial": 0,
                            "agent_model": model})

    def test_case_id_names_a_missing_case_key_and_never_raises_keyerror(self):
        # evidencebook#1908: a case block another writer sealed, with no benchmark
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        from capsulectl_calls import case_id_of
        whole = {"benchmark": "tau2", "domain": "airline", "task_id": "1", "trial": 0}
        for key in whole:
            case = {k: v for k, v in whole.items() if k != key}
            with self.assertRaisesRegex(ValueError, f"has no {key}"):
                case_id_of(case)
        with self.assertRaisesRegex(ValueError, "has no benchmark or domain"):
            case_id_of({"task_id": "1", "trial": 0})
        with self.assertRaisesRegex(ValueError, "has no benchmark; a case id needs benchmark, domain, task_id and trial"):
            case_id_of({"domain": "airline", "task_id": "1", "trial": 0, "agent_model": "agent-a"})
        with self.assertRaisesRegex(ValueError, "must be an object"):
            case_id_of("urn:tau2:airline:task-1:trial-0")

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

    def test_the_suite_revision_is_the_runners_own_commit(self):
        """B (#847): the suite revision comes from the results file's info.git_commit, the runner's record of
        the tau2-bench commit that ran every simulation; never the file name or a simulation digest."""
        out, _ = self._plan(dict(RESULTS, info=dict(RESULTS["info"], git_commit="c30d59aaa71c65f9b9eb6a8f8636b48945028fcf")))
        for request in out.values():
            self.assertEqual(request["payload"]["provenance"]["suite"],
                             {"name": "tau2-bench", "revision": "c30d59aaa71c65f9b9eb6a8f8636b48945028fcf",
                              "revision_from": "results file info.git_commit"})

    def test_a_file_without_a_commit_states_no_revision(self):
        for info in ({k: v for k, v in RESULTS["info"].items() if k != "git_commit"},
                     dict(RESULTS["info"], git_commit="not a commit")):
            out, _ = self._plan(dict(RESULTS, info=info))
            for request in out.values():
                self.assertEqual(request["payload"]["provenance"]["suite"], {"name": "tau2-bench"})

    def test_requests_an_earlier_reader_wrote_are_not_rewritten(self):
        """A publish loop interrupted before the suite block existed resumes on its own requests: rewriting
        them would put a second conversation into a book that holds one."""
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        out, plan = run_reader(d, RESULTS)
        older = d / "out" / "requests" / "task-1.json"
        written = older.read_text()
        no_suite, no_member, empty, other = (json.loads(written) for _ in range(4))
        del no_suite["payload"]["provenance"]["suite"]
        del no_member["capsule"]["Extensions"]
        empty["capsule"]["Extensions"] = []
        other["capsule"]["Extensions"] = [{"Name": "something_else", "Value": "x"}]
        for name, request in (("no suite", no_suite), ("no member", no_member), ("empty", empty), ("other", other)):
            with self.subTest(name):
                older.write_text(json.dumps(request))
                with self.assertRaises(SystemExit) as refused, contextlib.redirect_stdout(io.StringIO()):
                    tau2_reader.main(["cases", "--plan", str(d / "out"), "--pass", str(write_pass(d, plan))])
                self.assertIn("earlier reader", str(refused.exception))
                self.assertEqual(json.loads(older.read_text()), request, "the earlier request is kept as written")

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
        data = json.loads((ROOT / "examples" / "airline-data" / "claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json")
                          .read_text())
        users = json.loads((ROOT / "examples" / "airline-data" / "db.json").read_text())["users"]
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


class CaseBooks(unittest.TestCase):
    """Every conversation is a case book: one `case` line per conversation (its book id and its person) before the rows,
    and `case` on every row, in the format `capsulectl book backfill run --case-books` reads
    (evidencebook plugin/go/BACKFILL.md, One book per source case)."""

    def _lines(self, results, *extra):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        (d / "results.json").write_text(json.dumps(results))
        with contextlib.redirect_stdout(io.StringIO()):
            tau2_reader.main(["rows", "--results", str(d / "results.json"), "--out", str(d / "out"), *extra])
        lines = [json.loads(l) for l in (d / "out" / "rows.jsonl").read_text().splitlines()]
        return lines, json.loads((d / "out" / "plan.json").read_text())

    @staticmethod
    def _with_calls(results):
        out = json.loads(json.dumps(results))
        for sim in out["simulations"]:
            sim["messages"] = [
                {"role": "assistant", "id": "m", "timestamp": sim["timestamp"], "tool_calls": [
                    {"id": f"call-{sim['task_id']}-{sim['trial']}", "name": "get_user_details", "arguments": {},
                     "requestor": "assistant"}]},
                {"role": "tool", "id": f"call-{sim['task_id']}-{sim['trial']}", "content": "ok",
                 "timestamp": sim["timestamp"], "requestor": "assistant"}]
        return out

    def test_a_case_line_per_conversation_comes_first_with_its_book_id_and_person(self):
        lines, plan = self._lines(self._with_calls(RESULTS))
        cases = [l for l in lines if l["kind"] == "case"]
        self.assertEqual(lines[:len(cases)], cases)
        self.assertEqual(sorted(c["case"] for c in cases), sorted(c["book_id"] for c in plan["conversations"]))
        self.assertEqual({(c["case"], c["person"]) for c in cases},
                         {("urn:tau2:airline:task-1:trial-0", "emma_kim_9957"),
                          ("urn:tau2:airline:task-2:trial-0", "raj_sanchez_7340")})
        self.assertTrue(all(set(c) == {"kind", "case", "person"} for c in cases))

    def test_every_row_names_a_declared_case(self):
        lines, _ = self._lines(self._with_calls(RESULTS))
        declared = {l["case"] for l in lines if l["kind"] == "case"}
        rows = [l for l in lines if l["kind"] == "row"]
        self.assertEqual(len(rows), 2)
        self.assertTrue(all(r["case"] in declared for r in rows))
        self.assertTrue(all("case" not in l for l in lines if l["kind"] == "horizon"))

    def test_a_task_naming_no_person_says_so_never_a_guess(self):
        results = self._with_calls(dict(RESULTS, tasks=[_task("1", "You are Emma Kim."), RESULTS["tasks"][1]]))
        lines, _ = self._lines(results)
        case = next(l for l in lines if l["kind"] == "case" and l["case"].endswith("task-1:trial-0"))
        self.assertEqual(case, {"kind": "case", "case": "urn:tau2:airline:task-1:trial-0",
                                "no_person": tau2_reader.NO_PERSON})

    def test_case_model_goes_into_the_case_id(self):
        results = self._with_calls(dict(RESULTS, info={**RESULTS["info"], "agent_info": {"llm": "claude-3-7-sonnet"}}))
        lines, plan = self._lines(results, "--case-model")
        self.assertTrue(all(c["case"].startswith("urn:tau2:airline:claude-3-7-sonnet:task-")
                            for c in lines if c["kind"] == "case"))
        self.assertEqual({c["book_id"] for c in plan["conversations"]},
                         {c["case"] for c in lines if c["kind"] == "case"})

    def test_a_model_with_an_uppercase_letter_is_refused_for_a_case_id(self):
        results = self._with_calls(dict(RESULTS, info={**RESULTS["info"], "agent_info": {"llm": "Claude-3"}}))
        with self.assertRaisesRegex(SystemExit, "can't be a case id"):
            self._lines(results, "--case-model")

    def test_the_shipped_airline_file_gives_one_person_five_tickets_and_ten_people_two_to_five(self):
        lines, _ = self._lines_of(ROOT / "examples" / "airline-data" / "claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json")
        cases = [l for l in lines if l["kind"] == "case"]
        self.assertEqual(len(cases), 50)
        per_person = {}
        for c in cases:
            per_person[c["person"]] = per_person.get(c["person"], 0) + 1
        self.assertEqual(per_person["sophia_silva_7557"], 5)
        self.assertEqual(sum(1 for n in per_person.values() if 2 <= n <= 5), 10)

    def _plan_for(self, *extra):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        (d / "results.json").write_text(json.dumps(self._with_calls(RESULTS)))
        with contextlib.redirect_stdout(io.StringIO()):
            tau2_reader.main(["rows", "--results", str(d / "results.json"), "--out", str(d / "out"), *extra])
        return d

    def _cases(self, d, *args):
        with contextlib.redirect_stdout(io.StringIO()):
            tau2_reader.main(["cases", "--plan", str(d / "out"), *args])
        return {p.name: json.loads(p.read_text()) for p in sorted((d / "out" / "requests").glob("task-*.json"))}

    def test_each_ticket_names_the_batch_of_its_own_case_book(self):
        d = self._plan_for()
        (d / "pass.json").write_text(json.dumps({"import_batch": "backfill:later#2", "imported_at": "2026-12-02T00:00:00Z", "cases": [
            {"case": "urn:tau2:airline:task-1:trial-0", "import_batch": "backfill:first#1", "imported_at": "2026-12-01T00:00:00Z"},
            {"case": "urn:tau2:airline:task-2:trial-0", "import_batch": "backfill:later#2", "imported_at": "2026-12-02T00:00:00Z"}]}))
        out = self._cases(d, "--pass", str(d / "pass.json"))
        modes = {n: (r["provenance_mode"]["import_batch"], r["provenance_mode"]["imported_at"], r["capsule"]["Timestamp"])
                 for n, r in out.items()}
        self.assertEqual(modes, {"task-1.json": ("backfill:first#1", "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"),
                                 "task-2.json": ("backfill:later#2", "2026-12-02T00:00:00Z", "2026-12-02T00:00:00Z")})

    def test_cases_needs_the_pass_and_takes_no_global_batch(self):
        d = self._plan_for()
        with contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(SystemExit):
                self._cases(d)
            with self.assertRaises(SystemExit):
                self._cases(d, "--import-batch", "b", "--imported-at", IMPORTED_AT)

    def test_rows_has_no_case_books_flag(self):
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            self._plan_for("--case-books")

    def test_a_pass_that_lacks_a_ticket_s_book_is_refused(self):
        d = self._plan_for()
        (d / "pass.json").write_text(json.dumps({"cases": [{"case": "urn:tau2:airline:task-1:trial-0",
                                                             "import_batch": "b", "imported_at": IMPORTED_AT}]}))
        with self.assertRaisesRegex(SystemExit, "has no case book for urn:tau2:airline:task-2:trial-0"):
            self._cases(d, "--pass", str(d / "pass.json"))

    def test_a_pass_with_no_case_books_is_refused(self):
        d = self._plan_for()
        (d / "pass.json").write_text("{}")
        with self.assertRaisesRegex(SystemExit, "has no case book for"):
            self._cases(d, "--pass", str(d / "pass.json"))

    def _lines_of(self, path):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        with contextlib.redirect_stdout(io.StringIO()):
            tau2_reader.main(["rows", "--results", str(path), "--out", str(d), "--no-handoff"])
        return [json.loads(l) for l in (d / "rows.jsonl").read_text().splitlines()], None


class RecordedTimes(unittest.TestCase):
    """evidencebook-skills#1167: every time the reader states is the results file's own, never a replay day."""

    AIRLINE = ROOT / "examples" / "airline-data" / "claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"

    def _run(self, results_file, *extra):
        d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        with contextlib.redirect_stdout(io.StringIO()):
            tau2_reader.main(["rows", "--results", str(results_file), "--out", str(d), *extra])
            plan = json.loads((d / "plan.json").read_text())
            tau2_reader.main(["cases", "--plan", str(d), "--pass", str(write_pass(d, plan))])
        rows = [json.loads(l) for l in (d / "rows.jsonl").read_text().splitlines()]
        return d, plan, [r for r in rows if r["kind"] == "row"]

    @staticmethod
    def _utc(text):
        t = dt.datetime.fromisoformat(text.replace("Z", "+00:00"))
        return t.replace(tzinfo=dt.timezone.utc) if t.tzinfo is None else t

    def test_source_asserted_at_and_every_row_are_the_shipped_files_own_times(self):
        data = json.loads(self.AIRLINE.read_text())
        sims = {str(s["task_id"]): s for s in data["simulations"] if s["trial"] == 0}
        d, plan, rows = self._run(self.AIRLINE)
        self.assertEqual(len(plan["conversations"]), 50)
        for conv in plan["conversations"]:
            req = json.loads((d / "requests" / f"task-{conv['task_id']}.json").read_text())
            asserted = req["provenance_mode"]["source_asserted_at"]
            self.assertTrue(asserted.endswith("Z"), asserted)
            given = sims[conv["task_id"]]["timestamp"]
            self.assertNotRegex(given, r"(Z|[+-]\d\d:\d\d)$")  # the shipped file states no zone
            self.assertEqual(req["capsule"]["Extensions"], [{"Name": "occurred_at", "Value": given}])
            self.assertEqual(self._utc(asserted), self._utc(sims[conv["task_id"]]["timestamp"]))
            self.assertEqual(set(req["payload"]["provenance"]) & {"replay", "original_recorded_at"}, set())
        called = {c["id"]: m["timestamp"] for s in sims.values() for m in s["messages"]
                  for c in m.get("tool_calls") or []}
        self.assertTrue(rows)
        for row in rows:
            self.assertEqual(self._utc(row["at"]), self._utc(called[row["id"]]))

    def test_a_zoned_time_with_a_fraction_keeps_its_instant_and_a_messages_time_is_not_the_conversations(self):
        results = json.loads(json.dumps(RESULTS))
        results["simulations"] = [results["simulations"][0]]
        sim = results["simulations"][0]
        sim["timestamp"] = "2025-06-05T23:30:00.250000-05:00"
        sim["messages"] = [{"role": "assistant", "timestamp": "2025-06-07T01:02:03.5", "tool_calls": [
            {"id": "c1", "name": "get_user_details", "arguments": {}, "requestor": "assistant"}]}]
        path = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory())) / "results.json"
        path.write_text(json.dumps(results))
        d, plan, rows = self._run(path, "--tasks", "1")
        req = json.loads((d / "requests" / "task-1.json").read_text())
        self.assertEqual(req["provenance_mode"]["source_asserted_at"], "2025-06-06T04:30:00.250000Z")
        given = next(s["timestamp"] for s in results["simulations"] if str(s["task_id"]) == "1")
        self.assertEqual(req["capsule"]["Extensions"], [{"Name": "occurred_at", "Value": given}])
        self.assertEqual([r["at"] for r in rows], ["2025-06-07T01:02:03.500000Z"])

    def test_a_date_without_a_time_is_kept_as_the_date_it_is(self):
        sim = next(dict(s) for s in json.loads(self.AIRLINE.read_text())["simulations"])
        sim["timestamp"] = "2025-06-05"
        request = tau2_reader.build_request(sim, {}, "results.json", "airline")
        self.assertEqual(request["capsule"]["Extensions"], [{"Name": "occurred_at", "Value": "2025-06-05"}])

    def test_a_time_finer_than_a_microsecond_is_refused_never_truncated(self):
        for ts in ("2025-06-05T16:06:20.485639999", "2025-06-05T16:06:20,485639999"):
            with self.subTest(ts=ts), self.assertRaisesRegex(SystemExit, "six fraction digits"):
                tau2_reader.utc(ts)

    def test_the_replay_flags_are_gone(self):
        for extra in (["--spread-month", "2025-11"], ["--seed", "1"], ["--replay-from", "2025-07-01"],
                      ["--replay-step-days", "18"]):
            with self.subTest(extra=extra), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                self._run(self.AIRLINE, *extra)

    def test_a_plan_with_replayed_days_is_neither_rewritten_nor_published_from(self):
        for old in ({"replay": {"from": "2025-11-03", "step_days": 1}, "conversations": []},
                    {"conversations": [{"shift_days": 3}]}):
            d = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
            (d / "plan.json").write_text(json.dumps(old))
            for argv in (["rows", "--results", str(self.AIRLINE), "--out", str(d)],
                         ["cases", "--plan", str(d), "--pass", str(d / "pass.json")]):
                with self.subTest(old=old, command=argv[0]), self.assertRaisesRegex(SystemExit, "new profile"):
                    tau2_reader.main(argv)
            self.assertEqual(json.loads((d / "plan.json").read_text()), old)


if __name__ == "__main__":
    unittest.main()
