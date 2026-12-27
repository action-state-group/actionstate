#!/usr/bin/env bash
# Fresh-environment test for the outcomes adjudicator on a case shelf (evidencebook-skills#833): the nine
# clauses of a small test pack (the airline pack's compiled rules under an id of its own, with its
# switches off and no published contract, made in the work folder), judge/judges/jev_judge.py as the --judge-cmd and
# judge/rollup_day.py's all-required rollup, end to end with a clean HOME, over all 50 trial-0 claude-3-7-sonnet
# airline tickets, each imported as its own case book with its conversation replayed onto one ended day.
#
# judge/tests/fresh_env.sh's sibling: that one covers the single-clause contract and the weekly-blind-expert skill; this
# one the daily skill judging all nine clauses at 50 cases, every capsule verifying and every bundle passing.
#
# The fare rules row is read by capsule-engine before the judge in both packs.
#
# Then the compiled airline-support-outcomes pack (packs/airline-support-outcomes/compiled) runs on a second
# profile, through the paths the test pack never takes: out_of_scope answers (the pack's out_of_scope_verdict
# switch), never_out_of_scope clauses that are never offered it, a min_confidence threshold (a recompiled variant at
# 0.95, above the mock's 0.9), a recomputed clause, and pin and pack_source_digest scoping in the rollup (each pack's
# rollup counts the other's reports as excluded, never combines them).
#
#   judge/tests/fresh_env_outcomes.sh [LOG_FILE]
#
# Environment:
#   CAPSULECTL     a capsulectl binary that loads the capsulectl-book plugin (required; CAPSULECTL_PLUGIN_ROOTS
#                  names the plugin's folder when it is not on a default root)
#   CASES          how many tau2 airline tickets to import (default: 50, the file's whole trial-0 set)
#   AIRLINE_CASES  how many of them the airline-support-outcomes phase judges (default: 12)
#
# Needs Go (it builds tests/aacverify). No model runs anywhere: JEV_JUDGE_BACKEND=mock makes
# judge/judges/jev_judge.py a deterministic hash-of-request stand-in (its own docstring says so).
set -euo pipefail

CTL=${CAPSULECTL:?set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin}
CASES=${CASES:-50}
AIRLINE_CASES=${AIRLINE_CASES:-12}
CRITERIA=9
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
export JEV_JUDGE_BACKEND=mock
JUDGE="python3 $REPO/judge/judges/jev_judge.py"
MODEL="jev-1.13.0 (mock backend, no model read the conversation)"

