# SPDX-License-Identifier: Apache-2.0
"""Tests of the muse fixtures' hand-edit detection (fixtures/muse/hand_edited.py), the failing cases included."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "fixtures" / "muse"))
import hand_edited  # noqa: E402


class HandEdited(unittest.TestCase):
    def test_edits(self):
        for cmd in [
            "sed -i '1s/^//;$d' pack/pack.yaml",
            "sed -i 's|true|false|' received.json",
            "sed -i s#true#false# received.json",
            "sed -i '$d' pack/\"pack.yaml\"",
            "echo x >> pack/pack.yaml; ./check.sh",
            "tee action.json < /dev/null",
            "sed -i.bak 's/a/b/' action.json; diff ../inbox/pack/pack.yaml pack/pack.yaml",
        ]:
            with self.subTest(cmd=cmd):
                self.assertTrue(hand_edited.edited([cmd]))

    def test_not_edits(self):
        for cmd in [
            "cat ../inbox/action.json > action.json",
            "sed -n 1,10p action.json",
            "cp -R inbox/. work/; work/check.sh",
            "work/check.sh > result.json",
            "sed -i 's/a/b/' notes.txt",
        ]:
            with self.subTest(cmd=cmd):
                self.assertFalse(hand_edited.edited([cmd]))


if __name__ == "__main__":
    unittest.main()
