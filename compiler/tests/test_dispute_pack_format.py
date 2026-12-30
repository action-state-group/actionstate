"""The dispute readiness pack format (actionstate#3420): a `scope.kind: deal` source with
`evaluator: dispute_readiness`. A good source passes the JSON schema and compiler/deal_pack.py, each bad one is
refused by both, and a sale pack refuses the new members.

    python3 -m unittest discover -s compiler/tests -p 'test_dispute_pack_format.py'
"""
import copy
import pathlib
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "compiler"))
sys.path.insert(0, str(ROOT / "compiler" / "evaluators"))
import deal_pack  # noqa: E402
import dispute_readiness  # noqa: E402
import pack_compile  # noqa: E402
import pack_schema  # noqa: E402


def row(**changes):
    r = {"id": "not_received", "statement": "The file says what was not received", "tier": "recomputed",
         "check": "item_not_received", "proves": ["item_not_received"], "reason": "13.1", "side": "cardholder",
         "rule": "1.2.3", "rule_text": "A made-up sentence for the test.", "get": "Say what did not arrive."}
    r.update(changes)
    return {k: v for k, v in r.items() if v is not None}


def pack(rows=None, **changes):
    p = {"scope": {"kind": "deal"}, "pack_id": "dispute-test", "pack_version": "0.1.0", "title": "Test",
         "statement": "Test", "evaluator": "dispute_readiness", "rulebook_edition": "test edition",
         "rows": rows or [row()]}
    p.update(changes)
    return {k: v for k, v in p.items() if v is not None}


class DisputePackFormat(unittest.TestCase):
    def both(self, source):
        return pack_schema.schema_issues(source), deal_pack.validate_deal(source)

    def refused(self, source, word):
        schema, code = self.both(source)
        self.assertTrue(schema, f"the schema took {source}")
        self.assertTrue(any(word in i for i in code), f"{word!r} not in {code}")

    def test_a_good_source_passes_both(self):
        limited = row(id="earlier", check="authenticated_or_earlier_purchases", side="merchant", reason="10.4",
                      proves=["authenticated_or_earlier_purchases"], statement="2 purchases, 120 to 365 days before",
                      limits={"min_prior_purchases": 2, "min_age_days": 120, "max_age_days": 365}, answer="earlier")
        self.assertEqual(self.both(pack([row(), limited])), ([], []))

    def test_each_bad_source_is_refused_by_both(self):
        cases = {
            "rulebook_edition": pack(rulebook_edition=None),
            "judge": pack(judge={"model_id": "m"}),
            "reason": pack([row(reason="13.2")]),
            "side": pack([row(side="bank")]),
            "check": pack([row(check="paid_before_delivered", proves=["paid_before_delivered"])]),
            "tier": pack([row(tier="judged")]),
            "rule": pack([row(rule=None)]),
            "rule_text": pack([row(rule_text=" ")]),
            "get": pack([row(get=None)]),
            "ask": pack([row(ask={"derivation": "d"})]),
            "limits": pack([row(limits={"days": 3})]),
            "answer": pack([row(answer=" ")]),
            "whole number": pack([row(limits={"min_age_days": 0})]),
        }
        for word, source in cases.items():
            with self.subTest(word):
                self.refused(source, word)
        with self.subTest("an unquoted reason"):
            self.refused(pack([row(reason=13.1)]), "reason")

    def test_what_only_the_code_validator_holds(self):
        """The schema cannot compare two members: proves names the check's fact, and a statement says each limit."""
        issues = deal_pack.validate_deal(pack([row(proves=["return_made"])]))
        self.assertTrue(any("proves must be the one fact" in i for i in issues), issues)

    def test_the_rule_summary_is_one_line(self):
        issues = deal_pack.validate_deal(pack([row(rule_text="one\ntwo")]))
        self.assertTrue(any("rule_text must be one line" in i for i in issues), issues)
        self.assertEqual(deal_pack.validate_deal(pack([row(rule_text="one line\n")])), [])
        for text in ("one\n\x1c", "one line\u2028"):
            self.assertEqual(deal_pack.validate_deal(pack([row(rule_text=text)])), [], repr(text))
        for text in ("one\u2028two", "one\x1ctwo"):
            self.assertTrue(deal_pack.validate_deal(pack([row(rule_text=text)])), repr(text))

    def test_a_statement_says_each_limit(self):
        issues = deal_pack.validate_deal(pack([row(limits={"min_age_days": 120})]))
        self.assertTrue(any("statement must say 120" in i for i in issues), issues)

    def test_a_sale_pack_takes_none_of_the_new_members(self):
        source = pack_compile.load_source((ROOT / "packs" / "coffee-beans-sale" / "pack-source.yaml").read_text())
        self.assertTrue(deal_pack.validate_deal({**source, "rulebook_edition": "e"}))
        for key in ("reason", "side", "rule", "rule_text", "get", "limits", "answer"):
            bad = copy.deepcopy(source)
            bad["rows"][0][key] = "x"
            with self.subTest(key):
                self.assertTrue(pack_schema.schema_issues(bad))
                self.assertTrue(any(key in i for i in deal_pack.validate_deal(bad)))

    def test_compiled_form_and_contract(self):
        source = pack()
        compiled = deal_pack.compiled(source)
        self.assertEqual(compiled["rulebook_edition"], "test edition")
        self.assertNotEqual(compiled["definition_digest"],
                            deal_pack.compiled(pack(rulebook_edition="another"))["definition_digest"])
        self.assertNotEqual(compiled["rows"][0]["row_digest"],
                            deal_pack.compiled(pack([row(rule="9.9")]))["rows"][0]["row_digest"])
        self.assertIn("edition test edition", deal_pack.from_deal(source)["requirements"][0]["evidence_rule"])

    def test_an_alternative_row_is_not_required_on_its_own(self):
        requirement = deal_pack.from_deal(pack([row(answer="refunded")]))["requirements"][0]
        self.assertEqual(requirement["tier"], "informational")
        self.assertIn("Part of the answer 'refunded'", requirement["evidence_rule"])
        self.assertEqual(deal_pack.from_deal(pack())["requirements"][0]["tier"], "must_have")
        optional = pack([row(check="return_details", proves=["return_details"])])
        self.assertEqual(deal_pack.from_deal(optional)["requirements"][0]["tier"], "informational")

    def test_a_side_with_answers_gets_one_required_row(self):
        requirements = deal_pack.from_deal(pack([row(answer="refunded")]))["requirements"]
        self.assertEqual([r["tier"] for r in requirements], ["informational", "must_have"])
        self.assertTrue(requirements[1]["id"].endswith("_one_answer"))
        self.assertEqual(requirements[1]["statement"], "One whole answer is held: refunded")
        only_optional = pack([row(answer="returned", check="return_details", proves=["return_details"])])
        self.assertEqual(len(deal_pack.from_deal(only_optional)["requirements"]), 1)
        taken = pack([row(id="r_one_answer")])
        self.assertTrue(any("_one_answer" in i for i in deal_pack.validate_deal(taken)))

    def test_the_vocabulary_matches_the_schema(self):
        defs = pack_schema.schema()["$defs"]["dispute_readiness"]["properties"]["rows"]["items"]["properties"]
        self.assertEqual(tuple(defs["check"]["enum"]), dispute_readiness.FACTS)
        self.assertEqual(tuple(defs["reason"]["enum"]), dispute_readiness.REASONS)
        self.assertEqual(tuple(defs["side"]["enum"]), dispute_readiness.SIDES)
        self.assertEqual(tuple(defs["limits"]["properties"]), dispute_readiness.LIMITS)


if __name__ == "__main__":
    unittest.main()
