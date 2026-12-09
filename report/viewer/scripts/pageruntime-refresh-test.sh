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
#     the four required checks passed on that commit; it leaves main alone when
#     one failed, merges over a main that moved only outside ts/, rebuilds on the
#     new main when ts/ moved meanwhile, and runs its before-push command on the
#     commit and stops, pushing nothing, when that fails.
set -euo pipefail

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
unset CAPSULE_VIEWER_PIN_COMMIT

root="$(git rev-parse --show-toplevel)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "pageruntime-refresh-test: $*" >&2; exit 1; }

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

# A stub gh: required checks answer from $STUB_CHECKS (ok or fail), a pull
# request create is logged, and $STUB_MOVE (a file) makes the first create or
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
case "$1" in
  api)
    # Checks exist only on the commit the refresh branch points at (a stale or
    # wrong sha has none, so the script would wait for them forever).
    sha="$(printf '%s\n' "$@" | sed -n 's#^repos/[^/]*/[^/]*/commits/\([0-9a-f]*\)/check-runs.*#\1#p' | head -1)"
    echo "api $sha" >> "$STUB_LOG"
    [ "$sha" = "$(git --git-dir="$ORIGIN" rev-parse refs/heads/bot/pageruntime-refresh 2>/dev/null)" ] || exit 0
    for n in python js go pageruntime; do
      if [ "${STUB_CHECKS:-ok}" = fail ] && [ "$n" = go ]; then echo "2 $n completed failure"; echo "1 $n completed success"; else echo "1 $n completed failure"; echo "2 $n completed success"; fi
    done ;;
  pr)
    echo "$*" >> "$STUB_LOG"
    case "$2" in
      list) [ -n "${STUB_MOVE_ON_MERGE:-}" ] || move; [ -f "$STUB_PR" ] && echo 7 || true ;;
      create) : > "$STUB_PR" ;;
      comment)
        file="$(printf '%s\n' "$@" | awk 'f { print; exit } $0 == "-F" { f = 1 }')"
        cp "$file" "$STUB_PR.comment" ;;
      merge)
        # A squash merge of the branch onto origin's main, refused unless the
        # head commit is the one named by --match-head-commit.
        want="$(printf '%s\n' "$@" | awk 'f { print; exit } $0 == "--match-head-commit" { f = 1 }')"
        [ "$3" = 7 ] || { echo "stub gh: merge without the pull request number" >&2; exit 1; }
        [ "$4" = -R ] && [ "$5" = o/r ] || { echo "stub gh: merge without -R owner/name" >&2; exit 1; }
        grep -qx "Review record, head $want." "$STUB_PR.comment" 2>/dev/null || { echo "stub gh: merge without a review record naming $want" >&2; exit 1; }
        { grep -q '^local: ' "$STUB_PR.comment" && grep -q '^review: ' "$STUB_PR.comment"; } || { echo "stub gh: the record lacks local:/review:" >&2; exit 1; }
        have="$(git --git-dir="$ORIGIN" rev-parse refs/heads/bot/pageruntime-refresh)"
        [ "$want" = "$have" ] || { echo "stub gh: head $have is not $want" >&2; exit 1; }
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
# The before-push command the script requires: it writes the review record.
# It also fails if it still holds the script's lock fd (9): a child that did would keep the lock after a SIGKILL.
default_before_push='if { : >&9; } 2>/dev/null; then echo "fd 9 is open in the before-push command" >&2; exit 1; fi; printf "local: stub\nreview: stub\n" > "$PAGERUNTIME_REFRESH_RECORD"'
refresh() {
  (cd "$1" && env PATH="$work/bin:$PATH" GH_TOKEN=x GITHUB_REPOSITORY=o/r ORIGIN="$work/origin.git" \
    STUB_LOG="$work/gh.log" STUB_PR="$work/pr.open" PAGERUNTIME_REFRESH_BEFORE_PUSH="${BEFORE_PUSH-$default_before_push}" PAGERUNTIME_REFRESH_POLL_SECONDS=0 scripts/pageruntime-refresh.sh)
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
git -C "$old" checkout --quiet "$head0"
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
[ ! -f "$work/gh.log" ] || fail "the refresh called the stub after its before-push command failed"
# Without a before-push command, or when its record lacks the local: or review: line, nothing is pushed.
if BEFORE_PUSH= refresh "$bp" > "$work/out" 2>&1; then fail "the refresh went on with no before-push command"; fi
if BEFORE_PUSH='printf "local: only\n" > "$PAGERUNTIME_REFRESH_RECORD"' refresh "$bp" > "$work/out" 2>&1; then fail "the refresh went on with a record lacking its review: line"; fi
git -C "$work/origin.git" rev-parse --verify --quiet refs/heads/bot/pageruntime-refresh >/dev/null && fail "the refresh pushed its branch without a complete record"
[ ! -f "$work/gh.log" ] || fail "the refresh called the stub without a complete record"

# ts/ changed on main: failed checks leave main alone and the pull request open.
moved="$(git -C "$work/origin.git" rev-parse main)"
run="$work/run1"; clone "$run"
if STUB_CHECKS=fail refresh "$run" > "$work/out" 2>&1; then fail "the refresh merged with a required check failed"; fi
[ "$(git -C "$work/origin.git" rev-parse main)" = "$moved" ] || fail "main moved though a required check failed"
grep -q "^pr create" "$work/gh.log" || { cat "$work/out" "$work/gh.log" >&2; fail "no pull request was opened"; }
grep -q "^pr merge" "$work/gh.log" && fail "a pull request was merged with a required check failed"
[ -f "$work/pr.open" ] || fail "the failed run did not leave its pull request open"

grep -q "^pr comment" "$work/gh.log" && fail "a review record was posted though the checks failed"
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
