#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/pageruntime.sh's --main, --stage and --reset and
# scripts/pageruntime-refresh.sh against a local bare "origin" and a stub gh,
# starting from the committed HEAD (run it where scripts/pageruntime.sh
# passes; uncommitted changes are not tested). Held here:
#   --main fails once ts/ changed after the record, even though the plain check
#     passes there (the record's Commit is still an ancestor);
#   --reset restores the runtime, its .sha256 and the Commit and TsTree lines;
#   --stage replaces a stale runtime with one built from the tree, and leaves a
#     fresh one alone;
#   the refresh does nothing while ts/ is unchanged; after a ts/ change it
#     opens a pull request and squash-merges it (bound to its head) only once
#     every check main's branch protection requires (read from GitHub) passed on
#     that commit, a check with spaces in its name included, however late it
#     appears; it pushes and merges nothing when that list cannot be read or is
#     empty; it tries a refused merge again on the same commit only when waiting
#     can clear the refusal, a bounded number of times, and starts no second
#     attempt that its time budget cannot hold; it leaves main alone when a
#     required check failed, merges over a main that moved only outside ts/, rebuilds on the
#     new main when ts/ moved meanwhile, and runs its before-push command on the
#     commit and stops, pushing nothing, when that fails; it merges and rebuilds
#     nothing over a pull request a person closed during the wait, or whose
#     state it cannot read (#1447).
set -euo pipefail

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
unset CAPSULE_VIEWER_PIN_COMMIT

viewer="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "pageruntime-refresh-test: $*" >&2; exit 1; }
command -v jq >/dev/null || fail "needs jq (the stub gh answers through it)"

# The fixture is a standalone repository holding the viewer's committed tree as
# its root (the viewer is report/viewer/ in evidencebook, and every path below
# is relative to the viewer), so the scripts run as they do in their own clone.
# A subtree keeps its tree ids, which the runtime record's TsTree names.
prefix="$(git -C "$viewer" rev-parse --show-prefix)"
root="$work/standalone"
mkdir "$root"
git -C "$(git -C "$viewer" rev-parse --show-toplevel)" archive --format=tar "HEAD:${prefix%/}" | tar -x -C "$root"
git -C "$root" init --quiet --initial-branch=main
git -C "$root" add .
git -C "$root" -c user.name=t -c user.email=t@example.invalid commit --quiet --no-gpg-sign -m "the viewer's committed tree"
head="$(git -C "$root" rev-parse HEAD)"
head0="$head"
# --no-local: a local clone copies the source's object directory, multi-pack-index
# included, and that index does not list the packs the test then pushes (#663).
# A transport clone builds its own packs and no index.
git clone --quiet --bare --no-local "$root" "$work/origin.git"
git -C "$work/origin.git" update-ref refs/heads/main "$head"
# The clone copies this repository's branches; when the test runs on the refresh
# branch itself that includes bot/pageruntime-refresh, which
# the fixture must start without.
# The bare clone's HEAD names the branch that was checked out; git refuses to delete
# the branch HEAD names, so the refresh's cleanup would fail on it.
git -C "$work/origin.git" symbolic-ref HEAD refs/heads/main
for ref in $(git -C "$work/origin.git" for-each-ref --format='%(refname)' refs/heads | grep -vx refs/heads/main); do
  git -C "$work/origin.git" update-ref -d "$ref"
