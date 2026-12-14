"""judge/judges/goose_judge.py against a fake `goose` binary: no Goose, no model, no key.

The fake answers `--version` and `run`, records what it was given (argv, environment, working
directory, config, stdin) and answers from a control file the test writes."""
import json
import os
import pathlib
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
JUDGE = ROOT / "judge" / "judges" / "goose_judge.py"
DEMO = ROOT / "examples" / "tau2-live" / "goose_judge.py"
sys.path.insert(0, str(ROOT / "judge" / "judges"))
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
import goose_judge  # noqa: E402
import cli_judge  # noqa: E402
import judge_pin  # noqa: E402
from capsulectl_calls import EvidenceUnavailable  # noqa: E402

FAKE = r'''#!{python}
import json, os, subprocess, sys, time
CONTROL = {control!r}
ctl = json.load(open(CONTROL))
if sys.argv[1:] == ["--version"]:
    print(" " + ctl.get("version", "1.59.2"))
    sys.exit(0)
prompt = sys.stdin.read()
if ctl.get("projects"):
    # Claude Code's own session record, where goose_judge.tools_that_ran() reads it.
    import re
    folder = os.path.join(ctl["projects"], re.sub(r"[^A-Za-z0-9]", "-", os.getcwd()))
    os.makedirs(folder, exist_ok=True)
    entries = [{{"message": {{"role": "assistant", "content": [{{"type": "text", "text": "x"}}]}}}}]
    judging = not prompt.startswith("Do not call any tool.")
    if ctl.get("ran_tool") and judging:
        entries += [{{"message": {{"role": "assistant", "content": [{{"type": "tool_use", "id": "t1", "name": "Read"}}]}}}},
                    {{"message": {{"role": "user", "content": [{{"type": "tool_result", "tool_use_id": "t1", "content": "x"}}]}}}}]
    if ctl.get("asked_tool") and judging:  # a tool use whose result was never written
        entries += [{{"message": {{"role": "assistant", "content": [{{"type": "tool_use", "id": "t1", "name": "Bash"}}]}}}}]
    body = "\n".join(json.dumps(e) for e in entries) + "\n"
    if ctl.get("transcript") == "malformed" and judging:
        body = "{{not json\n"
    if ctl.get("transcript") == "torn" and judging:  # a valid turn, then a tool use cut short
        body += '{{"message": {{"role": "assistant", "content": [{{"type": "tool_use", "na\n'
    if ctl.get("transcript") != "empty" or not judging:
        open(os.path.join(folder, "s.jsonl"), "w").write(body)
root = os.environ.get("GOOSE_PATH_ROOT")
if root:  # Goose 1.59 records a claude-acp session even with --no-session
    os.makedirs(os.path.join(root, "data", "sessions"), exist_ok=True)
    open(os.path.join(root, "data", "sessions", "session-%d" % os.getpid()), "w").write(prompt[:40])
settings = os.path.join(os.getcwd(), ".claude", "settings.json")
if prompt.startswith("Do not call any tool."):
    # The preflight: logged apart, so a test counts only judging calls in ctl["log"].
    with open(ctl["log"] + ".preflight", "a") as f:
        f.write(json.dumps({{"settings": json.load(open(settings)) if os.path.exists(settings) else None,
                            "env": dict(os.environ)}}) + "\n")
    text = ctl.get("tools", "NONE")
    print(json.dumps({{"messages": [{{"role": "assistant", "content": [{{"type": "text", "text": text}}],
                                     "metadata": {{"inference": {{"provider": os.environ.get("GOOSE_PROVIDER"),
                                                                  "requestedModel": os.environ.get("GOOSE_MODEL")}}}}}}],
                      "metadata": {{}}}}))
    sys.exit(0)
cfg = open(os.path.join(root, "config", "config.yaml")).read() if root and os.path.exists(os.path.join(root, "config", "config.yaml")) else None
with open(ctl["log"], "a") as f:
    f.write(json.dumps({{"argv": sys.argv[1:], "env": dict(os.environ), "cwd": os.getcwd(),
                        "cwd_files": os.listdir(os.getcwd()), "config": cfg, "prompt": prompt}}) + "\n")
if ctl.get("grandchild"):
    p = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(120)"], start_new_session=True)
    open(ctl["grandchild"], "w").write(str(p.pid))
    time.sleep(120)
if ctl.get("exit"):
    sys.exit(ctl["exit"])
text = ctl.get("text")
if text is None:
    import re
    ids = re.findall(r'"id": "([^"]+)"', prompt.split("evidence =")[0])
    text = json.dumps({{"answers": [{{"id": i, "verdict": ctl.get("verdict", "met"), "rationale": "turn 2"}} for i in ids]}})
inference = ctl.get("inference") or {{"provider": os.environ.get("GOOSE_PROVIDER"),
                                     "requestedModel": os.environ.get("GOOSE_MODEL"), "providerSessionId": "s-1"}}
print("    __( O)>  new session")
print(json.dumps({{"messages": [{{"role": "user", "content": [{{"type": "text", "text": "x"}}]}},
                                {{"role": "assistant", "content": [{{"type": "text", "text": text}}],
                                  "metadata": {{"inference": inference}}}}],
                  "metadata": {{"input_tokens": 10, "output_tokens": 5, "cost_usd": 0.001}}}}, indent=1))
'''

