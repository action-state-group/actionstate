"""The wording base layer (evidencebook#1725): wording/en.json is the one place the four user words are set,
the terms page and readiness table read it, a pack's own wording cannot override it, and no rendered page or
skill template says a raw machine enum to the user.

    python3 -m unittest discover -s compiler/tests -p 'test_wording_base.py'
"""
import json
import pathlib
import re
import sys
import tempfile
import unittest
import unittest.mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
for sub in ("compiler", "compiler/studio", "compiler/evaluators"):
    sys.path.insert(0, str(ROOT / sub))

import readiness  # noqa: E402
import terms  # noqa: E402
import wording_base  # noqa: E402
import wording_pack  # noqa: E402

SOURCE = ROOT / "packs" / "sticker-sale" / "pack-source.yaml"
TRADES = ROOT / "vectors" / "skills" / "sticker-sale" / "trades.json"
FOUR = ["met", "missed", "could not decide", "not this pack's concern"]
ENUMS = ("pass", "met", "fail", "not_met", "not_evaluable", "not_read", "not_applicable")
RAW = re.compile(r"\b(not_evaluable|not_applicable|not_read|not_met)\b")


def rehearsal_page(tmp):
    ws = pathlib.Path(tmp) / "ws"
    import contextlib
    import io
    buf = io.StringIO()
    with contextlib.redirect_stdout(buf):
        code = terms.main(["run", str(SOURCE), "--deals", str(TRADES), "--dry-run", "--workspace", str(ws),
                           "--generated-at", "2026-11-04T12:00:00Z"])
    assert code == 0, buf.getvalue()
    return pathlib.Path(json.loads(buf.getvalue())["page"]).read_text(encoding="utf-8")


def visible_text(html_text):
    """What a reader sees: the page without its script, style and tags."""
    html_text = re.sub(r"<(script|style)\b.*?</\1>", " ", html_text, flags=re.S)
    return re.sub(r"<[^>]+>", " ", html_text)


def raw_enums_in_template(text):
    """The raw enums a skill template says to the reader. Only the generated block (which names the enums to
    forbid them) and fenced examples are exempt; inline code is not."""
    text = re.sub(re.escape(wording_base.SKILL_BEGIN) + ".*?" + re.escape(wording_base.SKILL_END), " ", text, flags=re.S)
    text = re.sub(r"```.*?```", " ", text, flags=re.S)
    return RAW.findall(text)


class BaseLayer(unittest.TestCase):
    def test_the_file_holds_the_four_words_and_maps_every_enum_to_one(self):
        data = json.loads(wording_base.PATH.read_text(encoding="utf-8"))
        self.assertEqual(sorted(data["words"].values()), sorted(FOUR))
        self.assertEqual(sorted(data["enums"]), sorted(ENUMS))

    def test_not_evaluable_and_not_read_read_could_not_decide_and_not_applicable_reads_not_this_packs_concern(self):
        self.assertEqual(wording_base.word("not_evaluable"), "could not decide")
        self.assertEqual(wording_base.word("not_read"), "could not decide")
        self.assertEqual(wording_base.word("not_applicable"), "not this pack's concern")
        self.assertEqual([wording_base.word(e) for e in ("pass", "met", "fail", "not_met")],
                         ["met", "met", "missed", "missed"])
        self.assertEqual(wording_base.title("not_evaluable"), "Could not decide")

    def test_an_unknown_enum_is_an_error_not_a_made_up_word(self):
        with self.assertRaises(KeyError):
            wording_base.word("out_of_scope")