done
clone() { git clone --quiet --no-hardlinks "$work/origin.git" "$1" && git -C "$1" checkout --quiet main; }
tree_of() { git -C "$1" show "$2:go/pageruntime/pageruntime.go" | sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p'; }

# A stub gh: branch protection requires five checks ($STUB_PROTECTION=error or
# empty breaks that read), answered as GitHub's JSON through the script's own
# --jq. Checks answer from $STUB_CHECKS (ok or fail); with $STUB_VISUAL (a counter
# file) the visual check is absent on the first poll, running on the second and
# passed from the third. A merge is refused with $STUB_REFUSAL as the message,
# $STUB_REFUSALS times (a counter file holding how many are left); with
# $STUB_RERUN (a file path) a refusal makes the next poll show the visual check
# running again. $STUB_HEAD and $STUB_REVIEW answer "pr view". $STUB_BROKEN=1
# makes the check-run read print a green answer and then fail, as a later page of
# it would. $STUB_CLOCK_JUMP is added to the clock (the stub date) at a poll,
# $STUB_CLOCK_JUMP_COMMENT when a comment is posted. With $STUB_ADDED (a file path)
# a refusal adds a required check, "added", which is absent at the next poll and
# passed after it. A pull request create is logged, and $STUB_MOVE (a file) makes the first create or
# list land another commit on origin's main, as a merge would while the checks run.
mkdir "$work/bin"
cat > "$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
move() {
  if [ -n "${STUB_MOVE:-}" ] && [ -f "$STUB_MOVE" ]; then
    rm "$STUB_MOVE"; rm -rf "$STUB_MOVE.clone"
    git clone --quiet --no-hardlinks "$ORIGIN" "$STUB_MOVE.clone" && cd "$STUB_MOVE.clone" && git checkout --quiet main
    if [ -n "${STUB_MOVE_TS:-}" ]; then
      echo "// moved ts" >> ts/src/browser.ts && git commit --quiet -am "other ts merge" && git push --quiet origin main
    else
      echo "// moved" >> docs/moved.txt && git add docs/moved.txt && git commit --quiet -m "other merge" && git push --quiet origin main
    fi
  fi
}
# Prints stdin (JSON) through the --jq expression among the arguments.
answer() { jq -r "$(printf '%s\n' "$@" | awk 'f { print; exit } $0 == "--jq" { f = 1 }')"; }
case "$1" in
  api)
    if printf '%s\n' "$@" | grep -qx 'repos/o/r/branches/main/protection/required_status_checks'; then
      echo "protection" >> "$STUB_LOG"
      case "${STUB_PROTECTION:-ok}" in
        error) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
        empty) echo '{"contexts":[],"checks":[]}' | answer "$@" ;;
        *) { [ -z "${STUB_ADDED:-}" ] || [ ! -f "$STUB_ADDED" ]; } || { echo '{"contexts":["python","js","go","pageruntime","visual (24, shard 1/1)","added"]}' | answer "$@"; exit; }
           echo '{"strict":false,"contexts":["python","js","go","pageruntime","visual (24, shard 1/1)"],"checks":[{"context":"python","app_id":1},{"context":"js","app_id":1},{"context":"go","app_id":1},{"context":"pageruntime","app_id":1},{"context":"visual (24, shard 1/1)","app_id":1}]}' | answer "$@" ;;
      esac
      exit
    fi
    [ -z "${STUB_CLOCK_JUMP:-}" ] || echo "$STUB_CLOCK_JUMP" > "$STUB_CLOCK"
    # Checks exist only on the commit the refresh branch points at (a stale or
    # wrong sha has none, so the script would wait for them forever).
    sha="$(printf '%s\n' "$@" | sed -n 's#^repos/[^/]*/[^/]*/commits/\([0-9a-f]*\)/check-runs.*#\1#p' | head -1)"
    echo "api $sha" >> "$STUB_LOG"
    [ "$sha" = "$(git --git-dir="$ORIGIN" rev-parse refs/heads/bot/pageruntime-refresh 2>/dev/null)" ] || { echo '{"check_runs":[]}' | answer "$@"; exit; }
    visual=success
    if [ -n "${STUB_VISUAL:-}" ]; then
      polls=$(($(cat "$STUB_VISUAL" 2>/dev/null || echo 0) + 1))
      echo "$polls" > "$STUB_VISUAL"
      case "$polls" in 1) visual=absent ;; 2) visual=running ;; esac
      echo "visual $visual" >> "$STUB_LOG"
    fi
    if [ -n "${STUB_RERUN:-}" ] && [ -f "$STUB_RERUN" ]; then rm "$STUB_RERUN"; visual=running; fi
    added=""
    if [ -n "${STUB_ADDED:-}" ] && [ -f "$STUB_ADDED" ]; then
      if [ -s "$STUB_ADDED" ]; then added=success; else echo polled > "$STUB_ADDED"; added=absent; fi
      echo "added $added" >> "$STUB_LOG"
    fi
    run() { printf '{"id":%s,"name":"%s","status":"%s","conclusion":%s}\n' "$@"; }
    {
      for n in python js go pageruntime; do
        if [ "${STUB_CHECKS:-ok}" = fail ] && [ "$n" = go ]; then
          run 2 "$n" completed '"failure"'; run 1 "$n" completed '"success"'
        else
          run 1 "$n" completed '"failure"'; run 2 "$n" completed '"success"'
        fi
      done
      [ "$added" != success ] || run 4 added completed '"success"'
      case "$visual" in
        running) run 3 "visual (24, shard 1/1)" in_progress null ;;
        success) run 3 "visual (24, shard 1/1)" completed '"success"' ;;
      esac
    } | jq -s '{check_runs: .}' | answer "$@"
    [ -z "${STUB_BROKEN:-}" ] || { echo "gh: Server Error (HTTP 502)" >&2; exit 1; } ;;
  pr)
    echo "$*" >> "$STUB_LOG"
    case "$2" in
      list) [ -n "${STUB_MOVE_ON_MERGE:-}" ] || move; [ -f "$STUB_PR" ] && echo 7 || true ;;
      create) : > "$STUB_PR" ;;
      view)
        if printf '%s\n' "$@" | grep -qx state; then
          # A state read (#1447): the nth call answers the nth item of $STUB_STATE_SEQ
          # (the last one repeats; default OPEN; "error" fails the call), and
          # $STUB_STATE_CLOCK_JUMP=n:seconds moves the clock on that call only.
          n=$(($(cat "$STUB_STATE_N" 2>/dev/null || echo 0) + 1))
          echo "$n" > "$STUB_STATE_N"
          echo "state read $n" >> "$STUB_LOG"
          answer_state="$(printf '%s\n' "${STUB_STATE_SEQ:-OPEN}" | tr ',' '\n' | sed -n "${n}p")"
          [ -n "$answer_state" ] || answer_state="$(printf '%s\n' "${STUB_STATE_SEQ:-OPEN}" | tr ',' '\n' | tail -n 1)"
          # $STUB_CLOSE_ON_COMMENT: the pull request is closed once the review record is posted.
          [ -z "${STUB_CLOSE_ON_COMMENT:-}" ] || [ ! -f "$STUB_PR.closed" ] || answer_state=CLOSED
          [ "${STUB_STATE_CLOCK_JUMP%%:*}" != "$n" ] || echo "${STUB_STATE_CLOCK_JUMP#*:}" > "$STUB_CLOCK"
          [ "$answer_state" != error ] || { echo "gh: Server Error (HTTP 502)" >&2; exit 1; }
          printf '{"state":"%s"}' "$answer_state" | answer "$@"
          exit
        fi
        head="${STUB_HEAD:-$(git --git-dir="$ORIGIN" rev-parse refs/heads/bot/pageruntime-refresh)}"
        printf '{"headRefOid":"%s","reviewDecision":"%s"}' "$head" "${STUB_REVIEW:-}" | answer "$@" ;;
      comment)
        file="$(printf '%s\n' "$@" | awk 'f { print; exit } $0 == "-F" { f = 1 }')"
        cp "$file" "$STUB_PR.comment"
        [ -z "${STUB_CLOSE_ON_COMMENT:-}" ] || : > "$STUB_PR.closed"
        [ -z "${STUB_CLOCK_JUMP_COMMENT:-}" ] || echo "$STUB_CLOCK_JUMP_COMMENT" > "$STUB_CLOCK" ;;
      merge)
        # A squash merge of the branch onto origin's main, refused unless the
        # head commit is the one named by --match-head-commit.
        want="$(printf '%s\n' "$@" | awk 'f { print; exit } $0 == "--match-head-commit" { f = 1 }')"
        [ "$3" = 7 ] || { echo "stub gh: merge without the pull request number" >&2; exit 1; }
        [ "$4" = -R ] && [ "$5" = o/r ] || { echo "stub gh: merge without -R owner/name" >&2; exit 1; }
        [ "$(head -n 1 "$STUB_PR.comment" 2>/dev/null)" = "(Ethan's agent) Review record, head $want." ] || { echo "stub gh: merge without a review record naming $want" >&2; exit 1; }
        { grep -q '^local: ' "$STUB_PR.comment" && grep -q '^review: ' "$STUB_PR.comment"; } || { echo "stub gh: the record lacks local:/review:" >&2; exit 1; }
        have="$(git --git-dir="$ORIGIN" rev-parse refs/heads/bot/pageruntime-refresh)"
        [ "$want" = "$have" ] || { echo "stub gh: head $have is not $want" >&2; exit 1; }
        left="$(cat "${STUB_REFUSALS:-/dev/null}" 2>/dev/null)"
        if [ "${left:-0}" -gt 0 ]; then
          echo $((left - 1)) > "$STUB_REFUSALS"
          echo "$STUB_REFUSAL" >&2
          [ -z "${STUB_RERUN:-}" ] || : > "$STUB_RERUN"
          [ -z "${STUB_ADDED:-}" ] || [ -f "$STUB_ADDED" ] || : > "$STUB_ADDED"
          exit 1
        fi
        [ -z "${STUB_MOVE_ON_MERGE:-}" ] || move
        rm -rf "$STUB_PR.clone"
        git clone --quiet --no-hardlinks "$ORIGIN" "$STUB_PR.clone" && cd "$STUB_PR.clone" && git checkout --quiet main \
          && git merge --squash --quiet origin/bot/pageruntime-refresh && git commit --quiet -m "refresh (#7)" && git push --quiet origin main || exit 1
        git --git-dir="$ORIGIN" update-ref -d refs/heads/bot/pageruntime-refresh
        rm -f "$STUB_PR" ;;
    esac ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
