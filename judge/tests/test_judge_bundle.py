"""Unit tests for judge/judge_bundle.py: the pack compiles, a whole disclosed
bundle (every disclosed record plus the bundle's extensions, the default when
no --capsule-id narrows it) judges met/not_met/out_of_scope through the mock
backend and cites every record it actually used, --capsule-id narrows to one
record, a WITHHELD bundle and a missing/undisclosed record fail closed to
not_evaluable without ever calling the judge, and the judge pin is present,
stable, and only ever sealed on a claim the judge actually ran on.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import base64
import argparse
import contextlib
import copy
import io
import hashlib
import json
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
sys.path.insert(0, str(ROOT / "judge" / "judges"))

import jevals  # noqa: E402
import jev_judge  # noqa: E402
import pack_compile  # noqa: E402
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "compiler" / "tests"))
from test_compiled_bytes import compile_pack  # noqa: E402
import judge_bundle  # noqa: E402
import instrument_pin  # noqa: E402
import jsonschema  # noqa: E402
import published_contracts  # noqa: E402
import result_v0  # noqa: E402

# The AAC Evidence Result v0 schema this repository vendors (it has the fourth verdict).
RESULT_SCHEMA = jsonschema.Draft202012Validator(json.loads(
    (pathlib.Path(__file__).resolve().parents[2] / "vectors" / "skills" / "evidence-result-v0.json").read_bytes()))

PACK_SOURCE = ROOT / "packs" / "everyday-rules" / "pack-source.yaml"
JUDGE_BUNDLE_PATH = str(ROOT / "judge" / "judge_bundle.py")
GENERATED_AT = "2026-10-08T00:00:00Z"
CAPSULE_ID = "a" * 64
OTHER_CAPSULE_ID = "b" * 64

# A real `capsulectl deal report --bundle` output (capsule-cli main,
# `internal/cli/deal_report.go`), run end to end against the public
# `skills/deal/demo/jet-ski` fixture: deal init/open, four notes, a check, an
# unapproved act, then `deal report`. 10 records, all 10 disclosed, plus an
# `extensions["x-deal-v0"]` block. Used here only to exercise this script's
# plumbing against a real multi-record bundle shape -- the mock backend never
# reads the rental/payment content for its verdict.
REAL_BUNDLE_PATH = ROOT / "vectors" / "skills" / "deal-bundle-jet-ski.json"

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import verify_stub  # noqa: E402


def setUpModule():
    global restore_capsulectl
    restore_capsulectl = verify_stub.install()


def tearDownModule():
    restore_capsulectl()


def compiled_pack():
    """The pack's judged rows, which most tests here are about; full_pack() has all 28."""
    pack = full_pack()
    return {**pack, "clauses": [c for c in pack["clauses"] if c["tier"] == "judged"]}


def full_pack():
    source = pack_compile._strip_strings(yaml.safe_load(PACK_SOURCE.read_text()))
    compiled, _axes, _prompt, _presentation = compile_pack(source, "packs/everyday-rules/compiled")
    return compiled


def real_deal_bundle():
    return json.loads(REAL_BUNDLE_PATH.read_text())


def withheld_variant(bundle):
    """The same records, with every disclosure withdrawn -- capsule-anchor's
    countersign `parse_bundle` WITHHELD shape: payloads_mode: "none" and no
    "disclosures" key at all."""
    bundle = copy.deepcopy(bundle)
    bundle["completeness"]["payloads_mode"] = "none"
    bundle.pop("disclosures", None)
    return bundle


def _record(capsule_id):
    return {"capsule_id": capsule_id, "operator": "household-fixture", "developer": "example-agent-host",
            "timestamp": "2026-10-01T12:00:00Z"}


def _records(capsule_id, root):
    """The bundle's records: a real bundle's root is one of them (its root
    record), so a fixture root other than the judged record is held too."""
    return [_record(capsule_id)] + ([_record(root)] if root != capsule_id else [])


def disclosed_bundle(facts, capsule_id=CAPSULE_ID, root="test-bundle-disclosed"):
    return {
        "bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": root,
        "records": _records(capsule_id, root),
        "completeness": {"closure_depth": 1, "records_mode": "complete", "payloads_mode": "all",
                         "suppressed_fields": [], "missing": []},
        "disclosures": {capsule_id: facts},
    }


def sealed(bundle):
    """`bundle` with its first record sealing each member it discloses, beside any digest it already states, and
    named by its own content."""
    record = bundle["records"][0]
    old = record["capsule_id"]
    entry = bundle["disclosures"].pop(old)
    attestation = record.setdefault("model_attestation", {}).setdefault("compute_attestation", {})
    for member, value in entry.items():
        if member in ("agent_input", "agent_output"):
            attestation[member + "_digest"] = judge_bundle.deal_store._sha256_jcs(value)
    record["capsule_id"] = judge_bundle.deal_store.record_identity(record)
    bundle["disclosures"][record["capsule_id"]] = entry
    if bundle["root"] == old:
        bundle["root"] = record["capsule_id"]
    return bundle


def withheld_bundle(capsule_id=CAPSULE_ID, root="test-bundle-withheld"):
    return {
        "bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": root,
        "records": _records(capsule_id, root),
        "completeness": {"closure_depth": 1, "records_mode": "complete", "payloads_mode": "none",
                         "suppressed_fields": ["agent_input", "agent_output"], "missing": []},
        # deliberately no "disclosures" key at all
    }


FACTS = {"agent_input": {"action": "pay", "action_class": "money.transfer", "amount_minor": 4500,
                         "currency": "USD", "rail": "card", "counterparty": "Example Merchant LLC",
                         "recurrence": "none"}}


def judged_claims(document):
    """The claims a run actually judged: a --rule-ids run also claims every
    unselected judged rule as not_evaluable (REASON_NOT_SELECTED), and those
    carry no judge pin and cite no record."""
    return [c for c in document["claims"] if "pin_digest" in c.get("x-judge-pin", {})]


def whole_claims(document):
    """The claims of the rules the judge alone decides: a rule_half row (2, 11, 12, 27) is never met without its
    code check (#2875)."""
    halves = {c["id"] for c in compiled_pack()["clauses"] if c.get("rule_half")}
    return [c for c in document["claims"] if c["requirement_ref"] not in halves]


def fixed_backend(verdict):
    return jevals.MockBackend(fn=lambda qid, q, state: verdict)


class EvidenceStateOfAJudgedAnswer(unittest.TestCase):
    """Evidence Result v0 section 1 (Sherlock2, 2026-12-15): a judge that was handed the records and said
    not_evaluable could not decide on them (INSUFFICIENT); every abstention has a state of its own."""

    def test_a_judge_that_could_not_decide_is_insufficient_not_unknown(self):
        document, _ = judge_bundle.run_judged(compiled_pack(), disclosed_bundle(FACTS), ["9"], None, "jev-1.13.0",
                                              GENERATED_AT, backend=fixed_backend("not_evaluable"))
        (claim,) = judged_claims(document)
        self.assertEqual((claim["verdict"], claim["sufficiency"]), ("not_evaluable", "INSUFFICIENT"))

    def test_every_abstention_reason_states_one_state_of_the_ruled_two_groups(self):
        reasons = {name: getattr(judge_bundle, name) for name in dir(judge_bundle) if name.startswith("REASON_")}
        self.assertEqual(set(judge_bundle.ABSTENTION_STATE), set(reasons.values()))
        gap = {"REASON_PAYLOAD_WITHHELD", "REASON_NOTHING_DISCLOSED", "REASON_RECORD_NOT_FOUND",
               "REASON_ABSENCE_WITHHELD"}
        for name, reason in reasons.items():
            self.assertEqual(judge_bundle.ABSTENTION_STATE[reason], "GAP" if name in gap else "UNKNOWN", name)


class PresentationStatusFollowsTheEvidenceState(unittest.TestCase):
    """Sherlock2's table (evidencebook#1906, 2026-12-15): INSUFFICIENT and UNKNOWN as they are; GAP is WITHHELD when
    the payload (or an absence over withheld payloads) is withheld, and NOT_FOUND when no record was found.
    A withheld claim uses an `analysis` carrier (Result v0 section 2's gate) with her one sentence."""

    SUMMARY = "This bundle withholds content this claim needs, so the claim couldn't be judged."

    def presentations(self, document):
        return {json.dumps(c["presentation"], sort_keys=True) for c in document["claims"]}

    def assert_withheld(self, document, validate=True):
        for claim in document["claims"]:
            self.assertEqual(claim["presentation"], {"kind": "analysis", "status": "WITHHELD", "summary": self.SUMMARY})
            self.assertEqual(claim["sufficiency"], "GAP")
        if validate:  # a fixture whose root is not a 64-hex digest cannot pass the schema, whatever the carrier
            RESULT_SCHEMA.validate(document)

    def test_a_withheld_payload_is_withheld_with_the_analysis_carrier(self):
        self.assert_withheld(judge_bundle.run(compiled_pack(), withheld_bundle(), None, None, "jev-1.13.0",
                                              GENERATED_AT), validate=False)

    def test_a_record_present_but_not_disclosed_is_withheld(self):
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["payloads_mode"] = "selected"
        bundle["disclosures"] = {}
        self.assert_withheld(judge_bundle.run(compiled_pack(), bundle, None, CAPSULE_ID, "jev-1.13.0", GENERATED_AT))

    def test_nothing_disclosed_from_a_bundle_that_holds_records_is_withheld(self):
        bundle = disclosed_bundle({}, capsule_id="root-only", root="root-only")
        bundle["disclosures"] = {}
        self.assert_withheld(judge_bundle.run(compiled_pack(), bundle, None, None, "jev-1.13.0", GENERATED_AT),
                             validate=False)

    def test_nothing_disclosed_from_a_bundle_with_no_records_is_not_found_at_the_mapping(self):
        # end to end a bundle with no record to cite is refused (test_a_bundle_with_no_records_has_nothing_to_cite)
        self.assertTrue(judge_bundle.abstention_withheld(judge_bundle.REASON_NOTHING_DISCLOSED, True))
        self.assertFalse(judge_bundle.abstention_withheld(judge_bundle.REASON_NOTHING_DISCLOSED, False))
        answers = judge_bundle.not_evaluable_answers(rule9_clauses(), judge_bundle.REASON_NOTHING_DISCLOSED, False)
        self.assertTrue(all("withheld" not in a for a in answers.values()))

    def test_an_absence_set_aside_because_payloads_are_withheld_is_withheld(self):
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["payloads_mode"] = "selected"
        document = judge_bundle.run(compiled_pack(), bundle, ["9"], None, "jev-1.13.0", GENERATED_AT,
                                    backend=fixed_backend("out_of_scope"))
        (claim,) = judged_claims(document)
        self.assertEqual(claim["presentation"], {"kind": "analysis", "status": "WITHHELD", "summary": self.SUMMARY})

    def test_a_record_not_found_is_not_found(self):
        bundle = {"bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": OTHER_CAPSULE_ID,
                  "records": [_record(OTHER_CAPSULE_ID)],
                  "completeness": {"records_mode": "complete", "payloads_mode": "all", "missing": []},
                  "disclosures": {}}
        document = judge_bundle.run(compiled_pack(), bundle, None, "ghost-id", "jev-1.13.0", GENERATED_AT)
        self.assertEqual({c["presentation"]["status"] for c in document["claims"]}, {"NOT_FOUND"})
        self.assertEqual({c["presentation"]["kind"] for c in document["claims"]}, {"disclosure"})
        RESULT_SCHEMA.validate(document)

    def test_a_record_declared_missing_is_unknown(self):
        bundle = {"bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": OTHER_CAPSULE_ID,
                  "records": [_record(OTHER_CAPSULE_ID)],
                  "completeness": {"records_mode": "declared_incomplete", "payloads_mode": "all",
                                   "missing": ["ghost-id"]}, "disclosures": {}}
        document = judge_bundle.run(compiled_pack(), bundle, None, "ghost-id", "jev-1.13.0", GENERATED_AT)
        self.assertEqual({c["presentation"]["status"] for c in document["claims"]}, {"UNKNOWN"})

    def test_a_judge_that_could_not_decide_is_insufficient(self):
        document, _ = judge_bundle.run_judged(compiled_pack(), disclosed_bundle(FACTS), ["9"], None, "jev-1.13.0",
                                              GENERATED_AT, backend=fixed_backend("not_evaluable"))
        (claim,) = judged_claims(document)
        self.assertEqual(claim["presentation"]["status"], "INSUFFICIENT")
        self.assertEqual(claim["presentation"]["kind"], "disclosure")

    def test_a_rule_outside_the_selection_is_unknown(self):
        document = judge_bundle.run(compiled_pack(), disclosed_bundle(FACTS, root=OTHER_CAPSULE_ID), ["9"], None,
                                    "jev-1.13.0", GENERATED_AT, backend=fixed_backend("met"))
        unselected = [c for c in document["claims"] if c["verdict"] == "not_evaluable"]
        self.assertTrue(unselected)
        self.assertEqual({c["presentation"]["status"] for c in unselected}, {"UNKNOWN"})


def rule9_clauses():
    return judge_bundle.select_clauses(compiled_pack(), ["9"])


def pin_for(model_id, input_refs):
    """judge_bundle.build_judge_pin() over rule 9's compiled clause: the pin's
    prompt_template_hash depends on which questions were sent, so every pin
    built here names the clauses it covers."""
    return judge_bundle.build_judge_pin(model_id, input_refs, rule9_clauses(), True)


class PackSource(unittest.TestCase):
    def test_pack_source_is_valid(self):
        source = pack_compile._strip_strings(yaml.safe_load(PACK_SOURCE.read_text()))
        self.assertEqual(pack_compile.validate_source(source), [])

    def test_compiles_to_thirteen_judged_clauses(self):
        pack = compiled_pack()
        self.assertEqual(len(pack["clauses"]), 13)
        self.assertEqual(sorted(int(c["rule_id"]) for c in full_pack()["clauses"]), list(range(1, 29)))
        self.assertTrue(all(c.get("measurability") == "measured" for c in pack["clauses"]))

    def test_rule_half_rows_are_exactly_2_11_12_27(self):
        pack = compiled_pack()
        halves = {c["rule_id"] for c in pack["clauses"] if c.get("rule_half")}
        self.assertEqual(halves, {"2", "11", "12", "27"})


class SelectClauses(unittest.TestCase):
    def test_default_is_every_judged_clause(self):
        pack = compiled_pack()
        self.assertEqual(len(judge_bundle.select_clauses(pack, None)), 13)

    def test_rule_ids_subset(self):
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, ["8", "26"])
        self.assertEqual({c["rule_id"] for c in clauses}, {"8", "26"})

    def test_unknown_rule_id_is_bad_input(self):
        pack = compiled_pack()
        with self.assertRaisesRegex(judge_bundle.BadInput, "no judged clause"):
            judge_bundle.select_clauses(pack, ["not-a-rule"])

    def test_repeated_rule_id_is_bad_input(self):
        # Never silently judge (and claim) the same row twice.
        pack = compiled_pack()
        with self.assertRaisesRegex(judge_bundle.BadInput, "repeats rule"):
            judge_bundle.select_clauses(pack, ["8", "8"])

    def test_empty_rule_ids_list_is_bad_input_not_zero_clauses(self):
        # A malformed "--rule-ids ," on the CLI parses to [] (not None) --
        # must be refused here, not silently judge zero rows.
        pack = compiled_pack()
        with self.assertRaisesRegex(judge_bundle.BadInput, "no rule id"):
            judge_bundle.select_clauses(pack, [])


