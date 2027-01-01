"""scripts/skills-check.sh: its job selection (evidencebook-skills#425: the end-to-end jobs, ard-demo and tau2-live, run only
with --full, asked through `--plan`, which runs no job; #682: hosted-image only for a change CI's own rule would check)
and its runner (#419).

Needs bash 4.4 or later first on PATH, as check.sh itself does (macOS: brew install bash).

    python3 -m unittest tests.test_check_sh
"""
import json
import os
import pathlib
import re
import shutil
import signal
import subprocess
import tempfile
import time
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
CHECK = ROOT / "scripts" / "skills-check.sh"
FAST = ["unit", "hosted-unit", "hosted-image", "admission-engine", "live-engine", "report-grades", "obligations-report",
        "obligations-outcomes", "obligations-guide", "obligations-guide-eu", "terms-studio-v1", "contracts", "neutrality", "release-set",
        "ard-demo-unit", "tau2-live-unit"]
HOSTED_SKIP = "hosted-image: skipped (no change under examples/ard outside its tests, as in CI)"
E2E = ["ard-demo", "tau2-live"]
# the temporary repositories have no commit of this checkout's: CHECK_BASE (pre-push.sh sets it) and ASG_CHECK_BASE never reach them.
# Nor does ASG_GATE_TICKET: a gated skills-check.sh prunes in a detached process, which would still write into a test's
# temporary folder while it is removed.
GIT_ENV = {**{k: v for k, v in os.environ.items() if k not in ("CHECK_BASE", "ASG_CHECK_BASE", "ASG_GATE_TICKET")}, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
           "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid", "GIT_CONFIG_GLOBAL": os.devnull,
           "GIT_CONFIG_NOSYSTEM": "1"}


class Selection(unittest.TestCase):
    def plan(self, *args):
        run = subprocess.run([str(CHECK), "--plan", *args], capture_output=True, text=True, stdin=subprocess.DEVNULL,
                             timeout=60)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        # Whether hosted-image runs depends on this checkout's changes (HostedGate tests that): either answer is read
        # here as "runs".
        return ["hosted-image: runs" if line == HOSTED_SKIP else line for line in run.stdout.splitlines()]

    def test_the_default_skips_the_end_to_end_jobs(self):
        self.assertEqual(self.plan(), [f"{job}: runs" for job in FAST] +
                         [f"{job}: skipped (scripts/skills-check.sh --full runs it)" for job in E2E])

    def test_full_runs_every_job(self):
        self.assertEqual(self.plan("--full"), [f"{job}: runs" for job in FAST + E2E])

    def test_every_pull_request_job_is_a_job_here(self):
        # skills.yml's jobs, all but `report` (it opens the ci-red issue for a red run on main), are the pull request's
        # checks: a recorded local pass must cover each (#682).
        workflow = (ROOT / ".github" / "workflows" / "skills.yml").read_text()
        jobs = re.findall(r"(?m)^  ([a-z0-9-]+):$", workflow.split("\njobs:\n", 1)[1])
        self.assertIn("hosted-image", jobs)
        # obligations-report-part is checked here as one job per part of its matrix; obligations-report in the workflow
        # only gathers those parts' results.
        parts = yaml.safe_load(workflow)["jobs"]["obligations-report-part"]["strategy"]["matrix"]["part"]
        jobs = [p for j in jobs if j != "obligations-report" for p in (parts if j == "obligations-report-part" else [j])]
        planned = [line.split(":", 1)[0] for line in self.plan()]
        self.assertEqual([j for j in jobs if j not in ("report-failure", "changes", "result", "capsule-anchor", "macos-bash3", "add-only")], [j for j in planned if j in jobs])

    def test_the_required_check_gathers_every_part(self):
        # obligations-report is required on main: it must run even when a part fails or is skipped, and fail then.
        jobs = yaml.safe_load((ROOT / ".github" / "workflows" / "skills.yml").read_text())["jobs"]
        gate = jobs["obligations-report"]
        self.assertEqual((gate["needs"], gate["if"]), (["changes", "obligations-report-part"],
                                                       "${{ always() && needs.changes.outputs.run == 'true' }}"))
        self.assertIn("obligations-report", jobs["result"]["needs"])
        self.assertFalse(jobs["obligations-report-part"]["strategy"]["fail-fast"])
        [step] = gate["steps"]
        self.assertEqual(step["env"], {"PARTS": "${{ needs.obligations-report-part.result }}"})
        for result in ("success", "failure", "cancelled", "skipped", ""):
            run = subprocess.run(["bash", "-eo", "pipefail", "-c", step["run"]], env={**os.environ, "PARTS": result},
                                 capture_output=True, text=True, timeout=60)
            self.assertEqual(run.returncode, 0 if result == "success" else 1, result)

    # which part of skills.yml's obligations-report-part, and so which check.sh job, runs each script
    SCRIPTS = {"obligations-report": ["fresh_env_obligations", "fresh_env"],
               "obligations-outcomes": ["fresh_env_outcomes"], "obligations-guide": ["quickstart_guide"],
               "obligations-guide-eu": ["quickstart_guide"]}

    def test_each_script_runs_in_one_part_and_one_job(self):
        # Each part's step is run with stand-in scripts: it runs its own scripts, and fails when any one of them does.
        job = yaml.safe_load((ROOT / ".github" / "workflows" / "skills.yml").read_text())["jobs"]["obligations-report-part"]
        self.assertEqual(job["if"], "needs.changes.outputs.run == 'true'")  # skipped only when no path of the tree changed
        self.assertNotIn("continue-on-error", job)
        self.assertEqual(job["strategy"]["matrix"], {"part": list(self.SCRIPTS)})
        steps = [s for s in job["steps"] if "judge/tests/" in s.get("run", "")]
        self.assertEqual([s["if"] for s in steps], [f"matrix.part == '{part}'" for part in self.SCRIPTS])
        check = CHECK.read_text()
        with tempfile.TemporaryDirectory() as d:
            tests = pathlib.Path(d) / "judge" / "tests"
            tests.mkdir(parents=True)
            for script in {s for scripts in self.SCRIPTS.values() for s in scripts}:
                (tests / f"{script}.sh").write_text(f'echo {script} >>ran\n[[ "${{FAIL:-}}" != {script} ]]\n')
            for step, (part, scripts) in zip(steps, self.SCRIPTS.items()):
                self.assertNotIn("continue-on-error", step)
                body = check.split(f"\njob_{part.replace('-', '_')}() {{", 1)[1].split("\n}\n", 1)[0]
                for fail in (None, *scripts):
                    ran = pathlib.Path(d) / "ran"
                    ran.unlink(missing_ok=True)
                    run = subprocess.run(["bash", "-eo", "pipefail", "-c", step["run"]], cwd=d, capture_output=True,
                                         text=True, timeout=60,
                                         env={**os.environ, "RUNNER_TEMP": d, "FAIL": fail or ""})
                    self.assertEqual(run.returncode == 0, fail is None, (part, fail, run.stdout + run.stderr))
                    self.assertEqual(ran.read_text().split(), scripts, part)
                for script in scripts:
                    self.assertIn(f"bash judge/tests/{script}.sh", body)
        # the guide's two parts: CI's step and check.sh's job each name their own pack (actionstate#2710)
        for step, part in zip(steps[2:], ("airline", "eu")):
            job = "job_obligations_guide" + ("_eu" if part == "eu" else "")
            for text in (step["run"], check.split(f"\n{job}() {{", 1)[1].split("\n}\n", 1)[0]):
                self.assertIn(f"bash judge/tests/quickstart_guide.sh --main --part {part}\n", text + "\n")

    def test_an_unknown_argument_is_refused(self):
        run = subprocess.run([str(CHECK), "--fast"], capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 2)
        self.assertIn("usage: scripts/skills-check.sh [--full|--light] [--plan]", run.stderr)