EOF
chmod +x "$work/bin/gh"
# A stub date: the real clock plus the seconds in $STUB_CLOCK, when that file exists.
cat > "$work/bin/date" <<'EOF'
#!/bin/sh
if [ "$1" = +%s ] && [ -f "${STUB_CLOCK:-}" ]; then echo $(($(/bin/date +%s) + $(cat "$STUB_CLOCK"))); else exec /bin/date "$@"; fi
EOF
chmod +x "$work/bin/date"
# The before-push command the script requires: it writes the review record.
# It also fails if it still holds the script's lock fd (9): a child that did would keep the lock after a SIGKILL.
default_before_push='if { : >&9; } 2>/dev/null; then echo "fd 9 is open in the before-push command" >&2; exit 1; fi; printf "local: stub\nreview: stub\n" > "$PAGERUNTIME_REFRESH_RECORD"'
refresh() {
  (cd "$1" && env PATH="$work/bin:$PATH" GH_TOKEN=x GITHUB_REPOSITORY=o/r ORIGIN="$work/origin.git" \
    STUB_LOG="$work/gh.log" STUB_PR="$work/pr.open" STUB_CLOCK="$work/clock" STUB_STATE_N="$work/state.n" PAGERUNTIME_REFRESH_BEFORE_PUSH="${BEFORE_PUSH-$default_before_push}" PAGERUNTIME_REFRESH_POLL_SECONDS=0 scripts/pageruntime-refresh.sh)
}

# A page-code pull request's HEAD has a stale runtime on purpose, so the
# fixture's main starts from a fresh one made here, not from the tested HEAD's.
seed="$work/seed"
clone "$seed"
if ! (cd "$seed" && scripts/pageruntime.sh --main) >/dev/null 2>&1; then
  (cd "$seed" && scripts/pageruntime.sh --write) >/dev/null
  git -C "$seed" add go/pageruntime/evidence-graph.iife.js go/pageruntime/evidence-graph.iife.js.sha256 go/emitter/runtime-style-hashes.txt go/pageruntime/pageruntime.go
  git -C "$seed" commit --quiet -s -m "seed: a fresh runtime"
  git -C "$seed" push --quiet origin main
fi
head="$(git -C "$work/origin.git" rev-parse main)"
seeded="$head"

# A change to ts/ that main made after the record.
stale="$work/stale"
clone "$stale"
echo "// changed" >> "$stale/ts/src/browser.ts"
git -C "$stale" commit --quiet -am "change ts"

# --main: stale; the message names the fix.
if (cd "$stale" && scripts/pageruntime.sh --main) 2>"$work/err"; then fail "--main passed with ts/ changed after the record"; fi
grep -q "is stale" "$work/err" || { cat "$work/err" >&2; fail "--main failed for another reason"; }

# --stage builds one from the tree when the shipped one is stale.
before="$(shasum -a 256 "$stale/go/pageruntime/evidence-graph.iife.js" | cut -d' ' -f1)"
(cd "$stale" && scripts/pageruntime.sh --stage) >/dev/null
after="$(shasum -a 256 "$stale/go/pageruntime/evidence-graph.iife.js" | cut -d' ' -f1)"
[ "$before" != "$after" ] || fail "--stage left the stale runtime"
[ "$(cat "$stale/go/pageruntime/evidence-graph.iife.js.sha256")" = "$after" ] || fail "--stage wrote a wrong .sha256"
# The staged runtime names HEAD, and pageruntime.go's Commit and TsTree say so too
# (go/pageruntime's own tests look for Commit in the runtime).
staged="$(git -C "$stale" rev-parse HEAD)"
grep -q "\"$staged\"" "$stale/go/pageruntime/evidence-graph.iife.js" || fail "the staged runtime does not name HEAD"
[ "$(sed -n 's/^const Commit = "\([0-9a-f]*\)"$/\1/p' "$stale/go/pageruntime/pageruntime.go")" = "$staged" ] || fail "--stage left an old Commit"
# --reset puts the committed runtime and record back.
(cd "$stale" && PAGERUNTIME_BASE=HEAD scripts/pageruntime.sh --reset) >/dev/null
[ -z "$(git -C "$stale" status --porcelain -- go/pageruntime)" ] || fail "--reset did not restore go/pageruntime"
sed -i.bak -e 's/^const Commit = "[0-9a-f]*"$/const Commit = "0000000000000000000000000000000000000000"/' "$stale/go/pageruntime/pageruntime.go"
rm -f "$stale/go/pageruntime/pageruntime.go.bak"
(cd "$stale" && PAGERUNTIME_BASE=HEAD scripts/pageruntime.sh --reset) >/dev/null
[ -z "$(git -C "$stale" status --porcelain -- go/pageruntime)" ] || fail "--reset did not restore the Commit line"

