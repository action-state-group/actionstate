"""#1233: a pack's declared chart wording reaches the report page. The viewer reads the calendar's and
timeline's words only from the page's wording pack (capsule-viewer docs/design/report-views.md, "Calendar
cells, timeline and co-failure"), so pack_compile.py folds the declaration into the pack's own wording pack and
the chart-views/v1 block carries the charts alone. The page itself is checked in judge/tests/test_run_case_set_sealed.py
(RegradesSealed), which draws it in a browser.

    (cd compiler/tests && python3 -m unittest test_chart_wording)
"""
import copy
import json
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import chart_views  # noqa: E402
import pack_compile  # noqa: E402
from test_compiled_bytes import write_pack  # noqa: E402
import wire_presentation  # noqa: E402

PACKS_WITH_VIEWS = ("airline-support-outcomes", "eu-ai-act-obligations")


def source_of(name):
    return pack_compile.load_source((ROOT / "packs" / name / "pack-source.yaml").read_text())


def committed(name, file):
    return ROOT / "packs" / name / "compiled" / file


def declaring(pack_id, wording):
    """chart_views.PACK_VIEWS with `pack_id`'s wording replaced."""
    views = copy.deepcopy(chart_views.PACK_VIEWS)
    views[pack_id]["wording"] = wording
    return mock.patch.dict(chart_views.PACK_VIEWS, views, clear=True)


def folded(source):
    """(entries, issues) of the report template's words with the pack's declared chart wording folded in. The Go
    compiler embeds the declarations (test_compiled_bytes holds them to chart_views.py), so a changed declaration is
    checked here, through the code `validate` runs."""
    return pack_compile._folded_wording(source, pack_compile.REPORT_TEMPLATES[source["report"]["template"]](source))


class DeclaredWordingIsInThePageWordingPack(unittest.TestCase):
    def test_every_declared_key_is_in_the_committed_wording_pack_with_its_value(self):
        for name in PACKS_WITH_VIEWS:
            with self.subTest(name):
                declared = chart_views.declared_wording(name)
                self.assertTrue(declared)
                entries = json.loads(committed(name, "wording.en.json").read_text())["entries"]
                self.assertEqual({k: entries.get(k) for k in declared}, declared)

    def test_the_eu_page_says_what_its_counts_do_not_claim(self):
        """Sherlock2 (#1845): the EU pack's wording pack carries report.summary, which the viewer draws under the card's title."""
        entries = json.loads(committed("eu-ai-act-obligations", "wording.en.json").read_text())["entries"]
        self.assertEqual(entries["report.summary"],
                         "A count of what was observed, per test. Not a finding that the AI system complies, "
                         "or does not comply, with the EU AI Act.")
        airline = json.loads(committed("airline-support-outcomes", "wording.en.json").read_text())["entries"]
        self.assertNotIn("report.summary", airline)

    def test_the_block_carries_the_charts_alone(self):
        for name in PACKS_WITH_VIEWS:
            with self.subTest(name):
                presentation = json.loads(committed(name, "presentation.json").read_text())
                self.assertEqual(set(presentation[chart_views.BLOCK_KEY]), {"charts"})

    def test_a_pack_declaring_sessions_folds_into_a_wording_pack_that_says_sessions(self):
        with declaring("airline-support-outcomes", {"calendar.activity.other": "{n} sessions"}):
            entries, issues = folded(source_of("airline-support-outcomes"))
        self.assertEqual((entries["calendar.activity.other"], issues), ("{n} sessions", []))

    def test_a_pack_declaring_no_chart_wording_keeps_exactly_its_report_template_entries(self):
        source = source_of("airline-support-outcomes")
        with declaring("airline-support-outcomes", {}):
            entries, issues = folded(source)
        self.assertEqual((entries, issues), (pack_compile.REPORT_TEMPLATES[source["report"]["template"]](source), []))

    def test_a_key_or_word_the_page_would_refuse_is_refused(self):
        source = source_of("airline-support-outcomes")
        for key, word, why in (("Calendar.Bad", "{n}", "wording pack"),  # the viewer's check says only that the pack is refused
                               ("calendar.activity.other", "{n}\u200b sessions", "wording pack"),
                               ("core.foo", "x", "reserved key"),
                               ("calendar.activity.one", "", "blank"),
                               ("calendar.activity.one", ["x"], "wording pack")):
            with self.subTest(key, word=word), declaring("airline-support-outcomes", {key: word}):
                self.assertTrue(any(why in i for i in pack_compile.validate_source(source)))

    def test_validate_refuses_every_bad_declaration(self):
        """The same class of defect came back in two rounds (a key or word the page refuses, found only by
        compile): one check over the whole class, through `validate`."""
        source = source_of("airline-support-outcomes")
        bad = [{"Calendar.Bad": "x"}, {1: "x"}, {"core.foo": "x"}, {"calendar.activity.one": ""},
               {"calendar.activity.one": ["x"]}, {"calendar.activity.one": None}, {"calendar.activity.one": " "},
               {"calendar.activity.one": "a\u202eb"}, {"report.contract_ref": "bad"},
               {"report.contract_ref": "airline-support-outcomes@1.6.1"}, {"layout.grouping": "groups"}]
        for wording in bad:
            with self.subTest(wording), declaring("airline-support-outcomes", wording):
                issues = pack_compile.validate_source(source)
                self.assertTrue(issues, "validate accepts it")
        good = {"calendar.activity.one": "{n} chat", "layout.grouping": "lines"}  # an equal template value is no collision
        with declaring("airline-support-outcomes", good):
            self.assertEqual(pack_compile.validate_source(source), [])

    def test_a_chart_key_colliding_with_the_template_is_a_validation_issue(self):
        source = source_of("airline-support-outcomes")
        with declaring("airline-support-outcomes", {"layout.grouping": "groups"}):
            self.assertTrue(any("collides" in i for i in pack_compile.validate_source(source)))

    def test_the_committed_packs_are_what_the_compiler_writes(self):
        for name in PACKS_WITH_VIEWS:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                out = pathlib.Path(tmp) / "compiled"
                write_pack(source_of(name), out, f"packs/{name}/compiled")
                for file in ("presentation.json", "wording.en.json", "wording.en.sha256"):
                    self.assertEqual((out / file).read_bytes(), committed(name, file).read_bytes(), file)


class WiringRefusesAnEarlierBlock(unittest.TestCase):
    def test_a_block_that_still_carries_wording_is_refused(self):
        block = {"charts": [{"view": "calendar"}], "wording": {"calendar.activity.other": "{n} sessions"}}
        with self.assertRaisesRegex(wire_presentation.WireError, "recompile"):
            wire_presentation.check_presentation({"contract-report/v1": {}, chart_views.BLOCK_KEY: block})


if __name__ == "__main__":
    unittest.main()
