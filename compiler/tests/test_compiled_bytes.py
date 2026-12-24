"""Every compiled pack in packs/ is what a compiler writes from its pack-source.yaml, byte for byte (actionstate#2877).

The compiler is a command. After-the-fact packs are compiled by the Go compiler, the others by the Python one:

    PACK_COMPILER="path/to/compiler" PACK_COMPILER_PACKS="inference-deals,everyday-rules" \\
        python3 -m unittest discover -s compiler/tests -p 'test_compiled_bytes.py'

PACK_COMPILER is run as `$PACK_COMPILER compile <source> --out <dir>` in a copy of the tree, with an absolute
<dir> inside the copy, so what it writes cites the committed paths. The committed bytes are read before it runs. Unset, it is the Python compiler, over the packs that are not after the fact.
PACK_COMPILER_PACKS limits the packs to the ones a compiler already claims; unset, every pack with a source.

With CAPSULE_ENGINE set (CI builds it from engine/go), the same tests also run the Go compiler,
`$CAPSULE_ENGINE pack`, over the after-the-fact packs.

engine/go/pack/testdata/compile/refusals.json holds changes to a pack source (inference-deals when a case names no pack) and the issues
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

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
REFUSALS = ROOT / "engine" / "go" / "pack" / "testdata" / "compile" / "refusals.json"
# Every after_the_fact pack: what `capsule-engine pack` compiles.
GO_PACKS = ["airline-support-outcomes", "buzz-moderation-rules", "claims-outcomes", "eu-ai-act-obligations",
            "everyday-rules", "inference-deals",
            "uk-fca-handbook-obligations"]
# The chart views compiler/chart_views.py declares, as the Go compiler embeds them.
CHART_VIEWS = ROOT / "engine" / "go" / "pack" / "chart_views.json"
SOURCES = sorted(p.parent.name for p in (ROOT / "packs").glob("*/pack-source.yaml"))


def files(directory):
    return {p.relative_to(directory).as_posix(): p.read_bytes()
            for p in sorted(directory.rglob("*")) if p.is_file()}


def go_files(source, out_rel):
    """{name: bytes} of what `$CAPSULE_ENGINE pack compile` writes for `source`, a loaded after-the-fact pack source.
    A refusal is a ValueError with its issues; with no CAPSULE_ENGINE the calling test is skipped."""
    engine = os.environ.get("CAPSULE_ENGINE")
    if not engine:
        raise unittest.SkipTest("CAPSULE_ENGINE names no capsule-engine built from engine/go")
    with tempfile.TemporaryDirectory() as tmp:
        work = pathlib.Path(tmp).resolve()
        path = work / "pack-source.yaml"
        path.write_text(yaml.safe_dump(source, sort_keys=False, allow_unicode=True, width=10**6))
        run = subprocess.run([os.path.abspath(engine), "pack", "compile", str(path), "--out", str(work / out_rel)],
                             cwd=work, capture_output=True, text=True, timeout=300)
        if run.returncode != 0:
            raise ValueError("; ".join(json.loads(run.stdout)["issues"]) if run.stdout else run.stderr)
        return files(work / out_rel)


def compile_pack(source, out_rel):
    """(compiled, axes, judge prompt, presentation); the last three are None for a deterministic pack."""
    made = go_files(source, out_rel)
    if "axes.json" not in made:
        return json.loads(made["compiled.json"]), None, None, None
    return (json.loads(made["compiled.json"]), json.loads(made["axes.json"]), made["judge-prompt.md"].decode(),
            json.loads(made["presentation.json"]))


def build_compiled_json(source, out_rel):
    return compile_pack(source, out_rel)[0]


def build_axes_json(source):
    return compile_pack(source, "out/compiled")[1]


def build_wording_pack(source, contract_ref):
    """The wording pack the compiler writes, citing `contract_ref`."""
    words = json.loads(go_files(source, "out/compiled")["wording.en.json"])
    words["entries"]["report.contract_ref"] = contract_ref
    return words


def write_pack(source, out_dir, out_rel):
    made = go_files(source, out_rel)
    out_dir.mkdir(parents=True, exist_ok=True)
    for name, data in made.items():
        (out_dir / name).write_bytes(data)
    return json.loads(made["compiled.json"])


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
            return [n for n in SOURCES if n not in GO_PACKS]
        names = [n.strip() for n in given.split(",") if n.strip()]
        self.assertTrue(names, "PACK_COMPILER_PACKS names no pack")
        self.assertEqual([n for n in names if n not in SOURCES], [], "PACK_COMPILER_PACKS names no such pack")
        return names

    def refused(self):
        """The packs whose refusals this compiler reports: the Python one still validates every source."""
        return SOURCES if not os.environ.get("PACK_COMPILER") else self.names()

    def test_each_refusal_is_reported_in_the_same_words(self):
        path = self.tree / "refused" / "pack-source.yaml"
        path.parent.mkdir(exist_ok=True)
        stub = self.tree / "refused" / "capsulectl"
        for case in json.loads(REFUSALS.read_text()):
            pack = case.get("pack", "inference-deals")
            if pack not in self.refused():
                continue
            with self.subTest(case["name"]):
                text = case.get("source", (ROOT / "packs" / pack / "pack-source.yaml").read_text())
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
                self.assertEqual(issues, case["issues"])

    def test_the_packs_with_a_source_are_found(self):
        after_the_fact = [n for n in SOURCES
                          if "\n  kind: after_the_fact\n" in (ROOT / "packs" / n / "pack-source.yaml").read_text()]
        self.assertEqual(after_the_fact, GO_PACKS)

    def test_the_go_compiler_has_the_declared_chart_views(self):
        sys.path.insert(0, str(ROOT / "compiler"))
        import chart_views
        declared = {pack: {"charts": chart_views.build_block(pack)["charts"], "wording": chart_views.declared_wording(pack)}
                    for pack in chart_views.PACK_VIEWS}
        self.assertEqual(CHART_VIEWS.read_text(), json.dumps(declared, indent=2) + "\n",
                         f"write json.dumps(declared, indent=2) and a newline to {CHART_VIEWS}")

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

    def refused(self):
        return GO_PACKS

    def test_a_capsulectl_that_cannot_be_started_is_said_in_the_same_words(self):
        bin_dir = self.tree / "unrunnable"
        bin_dir.mkdir(exist_ok=True)
        (bin_dir / "capsulectl").write_text("#!/bin/sh\n")
        (bin_dir / "capsulectl").chmod(0o644)
        env = {k: v for k, v in os.environ.items() if k != "CAPSULECTL"}
        python = [sys.executable, str(self.tree / "compiler" / "pack_compile.py")]
        for pack in GO_PACKS:
            for path in (str(bin_dir), str(self.tree / "no-such-directory")):
                with self.subTest(pack=pack, path=path):
                    said = [subprocess.run(c + ["validate", f"packs/{pack}/pack-source.yaml"], cwd=self.tree,
                                           env={**env, "PATH": path}, capture_output=True, text=True, timeout=300)
                            for c in (python, [os.path.abspath(os.environ["CAPSULE_ENGINE"]), "pack"])]
                    self.assertEqual([r.returncode for r in said], [1, 1], said[0].stderr + said[1].stderr)
                    self.assertEqual(said[1].stdout, said[0].stdout)


if __name__ == "__main__":
    unittest.main()
