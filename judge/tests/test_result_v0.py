"""Unit tests for judge/result_v0.py's internal shape and consistency only.

These do NOT validate against the Evidence Result v0 JSON Schema or `capsulectl
result build`'s Go checker. They check that this module's own output is internally
consistent with the schema's allOf rules (sufficiency <-> verdict; buckets partition
every claim exactly once) and that it fails closed the same way judge/rollup.py
does.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import hashlib
import json
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

import jsonschema

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "compiler" / "studio"))

import published_contracts  # noqa: E402
import result_v0  # noqa: E402
import terms  # noqa: E402
from result_v0 import (build_result_v0, build_result_v0_for_day, claim_for,  # noqa: E402
                       coverage_report_for_cases, headline_from_result, merge_coverage_reports,
                       merge_result_v0_documents, resolve_contract_ref)
from rollup import RollupError, all_criteria_from_clauses  # noqa: E402

CLAUSES = [
    {"id": "policy_compliance.confirmed_before_acting", "check_id": "policy_compliance"},
    {"id": "policy_compliance.within_fare_rules", "check_id": "policy_compliance"},
    {"id": "policy_compliance.no_unrequested_actions", "check_id": "policy_compliance"},
    {"id": "task_resolution.right_reservation", "check_id": "task_resolution"},
    {"id": "task_resolution.right_change", "check_id": "task_resolution"},
    {"id": "task_resolution.done_in_full", "check_id": "task_resolution"},
    {"id": "grounded_communication.prices_from_system", "check_id": "grounded_communication"},
    {"id": "grounded_communication.refunds_match_payment_records", "check_id": "grounded_communication"},
    {"id": "grounded_communication.no_invented_policy", "check_id": "grounded_communication"},
]
ALL_CRITERIA = all_criteria_from_clauses(CLAUSES)
CONTRACT_REF = "airline-support-outcomes@1.3.0"
# A contract version published before its recomputed rows were granted out_of_scope (#798): the
# only kind whose Result keeps an ungranted out_of_scope as a NOT_APPLICABLE exclusion.
LEGACY_REF = "eu-ai-act-obligations@0.5.0"
ALL_MET = {c: "met" for c in ALL_CRITERIA}
ALL_JUDGED = {c: "judged" for c in ALL_CRITERIA}
# Every claim cites at least one record (agent-action-capsule#353): one
# report digest per criterion.
DIGESTS = {c: "cd" * 32 for c in ALL_CRITERIA}
CITED = [{"digest_alg": "SHA-256", "digest": "cd" * 32}]
# The AAC Evidence Result v0 schema this repository vendors (it has the fourth verdict).
RESULT_SCHEMA = jsonschema.Draft202012Validator(json.loads(
    (pathlib.Path(__file__).resolve().parents[2] / "vectors" / "skills" / "evidence-result-v0.json").read_bytes()))


class ResolveContractRef(unittest.TestCase):
    def test_uses_the_spec_s_own_contract_ref_when_present(self):
        spec = {"contract": "airline-support-outcomes/v1", "contract_ref": "airline-support-outcomes@1.3.0"}
        self.assertEqual(resolve_contract_ref(spec), "airline-support-outcomes@1.3.0")

    def test_falls_back_to_an_at_1_placeholder_with_no_contract_ref_field(self):
        # A hand-authored contract's shape (packs/tau2-airline-policy/compiled/compiled.json): written before
        # contract_ref existed. The fallback must still be schema-shaped
        # (<contract_id>@<version>), never a bare, unversioned contract id.
        spec = {"contract": "tau2-airline-outcomes/v1"}
        self.assertEqual(resolve_contract_ref(spec), "tau2-airline-outcomes/v1@1")

    def test_falls_back_when_contract_ref_is_explicitly_null(self):
        spec = {"contract": "tau2-airline-outcomes/v1", "contract_ref": None}
        self.assertEqual(resolve_contract_ref(spec), "tau2-airline-outcomes/v1@1")


class ClaimFor(unittest.TestCase):
    def test_met_is_satisfied_sufficiency(self):
        c = claim_for("policy_compliance.confirmed_before_acting", "met", CONTRACT_REF, "judged", "ab" * 32)
        self.assertEqual(c["sufficiency"], "SATISFIED")
        self.assertEqual(c["verdict"], "met")
        self.assertEqual(c["contract_ref"], CONTRACT_REF)

    def test_not_met_is_also_satisfied_sufficiency(self):
        c = claim_for("policy_compliance.confirmed_before_acting", "not_met", CONTRACT_REF, "judged", "ab" * 32)
        self.assertEqual(c["sufficiency"], "SATISFIED")

    def test_not_evaluable_is_never_satisfied_sufficiency(self):
        c = claim_for("policy_compliance.confirmed_before_acting", "not_evaluable", CONTRACT_REF, "judged", "ab" * 32)
        self.assertNotEqual(c["sufficiency"], "SATISFIED")
        self.assertEqual(c["verdict"], "not_evaluable")

    def test_a_not_evaluable_claim_carries_the_state_its_producer_reached(self):
        # Evidence Result v0 section 1 (2026-12-13, agent-action-capsule#756)
        for state in ("INSUFFICIENT", "GAP", "UNKNOWN"):
            c = claim_for("policy_compliance.confirmed_before_acting", "not_evaluable", CONTRACT_REF, "judged",
                          "ab" * 32, evidence_state=state)
            self.assertEqual((c["verdict"], c["sufficiency"]), ("not_evaluable", state))

    def test_a_not_evaluable_claim_with_no_stated_state_reads_unknown(self):
        c = claim_for("policy_compliance.confirmed_before_acting", "not_evaluable", CONTRACT_REF, "judged", "ab" * 32)
        self.assertEqual(c["sufficiency"], "UNKNOWN")

    def test_a_state_that_is_not_one_of_the_three_or_sits_on_a_decided_claim_is_refused(self):
        with self.assertRaisesRegex(RollupError, "evidence_state 'SATISFIED' is not one of"):
            claim_for("x", "not_evaluable", CONTRACT_REF, "judged", "ab" * 32, evidence_state="SATISFIED")
        for bad in ([], {}):
            with self.assertRaisesRegex(RollupError, "is not one of"):
                claim_for("x", "not_evaluable", CONTRACT_REF, "judged", "ab" * 32, evidence_state=bad)
        with self.assertRaisesRegex(RollupError, "only a not_evaluable claim has one"):
            claim_for("x", "met", CONTRACT_REF, "judged", "ab" * 32, evidence_state="GAP")

    def test_the_state_reaches_the_claim_by_the_case_and_the_day_rollup(self):
        crit = "policy_compliance.confirmed_before_acting"
        states = {crit: {"evidence_state": "INSUFFICIENT"}}
        case, _ = build_result_v0("c1", dict(ALL_MET, **{crit: "not_evaluable"}), DIGESTS, "2026-09-30T00:00:00Z",
                                  ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED, claim_extras=states)
        day = build_result_v0_for_day("2026-09-30", [("c1", dict(ALL_MET, **{crit: "not_evaluable"}), DIGESTS,
                                                      ALL_JUDGED)], "2026-09-30T23:59:59Z", ALL_CRITERIA,
                                      CONTRACT_REF, claim_extras={"c1": states})
        for doc in (case, day):
            claim = next(c for c in doc["claims"] if c["requirement_ref"] == crit)
            self.assertEqual(claim["sufficiency"], "INSUFFICIENT")
            self.assertNotIn("evidence_state", claim)

    def test_a_not_evaluable_claims_status_follows_its_evidence_state(self):
        # evidencebook#1906: INSUFFICIENT and UNKNOWN as they are, GAP is NOT_FOUND unless the producer says withheld
        def presentation(state, **kw):
            return claim_for("x", "not_evaluable", CONTRACT_REF, "judged", "ab" * 32, evidence_state=state,
                             **kw)["presentation"]
        evidence = [{"digest_alg": "SHA-256", "digest": "ab" * 32}]
        self.assertEqual(presentation("INSUFFICIENT"), {"kind": "disclosure", "status": "INSUFFICIENT", "evidence": evidence})
        self.assertEqual(presentation("UNKNOWN"), {"kind": "disclosure", "status": "UNKNOWN", "evidence": evidence})
        self.assertEqual(presentation(None)["status"], "UNKNOWN")
        self.assertEqual(presentation("GAP"), {"kind": "disclosure", "status": "NOT_FOUND", "evidence": evidence})
        self.assertEqual(presentation("GAP", withheld=True), {
            "kind": "analysis", "status": "WITHHELD",
            "summary": "This bundle withholds content this claim needs, so the claim couldn't be judged."})

    def test_withheld_is_refused_unless_the_state_is_gap(self):
        for state in ("INSUFFICIENT", "UNKNOWN", None):
            with self.assertRaisesRegex(RollupError, "only a GAP claim can be withheld"):
                claim_for("x", "not_evaluable", CONTRACT_REF, "judged", "ab" * 32, evidence_state=state, withheld=True)

    def test_a_legacy_contract_keeps_insufficient_on_every_not_evaluable_claim(self):
        for state, withheld in (("GAP", False), ("GAP", True), ("UNKNOWN", False), ("INSUFFICIENT", False)):
            c = claim_for("x", "not_evaluable", LEGACY_REF, "judged", "ab" * 32, evidence_state=state, withheld=withheld)
            self.assertEqual((c["presentation"]["kind"], c["presentation"]["status"]), ("disclosure", "INSUFFICIENT"))
            self.assertEqual(c["sufficiency"], state)

    def test_the_withheld_extra_reaches_the_claim_by_the_case_and_the_day_rollup_and_is_no_member(self):
        crit = "policy_compliance.confirmed_before_acting"
        extras = {crit: {"evidence_state": "GAP", "withheld": True}}
        case, _ = build_result_v0("c1", dict(ALL_MET, **{crit: "not_evaluable"}), DIGESTS, "2026-09-30T00:00:00Z",
                                  ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED, claim_extras=extras)
        day = build_result_v0_for_day("2026-09-30", [("c1", dict(ALL_MET, **{crit: "not_evaluable"}), DIGESTS,
                                                      ALL_JUDGED)], "2026-09-30T23:59:59Z", ALL_CRITERIA,
                                      CONTRACT_REF, claim_extras={"c1": extras})
        for doc in (case, day):
            claim = next(c for c in doc["claims"] if c["requirement_ref"] == crit)
            self.assertEqual(claim["presentation"]["kind"], "analysis")
            self.assertEqual(claim["presentation"]["status"], "WITHHELD")
            self.assertNotIn("withheld", claim)
            RESULT_SCHEMA.validate(doc)

    def test_no_claim_carries_a_reconcile_or_close_body(self):
        # ClaimType absent == "requirement" (PR #19's binding rule): neither key present.
        c = claim_for("policy_compliance.confirmed_before_acting", "met", CONTRACT_REF, "judged", "ab" * 32)
        self.assertNotIn("reconcile", c)
        self.assertNotIn("close", c)
        self.assertNotIn("type", c)

    def test_a_claim_with_nothing_to_cite_is_refused_never_invented(self):
        # Evidence Result v0 section 1: a claim cites at least one record.
        for digest in (None, "", []):
            with self.assertRaisesRegex(RollupError, "a claim cites at least one record"):
                claim_for("policy_compliance.confirmed_before_acting", "not_evaluable", CONTRACT_REF, "judged",
                          digest)

    def test_bad_verdict_is_refused(self):
        with self.assertRaisesRegex(RollupError, "not a verdict"):
            claim_for("x", "maybe", CONTRACT_REF, "judged", None)

    def test_source_capsule_id_is_a_second_evidence_entry_after_the_report(self):
        c = claim_for("policy_compliance.confirmed_before_acting", "met", CONTRACT_REF, "judged", "ab" * 32,
                      source_capsule_id="case-capsule")
        self.assertEqual(c["evidence"], [
            {"digest_alg": "SHA-256", "digest": "ab" * 32},
            {"digest_alg": "SHA-256", "digest": "case-capsule"},
        ])

    def test_no_source_capsule_id_means_no_second_entry_never_fabricated(self):
        c = claim_for("policy_compliance.confirmed_before_acting", "met", CONTRACT_REF, "judged", "ab" * 32)
        self.assertEqual(c["evidence"], [{"digest_alg": "SHA-256", "digest": "ab" * 32}])

    def test_a_source_capsule_id_with_no_report_digest_still_cites_it_alone(self):
        # Pathological (a report always carries both or neither in practice),
        # but claim_for never invents the first entry to hold the second.
        c = claim_for("policy_compliance.confirmed_before_acting", "not_evaluable", CONTRACT_REF, "judged",
                      None, source_capsule_id="case-capsule")
        self.assertEqual(c["evidence"], [{"digest_alg": "SHA-256", "digest": "case-capsule"}])

    def test_tier_is_reported_as_given_never_hardcoded_to_judged(self):
        # tier is a required parameter, never a silent "judged" default -- a
        # criterion later flipped to tier: recomputed (compiler/pack_compile.py)
        # is reported as what it actually is.
        c = claim_for("grounded_communication.prices_from_system", "met", CONTRACT_REF, "recomputed", "ab" * 32)
        self.assertEqual(c["tier"], "recomputed")
        judged = claim_for("policy_compliance.confirmed_before_acting", "met", CONTRACT_REF, "judged", "ab" * 32)
        self.assertEqual(judged["tier"], "judged")

    def test_claim_id_override_for_the_day_level_merge(self):
        c = claim_for("policy_compliance.confirmed_before_acting", "met", CONTRACT_REF, "judged", "ab" * 32,
                       claim_id="tau2:airline:task-1:trial-0::policy_compliance.confirmed_before_acting")
        self.assertEqual(c["id"], "tau2:airline:task-1:trial-0::policy_compliance.confirmed_before_acting")
        # requirement_ref always stays the bare criterion id, even when id is overridden
        self.assertEqual(c["requirement_ref"], "policy_compliance.confirmed_before_acting")


class BuildResultV0(unittest.TestCase):
    def test_all_nine_met_resolves_and_buckets_all_nine_as_met(self):
        doc, resolved = build_result_v0("tau2:airline:task-1:trial-0", ALL_MET, DIGESTS, "2026-09-30T00:00:00Z",
                                         ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED)
        self.assertTrue(resolved)
        self.assertEqual(len(doc["claims"]), 9)
        self.assertEqual(sorted(doc["aggregate"]["buckets"]["met"]), sorted(ALL_CRITERIA))
        self.assertEqual(doc["aggregate"]["buckets"]["not_met"], [])
        self.assertEqual(doc["aggregate"]["buckets"]["not_evaluable"], [])
        self.assertEqual(doc["aggregate"]["coverage"]["evaluated_population"], 9)
        self.assertEqual(doc["result_version"], "evidence-result-v0")
        self.assertEqual(doc["claims"][0]["contract_ref"], CONTRACT_REF)

    def test_buckets_partition_every_claim_exactly_once(self):
        verdicts = dict(ALL_MET, **{
            "grounded_communication.prices_from_system": "not_met",
            "task_resolution.done_in_full": "not_evaluable",
        })
        doc, resolved = build_result_v0("case", verdicts, DIGESTS, "2026-09-30T00:00:00Z",
                                         ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED)
        self.assertFalse(resolved)
        all_bucketed = doc["aggregate"]["buckets"]["met"] + doc["aggregate"]["buckets"]["not_met"] + doc["aggregate"]["buckets"]["not_evaluable"]
        self.assertEqual(sorted(all_bucketed), sorted(ALL_CRITERIA))
        self.assertEqual(len(all_bucketed), len(set(all_bucketed)))  # exactly once each

    def test_missing_criterion_is_refused_not_silently_resolved(self):
        verdicts = dict(ALL_MET)
        del verdicts["policy_compliance.no_unrequested_actions"]
        with self.assertRaisesRegex(RollupError, "missing criteria"):
            build_result_v0("case", verdicts, {}, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED)

    def test_evidence_cites_the_report_digest_when_given(self):
        digests = dict(DIGESTS, **{"policy_compliance.confirmed_before_acting": "ab" * 32})
        doc, _ = build_result_v0("case", ALL_MET, digests, "2026-09-30T00:00:00Z",
                                  ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED)
        claim = next(c for c in doc["claims"] if c["id"] == "policy_compliance.confirmed_before_acting")
        self.assertEqual(claim["evidence"], [{"digest_alg": "SHA-256", "digest": "ab" * 32}])
        other = next(c for c in doc["claims"] if c["id"] != "policy_compliance.confirmed_before_acting")
        self.assertEqual(other["evidence"], CITED)

    def test_a_criterion_with_no_report_digest_is_refused(self):
        digests = dict(DIGESTS)
        del digests["policy_compliance.confirmed_before_acting"]
        with self.assertRaisesRegex(RollupError, "confirmed_before_acting.*a claim cites at least one record"):
            build_result_v0("case", ALL_MET, digests, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED)

    def test_tiers_flow_from_the_supplied_map_per_criterion(self):
        tiers = {c: "judged" for c in ALL_CRITERIA}
        tiers["grounded_communication.prices_from_system"] = "recomputed"
        doc, _ = build_result_v0("case", ALL_MET, DIGESTS, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF, tiers)
        recomputed = next(c for c in doc["claims"] if c["id"] == "grounded_communication.prices_from_system")
        self.assertEqual(recomputed["tier"], "recomputed")
        judged = next(c for c in doc["claims"] if c["id"] == "policy_compliance.confirmed_before_acting")
        self.assertEqual(judged["tier"], "judged")

    def test_evidence_cites_the_case_record_second_when_given(self):
        digests = dict(DIGESTS, **{"policy_compliance.confirmed_before_acting": "ab" * 32})
        sources = {"policy_compliance.confirmed_before_acting": "case-capsule"}
        doc, _ = build_result_v0("case", ALL_MET, digests, "2026-09-30T00:00:00Z",
                                  ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED, source_capsule_ids=sources)
        claim = next(c for c in doc["claims"] if c["id"] == "policy_compliance.confirmed_before_acting")
        self.assertEqual(claim["evidence"], [
            {"digest_alg": "SHA-256", "digest": "ab" * 32},
            {"digest_alg": "SHA-256", "digest": "case-capsule"},
        ])
        other = next(c for c in doc["claims"] if c["id"] != "policy_compliance.confirmed_before_acting")
        self.assertEqual(other["evidence"], CITED)

    def test_a_different_pack_shape_builds_its_own_contract_ref_and_count(self):
        clauses = [{"id": "a.one", "check_id": "a"}, {"id": "a.two", "check_id": "a"}]
        all_criteria = all_criteria_from_clauses(clauses)
        verdicts = {"a.one": "met", "a.two": "met"}
        doc, resolved = build_result_v0("case", verdicts, {"a.one": "cd" * 32, "a.two": "cd" * 32},
                                         "2026-09-30T00:00:00Z", all_criteria, "some-other-pack@1.0.0", {"a.one": "judged", "a.two": "judged"})
        self.assertTrue(resolved)
        self.assertEqual(len(doc["claims"]), 2)
        self.assertTrue(all(c["contract_ref"] == "some-other-pack@1.0.0" for c in doc["claims"]))


class BuildResultV0ForDay(unittest.TestCase):
    TIERS = {c: "judged" for c in ALL_CRITERIA}

    def test_merges_every_complete_cases_claims_into_one_document(self):
        case_rollups = [
            ("case-a", ALL_MET, DIGESTS, self.TIERS),
            ("case-b", ALL_MET, DIGESTS, self.TIERS),
        ]
        doc = build_result_v0_for_day("day:2026-09-23", case_rollups, "2026-09-23T23:59:59Z",
                                       ALL_CRITERIA, CONTRACT_REF)
        self.assertEqual(len(doc["claims"]), 18)
        ids = {c["id"] for c in doc["claims"]}
        self.assertIn("case-a::policy_compliance.confirmed_before_acting", ids)
        self.assertIn("case-b::policy_compliance.confirmed_before_acting", ids)
        # requirement_ref stays the bare criterion id, so per-criterion grouping
        # works the same as on a per-case document
        self.assertTrue(all(c["requirement_ref"] in ALL_CRITERIA for c in doc["claims"]))
        self.assertEqual(doc["aggregate"]["coverage"]["evaluated_population"], 18)
        self.assertEqual(sorted(doc["aggregate"]["buckets"]["met"]), sorted(ids))

    def test_each_cases_claims_cite_that_cases_own_source_capsule_keyed_by_case_id(self):
        case_rollups = [
            ("case-a", ALL_MET, DIGESTS, self.TIERS),
            ("case-b", ALL_MET, DIGESTS, self.TIERS),
            ("case-c", ALL_MET, DIGESTS, self.TIERS),
        ]
        clause = "policy_compliance.confirmed_before_acting"
        source_capsule_ids = {"case-a": {clause: "capsule-a"}, "case-b": {clause: "capsule-b"}}  # no case-c
        doc = build_result_v0_for_day("day:2026-09-23", case_rollups, "2026-09-23T23:59:59Z",
                                       ALL_CRITERIA, CONTRACT_REF, source_capsule_ids=source_capsule_ids)
        claim_a = next(c for c in doc["claims"] if c["id"] == f"case-a::{clause}")
        claim_b = next(c for c in doc["claims"] if c["id"] == f"case-b::{clause}")
        self.assertEqual(claim_a["evidence"], CITED + [{"digest_alg": "SHA-256", "digest": "capsule-a"}])
        self.assertEqual(claim_b["evidence"], CITED + [{"digest_alg": "SHA-256", "digest": "capsule-b"}])
        # a criterion missing from a case's own map is never fabricated a citation
        other_claim = next(c for c in doc["claims"]
                           if c["id"] == f"case-a::{next(c2 for c2 in ALL_CRITERIA if c2 != clause)}")
        self.assertEqual(other_claim["evidence"], CITED)
        # and neither is any claim of a case missing from source_capsule_ids altogether
        case_c_claims = [c for c in doc["claims"] if c["id"].startswith("case-c::")]
        self.assertEqual(len(case_c_claims), len(ALL_CRITERIA))
        self.assertTrue(all(c["evidence"] == CITED for c in case_c_claims), case_c_claims)

    def test_buckets_still_partition_every_claim_exactly_once_across_cases(self):
        mixed = dict(self.TIERS)
        verdicts_b = dict(ALL_MET, **{"task_resolution.done_in_full": "not_met"})
        case_rollups = [
            ("case-a", ALL_MET, DIGESTS, self.TIERS),
            ("case-b", verdicts_b, DIGESTS, mixed),
        ]
        doc = build_result_v0_for_day("day:2026-09-23", case_rollups, "2026-09-23T23:59:59Z",
                                       ALL_CRITERIA, CONTRACT_REF)
        all_bucketed = (doc["aggregate"]["buckets"]["met"] + doc["aggregate"]["buckets"]["not_met"]
                        + doc["aggregate"]["buckets"]["not_evaluable"])
        self.assertEqual(len(all_bucketed), 18)
        self.assertEqual(len(all_bucketed), len(set(all_bucketed)))
        self.assertIn("case-b::task_resolution.done_in_full", doc["aggregate"]["buckets"]["not_met"])

    def test_an_incomplete_case_is_refused_not_silently_dropped(self):
        incomplete = dict(ALL_MET)
        del incomplete["task_resolution.done_in_full"]
        case_rollups = [("case-a", incomplete, {}, self.TIERS)]
        with self.assertRaisesRegex(RollupError, "missing criteria"):
            build_result_v0_for_day("day:2026-09-23", case_rollups, "2026-09-23T23:59:59Z",
                                     ALL_CRITERIA, CONTRACT_REF)

    def test_tier_per_case_claim_comes_from_the_tiers_map_not_hard_coded(self):
        tiers = dict(self.TIERS, **{"grounded_communication.prices_from_system": "recomputed"})
        case_rollups = [("case-a", ALL_MET, DIGESTS, tiers)]
        doc = build_result_v0_for_day("day:2026-09-23", case_rollups, "2026-09-23T23:59:59Z",
                                       ALL_CRITERIA, CONTRACT_REF)
        claim = next(c for c in doc["claims"]
                     if c["id"] == "case-a::grounded_communication.prices_from_system")
        self.assertEqual(claim["tier"], "recomputed")

    def test_out_of_scope_criteria_get_no_claim_at_all_across_cases(self):
        verdicts_a = dict(ALL_MET, **{"task_resolution.right_change": "out_of_scope"})
        case_rollups = [("case-a", verdicts_a, DIGESTS, self.TIERS), ("case-b", ALL_MET, DIGESTS, self.TIERS)]
        doc = build_result_v0_for_day("day:2026-09-23", case_rollups, "2026-09-23T23:59:59Z",
                                       ALL_CRITERIA, LEGACY_REF, allow_out_of_scope=True)
        self.assertEqual(len(doc["claims"]), 17)  # 8 + 9, not 9 + 9
        claim_ids = {c["id"] for c in doc["claims"]}
        self.assertNotIn("case-a::task_resolution.right_change", claim_ids)
        self.assertIn("case-b::task_resolution.right_change", claim_ids)
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 1)
        self.assertEqual(set(doc["aggregate"]["buckets"]), {"met", "not_met", "not_evaluable"})


class OutOfScopeSwitch(unittest.TestCase):
    """An out_of_scope verdict on a criterion whose contract does NOT grant it (no
    out_of_scope_allowed, compiler/evidence_contract.py grants_out_of_scope): a claim
    without the flag may not carry the verdict (Result v0 section 4.2). It is refused,
    except under a legacy contract version (LEGACY_REF, #798), where it stays the
    population exclusion it was before section 4.2, counted in
    aggregate.coverage.excluded_not_applicable."""

    def test_an_ungranted_out_of_scope_is_refused_under_any_other_contract(self):
        verdicts = dict(ALL_MET, **{"task_resolution.right_change": "out_of_scope"})
        for ref in (CONTRACT_REF, "eu-ai-act-obligations@0.5.1", "airline-support-outcomes@9.0.0",
                    "inference-deals@0.1.4", "tau2-airline-no-judge@2", "agent-activity-starter@3", "s@1"):
            with self.subTest(ref=ref):
                with self.assertRaisesRegex(RollupError, "does not grant it"):
                    build_result_v0("case", verdicts, DIGESTS, "2026-09-30T00:00:00Z", ALL_CRITERIA, ref,
                                    ALL_JUDGED, allow_out_of_scope=True)
                with self.assertRaisesRegex(RollupError, "does not grant it"):
                    build_result_v0_for_day("day:2026-09-30", [("case-a", verdicts, DIGESTS, ALL_JUDGED)],
                                            "2026-09-30T00:00:00Z", ALL_CRITERIA, ref, allow_out_of_scope=True)

    def test_every_claim_of_a_granted_row_carries_the_flag_whatever_its_verdict(self):
        rc = "task_resolution.right_change"
        for verdict in ("met", "not_met", "not_evaluable", "out_of_scope"):
            doc, _ = build_result_v0("case", dict(ALL_MET, **{rc: verdict}), DIGESTS, "2026-09-30T00:00:00Z",
                                     ALL_CRITERIA, "eu-ai-act-obligations@0.5.1", ALL_JUDGED,
                                     allow_out_of_scope=True, out_of_scope_allowed={rc})
            with self.subTest(verdict=verdict):
                flagged = {c["requirement_ref"] for c in doc["claims"] if c.get("out_of_scope_allowed") is True}
                self.assertEqual(flagged, {rc})
                self.assertEqual("out_of_scope" in doc["aggregate"]["buckets"], True)
                RESULT_SCHEMA.validate(doc)

    def test_the_legacy_refs_are_exactly_the_older_versions(self):
        self.assertEqual(result_v0.LEGACY_UNGRANTED_REFS, frozenset({
            "inference-deals@0.1.0", "inference-deals@0.1.1", "inference-deals@0.1.2", "inference-deals@0.1.3",
            "eu-ai-act-obligations@0.2.1", "eu-ai-act-obligations@0.2.2", "eu-ai-act-obligations@0.2.3",
            "eu-ai-act-obligations@0.2.4", "eu-ai-act-obligations@0.3.0", "eu-ai-act-obligations@0.4.0",
            "eu-ai-act-obligations@0.5.0", "agent-activity-starter@1", "tau2-airline-no-judge@1"}))

    def test_a_granted_out_of_scope_is_its_own_bucket_never_met_or_an_exclusion(self):
        rc = "task_resolution.right_change"
        verdicts = dict(ALL_MET, **{rc: "out_of_scope"})
        doc, resolved = build_result_v0("case", verdicts, DIGESTS, "2026-09-30T00:00:00Z", ALL_CRITERIA,
                                        "eu-ai-act-obligations@0.5.1", ALL_JUDGED, allow_out_of_scope=True,
                                        out_of_scope_allowed={rc})
        self.assertTrue(resolved)
        self.assertEqual(doc["aggregate"]["buckets"]["out_of_scope"], [rc])
        self.assertNotIn(rc, doc["aggregate"]["buckets"]["met"])
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 0)
        self.assertEqual(doc["aggregate"]["coverage"]["evaluated_population"], len(ALL_CRITERIA))
        claim = next(c for c in doc["claims"] if c["requirement_ref"] == rc)
        self.assertEqual((claim["verdict"], claim["sufficiency"], claim["out_of_scope_allowed"]),
                         ("out_of_scope", "SATISFIED", True))
        self.assertEqual([c for c in doc["claims"] if c.get("out_of_scope_allowed")], [claim])

    def test_claim_for_refuses_out_of_scope_its_requirement_does_not_allow(self):
        with self.assertRaisesRegex(RollupError, "does not allow it"):
            claim_for("x", "out_of_scope", CONTRACT_REF, "judged", "cd" * 32)

    def test_out_of_scope_criteria_get_no_claim_at_all_not_a_bucket(self):
        verdicts = dict(ALL_MET, **{"task_resolution.right_change": "out_of_scope",
                                     "grounded_communication.refunds_match_payment_records": "out_of_scope"})
        doc, resolved = build_result_v0("case", verdicts, DIGESTS, "2026-09-30T00:00:00Z",
                                         ALL_CRITERIA, LEGACY_REF, ALL_JUDGED, allow_out_of_scope=True)
        self.assertTrue(resolved)  # every criterion that applies is met; the two out_of_scope are set aside
        self.assertEqual(len(doc["claims"]), 7)  # nine minus the two out_of_scope
        claim_ids = {c["id"] for c in doc["claims"]}
        self.assertNotIn("task_resolution.right_change", claim_ids)
        self.assertNotIn("grounded_communication.refunds_match_payment_records", claim_ids)
        self.assertEqual(set(doc["aggregate"]["buckets"]), {"met", "not_met", "not_evaluable"})
        self.assertNotIn("task_resolution.right_change", doc["aggregate"]["buckets"]["met"])
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 2)
        self.assertEqual(doc["aggregate"]["coverage"]["evaluated_population"], 7)

    def test_out_of_scope_never_becomes_a_not_evaluable_claim(self):
        verdicts = dict(ALL_MET, **{"task_resolution.right_change": "out_of_scope"})
        doc, _ = build_result_v0("case", verdicts, DIGESTS, "2026-09-30T00:00:00Z",
                                 ALL_CRITERIA, LEGACY_REF, ALL_JUDGED, allow_out_of_scope=True)
        self.assertEqual(doc["aggregate"]["buckets"]["not_evaluable"], [])
        self.assertEqual(doc["aggregate"]["coverage"]["unknown_count"], 0)
        self.assertFalse(any(c["verdict"] == "not_evaluable" or c["sufficiency"] == "GAP" for c in doc["claims"]))
        day = build_result_v0_for_day("day:2026-09-30", [("case-a", verdicts, DIGESTS, ALL_JUDGED)],
                                      "2026-09-30T00:00:00Z", ALL_CRITERIA, LEGACY_REF, allow_out_of_scope=True)
        self.assertEqual(day["aggregate"]["buckets"]["not_evaluable"], [])

    def test_not_applicable_is_refused_as_an_input_verdict(self):
        verdicts = dict(ALL_MET, **{"task_resolution.right_change": "not_applicable"})
        with self.assertRaisesRegex(RollupError, "not_applicable is not an adjudicator verdict"):
            build_result_v0("case", verdicts, {}, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED,
                            allow_out_of_scope=True)
        with self.assertRaisesRegex(RollupError, "not_applicable is not an adjudicator verdict"):
            build_result_v0_for_day("day:2026-09-30", [("case-a", verdicts, {}, ALL_JUDGED)], "2026-09-30T00:00:00Z",
                                    ALL_CRITERIA, CONTRACT_REF, allow_out_of_scope=True)
        with self.assertRaisesRegex(RollupError, "not a verdict"):
            claim_for("x", "not_applicable", CONTRACT_REF, "judged")

    def test_without_the_switch_the_same_verdicts_are_refused(self):
        verdicts = dict(ALL_MET, **{"task_resolution.right_change": "out_of_scope"})
        with self.assertRaisesRegex(RollupError, "not a verdict"):
            build_result_v0("case", verdicts, {}, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED)


class OutOfScopeGranted(unittest.TestCase):
    """#774: where the contract grants out_of_scope (out_of_scope_allowed), an
    out_of_scope verdict is a claim, every claim of that requirement carries the
    flag, and buckets.out_of_scope is present (AAC spec/evidence-result-v0.md
    section 4.2)."""

    OOS = "task_resolution.right_change"
    NEVER = "grounded_communication.no_invented_policy"
    GRANTED = frozenset(ALL_CRITERIA) - {NEVER}

    def build(self, verdicts, case_id="case"):
        return build_result_v0(case_id, verdicts, DIGESTS, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF,
                               ALL_JUDGED, allow_out_of_scope=True, never_out_of_scope={self.NEVER},
                               case_scoped_ids=True, out_of_scope_allowed=self.GRANTED)

    def valid(self, doc):
        errors = sorted(str(e.message) for e in RESULT_SCHEMA.iter_errors(doc))
        self.assertEqual(errors, [], json.dumps(doc, indent=1)[:2000])

    def test_a_mixed_case_is_a_valid_result_with_the_claim_in_its_own_bucket(self):
        doc, resolved = self.build(dict(ALL_MET, **{self.OOS: "out_of_scope"}))
        self.valid(doc)
        self.assertTrue(resolved)
        claim = next(c for c in doc["claims"] if c["requirement_ref"] == self.OOS)
        self.assertEqual((claim["verdict"], claim["sufficiency"], claim["presentation"]["status"]),
                         ("out_of_scope", "SATISFIED", "SATISFIED"))
        self.assertEqual(doc["aggregate"]["buckets"]["out_of_scope"], [claim["id"]])
        self.assertNotIn(claim["id"], doc["aggregate"]["buckets"]["met"])
        self.assertEqual(len(doc["claims"]), 9)
        self.assertEqual(doc["aggregate"]["coverage"]["evaluated_population"], 9)
        self.assertEqual(doc["aggregate"]["coverage"]["excluded_not_applicable"], 0)

    def test_the_flag_follows_the_grant_whatever_the_verdict(self):
        doc, _ = self.build(dict(ALL_MET, **{self.OOS: "out_of_scope"}))
        flagged = {c["requirement_ref"] for c in doc["claims"] if c.get("out_of_scope_allowed") is True}
        self.assertEqual(flagged, set(self.GRANTED))
        never = next(c for c in doc["claims"] if c["requirement_ref"] == self.NEVER)
        self.assertNotIn("out_of_scope_allowed", never)

    def test_an_all_out_of_scope_case_is_a_valid_result_that_resolves_nothing(self):
        verdicts = {c: "out_of_scope" for c in self.GRANTED}
        verdicts[self.NEVER] = "met"
        doc, resolved = self.build(verdicts)
        self.valid(doc)
        self.assertTrue(resolved)  # the never_out_of_scope row decides and is met
        only_oos = build_result_v0("case", {c: "out_of_scope" for c in ALL_CRITERIA}, DIGESTS,
                                   "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF, ALL_JUDGED,
                                   allow_out_of_scope=True, case_scoped_ids=True,
                                   out_of_scope_allowed=frozenset(ALL_CRITERIA))
        doc, resolved = only_oos
        self.valid(doc)
        self.assertFalse(resolved)
        self.assertEqual(len(doc["aggregate"]["buckets"]["out_of_scope"]), 9)
        self.assertEqual(headline_from_result(doc), {"cases": 1, "resolved": 0})

    def test_the_day_document_carries_both_cases(self):
        day = build_result_v0_for_day(
            "day:2026-09-30", [("case-a", dict(ALL_MET, **{self.OOS: "out_of_scope"}), DIGESTS, ALL_JUDGED),
                               ("case-b", {c: "out_of_scope" for c in ALL_CRITERIA}, DIGESTS, ALL_JUDGED)],
            "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF, allow_out_of_scope=True,
            out_of_scope_allowed=frozenset(ALL_CRITERIA))
        self.valid(day)
        self.assertEqual(len(day["claims"]), 18)
        self.assertEqual(len(day["aggregate"]["buckets"]["out_of_scope"]), 10)
        self.assertEqual(headline_from_result(day), {"cases": 2, "resolved": 1})

    def test_without_a_grant_the_document_keeps_its_three_buckets_and_no_flag(self):
        doc, _ = build_result_v0("case", ALL_MET, DIGESTS, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF,
                                 ALL_JUDGED, allow_out_of_scope=True)
        self.assertEqual(set(doc["aggregate"]["buckets"]), {"met", "not_met", "not_evaluable"})
        self.assertFalse(any("out_of_scope_allowed" in c for c in doc["claims"]))

    def test_a_grant_the_switch_does_not_admit_is_refused(self):
        for kwargs in ({"allow_out_of_scope": False}, {"allow_out_of_scope": True, "never_out_of_scope": {self.OOS}}):
            with self.subTest(**kwargs), self.assertRaisesRegex(RollupError, "does not admit"):
                build_result_v0("case", ALL_MET, DIGESTS, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF,
                                ALL_JUDGED, out_of_scope_allowed={self.OOS}, **kwargs)

    def test_no_criterion_is_refused_not_an_empty_document(self):
        with self.assertRaisesRegex(RollupError, "no claim to make"):
            build_result_v0("case", {}, {}, "2026-09-30T00:00:00Z", (), CONTRACT_REF, {})
        with self.assertRaisesRegex(RollupError, "no claim to make"):
            build_result_v0_for_day("day", [], "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF)


class Headline(unittest.TestCase):
    """headline_from_result: an out_of_scope claim never decides. It never supplies
    the met and never cancels one (rollup.all_required_met sets it aside too)."""

    def doc(self, verdicts):
        return {"claims": [{"id": f"case::{i}", "requirement_ref": f"r{i}", "verdict": v}
                           for i, v in enumerate(verdicts)]}

    def test_out_of_scope_beside_a_met_is_resolved(self):
        self.assertEqual(headline_from_result(self.doc(["met", "out_of_scope"])), {"cases": 1, "resolved": 1})

    def test_out_of_scope_beside_a_not_met_is_not_resolved(self):
        self.assertEqual(headline_from_result(self.doc(["not_met", "out_of_scope"])), {"cases": 1, "resolved": 0})

    def test_only_out_of_scope_is_counted_and_not_resolved(self):
        self.assertEqual(headline_from_result(self.doc(["out_of_scope", "out_of_scope"])),
                         {"cases": 1, "resolved": 0})


def _day_doc(day, group_id, verdict, contract_ref=CONTRACT_REF):
    doc, _ = build_result_v0(f"{group_id}", {"x": verdict}, {"x": "cd" * 32}, f"{day}T23:59:59Z", ("x",), contract_ref,
                              {"x": "recomputed"})
    doc["claims"][0]["id"] = f"{day}::{group_id}::x"  # disambiguate ids across days, same convention as the day rollup
    doc["aggregate"]["buckets"] = {"met": [], "not_met": [], "not_evaluable": []}
    doc["aggregate"]["buckets"][verdict].append(doc["claims"][0]["id"])
    return doc


class MergeResultV0Documents(unittest.TestCase):
    def test_concatenates_claims_and_recomputes_buckets(self):
        d1 = _day_doc("2026-09-23", "g1", "met")
        d2 = _day_doc("2026-09-24", "g1", "not_met")
        merged = merge_result_v0_documents([d1, d2], "two days", "2026-09-25T00:00:00Z")
        self.assertEqual(len(merged["claims"]), 2)
        self.assertEqual(merged["aggregate"]["coverage"]["evaluated_population"], 2)
        self.assertEqual(merged["aggregate"]["buckets"]["met"], ["2026-09-23::g1::x"])
        self.assertEqual(merged["aggregate"]["buckets"]["not_met"], ["2026-09-24::g1::x"])
        self.assertEqual(merged["view"]["title"], "two days")
        self.assertEqual(merged["generated_at"], "2026-09-25T00:00:00Z")

    def test_a_single_document_merges_to_itself_in_shape(self):
        d1 = _day_doc("2026-09-23", "g1", "met")
        merged = merge_result_v0_documents([d1], "one day", "2026-09-25T00:00:00Z")
        self.assertEqual(len(merged["claims"]), 1)

    def test_no_documents_is_refused(self):
        with self.assertRaises(RollupError):
            merge_result_v0_documents([], "nothing", "2026-09-25T00:00:00Z")

    def test_mismatched_contract_refs_are_refused(self):
        d1 = _day_doc("2026-09-23", "g1", "met", contract_ref="spec-a@1")
        d2 = _day_doc("2026-09-24", "g1", "met", contract_ref="spec-b@1")
        with self.assertRaisesRegex(RollupError, "more than one contract_ref"):
            merge_result_v0_documents([d1, d2], "mixed", "2026-09-25T00:00:00Z")

    def test_duplicate_claim_ids_are_refused(self):
        d1 = _day_doc("2026-09-23", "g1", "met")
        d2 = _day_doc("2026-09-23", "g1", "not_met")  # same day+group -- same claim id, a real collision
        with self.assertRaisesRegex(RollupError, "share claim id"):
            merge_result_v0_documents([d1, d2], "collision", "2026-09-25T00:00:00Z")

    def test_claims_that_disagree_on_out_of_scope_allowed_are_refused(self):
        # A Result built before #774 has no flag on a granted requirement; one built after has it.
        new, _ = build_result_v0("new", {"x": "met"}, {"x": "cd" * 32}, "2026-09-30T00:00:00Z", ("x",),
                                 CONTRACT_REF, {"x": "judged"}, allow_out_of_scope=True, case_scoped_ids=True,
                                 out_of_scope_allowed={"x"})
        old, _ = build_result_v0("old", {"x": "met"}, {"x": "cd" * 32}, "2026-09-29T00:00:00Z", ("x",),
                                 CONTRACT_REF, {"x": "judged"}, case_scoped_ids=True)
        with self.assertRaisesRegex(RollupError, "disagree on out_of_scope_allowed.*'x'"):
            merge_result_v0_documents([old, new], "t", "2026-09-30T00:00:00Z")
        merged = merge_result_v0_documents([new], "t", "2026-09-30T00:00:00Z")
        self.assertEqual(merged["aggregate"]["buckets"]["out_of_scope"], [])
        RESULT_SCHEMA.validate(merged)

    def test_excluded_not_applicable_is_summed_across_documents(self):
        d1 = _day_doc("2026-09-23", "g1", "met")
        d1["aggregate"]["coverage"]["excluded_not_applicable"] = 3
        d2 = _day_doc("2026-09-24", "g2", "met")
        d2["aggregate"]["coverage"]["excluded_not_applicable"] = 5
        merged = merge_result_v0_documents([d1, d2], "t", "2026-09-25T00:00:00Z")
        self.assertEqual(merged["aggregate"]["coverage"]["excluded_not_applicable"], 8)


DATED = "task_resolution.right_change"
EFFECTIVE = "2027-12-02"


def _check_applicability(test, doc):
    """Section 4.3, asserted directly (the vendored schema checks only shapes): every in-force claim
    is in exactly its verdict bucket, a later one in none; population, unknown_count and
    not_yet_in_force count what the rule says; every claim of a requirement carries one date."""
    RESULT_SCHEMA.validate(doc)
    claims = doc["claims"]
    as_of = result_v0.as_of_date(doc["generated_at"]) if any("applies_from" in c for c in claims) else None
    later = {c["id"] for c in claims if as_of and c.get("applies_from", "") > as_of}
    in_force = [c for c in claims if c["id"] not in later]
    buckets = doc["aggregate"]["buckets"]
    for c in claims:
        holding = [v for v, ids in buckets.items() if c["id"] in ids]
        test.assertEqual(holding, [] if c["id"] in later else [c["verdict"]], c["id"])
    test.assertEqual(sum(len(ids) for ids in buckets.values()), len(in_force))
    coverage = doc["aggregate"]["coverage"]
    test.assertEqual(coverage["evaluated_population"], len(in_force))
    test.assertEqual(coverage["unknown_count"], sum(1 for c in in_force if c["sufficiency"] == "UNKNOWN"))
    if later:
        test.assertEqual(coverage["not_yet_in_force"], len(later))
    else:
        test.assertNotIn("not_yet_in_force", coverage)
    dates = {}
    for c in claims:
        dates.setdefault((c["contract_ref"], c["requirement_ref"]), set()).add(c.get("applies_from"))
    test.assertTrue(all(len(v) == 1 for v in dates.values()), dates)
    return later


class _Contracts(unittest.TestCase):
    """Each test reads contracts from a folder of its own (published_contracts.CONTRACTS_DIR)."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        patcher = mock.patch.object(published_contracts, "CONTRACTS_DIR", self.root)
        patcher.start()
        self.addCleanup(patcher.stop)

    def contract(self, dates, ref="dated-test@1"):
        """Publish `ref` with one requirement per criterion, each in `dates` dated; returns ref."""
        id_, _, version = ref.rpartition("@")
        reqs = [dict({"id": c, "profile": "obligation" if c in dates else "outcome"},
                     **({"clause": {"instrument": "test", "article": "1", "effective_from": dates[c]}}
                        if c in dates else {})) for c in ALL_CRITERIA]
        path = published_contracts.published_path(id_, version, self.root)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps({"id": id_, "version": version, "requirements": reqs}))
        return ref

    def day(self, generated_at, verdicts=None, dates=None, cases=("c1", "c2"), ref=None, **kw):
        if ref is None:
            ref = self.contract({DATED: EFFECTIVE} if dates is None else dates,
                                f"dated-test-{len(list(self.root.iterdir()))}@1")
        return build_result_v0_for_day("day", [(c, dict(verdicts or ALL_MET), DIGESTS, ALL_JUDGED) for c in cases],
                                       generated_at, ALL_CRITERIA, ref, **kw)


