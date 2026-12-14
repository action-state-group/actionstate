"""compiler/wire_presentation.py: a compiled pack's presentation.json onto a
disclosed bundle's extensions, and the card its wording pack selects.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import hashlib
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

from wire_presentation import (  # noqa: E402
    CHART_VIEWS_KEY, CONTRACT_REPORT_KEY, EARLIER_BLOCKS, WireError, card_of, check_presentation,
    default_wording, page_card, wire)

BUNDLE = {"records": [{"capsule_id": "ab" * 32}],
          "extensions": {"producer-key/v1": {"public_key": "cd" * 32}}}
OPT_IN = {CONTRACT_REPORT_KEY: {}}
CARDS = {"airline-support-outcomes": "outcome", "everyday-rules": "outcome", "eu-ai-act-obligations": "obligation"}


def compiled(name, file="presentation.json"):
    return ROOT / "packs" / name / "compiled" / file


def write_pack_files(folder, entries, digest=None):
    """A wording pack and its digest file in `folder`; returns (path, digest)."""
    pack = folder / "wording.en.json"
    pack.write_text(json.dumps({"wording_pack_version": "aac.wording-pack/v0", "id": "t/v0", "locale": "en",
                                "entries": entries}))
    digest = digest or hashlib.sha256(pack.read_bytes()).hexdigest()
    (folder / "wording.en.sha256").write_text(digest + "\n")
    return pack, digest


class ShippedPacks(unittest.TestCase):
    def test_every_pack_wires_the_opt_in_and_no_earlier_block(self):
        for name in CARDS:
            with self.subTest(name):
                wired = wire(BUNDLE, json.loads(compiled(name).read_text()))
                self.assertEqual(wired["extensions"][CONTRACT_REPORT_KEY], {})
                self.assertFalse(set(wired["extensions"]) & set(EARLIER_BLOCKS))

    def test_each_packs_own_wording_selects_its_card(self):
        for name, card in CARDS.items():
            with self.subTest(name):
                self.assertEqual(card_of(*default_wording(compiled(name))), card)


class Wire(unittest.TestCase):
    def test_existing_extensions_are_kept_and_the_inputs_are_not_modified(self):
        bundle = json.loads(json.dumps(BUNDLE))
        presentation = {CONTRACT_REPORT_KEY: {}}
        wired = wire(bundle, presentation)
        self.assertEqual(wired["extensions"]["producer-key/v1"], BUNDLE["extensions"]["producer-key/v1"])
        self.assertEqual(bundle, BUNDLE)
        wired["extensions"][CONTRACT_REPORT_KEY]["x"] = 1
        self.assertEqual(presentation, OPT_IN)

    def test_a_bundle_with_no_extensions_gets_them(self):
        self.assertEqual(wire({"records": []}, OPT_IN)["extensions"], OPT_IN)

    def test_a_presentation_with_an_earlier_block_is_refused_naming_the_recompile(self):
        for key in EARLIER_BLOCKS:
            with self.subTest(key), self.assertRaisesRegex(WireError, "recompile the pack"):
                check_presentation({key: {"enabled": True}, CONTRACT_REPORT_KEY: {}})

    def test_an_unknown_block_is_refused_not_skipped(self):
        with self.assertRaisesRegex(WireError, "does not know"):
            wire(BUNDLE, {"outcome-invoice/v1": {"enabled": True}, **OPT_IN})

    def test_the_opt_in_is_required_and_exactly_empty(self):
        for bad in ({CONTRACT_REPORT_KEY: {"x": 1}}, {CONTRACT_REPORT_KEY: []},
                    {CHART_VIEWS_KEY: {"charts": [{}], "wording": {}}}):
            with self.subTest(bad=bad), self.assertRaisesRegex(WireError, "must be|needs"):
                wire(BUNDLE, bad)

    def test_an_empty_or_non_object_presentation_is_refused(self):
        for bad in ({}, [], None, "x"):
            with self.assertRaises(WireError):
                wire(BUNDLE, bad)

    def test_an_opt_in_already_on_the_bundle_is_never_overwritten(self):
        with self.assertRaisesRegex(WireError, "refusing to overwrite"):
            wire({"extensions": {CONTRACT_REPORT_KEY: {}}}, OPT_IN)

    def test_non_object_bundle_or_extensions_are_refused(self):
        for bundle in ([], {"extensions": []}):
            with self.assertRaises(WireError):
                wire(bundle, OPT_IN)


class Wording(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = pathlib.Path(tmp.name)

    def test_the_layout_selects_the_card(self):
        for grouping, card in (("lines", "outcome"), ("groups", "obligation")):
            with self.subTest(grouping):
                self.assertEqual(card_of(*write_pack_files(self.dir, {"layout.grouping": grouping})), card)

    def test_the_generic_layout_keeps_the_card_of_the_packs_own_wording(self):
        mine = write_pack_files(self.dir, {"layout.grouping": "generic"})
        self.assertIsNone(card_of(*mine))
        self.assertEqual(page_card(compiled("eu-ai-act-obligations"), *mine), "obligation")

    def test_a_pack_of_page_words_only_is_refused(self):
        # It replaces the pack's wording whole, so the page would show none of the pack's words.
        for entries in ({"page.title": "Mine"}, {"layout.grouping": "table"}):
            with self.subTest(entries), self.assertRaisesRegex(WireError, "layout.grouping"):
                card_of(*write_pack_files(self.dir, entries))

    def test_bytes_that_do_not_match_the_pinned_digest_are_refused(self):
        pack, digest = write_pack_files(self.dir, {"layout.grouping": "lines"})
        pack.write_text(pack.read_text() + " ")
        with self.assertRaisesRegex(WireError, "not the pinned"):
            card_of(pack, digest)

    def test_a_missing_pack_or_digest_file_is_refused(self):
        with self.assertRaisesRegex(WireError, "recompile the pack"):
            default_wording(self.dir / "presentation.json")
        (self.dir / "wording.en.sha256").write_text("0" * 64)
        with self.assertRaisesRegex(WireError, "recompile the pack"):
            default_wording(self.dir / "presentation.json")


class Cli(unittest.TestCase):
    def _run(self, *args):
        return subprocess.run([sys.executable, str(ROOT / "compiler/wire_presentation.py"), *args],
                              capture_output=True, text=True)

    def test_wire_writes_the_bundle(self):
        with tempfile.TemporaryDirectory() as d:
            d = pathlib.Path(d)
            (d / "b.json").write_text(json.dumps(BUNDLE))
            proc = self._run("--bundle", str(d / "b.json"), "--presentation",
                             str(compiled("airline-support-outcomes")), "--out", str(d / "o.json"))
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertEqual(json.loads((d / "o.json").read_text())["extensions"][CONTRACT_REPORT_KEY], {})

    def test_check_names_the_card_and_the_packs_own_wording(self):
        proc = self._run("check", "--presentation", str(compiled("eu-ai-act-obligations")))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        digest = compiled("eu-ai-act-obligations", "wording.en.sha256").read_text().strip()
        self.assertEqual(json.loads(proc.stdout), {
            "card": "obligation", "wording": str(compiled("eu-ai-act-obligations", "wording.en.json")),
            "wording_digest": digest})

    def test_check_refuses_a_wording_flag_without_its_digest(self):
        proc = self._run("check", "--presentation", str(compiled("eu-ai-act-obligations")), "--wording", "x.json")
        self.assertEqual(proc.returncode, 1)
        self.assertIn("come together", proc.stderr)

    def test_a_refusal_exits_non_zero_and_writes_nothing(self):
        with tempfile.TemporaryDirectory() as d:
            d = pathlib.Path(d)
            (d / "b.json").write_text(json.dumps(BUNDLE))
            (d / "p.json").write_text(json.dumps({"outcome-report/v1": {"enabled": True}}))
            proc = self._run("--bundle", str(d / "b.json"), "--presentation", str(d / "p.json"),
                             "--out", str(d / "o.json"))
            self.assertEqual(proc.returncode, 1)
            self.assertIn("recompile", proc.stderr)
            self.assertFalse((d / "o.json").exists())


if __name__ == "__main__":
    unittest.main()
