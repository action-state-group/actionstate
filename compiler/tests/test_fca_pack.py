"""The UK FCA example pack's recomputed rows (actionstate#1802): each is declared not measured and has its
entry in judge/recompute.py, so a transcript reads not_evaluable for it.

    (cd compiler/tests && python3 -m unittest test_fca_pack)
"""
import pathlib
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import pack_compile  # noqa: E402
from recompute import DECLARED_NOT_MEASURED, RECOMPUTE_CHECKS, check_declared_not_measured  # noqa: E402


class TheRecomputedRows(unittest.TestCase):
    def test_every_declared_not_measured_row_has_its_entry_and_checker(self):
        source = pack_compile.load_source((ROOT / "packs" / "uk-fca-handbook-obligations" / "pack-source.yaml").read_text())
        declared = {f"{c['id']}.{k['id']}" for c in source["checks"] for k in c["criteria"] if k.get("measurability") == "declared_not_measured"}
        self.assertEqual(declared, {k for k, (register_id, _) in DECLARED_NOT_MEASURED.items() if register_id.startswith("FCA-")})
        for clause_id in declared:
            self.assertIs(RECOMPUTE_CHECKS[clause_id], check_declared_not_measured)


if __name__ == "__main__":
    unittest.main()
