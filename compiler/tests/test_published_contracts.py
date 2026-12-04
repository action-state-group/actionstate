"""scripts/published_contracts.py: where a published Evidence Contract lives, and the dates a Result
copies from it (AAC spec/evidence-result-v0.md section 4.3, #799).

    python3 -m unittest discover -s tests -p 'test_published_contracts.py'
"""
import importlib.util
import json
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
sys.path.insert(0, str(ROOT / "scripts" / "studio"))

import jsonschema  # noqa: E402

import published_contracts as pc  # noqa: E402

EU = "eu-ai-act-obligations"
SCHEMA = jsonschema.Draft202012Validator(json.loads((ROOT / "tests" / "fixtures" / "evidence-result-v0.json").read_text()))


class RealContracts(unittest.TestCase):
    """The exact version is read: the dates of one version never stand in for another's."""

    def test_0_5_1_dates_the_art26_11_pair_and_leaves_the_undated_rows_out(self):
        dates = pc.requirement_dates(f"{EU}@0.5.1")
        self.assertEqual(dates["art26_11.ai_decision_notice"], "2027-12-02")
        self.assertEqual(dates["art26_11.eu_26_11"], "2027-12-02")
        self.assertEqual(dates["art5d.eu_05d"], "2026-12-02")
        self.assertEqual(len(dates), 30)
        contract = json.loads((pc.CONTRACTS_DIR / EU / "0.5.1.json").read_text())
        undated = {r["id"] for r in contract["requirements"]} - set(dates)
        self.assertEqual(len(undated), 6)  # the practice and airline-rule rows cite no article

    def test_0_4_0_has_its_own_rows_and_0_3_0_none(self):
        self.assertEqual(pc.requirement_dates(f"{EU}@0.4.0")["art26.allowed_action_rules"], "2027-12-02")
        self.assertNotIn("art26.allowed_action_rules", pc.requirement_dates(f"{EU}@0.5.1"))
        # 0.3.0 has the same row ids, undated: reading it must not borrow a later version's dates.
        self.assertEqual(pc.requirement_dates(f"{EU}@0.3.0"), {})

    def test_an_undated_published_contract_has_no_dates(self):
        for ref in ("inference-deals@0.1.4", "airline-support-outcomes@1.6.1", "tau2-airline-no-judge@2"):
            self.assertEqual(pc.requirement_dates(ref), {}, ref)

    def test_a_ref_with_no_published_contract_and_no_dated_sibling_has_no_dates(self):
        # A report spec, a terms pack or a test contract that is not under contracts/, and the "@1"
        # placeholder of a compiled pack with no contract_ref (result_v0.resolve_contract_ref).
        for ref in ("sticker-sale@0.1.2", "asg/everyday-rules@0.2.0", "airline-support-outcomes@9.0.0",
                    "tau2-outcomes/v1@1", "contract@1.0.0", None, ""):
            self.assertEqual(pc.requirement_dates(ref), {}, ref)

    def test_a_wrong_version_of_a_dated_contract_is_refused_never_read_undated(self):
        for ref in (f"{EU}@0.5.99", f"{EU}@v0.5.1"):
            with self.assertRaisesRegex(pc.PublishedContractError, "not published", msg=ref):
                pc.requirement_dates(ref)

    def test_a_ref_that_is_not_id_at_version_is_refused(self):
        # The schema's contract_ref shape, whether or not any version of the id is published or dated.
        for ref in ("eu-ai-act-obligations", "@0.5.1", "@", f"{EU}@0.5.1 ", f"{EU}@", f"{EU}@0.5@1", f"{EU}@@0.5.1",
                    "not-published@1@2", "not published@1", "x@1\n"):
            with self.assertRaisesRegex(pc.PublishedContractError, "is not <id>@<version>", msg=ref):
                pc.requirement_dates(ref)


class AFolderOfContracts(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)

    def write(self, id_, version, requirements, as_id=None, as_version=None):
        path = pc.published_path(id_, version, self.root)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps({"id": as_id or id_, "version": as_version or version,
                                    "requirements": requirements}))

    def test_any_profile_with_a_dated_clause_is_dated(self):
        self.write("x", "1", [
            {"id": "a", "profile": "obligation", "clause": {"instrument": "i", "article": "1", "effective_from": "2027-01-01"}},
            {"id": "b", "profile": "outcome", "clause": {"instrument": "i", "article": "2", "effective_from": "2028-01-01"}},
            {"id": "c", "profile": "obligation", "clause": {"instrument": "i", "article": "3"}},
            {"id": "d", "profile": "outcome"}])
        self.assertEqual(pc.requirement_dates("x@1", self.root), {"a": "2027-01-01", "b": "2028-01-01"})

    def test_a_present_but_empty_date_is_kept_for_the_caller_to_refuse(self):
        self.write("z", "1", [{"id": "a", "profile": "obligation",
                               "clause": {"instrument": "i", "article": "1", "effective_from": ""}}])
        self.assertEqual(pc.requirement_dates("z@1", self.root), {"a": ""})

    def test_is_published(self):
        self.write("x", "1", [])
        self.assertTrue(pc.is_published("x@1", self.root))
        for ref in ("x@2", "x", "@1", None, "a b@1", "x@1@2"):
            self.assertFalse(pc.is_published(ref, self.root), ref)

    def test_a_file_that_holds_another_contract_is_refused(self):
        self.write("x", "2", [], as_version="3")
        with self.assertRaisesRegex(pc.PublishedContractError, "holds x@3, not x@2"):
            pc.requirement_dates("x@2", self.root)

    def test_an_unpublished_version_beside_an_undated_one_has_no_dates(self):
        self.write("y", "1", [{"id": "a", "profile": "outcome"}])
        self.assertEqual(pc.requirement_dates("y@2", self.root), {})

    def test_the_path_keeps_to_the_folder(self):
        self.assertEqual(pc.published_path("asg/everyday-rules", "0.2.0", self.root),
                         self.root / "asg" / "everyday-rules" / "0.2.0.json")
        for id_, version in (("..", "1"), ("x", ".."), ("a b", "1"), ("x", "1/2"), ("", "1")):
            with self.assertRaises(pc.PublishedContractError, msg=(id_, version)):
                pc.published_path(id_, version, self.root)


