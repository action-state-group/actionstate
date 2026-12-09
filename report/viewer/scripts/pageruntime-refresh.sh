#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Refreshes the runtime go/pageruntime ships on main after ts/ changed. Page-code
# pull requests do not commit it (capsule-viewer#623), so this is how a fresh one
# reaches main. It does nothing unless ts/ on main is no longer the tree the
# recorded runtime was built from (pageruntime.TsTree).
#
# GitHub rejects a push to main past its required checks (python, js, go and
# pageruntime: "4 of 4 required status checks are expected" even when they
# passed on the commit), and a refresh made inside GitHub Actions cannot get them
# either: the checks of a dispatched run do not count as required checks, and the
# pull_request runs of a pull request made with GITHUB_TOKEN wait for a person's
# approval. So this runs where a person's gh login exists, not in a workflow. It
# builds the refresh commit on origin/main, pushes it to the branch
# bot/pageruntime-refresh, opens a pull request to main (or reuses the open one),
# waits for the four required checks on that exact head (the push starts the
# pull_request run), posts the review record on the pull request, and
# squash-merges it, bound to that head, when ts/ on main is still the tree the
# refresh was built from. A ts/ change can land between that check and the merge
# (nothing pins the base of a merge); the script looks again after the merge and,
# if ts/ moved, rebuilds from the new main, so main is stale only until the next
# attempt, not until the next ts/ merge. The merge deletes the branch (the
# repository's delete-branch-on-merge setting). One run per clone at a time.
#
# Needs gh logged in with write access to the repository. GITHUB_REPOSITORY
# (owner/name) is taken from the origin remote unless set.
#
# A merge needs a review record on the pull request that names the head commit
# (asg-rules review.md), so the script never merges without one.
# PAGERUNTIME_REFRESH_BEFORE_PUSH is required: a command (run through bash -c on
# the refresh commit, before it is pushed) that does the local check and the
# review and writes the record to the file named by $PAGERUNTIME_REFRESH_RECORD,
# with the commit in $PAGERUNTIME_REFRESH_SHA. The record must hold a "local:" line
# and a "review:" line. The refresh stops, pushing nothing, if the command fails
# or the record lacks them; the script posts the record as a comment on the pull
# request, naming the head, before it merges, and merges with -R, the pull
# request number and --match-head-commit.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"
: "${GITHUB_REPOSITORY:=$(git remote get-url origin | sed -E 's#^.*github.com[:/]##; s#\.git$##')}"
attempts="${PAGERUNTIME_REFRESH_ATTEMPTS:-3}"
wait_seconds="${PAGERUNTIME_REFRESH_POLL_SECONDS:-120}"
max_waits="${PAGERUNTIME_REFRESH_MAX_POLLS:-15}"
branch=bot/pageruntime-refresh
required=(python js go pageruntime)
source_go=go/pageruntime/pageruntime.go

if [ -z "${PAGERUNTIME_REFRESH_BEFORE_PUSH:-}" ]; then
  echo "pageruntime-refresh: PAGERUNTIME_REFRESH_BEFORE_PUSH is not set; the script merges only with a review record, so it does nothing" >&2
  exit 1
fi

# One run per clone: a second run would force-push the first one's branch. The
# lock is a kernel lock (flock) on a file held through fd 9 for the life of this
# process, so a run that dies, however it dies, releases it, and there is no stale
# lock, takeover or pid to reason about. perl does the flock call because macOS
# ships no flock command; the lock belongs to the open file description, which
# this shell keeps after perl exits. The long-lived children, the wait and the
# before-push command, get fd 9 closed (9>&-): a child holding it would keep the
# lock after this script is killed.
lock="$(git rev-parse --git-common-dir)/pageruntime-refresh.lock"
exec 9>"$lock"
if ! perl -e 'use Fcntl ":flock"; open(my $fh, "<&=", 9) or exit 2; flock($fh, LOCK_EX | LOCK_NB) or exit 1'; then
  echo "pageruntime-refresh: another run holds $lock" >&2
  exit 1
fi
record=""
cleanup() { [ -z "$record" ] || rm -f "$record" "$record.comment"; }
trap cleanup EXIT

recorded_tree() { sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p' "$source_go"; }

# Prints ok, failed or pending for the four required checks on a commit. When a
# check was run again, the newest run (highest id) of that name counts.
required_state() {
  local sha="$1" runs name verdict state=ok
  runs="$(gh api --paginate "repos/$GITHUB_REPOSITORY/commits/$sha/check-runs?per_page=100" \
    --jq '.check_runs[] | "\(.id) \(.name) \(.status) \(.conclusion)"')"
  for name in "${required[@]}"; do
    verdict="$(printf '%s\n' "$runs" | awk -v n="$name" '$2 == n { print $1 " " $3 " " $4 }' | sort -n | tail -1 | cut -d' ' -f2-)"
    case "$verdict" in
      "completed success") ;;
      "completed "*) echo failed; return ;;
      *) state=pending ;;
    esac
  done
  echo "$state"
}