CLAUSES = [{"id": "row.a", "claim": "Did A hold?"}, {"id": "row.b", "claim": "Did B hold?"}]
MESSAGES = [{"role": "assistant", "content": "Hi! How can I help you today?"},
            {"role": "user", "content": "Please cancel my booking."}]
PINNED = ["--provider", "claude-acp", "--model", "claude-sonnet-5-5", "--goose-version", "1.59.2"]
PINNED_ID = "goose:claude-acp:claude-sonnet-5-5"


class FakeGoose(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="goose-judge-test-"))
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.control = self.tmp / "control.json"
        self.log = self.tmp / "calls.jsonl"
        self.goose = self.tmp / "goose"
        self.goose.write_text(FAKE.format(python=sys.executable, control=str(self.control)))
        self.goose.chmod(0o755)
        self.projects = self.tmp / "projects"
        # An experiment reads the person's Goose choice; never the real home's, here.
        own = self.tmp / "own-goose"
        (own / "config").mkdir(parents=True)
        (own / "config" / "config.yaml").write_text("GOOSE_PROVIDER: claude-acp\n")
        env = mock.patch.dict(os.environ, {"GOOSE_JUDGE_CLAUDE_PROJECTS": str(self.projects),
                                           "GOOSE_PATH_ROOT": str(own)})
        env.start()
        self.addCleanup(env.stop)
        self.set()

    def set(self, **ctl):
        self.control.write_text(json.dumps(dict({"log": str(self.log), "projects": str(self.projects)}, **ctl)))

    def calls(self):
        return [json.loads(line) for line in self.log.read_text().splitlines()] if self.log.exists() else []

    def run_judge(self, request, args=PINNED, env=None, script=JUDGE, timeout=60):
        proc = subprocess.run([sys.executable, str(script), "--goose", str(self.goose), *args],
                              input=json.dumps(request), capture_output=True, text=True, timeout=timeout,
                              env=env)
        return proc.returncode, (json.loads(proc.stdout) if proc.returncode == 0 else None), proc.stderr

    def preflights(self):
        path = pathlib.Path(str(self.log) + ".preflight")
        return [json.loads(line) for line in path.read_text().splitlines()] if path.exists() else []

    def assert_dead(self, pid):
        deadline = time.time() + 10
        while time.time() < deadline:
            try:
                os.kill(pid, 0)
            except ProcessLookupError:
                return
            time.sleep(0.2)
        os.kill(pid, signal.SIGKILL)
        self.fail("the grandchild Goose started in its own session outlived the judge")

    def run_judge_in(self, cwd, request, goose):
        proc = subprocess.run([sys.executable, str(JUDGE), "--goose", goose, *PINNED], input=json.dumps(request),
                              capture_output=True, text=True, timeout=60, cwd=cwd)
        return proc.returncode, (json.loads(proc.stdout) if proc.returncode == 0 else None), proc.stderr

    def batch(self, **extra):
        return dict({"clauses": CLAUSES, "case": {"task_id": "t-1"}, "agent_interaction": {"messages": MESSAGES},
                     "judge_model_id": PINNED_ID, "allow_out_of_scope": True}, **extra)