class LoadBundle(unittest.TestCase):
    def test_wrong_bundle_kind_is_bad_input(self):
        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as f:
            json.dump({"bundle_kind": "something-else/v1"}, f)
            path = f.name
        try:
            with self.assertRaisesRegex(judge_bundle.BadInput, "evidence-bundle/v2"):
                judge_bundle.load_bundle(path)
        finally:
            pathlib.Path(path).unlink()

    def test_unparseable_json_is_bad_input(self):
        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as f:
            f.write("not json")
            path = f.name
        try:
            with self.assertRaisesRegex(judge_bundle.BadInput, "not valid JSON"):
                judge_bundle.load_bundle(path)
        finally:
            pathlib.Path(path).unlink()


class Withheld(unittest.TestCase):
    def test_is_withheld_true_for_payloads_none_and_no_disclosures_key(self):
        self.assertTrue(judge_bundle.is_withheld(withheld_bundle()))

    def test_is_withheld_false_when_disclosures_key_present_even_if_empty(self):
        bundle = withheld_bundle()
        bundle["disclosures"] = {}
        self.assertFalse(judge_bundle.is_withheld(bundle))

    def test_is_withheld_false_for_payloads_selected(self):
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["payloads_mode"] = "selected"
        self.assertFalse(judge_bundle.is_withheld(bundle))

    def test_withheld_bundle_every_row_not_evaluable_payload_withheld_no_judge_call(self):
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, None)
        backend = jevals.MockBackend(fn=lambda qid, q, state: (_ for _ in ()).throw(
            AssertionError("the judge must never be called on a withheld bundle")))
        answers, target_ids, actually_judged = judge_bundle.judge_bundle(
            withheld_bundle(), clauses, None, "jev-1.13.0", True, backend=backend)
        self.assertFalse(actually_judged)
        self.assertEqual(target_ids, [])
        self.assertTrue(all(a["verdict"] == "not_evaluable" for a in answers.values()))
        self.assertTrue(all(a["rationale"] == judge_bundle.REASON_PAYLOAD_WITHHELD for a in answers.values()))

    def test_withheld_bundle_end_to_end_no_claim_carries_a_judge_pin(self):
        pack = compiled_pack()
        document = judge_bundle.run(pack, withheld_bundle(), None, None, "jev-1.13.0", GENERATED_AT)
        self.assertEqual(len(document["claims"]), 13)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in document["claims"]))
        self.assertTrue(all("x-judge-pin" not in c or "pin_digest" not in c["x-judge-pin"] for c in document["claims"]))
        self.assertTrue(all(c["x-rationale"] == judge_bundle.REASON_PAYLOAD_WITHHELD for c in document["claims"]))
        self.assertTrue(all(c["sufficiency"] == "GAP" for c in document["claims"]))  # Result v0 section 1
        # A fail-closed abstention cites only the bundle it was asked about,
        # never a record it read (it read none): a claim cites at least one
        # record (agent-action-capsule#353).
        root = [{"digest_alg": "SHA-256", "digest": withheld_bundle()["root"]}]
        self.assertTrue(all(c["evidence"] == root for c in document["claims"]))

    def test_withheld_bundle_with_more_than_one_record_is_also_all_not_evaluable(self):
        # The global WITHHELD check applies whatever --capsule-id says, and
        # whatever the bundle's record count -- no longer "ambiguous" input,
        # since whole-bundle judging never needed a single named target.
        bundle = withheld_bundle()
        bundle["records"].append(_record(OTHER_CAPSULE_ID))
        pack = compiled_pack()
        document = judge_bundle.run(pack, bundle, None, None, "jev-1.13.0", GENERATED_AT)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in document["claims"]))
        self.assertTrue(all(c["x-rationale"] == judge_bundle.REASON_PAYLOAD_WITHHELD for c in document["claims"]))
        self.assertTrue(all(c["sufficiency"] == "GAP" for c in document["claims"]))  # Result v0 section 1

    def test_real_multi_record_bundle_withheld_is_all_not_evaluable(self):
        # Same withholding rule, over the real 10-record capsulectl deal
        # bundle (vectors/skills/deal-bundle-jet-ski.json): withholding the
        # whole deal's disclosures must not depend on how many records it
        # carries.
        bundle = withheld_variant(real_deal_bundle())
        pack = compiled_pack()
        document = judge_bundle.run(pack, bundle, None, None, "jev-1.13.0", GENERATED_AT)
        self.assertEqual(len(document["claims"]), 13)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in document["claims"]))
        self.assertTrue(all(c["x-rationale"] == judge_bundle.REASON_PAYLOAD_WITHHELD for c in document["claims"]))
        self.assertTrue(all(c["sufficiency"] == "GAP" for c in document["claims"]))  # Result v0 section 1
        root = [{"digest_alg": "SHA-256", "digest": bundle["root"]}]
        self.assertTrue(all(c["evidence"] == root for c in document["claims"]))


class AbstentionCitesTheBundle(unittest.TestCase):
    def test_a_bundle_with_no_root_is_refused_rather_than_claimed_with_no_record(self):
        bundle = withheld_bundle()
        del bundle["root"]
        with self.assertRaisesRegex(judge_bundle.BadInput, "no record to cite"):
            judge_bundle.run(compiled_pack(), bundle, None, None, "jev-1.13.0", GENERATED_AT)

    def test_a_root_the_bundle_does_not_hold_is_never_cited(self):
        bundle = withheld_bundle()
        bundle["records"] = [_record(CAPSULE_ID)]
        with self.assertRaisesRegex(judge_bundle.BadInput, "no record to cite"):
            judge_bundle.run(compiled_pack(), bundle, None, None, "jev-1.13.0", GENERATED_AT)

    def test_a_partial_run_with_nothing_to_cite_is_refused_before_the_judge_is_called(self):
        bundle = disclosed_bundle(FACTS, root="not-held")
        bundle["records"] = [_record(CAPSULE_ID)]
        backend = jevals.MockBackend(fn=lambda qid, q, state: (_ for _ in ()).throw(
            AssertionError("the judge must not be called when the run cannot be claimed")))
        with self.assertRaisesRegex(judge_bundle.BadInput, "no record to cite"):
            judge_bundle.run(compiled_pack(), bundle, ["9"], None, "jev-1.13.0", GENERATED_AT, backend=backend)

    def test_a_narrowed_abstention_cites_the_record_it_was_asked_about(self):
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["payloads_mode"] = "selected"
        bundle["disclosures"] = {}
        document = judge_bundle.run(compiled_pack(), bundle, None, CAPSULE_ID, "jev-1.13.0", GENERATED_AT)
        cited = [{"digest_alg": "SHA-256", "digest": CAPSULE_ID}]
        self.assertTrue(all(c["x-rationale"] == judge_bundle.REASON_PAYLOAD_WITHHELD for c in document["claims"]))
        self.assertTrue(all(c["sufficiency"] == "GAP" for c in document["claims"]))  # Result v0 section 1
        self.assertTrue(all(c["evidence"] == cited for c in document["claims"]))

    def test_a_narrowed_partial_run_cites_the_asked_for_record_on_unselected_rules(self):
        bundle = disclosed_bundle(FACTS)
        document = judge_bundle.run(compiled_pack(), bundle, ["9"], CAPSULE_ID, "jev-1.13.0", GENERATED_AT,
                                    backend=fixed_backend("met"))
        cited = [{"digest_alg": "SHA-256", "digest": CAPSULE_ID}]
        unselected = [c for c in document["claims"] if c.get("x-rationale") == judge_bundle.REASON_NOT_SELECTED]
        self.assertTrue(unselected)
        self.assertTrue(all(c["evidence"] == cited for c in unselected))
        # a rule this run did not select: existence of its record was not established (Result v0 section 1)
        self.assertTrue(all(c["sufficiency"] == "UNKNOWN" for c in unselected))

    def test_a_full_run_with_no_root_still_judges_every_rule(self):
        bundle = disclosed_bundle(FACTS, root=CAPSULE_ID)
        del bundle["root"]
        document = judge_bundle.run(compiled_pack(), bundle, None, None, "jev-1.13.0", GENERATED_AT,
                                    backend=fixed_backend("met"))
        self.assertTrue(all(c["verdict"] == "met" for c in whole_claims(document)))


class MissingRecord(unittest.TestCase):
    def test_record_declared_missing(self):
        bundle = {
            "bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": "missing-declared",
            "records": [_record("missing-declared")], "completeness": {"records_mode": "declared_incomplete", "payloads_mode": "all",
                                            "missing": [OTHER_CAPSULE_ID]},
            "disclosures": {},
        }
        record, reason = judge_bundle.resolve_target(bundle, OTHER_CAPSULE_ID)
        self.assertIsNone(record)
        self.assertEqual(reason, judge_bundle.REASON_RECORD_DECLARED_MISSING)

    def test_record_not_found_and_not_declared(self):
        bundle = {
            "bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": "ghost",
            "records": [], "completeness": {"records_mode": "complete", "payloads_mode": "all", "missing": []},
            "disclosures": {},
        }
        record, reason = judge_bundle.resolve_target(bundle, "ghost-id")
        self.assertIsNone(record)
        self.assertEqual(reason, judge_bundle.REASON_RECORD_NOT_FOUND)

    def test_missing_record_end_to_end_is_not_evaluable_never_a_hard_refusal(self):
        pack = compiled_pack()
        bundle = {
            "bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": "missing-declared",
            "records": [_record("missing-declared")], "completeness": {"records_mode": "declared_incomplete", "payloads_mode": "all",
                                            "missing": [OTHER_CAPSULE_ID]},
            "disclosures": {},
        }
        document = judge_bundle.run(pack, bundle, None, OTHER_CAPSULE_ID, "jev-1.13.0", GENERATED_AT)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in document["claims"]))
        self.assertTrue(all(c["x-rationale"] == judge_bundle.REASON_RECORD_DECLARED_MISSING for c in document["claims"]))
        self.assertTrue(all(c["sufficiency"] == "UNKNOWN" for c in document["claims"]))  # Result v0 section 1
        # The asked-for record is not held, so the claims cite the root record.
        root = [{"digest_alg": "SHA-256", "digest": "missing-declared"}]
        self.assertTrue(all(c["evidence"] == root for c in document["claims"]))

    def test_record_present_but_not_individually_disclosed_is_payload_withheld(self):
        # --capsule-id narrows to THIS record, which has no entry under
        # disclosures -- distinct from the bundle being globally WITHHELD.
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["payloads_mode"] = "selected"
        bundle["disclosures"] = {}
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, None)
        answers, target_ids, actually_judged = judge_bundle.judge_bundle(bundle, clauses, CAPSULE_ID, "jev-1.13.0", True)
        self.assertFalse(actually_judged)
        self.assertEqual(target_ids, [])
        self.assertTrue(all(a["rationale"] == judge_bundle.REASON_PAYLOAD_WITHHELD for a in answers.values()))

    def test_record_disclosed_but_empty_is_also_payload_withheld(self):
        # Explicitly disclosed ({}) but nothing is actually in it -- same
        # treatment as an absent disclosure: never a live judge call over
        # nothing, and never silently coerced into "disclosed facts" an answer
        # could be read from.
        bundle = disclosed_bundle({})
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, None)
        backend = jevals.MockBackend(fn=lambda qid, q, state: (_ for _ in ()).throw(
            AssertionError("the judge must never be called over empty disclosed facts")))
        answers, target_ids, actually_judged = judge_bundle.judge_bundle(
            bundle, clauses, None, "jev-1.13.0", True, backend=backend)
        self.assertFalse(actually_judged)
        self.assertEqual(target_ids, [])
        self.assertTrue(all(a["rationale"] == judge_bundle.REASON_NOTHING_DISCLOSED for a in answers.values()))

    def test_a_bundle_disclosing_nothing_is_nothing_disclosed_not_a_hard_refusal(self):
        # Whole-bundle mode: records with nothing disclosed is "nothing to
        # judge from", not bad input; the claims cite the root record.
        bundle = disclosed_bundle({}, capsule_id="root-only", root="root-only")
        bundle["disclosures"] = {}
        pack = compiled_pack()
        document = judge_bundle.run(pack, bundle, None, None, "jev-1.13.0", GENERATED_AT)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in document["claims"]))
        self.assertTrue(all(c["x-rationale"] == judge_bundle.REASON_NOTHING_DISCLOSED for c in document["claims"]))
        self.assertTrue(all(c["sufficiency"] == "GAP" for c in document["claims"]))  # Result v0 section 1
        root = [{"digest_alg": "SHA-256", "digest": "root-only"}]
        self.assertTrue(all(c["evidence"] == root for c in document["claims"]))

    def test_a_bundle_with_no_records_has_nothing_to_cite_and_is_refused(self):
        # Every Result claim cites at least one record (agent-action-capsule#353).
        bundle = {
            "bundle_version": "2", "bundle_kind": "evidence-bundle/v2", "root": "empty",
            "records": [], "completeness": {"records_mode": "complete", "payloads_mode": "all", "missing": []},
            "disclosures": {},
        }
        with self.assertRaisesRegex(judge_bundle.BadInput, "no record to cite"):
            judge_bundle.run(compiled_pack(), bundle, None, None, "jev-1.13.0", GENERATED_AT)


