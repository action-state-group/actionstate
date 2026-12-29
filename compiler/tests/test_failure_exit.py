#!/usr/bin/env python3
"""A failed `pack_compile.py validate` / `compile` or `check_catalog.py` prints one capsule-cli-result/v1 object on
stdout, with the exit status it had (actionstate#3181).

    python3 -m unittest discover -s compiler/tests -p 'test_failure_exit.py'
"""
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "compiler"))

import check_catalog  # noqa: E402

SOURCE = ROOT / "packs" / "airline-support-outcomes" / "pack-source.yaml"


def run(args, cwd=ROOT):
    return subprocess.run([sys.executable, *args], cwd=cwd, capture_output=True, text=True, timeout=300,
                          stdin=subprocess.DEVNULL)


class OneObject(unittest.TestCase):
    def one(self, proc, status, error_class):
        self.assertEqual(proc.returncode, status, proc.stdout + proc.stderr)
        got = json.loads(proc.stdout)  # one object and nothing else
        self.assertEqual((got["spec_version"], got["error_class"]), ("capsule-cli-result/v1", error_class))
        return got

    def test_pack_compile(self):
        compiler = str(ROOT / "compiler" / "pack_compile.py")
        with tempfile.TemporaryDirectory() as tmp:
            bad = pathlib.Path(tmp) / "bad.yaml"
            bad.write_text("a: [\n")
            wrong = pathlib.Path(tmp) / "wrong.yaml"
            wrong.write_text("scope: {kind: later}\n")
            for cmd in (["validate"], ["compile", "--out", "a/b"]):
                with self.subTest(cmd=cmd[0]):
                    proc = run([compiler, cmd[0], "no-such-pack.yaml", *cmd[1:]])
                    got = self.one(proc, 1, "invalid_input")
                    self.assertEqual((got["valid"], proc.stderr), (False, ""))  # no traceback (actionstate#1778)
                    self.assertIn("no-such-pack.yaml", got["issues"][0])
                    proc = run([compiler, cmd[0], str(bad), *cmd[1:]])
                    self.one(proc, 1, "invalid_input")
                    self.assertIn("yaml.", proc.stderr)
                    got = self.one(run([compiler, cmd[0], str(wrong), *cmd[1:]]), 1, "invalid_input")
                    self.assertEqual((got["valid"], len(got["issues"])), (False, 1))
                    self.assertEqual(run([compiler, cmd[0], str(wrong), *cmd[1:]]).stderr, "")
            self.one(run([compiler]), 2, "invalid_input")

    def test_pack_compile_says_refused_for_a_kind_it_no_longer_writes(self):
        got = self.one(run([str(ROOT / "compiler" / "pack_compile.py"), "compile", str(SOURCE), "--out", "a/b"]),
                       1, "refused")
        self.assertIn("capsulectl book pack compile", got["issues"][0])

    def test_a_dependency_that_will_not_import(self):
        for name in ("pack_compile.py", "check_catalog.py"):
            with self.subTest(name):
                script = str(ROOT / "compiler" / name)
                code = ("import runpy, sys; sys.modules['yaml'] = None; sys.path.insert(0, {d!r});"
                        "runpy.run_path({s!r}, run_name='__main__')").format(d=str(ROOT / "compiler"), s=script)
                proc = run(["-c", code])
                self.one(proc, 1, "operation_failed")
                self.assertIn("ModuleNotFoundError", proc.stderr)

    def test_a_refusal_the_catalog_check_quotes_keeps_its_words(self):
        with tempfile.TemporaryDirectory() as tmp:
            stub = pathlib.Path(tmp) / "engine"
            stub.write_text('#!/bin/sh\nprintf \'{\\n  "valid": false,\\n  "issues": [\\n    "no"\\n  ],\\n'
                            '  "spec_version": "capsule-cli-result/v1"\\n}\\n\'\nexit 1\n')
            stub.chmod(0o755)
            with mock.patch.dict(os.environ, {"CAPSULE_ENGINE": str(stub)}):
                _, problems = check_catalog.derive(names=["everyday-rules"])
        self.assertIn('does not compile: {\n  "valid": false,\n  "issues": [\n    "no"\n  ]\n}', "".join(problems))

    def test_check_catalog(self):
        script = str(ROOT / "compiler" / "check_catalog.py")
        self.one(run([script, "--no-such-flag"]), 2, "invalid_input")
        code = ("import pathlib, sys; sys.path.insert(0, {root!r}); import check_catalog, failure_exit;"
                "check_catalog.CATALOG = pathlib.Path(sys.argv[1]); check_catalog.derive = lambda: ([], []);"
                "sys.exit(failure_exit.run(check_catalog.main, []))").format(root=str(ROOT / "compiler"))
        with tempfile.TemporaryDirectory() as tmp:
            bad = pathlib.Path(tmp) / "bad.json"
            bad.write_text("{")
            stale = pathlib.Path(tmp) / "stale.json"
            stale.write_text('{"catalog": "x", "packs": []}')
            self.one(run(["-c", code, str(pathlib.Path(tmp) / "none.json")]), 1, "operation_failed")
            self.one(run(["-c", code, str(bad)]), 1, "invalid_input")
            self.one(run(["-c", code, str(stale)]), 1, "operation_failed")


if __name__ == "__main__":
    unittest.main()