class Stubbed(unittest.TestCase):
    """A copy of check.sh whose jobs are replaced by STUBS just before the runner: the copy's own runner, traps and
    cleanup run, nothing else does."""

    STUBS = ""
    HOSTED = "hosted_changed() { true; }\n"

    def setUp(self):
        self.dir = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)
        repo = self.dir / "repo"
        (repo / "scripts").mkdir(parents=True)
        text = CHECK.read_text()
        marker = "# Every job starts at once"
        self.assertIn(marker, text)
        # hosted-image runs whatever the repository holds, so the runner's tests see every job.
        (repo / "scripts" / "skills-check.sh").write_text(text.replace(marker, self.HOSTED + self.STUBS + marker, 1))
        (repo / "scripts" / "skills-check.sh").chmod(0o755)
        shutil.copy(ROOT / "scripts" / "run-tmp.py", repo / "scripts" / "run-tmp.py")
        tools = self.dir / "tools"
        tools.mkdir()
        for tool in ("gh", "go", "uv"):  # only looked up before the runner; the stubs call none of them
            (tools / tool).write_text("#!/bin/sh\nexit 0\n")
            (tools / tool).chmod(0o755)
        subprocess.run(["git", "init", "-q", "-b", "main"], cwd=repo, env=GIT_ENV, check=True)
        subprocess.run(["git", "commit", "-q", "--allow-empty", "-m", "base"], cwd=repo, env=GIT_ENV, check=True)
        subprocess.run(["git", "update-ref", "refs/remotes/origin/main", "HEAD"], cwd=repo, env=GIT_ENV, check=True)
        self.repo = repo
        self.env = {**GIT_ENV, "PATH": f"{tools}{os.pathsep}{os.environ['PATH']}", "OUT": str(self.dir),
                    "CHECK_DEPS": str(self.dir / "deps")}


class Runner(Stubbed):
    """The runner that starts every job at once (evidencebook-skills#419)."""

    STUBS = r"""
for j in "${jobs[@]}"; do eval "job_${j//-/_}() { echo \"ran $j\"; }"; done
job_unit() { echo unit-out; sleep 1; }
job_contracts() { echo contracts-out; exit 3; }
job_tau2_live() {
  echo "$tmp" >"$OUT/runner-tmp"  # for a test that kills the runner before it removes $tmp
  # A grandchild that ignores TERM, and checks that the run's $tmp is still there while it is being stopped.
  # set +e: the job's errexit would end it when TERM kills its sleep.
  # Bounded (#895): it ends by itself once the runner ($$) is gone, as after a SIGKILL that skips the runner's cleanup,
  # and after 120 seconds at most. The runner lives until its KILL stage, so neither ends it before that stage.
  ( set +e; trap '[[ -d "$tmp" ]] && echo kept >"$OUT/tmp-at-term"' TERM; echo $BASHPID >"$OUT/grandchild";
    end=$((SECONDS + 120)); while kill -0 $$ 2>/dev/null && ((SECONDS < end)); do sleep 0.1; done ) &
  [[ -n "${HANG:-}" ]] && wait
  kill -KILL $! 2>/dev/null; true
}
"""

    LEFTOVER_LIMIT = 5  # the stub checks for its runner every 0.1 seconds

    def group_gone(self, pgid):
        try:
            os.killpg(pgid, 0)
        except ProcessLookupError:
            return True
        except PermissionError:  # macOS answers EPERM for a group whose members have all exited but are not reaped yet
            return True
        return False

    def gone(self, pid):
        try:
            os.kill(pid, 0)
        except ProcessLookupError:
            return True
        return False

    def test_a_failing_job_fails_the_run_and_the_others_still_finish(self):
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh"), "--full"], cwd=self.repo, env=self.env,
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("check.sh: FAILED: contracts", run.stderr)
        # Each job's own output is printed under its name, ahead of its result line.
        self.assertRegex(run.stdout, r"(?m)^=== unit\nunit-out\n=== unit: pass ")
        self.assertRegex(run.stdout, r"(?m)^=== contracts\ncontracts-out\n=== contracts: FAIL ")
        summary = [line.split()[:2] for line in run.stdout.splitlines() if re.match(r"^[a-z0-9-]+ {2,}(pass|FAIL)", line)]
        want = [[j, "FAIL" if j == "contracts" else "pass"] for j in FAST + E2E]
        self.assertEqual(summary, want)

    def test_the_default_run_starts_no_end_to_end_job(self):
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo, env=self.env,
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)  # the contracts stub fails
        for job in FAST:
            self.assertRegex(run.stdout, rf"(?m)^=== {job}: (pass|FAIL) ")
        for job in E2E:
            self.assertNotRegex(run.stdout, rf"(?m)^(=== {job}$|ran {job}$)")
            self.assertRegex(run.stdout, rf"(?m)^{job} +skipped \(scripts/skills-check.sh --full runs it\)$")
        self.assertFalse((self.dir / "grandchild").exists(), "the tau2-live stub ran")

    def await_grandchild(self, proc, marker):
        """Wait for the stub job's grandchild: long, since a busy machine is slow to start it (#3369), and no
        longer than the runner lives."""
        deadline = time.monotonic() + 300
        while not marker.exists() or not marker.read_text().strip():
            self.assertIsNone(proc.poll(), "the check ended before the stub job started its grandchild")
            self.assertLess(time.monotonic(), deadline, "the stub job never started its grandchild")
            time.sleep(0.1)

    def test_a_term_stops_every_job_and_what_it_started(self):
        env = {**self.env, "HANG": "1"}
        proc = subprocess.Popen([str(self.repo / "scripts" / "skills-check.sh"), "--full"], cwd=self.repo, env=env,
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL, text=True)
        marker = self.dir / "grandchild"

        def stop():  # however the test ends: the runner's own TERM cleanup first, then KILL to what is left
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.communicate(timeout=20)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.communicate()
            if marker.exists() and marker.read_text().strip():
                pid = int(marker.read_text())
                if not self.gone(pid):
                    os.kill(pid, signal.SIGKILL)
        self.addCleanup(stop)
        self.await_grandchild(proc, marker)
        grandchild = int(marker.read_text())
        started = time.monotonic()
        proc.send_signal(signal.SIGTERM)
        out, _ = proc.communicate(timeout=60)
        self.assertEqual(proc.returncode, 143, out)
        self.assertGreaterEqual(time.monotonic() - started, 9, "the check ended before its grace period: " + out)
        # TERM is ignored, so only the KILL after the grace period stops it; $tmp was still there at TERM.
        self.assertEqual((self.dir / "tmp-at-term").read_text().strip(), "kept")
        deadline = time.monotonic() + 5
        while not self.gone(grandchild):
            self.assertLess(time.monotonic(), deadline, f"process {grandchild} outlived the check")
            time.sleep(0.1)

    def test_a_killed_runner_leaves_no_stub_process(self):
        # SIGKILL to the runner alone, as a Python timeout sends it, skips its cleanup: the stub's grandchild must still
        # end on its own, and with it the job's process group, within LEFTOVER_LIMIT seconds (#895).
        env = {**self.env, "HANG": "1", "TMPDIR": str(self.dir)}  # where Linux's mktemp puts the runner's $tmp
        proc = subprocess.Popen([str(self.repo / "scripts" / "skills-check.sh"), "--full"], cwd=self.repo, env=env,
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, stdin=subprocess.DEVNULL)
        marker = self.dir / "grandchild"
        group = []

        def stop():  # a fallback only: the assertions below fail first if anything is left
            if proc.poll() is None:
                proc.kill()
                proc.wait()
            for pgid in group:  # only the job's own group, and only until the test has seen it end
                try:
                    os.killpg(pgid, signal.SIGKILL)
                except (ProcessLookupError, PermissionError):
                    pass
            runner_tmp = self.dir / "runner-tmp"  # the killed runner never removed it (macOS mktemp ignores TMPDIR)
            if runner_tmp.exists() and runner_tmp.read_text().strip():
                shutil.rmtree(runner_tmp.read_text().strip(), ignore_errors=True)
        self.addCleanup(stop)
        self.await_grandchild(proc, marker)
        grandchild = int(marker.read_text())
        pgid = os.getpgid(grandchild)
        self.assertNotIn(pgid, (os.getpgid(0), os.getpgid(proc.pid)), "the job runs in a process group of its own")
        group.append(pgid)
        proc.kill()
        proc.wait()
        deadline = time.monotonic() + self.LEFTOVER_LIMIT
        while not (self.gone(grandchild) and self.group_gone(group[0])):
            self.assertLess(time.monotonic(), deadline, f"runner {proc.pid} killed, but grandchild {grandchild} or "
                                                        f"process group {group[0]} still runs")
            time.sleep(0.1)
        group.clear()  # it ended: its number may be another group's by the time the cleanup runs


