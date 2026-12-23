"""actionstate#1803: the airline admission pack's source compiles to the bytes the hand-written
pack-definition.json had, so the digest a decision cites is unchanged.

    python3 -m unittest discover -s compiler/tests -p 'test_airline_admission_pack.py'
"""
import hashlib
import pathlib
import shutil
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "compiler"))
import admission_pack  # noqa: E402
import check_catalog  # noqa: E402
import pack_compile  # noqa: E402

PACK = ROOT / "packs" / "airline-support-admission"
# sha256 of pack-definition.json as written by hand, before it had a source
HAND_WRITTEN = "9ea152d61225ed3583ac3391587b3d6d6bf411648128c2207ca7b207ce0aacf2"


class SourceCompilesToTheSameBytes(unittest.TestCase):
    def setUp(self):
        self.source = pack_compile.load_source((PACK / "pack-source.yaml").read_text())

    def test_the_source_and_the_committed_file_are_the_hand_written_bytes(self):
        for data in (admission_pack.compiled_bytes(self.source),
                     (PACK / "compiled" / "pack-definition.json").read_bytes()):
            self.assertEqual(hashlib.sha256(data).hexdigest(), HAND_WRITTEN)

    def test_the_compiler_accepts_the_source_text(self):
        self.assertEqual(admission_pack.text_issues((PACK / "pack-source.yaml").read_text()), [])

    def test_the_catalog_check_refuses_text_the_compiler_refuses(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            copy = root / "packs" / PACK.name
            shutil.copytree(PACK, copy)
            source = copy / "pack-source.yaml"
            text = source.read_text()
            self.assertIn("params: {}", text)
            source.write_text(text.replace("params: {}", "params: &empty {}"))
            _, problems = check_catalog.derive(root, names={PACK.name})
        # the anchor refusal itself: without capsule-engine the pack also fails to validate, for another reason
        self.assertTrue(any("anchors and aliases are not read" in p for p in problems), problems)

    def test_a_changed_row_changes_the_digest(self):
        self.source["rows"][0]["on_fail"] = "LIMIT"
        self.assertNotEqual(hashlib.sha256(admission_pack.compiled_bytes(self.source)).hexdigest(), HAND_WRITTEN)


if __name__ == "__main__":
    unittest.main()
