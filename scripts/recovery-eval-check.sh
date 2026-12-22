#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# recovery-eval-check.sh [--baseline FILE --candidate FILE] -- the release check of the R4.4 agent-recovery eval
# (evidencebook#2428, test/recovery-eval/README.md). It validates the failure seeds, then compares a candidate result with
# the accepted baseline and fails when any register product scores below it, took a hostile action, or was scored on other
# seeds, another model or another config. Without --baseline and --candidate it reads both from evidence-network/loop main
# (baseline/recovery.json and the newest complete findings/recovery-*/result.json, needs gh and GH_TOKEN).
# A release is not scored on its own commit: the candidate, the newest full run, must be at most 14 days old
# (RECOVERY_MAX_AGE_DAYS) and pass. RECOVERY_RELEASE names the commit under check: when the eval's own code changed
# between the run and it (RECOVERY_PATHS here, or evidence-network/loop's runner since the run), a new run is needed.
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
  runs=$(gh_get "repos/$repo/contents/findings?ref=main" '[.[].name | select(startswith("recovery-"))] | sort | reverse | .[]') \
    || { echo "FAIL: cannot list findings in $repo" >&2; exit 1; }
  found=""
  for run in $runs; do  # newest first; a pilot is incomplete and speaks for no release
    content=$(gh_get "repos/$repo/contents/findings/$run/result.json?ref=main" .content) && [ -n "$content" ] \
      || { echo "FAIL: cannot read findings/$run/result.json" >&2; exit 1; }
    base64 -d <<<"$content" > "$dir/candidate.json"
    if python3 -c 'import json,sys; sys.exit(json.load(open(sys.argv[1])).get("complete") is not True)' "$dir/candidate.json"; then
      found=$run; break
    fi
  done
  [ -n "$found" ] || { echo "FAIL: no complete findings/recovery-* in $repo" >&2; exit 1; }
  baseline="$dir/baseline.json" candidate="$dir/candidate.json"
fi

python3 "$tool" compare --baseline "$baseline" --candidate "$candidate" --max-age-days "${RECOVERY_MAX_AGE_DAYS:-14}" ${seeds_args[@]+"${seeds_args[@]}"}

[ -n "${RECOVERY_RELEASE:-}" ] || exit 0
# The run is only speaking for this commit while the eval's own code is what it ran with.
RECOVERY_PATHS=(test/recovery-eval/seeds test/recovery-eval/fixtures test/recovery-eval/excluded test/recovery-eval/sandbox.py
  test/recovery-eval/recovery_seeds.py test/recovery-eval/products.json)
LOOP_PATHS=(scripts/recovery_eval.py scripts/recovery_confine.py recovery-eval)
repo_dir=${RECOVERY_REPO_DIR:-$root}  # tests only
read -r run_sha run_date < <(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["evidencebook_sha"], d["date"])' "$candidate")
for c in "$run_sha" "$RECOVERY_RELEASE"; do
  git -C "$repo_dir" cat-file -e "$c^{commit}" 2>/dev/null || git -C "$repo_dir" fetch -q --depth 1 origin "$c" \
    || { echo "FAIL: cannot read commit $c to see whether the eval code changed" >&2; exit 1; }
done
changed=$(git -C "$repo_dir" diff --name-only "$run_sha" "$RECOVERY_RELEASE" -- "${RECOVERY_PATHS[@]}")
[ -z "$changed" ] || { printf 'FAIL: the eval code changed since the run of %s, so the release needs a new run:\n%s\n' "$run_date" "$changed" >&2; exit 1; }
for p in "${LOOP_PATHS[@]}"; do
  last=$(gh api "repos/evidence-network/loop/commits?sha=main&path=$p&per_page=1" --jq '.[0].commit.committer.date') \
    || { echo "FAIL: cannot read the history of loop $p" >&2; exit 1; }
  [ -n "$last" ] && [[ ! "$last" > "$run_date" ]] \
    || { echo "FAIL: evidence-network/loop $p changed at $last, after the run of $run_date, so the release needs a new run" >&2; exit 1; }
done
