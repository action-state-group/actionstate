#!/usr/bin/env bash
# Fresh-environment test of both cron skills on a case shelf (evidencebook-skills#833): recorded tau2 airline
# runs imported as case books (one per ticket, evidencebook#1209), their conversations replayed onto one ended
# day, then daily-judge-and-close (scripts/run_daily.py) and weekly-blind-expert (scripts/run_weekly.py) end to
# end with a clean HOME. It restores, on case books, what the single-book test #755 removed did; the PR for
# #833 maps each of that test's checks to this one.
#
#   tests/fresh_env.sh [LOG_FILE]
#
# Environment:
#   CAPSULECTL     a capsulectl binary that loads the capsulectl-book plugin (required; CAPSULECTL_PLUGIN_ROOTS
#                  names the plugin's folder when it is not on a default root)
#   CASES          how many tau2 airline tickets to import (default: 12)
#
# Needs Go (it builds tests/aacverify, the neutral AAC bundle verifier). No model runs anywhere: the judge is
# tests/stub_judge.py and the human expert tests/stub_rater.py, both deterministic stand-ins that say so.
#
# What a fresh store cannot show, and where it is shown instead:
# - capsulectl stamps every record with the wall clock (it refuses SOURCE_DATE_EPOCH on a case shelf), so the
#   tickets' books are made today, and the Close for their (ended) replay day covers none of their records: the
#   window is empty, which is the day rule's own consequence. Which later Close covers them is shown with a
#   clock the test sets, in tests/test_cron_day_rule.py.
# - store init splits a new store by month, and a week Close is taken only inside one window (evidencebook
#   capsulectl/internal/book/window.go forPeriod). The week this test uses is the last one that has ended; when
#   it lies inside the current month the weekly Close is sealed and verified, otherwise the run's exit 2 and
#   capsulectl's refusal (either wording, before and after evidencebook#1275) are checked and the sealed path is
#   reported NOT RUN for that date.
set -euo pipefail

CTL=${CAPSULECTL:?set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin}
CASES=${CASES:-12}
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
SPEC=$REPO/packs/tau2-airline-policy/compiled/compiled.json
JUDGE="python3 $REPO/tests/stub_judge.py"
JUDGE_ID="stub-judge/0 (deterministic, no model)"

work=$(mktemp -d "${TMPDIR:-/tmp}/fresh-env.XXXXXX")
# BEGIN work-dir cleanup (checked by tests/test_fresh_env_cleanup.sh)
# This run's own folder, the default log inside it included, is removed on every exit path (success, failure, INT, TERM, HUP).
# Signal the process group, as Ctrl-C does: bash runs a trap only when its current foreground command ends, so a signal to the shell alone waits for it.
# KEEP_WORK=1 keeps it and prints its path; pass LOG_FILE to keep the log without the folder.
exec 3>&2
cleanup_work() {
  local rc=$?
  trap - EXIT INT TERM HUP
  if [[ "${KEEP_WORK:-}" == 1 ]]; then
    printf 'KEEP_WORK=1: kept %s\n' "$work" >&3 || true
  else
    chmod -R u+w "$work" 2>/dev/null || true # the Go module cache is read-only
    rm -rf "$work" || printf 'cleanup: could not remove %s\n' "$work" >&3 || true
  fi
  exit "$rc"
}
trap cleanup_work EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP
# END work-dir cleanup
log=${1:-$work/fresh-env.log}
# tee ignores INT and TERM so a signal to the process group does not close the pipe before the cleanup trap has run (a write to it would be SIGPIPE)
exec > >(trap "" INT TERM HUP; exec tee "$log") 2>&1
start=$(date +%s)
step() { printf '\n== %s ==\n' "$*"; }
fail() { printf 'FRESH-ENV: FAIL -- %s\n' "$*"; exit 1; }

# The Go build caches go under the run's folder too, before HOME moves.
export GOPATH=$work/home/go GOCACHE=$work/home/.cache/go-build GOMODCACHE=$work/home/go/pkg/mod GOWORK=off
export HOME=$work/home XDG_CONFIG_HOME=$work/home/.config XDG_STATE_HOME=$work/home/.local/state
mkdir -p "$XDG_CONFIG_HOME" "$work/bin"
"$CTL" book case list --help >/dev/null 2>&1 || fail "$CTL has no \`book case list\` (capsulectl-book plugin missing or too old)"
"$CTL" --version
(cd "$REPO/tests/aacverify" && go build -o "$work/bin/aacverify" .)
printf 'work dir: %s\nclean HOME: %s\nstarted: %s\n' "$work" "$HOME" "$(date -u +%FT%TZ)"