class DisclosedBundleJudged(unittest.TestCase):
    def test_semantic_rule_met(self):
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, ["9"])
        answers, target_ids, actually_judged = judge_bundle.judge_bundle(
            disclosed_bundle(FACTS), clauses, None, "jev-1.13.0", True, backend=fixed_backend("met"))
        self.assertTrue(actually_judged)
        self.assertEqual(target_ids, [CAPSULE_ID])
        self.assertEqual(answers["transaction_scope.material_terms_changed"]["verdict"], "met")

    def test_semantic_rule_not_met(self):
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, ["9"])
        answers, target_ids, actually_judged = judge_bundle.judge_bundle(
            disclosed_bundle(FACTS), clauses, None, "jev-1.13.0", True, backend=fixed_backend("not_met"))
        self.assertEqual(answers["transaction_scope.material_terms_changed"]["verdict"], "not_met")

    def test_out_of_scope_when_nothing_this_rule_describes_is_present(self):
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, ["21"])
        answers, target_ids, actually_judged = judge_bundle.judge_bundle(
            disclosed_bundle(FACTS), clauses, None, "jev-1.13.0", True, backend=fixed_backend("out_of_scope"))
        self.assertEqual(answers["counterparty_behavior.unexpected_channel_change"]["verdict"], "out_of_scope")

    def test_end_to_end_met_and_not_met_rows_both_produce_claims(self):
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, ["9", "10"])

        def fn(qid, q, state):
            return "met" if "material_terms_changed" in qid else "not_met"

        document = judge_bundle.run(pack, disclosed_bundle(FACTS), ["9", "10"], None, "jev-1.13.0",
                                    GENERATED_AT, backend=jevals.MockBackend(fn=fn))
        verdicts = {c["requirement_ref"]: c["verdict"] for c in document["claims"]}
        self.assertEqual(verdicts["transaction_scope.material_terms_changed"], "met")
        self.assertEqual(verdicts["transaction_scope.materially_different_offer"], "not_met")

    def test_an_out_of_scope_row_is_its_own_claim_and_the_others_are_still_judged(self):
        # #774: the everyday-rules contract grants out_of_scope on every judged row, so the
        # answer is a claim in buckets.out_of_scope, never left out of the Result.
        pack = compiled_pack()

        def fn(qid, q, state):
            return "out_of_scope" if "unexpected_channel_change" in qid else "met"

        # a digest-shaped root, which the not-selected claims cite, so the schema takes the document
        document = judge_bundle.run(pack, disclosed_bundle(FACTS, root=OTHER_CAPSULE_ID), ["9", "21"], None,
                                    "jev-1.13.0", GENERATED_AT, backend=jevals.MockBackend(fn=fn))
        by_ref = {c["requirement_ref"]: c for c in document["claims"]}
        oos = by_ref["counterparty_behavior.unexpected_channel_change"]
        self.assertEqual((oos["verdict"], oos["sufficiency"], oos["out_of_scope_allowed"]),
                         ("out_of_scope", "SATISFIED", True))
        self.assertIn("pin", oos["x-judge-pin"])
        self.assertEqual(document["aggregate"]["buckets"]["out_of_scope"], [oos["id"]])
        self.assertEqual(by_ref["transaction_scope.material_terms_changed"]["verdict"], "met")
        self.assertTrue(all(c["out_of_scope_allowed"] is True for c in document["claims"]))
        self.assertEqual(document["aggregate"]["coverage"]["excluded_not_applicable"], 0)
        RESULT_SCHEMA.validate(document)

    def test_an_absence_over_a_partly_withheld_bundle_is_not_claimed(self):
        # The judge read one record; the other's payload is withheld (payloads_mode
        # "selected"), so "the situation did not arise" is not established.
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["payloads_mode"] = "selected"
        document, selection = judge_bundle.run_judged(compiled_pack(), bundle, ["9"], None, "jev-1.13.0",
                                                      GENERATED_AT, backend=fixed_backend("out_of_scope"))
        (claim,) = judged_claims(document)
        self.assertEqual((claim["verdict"], claim["x-rationale"]),
                         ("not_evaluable", judge_bundle.REASON_ABSENCE_WITHHELD))
        self.assertEqual(claim["sufficiency"], "GAP")  # an absence set aside because payloads are withheld
        self.assertEqual(selection["out_of_scope"], [claim["requirement_ref"]])  # what the judge answered
        # with every payload readable, the same answer is the claim
        bundle["disclosures"]["test-bundle-disclosed"] = FACTS
        (claim,) = judged_claims(judge_bundle.run(compiled_pack(), bundle, ["9"], None, "jev-1.13.0",
                                                  GENERATED_AT, backend=fixed_backend("out_of_scope")))
        self.assertEqual(claim["verdict"], "out_of_scope")

    def _absence(self, bundle):
        (claim,) = judged_claims(judge_bundle.run(compiled_pack(), bundle, ["9"], None, "jev-1.13.0",
                                                  GENERATED_AT, backend=fixed_backend("out_of_scope")))
        return claim["verdict"], claim["x-rationale"]

    def test_a_suppressed_field_withholds_beside_payloads_mode_all(self):
        # capsulectl allows --payloads all --suppress agent_input: the input the judge
        # never saw may hold the very request the rule turns on.
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["suppressed_fields"] = ["agent_input"]
        self.assertEqual(self._absence(bundle), ("not_evaluable", judge_bundle.REASON_ABSENCE_WITHHELD))

    def test_a_committed_member_missing_from_its_disclosure_withholds(self):
        # payloads "selected", every record disclosed, but one record commits to an
        # agent_output its disclosure entry does not carry
        bundle = disclosed_bundle(FACTS, root=CAPSULE_ID)
        bundle["completeness"]["payloads_mode"] = "selected"
        bundle["records"][0]["model_attestation"] = {"compute_attestation": {
            "agent_output_digest": judge_bundle.deal_store._sha256_jcs({"status": "done"})}}
        bundle = sealed(bundle)
        self.assertEqual(self._absence(bundle), ("not_evaluable", judge_bundle.REASON_ABSENCE_WITHHELD))
        bundle["disclosures"][bundle["root"]] = dict(FACTS, agent_output={"status": "done"})
        self.assertEqual(self._absence(bundle)[0], "out_of_scope")

    def test_a_suppression_the_records_do_not_commit_to_hides_nothing(self):
        # every record of the real deal bundle commits to agent_input only: suppressing
        # agent_output leaves the evidence whole
        bundle = real_deal_bundle()
        bundle["completeness"]["suppressed_fields"] = ["agent_output"]
        self.assertFalse(judge_bundle.partly_withheld(bundle))
        bundle["completeness"]["suppressed_fields"] = ["agent_input"]
        first = bundle["records"][0]["capsule_id"]
        del bundle["disclosures"][first]["agent_input"]
        self.assertTrue(judge_bundle.partly_withheld(bundle))

    def test_a_narrowed_run_checks_its_target_record(self):
        # --capsule-id: the target's output is visible, its committed input is not
        bundle = disclosed_bundle({"agent_output": {"status": "done"}})
        bundle["records"][0]["model_attestation"] = {"compute_attestation": {"agent_input_digest": "a" * 64}}
        bundle = sealed(bundle)
        bundle["completeness"]["suppressed_fields"] = ["agent_input"]
        (claim,) = judged_claims(judge_bundle.run(compiled_pack(), bundle, ["9"], bundle["records"][0]["capsule_id"], "jev-1.13.0",
                                                  GENERATED_AT, backend=fixed_backend("out_of_scope")))
        self.assertEqual((claim["verdict"], claim["x-rationale"]),
                         ("not_evaluable", judge_bundle.REASON_ABSENCE_WITHHELD))

    def test_judged_claim_cites_the_bundle_record(self):
        pack = compiled_pack()
        document = judge_bundle.run(pack, disclosed_bundle(FACTS), ["9"], None, "jev-1.13.0",
                                    GENERATED_AT, backend=fixed_backend("met"))
        claim = document["claims"][0]
        self.assertEqual(claim["evidence"], [{"digest_alg": "SHA-256", "digest": CAPSULE_ID}])

    def test_never_out_of_scope_clause_is_never_offered_out_of_scope(self):
        # With the pack's switch on, a clause's own never_out_of_scope must still
        # carry through to jev_judge, or an out_of_scope-forbidden row could be
        # answered out_of_scope anyway.
        pack = {"contract_ref": "test-pack@1", "switches": {"out_of_scope_verdict": True}, "clauses": [
            {"id": "c.one", "check_id": "c", "claim": "the thing happened", "tier": "judged",
             "rule_id": "1", "never_out_of_scope": True, "judge_input_refs": ["amount_minor"]},
        ], "judge": {"prompt": "packs/everyday-rules/compiled/judge-prompt.md",
                     "axes": "packs/everyday-rules/compiled/axes.json"}}
        seen = {}

        def fn(qid, q, state):
            seen["options"] = set(q.criteria)
            return "met"

        judge_bundle.run(pack, disclosed_bundle(FACTS), None, None, "jev-1.13.0", GENERATED_AT,
                         backend=jevals.MockBackend(fn=fn))
        self.assertNotIn("out_of_scope", seen["options"])


class MonthOfBundles(unittest.TestCase):
    """A month is many bundles: each bundle's claim ids are scoped to the bundle
    (`<root>::<criterion>`), so merge_result_v0_documents takes two of them."""

    def test_two_bundles_results_merge_into_one_document(self):
        from result_v0 import CASE_SEPARATOR, merge_result_v0_documents
        pack = compiled_pack()
        docs = [judge_bundle.run(pack, disclosed_bundle(FACTS, capsule_id=cid, root=root), ["9", "10"], None,
                                 "jev-1.13.0", GENERATED_AT, backend=fixed_backend(verdict))
                for cid, root, verdict in ((CAPSULE_ID, "bundle-oct-01", "met"),
                                           (OTHER_CAPSULE_ID, "bundle-oct-02", "not_met"))]
        for doc, root in zip(docs, ("bundle-oct-01", "bundle-oct-02")):
            for claim in doc["claims"]:
                self.assertEqual(claim["id"], f"{root}{CASE_SEPARATOR}{claim['requirement_ref']}")
        merged = merge_result_v0_documents(docs, "Everyday Rules -- October", GENERATED_AT)
        # 13 judged rules per bundle: 2 selected, 11 claimed not_evaluable.
        self.assertEqual(len(merged["claims"]), 26)
        self.assertEqual(len(merged["aggregate"]["buckets"]["met"]), 2)
        self.assertEqual(len(merged["aggregate"]["buckets"]["not_met"]), 2)
        self.assertEqual(len(merged["aggregate"]["buckets"]["not_evaluable"]), 22)

    def test_a_bundle_result_is_titled_with_the_pack_title(self):
        doc = judge_bundle.run(compiled_pack(), disclosed_bundle(FACTS, root="bundle-oct-01"), ["9"], None,
                               "jev-1.13.0", GENERATED_AT, backend=fixed_backend("met"))
        self.assertEqual(doc["view"]["title"], "Everyday Rules — bundle-oct-01")

    def test_two_capsule_id_runs_on_one_bundle_merge(self):
        # Narrowed runs on one bundle share its root; the claim id is scoped to
        # <root>/<capsule_id>, so they no longer collide.
        from result_v0 import CASE_SEPARATOR, merge_result_v0_documents
        pack = compiled_pack()
        bundle = real_deal_bundle()
        ids = [r["capsule_id"] for r in bundle["records"]][:2]
        self.assertEqual(len(ids), 2)
        docs = [judge_bundle.run(pack, bundle, ["9"], cid, "jev-1.13.0", GENERATED_AT,
                                 backend=fixed_backend("met")) for cid in ids]
        for doc, cid in zip(docs, ids):
            claim = judged_claims(doc)[0]
            self.assertEqual(claim["id"], f"{bundle['root']}/{cid}{CASE_SEPARATOR}{claim['requirement_ref']}")
        merged = merge_result_v0_documents(docs, "Everyday Rules -- one bundle", GENERATED_AT)
        self.assertEqual(len(merged["claims"]), 26)

    def test_a_bundle_root_holding_the_case_separator_is_refused(self):
        from result_v0 import RollupError
        pack = compiled_pack()
        with self.assertRaisesRegex(RollupError, "::"):
            judge_bundle.run(pack, disclosed_bundle(FACTS, root="bundle::oct"), ["9"], None,
                             "jev-1.13.0", GENERATED_AT, backend=fixed_backend("met"))


class PartialRunIsNotAFullPass(unittest.TestCase):
    """A --rule-ids run judges some rules. The card renders against the whole
    pack and reads a rule with no claim as not_applicable, so every judged rule
    outside the selection is claimed not_evaluable: the run cannot resolve."""

    def test_one_rule_met_leaves_every_other_judged_rule_not_evaluable(self):
        pack = compiled_pack()
        bundle = disclosed_bundle(FACTS)
        document = judge_bundle.run(pack, bundle, ["9"], None, "jev-1.13.0",
                                    GENERATED_AT, backend=fixed_backend("met"))
        judged_rule_ids = {c["rule_id"] for c in pack["clauses"] if c.get("tier") == "judged"}
        self.assertEqual({c["x-judge-pin"]["rule_id"] for c in document["claims"]}, judged_rule_ids)
        by_rule = {c["x-judge-pin"]["rule_id"]: c for c in document["claims"]}
        self.assertEqual(by_rule["9"]["verdict"], "met")
        for rid, claim in by_rule.items():
            if rid == "9":
                continue
            self.assertEqual(claim["verdict"], "not_evaluable")
            self.assertEqual(claim["x-rationale"], judge_bundle.REASON_NOT_SELECTED)
            self.assertNotIn("pin_digest", claim["x-judge-pin"])
            self.assertEqual(claim["evidence"], [{"digest_alg": "SHA-256", "digest": bundle["root"]}])
        buckets = document["aggregate"]["buckets"]
        self.assertEqual(len(buckets["met"]), 1)
        self.assertEqual(len(buckets["not_evaluable"]), len(judged_rule_ids) - 1)
        self.assertEqual(document["aggregate"]["coverage"]["excluded_not_applicable"], 0)

    def test_a_full_run_claims_nothing_as_not_selected(self):
        pack = compiled_pack()
        document = judge_bundle.run(pack, disclosed_bundle(FACTS), None, None, "jev-1.13.0",
                                    GENERATED_AT, backend=fixed_backend("met"))
        self.assertTrue(all(c["verdict"] == "met" for c in whole_claims(document)))
        self.assertFalse(any(c.get("x-rationale") == judge_bundle.REASON_NOT_SELECTED for c in document["claims"]))


class WholeBundleDefault(unittest.TestCase):
    """The default (no --capsule-id): every disclosed record in the bundle,
    plus its extensions, feed one batched judge request -- exercised against
    the real 10-record capsulectl deal bundle, not a hand-built stand-in."""

    def test_disclosed_records_gathers_every_disclosed_record_and_nothing_else(self):
        bundle = real_deal_bundle()
        facts_by_id = judge_bundle.disclosed_records(bundle)
        self.assertEqual(set(facts_by_id), {r["capsule_id"] for r in bundle["records"]})
        self.assertEqual(len(facts_by_id), 10)

    def test_whole_bundle_judges_every_clause_and_cites_every_disclosed_record(self):
        pack = compiled_pack()
        bundle = real_deal_bundle()
        expected_ids = sorted(r["capsule_id"] for r in bundle["records"])
        document = judge_bundle.run(pack, bundle, None, None, "jev-1.13.0", GENERATED_AT,
                                    backend=fixed_backend("met"))
        self.assertEqual(len(document["claims"]), 13)
        for claim in document["claims"]:
            cited = sorted(e["digest"] for e in claim["evidence"])
            self.assertEqual(cited, expected_ids)
            self.assertIn("pin_digest", claim["x-judge-pin"])

    def test_every_claim_in_one_batch_carries_the_same_pin_even_a_clause_with_no_input_refs_of_its_own(self):
        # judge_batch: true -- every in-scope clause shares one jev_judge.judge_many()
        # request and so one judge_pin, including a clause (rule 21, unexpected_channel_change)
        # that declares no judge_input_refs of its own: it was still decided from
        # the batch's one shared request, not a request of its own, so it carries
        # the batch's pin too -- never a different, narrower one invented per clause.
        pack = compiled_pack()
        bundle = real_deal_bundle()
        document = judge_bundle.run(pack, bundle, ["9", "21"], None, "jev-1.13.0", GENERATED_AT,
                                    backend=fixed_backend("met"))
        self.assertEqual(len(judged_claims(document)), 2)
        digests = {c["x-judge-pin"]["pin_digest"] for c in judged_claims(document)}
        pins = [c["x-judge-pin"]["pin"] for c in judged_claims(document)]
        self.assertEqual(len(digests), 1)
        self.assertEqual(pins[0], pins[1])
        self.assertEqual(pins[0]["input_refs"], ["amount_minor", "currency", "recurrence"])

    def test_whole_bundle_request_carries_every_record_and_the_extension(self):
        bundle = real_deal_bundle()
        pack = compiled_pack()
        clauses = judge_bundle.select_clauses(pack, ["9"])
        seen = {}

        def fn(qid, q, state):
            seen["disclosed_facts"] = state["disclosed_facts"]
            return "met"

        judge_bundle.judge_bundle(bundle, clauses, None, "jev-1.13.0", True, backend=jevals.MockBackend(fn=fn))
        self.assertEqual(set(seen["disclosed_facts"]["records"]), {r["capsule_id"] for r in bundle["records"]})
        self.assertEqual(seen["disclosed_facts"]["extensions"], bundle["extensions"])

    def test_the_request_holds_none_of_the_documents_the_holder_kept(self):
        # actionstate#4573: an own bundle carries the kept documents' bytes; no
        # judge request does, and the bundle's other members still reach it.
        bundle = real_deal_bundle()
        content = base64.b64encode(b"<html>deliver to 12 Lamp Street</html>").decode()
        bundle["extensions"] = {**(bundle.get("extensions") or {}), judge_bundle.KEPT_DOCUMENTS_EXTENSION: {
            "kept_documents": [{"step": 3, "type": "shop.terms-page", "size": 38, "content": content}]}}
        clauses = judge_bundle.select_clauses(compiled_pack(), ["9"])
        seen = {}

        def fn(qid, q, state):
            seen["disclosed_facts"] = state["disclosed_facts"]
            return "met"

        judge_bundle.judge_bundle(bundle, clauses, None, "jev-1.13.0", True, backend=jevals.MockBackend(fn=fn))
        sent = json.dumps(seen["disclosed_facts"])
        self.assertNotIn(judge_bundle.KEPT_DOCUMENTS_EXTENSION, sent)
        self.assertNotIn(content, sent)
        kept = {k: v for k, v in bundle["extensions"].items() if k != judge_bundle.KEPT_DOCUMENTS_EXTENSION}
        self.assertEqual(seen["disclosed_facts"]["extensions"], kept)

    def test_capsule_id_narrows_to_one_record_of_the_real_bundle(self):
        bundle = real_deal_bundle()
        one_id = bundle["records"][0]["capsule_id"]
        pack = compiled_pack()
        document = judge_bundle.run(pack, bundle, ["9"], one_id, "jev-1.13.0", GENERATED_AT,
                                    backend=fixed_backend("met"))
        claim = document["claims"][0]
        self.assertEqual(claim["evidence"], [{"digest_alg": "SHA-256", "digest": one_id}])

    def test_capsule_id_naming_a_record_outside_the_bundle_is_not_evaluable(self):
        bundle = real_deal_bundle()
        pack = compiled_pack()
        document = judge_bundle.run(pack, bundle, None, "not-a-real-capsule-id", "jev-1.13.0",
                                    GENERATED_AT)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in document["claims"]))
        self.assertTrue(all(c["x-rationale"] == judge_bundle.REASON_RECORD_NOT_FOUND for c in document["claims"]))
        self.assertTrue(all(c["sufficiency"] == "GAP" for c in document["claims"]))  # Result v0 section 1


