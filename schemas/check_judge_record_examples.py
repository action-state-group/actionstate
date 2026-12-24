#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""
check_judge_record_examples.py

Validates every committed judge-record-family-v1 example fixture
(testdata/judge/) against its schema (schemas/judge/*.json), proves each
negative fixture's rejection is load-bearing (the
mutant check -- strip the rule, confirm the SAME fixture now validates,
restore, confirm it rejects again), and applies an epistemic_type parity
check to this family: every schema's
epistemic_type const, a python-side record of the same assignment
(SCHEMA_EPISTEMIC_TYPES, below), and this repository's own vendored copy of
the Evidence Layer's closed value set (schemas/vendor/epistemic-types.json)
must agree.

What this enforces (spec/judge-record-family-v1.md is normative; this is the
mechanical half):

  1. POSITIVE: one fixture per schema validates against that schema's root
     $ref.
  2. NEGATIVE: one fixture per schema, each a byte-for-byte copy of its
     positive with exactly one field changed, MUST fail validation -- see
     testdata/judge/README.md for the mutation and the rule violated.
  3. MUTANT CHECK: each negative's rejection is re-tested with the specific
     schema rule it depends on stripped out. With the rule removed, the SAME
     fixture MUST validate clean, proving the check above can actually fail.
     The rule is then restored in memory (the committed schema file is never
     modified) and re-verified red.
  3c. DERIVED: constraints no committed negative isolates (close/v1's `cites`
     count, adjudication-response/v1's kind conditions, evaluation-report/v1's
     report-level `judge_pin` and closed `Case`) are tested on instances built
     in memory from a committed positive: the schema rejects each one, and
     accepts it with only that constraint removed. Derived records the schema
     must accept are checked too.
  3a. FROZEN: a superseded vector kept byte-for-byte (released vectors are
     never rewritten) is pinned by SHA-256 and MUST be rejected by the
     current schema -- see FROZEN_FIXTURES below.
  4. EPISTEMIC TYPE PARITY: for every schema, its $defs root epistemic_type
     const equals SCHEMA_EPISTEMIC_TYPES[record_version] and is a member of
     schemas/vendor/epistemic-types.json's values -- with its own mutant
     check: the same function the real check calls must flag a table value
     that differs from the schema's const, and a value missing from the
     vendored set.

Usage:
    python3 schemas/check_judge_record_examples.py       # from repo root
    python3 check_judge_record_examples.py                # from schemas/

Exit 0: every check above passed. Exit 1: a finding was printed. Exit 2: a
harness error (missing dependency, missing fixture).

NOT covered here (explicitly named, not silently skipped):
  - `*_at` fields' "format": "date-time" keyword is annotation-only under
    python-jsonschema's default Draft202012Validator (no FormatChecker is
    attached) -- a garbage timestamp currently validates clean. Same caveat
    schemas/check_evidence_result_examples.py documents.
  - Cross-element constraints plain JSON Schema cannot express (record_id
    uniqueness across a store, calibration-summary/v1's KOfN.k <= n, close/
    v1's counts_by_kind actually matching the cited range) are named in each
    schema's own description and are a verifier's obligation, not this
    schema's -- the same class of gap evidence-result-v0.json's own README
    documents for its family.
"""
import copy
import hashlib
import json
import sys
from pathlib import Path
from typing import Callable, Dict, List, Set, Tuple, TypedDict

sys.path.insert(0, str(Path(__file__).resolve().parent))

import generate_draw_vectors  # noqa: E402
from _judge_types import JudgeRecordDoc  # noqa: E402


class VendorDoc(TypedDict):
    values: List[str]


SCHEMAS_DIR = (
    Path(__file__).parent
    if Path(__file__).parent.name == "schemas"
    else Path(__file__).parent / "schemas"
)
REPO_ROOT = SCHEMAS_DIR.parent
JUDGE_SCHEMAS_DIR = SCHEMAS_DIR / "judge"
VENDOR_PATH = SCHEMAS_DIR / "vendor" / "epistemic-types.json"
VECTORS_DIR = REPO_ROOT / "testdata" / "judge"

# record_version -> (schema filename, root $defs key, epistemic_type)
SCHEMA_EPISTEMIC_TYPES = {
    "contract-compile/v1": ("contract-compile-v1.json", "ContractCompile", "producer_claim"),
    "adjudication/v1": ("adjudication-v1.json", "Adjudication", "adjudication"),
    "adjudication-response/v1": (
        "adjudication-response-v1.json", "AdjudicationResponse", "producer_claim",
    ),
    "evaluation-report/v1": ("evaluation-report-v1.json", "EvaluationReport", "semantic_judgment"),
    "close/v1": ("close-v1.json", "Close", "producer_claim"),
    "sample-manifest/v1": ("sample-manifest-v1.json", "SampleManifest", "producer_claim"),
    "sample-manifest/v2": ("sample-manifest-v2.json", "SampleManifest", "producer_claim"),
    "human-rating/v1": ("human-rating-v1.json", "HumanRating", "human_report"),
    "calibration-summary/v1": (
        "calibration-summary-v1.json", "CalibrationSummary", "derived_metric",
    ),
}

# record_version -> (vectors subdir, positive name, negative name)
FIXTURES = {
    "contract-compile/v1": ("contract-compile", "pos-example-org-contract-compile", "neg-missing-human-approval"),
    "adjudication/v1": ("adjudication", "pos-example-org-twin-adjudication", "neg-contradicted-missing-party"),
    "adjudication-response/v1": (
        "adjudication-response", "pos-example-org-delivery-receipt", "neg-delivery-receipt-with-verdict",
    ),
    "evaluation-report/v1": ("evaluation-report", "pos-example-org-evaluation-report", "neg-case-without-method"),
    "close/v1": ("close", "pos-example-org-close-linked", "neg-reconcile-without-peer-close"),
    "sample-manifest/v1": ("sample-manifest", "pos-example-org-sample-manifest", "neg-cases-empty"),
    "sample-manifest/v2": ("sample-manifest", "pos-example-org-sample-manifest-drawn", "neg-drawn-without-seed"),
    "human-rating/v1": ("human-rating", "pos-example-org-human-rating", "neg-blind-false"),
    "calibration-summary/v1": (
        "calibration-summary", "pos-example-org-calibration-summary", "neg-clause-with-rate-field",
    ),
}

# Further positives: record_version -> [(vectors subdir, name)].
EXTRA_POSITIVES = {
    "sample-manifest/v2": [
        ("sample-manifest", "pos-example-org-sample-manifest-no-draw"),
    ],
    "evaluation-report/v1": [
        ("evaluation-report", "pos-example-org-evaluation-report-out-of-scope"),
        ("evaluation-report", "pos-example-org-evaluation-report-clause-ref"),
    ],
    "human-rating/v1": [
        ("human-rating", "pos-example-org-human-rating-stated-qualification"),
    ],
}

# Further negatives, each of which the schema must reject:
# record_version -> [(vectors subdir, name)].
EXTRA_NEGATIVES = {
    "evaluation-report/v1": [("evaluation-report", "neg-empty-clause-ref")],
    "human-rating/v1": [
        ("human-rating", "neg-rater-missing-role"),
        ("human-rating", "neg-rater-unknown-stated-by"),
        ("human-rating", "neg-rater-extra-member"),
        ("human-rating", "neg-unknown-member"),
    ],
}

# Released vectors that stay VALID under the current schema, pinned by
# SHA-256 so a regenerated testdata/judge/SHA256SUMS cannot hide a rewrite:
# record_version -> [(vectors subdir, file name, pinned SHA-256, why)].
# pos-example-org-human-rating.json, released since v0.7.0, is the rating
# sealed before section 5's optional `rater` member: it carries none and
# must keep validating unchanged (the amendment is additive).
PINNED_VALID_FIXTURES = {
    "human-rating/v1": [
        (
            "human-rating",
            "pos-example-org-human-rating.json",
            "94b7b4963c43100bb407dd82435802e1fa334db9acd5aa68b792d2085f873fe0",
            "a rating without `rater` stays valid (section 5, additive amendment)",
        ),
    ],
}

# Superseded vectors kept byte-for-byte: record_version -> [(vectors subdir,
# file name, pinned SHA-256 of the file bytes, why the current schema rejects
# it)]. pos-example-org-close.json carried the peer-Close link as
# reconcile.peer_close with citation_purpose `reconciles_with`, an
# unregistered Capsule citation_purpose; that link now lives on the Evidence
# Layer link axis, in x-evidence-links (evidence-result-v0 section 4.6,
# ruled 2026-10-04). Its successor is pos-example-org-close-linked.json.
FROZEN_FIXTURES = {
    "close/v1": [
        (
            "close",
            "pos-example-org-close.json",
            "7b7c5150f81f58844c1057679c566089ec2ab9b4b2427649bf47e07ac4ae3166",
            "reconcile.peer_close / citation_purpose reconciles_with moved to x-evidence-links",
        ),
    ],
}


# `schema` is an arbitrary JSON Schema document: the keyword set is open-ended
# and recursive ($defs/$ref/if/then/...), so a TypedDict here would assert a
# fixed shape JSON Schema does not have, which is less honest than `dict`.
def _load_schema(path: Path) -> dict:
    return json.loads(path.read_text(encoding="utf-8"))


def _load_vendor(path: Path) -> VendorDoc:
    return json.loads(path.read_text(encoding="utf-8"))


def _load_fixture(path: Path) -> JudgeRecordDoc:
    return json.loads(path.read_text(encoding="utf-8"))


# `schema` is an arbitrary JSON Schema document: the keyword set is open-ended
# and recursive ($defs/$ref/if/then/...), so a TypedDict here would assert a
# fixed shape JSON Schema does not have, which is less honest than `dict`.
def _validator_for(schema: dict):
    try:
        import jsonschema
    except ImportError as exc:  # pragma: no cover - environment problem, not a finding
        print(f"ERROR: the 'jsonschema' package is required to run this check: {exc}")
        sys.exit(2)
    return jsonschema.Draft202012Validator(schema)


# `schemas` values are arbitrary JSON Schema documents -- justified above
# _load_schema/_validator_for.
def _parity_findings(
    schemas: Dict[str, dict], table: Dict[str, Tuple[str, str, str]], vendored: Set[str]
) -> List[str]:
    findings = []
    for record_version, (_schema_file, def_name, expected_etype) in table.items():
        if record_version not in schemas:
            continue
        try:
            actual = schemas[record_version]["$defs"][def_name]["properties"]["epistemic_type"]["const"]
        except (KeyError, TypeError):
            actual = None
        if actual != expected_etype:
            findings.append(
                f"EPISTEMIC-TYPE-MISMATCH {record_version}: schema const is "
                f"{actual!r}, SCHEMA_EPISTEMIC_TYPES says {expected_etype!r}"
            )
        if not isinstance(actual, str) or actual not in vendored:
            findings.append(
                f"EPISTEMIC-TYPE-NOT-VENDORED {record_version}: {actual!r} is not "
                f"in {VENDOR_PATH.relative_to(REPO_ROOT)}'s values"
            )
    return findings


# `schema` is an arbitrary JSON Schema document -- justified above
# _load_schema/_validator_for.
def _kind_rule(schema: dict, kind: str) -> dict:
    """The `then` of AdjudicationResponse's allOf rule for `kind`."""
    return next(
        rule["then"]
        for rule in schema["$defs"]["AdjudicationResponse"]["allOf"]
        if rule["if"]["properties"]["kind"]["const"] == kind
    )


# `schema` is an arbitrary JSON Schema document -- justified above
# _load_schema/_validator_for. A constraint already missing is left missing, so
# the check reports it instead of raising.
def _apply(strip: Callable[[dict], dict], schema: dict) -> dict:
    try:
        return strip(schema)
    except (AttributeError, IndexError, KeyError, StopIteration, TypeError):
        return schema


def _without(rules: list, rule: object) -> list:
    return [r for r in rules if r != rule]


def draw_count_findings(doc: dict) -> list:
    """What JSON Schema cannot say: a drawn v2 sample has min(sample_size, candidate_count) cases."""
    if doc.get("outcome") != "drawn":
        return []
    want = min(doc["draw_rule"]["sample_size"], doc["candidate_count"])
    got = len(doc["cases"])
    return [] if got == want else [f"SAMPLE-COUNT: {got} cases, the rule draws {want}"]


def main() -> int:
    findings = []
    drawn_path = Path(__file__).resolve().parents[1] / "testdata/judge/sample-manifest/pos-example-org-sample-manifest-drawn.json"
    drawn_doc = json.loads(drawn_path.read_text(encoding="utf-8"))
    findings += draw_count_findings(drawn_doc)
    if not draw_count_findings({**drawn_doc, "cases": [*drawn_doc["cases"], "one-too-many"]}):
        findings.append("TOOTHLESS: a case beyond sample_size is not reported")
    if generate_draw_vectors.main_check() != 0:
        findings.append("STALE-DRAW-VECTORS: schemas/generate_draw_vectors.py writes something else")

    # --- schema-specific mutant producers, keyed by record_version ---------
    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_contract_compile(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["ContractCompile"]["required"] = [
            r for r in mutant["$defs"]["ContractCompile"]["required"] if r != "human_approval"
        ]
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_adjudication(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["Adjudication"]["allOf"] = []
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_adjudication_response(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        then = _kind_rule(mutant, "delivery_receipt")
        then["allOf"] = _without(then["allOf"], {"not": {"required": ["verdict"]}})
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_evaluation_report(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["Case"]["required"] = [
            r for r in mutant["$defs"]["Case"]["required"] if r != "method"
        ]
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_close(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["Close"]["allOf"] = []
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_sample_manifest(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        del mutant["$defs"]["SampleManifest"]["properties"]["cases"]["minItems"]
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_sample_manifest_v2(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["SampleManifest"]["allOf"] = []
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_human_rating(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["HumanRating"]["properties"]["blind"] = {"type": "boolean"}
        return mutant

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def mutant_calibration_summary(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["KOfN"]["additionalProperties"] = True
        return mutant

    # Load-bearing rule for each further negative: (rule stripped, label).
    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def _strip_clause_ref_length(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        del mutant["$defs"]["Case"]["properties"]["clause_ref"]["minLength"]
        return mutant

    def _strip_rater_required(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["RaterStatement"]["required"] = ["qualification", "stated_by"]
        return mutant

    def _open_stated_by(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["RaterStatement"]["properties"]["stated_by"] = {"type": "string"}
        return mutant

    def _open_rater(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["RaterStatement"]["additionalProperties"] = True
        return mutant

    def _open_human_rating(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["HumanRating"]["additionalProperties"] = True
        return mutant

    EXTRA_NEGATIVE_MUTANTS = {
        "neg-rater-missing-role": (_strip_rater_required, "RaterStatement.required's 'role' entry"),
        "neg-rater-unknown-stated-by": (_open_stated_by, "RaterStatement.stated_by's enum"),
        "neg-rater-extra-member": (_open_rater, "RaterStatement.additionalProperties's closure"),
        "neg-unknown-member": (_open_human_rating, "HumanRating.additionalProperties's closure"),
    }

    MUTANTS = {
        "contract-compile/v1": (mutant_contract_compile, "ContractCompile.required's 'human_approval' entry"),
        "adjudication/v1": (mutant_adjudication, "Adjudication's contradicted/contradicted_party if/then rule"),
        "adjudication-response/v1": (
            mutant_adjudication_response,
            "AdjudicationResponse's delivery_receipt verdict prohibition",
        ),
        "evaluation-report/v1": (mutant_evaluation_report, "Case.required's 'method' entry"),
        "close/v1": (mutant_close, "Close's reconcile => exactly one x-evidence-links `cites` link rule"),
        "sample-manifest/v1": (mutant_sample_manifest, "SampleManifest.properties.cases.minItems"),
        "sample-manifest/v2": (mutant_sample_manifest_v2, "SampleManifest's drawn/no_draw rules"),
        "human-rating/v1": (mutant_human_rating, "HumanRating.properties.blind's const restriction"),
        "calibration-summary/v1": (
            mutant_calibration_summary, "KOfN.additionalProperties's closure",
        ),
    }

    # positive_schema/mutant_schema are arbitrary JSON Schema documents -- justified
    # above _load_schema/_validator_for.
    def _mutant_check(
        label: str, positive_schema: dict, mutant_schema: dict, neg_instance: JudgeRecordDoc
    ) -> None:
        mutant_validator = _validator_for(mutant_schema)
        mutant_errors = list(mutant_validator.iter_errors(neg_instance))
        if mutant_errors:
            findings.append(
                f"MUTANT-DID-NOT-FLIP {label}: removing the targeted rule did not make "
                f"the fixture pass (still {len(mutant_errors)} error(s)) -- the rejection "
                "may be failing for an unrelated reason, not the rule this mutation targets"
            )
        else:
            print(f"OK  MUTANT        {label} -- with the rule removed, the fixture now "
                  "VALIDATES CLEAN (confirms the check is load-bearing)")
        restored_validator = _validator_for(positive_schema)
        restored_errors = list(restored_validator.iter_errors(neg_instance))
        if not restored_errors:
            findings.append(
                f"MUTANT-RESTORE-FAILED {label}: after restoring the rule, the fixture "
                "validated clean instead of failing"
            )
        else:
            print(f"OK  MUTANT        {label} -- restored rule re-rejects the same fixture")

    # --- 1/2/3: per-schema POSITIVE / NEGATIVE / MUTANT --------------------
    for record_version, (schema_file, _def_name, _etype) in SCHEMA_EPISTEMIC_TYPES.items():
        schema_path = JUDGE_SCHEMAS_DIR / schema_file
        if not schema_path.exists():
            findings.append(f"MISSING-SCHEMA {record_version}: {schema_path} not found")
            continue
        schema = _load_schema(schema_path)
        validator = _validator_for(schema)

        subdir, pos_name, neg_name = FIXTURES[record_version]
        vec_dir = VECTORS_DIR / subdir

        pos_instance = _load_fixture(vec_dir / f"{pos_name}.json")
        pos_errors = sorted(validator.iter_errors(pos_instance), key=lambda e: e.path)
        if pos_errors:
            findings.append(f"POSITIVE-REJECTED {record_version}/{pos_name}: {pos_errors[0].message}")
        else:
            print(f"OK  {record_version:<28} {pos_name}.json")

        for extra_subdir, extra_name in EXTRA_POSITIVES.get(record_version, []):
            extra = _load_fixture(VECTORS_DIR / extra_subdir / f"{extra_name}.json")
            extra_errors = sorted(validator.iter_errors(extra), key=lambda e: e.path)
            if extra_errors:
                findings.append(f"POSITIVE-REJECTED {record_version}/{extra_name}: {extra_errors[0].message}")
            else:
                print(f"OK  {record_version:<28} {extra_name}.json")
            if record_version == "evaluation-report/v1":
                # not_applicable is a population exclusion, never a verdict.
                refused = json.loads(json.dumps(extra))
                refused["cases"][-1]["verdict"] = "not_applicable"
                if not list(validator.iter_errors(refused)):
                    findings.append(f"VERDICT-NOT-CLOSED {record_version}: a not_applicable case verdict validates")

        for extra_subdir, extra_name in EXTRA_NEGATIVES.get(record_version, []):
            extra_neg = _load_fixture(VECTORS_DIR / extra_subdir / f"{extra_name}.json")
            if list(validator.iter_errors(extra_neg)):
                print(f"OK  {record_version:<28} {extra_name}.json correctly REJECTED")
                if extra_name == "neg-empty-clause-ref":
                    # Load-bearing proof: without Case.clause_ref's minLength the
                    # same fixture validates, so that rule is what rejected it.
                    _mutant_check(
                        f"{record_version}/{extra_name}", schema, _apply(_strip_clause_ref_length, schema),
                        extra_neg,
                    )
                elif extra_name in EXTRA_NEGATIVE_MUTANTS:
                    strip, _label = EXTRA_NEGATIVE_MUTANTS[extra_name]
                    _mutant_check(f"{record_version}/{extra_name}", schema, _apply(strip, schema), extra_neg)
            else:
                findings.append(
                    f"NEGATIVE-DID-NOT-FAIL {record_version}/{extra_name}: validated clean"
                )

        neg_instance = _load_fixture(vec_dir / f"{neg_name}.json")
        neg_errors = list(validator.iter_errors(neg_instance))
        if not neg_errors:
            findings.append(
                f"NEGATIVE-DID-NOT-FAIL {record_version}/{neg_name}: expected schema "
                "validation to reject this fixture, but it validated clean"
            )
            continue
        print(f"OK  {record_version:<28} {neg_name}.json correctly REJECTED "
              f"({len(neg_errors)} error(s), e.g. {neg_errors[0].message!r})")

        mutant_fn, mutant_label = MUTANTS[record_version]
        _mutant_check(f"{record_version}/{neg_name}", schema, _apply(mutant_fn, schema), neg_instance)

        # 3b: PINNED VALID -- bytes pinned, and the current schema accepts them.
        for pinned_subdir, pinned_file, pinned_sha, why in PINNED_VALID_FIXTURES.get(record_version, []):
            pinned_path = VECTORS_DIR / pinned_subdir / pinned_file
            if not pinned_path.exists():
                findings.append(f"MISSING-PINNED {record_version}/{pinned_file}: {pinned_path} not found")
                continue
            actual_sha = hashlib.sha256(pinned_path.read_bytes()).hexdigest()
            if actual_sha != pinned_sha:
                findings.append(
                    f"PINNED-BYTES-CHANGED {record_version}/{pinned_file}: sha256 {actual_sha}, "
                    f"pinned {pinned_sha} -- a released vector is never rewritten"
                )
                continue
            pinned_errors = list(validator.iter_errors(_load_fixture(pinned_path)))
            if pinned_errors:
                findings.append(
                    f"PINNED-REJECTED {record_version}/{pinned_file}: {pinned_errors[0].message} ({why})"
                )
                continue
            print(f"OK  PINNED        {record_version}/{pinned_file} -- bytes pinned, "
                  f"valid under the current schema ({why})")

        # 3a: FROZEN -- bytes pinned, and the current schema rejects them.
        for frozen_subdir, frozen_file, pinned_sha, why in FROZEN_FIXTURES.get(record_version, []):
            frozen_path = VECTORS_DIR / frozen_subdir / frozen_file
            if not frozen_path.exists():
                findings.append(f"MISSING-FROZEN {record_version}/{frozen_file}: {frozen_path} not found")
                continue
            actual_sha = hashlib.sha256(frozen_path.read_bytes()).hexdigest()
            if actual_sha != pinned_sha:
                findings.append(
                    f"FROZEN-BYTES-CHANGED {record_version}/{frozen_file}: sha256 {actual_sha}, "
                    f"pinned {pinned_sha} -- a released vector is never rewritten"
                )
                continue
            if not list(validator.iter_errors(_load_fixture(frozen_path))):
                findings.append(
                    f"FROZEN-STILL-VALID {record_version}/{frozen_file}: the current schema "
                    f"accepts a superseded vector ({why})"
                )
                continue
            print(f"OK  FROZEN        {record_version}/{frozen_file} -- bytes pinned, "
                  f"rejected by the current schema ({why})")

    # --- 3c: constraints on instances derived from committed positives -----
    def _positive(record_version: str) -> JudgeRecordDoc:
        subdir, pos_name, _neg = FIXTURES[record_version]
        return _load_fixture(VECTORS_DIR / subdir / f"{pos_name}.json")

    def _schema_for(record_version: str) -> dict:
        return _load_schema(JUDGE_SCHEMAS_DIR / SCHEMA_EPISTEMIC_TYPES[record_version][0])

    # `schema` is an arbitrary JSON Schema document -- justified above
    # _load_schema/_validator_for.
    def _strip_close_max(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        links = mutant["$defs"]["Close"]["allOf"][0]["then"]["properties"]["x-evidence-links"]
        links.pop("maxContains", None)
        return mutant

    def _strip_delivery_basis(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        then = _kind_rule(mutant, "delivery_receipt")
        then["allOf"] = _without(then["allOf"], {"not": {"required": ["basis"]}})
        return mutant

    def _strip_close_min(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["Close"]["allOf"][0]["then"]["properties"]["x-evidence-links"]["minContains"] = 0
        return mutant

    def _strip_basis_length(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["AdjudicationResponse"]["properties"]["basis"].pop("minLength", None)
        return mutant

    def _strip_judge_pin(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        report = mutant["$defs"]["EvaluationReport"]
        report["required"] = _without(report["required"], "judge_pin")
        return mutant

    def _open_case(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        mutant["$defs"]["Case"]["additionalProperties"] = True
        return mutant

    def _strip_ack_verdict(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        _kind_rule(mutant, "ack").pop("required", None)
        return mutant

    def _strip_ack_basis(schema: dict) -> dict:
        mutant = copy.deepcopy(schema)
        _kind_rule(mutant, "ack").pop("not", None)
        return mutant

    def _strip_rebuttal(member: str):
        def strip(schema: dict) -> dict:
            mutant = copy.deepcopy(schema)
            then = _kind_rule(mutant, "rebuttal")
            then["required"] = _without(then["required"], member)
            return mutant

        return strip

    close = _positive("close/v1")
    two_cites = copy.deepcopy(close)
    two_cites["x-evidence-links"].append({"type": "cites", "target": "0" * 64})

    no_cites = copy.deepcopy(close)
    no_cites["x-evidence-links"] = [{"type": "closes", "target": "0" * 64}]
    single_store = {k: v for k, v in close.items() if k not in ("reconcile", "x-evidence-links")}

    report_version = "evaluation-report/v1"
    report = _positive(report_version)
    case_with_basis = copy.deepcopy(report)
    case_with_basis["cases"][0]["basis"] = report["judge_pin"]
    pin_with_weights = copy.deepcopy(report)
    pin_with_weights["judge_pin"]["weights_digest"] = report["judge_pin"]["prompt_digest"]

    response = "adjudication-response/v1"
    delivery = _positive(response)
    ack = {**delivery, "kind": "ack", "verdict": "corroborated"}
    rebuttal = {**delivery, "kind": "rebuttal", "verdict": "contradicted", "basis": "EXAMPLE-ORG grounds"}

    def _drop(instance: JudgeRecordDoc, member: str) -> JudgeRecordDoc:
        return {k: v for k, v in instance.items() if k != member}

    # (label, record_version, record the schema must accept)
    accepted = [
        ("single-store close without reconcile", "close/v1", single_store),
        ("judge_pin with weights_digest", report_version, pin_with_weights),
    ]
    present = {
        record_version
        for record_version, (schema_file, _def, _etype) in SCHEMA_EPISTEMIC_TYPES.items()
        if (JUDGE_SCHEMAS_DIR / schema_file).exists()
    }
    for label, record_version, instance in accepted:
        if record_version not in present:
            continue
        errors = list(_validator_for(_schema_for(record_version)).iter_errors(instance))
        if errors:
            findings.append(f"DERIVED-REJECTED {record_version}/{label}: {errors[0].message}")
        else:
            print(f"OK  DERIVED       {record_version}/{label} -- accepted")

    # (label, record_version, the valid record it is built from, instance, strip)
    derived = [
        ("second `cites` link", "close/v1", close, two_cites, _strip_close_max),
        ("reconcile with no `cites` link", "close/v1", close, no_cites, _strip_close_min),
        ("report without judge_pin", report_version, report,
         {k: v for k, v in report.items() if k != "judge_pin"}, _strip_judge_pin),
        ("case with basis", report_version, report, case_with_basis, _open_case),
        ("rebuttal with empty basis", response, rebuttal, {**rebuttal, "basis": ""},
         _strip_basis_length),
        ("delivery_receipt with basis", response, delivery,
         {**delivery, "basis": "EXAMPLE-ORG grounds"}, _strip_delivery_basis),
        ("ack without verdict", response, ack, _drop(ack, "verdict"), _strip_ack_verdict),
        ("ack with basis", response, ack, {**ack, "basis": "EXAMPLE-ORG grounds"}, _strip_ack_basis),
        ("rebuttal without verdict", response, rebuttal, _drop(rebuttal, "verdict"),
         _strip_rebuttal("verdict")),
        ("rebuttal without basis", response, rebuttal, _drop(rebuttal, "basis"),
         _strip_rebuttal("basis")),
    ]
    for label, record_version, base, instance, strip in derived:
        if record_version not in present:
            continue
        schema = _schema_for(record_version)
        base_errors = list(_validator_for(schema).iter_errors(base))
        if base_errors:
            findings.append(
                f"DERIVED-BASE-REJECTED {record_version}/{label}: {base_errors[0].message}"
            )
            continue
        _mutant_check(f"{record_version}/{label}", schema, _apply(strip, schema), instance)

    # --- 4: EPISTEMIC TYPE PARITY, three-way + its own mutant check --------
    if not VENDOR_PATH.exists():
        findings.append(f"MISSING-VENDOR: {VENDOR_PATH} not found")
    else:
        # This repository's copy spells the same closed set in upper case.
        vendored = {v.lower() for v in _load_vendor(VENDOR_PATH)["values"]}
        schemas = {
            record_version: _load_schema(JUDGE_SCHEMAS_DIR / schema_file)
            for record_version, (schema_file, _def, _etype) in SCHEMA_EPISTEMIC_TYPES.items()
            if (JUDGE_SCHEMAS_DIR / schema_file).exists()
        }
        parity = _parity_findings(schemas, SCHEMA_EPISTEMIC_TYPES, vendored)
        findings.extend(parity)
        # A missing schema is already a finding; parity covers only what is there.
        if not parity and len(schemas) == len(SCHEMA_EPISTEMIC_TYPES):
            print(f"OK  epistemic_type parity across all {len(SCHEMA_EPISTEMIC_TYPES)} schemas, "
                  "SCHEMA_EPISTEMIC_TYPES, and the vendored Evidence Layer value set")

            mutated = "evaluation-report/v1"
            schema_file, def_name, etype = SCHEMA_EPISTEMIC_TYPES[mutated]
            other = next(v for v in sorted(vendored) if v != etype)
            mutants = [
                ("EPISTEMIC-TYPE-MISMATCH",
                 {**SCHEMA_EPISTEMIC_TYPES, mutated: (schema_file, def_name, other)}, vendored),
                ("EPISTEMIC-TYPE-NOT-VENDORED", SCHEMA_EPISTEMIC_TYPES, vendored - {etype}),
            ]
            for code, table, values in mutants:
                flagged = _parity_findings(schemas, table, values)
                if any(f.startswith(f"{code} {mutated}:") for f in flagged):
                    print(f"OK  MUTANT        epistemic-type-parity -- {code} is reported")
                else:
                    findings.append(f"MUTANT-DID-NOT-FLIP epistemic-type-parity: no {code}")

    if findings:
        print("\nFAIL — findings:")
        for f in findings:
            print(f"  {f}")
        return 1

    print(f"\nOK — {len(SCHEMA_EPISTEMIC_TYPES)} schemas, "
          f"{len(SCHEMA_EPISTEMIC_TYPES) * 2} fixtures, epistemic_type parity: all green")
    return 0


if __name__ == "__main__":
    sys.exit(main())
