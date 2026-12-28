"""packs/catalog.json (#709): every pack listed once, with the digest the pack itself gives.

The check is compiler/check_catalog.py; this runs it in the `unit` job (`python -m unittest discover`),
which is the CI job that fails a pull request whose catalog and packs disagree.
"""
import contextlib
import copy
import io
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
import check_catalog  # noqa: E402

CATALOG = json.loads((ROOT / "packs" / "catalog.json").read_text())
SUPPORTED = {"packs/inference-deals", "packs/sticker-sale", "packs/everyday-rules",
             "compiler/specs/agent-activity-starter.yaml",
             "packs/everyday"}  # asg/everyday: Steven's ruling "supported everyday"


class CatalogMatchesThePacks(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.facts, cls.problems = check_catalog.derive()

    def test_no_problem_deriving_and_none_checking(self):
        self.assertEqual(self.problems, [])
        self.assertEqual(check_catalog.check(CATALOG, self.facts, []), [])

    def test_the_command_exits_zero(self):
        self.assertEqual(check_catalog.main([]), 0)

    def test_an_error_that_regenerating_keeps_does_not_name_the_command(self):
        catalog = copy.deepcopy(CATALOG)
        catalog["packs"][0]["label"] = "stable"
        err = io.StringIO()
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "catalog.json"
            path.write_text(json.dumps(catalog))
            with mock.patch.object(check_catalog, "CATALOG", path), contextlib.redirect_stderr(err):
                self.assertEqual(check_catalog.main([]), 1)
        self.assertIn("label 'stable'", err.getvalue())
        self.assertNotIn("regenerate with", err.getvalue())

    def test_a_stale_catalog_names_the_command_that_regenerates_it(self):
        err = io.StringIO()
        with mock.patch.object(check_catalog, "derive", return_value=([], [])), contextlib.redirect_stderr(err):
            self.assertEqual(check_catalog.main([]), 1)
        self.assertIn("regenerate with `python3 compiler/check_catalog.py --write`", err.getvalue())

    def test_labels_are_the_readmes_supported_list_and_everything_else_is_an_example(self):
        for entry in CATALOG["packs"]:
            with self.subTest(entry["path"]):
                self.assertEqual(entry["label"], "supported" if entry["path"] in SUPPORTED else "example")

    def test_the_packs_the_issue_names_and_steven_has_not_supported_are_examples(self):
        by_path = {e["path"]: e for e in CATALOG["packs"]}
        for name in ("eu-ai-act-obligations", "airline-support-outcomes"):
            self.assertEqual(by_path[f"packs/{name}"]["label"], "example")

    def test_every_pack_directory_is_listed_once(self):
        listed = [e["path"] for e in CATALOG["packs"]]
        self.assertEqual(len(listed), len(set(listed)))
        for directory in (ROOT / "packs").iterdir():
            if directory.is_dir():
                self.assertIn(f"packs/{directory.name}", listed)

    def test_no_compiled_pack_is_left_under_demo(self):
        # A compiled pack is a compiled.json, a pack-definition.json or a compiler-written contract.json.
        left = [p.relative_to(ROOT).as_posix() for name in ("compiled.json", "pack-definition.json")
                for p in (ROOT / "examples").rglob(name) if "sample" not in p.parts and "node_modules" not in p.parts]
        self.assertEqual(left, [])


class AfterTheFactPacksAreCompiledByGo(unittest.TestCase):
    """actionstate#2877 and #3139: the Go compiler for after_the_fact, conduct, deal and admission sources."""

    def copied(self, tmp, name):
        root = pathlib.Path(tmp)
        shutil.copytree(ROOT / "packs" / name, root / "packs" / name)
        return root, root / "packs" / name

    def test_only_the_kinds_the_go_compiler_writes_go_to_it(self):
        sent = []
        real = check_catalog._go_compile

        def spy(source_path, work, out_rel):
            sent.append(out_rel.split("/")[1])
            return real(source_path, work, out_rel)

        with mock.patch.object(check_catalog, "_go_compile", spy), \
                mock.patch.object(check_catalog.pack_compile, "write_compiled",
                                  wraps=check_catalog.pack_compile.write_compiled) as python:
            _, problems = check_catalog.derive()
        self.assertEqual(problems, [])
        kinds = {e["path"].split("/")[1]: e["scope"] for e in CATALOG["packs"] if (e["source"] or "").endswith(
            "pack-source.yaml")}
        self.assertEqual(sorted(sent), sorted(n for n, k in kinds.items() if k in ("after_the_fact", "deal", "admission", "negotiation")))
        self.assertEqual(python.call_count, sum(k not in ("after_the_fact", "deal", "admission", "negotiation") for k in kinds.values()))

    def test_an_admission_source_the_go_compiler_refuses_is_reported(self):
        with tempfile.TemporaryDirectory() as tmp:
            root, pack = self.copied(tmp, "airline-support-admission")
            with (pack / "pack-source.yaml").open("a") as f:
                f.write("surprise: 1\n")
            facts, problems = check_catalog.derive(root, names=["airline-support-admission"])
        self.assertEqual((facts, len(problems)), ([], 1), problems)
        self.assertIn("pack-source.yaml does not compile", problems[0])
        self.assertIn("surprise", problems[0])

    def test_an_extra_file_is_reported_and_the_committed_tree_is_not_written(self):
        with tempfile.TemporaryDirectory() as tmp:
            root, pack = self.copied(tmp, "everyday-rules")
            (pack / "compiled" / "extra.txt").write_text("x")
            # A compiler writing into the committed directory would put this back.
            (pack / "compiled" / "judge-prompt.md").write_text("stale\n")
            before = {p.name: p.read_bytes() for p in (pack / "compiled").iterdir()}
            _, problems = check_catalog.derive(root, names=["everyday-rules"])
            self.assertEqual(len(problems), 2, problems)
            self.assertIn("the compiler writes", problems[0])
            self.assertIn("judge-prompt.md is not what", problems[1])
            self.assertEqual({p.name: p.read_bytes() for p in (pack / "compiled").iterdir()}, before)

    def test_a_failed_check_prints_the_failure_object(self):
        out = io.StringIO()
        with mock.patch.object(check_catalog, "derive", return_value=([], ["a pack is wrong"])), \
                contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(check_catalog.main([]), 1)
        printed = json.loads(out.getvalue())
        self.assertEqual((printed["valid"], printed["error_class"]), (False, "operation_failed"))
        self.assertIn("a pack is wrong", printed["issues"])

    def test_a_relative_capsulectl_is_still_found(self):
        ctl = shutil.which(os.environ.get("CAPSULECTL") or "capsulectl")
        self.assertIsNotNone(ctl, "set CAPSULECTL or put capsulectl on PATH")
        with mock.patch.dict(os.environ, {"CAPSULECTL": os.path.relpath(ctl)}):
            _, problems = check_catalog.derive(names=["everyday-rules"])
        self.assertEqual(problems, [])

    def test_a_command_that_writes_nothing_is_a_problem(self):
        with mock.patch.dict(os.environ, {"CAPSULE_ENGINE": shutil.which("true")}):
            _, problems = check_catalog.derive(names=["everyday-rules"])
        self.assertIn("wrote no compiled pack and summary", "".join(problems))

    def test_a_summary_without_a_digest_or_not_text_is_a_problem(self):
        with tempfile.TemporaryDirectory() as tmp:
            for body in ("""mkdir -p "$5"; echo '{"valid":true}'""", "printf '\\377'"):
                stub = pathlib.Path(tmp) / "engine"
                stub.write_text(f"#!/bin/sh\n{body}\n")
                stub.chmod(0o755)
                with self.subTest(body), mock.patch.dict(os.environ, {"CAPSULE_ENGINE": str(stub)}):
                    facts, problems = check_catalog.derive(names=["everyday-rules"])
                    self.assertIn("does not compile", "".join(problems))
                    self.assertNotIn("packs/everyday-rules", [f["path"] for f in facts])

    def test_a_refused_source_and_a_missing_command_are_problems(self):
        with tempfile.TemporaryDirectory() as tmp:
            root, pack = self.copied(tmp, "everyday-rules")
            source = pack / "pack-source.yaml"
            source.write_text(source.read_text() + "sample_policy: 1\n")
            _, problems = check_catalog.derive(root, names=["everyday-rules"])
            self.assertIn("sample_policy must be a mapping", "".join(problems))
            with mock.patch.dict(os.environ, {"CAPSULE_ENGINE": str(root / "none")}):
                _, problems = check_catalog.derive(root, names=["everyday-rules"])
            self.assertIn("set CAPSULE_ENGINE", "".join(problems))


class EverydayRulesRunsAfterTheFactOnly(unittest.TestCase):
    """actionstate#1842: a live flow never claims a judgment it did not make."""

    def test_a_live_scope_fails_the_check(self):
        facts, problems = check_catalog.derive()
        facts = [{**f, "scope": "live"} if f["path"] == "packs/everyday-rules" else f for f in facts]
        catalog = check_catalog.build(facts, CATALOG)
        found = check_catalog.check(catalog, facts, list(problems))
        self.assertEqual(found, ["packs/everyday-rules: scope is 'live', but its judged rows run after the fact only "
                                 "(actionstate#1842)"])

    def test_a_live_check_that_asks_for_it_is_refused(self):
        engine = os.environ.get("CAPSULE_ENGINE") or shutil.which("capsule-engine")
        self.assertIsNotNone(engine, "set CAPSULE_ENGINE to a capsule-engine built from engine/go")
        check_input = (ROOT / "engine/go/guard/external/testdata/ard-hold/input.json").read_bytes()
        pack = next(e for e in CATALOG["packs"] if e["path"] == "packs/everyday-rules")
        run = subprocess.run([engine, "guard", "check", "--pack", f"{pack['id']}/{pack['version']}"],
                             input=check_input, capture_output=True)
        self.assertEqual((run.returncode, json.loads(run.stdout)["error_class"]), (2, "invalid_input"))
        self.assertIn(b"no embedded pack has that id", run.stderr)


class CatalogChecksFail(unittest.TestCase):
    def facts(self):
        facts, problems = check_catalog.derive()
        self.assertEqual(problems, [])
        return facts

    def check(self, catalog):
        return check_catalog.check(catalog, self.facts(), [])

    def mutated(self, change):
        catalog = copy.deepcopy(CATALOG)
        change(catalog["packs"])
        return catalog

    def test_a_changed_digest(self):
        problems = self.check(self.mutated(lambda p: p[0].update(definition_digest="0" * 64)))
        self.assertTrue(any("definition_digest" in x for x in problems), problems)

    def test_a_wrong_version_or_scope(self):
        for field in ("version", "scope", "id"):
            with self.subTest(field):
                problems = self.check(self.mutated(lambda p: p[0].update({field: "wrong"})))
                self.assertTrue(any(field in x for x in problems), problems)

    def test_an_invalid_label(self):
        problems = self.check(self.mutated(lambda p: p[0].update(label="stable")))
        self.assertTrue(any("label" in x for x in problems), problems)

    def test_a_missing_entry_and_an_entry_for_no_pack(self):
        problems = self.check(self.mutated(lambda p: p.pop()))
        self.assertTrue(any("no catalog entry" in x for x in problems), problems)
        problems = self.check(self.mutated(lambda p: p.append({**p[0], "path": "packs/ghost"})))
        self.assertTrue(any("no such pack" in x for x in problems), problems)

    def test_a_duplicate_entry(self):
        problems = self.check(self.mutated(lambda p: p.append(copy.deepcopy(p[0]))))
        self.assertTrue(any("listed twice" in x for x in problems), problems)

    def test_a_compiled_file_that_is_not_what_the_compiler_writes(self):
        # On a copy of one pack: the committed tree is never edited, so a concurrent job cannot read it altered.
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            shutil.copytree(ROOT / "packs" / "eu-ai-act-obligations", root / "packs" / "eu-ai-act-obligations")
            _, problems = check_catalog.derive(root, names=["eu-ai-act-obligations"])
            self.assertEqual(problems, [])
            target = root / "packs" / "eu-ai-act-obligations" / "compiled" / "judge-prompt.md"
            target.write_bytes(target.read_bytes() + b"\nedited by hand\n")
            _, problems = check_catalog.derive(root, names=["eu-ai-act-obligations"])
        self.assertTrue(any("judge-prompt.md" in x and "capsule-engine pack compile" in x for x in problems), problems)


if __name__ == "__main__":
    unittest.main()
