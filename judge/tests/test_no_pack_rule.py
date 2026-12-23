"""actionstate#2003: a person with no admission pack gets one answer from the buyer skill and the deal skill, and
no skill text picks a pack for them.

    python3 -m unittest discover -s judge/tests -p 'test_no_pack_rule.py'
"""
import pathlib
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
BUYER = ROOT / "skills" / "buy-with-evidence"
DESIGN = ROOT / "docs" / "skills" / "design" / "ard-buyer-seller-skills.md"


def flat(path):
    return " ".join(path.read_text().split())


class ThereIsNoDefaultPack(unittest.TestCase):
    def test_the_buyer_skill_picks_none_and_stops_before_assessing(self):
        for name in ("SKILL.md", "AGENTS.md"):
            with self.subTest(name):
                text = flat(BUYER / name)
                self.assertNotIn("admission-muse-buyer", text)
                self.assertIn("There is no default: never pick or suggest one for the person.", text)
                self.assertIn("you give no assessment or recommendation and you place no order or payment", text)
                self.assertIn("With no admission pack, stop after step 3: do not assess, recommend, offer, order or pay.",
                              text)

    def test_the_person_is_told_in_the_first_turn(self):
        for name in ("SKILL.md", "AGENTS.md"):
            with self.subTest(name):
                text = flat(BUYER / name)
                first = text[text.index("0. **First turn.**"):text.index("1. **Take the ask.**")]
                self.assertIn("If the person has no admission pack, say so in this same turn", first)
                self.assertIn("you give no assessment or recommendation and you place no order or payment", first)

    def test_the_deal_skill_says_the_same(self):
        self.assertIn("a buyer with none stops before the offer and is told so", flat(ROOT / "skills/deal/SKILL.md"))

    def test_the_design_note_names_no_default(self):
        text = flat(DESIGN)
        self.assertNotIn("default `admission-muse-buyer`", text)
        self.assertNotIn("default pack** is", text)
        self.assertIn("The buyer skill has no default pack", text)


if __name__ == "__main__":
    unittest.main()
