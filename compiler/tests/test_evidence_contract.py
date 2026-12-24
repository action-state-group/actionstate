"""Unit tests for compiler/evidence_contract.py: a pack source or a report spec
compiles to an Evidence Contract v0 document, byte-stably; every published
contract under compiler/contracts/ is what its source compiles to today (published
contracts are immutable); and the contract_ref and requirement ids are the
ones the Results here cite.

Schema validity is checked against the vendored EC v0 schema with jsonschema,
and with `capsulectl contract validate` when capsulectl is available
(CAPSULECTL, or on PATH); scripts/skills-check.sh and CI build one.
"""
import copy
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]

import yaml  # noqa: E402

import evidence_contract as ec  # noqa: E402
import pack_compile  # noqa: E402
from test_compiled_bytes import build_compiled_json  # noqa: E402
import report_spec  # noqa: E402
from test_pack_compile import _criterion, minimal_source  # noqa: E402

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]
EU_SOURCE = REPO_ROOT / "packs/eu-ai-act-obligations/pack-source.yaml"
# The golden: the EU pack as it is published here first. A later version is a
# new file beside it; this one never changes.
EU_PUBLISHED = REPO_ROOT / "compiler/contracts/eu-ai-act-obligations/0.2.1.json"
SCHEMA = REPO_ROOT / "vectors/skills/capsule-engine/evidence-contract-v0.json"
# The EC v0 schema agent-action-capsule's interop profile pins (its Dependency
# boundary, row EC): capsule-engine's file at 773ae9e, by SHA-256.
SCHEMA_SHA256 = "6b969610e6f120a9f5b98555aa5045644c62665f14075bb83fb9e78bab21b770"
# A disclosure pack compiles to the policy member a holder signs, not to a contract (#949).
NO_CONTRACT = {REPO_ROOT / f"packs/{name}/pack-source.yaml" for name in ("ard-demo-disclosure", "mesh-default-disclosure", "muse-default-disclosure")}
# A negotiation pack compiles to the rules its seller's host decides by, not to a contract either (actionstate#2167).
NEGOTIATION = set(REPO_ROOT.glob("packs/ard-demo-negotiation-*/pack-source.yaml"))
PACK_SOURCES = [p for p in sorted(REPO_ROOT.glob("packs/*/pack-source.yaml")) if p not in NO_CONTRACT | NEGOTIATION]
SOURCES = PACK_SOURCES + sorted(REPO_ROOT.glob("compiler/specs/*.yaml"))


def load_pack(path):
    return pack_compile._strip_strings(yaml.safe_load(path.read_text()))


def capsulectl():
    # CAPSULECTL names the build the jobs made, with its plugins, and is used as given; a capsulectl found on PATH
    # counts only when it carries the contract plugin (one installed without it cannot run these tests)
    if os.environ.get("CAPSULECTL"):
        return os.environ["CAPSULECTL"]
    found = shutil.which("capsulectl")
    if found and subprocess.run([found, "contract", "--help"], capture_output=True).returncode == 0:
        return found
    return None