# Fresh: the refresh does nothing.
fresh="$work/fresh"
clone "$fresh"
refresh "$fresh" > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "the refresh failed on a fresh runtime"; }
[ "$(git -C "$work/origin.git" rev-parse main)" = "$head" ] || fail "the refresh changed main with ts/ unchanged"
[ ! -f "$work/gh.log" ] || fail "the refresh called gh with ts/ unchanged"

# --stage leaves a fresh runtime alone, but rebuilds for an uncommitted ts/ edit.
sum_of() { shasum -a 256 "$1/go/pageruntime/evidence-graph.iife.js" | cut -d' ' -f1; }
fresh_sum="$(sum_of "$fresh")"
(cd "$fresh" && scripts/pageruntime.sh --stage) >/dev/null
[ "$(sum_of "$fresh")" = "$fresh_sum" ] || fail "--stage replaced a fresh runtime"
echo "// uncommitted" >> "$fresh/ts/src/browser.ts"
(cd "$fresh" && scripts/pageruntime.sh --stage) >/dev/null
[ "$(sum_of "$fresh")" != "$fresh_sum" ] || fail "--stage ignored an uncommitted ts/ edit"
git -C "$fresh" checkout --quiet -- .

# The CSP hash list go/emitter embeds is generated with the runtime and
# committed only with it (capsule-viewer#946). A stylesheet change: --stage
# writes the build's list, --reset puts the committed one back.
hashes=go/emitter/runtime-style-hashes.txt
css="$work/css"
clone "$css"
sed -i.bak -e '/^export const COMPOSED_CSS = `$/a\
/* a stylesheet change */' "$css/ts/src/composed-styles.ts"
rm -f "$css/ts/src/composed-styles.ts.bak"
git -C "$css" commit --quiet -am "change a stylesheet"
(cd "$css" && scripts/pageruntime.sh --stage) >/dev/null
[ -n "$(git -C "$css" status --porcelain -- "$hashes")" ] || fail "--stage left the hash list of a changed stylesheet as it was"
cmp -s "$css/ts/dist/runtime-style-hashes.txt" "$css/$hashes" || fail "--stage did not write the build's hash list"
(cd "$css" && PAGERUNTIME_BASE=HEAD scripts/pageruntime.sh --reset) >/dev/null
[ -z "$(git -C "$css" status --porcelain -- go)" ] || fail "--reset did not restore the hash list"

# The check compares the committed list with the build's, and --pr runs it for
# a head that changes only the list. HEAD's own runtime is from a build before
# the list existed, so the list that commit committed is the baseline.
old="$work/old"
git clone --quiet --no-local "$root" "$old"
# A page-code pull request's HEAD has a stale runtime on purpose, so the baseline is
# the seeded main (HEAD's own tree when its runtime was fresh).
git -C "$old" fetch --quiet "$work/origin.git" main
git -C "$old" checkout --quiet "$seeded"
awk 'done == 0 && /^sha256-/ { sub(/^sha256-./, "sha256-X"); done = 1 } { print }' "$old/$hashes" > "$old/$hashes.new"
mv "$old/$hashes.new" "$old/$hashes"
git -C "$old" diff --quiet -- "$hashes" && fail "the fixture did not change the hash list"
git -C "$old" commit --quiet -am "a wrong hash list"
if (cd "$old" && PAGERUNTIME_BASE=HEAD~1 scripts/pageruntime.sh --pr) >/dev/null 2>"$work/err"; then fail "--pr passed a head that changed only the style hash list to a wrong one"; fi
grep -q "style hash list" "$work/err" || { cat "$work/err" >&2; fail "--pr refused a wrong hash list for another reason"; }

# --reset in a conflicting rebase: a branch that rebuilt the runtime and also
# edited pageruntime.go, rebased onto a main that refreshed it.
rebase_fixture() { # dir: a feature branch carrying its own runtime, and a newer main
  clone "$1"
  git -C "$1" checkout --quiet -b feature
  echo "x" >> "$1/go/pageruntime/evidence-graph.iife.js"
  echo "feature" > "$1/go/pageruntime/evidence-graph.iife.js.sha256"
  sed -i.bak -e 's/^const Commit = "[0-9a-f]*"$/const Commit = "1111111111111111111111111111111111111111"/' "$1/go/pageruntime/pageruntime.go"
  rm -f "$1/go/pageruntime/pageruntime.go.bak"
  git -C "$1" commit --quiet -am "feature runtime"
  git -C "$1" checkout --quiet main
  echo "y" >> "$1/go/pageruntime/evidence-graph.iife.js"
  echo "main" > "$1/go/pageruntime/evidence-graph.iife.js.sha256"
  sed -i.bak -e 's/^const Commit = "[0-9a-f]*"$/const Commit = "2222222222222222222222222222222222222222"/' "$1/go/pageruntime/pageruntime.go"
  rm -f "$1/go/pageruntime/pageruntime.go.bak"
  git -C "$1" commit --quiet -am "main runtime"
  git -C "$1" checkout --quiet feature
}
rb="$work/rebase1"
rebase_fixture "$rb"
git -C "$rb" rebase main >/dev/null 2>&1 && fail "the fixture rebase did not conflict"
(cd "$rb" && PAGERUNTIME_BASE=main scripts/pageruntime.sh --reset) >/dev/null || fail "--reset failed on a conflict in the generated lines"
grep -q '^<<<<<<<\|^=======\|^>>>>>>>' "$rb/go/pageruntime/pageruntime.go" && fail "--reset left conflict markers"
git -C "$rb" add go/pageruntime
GIT_EDITOR=true git -C "$rb" rebase --continue >/dev/null 2>&1 || fail "the rebase did not continue after --reset"
git -C "$rb" diff --quiet main -- go/pageruntime || fail "the rebased branch still differs from main in go/pageruntime"

