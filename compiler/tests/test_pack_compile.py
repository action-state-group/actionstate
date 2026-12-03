"""Unit tests for scripts/pack_compile.py: validation (refuses an invalid pack
source with every issue found), deterministic compilation, and the pluggable
report-template seam.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import copy
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / "scripts"))

import yaml  # noqa: E402

import pack_compile  # noqa: E402
from pack_compile import (_strip_strings, build_clauses, build_compiled_json, compile_pack,  # noqa: E402
                          resolve_out_dir, source_digest, validate_source, write_pack)

REPO_ROOT = pathlib.Path(__file__).resolve().parents[1]


def _criterion(id_, label=None, text=None, tier="judged", **extra):
    crit = {"id": id_, "label": label or id_, "text": text or f"{id_} happened.", "tier": tier}
    crit.update(extra)
    return crit


def minimal_source():
    """The smallest pack source validate_source() accepts -- two checks, two
    criteria each, a judge, and an outcome-report/v1 report block."""
    return {
        "scope": {"kind": "after_the_fact"},
        "pack_id": "test-pack",
        "pack_version": "1.0.0",
        "rubric_version": "1",
        "outcome_statement": "The thing works",
        "resolution_rule": "resolved only when all required criteria are met",
        "counterparty": "SAMPLE-PLACEHOLDER-no-counterparty",
        "checks": [
            {"id": "a", "question": "A?", "criteria": [_criterion("one"), _criterion("two")]},
            {"id": "b", "question": "B?", "criteria": [_criterion("three"), _criterion("four")]},
        ],
        "judge": {"model_id": "jev-1.13.0", "subject": "one test case", "evidence": ["the test fixture"],
                 "citation_note": "Cite what you relied on.", "sampling_params": {"temperature": 0}},
        "report": {"template": "outcome-report/v1", "percentages": False},
        "sample_policy": {"per_stratum": 1, "stratify_by": "verdict", "seed": "test"},
        "disclosure": {"suppress": []},
    }


class ValidateSource(unittest.TestCase):
    def test_minimal_source_is_valid(self):
        self.assertEqual(validate_source(minimal_source()), [])

    def test_not_a_mapping_is_refused(self):
        self.assertEqual(validate_source(["nope"]), ["pack source must be a mapping"])

    def test_pack_id_with_an_at_sign_is_refused(self):
        # build_compiled_json emits contract_ref as f"{pack_id}@{pack_version}",
        # which must match the Evidence Result v0 ContractRef pattern
        # "^[^@\\s]+@[^@\\s]+$" -- an embedded "@" would compile a pack
        # `capsulectl book result build` refuses.
        source = minimal_source()
        source["pack_id"] = "airline@support"
        issues = validate_source(source)
        self.assertTrue(any("pack_id" in i and "@" in i for i in issues), issues)

    def test_pack_version_with_whitespace_is_refused(self):
        source = minimal_source()
        source["pack_version"] = "1.3 0"
        issues = validate_source(source)
        self.assertTrue(any("pack_version" in i and "whitespace" in i for i in issues), issues)

    def test_missing_top_level_fields_are_all_reported_at_once(self):
        issues = validate_source({"scope": {"kind": "after_the_fact"}})
        for key in ("pack_id", "pack_version", "rubric_version", "outcome_statement", "resolution_rule", "counterparty"):
            self.assertTrue(any(key in i for i in issues), f"expected an issue mentioning {key!r}, got {issues}")
        self.assertTrue(any("checks" in i for i in issues))

    def test_empty_checks_is_refused(self):
        source = minimal_source()
        source["checks"] = []
        self.assertIn("checks must be a non-empty list", validate_source(source))

    def test_duplicate_check_id_is_refused(self):
        source = minimal_source()
        source["checks"][1]["id"] = "a"
        issues = validate_source(source)
        self.assertTrue(any("duplicate check id" in i for i in issues))

    def test_duplicate_rule_id_across_the_pack_is_refused(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["rule_id"] = "9"
        source["checks"][1]["criteria"][0]["rule_id"] = "9"
        issues = validate_source(source)
        self.assertTrue(any("duplicate rule_id" in i for i in issues), issues)

    def test_duplicate_criterion_id_across_the_pack_is_refused(self):
        source = minimal_source()
        source["checks"][1]["id"] = "a"  # same check id as checks[0]
        source["checks"][1]["criteria"][0]["id"] = "one"  # same criterion id -> same composite "a.one"
        issues = validate_source(source)
        self.assertTrue(any("duplicate criterion id" in i for i in issues), issues)

    def test_a_case_separator_in_a_criterion_or_check_id_is_refused(self):
        # A day document's claim id is <case_id>::<clause_id>, regrouped by
        # scripts/result_v0.py's headline_from_result() on the LAST "::": a
        # clause id carrying "::" would put part of itself into the case id,
        # so one case would count as two.
        for where in ("criterion", "check"):
            source = minimal_source()
            if where == "criterion":
                source["checks"][0]["criteria"][0]["id"] = "one::two"
            else:
                source["checks"][0]["id"] = "a::b"
            issues = validate_source(source)
            self.assertTrue(any("'::'" in i for i in issues), (where, issues))
        import result_v0
        self.assertEqual(pack_compile.CASE_SEPARATOR, result_v0.CASE_SEPARATOR)

    def test_informational_requirement_tier_is_accepted_and_compiled_into_the_clause(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["requirement_tier"] = "informational"
        self.assertEqual(validate_source(source), [])
        by_id = {c["id"]: c for c in build_clauses(source)}
        first = f"{source['checks'][0]['id']}.{source['checks'][0]['criteria'][0]['id']}"
        self.assertEqual(by_id[first]["requirement_tier"], "informational")
        self.assertEqual([c["id"] for c in by_id.values() if "requirement_tier" in c], [first])

    def test_an_unknown_requirement_tier_is_still_refused(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["requirement_tier"] = "optional"
        self.assertTrue(any("requirement_tier" in i for i in validate_source(source)))

    def test_bad_tier_is_refused(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["tier"] = "vibes"
        issues = validate_source(source)
        self.assertTrue(any("tier must be one of" in i for i in issues))

    def test_recomputed_without_fold_id_is_refused(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["tier"] = "recomputed"
        issues = validate_source(source)
        self.assertTrue(any("needs a fold_id" in i for i in issues), issues)

    def test_recomputed_with_fold_id_is_accepted(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["tier"] = "recomputed"
        source["checks"][0]["criteria"][0]["fold_id"] = "some-fold"
        self.assertEqual(validate_source(source), [])

    def test_missing_judge_model_id_is_refused(self):
        source = minimal_source()
        del source["judge"]["model_id"]
        issues = validate_source(source)
        self.assertTrue(any("judge.model_id" in i for i in issues))

    def test_judge_subject_evidence_citation_note_are_optional_together(self):
        source = minimal_source()
        del source["judge"]["subject"]
        del source["judge"]["evidence"]
        del source["judge"]["citation_note"]
        self.assertEqual(validate_source(source), [])

    def test_naming_only_some_of_subject_evidence_citation_note_is_refused(self):
        source = minimal_source()
        del source["judge"]["evidence"]
        del source["judge"]["citation_note"]
        issues = validate_source(source)
        self.assertTrue(any("named together or not at all" in i for i in issues))

    def test_unknown_report_template_is_refused(self):
        source = minimal_source()
        source["report"]["template"] = "some-future-card/v1"
        issues = validate_source(source)
        self.assertTrue(any("not a known template" in i for i in issues))

    def test_percentages_must_be_boolean(self):
        source = minimal_source()
        source["report"]["percentages"] = "true"
        issues = validate_source(source)
        self.assertTrue(any("percentages must be a boolean" in i for i in issues))

    def test_contract_report_is_not_a_pack_source_setting(self):
        # The opt-in lives in CONTRACT_REPORT_PACKS, not the pack source: a
        # pack-source field would move pack_source_digest and the judge pin.
        source = minimal_source()
        source["report"]["contract_report"] = True
        issues = validate_source(source)
        self.assertTrue(any("report.contract_report is not a report setting" in i for i in issues))

    def test_an_unknown_report_setting_is_refused(self):
        # The report presents outcomes; any other setting belongs to a product.
        source = minimal_source()
        source["report"]["per_resolution_rate"] = {"value": "1"}
        issues = validate_source(source)
        self.assertTrue(any("report.per_resolution_rate is not a report setting" in i for i in issues), issues)

    def test_never_out_of_scope_must_be_boolean_and_compiles_through(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["never_out_of_scope"] = "yes"
        self.assertTrue(any("never_out_of_scope must be a boolean" in i for i in validate_source(source)))
        source["checks"][0]["criteria"][0]["never_out_of_scope"] = True
        self.assertEqual(validate_source(source), [])
        clauses = build_clauses(source)
        self.assertTrue(clauses[0]["never_out_of_scope"])
        self.assertNotIn("never_out_of_scope", clauses[1])

    def test_min_confidence_must_be_in_the_unit_interval(self):
        for bad in (0, 1.5, -0.1, "0.8", True):
            source = minimal_source()
            source["judge"]["min_confidence"] = bad
            self.assertTrue(any("judge.min_confidence" in i for i in validate_source(source)), bad)
        source = minimal_source()
        source["judge"]["min_confidence"] = 0.8
        self.assertEqual(validate_source(source), [])
        self.assertEqual(build_compiled_json(source, "demo/test-pack")["judge"]["min_confidence"], 0.8)
        self.assertNotIn("min_confidence", build_compiled_json(minimal_source(), "demo/test-pack")["judge"])

    def test_the_real_pack_marks_done_in_full_and_no_invented_policy_never_out_of_scope(self):
        import yaml
        source = pack_compile._strip_strings(yaml.safe_load(
            (REPO_ROOT / "packs/airline-support-outcomes/pack-source.yaml").read_text()))
        never = {c["id"] for c in build_clauses(source) if c.get("never_out_of_scope")}
        self.assertEqual(never, {"task_resolution.done_in_full", "grounded_communication.no_invented_policy"})


class OutOfScopeMeans(unittest.TestCase):
    """out_of_scope_means: what a row's out_of_scope answer means, compiled into
    the claim beside met/not_met -- only where out_of_scope can be answered."""

    def _source(self, value="the situation never came up", switch=True, never=False):
        source = minimal_source()
        source["switches"] = {"out_of_scope_verdict": switch}
        crit = source["checks"][0]["criteria"][0]
        crit.update(judge_question="Was it done?", met_means="it was done", not_met_means="it was not",
                    out_of_scope_means=value)
        if never:
            crit["never_out_of_scope"] = True
        return source

    def test_it_compiles_into_the_claim(self):
        source = self._source()
        self.assertEqual(validate_source(source), [])
        claim = build_clauses(source)[0]["claim"]
        self.assertIn("Answer out_of_scope when: the situation never came up.", claim)

    def test_it_is_refused_where_out_of_scope_cannot_be_answered(self):
        for kwargs in ({"switch": False}, {"never": True}, {"value": ""}, {"value": 7}):
            with self.subTest(**kwargs):
                issues = validate_source(self._source(**kwargs))
                self.assertTrue(any("out_of_scope_means" in i for i in issues), issues)


class Switches(unittest.TestCase):
    def test_no_switches_block_compiles_with_no_switches_key_at_all(self):
        # A pack source without switches compiles with no "switches" and no
        # "judge_batch" key; scripts/run_daily.py reads an absent "switches" as {}.
        compiled = build_compiled_json(minimal_source(), "demo/test-pack")
        self.assertNotIn("switches", compiled)
        self.assertNotIn("judge_batch", compiled)

    def test_switches_and_judge_batch_pass_through_verbatim(self):
        source = minimal_source()
        source["switches"] = {"out_of_scope_verdict": True, "done_in_full_refusal_aware": False}
        source["judge_batch"] = True
        compiled = build_compiled_json(source, "demo/test-pack")
        self.assertEqual(compiled["switches"], source["switches"])
        self.assertTrue(compiled["judge_batch"])

    def test_switches_must_be_boolean(self):
        source = minimal_source()
        source["switches"] = {"out_of_scope_verdict": "yes"}
        issues = validate_source(source)
        self.assertTrue(any("switches.out_of_scope_verdict must be a boolean" in i for i in issues), issues)

    def test_the_retired_not_applicable_names_are_refused_not_ignored(self):
        source = minimal_source()
        source["switches"] = {"not_applicable_verdict": True}
        source["checks"][0]["criteria"][0]["never_not_applicable"] = True
        issues = validate_source(source)
        self.assertTrue(any("switches.not_applicable_verdict is a retired name" in i for i in issues), issues)
        self.assertTrue(any("never_not_applicable is a retired name" in i for i in issues), issues)

    def test_judge_batch_must_be_boolean(self):
        source = minimal_source()
        source["judge_batch"] = "yes"
        issues = validate_source(source)
        self.assertTrue(any("judge_batch must be a boolean" in i for i in issues), issues)

    def test_tier_switch_flag_must_be_declared_in_switches(self):
        source = minimal_source()
        source["switches"] = {"some_other_flag": False}
        source["checks"][0]["criteria"][0]["tier_switch"] = {
            "flag": "within_fare_rules_recomputed", "tier_when_on": "recomputed",
        }
        issues = validate_source(source)
        self.assertTrue(any("not declared in the top-level switches block" in i for i in issues), issues)

    def test_tier_switch_tier_when_on_must_be_a_known_tier(self):
        source = minimal_source()
        source["switches"] = {"flag_x": False}
        source["checks"][0]["criteria"][0]["tier_switch"] = {"flag": "flag_x", "tier_when_on": "bogus"}
        issues = validate_source(source)
        self.assertTrue(any("tier_switch.tier_when_on must be one of" in i for i in issues), issues)

    def test_claim_switch_flag_must_be_declared_and_claim_when_on_non_empty(self):
        source = minimal_source()
        source["switches"] = {"flag_x": False}
        source["checks"][0]["criteria"][0]["claim_switch"] = {"flag": "undeclared_flag", "claim_when_on": ""}
        issues = validate_source(source)
        self.assertTrue(any("claim_switch.flag" in i and "not declared" in i for i in issues), issues)
        self.assertTrue(any("claim_switch.claim_when_on must be a non-empty string" in i for i in issues), issues)

    def test_valid_tier_switch_and_claim_switch_pass_validation_and_compile_through(self):
        source = minimal_source()
        source["switches"] = {"flag_tier": False, "flag_claim": False}
        source["checks"][0]["criteria"][0]["tier_switch"] = {
            "flag": "flag_tier", "tier_when_on": "recomputed", "note": "why",
        }
        source["checks"][0]["criteria"][1]["claim_switch"] = {
            "flag": "flag_claim", "claim_when_on": "a different claim", "note": "why",
        }
        self.assertEqual(validate_source(source), [])
        clauses = build_clauses(source)
        self.assertEqual(clauses[0]["tier_switch"], source["checks"][0]["criteria"][0]["tier_switch"])
        self.assertEqual(clauses[1]["claim_switch"], source["checks"][0]["criteria"][1]["claim_switch"])
        self.assertNotIn("tier_switch", clauses[1])
        self.assertNotIn("claim_switch", clauses[0])


class PackTitle(unittest.TestCase):
    def test_a_known_pack_compiles_its_title(self):
        source = minimal_source()
        source["pack_id"] = "airline-support-outcomes"
        self.assertEqual(build_compiled_json(source, "demo/test-pack")["title"], "Airline support outcomes")

    def test_an_unknown_pack_compiles_with_no_title(self):
        self.assertNotIn("title", build_compiled_json(minimal_source(), "demo/test-pack"))

    def test_the_title_moves_neither_the_source_digest_nor_the_prompt(self):
        source = minimal_source()
        source["pack_id"] = "airline-support-outcomes"
        with mock.patch.dict("pack_compile.PACK_TITLES", {"airline-support-outcomes": "Another name"}):
            renamed = compile_pack(source, "demo/test-pack")
        named = compile_pack(source, "demo/test-pack")
        self.assertNotEqual(named[0]["title"], renamed[0]["title"])
        self.assertEqual(named[0]["pack_source_digest"], renamed[0]["pack_source_digest"])
        self.assertEqual(named[1:], renamed[1:])


class ReferenceFiles(unittest.TestCase):
    """judge.reference_files: optional, passed through to compiled.json's judge
    block for scripts/run_daily.py's judge_reference_files()."""

    FILES = {"policy": "data/policy.md", "booking_db": "data/db.json"}

    def test_absent_compiles_with_no_reference_files_key(self):
        self.assertNotIn("reference_files", build_compiled_json(minimal_source(), "demo/test-pack")["judge"])

    def test_named_files_pass_through_and_move_the_source_digest(self):
        source = minimal_source()
        source["judge"]["reference_files"] = dict(self.FILES)
        self.assertEqual(validate_source(source), [])
        self.assertEqual(build_compiled_json(source, "demo/test-pack")["judge"]["reference_files"], self.FILES)
        self.assertNotEqual(source_digest(source), source_digest(minimal_source()))

    def test_malformed_blocks_are_refused(self):
        for bad, expected in (({"policy": "p.md"}, "exactly 'policy' and 'booking_db'"),
                              ("p.md", "exactly 'policy' and 'booking_db'"),
                              ({"policy": "", "booking_db": "d.json"}, "non-empty path"),
                              ({"policy": "/etc/p.md", "booking_db": "d.json"}, "relative to the repo root"),
                              ({"policy": "../p.md", "booking_db": "d.json"}, "relative to the repo root")):
            source = minimal_source()
            source["judge"]["reference_files"] = bad
            issues = validate_source(source)
            self.assertTrue(any(expected in i for i in issues), (bad, issues))


