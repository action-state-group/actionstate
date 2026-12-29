"""Every compiled pack in packs/ is what a compiler writes from its pack-source.yaml, byte for byte (actionstate#2877).

The compiler is a command. After-the-fact, deal and admission packs are compiled by the Go compiler, the others by the Python one, which still
validates every source, so the two are held to the same refusals:

    PACK_COMPILER="path/to/compiler" PACK_COMPILER_PACKS="inference-deals,everyday-rules" \\
        python3 -m unittest discover -s compiler/tests -p 'test_compiled_bytes.py'

PACK_COMPILER is run as `$PACK_COMPILER compile <source> --out <dir>` in a copy of the tree, with an absolute
<dir> inside the copy, so what it writes cites the committed paths. The committed bytes are read before it runs. Unset, it is the Python compiler, over the packs it still writes.
PACK_COMPILER_PACKS limits the packs to the ones a compiler already claims; unset, every pack with a source.

With CAPSULE_ENGINE set (CI builds it from engine/go), the same tests also run the Go compiler,
`$CAPSULE_ENGINE pack`, over the after-the-fact, deal, admission and negotiation packs.

engine/go/pack/testdata/compile/refusals.json, refusals_deal.json and refusals_admission.json hold changes to a pack source (inference-deals when a case names no pack) and the issues
`validate` reports for each: a compiler claiming that pack has `validate` too. The Go tests read the same file, so both compilers refuse with the same text.
"""
import hashlib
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
DEAL_REFUSALS = REFUSALS.with_name("refusals_deal.json")
ADMISSION_REFUSALS = REFUSALS.with_name("refusals_admission.json")
# Every after_the_fact, deal and admission pack: what `capsule-engine pack` compiles.
AFTER_THE_FACT_PACKS = ["airline-support-outcomes", "buzz-moderation-rules", "claims-outcomes", "eu-ai-act-obligations",
                        "everyday-rules", "inference-deals",
                        "uk-fca-handbook-obligations"]
DEAL_PACKS = ["ard-demo-deal-terms", "coffee-beans-sale", "dispute-readiness", "sticker-sale"]
ADMISSION_PACKS = ["admission-baseline", "admission-business", "admission-muse-buyer", "admission-node-baseline", "admission-retail", "admission-seller",
                   "airline-support-admission", "ard-demo-buyer", "ard-demo-seller", "mesh-admission-base"]
# Compiled by the Go compiler only (actionstate#2167): no Python writer ever existed for them.
NEGOTIATION_PACKS = ["ard-demo-negotiation-sparrow", "ard-demo-negotiation-sparrow-hosted", "ard-demo-negotiation-tallbrook"]
GO_PACKS = sorted(AFTER_THE_FACT_PACKS + DEAL_PACKS + ADMISSION_PACKS + NEGOTIATION_PACKS)
# The chart views compiler/chart_views.py declares, as the Go compiler embeds them.
CHART_VIEWS = ROOT / "engine" / "go" / "pack" / "chart_views.json"
SOURCES = sorted(p.parent.name for p in (ROOT / "packs").glob("*/pack-source.yaml"))


def files(directory):
    return {p.relative_to(directory).as_posix(): p.read_bytes()
            for p in sorted(directory.rglob("*")) if p.is_file()}


