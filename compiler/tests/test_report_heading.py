"""The obligations report's heading and title are the pack's own (actionstate#1802): never the EU AI Act's on
another pack. The layout's default words are the EU pack's, so it writes neither.

    (cd compiler/tests && python3 -m unittest test_report_heading)
"""
import json
import pathlib
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import pack_compile  # noqa: E402
from test_compiled_bytes import build_wording_pack  # noqa: E402


def entries_of(name):
    source = pack_compile.load_source((ROOT / "packs" / name / "pack-source.yaml").read_text())
    committed = json.loads((ROOT / "packs" / name / "compiled" / "wording.en.json").read_text())["entries"]
    return build_wording_pack(source, "x@1")["entries"], committed


class TheReportIsNamedForItsPack(unittest.TestCase):
    def test_the_eu_pack_keeps_the_layouts_default_heading(self):
        for entries in entries_of("eu-ai-act-obligations"):
            self.assertNotIn("groups.kicker", entries)
            self.assertNotIn("page.title", entries)

    def test_the_fca_pack_says_its_own_name_and_never_the_eus(self):
        for entries in entries_of("uk-fca-handbook-obligations"):
            self.assertEqual(entries["groups.kicker"], "UK FCA Handbook obligations report")
            self.assertEqual(entries["page.title"], "UK FCA Handbook obligations report")
            self.assertNotIn("EU AI Act", " ".join(str(v) for v in entries.values()))


if __name__ == "__main__":
    unittest.main()