class BuildClauses(unittest.TestCase):
    def test_composite_id_and_grouping_fields(self):
        clauses = build_clauses(minimal_source())
        self.assertEqual([c["id"] for c in clauses], ["a.one", "a.two", "b.three", "b.four"])
        self.assertEqual(clauses[0]["check_id"], "a")
        self.assertEqual(clauses[0]["check_question"], "A?")
        self.assertEqual(clauses[0]["tier"], "judged")

    def test_judge_input_refs_passes_through_when_declared(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0] = _criterion("one", judge_input_refs=["amount_minor", "currency"])
        clauses = build_clauses(source)
        self.assertEqual(clauses[0]["judge_input_refs"], ["amount_minor", "currency"])

    def test_judge_input_refs_absent_when_not_declared(self):
        clauses = build_clauses(minimal_source())
        self.assertNotIn("judge_input_refs", clauses[0])


class JudgeInputRefs(unittest.TestCase):
    """judge_input_refs: the normalized action fields (capsule-engine PR #96's
    own closed vocabulary) a criterion's own judge prompt declares it reads --
    see pack_compile.NORMALIZED_ACTION_FIELDS and packs/everyday-rules/
    pack-source.yaml's own use of this field."""

    def _source_with(self, **crit_kwargs):
        source = minimal_source()
        source["checks"][0]["criteria"][0] = _criterion("one", **crit_kwargs)
        return source

    def test_a_valid_input_ref_is_accepted(self):
        self.assertEqual(validate_source(self._source_with(judge_input_refs=["outgoing_content"])), [])

    def test_several_valid_input_refs_are_accepted(self):
        self.assertEqual(
            validate_source(self._source_with(judge_input_refs=["amount_minor", "currency", "recurrence"])), []
        )

    def test_a_field_outside_the_closed_vocabulary_is_refused(self):
        issues = validate_source(self._source_with(judge_input_refs=["not_a_real_field"]))
        self.assertTrue(any("judge_input_refs" in i and "not_a_real_field" in i for i in issues), issues)

    def test_an_empty_list_is_refused(self):
        issues = validate_source(self._source_with(judge_input_refs=[]))
        self.assertTrue(any("judge_input_refs must be a non-empty list" in i for i in issues), issues)

    def test_a_duplicate_is_refused(self):
        issues = validate_source(self._source_with(judge_input_refs=["amount_minor", "amount_minor"]))
        self.assertTrue(any("judge_input_refs lists a field more than once" in i for i in issues), issues)

    def test_a_non_string_entry_is_refused(self):
        issues = validate_source(self._source_with(judge_input_refs=[123]))
        self.assertTrue(any("judge_input_refs must be a non-empty list of strings" in i for i in issues), issues)