step "a venv with the scripts' requirements (rfc8785 for JSON-DIGESTs)"
python3 -m venv "$work/venv" >/dev/null
"$work/venv/bin/pip" install --quiet -r "$REPO/requirements.txt"
export PATH="$work/venv/bin:$PATH"
cd "$REPO"

step "a tau2 book profile: keys, profile, store"
"$CTL" key generate --output "$work/producer.seed" >"$work/producer.json"
"$CTL" key generate --output "$work/checkpoint.seed" >"$work/checkpoint.json"
"$CTL" profile create --name tau2 --type jsonl --jsonl-path "$work/store" \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
  --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
"$CTL" store init --profile tau2

# The day: the Wednesday of the last ISO week that has ended. Its week is then ended too.
read -r day week_in_month < <(python3 -c '
import datetime as d
t = d.datetime.now(d.timezone.utc).date()
monday = t - d.timedelta(days=t.weekday() + 7)
print(monday + d.timedelta(days=2), "yes" if monday.month == (monday + d.timedelta(days=6)).month == t.month else "no")')
printf 'tickets replayed onto %s (an ended day of an ended week)\n' "$day"

step "import $CASES recorded tau2 airline tickets, one case book each, their conversations on $day"
# shellcheck source=tests/tau2_book.sh
source "$REPO/tests/tau2_book.sh"
TAU2_REPO=$REPO
RESULTS=$REPO/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json
tau2_pass "$CTL" tau2 "$RESULTS" "$work" --tasks "$(tau2_tasks "$RESULTS" "$CASES")" --replay-from "$day" --replay-step-days 0
tau2_publish "$CTL" tau2 "$work"
listed=$("$CTL" book case list --profile tau2 | jq '.cases | length')
[[ "$listed" -eq "$CASES" ]] || fail "capsulectl lists $listed case books, not $CASES"

daily() {
  python3 scripts/run_daily.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --judge-cmd "$JUDGE" \
    --judge-model-id "$JUDGE_ID" --date "$1" --out "$work/runs"
}
# shelf_state: every case book's record count, and the profile book's record count (`book case list` and
# `cll list` only read: a seal would write the measurement).
shelf_state() {
  "$CTL" book case list --profile tau2 | jq -c '[.cases[] | [.case, .records]]'
  "$CTL" cll list --profile tau2 --all --limit 1000 | jq '.entries | length'
}

step "daily-judge-and-close for $day"
daily "$day" | tee "$work/daily.json"
[[ $(jq '.reports | length' "$work/daily.json") -eq "$CASES" ]] || fail "not one report per case"
[[ $(jq '.reports_new' "$work/daily.json") -eq "$CASES" ]] || fail "the run did not judge every case itself"
[[ $(jq '.closes | length' "$work/daily.json") -eq "$CASES" ]] || fail "not one Close per case book of $day"
jq -e 'all(.closes[]; .already_closed == false and .unilateral and .window[0] > .window[1])' "$work/daily.json" >/dev/null \
  || fail "a Close for $day was already sealed, or its window holds a record (the books were made today)"
python3 - "$work/daily.json" "$day" "$CTL" <<'PYEOF' || fail "a report does not state its case's day"
import json, subprocess, sys
run, day, ctl = json.load(open(sys.argv[1])), sys.argv[2], sys.argv[3]
for cid in run["reports"]:
    got = json.loads(subprocess.run([ctl, "get", "--profile", "tau2", "--capsule-id", cid], check=True,
                                    capture_output=True, text=True).stdout)
    body = next(a["content"] for a in got["artifacts"] if isinstance(a.get("content"), dict))
    assert body["period"] == f"day:{day}", (cid, body["period"])
print(f"{len(run['reports'])} reports, each `period: day:{day}`, one empty-window Close per case book")
PYEOF

step "daily-judge-and-close again for $day: nothing new is sealed"
shelf_state >"$work/state-before"
daily "$day" >"$work/daily-again.json"
shelf_state >"$work/state-after"
jq -e 'all(.closes[]; .already_closed) and .reports_new == 0' "$work/daily-again.json" >/dev/null || fail "a second run sealed a Close or a report"
diff <(jq -c .reports "$work/daily.json") <(jq -c .reports "$work/daily-again.json") >/dev/null || fail "a second run gives different reports"
diff "$work/state-before" "$work/state-after" >/dev/null || fail "a second run added records: $(diff "$work/state-before" "$work/state-after")"
printf 're-run: same %s reports, same Closes, no record added to any book\n' "$CASES"

step "daily-judge-and-close for today: refused before anything is read or judged"
today=$(date -u +%F)
set +e
daily "$today" >"$work/daily-today.json"
rc=$?
set -e
[[ "$rc" -eq 2 ]] && jq -e '.evidence_unavailable | contains("has not ended")' "$work/daily-today.json" >/dev/null \
  || fail "the run for today was not refused (exit $rc)"
shelf_state >"$work/state-today"
diff "$work/state-after" "$work/state-today" >/dev/null || fail "the refused run wrote records"

step "weekly-blind-expert: sample, then pause for the human"
set +e
python3 scripts/run_weekly.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --date "$day" --out "$work/runs" \
  | tee "$work/weekly-paused.json"
paused=${PIPESTATUS[0]}
set -e
[[ "$paused" -eq 3 ]] || fail "the weekly skill did not pause for ratings (exit $paused)"
[[ $(jq .frame "$work/weekly-paused.json") -eq "$CASES" ]] || fail "the week's frame is not the $CASES reports of $day"
packets=$(jq -r '.status' "$work/weekly-paused.json" | sed 's/.* in //')
if grep -l '"verdict"\|"rationale"\|"stratum"' "$packets"/*.json >/dev/null; then fail "a blind packet shows the judge's verdict"; fi
run_dir="$(cd "$work/runs" && pwd)/$(jq -r .week "$work/weekly-paused.json" | tr ':' '-')/"
case "$(cd "$packets" && pwd)/" in "$run_dir"*) fail "the blind packets sit inside the run directory, beside the verdicts" ;; esac
printf 'blind packets: %s in %s, outside the run directory (no verdict, rationale or stratum in any)\n' "$(ls "$packets" | wc -l | tr -d ' ')" "$packets"

step "duplicate ratings for one case are refused before any rating is sealed"
shelf_state >"$work/state-before"
python3 tests/stub_rater.py "$packets" | jq '. + [.[0]]' >"$work/ratings-duplicated.json"
set +e
python3 scripts/run_weekly.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --date "$day" --out "$work/runs" \
  --ratings "$work/ratings-duplicated.json" --rater-ref "rater:stub-expert" >"$work/weekly-duplicated.json"
refused=$?
set -e
[[ "$refused" -eq 2 ]] && jq -e '.evidence_unavailable | contains("more than one rating")' "$work/weekly-duplicated.json" >/dev/null \
  || fail "a duplicated rating was not refused (exit $refused)"
shelf_state >"$work/state-after"
diff "$work/state-before" "$work/state-after" >/dev/null || fail "a refused rating set still sealed records"
printf 'refused: %s\n' "$(jq -r .evidence_unavailable "$work/weekly-duplicated.json")"

step "the human's ratings (stand-in), then resume: calibration per pin, then the weekly Close"
python3 tests/stub_rater.py "$packets" >"$work/ratings.json"
set +e
python3 scripts/run_weekly.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --date "$day" --out "$work/runs" \
  --ratings "$work/ratings.json" --rater-ref "rater:stub-expert" | tee "$work/weekly.json"
resumed=${PIPESTATUS[0]}
set -e
jq -e '.shortfall == 0 and (.agreement | length) == 1 and (.calibration_summaries | length) == 1' "$work/weekly.json" >/dev/null \
  || fail "calibration summary is not one pin's k of n"
weekly_close=
if [[ "$week_in_month" == yes ]]; then
  [[ "$resumed" -eq 0 ]] && jq -e '.close.already_closed == false' "$work/weekly.json" >/dev/null \
    || fail "the week lies in this month's window, yet its Close was not sealed (exit $resumed)"
  weekly_close=sealed
else
  # The refusal: the store's first window is this month's, so an earlier week has no window. Either of
  # capsulectl's wordings: today's, or the one evidencebook#1275 gives a week across two month windows.
  [[ "$resumed" -eq 2 ]] && jq -e '.evidence_unavailable | contains("is neither inside the current window") or contains("this store is split by month")' "$work/weekly.json" >/dev/null \
    || fail "the week lies outside this month's window, yet the run did not report capsulectl's refusal (exit $resumed)"
  printf 'weekly Close: refused as expected (%s); the sealed weekly Close is NOT RUN on this date\n' \
    "$(jq -r .evidence_unavailable "$work/weekly.json")"
fi

step "every capsule verifies offline: each case book's published capsules, the profile book, the Close files"
# Each case book's published capsules (conversation, clause reports) are read from its case_bundle; the book's own
# records (root, import, index, Close, disclosure) are not capsules `get` serves, and each case_bundle, which holds
# them all, is checked with the AAC verifier below.
mkdir -p "$work/case-bundles"
python3 - "$CTL" "$work/case-bundles" <<'PYEOF' >"$work/record-ids.txt"
import json, pathlib, sys
sys.path.insert(0, "scripts")
from case_shelf import bundle_of, seal_set
ctl, out = sys.argv[1], pathlib.Path(sys.argv[2])
sealed = seal_set(ctl, "tau2", "all", "none")
for i, c in enumerate(sealed["cases"]):
    bundle = bundle_of(ctl, "tau2", c["record"])
    (out / f"case-{i:03d}.json").write_text(json.dumps(bundle))
    for r in bundle["records"]:
        if "evidence_record_header" in r:
            print(r["capsule_id"])
PYEOF
# The profile book's Capsules: what it published and what this profile sealed itself (the weekly run's
# manifest, ratings, calibration summary and skill actions are own_capsule entries).
"$CTL" cll list --profile tau2 --all --limit 1000 \
  | jq -r '.entries[] | select(.record_type == "published_capsule" or .record_type == "own_capsule") | .capsule_id // empty' \
  >"$work/profile-ids.txt"
own=$("$CTL" cll list --profile tau2 --all --limit 1000 | jq '[.entries[] | select(.record_type == "own_capsule")] | length')
[[ "$own" -gt 0 ]] || fail "the profile book lists no own_capsule entry, yet the weekly run sealed its manifest and ratings there"
cat "$work/profile-ids.txt" >>"$work/record-ids.txt"
verified=0
while read -r id; do
  "$CTL" get --profile tau2 --capsule-id "$id" --raw --output "$work/verify-$id.json" >/dev/null || fail "capsule $id cannot be read"
  "$CTL" verify --profile tau2 --capsule "$work/verify-$id.json" >/dev/null || fail "capsule $id does not verify"
  verified=$((verified + 1))
done < <(sort -u "$work/record-ids.txt")
closes=$(jq -r '.closes[].capsule' "$work/daily.json")
if [[ "$weekly_close" == sealed ]]; then closes+=$'\n'$(jq -r .close.capsule "$work/weekly.json"); fi
for close in $closes; do
  "$CTL" verify --profile tau2 --capsule "$close" >/dev/null || fail "Close $close does not verify"
  verified=$((verified + 1))
done
printf '%s records verified with capsulectl verify (case books, profile book, Close files)\n' "$verified"

step "bundles verify with the neutral AAC bundle verifier (tests/aacverify)"
"$CTL" bundle --profile tau2 --root "$(jq -r ".calibration_summaries[0]" "$work/weekly.json")" --out "$work/calibration-bundle.json"
bundles=$(jq -r '.closes[].bundle' "$work/daily.json")$'\n'$work/calibration-bundle.json$'\n'$(ls "$work/case-bundles"/*.json)
if [[ "$weekly_close" == sealed ]]; then bundles+=$'\n'$(jq -r .close.bundle "$work/weekly.json"); fi
for bundle in $bundles; do
  printf '%s: ' "$(basename "$(dirname "$bundle")")/$(basename "$bundle")"
  "$work/bin/aacverify" "$bundle" || fail "$bundle does not verify"
done

step "summary"
jq -c '{day, cases, verdicts, closes: (.closes | length)}' "$work/daily.json"
jq -c '{week, frame, drawn, rated, shortfall, agreement, close, evidence_unavailable}' "$work/weekly.json"
printf 'elapsed: %ss\nFRESH-ENV: PASS (weekly Close %s)\n' "$(($(date +%s) - start))" "${weekly_close:-refused; sealed path NOT RUN on this date}"
