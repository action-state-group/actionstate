#!/usr/bin/env bash
# closed_day_book.sh -- B1 and B2 of demo/DEMO.md in one step, with the 50 tau2 cases committed on a day
# that has ended, so scripts/report.sh can judge them today (it refuses a day that has not ended).
#
#   demo/quickstart/closed_day_book.sh RESULTS_FILE WORK_DIR
#
# RESULTS_FILE is a tau2 airline results file (DEMO.md B2's $RES). WORK_DIR is a new folder for the keys and the
# store; the profile is `airlinedemo`, as in DEMO.md. The last line printed is `DAY=YYYY-MM-DD`: the closed day
# (the Wednesday of last week) to pass to report.sh --date.
#
# `capsulectl book backfill run` stamps the import with the wall clock and has no clock flag, so the pass runs
# in a scratch profile and tests/bookfixture seeds its import record into the book at the closed day, as
# tests/fresh_env_outcomes.sh does. Needs go (builds tests/bookfixture), jq, capsulectl with the capsulectl-book
# plugin, and python3 with the repository's requirements.txt installed (rfc8785).
set -euo pipefail
[[ $# -eq 2 ]] || { echo "usage: closed_day_book.sh RESULTS_FILE WORK_DIR" >&2; exit 2; }
EC=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
[[ -f $1 ]] || { echo "closed_day_book.sh: no results file at $1" >&2; exit 1; }
RES=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
mkdir -p "$(dirname "$2")"
work=$(cd "$(dirname "$2")" && pwd)/$(basename "$2")   # absolute: the script changes directory to build the fixture
CTL=${CAPSULECTL:-capsulectl}
python3 -c 'import rfc8785' 2>/dev/null || { echo "closed_day_book.sh: python3 lacks rfc8785; install requirements.txt into the venv first (DEMO.md Prerequisites)" >&2; exit 1; }
[[ ! -e $work ]] || { echo "closed_day_book.sh: $work exists; give a new folder" >&2; exit 1; }
profiles=${XDG_CONFIG_HOME:-$HOME/.config}/capsule/profiles
fail() { echo "closed_day_book.sh: $*" >&2; exit 1; }
# Never delete a profile this script did not make: the book is `airlinedemo`, and the import pass runs in `tau2-pass`.
for name in airlinedemo tau2-pass; do
  [[ ! -e $profiles/$name.yaml ]] || fail "the profile $name already exists ($profiles/$name.yaml); remove it yourself if it is a leftover of an earlier run"
done
umask 077
mkdir -p "$work"
trap 'rm -f "$profiles/tau2-pass.yaml"' EXIT   # the scratch profile is this script's own
(cd "$EC/tests/bookfixture" && go build -o "$work/bookfixture" .)
$CTL key generate --output "$work/producer.seed" >"$work/producer.json"
$CTL key generate --output "$work/checkpoint.seed" >"$work/checkpoint.json"
$CTL profile create --name airlinedemo --type jsonl --jsonl-path "$work/store" \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
  --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
# shellcheck source=tests/tau2_book.sh
source "$EC/tests/tau2_book.sh"
TAU2_REPO=$EC
day=$(python3 -c 'import datetime as d; t=d.date.today(); m=t-d.timedelta(days=t.weekday()+7); print(m+d.timedelta(days=2))')
tau2_pass_scratch "$CTL" "$work/bookfixture" "$RES" "$work" "${day}T12:00:00Z" 50
mkdir -p "$work/cases"
requests=("$work/tau2/requests"/task-*.json)   # the glob is sorted and keeps names with spaces whole
[[ ${#requests[@]} -ge 50 ]] || fail "the reader made only ${#requests[@]} seal requests"
for request in "${requests[@]:0:50}"; do
  $CTL seal --profile airlinedemo --request "$request" --output "$work/cases/$(basename "$request")" >/dev/null
done
"$work/bookfixture" seed --store "$work/store" --log-id tau2-airline --operator tau2-demo --namespace tau2 \
  --signing-key-file "$work/producer.seed" --checkpoint-key-file "$work/checkpoint.seed" --at "${day}T12:00:00Z" \
  --import-record "$work/tau2/import-record.json" "$work/cases"/*.json
$CTL store init --profile airlinedemo >/dev/null
listed=$($CTL cll list --profile airlinedemo --limit 1000 | jq '[.entries[] | select(.record_type=="published_capsule")] | length')
[[ "$listed" -eq 50 ]] || fail "capsulectl lists $listed cases, not 50"
echo "50 cases in the book airlinedemo, committed on $day"
echo "DAY=$day"