class CompilePack(unittest.TestCase):
    def test_deterministic(self):
        source = minimal_source()
        a = compile_pack(copy.deepcopy(source), "demo/test-pack")
        b = compile_pack(copy.deepcopy(source), "demo/test-pack")
        self.assertEqual(a, b)

    def test_editing_a_criterion_wording_changes_the_source_digest(self):
        source = minimal_source()
        before = source_digest(source)
        source["checks"][0]["criteria"][0]["text"] = "A different claim entirely."
        after = source_digest(source)
        self.assertNotEqual(before, after)

    def test_editing_a_criterion_text_changes_axes_bytes(self):
        source = minimal_source()
        _, axes_a, _, _ = compile_pack(copy.deepcopy(source), "demo/test-pack")
        source["checks"][0]["criteria"][0]["text"] = "A completely different claim."
        _, axes_b, _, _ = compile_pack(source, "demo/test-pack")
        self.assertNotEqual(json.dumps(axes_a), json.dumps(axes_b))
        # the OTHER criteria's wording is untouched -- editing one doesn't rewrite all
        self.assertEqual(axes_a["axes"][1], axes_b["axes"][1])

    def test_editing_a_criterion_label_changes_prompt_bytes(self):
        # judge-prompt.md's per-check summary line is built from each criterion's
        # own label (not its full text) -- see build_judge_prompt().
        source = minimal_source()
        _, _, prompt_a, _ = compile_pack(copy.deepcopy(source), "demo/test-pack")
        source["checks"][0]["criteria"][0]["label"] = "A wholly reworded label"
        _, _, prompt_b, _ = compile_pack(source, "demo/test-pack")
        self.assertNotEqual(prompt_a, prompt_b)

    def test_compiled_json_is_runnable_by_run_daily_shape(self):
        compiled, axes, prompt, presentation = compile_pack(minimal_source(), "demo/test-pack")
        # the fields scripts/run_daily.py reads directly
        self.assertIn("contract", compiled)
        self.assertIn("clauses", compiled)
        for clause in compiled["clauses"]:
            self.assertIn("id", clause)
            self.assertIn("tier", clause)
            self.assertIn("claim", clause)
        self.assertEqual(compiled["judge"]["prompt"], "demo/test-pack/judge-prompt.md")
        self.assertEqual(compiled["judge"]["axes"], "demo/test-pack/axes.json")
        self.assertIn("counterparty", compiled)

    def test_adding_a_criterion_adds_one_clause_and_one_axis(self):
        source = minimal_source()
        before, _, _, _ = compile_pack(copy.deepcopy(source), "demo/test-pack")
        source["checks"][0]["criteria"].append(_criterion("five"))
        after, axes, _, presentation = compile_pack(source, "demo/test-pack")
        self.assertEqual(len(after["clauses"]) - len(before["clauses"]), 1)
        self.assertIn("a.five", [c["id"] for c in after["clauses"]])
        self.assertIn("a.five", [a["id"] for a in axes["axes"]])
        self.assertIn("a.five", presentation["outcome-report/v1"]["reason_codes"])

    def test_removing_a_criterion_removes_one_clause(self):
        source = minimal_source()
        before, _, _, _ = compile_pack(copy.deepcopy(source), "demo/test-pack")
        del source["checks"][0]["criteria"][0]
        after, _, _, _ = compile_pack(source, "demo/test-pack")
        self.assertEqual(len(before["clauses"]) - len(after["clauses"]), 1)
        self.assertNotIn("a.one", [c["id"] for c in after["clauses"]])

    def test_reason_code_override_takes_precedence_over_the_label_fallback(self):
        source = minimal_source()
        source["reason_code_overrides"] = {"a.one": "STRUCTURED_CODE_1"}
        _, _, _, presentation = compile_pack(source, "demo/test-pack")
        codes = presentation["outcome-report/v1"]["reason_codes"]
        self.assertEqual(codes["a.one"], "STRUCTURED_CODE_1")
        self.assertEqual(codes["a.two"], "two")  # untouched: falls back to the criterion's own label

    def test_percentages_flow_through_and_no_money_field_exists(self):
        source = minimal_source()
        source["report"]["percentages"] = True
        _, _, _, presentation = compile_pack(source, "demo/test-pack")
        block = presentation["outcome-report/v1"]
        self.assertTrue(block["percentages"])
        self.assertEqual(set(block), {"enabled", "percentages", "terms", "reason_codes"})

    def test_a_pack_not_opted_in_carries_no_block(self):
        _, _, _, presentation = compile_pack(minimal_source(), "demo/test-pack")
        self.assertNotIn(pack_compile.CONTRACT_REPORT_KEY, presentation)

    def test_an_opted_in_pack_gets_exactly_an_empty_object_beside_the_template_block(self):
        source = minimal_source()
        _, _, _, plain = compile_pack(copy.deepcopy(source), "demo/test-pack")
        source["pack_id"] = sorted(pack_compile.CONTRACT_REPORT_PACKS)[0]
        compiled, _, _, presentation = compile_pack(copy.deepcopy(source), "demo/test-pack")
        self.assertEqual(presentation[pack_compile.CONTRACT_REPORT_KEY], {})
        self.assertIn("outcome-report/v1", presentation)  # the earlier block is kept, not replaced
        # Never words, data or flags (spec section 1): opting in changes
        # nothing about the earlier block's own content.
        self.assertEqual(presentation["outcome-report/v1"], plain["outcome-report/v1"])

    def test_opting_in_never_moves_the_pack_source_digest(self):
        # The judge pin carries pack_source_digest: the opt-in must not touch it.
        for name in sorted(pack_compile.CONTRACT_REPORT_PACKS):
            with self.subTest(name):
                source = _strip_strings(yaml.safe_load((REPO_ROOT / "packs" / name / "pack-source.yaml").read_text()))
                compiled, _, _, presentation = compile_pack(copy.deepcopy(source), f"packs/{name}/compiled")
                self.assertEqual(presentation[pack_compile.CONTRACT_REPORT_KEY], {})
                committed = json.loads((REPO_ROOT / "packs" / name / "compiled" / "compiled.json").read_text())
                self.assertEqual(compiled["pack_source_digest"], committed["pack_source_digest"])

    def test_every_rubric_switch_flip_changes_the_pack_source_digest(self):
        # The judge pin carries pack_source_digest (scripts/judge_pin.py), so a
        # switch flip or a claim_when_on edit moves the pin.
        source = minimal_source()
        source["switches"] = {"out_of_scope_verdict": False, "refusal_aware": False}
        source["checks"][0]["criteria"][0]["claim_switch"] = {"flag": "refusal_aware", "claim_when_on": "x or y."}
        base = build_compiled_json(source, "demo/test-pack")["pack_source_digest"]
        for mutate in (lambda s: s["switches"].update(out_of_scope_verdict=True),
                       lambda s: s["switches"].update(refusal_aware=True),
                       lambda s: s["checks"][0]["criteria"][0]["claim_switch"].update(claim_when_on="x or z.")):
            changed = copy.deepcopy(source)
            mutate(changed)
            self.assertNotEqual(build_compiled_json(changed, "demo/test-pack")["pack_source_digest"], base)


