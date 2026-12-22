"""admission-retail@1 (evidencebook#1715): the retail rules pack a person approves once,
and the compiler's admission additions it needs (docs/design/retail-rules-pack.md sections
3 and 4): the deal row source and its two predicates, on_unread "no_card", and a tier with
an empty max_decade. The pack's decisions are the Go and Rust evaluators'; they decide the
fixtures (vectors/engine/admission/v0/admission-retail-1.0.0). This file holds the source,
the compiled artifacts, the vector copy, the accept table and the lint."""
import hashlib
import json
import pathlib
import re
import sys
import unittest

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(REPO_ROOT / "compiler"), str(REPO_ROOT / "judge")]

import yaml  # noqa: E402

import admission_pack  # noqa: E402
import evidence_contract as ec  # noqa: E402
import pack_compile  # noqa: E402

RETAIL = REPO_ROOT / "packs/admission-retail"
VECTOR = REPO_ROOT / "vectors/engine/admission/v0/admission-retail-1.0.0"
CURRENCY_GO = REPO_ROOT / "internal/plugin/currency/currency.go"
# The evaluator input's members (admission pack profile v0 section 5), with the deal
# source's payment and buyer_limit.
INPUT_KEYS = {"now", "amount", "currency", "platform", "card", "selection", "own", "operator", "vouches",
              "subject", "judged", "asks", "asks_made", "stake", "payment", "buyer_limit"}


def text():
    return (RETAIL / "pack-source.yaml").read_text()


def load(t):
    return yaml.safe_load(t)


def iso_codes():
    """Every code internal/plugin/currency.MinorUnits knows: the codes whose amount
    dealprofile.AssetScale can read, besides BTC."""
    src = CURRENCY_GO.read_text()
    exceptions = src[src.index("var minorUnitExceptions"):src.index("const twoDecimalCurrencies")]
    two = src[src.index("const twoDecimalCurrencies"):]
    return set(re.findall(r'"([A-Z]{3})":\s*\d', exceptions)) | set(re.findall(r"\b[A-Z]{3}\b", two))


def cases():
    return json.loads((RETAIL / "fixtures/cases.json").read_text())