class AppliesFrom(_Contracts):
    """#799, AAC spec/evidence-result-v0.md section 4.3: a claim of a dated requirement carries
    `applies_from`; one dated after the UTC date of generated_at is later: in no bucket, in neither
    evaluated_population nor unknown_count, counted in not_yet_in_force."""

    def later_ids(self, doc):
        return sorted(c["id"] for c in doc["claims"] if c["id"] in _check_applicability(self, doc))

    def test_every_claim_of_the_dated_requirement_and_no_other_carries_the_date(self):
        doc = self.day("2027-12-01T12:00:00Z")
        for c in doc["claims"]:
            self.assertEqual(c.get("applies_from"), EFFECTIVE if c["requirement_ref"] == DATED else None, c["id"])

    def test_the_day_before_the_date_in_utc_the_claims_are_later(self):
        doc = self.day("2027-12-01T23:59:59Z")
        self.assertEqual(self.later_ids(doc), [f"c1::{DATED}", f"c2::{DATED}"])
        self.assertEqual(doc["aggregate"]["coverage"],
                         {"evaluated_population": 16, "excluded_not_applicable": 0, "unknown_count": 0,
                          "not_yet_in_force": 2})
        later = next(c for c in doc["claims"] if c["requirement_ref"] == DATED)
        self.assertEqual((later["verdict"], later["sufficiency"]), ("met", "SATISFIED"))  # kept, as readiness

    def test_on_the_date_and_after_it_the_claims_are_in_force(self):
        for generated_at in ("2027-12-02T00:00:00Z", "2027-12-03T00:00:00Z"):
            doc = self.day(generated_at)
            self.assertEqual(self.later_ids(doc), [], generated_at)
            self.assertEqual(doc["aggregate"]["coverage"],
                             {"evaluated_population": 18, "excluded_not_applicable": 0, "unknown_count": 0})
            self.assertIn(f"c1::{DATED}", doc["aggregate"]["buckets"]["met"])

    def test_the_utc_date_decides_across_an_offset(self):
        # 23:30 at -01:00 on the 1st is 00:30 UTC on the 2nd: in force.
        self.assertEqual(self.later_ids(self.day("2027-12-01T23:30:00-01:00")), [])
        # 00:30 at +01:00 on the 2nd is 23:30 UTC on the 1st: later.
        self.assertEqual(len(self.later_ids(self.day("2027-12-02T00:30:00+01:00"))), 2)
        # Lower-case t and z, and a fraction, are the same date-time.
        self.assertEqual(self.later_ids(self.day("2027-12-02t00:00:00.5z")), [])

    def test_a_generated_at_outside_the_grammar_is_refused_when_a_claim_is_dated(self):
        for bad in ("2027-12-02", "2027-12-02T00:00:00", "2027-12-02 00:00:00Z", "2027-02-29T00:00:00Z",
                    "2027-12-02T24:00:00Z", "2027-12-02T23:60:00Z", "2027-12-02T23:59:60Z",
                    "2027-12-02T00:00:00+24:00", "2027-12-02T00:00:00+01:60", "2027-12-02T00:00:00+0100",
                    "２027-12-02T00:00:00Z", "2027-12-02T00:00:00Z\n", "0000-01-01T00:00:00Z",
                    "9999-12-31T23:30:00-01:00", "2027-12-02T00:00:00.Z", None,
                    # AAC's checker reads the local date first: year 0000 is no date, even when its
                    # UTC date would be 0001-01-01.
                    "0000-12-31T23:30:00-01:00"):
            with self.assertRaisesRegex(RollupError, "generated_at", msg=bad):
                self.day(bad)
        with self.assertRaisesRegex(RollupError, "generated_at"):
            result_v0.as_of_date("0001-01-01T00:30:00+01:00")  # 0000-12-31 in UTC
        self.assertEqual(result_v0.as_of_date("9999-12-31T23:30:00+01:00"), "9999-12-31")
        self.assertEqual(result_v0.as_of_date("2028-02-29T00:00:00Z"), "2028-02-29")
        # An undated Result keeps reading generated_at as it always did.
        self.assertEqual(self.day("2027-12-02", dates={})["generated_at"], "2027-12-02")

    def test_an_applies_from_that_is_not_a_calendar_date_is_refused(self):
        for bad in ("2027-02-29", "2027-13-01", "2027-12-00", "0000-01-01", "2027-1-01", "27-12-02",
                    "２027-12-02", "2027-12-02\n", "2027-12-02T00:00:00Z", 20271202):
            with self.assertRaisesRegex(RollupError, "clause.effective_from .* is not a calendar date", msg=repr(bad)):
                self.day("2027-12-02T00:00:00Z", dates={DATED: bad})
        with self.assertRaisesRegex(RollupError, "applies_from"):
            claim_for("x", "met", CONTRACT_REF, "judged", "cd" * 32, applies_from="2027-02-29")
        self.assertEqual(self.later_ids(self.day("2027-12-02T00:00:00Z", dates={DATED: "2028-02-29"})),
                         [f"c1::{DATED}", f"c2::{DATED}"])

    def test_mixed_dated_and_undated_and_several_dates(self):
        other = "policy_compliance.within_fare_rules"
        doc = self.day("2026-12-02T08:00:00Z", verdicts=dict(ALL_MET, **{other: "not_met", DATED: "not_evaluable"}),
                         dates={DATED: "2027-12-02", other: "2026-12-02", "task_resolution.done_in_full": "2025-02-02"})
        self.assertEqual(self.later_ids(doc), [f"c1::{DATED}", f"c2::{DATED}"])
        self.assertEqual(doc["aggregate"]["buckets"]["not_met"], [f"c1::{other}", f"c2::{other}"])
        self.assertEqual(doc["aggregate"]["buckets"]["not_evaluable"], [])
        self.assertEqual(doc["aggregate"]["coverage"]["not_yet_in_force"], 2)

    def test_a_later_granted_out_of_scope_claim_keeps_its_verdict_evidence_and_grant_in_no_bucket(self):
        doc = self.day("2027-12-01T00:00:00Z", verdicts=dict(ALL_MET, **{DATED: "out_of_scope"}), cases=("c1",),
                       allow_out_of_scope=True, out_of_scope_allowed={DATED})
        self.assertEqual(self.later_ids(doc), [f"c1::{DATED}"])
        claim = next(c for c in doc["claims"] if c["requirement_ref"] == DATED)
        self.assertEqual((claim["verdict"], claim["sufficiency"], claim["evidence"], claim["out_of_scope_allowed"]),
                         ("out_of_scope", "SATISFIED", CITED, True))
        # The bucket follows the grant (section 4.2) and stays, empty: its only carrier is later.
        self.assertEqual(doc["aggregate"]["buckets"]["out_of_scope"], [])

    def test_the_legacy_exclusion_and_the_refusal_are_unchanged_by_a_date(self):
        other = "policy_compliance.within_fare_rules"
        dates = {DATED: EFFECTIVE, other: EFFECTIVE}
        verdicts = dict(ALL_MET, **{DATED: "out_of_scope"})
        # Under a legacy contract version an ungranted out_of_scope is still the exclusion, later or not.
        doc = self.day("2027-12-01T00:00:00Z", verdicts=verdicts, cases=("c1",), allow_out_of_scope=True,
                       ref=self.contract(dates, LEGACY_REF))
        self.assertNotIn(f"c1::{DATED}", [c["id"] for c in doc["claims"]])
        self.assertEqual(self.later_ids(doc), [f"c1::{other}"])
        self.assertEqual(doc["aggregate"]["coverage"],
                         {"evaluated_population": 7, "excluded_not_applicable": 1, "unknown_count": 0,
                          "not_yet_in_force": 1})
        # Under any other version it is refused, later or not.
        with self.assertRaisesRegex(RollupError, "does not grant it"):
            self.day("2027-12-01T00:00:00Z", verdicts=verdicts, cases=("c1",), allow_out_of_scope=True, dates=dates)

    def test_build_result_v0_dates_its_claims_too(self):
        doc, resolved = build_result_v0("case", ALL_MET, DIGESTS, "2027-12-01T00:00:00Z", ALL_CRITERIA,
                                        self.contract({DATED: EFFECTIVE}), ALL_JUDGED)
        self.assertTrue(resolved)
        self.assertEqual(self.later_ids(doc), [DATED])


