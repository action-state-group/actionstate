#!/usr/bin/env bash
# Fresh-environment test of both cron skills on a case shelf (evidencebook-skills#833): recorded tau2 airline
# runs imported as case books (one per ticket, evidencebook#1209), their conversations replayed onto one ended
# day, then daily-judge-and-close (judge/run_daily.py) and weekly-blind-expert (judge/run_weekly.py) end to
# end with a clean HOME. It restores, on case books, what the single-book test #755 removed did; the PR for
# #833 maps each of that test's checks to this one.
#
#   judge/tests/fresh_env.sh [LOG_FILE]
#
# Environment:
#   CAPSULECTL     a capsulectl binary that loads the capsulectl-book plugin (required; CAPSULECTL_PLUGIN_ROOTS
#                  names the plugin's folder when it is not on a default root)
#   CASES          how many tau2 airline tickets to import (default: 12)
#
# Needs Go (it builds tests/aacverify, the neutral AAC bundle verifier). No model runs anywhere: the judge is
# judge/tests/stub_judge.py and the rater judge/tests/stub_rater.py, both deterministic stand-ins that say so.
#
# The days these tests replay onto are past days, and the Close for each covers the tickets' own records: the
# backfill (`book backfill run --case-books --place-at-stated-time`, an opt-in) commits a case's records (root, import
# record, conversation Capsule) at the case's stated day, each
# record saying so itself (`placement`: a self-attested time and the time the book really committed it), and
# `book case publish --backfilled` places the conversation the same way (evidencebook#1325, evidencebook-skills#794).
# The judge's reports are committed on the day the run happens, so they are in the Close for that day, not for the
# ticket's. The daily run states how many records of each window are a backfill's (`window_backfilled`).
# judge/tests/test_cron_day_rule.py shows the other case, an ordinary late import, with a clock the test sets.
#
# The profile's own book is one book with no window (`book window init --period none`, then `store init`, #842),
# so any ended week closes. The week this test uses is the newest ended ISO week that spans two months: the
# tickets are replayed onto its last day of the first month and, from a second results file (a source of its own,
# so its import cursor starts afresh), its first day of the second month. The weekly frame holds both months'
# reports, and the week's Close is sealed and verified after the second month has begun.
set -euo pipefail

CTL=${CAPSULECTL:?set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin}
CASES=${CASES:-12}
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
SPEC=$REPO/packs/tau2-airline-policy/compiled/compiled.json
JUDGE="python3 $REPO/judge/tests/stub_judge.py"
JUDGE_ID="stub-judge/0 (deterministic, no model)"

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
log=${1:-$work/fresh-env.log}
# tee ignores INT and TERM so a signal to the process group does not close the pipe before the cleanup trap has run (a write to it would be SIGPIPE)
exec > >(trap "" INT TERM HUP; exec tee "$log") 2>&1
tee_pid=$!
start=$(date +%s)
step() { printf '\n== %s ==\n(%s s into the run)\n' "$*" "$SECONDS"; }
fail() { printf 'FRESH-ENV: FAIL -- %s\n' "$*"; exit 1; }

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

# The Go build caches go under the run's folder too, before HOME moves.
export GOPATH=$work/home/go GOCACHE=$work/home/.cache/go-build GOMODCACHE=$work/home/go/pkg/mod GOWORK=off
export HOME=$work/home XDG_CONFIG_HOME=$work/home/.config XDG_STATE_HOME=$work/home/.local/state
mkdir -p "$XDG_CONFIG_HOME" "$work/bin"
"$CTL" book case list --help >/dev/null 2>&1 || fail "$CTL has no \`book case list\` (capsulectl-book plugin missing or too old)"
"$CTL" --version
(cd "$REPO/judge/tests/aacverify" && go build -o "$work/bin/aacverify" .)
printf 'work dir: %s\nclean HOME: %s\nstarted: %s\n' "$work" "$HOME" "$(date -u +%FT%TZ)"

step "a venv with the scripts' requirements (rfc8785 for JSON-DIGESTs)"
python3 -m venv "$work/venv" >/dev/null
PIP_RETRY_PYTHON="$work/venv/bin/python" bash "$REPO/.github/scripts/pip-install-retry.sh" --quiet -r "$REPO/scripts/skills-requirements.txt"
export PATH="$work/venv/bin:$PATH"
cd "$REPO"

