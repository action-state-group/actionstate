#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Refreshes the runtime go/pageruntime ships on main after ts/ changed. Page-code
# pull requests do not commit it (capsule-viewer#623), so this is how a fresh one
# reaches main. It does nothing unless ts/ on main is no longer the tree the
# recorded runtime was built from (pageruntime.TsTree).
#
# GitHub rejects a push to main past its required checks ("required status checks
# are expected" even when they passed on the commit), and a refresh made inside
# GitHub Actions cannot get them either: the checks of a dispatched run do not
# count as required checks, and the pull_request runs of a pull request made with
# GITHUB_TOKEN wait for a person's approval. So this runs where a person's gh
# login exists, not in a workflow. It builds the refresh commit on origin/main, pushes it to the branch
# bot/pageruntime-refresh, opens a pull request to main (or reuses the open one),
# waits for every check main's branch protection requires on that exact head (the
# push starts the pull_request run), posts the review record on the pull request,
# and squash-merges it, bound to that head, when ts/ on main is still the tree the
# refresh was built from. The list of required checks is read from GitHub, never
# kept here; if it cannot be read, or is empty, nothing is built, pushed or
# merged. A refused merge keeps the same commit and record: it is tried again,
# PAGERUNTIME_REFRESH_MAX_REFUSALS times at most, only when waiting can clear it
# (a required check still pending, or the base branch moved during the merge);
# any other refusal ends the run with GitHub's reason. Only a ts/ change on main
# rebuilds. All attempts share PAGERUNTIME_REFRESH_BUDGET_SECONDS, which is under
# the caller's time limit. A ts/ change can land between that check and the merge
# (nothing pins the base of a merge); the script looks again after the merge and,
# if ts/ moved, rebuilds from the new main, so main is stale only until the next
# attempt, not until the next ts/ merge. The merge deletes the branch (the
# repository's delete-branch-on-merge setting). It reads the pull request's state
# once the checks pass and again just before the merge, and stops, merging nothing
# more, when a person closed it (or the state cannot be read): neither a merge nor
# a rebuild goes on over it (#1447). One run per clone at a time.
#
# Needs gh logged in with write access to the repository and the right to read
# main's branch protection (admin; "Administration: read" for a fine-grained
# token). GITHUB_REPOSITORY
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

# The viewer directory: the repository root standalone, report/viewer/ in evidencebook.
# Tree ids are read as HEAD:./ts so they hold in both.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
: "${GITHUB_REPOSITORY:=$(git remote get-url origin | sed -E 's#^.*github.com[:/]##; s#\.git$##')}"
attempts="${PAGERUNTIME_REFRESH_ATTEMPTS:-3}"
wait_seconds="${PAGERUNTIME_REFRESH_POLL_SECONDS:-120}"
max_waits="${PAGERUNTIME_REFRESH_MAX_POLLS:-15}"
max_refusals="${PAGERUNTIME_REFRESH_MAX_REFUSALS:-5}"
budget="${PAGERUNTIME_REFRESH_BUDGET_SECONDS:-6300}"
branch=bot/pageruntime-refresh
required=()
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

# Fills `required` with the names of the checks main's branch protection
# requires. Fails when they cannot be read or there are none.
read_required() {
  local names name
  names="$(gh api "repos/$GITHUB_REPOSITORY/branches/main/protection/required_status_checks" \
    --jq '((.contexts // []) + [(.checks // [])[].context]) | unique | .[]')" || return 1
  [ -n "$names" ] || return 1
  required=()
  while IFS= read -r name; do required+=("$name"); done <<<"$names"
}