class DemoHomes(Stubbed):
    """Each job runs with fresh, empty demo folders of its own and none of the caller's ARD_* variables, and the run
    leaves none behind (evidencebook-skills#357): what a job sees does not depend on whether the person has a seeded
    demo home."""

    VARS = ("ARD_HOME", "ARD_GOOSE_ROOT", "ARD_TESTBED", "ARD_ACP_PREFIX", "ARD_CAPSULE_ANCHOR", "ARD_DEMO_DIR",
            "ARD_GOOSE_USERDATA")
    STUBS = r"""
for j in "${jobs[@]}"; do
  eval "job_${j//-/_}() {
    env | grep '^ARD_' | sort >\"\$OUT/$j.env\"
    for v in ARD_HOME ARD_GOOSE_ROOT ARD_TESTBED ARD_ACP_PREFIX ARD_CAPSULE_ANCHOR ARD_DEMO_DIR ARD_GOOSE_USERDATA; do
      [[ -d \"\${!v}\" && -z \"\$(ls -A \"\${!v}\")\" ]] || { echo \"\$v not a fresh empty folder\"; exit 1; }
      echo seeded >\"\${!v}/left-by-$j\"
    done
  }"
done
"""

    def test_each_job_gets_fresh_demo_folders_and_none_of_the_callers(self):
        real = self.dir / "seeded-home"
        real.mkdir()
        (real / "pages").mkdir()
        # ARD_OPEN_PAGES=1 in the caller's shell never reaches a job, so no job opens a page in the browser (#465)
        env = {**self.env, "ARD_HOME": str(real), "ARD_RAIL": "lightning", "ARD_WITNESS": "public", "ARD_OPEN_PAGES": "1"}
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh"), "--full"], cwd=self.repo, env=env,
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        seen = {}
        for job in FAST + E2E:
            got = dict(line.split("=", 1) for line in (self.dir / f"{job}.env").read_text().splitlines())
            self.assertEqual(sorted(got), sorted(self.VARS), job)  # ARD_RAIL, ARD_WITNESS and ARD_OPEN_PAGES were dropped
            for var, value in got.items():
                self.assertNotEqual(value, str(real))
                self.assertNotIn(value, seen, f"{job} shares {var} with {seen.get(value)}")
                seen[value] = job
                self.assertFalse(pathlib.Path(value).exists(), f"{job}'s {var} outlived the run")
        self.assertEqual([p.name for p in real.iterdir()], ["pages"])  # the caller's home is untouched


class TempLeaks(Stubbed):
    """The run leaves nothing in the caller's TMPDIR, and a job that leaves anything in its own TMPDIR fails, naming
    it (evidencebook-skills#610); what tools keep there by design (pytest-of-*, uv-*.lock, node-compile-cache) is not
    a leak, and the run's removal of its own folder takes it."""

    STUBS = r"""
for j in "${jobs[@]}"; do
  eval "job_${j//-/_}() {
    [[ \"\$TMPDIR\" == \"\$tmp/jobtmp/$j/\" ]] || { echo \"TMPDIR is \$TMPDIR\"; exit 1; }
    mkdir -p \"\$TMPDIR/pytest-of-someone/pytest-0\" \"\$TMPDIR/node-compile-cache\"; : >\"\$TMPDIR/uv-0123abcd.lock\"
  }"
done
if [[ -n "${LEAK:-}" ]]; then
  job_unit() { mkdir "$TMPDIR/tmpabc123"; : >"$TMPDIR/.hidden"; }
  job_contracts() { : >"$TMPDIR/ard-witness-check-x.log"; exit 3; }  # a failing job's leak is named too
  : >"$TMPDIR/stray"  # a step outside the jobs
fi
"""

    def run_check(self, **env):
        caller = self.dir / "caller-tmp"
        caller.mkdir()
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh"), "--full"], cwd=self.repo,
                             env={**self.env, "TMPDIR": f"{caller}/", **env}, capture_output=True, text=True,
                             stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(list(caller.iterdir()), [], "the run left something in the caller's TMPDIR")
        return run

    def test_what_tools_keep_by_design_is_no_leak(self):
        run = self.run_check()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        for job in FAST + E2E:
            self.assertRegex(run.stdout, rf"(?m)^=== {job}: pass  \d+s$")

    def test_a_leak_fails_its_job_and_names_what_was_left(self):
        run = self.run_check(LEAK="1")
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertRegex(run.stdout, r"(?m)^=== unit: FAIL  \d+s \(left in its TMPDIR: (tmpabc123 \.hidden|\.hidden tmpabc123)\)$")
        self.assertRegex(run.stdout, r"(?m)^=== contracts: FAIL  \d+s \(left in its TMPDIR: ard-witness-check-x\.log\)$")
        self.assertRegex(run.stdout, r"(?m)^=== live-engine: pass  \d+s$")
        self.assertIn("check.sh: its steps outside the jobs left in TMPDIR: stray", run.stderr)
        self.assertIn("check.sh: FAILED: ", run.stderr)
        failed = run.stderr.split("check.sh: FAILED: ", 1)[1]
        for name in ("unit", "contracts", "(outside the jobs)"):
            self.assertIn(name, failed)


