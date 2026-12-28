#!/usr/bin/env bash
# watch-run.sh RUN -- waits for a workflow run that was just dispatched and exits with its result (`gh run watch --exit-status`).
# GitHub can answer 404 for a run it has just created, which `gh run watch` takes as a failure (actionstate/v0.44.0,
# deal/python's publisher). So the run is asked for first, for up to two minutes while it answers 404; any other error, or
# a 404 that lasts, stops with that message.
#
# A publisher that failed or was cut off can be re-run (`gh run rerun RUN`), which keeps the run's id: the run is
# then watched again (actionstate#3878). The whole run, never `--failed`: that keeps a passed job's old "publish"
# answer, and a job that failed after its upload would upload again. A new attempt is waited for up to WATCH_RUN_RERUN_TRIES times
# WATCH_RUN_RERUN_PAUSE seconds (30 minutes); with none, the failure is the result.
set -euo pipefail
(($# == 1)) || { echo "usage: $0 RUN" >&2; exit 2; }
run=$1
tries=${WATCH_RUN_TRIES:-24} pause=${WATCH_RUN_PAUSE:-5}
for ((i = 1; ; i++)); do
  if err=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run" 2>&1 >/dev/null </dev/null); then break; fi
  if [[ "$err" != *"HTTP 404"* || $i -ge $tries ]]; then
    printf '%s\n' "$err" >&2
    echo "watch-run: run $run is not readable" >&2
    exit 1
  fi
  sleep "$pause"
done
reruns=${WATCH_RUN_RERUN_TRIES:-30} rerun_pause=${WATCH_RUN_RERUN_PAUSE:-60}
waited=0 failed=0
while :; do
  rc=0
  gh run watch "$run" --interval 30 --exit-status </dev/null || rc=$?
  ((rc)) || exit 0
  # `gh run watch` also fails on a network or API error, so the run's own state says what happened
  while :; do
    sleep "$rerun_pause"
    state=$(gh api "repos/$GITHUB_REPOSITORY/actions/runs/$run" --jq '"\(.run_attempt) \(.status) \(.conclusion)"' 2>/dev/null </dev/null) || state=""
    read -r attempt status conclusion <<<"$state" || true
    if [[ "$attempt" =~ ^[0-9]+$ ]]; then
      [[ "$status $conclusion" != "completed success" ]] || exit 0
      [[ "$status" == completed ]] || break # still running, or a new attempt: watch it
      if ((attempt > failed)); then
        failed=$attempt waited=0
        echo "watch-run: run $run attempt $attempt: $conclusion; waiting for a new attempt (gh run rerun $run)" >&2
      fi
    fi
    ((++waited < reruns)) || exit "$rc"
  done
done
