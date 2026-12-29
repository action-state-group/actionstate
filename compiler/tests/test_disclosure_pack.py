"""A `scope.kind: disclosure` pack (compiler/disclosure_pack.py, evidencebook-skills#949).
The compiled member against evidencebook's own schema is checked where an
evidencebook checkout is at hand (examples/ard/tests/test_disclosure_member.py)."""
import copy
import json
import pathlib
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
for sub in ("compiler", "judge", "compiler/studio"):
    sys.path.insert(0, str(ROOT / sub))

import rfc8785  # noqa: E402

import disclosure_pack  # noqa: E402
import pack_compile  # noqa: E402
import pack_schema  # noqa: E402

PACK = ROOT / "packs/ard-demo-disclosure"


def source():
    return pack_compile.load_source((PACK / "pack-source.yaml").read_text())


class TheShippedPack(unittest.TestCase):
    def test_it_recompiles_byte_for_byte(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = pathlib.Path(tmp) / "compiled"
            pack_compile.write_compiled(source(), PACK, out, "packs/ard-demo-disclosure/compiled")
            self.assertEqual((out / "compiled.json").read_bytes(), (PACK / "compiled/compiled.json").read_bytes())

    def test_its_catalog_entry_is_an_example_naming_the_policy_digest(self):
        entries = json.loads((ROOT / "packs/catalog.json").read_text())["packs"]
        (entry,) = [e for e in entries if e["id"] == "ard-demo-disclosure"]
        member = json.loads((PACK / "compiled/compiled.json").read_text())
        self.assertEqual((entry["label"], entry["scope"], entry["version"]), ("example", "disclosure", "0.1.0"))
        import hashlib
        self.assertEqual(entry["definition_digest"], hashlib.sha256(rfc8785.dumps(member)).hexdigest())

    def test_its_placeholders_are_marked(self):
        self.assertIn("placeholder", source()["title"])
        member = disclosure_pack.member(source())
        budgets = [t["budget"] for t in member["tiers"].values() if "budget" in t]
        self.assertEqual([b["placeholder"] for b in budgets], [True, True, True])

    def test_nobody_is_offered_the_full_history(self):
        member = disclosure_pack.member(source())
        self.assertEqual(member["tiers"]["under_contract"], {"answers": []})
        for tier in member["tiers"].values():
            self.assertNotIn("full_history", tier["answers"])


class MuseDefault(unittest.TestCase):
    """packs/muse-default-disclosure (actionstate#3195), and private_extra."""

    MUSE = ROOT / "packs/muse-default-disclosure"

    def muse(self):
        return pack_compile.load_source((self.MUSE / "pack-source.yaml").read_text())

    def test_it_lists_the_persons_private_classes_and_one_card(self):
        member = disclosure_pack.member(self.muse())
        self.assertEqual(member["private"], list(disclosure_pack.PRIVATE) +
                         ["name", "contact", "asked_of_you_log", "shop_purchases", "pre_book_history"])
        self.assertEqual({name: t["answers"] for name, t in member["tiers"].items()},
                         {"stranger": ["history_card/2"], "identified": [], "counterparty": [], "under_contract": []})

    def test_every_shipped_disclosure_pack_is_its_source_and_its_catalog_digest(self):
        entries = {e["id"]: e for e in json.loads((ROOT / "packs/catalog.json").read_text())["packs"]}
        for name in ("ard-demo-disclosure", "mesh-default-disclosure", "muse-default-disclosure"):
            with self.subTest(name):
                src = pack_compile.load_source((ROOT / f"packs/{name}/pack-source.yaml").read_text())
                self.assertEqual(disclosure_pack.compiled_bytes(src),
                                 (ROOT / f"packs/{name}/compiled/compiled.json").read_bytes())
                self.assertEqual(entries[name]["definition_digest"], disclosure_pack.policy_digest(src))

    def test_private_extra_only_adds(self):
        import jsonschema

        schema = jsonschema.Draft202012Validator(
            {**pack_schema.schema()["$defs"]["disclosure"], "$defs": pack_schema.schema()["$defs"]})
        self.assertTrue(schema.is_valid(self.muse()))
        for extra in (["amounts"], ["name", "name"], ["Name"], ["name\n"], "name", [1]):
            with self.subTest(extra=extra):
                s = self.muse()
                s["private_extra"] = extra
                self.assertTrue(any("private_extra" in i for i in pack_compile.validate_source(s, self.MUSE)))
                self.assertFalse(schema.is_valid(s))
        # there is no member that takes a class away: `private` itself is not a source member
        s = self.muse()
        s["private"] = ["name"]
        self.assertIn("private is not a disclosure pack member", pack_compile.validate_source(s, self.MUSE))


class TheMember(unittest.TestCase):
    def test_a_changed_setting_changes_the_member_and_its_digest(self):
        changed = source()
        changed["tiers"]["stranger"]["budget"]["asks"] = 4
        self.assertNotEqual(disclosure_pack.member(changed), disclosure_pack.member(source()))
        self.assertNotEqual(disclosure_pack.policy_digest(changed), disclosure_pack.policy_digest(source()))

    def test_no_tier_below_the_counterparty_lists_an_answer_or_claims_a_limit(self):
        for name in ("stranger", "identified"):
            tier = disclosure_pack.member(source())["tiers"][name]
            self.assertEqual(tier["answers"], [], name)
            self.assertIsNone(tier["budget"]["asks"], name)

    def test_no_answer_is_listed_for_the_other_party_to_a_deal(self):
        self.assertEqual(disclosure_pack.member(source())["tiers"]["counterparty"]["answers"], [])
        self.assertNotIn("other party", source()["statement"])

    def test_only_a_finite_stranger_budget_is_shared(self):
        s = source()
        s["tiers"]["stranger"]["budget"]["asks"] = 3
        self.assertTrue(disclosure_pack.member(s)["tiers"]["stranger"]["budget"]["shared"])
        s["tiers"]["stranger"]["budget"]["asks"] = None
        self.assertNotIn("shared", disclosure_pack.member(s)["tiers"]["stranger"]["budget"])

    def test_what_a_signer_must_refuse_is_refused(self):
        def tier(name, key, value):
            return lambda s: s["tiers"][name].__setitem__(key, value)

        cases = {
            "full_history": tier("counterparty", "answers", ["full_history"]),
            "above this tier's ceiling": tier("stranger", "answers", ["standard_history/5"]),
            "a" * 64: tier("identified", "answers", ["a" * 64]),  # a definition digest nothing here resolves
            "lists a name twice": tier("stranger", "answers", ["checkpoints", "checkpoints"]),
            "asks must be": tier("stranger", "budget", {"asks": 1.0, "per": "P7D"}),
            "asks must be a whole": tier("stranger", "budget", {"asks": 2 ** 53, "per": "P7D"}),
            "per must be": tier("stranger", "budget", {"asks": 3, "per": "P0D"}),
            "nonzero ISO 8601": tier("stranger", "budget", {"asks": 3, "per": "P1\u0662D"}),  # ASCII digits only
            "exactly asks and per": tier("stranger", "budget", {"asks": 3}),
            "tiers must have exactly": lambda s: s["tiers"].__setitem__("under_contract", {"answers": ["range"]}),
            "judged is not a disclosure pack member": lambda s: s.__setitem__("judged", [{}]),
            "settings is not a disclosure pack member": lambda s: s.__setitem__("settings", {}),
            "max_request_bytes": lambda s: s.__setitem__("max_request_bytes", True),
        }
        for words, change in cases.items():
            with self.subTest(words):
                s = copy.deepcopy(source())
                change(s)
                issues = pack_compile.validate_source(s, PACK)
                self.assertTrue(any(words in i for i in issues), issues)

    def test_either_commerce_card_may_be_listed_above_stranger(self):
        for name in ("identified", "counterparty"):
            for tokens in (["standard_history/5"], ["standard_history/6"], ["standard_history/5", "standard_history/6"]):
                with self.subTest(tier=name, tokens=tokens):
                    s = copy.deepcopy(source())
                    s["tiers"][name]["answers"] = tokens
                    self.assertEqual(pack_compile.validate_source(s, PACK), [])
        s = copy.deepcopy(source())
        s["tiers"]["stranger"]["answers"] = ["standard_history/6"]
        issues = pack_compile.validate_source(s, PACK)
        self.assertTrue(any("above this tier's ceiling" in i for i in issues), issues)

    def test_the_published_schema_lists_the_same_commerce_cards(self):
        import jsonschema

        schema = jsonschema.Draft202012Validator(json.loads((ROOT / "schemas/disclosure-pack.schema.json").read_text()))
        member = json.loads((PACK / "compiled/compiled.json").read_text())
        both = ["standard_history/5", "standard_history/6"]
        for name, answers, valid in (("identified", both, True), ("counterparty", both, True),
                                     ("stranger", ["standard_history/6"], False), ("identified", ["standard_history/7"], False)):
            with self.subTest(tier=name, answers=answers):
                changed = copy.deepcopy(member)
                changed["tiers"][name]["answers"] = answers
                self.assertEqual(schema.is_valid(changed), valid)

    def test_the_schema_names_the_same_members(self):
        defs = pack_schema.schema()["$defs"]["disclosure"]
        self.assertEqual(set(defs["properties"]), disclosure_pack.TOP_KEYS)
        self.assertEqual(set(defs["properties"]["tiers"]["properties"]), set(disclosure_pack.CEILING))


if __name__ == "__main__":
    unittest.main()