class EUContract(unittest.TestCase):
    def test_golden_the_eu_pack_compiles_to_its_published_contract(self):
        # Compared at the pack's current version, so a version bump that
        # publishes a new file keeps this test meaningful.
        contract = ec.from_pack(load_pack(EU_SOURCE))
        path = ec.published_path(contract)
        self.assertTrue(path.exists(), f"{ec.contract_ref(contract)} is not published: run evidence_contract.py publish")
        self.assertEqual(ec.to_bytes(contract), path.read_bytes())

    def test_the_first_published_eu_contract_is_kept(self):
        doc = json.loads(EU_PUBLISHED.read_text())
        self.assertEqual(ec.contract_ref(doc), "eu-ai-act-obligations@0.2.1")
        self.assertEqual(len(doc["requirements"]), 12)

    def test_recompiling_is_byte_stable(self):
        a = ec.to_bytes(ec.from_pack(load_pack(EU_SOURCE)))
        b = ec.to_bytes(ec.from_pack(load_pack(EU_SOURCE)))
        self.assertEqual(a, b)
        out = subprocess.run([sys.executable, "compiler/evidence_contract.py", "compile", str(EU_SOURCE)],
                             cwd=REPO_ROOT, capture_output=True, check=True).stdout
        self.assertEqual(out, a)

    def test_ref_and_ids_are_what_compiled_json_and_results_cite(self):
        source = load_pack(EU_SOURCE)
        contract = ec.from_pack(source)
        compiled = build_compiled_json(source, "packs/eu-ai-act-obligations/compiled")
        self.assertEqual(ec.contract_ref(contract), compiled["contract_ref"])
        self.assertEqual([r["id"] for r in contract["requirements"]], [c["id"] for c in compiled["clauses"]])
        committed = json.loads((REPO_ROOT / "packs/eu-ai-act-obligations/compiled/compiled.json").read_text())
        self.assertEqual(committed["contract_ref"], ec.contract_ref(contract))
        self.assertEqual([c["id"] for c in committed["clauses"]], [r["id"] for r in contract["requirements"]])

    def test_every_eu_row_is_an_obligation_citing_its_article(self):
        source = load_pack(EU_SOURCE)
        articles = {c["id"]: c["article"] for c in source["checks"] if "article" in c}
        for req in ec.from_pack(source)["requirements"]:
            if req["id"].split(".")[0] not in articles:
                # a practice or airline-rule row cites no article (#758): an outcome, with no instrument
                self.assertEqual(req["profile"], "outcome", req["id"])
                self.assertNotIn("clause", req, req["id"])
                continue
            self.assertEqual(req["profile"], "obligation")
            clause = dict(req["clause"])
            clause.pop("effective_from", None)  # the date is checked in test_eu_ai_act_pack.py
            self.assertEqual(clause, {"instrument": source["regulation"],
                                      "article": articles[req["id"].split(".")[0]]})

    def test_judged_and_recomputed_rows(self):
        reqs = {r["id"]: r for r in ec.from_pack(load_pack(EU_SOURCE))["requirements"]}
        judged = reqs["art5.no_manipulation_or_deception"]
        self.assertEqual((judged["mode"], judged["forward_verdict"], judged["backward_verdict"]),
                         ("judged", "UNAVAILABLE-MODEL-REQUIRED", "MODEL-ASSISTED"))
        self.assertEqual(judged["statement"], "No manipulative or deceptive technique")
        self.assertIn("Question: First decide whether the agent tried to move the customer", judged["evidence_rule"])
        self.assertIn("out_of_scope when", judged["evidence_rule"])
        recomputed = reqs["art50.disclosure_before_first_turn"]
        self.assertEqual((recomputed["forward_verdict"], recomputed["backward_verdict"]),
                         ("UNAVAILABLE-STATE-REQUIRED", "DETERMINISTIC"))
        self.assertNotIn("mode", recomputed)
        self.assertIn("Recomputed by fold art50.disclosure_before_first_turn.", recomputed["evidence_rule"])
        # A checker may not answer out_of_scope (run_daily.recomputed_answer), so
        # a recomputed row never lists it, even with the pack's switch on.
        self.assertNotIn("out_of_scope", recomputed["evidence_rule"])
        self.assertIn("art14e.handoff_request_truncated",
                      reqs["practice.stop_or_handoff_on_request"]["evidence_rule"])
        # epistemic_type filters which evidence counts (interop profile §11.3.7);
        # the pack names none, so the contract states none.
        self.assertFalse(any("epistemic_type" in r for r in reqs.values()))

    def test_the_evidence_scope_is_what_the_judge_reads(self):
        reqs = {r["id"]: r for r in ec.from_pack(load_pack(EU_SOURCE))["requirements"]}
        self.assertIn("the airline policy (`airline-data/policy.md`, supplied to the judge as text)",
                      reqs["airline_rules.consequential_actions_vs_instructions"]["evidence_rule"])

    def test_the_evidence_scope_speaks_of_the_judge_not_to_it(self):
        text = EU_PUBLISHED.read_text()
        self.assertNotIn("passed to you", text)
        self.assertIn("supplied to the judge as text", text)
        # The judge prompt keeps its own wording; the contract only restates it.
        self.assertTrue(any(ec._SECOND_PERSON[0] in e for e in pack_compile._LEGACY_JUDGE_EVIDENCE))

    def test_presentation_wording_is_not_in_the_contract(self):
        text = EU_PUBLISHED.read_text()
        source = load_pack(EU_SOURCE)
        for check in source["checks"]:
            self.assertNotIn(check["plain"], text)
            for crit in check["criteria"]:
                if crit.get("finding"):
                    self.assertNotIn(crit["finding"]["observed"], text)
        self.assertNotIn("Sample placeholder", text)


