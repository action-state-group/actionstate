"""The EU pack's quality-protocol note is reworded for the report only (#903):
the new words reach compiled/presentation.json through
pack_compile.QUALITY_NOTE_OVERRIDES, while pack-source.yaml keeps its sentence,
so the pack source digest and the judge pin do not move and the judged reports
already sealed stay reusable. #905 moves the words into the source and removes
the override at the pack's next digest-moving change.

    python3 -m unittest discover -s tests -p 'test_pack_note_pin_stable.py'
"""
import copy
import hashlib
import json
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))

import judge_pin  # noqa: E402
import pack_compile  # noqa: E402

PACK_ID = "eu-ai-act-obligations"
SOURCE_PATH = ROOT / "packs" / PACK_ID / "pack-source.yaml"
OUT_REL = f"packs/{PACK_ID}/compiled"
TEMPLATE = "eu-ai-act-obligations-report/v2"
# The digest every judged EU report on the shelf was pinned under (packs/catalog.json).
DIGEST = "4a8d9c03cb3cd792291754c28bc5a1b7a5208177a300b605c3218effde4a30ef"
# A fixed instruction-template digest: pin_input needs one, and it is the same on both sides.
TEMPLATE_DIGEST = "0" * 64


def load_source():
    return pack_compile.load_source(SOURCE_PATH.read_text())


def compile_to(source, root):
    """Write the four compiled documents under root at the repository's path and
    return compiled.json and the pin input a judge run would give capsulectl."""
    compiled = pack_compile.write_pack(source, root / OUT_REL, OUT_REL)
    return compiled, judge_pin.pin_input(compiled, root, "jev-1.13.0", TEMPLATE_DIGEST)


class NoteOverrideTest(unittest.TestCase):
    def setUp(self):
        self.source = load_source()
        self.superseded, self.note = pack_compile.QUALITY_NOTE_OVERRIDES[PACK_ID]

    def test_source_and_digest_are_unchanged(self):
        # The source still reads the superseded sentence (the override is live, #905
        # retires it), and its digest is the one the stored judged reports carry.
        source_note = self.source["quality_protocol"]["note"]
        self.assertEqual(hashlib.sha256(source_note.encode()).hexdigest(), self.superseded)
        self.assertEqual(pack_compile.source_digest(self.source), DIGEST)
        catalog = json.loads((ROOT / "packs" / "catalog.json").read_text())
        entry = next(p for p in catalog["packs"] if p["id"] == PACK_ID)
        self.assertEqual(entry["definition_digest"], DIGEST)

    def test_pin_is_identical_with_and_without_the_override(self):
        with tempfile.TemporaryDirectory() as a, tempfile.TemporaryDirectory() as b:
            with_override, pin_with = compile_to(self.source, pathlib.Path(a))
            with mock.patch.dict(pack_compile.QUALITY_NOTE_OVERRIDES, clear=True):
                without, pin_without = compile_to(self.source, pathlib.Path(b))
            self.assertEqual(with_override["pack_source_digest"], DIGEST)
            self.assertEqual(without["pack_source_digest"], DIGEST)
            self.assertEqual(pin_with, pin_without)
            for name in ("compiled.json", "axes.json", "judge-prompt.md"):
                self.assertEqual((pathlib.Path(a) / OUT_REL / name).read_bytes(),
                                 (pathlib.Path(b) / OUT_REL / name).read_bytes(), name)
            # Only the presentation's note differs.
            pa = json.loads((pathlib.Path(a) / OUT_REL / "presentation.json").read_text())
            pb = json.loads((pathlib.Path(b) / OUT_REL / "presentation.json").read_text())
            self.assertEqual(pa[TEMPLATE]["quality_protocol"]["note"], self.note)
            self.assertEqual(pb[TEMPLATE]["quality_protocol"]["note"], self.source["quality_protocol"]["note"])
            pb[TEMPLATE]["quality_protocol"]["note"] = self.note
            self.assertEqual(pa, pb)

    def test_committed_presentation_carries_the_new_note(self):
        committed = json.loads((ROOT / OUT_REL / "presentation.json").read_text())
        note = committed[TEMPLATE]["quality_protocol"]["note"]
        self.assertEqual(note, self.note)
        self.assertNotIn("human", note.lower())
        self.assertEqual(committed, pack_compile.build_presentation_json(self.source))

    def test_an_edited_source_note_wins(self):
        edited = copy.deepcopy(self.source)
        edited["quality_protocol"]["note"] = "Blind re-grades, as the author now words them."
        block = pack_compile.build_presentation_json(edited)[TEMPLATE]
        self.assertEqual(block["quality_protocol"]["note"], "Blind re-grades, as the author now words them.")

    def test_other_packs_are_untouched(self):
        other = copy.deepcopy(self.source)
        other["pack_id"] = "another-pack"
        block = pack_compile.build_presentation_json(other)[TEMPLATE]
        self.assertEqual(block["quality_protocol"]["note"], self.source["quality_protocol"]["note"])


if __name__ == "__main__":
    unittest.main()