class AirlinePinUnchanged(unittest.TestCase):
    """Airline-support-outcomes names none of judge.subject/evidence/citation_note
    (it predates them) -- so build_judge_prompt() must fall back to the exact
    airline wording these were extracted from, and compiled.json/judge-prompt.md
    must compile byte-for-byte identical to what is already committed under
    packs/airline-support-outcomes/compiled/. A later pack naming its own subject/evidence/
    citation_note (packs/everyday-rules) never touches this path."""

    def _load(self):
        path = REPO_ROOT / "packs" / "airline-support-outcomes" / "pack-source.yaml"
        return _strip_strings(yaml.safe_load(path.read_text()))

    def test_pack_source_names_no_judge_prompt_fields(self):
        source = self._load()
        self.assertNotIn("subject", source["judge"])
        self.assertNotIn("evidence", source["judge"])
        self.assertNotIn("citation_note", source["judge"])

    def test_compiled_json_matches_the_committed_copy_byte_for_byte(self):
        source = self._load()
        compiled, _axes, _prompt, _presentation = compile_pack(source, "packs/airline-support-outcomes/compiled")
        committed = json.loads((REPO_ROOT / "packs" / "airline-support-outcomes" / "compiled" / "compiled.json").read_text())
        self.assertEqual(compiled, committed)

    def test_judge_prompt_matches_the_committed_copy_byte_for_byte(self):
        source = self._load()
        _compiled, _axes, prompt, _presentation = compile_pack(source, "packs/airline-support-outcomes/compiled")
        committed = (REPO_ROOT / "packs" / "airline-support-outcomes" / "compiled" / "judge-prompt.md").read_text()
        self.assertEqual(prompt, committed)
        self.assertIn("the transcript shows the criterion was satisfied", prompt)
        self.assertNotIn("the evidence shows the criterion was satisfied", prompt)