class RetailPack(unittest.TestCase):
    def setUp(self):
        self.pack = load(text())
        self.rows = {r["id"]: r for r in self.pack["rows"]}

    def test_validates(self):
        self.assertEqual(pack_compile.validate_source(self.pack), [])

    def test_the_committed_artifact_is_the_compiled_source(self):
        self.assertEqual((RETAIL / "compiled/pack-definition.json").read_bytes(), admission_pack.compiled_bytes(self.pack))
        self.assertEqual((RETAIL / "compiled/contract.json").read_bytes(), ec.to_bytes(admission_pack.from_admission(self.pack)))

    def test_the_vector_copy_is_the_pack(self):
        # The Go and Rust evaluators decide the copy; it must be these bytes.
        prov = json.loads((VECTOR / "PROVENANCE.json").read_text())
        for name, src in (("pack-definition.json", RETAIL / "compiled/pack-definition.json"),
                          ("cases.json", RETAIL / "fixtures/cases.json")):
            self.assertEqual((VECTOR / name).read_bytes(), src.read_bytes(), name)
            self.assertEqual(prov["files"][name], hashlib.sha256(src.read_bytes()).hexdigest(), name)

    def test_the_catalog_lists_it(self):
        catalog = json.loads((REPO_ROOT / "packs/catalog.json").read_text())
        entry = next(p for p in catalog["packs"] if p["path"] == "packs/admission-retail")
        self.assertEqual((entry["id"], entry["scope"]), ("asg/admission_retail/1.0.0", "admission"))
        digest = hashlib.sha256((RETAIL / "compiled/pack-definition.json").read_bytes()).hexdigest()
        self.assertEqual(entry["definition_digest"], digest)

    def test_accept_is_every_iso_code_and_btc(self):
        # Each ISO 4217 code with minor units is its own band in major units, never converted;
        # BTC is counted in sat (design note section 3).
        codes = iso_codes()
        self.assertGreater(len(codes), 150)
        want = {c: {"band": c, "scale": 0} for c in codes} | {"BTC": {"band": "sat", "scale": 8}}
        self.assertEqual(self.pack["accept"], want)

    def test_the_tiers(self):
        t0, t1, t2 = self.pack["tiers"]
        # T0 holds only a free deal; T1 is under $10 or under 10,000 sat; T2 holds every ISO
        # band at the profile's highest decade, so the buyer's limit is the only cap.
        self.assertEqual((t0["id"], t0["max_decade"]), ("T0", {}))
        self.assertEqual((t1["id"], t1["max_decade"]), ("T1", {"sat": 3, "USD": 0}))
        self.assertEqual(t2["id"], "T2")
        self.assertEqual(t2["max_decade"], {c: admission_pack.DECADE_MAX for c in iso_codes()})
        # The largest safe price_minor in the smallest minor unit is far below decade 60.
        self.assertLess(len(str(2 ** 53 - 1)), admission_pack.DECADE_MAX)

    def test_only_the_person_lists_and_rulings_decide_no(self):
        # Point 3: the deny list and the person's own rulings in 180 days; the pack names no shop.
        no = {r["id"] for r in self.pack["rows"] if r["on_fail"] == "NO"}
        self.assertEqual(no, {"deny-list", "adverse-adjudication"})
        self.assertEqual(self.rows["adverse-adjudication"]["params"], {"window_days": 180})
        checks = {r["check"] for r in self.pack["rows"]}
        self.assertNotIn("operator.allow_listed", checks)
        # No row counts settled deals: Steven's yes drops the 3-deal condition.
        self.assertNotIn("own.settled", checks)

    def test_the_deal_rows(self):
        # Point 1: the buyer's own limit from T1; point 2: a refundable card from T2 ($10).
        self.assertEqual((self.rows["buyer-limit"]["check"], self.rows["buyer-limit"]["from"]), ("deal.within_buyer_limit", "T1"))
        self.assertEqual((self.rows["refundable-card"]["check"], self.rows["refundable-card"]["from"]), ("deal.refundable_card", "T2"))
        for r in ("buyer-limit", "refundable-card"):
            self.assertEqual((self.rows[r]["source"], self.rows[r]["on_fail"]), ("deal", "LIMIT"))

    def test_every_card_row_records_no_card_and_none_asks(self):
        # Point 7: a card that is shown still limits; one that is not is recorded.
        card = [r for r in self.pack["rows"] if r["source"] == "card"]
        self.assertEqual({r["id"] for r in card}, {"card-verified", "card-fresh", "disputes-against"})
        for r in card:
            self.assertEqual((r.get("on_unread"), r.get("ask"), r["on_fail"]), ("no_card", None, "LIMIT"), r["id"])
        self.assertEqual(self.pack["budget"]["max_asks"], 0)
        self.assertNotIn("ASK", self.pack["outcomes"])

    def test_the_contract_says_what_no_card_does(self):
        reqs = {r["id"]: r for r in admission_pack.from_admission(self.pack)["requirements"]}
        self.assertIn("when no card was received, recorded, deciding nothing", reqs["card-verified"]["evidence_rule"])


class RetailFixtures(unittest.TestCase):
    def test_every_case_is_well_formed(self):
        doc = cases()
        self.assertEqual(doc["pack"], "asg/admission_retail/1.0.0")
        names = [c["case"] for c in doc["cases"]]
        self.assertEqual(len(names), len(set(names)))
        for c in doc["cases"]:
            self.assertLessEqual(set(c["input"]), INPUT_KEYS, c["case"])
            self.assertLessEqual(set(c["input"]["payment"]), {"rail", "refundable"}, c["case"])
            self.assertIn(c["expected"]["verdict"], ("GO", "LIMIT", "NO"), c["case"])

    def test_point_8_is_covered(self):
        # Steven's acceptance point 8: a card order above $10 is admitted, the same order by
        # Lightning is not, and one over the buyer's own limit is not.
        by = {c["case"]: c for c in cases()["cases"]}
        card = by["card-40-within-limit-no-card-goes"]
        lightning = by["lightning-40-is-not-admitted"]
        over = by["card-40-over-limit-30-is-not-admitted"]
        self.assertEqual(card["expected"]["verdict"], "GO")
        self.assertEqual((card["input"]["amount"], card["input"]["payment"]), ("40", {"rail": "card", "refundable": True}))
        self.assertEqual(lightning["input"]["payment"]["rail"], "lightning")
        self.assertEqual(lightning["input"]["amount"], card["input"]["amount"])
        self.assertEqual(over["input"]["buyer_limit"], {"amount": "30", "currency": "USD"})
        for c in (lightning, over):
            self.assertEqual(c["expected"]["verdict"], "LIMIT", c["case"])


