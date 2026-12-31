#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Check that the checked-out commit can carry the viewer's Go release:
#
#   scripts/go-release-check.sh [--dry-run] <version>
#   scripts/go-release-check.sh --print-pin
#
# The release is one company release (docs/design/one-release.md 2.1): the
# release pull request refreshes the page runtime once (scripts/pageruntime.sh
# --write), and its merge commit is the commit that is tagged, so no ts/v<version>
# tag exists to read. The check reads content: it refuses unless the commit is on
# origin/main (--dry-run, a prepared branch, skips that), the record's TsTree is
# HEAD's ts/ tree, the runtime's recorded Release and viewerVersion are <version>, the runtime rebuilds
# byte for byte from HEAD's ts/ stating the recorded Commit
# (scripts/pageruntime.sh --release; the rebuild never uses an ancestor), and the
# Go module's vet and tests pass. See the root RELEASING.md.
#
# --print-pin prints the recorded page runtime Commit alone on stdout, which the
# npm build sets as CAPSULE_VIEWER_PIN_COMMIT so its dist/evidence-graph.iife.js
# is the Go module's bytes. It exits 1, with a message on stderr, when the
# recorded TsTree is not HEAD's ts/ tree. It builds and checks nothing else.
set -euo pipefail

# The viewer directory: the repository root standalone, report/viewer/ in evidencebook.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
source_go=go/pageruntime/pageruntime.go
recorded() { sed -n "s/^const $1 = \"\\([0-9a-f]\\{40\\}\\)\"\$/\\1/p" "$source_go"; }
recorded_release() { sed -n 's/^const Release = "\([^"]*\)"$/\1/p' "$source_go"; }

dry_run=
print_pin=
version=
for arg in "$@"; do
  case "$arg" in
    --dry-run) dry_run=1 ;;
    --print-pin) print_pin=1 ;;
    -*) echo "usage: scripts/go-release-check.sh [--dry-run] <major>.<minor>.<patch>[-<pre-release>] | --print-pin" >&2; exit 2 ;;
    *) version="$arg" ;;
  esac
done

head_tree="$(git rev-parse HEAD:./ts)"
if [ -n "$print_pin" ]; then
  [ -z "$version$dry_run" ] || { echo "go-release-check: --print-pin takes no version and no --dry-run" >&2; exit 2; }
  head_record="$(git show "HEAD:./$source_go" | sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p')"
  if [ "$head_record" != "$head_tree" ]; then
    echo "go-release-check: the runtime's TsTree $head_record is not HEAD's ts/ tree $head_tree; refresh it with scripts/pageruntime.sh --write" >&2
    exit 1
  fi
  pin="$(git show "HEAD:./$source_go" | sed -n 's/^const Commit = "\([0-9a-f]\{40\}\)"$/\1/p')"
  [ "$(printf '%s\n' "$pin" | grep -c .)" = 1 ] \
    || { echo "go-release-check: HEAD's $source_go has no single 'const Commit = \"<40 hex>\"' line" >&2; exit 1; }
  printf '%s\n' "$pin"
  exit 0
fi

if ! printf '%s\n' "$version" | grep -Eqx '(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?'; then
  echo "usage: scripts/go-release-check.sh [--dry-run] <major>.<minor>.<patch>[-<pre-release>] | --print-pin" >&2
  exit 2
fi

head="$(git rev-parse HEAD)"

# The checks read the working tree, so it must be the commit being tagged.
[ -z "$(git status --porcelain -- .)" ] \
  || { echo "go-release-check: commit or discard every change first; the tag gets $head, not the working tree" >&2; exit 1; }

if [ -z "$dry_run" ]; then
  git merge-base --is-ancestor "$head" origin/main \
    || python3 "$(git rev-parse --show-toplevel)/.github/release_plan.py" --repo "$(git rev-parse --show-toplevel)" on-main --commit "$head" \
    || { echo "go-release-check: $head is not on origin/main (fetch it first? a prepared branch uses --dry-run)" >&2; exit 1; }
fi

if [ "$(recorded TsTree)" != "$head_tree" ]; then
  echo "go-release-check: go/pageruntime was built from ts/ tree $(recorded TsTree), not HEAD's $head_tree; run scripts/pageruntime.sh --write" >&2
  # After the release's prep merge the runtime is not rewritten on main: the change to ts/ waits instead (the root RELEASING.md).
  echo "go-release-check: these files of report/viewer/ts differ:" >&2
  git diff --name-only "$(recorded TsTree)" "$head_tree" 2>/dev/null | sed 's/^/  /' >&2 \
    || echo "  (the recorded tree is not in this clone)" >&2
  echo "go-release-check: during a release's viewer hold, take that change out and rebase the pull request that changed report/viewer/ts" >&2
  exit 1
fi
# The runtime states this release, and no other: its recorded Release is the version
# (the release flow built it with CAPSULE_VIEWER_RELEASE=<version>), which the rebuild
# below reproduces byte for byte, so a runtime built as another release, or as none,
# does not pass.
[ "$(recorded_release)" = "$version" ] \
  || { echo "go-release-check: go/pageruntime states release '$(recorded_release)', not $version; run CAPSULE_VIEWER_RELEASE=$version scripts/pageruntime.sh --write" >&2; exit 1; }
scripts/runtime-states-version.sh "$version" go/pageruntime/evidence-graph.iife.js \
  || { echo "go-release-check: go/pageruntime/evidence-graph.iife.js does not state viewerVersion $version" >&2; exit 1; }

# The runtime rebuilds from HEAD's ts/ stating the recorded Commit, byte for byte:
# the same bytes as the npm release's dist/evidence-graph.iife.js built with the pin.
scripts/pageruntime.sh --release
(cd go && go vet ./... && go test ./...)
echo "go-release-check: $head can be tagged go/v$version"
