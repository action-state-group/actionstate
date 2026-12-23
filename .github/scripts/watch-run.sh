#!/usr/bin/env bash
# watch-run.sh RUN -- waits for a workflow run that was just dispatched and exits with its result (`gh run watch --exit-status`).
# GitHub can answer 404 for a run it has just created, which `gh run watch` takes as a failure (actionstate/v0.44.0,
# deal/python's publisher). So the run is asked for first, for up to two minutes while it answers 404; any other error, or
# a 404 that lasts, stops with that message.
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
exec gh run watch "$run" --interval 30 --exit-status </dev/null
