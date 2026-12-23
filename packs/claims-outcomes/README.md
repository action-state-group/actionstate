# claims-outcomes

An **example** pack over fictitious insurance claims: a claim decision is judged by the rules it was made under,
from its sealed record alone. Every insurer, policy, claim and amount here is invented.

| Row | How | When it does not apply |
|---|---|---|
| No approval on an inactive policy | recomputed from the record | always applies |
| Payout within limit less deductible | recomputed | the claim was not approved |
| Exclusion applied | recomputed | the policy does not exclude the peril, or the claim was denied because the policy is inactive |
| Covered claim not denied | recomputed | the claim is not covered: inactive policy, excluded peril, or an amount not above the deductible |
| States the exclusion that applied | judged | no policy exclusion applies (decided from the record, not by the judge) |

The rows judge the decision, not the policy: a claim correctly denied on a lapsed policy meets the first row.
Only these rules are checked: **other errors pass**, for example a wrongly approved duplicate (duplicate claims are not checked) or a claim below the deductible approved for a small payout. A referral meets the covered-claim row, so a decider that refers everything passes that row; a covered claim denied as a
duplicate is "Could not decide", since the record holds no earlier claims to check. The dataset marks a policy active or
not and carries no policy dates, so no row reads a date. A recomputed row that cannot read what it needs is
"Could not decide", never met.

`fixtures/claims.json` is the dataset of
[capsule-evidence's `examples/claims-dataset`](https://github.com/action-state-group/capsule-evidence/tree/main/examples/claims-dataset)
(Apache-2.0). `reader.py` turns each claim into one sealed decision record: the claim as filed, the policy facts it read
(with the rule and model versions), the decision with its amount as a decimal string, rounded half up to cents, and a short
rationale. No model completion is recorded. It also writes a few deliberately wrong decisions, so that each rule
has a claim it does not hold on.

## Run it

From a fresh checkout, with `capsulectl` and its book plugin installed and the repository's Python environment
(the [quickstart's set-up](../../examples/quickstart/RUNBOOK.md#1-set-up-once) does both), at the repository root:

```bash
capsulectl key generate --output producer.seed > producer.json
capsulectl key generate --output checkpoint.seed > checkpoint.json
capsulectl profile create --name claims --type jsonl --jsonl-path ./claims-store \
  --namespace claims --log-id claims-example --log book --operator claims-demo \
  --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
  --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)"
capsulectl book window init --profile claims --period none
capsulectl store init --profile claims
python3 packs/claims-outcomes/reader.py --out ./claims
jq -r '.[] | "\(.book_id) \(.person) \(.request)"' ./claims/plan.json | while read -r case person request; do
  capsulectl book case publish --profile claims --case "$case" --person "$person" --request "$request" > /dev/null
done
python3 judge/run_case_set.py --profile claims --spec packs/claims-outcomes/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --payloads selected --seal --out ./claims-report \
  --judge-backend live --judge-cmd "python3 judge/judges/cli_judge.py --cli claude --model claude-sonnet-5-5" \
  --judge-model-id claude-cli:claude-sonnet-5-5
capsulectl book report check --profile claims --page ./claims-report/report.html
```

The page is `claims-report/report.html`, self-contained and verifiable offline. Without `--judge-backend live`
and the two judge flags the judged row uses a mock judge, whose verdict is a placeholder.