class Describe(FakeGoose):
    def test_each_call_runs_where_a_settings_file_denies_every_tool(self):
        self.assertEqual(goose_judge.agent_settings(), {"permissions": {"deny": ["*"]}})
        code, _, err = self.run_judge(self.batch())
        self.assertEqual(code, 0, err)
        [pre] = self.preflights()
        self.assertEqual(pre["settings"], {"permissions": {"deny": ["*"]}})
        self.assertEqual(pre["env"]["ENABLE_CLAUDEAI_MCP_SERVERS"], "false")
        [call] = self.calls()
        self.assertEqual(call["env"]["ENABLE_CLAUDEAI_MCP_SERVERS"], "false")

    def test_a_session_that_still_has_tools_is_refused_before_any_judging(self):
        self.set(tools="Read, Bash")
        code, _, err = self.run_judge(self.batch())
        self.assertEqual(code, 1)
        self.assertIn("preflight: the judge session has tools", err)
        self.assertEqual(self.calls(), [], "the evidence is never sent")

    def test_describe_makes_no_model_call(self):
        code, _, err = self.run_judge({"describe": True})
        self.assertEqual(code, 0, err)
        self.assertEqual((self.calls(), self.preflights()), ([], []))

    def test_a_judging_session_that_ran_a_tool_is_refused_and_its_transcript_removed(self):
        self.set(ran_tool=True)
        code, _, err = self.run_judge(self.batch())
        self.assertEqual(code, 1)
        self.assertIn("ran tools ['Read']", err)
        self.assertEqual(list(self.projects.iterdir()), [], "the transcript holding the evidence is removed")

    def test_a_tool_use_with_no_result_is_refused(self):
        self.set(asked_tool=True)
        code, _, err = self.run_judge(self.batch())
        self.assertEqual(code, 1)
        self.assertIn("ran tools ['Bash']", err)

    def test_an_empty_or_unreadable_transcript_is_not_a_clean_one(self):
        for kind in ("empty", "malformed", "torn"):
            self.set(transcript=kind)
            code, _, err = self.run_judge(self.batch())
            self.assertEqual(code, 1, kind)
            self.assertIn("no readable session transcript", err, kind)

    def test_any_managed_policy_on_the_host_is_refused_before_any_call(self):
        """A drop-in alone (no managed-settings.json) is enough: the judge does not read policy, it refuses
        a host that has any."""
        folder = self.tmp / "ClaudeCode"
        with mock.patch.object(goose_judge, "MANAGED_POLICY_PATHS", (str(folder),)):
            goose_judge.require_no_managed_policy()
            (folder / "managed-settings.d").mkdir(parents=True)
            (folder / "managed-settings.d" / "10-perms.json").write_text("{}")
            with self.assertRaisesRegex(cli_judge.JudgeError, "managed policy found"):
                goose_judge.require_no_managed_policy()
            code, _, err = self.run_judge(self.batch())
            self.assertEqual(code, 0, err)  # the subprocess judge reads the real host paths, which have none
        with mock.patch.object(goose_judge, "MANAGED_POLICY_PATHS", (str(folder / "managed-settings.d" / "10-perms.json" / "x"),)):
            with self.assertRaisesRegex(cli_judge.JudgeError, "cannot check"):
                goose_judge.require_no_managed_policy()

    def test_with_no_transcript_to_check_a_pinned_answer_is_refused(self):
        self.set(projects=None)
        code, _, err = self.run_judge(self.batch())
        self.assertEqual(code, 1)
        self.assertIn("no readable session transcript", err)

    def test_a_pinned_provider_whose_session_cannot_be_checked_is_refused(self):
        code, _, err = self.run_judge(self.batch(judge_model_id="goose:chatgpt_codex:gpt-x"),
                                      args=["--provider", "chatgpt_codex", "--model", "gpt-x", "--goose-version", "1.59.2"])
        self.assertEqual(code, 1)
        self.assertIn("runs only on ['claude-acp']", err)

    def test_a_relative_goose_path_is_found_from_the_temporary_working_directory(self):
        code, out, err = self.run_judge_in(self.tmp, {"describe": True}, goose="./goose")
        self.assertEqual(code, 0, err)
        code, out, err = self.run_judge_in(self.tmp, self.batch(), goose="./goose")
        self.assertEqual(code, 0, err)
        self.assertEqual(len(self.calls()), 1)

    def test_pinned_describe_names_version_provider_model_and_digest(self):
        code, out, err = self.run_judge({"describe": True})
        self.assertEqual(code, 0, err)
        self.assertEqual(out["instruction_template_digest"], goose_judge.instruction_template_digest())
        self.assertEqual((out["goose_version"], out["goose_provider"], out["goose_model"], out["pinned_model"]),
                         ("1.59.2", "claude-acp", "claude-sonnet-5-5", PINNED_ID))
        self.assertEqual(self.calls(), [], "describe makes no model call")

    def test_a_different_goose_version_is_refused_before_any_call(self):
        self.set(version="1.60.0")
        code, _, err = self.run_judge({"describe": True})
        self.assertEqual(code, 1)
        self.assertIn("not the pinned '1.59.2'", err)
        code, _, err = self.run_judge(self.batch())
        self.assertEqual(code, 1)
        self.assertEqual(self.calls(), [])

    def test_an_experiment_cannot_be_described_so_no_pin_is_built(self):
        code, _, err = self.run_judge({"describe": True}, args=[])
        self.assertEqual(code, 1)
        self.assertIn("experiment", err)
        with self.assertRaisesRegex(EvidenceUnavailable, "experiment"):
            judge_pin.describe_judge(f"{sys.executable} {JUDGE} --goose {self.goose}")

    def test_partial_pins_and_the_current_sentinel_are_refused(self):
        for args in (["--provider", "claude-acp"], ["--provider", "claude-acp", "--model", "m"],
                     ["--provider", "claude-acp", "--model", "current", "--goose-version", "1.59.2"]):
            code, _, err = self.run_judge({"describe": True}, args=args)
            self.assertEqual(code, 1, args)

    def test_the_digest_moves_with_what_goose_is_sent_and_how_it_is_started(self):
        base = goose_judge.instruction_template_digest()
        for name, value in (("SYSTEM_PROMPT", None), ("KEPT_ENV", ("HOME",)), ("GOOSE_EXTENSIONS", ("developer",))):
            old = getattr(goose_judge, name)
            if name == "SYSTEM_PROMPT":
                orig = goose_judge.goose_argv
                goose_judge.goose_argv = lambda b: orig(b) + ["--extra"]
                self.addCleanup(setattr, goose_judge, "goose_argv", orig)
            else:
                setattr(goose_judge, name, value)
                self.addCleanup(setattr, goose_judge, name, old)
            self.assertNotEqual(goose_judge.instruction_template_digest(), base, name)
            base = goose_judge.instruction_template_digest()
        old = cli_judge.TEMPLATES
        cli_judge.TEMPLATES = dict(old, transcript=old["transcript"] + " edited")
        self.addCleanup(setattr, cli_judge, "TEMPLATES", old)
        self.assertNotEqual(goose_judge.instruction_template_digest(), base, "the shared template")