class HostedGate(Stubbed):
    """hosted-image runs only when CI's hosted-image job would check the change (skills.yml, "Did this change touch
    examples/ard/hosted?"): a path under examples/ard outside examples/ard/tests, or skills.yml, differs from the merge base with
    origin/main. Here uncommitted and untracked changes count too, and a base that cannot be found runs it (#682)."""

    HOSTED = ""

    def setUp(self):
        super().setUp()
        for path in ("examples/ard/hosted/server.py", "examples/ard/tests/test_x.py", ".github/workflows/skills.yml", "README.md"):
            (self.repo / path).parent.mkdir(parents=True, exist_ok=True)
            (self.repo / path).write_text("v1\n")
        (self.repo / ".gitignore").write_text("*.seed\n")
        self.git("add", ".")
        self.git("commit", "-q", "-m", "files")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def git(self, *args):
        subprocess.run(["git", *args], cwd=self.repo, env=GIT_ENV, check=True)

    def hosted(self):
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh"), "--plan"], cwd=self.repo, env=self.env,
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        line = [line for line in run.stdout.splitlines() if line.startswith("hosted-image:")]
        self.assertEqual(len(line), 1, run.stdout)
        self.assertIn(line[0], ("hosted-image: runs", HOSTED_SKIP))
        return line[0] == "hosted-image: runs"

    def commit(self, path, text="v2\n"):
        (self.repo / path).parent.mkdir(parents=True, exist_ok=True)
        (self.repo / path).write_text(text)
        self.git("add", path)
        self.git("commit", "-q", "-m", path)

    def test_no_change_skips_it(self):
        self.assertFalse(self.hosted())

    def test_a_change_outside_demo_ard_or_only_to_its_tests_skips_it(self):
        self.commit("README.md")
        self.commit("examples/ard/tests/test_x.py")
        (self.repo / "examples/ard/tests/test_new.py").write_text("x\n")
        (self.repo / "examples/ard/hosted/signing.seed").write_text("ignored\n")
        self.assertFalse(self.hosted())

    def test_a_committed_change_under_demo_ard_runs_it(self):
        self.commit("examples/ard/hosted/server.py")
        self.assertTrue(self.hosted())

    def test_a_change_to_fast_yml_runs_it(self):
        self.commit(".github/workflows/skills.yml")
        self.assertTrue(self.hosted())

    def test_an_uncommitted_change_runs_it(self):
        (self.repo / "examples/ard/hosted/server.py").write_text("edited\n")
        self.assertTrue(self.hosted())

    def test_an_untracked_file_under_demo_ard_runs_it(self):
        (self.repo / "examples/ard/hosted/new.py").write_text("x\n")
        self.assertTrue(self.hosted())

    def test_a_change_merged_on_main_since_the_branch_does_not_run_it(self):
        # main moves on (a examples/ard change of someone else's); this branch changes nothing there
        self.git("checkout", "-q", "-b", "side")
        self.commit("examples/ard/hosted/server.py", "main's\n")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")
        self.git("checkout", "-q", "main")
        self.assertFalse(self.hosted())

    def test_no_origin_main_runs_it(self):
        self.git("update-ref", "-d", "refs/remotes/origin/main")
        self.assertTrue(self.hosted())


class HostedImageNeedsDocker(Stubbed):
    """A change that needs hosted-image fails the check when Docker cannot run it: never a pass (#682)."""

    STUBS = r"""
for j in "${jobs[@]}"; do [[ $j == hosted-image ]] || eval "job_${j//-/_}() { :; }"; done
"""

    def test_a_daemon_that_does_not_answer_fails_the_job(self):
        docker = self.dir / "tools" / "docker"
        docker.write_text("#!/bin/sh\necho \"docker $*\" >>\"$OUT/docker-calls\"\nexit 1\n")
        docker.chmod(0o755)
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo, env=self.env,
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("hosted-image: the Docker daemon does not answer (docker info failed)", run.stdout)
        self.assertRegex(run.stdout, r"(?m)^=== hosted-image: FAIL ")
        self.assertIn("check.sh: FAILED: hosted-image", run.stderr)
        # it stopped at `docker info`: nothing was built
        self.assertNotIn("docker build", (self.dir / "docker-calls").read_text())


