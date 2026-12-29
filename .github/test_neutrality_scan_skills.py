#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""Tests for the neutrality scanner and for the steps of neutrality-skills.yml.

Every term here is made up; none is from the real list. The workflow tests take
the decision step's and the scan step's ``run`` scripts out of
.github/workflows/neutrality-skills.yml and run them with bash, so they test the file
CI runs, not a copy of it.

Run: python .github/test_neutrality_scan_skills.py   (needs PyYAML and git)
"""
from __future__ import annotations

import contextlib
import importlib.util
import io
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import yaml

HERE = Path(__file__).resolve().parent
WORKFLOW = HERE / "workflows" / "neutrality-skills.yml"
SCANNER = HERE / "neutrality_scan_skills.py"

_spec = importlib.util.spec_from_file_location("neutrality_scan", SCANNER)
ns = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ns)

TERM = "zzplaceholderterm"
TERMS_JSON = json.dumps({"substring": [TERM]})
REPO = "action-state-group/evidencebook-skills"


def _git_track_all(root: Path) -> None:
    """Make every file under *root* a tracked file, as a checkout has them.
    Staging is enough for `git ls-files`; no commit, so no signing or hook
    setting of the person running the tests applies."""
    subprocess.run(["git", "-C", str(root), "init", "-q"], check=True)
    subprocess.run(["git", "-C", str(root), "add", "-A"], check=True)


@contextlib.contextmanager
def _env(**values: str | None):
    saved = {k: os.environ.get(k) for k in values}
    try:
        for k, v in values.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v
        yield
    finally:
        for k, v in saved.items():
            if v is None:
                os.environ.pop(k, None)
            else:
                os.environ[k] = v


def _run_main(root: Path, reveal: str | None,
              github_actions: str | None = None) -> tuple[int, str, str]:
    """Run the scanner in process. ``GITHUB_ACTIONS`` is cleared unless given,
    and restored after, so a run under CI tests the same opt-in as a local one."""
    out, err = io.StringIO(), io.StringIO()
    with _env(NEUTRALITY_TERMS=TERMS_JSON, NEUTRALITY_REVEAL=reveal,
              GITHUB_ACTIONS=github_actions):
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = ns.main([str(root)])
    return rc, out.getvalue(), err.getvalue()


class ScannerOutput(unittest.TestCase):
    def test_hit_gives_exit_1_and_the_fixed_verdict_only(self):
        outputs = []
        for name, body in (("a.md", f"clean\n{TERM} here\n"),
                           ("other-name.txt", f"{TERM}\n{TERM} and {TERM}\n")):
            with tempfile.TemporaryDirectory() as td:
                (Path(td) / name).write_text(body, encoding="utf-8")
                rc, out, err = _run_main(Path(td), reveal=None)
            self.assertEqual(rc, 1)
            self.assertEqual(out, ns.WITHHELD_VERDICT + "\n")
            self.assertEqual(err, "")
            self.assertNotIn(TERM, out.lower())
            self.assertNotIn(name, out)
            outputs.append(out)
        # Nothing in the verdict varies with the input.
        self.assertEqual(outputs[0], outputs[1])

    def test_false_reveal_redacts(self):
        for value in ("false", "0", "no", ""):
            with tempfile.TemporaryDirectory() as td:
                (Path(td) / "a.md").write_text(f"{TERM}\n", encoding="utf-8")
                rc, out, _ = _run_main(Path(td), reveal=value)
            self.assertEqual((rc, out), (1, ns.WITHHELD_VERDICT + "\n"), value)

    def test_local_reveal_shows_the_detail(self):
        with tempfile.TemporaryDirectory() as td:
            (Path(td) / "a.md").write_text(f"clean\n{TERM} here\n", encoding="utf-8")
            rc, out, _ = _run_main(Path(td), reveal="1")
        self.assertEqual(rc, 1)
        self.assertIn(f"a.md:2: '{TERM}'", out)

    def test_actions_refuses_the_reveal_opt_in(self):
        for reveal in ("1", "true", "yes", "on"):
            for actions in ("true", "TRUE"):
                with tempfile.TemporaryDirectory() as td:
                    (Path(td) / "a.md").write_text(f"clean\n{TERM} here\n", encoding="utf-8")
                    rc, out, err = _run_main(Path(td), reveal=reveal, github_actions=actions)
                self.assertEqual((rc, out, err), (1, ns.WITHHELD_VERDICT + "\n", ""),
                                 (reveal, actions))

    def test_self_test_restores_the_callers_environment(self):
        # Both variables set beforehand, then both absent: the self-test sets
        # and clears them itself and must leave each as it found it.
        for before in ({"NEUTRALITY_REVEAL": "on", "GITHUB_ACTIONS": "true"},
                       {"NEUTRALITY_REVEAL": None, "GITHUB_ACTIONS": None}):
            with _env(**before):
                with contextlib.redirect_stdout(io.StringIO()):
                    ns._run_self_tests()
                after = {k: os.environ.get(k) for k in before}
            self.assertEqual(after, before)

    def test_actions_false_keeps_the_local_opt_in(self):
        with tempfile.TemporaryDirectory() as td:
            (Path(td) / "a.md").write_text(f"{TERM}\n", encoding="utf-8")
            rc, out, _ = _run_main(Path(td), reveal="1", github_actions="false")
        self.assertEqual(rc, 1)
        self.assertIn(f"a.md:1: '{TERM}'", out)

    def test_clean_tree_passes(self):
        with tempfile.TemporaryDirectory() as td:
            (Path(td) / "a.md").write_text("nothing reserved\n", encoding="utf-8")
            rc, out, _ = _run_main(Path(td), reveal=None)
        self.assertEqual((rc, out), (0, "OK: no reserved vocabulary found.\n"))

    def test_missing_term_list_exits_2(self):
        with tempfile.TemporaryDirectory() as td, _env(NEUTRALITY_TERMS=None):
            with contextlib.redirect_stderr(io.StringIO()):
                with self.assertRaises(SystemExit) as cm:
                    ns.main([td])
        self.assertEqual(cm.exception.code, 2)

    def test_mis_shaped_term_list_exits_2(self):
        bad = [
            "not json",
            json.dumps([TERM]),
            json.dumps(json.dumps({"substring": [TERM]})),
            json.dumps({"substring": TERM}),
            json.dumps({"substring": [TERM, 7]}),
            json.dumps({"substring": [""]}),
            json.dumps({"word": {TERM: 1}}),
            json.dumps({"substring": [TERM], "allow_phrases": {TERM: "x"}}),
            json.dumps({"allow_phrases": ["x"]}),
        ]
        for raw in bad:
            with tempfile.TemporaryDirectory() as td, _env(NEUTRALITY_TERMS=raw):
                (Path(td) / "a.md").write_text(f"{TERM}\n", encoding="utf-8")
                err = io.StringIO()
                with contextlib.redirect_stderr(err), self.assertRaises(SystemExit) as cm:
                    ns.main([td])
            self.assertEqual(cm.exception.code, 2, raw)
            self.assertNotIn(TERM, err.getvalue(), raw)

    def test_allow_phrase_span(self):
        pattern = re.compile(TERM)
        allow = (f"the {TERM} phrase",)
        self.assertEqual(ns._line_offenders(f"{TERM} and the {TERM} phrase", pattern, allow), [TERM])
        self.assertEqual(ns._line_offenders(f"see the {TERM} phrase", pattern, allow), [])

    def test_allow_phrase_spans_survive_case_folding_and_overlap(self):
        # Cases of capsule-engine's scanner tests (evidencebook#1290): U+0130 lowers to two
        # characters, which shifted the offsets of a lowered copy of the line.
        pattern = re.compile(TERM, re.IGNORECASE)
        prefix = "\u0130" * 7
        allow = (f"ok {TERM}",)
        # The approved phrase alone, after the prefix, is exempt (a lowered copy flagged it).
        self.assertEqual(ns._line_offenders(f"{prefix} ok {TERM}", pattern, allow), [])
        # An unapproved second occurrence still fails.
        self.assertEqual(ns._line_offenders(f"{prefix} ok {TERM} {TERM}", pattern, allow), [TERM])
        # One phrase that overlaps itself exempts all three occurrences of its word.
        allow = (f"{TERM} {TERM}",)
        self.assertEqual(ns._line_offenders(f"{TERM} {TERM} {TERM}", pattern, allow), [])
        # An approved phrase that itself holds U+0130 matches its own text.
        allow = (f"approved \u0130stanbul {TERM}",)
        self.assertEqual(ns._line_offenders(f"approved \u0130stanbul {TERM}", pattern, allow), [])

    def test_rust_and_shell_files_are_scanned(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            (root / "c.rs").write_text(f"// {TERM}\n", encoding="utf-8")
            (root / "d.sh").write_text(f"# {TERM}\n", encoding="utf-8")
            _git_track_all(root)
            found = ns.scan(root, re.compile(TERM), (), reveal=True)
            self.assertEqual(sorted(o.rsplit(":", 2)[0] for o in found), ["c.rs", "d.sh"])


@unittest.skipUnless(hasattr(os, "symlink"), "needs symlinks")
class ScannerReading(unittest.TestCase):
    def setUp(self):
        self.td = tempfile.TemporaryDirectory()
        base = Path(self.td.name)
        outside = base / "outside"
        (outside / "sub").mkdir(parents=True)
        (outside / "secret.md").write_text(f"{TERM}\n", encoding="utf-8")
        (outside / "sub" / "deep.md").write_text(f"{TERM}\n", encoding="utf-8")
        self.root = base / "root"
        (self.root / "inner").mkdir(parents=True)
        (self.root / "clean.md").write_text("clean\n", encoding="utf-8")
        (self.root / "inner" / "real.md").write_text("inside\n", encoding="utf-8")
        os.symlink(outside / "secret.md", self.root / "link.md")
        os.symlink(outside, self.root / "linked-dir")
        os.symlink(self.root / "inner", self.root / "inner-link")
        self.pattern = re.compile(TERM)

    def tearDown(self):
        self.td.cleanup()

    def test_links_are_never_followed(self):
        r = self.root
        self.assertIsNone(ns._read_regular_file(r, r / "link.md"))
        self.assertIsNone(ns._read_regular_file(r, r / "linked-dir" / "secret.md"))
        self.assertIsNone(ns._read_regular_file(r, r / "linked-dir" / "sub" / "deep.md"))
        self.assertIsNone(ns._read_regular_file(r, r / "inner-link" / "real.md"))
        self.assertEqual(ns._read_regular_file(r, r / "inner" / "real.md"), "inside\n")
        self.assertEqual(ns._read_regular_file(r, r / "clean.md"), "clean\n")

    def test_a_linked_root_is_refused(self):
        os.symlink(self.root.parent / "outside", self.root.parent / "linked-root")
        with _env(NEUTRALITY_TERMS=TERMS_JSON, NEUTRALITY_REVEAL="1", GITHUB_ACTIONS=None):
            out, err = io.StringIO(), io.StringIO()
            with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                rc = ns.main([str(self.root.parent / "linked-root")])
        self.assertEqual(rc, 2)
        self.assertNotIn(TERM, out.getvalue() + err.getvalue())

    def test_plain_tree_scan_reads_no_link(self):
        self.assertEqual(ns.scan(self.root, self.pattern, (), reveal=True), [])

    def test_git_tracked_link_is_not_followed(self):
        _git_track_all(self.root)
        tracked = subprocess.run(["git", "-C", str(self.root), "ls-files"],
                                 capture_output=True, text=True, check=True).stdout
        self.assertIn("link.md", tracked)
        self.assertEqual(ns.scan(self.root, self.pattern, (), reveal=True), [])


class ScannerNames(unittest.TestCase):
    def test_names_git_would_quote_are_scanned(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            names = ["café.md", "a\nb.md", 'q"x.md', "tab\there.md"]
            for name in names:
                (root / name).write_text(f"{TERM}\n", encoding="utf-8")
            _git_track_all(root)
            quoted = subprocess.run(["git", "-c", "core.quotePath=true", "-C", td, "ls-files"],
                                    capture_output=True, text=True, check=True).stdout
            # The default listing quotes at least the non-ASCII name: the case -z fixes.
            self.assertIn('"caf', quoted)
            found = ns.scan(root, re.compile(TERM), (), reveal=True)
            flagged = {o.rsplit(":", 2)[0] for o in found}
            self.assertEqual(sorted(flagged), sorted(names))


def _workflow() -> dict:
    return yaml.safe_load(WORKFLOW.read_text(encoding="utf-8"))


def _steps() -> list[dict]:
    return _workflow()["jobs"]["neutrality"]["steps"]


def _step(prefix: str) -> dict:
    matches = [s for s in _steps() if s.get("name", "").startswith(prefix)]
    assert len(matches) == 1, prefix
    return matches[0]


DECIDE = "Decide whether this run may receive the term list"
SCAN = "Reserved-vocabulary neutrality scan"


class WorkflowShape(unittest.TestCase):
    def test_no_step_runs_the_pull_requests_own_scanner(self):
        # #1912: the scanner beside the term list is the base's. A missing one fails the job.
        for step in _steps():
            self.assertNotIn("cp pr/", step.get("run", ""), step.get("name"))
            self.assertNotIn("pr/.github", step.get("run", ""), step.get("name"))
        run = _step("The base carries the scanner")["run"]
        with tempfile.TemporaryDirectory() as td:
            proc = subprocess.run(["bash", "-c", run], cwd=td, capture_output=True, text=True)
            self.assertEqual(proc.returncode, 1)
            self.assertIn("::error::", proc.stdout)
            (Path(td) / ".github").mkdir()
            (Path(td) / ".github" / "neutrality_scan_skills.py").write_text("", encoding="utf-8")
            self.assertEqual(subprocess.run(["bash", "-c", run], cwd=td).returncode, 0)

    def test_name_triggers_and_job_id(self):
        wf = _workflow()
        self.assertEqual(wf["name"], "neutrality-skills")
        # PyYAML reads the bare key `on` as True.
        on = wf.get("on", wf.get(True))
        self.assertEqual(set(on), {"pull_request", "push", "workflow_dispatch"})
        self.assertEqual(on["push"], {"branches": ["main"]})
        self.assertIn("neutrality", wf["jobs"])
        self.assertEqual(wf["permissions"], {"contents": "read"})
        self.assertNotIn("pull_request_target", WORKFLOW.read_text(encoding="utf-8").split("\non:")[1])

    def test_the_decision_comes_first_and_sees_no_secret(self):
        steps = _steps()
        self.assertEqual(steps[0]["name"], DECIDE)
        self.assertNotIn("secrets.", json.dumps(steps[0]))
        self.assertNotIn("if", steps[0])

    def test_the_decision_reads_the_event_it_claims_to(self):
        self.assertEqual(_steps()[0]["env"], {
            "GH_TOKEN": "${{ github.token }}",
            "EVENT": "${{ github.event_name }}",
            "HEAD_REPO": "${{ github.event.pull_request.head.repo.full_name }}",
            "PR_AUTHOR": "${{ github.event.pull_request.user.login }}",
            "ACTOR": "${{ github.actor }}",
            "BASE_SHA": "${{ github.event.pull_request.base.sha }}",
            "HEAD_SHA": "${{ github.event.pull_request.head.sha }}",
        })

    def test_only_the_scan_step_has_the_secret(self):
        wf = _workflow()
        # No env a step could inherit, at the workflow or the job level.
        self.assertNotIn("env", wf)
        for body in wf["jobs"].values():
            self.assertNotIn("env", body)
        with_secret = [s.get("name") for s in _steps() if "secrets." in json.dumps(s)]
        self.assertEqual(with_secret, [_step(SCAN)["name"]])
        # The one reference in the whole file is the scan step's.
        text = WORKFLOW.read_text(encoding="utf-8")
        self.assertEqual(re.findall(r"secrets\.\w+", text), ["secrets.NEUTRALITY_TERMS"])
        # The scan is skipped only by the decision's own skip output (evidencebook#2220), never by anything else.
        self.assertEqual(_step(SCAN)["if"], "steps.decide.outputs.skip != 'true'")
        for job, body in _workflow()["jobs"].items():
            if job != "neutrality":
                self.assertNotIn("secrets.", json.dumps(body), job)

    def test_nothing_runs_past_a_failed_decision(self):
        # Every later step runs only on success (no `always()`, no
        # continue-on-error), so a failed decision ends the job red.
        wf = _workflow()
        self.assertNotIn("continue-on-error", json.dumps(wf))
        self.assertNotIn("if", wf["jobs"]["neutrality"])
        for s in _steps()[1:]:
            cond = s.get("if", "")
            for word in ("always()", "failure()", "cancelled()"):
                self.assertNotIn(word, cond, s.get("name"))

    def test_every_step_after_the_decision_honors_its_skip_output(self):
        # evidencebook#2220: a skipped Dependabot run must not reach a step that needs the term list.
        steps = _steps()
        self.assertEqual(steps[0]["id"], "decide")
        for s in steps[1:]:
            self.assertIn("steps.decide.outputs.skip != 'true'", s.get("if", ""), s.get("name", s.get("uses")))
        self.assertNotIn("secrets.", json.dumps(steps[0]))

    def test_scan_reads_the_head_tree_with_the_base_scanner(self):
        head = [s for s in _steps() if s.get("name", "").startswith("Checkout pull request head")][0]
        self.assertEqual(head["with"]["path"], "pr")
        self.assertNotIn("repository", head["with"])
        base = _step("Checkout base")
        self.assertNotIn("path", base["with"])
        scan = _step(SCAN)
        self.assertEqual(scan["env"]["SCAN_ROOT"], "${{ github.event_name == 'pull_request' && 'pr' || '.' }}")
        self.assertIn('python .github/neutrality_scan_skills.py "$SCAN_ROOT"', scan["run"])

    def test_scanner_tests_job_keeps_no_token(self):
        steps = _workflow()["jobs"]["scanner-tests"]["steps"]
        self.assertIs(steps[0]["with"]["persist-credentials"], False)

    def test_reveal_is_false_on_every_run(self):
        self.assertEqual(_step(SCAN)["env"]["NEUTRALITY_REVEAL"], "false")

    def test_scanner_comes_from_the_base_sha_and_files_from_the_head_sha(self):
        refs = {s["name"]: s.get("with", {}).get("ref") for s in _steps() if "checkout" in s.get("uses", "")}
        self.assertEqual(refs["Checkout base (trusted, provides the scanner)"],
                         "${{ github.event.pull_request.base.sha }}")
        self.assertEqual(refs["Checkout pull request head into ./pr (inert data, never executed)"],
                         "${{ github.event.pull_request.head.sha }}")
        for s in _steps():
            if "checkout" in s.get("uses", ""):
                self.assertIs(s["with"]["persist-credentials"], False)
                self.assertNotIn("github.sha", json.dumps(s))


def _bash(script: str, env: dict[str, str], cwd: Path | None = None) -> subprocess.CompletedProcess:
    base = {"PATH": os.environ["PATH"], "HOME": os.environ.get("HOME", "/tmp")}
    # The same `bash -e` GitHub uses for `shell: bash`.
    return subprocess.run(["bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", script],
                          env={**base, **env}, cwd=cwd, capture_output=True, text=True)


class DecisionStep(unittest.TestCase):
    script = _step(DECIDE)["run"]

    def decide(self, **kw: str) -> subprocess.CompletedProcess:
        env = {"GITHUB_REPOSITORY": REPO, "EVENT": "pull_request", "HEAD_REPO": REPO,
               "PR_AUTHOR": "a-person", "ACTOR": "a-person", "BASE_SHA": "b" * 40, "HEAD_SHA": "h" * 40}
        env.update(kw)
        return _bash(self.script, env)

    def assert_fails_closed(self, r: subprocess.CompletedProcess, words: str) -> None:
        self.assertEqual(r.returncode, 1, r.stdout + r.stderr)
        errors = [ln for ln in r.stdout.splitlines() if ln.startswith("::error::")]
        self.assertEqual(len(errors), 1, r.stdout)
        self.assertIn(words, errors[0])

    def test_same_repository_pull_request_by_a_person_proceeds(self):
        r = self.decide()
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertNotIn("::error::", r.stdout)

    def test_same_repository_pull_request_by_another_bot_proceeds(self):
        r = self.decide(PR_AUTHOR="github-actions[bot]", ACTOR="github-actions[bot]")
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)

    def test_push_and_manual_runs_proceed(self):
        for event in ("push", "workflow_dispatch"):
            r = self.decide(EVENT=event, HEAD_REPO="", PR_AUTHOR="", BASE_SHA="", HEAD_SHA="")
            self.assertEqual(r.returncode, 0, event)

    def test_fork_fails_closed(self):
        self.assert_fails_closed(self.decide(HEAD_REPO="someone/evidencebook-skills"), "fork")

    def test_deleted_fork_fails_closed(self):
        self.assert_fails_closed(self.decide(HEAD_REPO=""), "fork")

    def test_pull_request_authored_by_dependabot_fails_closed(self):
        # No stubbed file list here: the compare call fails (no gh, or no network).
        self.assert_fails_closed(self.decide(PR_AUTHOR="dependabot[bot]"), "Dependabot")

    def test_run_started_by_dependabot_fails_closed(self):
        # A person's push to a Dependabot branch keeps PR_AUTHOR; a person's
        # re-run of a Dependabot run keeps ACTOR. Either one is enough.
        self.assert_fails_closed(self.decide(ACTOR="dependabot[bot]"), "Dependabot")
        self.assert_fails_closed(self.decide(EVENT="push", HEAD_REPO="", PR_AUTHOR="",
                                             ACTOR="dependabot[bot]", BASE_SHA="", HEAD_SHA=""),
                                 "Dependabot")

    def test_missing_sha_fails_closed(self):
        self.assert_fails_closed(self.decide(BASE_SHA=""), "SHA")
        self.assert_fails_closed(self.decide(HEAD_SHA=""), "SHA")


    # evidencebook#2220: a Dependabot run passes only for modified go.mod, go.sum or Cargo.lock.
    def dependabot(self, files: object, gh_ok: bool = True, **kw: str) -> tuple[subprocess.CompletedProcess, str, str]:
        """Run the decision step as Dependabot with a stubbed `gh api` compare answer.

        Returns the result, the text written to GITHUB_OUTPUT and the compare URL asked for."""
        with tempfile.TemporaryDirectory() as d:
            tmp = Path(d)
            (tmp / "answer.json").write_text(json.dumps({"files": files}), encoding="utf-8")
            gh = tmp / "gh"
            gh.write_text('#!/bin/sh\nprintf "%s" "$2" > "$STUB_DIR/asked"\n'
                          + ('cat "$STUB_DIR/answer.json"\n' if gh_ok else "exit 1\n"), encoding="utf-8")
            gh.chmod(0o755)
            out = tmp / "output"
            out.write_text("", encoding="utf-8")
            env = {"GITHUB_REPOSITORY": REPO, "EVENT": "pull_request", "HEAD_REPO": REPO,
                   "PR_AUTHOR": "dependabot[bot]", "ACTOR": "dependabot[bot]",
                   "BASE_SHA": "b" * 40, "HEAD_SHA": "h" * 40, "GITHUB_OUTPUT": str(out),
                   "STUB_DIR": str(tmp), "PATH": f"{tmp}:{os.environ['PATH']}"}
            env.update(kw)
            r = _bash(self.script, env)
            asked = (tmp / "asked").read_text(encoding="utf-8") if (tmp / "asked").exists() else ""
            return r, out.read_text(encoding="utf-8"), asked

    def test_dependabot_manifest_only_change_skips_the_scan(self):
        files = [{"filename": "plugin/go/go.mod", "status": "modified"},
                 {"filename": "deal/go/go.sum", "status": "modified"},
                 {"filename": "rust/Cargo.lock", "status": "modified"}]
        r, out, asked = self.dependabot(files)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)
        self.assertEqual(out.strip(), "skip=true")
        # The list comes from the event's pinned commits, never from the pull request number.
        self.assertEqual(asked, f"repos/{REPO}/compare/{'b' * 40}...{'h' * 40}")

    def test_dependabot_change_to_anything_else_fails_closed(self):
        bad = {
            "toml": [{"filename": "rust/Cargo.toml", "status": "modified"}],
            "pyproject": [{"filename": "python/pyproject.toml", "status": "modified"}],
            "mixed": [{"filename": "go.mod", "status": "modified"}, {"filename": "README.md", "status": "modified"}],
            "added": [{"filename": "go.sum", "status": "added"}],
            "renamed": [{"filename": "go.sum", "status": "renamed", "previous_filename": "x.md"}],
            "removed": [{"filename": "go.sum", "status": "removed"}],
            "lookalike": [{"filename": "docs/go.mod.md", "status": "modified"}],
            "empty": [],
            "truncated": [{"filename": "go.sum", "status": "modified"}] * 300,
        }
        for name, files in bad.items():
            r, out, _ = self.dependabot(files)
            self.assertEqual(out, "", name)
            self.assert_fails_closed(r, "Dependabot")

    def test_dependabot_with_a_failed_compare_call_fails_closed(self):
        r, out, _ = self.dependabot([{"filename": "go.mod", "status": "modified"}], gh_ok=False)
        self.assertEqual(out, "")
        self.assert_fails_closed(r, "Dependabot")

    def test_dependabot_run_without_pinned_shas_or_on_push_fails_closed(self):
        files = [{"filename": "go.mod", "status": "modified"}]
        for kw in ({"BASE_SHA": ""}, {"HEAD_SHA": ""}, {"EVENT": "push", "BASE_SHA": "", "HEAD_SHA": ""}):
            r, out, _ = self.dependabot(files, **kw)
            self.assertEqual(out, "", kw)
            self.assert_fails_closed(r, "Dependabot")

    def test_dependabot_pull_request_from_a_fork_is_never_skipped(self):
        files = [{"filename": "go.mod", "status": "modified"}]
        for head in ("someone/fork", ""):
            r, out, _ = self.dependabot(files, HEAD_REPO=head)
            self.assertEqual(out, "", head)
            self.assert_fails_closed(r, "Dependabot")


#: The capture tests' own made-up term. It must not occur in the scanner source,
#: which the fixture's base tree tracks, so a scan of the wrong tree comes out clean.
CAPTURE_TERM = "qqcapturefixtureterm"
CAPTURE_TERMS_JSON = json.dumps({"substring": [CAPTURE_TERM]})


class CaptureLayer(unittest.TestCase):
    """The scan step's script prints only the fixed verdict, whatever the scanner prints."""

    script = _step(SCAN)["run"]

    def test_fixture_term_is_absent_from_the_scanner(self):
        self.assertNotIn(CAPTURE_TERM, SCANNER.read_text(encoding="utf-8"))

    def test_only_the_head_tree_holds_the_hit(self):
        source = SCANNER.read_text(encoding="utf-8")
        self.assertEqual(self.run_step(source, scan_root=".").returncode, 0)
        self.assertEqual(self.run_step(source, scan_root="pr").returncode, 1)

    def run_step(self, scanner_source: str, terms: str | None = CAPTURE_TERMS_JSON,
                 scan_root: str = "pr"):
        with tempfile.TemporaryDirectory() as td:
            ws = Path(td)
            (ws / ".github").mkdir()
            (ws / ".github" / "neutrality_scan_skills.py").write_text(scanner_source, encoding="utf-8")
            # Two checkouts as the job has them: the base tree at "." (clean,
            # holding the scanner) and the head tree in ./pr (the only hit).
            (ws / "README.md").write_text("clean base tree\n", encoding="utf-8")
            _git_track_all(ws)
            (ws / "pr").mkdir()
            (ws / "pr" / "doc.md").write_text(f"clean\n{CAPTURE_TERM} here\n", encoding="utf-8")
            _git_track_all(ws / "pr")
            (ws / "linked-pr").symlink_to(ws / "pr")
            # `python` as the runner has it after setup-python.
            bindir = ws / "bin"
            bindir.mkdir()
            (bindir / "python").symlink_to(sys.executable)
            env = {"SCAN_ROOT": scan_root, "NEUTRALITY_REVEAL": "false"}
            if terms is not None:
                env["NEUTRALITY_TERMS"] = terms
            r = subprocess.run(["bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", self.script],
                               env={"PATH": f"{bindir}:{os.environ['PATH']}", **env},
                               cwd=ws, capture_output=True, text=True)
        return r

    def assert_no_leak(self, r) -> None:
        self.assertNotIn(CAPTURE_TERM, (r.stdout + r.stderr).lower())
        self.assertNotIn("doc.md", r.stdout + r.stderr)

    def test_hit_with_this_scanner(self):
        r = self.run_step(SCANNER.read_text(encoding="utf-8"))
        self.assertEqual(r.returncode, 1)
        self.assertEqual(r.stderr, "")
        self.assertEqual(r.stdout.splitlines(), [
            "::error::neutrality: reserved vocabulary found, or the scanner stopped with an "
            "error. Details are withheld from this public log; run the scanner locally with "
            "the term list and NEUTRALITY_REVEAL=1 to see which.",
            "neutrality scanner exit code: 1",
        ])
        self.assert_no_leak(r)

    def test_hit_with_a_scanner_that_prints_every_term(self):
        # The scanner before #801 printed each hit on stdout; this stand-in does
        # that and more, on both streams.
        loud = (
            "import os, sys\n"
            "print('NEUTRALITY VIOLATION: pr/doc.md:2: ' + repr(os.environ['NEUTRALITY_TERMS']))\n"
            f"print({CAPTURE_TERM!r}, file=sys.stderr)\n"
            "raise SystemExit(1)\n"
        )
        r = self.run_step(loud)
        self.assertEqual(r.returncode, 1)
        self.assert_no_leak(r)
        self.assertEqual(len(r.stdout.splitlines()), 2)

    def test_missing_term_list(self):
        r = self.run_step(SCANNER.read_text(encoding="utf-8"), terms=None)
        self.assertEqual(r.returncode, 2)
        self.assertIn("the check cannot run: the term list is missing or invalid", r.stdout)
        self.assertIn("neutrality scanner exit code: 2", r.stdout)

    def test_a_scanner_crash_is_not_shown(self):
        crash = f"raise RuntimeError({CAPTURE_TERM!r})\n"
        r = self.run_step(crash)
        self.assertEqual(r.returncode, 1)
        self.assertIn("or the scanner stopped with an error", r.stdout)
        self.assert_no_leak(r)

    def test_unexpected_exit_code(self):
        r = self.run_step(f"print({CAPTURE_TERM!r})\nraise SystemExit(3)\n")
        self.assertEqual(r.returncode, 3)
        self.assertEqual(r.stdout.splitlines(), [
            "::error::neutrality: the scanner failed unexpectedly.",
            "neutrality scanner exit code: 3",
        ])
        self.assert_no_leak(r)

    def test_a_linked_scan_root(self):
        r = self.run_step(SCANNER.read_text(encoding="utf-8"), scan_root="linked-pr")
        self.assertEqual(r.returncode, 2)
        self.assertIn("or the scan root was refused", r.stdout)
        self.assert_no_leak(r)

    def test_mis_shaped_term_list(self):
        r = self.run_step(SCANNER.read_text(encoding="utf-8"), terms=json.dumps([CAPTURE_TERM]))
        self.assertEqual(r.returncode, 2)
        self.assertIn("the check cannot run: the term list is missing or invalid", r.stdout)
        self.assert_no_leak(r)

    def test_clean_tree_passes(self):
        r = self.run_step(SCANNER.read_text(encoding="utf-8"),
                          terms=json.dumps({"substring": ["zzanotherplaceholder"]}))
        self.assertEqual(r.returncode, 0, r.stdout)
        self.assertEqual(r.stdout.splitlines()[0], "neutrality: OK, no reserved vocabulary found.")


if __name__ == "__main__":
    if shutil.which("git") is None:
        raise SystemExit("these tests need git")
    unittest.main()
