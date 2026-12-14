"""compiler/published_contracts.py: where a published Evidence Contract lives, and the dates a Result
copies from it (AAC spec/evidence-result-v0.md section 4.3, #799).

    python3 -m unittest discover -s tests -p 'test_published_contracts.py'
"""
import hashlib
import importlib.util
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
sys.path.insert(0, str(ROOT / "compiler" / "studio"))

import jsonschema  # noqa: E402

import published_contracts as pc  # noqa: E402
import result_v0  # noqa: E402

EU = "eu-ai-act-obligations"
SCHEMA = jsonschema.Draft202012Validator(json.loads((ROOT / "vectors" / "skills" / "evidence-result-v0.json").read_text()))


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
        # A report spec, a terms pack or a test contract that is not under compiler/contracts/, and the "@1"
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
    report (examples/terms-pack-report/evaluator.py evaluate). None of their shipped contracts is dated, so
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
        deals = terms.load_deals(ROOT / "vectors" / "skills" / "sticker-sale" / "trades.json")
        ref = f"{source['pack_id']}@{source['pack_version']}"
        ids = [r["id"] for r in source["rows"]]
        self.publish(ref, ids, ids[0], "2026-11-05")
        for generated_at, later in (("2026-11-04T12:00:00Z", True), ("2026-11-05T00:00:00Z", False)):
            self.assert_later(terms.build_result(source, deals, generated_at, False), ref, ids[0], "2026-11-05", later)

    def test_the_terms_pack_report(self):
        spec = importlib.util.spec_from_file_location("terms_pack_evaluator",
                                                      ROOT / "examples" / "terms-pack-report" / "evaluator.py")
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



def _judged_packs():
    """The compiled judged packs in packs/ (clauses and a judge): the ones an outcome page is built for."""
    for path in sorted((ROOT / "packs").glob("*/compiled/compiled.json")):
        spec = json.loads(path.read_text())
        if "clauses" in spec and "judge" in spec:
            yield path, spec