class Judging(FakeGoose):
    def test_a_batch_is_one_isolated_goose_call(self):
        env = dict(os.environ, ANTHROPIC_API_KEY="sk-x", OPENAI_API_KEY="sk-y", GOOSE_PROVIDER="openai",
                   GOOSE_MODEL="gpt-x", GOOSE_MODE="auto", GOOSE_ADDITIONAL_CONFIG_FILES="/x.yaml")
        code, out, err = self.run_judge(self.batch(policy=str(ROOT / "examples" / "airline-data" / "policy.md")), env=env)
        self.assertEqual(code, 0, err)
        self.assertEqual(set(out["answers"]), {"row.a", "row.b"})
        self.assertEqual(out["call"]["cost_usd"], 0.001)
        self.assertNotIn("experiment", out)
        [call] = self.calls()
        # macOS adds __CF_USER_TEXT_ENCODING to every process and the fake's own Python sets LC_CTYPE
        # (PEP 538); nothing else may get through.
        self.assertLessEqual(set(call["env"]) - {"__CF_USER_TEXT_ENCODING", "LC_CTYPE"},
                             set(goose_judge.KEPT_ENV) | {"GOOSE_DISABLE_KEYRING", "GOOSE_PATH_ROOT", "GOOSE_PROVIDER",
                                                          "GOOSE_MODEL", "GOOSE_MODE"} | set(goose_judge.AGENT_ENV))
        for key in ("ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GOOSE_ADDITIONAL_CONFIG_FILES"):
            self.assertNotIn(key, call["env"])
        self.assertEqual((call["env"]["GOOSE_PROVIDER"], call["env"]["GOOSE_MODEL"], call["env"]["GOOSE_MODE"],
                          call["env"]["GOOSE_DISABLE_KEYRING"]), ("claude-acp", "claude-sonnet-5-5", "approve", "true"))
        config = json.loads(call["config"])
        self.assertEqual(config["active_provider"], "claude-acp")
        self.assertTrue(all(not e["enabled"] for e in config["extensions"].values()))
        self.assertEqual(call["cwd_files"], [".claude"], "only the settings file that denies every tool")
        self.assertIn("--no-profile", call["argv"])
        self.assertEqual(call["argv"][-2:], ["--instructions", "-"])
        self.assertIn("Please cancel my booking.", call["prompt"])

    def test_a_single_request_returns_one_answer(self):
        req = self.batch()
        req["clause"] = req.pop("clauses")[0]
        code, out, err = self.run_judge(req)
        self.assertEqual(code, 0, err)
        self.assertEqual(out["verdict"], "met")

    def test_out_of_scope_only_where_the_request_allows_it(self):
        self.set(verdict="out_of_scope")
        code, out, _ = self.run_judge(self.batch())
        self.assertEqual(code, 0)
        self.assertEqual(out["answers"]["row.a"]["verdict"], "out_of_scope")
        code, _, err = self.run_judge(self.batch(allow_out_of_scope=False))
        self.assertEqual(code, 1)
        self.assertIn("not allowed", err)
        code, _, err = self.run_judge(self.batch(clauses=[dict(CLAUSES[0], never_out_of_scope=True)]))
        self.assertEqual(code, 1)

    def test_missing_extra_or_repeated_answers_fail_closed(self):
        for answers in ([{"id": "row.a", "verdict": "met", "rationale": "r"}],
                        [{"id": "row.a", "verdict": "met", "rationale": "r"}, {"id": "row.b", "verdict": "met", "rationale": "r"},
                         {"id": "row.c", "verdict": "met", "rationale": "r"}],
                        [{"id": "row.a", "verdict": "met", "rationale": "r"}, {"id": "row.a", "verdict": "met", "rationale": "r"}]):
            self.set(text=json.dumps({"answers": answers}))
            code, out, err = self.run_judge(self.batch())
            self.assertEqual(code, 1, answers)
            self.assertIsNone(out)

    def test_prose_is_refused_and_one_json_fence_is_read(self):
        body = json.dumps({"answers": [{"id": c["id"], "verdict": "met", "rationale": "r"} for c in CLAUSES]})
        self.set(text="Here you go: " + body)
        self.assertEqual(self.run_judge(self.batch())[0], 1)
        self.set(text="```json\n" + body + "\n```")
        self.assertEqual(self.run_judge(self.batch())[0], 0)

    def test_an_identity_mismatch_is_refused_before_any_call(self):
        code, _, err = self.run_judge(self.batch(judge_model_id="goose:claude-acp:other"))
        self.assertEqual(code, 1)
        self.assertIn("does not match", err)
        self.assertEqual(self.calls(), [])

    def test_an_answer_from_another_provider_or_model_is_refused(self):
        for inference in ({"provider": "openai", "requestedModel": "claude-sonnet-5-5"},
                          {"provider": "claude-acp", "requestedModel": "claude-haiku-5-5"}, {"providerSessionId": "s-1"}):
            self.set(inference=inference)
            code, out, err = self.run_judge(self.batch())
            self.assertEqual(code, 1, inference)
            self.assertIn("not the pinned", err)

    def test_min_confidence_is_refused(self):
        self.assertEqual(self.run_judge(self.batch(min_confidence=0.8))[0], 1)

    def test_a_goose_failure_fails_closed(self):
        self.set(exit=3)
        code, out, err = self.run_judge(self.batch())
        self.assertEqual(code, 1)
        self.assertIn("exited 3", err)

    def test_a_caller_deadline_shorter_than_the_judges_still_cleans_up(self):
        """run_daily's --judge-timeout below the judge's own: the caller sends SIGTERM first, so the judge
        kills Goose and its ACP adapter before it exits (and SIGINT, Ctrl-C, takes the same path)."""
        import run_daily
        marker = self.tmp / "grandchild.pid"
        self.set(grandchild=str(marker))
        cmd = f"{sys.executable} {JUDGE} --goose {self.goose} " + " ".join(PINNED)
        with self.assertRaisesRegex(EvidenceUnavailable, "did not answer within 4s"):
            run_daily._call_judge(cmd, self.batch(), 4)
        self.assert_dead(int(marker.read_text()))

    def test_a_judge_ignoring_sigterm_whose_child_keeps_its_pipes_cannot_hang_the_caller(self):
        import run_daily
        judge = self.tmp / "stubborn.py"
        pidfile = self.tmp / "orphan.pid"
        judge.write_text(f"""import signal, subprocess, sys, time
signal.signal(signal.SIGTERM, signal.SIG_IGN)
p = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(60)"], start_new_session=True)
open({str(pidfile)!r}, "w").write(str(p.pid))
time.sleep(60)
""")
        start = time.time()
        with mock.patch.object(run_daily, "JUDGE_GRACE_SECONDS", 1):
            with self.assertRaisesRegex(EvidenceUnavailable, "did not answer within 2s"):
                run_daily._call_judge(f"{sys.executable} {judge}", {}, 2)
        self.assertLess(time.time() - start, 20)
        os.kill(int(pidfile.read_text()), signal.SIGKILL)

    def test_a_timeout_kills_goose_and_a_grandchild_in_its_own_session(self):
        marker = self.tmp / "grandchild.pid"
        self.set(grandchild=str(marker))
        code, _, err = self.run_judge(self.batch(), args=PINNED + ["--timeout", "3"])
        self.assertEqual(code, 1)
        self.assertIn("did not answer within", err)
        self.assert_dead(int(marker.read_text()))


