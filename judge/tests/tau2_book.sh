# Sourced by tests/fresh_env*.sh: how tau2 airline runs enter a profile's case shelf, the way an agent host's logs do.
#
#   examples/quickstart/tau2_reader.py rows    the recorded runs -> backfill-source-record/v0 rows, one case per conversation
#   capsulectl book backfill run --case-books --place-at-stated-time   one pass over the rows: each conversation its own case book on the
#                                          profile's shelf (evidencebook#1209), with its person and its import record
#   examples/quickstart/tau2_reader.py cases   one seal request per conversation, provenance_mode "backfilled", naming
#                                          the import record of its own ticket's book
#   capsulectl book case publish --case --backfilled   each seal request into its ticket's book, committed at the
#                                          ticket's stated day (tau2_publish)
#
# Needs the caller's step/fail and TAU2_REPO (the skills checkout).
#
# The reader marks no handoff row (--no-handoff): the pipelines judge conversations, and a handoff would retain
# rows as Tier B Capsules in the books, which these tests do not look at.

# tau2_tasks RESULTS N: the first N trial-0 tasks of the file (by task id as a string, the order the pipelines take
# them in), as the reader's --tasks takes them.
tau2_tasks() { jq -r --argjson n "$2" '[.simulations[] | select(.trial == 0) | .task_id | tostring] | unique | sort | .[:$n] | join(",")' "$1"; }

# tau2_retime RESULTS TASKS DAY STEP OUT [DAYS]: a test copy of RESULTS with TASKS on DAY, DAY+STEP, ... (judge/tests/tau2_retime.py);
# prints OUT, the results file to pass on.
tau2_retime() { mkdir -p "$(dirname "$5")" && python3 "${TAU2_REPO:-.}/judge/tests/tau2_retime.py" "$1" "$5" "$2" "$3" "$4" "${@:6}" && printf '%s\n' "$5"; }

# tau2_pass CTL PROFILE RESULTS WORK [READER ARGS...]: the pass runs in PROFILE (a profile whose store is initialised),
# at the wall clock, as an agent host's does; READER ARGS go to `tau2_reader.py rows` (--tasks, ...; without --tasks every ticket of the file). Seal requests: WORK/tau2/requests/task-*.json, each for the
# book its plan line names (WORK/tau2/plan.json).
tau2_pass() {
  local ctl=$1 profile=$2 results=$3 work=$4 rc=0
  shift 4
  python3 "${TAU2_REPO:-.}/examples/quickstart/tau2_reader.py" rows --results "$results" --no-handoff --out "$work/tau2" "$@" >/dev/null
  "$ctl" book backfill run --profile "$profile" --case-books --place-at-stated-time --source "$work/tau2/rows.jsonl" >"$work/tau2/pass.json" || rc=$?
  [[ $rc -eq 0 || $rc -eq 3 ]] || fail "capsulectl book backfill run --case-books exited $rc"
  # each ticket's request names the import batch of its own book's record, which a repeated pass keeps
  python3 "${TAU2_REPO:-.}/examples/quickstart/tau2_reader.py" cases --plan "$work/tau2" --pass "$work/tau2/pass.json" >/dev/null
  printf 'import pass %s: %s rows read, %s case books; %s seal requests\n' "$(jq -r .import_batch "$work/tau2/pass.json")" \
    "$(jq -r .rows_read "$work/tau2/pass.json")" "$(jq '.cases | length' "$work/tau2/pass.json")" "$(ls "$work/tau2/requests" | wc -l | tr -d ' ')"
}

# tau2_publish CTL PROFILE WORK: every seal request of the pass into its own ticket's book. --backfilled commits the
# conversation Capsule at the day the pass placed the ticket's book on (its request is backfilled and self-attested and
# names that book's import record), so the Close for that day covers it; the judge's later reports are not placed.
tau2_publish() {
  local ctl=$1 profile=$2 work=$3 task book n=0
  while read -r task book; do
    "$ctl" book case publish --profile "$profile" --case "$book" --backfilled --request "$work/tau2/requests/task-$task.json" >/dev/null \
      || fail "book case publish refuses the seal request of $book"
    n=$((n + 1))
  done < <(jq -r '.conversations[] | "\(.task_id) \(.book_id)"' "$work/tau2/plan.json")
  printf '%s conversations, each in its own case book\n' "$n"
}