# A conflict beyond the generated lines is the author's: --reset refuses it.
rb="$work/rebase2"
rebase_fixture "$rb"
git -C "$rb" reset --quiet --hard HEAD~1
sed -i.bak -e 's|^// Commit is the capsule-viewer commit the runtime was built from.*|// feature wording|' "$rb/go/pageruntime/pageruntime.go"
rm -f "$rb/go/pageruntime/pageruntime.go.bak"
git -C "$rb" commit --quiet -am "feature comment"
git -C "$rb" checkout --quiet main
sed -i.bak -e 's|^// Commit is the capsule-viewer commit the runtime was built from.*|// main wording|' "$rb/go/pageruntime/pageruntime.go"
rm -f "$rb/go/pageruntime/pageruntime.go.bak"
git -C "$rb" commit --quiet -am "main comment"
git -C "$rb" checkout --quiet feature
git -C "$rb" rebase main >/dev/null 2>&1 && fail "the second fixture rebase did not conflict"
if (cd "$rb" && PAGERUNTIME_BASE=main scripts/pageruntime.sh --reset) >/dev/null 2>"$work/err"; then fail "--reset resolved a conflict beyond the generated lines"; fi
grep -q "resolve it by hand" "$work/err" || { cat "$work/err" >&2; fail "--reset refused for another reason"; }

# --pr: a PR head that changes ts/ and no runtime passes although the record on
# its base (a Commit a squash dropped, so not an ancestor) cannot match its ts/;
# the full check fails there, and --pr still fails a head whose runtime was
# changed and is corrupt.
pr="$work/pr"
clone "$pr"
sed -i.bak -e 's/^const Commit = "[0-9a-f]*"$/const Commit = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"/' "$pr/go/pageruntime/pageruntime.go"
rm -f "$pr/go/pageruntime/pageruntime.go.bak"
git -C "$pr" commit --quiet -am "a record naming a dropped commit"
prbase="$(git -C "$pr" rev-parse HEAD)"
echo "// a page-code change" >> "$pr/ts/src/browser.ts"
git -C "$pr" commit --quiet -am "change ts"
if (cd "$pr" && scripts/pageruntime.sh) >/dev/null 2>&1; then fail "the full check passed a ts/ change against a dropped Commit"; fi
(cd "$pr" && PAGERUNTIME_BASE="$prbase" scripts/pageruntime.sh --pr) >/dev/null 2>&1 || fail "--pr failed a PR head that changes ts/ and no runtime"
echo "x" >> "$pr/go/pageruntime/evidence-graph.iife.js"
git -C "$pr" commit --quiet -am "corrupt runtime"
if (cd "$pr" && PAGERUNTIME_BASE="$prbase" scripts/pageruntime.sh --pr) >/dev/null 2>&1; then fail "--pr passed a head that changed the runtime to bytes no build gives"; fi

# --pr also checks a head that changes only the record's Commit line (a wrong
# one must not reach main), and runs the full check when the diff cannot be
# taken (no merge base), never reading that as "no runtime changed".
meta="$work/meta"
clone "$meta"
sed -i.bak -e 's/^const Commit = "[0-9a-f]*"$/const Commit = "cafecafecafecafecafecafecafecafecafecafe"/' "$meta/go/pageruntime/pageruntime.go"
rm -f "$meta/go/pageruntime/pageruntime.go.bak"
git -C "$meta" commit --quiet -am "a wrong Commit line"
if (cd "$meta" && PAGERUNTIME_BASE=main~1 scripts/pageruntime.sh --pr) >/dev/null 2>&1; then fail "--pr passed a head that changed only the record's Commit line to a wrong one"; fi
orphan="$(git -C "$pr" commit-tree 'HEAD^{tree}' -m orphan)"
if (cd "$pr" && PAGERUNTIME_BASE="$orphan" scripts/pageruntime.sh --pr) >/dev/null 2>&1; then fail "--pr passed when the diff against the base could not be taken"; fi

# A failing before-push command stops the refresh with nothing pushed.
git -C "$stale" push --quiet origin HEAD:main
bp="$work/bp"; clone "$bp"
if BEFORE_PUSH=false refresh "$bp" > "$work/out" 2>&1; then fail "the refresh went on after its before-push command failed"; fi
git -C "$work/origin.git" rev-parse --verify --quiet refs/heads/bot/pageruntime-refresh >/dev/null && fail "the refresh pushed its branch after its before-push command failed"
grep -q '^pr ' "$work/gh.log" && fail "the refresh touched a pull request after its before-push command failed"
# Without a before-push command, or when its record lacks the local: or review: line, nothing is pushed.
if BEFORE_PUSH= refresh "$bp" > "$work/out" 2>&1; then fail "the refresh went on with no before-push command"; fi
if BEFORE_PUSH='printf "local: only\n" > "$PAGERUNTIME_REFRESH_RECORD"' refresh "$bp" > "$work/out" 2>&1; then fail "the refresh went on with a record lacking its review: line"; fi
git -C "$work/origin.git" rev-parse --verify --quiet refs/heads/bot/pageruntime-refresh >/dev/null && fail "the refresh pushed its branch without a complete record"
grep -q '^pr ' "$work/gh.log" && fail "the refresh touched a pull request without a complete record"
# When the required checks cannot be read, or there are none, nothing is built or pushed.
for how in error empty; do
  : > "$work/gh.log"
  if STUB_PROTECTION=$how BEFORE_PUSH='echo built >> "$STUB_LOG"' refresh "$bp" > "$work/out" 2>&1; then fail "the refresh went on when the protection read gave $how"; fi
  grep -q "cannot read the checks" "$work/out" || { cat "$work/out" >&2; fail "the refresh did not say the protection read gave $how"; }
  grep -qv '^protection$' "$work/gh.log" && fail "the refresh went past a protection read that gave $how"
  git -C "$work/origin.git" rev-parse --verify --quiet refs/heads/bot/pageruntime-refresh >/dev/null && fail "the refresh pushed though the protection read gave $how"
  # Read before the build: nothing rebuilt or committed.
  [ "$(git -C "$bp" rev-parse HEAD)" = "$(git -C "$bp" rev-parse origin/main)" ] && [ -z "$(git -C "$bp" status --porcelain)" ] || fail "the refresh built though the protection read gave $how"
done