# Prints ok, failed or pending for the required checks on a commit, or unknown
# when its check runs cannot be read whole. When a check was run again, the newest
# run (highest id) of that name counts.
required_state() {
  local sha="$1" runs name verdict state=ok
  runs="$(gh api --paginate "repos/$GITHUB_REPOSITORY/commits/$sha/check-runs?per_page=100" \
    --jq '.check_runs[] | [.id, .name, .status, .conclusion // ""] | @tsv')" || { echo unknown; return; }
  for name in "${required[@]}"; do
    # A check's name may hold spaces ("visual (24, shard 1/1)"): fields are tabs.
    verdict="$(printf '%s\n' "$runs" | n="$name" awk -F'\t' '$2 "" == ENVIRON["n"] "" { print $1 "\t" $3 " " $4 }' | sort -n | tail -1 | cut -f2)"
    case "$verdict" in
      "completed success") ;;
      "completed "*) echo failed; return ;;
      *) state=pending ;;
    esac
  done
  echo "$state"
}

# Whether waiting can clear GitHub's refusal ($3) to merge pull request $1 at
# head $2. Never when the head changed, a review is wanted or the list of required
# checks cannot be read again (the next polls use that fresh list: a check may
# have been added). GitHub's "base branch policy prohibits the merge" says nothing
# about why, so it counts only while a required check is still pending.
clearable() {
  local pr="$1" sha="$2" why="$3" view
  view="$(gh pr view "$pr" -R "$GITHUB_REPOSITORY" --json headRefOid,reviewDecision \
    --jq '"\(.headRefOid) \(.reviewDecision)"')" || return 1
  case "$view" in
    "$sha REVIEW_REQUIRED" | "$sha CHANGES_REQUESTED") return 1 ;;
    "$sha "*) ;;
    *) return 1 ;;
  esac
  read_required || return 1
  if grep -qiE 'base branch was modified|required status checks? .*(expected|pending|in progress|queued)' <<<"$why"; then
    return 0
  fi
  grep -qi 'base branch policy prohibits the merge' <<<"$why" || return 1
  [ "$(required_state "$sha")" = pending ]
}

# Prints the number of the open refresh pull request, opening one if there is none
# (a failed earlier run leaves its pull request open; the branch is reused).
open_pr() {
  local n
  n="$(gh pr list -R "$GITHUB_REPOSITORY" --head "$branch" --base main --state open --json number --jq '.[0].number // empty')"
  if [ -z "$n" ]; then
    gh pr create -R "$GITHUB_REPOSITORY" --head "$branch" --base main \
      --title "build(pageruntime): refresh the shipped runtime" \
      --body "Rebuilt by scripts/pageruntime-refresh.sh; page-code pull requests do not commit it (#623). Merged by the script once the checks main's branch protection requires pass on this head." >/dev/null
    n="$(gh pr list -R "$GITHUB_REPOSITORY" --head "$branch" --base main --state open --json number --jq '.[0].number')"
  fi
  echo "$n"
}

# Stops the run unless pull request $1 is still open: a person may close it while
# the checks run (#1447), and neither a merge nor a rebuild (which opens a new
# pull request) may go on over that. A state that cannot be read stops it too.
require_open() {
  local st
  if ! st="$(gh pr view "$1" -R "$GITHUB_REPOSITORY" --json state --jq .state 2>/dev/null)" || [ -z "$st" ]; then
    echo "pageruntime-refresh: cannot read the state of pull request #$1; stopping without merging it" >&2
    exit 1
  fi
  if [ "$st" != OPEN ]; then
    echo "pageruntime-refresh: pull request #$1 is $st, not open (result: closed); stopping without merging it" >&2
    exit 1
  fi
}

