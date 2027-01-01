# SPDX-License-Identifier: Apache-2.0
"""skills.yml runs macos-bash3 on a pull request only when the diff touches what the job's tests read or start. The
pattern is the changes job's `bash3_re`; this test reads the job's own steps and tests and fails when a script one of
them starts, or one of the tests themselves, would not start the job."""

import ast
import os
import pathlib
import re
import subprocess
import tempfile
import textwrap
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
WORKFLOW = (ROOT / ".github" / "workflows" / "skills.yml").read_text()
TEST_DIRS = ("judge/tests", "compiler/tests", "examples/ard/tests")
SHELL_LINE = re.compile(rb"^#!.*[/ ](ba|da)?sh( |$)")


def quoted(name):
    found = re.search(rf"^ +{name}='(.*)'$", WORKFLOW, re.M)
    assert found, f"the changes job has no {name}"
    return re.compile(found.group(1))


def job_text():
    return re.search(r"^  macos-bash3:\n(.*?)^  [a-z0-9-]+:\n", WORKFLOW, re.M | re.S).group(1)


def tracked():
    out = subprocess.run(["git", "ls-files", "-z"], cwd=ROOT, capture_output=True, check=True).stdout
    return [p for p in out.decode().split("\0") if p]


def job_tests(files):
    """The test files the job's steps name, and the test modules those import."""
    text = job_text()
    names = set(re.findall(r"\b(test_[a-z0-9_]+)\b(?:\.py|\.[A-Z])", text))
    names |= {n for line in re.findall(r"unittest -v (.*)$", text, re.M) for n in line.split()}
    todo = [f for f in files if f.startswith(TEST_DIRS) and pathlib.PurePath(f).stem in names]
    seen = set()
    while todo:
        path = todo.pop()
        if path in seen:
            continue
        seen.add(path)
        for node in ast.walk(ast.parse((ROOT / path).read_text())):
            if isinstance(node, ast.Import):
                for alias in node.names:
                    todo += [f for f in files if f.startswith(TEST_DIRS) and f.endswith(f"/{alias.name}.py")
                             and alias.name.startswith("test_")]
    return names, seen


def bare_scripts(files, text):
    """The shell scripts without an extension, known by their first line, that ``text`` names."""
    found = set()
    for f in files:
        file = ROOT / f
        if "." not in file.name and file.is_file() and SHELL_LINE.search(file.read_bytes().split(b"\n", 1)[0]):
            if re.search(rf"(?<![A-Za-z0-9_.-]){re.escape(file.name)}(?![A-Za-z0-9_.-])", text):
                found.add(f)
    return found


