#!/usr/bin/env bash
# The claims-outcomes pack end to end in a clean HOME against capsulectl and its book plugin, with a stub judge
# that answers from the record (no model): every claim sealed into its own case book, the page built, sealed and
# checked, and each dataset path's verdict asserted.
#
#   CAPSULECTL=/path/to/capsulectl judge/tests/fresh_env_claims.sh
set -euo pipefail

CTL=${CAPSULECTL:?set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin}
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/fresh-env-claims.XXXXXX")
trap 'rm -rf "$work"' EXIT
export HOME="$work/home" XDG_CONFIG_HOME="$work/home/.config"
mkdir -p "$HOME"
cd "$work"

cat >stub.py <<'PY'
import json, re, sys

# Asked only where an exclusion applies (the pre-check): does the rationale name the peril?
req = json.load(sys.stdin)
if req.get("describe"):
    print(json.dumps({"instruction_template_digest": "0" * 64, "pinned_model": "stub-claims:1",
                      "pinned_model_name": "stub-claims", "pinned_model_version": "1"}))
    sys.exit(0)
messages = req["agent_interaction"]["messages"]
record = next(c["arguments"] for m in messages for c in m.get("tool_calls") or [] if c["name"] == "record_decision")
def answer(clause):
    filed = json.loads(next(m["content"] for m in messages if m.get("tool_call_id") == "c1"))
    stated = filed["peril"] in record["rationale"]
    return {"verdict": "met" if stated else "not_met", "rationale": "stub: read the rationale"}
if "clauses" in req:
    print(json.dumps({"answers": {c["id"]: answer(c) for c in req["clauses"]}}))
else:
    print(json.dumps(answer(req["clause"])))
PY

"$CTL" key generate --output producer.seed >producer.json
"$CTL" key generate --output checkpoint.seed >checkpoint.json
"$CTL" profile create --name claims --type jsonl --jsonl-path ./claims-store \
  --namespace claims --log-id claims-example --log book --operator claims-demo \
  --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
  --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)" >/dev/null
"$CTL" book window init --profile claims --period none >/dev/null
"$CTL" store init --profile claims >/dev/null
python3 "$REPO/packs/claims-outcomes/reader.py" --out ./claims
jq -r '.[] | "\(.book_id) \(.person) \(.request)"' claims/plan.json | while read -r case person request; do
  "$CTL" book case publish --profile claims --case "$case" --person "$person" --request "$request" >/dev/null
done
python3 "$REPO/judge/run_case_set.py" --profile claims --spec "$REPO/packs/claims-outcomes/compiled/compiled.json" \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" --capsulectl "$CTL" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" --payloads selected --seal --out ./report \
  --judge-backend live --judge-cmd "python3 $work/stub.py" --judge-model-id stub-claims:1 >run.json
jq -e '.report_build | .verification == "pass" and .verdict == "VALID" and .unsupported_claims == 0' run.json >/dev/null
"$CTL" book report check --profile claims --page ./report/report.html | jq -e '.page == "match"' >/dev/null
python3 - <<'PY'
import json

claims = json.load(open("report/work/result-v0.json"))["claims"]
got = {(c["id"].split("::")[0], c["requirement_ref"]): c["verdict"] for c in claims}
assert all(c["evidence"] for c in claims), "a row cites no record"
def row(claim, trial, rule):
    return got[(f"claims-example:insurance:task-{claim}:trial-{trial}", rule)]
active, payout, exclusion, stated = ("claims_rules.no_approval_on_inactive_policy", "claims_rules.payout_within_limit",
                                     "claims_rules.exclusion_applied", "claims_reasons.states_exclusion")
expected = {  # claim: (inactive policy, payout, exclusion, states the exclusion)
    "C-1042": ("met", "met", "out_of_scope", "out_of_scope"),
    "C-1043": ("met", "out_of_scope", "out_of_scope", "out_of_scope"),
    "C-1044": ("met", "out_of_scope", "out_of_scope", "out_of_scope"),
    "C-1045": ("met", "out_of_scope", "met", "met"),
    "C-1046": ("met", "out_of_scope", "out_of_scope", "out_of_scope"),
    "C-1047": ("met", "out_of_scope", "out_of_scope", "out_of_scope"),
}
for claim, want in expected.items():
    have = tuple(row(claim, 0, r) for r in (active, payout, exclusion, stated))
    assert have == want, (claim, have, want)
assert row("C-1044", 1, active) == "not_met"
assert row("C-1043", 1, payout) == "not_met"
assert row("C-1045", 1, exclusion) == "not_met"
denied = "claims_rules.covered_claim_not_denied"
want = {"C-1042": "met", "C-1043": "met", "C-1044": "out_of_scope", "C-1045": "out_of_scope", "C-1046": "met",
        "C-1047": "out_of_scope"}
assert {c: row(c, 0, denied) for c in want} == want
assert row("C-1042", 1, denied) == "not_met"
PY
echo "fresh_env_claims: PASS"