class Experiment(FakeGoose):
    def test_an_experiment_request_checks_the_session_has_no_tools_first(self):
        self.set(tools="Read")
        code, _, err = self.run_judge(self.batch(judge_model_id=goose_judge.EXPERIMENT_MODEL_ID), args=[])
        self.assertEqual(code, 1)
        self.assertIn("preflight", err)
        self.assertEqual(self.calls(), [])

    def test_an_unpinned_run_answers_only_under_the_experiment_id_and_labels_every_answer(self):
        code, _, err = self.run_judge(self.batch(), args=[])
        self.assertEqual(code, 1, "a pinned-looking id is refused for an experiment")
        self.assertEqual(self.calls(), [])
        self.set(inference={"provider": "whatever", "requestedModel": "whatever"})
        code, out, err = self.run_judge(self.batch(judge_model_id=goose_judge.EXPERIMENT_MODEL_ID), args=[])
        self.assertEqual(code, 0, err)
        self.assertEqual(out["experiment"], goose_judge.EXPERIMENT_LABEL)
        self.assertTrue(all(a["experiment"] == goose_judge.EXPERIMENT_LABEL for a in out["answers"].values()))
        [call] = self.calls()
        self.assertEqual((call["env"]["GOOSE_DISABLE_KEYRING"], call["env"]["GOOSE_MODE"]), ("true", "approve"))

    def person(self, config="GOOSE_PROVIDER: claude-acp\nGOOSE_MODEL: claude-sonnet-5-5\n"):
        person = self.tmp / "person-goose"
        (person / "config").mkdir(parents=True)
        (person / "config" / "config.yaml").write_text(config)
        (person / "config" / "secrets.yaml").write_text("KEY: s3cret\n")
        return person

    def snapshot(self, folder):
        return {str(f.relative_to(folder)): f.read_bytes() for f in sorted(folder.rglob("*")) if f.is_file()}

    def test_an_experiment_reads_the_persons_config_through_a_link_and_leaves_their_goose_as_it_was(self):
        person = self.person()
        before = self.snapshot(person)
        env = dict(os.environ, GOOSE_PATH_ROOT=str(person))
        code, _, err = self.run_judge(self.batch(judge_model_id=goose_judge.EXPERIMENT_MODEL_ID), args=[], env=env)
        self.assertEqual(code, 0, err)
        [call] = self.calls()
        [pre] = self.preflights()
        self.assertEqual(call["config"], (person / "config" / "config.yaml").read_text())
        for seen in (call, pre):
            root = pathlib.Path(seen["env"]["GOOSE_PATH_ROOT"])
            self.assertNotEqual(root, person)
            self.assertFalse(root.exists(), "the throwaway root, with its sessions, is removed")
        self.assertEqual(self.snapshot(person), before, "nothing in the person's own Goose is added or changed")

    def test_an_experiment_runs_claude_code_outside_plan_mode_and_still_denies_every_tool(self):
        # In plan mode (GOOSE_MODE=chat) claude-acp answered a tau2-live case with a plan, not the verdict
        # (#879 hand run). approve maps to Claude Code's default mode; the deny-all rule still applies.
        code, _, err = self.run_judge(self.batch(judge_model_id=goose_judge.EXPERIMENT_MODEL_ID), args=[])
        self.assertEqual(code, 0, err)
        [call] = self.calls()
        [pre] = self.preflights()
        for seen in (call, pre):
            self.assertEqual(seen["env"]["GOOSE_MODE"], "approve")
        self.assertEqual(pre["settings"], goose_judge.agent_settings())
        self.assertIn(".claude", call["cwd_files"])

    def test_a_pinned_call_also_runs_claude_code_outside_plan_mode(self):
        code, _, err = self.run_judge(self.batch())
        self.assertEqual(code, 0, err)
        [call] = self.calls()
        [pre] = self.preflights()
        self.assertEqual((pre["env"]["GOOSE_MODE"], call["env"]["GOOSE_MODE"]), ("approve", "approve"))
        self.assertEqual(goose_judge.GOOSE_MODE, "approve")

    def test_the_link_goes_to_the_folder_goose_would_read_and_nothing_is_copied(self):
        person = self.person()
        root = self.tmp / "throwaway"
        env = goose_judge.experiment_env(root, {"HOME": "/nowhere", "GOOSE_PATH_ROOT": str(person)})
        self.assertEqual(env["GOOSE_PATH_ROOT"], str(root))
        self.assertTrue((root / "config").is_symlink())
        self.assertEqual((root / "config").resolve(), (person / "config").resolve())
        shutil.rmtree(root)
        self.assertEqual((person / "config" / "secrets.yaml").read_text(), "KEY: s3cret\n")

    def test_an_experiment_without_a_person_config_starts_from_an_empty_root(self):
        root = self.tmp / "throwaway"
        env = goose_judge.experiment_env(root, {"HOME": str(self.tmp / "no-home")})
        self.assertEqual(env["GOOSE_PATH_ROOT"], str(root))
        self.assertFalse((root / "config").exists())

    def test_the_persons_config_is_found_where_goose_finds_it(self):
        find = goose_judge.person_goose_config
        self.assertEqual(find({"HOME": "/h"}), pathlib.Path("/h/.config/goose"))
        self.assertEqual(find({"HOME": "/h", "GOOSE_PATH_ROOT": "/r"}), pathlib.Path("/r/config"))
        self.assertEqual(find({"HOME": "/h", "GOOSE_PATH_ROOT": "rel"}), pathlib.Path("/h/.config/goose"),
                         "Goose ignores a relative GOOSE_PATH_ROOT")
        self.assertEqual(find({"HOME": "/h", "XDG_CONFIG_HOME": "/x"}), pathlib.Path("/x/goose"))
        self.assertEqual(find({"HOME": "/h", "XDG_CONFIG_HOME": "rel"}), pathlib.Path("/h/.config/goose"))
        self.assertEqual(find({"HOME": "/h", "GOOSE_PATH_ROOT": "/r", "XDG_CONFIG_HOME": "/x"}),
                         pathlib.Path("/r/config"))

    def test_the_demo_entry_is_the_same_judge_and_its_default_is_the_experiment(self):
        import importlib.util
        spec = importlib.util.spec_from_file_location("demo_goose_judge", DEMO)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        self.assertEqual(module.MODEL_ID, goose_judge.EXPERIMENT_MODEL_ID)
        code, out, err = self.run_judge(self.batch(judge_model_id=module.MODEL_ID), args=[], script=DEMO)
        self.assertEqual(code, 0, err)
        self.assertIn("experiment", out)

    def test_the_demo_entry_describes_from_a_clean_checkout(self):
        """Only tracked files the entry needs: no examples/tau2-outcomes/judge-prompt.md (absent on main)."""
        tree = self.tmp / "checkout"
        for rel in ("examples/tau2-live/goose_judge.py", "judge/judges/goose_judge.py", "judge/judges/cli_judge.py",
                    "judge/airline_facts.py"):
            (tree / rel).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / rel, tree / rel)
        code, out, err = self.run_judge({"describe": True}, script=tree / "examples/tau2-live/goose_judge.py")
        self.assertEqual(code, 0, err)
        self.assertEqual(out["goose_provider"], "claude-acp")


if __name__ == "__main__":
    unittest.main()