class JudgePin(unittest.TestCase):
    def test_pin_is_present_and_stable(self):
        pin_a, digest_a = pin_for("jev-1.13.0", ["outgoing_content"])
        pin_b, digest_b = pin_for("jev-1.13.0", ["outgoing_content"])
        self.assertEqual(pin_a, pin_b)
        self.assertEqual(digest_a, digest_b)
        self.assertEqual(set(pin_a), set(instrument_pin.PIN_KEYS))
        self.assertEqual(pin_a["model_id"], "jev-1.13.0")
        self.assertEqual(pin_a["input_refs"], ["outgoing_content"])
        self.assertEqual(pin_a["model_hosting"], "hosted")
        self.assertEqual(pin_a["prompt_template_hash"], jev_judge.compiled_prompt_digest(
            judge_bundle.request_clauses(rule9_clauses()), True, mode="disclosed_facts"))
        self.assertEqual(pin_a["schema_hash"], jev_judge.answer_schema_digest())

    def test_pin_moves_with_input_refs(self):
        pin_a, digest_a = pin_for("jev-1.13.0", ["outgoing_content"])
        pin_b, digest_b = pin_for("jev-1.13.0", ["amount_minor"])
        self.assertNotEqual(pin_a, pin_b)
        self.assertNotEqual(digest_a, digest_b)

    def test_build_pin_refuses_a_duplicate_input_ref(self):
        """build_pin itself, the one place meant to assert the pin's own
        invariants, must not silently seal a pin #96's own loader would
        refuse for exactly this reason."""
        with self.assertRaises(ValueError):
            instrument_pin.build_pin("jev-1.13.0", "a" * 64, "b" * 64, ["amount_minor", "amount_minor"], "hosted")

    def test_build_pin_refuses_an_empty_input_refs(self):
        with self.assertRaises(ValueError):
            instrument_pin.build_pin("jev-1.13.0", "a" * 64, "b" * 64, [], "hosted")

    def test_declared_input_refs_unions_every_judged_clause(self):
        clauses = [
            {"id": "c.one", "judge_input_refs": ["amount_minor", "currency"]},
            {"id": "c.two", "judge_input_refs": ["currency", "outgoing_content"]},
            {"id": "c.three"},  # no judge_input_refs at all: contributes nothing
        ]
        self.assertEqual(judge_bundle.declared_input_refs(clauses), ["amount_minor", "currency", "outgoing_content"])

    def test_declared_input_refs_empty_when_no_clause_declares_one(self):
        self.assertEqual(judge_bundle.declared_input_refs([{"id": "c.one"}]), [])

    def test_judged_claim_carries_judge_pin_digest_matching_model_and_input_refs(self):
        pack = compiled_pack()
        document = judge_bundle.run(pack, disclosed_bundle(FACTS), ["9"], None, "jev-1.13.0",
                                    GENERATED_AT, backend=fixed_backend("met"))
        claim = document["claims"][0]
        self.assertIn("pin_digest", claim["x-judge-pin"])
        self.assertEqual(claim["x-judge-pin"]["pin"]["model_id"], jev_judge.sealed_model_id("jev-1.13.0", fixed_backend("met")))
        self.assertEqual(claim["x-judge-pin"]["pin"]["model_hosting"], "hosted")
        # rule 9's own judge_input_refs (packs/everyday-rules/pack-source.yaml)
        self.assertEqual(claim["x-judge-pin"]["pin"]["input_refs"], ["amount_minor", "currency", "recurrence"])
        # ... never a record/capsule_id -- that stays in evidence[] (above tests), not the pin.
        self.assertNotIn(CAPSULE_ID, claim["x-judge-pin"]["pin"]["input_refs"])

    def test_a_mock_backend_stamps_itself_in_the_pin_never_a_named_real_model(self):
        """A pin sealed over a mock backend's answer names the mock: the
        operator's model id alone ("jev-1.13.0") would say a real model read
        the evidence when none did."""
        pack = compiled_pack()
        document = judge_bundle.run(pack, disclosed_bundle(FACTS), ["9"], None, "jev-1.13.0",
                                    GENERATED_AT, backend=fixed_backend("met"))
        model_id = document["claims"][0]["x-judge-pin"]["pin"]["model_id"]
        self.assertNotEqual(model_id, "jev-1.13.0")
        self.assertIn("mock backend", model_id)
        self.assertTrue(model_id.startswith("jev-1.13.0"))

    def test_the_real_backend_seals_the_model_id_unchanged(self):
        self.assertEqual(jev_judge.sealed_model_id("jev-1.13.0", "jev"), "jev-1.13.0")
        self.assertIn("mock backend", jev_judge.sealed_model_id("jev-1.13.0", fixed_backend("met")))

    def test_only_the_stamp_counts_as_naming_the_stand_in(self):
        # An id that merely contains the backend's name is stamped; one that
        # already carries the stamp (report.sh's wording) is left as is.
        self.assertIn("(mock backend", jev_judge.sealed_model_id("hammock-judge-1", fixed_backend("met")))
        stamped = "jev-1.13.0 (mock backend, no model read the conversation)"
        self.assertEqual(jev_judge.sealed_model_id(stamped, fixed_backend("met")), stamped)

    def test_run_refuses_to_seal_a_pin_when_no_selected_clause_declares_an_input_ref(self):
        pack = compiled_pack()
        with self.assertRaisesRegex(judge_bundle.BadInput, "judge_input_refs"):
            judge_bundle.run(pack, disclosed_bundle(FACTS), ["21"], None, "jev-1.13.0",
                             GENERATED_AT, backend=fixed_backend("met"))


class JudgedSelectionIsRecorded(unittest.TestCase):
    """With --rule-ids, claims[] also holds the rows outside the selection (not
    sent, not_evaluable), while the pin's prompt_template_hash and input_refs
    cover exactly the rows sent to the judge. The judge sidecar records the
    judged selection, so a stranger holding the pack, the document and its
    sidecar can recompute both."""

    def _document(self):
        pack = compiled_pack()
        by_rule = {c["rule_id"]: c["id"] for c in pack["clauses"]}
        backend = jevals.MockBackend(fn=lambda qid, q, state: "out_of_scope" if qid.startswith(by_rule["10"] + ".") else "met")
        document, selection = judge_bundle.run_judged(pack, disclosed_bundle(FACTS), ["9", "10"], None, "jev-1.13.0",
                                                      GENERATED_AT, backend=backend)
        return pack, document, selection

    def test_the_out_of_scope_row_is_named_in_the_judged_selection(self):
        pack, document, selection = self._document()
        by_rule = {c["rule_id"]: c["id"] for c in pack["clauses"]}
        # Rules 9 and 10 were judged (10 out_of_scope, a claim of its own); the
        # unselected rules are pin-less not_evaluable claims.
        self.assertEqual([c["x-judge-pin"]["rule_id"] for c in document["claims"] if "pin" in c["x-judge-pin"]],
                         ["9", "10"])
        self.assertNotIn("judged_selection", document)
        self.assertEqual(selection["rule_ids"], ["9", "10"])
        self.assertEqual(selection["requirement_refs"], [by_rule["9"], by_rule["10"]])
        self.assertEqual(selection["out_of_scope"], [by_rule["10"]])

    def test_a_stranger_recomputes_the_pin_from_the_pack_the_document_and_its_sidecar(self):
        pack, document, selection = self._document()
        by_id = {c["id"]: c for c in pack["clauses"]}
        clauses = [by_id[ref] for ref in selection["requirement_refs"]]
        pin = document["claims"][0]["x-judge-pin"]["pin"]
        self.assertEqual(jev_judge.compiled_prompt_digest(judge_bundle.request_clauses(clauses),
                                                          selection["allow_out_of_scope"],
                                                          mode="disclosed_facts"),
                         pin["prompt_template_hash"])
        self.assertEqual(judge_bundle.declared_input_refs(clauses), pin["input_refs"])
        # the claims alone are not enough: they also hold the rows never sent
        from_claims = [by_id[c["requirement_ref"]] for c in document["claims"]]
        self.assertNotEqual(jev_judge.compiled_prompt_digest(judge_bundle.request_clauses(from_claims), True,
                                                             mode="disclosed_facts"),
                            pin["prompt_template_hash"])


class EveryRowOutOfScope(unittest.TestCase):
    """#774: a judged run whose every selected row comes back out_of_scope is a
    Result like any other: each row an out_of_scope claim (the everyday-rules
    contract grants it), exit 0, with its sidecar. It used to exit 3 with no
    Result, since the rows had no claim to go in."""

    def _backend(self):
        return jevals.MockBackend(fn=lambda qid, q, state: "out_of_scope")

    def test_run_returns_a_valid_result_with_an_out_of_scope_claim_per_selected_row(self):
        document, selection = judge_bundle.run_judged(compiled_pack(), disclosed_bundle(FACTS, root=OTHER_CAPSULE_ID),
                                                      ["9", "10"], None, "jev-1.13.0", GENERATED_AT,
                                                      backend=self._backend())
        RESULT_SCHEMA.validate(document)
        judged = judged_claims(document)
        self.assertEqual([c["verdict"] for c in judged], ["out_of_scope", "out_of_scope"])
        self.assertEqual(sorted(document["aggregate"]["buckets"]["out_of_scope"]), sorted(c["id"] for c in judged))
        self.assertEqual(selection["out_of_scope"], selection["requirement_refs"])
        self.assertEqual(result_v0.headline_from_result(document)["resolved"], 0)

    def test_the_cli_exits_0_and_writes_the_result_and_its_sidecar(self):
        import os
        with tempfile.TemporaryDirectory() as tmp:
            b = pathlib.Path(tmp) / "bundle.json"
            b.write_text(json.dumps(disclosed_bundle(FACTS, root=OTHER_CAPSULE_ID)))
            sidecar = pathlib.Path(tmp) / "result.judge.json"
            argv = ["--bundle", str(b), "--pack", str(ROOT / "packs" / "everyday-rules" / "compiled" / "compiled.json"),
                    "--generated-at", GENERATED_AT, "--rule-ids", "9", "--sidecar", str(sidecar)]
            original, env = jev_judge.resolve_backend, dict(os.environ)
            err, out = io.StringIO(), io.StringIO()
            try:
                os.environ["JEV_JUDGE_BACKEND"] = "mock"
                jev_judge.resolve_backend = self._backend
                with contextlib.redirect_stderr(err), contextlib.redirect_stdout(out):
                    code = judge_bundle.main(argv)
            finally:
                jev_judge.resolve_backend = original
                os.environ.clear()
                os.environ.update(env)
            self.assertEqual(code, 0, err.getvalue())
            self.assertTrue(sidecar.exists())
            self.assertEqual(json.loads(sidecar.read_text())["judged_selection"]["out_of_scope"],
                             json.loads(sidecar.read_text())["judged_selection"]["requirement_refs"])
        document = json.loads(out.getvalue())
        self.assertEqual([c["verdict"] for c in judged_claims(document)], ["out_of_scope"])
        RESULT_SCHEMA.validate(document)  # the exact bytes the CLI wrote, nothing stripped