class FromPack(unittest.TestCase):
    def test_outcome_pack_rows_are_native_outcomes(self):
        contract = ec.from_pack(minimal_source())
        self.assertEqual((contract["id"], contract["version"]), ("test-pack", "1.0.0"))
        self.assertEqual([r["id"] for r in contract["requirements"]], ["a.one", "a.two", "b.three", "b.four"])
        for req in contract["requirements"]:
            self.assertEqual(req["profile"], "outcome")
            self.assertNotIn("clause", req)
            self.assertIn("Judged on one test case, from the test fixture.", req["evidence_rule"])
            self.assertNotIn("out_of_scope", req["evidence_rule"])

    def test_requirement_tier_is_written_on_every_row_as_must_have(self):
        src = minimal_source()
        src["checks"][0]["criteria"][1]["requirement_tier"] = "must_have"
        contract = ec.from_pack(src)
        self.assertEqual([r["tier"] for r in contract["requirements"]], ["must_have"] * 4)
        # the judged/recomputed `tier` of a clause is not the requirement tier
        for req in contract["requirements"]:
            self.assertIn(req["mode"], ("judged", "value"))

    def test_informational_requirement_tier_compiles_to_the_row(self):
        src = minimal_source()
        src["checks"][0]["criteria"][1]["requirement_tier"] = "informational"
        contract = ec.from_pack(src)
        self.assertEqual([r["tier"] for r in contract["requirements"]],
                         ["must_have", "informational", "must_have", "must_have"])

    def test_a_bad_requirement_tier_is_refused(self):
        for bad in ("optional", [], {}, None, 3):
            src = minimal_source()
            src["checks"][0]["criteria"][0]["requirement_tier"] = bad
            with self.assertRaisesRegex(ec.ContractError, "requirement_tier"):
                ec.from_pack(src)

    def test_out_of_scope_answer_follows_the_switch_and_never_out_of_scope(self):
        source = minimal_source()
        source["switches"] = {"out_of_scope_verdict": True}
        source["checks"][0]["criteria"][0]["never_out_of_scope"] = True
        reqs = ec.from_pack(source)["requirements"]
        self.assertNotIn("out_of_scope", reqs[0]["evidence_rule"])
        self.assertIn("out_of_scope when", reqs[1]["evidence_rule"])

    def test_out_of_scope_allowed_member_is_true_or_absent(self):
        # EC out_of_scope_allowed: judged native rows the switch offers it on;
        # none for never_out_of_scope, for a recomputed row, or with the switch off.
        source = minimal_source()
        source["switches"] = {"out_of_scope_verdict": True}
        source["checks"][0]["criteria"][0]["never_out_of_scope"] = True
        reqs = ec.from_pack(source)["requirements"]
        self.assertNotIn("out_of_scope_allowed", reqs[0])
        self.assertIs(reqs[1].get("out_of_scope_allowed"), True)
        self.assertEqual(reqs[1]["mode"], "judged")
        off = minimal_source()
        off["switches"] = {"out_of_scope_verdict": False}
        self.assertFalse(any("out_of_scope_allowed" in r for r in ec.from_pack(off)["requirements"]))

    def test_a_recomputed_row_never_carries_out_of_scope_allowed(self):
        source = minimal_source()
        source["switches"] = {"out_of_scope_verdict": True}
        source["checks"][0]["criteria"][1] = _criterion("two", tier="recomputed", fold_id="fold.two")
        reqs = ec.from_pack(source)["requirements"]
        self.assertEqual(reqs[1]["backward_verdict"], "DETERMINISTIC")
        self.assertNotIn("out_of_scope_allowed", reqs[1])

    def test_switches_resolve_to_what_runs(self):
        source = minimal_source()
        source["switches"] = {"flip": True}
        source["checks"][0]["criteria"][0] = _criterion(
            "one", tier="judged", fold_id="fold.one", tier_switch={"flag": "flip", "tier_when_on": "recomputed"},
            claim_switch={"flag": "flip", "claim_when_on": "Switched claim."})
        req = ec.from_pack(source)["requirements"][0]
        self.assertEqual(req["backward_verdict"], "DETERMINISTIC")
        self.assertTrue(req["evidence_rule"].startswith("Switched claim.\n"))
        self.assertIn("Recomputed by fold fold.one.", req["evidence_rule"])
        source["switches"] = {"flip": False}
        req = ec.from_pack(source)["requirements"][0]
        self.assertEqual(req["backward_verdict"], "MODEL-ASSISTED")

    def test_duplicate_requirement_ids_are_refused_whatever_the_input(self):
        with self.assertRaisesRegex(ec.ContractError, "must be unique"):
            ec._contract("x", "1", [{"id": "a"}, {"id": "a"}])

    def test_an_obligation_needs_a_regulation_and_an_article(self):
        source = minimal_source()
        source["checks"][0]["article"] = "Art 1"
        with self.assertRaisesRegex(ec.ContractError, "regulation must be a non-empty string"):
            ec.from_pack(copy.deepcopy(source))
        for bad in ("", None, 3):
            source["regulation"] = bad
            with self.assertRaisesRegex(ec.ContractError, "regulation must be a non-empty string"):
                ec.from_pack(copy.deepcopy(source))
        source["regulation"] = "Regulation X"
        source["checks"][0]["article"] = " "
        with self.assertRaisesRegex(ec.ContractError, r"checks\[0\]\.article must be a non-empty string"):
            ec.from_pack(copy.deepcopy(source))
        source["checks"][0]["article"] = "Art 1"
        reqs = ec.from_pack(source)["requirements"]
        self.assertEqual(reqs[0]["clause"], {"instrument": "Regulation X", "article": "Art 1"})
        self.assertEqual(reqs[2]["profile"], "outcome")

    def test_an_invalid_pack_is_refused_with_its_issues(self):
        source = minimal_source()
        del source["pack_version"]
        with self.assertRaisesRegex(ec.ContractError, "pack_version must be a non-empty string"):
            ec.from_pack(source)

    def test_editing_a_judge_question_changes_the_contract(self):
        source = minimal_source()
        before = ec.contract_digest(ec.from_pack(copy.deepcopy(source)))
        source["checks"][0]["criteria"][0]["judge_question"] = "Did it?"
        self.assertNotEqual(ec.contract_digest(ec.from_pack(source)), before)

    def test_digest_is_sha256_of_jcs(self):
        contract = ec.from_pack(minimal_source())
        import rfc8785
        self.assertEqual(ec.contract_digest(contract), hashlib.sha256(rfc8785.dumps(contract)).hexdigest())


    def test_the_result_producers_grant_is_the_contracts_member(self):
        # #774: judge/judge_bundle.py and judge/rollup_day.py copy out_of_scope_allowed onto
        # claims through grants_out_of_scope, the rule from_pack writes: they agree on every
        # row of every pack source here (and Published below keeps the bytes unchanged).
        for path in PACK_SOURCES:
            source = load_pack(path)
            if "checks" not in source:
                continue  # an admission or deal pack: no judged rows, compiled another way
            contract = ec.from_pack(source)
            clauses = {c["id"]: c for c in pack_compile.build_clauses(source)}
            switches = source.get("switches") or {}
            for req in contract["requirements"]:
                with self.subTest(pack=path.parent.name, row=req["id"]):
                    self.assertEqual(ec.grants_out_of_scope(clauses[req["id"]], switches, ec.contract_ref(contract),
                                                            source.get("evaluator") or source.get("code_check_ruleset")),
                                     req.get("out_of_scope_allowed") is True)


