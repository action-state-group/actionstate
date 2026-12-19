#!/usr/bin/env bash
# pip-install-retry.sh <pip install arguments>: `pip install` with bounded retries (evidencebook#2141).
#
# A requirement installed from git (scripts/skills-requirements.txt's capsule-engine, which pulls
# capsule-ledger, and the countersigner's capsule-anchor) makes pip clone github.com, and one stalled
# clone used to fail the whole job after 300 s. This runs the same pip command up to three times,
# sleeping 15 s then 45 s between attempts, and exits with the last attempt's status. It retries any
# nonzero status, not only a clone failure, so a permanent error (a bad pin, a resolver conflict)
# still fails, after three attempts. The requirement text is passed through unchanged, so the pinned
# commits are exactly what pip installs.
#
# GIT_HTTP_LOW_SPEED_LIMIT/TIME make git give up on a clone that moves under 1000 bytes/s for 60 s, so
# a stalled attempt costs about a minute instead of five.
#
# PIP_RETRY_PYTHON picks the interpreter (default: python on PATH), for a venv; PIP_RETRY_SLEEPS
# (space-separated seconds between attempts, default "15 45") lets the test run without waiting.
set -euo pipefail

py=${PIP_RETRY_PYTHON:-python}
read -r -a sleeps <<<"${PIP_RETRY_SLEEPS:-15 45}"
export GIT_HTTP_LOW_SPEED_LIMIT=${GIT_HTTP_LOW_SPEED_LIMIT:-1000}
export GIT_HTTP_LOW_SPEED_TIME=${GIT_HTTP_LOW_SPEED_TIME:-60}

attempts=$((${#sleeps[@]} + 1))
status=0
for ((i = 1; i <= attempts; i++)); do
  status=0
  "$py" -m pip install "$@" || status=$?
  if ((status == 0)); then
    exit 0
  fi
  echo "pip-install-retry: attempt $i of $attempts failed with status $status" >&2
  if ((i < attempts)); then
    echo "pip-install-retry: retrying in ${sleeps[i - 1]} s" >&2
    sleep "${sleeps[i - 1]}"
  fi
done
exit "$status"
