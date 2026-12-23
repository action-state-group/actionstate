"""Every compiled pack in packs/ is what a compiler writes from its pack-source.yaml, byte for byte (actionstate#2877).

The compiler is a command, so the Go compiler is held to the same bytes as the Python one:

    PACK_COMPILER="path/to/compiler" PACK_COMPILER_PACKS="inference-deals,everyday-rules" \\
        python3 -m unittest discover -s compiler/tests -p 'test_compiled_bytes.py'

PACK_COMPILER is run as `$PACK_COMPILER compile <source> --out <dir>` in a copy of the tree, with an absolute
<dir> inside the copy, so what it writes cites the committed paths. The committed bytes are read before it runs. Unset, it is the Python compiler.
PACK_COMPILER_PACKS limits the packs to the ones a compiler already claims; unset, every pack with a source.

With CAPSULE_ENGINE set (CI builds it from engine/go), the same tests also run the Go compiler,
`$CAPSULE_ENGINE pack`, over the packs it claims.

engine/go/pack/testdata/compile/refusals.json holds changes to the inference-deals source and the issues
`validate` reports for each: a compiler claiming that pack has `validate` too. The Go tests read the same file, so both compilers refuse with the same text.
"""
import json
import os
import pathlib
import shlex
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
REFUSALS = ROOT / "engine" / "go" / "pack" / "testdata" / "compile" / "refusals.json"
GO_PACKS = ["inference-deals"]
SOURCES = sorted(p.parent.name for p in (ROOT / "packs").glob("*/pack-source.yaml"))


def files(directory):
    return {p.relative_to(directory).as_posix(): p.read_bytes()
            for p in sorted(directory.rglob("*")) if p.is_file()}


class CompiledBytes(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.committed = {name: files(ROOT / "packs" / name / "compiled") for name in SOURCES}
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        cls.tree = pathlib.Path(tmp.name)
        # The compiler and what it imports, and every pack. A pack may cite files of another directory of these.
        for name in ("compiler", "judge", "packs", "vectors/skills", "wording"):
            shutil.copytree(ROOT / name, cls.tree / name, ignore=shutil.ignore_patterns("__pycache__"))

    def command(self):
        given = os.environ.get("PACK_COMPILER")
        return shlex.split(given) if given else [sys.executable, str(self.tree / "compiler" / "pack_compile.py")]

    def names(self):
        given = os.environ.get("PACK_COMPILER_PACKS")
        if not given:
            return SOURCES
        names = [n.strip() for n in given.split(",") if n.strip()]
        self.assertTrue(names, "PACK_COMPILER_PACKS names no pack")
        self.assertEqual([n for n in names if n not in SOURCES], [], "PACK_COMPILER_PACKS names no such pack")
        return names

    def test_each_refusal_is_reported_in_the_same_words(self):
        if "inference-deals" not in self.names():
            self.skipTest("the cases change inference-deals, which this compiler does not claim")
        source = (ROOT / "packs" / "inference-deals" / "pack-source.yaml").read_text()
        path = self.tree / "refused" / "pack-source.yaml"
        path.parent.mkdir(exist_ok=True)
        stub = self.tree / "refused" / "capsulectl"
        for case in json.loads(REFUSALS.read_text()):
            with self.subTest(case["name"]):
                text = case.get("source", source)
                for old, new in case["edits"]:
                    self.assertIn(old, text)
                    text = text.replace(old, new, 1)
                path.write_text(text + case.get("append", ""))
                env, binary = dict(os.environ), None
                if "stub" in case:
                    binary = "/nonexistent/capsulectl"
                    if case["stub"] is not None:
                        stub.write_text(f"#!/bin/sh\n{case['stub']}\n")
                        stub.chmod(0o755)
                        binary = str(stub)
                    env["CAPSULECTL"] = binary
                run = subprocess.run(self.command() + ["validate", str(path)], cwd=self.tree, env=env,
                                     capture_output=True, text=True, timeout=300)
                self.assertEqual(run.returncode, 1, run.stdout + run.stderr)
                issues = json.loads(run.stdout)["issues"]
                if binary:
                    issues = [i.replace(binary, "{capsulectl}") for i in issues]
                if case.get("prefix"):
                    issues = [i.split(" (")[0] for i in issues]
                self.assertEqual(issues, case["issues"])

    def test_the_packs_with_a_source_are_found(self):
        self.assertIn("everyday-rules", SOURCES)
        self.assertIn("inference-deals", SOURCES)

    def test_each_pack_compiles_to_the_committed_bytes(self):
        for name in self.names():
            with self.subTest(name):
                compiled = self.tree / "packs" / name / "compiled"
                shutil.rmtree(compiled)
                run = subprocess.run(
                    self.command() + ["compile", f"packs/{name}/pack-source.yaml", "--out", str(compiled)],
                    cwd=self.tree, capture_output=True, text=True, timeout=300)
                self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
                want, got = self.committed[name], files(compiled)
                self.assertEqual(sorted(got), sorted(want))
                self.assertEqual([f for f in want if got[f] != want[f]], [])


@unittest.skipUnless(os.environ.get("CAPSULE_ENGINE"), "CAPSULE_ENGINE names no capsule-engine built from engine/go")
class GoCompiledBytes(CompiledBytes):
    def command(self):
        return [os.environ["CAPSULE_ENGINE"], "pack"]

    def names(self):
        return GO_PACKS


if __name__ == "__main__":
    unittest.main()
