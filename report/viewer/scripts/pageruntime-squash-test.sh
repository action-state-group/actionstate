#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Shows scripts/pageruntime.sh's plain check survives a squash merge and a ts/
# that changed after the record. The runtime is refreshed once per release, so
# main normally holds a runtime older than ts/, and its Commit is not an
# ancestor of HEAD (a squash dropped it). The check must then rebuild at the
# newest commit of HEAD's history whose ts/ is the recorded TsTree, pinned to the
# recorded Commit, and pass; it must fail when no commit of the history has that
# tree. Run it on a commit where scripts/pageruntime.sh passes.
set -euo pipefail

# commit-tree and the commit below need an identity a CI runner lacks.
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
prefix="$(git -C "$root" rev-parse --show-prefix)"
work="$(mktemp -d)"
cleanup() {
  git -C "$root" worktree remove --force "$work/tree" >/dev/null 2>&1 || true
  git -C "$root" worktree remove --force "$work/tree1" >/dev/null 2>&1 || true
  git -C "$root" worktree remove --force "$work/tree2" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

commit="$(sed -n 's/^const Commit = "\([0-9a-f]\{40\}\)"$/\1/p' "$root/go/pageruntime/pageruntime.go")"
tree="$(sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p' "$root/go/pageruntime/pageruntime.go")"
first="$(git -C "$root" rev-list --max-parents=0 HEAD | tail -1)"

# m1: the squash a refresh PR leaves: HEAD's tree with ts/ as the record has it, on
# the first commit, so Commit is not in its history. m2: main after a later ts/
# change, on top of m1.
idx="$work/index"
GIT_INDEX_FILE="$idx" git -C "$root" read-tree HEAD
if [ "$(git -C "$root" rev-parse HEAD:./ts)" != "$tree" ]; then
  GIT_INDEX_FILE="$idx" git -C "$root" rm -r -q --cached -- ts
  GIT_INDEX_FILE="$idx" git -C "$root" read-tree --prefix="${prefix}ts/" "$tree"
fi
m1="$(git -C "$root" commit-tree "$(GIT_INDEX_FILE="$idx" git -C "$root" write-tree)" -p "$first" -m "squash of the refresh")"
if git -C "$root" merge-base --is-ancestor "$commit" "$m1"; then
  echo "pageruntime-squash-test: setup error, Commit is an ancestor of the simulated squash" >&2
  exit 1
fi
m2="$(git -C "$root" commit-tree "$(git -C "$root" rev-parse "HEAD^{tree}")" -p "$m1" -m "main after later changes")"
# On m1 ts/ is the recorded tree and Commit is gone (a squash): the plain check and
# the release check both pass before ts/ changes.
git -C "$root" worktree add --detach --quiet "$work/tree1" "$m1"
(cd "$work/tree1/$prefix" && scripts/pageruntime.sh) >"$work/out" 2>&1 || { cat "$work/out" >&2; echo "pageruntime-squash-test: the check failed on a squash of a good tree" >&2; exit 1; }
(cd "$work/tree1/$prefix" && scripts/pageruntime.sh --release) >"$work/out" 2>&1 || { cat "$work/out" >&2; echo "pageruntime-squash-test: --release failed on a squash of a good tree" >&2; exit 1; }
git -C "$root" worktree add --detach --quiet "$work/tree" "$m2"
if [ "$(git -C "$work/tree" rev-parse "HEAD:./${prefix}ts" 2>/dev/null || true)" = "$tree" ]; then
  # Now change it, as main does after a release.
  echo "// changed" >> "$work/tree/${prefix}ts/src/browser.ts"
  git -C "$work/tree" commit -q --no-gpg-sign -am "change ts"
fi
if ! (cd "$work/tree/$prefix" && scripts/pageruntime.sh) 2>"$work/err"; then
  cat "$work/err" >&2
  echo "pageruntime-squash-test: the check failed on a squash whose ts/ changed after the record" >&2
  exit 1
fi

# No commit of the history has the recorded tree: fail closed.
git -C "$root" worktree add --detach --quiet "$work/tree2" "$m2"
sed -i.bak 's/^const TsTree = "[0-9a-f]*"$/const TsTree = "0000000000000000000000000000000000000001"/' "$work/tree2/${prefix}go/pageruntime/pageruntime.go"
rm -f "$work/tree2/${prefix}go/pageruntime/pageruntime.go.bak"
if (cd "$work/tree2/$prefix" && scripts/pageruntime.sh) 2>"$work/err"; then
  echo "pageruntime-squash-test: the check passed with no commit holding the recorded ts/ tree" >&2
  exit 1
fi
grep -q "no commit of HEAD's history has ts/ tree" "$work/err" || { cat "$work/err" >&2; echo "pageruntime-squash-test: wrong failure" >&2; exit 1; }
echo "pageruntime-squash-test: ok"