step "a tau2 book profile: keys, profile, store"
"$CTL" key generate --output "$work/producer.seed" >"$work/producer.json"
"$CTL" key generate --output "$work/checkpoint.seed" >"$work/checkpoint.json"
"$CTL" profile create --name tau2 --type jsonl --jsonl-path "$work/store" \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
  --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
"$CTL" book window init --profile tau2 --period none | jq -e '.period == "none"' >/dev/null || fail "book window init did not make one book"
"$CTL" store init --profile tau2

# The days: the newest ISO week that has ended and spans two months, its last day of the first month ($day) and
# its first day of the second ($day2).
read -r day day2 < <(python3 -c '
import datetime as d
t = d.datetime.now(d.timezone.utc).date()
monday = t - d.timedelta(days=t.weekday() + 7)
while monday.month == (monday + d.timedelta(days=6)).month:
    monday -= d.timedelta(days=7)
first = next(monday + d.timedelta(days=i) for i in range(1, 7) if (monday + d.timedelta(days=i)).day == 1)
print(first - d.timedelta(days=1), first)')
printf 'tickets replayed onto %s and %s (two months, one ended week)\n' "$day" "$day2"

step "import $CASES recorded tau2 airline tickets, one case book each, their conversations on $day"
# shellcheck source=judge/tests/tau2_book.sh
source "$REPO/judge/tests/tau2_book.sh"
TAU2_REPO=$REPO
RESULTS=$REPO/examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json
tasks=$(tau2_tasks "$RESULTS" "$CASES")
tau2_pass "$CTL" tau2 "$(tau2_retime "$RESULTS" "$tasks" "$day" 0 "$work/retimed.json")" "$work" --tasks "$tasks"
tau2_publish "$CTL" tau2 "$work"
listed=$("$CTL" book case list --profile tau2 | jq '.cases | length')
[[ "$listed" -eq "$CASES" ]] || fail "capsulectl lists $listed case books, not $CASES"

daily() {
  python3 judge/run_daily.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --judge-cmd "$JUDGE" \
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
# Each real Close window holds the case's intended records: its root, its import record and its conversation Capsule
# (seq 1 to 3), all three backfilled; the judge's reports and the books' index records are committed today.
jq -e 'all(.closes[]; .already_closed == false and .unilateral and .window == [1, 3]
                      and .window_records == 3 and .window_backfilled == 3)' "$work/daily.json" >/dev/null \
  || fail "a Close for $day was already sealed, or its window is not the case's root, import and conversation, all backfilled: $(jq -c '[.closes[] | [.window, .window_records, .window_backfilled]]' "$work/daily.json")"
jq -e --argjson n "$CASES" '.window_records == 3 * $n and .window_backfilled == 3 * $n' "$work/daily.json" >/dev/null \
  || fail "the run log's totals do not state the day's backfilled records: $(jq -c '[.window_records, .window_backfilled]' "$work/daily.json")"
report_days() { python3 - "$1" "$2" "$CTL" <<'PYEOF' || fail "a report does not state its case's day"
import json, subprocess, sys
run, day, ctl = json.load(open(sys.argv[1])), sys.argv[2], sys.argv[3]
for cid in run["reports"]:
    got = json.loads(subprocess.run([ctl, "get", "--profile", "tau2", "--capsule-id", cid], check=True,
                                    capture_output=True, text=True).stdout)
    body = next(a["content"] for a in got["artifacts"] if isinstance(a.get("content"), dict))
    assert body["period"] == f"day:{day}", (cid, body["period"])
print(f"{len(run['reports'])} reports, each `period: day:{day}`, one Close per case book over its three backfilled records")
PYEOF
}
report_days "$work/daily.json" "$day"

step "daily-judge-and-close again for $day: nothing new is sealed"
shelf_state >"$work/state-before"
daily "$day" >"$work/daily-again.json"
shelf_state >"$work/state-after"
jq -e 'all(.closes[]; .already_closed) and .reports_new == 0' "$work/daily-again.json" >/dev/null || fail "a second run sealed a Close or a report"
diff <(jq -c .reports "$work/daily.json") <(jq -c .reports "$work/daily-again.json") >/dev/null || fail "a second run gives different reports"
diff "$work/state-before" "$work/state-after" >/dev/null || fail "a second run added records: $(diff "$work/state-before" "$work/state-after")"
printf 're-run: same %s reports, same Closes, no record added to any book\n' "$CASES"

step "daily-judge-and-close for a day that has not ended: refused before anything is read or judged"
# Tomorrow, not today: today ends if the run crosses midnight UTC before the script reads its clock.
today=$(python3 -c 'from datetime import datetime, timedelta, timezone; print((datetime.now(timezone.utc) + timedelta(days=1)).date())')
set +e
daily "$today" >"$work/daily-today.json"
rc=$?
set -e
[[ "$rc" -eq 2 ]] && jq -e '.evidence_unavailable | contains("has not ended")' "$work/daily-today.json" >/dev/null \
  || fail "the run for a day that has not ended was not refused (exit $rc)"
shelf_state >"$work/state-today"
diff "$work/state-after" "$work/state-today" >/dev/null || fail "the refused run wrote records"

CASES2=${CASES2:-3}
RESULTS2=$REPO/examples/airline-data/gpt-4.1-2025-04-14_airline_default_gpt-4.1-2025-04-14_4trials.json
step "import $CASES2 more tickets (other tasks, another agent's results file) onto $day2, then judge $day2"
tasks2=$(jq -r --argjson n "$CASES" --argjson m "$CASES2" '[.simulations[] | select(.trial == 0) | .task_id | tostring] | unique | sort | .[$n:$n + $m] | join(",")' "$RESULTS2")
mkdir -p "$work/second"
tau2_pass "$CTL" tau2 "$(tau2_retime "$RESULTS2" "$tasks2" "$day2" 0 "$work/second/retimed.json")" "$work/second" --tasks "$tasks2"
jq -e '.rows_read > 0 and ((.anomalies // []) | length) == 0 and (.late // "") == ""' "$work/second/tau2/pass.json" >/dev/null \
  || fail "the second import read no rows or reported anomalies: $(jq -c '{rows_read, anomalies}' "$work/second/tau2/pass.json")"
tau2_publish "$CTL" tau2 "$work/second"
listed=$("$CTL" book case list --profile tau2 | jq '.cases | length')
[[ "$listed" -eq $((CASES + CASES2)) ]] || fail "capsulectl lists $listed case books, not $((CASES + CASES2))"
daily "$day2" >"$work/daily2.json"
[[ $(jq '.reports | length' "$work/daily2.json") -eq "$CASES2" ]] || fail "not one report per case of $day2"
jq -e --argjson n "$CASES2" 'all(.closes[]; .already_closed == false and .window == [1, 3] and .window_records == 3 and .window_backfilled == 3)
                             and (.closes | length) == $n and .window_backfilled == 3 * $n' "$work/daily2.json" >/dev/null \
  || fail "$day2's Closes are not each one case's root, import and conversation, all backfilled: $(jq -c '[.closes[] | [.window, .window_records, .window_backfilled]]' "$work/daily2.json")"
report_days "$work/daily2.json" "$day2"

step "weekly-blind-expert: sample, then pause for the designated rater"
set +e
python3 judge/run_weekly.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --date "$day" --out "$work/runs" \
  | tee "$work/weekly-paused.json"
paused=${PIPESTATUS[0]}
set -e
[[ "$paused" -eq 3 ]] || fail "the weekly skill did not pause for ratings (exit $paused)"
[[ $(jq .frame "$work/weekly-paused.json") -eq $((CASES + CASES2)) ]] \
  || fail "the week's frame is not the $((CASES + CASES2)) reports of $day and $day2"
packets=$(jq -r '.status' "$work/weekly-paused.json" | sed 's/.* in //')
if grep -l '"verdict"\|"rationale"\|"stratum"' "$packets"/*.json >/dev/null; then fail "a blind packet shows the judge's verdict"; fi
run_dir="$(cd "$work/runs" && pwd)/$(jq -r .week "$work/weekly-paused.json" | tr ':' '-')/"
case "$(cd "$packets" && pwd)/" in "$run_dir"*) fail "the blind packets sit inside the run directory, beside the verdicts" ;; esac
printf 'blind packets: %s in %s, outside the run directory (no verdict, rationale or stratum in any)\n' "$(ls "$packets" | wc -l | tr -d ' ')" "$packets"

step "duplicate ratings for one case are refused before any rating is sealed"
shelf_state >"$work/state-before"
python3 judge/tests/stub_rater.py "$packets" | jq '. + [.[0]]' >"$work/ratings-duplicated.json"
set +e
python3 judge/run_weekly.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --date "$day" --out "$work/runs" \
  --ratings "$work/ratings-duplicated.json" --rater-ref "rater:stub-expert" --rater-role "test rater" --rater-qualification "a stand-in for this test" --stated-by designator >"$work/weekly-duplicated.json"
refused=$?
set -e
[[ "$refused" -eq 2 ]] && jq -e '.evidence_unavailable | contains("more than one rating")' "$work/weekly-duplicated.json" >/dev/null \
  || fail "a duplicated rating was not refused (exit $refused)"
shelf_state >"$work/state-after"
diff "$work/state-before" "$work/state-after" >/dev/null || fail "a refused rating set still sealed records"
printf 'refused: %s\n' "$(jq -r .evidence_unavailable "$work/weekly-duplicated.json")"

step "the designated rater's ratings (stand-in), then resume: calibration per pin, then the weekly Close"
# One packet whose judge verdict is met or not_met is rated not_evaluable, so the verb must leave that
# human-side pair out of k and n and count it. The stub judge's verdict is a function of the task id
# (judge/tests/stub_judge.py), so the expected counts are exact: the packets the judge itself left not_evaluable
# are excluded already.
python3 judge/tests/stub_rater.py "$packets" >"$work/ratings-stub.json"
python3 - "$packets" "$work/ratings-stub.json" "$work/ratings.json" "$work/expected-calibration.json" <<'PY'
import hashlib, json, pathlib, sys
packets, stub, out, expected = sys.argv[1:5]
verdict_of = {}
for packet in pathlib.Path(packets).glob("*.json"):
    shown = json.loads(packet.read_text())
    task = shown["case_id"].split(":")[2].removeprefix("task-")
    h = int(hashlib.sha256(f"judge:{task}".encode()).hexdigest(), 16)
    verdict_of[shown["packet_id"]] = "not_evaluable" if h % 7 == 0 else ("met" if h % 2 == 0 else "not_met")
ratings = json.loads(pathlib.Path(stub).read_text())
scorable = [r for r in ratings if verdict_of[r["packet_id"]] != "not_evaluable"]
assert scorable, "no packet whose judge verdict is met or not_met"
scorable[0]["rating"] = "not_evaluable"
pathlib.Path(out).write_text(json.dumps(ratings))
excluded = len(ratings) - len(scorable) + 1
pathlib.Path(expected).write_text(json.dumps({"drawn": len(ratings), "not_evaluable_count": excluded,
                                              "n": len(scorable) - 1}))
PY
set +e
python3 judge/run_weekly.py --profile tau2 --spec "$SPEC" --capsulectl "$CTL" --date "$day" --out "$work/runs" \
  --ratings "$work/ratings.json" --rater-ref "rater:stub-expert" --rater-role "test rater" --rater-qualification "a stand-in for this test" --stated-by designator | tee "$work/weekly.json"
resumed=${PIPESTATUS[0]}
set -e
jq -e '.shortfall == 0 and (.agreement | length) == 1 and (.calibration_summaries | length) == 1' "$work/weekly.json" >/dev/null \
  || fail "calibration summary is not one pin's k of n"
# The verb scores the pairs (capsule-cli judge/judge.go): the log counts the pairs left out apart from k of n,
# exactly as expected above, and the log's per-pin k and n are the sums of the sealed record's per-clause k of n.
jq -e --slurpfile e "$work/expected-calibration.json" '.agreement[0] | .not_evaluable_count == $e[0].not_evaluable_count
    and .out_of_scope_count == 0 and .unrecognized_label_count == 0 and .n == $e[0].n and .k <= .n' "$work/weekly.json" >/dev/null \
  || fail "the log's agreement does not count the pairs left out apart from k of n ($(jq -c .agreement "$work/weekly.json"); expected $(jq -c . "$work/expected-calibration.json"))"
sealed=$("$CTL" get --profile tau2 --capsule-id "$(jq -r '.calibration_summaries[0]' "$work/weekly.json")" \
  | jq -c '.artifacts[] | select(.name == "payload") | .content | if type == "string" then fromjson else . end')
[[ $(jq -c '[.clauses[].agreement.k] | add' <<<"$sealed") == $(jq -c '.agreement[0].k' "$work/weekly.json") \
  && $(jq -c '[.clauses[].agreement.n] | add' <<<"$sealed") == $(jq -c '.agreement[0].n' "$work/weekly.json") ]] \
  || fail "the sealed summary's per-clause k of n does not add up to the log's per-pin k and n"
[[ "$resumed" -eq 0 ]] && jq -e '.close.already_closed == false and .sample_manifest_reused' "$work/weekly.json" >/dev/null \
  || fail "the week across $day and $day2 did not close on its first sample (exit $resumed)"
[[ $(jq -r .sample_manifest "$work/weekly.json") == $(jq -r .sample_manifest "$work/weekly-paused.json") ]] \
  || fail "the resume sealed another sample manifest"
weekly_close=sealed

step "each rating is sealed at the time the rater gave, not the week's end (#863)"
python3 - "$CTL" "$work/ratings.json" <<'PYEOF' || fail "a sealed rating does not carry the rater's rated_at"
import datetime, json, sys
ctl, given = sys.argv[1], {r["rated_at"] for r in json.load(open(sys.argv[2]))}
(rated_at,) = given  # the stand-in rates every packet at one time, at a -06:00 offset
utc = datetime.datetime.fromisoformat(rated_at).astimezone(datetime.timezone.utc)
sys.path[:0] = ["judge", "compiler"]
from capsulectl_calls import list_capsules, run
sealed = []
for e in list_capsules(ctl, "tau2"):
    if e.get("record_type") != "own_capsule":
        continue
    got = run(ctl, "get", "--profile", "tau2", "--capsule-id", e["capsule_id"])
    body = next((a["content"] for a in got["artifacts"] if a.get("name") == "payload"), {})
    if isinstance(body, dict) and body.get("record_version") == "human-rating/v1":
        stamp = datetime.datetime.fromisoformat(got["capsule"]["timestamp"].replace("Z", "+00:00"))
        assert body["rated_at"] == rated_at, (e["capsule_id"], body["rated_at"], rated_at)
        assert stamp == utc, (e["capsule_id"], got["capsule"]["timestamp"], rated_at)
        sealed.append(e["capsule_id"])
assert sealed, "no human-rating/v1 capsule in the profile book"
print(f"{len(sealed)} ratings sealed with rated_at {rated_at} as given, capsule timestamp {utc.isoformat()}")
PYEOF

step "every capsule verifies offline: each case book's published capsules, the profile book, the Close files"
# Each case book's published capsules (conversation, clause reports) are read from its case_bundle; the book's own
# records (root, import, index, Close, disclosure) are not capsules `get` serves, and each case_bundle, which holds
# them all, is checked with the AAC verifier below.
mkdir -p "$work/case-bundles"
python3 - "$CTL" "$work/case-bundles" <<'PYEOF' >"$work/record-ids.txt"
import json, pathlib, sys
sys.path[:0] = ["judge", "compiler"]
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
step "each case's records are dated to its day and say they are a backfill's; its reports are live"
# From each case_bundle: the records the backfill placed (root, import record, conversation: seq 1 to 3) carry the
# case's day as committed_at, the header member `placement` (a stated, self-attested time, never `witnessed`) and the
# time the book really committed them (`actual_commit_at`, after the day: when the backfill ran); every other record
# (the judge's reports, index and disclosure records, the Closes) is committed after the day, has no `placement`, and a
# Close states how many records of its window are placed.
python3 - "$work/case-bundles" "$work/daily.json" "$work/daily2.json" "$day" "$day2" <<'PYEOF' || fail "a case book's records are not dated to its case's day, or do not say they are a backfill's"
import datetime, glob, json, sys
folder, days = sys.argv[1], {}
for path, day in ((sys.argv[2], sys.argv[4]), (sys.argv[3], sys.argv[5])):
    for close in json.load(open(path))["closes"]:
        days[close["case"]] = day
seen = set()
for path in sorted(glob.glob(f"{folder}/case-*.json")):
    bundle = json.load(open(path))
    headers = {}
    for d in bundle["disclosures"].values():
        h = d.get("agent_input", {})
        if "seq" in h and "committed_at" in h:
            headers[h["seq"]] = h
    for r in bundle["records"]:
        h = r.get("evidence_record_header")
        if h:
            headers[h["seq"]] = h
    case = next(h["book_id"] for h in headers.values() if h.get("book_id"))[len("tau2-airline/case/"):]
    day = days[case]
    seen.add(case)
    placed = {s: h for s, h in headers.items() if "placement" in h}
    assert sorted(placed) == [1, 2, 3], (case, sorted(placed))
    for s, h in placed.items():
        assert h["committed_at"][:10] == day, (case, s, h["committed_at"], day)
        assert h["placement"]["clock"] == "stated" and h["placement"]["time_rung"] == "self_attested", (case, s, h["placement"])
        assert h["placement"]["actual_commit_at"][:10] > day, (case, s, h["placement"])
    for s, h in headers.items():
        if s not in placed:
            assert h["committed_at"][:10] > day and "placement" not in h, (case, s, h)
    closes = [h for h in headers.values() if h.get("record_type") == "close"]
    assert any(h.get("placed_records") == 3 for h in closes), (case, closes)
assert seen == set(days), (sorted(seen), sorted(days))
print(f"{len(seen)} case books: root, import record and conversation at the case's day, self-attested, with the real commit time; reports, indexes and Closes live")
PYEOF

# The profile book's Capsules: what it published and what this profile sealed itself (the weekly run's
# manifest, ratings, calibration summary and skill actions are own_capsule entries).
"$CTL" cll list --profile tau2 --all --limit 1000 \
  | jq -r '.entries[] | select(.record_type == "published_capsule" or .record_type == "own_capsule") | .capsule_id // empty' \
  >"$work/profile-ids.txt"
own=$("$CTL" cll list --profile tau2 --all --limit 1000 | jq '[.entries[] | select(.record_type == "own_capsule")] | length')
[[ "$own" -gt 0 ]] || fail "the profile book lists no own_capsule entry, yet the weekly run sealed its manifest and ratings there"
cat "$work/profile-ids.txt" >>"$work/record-ids.txt"
daily_closes=$(jq -r '.closes[].capsule' "$work/daily.json" "$work/daily2.json")
weekly_close_capsule=$(jq -r .close.capsule "$work/weekly.json")
closes=$daily_closes$'\n'$weekly_close_capsule
res=$(sort -u "$work/record-ids.txt" | parallel_verify id) || fail "$(grep '^FAIL' <<<"$res" | paste -sd ';' -)"
verified=$(grep -c '^ok$' <<<"$res" || true)
res=$(printf '%s\n' "$closes" | parallel_verify file) || fail "$(grep '^FAIL' <<<"$res" | paste -sd ';' -)"
verified=$((verified + $(grep -c '^ok$' <<<"$res" || true)))
printf '%s records verified with capsulectl verify (case books, profile book, Close files)\n' "$verified"

step "bundles verify with the neutral AAC bundle verifier (tests/aacverify)"
"$CTL" bundle --profile tau2 --root "$(jq -r ".calibration_summaries[0]" "$work/weekly.json")" --out "$work/calibration-bundle.json"
bundles=$(jq -r '.closes[].bundle' "$work/daily.json" "$work/daily2.json")$'\n'$work/calibration-bundle.json$'\n'$(ls "$work/case-bundles"/*.json)
bundles+=$'\n'$(jq -r .close.bundle "$work/weekly.json")
for bundle in $bundles; do
  printf '%s: ' "$(basename "$(dirname "$bundle")")/$(basename "$bundle")"
  "$work/bin/aacverify" "$bundle" || fail "$bundle does not verify"
done

step "summary"
jq -c '{day, cases, verdicts, closes: (.closes | length), window_records, window_backfilled}' "$work/daily.json"
jq -c '{week, frame, drawn, rated, shortfall, agreement, close, evidence_unavailable}' "$work/weekly.json"
printf 'elapsed: %ss\nFRESH-ENV: PASS (weekly Close %s for the week of %s and %s)\n' "$(($(date +%s) - start))" "$weekly_close" "$day" "$day2"
