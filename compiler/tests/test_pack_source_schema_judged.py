"""A deal pack's judged rows and `ask:` in the public pack-source schema (evidencebook#1724): good sources pass
and each bad one fails naming the row, both by the JSON schema and by compiler/deal_pack.py.

    python3 -m unittest discover -s compiler/tests -p 'test_pack_source_schema_judged.py'
"""
import copy
import pathlib
import sys
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
for sub in ("compiler", "compiler/evaluators", "compiler/studio"):
    sys.path.insert(0, str(ROOT / sub))

import deal_pack  # noqa: E402
import pack_schema  # noqa: E402

BASE = yaml.safe_load((ROOT / "packs" / "sticker-sale" / "pack-source.yaml").read_text())
JUDGED = {"id": "matched_description", "statement": "The goods were as described.", "tier": "judged",
          "proves": ["description"], "ask": {"derivation": "photos_of_goods"}}


def judged_pack(**row_changes):
    src = copy.deepcopy(BASE)
    src["judge"] = {"model_id": "jev-1.13.0"}
    row = dict(JUDGED, **row_changes)
    src["rows"].append({k: v for k, v in row.items() if v is not None})
    return src


class JudgedRows(unittest.TestCase):
    def both(self, src):
        return pack_schema.schema_issues(src), deal_pack.validate_deal(src)

    def test_the_shipped_recomputed_pack_still_passes_both(self):
        self.assertEqual(self.both(BASE), ([], []))

    def test_a_judged_row_with_a_judge_and_an_ask_passes_both(self):
        self.assertEqual(self.both(judged_pack()), ([], []))
        src = judged_pack()
        src["judge"]["min_confidence"] = 0.8
        src["sample_policy"] = {"sales": 5, "seed": "rehearsal"}
        self.assertEqual(self.both(src), ([], []))

    def test_the_judged_row_compiles_with_the_judge_in_the_digest(self):
        with_judge = deal_pack.compiled(judged_pack())
        other = judged_pack()
        other["judge"] = {"model_id": "another-model"}
        self.assertEqual(with_judge["judge"], {"model_id": "jev-1.13.0"})
        self.assertNotEqual(with_judge["definition_digest"], deal_pack.compiled(other)["definition_digest"])
        # a recomputed pack's digest does not move
        self.assertNotIn("judge", deal_pack.compiled(BASE))

    def test_a_judged_row_with_a_check_fails_naming_the_row(self):
        schema, deal = self.both(judged_pack(check="price_as_offered"))
        self.assertTrue(schema)
        self.assertTrue(any("matched_description" in i and "check" in i for i in deal), deal)

    def test_a_recomputed_row_with_an_ask_fails_naming_the_row(self):
        src = copy.deepcopy(BASE)
        src["rows"][0]["ask"] = {"derivation": "q"}
        schema, deal = self.both(src)
        self.assertTrue(schema)
        self.assertTrue(any("paid_before_delivered" in i and "ask" in i for i in deal), deal)

    def test_a_malformed_ask_fails_naming_the_row(self):
        for bad in ({"derivation": ""}, {"other": "x"}, "photos"):
            schema, deal = self.both(judged_pack(ask=bad))
            self.assertTrue(schema, bad)
            self.assertTrue(any("matched_description" in i and "ask" in i for i in deal), (bad, deal))

    def test_a_judged_row_with_no_fields_to_read_fails(self):
        schema, deal = self.both(judged_pack(proves=[]))
        self.assertTrue(schema)
        self.assertTrue(any("matched_description" in i and "proves" in i for i in deal), deal)

    def test_a_judged_row_without_a_judge_fails_and_a_judge_without_a_judged_row_fails(self):
        src = judged_pack()
        del src["judge"]
        self.assertTrue(any("judge" in i for i in deal_pack.validate_deal(src)))
        extra = copy.deepcopy(BASE)
        extra["judge"] = {"model_id": "jev-1.13.0"}
        self.assertTrue(any("judge" in i for i in deal_pack.validate_deal(extra)))

    def test_a_bad_sample_policy_or_confidence_fails(self):
        for change in ({"sample_policy": {"sales": 0, "seed": "s"}}, {"sample_policy": {"sales": 3}},
                       {"judge": {"model_id": "m", "min_confidence": 2}}):
            src = judged_pack()
            src.update(change)
            schema, deal = self.both(src)
            self.assertTrue(schema and deal, change)

    def test_the_evidence_contract_names_the_judged_row_as_model_assisted(self):
        reqs = {r["id"]: r for r in deal_pack.from_deal(judged_pack())["requirements"]}
        self.assertEqual(reqs["matched_description"]["backward_verdict"], "MODEL-ASSISTED")
        self.assertEqual(reqs["paid_before_delivered"]["backward_verdict"], "DETERMINISTIC")


if __name__ == "__main__":
    unittest.main()
