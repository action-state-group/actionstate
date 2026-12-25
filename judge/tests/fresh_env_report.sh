#!/usr/bin/env bash
# The evidencebook-report skill's done-means, run for real against capsulectl
# and the capsulectl-book plugin: a sealed and checked EvidenceBook report
# (grade 2) whose page `book report check` matches, the same page tampered with
# no longer matching, and a question with no Terms Pack refused honestly. The
# cases are case books, one per ticket (`book backfill run --case-books`), and
# a last step imports every ticket of the file and lists one person's books
# from the shelf.
#
#   judge/tests/fresh_env_report.sh [LOG_FILE]
#
# Environment:
#   CAPSULECTL     a capsulectl binary that loads the capsulectl-book plugin
#                  (required; with CAPSULECTL_PLUGIN_ROOTS pointing at the
#                  plugin when it is not on a default root). `book report
#                  build --seal` and `book report check` are on evidencebook
#                  main, not yet in a capsulectl-book release.
#   CASES          how many recorded tau2 airline runs to report on (default: 4)
#
# The book is new, in a temporary HOME, and the report goes the no-judge path
# (judge/run_case_set.py with compiler/specs/tau2-airline-no-judge.yaml): every
# claim is computed from the sealed conversations, so no model and no judge runs.
# The cases are the recorded runs in airline-data/, imported through
# tau2_reader.py and `capsulectl book backfill run --case-books`.
set -euo pipefail

CTL=${CAPSULECTL:?set CAPSULECTL to a capsulectl that loads the capsulectl-book plugin}
CASES=${CASES:-4}
REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)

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
log=${1:-$work/fresh-env-report.log}
# tee ignores INT and TERM so a signal to the process group does not close the pipe before the cleanup trap has run (a write to it would be SIGPIPE)
exec > >(trap "" INT TERM HUP; exec tee "$log") 2>&1
tee_pid=$!
step() { printf '\n== %s ==\n' "$*"; }
fail() { printf 'FRESH-ENV-REPORT: FAIL -- %s\n' "$*"; exit 1; }

export HOME=$work/home XDG_CONFIG_HOME=$work/home/.config
mkdir -p "$XDG_CONFIG_HOME"
"$CTL" book report check --help >/dev/null 2>&1 || fail "$CTL has no \`book report check\` (capsulectl-book plugin missing or too old)"

step "a book: keys, profile, store"
"$CTL" key generate --output "$work/producer.seed" >"$work/producer.json"
"$CTL" key generate --output "$work/checkpoint.seed" >"$work/checkpoint.json"
"$CTL" profile create --name report --type jsonl --jsonl-path "$work/store" \
  --namespace report --log-id report-log --log book --operator report-demo \
  --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
  --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
"$CTL" store init --profile report >/dev/null

# the reader needs rfc8785
python3 -m venv "$work/venv" >/dev/null
PIP_RETRY_PYTHON="$work/venv/bin/python" bash "$REPO/.github/scripts/pip-install-retry.sh" --quiet -r "$REPO/scripts/skills-requirements.txt"
export PATH="$work/venv/bin:$PATH"

step "import $CASES recorded tau2 airline runs, one case book each, then publish each conversation into its book"
# shellcheck source=judge/tests/tau2_book.sh
source "$REPO/judge/tests/tau2_book.sh"
TAU2_REPO=$REPO
RESULTS=$REPO/examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json
tau2_pass "$CTL" report "$RESULTS" "$work" --tasks "$(tau2_tasks "$RESULTS" "$CASES")"
tau2_publish "$CTL" report "$work"
[[ $("$CTL" book case list --profile report | jq '.cases | length') -eq "$CASES" ]] || fail "the shelf does not list $CASES case books"
day=$(date -u +%F)

step "grade 2: run_case_set.py --seal over the case books (the no-judge spec), then report check"
python3 "$REPO/judge/run_case_set.py" --profile report --spec "$REPO/compiler/specs/tau2-airline-no-judge.yaml" \
  --date "$day" --generated-at "$(date -u +%FT%TZ)" --holder-checkpoint-key "$(jq -r .public_key "$work/checkpoint.json")" \
  --capsulectl "$CTL" --out "$work/run" --seal >"$work/run.json" \
  || fail "run_case_set.py --seal did not hand over a checked page: $(jq -c '.evidence_unavailable // .' "$work/run.json" 2>/dev/null)"
[[ -f "$work/run/report.html" ]] || fail "no page handed over"
[[ $(jq .cases "$work/run.json") -eq "$CASES" && $(jq -r .judge_backend "$work/run.json") == null ]] \
  || fail "the report does not cover the $CASES case books with no judge: $(jq -c '{cases, judge_backend}' "$work/run.json")"
cp "$work/run/report.html" "$work/report.html"
"$CTL" book report check --profile report --page "$work/report.html" >"$work/check.json" \
  || fail "report check refuses the handed-over page: $(cat "$work/check.json")"
[[ $(jq -r '"\(.page) \(.bundle_verification // .verification)"' "$work/check.json") == "match VALID" ]] \
  || fail "report check does not say match VALID: $(cat "$work/check.json")"