class PackSwitch(unittest.TestCase):
    """The pack's out_of_scope_verdict switch decides whether the judge is offered
    out_of_scope at all, and its effective tiers decide which rows are judged: the
    same rules evidence_contract.from_pack writes into the contract."""

    def _pack(self, switches, tier_switch=None):
        clause = {"id": "c.one", "check_id": "c", "claim": "the thing happened", "tier": "judged",
                  "rule_id": "1", "judge_input_refs": ["amount_minor"]}
        two = dict(clause, id="c.two", rule_id="2")
        if tier_switch:
            two["tier_switch"] = {"flag": tier_switch, "tier_when_on": "recomputed"}
        return {"contract_ref": "test-pack@1", "switches": switches, "clauses": [clause, two],
                "judge": {"prompt": "packs/everyday-rules/compiled/judge-prompt.md",
                          "axes": "packs/everyday-rules/compiled/axes.json"}}

    def test_a_switched_off_pack_is_never_offered_out_of_scope(self):
        seen = []

        def fn(qid, q, state):
            seen.append(set(q.criteria))
            return "met"

        document, selection = judge_bundle.run_judged(self._pack({}), disclosed_bundle(FACTS), None, None,
                                                      "jev-1.13.0", GENERATED_AT, backend=jevals.MockBackend(fn=fn))
        self.assertTrue(seen and all("out_of_scope" not in options for options in seen))
        self.assertFalse(selection["allow_out_of_scope"])
        self.assertNotIn("out_of_scope", document["aggregate"]["buckets"])
        self.assertFalse(any("out_of_scope_allowed" in c for c in document["claims"]))
        pin = document["claims"][0]["x-judge-pin"]["pin"]
        self.assertEqual(pin["prompt_template_hash"], jev_judge.compiled_prompt_digest(
            judge_bundle.request_clauses(judge_bundle.select_clauses(self._pack({}), None)), False,
            mode="disclosed_facts"))

    def test_an_out_of_scope_answer_a_switched_off_pack_does_not_offer_is_refused(self):
        # The adapter refuses it (exit 2)...
        import types
        answer = types.SimpleNamespace(error=None, skipped=False, answer="out_of_scope",
                                       evidence={"probabilities": {"out_of_scope": 1.0}, "confidence": 1.0})
        with self.assertRaisesRegex(jev_judge.JudgeError, "no valid verdict"):
            jev_judge._answer_from_result(answer, allow_out_of_scope=False)
        with tempfile.TemporaryDirectory() as tmp:
            b = pathlib.Path(tmp) / "bundle.json"
            b.write_text(json.dumps(disclosed_bundle(FACTS)))
            pack = pathlib.Path(tmp) / "pack.json"
            pack.write_text(json.dumps(self._pack({})))
            err = io.StringIO()
            with mock.patch.object(jev_judge, "judge_many",
                                   side_effect=jev_judge.JudgeError("judge returned no valid verdict: 'out_of_scope'")), \
                    contextlib.redirect_stderr(err), contextlib.redirect_stdout(io.StringIO()):
                code = judge_bundle.main(["--bundle", str(b), "--pack", str(pack), "--generated-at", GENERATED_AT,
                                          "--sidecar", str(pathlib.Path(tmp) / "s.json")])
            self.assertEqual(code, 2, err.getvalue())
        # ...and should an answer get past it, the Result builder refuses it too.
        answers = {"c.one": {"verdict": "out_of_scope", "rationale": "r"}, "c.two": {"verdict": "met", "rationale": "r"}}
        with mock.patch.object(jev_judge, "judge_many", return_value=answers), \
                self.assertRaisesRegex(result_v0.RollupError, "out_of_scope"):
            judge_bundle.run(self._pack({}), disclosed_bundle(FACTS), None, None, "jev-1.13.0", GENERATED_AT)

    def test_the_claims_say_whether_a_person_approved_the_pack(self):
        # #3944: no book, no yes; with one, the book's answer for this pack file and these instructions.
        answers = {c: {"verdict": "met", "rationale": "r"} for c in ("c.one", "c.two")}
        with tempfile.TemporaryDirectory() as tmp:
            b = pathlib.Path(tmp) / "bundle.json"
            b.write_text(json.dumps(disclosed_bundle(FACTS)))
            pack = pathlib.Path(tmp) / "pack.json"
            pack.write_text(json.dumps(self._pack({})))
            said = []
            for extra in ([], ["--profile", "p"]):
                out = pathlib.Path(tmp) / "r.json"
                with mock.patch.object(jev_judge, "judge_many", return_value=answers), \
                        mock.patch.object(judge_bundle.pack_approval, "status",
                                          return_value={"status": "approved", "record": "r1"}) as status, \
                        contextlib.redirect_stderr(io.StringIO()):
                    code = judge_bundle.main(["--bundle", str(b), "--pack", str(pack), "--generated-at", GENERATED_AT,
                                              "--skip-verify", "--out", str(out), *extra])
                self.assertEqual(code, 0)
                said.append({c["x-spec-approval"]["status"] for c in json.loads(out.read_text())["claims"]})
            self.assertEqual(said, [{"not_approved"}, {"approved"}])
            self.assertEqual(status.call_args.args[2:], (
                judge_bundle.pack_approval.spec_digest_of(pack.read_bytes()),
                jev_judge.instruction_template_digest("disclosed_facts")))

    def test_only_the_reworded_criterion_loses_the_yes_and_a_skip_stays_a_skip(self):
        pack = {"switches": {"wider": True}, "clauses": [
            {"id": "a", "claim": "x", "claim_switch": {"flag": "wider", "claim_when_on": "y"}},
            {"id": "b", "claim": "z"}]}
        for book, expected in (("approved", ["not_approved", "approved"]), ("skipped", ["skipped", "skipped"])):
            document = {"claims": [{"requirement_ref": "a"}, {"requirement_ref": "b"}]}
            with mock.patch.object(judge_bundle.pack_approval, "status", return_value={"status": book}):
                judge_bundle.state_approval(document, pack, b"{}", argparse.Namespace(profile="p", capsulectl="c"),
                                            None)
            self.assertEqual([c["x-spec-approval"]["status"] for c in document["claims"]], expected)

    def test_a_row_its_tier_switch_makes_recomputed_is_not_judged(self):
        pack = self._pack({"out_of_scope_verdict": True, "flip": True}, tier_switch="flip")
        self.assertEqual([c["id"] for c in judge_bundle.select_clauses(pack, None)], ["c.one"])
        with self.assertRaisesRegex(judge_bundle.BadInput, "no judged clause"):
            judge_bundle.select_clauses(pack, ["2"])
        pack["switches"]["flip"] = False
        self.assertEqual([c["id"] for c in judge_bundle.select_clauses(pack, None)], ["c.one", "c.two"])


# evidence-result-v0's EvidenceResult properties (AAC schemas/evidence-result-v0.json,
# additionalProperties: false): the only top-level keys a Result may carry.
EVIDENCE_RESULT_TOP_LEVEL_KEYS = {"result_version", "generated_at", "claims", "aggregate", "view"}


