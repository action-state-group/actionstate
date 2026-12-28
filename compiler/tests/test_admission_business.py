"""admission-business@1 (actionstate#3836): the rules pack for a business order paid by
invoice. This file holds the source and its lint; the Go and Rust evaluators decide the
fixtures."""
import hashlib
import json
import pathlib
import sys
import unittest

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(REPO_ROOT / "compiler"), str(REPO_ROOT / "judge")]

import yaml  # noqa: E402

import admission_pack  # noqa: E402
import evidence_contract as ec  # noqa: E402
import pack_compile  # noqa: E402

BUSINESS = REPO_ROOT / "packs/admission-business"
RETAIL = REPO_ROOT / "packs/admission-retail"
VECTOR = REPO_ROOT / "vectors/engine/admission/v0/admission-business-1.0.0"


def load(pack):
    return yaml.safe_load((pack / "pack-source.yaml").read_text())


class BusinessPack(unittest.TestCase):
    def setUp(self):
        self.pack = load(BUSINESS)
        self.rows = {r["id"]: r for r in self.pack["rows"]}

    def test_validates(self):
        self.assertEqual(pack_compile.validate_source(self.pack), [])

    def test_the_committed_artifact_is_the_compiled_source(self):
        self.assertEqual((BUSINESS / "compiled/pack-definition.json").read_bytes(), admission_pack.compiled_bytes(self.pack))
        self.assertEqual((BUSINESS / "compiled/contract.json").read_bytes(), ec.to_bytes(admission_pack.from_admission(self.pack)))

    def test_the_vector_copy_is_the_pack(self):
        prov = json.loads((VECTOR / "PROVENANCE.json").read_text())
        for name, src in (("pack-definition.json", BUSINESS / "compiled/pack-definition.json"),
                          ("cases.json", BUSINESS / "fixtures/cases.json")):
            self.assertEqual((VECTOR / name).read_bytes(), src.read_bytes(), name)
            self.assertEqual(prov["files"][name], hashlib.sha256(src.read_bytes()).hexdigest(), name)

    def test_a_priced_order_needs_an_invoice_with_a_term(self):
        row = self.rows["invoice-with-term"]
        self.assertEqual((row["check"], row["from"], row["on_fail"]), ("deal.invoice_with_term", "T1", "LIMIT"))
        self.assertNotIn("refundable-card", self.rows)
        self.assertEqual(self.pack["tiers"][0], {"id": "T0", "max_decade": {}})

    def test_it_accepts_the_retail_currencies(self):
        self.assertEqual(self.pack["accept"], load(RETAIL)["accept"])


if __name__ == "__main__":
    unittest.main()