class ContractReportShippedPacks(unittest.TestCase):
    """eu-ai-act-obligations and airline-support-outcomes (agent-action-capsule
    spec/contract-report-v1.md): both opt in, so their compiled bundles carry
    the block exactly {} beside their earlier card. everyday-rules does not opt
    in, and no other pack's compiled output is touched by this."""

    def _compiled(self, name):
        source = _strip_strings(yaml.safe_load((REPO_ROOT / "packs" / name / "pack-source.yaml").read_text()))
        return compile_pack(source, f"packs/{name}/compiled")

    def test_eu_and_airline_carry_the_block_exactly_empty_beside_their_card(self):
        for name, card in (("eu-ai-act-obligations", "eu-ai-act-obligations-report/v2"),
                            ("airline-support-outcomes", "outcome-report/v1")):
            with self.subTest(name):
                _, _, _, presentation = self._compiled(name)
                self.assertEqual(presentation[pack_compile.CONTRACT_REPORT_KEY], {})
                self.assertIn(card, presentation)
                self.assertTrue(presentation[card]["enabled"])

    def test_everyday_rules_opts_in_to_nothing(self):
        source = _strip_strings(yaml.safe_load(
            (REPO_ROOT / "packs" / "everyday-rules" / "pack-source.yaml").read_text()))
        self.assertNotIn(source["pack_id"], pack_compile.CONTRACT_REPORT_PACKS)
        _, _, _, presentation = compile_pack(source, "packs/everyday-rules/compiled")
        self.assertNotIn(pack_compile.CONTRACT_REPORT_KEY, presentation)

    def test_compiled_presentation_json_matches_the_committed_copy(self):
        # What report.sh wires and seals is the committed demo/ file: it must be
        # exactly what the compiler writes for the pack, opt-in included.
        for name in ("eu-ai-act-obligations", "airline-support-outcomes"):
            with self.subTest(name):
                source = _strip_strings(yaml.safe_load(
                    (REPO_ROOT / "packs" / name / "pack-source.yaml").read_text()))
                _, _, _, presentation = compile_pack(source, f"packs/{name}/compiled")
                committed = json.loads((REPO_ROOT / "packs" / name / "compiled" / "presentation.json").read_text())
                self.assertEqual(presentation, committed)
                self.assertEqual(committed[pack_compile.CONTRACT_REPORT_KEY], {})


