# Sourced by tests/fresh_env*.sh: how tau2 airline runs enter a book, the way an agent host's logs do.
#
#   demo/quickstart/tau2_reader.py rows    the recorded runs -> backfill-source-record/v0 rows
#   capsulectl book backfill run           one pass over the rows: the import record (window, gaps)
#   demo/quickstart/tau2_reader.py cases   one seal request per conversation, provenance_mode "backfilled"
#
# One book per ticket (tau2_pass_case_books, below) is the other way in: `rows --case-books` and `book backfill run
# --case-books` place each conversation in its own case book on the profile's shelf, with its person.
#
# Needs the caller's step/fail, TAU2_REPO (the skills checkout), and in $work the producer and checkpoint
# seeds and key files (producer.seed, checkpoint.seed, producer.json, checkpoint.json).
#
# The reader marks no handoff row (--no-handoff): the pipelines judge conversations, and a pass that
# retained rows as Tier B Capsules could not be seeded at a past day (tests/bookfixture).

# The pass reads the first CASES tasks of the file (by task id as a string, the order the pipelines take them in).
tau2_tasks() { jq -r --argjson n "$2" '[.simulations[] | select(.trial == 0) | .task_id | tostring] | unique | sort | .[:$n] | join(",")' "$1"; }

# tau2_pass_live CTL PROFILE RESULTS WORK CASES: the pass runs in PROFILE (a profile whose store is initialised),
# at the wall clock, as an agent host's does. Seal requests: WORK/tau2/requests/task-*.json.
tau2_pass_live() {
  local ctl=$1 profile=$2 results=$3 work=$4 cases=$5 rc=0
  python3 "${TAU2_REPO:-.}/demo/quickstart/tau2_reader.py" rows --results "$results" --tasks "$(tau2_tasks "$results" "$cases")" --no-handoff --out "$work/tau2" >/dev/null
  "$ctl" book backfill run --profile "$profile" --source "$work/tau2/rows.jsonl" >"$work/tau2/pass.json" || rc=$?
  [[ $rc -eq 0 || $rc -eq 3 ]] || fail "capsulectl book backfill run exited $rc"
  tau2_cases "$work"
}

# tau2_pass_scratch CTL FIXTURE RESULTS WORK AT CASES: for a pipeline that judges a day that has ended. `book
# backfill run` stamps imported_at with the wall clock and has no clock flag, so the pass runs in a scratch
# profile (same keys, namespace, log and operator as the book), and its import record is seeded into the
# book at AT with the cases: `bookfixture seed --import-record WORK/tau2/import-record.json`.
tau2_pass_scratch() {
  local ctl=$1 fixture=$2 results=$3 work=$4 at=$5 cases=$6 rc=0
  python3 "${TAU2_REPO:-.}/demo/quickstart/tau2_reader.py" rows --results "$results" --tasks "$(tau2_tasks "$results" "$cases")" --no-handoff --out "$work/tau2" >/dev/null
  "$ctl" profile create --name tau2-pass --type jsonl --jsonl-path "$work/tau2-pass-store" \
    --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
    --signing-key-file "$work/producer.seed" --trusted-key "$(jq -r .public_key "$work/producer.json")" \
    --checkpoint-signing-key-file "$work/checkpoint.seed" --checkpoint-trusted-key "$(jq -r .public_key "$work/checkpoint.json")" >/dev/null
  # a new store is made a windowed shelf by `store init`, so the single book is created first
  "$fixture" seed --store "$work/tau2-pass-store" --log-id tau2-airline --operator tau2-demo --namespace tau2 \
    --signing-key-file "$work/producer.seed" --checkpoint-key-file "$work/checkpoint.seed" --at "$at"
  "$ctl" store init --profile tau2-pass >/dev/null
  "$ctl" book backfill run --profile tau2-pass --source "$work/tau2/rows.jsonl" >"$work/tau2/pass.json" || rc=$?
  [[ $rc -eq 0 || $rc -eq 3 ]] || fail "capsulectl book backfill run exited $rc"
  jq 'del(.summary, .import_record_id)' "$work/tau2/pass.json" >"$work/tau2/import-record.json"
  tau2_cases "$work"
}

# tau2_case_books CTL PROFILE RESULTS WORK: one book per ticket. The pass runs over EVERY ticket of RESULTS (trial 0) in
# PROFILE, a profile whose store is initialised, at the wall clock: each conversation is its own case book on the
# profile's case shelf (evidencebook#1209), with its person. The pipelines that judge or report over many tickets read
# one book (tau2_pass_live, tau2_pass_scratch) until one Result over many case books exists (evidencebook#1210).
# The seal requests (WORK/tau2/requests/task-*.json) each go to its ticket's book with `book case publish --case`.
tau2_pass_case_books() {
  local ctl=$1 profile=$2 results=$3 work=$4 rc=0
  python3 "${TAU2_REPO:-.}/demo/quickstart/tau2_reader.py" rows --results "$results" --case-books --no-handoff --out "$work/tau2" >/dev/null
  "$ctl" book backfill run --profile "$profile" --case-books --source "$work/tau2/rows.jsonl" >"$work/tau2/pass.json" || rc=$?
  [[ $rc -eq 0 || $rc -eq 3 ]] || fail "capsulectl book backfill run --case-books exited $rc"
  # each ticket's request names the import batch of its own book's record, which a repeated pass keeps
  python3 "${TAU2_REPO:-.}/demo/quickstart/tau2_reader.py" cases --plan "$work/tau2" --pass "$work/tau2/pass.json" >/dev/null
  printf 'import pass %s: %s rows read, %s case books; %s seal requests\n' "$(jq -r .import_batch "$work/tau2/pass.json")" \
    "$(jq -r .rows_read "$work/tau2/pass.json")" "$(jq '.cases | length' "$work/tau2/pass.json")" "$(ls "$work/tau2/requests" | wc -l | tr -d ' ')"
}

tau2_cases() {
  local work=$1
  python3 "${TAU2_REPO:-.}/demo/quickstart/tau2_reader.py" cases --plan "$work/tau2" \
    --import-batch "$(jq -r .import_batch "$work/tau2/pass.json")" --imported-at "$(jq -r .imported_at "$work/tau2/pass.json")" >/dev/null
  [[ $(jq '.retained | length' "$work/tau2/pass.json") -eq 0 ]] || fail "the pass retained rows as Tier B Capsules"
  printf 'import pass %s: %s rows read, %s gaps declared; %s seal requests\n' "$(jq -r .import_batch "$work/tau2/pass.json")" \
    "$(jq -r .rows_read "$work/tau2/pass.json")" "$(jq '.gaps | length' "$work/tau2/pass.json")" "$(ls "$work/tau2/requests" | wc -l | tr -d ' ')"
}