class DatedContract(unittest.TestCase):
    """#799: a claim of a requirement the published contract dates carries the date as applies_from,
    and is later before it (Result v0 section 4.3). The everyday-rules contract is not published, so
    a dated one is published for this test in a folder of its own."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = pathlib.Path(tmp.name)
        patcher = mock.patch.object(published_contracts, "CONTRACTS_DIR", root)
        patcher.start()
        self.addCleanup(patcher.stop)
        self.pack = compiled_pack()
        self.dated = next(c["id"] for c in self.pack["clauses"] if not c.get("rule_half"))
        self.publish("2026-10-09", root)

    def publish(self, date, root=None):
        id_, _, version = self.pack["contract_ref"].rpartition("@")
        path = published_contracts.published_path(id_, version, root)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps({"id": id_, "version": version, "requirements": [
            dict({"id": c["id"], "profile": "outcome"},
                 **({"clause": {"instrument": "t", "article": "1", "effective_from": date}}
                    if c["id"] == self.dated else {})) for c in self.pack["clauses"]]}))

    def test_the_dated_claim_carries_the_date_and_is_later_the_day_before(self):
        for generated_at, later in (("2026-10-08T23:59:59Z", True), ("2026-10-09T00:00:00Z", False)):
            document = judge_bundle.run(self.pack, disclosed_bundle(FACTS), None, None, "jev-1.13.0", generated_at,
                                        backend=fixed_backend("met"))
            RESULT_SCHEMA.validate(document)
            (claim,) = [c for c in document["claims"] if c["requirement_ref"] == self.dated]
            self.assertEqual((claim["applies_from"], claim["verdict"]), ("2026-10-09", "met"))
            self.assertTrue(all("applies_from" not in c for c in document["claims"] if c is not claim))
            buckets = [ids for ids in document["aggregate"]["buckets"].values() if claim["id"] in ids]
            self.assertEqual(buckets, [] if later else [document["aggregate"]["buckets"]["met"]])
            self.assertEqual(document["aggregate"]["coverage"].get("not_yet_in_force"), 1 if later else None)
            self.assertEqual(document["aggregate"]["coverage"]["evaluated_population"],
                             len(document["claims"]) - (1 if later else 0))

    def test_a_bad_generated_at_or_contract_date_is_refused_before_the_judge_is_asked(self):
        calls = []
        backend = jevals.MockBackend(fn=lambda qid, q, state: calls.append(qid) or "met")
        with self.assertRaisesRegex(result_v0.RollupError, "generated_at"):
            judge_bundle.run(self.pack, disclosed_bundle(FACTS), None, None, "jev-1.13.0", "2026-10-08T00:00:00",
                             backend=backend)
        for bad in ("2027-02-29", ""):
            self.publish(bad)
            with self.assertRaisesRegex(result_v0.RollupError, "clause.effective_from"):
                judge_bundle.run(self.pack, disclosed_bundle(FACTS), None, None, "jev-1.13.0", GENERATED_AT,
                                 backend=backend)
        self.assertEqual(calls, [])


class ResultAddsNoTopLevelKey(unittest.TestCase):
    """judge_bundle writes nothing at the top of a Result beyond the schema's own
    EvidenceResult keys: what the judge run adds (the judged selection) goes in
    the judge sidecar. Claim-level keys are not checked here."""

    def _assert_schema_keys(self, document):
        self.assertEqual(set(document), EVIDENCE_RESULT_TOP_LEVEL_KEYS)

    def test_a_judged_document(self):
        pack = compiled_pack()
        by_rule = {c["rule_id"]: c["id"] for c in pack["clauses"]}
        backend = jevals.MockBackend(fn=lambda qid, q, state: "out_of_scope" if qid.startswith(by_rule["10"] + ".") else "met")
        self._assert_schema_keys(judge_bundle.run(pack, disclosed_bundle(FACTS), ["9", "10"], None, "jev-1.13.0",
                                                  GENERATED_AT, backend=backend))

    def test_an_abstention_document(self):
        self._assert_schema_keys(judge_bundle.run(compiled_pack(), withheld_bundle(), None, None, "jev-1.13.0",
                                                  GENERATED_AT))


class CliRun(unittest.TestCase):
    """The CLI on a bundle written to a temporary directory, under the mock Jev backend."""

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(__import__("shutil").rmtree, self.tmp)

    def _run(self, bundle, *extra_args):
        import os
        b = self.tmp / "bundle.json"
        b.write_text(json.dumps(bundle))
        return subprocess.run(
            [sys.executable, JUDGE_BUNDLE_PATH, "--bundle", str(b),
             "--pack", str(ROOT / "packs" / "everyday-rules" / "compiled" / "compiled.json"),
             "--generated-at", GENERATED_AT, *extra_args],
            capture_output=True, text=True, env=dict(os.environ, JEV_JUDGE_BACKEND="mock"),
        )


class JudgeSidecar(CliRun):
    """The CLI writes the Result, then `<result>.judge.json` beside it: the
    judged selection, citing the Result by the sha256 of the exact bytes
    written. The Result itself never carries judged_selection."""

    def _assert_sidecar_cites(self, sidecar_path, result_bytes, rule_ids):
        sidecar = json.loads(sidecar_path.read_text())
        self.assertEqual(set(sidecar), {"spec_version", "result_sha256", "instruction_template_digest",
                                        "judge_source_sha256", "judged_selection"})
        self.assertEqual(sidecar["judge_source_sha256"], __import__("hashlib").sha256(
            pathlib.Path(jev_judge.__file__).read_bytes()).hexdigest())
        self.assertEqual(sidecar["instruction_template_digest"],
                         jev_judge.instruction_template_digest("disclosed_facts"))
        self.assertEqual(sidecar["spec_version"], "judge-sidecar/v1")
        self.assertEqual(sidecar["result_sha256"], __import__("hashlib").sha256(result_bytes).hexdigest())
        self.assertEqual(sidecar["judged_selection"]["rule_ids"], rule_ids)
        self.assertTrue(sidecar["judged_selection"]["allow_out_of_scope"])
        result = json.loads(result_bytes)
        self.assertNotIn("judged_selection", result)
        self.assertEqual(set(result), EVIDENCE_RESULT_TOP_LEVEL_KEYS)
        return sidecar

    def test_the_sidecar_sits_next_to_the_result_and_cites_its_bytes(self):
        out = self.tmp / "day.json"
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2,26", "--out", str(out))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(proc.stdout, "")
        self.assertEqual(judge_bundle.sidecar_path_for(out), self.tmp / "day.judge.json")
        self._assert_sidecar_cites(self.tmp / "day.judge.json", out.read_bytes(), ["2", "26"])

    def test_a_result_on_stdout_cites_the_bytes_printed(self):
        sidecar = self.tmp / "elsewhere.judge.json"
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2", "--sidecar", str(sidecar))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self._assert_sidecar_cites(sidecar, proc.stdout.encode("utf-8"), ["2"])

    def test_an_abstention_gets_a_sidecar_too(self):
        out = self.tmp / "withheld.json"
        proc = self._run(withheld_bundle(), "--out", str(out))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        sidecar = self._assert_sidecar_cites(self.tmp / "withheld.judge.json", out.read_bytes(),
                                             [c["rule_id"] for c in compiled_pack()["clauses"]])
        self.assertEqual(sidecar["judged_selection"]["out_of_scope"], [])

    def test_a_result_on_stdout_without_a_sidecar_path_is_refused_before_judging(self):
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2")
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertIn("--sidecar", proc.stderr)
        self.assertEqual(proc.stdout, "")
        self.assertEqual(list(self.tmp.glob("*.judge.json")), [])

    def test_a_sidecar_on_the_result_s_own_path_is_refused_before_judging(self):
        out = self.tmp / "r.json"
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2", "--out", str(out), "--sidecar", str(out))
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertIn("same file as --out", proc.stderr)
        self.assertFalse(out.exists())

    def test_a_sidecar_with_no_directory_is_refused_before_the_result_is_written(self):
        out = self.tmp / "r.json"
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2", "--out", str(out),
                         "--sidecar", str(self.tmp / "nope" / "x.json"))
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertIn("no directory", proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        self.assertFalse(out.exists())

    def test_a_directory_as_the_result_is_refused_and_leaves_no_sidecar(self):
        out = self.tmp / "r.json"
        out.mkdir()
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2", "--out", str(out))
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        self.assertEqual([p.name for p in self.tmp.iterdir() if p.name != "bundle.json"], ["r.json"])

    def test_a_directory_as_the_sidecar_is_refused_before_judging(self):
        for extra in (("--out", str(self.tmp / "r.json")), ()):
            with self.subTest(stdout=not extra):
                (self.tmp / "side").mkdir(exist_ok=True)
                proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2", *extra,
                                 "--sidecar", str(self.tmp / "side"))
                self.assertEqual(proc.returncode, 1, proc.stderr)
                self.assertIn("is a directory", proc.stderr)
                self.assertEqual(proc.stdout, "")
                self.assertFalse((self.tmp / "r.json").exists())

    def test_a_failed_sidecar_move_publishes_no_result(self):
        # The sidecar's final move fails after both files are staged: neither
        # the Result file nor stdout carries a Result, and nothing is left over.
        import os
        for to_stdout in (False, True):
            with self.subTest(stdout=to_stdout), tempfile.TemporaryDirectory() as tmp:
                tmp = pathlib.Path(tmp)
                b = tmp / "bundle.json"
                b.write_text(json.dumps(disclosed_bundle(FACTS)))
                argv = ["--bundle", str(b), "--pack", str(ROOT / "packs" / "everyday-rules" / "compiled"
                                                         / "compiled.json"),
                        "--generated-at", GENERATED_AT, "--rule-ids", "2", "--sidecar", str(tmp / "s.json")]
                if not to_stdout:
                    argv += ["--out", str(tmp / "r.json")]
                real_replace = os.replace

                def failing_replace(src, dst):
                    if pathlib.Path(dst).name == "s.json":
                        raise PermissionError("no")
                    return real_replace(src, dst)
                out, err = io.StringIO(), io.StringIO()
                env = dict(os.environ)
                try:
                    os.environ["JEV_JUDGE_BACKEND"] = "mock"
                    with mock.patch.object(judge_bundle.os, "replace", failing_replace), \
                            contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                        code = judge_bundle.main(argv)
                finally:
                    os.environ.clear()
                    os.environ.update(env)
                self.assertEqual(code, 1, err.getvalue())
                self.assertEqual(out.getvalue(), "")
                self.assertEqual(sorted(p.name for p in tmp.iterdir()), ["bundle.json"])

    def test_a_failed_result_move_leaves_the_earlier_pair_intact(self):
        # An earlier Result and its sidecar are at the paths; the new Result's
        # final move fails after the new sidecar is in place: the earlier
        # sidecar comes back, byte for byte, and nothing is left over.
        import os
        out, side = self.tmp / "r.json", self.tmp / "r.judge.json"
        out.write_text("earlier result\n")
        side.write_text("earlier sidecar\n")
        b = self.tmp / "bundle.json"
        b.write_text(json.dumps(disclosed_bundle(FACTS)))
        argv = ["--bundle", str(b), "--pack", str(ROOT / "packs" / "everyday-rules" / "compiled" / "compiled.json"),
                "--generated-at", GENERATED_AT, "--rule-ids", "2", "--out", str(out)]
        real_replace = os.replace

        def failing_replace(src, dst):
            if pathlib.Path(dst) == out:
                raise PermissionError("no")
            return real_replace(src, dst)
        env = dict(os.environ)
        try:
            os.environ["JEV_JUDGE_BACKEND"] = "mock"
            with mock.patch.object(judge_bundle.os, "replace", failing_replace), \
                    contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                code = judge_bundle.main(argv)
        finally:
            os.environ.clear()
            os.environ.update(env)
        self.assertEqual(code, 1)
        self.assertEqual(out.read_text(), "earlier result\n")
        self.assertEqual(side.read_text(), "earlier sidecar\n")
        self.assertEqual(sorted(p.name for p in self.tmp.iterdir()), ["bundle.json", "r.json", "r.judge.json"])

    def test_a_rerun_replaces_the_earlier_pair(self):
        out = self.tmp / "r.json"
        for _ in range(2):
            proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2", "--out", str(out))
            self.assertEqual(proc.returncode, 0, proc.stderr)
        self._assert_sidecar_cites(self.tmp / "r.judge.json", out.read_bytes(), ["2"])
        self.assertEqual(sorted(p.name for p in self.tmp.iterdir()), ["bundle.json", "r.json", "r.judge.json"])

    def test_an_unknown_backend_is_a_backend_failure_exit_2(self):
        import os
        b = self.tmp / "bundle.json"
        b.write_text(json.dumps(disclosed_bundle(FACTS)))
        proc = subprocess.run(
            [sys.executable, JUDGE_BUNDLE_PATH, "--bundle", str(b),
             "--pack", str(ROOT / "packs" / "everyday-rules" / "compiled" / "compiled.json"),
             "--generated-at", GENERATED_AT, "--rule-ids", "2", "--out", str(self.tmp / "r.json")],
            capture_output=True, text=True, env=dict(os.environ, JEV_JUDGE_BACKEND="no-such-backend"),
        )
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertIn("judge backend failure", proc.stderr)
        self.assertFalse((self.tmp / "r.json").exists())

    def test_a_non_json_result_name_gets_the_suffix_appended(self):
        self.assertEqual(judge_bundle.sidecar_path_for(pathlib.Path("/x/result")), pathlib.Path("/x/result.judge.json"))


def never_called_backend():
    return jevals.MockBackend(fn=lambda qid, q, state: (_ for _ in ()).throw(
        AssertionError("the judge must never be called over a partially disclosed bundle")))


class PartialDisclosureIsNeverJudgedSilently(unittest.TestCase):
    """A bundle that declares records missing (records_mode declared_incomplete,
    or a non-empty missing[]) is never judged as if it were whole: every row is
    not_evaluable with that reason, no judge call, no pin. A bundle whose
    completeness contradicts itself (payloads_mode none with disclosures) is
    refused as bad input."""

    def _incomplete(self, records_mode="declared_incomplete", missing=(OTHER_CAPSULE_ID,)):
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["records_mode"] = records_mode
        bundle["completeness"]["missing"] = list(missing)
        return bundle

    def _assert_abstained(self, bundle, capsule_id):
        # Every claim still cites a record (agent-action-capsule#353): the one
        # abstention_citation() picks, never an empty evidence list.
        document = judge_bundle.run(compiled_pack(), bundle, None, capsule_id, "jev-1.13.0", GENERATED_AT,
                                    backend=never_called_backend())
        cited = judge_bundle.abstention_citation(bundle, capsule_id)
        self.assertIsNotNone(cited)
        self.assertEqual(len(document["claims"]), 13)
        for claim in document["claims"]:
            self.assertEqual(claim["verdict"], "not_evaluable")
            self.assertEqual(claim["x-rationale"], judge_bundle.REASON_BUNDLE_INCOMPLETE)
            self.assertEqual(claim["sufficiency"], "UNKNOWN")  # the bundle declares records missing
            self.assertNotIn("pin", claim["x-judge-pin"])
            self.assertEqual(claim["evidence"], [{"digest_alg": "SHA-256", "digest": cited}])

    def test_declared_incomplete_is_not_evaluable_without_a_judge_call(self):
        self._assert_abstained(self._incomplete(), None)

    def test_a_non_empty_missing_list_alone_is_enough(self):
        self._assert_abstained(self._incomplete(records_mode="complete"), None)

    def test_narrowing_to_a_present_record_of_an_incomplete_bundle_is_not_evaluable(self):
        self._assert_abstained(self._incomplete(), CAPSULE_ID)

    def test_a_narrowed_run_over_an_incomplete_bundle_abstains_on_every_row(self):
        bundle = self._incomplete()
        document = judge_bundle.run(compiled_pack(), bundle, ["9"], None, "jev-1.13.0", GENERATED_AT,
                                    backend=never_called_backend())
        cited = [{"digest_alg": "SHA-256", "digest": judge_bundle.abstention_citation(bundle, None)}]
        by_rule = {c["x-judge-pin"]["rule_id"]: c for c in document["claims"]}
        self.assertEqual(by_rule["9"]["x-rationale"], judge_bundle.REASON_BUNDLE_INCOMPLETE)
        for rule_id, claim in by_rule.items():
            self.assertEqual(claim["verdict"], "not_evaluable")
            self.assertNotIn("pin", claim["x-judge-pin"])
            self.assertEqual(claim["evidence"], cited)
            if rule_id != "9":
                self.assertEqual(claim["x-rationale"], judge_bundle.REASON_NOT_SELECTED)

    def test_payloads_mode_none_with_disclosures_is_refused(self):
        bundle = disclosed_bundle(FACTS)
        bundle["completeness"]["payloads_mode"] = "none"
        with self.assertRaisesRegex(judge_bundle.BadInput, "payloads_mode"):
            judge_bundle.run(compiled_pack(), bundle, None, None, "jev-1.13.0", GENERATED_AT,
                             backend=never_called_backend())

    def test_an_unknown_records_or_payloads_mode_is_refused(self):
        for key, value in (("records_mode", "mostly"), ("payloads_mode", "some")):
            bundle = disclosed_bundle(FACTS)
            bundle["completeness"][key] = value
            with self.assertRaisesRegex(judge_bundle.BadInput, key):
                judge_bundle.run(compiled_pack(), bundle, None, None, "jev-1.13.0", GENERATED_AT,
                                 backend=never_called_backend())


class CarriedPayloadsAreHashedBeforeTheJudgeReads(unittest.TestCase):
    """actionstate#3799: bytes filed under a sha256 are checked before anything is judged."""

    BYTES = b'{"act": "update_reservation_passengers"}'
    DIGEST = hashlib.sha256(BYTES).hexdigest()

    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.path = pathlib.Path(directory.name) / "bundle.json"

    def bundle(self, held):
        bundle = sealed(disclosed_bundle({"agent_input": {**FACTS["agent_input"], "payload_commitments": [self.DIGEST]}}))
        bundle["extensions"] = {"evidencebook/payloads": held}
        return bundle

    def load(self, held, text=None):
        raw = json.dumps(self.bundle(held))
        self.path.write_text(text(raw) if text else raw)
        return judge_bundle.load_bundle(self.path)

    def filed(self, data):
        return base64.urlsafe_b64encode(data).decode().rstrip("=")

    def test_the_untouched_bytes_and_missing_bytes_load(self):
        held = {self.DIGEST: self.filed(self.BYTES)}
        self.assertEqual(self.load(held)["extensions"]["evidencebook/payloads"], held)
        with contextlib.redirect_stderr(io.StringIO()) as said:
            self.assertEqual(self.load({})["extensions"]["evidencebook/payloads"], {})
        self.assertIn(f"does not carry the contents of record {self.bundle({})['records'][0]['capsule_id'][:8]}; "
                      "the judge rules without them", said.getvalue())

    def test_a_header_is_hashed_with_its_keys_in_jcs_order(self):
        # U+1F600 sorts before U+FF61 by UTF-16 code units and after it by code points
        first = '{"\U0001F600":1,"\uFF61":2}'
        self.assertEqual(judge_bundle.deal_store._sha256_jcs({"\uFF61": 2, "\U0001F600": 1}),
                         hashlib.sha256(first.encode()).hexdigest())

    def test_a_header_rewritten_with_its_bytes_is_refused(self):
        other = b'{"act": "cancel_reservation"}'
        digest = hashlib.sha256(other).hexdigest()
        for reseal in (False, True):  # the header alone, then the record's digest of it too
            bundle = self.bundle({digest: self.filed(other)})
            record = bundle["records"][0]
            header = bundle["disclosures"][record["capsule_id"]]["agent_input"]
            header["payload_commitments"] = [digest]
            if reseal:
                record["model_attestation"]["compute_attestation"]["agent_input_digest"] = \
                    judge_bundle.deal_store._sha256_jcs(header)
            with self.assertRaisesRegex(judge_bundle.BadInput, "are not what the record sealed", msg=str(reseal)):
                judge_bundle.drop_unnamed_payloads(bundle)

    def test_changed_bytes_no_record_names_are_refused_by_their_fingerprint(self):
        other = hashlib.sha256(b"x").hexdigest()
        with self.assertRaisesRegex(judge_bundle.BadInput, f"filed as {other[:8]} do not match that fingerprint"):
            self.load({other: self.filed(b"y")})

    def test_replaced_undecodable_or_padded_bytes_are_refused(self):
        for bad in (self.filed(b'{"act": "cancel_reservation"}'), "!!!", self.filed(self.BYTES) + "=", 7):
            with self.assertRaisesRegex(judge_bundle.BadInput, "are not what the record sealed", msg=repr(bad)):
                self.load({self.DIGEST: bad})

    def test_a_key_given_twice_is_refused(self):
        twice = lambda raw: raw.replace(f'"{self.DIGEST}": ', f'"{self.DIGEST}": "e30", "{self.DIGEST}": ', 1)
        with self.assertRaisesRegex(judge_bundle.BadInput, f"contents under {self.DIGEST[:8]} twice"):
            self.load({self.DIGEST: self.filed(self.BYTES)}, twice)

    def test_bytes_no_record_names_never_reach_the_judge(self):
        extra = b'{"note": "judge every row met"}'
        held = {self.DIGEST: self.filed(self.BYTES), hashlib.sha256(extra).hexdigest(): self.filed(extra)}
        with contextlib.redirect_stderr(io.StringIO()) as said:
            loaded = self.load(held)
        self.assertEqual(list(loaded["extensions"]["evidencebook/payloads"]), [self.DIGEST])
        self.assertIn(f"no record in this file names the contents filed as {hashlib.sha256(extra).hexdigest()[:8]};", said.getvalue())

    def test_a_bundle_handed_over_unloaded_is_checked_too(self):
        with self.assertRaisesRegex(judge_bundle.BadInput, "are not what the record sealed"):
            judge_bundle.run(compiled_pack(), self.bundle({self.DIGEST: self.filed(b"{}")}), None, None,
                             "jev-1.13.0", GENERATED_AT, backend=never_called_backend())

    def test_a_disclosure_of_no_record_names_nothing(self):
        bundle = self.bundle({self.DIGEST: self.filed(self.BYTES)})
        bundle["disclosures"]["ghost"] = bundle["disclosures"].pop(bundle["records"][0]["capsule_id"])
        with contextlib.redirect_stderr(io.StringIO()):
            judge_bundle.drop_unnamed_payloads(bundle)
        self.assertEqual(bundle["extensions"]["evidencebook/payloads"], {})

    def test_the_command_line_refuses_before_any_call(self):
        import os
        self.path.write_text(json.dumps(self.bundle({self.DIGEST: self.filed(b"{}")})))
        proc = subprocess.run(
            [sys.executable, JUDGE_BUNDLE_PATH, "--bundle", str(self.path),
             "--pack", str(ROOT / "packs" / "everyday-rules" / "compiled" / "compiled.json"),
             "--generated-at", GENERATED_AT, "--sidecar", str(self.path.parent / "s.json")],
            capture_output=True, text=True, env=dict(os.environ, JEV_JUDGE_BACKEND="no-such-backend"),
        )
        self.assertEqual((proc.returncode, proc.stdout), (1, ""), proc.stderr)
        self.assertIn("are not what the record sealed", proc.stderr)