# ts/ changed on main: failed checks leave main alone and the pull request open.
moved="$(git -C "$work/origin.git" rev-parse main)"
run="$work/run1"; clone "$run"
if STUB_CHECKS=fail refresh "$run" > "$work/out" 2>&1; then fail "the refresh merged with a required check failed"; fi
[ "$(git -C "$work/origin.git" rev-parse main)" = "$moved" ] || fail "main moved though a required check failed"
grep -q "^pr create" "$work/gh.log" || { cat "$work/out" "$work/gh.log" >&2; fail "no pull request was opened"; }
grep -q "^pr merge" "$work/gh.log" && fail "a pull request was merged with a required check failed"
[ -f "$work/pr.open" ] || fail "the failed run did not leave its pull request open"

grep -q "^pr comment" "$work/gh.log" && fail "a review record was posted though the checks failed"
# A refused merge that waiting cannot clear ends the run at once with GitHub's
# reason: another reason; the policy message with every required check green; a
# message waiting could clear, but a review is wanted, or the head changed.
policy="X Pull request o/r#7 is not mergeable: the base branch policy prohibits the merge."
modified="GraphQL: Base branch was modified. Review and try the merge again. (mergePullRequest)"
refused() { # label message [env...]
  local label="$1" message="$2"
  shift 2
  : > "$work/gh.log"
  echo 9 > "$work/refusals"
  run="$work/refused-$label"; clone "$run"
  if (
    for kv in "$@"; do export "${kv?}"; done
    STUB_REFUSALS="$work/refusals" STUB_REFUSAL="$message" refresh "$run"
  ) > "$work/out" 2>&1; then fail "$label: the refresh reported success"; fi
  grep -qF "$message" "$work/out" || { cat "$work/out" >&2; fail "$label: GitHub's reason was not printed"; }
  [ "$(git -C "$work/origin.git" rev-parse main)" = "$moved" ] || fail "$label: main moved"
}
merges() { grep -c '^pr merge' "$work/gh.log"; }
refused permission "GraphQL: Resource not accessible by personal access token (mergePullRequest)"
[ "$(merges)" = 1 ] || fail "a permission refusal was tried $(merges) times"
refused policy "$policy"
[ "$(merges)" = 1 ] || fail "a policy refusal with every required check green was tried $(merges) times"
refused review "$modified" STUB_REVIEW=REVIEW_REQUIRED
[ "$(merges)" = 1 ] || fail "a refusal of a pull request that needs a review was tried $(merges) times"
refused head "$modified" STUB_HEAD=0000000000000000000000000000000000000000
[ "$(merges)" = 1 ] || fail "a refusal of a changed head was tried $(merges) times"
# Check runs that cannot be read whole are not a pass: no merge.
: > "$work/gh.log"
run="$work/broken"; clone "$run"
if STUB_BROKEN=1 PAGERUNTIME_REFRESH_MAX_POLLS=2 refresh "$run" > "$work/out" 2>&1; then fail "the refresh succeeded with unreadable check runs"; fi
grep -q "(unknown)" "$work/out" || { cat "$work/out" >&2; fail "the unreadable check runs were not reported"; }
[ "$(merges)" = 0 ] || fail "the refresh tried to merge with unreadable check runs"
# A run whose time ran out before the push pushes nothing.
: > "$work/gh.log"
git -C "$work/origin.git" update-ref -d refs/heads/bot/pageruntime-refresh
run="$work/late-push"; clone "$run"
if BEFORE_PUSH="echo 7000 > \"\$STUB_CLOCK\"; $default_before_push" refresh "$run" > "$work/out" 2>&1; then fail "the refresh pushed past its time budget"; fi
grep -q "ran out before the push" "$work/out" || { cat "$work/out" >&2; fail "the refresh did not stop for its time budget before the push"; }
git -C "$work/origin.git" rev-parse --verify --quiet refs/heads/bot/pageruntime-refresh >/dev/null && fail "the refresh pushed after its time ran out"
rm -f "$work/clock"
# Nor is a merge tried once the time ran out after the last poll.
: > "$work/gh.log"
run="$work/late-merge"; clone "$run"
if STUB_CLOCK_JUMP_COMMENT=7000 refresh "$run" > "$work/out" 2>&1; then fail "the refresh succeeded past its time budget"; fi
grep -q '^pr comment' "$work/gh.log" || { cat "$work/out" >&2; fail "the late-merge case never reached the comment"; }
[ "$(merges)" = 0 ] || fail "the refresh tried to merge after its time ran out"
rm -f "$work/clock"
# One that waiting could clear but never does is tried a bounded number of times.
refused stuck "$modified" PAGERUNTIME_REFRESH_MAX_REFUSALS=3
[ "$(merges)" = 3 ] || fail "a refusal that never cleared was tried $(merges) times, not 3"
[ "$(grep -c '^pr comment' "$work/gh.log")" = 1 ] || fail "the review record was posted more than once for one commit"
rm -f "$work/refusals"

# The visual check, whose name has spaces, is absent, then running, then passed:
# no merge before it passed. Then two policy refusals, each with the visual check
# running again, which waiting clears. All on one commit, pushed once.
cat > "$work/origin.git/hooks/post-receive" <<EOF
#!/bin/sh
grep refs/heads/bot/pageruntime-refresh >> "$work/pushes"
EOF
chmod +x "$work/origin.git/hooks/post-receive"
: > "$work/gh.log"
echo 2 > "$work/refusals"
run="$work/late"; clone "$run"
STUB_VISUAL="$work/visual" STUB_RERUN="$work/rerun" STUB_REFUSALS="$work/refusals" STUB_REFUSAL="$policy" refresh "$run" > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "the refresh failed with a late visual check and two passing refusals"; }
[ "$(grep -E "^(visual |pr merge)" "$work/gh.log" | head -4 | cut -c1-14 | tr '\n' ,)" = "visual absent,visual running,visual success,pr merge 7 -R ," ] || { cat "$work/gh.log" >&2; fail "the merge did not wait for the visual check"; }
[ "$(merges)" = 3 ] || fail "two refusals and a success took $(merges) merge calls"
[ "$(wc -l < "$work/pushes" | tr -d ' ')" = 1 ] || fail "the refresh branch was pushed more than once"
[ "$(grep -c '^pr comment' "$work/gh.log")" = 1 ] || fail "the review record was not posted exactly once"
grep -q "rebuilding" "$work/out" && fail "a refused merge started a rebuild"
rm -f "$work/origin.git/hooks/post-receive" "$work/refusals"
# A check that branch protection gained after the push is waited for before the
# merge is tried again.
git -C "$work/origin.git" update-ref refs/heads/main "$moved"
: > "$work/gh.log"
echo 1 > "$work/refusals"
run="$work/added"; clone "$run"
STUB_ADDED="$work/added.flag" STUB_REFUSALS="$work/refusals" STUB_REFUSAL='GraphQL: Required status check "added" is expected. (mergePullRequest)' refresh "$run" > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "the refresh failed when a required check was added"; }
[ "$(grep -E '^(added |pr merge)' "$work/gh.log" | cut -c1-13 | tr '\n' ,)" = "pr merge 7 -R,added absent,added success,pr merge 7 -R," ] || { cat "$work/gh.log" >&2; fail "the retry did not wait for the added check"; }
rm -f "$work/refusals" "$work/added.flag"
# Back to a stale main with an open pull request, for the cases below.
git -C "$work/origin.git" update-ref refs/heads/main "$moved"
: > "$work/pr.open"