class HostedImageCleanup(Stubbed):
    """hosted-image removes what it made, and fails when it could not (#682), against a docker that only logs its calls:
    a build that leaves a first-stage image, a smoke.sh that passes."""

    # uv is a stub here: the smoke check's Python environment is an empty folder
    STUBS = HostedImageNeedsDocker.STUBS + 'venv() { mkdir -p "$deps/venv/stub/bin"; echo "$deps/venv/stub"; }\n'
    DOCKER = r"""#!/bin/sh
echo "docker $*" >>"$OUT/docker-calls"
case "$1 $2" in
  "info "*) exit 0 ;;
  "build "*) echo " ---> 0123456789ab"; echo " ---> fedcba987654"; exit 0 ;;
  "images "*) echo 0123456789ab ;;  # the first stage's image is untagged; fedcba987654 (a base image) is not
  "image rm") [ -z "$FAIL_RM" ] || exit 1 ;;
  "image inspect" | "volume inspect") [ -n "$FAIL_RM" ] || exit 1 ;;
esac
exit 0
"""

    def setUp(self):
        super().setUp()
        docker = self.dir / "tools" / "docker"
        docker.write_text(self.DOCKER)
        docker.chmod(0o755)
        smoke = self.repo / "examples" / "ard" / "hosted" / "smoke.sh"
        smoke.parent.mkdir(parents=True)
        smoke.write_text("#!/bin/sh\necho \"SMOKE OK: $1 $2\"\n")
        smoke.chmod(0o755)

    def run_check(self, **env):
        return subprocess.run([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo, env={**self.env, **env},
                              capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)

    def calls(self):
        return (self.dir / "docker-calls").read_text().splitlines()

    def test_it_removes_its_image_the_stage_image_and_smokes_volume(self):
        run = self.run_check()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertRegex(run.stdout, r"(?m)^SMOKE OK: ard-hosted-check-[0-9a-f]{12} [0-9a-f]{40}$")
        self.assertRegex(run.stdout, r"(?m)^=== hosted-image: pass  \d+s$")
        calls = self.calls()
        build = [c for c in calls if c.startswith("docker build ")]
        self.assertEqual(len(build), 1, calls)
        self.assertIn(" --no-cache --force-rm ", build[0])
        tag = re.search(r"-t (ard-hosted-check-[0-9a-f]{12}) ", build[0]).group(1)
        self.assertIn(f"docker image rm -f {tag}", calls)
        self.assertIn("docker image rm 0123456789ab", calls)
        self.assertNotIn("docker image rm fedcba987654", calls)  # a base image stays
        self.assertTrue(any(re.fullmatch(r"docker volume rm ard-hosted-smoke-vol-\d+", c) for c in calls), calls)

    def test_what_it_could_not_remove_fails_the_job(self):
        run = self.run_check(FAIL_RM="1")
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertRegex(run.stdout, r"hosted-image: could not remove volume ard-hosted-smoke-vol-\d+ image "
                                     r"ard-hosted-check-[0-9a-f]{12} image 0123456789ab")
        self.assertRegex(run.stdout, r"(?m)^=== hosted-image: FAIL  \d+s$")


class Light(Stubbed):
    """--light (evidencebook-skills#1032) in a repository of its own, asked through `--plan`: what each change selects."""

    FILES = ["judge/rollup.py", "judge/tests/test_rollup.py", "judge/tests/test_check_sh.py", "examples/ard/pages.py",
             "examples/ard/goose/open-windows.py", "examples/ard/tests/test_testbed.py", "examples/ard/tests/test_e2e.py",
             "examples/ard/tests/test_e2e_b.py", "examples/tau2-live/run.py", "examples/ard/hosted/server.py", "examples/backfill/strip_labels.py", "judge/tests/tau2_book.sh", "scripts/skills-requirements.txt",
             "README.md", "examples/ard/RUNBOOK.md", "examples/ard/tests/test_runbook.py", "docs/ROLLUP.md"]

    def setUp(self):
        super().setUp()
        self.repo = self.dir / "repo"
        self.git("init", "-q")
        for name in self.FILES:
            self.write(name, "a\n")
        self.git("add", "-A")
        self.git("commit", "-qm", "base")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def git(self, *args):
        subprocess.run(["git", "-C", str(self.repo), *args], check=True, env=GIT_ENV)

    def write(self, name, text):
        (self.repo / name).parent.mkdir(parents=True, exist_ok=True)
        # check.sh itself keeps its text: the copy is the script under test.
        if name != "scripts/skills-check.sh":
            (self.repo / name).write_text(text)

    def run_light(self):
        return subprocess.run([str(self.repo / "scripts" / "skills-check.sh"), "--light", "--plan"], capture_output=True,
                              text=True, stdin=subprocess.DEVNULL, timeout=60, env=GIT_ENV)

    def runs(self, *changed):
        for name in changed:
            self.write(name, "b\n")
        run = self.run_light()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.git("checkout", "-q", "--", ".")
        return [line for line in run.stdout.splitlines() if ": runs" in line]

    ALWAYS = ["syntax: runs", "contracts: runs", "neutrality: runs"]

    def test_a_change_no_test_covers_runs_only_the_static_checks(self):
        self.assertEqual(self.runs("README.md"), self.ALWAYS)

    def test_a_script_takes_its_test(self):
        self.assertEqual(self.runs("judge/rollup.py"), self.ALWAYS + ["unit-touched: runs (test_rollup)"])

    def test_a_test_name_matches_case_included(self):
        # #1042: on macOS, -f accepts test_RUNBOOK.py for test_runbook.py, and pytest then collects nothing.
        self.assertEqual(self.runs("examples/ard/RUNBOOK.md"),
                         self.ALWAYS + ["ard-touched: runs (examples/ard/tests/test_runbook.py)"])
        self.assertEqual(self.runs("docs/ROLLUP.md"), self.ALWAYS + ["unit-touched: runs (test_rollup)"])

    def test_a_directory_named_like_a_test_is_not_taken(self):
        self.write("judge/tests/test_readme.py/keep", "b\n")
        self.write("README.md", "b\n")
        run = self.run_light()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("unit-touched: skipped", run.stdout)

    def test_the_goose_script_takes_the_real_goose_test(self):
        self.assertEqual(self.runs("examples/ard/goose/open-windows.py"),
                         self.ALWAYS + ["ard-touched: runs (examples/ard/tests/test_testbed.py)"])

    def test_the_end_to_end_tests_are_not_taken(self):
        for name in ("test_e2e.py", "test_e2e_b.py"):
            self.assertEqual(self.runs(f"examples/ard/tests/{name}"), self.ALWAYS, name)

    def test_the_small_demo_suites_run_whole(self):
        self.assertEqual(self.runs("examples/tau2-live/run.py", "examples/ard/hosted/server.py"),
                         self.ALWAYS + ["hosted-unit: runs", "tau2-live-unit: runs"])

    def test_a_backfill_change_takes_only_its_own_tests(self):
        # Not unit-touched with no module named, which would be the whole of tests/.
        self.assertEqual(self.runs("examples/backfill/strip_labels.py"), self.ALWAYS + ["backfill-unit: runs"])
        self.assertEqual(self.runs("examples/backfill/strip_labels.py", "judge/rollup.py"),
                         self.ALWAYS + ["unit-touched: runs (test_rollup)", "backfill-unit: runs"])

    def test_the_backfill_tests_run_once(self):
        # scripts/skills-requirements.txt makes unit-touched run every module through job_unit, which must leave them to backfill-unit.
        body = CHECK.read_text().split("\njob_unit() {", 1)[1].split("\n}\n", 1)[0]
        self.assertIn("((!all || light)) ||", body)

    def test_shared_inputs_take_the_jobs_that_read_them(self):
        self.assertEqual(self.runs("judge/tests/tau2_book.sh"),
                         self.ALWAYS + ["report-grades: runs", "obligations-report: runs", "obligations-outcomes: runs"])
        self.assertEqual(self.runs("scripts/skills-requirements.txt"),
                         self.ALWAYS + ["unit-touched: runs (every module)", "report-grades: runs",
                                        "obligations-report: runs", "obligations-outcomes: runs",
                                        "obligations-guide: runs", "obligations-guide-eu: runs"])

    def test_each_obligations_script_takes_its_own_job(self):
        for path, jobs in (("judge/tests/fresh_env_obligations.sh", ["obligations-report"]),
                           ("judge/tests/fresh_env.sh", ["obligations-report"]),
                           ("judge/tests/fresh_env_outcomes.sh", ["obligations-outcomes"]),
                           ("judge/tests/quickstart_guide.sh", ["obligations-guide", "obligations-guide-eu"]),
                           ("judge/tests/stub_judge.py", ["obligations-report"]),
                           ("judge/tests/stub_rater.py", ["obligations-report", "obligations-guide", "obligations-guide-eu"])):
            with self.subTest(path=path):
                self.setUp()
                self.assertEqual(self.runs(path), self.ALWAYS + [f"{j}: runs" for j in jobs])

    def commit(self, files):
        """Add files {name: text} to the base commit, so a later change to one is a change to a tracked file."""
        for name, text in files.items():
            self.write(name, text)
        self.git("add", "-A")
        self.git("commit", "-qm", "more")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def test_a_changed_skill_takes_the_tests_that_read_skill_text(self):
        # #2015: PR 1920 changed skills/buy-with-evidence/SKILL.md; the tree test and the demo's voice tests read it by
        # no name of theirs.
        self.commit({"skills/buy-with-evidence/SKILL.md": "a\n", "judge/tests/test_skill_tree.py": "x\n",
                     "examples/ard/tests/test_buyer_voice.py": "reads skills/buy-with-evidence/SKILL.md\n",
                     "examples/ard/tests/test_pick.py": "a pick\n"})
        self.assertEqual(self.runs("skills/buy-with-evidence/SKILL.md"),
                         self.ALWAYS + ["unit-touched: runs (test_skill_tree)",
                                        "ard-touched: runs (examples/ard/tests/test_buyer_voice.py)"])

    def test_a_changed_module_takes_the_tests_that_import_it(self):
        # #2015: examples/ard/desktop_server.py has no test_desktop_server.py; test_pick.py imports it.
        self.commit({"examples/ard/desktop_server.py": "a\n", "examples/ard/tests/test_pick.py": "import desktop_server as ds\n",
                     "examples/ard/tests/test_prose.py": "# the desktop_server of the demo is not imported here\n",
                     "judge/tests/test_tool.py": "from desktop_server import ask\n"})
        self.assertEqual(self.runs("examples/ard/desktop_server.py"),
                         self.ALWAYS + ["unit-touched: runs (test_tool)",
                                        "ard-touched: runs (examples/ard/tests/test_pick.py)"])

    def test_a_changed_test_module_takes_the_tests_that_import_it(self):
        # a shared fake: test_card_stamp.py imports FakeMaya from test_received.py
        self.commit({"examples/ard/tests/test_received.py": "a\n",
                     "examples/ard/tests/test_card_stamp.py": "from test_received import FakeMaya\n",
                     "examples/ard/tests/test_other.py": "test_received is not imported here\n"})
        self.assertEqual(self.runs("examples/ard/tests/test_received.py"),
                         self.ALWAYS + ["ard-touched: runs (examples/ard/tests/test_card_stamp.py examples/ard/tests/test_received.py)"])

    def test_the_demo_tests_run_with_a_home_that_holds_capsulectl_book(self):
        # capsule-evidence#963: `capsulectl verify --history` loads its checker only from ~/.local/lib/capsulectl/plugins
        text = CHECK.read_text()
        setup = text.split("\nard_setup() {", 1)[1].split("\n}\n", 1)[0]
        self.assertIn('"$home/.local/lib/capsulectl/plugins/capsulectl-book"', setup)
        # skills.yml's ard-demo job (evidencebook#2094) clears group and other write on every directory of the walk
        self.assertIn('chmod 755 "$home/.local" "$home/.local/lib" "$home/.local/lib/capsulectl" "$home/.local/lib/capsulectl/plugins"', setup)
        self.assertIn('/usr/local/lib/capsulectl/plugins/capsulectl-book', setup)  # a second launcher would make the check unusable
        self.assertIn('capsulectl-book "$eb_sha" ./cmd/capsulectl-book', setup)  # built from this commit's capsulectl/
        for job in ("job_ard_demo_unit", "job_ard_demo"):
            body = text.split(f"\n{job}() {{", 1)[1].split("\n}\n", 1)[0]
            self.assertIn('HOME="$home"', body, job)

    def test_a_short_module_name_in_prose_selects_nothing(self):
        # ard.py is a word in most tests: only an import, the file name or a quoted name counts.
        self.commit({"examples/ard/ard.py": "a\n", "judge/tests/test_prose.py": "the ard demo and its ard pages\n",
                     "examples/ard/tests/test_words.py": "ard = 1\n"})
        self.assertEqual(self.runs("examples/ard/ard.py"), self.ALWAYS)

    def test_a_changed_file_takes_the_test_that_names_its_path(self):
        self.commit({"docs/NOTE.md": "a\n", "judge/tests/test_docs.py": 'open("docs/NOTE.md")\n',
                     "judge/tests/test_other.py": "docs/NOTE.md.bak and mydocs/NOTES.md\n"})
        self.assertEqual(self.runs("docs/NOTE.md"), self.ALWAYS + ["unit-touched: runs (test_docs)"])

    def test_a_non_ascii_name_is_read(self):
        self.write("judge/tests/test_\u00e9.py", "b\n")
        self.assertIn("unit-touched: runs (test_\u00e9)", self.run_light().stdout)

    def run_job_unit(self, modules, pytest_exit=0):
        """check.sh's job_unit for --light, with its setup stubbed and a python that records how pytest is started."""
        body = CHECK.read_text().split("\njob_unit() {", 1)[1].split("\n}\n", 1)[0]
        for name in ("compiler/tests/test_one.py", "judge/tests/test_two.py"):
            self.write(name, "")
        py = self.dir / "pyenv"
        (py / "bin").mkdir(parents=True, exist_ok=True)
        (py / "bin" / "python").write_text(f'#!/bin/sh\necho "$*"\nexit {pytest_exit}\n')
        (py / "bin" / "python").chmod(0o755)
        script = f"""set -e
req_venv() {{ :; }}; main_sha() {{ :; }}; checkout() {{ :; }}; engine() {{ :; }}; build_capsulectl() {{ echo a b c; }}
bash() {{ :; }}; engine_venv() {{ echo {py}; }}
all_unit=0 light=1 workers=3
job_unit() {{{body}
}}
job_unit {modules}
"""
        return subprocess.run(["bash", "-c", script], cwd=self.repo, capture_output=True, text=True,
                              stdin=subprocess.DEVNULL, timeout=30)

    def test_the_selected_modules_run_over_the_workers_from_either_folder(self):
        run = self.run_job_unit("test_one test_two")
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn("-n 3 --dist worksteal compiler/tests/test_one.py judge/tests/test_two.py", run.stdout)
        self.assertEqual(self.run_job_unit("test_one", pytest_exit=1).returncode, 1)
        missing = self.run_job_unit("test_one test_gone")
        self.assertEqual(missing.returncode, 1)
        self.assertIn("is not one file", missing.stderr)

    def test_the_workers_are_the_setting_then_the_gates_grant(self):
        line = next(x for x in CHECK.read_text().splitlines() if x.startswith("workers="))

        def workers(**env):
            base = {k: v for k, v in os.environ.items() if k not in ("SKILLS_CHECK_WORKERS", "ASG_GATE_CPUS")}
            return subprocess.run(["bash", "-c", line + '\necho "$workers"'], env={**base, **env}, check=True,
                                  capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=30).stdout.strip()

        self.assertEqual(workers(ASG_GATE_CPUS="3"), "3")
        self.assertEqual(workers(ASG_GATE_CPUS="3", SKILLS_CHECK_WORKERS="5"), "5")
        self.assertIn(int(workers()), range(4, 9))

    def test_the_job_imports_modules_as_discover_does(self):
        # tests import each other by bare name (test_rollup_day imports test_result_v0).
        body = CHECK.read_text().split("\njob_unit() {", 1)[1].split("\n}\n", 1)[0]
        light = body.split("# the modules --light selected", 1)[1]
        self.assertIn('PYTHONPATH=compiler/tests:judge/tests PATH="$py/bin:$PATH" env -u PYTEST_ADDOPTS python -m pytest', light)
        self.assertIn('-n "$workers" --dist worksteal "${files[@]}"', light)

    def test_an_untracked_test_is_taken(self):
        self.write("judge/tests/test_new.py", "b\n")
        self.assertIn("unit-touched: runs (test_new)", self.run_light().stdout)

    def test_without_a_base_it_stops(self):
        self.git("update-ref", "-d", "refs/remotes/origin/main")
        run = self.run_light()
        self.assertEqual(run.returncode, 2)
        self.assertIn("needs a merge base with origin/main", run.stderr)


class CapsulectlBuild(Stubbed):
    """capsulectl is built against capsule-evidence's main, as skills.yml does (evidencebook#2072): a fake go answers the
    resolution, checkout and gobuild are stubs, and the jobs call ctl_build."""

    STUBS = r"""
jobs=(unit hosted-unit)
root=$OUT/root; mkdir -p "$root/plugin/go"; echo "module x" >"$root/plugin/go/go.mod"; : >"$root/plugin/go/go.sum"
gobuild() { echo "gobuild $2 $3 GOFLAGS=$GOFLAGS" >>"$OUT/builds"; head -1 "${GOFLAGS##*-modfile=}" >>"$OUT/modfiles"; printf '%s\n' "$deps/bin/x"; }
# a module file another run or job left behind, read-only, before either job starts: resolving over it must not fail (evidencebook#2613)
[ -z "${STALE_MODFILE:-}" ] || { mkdir -p "$tmp/ce-main"; echo stale >"$tmp/ce-main/cli.mod"; chmod 444 "$tmp/ce-main/cli.mod"; }
job_unit() { ${BOTH:-ctl_build} >/dev/null; }
job_hosted_unit() { ${BOTH:-ctl_build} >/dev/null; }
"""
    HASH = "0123456789abcdef0123456789abcdef01234567"

    def setUp(self):
        super().setUp()
        go = self.dir / "tools" / "go"
        go.write_text("""#!/bin/sh
echo "$*" >>"$OUT/go.log"
case "$1" in
  env) echo corp.example ;;
  get) echo "$GONOPROXY $GONOSUMDB" >>"$OUT/direct.log"; sleep "${GO_GET_SLEEP:-0}"; exit "${GO_GET_RC:-0}" ;;
  list) echo v0.0.0-20261217-abcdef123456 ;;
  mod) echo "{\\"Origin\\":{\\"Hash\\":\\"$CE_HASH\\"}}" ;;
esac
""")
        go.chmod(0o755)
        # capsule-evidence's main is read with git ls-remote, never go's `@main` (actionstate#3068); the rest is git itself
        git = self.dir / "tools" / "git"
        git.write_text(f"""#!/bin/sh
for a in "$@"; do
  [ "$a" != ls-remote ] || {{ echo "$*" >>"$OUT/ls.log"; sleep "${{LS_SLEEP:-0}}"; printf '%s\\trefs/heads/main\\n' "$CE_HASH"; exit 0; }}
done
exec "{shutil.which("git")}" "$@"
""")
        git.chmod(0o755)
        # ce_main asks the checkout's build-core-main.sh for go's proxy settings (actionstate#3874)
        (self.dir / "root" / "scripts").mkdir(parents=True)
        shutil.copy(ROOT / "scripts" / "build-core-main.sh", self.dir / "root" / "scripts" / "build-core-main.sh")

    def run_check(self, **env):
        return subprocess.run([str(self.repo / "scripts" / "skills-check.sh")], capture_output=True, text=True,
                              stdin=subprocess.DEVNULL, timeout=120, cwd=self.repo,
                              env={**self.env, "CE_HASH": self.HASH, "GOFLAGS": "", **env})

    def builds(self):
        return (self.dir / "builds").read_text().splitlines()

    def test_it_builds_against_capsule_evidence_main_and_keys_the_cache_by_its_commit(self):
        run = self.run_check()
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertIn(f"capsule-evidence main at {self.HASH}", run.stdout)
        # both jobs, one resolution
        self.assertEqual(len(re.findall(r"(?m)^get -modfile=.* github.com/action-state-group/capsule-evidence/capsulectl/cmd/capsulectl@" + self.HASH + "$",
                                        (self.dir / "go.log").read_text())), 1)
        for line in self.builds():
            self.assertRegex(line, rf"^gobuild capsulectl {self.HASH}-[0-9a-f]{{12}}-main GOFLAGS=(.* )?-modfile=\S+/ce-main/cli\.mod$")
        # our own repository past the module proxy and the checksum database, keeping what go already skips (#3874)
        own = "github.com/action-state-group/capsule-evidence,corp.example"
        self.assertEqual((self.dir / "direct.log").read_text().splitlines(), [f"{own} {own}"])
        # the copy is what go edits: the checkout's go.mod is never named
        self.assertNotIn(str(self.dir / "root" / "plugin" / "go" / "go.mod"), (self.dir / "go.log").read_text())

    def mkdirs_both_succeed(self):
        # ubuntu-26.04's uutils mkdir (evidencebook#3734): a mkdir that always takes an existing folder
        mkdir = self.dir / "tools" / "mkdir"
        mkdir.write_text(f'#!/bin/sh\nexec "{shutil.which("mkdir")}" -p "$@"\n')
        mkdir.chmod(0o755)

    # each resolution is slow enough that the second job asks while the first still resolves

    def test_it_resolves_once_where_two_mkdirs_of_one_folder_can_both_succeed(self):
        self.mkdirs_both_succeed()
        run = self.run_check(GO_GET_SLEEP="1")
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(len(re.findall(r"(?m)^get -modfile=", (self.dir / "go.log").read_text())), 1)

    def test_a_main_is_read_once_where_two_mkdirs_of_one_folder_can_both_succeed(self):
        self.mkdirs_both_succeed()
        run = self.run_check(BOTH="main_sha capsule-evidence", LS_SLEEP="1")
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(len((self.dir / "ls.log").read_text().splitlines()), 1)

    def test_a_module_file_left_behind_is_replaced_not_copied_over(self):
        run = self.run_check(STALE_MODFILE="1")
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertEqual(len(self.builds()), 2)
        # both builds read the module file this checkout's go.mod was copied to, never the stale one
        self.assertEqual((self.dir / "modfiles").read_text().splitlines(), ["module x", "module x"])

    def test_the_callers_go_flags_are_kept(self):
        self.assertEqual(self.run_check(GOFLAGS="-p=3").returncode, 0)
        self.assertTrue(all("GOFLAGS=-p=3 -modfile=" in l for l in self.builds()), self.builds())

    def test_the_resolved_modfile_comes_last_so_a_callers_own_cannot_replace_it(self):
        # with two -modfile flags go reads the last one
        self.assertEqual(self.run_check(GOFLAGS="-modfile=/elsewhere/go.mod").returncode, 0)
        self.assertTrue(all(re.search(r"-modfile=/elsewhere/go\.mod -modfile=\S+/ce-main/cli\.mod$", l) for l in self.builds()),
                        self.builds())

    def test_a_newer_capsule_evidence_main_is_another_cache_entry(self):
        self.run_check()
        self.run_check(CE_HASH="f" * 40)
        keys = {line.split()[2].split("-")[0] for line in self.builds()}
        self.assertEqual(keys, {self.HASH, "f" * 40})

    def test_a_main_that_does_not_resolve_builds_nothing(self):
        run = self.run_check(GO_GET_RC="1")
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("could not resolve capsule-evidence's capsulectl module at main", run.stdout)
        self.assertFalse((self.dir / "builds").exists())

    def test_a_commit_that_is_not_a_full_sha_builds_nothing(self):
        run = self.run_check(CE_HASH="abc123")
        self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
        self.assertIn("could not resolve capsule-evidence's main (git ls-remote)", run.stdout)
        self.assertFalse((self.dir / "builds").exists())
        self.assertNotIn("capsulectl", (self.dir / "go.log").read_text() if (self.dir / "go.log").exists() else "")


class ParallelVerify(unittest.TestCase):
    """parallel_verify of fresh_env.sh and fresh_env_outcomes.sh (evidencebook#2073): the capsule verification that took one
    process pair per capsule in series runs VERIFY_JOBS at a time, and a failure is still named by its capsule."""

    SCRIPTS = ["fresh_env.sh", "fresh_env_outcomes.sh"]

    def function(self, script):
        text = (ROOT / "judge" / "tests" / script).read_text()
        m = re.search(r"(?ms)^parallel_verify\(\) \{.*?^\}\n", text)
        self.assertIsNotNone(m, f"{script} has no parallel_verify")
        return m.group(0), text

    def setUp(self):
        self.dir = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)
        ctl = self.dir / "ctl"
        # get writes the capsule id as the file; verify fails on a file holding BAD-*, get fails for UNREADABLE-*
        ctl.write_text("""#!/bin/bash
echo "$*" >>"$LOG"
case "$1" in
  get) id=$5; [[ "$id" != UNREADABLE-* ]] || exit 3; printf '%s' "$id" >"$8" ;;
  verify) [[ "$(cat "$5")" != BAD-* ]] || exit 4 ;;
esac
""")
        ctl.chmod(0o755)
        self.ctl = ctl
        self.log = self.dir / "log"

    def run_fn(self, script, mode, items):
        fn, _ = self.function(script)
        # Strict mode as the scripts run in; the item per line on stdin.
        code = f"set -euo pipefail\n{fn}\nparallel_verify {mode}\n"
        if mode == "file":  # verify takes the file as given: the items are files holding their own name
            items = [self.make_file(i) for i in items]
        return subprocess.run(["bash", "-c", code], input="\n".join(items) + "\n", capture_output=True, text=True,
                              env={**os.environ, "CTL": str(self.ctl), "work": str(self.dir), "LOG": str(self.log),
                                   "VERIFY_JOBS": "4"}, timeout=60)

    def make_file(self, name):
        f = self.dir / f"close-{name}"
        f.write_text(name)
        return str(f)

    def test_every_capsule_is_verified_once_with_one_id_each(self):
        for script in self.SCRIPTS:
            with self.subTest(script=script):
                self.log.write_text("")
                run = self.run_fn(script, "id", [f"id-{i}" for i in range(12)])
                self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
                self.assertEqual(run.stdout.split(), ["ok"] * 12)
                gets = [l for l in self.log.read_text().splitlines() if l.startswith("get ")]
                self.assertEqual(sorted(l.split()[4] for l in gets), sorted(f"id-{i}" for i in range(12)))
                self.assertTrue(all(len(l.split()) == 8 for l in gets), gets)  # one id per get
                # every get's output file is verified, once: repeated ids write distinct files
                outs = sorted(l.split()[7] for l in gets)
                verifies = sorted(l.split()[4] for l in self.log.read_text().splitlines() if l.startswith("verify "))
                self.assertEqual(outs, verifies)
                self.assertEqual(len(set(outs)), 12)

    def test_a_repeated_id_writes_distinct_files(self):
        for script in self.SCRIPTS:
            with self.subTest(script=script):
                self.log.write_text("")
                run = self.run_fn(script, "id", ["id-1", "id-1", "id-1"])
                self.assertEqual(run.stdout.split(), ["ok"] * 3, run.stdout + run.stderr)
                outs = [l.split()[7] for l in self.log.read_text().splitlines() if l.startswith("get ")]
                self.assertEqual(len(set(outs)), 3, outs)

    def test_a_path_with_a_space_or_a_quote_is_one_item(self):
        for script in self.SCRIPTS:
            with self.subTest(script=script):
                self.log.write_text("")
                run = self.run_fn(script, "file", ["a b", "it's", "plain"])
                self.assertEqual(run.stdout.split(), ["ok"] * 3, run.stdout + run.stderr)
                self.assertEqual(run.returncode, 0)

    def test_no_items_run_nothing(self):
        for script in self.SCRIPTS:
            with self.subTest(script=script):
                self.log.write_text("")
                fn, _ = self.function(script)
                run = subprocess.run(["bash", "-c", f"set -euo pipefail\n{fn}\nparallel_verify id </dev/null"], capture_output=True,
                                     text=True, env={**os.environ, "CTL": str(self.ctl), "work": str(self.dir), "LOG": str(self.log)})
                self.assertEqual((run.returncode, run.stdout, self.log.read_text()), (0, "", ""))

    def test_a_capsule_that_does_not_verify_is_named_and_fails_the_run(self):
        for script in self.SCRIPTS:
            with self.subTest(script=script):
                run = self.run_fn(script, "id", ["id-1", "BAD-2", "id-3", "id-4"])
                self.assertNotEqual(run.returncode, 0)
                self.assertIn("FAIL capsule BAD-2 does not verify", run.stdout)
                self.assertEqual(run.stdout.count("FAIL"), 1)

    def test_a_capsule_that_cannot_be_read_is_named(self):
        for script in self.SCRIPTS:
            with self.subTest(script=script):
                run = self.run_fn(script, "id", ["id-1", "UNREADABLE-9"])
                self.assertNotEqual(run.returncode, 0)
                self.assertIn("FAIL capsule UNREADABLE-9 cannot be read", run.stdout)

    def test_a_close_file_that_does_not_verify_is_named(self):
        for script in self.SCRIPTS:
            with self.subTest(script=script):
                run = self.run_fn(script, "file", ["a", "BAD-c", "d"])
                self.assertNotEqual(run.returncode, 0)
                self.assertIn("FAIL Close ", run.stdout)
                self.assertIn("close-BAD-c does not verify", run.stdout)

    def test_the_two_scripts_share_one_function_and_use_it_for_every_loop(self):
        fns = {script: self.function(script)[0] for script in self.SCRIPTS}
        self.assertEqual(len(set(fns.values())), 1)
        for script in self.SCRIPTS:
            text = self.function(script)[1]
            self.assertIn("parallel_verify id", text)
            self.assertIn("parallel_verify file", text)
            self.assertNotIn('--capsule-id "$id" --raw', text)  # no serial loop left