# Prints the number of the open refresh pull request, opening one if there is none
# (a failed earlier run leaves its pull request open; the branch is reused).
open_pr() {
  local n
  n="$(gh pr list -R "$GITHUB_REPOSITORY" --head "$branch" --base main --state open --json number --jq '.[0].number // empty')"
  if [ -z "$n" ]; then
    gh pr create -R "$GITHUB_REPOSITORY" --head "$branch" --base main \
      --title "build(pageruntime): refresh the shipped runtime" \
      --body "Rebuilt by scripts/pageruntime-refresh.sh; page-code pull requests do not commit it (#623). Merged by the script once python, js, go and pageruntime pass on this head." >/dev/null
    n="$(gh pr list -R "$GITHUB_REPOSITORY" --head "$branch" --base main --state open --json number --jq '.[0].number')"
  fi
  echo "$n"
}

for attempt in $(seq 1 "$attempts"); do
  git fetch --quiet --tags origin main
  git checkout --quiet --detach origin/main
  base="$(git rev-parse HEAD)"
  base_ts="$(git rev-parse HEAD:ts)"
  if [ "$(recorded_tree)" = "$base_ts" ]; then
    echo "pageruntime-refresh: ts/ is unchanged since the recorded runtime at $base; nothing to do"
    exit 0
  fi
  scripts/pageruntime.sh --write
  git add go/pageruntime/evidence-graph.iife.js go/pageruntime/evidence-graph.iife.js.sha256 go/emitter/runtime-style-hashes.txt "$source_go"
  git commit --quiet -s -m "build(pageruntime): refresh the shipped runtime at ${base:0:8}" \
    -m "Rebuilt by scripts/pageruntime-refresh.sh; page-code pull requests do not commit it (#623)."
  sha="$(git rev-parse HEAD)"
  [ -z "$record" ] || rm -f "$record" "$record.comment"
  record="$(mktemp)"
  PAGERUNTIME_REFRESH_SHA="$sha" PAGERUNTIME_REFRESH_RECORD="$record" bash -c "$PAGERUNTIME_REFRESH_BEFORE_PUSH" 9>&- \
    || { echo "pageruntime-refresh: the before-push command failed on $sha; nothing pushed" >&2; exit 1; }
  if ! grep -q '^local: ' "$record" || ! grep -q '^review: ' "$record"; then
    echo "pageruntime-refresh: the record for $sha lacks its local: or review: line; nothing pushed" >&2
    exit 1
  fi
  { echo "Review record, head $sha."; echo; cat "$record"; } > "$record.comment"
  git push --quiet --force origin "HEAD:refs/heads/$branch"
  pr="$(open_pr)"
  echo "pageruntime-refresh: attempt $attempt: refresh $sha on $branch (pull request #$pr); waiting for ${required[*]}"

  state=pending
  for _ in $(seq 1 "$max_waits"); do
    sleep "$wait_seconds" 9>&-
    state="$(required_state "$sha")"
    [ "$state" = pending ] || break
  done
  if [ "$state" != ok ]; then
    echo "pageruntime-refresh: the required checks did not pass on $sha ($state); pull request #$pr stays open, main is not changed" >&2
    exit 1
  fi
  git fetch --quiet origin main
  if [ "$(git rev-parse origin/main:ts)" != "$base_ts" ]; then
    echo "pageruntime-refresh: ts/ moved on main while the checks ran; rebuilding on the new main" >&2
    continue
  fi
  gh pr comment "$pr" -R "$GITHUB_REPOSITORY" -F "$record.comment" >/dev/null
  if ! gh pr merge "$pr" -R "$GITHUB_REPOSITORY" --squash --match-head-commit "$sha" \
      --subject "build(pageruntime): refresh the shipped runtime at ${base:0:8} (#$pr)"; then
    echo "pageruntime-refresh: pull request #$pr was not merged on attempt $attempt; rebuilding on the new main" >&2
    continue
  fi
  echo "pageruntime-refresh: pull request #$pr merged"
  git fetch --quiet origin main
  if [ "$(git rev-parse origin/main:ts)" != "$base_ts" ]; then
    echo "pageruntime-refresh: ts/ moved on main as the refresh merged; rebuilding on the new main" >&2
    continue
  fi
  git checkout --quiet --detach origin/main
  scripts/pageruntime.sh --main
  exit 0
done
echo "pageruntime-refresh: gave up after $attempts attempts" >&2
exit 1
