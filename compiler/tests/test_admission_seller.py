"""admission-seller@1 (actionstate#3586): the selling rules pack a shop's person
approves once. The deal module's tests decide with it; this file holds what the
rows must say for those decisions to stand."""
import pathlib
import unittest

import yaml

SELLER = pathlib.Path(__file__).resolve().parents[2] / "packs/admission-seller"


class SellerPack(unittest.TestCase):
    def setUp(self):
        self.pack = yaml.safe_load((SELLER / "pack-source.yaml").read_text())
        self.rows = {r["id"]: r for r in self.pack["rows"]}

    def test_a_first_order_with_no_card_is_not_limited_for_it(self):
        for row in self.rows.values():
            # A recorded row limits nothing, read or not.
            if row["source"] == "card" and row["on_fail"] != "record":
                self.assertEqual(row["on_unread"], "no_card", row["id"])

    def test_the_deny_list_and_an_adverse_ruling_refuse(self):
        self.assertEqual({r["id"] for r in self.rows.values() if r["on_fail"] == "NO"},
                         {"deny-list", "adverse-adjudication"})

    def test_a_card_with_no_history_is_only_not_lifted(self):
        row = self.rows["card-history"]
        self.assertEqual((row["check"], row["on_fail"], row["from"]), ("card.band_history_or_stake", "record", "T1"))

    def test_one_card_row_lifts(self):
        self.assertEqual({r["id"]: r["lift"] for r in self.rows.values() if "lift" in r},
                         {"card-verified": {"tier": "T1", "max_decade": {"USD": 3}}})


if __name__ == "__main__":
    unittest.main()