class PackOverride(unittest.TestCase):
    def test_a_pack_that_rewords_one_of_the_four_is_named(self):
        entries = {"verdict.not_evaluable": "Couldn't tell", "verdict.not_met": "Missed", "verdict.met": "met",
                   "row.a.b.label": "free text"}
        self.assertEqual(wording_base.overrides(entries), ["verdict.not_evaluable"])
        self.assertEqual(wording_base.overrides({"verdict.not_applicable": "Skipped"}), ["verdict.not_applicable"])

    def test_a_verdict_the_base_does_not_own_stays_the_packs_own(self):
        self.assertEqual(wording_base.overrides({"verdict.out_of_scope": "Did not apply to this deal"}), [])

    def test_the_shipped_wording_packs_override_nothing(self):
        for path in sorted((ROOT / "compiler" / "wording").glob("*.json")):
            self.assertEqual(wording_base.overrides(json.loads(path.read_text())["entries"]), [], path.name)

    def test_the_pack_check_refuses_an_override_after_capsulectl_accepts_the_bytes(self):
        raw = json.dumps({"entries": {"verdict.not_evaluable": "Couldn't tell"}}).encode()
        done = unittest.mock.Mock(returncode=0, stdout=json.dumps({"wording_sha256": "ab"}), stderr="")
        with unittest.mock.patch.object(wording_pack.subprocess, "run", return_value=done):
            with self.assertRaises(wording_pack.PackError) as cm:
                wording_pack.check_bytes(raw, "ab", "capsulectl", name="w.json")
        self.assertIn("verdict.not_evaluable", str(cm.exception))
        ok = json.dumps({"entries": {"verdict.not_evaluable": "Could not decide"}}).encode()
        with unittest.mock.patch.object(wording_pack.subprocess, "run", return_value=done):
            self.assertEqual(wording_pack.check_bytes(ok, "ab", "capsulectl", name="w.json")["entries"],
                             {"verdict.not_evaluable": "Could not decide"})


class Consumers(unittest.TestCase):
    def test_the_page_reads_its_column_heads_from_the_base_layer(self):
        with tempfile.TemporaryDirectory() as tmp:
            page = rehearsal_page(tmp)
        for head in ("Met", "Missed", "Could not decide"):
            self.assertIn(f"<th>{head}</th>", page)
        # one entry edited in the base layer changes the page: there is no second copy of the word
        words, enums = wording_base._load()
        changed = ({**words, "could_not_decide": "cannot say"}, enums)
        with unittest.mock.patch.object(wording_base, "_base", changed), tempfile.TemporaryDirectory() as tmp:
            page = rehearsal_page(tmp)
        self.assertIn("<th>Cannot say</th>", page)
        self.assertNotIn("Could not decide", page)

    def test_the_readiness_table_says_the_base_layers_words(self):
        self.assertIn(wording_base.phrase("not_this_packs_concern"), readiness.STATUSES)

    def test_no_rendered_page_says_a_raw_enum_to_the_reader(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(RAW.findall(visible_text(rehearsal_page(tmp))), [])

    def test_the_checked_in_sample_pages_say_no_raw_enum(self):
        for rel in ("examples/tau2-live/sample/task-40-2026-12-15/report/report.html",
                    "examples/tau2-live/sample/task-40-2026-12-15/report/receipt-keep.html"):
            self.assertEqual(RAW.findall(visible_text((ROOT / rel).read_text(encoding="utf-8"))), [], rel)

    def test_the_scan_does_catch_a_raw_enum(self):
        self.assertEqual(RAW.findall(visible_text("<p>Row one: not_evaluable</p><script>not_met</script>")),
                         ["not_evaluable"])

    def test_each_skill_template_carries_the_block_built_from_the_base_layer(self):
        for path in sorted((ROOT / "skills" / "terms-pack-author").glob("*.md")):
            self.assertIn(wording_base.skill_block(), path.read_text(), path.name)

    def test_the_check_command_exits_one_naming_an_override(self):
        with tempfile.TemporaryDirectory() as tmp:
            bad, good = pathlib.Path(tmp) / "bad.json", pathlib.Path(tmp) / "good.json"
            bad.write_text(json.dumps({"entries": {"verdict.not_met": "Nope"}}))
            good.write_text(json.dumps({"entries": {"verdict.not_met": "Missed"}}))
            self.assertEqual(wording_base._main(["check", str(good)]), 0)
            self.assertEqual(wording_base._main(["check", str(bad)]), 1)
            self.assertEqual(wording_base._main(["check", str(good), "0" * 64]), 1)

    def test_no_skill_template_says_a_raw_enum_outside_code(self):
        for path in sorted((ROOT / "skills" / "terms-pack-author").glob("*.md")):
            self.assertEqual(raw_enums_in_template(path.read_text()), [], path.name)

    def test_each_readiness_status_the_skill_lists_is_the_one_the_cli_says(self):
        for path in sorted((ROOT / "skills" / "terms-pack-author").glob("*.md")):
            for status in (wording_base.phrase("not_this_packs_concern"), "needs the other side"):
                self.assertIn(f"**{status}**", path.read_text(), path.name)

    def test_the_scan_catches_a_raw_enum_in_inline_code_too(self):
        self.assertEqual(raw_enums_in_template("Tell the seller `not_met`.\n```\nnot_read\n```\n"), ["not_met"])


if __name__ == "__main__":
    unittest.main()