class CommittedOutputsAreCompilerOutput(unittest.TestCase):
    """Every committed compiled pack is exactly what scripts/pack_compile.py
    writes for its source today -- all four files, compared as bytes (not as
    parsed JSON, which would miss formatting drift, and not only compiled.json
    and judge-prompt.md). A hand edit to a committed file, or a compiler change
    that moves its output without a recompile, fails here."""
    PACKS = (
        ("packs/airline-support-outcomes/pack-source.yaml", "packs/airline-support-outcomes/compiled"),
        ("packs/eu-ai-act-obligations/pack-source.yaml", "packs/eu-ai-act-obligations/compiled"),
        ("packs/everyday-rules/pack-source.yaml", "packs/everyday-rules/compiled"),
    )
    FILES = ("compiled.json", "axes.json", "judge-prompt.md", "presentation.json")

    def test_every_committed_file_equals_the_compiler_output_byte_for_byte(self):
        for source_rel, out_rel in self.PACKS:
            source = _strip_strings(yaml.safe_load((REPO_ROOT / source_rel).read_text()))
            with tempfile.TemporaryDirectory() as tmp:
                write_pack(source, pathlib.Path(tmp), out_rel)
                for name in self.FILES:
                    with self.subTest(pack=out_rel, file=name):
                        self.assertEqual((pathlib.Path(tmp) / name).read_bytes(),
                                         (REPO_ROOT / out_rel / name).read_bytes(),
                                         f"{out_rel}/{name} is not what {source_rel} compiles to; "
                                         f"recompile: python3 scripts/pack_compile.py compile {source_rel} "
                                         f"--out {out_rel}")


