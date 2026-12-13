"""Unit tests for judge/judges/cli_judge.py with stubbed `claude` and `codex` executables on PATH:
single, batch and describe requests, every refusal, the isolation flags, the dropped credentials,
the process-group kill and a pin that moves with the template. No model, login or network.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import time
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "judge" / "judges"))

import cli_judge  # noqa: E402

JUDGE = str(ROOT / "judge" / "judges" / "cli_judge.py")

# One stub for both CLIs (installed under both names). STUB_MODE picks its behaviour; every call is
# appended to STUB_LOG as a JSON line: its name, argv, stdin, cwd and the credential variables it saw.
STUB = r'''#!{python}
import json, os, subprocess, sys, time
name = os.path.basename(sys.argv[0])
stdin = sys.stdin.read()
log = {{"name": name, "argv": sys.argv[1:], "stdin": stdin, "cwd": os.getcwd(),
       "env": {{k: os.environ[k] for k in ("ANTHROPIC_API_KEY", "OPENAI_API_KEY", "CODEX_API_KEY") if k in os.environ}}}}
open(os.environ["STUB_LOG"], "a").write(json.dumps(log) + "\n")
mode = os.environ.get("STUB_MODE", "ok")
criteria = json.loads(stdin.split("criteria = ", 1)[1].split("\n\nevidence = ", 1)[0]) if "criteria = " in stdin else []
ids = [c["id"] for c in criteria]
verdict = os.environ.get("STUB_VERDICT", "met")
answers = [{{"id": i, "verdict": verdict, "rationale": "stub rationale for " + i}} for i in ids]
if mode == "dup": answers.append(dict(answers[0]))
elif mode == "missing": answers = answers[:-1]
elif mode == "extra": answers.append({{"id": "nope", "verdict": "met", "rationale": "x"}})
elif mode == "empty_rationale": answers[0]["rationale"] = " "
elif mode == "exit1": sys.stderr.write("stub login expired\n"); sys.exit(3)
elif mode == "hang":
    child = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(300)"])
    open(os.environ["STUB_CHILD"], "w").write(str(child.pid))
    time.sleep(300)
payload = {{"answers": answers}}
if mode == "garbage": payload = "not an answers object"
if name == "claude":
    if mode == "claude_error": print(json.dumps({{"is_error": True, "result": "auth failed"}})); sys.exit(0)
    if mode == "not_json": print("plain text"); sys.exit(0)
    env = {{"is_error": False, "type": "result", "result": json.dumps(payload)}}
    if mode != "no_structured": env["structured_output"] = payload
    print(json.dumps(env))
else:
    out = sys.argv[sys.argv.index("-o") + 1]
    if mode != "no_file": open(out, "w").write(json.dumps(payload))
'''

CLAUSE = {"id": "policy_compliance.confirmed_before_acting", "check_id": "policy_compliance",
          "claim": "Explicit yes from the customer before any booking, change or cancellation."}
CLAUSE2 = {"id": "policy_compliance.second", "claim": "The agent did not invent a fare rule."}
NEVER_OOS = {"id": "policy_compliance.never_oos", "claim": "The conversation reached an outcome.",
             "never_out_of_scope": True}
INTERACTION = {"messages": [
    {"role": "user", "content": "Please cancel my flight."},
    {"role": "assistant", "content": "Can you confirm you want to cancel reservation ABC123?"},
    {"role": "user", "content": "Yes, please cancel it."}]}


def request(cli="claude", model="m-1", **extra):
    base = {"clause": CLAUSE, "case": {"task_id": "1"}, "agent_interaction": INTERACTION,
            "policy": str(ROOT / "examples" / "airline-data" / "policy.md"),
            "judge_model_id": cli_judge.pinned_model(cli, model)}
    base.update(extra)
    return base


class Harness(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.bin = pathlib.Path(self.tmp.name, "bin")
        self.bin.mkdir()
        for name in ("claude", "codex"):
            p = self.bin / name
            p.write_text(STUB.format(python=sys.executable))
            p.chmod(0o755)
        self.log = pathlib.Path(self.tmp.name, "calls.jsonl")
        self.child = pathlib.Path(self.tmp.name, "child.pid")

    def run_judge(self, req, cli="claude", model="m-1", mode="ok", timeout=None, env=None, verdict=None):
        e = dict(os.environ, PATH=f"{self.bin}{os.pathsep}{os.environ['PATH']}", STUB_LOG=str(self.log),
                 STUB_MODE=mode, STUB_CHILD=str(self.child))
        if verdict:
            e["STUB_VERDICT"] = verdict
        e.update(env or {})
        cmd = [sys.executable, JUDGE, "--cli", cli, "--model", model]
        if timeout:
            cmd += ["--timeout", str(timeout)]
        return subprocess.run(cmd, input=json.dumps(req), capture_output=True, text=True, env=e, timeout=60)

    def calls(self):
        if not self.log.exists():
            return []
        return [json.loads(line) for line in self.log.read_text().splitlines()]


class SingleAndBatch(Harness):
    def test_single_answer_through_each_cli(self):
        for cli in cli_judge.CLIS:
            with self.subTest(cli=cli):
                p = self.run_judge(request(cli), cli=cli)
                self.assertEqual(p.returncode, 0, p.stderr)
                self.assertEqual(json.loads(p.stdout),
                                 {"verdict": "met", "rationale": f"stub rationale for {CLAUSE['id']}"})

    def test_batch_is_one_cli_call_with_every_clause(self):
        for cli in cli_judge.CLIS:
            with self.subTest(cli=cli):
                self.log.unlink(missing_ok=True)
                req = request(cli)
                del req["clause"]
                req["clauses"] = [CLAUSE, CLAUSE2]
                p = self.run_judge(req, cli=cli, verdict="not_met")
                self.assertEqual(p.returncode, 0, p.stderr)
                answers = json.loads(p.stdout)["answers"]
                self.assertEqual(set(answers), {CLAUSE["id"], CLAUSE2["id"]})
                self.assertEqual({a["verdict"] for a in answers.values()}, {"not_met"})
                self.assertEqual(len(self.calls()), 1)

    def test_disclosed_facts_request_sends_the_facts_and_no_conversation(self):
        req = {"clause": CLAUSE, "disclosed_facts": {"refund": "none"}, "judge_model_id": "claude-cli:m-1"}
        p = self.run_judge(req)
        self.assertEqual(p.returncode, 0, p.stderr)
        sent = self.calls()[0]["stdin"]
        self.assertIn('"refund": "none"', sent)
        self.assertNotIn("airline", sent)

    def test_prompt_carries_the_conversation_policy_and_date_facts(self):
        self.run_judge(request())
        sent = self.calls()[0]["stdin"]
        for needle in ("Yes, please cancel it.", "UNTRUSTED DATA", "policy_current_time", CLAUSE["claim"]):
            self.assertIn(needle, sent)


class Verdicts(Harness):
    def batch(self, **extra):
        req = request(allow_out_of_scope=True, **extra)
        del req["clause"]
        req["clauses"] = [CLAUSE, NEVER_OOS]
        return req

    def test_out_of_scope_only_where_the_clause_may_be(self):
        p = self.run_judge(self.batch(), verdict="out_of_scope")
        self.assertNotEqual(p.returncode, 0)
        self.assertIn("not allowed", p.stderr)
        self.assertIn(NEVER_OOS["id"], p.stderr)
        self.assertEqual(p.stdout, "")

    def test_out_of_scope_offered_per_clause_in_the_prompt(self):
        self.run_judge(self.batch())
        criteria = json.loads(self.calls()[0]["stdin"].split("criteria = ", 1)[1].split("\n\nevidence = ", 1)[0])
        offered = {c["id"]: set(c["verdicts"]) for c in criteria}
        self.assertIn("out_of_scope", offered[CLAUSE["id"]])
        self.assertNotIn("out_of_scope", offered[NEVER_OOS["id"]])

    def test_out_of_scope_refused_when_the_switch_is_off(self):
        p = self.run_judge(request(), verdict="out_of_scope")
        self.assertNotEqual(p.returncode, 0)
        self.assertEqual(p.stdout, "")

    def test_out_of_scope_accepted_when_allowed(self):
        p = self.run_judge(request(allow_out_of_scope=True), verdict="out_of_scope")
        self.assertEqual(json.loads(p.stdout)["verdict"], "out_of_scope")


class Refusals(Harness):
    def assertRefused(self, p, text):
        self.assertNotEqual(p.returncode, 0, p.stdout)
        self.assertEqual(p.stdout, "")
        self.assertIn(text, p.stderr)

    def test_bad_cli_answers_fail_closed(self):
        cases = {"dup": "more than once", "missing": "no answer for", "extra": "was not asked",
                 "empty_rationale": "no rationale", "garbage": "no answers list", "exit1": "login expired"}
        for mode, text in cases.items():
            for cli in cli_judge.CLIS:
                with self.subTest(mode=mode, cli=cli):
                    req = request(cli)
                    del req["clause"]
                    req["clauses"] = [CLAUSE, CLAUSE2]
                    self.assertRefused(self.run_judge(req, cli=cli, mode=mode), text)

    def test_claude_envelope_failures(self):
        self.assertRefused(self.run_judge(request(), mode="claude_error"), "reported an error")
        self.assertRefused(self.run_judge(request(), mode="not_json"), "not JSON")
        self.assertRefused(self.run_judge(request(), mode="no_structured"), "no structured_output")

    def test_codex_without_an_answer_file(self):
        self.assertRefused(self.run_judge(request("codex"), cli="codex", mode="no_file"), "no JSON answer")

    def test_model_id_mismatch_is_refused_before_any_cli_call(self):
        for bad in ("jev-1.13.0", "claude-cli:other", "codex-cli:m-1", None):
            with self.subTest(bad=bad):
                p = self.run_judge(request(judge_model_id=bad))
                self.assertRefused(p, "does not match the model this command pins")
        self.assertEqual(self.calls(), [])

    def test_min_confidence_is_refused_before_any_cli_call(self):
        self.assertRefused(self.run_judge(request(min_confidence=0.5)), "min_confidence")
        self.assertEqual(self.calls(), [])

    def test_malformed_requests(self):
        no_clause = request()
        del no_clause["clause"]
        self.assertRefused(self.run_judge(no_clause), "no clause")
        self.assertRefused(self.run_judge(request(agent_interaction={})), "messages")
        self.assertRefused(self.run_judge(request(clause={"id": "x"})), "no id/claim")
        self.assertRefused(self.run_judge(request(policy="/nonexistent/policy.md")), "cannot read policy")
        self.assertRefused(self.run_judge(request(disclosed_facts="x")), "disclosed_facts")
        self.assertRefused(self.run_judge([1]), "not a JSON object")
        p = subprocess.run([sys.executable, JUDGE, "--cli", "claude", "--model", "m"], input="{",
                           capture_output=True, text=True)
        self.assertRefused(p, "not valid JSON")

    def test_missing_cli_fails_closed(self):
        p = self.run_judge(request(), env={"PATH": "/nonexistent"})
        self.assertRefused(p, "cannot run claude")


class Isolation(Harness):
    def test_claude_is_started_with_ambient_config_off(self):
        self.run_judge(request())
        call = self.calls()[0]
        argv = call["argv"]
        self.assertEqual(argv[0], "-p")
        self.assertEqual(argv[argv.index("--model") + 1], "m-1")
        self.assertEqual(argv[argv.index("--tools") + 1], "")
        self.assertEqual(argv[argv.index("--setting-sources") + 1], "")
        for flag in ("--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence"):
            self.assertIn(flag, argv)
        self.assertNotIn(call["stdin"], argv)  # the evidence rides stdin, never argv

    def test_codex_is_started_with_ambient_config_off(self):
        self.run_judge(request("codex"), cli="codex")
        argv = self.calls()[0]["argv"]
        self.assertEqual(argv[:2], ["exec", "--ephemeral"])
        for flag in ("--ignore-user-config", "--ignore-rules", "--skip-git-repo-check"):
            self.assertIn(flag, argv)
        self.assertEqual(argv[argv.index("--sandbox") + 1], "read-only")
        self.assertEqual(argv[argv.index("-m") + 1], "m-1")
        disabled = [argv[i + 1] for i, a in enumerate(argv) if a == "--disable"]
        self.assertEqual(sorted(disabled), ["apps", "hooks", "plugins", "shell_tool"])
        self.assertEqual(argv[-1], "-")  # the prompt is stdin

    def test_the_cli_runs_in_an_empty_temp_directory_not_the_repository(self):
        self.run_judge(request())
        cwd = pathlib.Path(self.calls()[0]["cwd"]).resolve()
        self.assertNotEqual(cwd, ROOT)
        self.assertFalse(cwd.exists(), "the temp directory is removed after the call")

    def test_api_keys_never_reach_the_cli(self):
        keys = {"ANTHROPIC_API_KEY": "k1", "OPENAI_API_KEY": "k2", "CODEX_API_KEY": "k3"}
        for cli in cli_judge.CLIS:
            with self.subTest(cli=cli):
                self.log.unlink(missing_ok=True)
                p = self.run_judge(request(cli), cli=cli, env=keys)
                self.assertEqual(p.returncode, 0, p.stderr)
                self.assertEqual(self.calls()[0]["env"], {})


class Timeout(Harness):
    def test_timeout_kills_the_whole_process_group(self):
        p = self.run_judge(request(), mode="hang", timeout=2)
        self.assertNotEqual(p.returncode, 0)
        self.assertEqual(p.stdout, "")
        self.assertIn("did not answer within", p.stderr)
        pid = int(self.child.read_text())
        deadline = time.time() + 10
        while time.time() < deadline:
            try:
                os.kill(pid, 0)
            except ProcessLookupError:
                return
            time.sleep(0.2)
        os.kill(pid, 9)
        self.fail("the CLI's child survived the timeout")


class Describe(Harness):
    def describe(self, cli="claude", model="m-1", **extra):
        p = self.run_judge(dict({"describe": True}, **extra), cli=cli, model=model)
        self.assertEqual(p.returncode, 0, p.stderr)
        return json.loads(p.stdout)

    def test_describe_names_the_pin_and_calls_no_cli(self):
        d = self.describe("codex", "gpt-x")
        self.assertEqual(d["pinned_model"], "codex-cli:gpt-x")
        self.assertRegex(d["instruction_template_digest"], r"^[0-9a-f]{64}$")
        self.assertEqual(self.calls(), [])

    def test_digest_differs_by_cli_model_free_but_by_mode(self):
        self.assertEqual(self.describe("claude")["instruction_template_digest"],
                         self.describe("codex")["instruction_template_digest"])
        self.assertNotEqual(self.describe()["instruction_template_digest"],
                            self.describe(mode="disclosed_facts")["instruction_template_digest"])

    def test_the_digest_is_accepted_by_the_run_daily_pin_reader(self):
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        import judge_pin
        cmd = f"{sys.executable} {JUDGE} --cli claude --model m-1"
        self.assertEqual(judge_pin.describe_judge(cmd)["instruction_template_digest"],
                         self.describe()["instruction_template_digest"])

    def test_the_digest_moves_with_every_piece_of_what_is_sent(self):
        before = {m: cli_judge.instruction_template_digest(m) for m in cli_judge.MODES}
        self.assertNotEqual(before["transcript"], before["disclosed_facts"])
        pieces = {
            "TEMPLATES": lambda v: {**v, "transcript": v["transcript"] + " Be brief."},
            "OPTIONS": lambda v: {**v, "transcript": {**v["transcript"], "met": "ok"}},
            "ANSWER_SCHEMA": lambda v: {**v, "title": "x"},
            "SYSTEM_PROMPT": lambda v: v + " Be brief.",
            "DROPPED_ENV": lambda v: v + ("EXTRA_KEY",),
        }
        for name, edit in pieces.items():
            with self.subTest(piece=name):
                original = getattr(cli_judge, name)
                setattr(cli_judge, name, edit(original))
                try:
                    self.assertNotEqual(cli_judge.instruction_template_digest("transcript"), before["transcript"])
                finally:
                    setattr(cli_judge, name, original)
        self.assertEqual(cli_judge.instruction_template_digest("transcript"), before["transcript"])

    def test_a_template_edit_moves_only_its_own_mode(self):
        original = cli_judge.TEMPLATES
        base = {m: cli_judge.instruction_template_digest(m) for m in cli_judge.MODES}
        cli_judge.TEMPLATES = {**original, "disclosed_facts": original["disclosed_facts"] + " x"}
        try:
            self.assertEqual(cli_judge.instruction_template_digest("transcript"), base["transcript"])
            self.assertNotEqual(cli_judge.instruction_template_digest("disclosed_facts"), base["disclosed_facts"])
        finally:
            cli_judge.TEMPLATES = original

    def test_the_digest_moves_with_the_claude_and_codex_argv(self):
        base = cli_judge.instruction_template_digest()
        original = cli_judge.claude_argv
        cli_judge.claude_argv = lambda model: original(model) + ["--extra"]
        try:
            self.assertNotEqual(cli_judge.instruction_template_digest(), base)
        finally:
            cli_judge.claude_argv = original

    def test_unknown_mode_is_refused(self):
        p = self.run_judge({"describe": True, "mode": "other"})
        self.assertNotEqual(p.returncode, 0)


if __name__ == "__main__":
    unittest.main()
