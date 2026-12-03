"""Unit tests for scripts/result_v0.py's internal shape and consistency only.

These do NOT validate against the Evidence Result v0 JSON Schema or `capsulectl
result build`'s Go checker. They check that this module's own output is internally
consistent with the schema's allOf rules (sufficiency <-> verdict; buckets partition
every claim exactly once) and that it fails closed the same way scripts/rollup.py
does.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import json
import pathlib
import sys
import unittest

import jsonschema

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / "scripts"))

import result_v0  # noqa: E402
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
    (pathlib.Path(__file__).resolve().parent / "fixtures" / "evidence-result-v0.json").read_bytes()))


class ResolveContractRef(unittest.TestCase):
    def test_uses_the_spec_s_own_contract_ref_when_present(self):
        spec = {"contract": "airline-support-outcomes/v1", "contract_ref": "airline-support-outcomes@1.3.0"}
        self.assertEqual(resolve_contract_ref(spec), "airline-support-outcomes@1.3.0")

    def test_falls_back_to_an_at_1_placeholder_with_no_contract_ref_field(self):
        # packs/tau2-outcomes/compiled/compiled.json's own shape: hand-authored before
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
        # criterion later flipped to tier: recomputed (scripts/pack_compile.py)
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
    out_of_scope_allowed, scripts/evidence_contract.py grants_out_of_scope): a claim
    without the flag may not carry the verdict (Result v0 section 4.2). It is refused,
    except under a legacy contract version (LEGACY_REF, #798), where it stays the
    population exclusion it was before section 4.2, counted in
    aggregate.coverage.excluded_not_applicable."""

    def test_an_ungranted_out_of_scope_is_refused_under_any_other_contract(self):
        verdicts = dict(ALL_MET, **{"task_resolution.right_change": "out_of_scope"})
        for ref in (CONTRACT_REF, "eu-ai-act-obligations@0.5.1", "eu-ai-act-obligations@0.6.0",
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


def _provenance_day(cases, modes, period="day:2026-09-23"):
    """A day document over `cases`, each stating the mode `modes` gives it (a case missing from it
    states none)."""
    provenance = {c: (modes[c], f"{i:02x}" * 32) for i, c in enumerate(cases, 1) if c in modes}
    return build_result_v0_for_day(period, [(c, ALL_MET, DIGESTS, {k: "judged" for k in ALL_CRITERIA}) for c in cases],
                                   "2026-09-23T23:59:59Z", ALL_CRITERIA, CONTRACT_REF, case_provenance=provenance)


def _backfill_only(doc):
    """capsule-viewer's reading (scripts/studio/terms.py backfill_only)."""
    rows = (doc.get("coverage_report") or {}).get("requirements", [])
    sources = [s for r in rows for s in r["sources"]]
    return bool(sources) and all(s["contemporaneous_count"] == 0 and s["backfilled_count"] == s["record_count"]
                                 for s in sources)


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
        self.assertTrue(_backfill_only(doc))

    def test_one_contemporaneous_case_is_not_backfill_only(self):
        doc = _provenance_day(["case-a", "case-b"], {"case-a": "backfilled", "case-b": "contemporaneous"})
        source = doc["coverage_report"]["requirements"][0]["sources"][0]
        self.assertEqual((source["backfilled_count"], source["contemporaneous_count"]), (1, 1))
        self.assertFalse(_backfill_only(doc))

    def test_a_case_that_states_no_mode_leaves_the_report_out(self):
        doc = _provenance_day(["case-a", "case-b"], {"case-a": "backfilled"})
        self.assertNotIn("coverage_report", doc)
        self.assertFalse(_backfill_only(doc))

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
        self.assertTrue(_backfill_only(merged))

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
    scripts/check.sh's report jobs set them."""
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
