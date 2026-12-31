#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Rebuild the page runtime go/pageruntime ships and compare it byte for byte:
#
#   scripts/pageruntime.sh           # check the shipped file against a rebuild at pageruntime.Commit
#   scripts/pageruntime.sh --write   # rebuild at HEAD and refresh the file, its .sha256, pageruntime.Commit and pageruntime.TsTree,
#                                    # and go/emitter/runtime-style-hashes.txt (the CSP hashes of the styles it inserts)
#   scripts/pageruntime.sh --main    # the check, and the record must also be for HEAD's ts/ (what main must satisfy)
#   scripts/pageruntime.sh --pr      # a pull request head: the check only when the diff against its base changes the
#                                    # runtime, its .sha256, its style hash list or the Commit and TsTree lines (PAGERUNTIME_BASE, default
#                                    # origin/main); otherwise nothing
#                                    # to check, since a PR that changes ts/ carries no runtime for its ts/ to match
#   scripts/pageruntime.sh --release # the release check (go-release-check.sh): the record must be for HEAD's ts/, and
#                                    # the runtime must be the build of HEAD stating the recorded Commit, ancestor or not
#   scripts/pageruntime.sh --stage   # for tests: if the shipped runtime is not fresh for HEAD's ts/, build one
#                                    # from the working tree into go/pageruntime, uncommitted (never commit it)
#   scripts/pageruntime.sh --reset   # drop the runtime from a branch's diff: restore the file, its .sha256, the style
#                                    # hash list and the Commit and TsTree lines to origin/main's (PAGERUNTIME_BASE overrides)
#
# The runtime build also writes ts/dist/runtime-style-hashes.txt, the CSP hash
# list of the stylesheets the runtime inserts, which go/emitter embeds as
# go/emitter/runtime-style-hashes.txt. It is generated with the runtime and
# committed only with it, so the Go emitter's CSP always matches the committed
# runtime (capsule-viewer#946). A runtime built at a commit before that build
# step has no list: the check then compares the committed list with the one
# that commit itself committed.
#
# Page-code pull requests do not commit the runtime: CI stages one for their
# tests, and main's copy is refreshed by a pull request (--write on a clean
# main, which the release flow does once per release), so the runtime never conflicts between page-code pull requests.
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

# The viewer's own directory, which is the repository root in a standalone clone
# and report/viewer/ in evidencebook; prefix is its path from the git root
# ("" or "report/viewer/"). Tree ids are read as HEAD:./ts so they hold in both.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
prefix="$(git -C "$root" rev-parse --show-prefix)"
dir="$root/go/pageruntime"
asset="$dir/evidence-graph.iife.js"
source_go="$dir/pageruntime.go"
hashes_rel=go/emitter/runtime-style-hashes.txt
hashes="$root/$hashes_rel"

# Only the squash branch below pins the build's commit; a value inherited from
# the caller would make --write and the ancestor check build a different page.
unset CAPSULE_VIEWER_PIN_COMMIT
# Only --write takes the release flag from the caller (the release flow sets it);
# every check rebuilds with the value the record holds, so a caller's value cannot
# make a check build another page.
release_env="${CAPSULE_VIEWER_RELEASE:-}"
unset CAPSULE_VIEWER_RELEASE

case "${1:-}" in
  "") mode=check ;;
  --write) mode=write ;;
  --main) mode=check; need_fresh=1 ;;
  --release) mode=check; need_fresh=1; force_head=1 ;;
  --pr) mode=pr ;;
  --stage) mode=stage ;;
  --reset) mode=reset ;;
  *) echo "usage: scripts/pageruntime.sh [--write|--main|--release|--pr|--stage|--reset]" >&2; exit 2 ;;
esac
need_fresh="${need_fresh:-}"
force_head="${force_head:-}"