work=$(mktemp -d "${TMPDIR:-/tmp}/fresh-env.XXXXXX")
# BEGIN work-dir cleanup (checked by judge/tests/test_fresh_env_cleanup.sh)
# This run's own folder, the default log inside it included, is removed on every exit path (success, failure, INT, TERM, HUP).
# Signal the process group, as Ctrl-C does: bash runs a trap only when its current foreground command ends, so a signal to the shell alone waits for it.
# KEEP_WORK=1 keeps it and prints its path; pass LOG_FILE to keep the log without the folder.
# Before it removes the folder it closes stdout and stderr and waits (at most TEE_WAIT_TENTHS tenths of a second, default 100) for the tee
# that holds the log, so a caller reading the log after the script returns sees all of it (#2148); a tee still running then is reported and a
# would-be success becomes exit 1.
exec 3>&2
cleanup_work() { # [STATUS], default the status the shell is exiting with
  local rc=${1:-$?}
  trap '' INT TERM HUP # ignored, not reset: a signal landing now must not kill the cleanup (#1022)
  trap - EXIT
  if [[ -n "${tee_pid:-}" ]]; then
    exec >&- 2>&- # tee sees end of input; this function's own messages go to fd 3
    local waited=0 limit=${TEE_WAIT_TENTHS:-100}
    if [[ $limit =~ ^[0-9]+$ ]]; then limit=$((10#$limit)); else limit=100; fi # a bad value must not abort the cleanup under set -e; 08 is decimal
    while kill -0 "$tee_pid" 2>/dev/null && ((waited < limit)); do
      sleep 0.1 || break # a failing sleep must not abort the cleanup either: the timeout check below still runs
      waited=$((waited + 1))
    done
    if kill -0 "$tee_pid" 2>/dev/null; then
      printf 'cleanup: the log is incomplete, tee still running\n' >&3 || true
      ((rc != 0)) || rc=1
    fi
  fi
  if [[ "${KEEP_WORK:-}" == 1 ]]; then
    printf 'KEEP_WORK=1: kept %s\n' "$work" >&3 || true
  else
    chmod -R u+w "$work" 2>/dev/null || true # the Go module cache is read-only
    rm -rf "$work" || printf 'cleanup: could not remove %s\n' "$work" >&3 || true
  fi
  exit "$rc"
}
trap cleanup_work EXIT
trap 'cleanup_work 130' INT
trap 'cleanup_work 143' TERM
trap 'cleanup_work 129' HUP
# END work-dir cleanup
log=${1:-$work/fresh-env-outcomes.log}
# tee ignores INT and TERM so a signal to the process group does not close the pipe before the cleanup trap has run (a write to it would be SIGPIPE)
exec > >(trap "" INT TERM HUP; exec tee "$log") 2>&1
tee_pid=$!
start=$(date +%s)
step() { printf '\n== %s ==\n(%s s into the run)\n' "$*" "$SECONDS"; }
fail() { printf 'FRESH-ENV-OUTCOMES: FAIL -- %s\n' "$*"; exit 1; }

# parallel_verify MODE: capsulectl get + verify (MODE id: items are capsule ids) or verify alone (MODE file: items are capsule
# files), one item per line on stdin, VERIFY_JOBS at a time (default 8; one process pair per capsule took 193 s of the run
# in series, evidencebook#2073). Prints "ok" per verified capsule and "FAIL <what>" per failure, and fails when any did,
# so the caller counts and names them as the serial loop did.
parallel_verify() {
  local items
  items=$(cat)
  [[ -n "$items" ]] || return 0  # GNU xargs would run once on empty input
  export CTL work
  # NUL-delimited: a path with a space or a quote is one item
  printf '%s\n' "$items" | tr '\n' '\0' | xargs -0 -P "${VERIFY_JOBS:-8}" -n 1 bash -c '
    mode=$1 item=$2
    if [[ "$mode" == id ]]; then
      f="$work/verify-$item-$$.json"
      "$CTL" get --profile tau2 --capsule-id "$item" --raw --output "$f" >/dev/null || { echo "FAIL capsule $item cannot be read"; exit 1; }
      what="capsule $item"
    else
      f=$item what="Close $item"
    fi
    "$CTL" verify --profile tau2 --capsule "$f" >/dev/null || { echo "FAIL $what does not verify"; exit 1; }
    echo ok' _ "$1"
}

export GOPATH=$work/home/go GOCACHE=$work/home/.cache/go-build GOMODCACHE=$work/home/go/pkg/mod GOWORK=off
export HOME=$work/home XDG_CONFIG_HOME=$work/home/.config XDG_STATE_HOME=$work/home/.local/state
mkdir -p "$XDG_CONFIG_HOME" "$work/bin"
"$CTL" book case list --help >/dev/null 2>&1 || fail "$CTL has no \`book case list\` (capsulectl-book plugin missing or too old)"
"$CTL" --version
(cd "$REPO/judge/tests/aacverify" && go build -o "$work/bin/aacverify" .)
# capsule-engine, built from this checkout, reads within_fare_rules before the judge (actionstate#1803)
(cd "$REPO/engine/go" && go build -o "$work/bin/capsule-engine" ./cmd/capsule-engine)
export CAPSULE_ENGINE=$work/bin/capsule-engine
printf 'work dir: %s\nclean HOME: %s\nstarted: %s\ncases: %s\n' "$work" "$HOME" "$(date -u +%FT%TZ)" "$CASES"

step "a venv with the scripts' requirements (jevals for jev_judge.py, pyyaml for pack_compile.py, rfc8785)"
python3 -m venv "$work/venv" >/dev/null
PIP_RETRY_PYTHON="$work/venv/bin/python" bash "$REPO/.github/scripts/pip-install-retry.sh" --quiet -r "$REPO/scripts/skills-requirements.txt"
export PATH="$work/venv/bin:$PATH"
python3 -c "import jevals; print('jevals', __import__('importlib.metadata', fromlist=['version']).version('jevals'))"
cd "$REPO"

# profile NAME: a book profile with its own store (each its own case shelf), on the run's keys.
"$CTL" key generate --output "$work/producer.seed" >"$work/producer.json"
"$CTL" key generate --output "$work/checkpoint.seed" >"$work/checkpoint.json"
profile() {
  "$CTL" profile create --name "$1" --type jsonl --jsonl-path "$work/store-$1" \
    --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
    --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
    --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
  "$CTL" store init --profile "$1" >/dev/null
}
# daily PROFILE SPEC OUT, rollup PROFILE SPEC OUT: the two scripts as the cron and report.sh run them.
daily() {
  python3 judge/run_daily.py --profile "$1" --spec "$2" --capsulectl "$CTL" --judge-cmd "$JUDGE" \
    --judge-model-id "$MODEL" --date "$day" --out "$3"
}
rollup() {
  python3 judge/rollup_day.py --profile "$1" --spec "$2" --capsulectl "$CTL" --judge-cmd "$JUDGE" \
    --judge-model-id "$MODEL" --generated-at "${day}T23:59:59Z" --out "$3"
}
shelf_state() {
  "$CTL" book case list --profile "$1" | jq -c '[.cases[] | [.case, .records]]'
  "$CTL" cll list --profile "$1" --all --limit 1000 | jq '.entries | length'
}

day=$(python3 -c 'import datetime as d; t=d.datetime.now(d.timezone.utc).date(); print(t - d.timedelta(days=t.weekday() + 5))')
printf 'tickets replayed onto %s (an ended day)\n' "$day"
# shellcheck source=judge/tests/tau2_book.sh
source "$REPO/judge/tests/tau2_book.sh"
TAU2_REPO=$REPO
RESULTS=$REPO/examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json

step "a tau2 profile: all $CASES trial-0 claude-3-7-sonnet airline tickets, one case book each, on $day"
profile tau2
tasks=$(tau2_tasks "$RESULTS" "$CASES")
tau2_pass "$CTL" tau2 "$(tau2_retime "$RESULTS" "$tasks" "$day" 0 "$work/retimed.json")" "$work" --tasks "$tasks"
[[ $(jq '.conversations | length' "$work/tau2/plan.json") -eq "$CASES" ]] || fail "the reader planned fewer than CASES=$CASES tickets (the file's trial-0 count is the ceiling)"
tau2_publish "$CTL" tau2 "$work"

SPEC=$work/test-pack.json
python3 - packs/airline-support-outcomes/compiled/compiled.json "$SPEC" <<'PYEOF'
import json, sys
spec = json.load(open(sys.argv[1]))
del spec["contract_ref"], spec["pack_source_digest"]
spec["contract"] = "outcomes-test/v1"
spec["switches"] = dict.fromkeys(spec["switches"], False)
json.dump(spec, open(sys.argv[2], "w"))
PYEOF
expected_reports=$((CASES * CRITERIA))
step "daily-judge-and-close for $day: all nine clauses, jev_judge.py (mock backend)"
daily tau2 "$SPEC" "$work/runs" | tee "$work/daily.json"
[[ $(jq '.reports | length' "$work/daily.json") -eq "$expected_reports" ]] || fail "not nine reports per case ($expected_reports expected)"
[[ $(jq '.closes | length' "$work/daily.json") -eq "$CASES" ]] && jq -e 'all(.closes[]; .already_closed == false)' "$work/daily.json" >/dev/null \
  || fail "not one new Close per case book"
# Each Close window holds the case's root, import record and conversation, all committed at the case's stated day
# (a backfill, evidencebook#1325), and the run log says so rather than leaving it to read as live traffic.
jq -e --argjson n "$CASES" '.window_records == 3 * $n and .window_backfilled == 3 * $n
                            and all(.closes[]; .window == [1, 3] and .window_records == 3 and .window_backfilled == 3)' \
  "$work/daily.json" >/dev/null || fail "a Close window is not the case's three backfilled records: $(jq -c '[.closes[] | [.window, .window_records, .window_backfilled]]' "$work/daily.json")"
printf '%s cases x %s clauses = %s clause reports sealed, %s Closes, each over 3 backfilled records\n' "$CASES" "$CRITERIA" "$expected_reports" "$CASES"

step "daily-judge-and-close again for $day: nothing new is sealed"
shelf_state tau2 >"$work/state-before"
daily tau2 "$SPEC" "$work/runs" >"$work/daily-again.json"
shelf_state tau2 >"$work/state-after"
jq -e 'all(.closes[]; .already_closed) and .reports_new == 0' "$work/daily-again.json" >/dev/null || fail "a second run sealed a Close or a report"
diff <(jq -c .reports "$work/daily.json") <(jq -c .reports "$work/daily-again.json") >/dev/null || fail "a second run gives different reports"
diff "$work/state-before" "$work/state-after" >/dev/null || fail "a second run added records"
printf 're-run: same %s reports, same Closes, no record added to any book\n' "$expected_reports"

step "the all-required rollup over every case's nine sealed reports (judge/rollup_day.py, reading the shelf)"
rollup tau2 "$SPEC" "$work/runs/rollup" | tee "$work/rollup-summary.json"
jq -e ".cases_complete == $CASES and (.cases_incomplete | length) == 0" "$work/rollup-summary.json" >/dev/null \
  || fail "rollup did not find all $CASES cases complete with nine reports each"
printf 'rollup: %s cases judged, %s complete (nine of nine), %s resolved (all nine met)\n' \
  "$(jq -r .cases_judged "$work/rollup-summary.json")" "$(jq -r .cases_complete "$work/rollup-summary.json")" "$(jq -r .cases_resolved "$work/rollup-summary.json")"

step "the Result over these cases reads backfill-only: every source counts the $CASES imported cases, none contemporaneous"
jq -e --argjson n "$CASES" '[.coverage_report.requirements[].sources[]] | length > 0 and all(.record_count == $n and .backfilled_count == $n and .contemporaneous_count == 0)' \
  "$work/runs/rollup/result-v0-$day.json" >/dev/null || fail "the day's Result is not backfill-only over $CASES cases"
printf 'coverage_report: %s requirements, each over %s backfilled records\n' "$(jq '.coverage_report.requirements | length' "$work/runs/rollup/result-v0-$day.json")" "$CASES"

step "every capsule verifies offline: each case book's conversation and reports, and the Close files"
mkdir -p "$work/case-bundles"
python3 - "$CTL" "$work/case-bundles" <<'PYEOF' >"$work/record-ids.txt"
import json, pathlib, sys
sys.path[:0] = ["judge", "compiler"]
from case_shelf import bundle_of, seal_set
ctl, out = sys.argv[1], pathlib.Path(sys.argv[2])
for i, c in enumerate(seal_set(ctl, "tau2", "all", "none")["cases"]):
    bundle = bundle_of(ctl, "tau2", c["record"])
    (out / f"case-{i:03d}.json").write_text(json.dumps(bundle))
    for r in bundle["records"]:
        if "evidence_record_header" in r:  # a published capsule; the book's own records are in the bundle check
            print(r["capsule_id"])
PYEOF
res=$(parallel_verify id <"$work/record-ids.txt") || fail "$(grep '^FAIL' <<<"$res" | paste -sd ';' -)"
verified=$(grep -c '^ok$' <<<"$res" || true)
closes=$(jq -r '.closes[].capsule' "$work/daily.json")
res=$(parallel_verify file <<<"$closes") || fail "$(grep '^FAIL' <<<"$res" | paste -sd ';' -)"
verified=$((verified + $(grep -c '^ok$' <<<"$res" || true)))
expected_verified=$((CASES + expected_reports + CASES))
[[ "$verified" -eq "$expected_verified" ]] || fail "verified $verified records, expected $expected_verified ($CASES conversations + $expected_reports reports + $CASES Closes)"
printf '%s records verified with capsulectl verify (conversations, reports, Closes)\n' "$verified"

step "the day's Close bundles and every case bundle verify with the neutral AAC bundle verifier (tests/aacverify)"
for bundle in $(jq -r '.closes[].bundle' "$work/daily.json") "$work/case-bundles"/*.json; do
  "$work/bin/aacverify" "$bundle" >/dev/null || fail "$bundle does not verify"
done
printf '%s Close bundles and %s case bundles: graph_closure, interval_coverage, per_record_membership pass\n' "$CASES" "$CASES"

# The range starts a day earlier, a day no case falls on: an empty day inside a reported range.
prev=$(python3 -c 'import datetime as d, sys; print(d.date.fromisoformat(sys.argv[1]) - d.timedelta(days=1))' "$day")
step "report.sh's judged path over $prev to $day: it reads the judgments the daily run sealed, judges nothing, and seals the page"
# The same judge command, backend and model id as the daily run, so the same pin: report.sh adds the mock
# backend's note to the model id itself.
judge/report.sh --spec "$SPEC" --profile tau2 --date "$prev" --to "$day" --capsulectl "$CTL" --judge-cmd "$JUDGE" \
  --judge-model-id "${MODEL% (mock backend*}" --judge-backend mock --work "$work/report-runs" --seal --out "$work/report.html" \
  >"$work/report.log" 2>&1 || { cat "$work/report.log"; fail "report.sh did not build the page"; }
run_dir=$work/report-runs/last-run
jq -e '.reports_new == 0' "$run_dir/runs/day-$day/run.json" >/dev/null || fail "report.sh's daily run judged again what the daily run had judged"
jq -e '.cases == 0 and .reports == [] and .closes == []' "$run_dir/runs/day-$prev/run.json" >/dev/null \
  || fail "report.sh's daily run for the empty day $prev found cases or Closes: $(jq -c . "$run_dir/runs/day-$prev/run.json")"
diff <(jq -c '.reports | sort' "$work/daily.json") <(jq -c '.reports | sort' "$run_dir/runs/day-$day/run.json") >/dev/null \
  || fail "report.sh's daily run read other reports than the daily run sealed"
# The Result: run_case_set.py over the day, citing each case through its case_bundle, under the daily run's pin.
jq -e --argjson n "$CASES" --arg pin "$(jq -r .judge_pin_digest "$work/daily.json")" --arg day "$day" --arg prev "$prev" \
  '.reports_new == 0 and .cases == $n and .judge_pin_digest == $pin and .selection.period == [$prev, $day]' \
  "$run_dir/case-set.json" >/dev/null || fail "run_case_set.py did not report the day's $CASES cases under the daily run's pin with nothing judged: $(jq -c . "$run_dir/case-set.json")"
# With nothing judged under the same pin, the Result rests on the reports the daily run sealed; it cites each
# case through its case_bundle (which holds those reports), one per case.
python3 - "$run_dir/case-set/work/bundle.json" "$CASES" <<'PYEOF' || fail "the page's bundle does not cite one case_bundle per case"
import json, sys
bundle, n = json.load(open(sys.argv[1])), int(sys.argv[2])
case_bundles = [d for d in bundle["disclosures"].values() if (d.get("agent_input") or {}).get("record_type") == "case_bundle"]
assert len(case_bundles) == n, f"{len(case_bundles)} case bundles in the page's bundle, not {n}"
print(f"the sealed Result cites {n} case bundles, one per case")
PYEOF
grep -q 'sealed and checked' "$work/report.log" || fail "the page was not checked against the book"
[[ -s "$work/report.html" ]] || fail "no page handed over"
# The page handed over at --out, checked against the seal the book holds.
"$CTL" book report check --profile tau2 --page "$work/report.html" >"$work/report-check.json" \
  || fail "the page report.sh handed over does not check against the book: $(cat "$work/report-check.json")"
printf 'report.sh: page sealed and checked (%s bytes), judging nothing new\n' "$(wc -c <"$work/report.html" | tr -d ' ')"

# Two populated days with an empty one between, in a profile of their own: report.sh judges each day in its daily
# run, and the one Result cites the cases of both.
first=$(python3 -c 'import datetime as d, sys; print(d.date.fromisoformat(sys.argv[1]) - d.timedelta(days=2))' "$day")
step "report.sh over $first to $day, a ticket on $first and on $day and none on $prev"
profile range
mkdir -p "$work/range-import"
tasks=$(tau2_tasks "$RESULTS" 2)
tau2_pass "$CTL" range "$(tau2_retime "$RESULTS" "$tasks" "$first" 2 "$work/range-import/retimed.json")" "$work/range-import" --tasks "$tasks"
tau2_publish "$CTL" range "$work/range-import"
# First with a key that is not the holder's: the daily runs judge and close both days, and capsulectl refuses the
# set under that key.
# Nothing judged is lost: the run with the right key below judges nothing.
wrong_key=$(python3 -c 'print("ab" * 32)')
if judge/report.sh --spec "$SPEC" --profile range --date "$first" --to "$day" --capsulectl "$CTL" --judge-cmd "$JUDGE" \
  --judge-model-id "${MODEL% (mock backend*}" --judge-backend mock --work "$work/range-wrong" --seal --out "$work/range-wrong.html" \
  --holder-checkpoint-key "$wrong_key" >"$work/range-wrong.log" 2>&1; then
  fail "report.sh built a page under a key that is not the holder's"
fi
grep -q 'judgments and Closes are kept in the case books' "$work/range-wrong.log" \
  || { cat "$work/range-wrong.log"; fail "report.sh did not say the judgments are kept after capsulectl refused the key"; }
grep -qE "not anchored under the|not the holder's" "$work/range-wrong/last-run/case-set.json" \
  || fail "capsulectl's refusal of the key is not the reason the page was not built: $(cat "$work/range-wrong/last-run/case-set.json")"
for d in "$first" "$day"; do
  jq -e --argjson n "$CRITERIA" '.reports_new == $n and (.closes | length) > 0 and all(.closes[]; .already_closed == false)' \
    "$work/range-wrong/last-run/runs/day-$d/run.json" >/dev/null \
    || fail "the wrong-key run's daily run for $d did not judge and close its case"
done
judge/report.sh --spec "$SPEC" --profile range --date "$first" --to "$day" --capsulectl "$CTL" --judge-cmd "$JUDGE" \
  --judge-model-id "${MODEL% (mock backend*}" --judge-backend mock --work "$work/range-runs" --seal --out "$work/range.html" \
  >"$work/range.log" 2>&1 || { cat "$work/range.log"; fail "report.sh did not build the page over two populated days"; }
range_dir=$work/range-runs/last-run
for d in "$first" "$day"; do
  jq -e '.cases == 1 and .reports_new == 0 and all(.closes[]; .already_closed)' "$range_dir/runs/day-$d/run.json" >/dev/null \
    || fail "report.sh's rerun with the right key judged or closed $d's case again: $(jq -c . "$range_dir/runs/day-$d/run.json")"
  # a rerun into another folder reads the counts from `book close`'s output (a repeat reads the sealed Close), so they are the first run's
  diff <(jq -c '[.closes[] | [.case, .window_records, .window_backfilled]] | sort' "$work/range-wrong/last-run/runs/day-$d/run.json") \
       <(jq -c '[.closes[] | [.case, .window_records, .window_backfilled]] | sort' "$range_dir/runs/day-$d/run.json") >/dev/null \
    || fail "the rerun for $d reports other window counts than the run that sealed the Close"
  jq -e '.window_backfilled == 3' "$range_dir/runs/day-$d/run.json" >/dev/null \
    || fail "the rerun for $d does not state its window's backfilled records: $(jq -c '[.window_records, .window_backfilled]' "$range_dir/runs/day-$d/run.json")"
diff <(jq -c '[.reports, [.closes[].record_id]] | map(sort)' "$work/range-wrong/last-run/runs/day-$d/run.json") \
       <(jq -c '[.reports, [.closes[].record_id]] | map(sort)' "$range_dir/runs/day-$d/run.json") >/dev/null \
    || fail "the rerun for $d holds other reports or Closes than the wrong-key run sealed"
done
jq -e '.cases == 0 and .reports == []' "$range_dir/runs/day-$prev/run.json" >/dev/null || fail "the empty day $prev found a case"
jq -e --arg a "$first" --arg b "$day" '.reports_new == 0 and .cases == 2 and .selection.period == [$a, $b]' \
  "$range_dir/case-set.json" >/dev/null || fail "run_case_set.py did not report both days' cases with nothing judged: $(jq -c . "$range_dir/case-set.json")"
python3 - "$range_dir/case-set/work/bundle.json" <<'PYEOF' || fail "the range page's bundle does not cite both cases' case_bundles"
import json, sys
bundle = json.load(open(sys.argv[1]))
n = sum((d.get("agent_input") or {}).get("record_type") == "case_bundle" for d in bundle["disclosures"].values())
assert n == 2, f"{n} case bundles, not 2"
PYEOF
"$CTL" book report check --profile range --page "$work/range.html" >"$work/range-check.json" \
  || fail "the range page does not check against the book: $(cat "$work/range-check.json")"
printf 'report.sh over %s to %s: a wrong key refused by capsulectl, the rerun reusing its reports and Closes; one case on each populated day, none on %s; the page cites both and checks\n' "$first" "$day" "$prev"

# ---------------------------------------------------------------------------
# The compiled airline-support-outcomes pack, on a second profile.
# ---------------------------------------------------------------------------
AIRLINE_SPEC=packs/airline-support-outcomes/compiled/compiled.json
VARIANT_SPEC=$work/skills/examples/airline-support-outcomes-variant/compiled.json
NEVER_OOS='["grounded_communication.no_invented_policy","task_resolution.done_in_full"]'
[[ $(jq -c '[.clauses[] | select(.never_out_of_scope) | .id] | sort' "$AIRLINE_SPEC") == "$NEVER_OOS" ]] \
  || fail "$AIRLINE_SPEC's never_out_of_scope clauses are not $NEVER_OOS"
[[ $(jq -r '.switches.out_of_scope_verdict' "$AIRLINE_SPEC") == true ]] || fail "$AIRLINE_SPEC has out_of_scope off"
a_reports=$((AIRLINE_CASES * CRITERIA))

step "an airline-support-outcomes profile: $AIRLINE_CASES of the same tickets on $day"
profile airline
mkdir -p "$work/airline-import"
tasks=$(tau2_tasks "$RESULTS" "$AIRLINE_CASES")
tau2_pass "$CTL" airline "$(tau2_retime "$RESULTS" "$tasks" "$day" 0 "$work/airline-import/retimed.json")" "$work/airline-import" --tasks "$tasks"
tau2_publish "$CTL" airline "$work/airline-import"

step "daily-judge-and-close, airline pack: out_of_scope on, two clauses never_out_of_scope"
daily airline "$AIRLINE_SPEC" "$work/airline/base" | tee "$work/airline-daily.json"
[[ $(jq '.reports | length' "$work/airline-daily.json") -eq "$a_reports" ]] || fail "airline: not $a_reports reports"
a_oos=$(jq '.verdicts.out_of_scope // 0' "$work/airline-daily.json")
[[ "$a_oos" -gt 0 ]] || fail "airline: no out_of_scope verdict, so the out_of_scope path never ran"

step "the airline rollup: out_of_scope excluded, never_out_of_scope never out_of_scope"
rollup airline "$AIRLINE_SPEC" "$work/airline/rollup-base" >"$work/airline-rollup-base.json"
jq -e ".cases_complete == $AIRLINE_CASES and (.cases_incomplete | length) == 0 and (.cases_conflicting | length) == 0
       and .reports_excluded == {\"judge_pin_mismatch\": 0, \"pack_source_mismatch\": 0}" \
  "$work/airline-rollup-base.json" >/dev/null || fail "airline rollup is not $AIRLINE_CASES complete cases with nothing excluded"
# An allowed out_of_scope answer is its own bucket of the day's Result, apart from met and not_met (Result v0
# section 4.2); the deleted single-book test counted it as excluded_not_applicable, as the Result did then.
oos_bucket=$(jq -s 'map(.aggregate.buckets.out_of_scope | length) | add' "$work/airline/rollup-base"/result-v0-*.json)
[[ "$oos_bucket" -eq "$a_oos" ]] || fail "airline day documents hold $oos_bucket claims in the out_of_scope bucket, not the $a_oos out_of_scope verdicts"
never_oos_hits=$(jq -s --argjson ids "$NEVER_OOS" \
  '[.[] | select(.criterion_verdicts) | .criterion_verdicts | to_entries[] | select((.key | IN($ids[])) and .value == "out_of_scope")] | length' \
  "$work/airline/rollup-base"/tau2_*.json)
[[ "$never_oos_hits" -eq 0 ]] || fail "a never_out_of_scope clause was answered out_of_scope $never_oos_hits time(s)"
printf 'airline: %s reports, %s out_of_scope (all in the out_of_scope bucket), never_out_of_scope clauses never out_of_scope\n' "$a_reports" "$a_oos"

step "a variant of the pack: within_fare_rules recomputed, judge.min_confidence 0.95 (the mock answers at 0.9)"
# The variant is compiled where its files cite it (examples/airline-support-outcomes-variant) in a copy of this
# checkout in the run's folder, so the checkout itself is never written; its daily run and rollup run from that copy.
# Only what the compile, the daily run and the rollup read is copied: the whole checkout is some 9,000 files and
# took over two minutes of this script on a loaded machine (actionstate#3604).
mkdir -p "$work/skills"
git -C "$REPO" ls-files -z --cached --others --exclude-standard -- \
  compiler judge packs wording examples/airline-data/policy.md examples/airline-data/db.json |
  tar -C "$REPO" --null -T - -cf - | tar -C "$work/skills" -xf -
python3 - "$work/airline-variant.yaml" <<'PYEOF'
import sys, yaml
source = yaml.safe_load(open("packs/airline-support-outcomes/pack-source.yaml"))
source["switches"]["within_fare_rules_recomputed"] = True
source["judge"]["min_confidence"] = 0.95
open(sys.argv[1], "w").write(yaml.safe_dump(source, sort_keys=False))
PYEOF
cp "$work/airline-variant.yaml" "$work/skills/packs/airline-support-outcomes/variant-source.yaml"
(cd "$work/skills" && "$CTL" book pack compile packs/airline-support-outcomes/variant-source.yaml \
  --out examples/airline-support-outcomes-variant >/dev/null)
[[ $(jq -r .pack_source_digest "$VARIANT_SPEC") != $(jq -r .pack_source_digest "$AIRLINE_SPEC") ]] || fail "the variant kept the pack_source_digest"
(cd "$work/skills" && daily airline "$VARIANT_SPEC" "$work/airline/variant") | tee "$work/airline-variant-daily.json"
[[ $(jq '.reports | length' "$work/airline-variant-daily.json") -eq "$a_reports" ]] || fail "variant: not $a_reports reports"
(cd "$work/skills" && rollup airline "$VARIANT_SPEC" "$work/airline/rollup-variant") >"$work/airline-rollup-variant.json"
# the base pack's fare rules rows capsule-engine decided carry no judge pin: its pack source scopes them out
by_engine=$(jq -s '[.[].claims[] | select(.requirement_ref == "policy_compliance.within_fare_rules" and .tier == "recomputed")] | length' \
  "$work/airline/rollup-base"/result-v0-*.json)
[[ "$by_engine" -gt 0 ]] || fail "airline: capsule-engine decided no fare rules row, so the pre-check never answered"
jq -e ".cases_complete == $AIRLINE_CASES and .reports_excluded == {\"judge_pin_mismatch\": $((a_reports - by_engine)), \"pack_source_mismatch\": $by_engine}" \
  "$work/airline-rollup-variant.json" >/dev/null || fail "variant rollup did not count the base pack's $a_reports reports as excluded ($by_engine by pack source)"
below=$(jq -s '[.[] | select(.criterion_verdicts) | .criterion_verdicts | to_entries[]
                | select(.key != "policy_compliance.within_fare_rules" and .value != "not_evaluable")] | length' \
  "$work/airline/rollup-variant"/tau2_*.json)
[[ "$below" -eq 0 ]] || fail "min_confidence 0.95: $below judged verdict(s) taken despite the mock's 0.9 confidence"
printf 'variant: every judged clause not_evaluable below min_confidence; base reports excluded by pin or, engine-decided, by pack source\n'

step "the base pack's rollup again: the variant's reports are excluded by pin and by pack_source_digest"
rollup airline "$AIRLINE_SPEC" "$work/airline/rollup-base-again" >"$work/airline-rollup-base-again.json"
jq -e ".reports_excluded == {\"judge_pin_mismatch\": $((AIRLINE_CASES * (CRITERIA - 1))), \"pack_source_mismatch\": $AIRLINE_CASES}" \
  "$work/airline-rollup-base-again.json" >/dev/null || fail "base rollup did not count the variant's judged and recomputed reports as excluded"
diff <(jq -c '[.cases_complete, .cases_resolved, [.day_results[].headline]]' "$work/airline-rollup-base.json") \
     <(jq -c '[.cases_complete, .cases_resolved, [.day_results[].headline]]' "$work/airline-rollup-base-again.json") >/dev/null \
  || fail "the variant's reports changed the base pack's rollup"
printf 'base rollup unchanged; %s judged + %s recomputed variant reports excluded\n' "$((AIRLINE_CASES * (CRITERIA - 1)))" "$AIRLINE_CASES"

step "summary"
jq -c '{day, cases, reports: (.reports | length), verdicts, closes: (.closes | length)}' "$work/daily.json"
cat "$work/rollup-summary.json"
jq -c '{airline: {reports: (.reports | length), verdicts}}' "$work/airline-daily.json"
jq -c '{airline_variant: {reports: (.reports | length), verdicts}}' "$work/airline-variant-daily.json"
printf 'elapsed: %ss\nFRESH-ENV-OUTCOMES: PASS\n' "$(($(date +%s) - start))"