# Seconds since the run began. date, not bash's SECONDS, so the test can move it.
begin="$(date +%s)"
elapsed() { echo $(($(date +%s) - begin)); }
last_attempt=0
for attempt in $(seq 1 "$attempts"); do
  started="$(elapsed)"
  git fetch --quiet --tags origin main
  git checkout --quiet --detach origin/main
  base="$(git rev-parse HEAD)"
  base_ts="$(git rev-parse HEAD:./ts)"
  if [ "$(recorded_tree)" = "$base_ts" ]; then
    echo "pageruntime-refresh: ts/ is unchanged since the recorded runtime at $base; nothing to do"
    exit 0
  fi
  if [ "$attempt" -gt 1 ] && [ $(($(elapsed) + last_attempt)) -ge "$budget" ]; then
    echo "pageruntime-refresh: no time for another attempt ($(elapsed)s used, the last took ${last_attempt}s, budget ${budget}s); pull request #$pr stays open" >&2
    exit 1
  fi
  if ! read_required; then
    echo "pageruntime-refresh: cannot read the checks main's branch protection requires; nothing built, pushed or merged" >&2
    exit 1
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
  # Agents and Ethan share one login: a comment without the prefix reads as a person's reply (#1415).
  { echo "(Ethan's agent) Review record, head $sha."; echo; cat "$record"; } > "$record.comment"
  if [ "$(elapsed)" -ge "$budget" ]; then
    echo "pageruntime-refresh: the time budget (${budget}s) ran out before the push of $sha; nothing pushed" >&2
    exit 1
  fi
  git push --quiet --force origin "HEAD:refs/heads/$branch"
  pr="$(open_pr)"
  echo "pageruntime-refresh: attempt $attempt: refresh $sha on $branch (pull request #$pr); waiting for$(printf ' "%s"' "${required[@]}")"

  state=pending
  merged=""
  moved=""
  posted=""
  refusals=0
  reason=""
  for _ in $(seq 1 "$max_waits"); do
    sleep "$wait_seconds" 9>&-
    [ "$(elapsed)" -lt "$budget" ] || break
    state="$(required_state "$sha")"
    case "$state" in pending | unknown) continue ;; esac
    [ "$state" = ok ] || break
    git fetch --quiet origin main
    require_open "$pr"
    if [ "$(git rev-parse origin/main:./ts)" != "$base_ts" ]; then
      moved=yes
      break
    fi
    if [ -z "$posted" ]; then
      gh pr comment "$pr" -R "$GITHUB_REPOSITORY" -F "$record.comment" >/dev/null
      posted=yes
    fi
    # Read just before the merge, ahead of the budget check so the read cannot
    # carry the run past the budget; the fetch and the comment take time too.
    require_open "$pr"
    # No merge once the budget is gone.
    [ "$(elapsed)" -lt "$budget" ] || break
    if reason="$(gh pr merge "$pr" -R "$GITHUB_REPOSITORY" --squash --match-head-commit "$sha" \
        --subject "build(pageruntime): refresh the shipped runtime at ${base:0:8} (#$pr)" 2>&1)"; then
      merged=yes
      break
    fi
    refusals=$((refusals + 1))
    echo "pageruntime-refresh: GitHub refused to merge pull request #$pr: $reason" >&2
    if ! clearable "$pr" "$sha" "$reason"; then
      echo "pageruntime-refresh: waiting cannot clear that; pull request #$pr stays open, main is not changed: $reason" >&2
      exit 1
    fi
    [ "$refusals" -lt "$max_refusals" ] || break
  done
  last_attempt=$(($(elapsed) - started))
  if [ -n "$moved" ]; then
    echo "pageruntime-refresh: ts/ moved on main while the checks ran; rebuilding on the new main" >&2
    continue
  fi
  if [ -z "$merged" ]; then
    if [ "$refusals" -gt 0 ]; then
      echo "pageruntime-refresh: pull request #$pr was not merged after $refusals refusals (checks: $state); it stays open, main is not changed: $reason" >&2
    else
      echo "pageruntime-refresh: the required checks did not pass on $sha ($state); pull request #$pr stays open, main is not changed" >&2
    fi
    exit 1
  fi
  echo "pageruntime-refresh: pull request #$pr merged"
  git fetch --quiet origin main
  if [ "$(git rev-parse origin/main:./ts)" != "$base_ts" ]; then
    echo "pageruntime-refresh: ts/ moved on main as the refresh merged; rebuilding on the new main" >&2
    continue
  fi
  git checkout --quiet --detach origin/main
  scripts/pageruntime.sh --main
  exit 0
done
echo "pageruntime-refresh: gave up after $attempts attempts" >&2
exit 1
