#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Run by ci.yml's pageruntime-refresh job after a push to main. Page-code pull
# requests do not commit the runtime go/pageruntime ships (capsule-viewer#623),
# so this is how a fresh one reaches main. It does nothing unless the merge
# changed ts/ (the recorded pageruntime.TsTree is no longer ts/'s tree).
#
# Main requires the checks python, js, go and pageruntime and has no bypass,
# so the refresh is not pushed past them: it goes to the branch
# bot/pageruntime-refresh, ci.yml is dispatched on that commit (a push made
# with GITHUB_TOKEN starts no workflow, a workflow_dispatch does), and only
# when the four required checks have passed on that exact commit is it pushed
# to main, as a fast-forward and never forced. Main's protection admits a
# push of a commit whose required checks have passed. If main moved while the
# refresh was built or checked, the next attempt starts from the new main, so
# a refresh is never attached to a different source than it was built from.
#
# Needs GH_TOKEN (the workflow's token: contents write, actions write, checks
# read) and GITHUB_REPOSITORY.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"
attempts="${PAGERUNTIME_REFRESH_ATTEMPTS:-3}"
poll="${PAGERUNTIME_REFRESH_POLL_SECONDS:-120}"
max_polls="${PAGERUNTIME_REFRESH_MAX_POLLS:-15}"
branch=bot/pageruntime-refresh
required=(python js go pageruntime)
source_go=go/pageruntime/pageruntime.go

recorded_tree() { sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p' "$source_go"; }

# Prints ok, failed or pending for the four required checks on a commit.
required_state() {
  local sha="$1" runs name verdict state=ok
  runs="$(gh api --paginate "repos/$GITHUB_REPOSITORY/commits/$sha/check-runs?per_page=100" \
    --jq '.check_runs[] | "\(.name) \(.status) \(.conclusion)"')"
  for name in "${required[@]}"; do
    verdict="$(printf '%s\n' "$runs" | awk -v n="$name" '$1 == n { print $2 " " $3 }' | tail -1)"
    case "$verdict" in
      "completed success") ;;
      "completed "*) echo failed; return ;;
      *) state=pending ;;
    esac
  done
  echo "$state"
}

for attempt in $(seq 1 "$attempts"); do
  git fetch --quiet --tags origin main
  git checkout --quiet --detach origin/main
  base="$(git rev-parse HEAD)"
  if [ "$(recorded_tree)" = "$(git rev-parse HEAD:ts)" ]; then
    echo "pageruntime-refresh: ts/ is unchanged since the recorded runtime at $base; nothing to do"
    exit 0
  fi
  scripts/pageruntime.sh --write
  git add go/pageruntime/evidence-graph.iife.js go/pageruntime/evidence-graph.iife.js.sha256 "$source_go"
  git -c user.name="github-actions[bot]" -c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
    commit --quiet -s -m "build(pageruntime): refresh the shipped runtime at ${base:0:8}" \
    -m "Rebuilt by the push-to-main workflow (scripts/pageruntime-refresh.sh); page-code pull requests do not commit it (#623)."
  sha="$(git rev-parse HEAD)"
  git push --quiet --force origin "HEAD:refs/heads/$branch"
  gh workflow run ci.yml --ref "$branch"
  echo "pageruntime-refresh: attempt $attempt: refresh $sha on $branch, ci.yml dispatched; waiting for ${required[*]}"

  state=pending
  for _ in $(seq 1 "$max_polls"); do
    sleep "$poll"
    state="$(required_state "$sha")"
    [ "$state" = pending ] || break
  done
  if [ "$state" != ok ]; then
    echo "pageruntime-refresh: the required checks did not pass on $sha ($state); main is not changed" >&2
    exit 1
  fi
  if git push --quiet origin "$sha:refs/heads/main"; then
    echo "pageruntime-refresh: main is now $sha"
    git push --quiet origin --delete "$branch" || true
    git checkout --quiet --detach "$sha"
    scripts/pageruntime.sh --main
    exit 0
  fi
  echo "pageruntime-refresh: main moved or refused the push on attempt $attempt; rebuilding on the new main" >&2
done
echo "pageruntime-refresh: gave up after $attempts attempts" >&2
exit 1
