# SPDX-License-Identifier: Apache-2.0
"""The terms checker states no money (#3205): a price finding carries value and limit, and capsulectl says them."""
import importlib.machinery
import importlib.util
import pathlib
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
_loader = importlib.machinery.SourceFileLoader("terms_checker_money", str(ROOT / "compiler" / "studio" / "terms-checker"))
checker = importlib.util.module_from_spec(importlib.util.spec_from_loader(_loader.name, _loader))
_loader.exec_module(checker)

ROW = {"id": "price_as_offered", "check": "price_as_offered", "statement": "The price was the price offered."}


def finding(offer, commit, currency="USD"):
    def body(action, amount):
        out = {"action": action, "amount_minor": amount}
        return {"agent_input": {"body": dict(out, currency=currency) if currency else out}}
    doc = {"record": dict(body("commit", commit), deal_id="d", action_id="d/7"),
           "history": [dict(body("offer", offer), action_id="d/5")]}
    return checker.commit_findings(doc, [ROW])[0]


class PriceFinding(unittest.TestCase):
    def test_a_changed_price_carries_the_figures_and_writes_none(self):
        for currency in ("USD", "SAT", None):
            got = finding(150000, 170000, currency)
            self.assertEqual((got["verdict"], got["value"], got["limit"]), ("fail", 170000, 150000), currency)
            self.assertEqual(got["reason"], 'your rule "The price was the price offered" did not hold '
                             "(the commit price is not the price offered)", currency)

    def test_the_offered_price_passes(self):
        got = finding(170000, 170000)
        self.assertEqual((got["verdict"], got["value"], got["limit"]), ("pass", 170000, 170000))
        self.assertNotIn("reason", got)


if __name__ == "__main__":
    unittest.main()
