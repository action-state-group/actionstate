"""packs/catalog.json (#709): every pack listed once, with the digest the pack itself gives.

The check is compiler/check_catalog.py; this runs it in the `unit` job (`python -m unittest discover`),
which is the CI job that fails a pull request whose catalog and packs disagree.
"""
import copy
import json
import pathlib
import shutil
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
import check_catalog  # noqa: E402

CATALOG = json.loads((ROOT / "packs" / "catalog.json").read_text())
SUPPORTED = {"packs/inference-deals", "packs/sticker-sale", "compiler/specs/agent-activity-starter.yaml"}


class CatalogMatchesThePacks(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.facts, cls.problems = check_catalog.derive()

    def test_no_problem_deriving_and_none_checking(self):
        self.assertEqual(self.problems, [])
        self.assertEqual(check_catalog.check(CATALOG, self.facts, []), [])

    def test_the_command_exits_zero(self):
        self.assertEqual(check_catalog.main([]), 0)

    def test_labels_are_the_readmes_supported_list_and_everything_else_is_an_example(self):
        for entry in CATALOG["packs"]:
            with self.subTest(entry["path"]):
                self.assertEqual(entry["label"], "supported" if entry["path"] in SUPPORTED else "example")

    def test_the_three_packs_the_issue_names_are_listed_as_examples(self):
        by_path = {e["path"]: e for e in CATALOG["packs"]}
        for name in ("eu-ai-act-obligations", "airline-support-outcomes", "everyday-rules"):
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
        self.assertTrue(any("judge-prompt.md" in x and "pack_compile.py compile" in x for x in problems), problems)


if __name__ == "__main__":
    unittest.main()