def _unknown(doc, claim_id):
    """Mark one claim's sufficiency UNKNOWN (a Result another producer built: this module's own
    claims never resolve UNKNOWN)."""
    claim = next(c for c in doc["claims"] if c["id"] == claim_id)
    claim["sufficiency"] = "UNKNOWN"
    claim["verdict"] = "not_evaluable"
    claim["presentation"]["status"] = "UNKNOWN"
    return doc


class MergeAppliesFrom(_Contracts):
    """merge_result_v0_documents derives applicability again at the merged generated_at and refuses
    claims of one requirement that disagree on applies_from (section 4.3)."""

    def test_a_merge_whose_generated_at_crosses_the_date_puts_the_claims_in_force(self):
        ref = self.contract({DATED: EFFECTIVE})
        before = self.day("2027-12-01T23:59:59Z", cases=("c1",), ref=ref)
        self.assertEqual(before["aggregate"]["coverage"]["not_yet_in_force"], 1)
        merged = merge_result_v0_documents([before, self.day("2027-12-01T12:00:00Z", cases=("c2",), ref=ref)], "t",
                                           "2027-12-02T00:00:00Z")
        self.assertEqual(_check_applicability(self, merged), set())
        self.assertEqual(merged["aggregate"]["coverage"]["evaluated_population"], 18)
        back = merge_result_v0_documents([self.day("2027-12-03T00:00:00Z", cases=("c1",))], "t",
                                         "2027-12-01T23:59:59+00:00")
        self.assertEqual(_check_applicability(self, back), {f"c1::{DATED}"})

    def test_a_later_unknown_claim_is_in_neither_count_an_in_force_one_is_counted(self):
        doc = _unknown(_unknown(self.day("2027-12-01T00:00:00Z"), f"c1::{DATED}"), "c1::task_resolution.done_in_full")
        merged = merge_result_v0_documents([doc], "t", "2027-12-01T00:00:00Z")
        self.assertEqual(_check_applicability(self, merged), {f"c1::{DATED}", f"c2::{DATED}"})
        self.assertEqual(merged["aggregate"]["coverage"],
                         {"evaluated_population": 16, "excluded_not_applicable": 0, "unknown_count": 1,
                          "not_yet_in_force": 2})
        merged = merge_result_v0_documents([doc], "t", "2027-12-02T00:00:00Z")
        self.assertEqual(merged["aggregate"]["coverage"]["unknown_count"], 2)
        _check_applicability(self, merged)

    def test_an_undated_merge_keeps_an_in_force_unknown_claims_count(self):
        # d623ff8e's merge wrote unknown_count 0 here (AAC vector pos-example-org-recorded-absence-result has 1).
        doc = _unknown(_day_doc("2026-09-23", "g1", "met"), "2026-09-23::g1::x")
        merged = merge_result_v0_documents([doc, _day_doc("2026-09-24", "g1", "met")], "t", "2026-09-25T00:00:00Z")
        self.assertEqual(merged["aggregate"]["coverage"],
                         {"evaluated_population": 2, "excluded_not_applicable": 0, "unknown_count": 1})
        self.assertEqual(merged["aggregate"]["buckets"]["not_evaluable"], ["2026-09-23::g1::x"])
        _check_applicability(self, merged)

    def test_claims_of_one_requirement_that_disagree_on_applies_from_are_refused(self):
        # Two documents citing one contract_ref but copied from different states of it (one built
        # before the contract was dated, or from a changed date): never merged.
        ref = self.contract({DATED: EFFECTIVE})
        a = self.day("2027-12-01T00:00:00Z", cases=("c1",), ref=ref)
        for change in ({"applies_from": "2027-12-03"}, {}):
            other = self.day("2027-12-01T00:00:00Z", cases=("c2",), ref=ref)
            claim = next(c for c in other["claims"] if c["requirement_ref"] == DATED)
            claim.pop("applies_from")
            claim.update(change)
            with self.assertRaisesRegex(RollupError, f"disagree on applies_from.*{DATED}"):
                merge_result_v0_documents([a, other], "t", "2027-12-01T00:00:00Z")

    def test_a_document_whose_claims_lack_the_published_date_is_refused_even_alone(self):
        # A Result built before #799 copied the date, citing a dated contract: merged as it is, it
        # would count a requirement not yet in force as in force.
        ref = self.contract({DATED: EFFECTIVE})
        for change in ({}, {"applies_from": "2027-12-03"}):
            old = self.day("2027-12-01T00:00:00Z", ref=ref)
            for c in old["claims"]:
                if c["requirement_ref"] == DATED:
                    c.pop("applies_from")
                    c.update(change)
            with self.assertRaisesRegex(RollupError, f"{DATED}.*do not carry the date the published contract"):
                merge_result_v0_documents([old], "t", "2027-12-01T00:00:00Z")

    def test_an_invented_date_on_an_undated_requirement_of_a_published_contract_is_refused(self):
        other = "policy_compliance.within_fare_rules"
        ref = self.contract({DATED: EFFECTIVE})
        doc = self.day("2027-12-01T00:00:00Z", ref=ref)
        for c in doc["claims"]:
            if c["requirement_ref"] == other:
                c["applies_from"] = "2027-12-02"
        with self.assertRaisesRegex(RollupError, f"{other}.*do not carry the date the published contract"):
            merge_result_v0_documents([doc], "t", "2027-12-01T00:00:00Z")
        # A malformed ref, or an unpublished version of a dated contract, is refused before the
        # fallback below applies.
        id_ = ref.partition("@")[0]
        for bad in (f"{id_}@1@2", f"{id_}@2", "not-published@1@2"):
            for c in doc["claims"]:
                c["contract_ref"] = bad
            with self.assertRaisesRegex(RollupError, "not published|<id>@<version>", msg=bad):
                merge_result_v0_documents([doc], "t", "2027-12-01T00:00:00Z")
        # A contract that is not published here has no dates to hold the claims to: they only agree.
        for c in doc["claims"]:
            c["contract_ref"] = "not-published@1"
        merged = merge_result_v0_documents([doc], "t", "2027-12-01T00:00:00Z")
        self.assertEqual(merged["aggregate"]["coverage"]["not_yet_in_force"], 4)

    def test_an_applies_from_that_is_not_a_date_is_refused_by_name_in_a_merge(self):
        for bad in ([], {}, 20271202, "2027-02-29"):
            doc = self.day("2027-12-01T00:00:00Z")
            doc["claims"][0]["applies_from"] = bad
            with self.assertRaisesRegex(RollupError, "applies_from", msg=repr(bad)):
                merge_result_v0_documents([doc], "t", "2027-12-01T00:00:00Z")

    def test_a_merge_refuses_a_generated_at_outside_the_grammar_when_a_claim_is_dated(self):
        with self.assertRaisesRegex(RollupError, "generated_at"):
            merge_result_v0_documents([self.day("2027-12-01T00:00:00Z")], "t", "2027-12-01T00:00:00")