class MacOSBash3Paths(unittest.TestCase):
    def setUp(self):
        self.files = tracked()
        self.paths = quoted("bash3_re")

    def covered(self, path):
        if self.paths.search(path):
            return True
        file = ROOT / path
        return file.is_file() and bool(SHELL_LINE.search(file.read_bytes().split(b"\n", 1)[0]))

    def test_every_test_the_job_runs_starts_it(self):
        names, tests = job_tests(self.files)
        self.assertEqual(names - {pathlib.PurePath(t).stem for t in tests}, set(), "a named test has no file")
        self.assertEqual([t for t in sorted(tests) if not self.paths.search(t)], [])

    def test_every_script_those_tests_name_starts_it(self):
        _, tests = job_tests(self.files)
        named = set()
        for test in tests:
            named |= set(re.findall(r"[A-Za-z0-9_.-]+\.(?:sh|bash)\b", (ROOT / test).read_text()))
        named |= set(re.findall(r"[A-Za-z0-9_.-]+\.(?:sh|bash)\b", job_text()))
        text = job_text() + "".join((ROOT / test).read_text() for test in tests)
        scripts = sorted({f for f in self.files if pathlib.PurePath(f).name in named} | bare_scripts(self.files, text))
        self.assertTrue({"judge/report.sh", "examples/ard/setup.sh", "examples/latest_release.sh"} <= set(scripts))
        self.assertEqual([f for f in scripts if not self.covered(f)], [])

    def test_what_the_job_runs_also_starts_the_workflows_jobs(self):
        """The job sits behind the changes job's `run`, which follows the push paths: a test or a script those tests
        name that no push path matches would never start it."""
        _, tests = job_tests(self.files)
        named = set()
        for test in tests:
            named |= set(re.findall(r"[A-Za-z0-9_.-]+\.(?:sh|bash)\b", (ROOT / test).read_text()))
        read = sorted(tests) + [f for f in self.files if pathlib.PurePath(f).name in named]
        text = "".join((ROOT / test).read_text() for test in tests)
        read += sorted(bare_scripts(self.files, text))
        run = subprocess.run(["bash", ".github/scripts/paths-changed.sh", ".github/workflows/skills.yml"], cwd=ROOT,
                             capture_output=True, text=True, check=True, input="")
        self.assertEqual(run.stdout.strip(), "false")
        for path in read:
            with self.subTest(path=path):
                one = subprocess.run(["bash", ".github/scripts/paths-changed.sh", ".github/workflows/skills.yml"],
                                     cwd=ROOT, capture_output=True, text=True, check=True, input=path + "\n")
                self.assertEqual(one.stdout.strip(), "true")

    def test_a_script_without_a_shell_name_is_read_by_its_first_line(self):
        shell = quoted("shell_re")
        for line in ("#!/bin/bash", "#!/usr/bin/env bash", "#!/bin/sh -e"):
            self.assertTrue(shell.search(line), line)
        for line in ("#!/usr/bin/env python3", "# a shell script", ""):
            self.assertFalse(shell.search(line), line)

    def test_the_job_waits_on_the_output_and_other_events_set_it(self):
        self.assertIn("needs.changes.outputs.bash3 == 'true'", job_text())
        self.assertIn('echo "bash3=true" >> "$GITHUB_OUTPUT"', WORKFLOW)

    def decide(self, before, after):
        """The changes job's own lines, run in a repository whose last commit turns `before` into `after`."""
        lines = re.search(r"^( +)bash3=true\n.*?^ +echo \"bash3=\$bash3\" >> \"\$GITHUB_OUTPUT\"\n", WORKFLOW, re.M | re.S)
        script = "set -e\n" + textwrap.dedent(lines.group(0))
        with tempfile.TemporaryDirectory() as tmp:
            repo = pathlib.Path(tmp)

            def git(*args):
                subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", *args], cwd=repo,
                               check=True, capture_output=True)

            git("init", "-q")
            for files in ({"base": "x\n", **before}, after):
                for name, text in files.items():
                    path = repo / name
                    if text is None:
                        path.unlink()
                    else:
                        path.parent.mkdir(parents=True, exist_ok=True)
                        path.write_text(text)
                git("add", "-A")
                git("commit", "-q", "--allow-empty", "-m", "c")
            out = repo / ".git" / "output"
            subprocess.run(["bash", "-c", script], cwd=repo, check=True, capture_output=True,
                           env={**os.environ, "RUNNER_TEMP": str(repo / ".git"), "GITHUB_OUTPUT": str(out)})
            return out.read_text().strip()

    def test_the_changes_job_decides(self):
        shell = "#!/usr/bin/env bash\necho hi\n"
        long_shell = shell + "# x\n" * 100_000
        for before, after, want in (
            ({}, {"docs/a.md": "a\n"}, "false"),
            ({}, {"judge/report.py": "a\n"}, "false"),
            ({}, {"judge/report.sh": "a\n"}, "true"),
            ({}, {"deal/go/go.mod": "module x\n"}, "true"),
            ({}, {"examples/ard/flow.py": "a\n"}, "true"),
            ({}, {"tools/run": shell}, "true"),
            ({}, {"tools/run": long_shell}, "true"),
            ({"tools/run": shell}, {"tools/run": None}, "true"),
            ({"tools/run": shell}, {"tools/run": "#!/usr/bin/env python3\n"}, "true"),
            ({"tools/a b": shell}, {"tools/a b": shell + "x\n"}, "true"),
        ):
            with self.subTest(after=list(after), want=want):
                self.assertEqual(self.decide(before, after), f"bash3={want}")

    def test_an_unreadable_diff_runs_the_job(self):
        """One commit, so there is no HEAD^1 to compare with."""
        lines = re.search(r"^( +)bash3=true\n.*?^ +echo \"bash3=\$bash3\" >> \"\$GITHUB_OUTPUT\"\n", WORKFLOW, re.M | re.S)
        with tempfile.TemporaryDirectory() as tmp:
            out = pathlib.Path(tmp) / "output"
            subprocess.run(["bash", "-c", "set -e\n" + textwrap.dedent(lines.group(0))], cwd=tmp, check=True,
                           capture_output=True, env={**os.environ, "RUNNER_TEMP": tmp, "GITHUB_OUTPUT": str(out),
                                                     "GIT_CEILING_DIRECTORIES": tmp})
            self.assertEqual(out.read_text().strip(), "bash3=true")


if __name__ == "__main__":
    unittest.main()