printf 'report check: %s\n' "$(jq -c . "$work/check.json")"

step "grade 1: a narration over the verified Result cites it and reads every number from it"
bundle=$work/run/work/bundle.json
"$CTL" verify --profile report --bundle "$bundle" >"$work/verify.json" || true
[[ $(jq -r .verdict "$work/verify.json") == VALID ]] || fail "the Result's bundle does not verify: $(cat "$work/verify.json")"
root=$(jq -r .root "$bundle")
jq --arg r "$root" '.disclosures[$r].agent_input.statement' "$bundle" >"$work/result.json"
evaluated=$(jq -r .aggregate.coverage.evaluated_population "$work/result.json")
cat >"$work/narration.txt" <<EOF
The sealed report for $day [$root] evaluated $evaluated checks.
Tell me if you'd like an EvidenceBook version of this: sealed, checked, and the same page anyone can verify.
Narrated by your agent, from your records.
EOF
python3 "$REPO/judge/narration_check.py" --narration "$work/narration.txt" --record "$root=$work/result.json" \
  || fail "a narration that reads its numbers from the cited Result fails the check"
# A total the Result does not hold: the agent added it up itself.
computed=$(python3 -c "
import json, sys
sys.path.insert(0, sys.argv[2])
from narration_check import numbers_in
held = numbers_in(json.load(open(sys.argv[1])), set())
print(next(n for n in range(2, 10000) if str(n) not in held))
" "$work/result.json" "$REPO/judge")
sed "s/evaluated $evaluated checks\./evaluated $evaluated checks, $computed in all./" "$work/narration.txt" >"$work/computed.txt"
set +e
python3 "$REPO/judge/narration_check.py" --narration "$work/computed.txt" --record "$root=$work/result.json" >"$work/computed.json"
computed_exit=$?
set -e
[[ "$computed_exit" -eq 1 ]] && jq -e --arg n "$computed" '.findings | any(startswith("states " + $n + " "))' "$work/computed.json" >/dev/null \
  || fail "a narration stating a number the Result does not hold passed: $(cat "$work/computed.json")"
printf 'narration: passes; with a computed %s: %s\n' "$computed" "$(jq -r '.findings[0]' "$work/computed.json")"

step "the same page with one byte changed no longer matches"
python3 -c "
import sys
page = open(sys.argv[1], 'rb').read()
at = page.rindex(b'</html>')
open(sys.argv[2], 'wb').write(page[:at] + b'<!-- edited -->' + page[at:])
" "$work/report.html" "$work/edited.html"
set +e
"$CTL" book report check --profile report --page "$work/edited.html" >"$work/edited-check.json" 2>/dev/null
edited=$?
set -e
[[ "$edited" -ne 0 && $(jq -r .page "$work/edited-check.json") != "match" ]] \
  || fail "an edited page still checks: $(cat "$work/edited-check.json")"
printf 'edited page: exit %s, %s\n' "$edited" "$(jq -c . "$work/edited-check.json")"

step "a question with no Terms Pack: an honest refusal, no count"
set +e
python3 "$REPO/compiler/packs.py" refuse >"$work/refusal.json"
refused=$?
set -e
[[ "$refused" -eq 3 ]] || fail "packs.py refuse exited $refused, not 3"
# No count anywhere outside the pack titles it names.
jq -e '.refused == "no_pack" and (.packs | index("everyday-rules"))
       and (reduce .titles[] as $t (.say; split($t) | join("")) | test("[0-9]") | not)' \
  "$work/refusal.json" >/dev/null || fail "the refusal is not the honest one: $(cat "$work/refusal.json")"
printf 'refused: %s\n' "$(jq -r .say "$work/refusal.json")"

step "the same airline tickets, one book each: the shelf lists one person's books"
# A second profile (its own store): every ticket of the file is its own case book, with the person its task names.
"$CTL" profile create --name tickets --type jsonl --jsonl-path "$work/tickets-store" \
  --namespace report --log-id report-tickets --log book --operator report-demo \
  --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
  --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
"$CTL" store init --profile tickets >/dev/null
mkdir -p "$work/tickets"
tau2_pass "$CTL" tickets "$RESULTS" "$work/tickets"
shelf=$("$CTL" book case list --profile tickets) || fail "book case list failed"
[[ $(jq '.cases | length' <<<"$shelf") -eq 50 ]] || fail "the shelf lists $(jq '.cases | length' <<<"$shelf") ticket books, not 50"
[[ $(jq '[.cases[] | select(.person.named)] | length' <<<"$shelf") -eq 50 ]] || fail "a ticket book does not name its person"
person=sophia_silva_7557
mine=$("$CTL" book case list --profile tickets --person "$person") || fail "book case list --person failed"
[[ $(jq '.cases | length' <<<"$mine") -eq 5 ]] || fail "$person has $(jq '.cases | length' <<<"$mine") ticket books on the shelf, not 5"
# every person on the shelf lists the same books the reader's plan puts under them
people=0
for p in $(jq -r '[.conversations[].person] | unique[]' "$work/tickets/tau2/plan.json"); do
  want=$(jq -r --arg p "$p" '[.conversations[] | select(.person == $p) | .book_id] | sort | join(",")' "$work/tickets/tau2/plan.json")
  got=$("$CTL" book case list --profile tickets --person "$p" | jq -r '[.cases[].case] | sort | join(",")')
  [[ "$got" == "$want" ]] || fail "the shelf lists $got for $p, the plan has $want"
  people=$((people + 1))
done
several=$(jq '[.conversations[].person] | group_by(.) | map(select(length >= 2 and length <= 5)) | length' "$work/tickets/tau2/plan.json")
[[ "$several" -eq 10 ]] || fail "$several people have 2 to 5 ticket books, not 10"
printf '50 ticket books on the shelf, %s people; %s has 5 of them; %s people have 2 to 5\n' "$people" "$person" "$several"

step "the pass again: each ticket keeps the batch of the pass that brought it its rows"
first_batch=$(jq -r .import_batch "$work/tickets/tau2/pass.json")
cp "$work/tickets/tau2/pass.json" "$work/tickets/tau2/pass-1.json"
tau2_pass "$CTL" tickets "$RESULTS" "$work/tickets"
[[ $(jq -r .import_batch "$work/tickets/tau2/pass.json") != "$first_batch" ]] || fail "the second pass has the first pass's batch"
[[ $(jq -s '[.[].provenance_mode.import_batch] | unique | length' "$work/tickets/tau2/requests"/task-*.json) -eq 1 \
  && $(jq -rs '.[0].provenance_mode.import_batch' "$work/tickets/tau2/requests"/task-*.json) == "$first_batch" ]] \
  || fail "a ticket's seal request names a batch other than the pass that brought it its rows ($first_batch)"
printf 'second pass %s found nothing new; every request still names %s\n' "$(jq -r .import_batch "$work/tickets/tau2/pass.json")" "$first_batch"

step "one ticket's Capsule goes into its own book"
ticket=$(jq -r '.conversations[0].book_id' "$work/tickets/tau2/plan.json")
request=$work/tickets/tau2/requests/task-$(jq -r '.conversations[0].task_id' "$work/tickets/tau2/plan.json").json
"$CTL" book case publish --profile tickets --case "$ticket" --request "$request" >"$work/tickets/published.json" \
  || fail "book case publish refuses the ticket's seal request: $(cat "$work/tickets/published.json")"
[[ $(jq -r '[.cases[] | select(.case == "'"$ticket"'") | .records] | first' <("$CTL" book case list --profile tickets)) -ge 3 ]] \
  || fail "the ticket's own book did not take its Capsule"
printf '%s: its Capsule is in its own book\n' "$ticket"

step "the ticket's Capsule reads back through the profile and verifies"
capsule=$(jq -r .capsule_id "$work/tickets/published.json")
"$CTL" get --profile tickets --capsule-id "$capsule" --raw --output "$work/tickets/read-back.json" >/dev/null \
  || fail "get --profile tickets does not resolve the case book's Capsule $capsule"
[[ $(jq -r .capsule_id "$work/tickets/read-back.json") == "$capsule" ]] \
  || fail "get --profile tickets returned another Capsule than $capsule"
"$CTL" verify --profile tickets --capsule "$work/tickets/read-back.json" >"$work/tickets/read-back-verify.json" \
  || fail "verify refuses the case book's Capsule: $(cat "$work/tickets/read-back-verify.json")"
[[ $(jq -r '[.capsule_identity, .producer_signature_and_trust] | join(",")' "$work/tickets/read-back-verify.json") == passed,passed ]] \
  || fail "the read-back Capsule's identity or signature did not pass: $(cat "$work/tickets/read-back-verify.json")"
printf '%s: read back by id through the profile, identity and signature pass\n' "$capsule"

step "the report profile's checkpoint verifies offline in the book plugin"
cp_out=$("$CTL" cll checkpoint create --profile report) || fail "cll checkpoint create failed: $cp_out"
window=$(jq -r .log_id <<<"$cp_out")
[[ $window == */* ]] || fail "the checkpoint names $window, not a month window of the profile's log"
jq -n --arg c "$(jq -r .statement <<<"$cp_out")" '{checkpoint: $c}' >"$work/proof.json"
book=$("$CTL" plugin ls | jq -r '.plugins[] | select(.name == "book") | .path')
rc=0
"$book" cll verify --profile report --proof "$work/proof.json" >"$work/proof-verify.json" 2>/dev/null || rc=$?
[[ $rc -eq 3 ]] || fail "the plugin's cll verify exits $rc, not 3 (partial: no inclusion proof): $(cat "$work/proof-verify.json")"
[[ $(jq -r '[.checkpoint_signature_and_trust, .embedded_consistency, .checkpoint_log_id] | join(",")' "$work/proof-verify.json") == "passed,passed,$window" ]] \
  || fail "the checkpoint did not verify: $(cat "$work/proof-verify.json")"
printf 'checkpoint of %s: signature, trust and consistency pass\n' "$window"

printf '\nFRESH-ENV-REPORT: PASS\n'
