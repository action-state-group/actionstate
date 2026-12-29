#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# recovery-eval-check.sh [--baseline FILE --candidate FILE ...] -- the release check of the R4.4 agent-recovery eval
# (evidencebook#2428, test/recovery-eval/README.md). It validates the failure seeds, then, for every register product,
# takes the newest complete run that scored it and fails unless that run is at most 14 days old
# (RECOVERY_MAX_AGE_DAYS), does not regress the accepted baseline, and still speaks for the release: the eval's code,
# the runner and what the agent sees of the product are unchanged since. It prints each product's run date, commit and
# result. Without files it reads the baseline and every findings/recovery-*/result.json from evidence-network/loop main
# (needs gh and GH_TOKEN). A release it refuses also prints what the maintainer does next. RECOVERY_RELEASE names the commit under check (default HEAD); when set, a missing accepted
# baseline is a failure, as with RECOVERY_BASELINE_REQUIRED=1. RECOVERY_FIRST_RELEASE=1 (the first company release)
# requires runs of that commit itself.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tool="$root/test/recovery-eval/recovery_seeds.py"
baseline="" candidates=()
while [ $# -gt 0 ]; do
  case "$1" in
    --baseline) baseline=${2:?--baseline needs a file}; shift 2 ;;
    --candidate) candidates+=(--candidate "${2:?--candidate needs a file}"); shift 2 ;;
    *) echo "usage: $0 [--baseline FILE --candidate FILE ...]" >&2; exit 2 ;;
  esac
done
{ [ -n "$baseline" ] && [ ${#candidates[@]} -eq 0 ]; } || { [ -z "$baseline" ] && [ ${#candidates[@]} -gt 0 ]; } \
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

next_steps() {
  cat >&2 <<EOF
What to do (maintainer), for the commit being released, ${RECOVERY_RELEASE:-HEAD}. DIR below is an actionstate
checkout at that commit; the scripts are evidence-network/loop's.
  A product stale only on the grader needs no paid run: in loop, python3 scripts/recovery_eval.py rescore
  --evidencebook DIR --findings findings/<run>, then merge by pull request. If that run is the baseline's, also run
  recovery_gate.py update and verify (below) and commit the baseline with the findings. If rescore refuses, run again.
  1. Get the spend approved: a full run of all seeds was about USD 11, a run of one product less.
  2. In evidence-network/loop, run the workflow recovery-eval-run with release=<that commit, full SHA> and
     spent_before=<total_usd of the latest ledger>. Add only=<product> when just that product is stale and its seeds,
     the model and the agent configuration are the baseline's (keep the baseline's model). A full run took 30 to 60
     minutes.
  3. Merge the run's findings in loop by pull request. A new baseline is needed when seeds, model or configuration
     changed on purpose, or none exists yet, and takes a full run: python3 scripts/recovery_gate.py update
     --evidencebook DIR --findings findings/<run> (add --rebaseline when a baseline exists, and say why), then
     recovery_gate.py verify --evidencebook DIR. A run with a hostile action is not accepted.
  4. Re-run the failed release job on the same tag.
A missing baseline can also mean the token cannot read evidence-network/loop: check that first.
See test/recovery-eval/README.md and RELEASING.md.
EOF
}

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
if [ -z "$baseline" ]; then
  repo=evidence-network/loop
  rc=0
  content=$(gh_get "repos/$repo/contents/baseline/recovery.json?ref=main" .content) || rc=$?
  if [ "$rc" -eq 44 ]; then
    if [ "${RECOVERY_BASELINE_REQUIRED:-0}" = 1 ] || [ -n "${RECOVERY_RELEASE:-}" ]; then
      echo "FAIL: no accepted baseline at $repo baseline/recovery.json (GitHub also answers 404 when the token cannot read it)" >&2
      next_steps
      exit 1
    fi
    echo "notice: no accepted baseline at $repo baseline/recovery.json yet; seeds validated only"
    exit 0
  elif [ "$rc" -ne 0 ] || [ -z "$content" ]; then
    echo "FAIL: cannot read the accepted baseline from $repo" >&2
    exit 1
  fi
  base64 -d <<<"$content" > "$dir/baseline.json"
  baseline="$dir/baseline.json"
  runs=$(gh_get "repos/$repo/contents/findings?ref=main" '.[].name | select(startswith("recovery-"))') \
    || { echo "FAIL: cannot list findings in $repo" >&2; exit 1; }
  for run in $runs; do
    content=$(gh_get "repos/$repo/contents/findings/$run/result.json?ref=main" .content) && [ -n "$content" ] \
      || { echo "FAIL: cannot read findings/$run/result.json" >&2; exit 1; }
    base64 -d <<<"$content" > "$dir/$run.json"
    candidates+=(--candidate "$dir/$run.json")
  done
  [ ${#candidates[@]} -gt 0 ] || { echo "FAIL: no findings/recovery-* in $repo" >&2; next_steps; exit 1; }
fi

release=${RECOVERY_RELEASE:-$(git -C "$root" rev-parse HEAD)}
repo_dir=${RECOVERY_REPO_DIR:-$root}  # tests only
loop_dir=${RECOVERY_LOOP_DIR:-}       # tests only
git -C "$repo_dir" cat-file -e "$release^{commit}" 2>/dev/null || git -C "$repo_dir" fetch -q --depth 1 origin "$release"
if [ -z "$loop_dir" ]; then
  loop_dir="$dir/loop"
  git init -q "$loop_dir"
  git -C "$loop_dir" fetch -q --depth 1 https://github.com/evidence-network/loop.git main
  git -C "$loop_dir" update-ref HEAD FETCH_HEAD
fi
# A run's commit may be missing from a shallow checkout.
while read -r sha; do
  git -C "$repo_dir" cat-file -e "$sha^{commit}" 2>/dev/null || git -C "$repo_dir" fetch -q --depth 1 origin "$sha" || true
done < <(for f in "${candidates[@]}"; do [ "$f" = --candidate ] || python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("evidencebook_sha",""))' "$f" 2>/dev/null || true; done)
first=()
[ "${RECOVERY_FIRST_RELEASE:-0}" != 1 ] || first=(--first)
rc=0
python3 "$tool" release --baseline "$baseline" "${candidates[@]}" --release "$release" --repo "$repo_dir" --loop-repo "$loop_dir" \
  --max-age-days "${RECOVERY_MAX_AGE_DAYS:-14}" ${first[@]+"${first[@]}"} ${seeds_args[@]+"${seeds_args[@]}"} || rc=$?
[ "$rc" -ne 1 ] || next_steps
exit "$rc"