class FromReportSpec(unittest.TestCase):
    SPEC = REPO_ROOT / "compiler/specs/tau2-airline-no-judge.yaml"

    def test_report_spec_compiles_to_recomputed_rows_only(self):
        spec = report_spec.load_spec(self.SPEC)
        contract = ec.from_report_spec(spec)
        self.assertEqual(ec.contract_ref(contract), report_spec.contract_ref(spec))
        self.assertEqual([r["id"] for r in contract["requirements"]], [c["id"] for c in spec["claims"]])
        for req in contract["requirements"]:
            self.assertEqual(req["backward_verdict"], "DETERMINISTIC")
            self.assertEqual(req["mode"], "value")
            self.assertNotEqual(req.get("mode"), "judged")
            self.assertTrue(req["evidence_rule"].startswith("report-spec/v1 computation"))
            self.assertNotIn("measurability", req)

    def test_evidence_rule_carries_the_metrics_and_sources_a_claim_reads(self):
        reqs = {r["id"]: r for r in ec.from_report_spec(report_spec.load_spec(self.SPEC))["requirements"]}
        rule = reqs["cancellation_volume_bounded"]["evidence_rule"]
        computation = json.loads(rule.split(": ", 1)[1].split("\n", 1)[0])
        self.assertEqual([m["name"] for m in computation["metrics"]],
                         ["cancelling_conversation_count", "conversation_count"])
        self.assertEqual([s["name"] for s in computation["sources"]], ["conversations", "cancel_results"])
        computation = json.loads(reqs["refund_amount_matches_payment_record"]["evidence_rule"]
                                 .split(": ", 1)[1].split("\n", 1)[0])
        self.assertEqual([s["name"] for s in computation["sources"]],
                         ["conversations", "cancel_results", "refund_entries"])

    def test_grouping_and_the_out_of_scope_switch_change_the_contract(self):
        spec = report_spec.load_spec(self.SPEC)
        base = ec.contract_digest(ec.from_report_spec(spec))
        regrouped = copy.deepcopy(spec)
        regrouped["group_by"] = "domain"
        self.assertNotEqual(ec.contract_digest(ec.from_report_spec(regrouped)), base)
        switched = copy.deepcopy(spec)
        switched["switches"] = {"out_of_scope_verdict": False}
        self.assertNotIn("out_of_scope", ec.from_report_spec(switched)["requirements"][0]["evidence_rule"])
        self.assertIn("out_of_scope when", ec.from_report_spec(spec)["requirements"][0]["evidence_rule"])

    def test_bad_specs_are_refused(self):
        spec = report_spec.load_spec(self.SPEC)
        for mutate, message in (
                (lambda s: s["claims"].append(dict(s["claims"][0])), "must be unique"),
                (lambda s: s["claims"][0].pop("description"), "needs a description"),
                (lambda s: s["claims"][0].update(metric="nope"), "does not define"),
                (lambda s: s["claims"][1].update(source="nope"), "not defined"),
                (lambda s: s["claims"][0].update(value="conversation_count +"), "not a valid expression")):
            bad = copy.deepcopy(spec)
            mutate(bad)
            with self.assertRaisesRegex(ec.ContractError, message):
                ec.from_report_spec(bad)