def go_files(source, out_rel):
    """{name: bytes} of what `$CAPSULE_ENGINE pack compile` writes for `source`, a loaded pack source.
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
            # exit 1 prints the refusal's issues; exit 2's stdout is the failure object, so its reason is stderr's
            raise ValueError("; ".join(json.loads(run.stdout)["issues"]) if run.returncode == 1 else run.stderr)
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
        for name in ("compiler", "judge", "packs", "python/evidencebook", "vectors/skills", "wording"):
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
        for case in [c for f in (REFUSALS, DEAL_REFUSALS, ADMISSION_REFUSALS) for c in json.loads(f.read_text())]:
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
        self.assertEqual(after_the_fact, AFTER_THE_FACT_PACKS)
        self.assertEqual([n for n in SOURCES
                          if "\n  kind: deal\n" in (ROOT / "packs" / n / "pack-source.yaml").read_text()], DEAL_PACKS)
        self.assertEqual([n for n in SOURCES
                          if "\n  kind: admission\n" in (ROOT / "packs" / n / "pack-source.yaml").read_text()], ADMISSION_PACKS)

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
        for pack in AFTER_THE_FACT_PACKS:
            for path in (str(bin_dir), str(self.tree / "no-such-directory")):
                with self.subTest(pack=pack, path=path):
                    said = [subprocess.run(c + ["validate", f"packs/{pack}/pack-source.yaml"], cwd=self.tree,
                                           env={**env, "PATH": path}, capture_output=True, text=True, timeout=300)
                            for c in (python, [os.path.abspath(os.environ["CAPSULE_ENGINE"]), "pack"])]
                    self.assertEqual([r.returncode for r in said], [1, 1], said[0].stderr + said[1].stderr)
                    self.assertEqual(said[1].stdout, said[0].stdout)

    def test_what_no_pack_uses_compiles_as_python_did(self):
        """Forms no committed pack uses, held to the SHA-256 of what compiler/pack_compile.py wrote and printed for
        them (at c8d619039, before its after-the-fact writer was deleted, actionstate#2937)."""
        source = (ROOT / "packs" / "everyday-rules" / "pack-source.yaml").read_text()
        for old, new in (("  subject:", "  min_confidence: 0.5\n  reference_files: {policy: a/p.md, booking_db: a/b.json}\n  subject:"),
                         ("temperature: 0\n", "temperature: 0.00001\n    name: 'd\u00e9j\u00e0 \U0001d11e'\n"),
                         ("resolution_rule: >\n  ", "resolution_rule: >\n  \u00df "),
                         ("        text: >\n          ", "        text: >\n          \u0130 "),
                         ("\njudge_batch:", "\nsample_policy: {rate: 1.5, big: 10.0}\ndisclosure: {suppress: [a]}\njudge_batch:")):
            self.assertIn(old, source)
            source = source.replace(old, new, 1)
        path = self.tree / "variant" / "pack-source.yaml"
        path.parent.mkdir(exist_ok=True)
        path.write_text(source)
        run = subprocess.run(self.command() + ["compile", "variant/pack-source.yaml", "--out", "variant/compiled"],
                             cwd=self.tree, capture_output=True, text=True, timeout=300)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        got = {name: hashlib.sha256(data).hexdigest() for name, data in files(self.tree / "variant" / "compiled").items()}
        got["stdout"] = hashlib.sha256(run.stdout.encode()).hexdigest()
        self.assertEqual(got, {
            "stdout": "9c7e02b650bab0370711f78706f7b48d10612e80ead68ed1519a97e165f6fc0c",
            "axes.json": "7570d98cf8afb70dc1a1077610eda9a53209a9e1a8ceb7cdbc918a5c05c7df66",
            "compiled.json": "69416234ca7ab85b28b32431b0f5d01d8d0ed33dd8163520b189cc6394ebeda3",
            "judge-prompt.md": "d79ce083f2cbe3f56ce906b131aab84def487cacd72964f46be0a2b3b5e54421",
            "presentation.json": "44bf2b8115665c0209f3518757f15a6a5c2ef25bc0b8daf6907ab8ed7669676e",
            "wording.en.json": "eb6d439a181dd4241e623494190a7b180fc385d981cefaa9b1196adf313f839b",
            "wording.en.sha256": "9a66b036ac0bb5ce8f3b010d16e9272b524171ae6aa7caaa294f16ac57a20ba4",
        })

    def test_a_judged_deal_pack_compiles_as_python_did(self):
        """No committed deal pack has a judged row, a float or a non-ASCII word. Held to the SHA-256 of what
        compiler/deal_pack.py wrote for this one (at 47e162c29, before its writer was deleted, actionstate#3139)."""
        path = self.tree / "judged-deal" / "pack-source.yaml"
        path.parent.mkdir(exist_ok=True)
        shutil.copy(REFUSALS.with_name("deal_judged.yaml"), path)
        run = subprocess.run(self.command() + ["compile", "judged-deal/pack-source.yaml", "--out", "judged-deal/compiled"],
                             cwd=self.tree, capture_output=True, text=True, timeout=300)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        got = {name: hashlib.sha256(data).hexdigest() for name, data in files(self.tree / "judged-deal" / "compiled").items()}
        self.assertEqual(got, {
            "compiled.json": "e01ef58d7566c2015edaa498ad8039d2c41c1a56b0b0628a80022ca717e387ed",
            "contract.json": "aff74ea45da05900b16cf51b02e18f8a234827eb1fe376488c564b7fe1fdc402",
            "receipt-obligations.json": "d2162b0151b2925852d2ef2fbebe830481bde0d482ebda49423091319c868cae",
            "history-frame.json": "1b4824b2391cda35e4357c09c3ef09fb5b90d709135f63cfd533fcef893e8b53",
        })


if __name__ == "__main__":
    unittest.main()