class Lint(unittest.TestCase):
    """The compiler refuses what the evaluators' loaders refuse
    (vectors/engine/admission/v0/refusals.json), and accepts what they accept."""

    def issues(self, old, new):
        t = text()
        self.assertIn(old, t)
        return pack_compile.validate_source(load(t.replace(old, new, 1)))

    def assertRefused(self, old, new, want):
        issues = self.issues(old, new)
        self.assertTrue(any(want in i for i in issues), issues)

    def test_no_card_only_on_a_card_row(self):
        self.assertRefused("    check: own.no_conflicting\n    from: T1\n    on_fail: \"LIMIT\"\n",
                           "    check: own.no_conflicting\n    from: T1\n    on_fail: \"LIMIT\"\n    on_unread: \"no_card\"\n",
                           'only a card row may carry on_unread "no_card"')

    def test_record_still_only_on_the_lost_disputes_row(self):
        self.assertRefused("    check: card.verified\n    from: T1\n    on_fail: \"LIMIT\"\n    on_unread: \"no_card\"\n",
                           "    check: card.verified\n    from: T1\n    on_fail: \"LIMIT\"\n    on_unread: \"record\"\n",
                           'only a card.disputes_against row may carry on_unread "record"')

    def test_on_unread_takes_only_its_two_values(self):
        self.assertRefused('    on_unread: "no_card"\n', '    on_unread: "skip"\n', 'on_unread must be "record" or "no_card"')

    def test_no_card_never_asks(self):
        self.assertRefused('    on_unread: "no_card"\n', '    on_unread: "no_card"\n    ask: {derivation: standard_history/1}\n',
                           "a row with on_unread carries no ask")

    def test_no_card_only_on_a_limit_row(self):
        self.assertRefused('    check: card.verified\n    from: T1\n    on_fail: "LIMIT"\n',
                           '    check: card.verified\n    from: T1\n    on_fail: "record"\n',
                           "only a LIMIT row may carry on_unread")

    def test_a_deal_row_may_not_decide_no(self):
        self.assertRefused('    check: deal.refundable_card\n    from: T2\n    on_fail: "LIMIT"\n',
                           '    check: deal.refundable_card\n    from: T2\n    on_fail: "NO"\n',
                           "a deal row may not decide NO")

    def test_a_deal_check_reads_the_deal_source(self):
        self.assertRefused("    source: deal\n    check: deal.within_buyer_limit\n",
                           "    source: card\n    check: deal.within_buyer_limit\n",
                           "check deal.within_buyer_limit reads deal, not card")

    def test_the_deal_checks_take_no_params(self):
        self.assertRefused("    check: deal.refundable_card\n", "    check: deal.refundable_card\n    params: {max: 1}\n",
                           "takes no params.max")

    def test_an_empty_max_decade_compiles_to_an_empty_object(self):
        # The pack's T0: the evaluators' loaders accept it, so the compiler writes it as is.
        compiled = json.loads(admission_pack.compiled_bytes(load(text())))
        self.assertEqual(compiled["tiers"][0], {"id": "T0", "max_decade": {}})

    def test_a_row_may_not_limit_from_an_empty_lowest_tier(self):
        self.assertRefused("    check: own.no_conflicting\n    from: T1\n", "    check: own.no_conflicting\n    from: T0\n",
                           "a row from the lowest tier cannot LIMIT")


if __name__ == "__main__":
    unittest.main()