class Handoff(unittest.TestCase):
    """handoff: the published contract an outcome page build is given (capsule-viewer#1044)."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = pathlib.Path(tmp.name)
        self.root = self.dir / "contracts"
        self.ctl = self.capsulectl("Flags:\n      --contract string   x\n      --contract-digest string   y\n")

    def capsulectl(self, help_text, code=0, name="capsulectl"):
        path = self.dir / name
        path.write_text(f"#!/bin/sh\ncat <<'EOF'\n{help_text}EOF\nexit {code}\n")
        path.chmod(0o755)
        return str(path)

    def spec(self, informational=(), ref="pack@1.0.0"):
        clauses = [{"id": c} for c in ("a", "b")]
        for c in clauses:
            if c["id"] in informational:
                c["requirement_tier"] = "informational"
        return {"contract": "pack/v1", "contract_ref": ref, "clauses": clauses, "judge": {"model_id": "m"}}

    def publish(self, tiers, ref="pack@1.0.0", raw=None):
        id_, _, version = ref.partition("@")
        path = pc.published_path(id_, version, self.root)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(raw if raw is not None else json.dumps(
            {"id": id_, "version": version, "requirements": [{"id": r, "tier": t} for r, t in tiers.items()]}).encode())
        return path

    def handoff(self, spec, ctl=None):
        return pc.handoff(spec, ctl or self.ctl, self.dir / "run", self.root)

    def test_a_published_contract_is_handed_over_as_a_snapshot_with_its_file_digest(self):
        path = self.publish({"a": "must_have", "b": "informational"})
        out = self.handoff(self.spec(informational=("b",)))
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        snapshot = pathlib.Path(out["args"][1])
        self.assertEqual(out["args"], ["--contract", str(snapshot), "--contract-digest", digest])
        self.assertEqual((out["contract_ref"], out["sha256"], out["notice"]), ("pack@1.0.0", digest, None))
        self.assertEqual(snapshot.read_bytes(), path.read_bytes())
        # A change to the published file after the check never reaches the build: it reads the snapshot.
        path.write_text("{}")
        self.assertEqual(hashlib.sha256(snapshot.read_bytes()).hexdigest(), digest)

    def test_the_digest_is_of_the_files_bytes_not_a_canonical_form(self):
        raw = b'{"version": "1.0.0", "id": "pack",\n "requirements": [{"tier": "must_have", "id": "a"}, {"id": "b", "tier": "must_have"}]}\n'
        self.publish({}, raw=raw)
        self.assertEqual(self.handoff(self.spec())["sha256"], hashlib.sha256(raw).hexdigest())

    def test_no_published_contract_builds_untiered_without_probing(self):
        out = self.handoff(self.spec(), ctl=str(self.dir / "absent"))
        self.assertEqual(out, {"args": [], "contract_ref": "pack@1.0.0", "sha256": None, "notice": None})

    def test_an_informational_rule_with_no_published_contract_is_refused(self):
        with self.assertRaisesRegex(pc.PublishedContractError, "marks b informational, and no contract is published"):
            self.handoff(self.spec(informational=("b",)))

    def test_a_contract_that_disagrees_with_the_pack_is_refused(self):
        cases = {
            "tiers": ({"a": "must_have", "b": "informational"}, None, r"b \(must_have in the pack, informational"),
            "a requirement the pack lacks": ({"a": "must_have", "b": "must_have", "c": "must_have"}, None,
                                             r"only in the contract \['c'\]"),
            "a requirement the contract lacks": ({"a": "must_have"}, None, r"only in the pack \['b'\]"),
            "no tier": (None, b'{"id": "pack", "version": "1.0.0", "requirements": [{"id": "a"}, {"id": "b", "tier": "must_have"}]}',
                        "has tier None"),
            "another tier": (None, b'{"id": "pack", "version": "1.0.0", "requirements": [{"id": "a", "tier": "nice"}, {"id": "b", "tier": "must_have"}]}',
                             "has tier 'nice'"),
            "a duplicate": (None, b'{"id": "pack", "version": "1.0.0", "requirements": [{"id": "a", "tier": "must_have"}, {"id": "a", "tier": "must_have"}]}',
                            "listed twice"),
            "another ref": (None, b'{"id": "pack", "version": "2.0.0", "requirements": []}', "holds pack@2.0.0, not pack@1.0.0"),
            "not JSON": (None, b"{", "is not strict UTF-8 JSON"),
            "no requirements": (None, b'{"id": "pack", "version": "1.0.0"}', "no requirements list"),
            "NaN": (None, b'{"id": "pack", "version": "1.0.0", "requirements": [{"id": "a", "tier": "must_have", "x": NaN}, {"id": "b", "tier": "must_have"}]}',
                    "NaN is not a JSON value"),
            "not UTF-8": (None, b'{"id": "pack", "version": "1.0.0", "requirements": [], "s": "\xff"}', "not strict UTF-8 JSON"),
        }
        for name, (tiers, raw, message) in cases.items():
            with self.subTest(name):
                self.publish(tiers or {}, raw=raw)
                with self.assertRaisesRegex(pc.PublishedContractError, message):
                    self.handoff(self.spec())

    def test_a_version_that_is_a_number_is_refused_though_it_reads_as_the_ref(self):
        self.publish({}, ref="pack@1", raw=b'{"id": "pack", "version": 1, "requirements": '
                                          b'[{"id": "a", "tier": "must_have"}, {"id": "b", "tier": "must_have"}]}')
        with self.assertRaisesRegex(pc.PublishedContractError, "id or version as other than a string"):
            self.handoff(self.spec(ref="pack@1"))

    def test_a_compiled_pack_that_could_be_read_two_ways_is_refused(self):
        spec = self.spec(informational=("b",))
        spec["clauses"].append({"id": "b"})  # an informational clause, then the same id unmarked
        with self.assertRaisesRegex(pc.PublishedContractError, "lists b more than once"):
            self.handoff(spec)
        spec = self.spec()
        spec["clauses"][0]["requirement_tier"] = "nice_to_have"
        with self.assertRaisesRegex(pc.PublishedContractError, "gives a a requirement_tier that is not one of"):
            self.handoff(spec)

    def test_a_contract_file_that_is_a_link_or_not_a_regular_file_is_refused(self):
        outside = self.dir / "elsewhere" / "1.0.0.json"
        outside.parent.mkdir()
        outside.write_text(json.dumps({"id": "pack", "version": "1.0.0", "requirements": [
            {"id": "a", "tier": "must_have"}, {"id": "b", "tier": "must_have"}]}))
        path = pc.published_path("pack", "1.0.0", self.root)
        path.parent.mkdir(parents=True)
        for name, make in (("a link to a file elsewhere", lambda: path.symlink_to(outside)),
                           ("a dangling link, never read as unpublished", lambda: path.symlink_to(self.dir / "absent.json")),
                           ("a pipe", lambda: os.mkfifo(path)),
                           ("a linked folder on the way", lambda: (path.parent.rmdir(), path.parent.symlink_to(outside.parent)))):
            with self.subTest(name):
                make()
                with self.assertRaisesRegex(pc.PublishedContractError, "regular file inside"):
                    self.handoff(self.spec())
                if path.parent.is_symlink():
                    path.parent.unlink()
                    path.parent.mkdir()
                else:
                    path.unlink()

    def test_a_contracts_folder_that_is_a_link_is_refused(self):
        elsewhere = self.dir / "elsewhere"
        pc.published_path("pack", "1.0.0", elsewhere).parent.mkdir(parents=True)
        pc.published_path("pack", "1.0.0", elsewhere).write_text(json.dumps({"id": "pack", "version": "1.0.0", "requirements": [
            {"id": "a", "tier": "must_have"}, {"id": "b", "tier": "must_have"}]}))
        self.root.symlink_to(elsewhere)
        with self.assertRaisesRegex(pc.PublishedContractError, "regular file inside"):
            self.handoff(self.spec())

    def test_each_call_writes_a_snapshot_of_its_own_and_a_write_failure_is_a_refusal(self):
        self.publish({"a": "must_have", "b": "must_have"})
        first, second = self.handoff(self.spec())["args"][1], self.handoff(self.spec())["args"][1]
        self.assertNotEqual(first, second)
        blocked = self.dir / "a-file"
        blocked.write_text("")
        with self.assertRaisesRegex(pc.PublishedContractError, "cannot write the contract's snapshot"):
            pc.handoff(self.spec(), self.ctl, blocked / "run", self.root)

    def test_a_capsulectl_without_contract_builds_untiered_or_is_refused_when_a_rule_is_informational(self):
        old = self.capsulectl("Flags:\n      --charts string\n      --contract-digest string\n", name="old")
        self.publish({"a": "must_have", "b": "must_have"})
        out = self.handoff(self.spec(), ctl=old)
        self.assertEqual(out["args"], [])
        self.assertIn("has no --contract; the page is built without pack@1.0.0's tiers", out["notice"])
        self.publish({"a": "must_have", "b": "informational"})
        with self.assertRaisesRegex(pc.PublishedContractError, "has no --contract, so the page would count b"):
            self.handoff(self.spec(informational=("b",)), ctl=old)

    def test_a_flag_named_only_in_a_description_does_not_count(self):
        prose = self.capsulectl("Flags:\n      --charts string   unlike --contract, draws views\n", name="prose")
        self.assertFalse(pc.builds_with_contract(prose))
        self.assertTrue(pc.builds_with_contract(self.ctl))

    def test_a_probe_that_cannot_run_or_fails_is_refused_never_read_as_old(self):
        self.publish({"a": "must_have", "b": "must_have"})
        for ctl in (str(self.dir / "absent"), self.capsulectl("plugin failed\n", code=1, name="broken")):
            with self.subTest(ctl), self.assertRaises(pc.PublishedContractError):
                self.handoff(self.spec(), ctl=ctl)

    def test_the_cli_prints_the_flags_or_refuses_with_exit_2(self):
        spec_path = self.dir / "compiled.json"
        spec_path.write_text(json.dumps(self.spec(informational=("b",), ref="tau2-outcomes/v1@1")))
        proc = subprocess.run([sys.executable, str(ROOT / "compiler" / "published_contracts.py"), "handoff",
                               "--spec", str(spec_path), "--capsulectl", self.ctl, "--snapshot-dir", str(self.dir / "run")],
                              capture_output=True, text=True)
        self.assertEqual(proc.returncode, 2, proc.stdout)
        self.assertIn("no contract is published for tau2-outcomes/v1@1", proc.stderr)
        spec_path.write_text(json.dumps({"contract": "tau2-airline-outcomes/v1", "clauses": [{"id": "a"}], "judge": {}}))
        proc = subprocess.run([sys.executable, str(ROOT / "compiler" / "published_contracts.py"), "handoff",
                               "--spec", str(spec_path), "--capsulectl", self.ctl, "--snapshot-dir", str(self.dir / "run")],
                              capture_output=True, text=True)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(json.loads(proc.stdout)["args"], [])

    def test_every_judged_pack_in_this_repository_resolves(self):
        tiered = {}
        for path, spec in _judged_packs():
            with self.subTest(str(path)):
                ref, published, raw = pc.published_contract(spec)
                self.assertEqual(ref, result_v0.resolve_contract_ref(spec))
                tiered[ref] = raw is not None
        self.assertTrue(tiered["airline-support-outcomes@1.6.1"])
        self.assertTrue(tiered["eu-ai-act-obligations@0.5.5"])
        self.assertFalse(tiered["tau2-airline-outcomes/v1@1"])
        self.assertFalse(tiered["asg/everyday-rules@0.2.0"])

    def test_result_v0_resolves_the_ref_the_same_way(self):
        self.assertIs(result_v0.resolve_contract_ref, pc.resolve_contract_ref)

if __name__ == "__main__":
    unittest.main()