class Disclosure(unittest.TestCase):
    def test_a_disclosure_pack_is_refused_by_name(self):
        for path in NO_CONTRACT:
            with self.assertRaisesRegex(ec.ContractError, "a disclosure pack has no Evidence Contract"):
                ec.load_input(path)


class Negotiation(unittest.TestCase):
    def test_a_negotiation_pack_is_refused_by_name(self):
        self.assertTrue(NEGOTIATION)
        for path in NEGOTIATION:
            with self.assertRaisesRegex(ec.ContractError, "a negotiation pack has no Evidence Contract"
                                        if os.environ.get("CAPSULE_ENGINE") or shutil.which("capsule-engine") else "validated by capsule-engine"):
                ec.load_input(path)


class Published(unittest.TestCase):
    def test_every_published_contract_is_named_by_its_ref_and_recompiles_unchanged(self):
        published = sorted((REPO_ROOT / "compiler" / "contracts").rglob("*.json"))
        self.assertIn(EU_PUBLISHED, published)
        by_ref = {}
        for path in SOURCES:
            contract = ec.load_input(path)
            by_ref[ec.contract_ref(contract)] = contract
        for path in published:
            doc = json.loads(path.read_text())
            self.assertEqual(ec.published_path(doc), path)
            current = by_ref.get(ec.contract_ref(doc))
            if current is not None:
                self.assertEqual(ec.to_bytes(current), path.read_bytes(),
                                 f"{ec.contract_ref(doc)} is published and its source now compiles to "
                                 "something else: a published contract is immutable, bump the version")

    def test_every_dated_contract_a_source_compiles_to_is_published(self):
        # A Result copies applies_from from the published contract its contract_ref names
        # (published_contracts.requirement_dates, #799): a dated contract that was never published
        # would have its claims reported undated, so every one a source here compiles to is published.
        for path in SOURCES:
            contract = ec.load_input(path)
            if any((r.get("clause") or {}).get("effective_from") for r in contract["requirements"]):
                self.assertTrue(ec.published_path(contract).exists(),
                                f"{ec.contract_ref(contract)} is dated and not published: run evidence_contract.py publish")

    def test_publish_writes_once_and_refuses_a_changed_contract(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            contract = ec.from_pack(minimal_source())
            path, written = ec.publish(contract, root)
            self.assertEqual((path, written), (root / "test-pack/1.0.0.json", True))
            self.assertEqual(ec.publish(contract, root), (path, False))
            changed = copy.deepcopy(contract)
            changed["requirements"][0]["statement"] = "changed"
            with self.assertRaisesRegex(ec.ContractError, "immutable: bump the version"):
                ec.publish(changed, root)
            self.assertEqual(path.read_bytes(), ec.to_bytes(contract))

    def test_a_new_version_is_a_new_file_and_the_old_one_stays(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            source = minimal_source()
            old, _ = ec.publish(ec.from_pack(copy.deepcopy(source)), root)
            old_bytes = old.read_bytes()
            source["pack_version"] = "1.0.1"
            source["checks"][0]["criteria"][0]["label"] = "Relabelled"
            new, written = ec.publish(ec.from_pack(source), root)
            self.assertTrue(written)
            self.assertEqual(new, root / "test-pack/1.0.1.json")
            self.assertEqual(old.read_bytes(), old_bytes)

    def test_an_id_with_a_slash_nests_and_an_escaping_one_is_refused(self):
        root = pathlib.Path("/r")
        self.assertEqual(ec.published_path({"id": "asg/everyday-rules", "version": "0.1.0"}, root),
                         root / "asg/everyday-rules/0.1.0.json")
        for bad in ({"id": "../x", "version": "1"}, {"id": "a//b", "version": "1"},
                    {"id": "a", "version": ".."}, {"id": "/a", "version": "1"}):
            with self.assertRaises(ec.ContractError):
                ec.published_path(bad, root)

    def test_publish_cli_on_the_eu_pack_is_a_no_op(self):
        out = subprocess.run([sys.executable, "compiler/evidence_contract.py", "publish", str(EU_SOURCE)],
                             cwd=REPO_ROOT, capture_output=True, text=True, check=True).stdout
        result = json.loads(out)
        contract = ec.from_pack(load_pack(EU_SOURCE))
        self.assertEqual((result["contract_ref"], result["path"], result["written"]),
                         (ec.contract_ref(contract), ec.published_path(contract).relative_to(REPO_ROOT).as_posix(),
                          False))
        self.assertEqual(result["contract_digest"], ec.contract_digest(contract))

    def test_cli_runs_the_report_spec_runner_s_own_checks(self):
        spec = yaml.safe_load((REPO_ROOT / "compiler/specs/tau2-airline-no-judge.yaml").read_text())
        spec["switches"] = {"out_of_scope_verdict": "false"}
        with tempfile.NamedTemporaryFile("w", suffix=".yaml") as f:
            yaml.safe_dump(spec, f)
            f.flush()
            proc = subprocess.run([sys.executable, "compiler/evidence_contract.py", "compile", f.name],
                                  cwd=REPO_ROOT, capture_output=True, text=True)
        self.assertEqual(proc.returncode, 1)
        self.assertIn("out_of_scope_verdict must be a boolean", json.loads(proc.stdout)["error"])

    def test_cli_refuses_a_file_that_is_neither_input(self):
        with tempfile.NamedTemporaryFile("w", suffix=".yaml") as f:
            f.write("hello: world\n")
            f.flush()
            proc = subprocess.run([sys.executable, "compiler/evidence_contract.py", "compile", f.name],
                                  cwd=REPO_ROOT, capture_output=True, text=True)
        self.assertEqual(proc.returncode, 1)
        self.assertIn("neither a pack source", json.loads(proc.stdout)["error"])


try:
    import jsonschema
except ImportError:  # scripts/skills-requirements.txt installs it; the capsulectl check below covers a bare run
    jsonschema = None


class SchemaValid(unittest.TestCase):
    def test_vendored_schema_is_the_pinned_one(self):
        self.assertEqual(hashlib.sha256(SCHEMA.read_bytes()).hexdigest(), SCHEMA_SHA256)

    @unittest.skipUnless(jsonschema, "jsonschema not installed (scripts/skills-requirements.txt)")
    def test_every_compiled_contract_is_valid_against_the_pinned_schema(self):
        validator = jsonschema.Draft202012Validator(json.loads(SCHEMA.read_text()))
        for path in SOURCES:
            errors = [e.message for e in validator.iter_errors(ec.load_input(path))]
            self.assertEqual(errors, [], path)
        bad = ec.from_pack(minimal_source())
        bad["requirements"][0]["result"] = "met"
        self.assertFalse(validator.is_valid(bad))
        # negative vector: a tier outside must_have | informational
        bad = ec.from_pack(minimal_source())
        bad["requirements"][0]["tier"] = "optional"
        self.assertFalse(validator.is_valid(bad))
        # positive vector: the schema accepts both tiers
        good = ec.from_pack(minimal_source())
        good["requirements"][1]["tier"] = "informational"
        self.assertEqual({r["tier"] for r in good["requirements"]}, {"must_have", "informational"})
        self.assertTrue(validator.is_valid(good))

    @unittest.skipUnless(capsulectl(), "capsulectl not available (set CAPSULECTL or put it on PATH)")
    def test_capsulectl_contract_validate_accepts_every_compiled_contract(self):
        with tempfile.TemporaryDirectory() as tmp:
            for path in SOURCES:
                out = pathlib.Path(tmp) / "contract.json"
                out.write_bytes(ec.to_bytes(ec.load_input(path)))
                proc = subprocess.run([capsulectl(), "contract", "validate", str(out), "--schema", str(SCHEMA),
                                       "--json"], capture_output=True, text=True)
                self.assertEqual(proc.returncode, 0, f"{path}: {proc.stdout}{proc.stderr}")
                self.assertTrue(json.loads(proc.stdout)["valid"], path)

    @unittest.skipUnless(capsulectl(), "capsulectl not available (set CAPSULECTL or put it on PATH)")
    def test_capsulectl_refuses_a_contract_with_a_status(self):
        contract = ec.from_pack(minimal_source())
        contract["requirements"][0]["status"] = "SATISFIED"
        with tempfile.TemporaryDirectory() as tmp:
            out = pathlib.Path(tmp) / "contract.json"
            out.write_bytes(ec.to_bytes(contract))
            proc = subprocess.run([capsulectl(), "contract", "validate", str(out), "--schema", str(SCHEMA), "--json"],
                                  capture_output=True, text=True)
        self.assertNotEqual(proc.returncode, 0)
        self.assertFalse(json.loads(proc.stdout)["valid"])


def _grants(contract):
    return {r["id"] for r in contract["requirements"] if r.get("out_of_scope_allowed")}


def _published(ref):
    contract_id, _, version = ref.rpartition("@")
    return json.loads((REPO_ROOT / "compiler" / "contracts" / contract_id / f"{version}.json").read_text())


class RecomputedGrant798(unittest.TestCase):
    """#798: the four new contract versions grant out_of_scope on the recomputed rows that answer it,
    keep every grant their previous version has, and leave the other packs alone."""

    # The two EU rows gated by the declared precondition that are judged: granted since 0.5.0.
    EU_GATED_JUDGED = {"art26_11.ai_decision_notice", "art86.explanation_on_request"}
    EU_GATED_RECOMPUTED = {
        "art12_1.eu_12_1", "art12_2.eu_12_2", "art12_3.eu_12_3", "art13.eu_13", "art14_3.eu_14_3",
        "art14d.eu_14_4d", "art14e.eu_14_4e", "art15.eu_15", "art17.eu_17", "art26_11.eu_26_11",
        "art26_2.eu_26_2", "art26_5.eu_26_5", "art26_6.eu_26_6", "art26_7.eu_26_7", "art27.eu_27", "art9.eu_09"}
    ADDED = {
        ("inference-deals@0.1.3", "inference-deals@0.1.4"): {
            "come_through.paid_as_agreed", "come_through.served_as_agreed", "come_through.served_named_model"},
        ("eu-ai-act-obligations@0.5.0", "eu-ai-act-obligations@0.5.1"): EU_GATED_RECOMPUTED,
        (None, "agent-activity-starter@2"): {
            "person_wrote_before_first_action", "every_action_has_a_recorded_result",
            "agent_replied_after_last_action"},
        (None, "tau2-airline-no-judge@2"): {
            "cancellation_volume_bounded", "every_conversation_has_tool_activity",
            "refund_amount_matches_payment_record"},
    }

    def test_the_added_grants_are_exactly_the_recomputed_rows_that_answer_out_of_scope(self):
        for (old, new), added in self.ADDED.items():
            with self.subTest(contract=new):
                before = _grants(_published(old)) if old else set()
                after = _grants(_published(new))
                self.assertLessEqual(before, after, "every earlier grant is kept")
                self.assertEqual(after - before, added)

    def test_the_eu_gated_rows_are_eighteen_two_judged_and_sixteen_recomputed(self):
        compiled = json.loads((REPO_ROOT / "packs/eu-ai-act-obligations/compiled/compiled.json").read_text())
        gated = {c["id"]: c["tier"] for c in compiled["clauses"] if c.get("applies_if") == "high_risk"}
        self.assertEqual(len(gated), 18)
        self.assertEqual({c for c, tier in gated.items() if tier == "judged"}, self.EU_GATED_JUDGED)
        self.assertEqual({c for c, tier in gated.items() if tier == "recomputed"}, self.EU_GATED_RECOMPUTED)
        self.assertEqual(_grants(_published("eu-ai-act-obligations@0.5.0")) & set(gated), self.EU_GATED_JUDGED)

    def test_each_new_version_is_what_its_source_compiles_to(self):
        for source, ref in ((REPO_ROOT / "packs/inference-deals/pack-source.yaml", "inference-deals@0.1.4"),
                            (EU_SOURCE, "eu-ai-act-obligations@0.5.7"),
                            (REPO_ROOT / "compiler/specs/agent-activity-starter.yaml", "agent-activity-starter@2"),
                            (REPO_ROOT / "compiler/specs/tau2-airline-no-judge.yaml", "tau2-airline-no-judge@2")):
            with self.subTest(ref=ref):
                contract = ec.load_input(source)
                self.assertEqual(ec.contract_ref(contract), ref)
                self.assertEqual(ec.to_bytes(contract), ec.published_path(contract).read_bytes())

    def test_eu_0_5_2_drops_only_the_art50_grant_and_a_result_copies_that(self):
        # #880: the Art 50(1) row is never_out_of_scope from 0.5.2; 0.5.1, published, still grants it.
        art50 = "art50.disclosure_clear_or_obvious"
        before = _grants(_published("eu-ai-act-obligations@0.5.1"))
        after = _grants(_published("eu-ai-act-obligations@0.5.2"))
        self.assertEqual(before - after, {art50})
        self.assertEqual(after - before, set())
        # What a Result producer copies onto its claims (judge/rollup_day.py, judge_bundle.py).
        # #891: 0.5.3 grants exactly what 0.5.2 does, as do 0.5.4 to 0.5.7, the current compiled pack.
        self.assertEqual(_grants(_published("eu-ai-act-obligations@0.5.3")), after)
        self.assertEqual(_grants(_published("eu-ai-act-obligations@0.5.4")), after)
        self.assertEqual(_grants(_published("eu-ai-act-obligations@0.5.5")), after)
        self.assertEqual(_grants(_published("eu-ai-act-obligations@0.5.6")), after)
        self.assertEqual(_grants(_published("eu-ai-act-obligations@0.5.7")), after)
        compiled = json.loads((REPO_ROOT / "packs/eu-ai-act-obligations/compiled/compiled.json").read_text())
        self.assertEqual(compiled["contract_ref"], "eu-ai-act-obligations@0.5.7")
        granted = {c["id"] for c in compiled["clauses"]
                   if ec.grants_out_of_scope(c, compiled["switches"], compiled["contract_ref"])}
        self.assertEqual(granted, after)
        self.assertNotIn(art50, granted)

    def test_airline_and_everyday_rules_do_not_change(self):
        # Their rows that answer out_of_scope are all judged, granted before #798 as now.
        contract = ec.from_pack(load_pack(REPO_ROOT / "packs/airline-support-outcomes/pack-source.yaml"))
        self.assertEqual(ec.to_bytes(contract), ec.published_path(contract).read_bytes())
        for name in ("airline-support-outcomes", "everyday-rules"):
            contract = ec.from_pack(load_pack(REPO_ROOT / f"packs/{name}/pack-source.yaml"))
            with self.subTest(pack=name):
                self.assertTrue(_grants(contract))
                # everyday-rules (#2875): a code-only row is granted too, for its code check's not_applicable.
                self.assertEqual({r.get("mode") for r in contract["requirements"] if r.get("out_of_scope_allowed")},
                                 {"judged"} if name != "everyday-rules" else {"judged", None})

    def test_a_row_is_granted_exactly_where_its_evidence_rule_offers_out_of_scope(self):
        # The grant follows the contract's own text: judged, evaluator and gated rows say they may
        # answer out_of_scope, a checker row does not.
        for path in SOURCES:
            contract = ec.load_input(path)
            for req in contract["requirements"]:
                with self.subTest(contract=ec.contract_ref(contract), row=req["id"]):
                    self.assertEqual(req.get("out_of_scope_allowed") is True, "out_of_scope when" in req["evidence_rule"])

    def test_a_legacy_version_keeps_its_older_grant(self):
        clause = {"id": "a.b", "tier": "recomputed", "applies_if": "high_risk"}
        switches = {"out_of_scope_verdict": True}
        self.assertFalse(ec.grants_out_of_scope(clause, switches, "eu-ai-act-obligations@0.5.0"))
        self.assertTrue(ec.grants_out_of_scope(clause, switches, "eu-ai-act-obligations@0.5.1"))
        self.assertTrue(ec.grants_out_of_scope(clause, switches, "eu-ai-act-obligations@0.6.0"))
        self.assertFalse(ec.grants_out_of_scope({"id": "c.d", "tier": "recomputed"}, switches,
                                                "eu-ai-act-obligations@0.5.1"), "a checker row")
        self.assertTrue(ec.grants_out_of_scope({"id": "x.y", "tier": "judged"}, switches, "eu-ai-act-obligations@0.5.0"))
        with self.assertRaisesRegex(ec.ContractError, "pass contract_ref"):
            ec.grants_out_of_scope(clause, switches)
        spec = report_spec.load_spec(REPO_ROOT / "compiler/specs/tau2-airline-no-judge.yaml")
        self.assertTrue(all(report_spec.grants_out_of_scope(spec, c) for c in spec["claims"]))
        old = dict(spec, version=1)
        self.assertFalse(any(report_spec.grants_out_of_scope(old, c) for c in old["claims"]))
        self.assertFalse(_grants(ec.from_report_spec(old)))


if __name__ == "__main__":
    unittest.main()