recorded_release() { sed -n 's/^const Release = "\([^"]*\)"$/\1/p' "$source_go"; }
recorded_tree() { sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p' "$source_go"; }
# The shipped runtime is fresh when its record is for the ts/ HEAD has: a
# runtime built at an older commit that is still an ancestor passes the plain
# check but is stale once ts/ has changed since.
# Uncommitted changes under ts/ are not in HEAD's tree, so they make it stale.
is_fresh() {
  [ -z "$(git -C "$root" status --porcelain --untracked-files=no -- ts)" ] \
    && [ "$(recorded_tree)" = "$(git -C "$root" rev-parse HEAD:./ts)" ] && "$0" >/dev/null 2>&1
}

# A pull request head is checked against its own record only when it changes
# the runtime, its .sha256 or the record's Commit and TsTree lines: one that changes ts/ and carries none could never match the
# record main holds, which only a refresh (the release flow)
# and main's check keep current. With no base to diff against the full check runs.
if [ "$mode" = pr ]; then
  base="${PAGERUNTIME_BASE:-origin/main}"
  if ! git -C "$root" rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
    echo "pageruntime: no $base to diff against; running the full check" >&2
  elif ! files="$(git -C "$root" diff --name-only "$base...HEAD" -- go/pageruntime/evidence-graph.iife.js go/pageruntime/evidence-graph.iife.js.sha256 "$hashes_rel")" \
    || ! record="$(git -C "$root" diff -U0 "$base...HEAD" -- go/pageruntime/pageruntime.go)"; then
    # No merge base (a shallow clone) is not proof that nothing changed.
    echo "pageruntime: cannot diff $base...HEAD; running the full check" >&2
  elif [ -z "$files" ] && ! printf '%s\n' "$record" | grep -Eq '^[+-]const (Commit|TsTree|Release) '; then
    echo "pageruntime: the diff against $base carries no runtime or record; main's check covers the committed one"
    exit 0
  fi
  mode=check
fi

if [ "$mode" = reset ]; then
  base="${PAGERUNTIME_BASE:-origin/main}"
  git -C "$root" rev-parse --verify --quiet "$base^{commit}" >/dev/null \
    || { echo "pageruntime: no $base to restore from; git fetch origin main" >&2; exit 1; }
  git -C "$root" checkout "$base" -- go/pageruntime/evidence-graph.iife.js go/pageruntime/evidence-graph.iife.js.sha256 "$hashes_rel"
  want_commit="$(git -C "$root" show "$base:./go/pageruntime/pageruntime.go" | sed -n 's/^const Commit = "\([0-9a-f]\{40\}\)"$/\1/p')"
  want_tree="$(git -C "$root" show "$base:./go/pageruntime/pageruntime.go" | sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p')"
  want_release="$(git -C "$root" show "$base:./go/pageruntime/pageruntime.go" | sed -n 's/^const Release = "\([^"]*\)"$/\1/p')"
  [ -n "$want_commit" ] && [ -n "$want_tree" ] || { echo "pageruntime: $base's pageruntime.go has no Commit and TsTree lines" >&2; exit 1; }
  # Mid-rebase, pageruntime.go may hold conflict markers around the Commit and
  # TsTree lines. Keep the upstream side of a hunk only when the two sides
  # differ in nothing but those two lines; any other conflict is the author's.
  if grep -q '^<<<<<<< ' "$source_go"; then
    python3 -I - "$source_go" <<'PY' || { echo "pageruntime: $source_go has a conflict beyond its Commit and TsTree lines; resolve it by hand, keeping $base's two lines, then rerun" >&2; exit 1; }
import re, sys
path = sys.argv[1]
generated = re.compile(r'^const (Commit|TsTree|Release) = "[0-9a-f.\-A-Za-z]*"\n$')
out, side, ours, theirs = [], None, [], []
for line in open(path).read().splitlines(keepends=True):
    if line.startswith("<<<<<<< "):
        side, ours, theirs = "ours", [], []
    elif line.startswith("=======") and side == "ours":
        side = "theirs"
    elif line.startswith(">>>>>>> ") and side == "theirs":
        strip = lambda ls: [l for l in ls if not generated.match(l)]
        if strip(ours) != strip(theirs):
            sys.exit(1)
        out += ours
        side = None
    elif side == "ours":
        ours.append(line)
    elif side == "theirs":
        theirs.append(line)
    else:
        out.append(line)
if side is not None:
    sys.exit(1)
open(path, "w").write("".join(out))
PY
  fi
  sed -i.bak -e "s/^const Commit = \"[0-9a-f]*\"$/const Commit = \"$want_commit\"/" \
    -e "s/^const TsTree = \"[0-9a-f]*\"$/const TsTree = \"$want_tree\"/" \
    -e "s/^const Release = \"[^\"]*\"$/const Release = \"$want_release\"/" "$source_go"
  rm -f "$source_go.bak"
  echo "pageruntime: the runtime, its .sha256, its style hash list, Commit, TsTree and Release are $base's; git add them and continue"
  exit 0
fi

if [ "$mode" = stage ]; then
  if is_fresh; then
    echo "pageruntime: the shipped runtime is fresh for ts/ at HEAD; nothing to stage"
    exit 0
  fi
  # npm ci unless node_modules was installed from the current lockfile.
  if [ ! -f "$root/ts/node_modules/.package-lock.json" ] || [ "$root/ts/package-lock.json" -nt "$root/ts/node_modules/.package-lock.json" ]; then
    (cd "$root/ts" && npm ci --no-audit --no-fund --loglevel=error >/dev/null)
  fi
  if [ -n "$(git -C "$root" status --porcelain --untracked-files=no -- ts)" ]; then
    echo "pageruntime: warning: ts/ has uncommitted changes; the staged runtime states HEAD all the same. It is for local tests only: never commit it." >&2
  fi
  # The build names HEAD even when the tree is dirty, so pageruntime.Commit
  # (which the Go tests look for in the runtime) and TsTree are staged with it.
  commit="$(git -C "$root" rev-parse HEAD)"
  (cd "$root/ts" && CAPSULE_VIEWER_PIN_COMMIT="$commit" npm run --silent emitter:iife)
  cp "$root/ts/dist/evidence-graph.iife.js" "$asset"
  cp "$root/ts/dist/runtime-style-hashes.txt" "$hashes"
  shasum -a 256 "$asset" | cut -d' ' -f1 > "$asset.sha256"
  tree="$(git -C "$root" rev-parse HEAD:./ts)"
  sed -i.bak -e "s/^const Commit = \"[0-9a-f]*\"$/const Commit = \"$commit\"/" \
    -e "s/^const TsTree = \"[0-9a-f]*\"$/const TsTree = \"$tree\"/" \
    -e "s/^const Release = \"[^\"]*\"$/const Release = \"\"/" "$source_go"
  rm -f "$source_go.bak"
  echo "pageruntime: staged a runtime built from the working tree (sha256 $(cat "$asset.sha256")); do not commit it"
  exit 0
fi

if [ "$mode" = write ]; then
  if [ -n "$(git -C "$root" status --porcelain --untracked-files=no -- .)" ]; then
    echo "pageruntime: commit or discard tracked changes first; the runtime must be built from a commit" >&2
    exit 1
  fi
  # Already fresh: the record is for HEAD's ts/ and the shipped runtime is the
  # build of it, so a release with no viewer change adds nothing.
  if [ "$(recorded_tree)" = "$(git -C "$root" rev-parse HEAD:./ts)" ] && [ "$(recorded_release)" = "$release_env" ] && "$0" >/dev/null 2>&1; then
    echo "pageruntime: already fresh: the shipped runtime is the build of HEAD's ts/ (tree $(recorded_tree)); nothing to write"
    exit 0
  fi
  git -C "$root" fetch --tags --quiet
  commit="$(git -C "$root" rev-parse HEAD)"
  build_ref="$commit"
else
  if [ -n "$need_fresh" ] && [ "$(recorded_tree)" != "$(git -C "$root" rev-parse HEAD:./ts)" ]; then
    echo "pageruntime: the runtime is stale: its TsTree $(recorded_tree) is not HEAD's ts/ tree; a refresh is due: the release flow runs scripts/pageruntime.sh --write once per release" >&2
    exit 1
  fi
  commit="$(sed -n 's/^const Commit = "\([0-9a-f]\{40\}\)"$/\1/p' "$source_go")"
  if [ -z "$commit" ]; then
    echo "pageruntime: no 'const Commit = \"<40 hex>\"' line in $source_go" >&2
    exit 1
  fi
  if [ -n "$force_head" ]; then
    # The release check: the runtime must be the build of HEAD's own ts/ (the
    # record is fresh, checked above), stating the recorded Commit, whether or
    # not that commit is still an ancestor, so a stale runtime paired with an
    # edited TsTree cannot pass by rebuilding an older ancestor.
    build_ref=HEAD
    tree="$(git -C "$root" rev-parse HEAD:./ts)"
    export CAPSULE_VIEWER_PIN_COMMIT="$commit"
  elif git -C "$root" merge-base --is-ancestor "$commit" HEAD; then
    build_ref="$commit"
  else
    tree="$(sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p' "$source_go")"
    if [ -z "$tree" ]; then
      echo "pageruntime: Commit $commit is not an ancestor of HEAD and $source_go has no 'const TsTree = \"<40 hex>\"' line; run scripts/pageruntime.sh --write" >&2
      exit 1
    fi
    if [ "$(git -C "$root" rev-parse HEAD:./ts)" = "$tree" ]; then
      build_ref=HEAD
    else
      # ts/ changed after the record, which is the normal state between two
      # refreshes (the runtime is refreshed once per release, not after every
      # merge): rebuild at the newest commit of HEAD's history whose ts/ is the
      # recorded tree (the squash that dropped Commit kept it), so the shipped
      # bytes are still checked against a build of the ts/ they were made from.
      build_ref=""
      # A release cut on release/v<V> (actionstate#4485) built the runtime there, and the squashed merge back
      # need not carry that ts/ tree into HEAD's history.
      for candidate in $(git -C "$root" rev-list HEAD $(git -C "$root" for-each-ref --format='%(refname)' 'refs/remotes/origin/release/v*') -- ts); do
        if [ "$(git -C "$root" rev-parse "$candidate:./ts" 2>/dev/null)" = "$tree" ]; then
          build_ref="$candidate"
          break
        fi
      done
      if [ -z "$build_ref" ]; then
        echo "pageruntime: Commit $commit is not an ancestor of HEAD and no commit of HEAD's history has ts/ tree $tree; fetch the full history (fetch-depth 0), or run scripts/pageruntime.sh --write" >&2
        exit 1
      fi
    fi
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
# The page's "released" statement is a build input: --write takes it from the
# release flow, every check from the record.
if [ "$mode" = write ]; then release="$release_env"; else release="$(recorded_release)"; fi
if [ -n "$release" ]; then
  # A ts/ whose builder ignores the variable would build the page as unreleased
  # whatever the record says, so the record could state a release the bytes do not.
  grep -Eq '^[^/]*process\.env\.CAPSULE_VIEWER_RELEASE' "$work/tree/${prefix}ts/scripts/build-iife.mjs" \
    || { echo "pageruntime: the ts/ built here cannot state a release (its build-iife.mjs does not read CAPSULE_VIEWER_RELEASE), but Release is $release" >&2; exit 1; }
  export CAPSULE_VIEWER_RELEASE="$release"
fi
(
  cd "$work/tree/${prefix}ts"
  npm ci --no-audit --no-fund --loglevel=error >/dev/null
  npm run --silent emitter:iife
)
built="$work/tree/${prefix}ts/dist/evidence-graph.iife.js"
sum="$(shasum -a 256 "$built" | cut -d' ' -f1)"

if [ "$mode" = write ]; then
  cp "$built" "$asset"
  echo "$sum" > "$asset.sha256"
  cp "$work/tree/${prefix}ts/dist/runtime-style-hashes.txt" "$hashes"
  tree="$(git -C "$root" rev-parse HEAD:./ts)"
  sed -i.bak -e "s/^const Commit = \"[0-9a-f]*\"$/const Commit = \"$commit\"/" \
    -e "s/^const TsTree = \"[0-9a-f]*\"$/const TsTree = \"$tree\"/" \
    -e "s/^const Release = \"[^\"]*\"$/const Release = \"$release\"/" "$source_go"
  rm -f "$source_go.bak"
  grep -q "^const Release = \"$release\"$" "$source_go"
  grep -q "^const Commit = \"$commit\"$" "$source_go"
  grep -q "^const TsTree = \"$tree\"$" "$source_go"
  echo "pageruntime: wrote the runtime built at $commit (ts/ tree $tree, sha256 $sum); commit go/pageruntime and go/emitter/runtime-style-hashes.txt"
  # The notices are written by hand: name each row whose version is not the one just bundled.
  python3 -I - "$dir/THIRD_PARTY_NOTICES.md" "$work/tree/${prefix}ts/package-lock.json" <<'PY'
import json, re, sys
packages = json.load(open(sys.argv[2]))["packages"]
for name, stated in re.findall(r"^\| (@?[a-z0-9/-]+)(?: \([^|]*\))? \| ([0-9][^ |]*) \|", open(sys.argv[1]).read(), re.M):
    bundled = packages.get("node_modules/" + name, {}).get("version", "none")
    if bundled != stated:
        print(f"pageruntime: THIRD_PARTY_NOTICES.md states {name} {stated}, the runtime bundles {bundled}: correct the row", file=sys.stderr)
PY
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
# The CSP hash list the Go emitter embeds must be the build's. A build from
# before the list existed has none, so the list that commit committed stands in.
if [ -f "$work/tree/${prefix}ts/dist/runtime-style-hashes.txt" ]; then
  want_hashes="$work/tree/${prefix}ts/dist/runtime-style-hashes.txt"
else
  # The recorded Commit's own list; when a squash dropped it, the build ref's.
  want_hashes="$work/commit-hashes.txt"
  git -C "$root" show "$commit:${prefix}$hashes_rel" > "$want_hashes" 2>/dev/null \
    || git -C "$root" show "$build_ref:${prefix}$hashes_rel" > "$want_hashes" 2>/dev/null || want_hashes=""
fi
if [ -n "$want_hashes" ] && ! cmp -s "$want_hashes" "$hashes"; then
  echo "pageruntime: $hashes_rel is not the style hash list of the runtime built at $commit" >&2
  echo "  (scripts/pageruntime.sh --write on a clean main refreshes it with the runtime)" >&2
  exit 1
fi
echo "pageruntime: the shipped runtime is the one built at $commit (sha256 $sum)${CAPSULE_VIEWER_PIN_COMMIT:+, rebuilt from ts/ tree $tree}"