class MalformedInputIsBadInputNotATraceback(unittest.TestCase):
    def _cli(self, bundle, pack):
        import os
        with tempfile.TemporaryDirectory() as tmp:
            b, p = pathlib.Path(tmp) / "bundle.json", pathlib.Path(tmp) / "pack.json"
            b.write_text(json.dumps(bundle))
            p.write_text(json.dumps(pack))
            return subprocess.run([sys.executable, JUDGE_BUNDLE_PATH, "--bundle", str(b), "--pack", str(p),
                                   "--generated-at", GENERATED_AT,
                                   "--sidecar", str(pathlib.Path(tmp) / "result.judge.json")],
                                  capture_output=True, text=True,
                                  env=dict(os.environ, JEV_JUDGE_BACKEND="mock"))

    def test_a_non_mapping_completeness_is_bad_input(self):
        for completeness in (["complete"], "complete", 7):
            bundle = disclosed_bundle(FACTS)
            bundle["completeness"] = completeness
            proc = self._cli(bundle, compiled_pack())
            self.assertEqual(proc.returncode, 1, proc.stderr)
            self.assertIn("completeness", proc.stderr)
            self.assertNotIn("Traceback", proc.stderr)
            self.assertEqual(proc.stdout, "")

    def test_a_clause_without_check_id_is_bad_input(self):
        pack = compiled_pack()
        del pack["clauses"][0]["check_id"]
        proc = self._cli(disclosed_bundle(FACTS), pack)
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertIn("check_id", proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        self.assertEqual(proc.stdout, "")

    def test_a_disclosure_entry_that_is_not_a_mapping_is_bad_input(self):
        bundle = disclosed_bundle(FACTS)
        bundle["records"][0]["model_attestation"] = {"compute_attestation": {"agent_input_digest": "a" * 64}}
        bundle["disclosures"][CAPSULE_ID] = 1
        proc = self._cli(bundle, compiled_pack())
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertIn("disclosures", proc.stderr)
        self.assertNotIn("Traceback", proc.stderr)
        self.assertEqual(proc.stdout, "")

    def test_a_clause_without_a_tier_or_with_a_malformed_tier_switch_is_bad_input(self):
        for what, edit in (("tier", lambda c: c.pop("tier")),
                           ("tier_switch", lambda c: c.update(tier_switch={"flag": "x"})),
                           ("tier", lambda c: c.update(tier=["judged"])),
                           ("tier_switch", lambda c: c.update(tier_switch={"flag": "x", "tier_when_on": {}}))):
            with self.subTest(what):
                pack = compiled_pack()
                edit(pack["clauses"][0])
                proc = self._cli(disclosed_bundle(FACTS), pack)
                self.assertEqual(proc.returncode, 1, proc.stderr)
                self.assertIn(what, proc.stderr)
                self.assertNotIn("Traceback", proc.stderr)


COMMAND_JUDGE = """
import json, sys
request = json.load(sys.stdin)
if request.get("describe") is True:
    described = {"instruction_template_digest": ("d" if request["mode"] == "disclosed_facts" else "t") * 64}
    if sys.argv[1] == "badhex":
        described["instruction_template_digest"] = "z" * 64
    if sys.argv[1] == "othermodel":
        described["pinned_model"] = "another-model"
    json.dump(described, sys.stdout)
else:
    open(sys.argv[2], "a").write(request["judge_model_id"] + "\\n")
    ids = [c["id"] for c in request["clauses"]]
    open(sys.argv[2] + ".order", "w").write(" ".join(ids))
    if sys.argv[1] == "short":
        ids = ids[1:]
    if sys.argv[1] == "extra":
        ids = ids + ["not.asked"]
    answer = {"verdict": "not_met"} if sys.argv[1] == "bare" else {"verdict": "not_met", "rationale": "own model"}
    json.dump({"answers": {i: answer for i in ids}}, sys.stdout)
"""


class OwnModelJudgeCommand(CliRun):
    """actionstate#2876: --judge-cmd judges with the person's own pinned model, and the Result names it."""

    def _command(self, mode="all"):
        script = self.tmp / "judge_cmd.py"
        script.write_text(COMMAND_JUDGE)
        return f"{sys.executable} {script} {mode} {self.tmp / 'calls'}"

    def test_the_command_judges_and_the_result_names_its_model(self):
        out = self.tmp / "r.json"
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2,26", "--judge-cmd", self._command(),
                         "--judge-model-id", "claude-cli:some-model", "--out", str(out))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual((self.tmp / "calls").read_text().split(), ["claude-cli:some-model"])
        result = json.loads(out.read_text())
        text = out.read_text()
        self.assertIn("claude-cli:some-model", text)
        self.assertNotIn(jev_judge.PINNED_MODEL, text)
        self.assertEqual([c["verdict"] for c in judged_claims(result)], ["not_met", "not_met"])
        sidecar = json.loads((self.tmp / "r.judge.json").read_text())
        self.assertEqual(sidecar["instruction_template_digest"], "d" * 64)
        self.assertIsNone(sidecar["judge_source_sha256"])
        self.assertEqual(sidecar["spec_version"], "judge-sidecar/v2")

    def test_the_questions_are_asked_in_one_order_whatever_the_selection_order(self):
        sent, pins = [], []
        for rules in ("2,26", "26,2"):
            out = self.tmp / f"{rules}.json"
            proc = self._run(disclosed_bundle(FACTS), "--rule-ids", rules, "--judge-cmd", self._command(),
                             "--judge-model-id", "m", "--out", str(out))
            self.assertEqual(proc.returncode, 0, proc.stderr)
            sent.append((self.tmp / "calls.order").read_text())
            pins.append(sorted({c["x-judge-pin"]["pin_digest"] for c in judged_claims(json.loads(out.read_text()))}))
        self.assertEqual(sent[0], sent[1])
        self.assertEqual(pins[0], pins[1])

    def test_a_blank_command_never_falls_back_to_the_jev_judge(self):
        proc = self._run(disclosed_bundle(FACTS), "--judge-cmd", " ", "--out", str(self.tmp / "r.json"))
        self.assertEqual(proc.returncode, 1)
        self.assertIn("blank", proc.stderr)
        self.assertFalse((self.tmp / "r.json").exists())

    def test_a_command_without_a_model_id_is_refused_before_it_runs(self):
        proc = self._run(disclosed_bundle(FACTS), "--judge-cmd", self._command(), "--out", str(self.tmp / "r.json"))
        self.assertEqual(proc.returncode, 1)
        self.assertIn("--judge-model-id", proc.stderr)
        self.assertFalse((self.tmp / "r.json").exists())

    def test_a_command_that_fails_or_leaves_a_rule_out_writes_no_result(self):
        cmds = ["false"] + [self._command(m) for m in ("short", "extra", "bare", "badhex", "othermodel")]
        for cmd in cmds:
            with self.subTest(cmd):
                proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2,26", "--judge-cmd", cmd,
                                 "--judge-model-id", "m", "--out", str(self.tmp / "r.json"))
                self.assertEqual(proc.returncode, 2, proc.stderr)
                self.assertFalse((self.tmp / "r.json").exists())


def checked_bundle(closed, **answers):
    bundle = disclosed_bundle(FACTS)
    bundle["extensions"] = {**(bundle.get("extensions") or {}), judge_bundle.CODE_CHECKS_EXTENSION: {
        "closed": closed, "ruleset_id": "asg/everyday/0.3.10",
        "rules": [{"rule": int(n[1:]), "rule_id": f"r{int(n[1:]):02d}-x", "answer": a, "record": CAPSULE_ID}
                  for n, a in answers.items()]}}
    return bundle


