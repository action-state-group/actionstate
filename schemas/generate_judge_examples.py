#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""
generate_judge_examples.py

Generates the judge-record-family-v1 example fixtures under testdata/judge/,
using agent-action-capsule's canonicalization
(agent_action_capsule.canonical.json_digest -- lowercase-hex SHA-256 of
UTF8(JCS(value))) to compute every digest in the fixtures. No digest in the
committed output is hand-typed placeholder hex.

One positive fixture per schema (schemas/judge/*.json) and one negative
fixture per schema, each a byte-for-byte copy of its positive with exactly
one field changed to violate exactly one documented rule -- see
spec/judge-record-family-v1.md and testdata/judge/README.md.

The evaluation-report/v1 positive fixture's case-1 act citation is content-
shaped like a tau2 airline benchmark conversation turn (sim_id/task_id/trial/
messages -- the data in engine/python/capsule_engine/examples/data/tau2_airline/);
case-1's verdict is the one-line rewrite of that family's hand_labels.json
row shape ({sim_id, hand_label: bool, predicted: bool}) onto this schema's
{case_id, verdict}: hand_label True -> "met", False -> "not_met" -- the
DONE-criterion rewrite, made concrete rather than asserted.

Regenerate with:
    python3 schemas/generate_judge_examples.py
Then check with:
    python3 schemas/check_judge_record_examples.py
"""
import copy
import json
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO_ROOT / "python"))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from agent_action_capsule.canonical import json_digest  # noqa: E402
from _judge_types import (  # noqa: E402
    AdjudicationDoc,
    AdjudicationResponseDoc,
    CalibrationSummaryDoc,
    CaseDoc,
    CitationDoc,
    ClauseTallyDoc,
    CloseDoc,
    ContractCompileDoc,
    DigestRefDoc,
    EvaluationReportDoc,
    HumanRatingDoc,
    ReconcileDoc,
    SampleManifestDoc,
)

# An output directory may be given, so that CI can compare a fresh run with the committed files.
OUT_DIR = Path(sys.argv[1]) if len(sys.argv) > 1 else REPO_ROOT / "testdata" / "judge"
GENERATED_AT = "2026-09-25T00:00:00Z"


def digest_ref(value: object) -> DigestRefDoc:
    return {"digest_alg": "SHA-256", "digest": json_digest(value)}


def citation(kind: str, purpose: str, value: object) -> CitationDoc:
    ref = digest_ref(value)
    return {
        "type": kind,
        "digest_alg": ref["digest_alg"],
        "digest": ref["digest"],
        "citation_purpose": purpose,
    }


def write(subdir: str, name: str, obj: object) -> None:
    out_dir = OUT_DIR / subdir
    out_dir.mkdir(parents=True, exist_ok=True)
    path = out_dir / f"{name}.json"
    path.write_text(json.dumps(obj, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(f"wrote {path.relative_to(OUT_DIR)}")


# ---------------------------------------------------------------------------
# contract-compile/v1
# ---------------------------------------------------------------------------

_contract_content = {"note": "EXAMPLE-ORG evidence contract, v1 placeholder"}
_compiled_skill_content = {"note": "EXAMPLE-ORG compiled skill artifact, v1 placeholder"}
_human_approval_content = {"note": "EXAMPLE-ORG human approval record, v1 placeholder"}

contract_compile_pos: ContractCompileDoc = {
    "record_version": "contract-compile/v1",
    "record_id": "cc-example-org-1",
    "epistemic_type": "producer_claim",
    "compiled_at": GENERATED_AT,
    "contract_ref": "ec:example-org-claims-eval:2026-09-22@1",
    "contract": citation("evidence-contract", "compiles_contract", _contract_content),
    "compiled_skill": [citation("compiled-skill", "compiled_skill", _compiled_skill_content)],
    "human_approval": citation("human-approval-record", "approves", _human_approval_content),
}
write("contract-compile", "pos-example-org-contract-compile", contract_compile_pos)

contract_compile_neg = copy.deepcopy(contract_compile_pos)
del contract_compile_neg["human_approval"]
write("contract-compile", "neg-missing-human-approval", contract_compile_neg)


# ---------------------------------------------------------------------------
# adjudication/v1
# ---------------------------------------------------------------------------

_half_a_content = {"note": "EXAMPLE-ORG twin half A output, v1 placeholder"}
_half_b_content = {"note": "EXAMPLE-ORG twin half B output, v1 placeholder"}

adjudication_pos: AdjudicationDoc = {
    "record_version": "adjudication/v1",
    "record_id": "adj-example-org-1",
    "epistemic_type": "adjudication",
    "adjudicated_at": GENERATED_AT,
    "verdict": "contradicted",
    "contradicted_party": "half-b",
    "margin": "0.42",
    "margin_tau": "0.05",
    "divergence_index": "0.37",
    "basis": {
        "model_id": "example-org-referee-v1",
        "prompt_digest": digest_ref({"note": "EXAMPLE-ORG referee prompt, v1 placeholder"}),
        "weights_digest": digest_ref({"note": "EXAMPLE-ORG referee weights, v1 placeholder"}),
        "sampling": {"temperature_micros": 0, "seed": 7},
    },
    "parties": [
        citation("twin-half", "adjudicated_party", _half_a_content),
        citation("twin-half", "adjudicated_party", _half_b_content),
    ],
}
write("adjudication", "pos-example-org-twin-adjudication", adjudication_pos)

adjudication_neg = copy.deepcopy(adjudication_pos)
del adjudication_neg["contradicted_party"]
write("adjudication", "neg-contradicted-missing-party", adjudication_neg)


# ---------------------------------------------------------------------------
# adjudication-response/v1
# ---------------------------------------------------------------------------

_adjudication_ref_content = {"note": "EXAMPLE-ORG twin adjudication record adj-example-org-1, v1 placeholder"}

adjudication_response_pos: AdjudicationResponseDoc = {
    "record_version": "adjudication-response/v1",
    "record_id": "adjr-example-org-1",
    "epistemic_type": "producer_claim",
    "responded_at": GENERATED_AT,
    "kind": "delivery_receipt",
    "adjudication": citation("adjudication", "responds_to", _adjudication_ref_content),
}
write("adjudication-response", "pos-example-org-delivery-receipt", adjudication_response_pos)

adjudication_response_neg = copy.deepcopy(adjudication_response_pos)
adjudication_response_neg["verdict"] = "contradicted"
write("adjudication-response", "neg-delivery-receipt-with-verdict", adjudication_response_neg)


# ---------------------------------------------------------------------------
# evaluation-report/v1 -- case-1's act citation is tau2-conversation-shaped;
# case-1's verdict is the hand_labels.json rewrite documented above.
# ---------------------------------------------------------------------------

_tau2_case1_conversation = {
    "sim_id": "example-org-sim-001",
    "task_id": "example-org-task-airline-001",
    "trial": 0,
    "termination_reason": "user_stop",
    "messages": [
        {"role": "user", "content": "EXAMPLE-ORG placeholder user turn"},
        {"role": "assistant", "content": "EXAMPLE-ORG placeholder assistant turn", "tool_call_names": ["book_flight"]},
    ],
}
# tau2 hand_labels.json row: {"sim_id": "example-org-sim-001", "hand_label": true, "predicted": true}
# one-line rewrite onto this schema: hand_label True -> verdict "met".
_tau2_case1_hand_label = True

_method_content = {"note": "EXAMPLE-ORG axis A1 grounding rubric, v1 placeholder"}

evaluation_report_pos: EvaluationReportDoc = {
    "record_version": "evaluation-report/v1",
    "record_id": "er-example-org-1",
    "epistemic_type": "semantic_judgment",
    "generated_at": GENERATED_AT,
    "contract_ref": "ec:example-org-claims-eval:2026-09-22@1",
    "judge_pin": {
        "model_id": "example-org-judge-v1",
        "prompt_digest": digest_ref({"note": "EXAMPLE-ORG judge prompt, v1 placeholder"}),
        "axes_digest": digest_ref({"note": "EXAMPLE-ORG axes A1/A3/A5/A7, v1 placeholder"}),
        "sampling": {"temperature_micros": 0, "seed": 1},
    },
    "cases": [
        {
            "case_id": "example-org-sim-001",
            "verdict": "met" if _tau2_case1_hand_label else "not_met",
            "acts": [citation("tau2-conversation", "grounds", _tau2_case1_conversation)],
            "method": citation("rubric", "method", _method_content),
        }
    ],
}
write("evaluation-report", "pos-example-org-evaluation-report", evaluation_report_pos)

# A case judged out_of_scope beside a met case: the situation its criterion
# describes did not arise (spec/judge-record-family-v1.md section 2). The
# report's contract switches out_of_scope on for that requirement; the record
# alone cannot show that, the claim citing the case does (Result v0 section 4.2).
evaluation_report_out_of_scope = copy.deepcopy(evaluation_report_pos)
evaluation_report_out_of_scope["record_id"] = "er-example-org-2"
evaluation_report_out_of_scope["cases"].append({
    "case_id": "example-org-sim-002",
    "verdict": "out_of_scope",
    "acts": [citation("tau2-conversation", "grounds", {**_tau2_case1_conversation, "sim_id": "example-org-sim-002"})],
    "method": citation("rubric", "method", _method_content),
})
write("evaluation-report", "pos-example-org-evaluation-report-out-of-scope", evaluation_report_out_of_scope)

# A case that names the clause of the pinned contract it answers (optional; the
# first positive above shows the member absent).
evaluation_report_clause_ref = copy.deepcopy(evaluation_report_pos)
evaluation_report_clause_ref["record_id"] = "er-example-org-3"
evaluation_report_clause_ref["cases"][0]["clause_ref"] = "req-claim-1"
write("evaluation-report", "pos-example-org-evaluation-report-clause-ref", evaluation_report_clause_ref)

# clause_ref is a key, never free text: an empty one is refused.
evaluation_report_empty_clause_ref = copy.deepcopy(evaluation_report_clause_ref)
evaluation_report_empty_clause_ref["cases"][0]["clause_ref"] = ""
write("evaluation-report", "neg-empty-clause-ref", evaluation_report_empty_clause_ref)

evaluation_report_neg = copy.deepcopy(evaluation_report_pos)
del evaluation_report_neg["cases"][0]["method"]
write("evaluation-report", "neg-case-without-method", evaluation_report_neg)


# ---------------------------------------------------------------------------
# close/v1
# ---------------------------------------------------------------------------

_peer_close_content = {"note": "EXAMPLE-ORG peer store's Close record, v1 placeholder"}

# The link to the peer's Close is an Evidence Layer typed link (`cites`),
# carried in `x-evidence-links` (evidence-result-v0 section 4.6) -- never a
# Capsule citation_purpose. The released positive that carried it as
# `reconcile.peer_close` (citation_purpose `reconciles_with`) is FROZEN at
# testdata/judge/close/pos-example-org-close.json: this generator no longer
# writes it, and check_judge_record_examples.py pins its bytes.
close_pos: CloseDoc = {
    "record_version": "close/v1",
    "record_id": "close-example-org-1",
    "epistemic_type": "producer_claim",
    "closed_at": GENERATED_AT,
    "period": {"start": "2026-09-01T00:00:00Z", "end": "2026-09-25T00:00:00Z"},
    "counts_by_kind": {"observation": 12, "evaluation-report": 1},
    "head": digest_ref({"note": "EXAMPLE-ORG store head at close, v1 placeholder"}),
    "reconcile": {
        "tallies": {
            "matched": 10,
            "a_only": 1,
            "b_only": 0,
            "conflicting": 0,
            "insufficient": 1,
            "unresolved": 0,
        },
        "status": "AGREED",
    },
    "x-evidence-links": [{"type": "cites", "target": json_digest(_peer_close_content)}],
}
write("close", "pos-example-org-close-linked", close_pos)

# Negative: the same record with no link to the peer's Close. Byte-identical
# to the committed negative (the old positive minus its peer_close), so the
# negative keeps its name and its bytes.
close_neg = copy.deepcopy(close_pos)
del close_neg["x-evidence-links"]
write("close", "neg-reconcile-without-peer-close", close_neg)


# ---------------------------------------------------------------------------
# sample-manifest/v1
# ---------------------------------------------------------------------------

_policy_content = {"note": "EXAMPLE-ORG stratified sampling policy, v1 placeholder"}

sample_manifest_pos: SampleManifestDoc = {
    "record_version": "sample-manifest/v1",
    "record_id": "sm-example-org-1",
    "epistemic_type": "producer_claim",
    "generated_at": GENERATED_AT,
    "policy": citation("sampling-policy", "sampling_policy", _policy_content),
    "stratification": {"held_out": 40, "regression": 10},
    "cases": ["example-org-sim-001", "example-org-sim-002"],
}
write("sample-manifest", "pos-example-org-sample-manifest", sample_manifest_pos)

sample_manifest_neg = copy.deepcopy(sample_manifest_pos)
sample_manifest_neg["cases"] = []
write("sample-manifest", "neg-cases-empty", sample_manifest_neg)


# ---------------------------------------------------------------------------
# human-rating/v1
# ---------------------------------------------------------------------------

_rated_case_content = {"note": "EXAMPLE-ORG rated case, v1 placeholder"}

human_rating_pos: HumanRatingDoc = {
    "record_version": "human-rating/v1",
    "record_id": "hr-example-org-1",
    "epistemic_type": "human_report",
    "rated_at": GENERATED_AT,
    "blind": True,
    "rater_ref": "principal:example-org-rater-7f3c",
    "case": citation("rated-case", "rated_case", _rated_case_content),
    "label": "met",
}
write("human-rating", "pos-example-org-human-rating", human_rating_pos)

human_rating_neg = copy.deepcopy(human_rating_pos)
human_rating_neg["blind"] = False
write("human-rating", "neg-blind-false", human_rating_neg)

# The same rating with the optional `rater` statement (section 5): role and
# qualification as stated, never verified, and who stated them. The positive
# above stays byte-identical: it is the released older-rating case (no
# `rater`), frozen since v0.7.0 and pinned in check_judge_record_examples.py.
human_rating_stated: HumanRatingDoc = copy.deepcopy(human_rating_pos)
human_rating_stated["record_id"] = "hr-example-org-2"
human_rating_stated["rater"] = {
    "role": "airline support lead",
    "qualification": "eight years resolving airline fare and refund disputes",
    "stated_by": "designator",
}
write("human-rating", "pos-example-org-human-rating-stated-qualification", human_rating_stated)

human_rating_no_role = copy.deepcopy(human_rating_stated)
del human_rating_no_role["rater"]["role"]
write("human-rating", "neg-rater-missing-role", human_rating_no_role)

human_rating_bad_stater = copy.deepcopy(human_rating_stated)
human_rating_bad_stater["rater"]["stated_by"] = "verifier"
write("human-rating", "neg-rater-unknown-stated-by", human_rating_bad_stater)

# A grader id was dropped from section 5 (a licence or registration number
# identifies a person); `rater` stays closed, so an `id` member is refused.
human_rating_rater_id = copy.deepcopy(human_rating_stated)
human_rating_rater_id["rater"]["id"] = "licence:example-0001"
write("human-rating", "neg-rater-extra-member", human_rating_rater_id)

human_rating_ninth = copy.deepcopy(human_rating_pos)
human_rating_ninth["rater_role"] = "airline support lead"
write("human-rating", "neg-unknown-member", human_rating_ninth)


# ---------------------------------------------------------------------------
# calibration-summary/v1
# ---------------------------------------------------------------------------

_judge_pin_content = {"note": "EXAMPLE-ORG judge pin, v1 placeholder"}

calibration_summary_pos: CalibrationSummaryDoc = {
    "record_version": "calibration-summary/v1",
    "record_id": "cal-example-org-1",
    "epistemic_type": "derived_metric",
    "computed_at": GENERATED_AT,
    "judge_pin": citation("judge-pin", "calibrates", _judge_pin_content),
    "clauses": [
        {
            "clause_ref": "req-claim-1",
            "agreement": {"k": 17, "n": 20},
            "drift": {"k": 1, "n": 20},
        }
    ],
}
write("calibration-summary", "pos-example-org-calibration-summary", calibration_summary_pos)

calibration_summary_neg = copy.deepcopy(calibration_summary_pos)
calibration_summary_neg["clauses"][0]["agreement"]["rate"] = 0.85
write("calibration-summary", "neg-clause-with-rate-field", calibration_summary_neg)

print("done")
