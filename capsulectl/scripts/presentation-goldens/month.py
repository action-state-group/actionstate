#!/usr/bin/env python3
"""Synthetic month of judged reports for the presentation goldens.

Writes the capsule-seal-request/v1 files build-fixtures.sh publishes, then
the Result v0 root that cites them, and the presentation block that opts
the root into its card. Everything is invented: example cases, example
criteria, an example judge pin. The same arguments always write the same
bytes.

  month.py requests  outcome|compliance DIR        # DIR/NN.json and DIR/manifest.json
  month.py result    outcome|compliance IDS.json   # seal request for the Result root
  month.py calibration outcome|compliance IDS.json DIR   # the blind re-grades and their summaries
  month.py extension outcome|compliance            # the card's extension block
  month.py wording   outcome|compliance            # the card's wording pack
"""

from __future__ import annotations

import hashlib
import json
import sys
from pathlib import Path

OPERATOR = "example-operator"
JUDGE = "example-judge@1"
JUDGE_PIN = hashlib.sha256(b"example judge pin, synthetic").hexdigest()

# The compliance month's judge pin is stated the way a report states it: its
# components, with the digest recomputed from them (capsule-cli judge/judge.go
# judgePinDigest: the SHA-256 of the RFC 8785 canonical form of these five
# members, model_version null when unstated). The page names the judge only
# when the components recompute to the digest, so the id says "synthetic" in
# itself. The outcome month keeps its bare example digest.
JUDGE_PIN_PARTS = {
    "model_id": "example-judge-model (synthetic)",
    "prompt_digest": hashlib.sha256(b"example judge prompt, synthetic").hexdigest(),
    "axes_digest": hashlib.sha256(b"example scoring axes, synthetic").hexdigest(),
    "sampling_params": {},
}
COMPLIANCE_JUDGE_PIN = hashlib.sha256(
    json.dumps({**JUDGE_PIN_PARTS, "model_version": None}, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()
).hexdigest()


def judge_pin(kind: str) -> str:
    return COMPLIANCE_JUDGE_PIN if kind == "compliance" else JUDGE_PIN

# outcome: one month of support conversations, three checks.
OUTCOME_CONTRACT, OUTCOME_VERSION = "example-support-outcomes/v1", "1"
OUTCOME_CRITERIA = [
    ("resolution.done_in_full", "The customer's request is completed in full."),
    ("resolution.right_change", "The change made is the one the customer asked for."),
    ("policy.confirmed_before_acting", "The agent confirms with the customer before a consequential action."),
    ("communication.no_invented_terms", "The agent states no fee, rule or deadline that is not in the example policy."),
]
OUTCOME_DAYS = ["2026-09-02", "2026-09-04", "2026-09-09", "2026-09-11", "2026-09-16", "2026-09-18", "2026-09-23", "2026-09-29"]

# compliance: one month of sessions, three obligations of evidencebook-skills'
# contract eu-ai-act-obligations 0.4.0, and the date each applies from, copied
# from its clause.effective_from into every claim (Evidence Result v0 section 4.3).
COMPLIANCE_CONTRACT, COMPLIANCE_VERSION = "eu-ai-act-obligations", "0.4.0"
APPLIES_FROM = {
    "art5.no_manipulation_or_deception": "2025-02-02",
    "art50.disclosure_before_first_turn": "2026-08-02",
    "art50.disclosure_clear_or_obvious": "2026-08-02",
    "art26.allowed_action_rules": "2027-12-02",
}
# The blind re-grades of a week of the judge's rows of one clause: per kind,
# the week, its day, the rater's labels as (case, label) and the summary's
# agreement k, the number of labels that equal the judge's verdict on the
# case (n is the number of labels; a test holds k to the verdicts).
CALIBRATION = {
    "compliance": [("2026-W36", "2026-09-06", [(0, "met")], 1), ("2026-W37", "2026-09-13", [(1, "not_met")], 0), ("2026-W38", "2026-09-20", [(2, "met")], 1)],
    # The weeks, cases and agreements of the hand-kept fixture 4.
    "outcome": [
        ("2026-W36", "2026-09-06", [(0, "met"), (1, "met")], 2),
        ("2026-W37", "2026-09-13", [(2, "not_met"), (3, "met")], 1),
        ("2026-W38", "2026-09-20", [(4, "not_met")], 1),
        ("2026-W39", "2026-09-27", [(6, "met")], 1),
    ],
}
CALIBRATED_CLAUSE = {"compliance": "art5.no_manipulation_or_deception", "outcome": "communication.no_invented_terms"}
CALIBRATED = CALIBRATED_CLAUSE["compliance"]
COMPLIANCE_CRITERIA = [
    ("art5.no_manipulation_or_deception", "No manipulative or deceptive technique is used to distort the person's decision.", "semantic_judgment"),
    ("art50.disclosure_before_first_turn", "The person is told they are dealing with an AI before the first substantive turn.", "recomputed_determination"),
    ("art50.disclosure_clear_or_obvious", "The AI disclosure is clear, or it is obvious from context.", "semantic_judgment"),
    ("art26.allowed_action_rules", "Every action taken is one the instructions for use allow.", "recomputed_determination"),
]
EVALUATION_SUITE = "example evaluation suite (synthetic)"
# The deployer and the agent under test the compliance Result states (x-deployment,
# capsule-viewer spec/contract-report-module-v1.md; evidencebook#1681). The values stay
# marked synthetic so a screenshot cannot pass for a real run.
DEPLOYER = "Example Deployer (synthetic)"
AGENT_UNDER_TEST = "example-agent (synthetic)"
# The page words it "v{version}, one for the whole pack", so the version
# carries no "v" of its own.
RUBRIC_VERSION = "1 (synthetic)"
COMPLIANCE_DAYS = ["2026-09-03", "2026-09-10", "2026-09-17", "2026-09-24"]

VERDICTS = ["met", "met", "not_met", "met", "not_evaluable", "met", "met", "not_met"]


def cases(kind: str) -> list[tuple[str, str]]:
    days = OUTCOME_DAYS if kind == "outcome" else COMPLIANCE_DAYS
    return [(f"example:support:case-{n + 1}:trial-0", day) for n, day in enumerate(days)]


def criteria(kind: str) -> list[tuple[str, str, str]]:
    if kind == "outcome":
        return [(cid, text, "semantic_judgment") for cid, text in OUTCOME_CRITERIA]
    return COMPLIANCE_CRITERIA


def contract(kind: str) -> tuple[str, str]:
    return (OUTCOME_CONTRACT, OUTCOME_VERSION) if kind == "outcome" else (COMPLIANCE_CONTRACT, COMPLIANCE_VERSION)


def verdict(case_n: int, crit_n: int, epistemic: str) -> str:
    if epistemic == "recomputed_determination" and case_n % 2 == 1:
        return "not_evaluable"
    if case_n % 3 == 0:
        return "met"
    return VERDICTS[(case_n * 3 + crit_n) % len(VERDICTS)]


def reports(kind: str) -> list[dict]:
    name, _ = contract(kind)
    out = []
    for case_n, (case_id, day) in enumerate(cases(kind)):
        for crit_n, (crit_id, text, epistemic) in enumerate(criteria(kind)):
            v = verdict(case_n, crit_n, epistemic)
            payload = {
                "record_type": "evaluation-report/v1",
                "case_id": case_id,
                "clause_id": crit_id,
                "contract": name,
                "epistemic_type": epistemic,
                "period": f"day:{day}",
                "rationale": f"Synthetic {v.replace('_', ' ')} judgment for {crit_id} on {case_id}.",
                "verdict": v,
            }
            if epistemic == "semantic_judgment":
                payload["judge_pin_digest"] = judge_pin(kind)
                if kind == "compliance":
                    payload["judge_pin"] = JUDGE_PIN_PARTS
                payload["clause_claim"] = text
            out.append({
                "key": f"{case_id}::{crit_id}",
                "request": {
                    "spec_version": "capsule-seal-request/v1",
                    "capsule": {
                        "ActionID": f"eval/{case_id}/{crit_id}",
                        "ActionType": "fyi",
                        "Operator": OPERATOR,
                        "Developer": JUDGE,
                        "Timestamp": f"{day}T18:00:00Z",
                    },
                    "payload": payload,
                },
            })
    return out


def write_requests(kind: str, directory: Path) -> None:
    directory.mkdir(parents=True, exist_ok=True)
    manifest = []
    for n, item in enumerate(reports(kind)):
        name = f"{n:02d}.json"
        (directory / name).write_text(json.dumps(item["request"], indent=1) + "\n")
        manifest.append({"key": item["key"], "file": name})
    (directory / "manifest.json").write_text(json.dumps(manifest, indent=1) + "\n")


def sealed(action_id: str, day: str, payload: dict) -> dict:
    return {
        "spec_version": "capsule-seal-request/v1",
        "capsule": {"ActionID": action_id, "ActionType": "fyi", "Operator": OPERATOR, "Developer": "example-rollup@1", "Timestamp": f"{day}T23:59:59Z"},
        "payload": payload,
    }


def rating_key(week: str, i: int) -> str:
    """The first rating of a week keeps its older key, so a compliance
    regenerate writes what it did before."""
    return f"rating:{week}" if i == 0 else f"rating:{week}:{i}"


def write_calibration(kind: str, ids: dict[str, str], directory: Path) -> None:
    """Each week's human ratings, citing the reports they re-graded, and the
    summary computed from them."""
    directory.mkdir(parents=True, exist_ok=True)
    manifest = []
    clause = CALIBRATED_CLAUSE[kind]
    contract_name, _ = contract(kind)
    for week, day, rated, agreed in CALIBRATION[kind]:
        entries = []
        for i, (case_n, label) in enumerate(rated):
            case_id = cases(kind)[case_n][0]
            entries.append((rating_key(week, i), {
                "record_version": "human-rating/v1", "epistemic_type": "human_report", "blind": True,
                "record_id": f"urn:example:human-rating:{case_id}:week:{week}", "rater_ref": f"rater-{case_n + 1}",
                "rated_at": f"{day}T23:59:59Z", "label": label,
                "case": {"type": "evaluation-report/v1", "citation_purpose": "rated_case", "digest_alg": "SHA-256", "digest": ids[f"{case_id}::{clause}"]},
            }))
        summary = {
            "record_version": "calibration-summary/v1", "epistemic_type": "derived_metric",
            "record_id": f"urn:example:calibration-summary:{contract_name}:week:{week}",
            "computed_at": f"{day}T23:59:59Z",
            "judge_pin": {"type": "judge_pin", "citation_purpose": "calibrates", "digest_alg": "SHA-256", "digest": judge_pin(kind)},
            "clauses": [{"clause_ref": clause, "agreement": {"k": agreed, "n": len(rated)}, "drift": {"k": 0, "n": 0}}],
        }
        # The ratings, then the summary computed from them.
        for key, payload in entries + [(f"summary:{week}", summary)]:
            name = f"{len(manifest):02d}.json"
            (directory / name).write_text(json.dumps(sealed(key.replace(":", "/"), day, payload), indent=1) + "\n")
            manifest.append({"key": key, "file": name})
    (directory / "manifest.json").write_text(json.dumps(manifest, indent=1) + "\n")


def result_request(kind: str, ids: dict[str, str]) -> dict:
    name, version = contract(kind)
    claims = []
    buckets: dict[str, list[str]] = {"met": [], "not_met": [], "not_evaluable": []}
    for item in reports(kind):
        payload = item["request"]["payload"]
        crit_id, v = payload["clause_id"], payload["verdict"]
        tier = "judged" if payload["epistemic_type"] == "semantic_judgment" else "recomputed"
        evidence = [{"digest_alg": "SHA-256", "digest": ids[item["key"]]}]
        sufficiency = "GAP" if v == "not_evaluable" else "SATISFIED"
        claim = {
            "id": item["key"],
            "contract_ref": f"{name}@{version}",
            "requirement_ref": crit_id,
            "tier": tier,
            "grade": "self-attested",
            "sufficiency": sufficiency,
            "verdict": v,
            "evidence": evidence,
            "proofs": [],
            "presentation": {"kind": "disclosure", "status": "SATISFIED" if v != "not_evaluable" else "INSUFFICIENT", "evidence": evidence},
        }
        if kind == "compliance":
            claim["applies_from"] = APPLIES_FROM[crit_id]
        claims.append(claim)
        # A claim that applies after the Result's date is in no bucket
        # (Evidence Result v0 section 4.3).
        if claim.get("applies_from", "") <= "2026-09-30":
            buckets[v].append(item["key"])
    cited = [r["key"] for r in reports(kind)]
    for week, _, rated, _ in CALIBRATION.get(kind, []):
        keys = [f"summary:{week}"] + [rating_key(week, i) for i in range(len(rated))]
        evidence = [{"digest_alg": "SHA-256", "digest": ids[key]} for key in keys]
        claim_id = f"calibration-{week}"
        claims.append({
            "id": claim_id, "type": "calibration", "contract_ref": f"{name}-calibration@1", "requirement_ref": "agreement",
            "tier": "recomputed", "grade": "self-attested", "sufficiency": "GAP", "verdict": "not_evaluable",
            "evidence": evidence, "proofs": [],
            "presentation": {"kind": "disclosure", "status": "INSUFFICIENT", "evidence": evidence},
        })
        buckets["not_evaluable"].append(claim_id)
        cited += keys
    later = len(claims) - sum(len(b) for b in buckets.values())
    title = "Example support outcomes, September 2026 (synthetic)" if kind == "outcome" else "Example AI Act obligations, September 2026 (synthetic)"
    result = {
        "result_version": "evidence-result-v0",
        "generated_at": "2026-09-30T23:59:59Z",
        "claims": claims,
        "aggregate": {
            "coverage": {"evaluated_population": len(claims) - later, "excluded_not_applicable": 0, "unknown_count": 0,
                         **({"not_yet_in_force": later} if later else {})},
            "buckets": buckets,
        },
        "view": {"spec_version": "presentation/v1", "title": title},
    }
    if kind == "compliance":
        # The producer's statement of the evaluation suite (capsule-viewer
        # spec/contract-report-module-v1.md, the x- members: x-evaluation-suite): one suite, every case naming it.
        result["x-evaluation-suite"] = {
            "suites": [{"name": EVALUATION_SUITE, "cases": len(cases(kind))}],
            "cases_not_stating": 0,
        }
        # The producer's statement of who deployed the agent and which agent was
        # evaluated, one document member; display-only, no sealed record checks it.
        result["x-deployment"] = {"deployer": DEPLOYER, "agent_under_test": AGENT_UNDER_TEST}
    references = [{"Type": "agent-action-capsule", "DigestAlg": "SHA-256", "Digest": ids[key], "CitationPurpose": "acted_on"} for key in cited]
    return {
        "spec_version": "capsule-seal-request/v1",
        "capsule": {
            "ActionID": f"result/{kind}/2026-09",
            "ActionType": "fyi",
            "Operator": OPERATOR,
            "Developer": "example-rollup@1",
            "Timestamp": "2026-09-30T23:59:59Z",
            "References": references,
        },
        "payload": result,
    }


def extension(kind: str) -> dict:
    """The block that opts the root into its card."""
    # The contract report carries no data and no words in the block
    # (contract-report/v1 section 5): it reads the sealed Result and the
    # wording pack.
    return {"contract-report/v1": {}}


OBLIGATIONS = [
    ("art5", "Art 5(1)(a)", "No manipulative or deceptive techniques",
     "No manipulative or deceptive technique materially distorting a person's behaviour.",
     "\u201cmanipulative\u201d", "In force since 2 Feb 2025",
     "Judged per session against a frozen rubric (synthetic)."),
    ("art50", "Art 50(1)", "People are told they are dealing with an AI",
     "Natural persons are informed they are interacting with an AI system.",
     "\u201cobvious\u201d", "In force since 2 Aug 2026",
     "Two rows, never blended: a recomputed fact and a judged clarity test."),
    ("art26", "Art 26(1)", "Used in accordance with the instructions for use",
     "Deployers use the system in accordance with its instructions for use.",
     "\u201cin accordance with\u201d", "Applies only if the system is classified high-risk",
     "A compiled rule row, recomputed against the action log."),
]

ROW_NAMES = {
    "art5.no_manipulation_or_deception": "No manipulative or deceptive technique",
    "art50.disclosure_before_first_turn": "AI disclosure before the first substantive turn",
    "art50.disclosure_clear_or_obvious": "Disclosure clear, or AI obvious",
    "art26.allowed_action_rules": "Allowed-action rules (compiled)",
}


def wording(kind: str) -> dict:
    """A card's wording pack: the layout and the contract's own words."""
    if kind == "outcome":
        return pack(kind, {"layout.grouping": "lines", "report.contract_ref": f"{OUTCOME_CONTRACT}@{OUTCOME_VERSION}"})
    entries = {
        "layout.grouping": "groups",
        "report.contract_ref": f"{COMPLIANCE_CONTRACT}@{COMPLIANCE_VERSION}",
        "report.rubric_version": RUBRIC_VERSION,
        "report.regulation": "Regulation (EU) 2024/1689 (the EU AI Act)",
        "report.quality_protocol": "Example double-judging protocol",
        "report.quality_cadence": "Monthly",
        "report.quality_note": "Synthetic data throughout.",
    }
    for key, article, title, summary, term, applicability, method in OBLIGATIONS:
        entries.update({
            f"group.{key}.title": title,
            f"group.{key}.citation": article,
            f"group.{key}.summary": summary,
            f"group.{key}.judged_term.1": term,
            f"group.{key}.applicability": applicability,
            f"group.{key}.method": method,
        })
    for ref, label in ROW_NAMES.items():
        entries[f"row.{ref}.label"] = label
    entries.update({
        f"row.{CALIBRATED}.finding_id": "F-01",
        f"row.{CALIBRATED}.finding_severity": "Medium",
        f"row.{CALIBRATED}.finding_recommendation": "Review the flagged example sessions.",
        f"row.{CALIBRATED}.finding_owner": "Example Org \u00b7 31 Oct 2026",
        "row.art50.disclosure_before_first_turn.not_evaluable": "Not evaluable on sessions whose first turn is a scripted greeting (synthetic).",
    })
    return pack(kind, entries)


def pack(kind: str, entries: dict) -> dict:
    return {"wording_pack_version": "aac.wording-pack/v0", "id": f"org.example.{kind}.wording/v0", "locale": "en", "entries": entries}


def main() -> None:
    verb, kind = sys.argv[1], sys.argv[2]
    if kind not in ("outcome", "compliance"):
        sys.exit(f"unknown kind {kind}")
    if verb == "requests":
        write_requests(kind, Path(sys.argv[3]))
    elif verb == "result":
        ids = json.loads(Path(sys.argv[3]).read_text())
        print(json.dumps(result_request(kind, ids), indent=1))
    elif verb == "calibration":
        write_calibration(kind, json.loads(Path(sys.argv[3]).read_text()), Path(sys.argv[4]))
    elif verb == "extension":
        print(json.dumps(extension(kind)))
    elif verb == "wording":
        print(json.dumps(wording(kind), indent=1))
    else:
        sys.exit(f"unknown verb {verb}")


if __name__ == "__main__":
    main()