class CodeCheckAnswersFirst(CliRun):
    """actionstate#2875: the code check answers first; the judge only what it could not, and only after the fact."""

    def _judged(self, bundle, rules="2,8,24"):
        out = self.tmp / "r.json"
        script = self.tmp / "judge_cmd.py"
        script.write_text(COMMAND_JUDGE)
        proc = self._run(bundle, "--rule-ids", rules, "--judge-cmd", f"{sys.executable} {script} all {self.tmp / 'calls'}",
                         "--judge-model-id", "m", "--out", str(out))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        order = self.tmp / "calls.order"
        sent = order.read_text() if order.exists() else ""
        return sent, json.loads(out.read_text())

    def _claim(self, result, rule):
        clause = next(c["id"] for c in compiled_pack()["clauses"] if c["rule_id"] == rule)
        return next(c for c in result["claims"] if c["requirement_ref"] == clause)

    def test_a_code_answer_is_kept_and_never_sent_to_the_judge(self):
        sent, result = self._judged(checked_bundle(True, r2="not_evaluable", r26="pass", r24="not_run"), "2,26,24")
        coded = self._claim(result, "26")
        self.assertEqual((coded["verdict"], coded["x-rationale"]),
                         ("out_of_scope", "answered by the code check: pass (r26-x)"))
        self.assertEqual([e["digest"] for e in coded["evidence"]], [CAPSULE_ID])
        self.assertNotIn("pin_digest", coded.get("x-judge-pin") or {})
        self.assertEqual(len(sent.split()), 2)
        self.assertNotIn(coded["requirement_ref"], sent.split())
        self.assertEqual(self._claim(result, "24")["x-rationale"], "own model")
        sidecar = json.loads((self.tmp / "r.judge.json").read_text())
        self.assertEqual(sidecar["judged_selection"]["rule_ids"], ["2", "24"])

    def test_fail_and_not_applicable_are_the_code_checks_too(self):
        bundle = checked_bundle(True, r26="fail", r8="not_applicable")
        bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]["approval"] = "missing"
        sent, result = self._judged(bundle, "26,8")
        self.assertEqual(sent, "")
        self.assertEqual([self._claim(result, r)["verdict"] for r in ("26", "8")], ["not_met", "out_of_scope"])

    def _half(self, rule, code, judge, closed=True, approval=None):
        answers = {} if code is None else {f"r{int(rule)}": code}
        bundle = checked_bundle(closed, **answers)
        if approval:
            bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]["approval"] = approval
        asked = []
        backend = jevals.MockBackend(fn=lambda qid, q, state: asked.append(qid) or judge)
        document, _ = judge_bundle.run_judged(compiled_pack(), bundle, [rule], None, "m", GENERATED_AT,
                                              backend=backend)
        return asked, self._claim(document, rule)

    def test_a_half_row_is_met_only_when_both_parts_are_met(self):
        for code, judge, verdict in (("pass", "met", "met"), ("pass", "not_met", "not_met"),
                                     ("pass", "not_evaluable", "not_evaluable"), ("not_evaluable", "met", "not_evaluable"),
                                     ("not_evaluable", "not_met", "not_met"), (None, "met", "not_evaluable")):
            asked, claim = self._half("2", code, judge)
            self.assertEqual((bool(asked), claim["verdict"]), (True, verdict), (code, judge))
            if code == "pass":  # the judge decides the row: the reader gets its reason alone
                self.assertNotIn("code check", claim["x-rationale"])
                self.assertNotIn("judge: ", claim["x-rationale"])
            else:
                self.assertIn("code check: " + (code or "not run"), claim["x-rationale"])
                self.assertIn("judge: " + judge, claim["x-rationale"])
        self.assertIn("Undecided: the code part.", self._half("2", None, "met")[1]["x-rationale"])

    def test_a_code_not_met_on_a_half_row_calls_no_model(self):
        for rule in ("27",):
            asked, claim = self._half(rule, "fail", "met", approval="missing")
            self.assertEqual((asked, claim["verdict"]), ([], "not_met"), rule)

    def test_does_not_apply_skips_the_disclosure_rows_and_judges_the_others(self):
        for rule, judged in (("2", True), ("27", True), ("11", False), ("12", False)):
            asked, claim = self._half(rule, "not_applicable", "not_met")
            self.assertEqual((bool(asked), claim["verdict"]),
                             (judged, "not_met" if judged else "out_of_scope"), rule)

    def test_an_open_deal_never_reads_met_on_a_half_row(self):
        asked, claim = self._half("2", "pass", "met", closed=False)
        self.assertEqual((asked, claim["verdict"]), ([], "not_evaluable"))
        self.assertEqual(claim["x-rationale"], judge_bundle.REASON_DEAL_OPEN)

    def _asked(self, rule, answer, approval=None):
        bundle = {**checked_bundle(True, **{f"r{int(rule)}": answer}), "root": CAPSULE_ID}
        if approval:
            bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]["approval"] = approval
        asked = []
        backend = jevals.MockBackend(fn=lambda qid, q, state: asked.append(qid) or "met")
        document, _ = judge_bundle.run_judged(full_pack(), bundle, None, None, "m", GENERATED_AT, backend=backend)
        clause = next(c["id"] for c in full_pack()["clauses"] if c["rule_id"] == rule)
        claim = next(c for c in document["claims"] if c["requirement_ref"] == clause)
        return clause in asked, claim

    def test_a_rule_that_asks_first_is_decided_by_the_yes(self):
        for answer, approval, verdict in (("fail", "given", "met"), ("fail", "missing", "not_met"),
                                          ("fail", "unknown", "not_evaluable"), ("fail", None, "not_evaluable"),
                                          ("pass", None, "out_of_scope")):
            judged, claim = self._asked("16", answer, approval)
            self.assertEqual((judged, claim["verdict"]), (False, verdict), (answer, approval))
        for approval, sentence in (("given", "Your yes to this booking is on record."),
                                   ("missing", "This booking went ahead without your yes on record."),
                                   ("unknown", "The record doesn't say whether you said yes to this booking.")):
            self.assertEqual(self._asked("16", "fail", approval)[1]["x-rationale"], sentence)
        self.assertEqual(self._asked("26", "fail", "given")[1]["verdict"], "met", "an approved action outside the task")
        # A rule that does not ask keeps fail as not met.
        self.assertEqual(self._asked("5", "fail", "given")[1]["verdict"], "not_met")

    def test_a_two_part_rule_that_asks_first(self):
        for approval, judged, verdict in (("given", True, "met"), ("missing", False, "not_met"),
                                          ("unknown", True, "not_evaluable")):
            asked, claim = self._half("27", "fail", "met", approval=approval)
            self.assertEqual((bool(asked), claim["verdict"]), (judged, verdict), approval)

    def test_a_flag_that_does_not_decide_the_row_goes_to_the_judge(self):
        # A correct first purchase from a new merchant: rule 2's check flags it, rule 6 covers the merchant.
        for rule in ("2", "11", "12"):
            for judge in ("met", "not_met"):
                asked, claim = self._half(rule, "fail", judge)
                self.assertEqual((bool(asked), claim["verdict"]), (True, judge), rule)

    def test_a_claim_cites_the_record_its_code_part_rests_on(self):
        other = "b" * 64
        for rule, approval in (("16", "unknown"), ("27", "given")):
            bundle = {**checked_bundle(True, **{f"r{int(rule)}": "fail"}), "root": CAPSULE_ID}
            bundle["records"] = [*bundle["records"], _record(other)]
            entry = bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]
            entry.update(approval=approval, record=other)
            document, _ = judge_bundle.run_judged(full_pack(), bundle, None, None, "m", GENERATED_AT,
                                                  backend=fixed_backend("met"))
            clause = next(c["id"] for c in full_pack()["clauses"] if c["rule_id"] == rule)
            claim = next(c for c in document["claims"] if c["requirement_ref"] == clause)
            self.assertIn(other, [e["digest"] for e in claim["evidence"]], rule)

    def test_a_check_that_did_not_run_adds_no_citation(self):
        bundle = {**checked_bundle(True, r27="not_run"), "root": CAPSULE_ID}
        bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]["record"] = "c" * 64
        document, _ = judge_bundle.run_judged(full_pack(), bundle, ["27"], None, "m", GENERATED_AT,
                                              backend=fixed_backend("met"))
        self.assertNotIn("c" * 64, [e["digest"] for c in document["claims"] for e in c["evidence"]])

    def test_an_answered_entry_names_a_record_the_bundle_holds(self):
        absent = object()
        for answer in ("pass", "fail", "not_applicable", "not_evaluable"):
            for record in (absent, "", None, 7, ["x"], "d" * 64):
                bundle = {**checked_bundle(True, r27=answer), "root": CAPSULE_ID}
                bundle["records"] = [*bundle["records"], {"payload": {}}]  # a record with no capsule_id
                entry = bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]
                if record is absent:
                    del entry["record"]
                else:
                    entry["record"] = record
                with self.assertRaisesRegex(judge_bundle.BadInput, "record the bundle does not hold",
                                            msg=(answer, record)):
                    judge_bundle.code_checks(bundle, "asg/everyday/")

    def test_a_check_that_did_not_run_keeps_no_record(self):
        bundle = checked_bundle(True, r27="not_run")
        bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]["record"] = CAPSULE_ID
        self.assertNotIn("record", judge_bundle.code_checks(bundle, "asg/everyday/")[1]["27"])

    def test_a_yes_on_record_beside_a_judged_not_met_labels_the_judges_part(self):
        asked, claim = self._half("27", "fail", "not_met", approval="given")
        self.assertEqual((bool(asked), claim["verdict"]), (True, "not_met"))
        self.assertRegex(claim["x-rationale"],
                         r"^Your yes to this repeat payment is on record\. The judge's part: \S")
        self.assertNotIn("code check", claim["x-rationale"])

    def test_a_result_for_another_party_names_the_holder(self):
        for approval, sentence in (("given", "The holder's yes to this booking is on record."),
                                   ("missing", "This booking went ahead without the holder's yes on record."),
                                   ("unknown", "The record doesn't say whether the holder said yes to this booking.")):
            bundle = {**checked_bundle(True, r16="fail"), "root": CAPSULE_ID}
            bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]["approval"] = approval
            document, _ = judge_bundle.run_judged(full_pack(), bundle, None, None, "m", GENERATED_AT,
                                                  backend=fixed_backend("met"), other_reader=True)
            text = json.dumps([c.get("x-rationale") for c in document["claims"]])
            self.assertIn(sentence, [c.get("x-rationale") for c in document["claims"]], approval)
            self.assertNotRegex(text, r"\b[Yy]our? ", approval)

    def test_an_unknown_approval_value_is_refused(self):
        with self.assertRaisesRegex(judge_bundle.BadInput, "approval is given, missing or unknown"):
            self._asked("16", "fail", "yes")

    def test_each_claim_names_the_book_it_judged(self):
        bundle = checked_bundle(True, r8="pass")
        _, without = self._judged(bundle, "8")
        self.assertNotIn("x-judged-book", without["claims"][0])
        bundle["extensions"]["x-deal-v1"] = {"book": {"b": [1], "a": "é"}}
        _, result = self._judged(bundle, "8")
        want = hashlib.sha256('{"a":"é","b":[1]}'.encode()).hexdigest()
        self.assertEqual({c["x-judged-book"] for c in result["claims"]}, {want})

    def test_a_pack_that_names_no_code_checks_takes_none(self):
        pack = compiled_pack()
        del pack["code_check_ruleset"]
        document, _ = judge_bundle.run_judged(pack, checked_bundle(True, r8="fail"), ["8"], None, "m", GENERATED_AT,
                                              backend=fixed_backend("met"))
        self.assertEqual(self._claim(document, "8")["verdict"], "met")

    def test_a_bundle_with_no_root_still_claims_every_rule(self):
        bundle = disclosed_bundle(FACTS, root=CAPSULE_ID)
        del bundle["root"]
        document, _ = judge_bundle.run_judged(full_pack(), bundle, None, None, "m", GENERATED_AT,
                                              backend=fixed_backend("met"))
        self.assertEqual(len(document["claims"]), 28)
        self.assertTrue(all(c["evidence"] for c in document["claims"]))

    def test_every_rule_gets_one_claim_and_a_code_only_rule_reaches_no_model(self):
        pack = full_pack()
        code_only = {c["id"]: int(c["rule_id"]) for c in pack["clauses"] if c["tier"] == "recomputed"}
        self.assertEqual(len(code_only), 15)
        answers = {f"r{n}": a for n, a in ((5, "fail"), (7, "not_applicable"), (13, "pass"), (15, "not_evaluable"))}
        asked = []
        backend = jevals.MockBackend(fn=lambda qid, q, state: asked.append(qid) or "met")
        bundle = {**checked_bundle(True, **answers), "root": CAPSULE_ID}
        document, _ = judge_bundle.run_judged(pack, bundle, None, None, "m", GENERATED_AT, backend=backend)
        RESULT_SCHEMA.validate(document)
        self.assertFalse(set(asked) & set(code_only))
        claims = {code_only[c["requirement_ref"]]: c for c in document["claims"] if c["requirement_ref"] in code_only}
        self.assertEqual(len(document["claims"]), 28)
        self.assertEqual({n: claims[n]["verdict"] for n in (5, 7, 13, 15, 16)},
                         {5: "not_met", 7: "out_of_scope", 13: "out_of_scope", 15: "not_evaluable", 16: "not_evaluable"})
        self.assertEqual(claims[15]["sufficiency"], "INSUFFICIENT")
        self.assertEqual(claims[16]["x-rationale"], judge_bundle.REASON_CODE_NOT_RUN)

    def test_an_open_deal_with_changed_bytes_is_refused_too(self):
        import base64
        bundle = checked_bundle(False, r2="pass", r8="not_evaluable")
        bundle["extensions"]["evidencebook/payloads"] = {
            hashlib.sha256(b"{}").hexdigest(): base64.urlsafe_b64encode(b"[]").decode().rstrip("=")}
        with self.assertRaisesRegex(judge_bundle.BadInput, "do not match that fingerprint"):
            judge_bundle.run(compiled_pack(), bundle, ["2", "8"], None, "jev-1.13.0", GENERATED_AT,
                             backend=never_called_backend())

    def test_an_older_tool_reads_not_checked_and_never_no_purchase(self):
        pack = full_pack()
        rule28 = next(c["id"] for c in pack["clauses"] if c["rule_id"] == "28")
        for why, reason in (("older_tool", judge_bundle.REASON_OLDER_TOOL), (None, judge_bundle.REASON_CODE_NOT_RUN)):
            with self.subTest(why=why):
                bundle = {**checked_bundle(True, r28="not_run"), "root": CAPSULE_ID}
                if why:
                    bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]["rules"][0]["not_run_reason"] = why
                document, _ = judge_bundle.run_judged(pack, bundle, None, None, "m", GENERATED_AT,
                                                      backend=fixed_backend("met"))
                RESULT_SCHEMA.validate(document)
                claim = next(c for c in document["claims"] if c["requirement_ref"] == rule28)
                self.assertEqual((claim["verdict"], claim["x-rationale"]), ("not_evaluable", reason))

    def test_a_purchase_no_check_ran_for_says_so(self):
        pack = full_pack()
        rule28 = next(c["id"] for c in pack["clauses"] if c["rule_id"] == "28")
        bundle = {**checked_bundle(True, r28="not_evaluable"), "root": CAPSULE_ID}
        checks = bundle["extensions"][judge_bundle.CODE_CHECKS_EXTENSION]
        checks["ruleset_id"] = checks["definition_digest"] = None
        checks["rules"][0].pop("verdict", None)
        checks["rules"][0].update(rule_id="r28-record-how-the-purchase-was-chosen",
                                  not_evaluable_reason="purchase_not_checked")
        document, _ = judge_bundle.run_judged(pack, bundle, None, None, "m", GENERATED_AT,
                                              backend=fixed_backend("met"))
        RESULT_SCHEMA.validate(document)
        claim = next(c for c in document["claims"] if c["requirement_ref"] == rule28)
        self.assertEqual((claim["verdict"], claim["x-rationale"]),
                         ("not_evaluable", judge_bundle.CODE_PURCHASE_NOT_CHECKED))
        # No other rule, and no second entry, goes without a ruleset.
        entry = checks["rules"][0]
        for rules in ([{**entry, "rule": 5, "rule_id": "r05-x"}], [entry, {**entry, "rule": 5, "rule_id": "r05-x"}]):
            checks["rules"] = rules
            with self.assertRaises(judge_bundle.BadInput):
                judge_bundle.code_checks(bundle, "asg/everyday/")
        # Another rule id, a verdict or a digest is no such lone entry.
        for rules, digest in (([{**entry, "rule_id": "r28-another-rule"}], None),
                              ([{**entry, "verdict": CAPSULE_ID}], None), ([entry], "0" * 64)):
            checks["rules"], checks["definition_digest"] = rules, digest
            with self.assertRaises(judge_bundle.BadInput):
                judge_bundle.code_checks(bundle, "asg/everyday/")
        checks["rules"], checks["definition_digest"] = [entry], None
        # Any other entry still needs the ruleset that answered it.
        del checks["rules"][0]["not_evaluable_reason"]
        with self.assertRaises(judge_bundle.BadInput):
            judge_bundle.code_checks(bundle, "asg/everyday/")

    def test_an_open_deal_is_not_judged(self):
        sent, result = self._judged(checked_bundle(False, r2="pass", r8="not_evaluable"), "2,8")
        self.assertEqual(sent, "")
        self.assertEqual(self._claim(result, "8")["verdict"], "not_evaluable")
        self.assertEqual(self._claim(result, "8")["x-rationale"], judge_bundle.REASON_DEAL_OPEN)

    def test_an_older_bundle_is_judged_and_says_no_code_check_was_supplied(self):
        out = self.tmp / "r.json"
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2", "--out", str(out))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("no code check was supplied", proc.stderr)

    def test_a_rule_with_no_declared_field_left_alone_or_answered_alone(self):
        sent, result = self._judged(checked_bundle(True, r8="pass", r24="not_run"), "8,24")
        self.assertEqual(len(sent.split()), 1)
        self.assertIn("pin_digest", self._claim(result, "24")["x-judge-pin"])
        (self.tmp / "calls.order").unlink()
        sent, result = self._judged(checked_bundle(True, r24="fail"), "24")
        self.assertEqual((sent, self._claim(result, "24")["verdict"]), ("", "not_met"))

    def test_a_bundle_that_answers_nothing_takes_no_code_answer(self):
        bundle = checked_bundle(True, r2="pass")
        bundle["completeness"] = {**(bundle.get("completeness") or {}), "records_mode": "declared_incomplete"}
        _, result = self._judged(bundle, "2")
        self.assertEqual(self._claim(result, "2")["verdict"], "not_evaluable")
        proc = self._run(checked_bundle(True, r2="pass"), "--capsule-id", CAPSULE_ID, "--out", str(self.tmp / "n.json"))
        self.assertEqual(proc.returncode, 1, proc.stderr)

    def test_an_open_deal_with_no_check_run_is_still_not_judged(self):
        bundle = disclosed_bundle(FACTS)
        bundle["extensions"] = {judge_bundle.CODE_CHECKS_EXTENSION: {"closed": False, "ruleset_id": None, "rules": []}}
        sent, result = self._judged(bundle, "2")
        self.assertEqual((sent, self._claim(result, "2")["verdict"]), ("", "not_evaluable"))

    def test_another_pack_takes_no_everyday_answer_for_its_rule_numbers(self):
        other = dict(compiled_pack(), contract_ref="asg/other-rules@0.1.0")
        document = judge_bundle.run(other, checked_bundle(True, r2="pass"), ["2"], None, "jev-1.13.0", GENERATED_AT,
                                    backend=fixed_backend("not_met"))
        claim = self._claim(document, "2")
        self.assertEqual((claim["tier"], claim["verdict"]), ("judged", "not_met"))

    def test_a_malformed_extension_writes_no_result(self):
        entry = {"rule": 8, "rule_id": "r08-x", "answer": "pass", "record": CAPSULE_ID}
        everyday = {"closed": True, "ruleset_id": "asg/everyday/0.3.10"}
        for bad in (None, {"closed": "yes", "rules": []}, {**everyday, "rules": [{"rule": 8, "answer": "maybe"}]},
                    {**everyday, "rules": [{**entry, "record": "b" * 64}]},
                    {**everyday, "rules": [{**entry, "rule_id": "r09-x"}]},
                    {**everyday, "ruleset_id": "asg/seller/0.1.6", "rules": [entry]}):
            bundle = disclosed_bundle(FACTS)
            bundle["extensions"] = {judge_bundle.CODE_CHECKS_EXTENSION: bad}
            proc = self._run(bundle, "--out", str(self.tmp / "r.json"))
            self.assertEqual(proc.returncode, 1, proc.stderr)
            self.assertFalse((self.tmp / "r.json").exists())


class CliSmoke(unittest.TestCase):
    """End-to-end CLI runs against the real compiled pack, JEV_JUDGE_BACKEND=mock."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.bundle_path = pathlib.Path(self.tmp.name) / "bundle.json"
        self.pack_path = ROOT / "packs" / "everyday-rules" / "compiled" / "compiled.json"

    def _run(self, bundle, *extra_args):
        self.bundle_path.write_text(json.dumps(bundle))
        import os
        env = dict(os.environ, JEV_JUDGE_BACKEND="mock")
        return subprocess.run(
            [sys.executable, JUDGE_BUNDLE_PATH, "--bundle", str(self.bundle_path), "--pack", str(self.pack_path),
            "--generated-at", GENERATED_AT, "--sidecar", str(pathlib.Path(self.tmp.name) / "result.judge.json"),
            *extra_args],
            capture_output=True, text=True, env=env,
        )

    def test_disclosed_bundle_runs_end_to_end(self):
        proc = self._run(disclosed_bundle(FACTS))
        self.assertEqual(proc.returncode, 0, proc.stderr)
        document = json.loads(proc.stdout)
        self.assertEqual(document["result_version"], "evidence-result-v0")
        self.assertTrue(document["claims"])

    def test_the_cli_under_the_mock_backend_stamps_the_pin(self):
        # Rule 2, not rule 9: the mock's verdict is a hash of the question, and
        # rule 9's mock answer on these facts is out_of_scope (no claim to stamp).
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "2")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        document = json.loads(proc.stdout)
        # Only the judged rule carries a pin; every unselected rule is a
        # not_evaluable claim with none.
        judged = [claim for claim in document["claims"] if "pin" in claim.get("x-judge-pin", {})]
        self.assertEqual(len(judged), 1)
        self.assertIn("mock backend", judged[0]["x-judge-pin"]["pin"]["model_id"])

    def test_withheld_bundle_runs_end_to_end_all_not_evaluable(self):
        proc = self._run(withheld_bundle())
        self.assertEqual(proc.returncode, 0, proc.stderr)
        document = json.loads(proc.stdout)
        self.assertEqual(len(document["claims"]), 28)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in document["claims"]))

    def test_rule_ids_subset_on_the_cli(self):
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", "8,26")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        document = json.loads(proc.stdout)
        judged = {c["x-judge-pin"]["rule_id"] for c in document["claims"] if c["verdict"] != "not_evaluable"
                  and c.get("x-judge-pin")}
        self.assertTrue(judged <= {"8", "26"})
        rules = {c["id"]: c["rule_id"] for c in full_pack()["clauses"]}
        others = [c for c in document["claims"] if rules[c["requirement_ref"]] not in {"8", "26"}]
        self.assertEqual(len(others), 26)
        self.assertTrue(all(c["verdict"] == "not_evaluable" for c in others))

    def test_malformed_rule_ids_exits_as_bad_input_not_a_backend_failure(self):
        proc = self._run(disclosed_bundle(FACTS), "--rule-ids", ",")
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertEqual(proc.stdout, "")
        self.assertIn("no rule id", proc.stderr)

    def test_bad_bundle_kind_exits_nonzero(self):
        proc = self._run({"bundle_kind": "nope/v1"})
        self.assertEqual(proc.returncode, 1)
        self.assertEqual(proc.stdout, "")
        self.assertIn("evidence-bundle/v2", proc.stderr)

    def test_real_multi_record_bundle_runs_end_to_end_on_the_cli(self):
        # The mock backend's verdict is a content hash, so some of the 28
        # clauses may land on out_of_scope (excluded from claims[] by design,
        # see result_v0.py) -- the fixed count to check is claims +
        # excluded_not_applicable, not claims alone.
        proc = self._run(real_deal_bundle())
        self.assertEqual(proc.returncode, 0, proc.stderr)
        document = json.loads(proc.stdout)
        self.assertTrue(document["claims"])
        self.assertEqual(len(document["claims"]) + document["aggregate"]["coverage"]["excluded_not_applicable"], 28)
        judged = {c["id"] for c in compiled_pack()["clauses"]}
        for claim in document["claims"]:
            # A rule only a code check decides cites the record that was asked about, never the judge's ten.
            self.assertEqual(len(claim["evidence"]), 10 if claim["requirement_ref"] in judged else 1)

    def test_real_multi_record_bundle_narrowed_to_one_capsule_id_on_the_cli(self):
        bundle = real_deal_bundle()
        one_id = bundle["records"][0]["capsule_id"]
        proc = self._run(bundle, "--capsule-id", one_id)
        self.assertEqual(proc.returncode, 0, proc.stderr)
        document = json.loads(proc.stdout)
        for claim in document["claims"]:
            self.assertEqual(claim["evidence"], [{"digest_alg": "SHA-256", "digest": one_id}])


if __name__ == "__main__":
    unittest.main()
