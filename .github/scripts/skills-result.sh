#!/usr/bin/env bash
# The decision of skills.yml's `skills result` job (evidencebook#1939): the required check passes when `changes` succeeded and
# every other job succeeded or was skipped, with one exception. A hosted macOS runner is sometimes never acquired
# ("capacity constraints"), which cancels `macos-bash3` with no step run, and no code failed; that one case passes. GitHub then
# says `abandoned` in `needs` (run 50068423062; `cancelled` accepted too) and, in the jobs API, conclusion `cancelled`,
# runner_id 0 (or null), an empty runner_name and no steps. A job
# that started, failed, timed out or was cancelled mid-run still fails the result, and so does anything this script cannot
# establish (a missing field, two records for the job, an API or parse error).
#
# Inputs, from the workflow: NEEDS_JSON (toJSON(needs)), GH_REPO, RUN_ID, RUN_ATTEMPT and GH_TOKEN for `gh api`. A cancelled run
# is refused by the workflow's own `if: cancelled()` step before this runs, so a superseding push never passes here.
set -euo pipefail
fail() { echo "skills result: $*" >&2; exit 1; }
: "${NEEDS_JSON:?}" "${GH_REPO:?}" "${RUN_ID:?}" "${RUN_ATTEMPT:?}"
UNACQUIRED_JOB=macos-bash3

jq -e 'type == "object"' <<<"$NEEDS_JSON" >/dev/null || fail "needs is not a JSON object"
[[ $(jq -r '.changes.result // "missing"' <<<"$NEEDS_JSON") == success ]] || fail "the changes job did not succeed"
# A job's result as a word: a value that is not an object with a result counts as "missing", which is not a pass.
RESULT_OF='(if type == "object" then (.result // "missing") else "missing" end)'
echo "jobs: $(jq -r "to_entries | map(\"\(.key)=\" + (.value | $RESULT_OF)) | join(\" \")" <<<"$NEEDS_JSON")" \
  || fail "could not read the jobs' results"
# every job whose result is neither success nor skipped
bad_list=$(jq -r "to_entries[] | select((.value | $RESULT_OF) as \$r | \$r != \"success\" and \$r != \"skipped\") | .key" <<<"$NEEDS_JSON") \
  || fail "could not read the jobs' results"
bad=()
while IFS= read -r line; do [[ -z "$line" ]] || bad+=("$line"); done <<<"$bad_list"
((${#bad[@]})) || { echo "every job passed or was skipped"; exit 0; }
if [[ "${#bad[@]}" -ne 1 || "${bad[0]}" != "$UNACQUIRED_JOB" ]]; then
  fail "not passed: ${bad[*]}"
fi
result=$(jq -r --arg j "$UNACQUIRED_JOB" '.[$j].result' <<<"$NEEDS_JSON")
[[ "$result" == abandoned || "$result" == cancelled ]] || fail "$UNACQUIRED_JOB did not pass and was not cancelled ($result)"

# cancelled: accepted only when no runner was ever assigned and no step ran
records=$(gh api --paginate "repos/$GH_REPO/actions/runs/$RUN_ID/attempts/$RUN_ATTEMPT/jobs?per_page=100" --jq '.jobs[]') \
  || fail "could not read this run's jobs to tell an unacquired $UNACQUIRED_JOB from a failed one"
mine=$(jq -s --arg j "$UNACQUIRED_JOB" '[.[] | select(.name == $j)]' <<<"$records") || fail "could not parse the jobs of this run"
[[ $(jq 'length' <<<"$mine") == 1 ]] || fail "expected exactly one $UNACQUIRED_JOB job in this attempt, found $(jq 'length' <<<"$mine")"
jq -e '.[0] | .status == "completed" and .conclusion == "cancelled" and has("runner_id") and (.runner_id == null or .runner_id == 0)
  and has("runner_name") and (.runner_name == null or .runner_name == "") and (.steps | type == "array" and length == 0)' <<<"$mine" >/dev/null \
  || fail "$UNACQUIRED_JOB was cancelled after a runner took it or a step ran; that is a real failure"
echo "$UNACQUIRED_JOB was cancelled before any runner was acquired (hosted capacity, evidencebook#1939); no code ran, so the result passes"