# The next run reuses the open pull request and, with the checks passed and
# main moved by a change outside ts/ while they ran, merges it: no rebuild.
: > "$work/gh.log"
echo ok > "$work/move"
run="$work/run2"; clone "$run"
STUB_MOVE="$work/move" refresh "$run" > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "the refresh failed when main moved outside ts/"; }
grep -q "^pr create" "$work/gh.log" && fail "an open refresh pull request was not reused"
grep -q "rebuilding on the new main" "$work/out" && fail "a move outside ts/ started another attempt"
grep -q "^pr merge 7 -R o/r .*--squash --match-head-commit [0-9a-f]\{40\}" "$work/gh.log" || fail "the pull request was not squash-merged bound to its head"
final="$work/final"; clone "$final"
[ "$(tree_of "$final" HEAD)" = "$(git -C "$final" rev-parse HEAD:ts)" ] || fail "main's runtime record is not for main's ts/"
(cd "$final" && scripts/pageruntime.sh --main) >/dev/null || fail "--main fails on main after the refresh"
git -C "$final" log -3 --format=%s > "$work/log3"
grep -q "refresh" "$work/log3" || { cat "$work/log3" >&2; fail "main has no refresh commit"; }
git -C "$work/origin.git" rev-parse --verify --quiet refs/heads/bot/pageruntime-refresh >/dev/null && fail "the refresh branch was left behind"
# Every poll was for the refresh branch's own head, never for another commit.
[ "$(grep -c '^api ' "$work/gh.log")" -ge 1 ] || fail "the refresh did not read the checks"

# ts/ changes again after the record: main moves in ts/ while the checks run,
# so the refresh built from the old main is not merged and one is rebuilt.
tsmove="$work/tsmove"; clone "$tsmove"
echo "// ts again" >> "$tsmove/ts/src/browser.ts"
git -C "$tsmove" commit --quiet -am "change ts again"
git -C "$tsmove" push --quiet origin main
: > "$work/gh.log"
echo ok > "$work/move"
run="$work/run3"; clone "$run"
STUB_MOVE="$work/move" STUB_MOVE_TS=1 refresh "$run" > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "the refresh failed when ts/ moved on main"; }
grep -q "rebuilding on the new main" "$work/out" || fail "a move in ts/ did not start another attempt"
[ "$(grep -c '^pr merge' "$work/gh.log")" = 1 ] || fail "the stale refresh was merged or none was"
final="$work/final2"; clone "$final"
[ "$(tree_of "$final" HEAD)" = "$(git -C "$final" rev-parse HEAD:ts)" ] || fail "main's runtime record is not for main's ts/ after the rebuild"
(cd "$final" && scripts/pageruntime.sh --main) >/dev/null || fail "--main fails on main after the rebuilt refresh"
# With no time left for a second attempt, the run ends before another push.
tsmove="$work/tsmove-budget"; clone "$tsmove"
echo "// ts for the budget case" >> "$tsmove/ts/src/browser.ts"
git -C "$tsmove" commit --quiet -am "change ts for the budget case"
git -C "$tsmove" push --quiet origin main
: > "$work/gh.log"
echo ok > "$work/move"
run="$work/budget"; clone "$run"
# The first attempt's poll moves the clock 4000 s on, of the 6300 s budget.
if STUB_MOVE="$work/move" STUB_MOVE_TS=1 STUB_CLOCK_JUMP=4000 refresh "$run" > "$work/out" 2>&1; then fail "the refresh went on past its time budget"; fi
grep -q "no time for another attempt" "$work/out" || { cat "$work/out" >&2; fail "the refresh did not stop for its time budget"; }
grep -q "attempt 2:" "$work/out" && fail "the out-of-time run pushed a second attempt"
rm -f "$work/clock"
[ "$(grep -c '^pr merge' "$work/gh.log")" = 0 ] || fail "the out-of-time run merged something"
# ts/ lands on main between the final check and the merge (nothing pins a merge's
# base): the stale refresh merges, the script sees ts/ moved and rebuilds.
tsmove="$work/tsmove2"; clone "$tsmove"
echo "// ts a third time" >> "$tsmove/ts/src/browser.ts"
git -C "$tsmove" commit --quiet -am "change ts a third time"
git -C "$tsmove" push --quiet origin main
: > "$work/gh.log"
echo ok > "$work/move"
run="$work/run4"; clone "$run"
STUB_MOVE="$work/move" STUB_MOVE_TS=1 STUB_MOVE_ON_MERGE=1 refresh "$run" > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "the refresh failed when ts/ moved as it merged"; }
grep -q "ts/ moved on main as the refresh merged" "$work/out" || fail "a move in ts/ during the merge was not noticed"
[ "$(grep -c '^pr merge' "$work/gh.log")" = 2 ] || fail "the refresh was not rebuilt and merged again"
final="$work/final3"; clone "$final"
[ "$(tree_of "$final" HEAD)" = "$(git -C "$final" rev-parse HEAD:ts)" ] || fail "main's runtime record is not for main's ts/ after the merge window"