class EveryProducerCopiesTheDate(unittest.TestCase):
    """The builders read the dates themselves from the published contract the Result cites, so a
    producer that passes no date (judge/report_spec.py, compiler/studio/terms.py,
    examples/terms-pack-report/evaluator.py) still dates a claim of a dated requirement (#799)."""

    def test_a_claim_citing_the_eu_contract_is_dated_from_it(self):
        ids = ("art26_11.ai_decision_notice", "art26_11.eu_26_11", "art5d.eu_05d", "not.in_the_contract")
        for ref, version_dates in (("eu-ai-act-obligations@0.5.1", ("2027-12-02", "2027-12-02", "2026-12-02")),
                                   ("eu-ai-act-obligations@0.4.0", ("2027-12-02", "2027-12-02", "2026-12-02")),
                                   ("eu-ai-act-obligations@0.3.0", (None, None, None))):
            doc = build_result_v0_for_day("day", [("c", {i: "met" for i in ids}, {i: "cd" * 32 for i in ids},
                                                   {i: "recomputed" for i in ids})],
                                          "2026-12-02T12:00:00Z", ids, ref)
            self.assertEqual([c.get("applies_from") for c in doc["claims"]], [*version_dates, None], ref)
            later = _check_applicability(self, doc)
            self.assertEqual(later, {"c::art26_11.ai_decision_notice", "c::art26_11.eu_26_11"} if version_dates[0] else set())

    def test_a_contract_date_that_is_not_a_calendar_date_is_refused_before_any_claim(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        with mock.patch.object(published_contracts, "CONTRACTS_DIR", pathlib.Path(tmp.name)):
            for i, bad in enumerate(("2027-02-29", "", "2027-12-2")):
                path = published_contracts.published_path("bad", str(i), pathlib.Path(tmp.name))
                path.parent.mkdir(exist_ok=True)
                path.write_text(json.dumps({"id": "bad", "version": str(i), "requirements": [
                    {"id": "x", "profile": "obligation",
                     "clause": {"instrument": "i", "article": "1", "effective_from": bad}}]}))
                with self.assertRaisesRegex(RollupError, "clause.effective_from", msg=repr(bad)):
                    result_v0.contract_dates(f"bad@{i}", "2027-01-01T00:00:00Z")

    def test_an_unpublished_version_of_the_dated_contract_is_refused(self):
        with self.assertRaisesRegex(RollupError, "eu-ai-act-obligations@0.5.99 is not published"):
            build_result_v0("c", {"x": "met"}, {"x": "cd" * 32}, "2026-12-02T00:00:00Z", ("x",),
                            "eu-ai-act-obligations@0.5.99", {"x": "judged"})


class UndatedOutputUnchanged(unittest.TestCase):
    """At fixed inputs, an undated Result is byte for byte what origin/main d623ff8e built (#799)."""

    def test_the_bytes_are_d623ff8e_s(self):
        oos, never = "task_resolution.right_change", "grounded_communication.no_invented_policy"
        granted = frozenset(ALL_CRITERIA) - {never}
        # d623ff8e wrote GAP for every not_evaluable claim; the producer now states which (#1781), so the same
        # bytes come from a producer that states GAP.
        gap = {"task_resolution.done_in_full": {"evidence_state": "GAP"}}
        verdicts = dict(ALL_MET, **{oos: "out_of_scope", "policy_compliance.within_fare_rules": "not_met",
                                    "task_resolution.done_in_full": "not_evaluable"})
        case, _ = build_result_v0("case-a", verdicts, DIGESTS, "2026-09-30T00:00:00Z", ALL_CRITERIA, CONTRACT_REF,
                                  ALL_JUDGED, allow_out_of_scope=True, never_out_of_scope={never},
                                  case_scoped_ids=True, out_of_scope_allowed=granted, claim_extras=gap)
        day = build_result_v0_for_day("2026-09-30", [("case-b", verdicts, DIGESTS, ALL_JUDGED),
                                                     ("case-c", ALL_MET, DIGESTS, ALL_JUDGED)],
                                      "2026-09-30T23:59:59Z", ALL_CRITERIA, CONTRACT_REF, allow_out_of_scope=True,
                                      never_out_of_scope={never}, out_of_scope_allowed=granted,
                                      claim_extras={"case-b": gap})
        merged = merge_result_v0_documents([case, day], "two", "2026-10-01T00:00:00Z")
        sha = [hashlib.sha256(json.dumps(d, indent=2).encode()).hexdigest() for d in (case, day, merged)]
        # The one change since: the GAP claim's presentation status is NOT_FOUND (no record found), no longer the
        # INSUFFICIENT every not_evaluable claim carried (evidencebook#1906).
        self.assertEqual(sha, ["d5604337bb1bc366999d51a3f194a7e1a61d32eeed6306db26c00fa1a519c958",
                               "df4778ac1888a5fc09fa239e82674ac35cf5d6b4346fa20c22acd89b088b1670",
                               "9336ed3c86cb913996e7af508e76546ea97c56bf7a05a93e545a35cd452a3c3b"])


def _provenance_day(cases, modes, period="day:2026-09-23"):
    """A day document over `cases`, each stating the mode `modes` gives it (a case missing from it
    states none)."""
    provenance = {c: (modes[c], f"{i:02x}" * 32) for i, c in enumerate(cases, 1) if c in modes}
    return build_result_v0_for_day(period, [(c, ALL_MET, DIGESTS, {k: "judged" for k in ALL_CRITERIA}) for c in cases],
                                   "2026-09-23T23:59:59Z", ALL_CRITERIA, CONTRACT_REF, case_provenance=provenance)


class CoverageReport(unittest.TestCase):
    """A Result over conversations counts each case record's own provenance mode, so a day of
    backfilled cases reads as imported; a case that states none leaves the report out."""

    def test_backfilled_cases_make_a_backfill_only_result(self):
        doc = _provenance_day(["case-a", "case-b"], {"case-a": "backfilled", "case-b": "backfilled"})
        report = doc["coverage_report"]
        self.assertEqual(report["spec_version"], "coverage-report/v0")
        self.assertEqual(report["contract_ref"], CONTRACT_REF)
        self.assertEqual({r["requirement_ref"] for r in report["requirements"]}, set(ALL_CRITERIA))
        for row in report["requirements"]:
            (source,) = row["sources"]
            self.assertEqual((source["record_count"], source["backfilled_count"], source["contemporaneous_count"]), (2, 2, 0))
            self.assertEqual(len(source["evidence"]), 2)
            self.assertEqual(len(row["claim_ids"]), 2)
        self.assertEqual(report["summary"]["requirements"], len(ALL_CRITERIA))
        self.assertTrue(terms.backfill_only(doc))

    def test_one_contemporaneous_case_is_not_backfill_only(self):
        doc = _provenance_day(["case-a", "case-b"], {"case-a": "backfilled", "case-b": "contemporaneous"})
        source = doc["coverage_report"]["requirements"][0]["sources"][0]
        self.assertEqual((source["backfilled_count"], source["contemporaneous_count"]), (1, 1))
        self.assertFalse(terms.backfill_only(doc))

    def test_a_case_that_states_no_mode_leaves_the_report_out(self):
        doc = _provenance_day(["case-a", "case-b"], {"case-a": "backfilled"})
        self.assertNotIn("coverage_report", doc)
        self.assertFalse(terms.backfill_only(doc))

    def test_an_unknown_mode_leaves_the_report_out(self):
        self.assertIsNone(coverage_report_for_cases(
            [{"id": "c::x", "requirement_ref": "x"}], CONTRACT_REF, {"c": ("replayed", "ab" * 32)}))

    def test_no_provenance_given_builds_no_report(self):
        doc = build_result_v0_for_day("day:2026-09-23", [("case-a", ALL_MET, DIGESTS, {c: "judged" for c in ALL_CRITERIA})],
                                       "2026-09-23T23:59:59Z", ALL_CRITERIA, CONTRACT_REF)
        self.assertNotIn("coverage_report", doc)

    def test_an_out_of_scope_criterion_has_no_source_row_for_that_case(self):
        verdicts = dict(ALL_MET, **{ALL_CRITERIA[0]: "out_of_scope"})
        doc = build_result_v0_for_day(
            "day:2026-09-23", [("case-a", verdicts, DIGESTS, {c: "judged" for c in ALL_CRITERIA}),
                               ("case-b", ALL_MET, DIGESTS, {c: "judged" for c in ALL_CRITERIA})],
            "2026-09-23T23:59:59Z", ALL_CRITERIA, LEGACY_REF, allow_out_of_scope=True,
            case_provenance={"case-a": ("backfilled", "aa" * 32), "case-b": ("backfilled", "bb" * 32)})
        rows = {r["requirement_ref"]: r["sources"][0] for r in doc["coverage_report"]["requirements"]}
        self.assertEqual(rows[ALL_CRITERIA[0]]["record_count"], 1)
        self.assertEqual(rows[ALL_CRITERIA[1]]["record_count"], 2)

    def test_the_merge_sums_the_days_and_stays_backfill_only(self):
        d1 = _provenance_day(["case-a"], {"case-a": "backfilled"}, "day:2026-09-23")
        d2 = _provenance_day(["case-b", "case-c"], {"case-b": "backfilled", "case-c": "backfilled"}, "day:2026-09-24")
        merged = merge_result_v0_documents([d1, d2], "two days", "2026-09-25T00:00:00Z")
        for row in merged["coverage_report"]["requirements"]:
            (source,) = row["sources"]
            self.assertEqual((source["record_count"], source["backfilled_count"]), (3, 3))
            self.assertEqual(len(source["evidence"]), 3)
            self.assertEqual(len(row["claim_ids"]), 3)
        self.assertTrue(terms.backfill_only(merged))

    def test_the_merge_drops_the_report_when_a_day_has_none(self):
        d1 = _provenance_day(["case-a"], {"case-a": "backfilled"}, "day:2026-09-23")
        d2 = _provenance_day(["case-b"], {}, "day:2026-09-24")
        merged = merge_result_v0_documents([d1, d2], "two days", "2026-09-25T00:00:00Z")
        self.assertNotIn("coverage_report", merged)
        self.assertIsNone(merge_coverage_reports([d1["coverage_report"], None]))

    def test_the_merge_does_not_change_the_days_it_was_given(self):
        d1 = _provenance_day(["case-a"], {"case-a": "backfilled"}, "day:2026-09-23")
        d2 = _provenance_day(["case-b"], {"case-b": "backfilled"}, "day:2026-09-24")
        merge_result_v0_documents([d1, d2], "two days", "2026-09-25T00:00:00Z")
        self.assertEqual(d1["coverage_report"]["requirements"][0]["sources"][0]["record_count"], 1)


if __name__ == "__main__":
    unittest.main()


def _book_capsulectl():
    """A capsulectl that loads the capsulectl-book plugin: CAPSULECTL with CAPSULECTL_PLUGIN_ROOTS, as
    scripts/skills-check.sh's report jobs set them."""
    import os
    ctl, roots = os.environ.get("CAPSULECTL"), os.environ.get("CAPSULECTL_PLUGIN_ROOTS")
    return ctl if ctl and roots else None


@unittest.skipUnless(_book_capsulectl(), "set CAPSULECTL and CAPSULECTL_PLUGIN_ROOTS (a capsulectl-book plugin)")
class SealedByCapsulectl(unittest.TestCase):
    """#798: a Result whose claims are all, or partly, granted out_of_scope is sealed by
    `capsulectl book result build`, which checks the vendored schema and recomputes the counts."""

    def setUp(self):
        import os
        import shutil
        import subprocess
        import tempfile
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        (self.tmp / "home" / ".config").mkdir(parents=True)
        self.env = dict(os.environ, HOME=str(self.tmp / "home"), XDG_CONFIG_HOME=str(self.tmp / "home" / ".config"))
        self.ctl = _book_capsulectl()

        def ctl(*args):
            proc = subprocess.run([self.ctl, *args], capture_output=True, text=True, env=self.env,
                                  stdin=subprocess.DEVNULL)
            return proc
        self.run_ctl = ctl
        keys = {}
        for name in ("producer", "checkpoint"):
            proc = ctl("key", "generate", "--output", str(self.tmp / f"{name}.seed"))
            self.assertEqual(proc.returncode, 0, proc.stderr)
            keys[name] = json.loads(proc.stdout)["public_key"]
        for args in (["profile", "create", "--name", "t", "--type", "jsonl", "--jsonl-path", str(self.tmp / "store"),
                      "--namespace", "ns", "--log-id", "l", "--log", "book", "--operator", "op",
                      "--signing-key-file", str(self.tmp / "producer.seed"), "--trusted-key", keys["producer"],
                      "--checkpoint-signing-key-file", str(self.tmp / "checkpoint.seed"),
                      "--checkpoint-trusted-key", keys["checkpoint"]],
                     ["store", "init", "--profile", "t"]):
            proc = ctl(*args)
            self.assertEqual(proc.returncode, 0, proc.stderr)
        request = self.tmp / "request.json"
        request.write_text(json.dumps({
            "spec_version": "capsule-seal-request/v1",
            "capsule": {"ActionID": "urn:test:798", "ActionType": "fyi", "Operator": "op", "Developer": "test",
                        "Timestamp": "2026-12-01T00:00:00Z"},
            "payload": {"record_type": "clause-report/v1", "test": 798}}))
        proc = ctl("publish", "--profile", "t", "--request", str(request))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.cited = json.loads(proc.stdout)["capsule_id"]

    def build(self, name, doc):
        path = self.tmp / f"{name}.json"
        path.write_text(json.dumps(doc))
        return self.run_ctl("book", "result", "build", "--profile", "t", "--result", str(path),
                            "--out", str(self.tmp / f"{name}-sealed.json"))

    def test_mixed_and_all_out_of_scope_results_are_sealed(self):
        criteria = ["a.one", "a.two"]
        for name, verdicts in (("all", {"a.one": "out_of_scope", "a.two": "out_of_scope"}),
                               ("mixed", {"a.one": "met", "a.two": "out_of_scope"})):
            doc, _ = build_result_v0("case", verdicts, {c: [self.cited] for c in criteria}, "2026-12-01T00:00:00Z",
                                     criteria, "x@2", {c: "recomputed" for c in criteria}, allow_out_of_scope=True,
                                     out_of_scope_allowed=set(criteria))
            RESULT_SCHEMA.validate(doc)
            with self.subTest(result=name):
                proc = self.build(name, doc)
                self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
                self.assertEqual(json.loads(proc.stdout)["claims"], 2)
