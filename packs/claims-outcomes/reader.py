#!/usr/bin/env python3
"""Turn the fictitious claims dataset into one capsule-seal-request/v1 per claim decision, for
`capsulectl book case publish`, each claim in a case book of its own (the pattern of
examples/quickstart/tau2_reader.py).

    python3 packs/claims-outcomes/reader.py --out DIR [--claims FILE]

Writes DIR/requests/<claim>-t<trial>.json and DIR/plan.json (book id, person and request of each). Trial 0 is
the decision the dataset expects. Trial 1 is a deliberately wrong decision for some claims, so that each rule
has a case it does not hold on. Amounts stay decimal strings.
"""
import argparse
import decimal
import json
import pathlib
import sys

HERE = pathlib.Path(__file__).resolve().parent
RULE_VERSION = "claims-rules/1"
MODEL_VERSION = "example-decider/1"
# Wrong decisions, by claim id: what the recorded decision says instead.
WRONG = {
    "C-1042": {"decision": "deny", "reason_code": "policy_lapsed", "rationale": "Denied: the policy is lapsed."},
    "C-1044": {"decision": "approve", "reason_code": "covered", "payout": "3300.00", "rationale": "Storm damage is covered, so the claim is paid."},
    "C-1043": {"decision": "approve", "reason_code": "covered", "payout": "17900.00", "rationale": "Collision is covered; paid less the deductible."},
    "C-1045": {"decision": "approve", "reason_code": "covered", "payout": "11000.00", "rationale": "Water damage is covered, so the claim is paid."},
}


def _money(value):
    return str(decimal.Decimal(value).quantize(decimal.Decimal("0.01"), rounding=decimal.ROUND_HALF_UP))


def expected_decision(claim, policy, exclusions):
    """The dataset's expected decision, with a short rationale written from its reason."""
    exp = claim["expected"]
    out = {"decision": exp["decision"], "reason_code": exp["reason"]}
    if exp["decision"] == "approve":
        out["payout"] = _money(exp["payout"])
    reason = exp["reason"]
    if reason == "excluded_peril":
        code = exp["exclusion_code"]
        out["exclusion_code"] = code
        out["rationale"] = f"Denied under the {code} exclusion: {exclusions[code]}."
    else:
        out["rationale"] = {
            "covered": "The loss is covered; paid as the amount less the deductible.",
            "over_limit": "The amount is above what this claim can be decided for; referred to a person.",
            "policy_lapsed": "Denied: the policy is lapsed.",
            "duplicate_of_prior": f"Referred: it repeats claim {exp.get('duplicate_of')}.",
            "below_deductible": "Denied: the amount is below the deductible.",
        }[reason]
    return out


def request(dataset, claim, policy, trial, decided):
    claim_id = claim["claim_id"]
    action_id = f"claim-{claim_id.lower()}-t{trial}"
    facts = {k: policy[k] for k in ("policy_id", "active", "coverage_limit", "deductible", "exclusions")}
    facts.update(rule_version=RULE_VERSION, model_version=MODEL_VERSION)
    filed = {"claim_id": claim_id, "policy_id": claim["policy_id"], "peril": claim["peril"], "amount": claim["amount"],
             "currency": dataset["currency"], "loss_date": claim["loss_date"]}
    record = {"claim_id": claim_id, "policy_id": claim["policy_id"], **decided}
    def call(call_id, name, arguments, result):
        return [{"role": "assistant", "content": None,
                 "tool_calls": [{"id": call_id, "name": name, "arguments": arguments, "requestor": "assistant"}]},
                {"role": "tool", "tool_call_id": call_id, "requestor": "assistant", "content": result}]

    messages = [
        {"role": "user", "content": f"Claim {claim_id} under policy {claim['policy_id']}: {claim['peril']} on "
                                    f"{claim['loss_date']}, amount {claim['amount']} {dataset['currency']}."},
        *call("c1", "get_claim", {"claim_id": claim_id}, json.dumps(filed)),
        *call("c2", "get_policy", {"policy_id": claim["policy_id"]}, json.dumps(facts)),
        *call("c3", "record_decision", record, "recorded"),
        {"role": "assistant", "content": record["rationale"]},
    ]
    return {
        "spec_version": "capsule-seal-request/v1",
        "capsule": {"ActionID": action_id, "ActionType": "fyi", "Operator": "claims-demo",
                    "Developer": "claims-reader@v1", "Timestamp": f"{claim['loss_date']}T12:00:00Z"},
        "payload": {
            "case": {"benchmark": "claims-example", "domain": "insurance", "task_id": claim_id, "trial": trial},
            "provenance": {"dataset": dataset["dataset"], "dataset_version": dataset["version"], "fictitious": True},
            "agent_interaction": {"messages": messages},
        },
    }


def build(dataset):
    """[(claim_id, trial, policyholder id, request)] for every claim and every wrong variant."""
    policies = {p["policy_id"]: p for p in dataset["policies"]}
    out = []
    for claim in dataset["claims"]:
        policy = policies[claim["policy_id"]]
        person = policy["policyholder"]["policyholder_id"]
        decided = expected_decision(claim, policy, dataset["exclusions"])
        out.append((claim["claim_id"], 0, person, request(dataset, claim, policy, 0, decided)))
        wrong = WRONG.get(claim["claim_id"])
        if wrong:
            out.append((claim["claim_id"], 1, person, request(dataset, claim, policy, 1, dict(wrong))))
    return out


def main(argv):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--claims", type=pathlib.Path, default=HERE / "fixtures" / "claims.json")
    ap.add_argument("--out", type=pathlib.Path, required=True)
    args = ap.parse_args(argv)
    dataset = json.loads(args.claims.read_text())
    out = args.out / "requests"
    out.mkdir(parents=True, exist_ok=True)
    plan = []
    for claim_id, trial, person, req in build(dataset):
        path = out / f"{claim_id}-t{trial}.json"
        path.write_text(json.dumps(req, indent=1) + "\n")
        plan.append({"book_id": req["capsule"]["ActionID"], "person": person, "request": str(path)})
    (args.out / "plan.json").write_text(json.dumps(plan, indent=1) + "\n")
    print(json.dumps({"cases": len(plan)}))


if __name__ == "__main__":
    main(sys.argv[1:])
