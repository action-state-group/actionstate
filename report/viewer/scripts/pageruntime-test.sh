#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/pageruntime.sh's --main, --release, --write, --stage, --reset and
# --pr against a local bare "origin", starting from the committed HEAD (run it
# where scripts/pageruntime.sh passes; uncommitted changes are not tested). Held here:
#   --main fails once ts/ changed after the record, even though the plain check
#     passes there (the record's Commit is still an ancestor);
#   --release also needs the record fresh for HEAD's ts/ and builds HEAD itself;
#   --write is a no-op when the runtime is already fresh;
#   --reset restores the runtime, its .sha256 and the Commit and TsTree lines;
#   --stage replaces a stale runtime with one built from the tree, and leaves a
#     fresh one alone;
#   --pr checks only a head that changes the runtime or its record.
set -euo pipefail

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
unset CAPSULE_VIEWER_PIN_COMMIT

viewer="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "pageruntime-test: $*" >&2; exit 1; }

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
# The clone copies this repository's branches; the fixture keeps only main.
git -C "$work/origin.git" symbolic-ref HEAD refs/heads/main
for ref in $(git -C "$work/origin.git" for-each-ref --format='%(refname)' refs/heads | grep -vx refs/heads/main); do
  git -C "$work/origin.git" update-ref -d "$ref"
done
clone() { git clone --quiet --no-hardlinks "$work/origin.git" "$1" && git -C "$1" checkout --quiet main; }
tree_of() { git -C "$1" show "$2:go/pageruntime/pageruntime.go" | sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p'; }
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


# --stage leaves a fresh runtime alone, but rebuilds for an uncommitted ts/ edit.
fresh="$work/fresh"
clone "$fresh"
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

# --release: the fresh seeded main passes; a stale one fails and says so.
(cd "$seed" && scripts/pageruntime.sh --release) >/dev/null 2>"$work/err" || { cat "$work/err" >&2; fail "--release failed on a fresh runtime"; }
if (cd "$stale" && scripts/pageruntime.sh --release) 2>"$work/err"; then fail "--release passed with ts/ changed after the record"; fi
grep -q "is stale" "$work/err" || { cat "$work/err" >&2; fail "--release failed for another reason"; }

# --write on a fresh runtime writes nothing: a release with no viewer change adds nothing.
# The release flow passes its release as CAPSULE_VIEWER_RELEASE; a runtime that already states one is fresh only for that same release.
seed_release="$(git -C "$seed" show HEAD:go/pageruntime/pageruntime.go | sed -n 's/^const Release = "\([^"]*\)"$/\1/p')"
(cd "$seed" && CAPSULE_VIEWER_RELEASE="$seed_release" scripts/pageruntime.sh --write) > "$work/out" 2>&1 || { cat "$work/out" >&2; fail "--write failed on a fresh runtime"; }
grep -q "already fresh" "$work/out" || { cat "$work/out" >&2; fail "--write did not say the runtime is already fresh"; }
[ -z "$(git -C "$seed" status --porcelain)" ] || fail "--write changed files on a fresh runtime"
echo "pageruntime-test: ok"