class ProducersCopyTheDate(unittest.TestCase):
    """The producers that pass no date of their own copy it all the same through result_v0's builders,
    at their real entry points, for the contract_ref they cite (#799): a report spec
    (report_spec.build_documents), a deal terms pack (studio terms.build_result) and the terms pack
    report (demo/terms-pack-report/evaluator.py evaluate). None of their shipped contracts is dated, so
    each test publishes a dated one under the producer's own contract_ref in a folder of its own."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        patcher = mock.patch.object(pc, "CONTRACTS_DIR", self.root)
        patcher.start()
        self.addCleanup(patcher.stop)

    def publish(self, ref, ids, dated, date):
        id_, _, version = ref.partition("@")
        path = pc.published_path(id_, version, self.root)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps({"id": id_, "version": version, "requirements": [
            dict({"id": i, "profile": "outcome"},
                 **({"clause": {"instrument": "t", "article": "1", "effective_from": date}} if i == dated else {}))
            for i in ids]}))

    def assert_later(self, doc, ref, dated, date, later):
        SCHEMA.validate(doc)
        claims = [c for c in doc["claims"] if c["requirement_ref"] == dated]
        self.assertTrue(claims)
        for c in doc["claims"]:
            self.assertEqual(c["contract_ref"], ref)
            self.assertEqual(c.get("applies_from"), date if c["requirement_ref"] == dated else None, c["id"])
        in_buckets = {i for ids in doc["aggregate"]["buckets"].values() for i in ids}
        for c in claims:
            self.assertEqual(c["id"] in in_buckets, not later, c["id"])
        self.assertEqual(doc["aggregate"]["coverage"].get("not_yet_in_force"), len(claims) if later else None)

    def test_a_report_spec(self):
        import report_spec
        spec = {"id": "test-spec", "version": 1, "title": "Test report",
                "sources": [{"name": "conversations", "kind": "case"}],
                "claims": [{"id": "has_activity", "kind": "forall", "source": "conversations",
                            "assert": "tool_call_count > 0"}]}
        rows = {"conversations": [{"day": "2026-09-23", "__capsule_id": "c1" * 32, "tool_call_count": 2}]}
        self.publish("test-spec@1", ["has_activity"], "has_activity", "2026-09-26")
        for generated_at, later in (("2026-09-25T00:00:00Z", True), ("2026-09-26T00:00:00Z", False)):
            docs, _ = report_spec.build_documents(spec, rows, generated_at)
            self.assert_later(docs["2026-09-23"], "test-spec@1", "has_activity", "2026-09-26", later)

    def test_a_deal_terms_pack(self):
        import terms
        source = terms.load_pack(ROOT / "packs" / "sticker-sale" / "pack-source.yaml")
        deals = terms.load_deals(ROOT / "tests" / "fixtures" / "sticker-sale" / "trades.json")
        ref = f"{source['pack_id']}@{source['pack_version']}"
        ids = [r["id"] for r in source["rows"]]
        self.publish(ref, ids, ids[0], "2026-11-05")
        for generated_at, later in (("2026-11-04T12:00:00Z", True), ("2026-11-05T00:00:00Z", False)):
            self.assert_later(terms.build_result(source, deals, generated_at, False), ref, ids[0], "2026-11-05", later)

    def test_the_terms_pack_report(self):
        spec = importlib.util.spec_from_file_location("terms_pack_evaluator",
                                                      ROOT / "demo" / "terms-pack-report" / "evaluator.py")
        evaluator = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(evaluator)
        pack = json.loads((ROOT / "packs" / "goose-record-keeping" / "pack.json").read_text())
        ids = [c["id"] for c in pack["clauses"]]
        self.publish(pack["contract_ref"], ids, ids[0], "2026-11-24")
        inputs = {"response": "b" * 64, "derivation": evaluator.canonical_digest(pack), "anchor": "a" * 64,
                  "proven": True, "records": []}
        for generated_at, later in (("2026-11-23T00:00:00Z", True), ("2026-11-24T00:00:00Z", False)):
            self.assert_later(evaluator.evaluate(pack, inputs, generated_at), pack["contract_ref"], ids[0], "2026-11-24",
                              later)


if __name__ == "__main__":
    unittest.main()