class PullRequestCoverage(unittest.TestCase):
    """What --light drops from skills.yml's two unit suites runs on every pull request, and what is
    end to end runs only on one that changes the deal's page (the changes job's deal_page)."""

    def test_tests_yml_runs_the_unit_suites_on_pull_requests(self):
        workflow = (ROOT / ".github" / "workflows" / "skills.yml").read_text()
        self.assertRegex(workflow, r"(?m)^  pull_request:\n")
        jobs = yaml.safe_load(workflow)["jobs"]
        for job in ("ard-demo", "tau2-live", "macos-bash3"):
            # the whole condition, however it is folded: a job that names the event may leave pull requests out
            self.assertNotIn("event_name", str(jobs[job].get("if", "")), job)
        # ard-demo's matrix: a pull request takes the first of its two lists, the local-witness jobs alone (one for each
        # end-to-end file, actionstate#3772); the hosted witness is only in the other.
        include = jobs["ard-demo"]["strategy"]["matrix"]["include"]
        chosen = re.fullmatch(r"\$\{\{ fromJSON\(\((.+)\) && '(\[.+?\])' \|\| '(\[.+?\])'\) \}\}", include)
        self.assertIsNotNone(chosen, include)
        self.assertEqual(chosen[1], "github.event_name == 'push' || github.event_name == 'pull_request'")
        on_pr, otherwise = json.loads(chosen[2]), json.loads(chosen[3])
        self.assertEqual({leg["witness"] for leg in on_pr}, {"local"})
        # `first` is the job that also runs the demo's other tests and the two-phase test
        self.assertEqual(sorted((leg["stories"], leg["e2e"]) for leg in on_pr),
                         [("b", "examples/ard/tests/test_e2e_b.py"), ("first", "examples/ard/tests/test_e2e.py")])
        self.assertEqual([leg for leg in otherwise if leg["witness"] == "local"], on_pr)
        self.assertEqual([leg["witness"] for leg in otherwise if leg not in on_pr], ["hosted"])
        steps = {s.split("\n", 1)[0]: s for s in workflow.split("\n      - name: ")[1:]}
        # each leg runs what its matrix entry names, and the hosted leg runs both files
        self.assertIn('pytest -v --durations=0 "${{ matrix.e2e }}"', steps["both deals end to end (the local witness)"])
        self.assertIn("pytest -v -rf examples/ard/tests/test_e2e.py examples/ard/tests/test_e2e_b.py ",
                      steps["both deals end to end (Action State's hosted witness)"])
        for name in ("the demo's tests", "unit tests"):
            self.assertNotIn("github.event_name", steps[name].split("run:", 1)[0], name)
        for name in ("the witness this job starts (local leg)", "both deals end to end (the local witness)",
                     "a scripted case, end to end", "the range report on the ended-window fixture"):
            self.assertIn("needs.changes.outputs.deal_page == 'true'", steps[name].split("run:", 1)[0], name)
        # tau2-live builds nothing a pull request then skips (#1072): only its own checkout and uv are unconditional.
        tau2 = yaml.safe_load(workflow)["jobs"]["tau2-live"]["steps"]
        self.assertEqual([s.get("uses", s.get("name")).split("@")[0] for s in tau2 if "if" not in s],
                         ["actions/checkout", "astral-sh/setup-uv", "unit tests"])
        self.assertEqual({s["if"] for s in tau2 if "if" in s}, {"needs.changes.outputs.deal_page == 'true'"})


class CIStillRunsIt(unittest.TestCase):
    """What the local check runs only with --full, CI still runs: skills.yml holds both end-to-end jobs, runs nightly,
    and runs on a push to main that changes either demo."""

    def test_tests_yml_runs_both_nightly_and_on_main(self):
        workflow = (ROOT / ".github" / "workflows" / "skills.yml").read_text()
        self.assertRegex(workflow, r"(?m)^  schedule:\n    - cron: ")
        self.assertRegex(workflow, r"(?m)^  push:\n    branches: \[main[],]")
        filters = re.findall(r'"([^"]+)"', re.search(r"^    paths: \[(.*)\]$", workflow, re.M).group(1))
        for job, path in (("ard-demo", "examples/**"), ("tau2-live", "examples/**")):
            self.assertRegex(workflow, rf"(?m)^  {job}:$")
            self.assertIn(path, filters)


if __name__ == "__main__":
    unittest.main()