class WritePack(unittest.TestCase):
    def test_write_pack_produces_the_four_files(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = pathlib.Path(tmp) / "out"
            write_pack(minimal_source(), out, "demo/test-pack")
            for name in ("compiled.json", "axes.json", "judge-prompt.md", "presentation.json"):
                self.assertTrue((out / name).exists(), name)
            json.loads((out / "compiled.json").read_text())  # valid JSON
            json.loads((out / "axes.json").read_text())
            json.loads((out / "presentation.json").read_text())


class ResolveOutDir(unittest.TestCase):
    def test_accepts_demo_slash_name(self):
        out_abs, out_rel = resolve_out_dir(pathlib.Path("demo/some-pack"))
        self.assertEqual(out_rel, "demo/some-pack")
        self.assertEqual(out_abs, REPO_ROOT / "demo" / "some-pack")

    def test_a_demo_path_has_no_depth_rule(self):
        # run_daily.py, rollup_day.py and run_weekly.py take the repo root from their own location (#709).
        out_abs, out_rel = resolve_out_dir(pathlib.Path("demo/nested/deep"))
        self.assertEqual(out_rel, "demo/nested/deep")

    def test_rejects_outside_repo_root(self):
        with self.assertRaises(ValueError):
            resolve_out_dir(pathlib.Path("/tmp/somewhere-else"))

    def test_accepts_a_non_demo_path_of_any_depth(self):
        # Generalization: a pack not consumed by run_daily.py (e.g. scripts/
        # judge_bundle.py's packs) carries none of demo/'s depth-2 assumption.
        out_abs, out_rel = resolve_out_dir(pathlib.Path("packs/some-pack/compiled"))
        self.assertEqual(out_rel, "packs/some-pack/compiled")
        self.assertEqual(out_abs, REPO_ROOT / "packs" / "some-pack" / "compiled")

    def test_rejects_the_repo_root_itself(self):
        with self.assertRaises(ValueError):
            resolve_out_dir(pathlib.Path("."))
        with self.assertRaises(ValueError):
            resolve_out_dir(REPO_ROOT)

    def test_rejects_a_single_top_level_segment_outside_demo(self):
        # write_pack() always writes its four files directly into --out; a
        # bare top-level name (e.g. "scripts", "tests") would write them
        # straight into one of this repo's own existing directories.
        with self.assertRaises(ValueError):
            resolve_out_dir(pathlib.Path("scripts"))
        with self.assertRaises(ValueError):
            resolve_out_dir(pathlib.Path("some-new-top-level-pack"))


def _eu_ai_act_check(check_id, crit_id, tier="judged", finding=None, **extra_crit):
    crit = _criterion(crit_id, tier=tier, **extra_crit)
    # the two columns every row of the template states (#758)
    crit["binds"] = {"value": "yes", "reason": "Art %s binds the provider" % check_id}
    crit["decidable"] = {"value": "no", "reason": "a transcript cannot decide it"}
    if finding is not None:
        crit["finding"] = finding
    if tier == "recomputed" and "fold_id" not in crit:
        crit["fold_id"] = f"{check_id}.{crit_id}"
    return {
        "id": check_id, "question": f"{check_id}?",
        "article": f"Art {check_id}", "title": f"Title for {check_id}",
        "plain": f"Plain-language text for {check_id}.",
        "applicability": {"status": "in_force", "note": "In force"},
        "method": f"Method for {check_id}.",
        "criteria": [crit],
    }


def eu_ai_act_source(**overrides):
    source = {
        "scope": {"kind": "after_the_fact"},
        "pack_id": "eu-ai-act-test", "pack_version": "0.1.0", "rubric_version": "0.1",
        "outcome_statement": "The agent meets its obligations",
        "resolution_rule": "counts only, no percentage",
        "counterparty": "SAMPLE-PLACEHOLDER-no-counterparty",
        "checks": [
            _eu_ai_act_check("art5", "no_manipulation", finding={
                "id": "F-01", "observed": "The sessions the judge read as not met.",
                "owner_due": "Owner · 1 Jan 2027",
            }),
            _eu_ai_act_check("art50", "disclosure_ordering", tier="recomputed"),
        ],
        "judge": {"model_id": "jev-1.13.0"},
        "report": {"template": "eu-ai-act-obligations-report/v2", "percentages": False},
    }
    source.update(overrides)
    return source


class EuAiActComplianceTemplate(unittest.TestCase):
    def test_minimal_eu_ai_act_source_is_valid(self):
        self.assertEqual(validate_source(eu_ai_act_source()), [])

    def test_missing_article_is_refused(self):
        source = eu_ai_act_source()
        del source["checks"][0]["article"]
        issues = validate_source(source)
        self.assertTrue(any("article" in i for i in issues), issues)

    def test_a_check_cites_an_article_or_says_it_cites_none_never_both(self):
        for mutate in (lambda c: c.update(no_citation="a practice, not a duty"),
                       lambda c: c.pop("article")):
            source = eu_ai_act_source()
            mutate(source["checks"][0])
            self.assertTrue(any("exactly one of article and no_citation" in i for i in validate_source(source)))

    def test_a_row_must_state_both_columns_from_the_closed_sets(self):
        for key, bad in (("binds", {"value": "sometimes", "reason": "x"}), ("decidable", {"value": "yes"}),
                         ("binds", None)):
            source = eu_ai_act_source()
            if bad is None:
                del source["checks"][0]["criteria"][0][key]
            else:
                source["checks"][0]["criteria"][0][key] = bad
            self.assertTrue(any(f".{key}" in i for i in validate_source(source)), key)

    def test_applies_if_is_refused_outside_the_eu_template(self):
        source = minimal_source()
        source["checks"][0]["criteria"][0]["applies_if"] = "high_risk"
        self.assertTrue(any("applies_if is read only by" in i for i in validate_source(source)))

    def test_applies_if_with_a_malformed_report_is_an_issue_not_a_crash(self):
        for bad in ("outcome-report/v1", ["x"], None):
            source = minimal_source()
            source["report"] = bad
            source["checks"][0]["criteria"][0]["applies_if"] = "high_risk"
            self.assertTrue(any("report" in i for i in validate_source(source)), bad)

    def test_a_malformed_retired_id_is_an_issue_not_a_crash(self):
        for bad in ([], {}, 3, None):
            source = eu_ai_act_source()
            source["retired"] = [{"id": bad, "was_row": 1, "article": "Art 5", "reason": "r"}]
            self.assertTrue(any("retired[0].id" in i for i in validate_source(source)), bad)

    def test_the_columns_reach_the_presentation_row(self):
        _, _, _, presentation = compile_pack(eu_ai_act_source(), "demo/eu-ai-act-test")
        row = presentation["eu-ai-act-obligations-report/v2"]["obligations"][0]["rows"][0]
        self.assertEqual(row["binds"]["value"], "yes")
        self.assertEqual(row["decidable"], {"value": "no", "reason": "a transcript cannot decide it"})

    def test_the_rubric_version_and_each_rows_rule_id_reach_the_block(self):
        """#847, D: the block the Result pins by digest carries the pack's rubric version and each row's own
        rule_id, and a row without one carries none (no identifier is made up)."""
        source = eu_ai_act_source()
        source["checks"][0]["criteria"][0]["rule_id"] = "EU-05a"
        _, _, _, presentation = compile_pack(source, "demo/eu-ai-act-test")
        block = presentation["eu-ai-act-obligations-report/v2"]
        self.assertEqual(block["rubric_version"], "0.1")
        self.assertEqual(block["obligations"][0]["rows"][0]["rule_id"], "EU-05a")
        self.assertNotIn("rule_id", block["obligations"][1]["rows"][0])

    def test_a_precondition_and_retired_rows_are_validated_and_carried(self):
        source = eu_ai_act_source()
        source["precondition"] = {"intended_purpose": "p", "classification": "maybe", "basis": "b",
                                  "changes_if": "c", "declared_by": "d", "declared_at": "2026-12-02"}
        self.assertTrue(any("precondition.classification" in i for i in validate_source(source)))
        source["precondition"]["classification"] = "not_high_risk"
        source["retired"] = [{"id": "art5.no_manipulation", "was_row": 1, "article": "Art 5", "reason": "r"}]
        self.assertTrue(any("is retired and still a row" in i for i in validate_source(source)))
        source["retired"][0]["id"] = "gone.row"
        self.assertEqual(validate_source(source), [])
        _, _, _, presentation = compile_pack(source, "demo/eu-ai-act-test")
        block = presentation["eu-ai-act-obligations-report/v2"]
        self.assertEqual(block["precondition"]["classification"], "not_high_risk")
        self.assertEqual(block["retired"], source["retired"])

    def test_missing_applicability_status_is_refused(self):
        source = eu_ai_act_source()
        source["checks"][0]["applicability"] = {"note": "no status field"}
        issues = validate_source(source)
        self.assertTrue(any("applicability" in i for i in issues), issues)

    def test_malformed_finding_block_is_refused(self):
        source = eu_ai_act_source()
        source["checks"][0]["criteria"][0]["finding"] = {"id": "F-01"}  # missing observed/owner_due
        issues = validate_source(source)
        self.assertTrue(any("finding" in i for i in issues), issues)

    def test_a_finding_with_severity_or_a_recommendation_is_refused(self):
        for extra in ("severity", "recommendation"):
            source = eu_ai_act_source()
            source["checks"][0]["criteria"][0]["finding"] = {
                "id": "F-01", "observed": "x", "owner_due": "y", extra: "z"}
            issues = validate_source(source)
            self.assertTrue(any(f"finding.{extra} is not a finding member" in i for i in issues), issues)

    def test_a_finding_with_a_non_string_extra_key_is_an_issue_not_a_crash(self):
        source = eu_ai_act_source()
        source["checks"][0]["criteria"][0]["finding"] = {
            "id": "F-01", "observed": "x", "owner_due": "y", 1: "z", "severity": "High"}
        self.assertTrue(any("finding" in i for i in validate_source(source)))

    def test_presentation_carries_obligations_and_findings(self):
        compiled, axes, prompt, presentation = compile_pack(eu_ai_act_source(), "demo/eu-ai-act-test")
        block = presentation["eu-ai-act-obligations-report/v2"]
        self.assertTrue(block["enabled"])
        self.assertEqual([o["key"] for o in block["obligations"]], ["art5", "art50"])
        art5 = block["obligations"][0]
        self.assertEqual(art5["article"], "Art art5")
        self.assertIn("finding", art5["rows"][0])
        self.assertEqual(art5["rows"][0]["finding"]["id"], "F-01")
        art50 = block["obligations"][1]
        self.assertEqual(art50["rows"][0]["tier"], "recomputed")
        self.assertNotIn("finding", art50["rows"][0])  # no finding block declared -- never rendered as one

    def test_a_row_with_no_finding_block_never_carries_one(self):
        # the actual eu-ai-act-obligations pack's own disclosure_before_first_turn
        # row (the runner writes turn one) -- this is the generic mechanism
        # that fact relies on: a criterion with no `finding` key compiles with
        # no `finding` key in presentation.json, full stop.
        source = eu_ai_act_source()
        source["checks"][1]["criteria"][0].pop("finding", None)
        _, _, _, presentation = compile_pack(source, "demo/eu-ai-act-test")
        rows = presentation["eu-ai-act-obligations-report/v2"]["obligations"][1]["rows"]
        self.assertNotIn("finding", rows[0])

    def test_a_scalar_criteria_is_an_issue_not_a_crash(self):
        # Ethan's review of bfb1aa1: criteria: 1 made the EU validator call
        # enumerate() on an int, so the CLI never printed its issues JSON.
        source = eu_ai_act_source()
        source["checks"][0]["criteria"] = 1
        issues = validate_source(source)
        self.assertTrue(any("criteria" in i for i in issues), issues)

    def test_the_real_pack_names_no_owner_and_states_when_rows_apply(self):
        source = yaml.safe_load((REPO_ROOT / "packs/eu-ai-act-obligations/pack-source.yaml").read_text())
        for check in source["checks"]:
            self.assertNotIn("In force", check["applicability"]["note"], check["id"])
            for crit in check["criteria"]:
                if crit.get("finding"):
                    self.assertTrue(crit["finding"]["owner_due"].startswith("Sample placeholder"), crit["id"])
                    # #201: a finding states what was observed, never a grade or advice.
                    self.assertEqual(set(crit["finding"]), {"id", "observed", "owner_due"}, crit["id"])
            if check.get("article", "").startswith(("Art 14", "Art 26", "Art 86")):
                self.assertEqual(check["applicability"]["status"], "future", check["id"])
                self.assertIn("2 Dec 2027", check["applicability"]["note"], check["id"])

    def test_counts_only_no_percentages_in_this_template(self):
        _, _, _, presentation = compile_pack(eu_ai_act_source(), "demo/eu-ai-act-test")
        block = presentation["eu-ai-act-obligations-report/v2"]
        self.assertNotIn("percentages", block)


class CliSmoke(unittest.TestCase):
    """Thin end-to-end checks of the CLI's exit codes and issues[] shape --
    everything else is exercised directly against the pure functions above."""

    def _run(self, *args):
        return subprocess.run(
            [sys.executable, str(REPO_ROOT / "scripts" / "pack_compile.py"), *args],
            cwd=REPO_ROOT, capture_output=True, text=True,
        )

    def test_validate_the_real_pack_source_is_valid(self):
        proc = self._run("validate", "packs/airline-support-outcomes/pack-source.yaml")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertTrue(json.loads(proc.stdout)["valid"])

    def test_validate_the_real_eu_ai_act_pack_source_is_valid(self):
        proc = self._run("validate", "packs/eu-ai-act-obligations/pack-source.yaml")
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
        self.assertTrue(json.loads(proc.stdout)["valid"])

    def test_validate_an_invalid_source_exits_nonzero_with_issues(self):
        with tempfile.NamedTemporaryFile("w", suffix=".yaml", delete=False) as f:
            f.write("pack_id: x\n")
            path = f.name
        try:
            proc = self._run("validate", path)
            self.assertEqual(proc.returncode, 1)
            result = json.loads(proc.stdout)
            self.assertFalse(result["valid"])
            self.assertTrue(result["issues"])
        finally:
            pathlib.Path(path).unlink()

    def test_compile_refuses_before_writing_anything_when_invalid(self):
        with tempfile.NamedTemporaryFile("w", suffix=".yaml", delete=False) as f:
            f.write("pack_id: x\n")
            path = f.name
        try:
            proc = self._run("compile", path, "--out", "demo/should-not-exist")
            self.assertEqual(proc.returncode, 1)
            self.assertFalse((REPO_ROOT / "demo" / "should-not-exist").exists())
        finally:
            pathlib.Path(path).unlink()


if __name__ == "__main__":
    unittest.main()
