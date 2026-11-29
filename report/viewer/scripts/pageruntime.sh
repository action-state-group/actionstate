#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Rebuild the page runtime go/pageruntime ships and compare it byte for byte:
#
#   scripts/pageruntime.sh           # check the shipped file against a rebuild at pageruntime.Commit
#   scripts/pageruntime.sh --write   # rebuild at HEAD and refresh the file, its .sha256, pageruntime.Commit and pageruntime.TsTree
#
# The build is ts/scripts/build-iife.mjs, run after `npm ci` in a clean
# worktree of the commit, so the bytes depend only on that commit's tree and
# lockfile, and on whether the tag ts/v<version> points at it (the page's
# "Verified by" line says "plus unreleased changes" when none does), so tags
# must be fetched: --write fetches them. --write needs a clean tracked tree, since the commit it records
# must be the one the runtime was built from. The refreshed files are then
# committed on top of that commit: the runtime never has to contain itself.
#
# A squash merge drops the branch commit Commit names, so Commit is not
# always an ancestor of HEAD. pageruntime.TsTree, the git tree id of ts/ at
# Commit, stands in for it: a squash keeps ts/ as the branch had it unless
# main changed ts/ meanwhile. When Commit is not an ancestor, the check
# accepts the record only if HEAD's ts/ is that tree, and then rebuilds from
# HEAD, stating Commit as the original build did (CAPSULE_VIEWER_PIN_COMMIT).
# The page then names a commit that only the pull request's ref still holds,
# until the next --write names a commit on main.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
dir="$root/go/pageruntime"
asset="$dir/evidence-graph.iife.js"
source_go="$dir/pageruntime.go"

# Only the squash branch below pins the build's commit; a value inherited from
# the caller would make --write and the ancestor check build a different page.
unset CAPSULE_VIEWER_PIN_COMMIT

case "${1:-}" in
  "") mode=check ;;
  --write) mode=write ;;
  *) echo "usage: scripts/pageruntime.sh [--write]" >&2; exit 2 ;;
esac

if [ "$mode" = write ]; then
  if [ -n "$(git -C "$root" status --porcelain --untracked-files=no)" ]; then
    echo "pageruntime: commit or discard tracked changes first; the runtime must be built from a commit" >&2
    exit 1
  fi
  git -C "$root" fetch --tags --quiet
  commit="$(git -C "$root" rev-parse HEAD)"
  build_ref="$commit"
else
  commit="$(sed -n 's/^const Commit = "\([0-9a-f]\{40\}\)"$/\1/p' "$source_go")"
  if [ -z "$commit" ]; then
    echo "pageruntime: no 'const Commit = \"<40 hex>\"' line in $source_go" >&2
    exit 1
  fi
  if git -C "$root" merge-base --is-ancestor "$commit" HEAD; then
    build_ref="$commit"
  else
    tree="$(sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p' "$source_go")"
    if [ -z "$tree" ]; then
      echo "pageruntime: Commit $commit is not an ancestor of HEAD and $source_go has no 'const TsTree = \"<40 hex>\"' line; run scripts/pageruntime.sh --write" >&2
      exit 1
    fi
    if [ "$(git -C "$root" rev-parse HEAD:ts)" != "$tree" ]; then
      echo "pageruntime: Commit $commit is not an ancestor of HEAD and ts/ is no longer tree $tree; rebase, then run scripts/pageruntime.sh --write" >&2
      exit 1
    fi
    build_ref=HEAD
    export CAPSULE_VIEWER_PIN_COMMIT="$commit"
  fi
fi

work="$(mktemp -d)"
cleanup() {
  git -C "$root" worktree remove --force "$work/tree" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
git -C "$root" worktree add --detach --quiet "$work/tree" "$build_ref"
(
  cd "$work/tree/ts"
  npm ci --no-audit --no-fund --loglevel=error >/dev/null
  npm run --silent emitter:iife
)
built="$work/tree/ts/dist/evidence-graph.iife.js"
sum="$(shasum -a 256 "$built" | cut -d' ' -f1)"

if [ "$mode" = write ]; then
  cp "$built" "$asset"
  echo "$sum" > "$asset.sha256"
  tree="$(git -C "$root" rev-parse HEAD:ts)"
  sed -i.bak -e "s/^const Commit = \"[0-9a-f]*\"$/const Commit = \"$commit\"/" \
    -e "s/^const TsTree = \"[0-9a-f]*\"$/const TsTree = \"$tree\"/" "$source_go"
  rm -f "$source_go.bak"
  grep -q "^const Commit = \"$commit\"$" "$source_go"
  grep -q "^const TsTree = \"$tree\"$" "$source_go"
  echo "pageruntime: wrote the runtime built at $commit (ts/ tree $tree, sha256 $sum); commit go/pageruntime"
  exit 0
fi

if ! cmp -s "$built" "$asset"; then
  echo "pageruntime: go/pageruntime/evidence-graph.iife.js is not the runtime built at $commit" >&2
  echo "  (the tag ts/v<version> on the commit is a build input: git fetch --tags, then rerun)" >&2
  echo "  shipped sha256 $(shasum -a 256 "$asset" | cut -d' ' -f1), rebuilt $sum" >&2
  exit 1
fi
if [ "$(cat "$asset.sha256")" != "$sum" ]; then
  echo "pageruntime: evidence-graph.iife.js.sha256 does not hold $sum" >&2
  exit 1
fi
echo "pageruntime: the shipped runtime is the one built at $commit (sha256 $sum)${CAPSULE_VIEWER_PIN_COMMIT:+, rebuilt from ts/ tree $tree}"
