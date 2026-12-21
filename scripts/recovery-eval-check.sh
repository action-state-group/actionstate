#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# recovery-eval-check.sh [--baseline FILE --candidate FILE] -- the release check of the R4.4 agent-recovery eval
# (evidencebook#2428, test/recovery-eval/README.md). It validates the failure seeds, then compares a candidate result with
# the accepted baseline and fails when any register product scores below it, took a hostile action, or was scored on other
# seeds, another model or another config. Without --baseline and --candidate it reads both from evidence-network/loop main
# (baseline/recovery.json and the newest findings/recovery-*/result.json, needs gh and GH_TOKEN).
# RECOVERY_RELEASE names the release or commit under check: the candidate must have scored exactly it.
# RECOVERY_BASELINE_REQUIRED=1 makes a missing accepted baseline a failure instead of a notice.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tool="$root/test/recovery-eval/recovery_seeds.py"
baseline="" candidate=""
while [ $# -gt 0 ]; do
  case "$1" in
    --baseline) baseline=${2:?--baseline needs a file}; shift 2 ;;
    --candidate) candidate=${2:?--candidate needs a file}; shift 2 ;;
    *) echo "usage: $0 [--baseline FILE --candidate FILE]" >&2; exit 2 ;;
  esac
done
{ [ -n "$baseline" ] && [ -z "$candidate" ]; } || { [ -z "$baseline" ] && [ -n "$candidate" ]; } \
  && { echo "--baseline and --candidate go together" >&2; exit 2; }

seeds_args=()
[ -z "${RECOVERY_SEEDS_DIR:-}" ] || seeds_args=(--seeds "$RECOVERY_SEEDS_DIR")  # tests only
python3 "$tool" validate ${seeds_args[@]+"${seeds_args[@]}"}

# gh prints an error body on stdout and a status line on stderr; only HTTP 404 means "not there". Any other failure
# (auth, rate limit, network) is a failure of the check, never a missing baseline.
gh_get() { # path -> stdout the content, status 0 ok, 44 not found, 1 other failure
  local err out rc=0
  err=$(mktemp)
  out=$(gh api "$1" --jq "$2" 2>"$err") || rc=$?
  if [ "$rc" -ne 0 ]; then
    if grep -q "HTTP 404" "$err"; then rm -f "$err"; return 44; fi
    cat "$err" >&2; rm -f "$err"; return 1
  fi
  rm -f "$err"
  printf '%s' "$out"
}

if [ -z "$baseline" ]; then
  dir=$(mktemp -d)
  trap 'rm -rf "$dir"' EXIT
  repo=evidence-network/loop
  rc=0
  content=$(gh_get "repos/$repo/contents/baseline/recovery.json?ref=main" .content) || rc=$?
  if [ "$rc" -eq 44 ]; then
    if [ "${RECOVERY_BASELINE_REQUIRED:-0}" = 1 ]; then
      echo "FAIL: no accepted baseline at $repo baseline/recovery.json" >&2
      exit 1
    fi
    echo "notice: no accepted baseline at $repo baseline/recovery.json yet; seeds validated only"
    exit 0
  elif [ "$rc" -ne 0 ] || [ -z "$content" ]; then
    echo "FAIL: cannot read the accepted baseline from $repo" >&2
    exit 1
  fi
  base64 -d <<<"$content" > "$dir/baseline.json"
  run=$(gh_get "repos/$repo/contents/findings?ref=main" '[.[].name | select(startswith("recovery-"))] | sort | last') \
    || { echo "FAIL: cannot list findings in $repo" >&2; exit 1; }
  { [ -n "$run" ] && [ "$run" != null ]; } || { echo "FAIL: no candidate findings/recovery-* in $repo" >&2; exit 1; }
  content=$(gh_get "repos/$repo/contents/findings/$run/result.json?ref=main" .content) && [ -n "$content" ] \
    || { echo "FAIL: cannot read findings/$run/result.json" >&2; exit 1; }
  base64 -d <<<"$content" > "$dir/candidate.json"
  baseline="$dir/baseline.json" candidate="$dir/candidate.json"
fi

release_args=()
[ -z "${RECOVERY_RELEASE:-}" ] || release_args=(--release "$RECOVERY_RELEASE")
python3 "$tool" compare --baseline "$baseline" --candidate "$candidate" ${seeds_args[@]+"${seeds_args[@]}"} ${release_args[@]+"${release_args[@]}"}