# A pull request a person closes while the run waits is never merged or rebuilt
# over (#1447). main stays stale in ts/ across these cases, as each refuses to merge.
closed_case() {
  git -C "$work/origin.git" update-ref -d refs/heads/bot/pageruntime-refresh 2>/dev/null || true
  rm -f "$work/pr.open" "$work/pr.open.comment" "$work/pr.open.closed" "$work/state.n" "$work/visual" "$work/clock" "$work/move"
  : > "$work/gh.log"
  main_before="$(git -C "$work/origin.git" rev-parse main)"
  run="$work/closed-$1"; clone "$run"
}
no_merge_main_kept() {
  [ "$(grep -c '^pr merge' "$work/gh.log")" = 0 ] || fail "$1: a pull request that was not open was merged"
  [ "$(git -C "$work/origin.git" rev-parse main)" = "$main_before" ] || fail "$1: main changed"
  [ "$(grep -c '^pr create' "$work/gh.log")" = 1 ] || fail "$1: a second pull request was opened"
  grep -q "attempt 2:" "$work/out" && fail "$1: the run went on to a second attempt"
  return 0
}
tsmove="$work/tsmove-closed"; clone "$tsmove"
echo "// ts for the closed cases" >> "$tsmove/ts/src/browser.ts"
git -C "$tsmove" commit --quiet -am "change ts for the closed cases"
git -C "$tsmove" push --quiet origin main
# Open when the checks pass, closed as the review record is posted: only a read
# after the comment, just before the merge, sees it.
closed_case 1
if STUB_CLOSE_ON_COMMENT=1 refresh "$run" > "$work/out" 2>&1; then cat "$work/out" >&2; fail "a pull request closed before the merge was merged"; fi
grep -q "is CLOSED, not open (result: closed)" "$work/out" || { cat "$work/out" >&2; fail "closed before the merge: no closed result"; }
[ "$(grep '^state read' "$work/gh.log" | tr '\n' ,)" = "state read 1,state read 2," ] || { cat "$work/gh.log" >&2; fail "closed before the merge: not two state reads"; }
no_merge_main_kept "closed before the merge"
# Closed while a check was still pending: the wait ends at the first read after the checks pass.
closed_case 1b
if STUB_VISUAL="$work/visual" STUB_STATE_SEQ=CLOSED refresh "$run" > "$work/out" 2>&1; then fail "a pull request closed during the wait was merged"; fi
grep -q "(result: closed)" "$work/out" || { cat "$work/out" >&2; fail "closed during the wait: no closed result"; }
[ "$(grep -c '^state read' "$work/gh.log")" = 1 ] || fail "closed during the wait: more than one state read"
[ "$(grep -n 'visual success\|state read 1' "$work/gh.log" | head -2 | cut -d: -f2- | tr '\n' ,)" = "visual success,state read 1," ] || { cat "$work/gh.log" >&2; fail "closed during the wait: the state was read before the checks passed"; }
no_merge_main_kept "closed during the wait"
# Closed while ts/ moved on main: no rebuild, no replacement pull request.
closed_case 2
echo ok > "$work/move"
if STUB_MOVE="$work/move" STUB_MOVE_TS=1 STUB_STATE_SEQ=CLOSED refresh "$run" > "$work/out" 2>&1; then fail "a closed pull request was rebuilt over"; fi
grep -q "rebuilding" "$work/out" && fail "a closed pull request started a rebuild"
grep -q "(result: closed)" "$work/out" || { cat "$work/out" >&2; fail "closed with ts/ moved: no closed result"; }
# The stub's move is the only commit main gained: nothing was merged, and the move did happen.
[ "$(git -C "$work/origin.git" log --format=%s "$main_before..main")" = "other ts merge" ] || { git -C "$work/origin.git" log --format=%s "$main_before..main" >&2; fail "closed with ts/ moved: main did not gain exactly the moving commit"; }
main_before="$(git -C "$work/origin.git" rev-parse main)"
no_merge_main_kept "closed with ts/ moved"
# A state that cannot be read is not "closed", and nothing is merged.
closed_case 3
if STUB_STATE_SEQ=OPEN,error refresh "$run" > "$work/out" 2>&1; then fail "a pull request whose state could not be read was merged"; fi
grep -q "cannot read the state of pull request #7" "$work/out" || { cat "$work/out" >&2; fail "unreadable state: no explanation"; }
grep -q "closed" "$work/out" && fail "unreadable state: reported as closed"
no_merge_main_kept "unreadable state"
# The read before the merge comes ahead of the budget check: a slow read ends the run unmerged.
closed_case 4
if STUB_STATE_SEQ=OPEN,OPEN STUB_STATE_CLOCK_JUMP=2:7000 refresh "$run" > "$work/out" 2>&1; then fail "the refresh merged after the budget ran out in the state read"; fi
[ "$(grep -c '^state read' "$work/gh.log")" = 2 ] || fail "budget case: the second state read did not happen"
no_merge_main_kept "budget in the state read"
rm -f "$work/clock" "$work/state.n" "$work/visual" "$work/pr.open" "$work/pr.open.comment" "$work/pr.open.closed"
git -C "$work/origin.git" update-ref -d refs/heads/bot/pageruntime-refresh 2>/dev/null || true

# A second run in the same clone is refused while another process holds the lock
# (a kernel lock, released when its holder exits, however it exits); a lock file
# left behind by a run that is gone does not block.
run="$work/run5"; clone "$run"
lock="$run/.git/pageruntime-refresh.lock"
( exec 9>"$lock"; perl -e 'use Fcntl ":flock"; open(my $fh, "<&=", 9) or exit 2; flock($fh, LOCK_EX | LOCK_NB) or exit 1' && exec sleep 60 ) &
holder=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do kill -0 "$holder" 2>/dev/null && break; sleep 1; done
sleep 1
if refresh "$run" > "$work/out" 2>&1; then fail "a second run went on while another held the lock"; fi
grep -q "holds" "$work/out" || { cat "$work/out" >&2; fail "the refused run did not say why"; }
kill -9 "$holder"; wait "$holder" 2>/dev/null || true
[ -e "$lock" ] || fail "the lock file test is vacuous: the holder never created it"
refresh "$run" > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "a lock left by a dead run blocked the refresh"; }
echo "pageruntime-refresh-test: ok"
