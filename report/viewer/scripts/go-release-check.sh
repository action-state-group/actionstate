#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Check that the checked-out commit can carry the viewer's Go release:
#
#   scripts/go-release-check.sh [--dry-run] <version>
#   scripts/go-release-check.sh --print-pin
#   scripts/go-release-check.sh --pin-pr <base>
#
# The release is one company release (docs/design/one-release.md 2.1): the
# release pull request refreshes the page runtime once (scripts/pageruntime.sh
# --write), and its merge commit is the commit that is tagged, so no ts/v<version>
# tag exists to read. The check reads content: it refuses unless the commit is on
# origin/main (--dry-run, a prepared branch, skips that), the record's TsTree is
# HEAD's ts/ tree, the runtime's recorded Release and viewerVersion are <version>, the runtime rebuilds
# byte for byte from HEAD's ts/ stating the recorded Commit
# (scripts/pageruntime.sh --release; the rebuild never uses an ancestor), and the
# Go module's vet and tests pass. See RELEASING.md.
#
# --print-pin prints the recorded page runtime Commit alone on stdout, which the
# npm build sets as CAPSULE_VIEWER_PIN_COMMIT so its dist/evidence-graph.iife.js
# is the Go module's bytes. It exits 1, with a message on stderr, when the
# recorded TsTree is not HEAD's ts/ tree. It builds and checks nothing else.
#
# --pin-pr is for the pull request that moves report/go's and deal/go's pin of
# the viewer (HEAD is it merged with <base>). While a release is prepared and not
# tagged (the pinned runtime states a release with no actionstate/v<release> tag) it exits 1 when HEAD's
# ts/ tree is not the one the pinned commit's runtime was built from, naming the
# commits that changed ts/ and the pull request to rebase ($PIN_PR). It passes,
# saying why, when the pin did not move or the pinned release is tagged.
set -euo pipefail

# The viewer directory: the repository root standalone, report/viewer/ in evidencebook.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
source_go=go/pageruntime/pageruntime.go
recorded() { sed -n "s/^const $1 = \"\\([0-9a-f]\\{40\\}\\)\"\$/\\1/p" "$source_go"; }
recorded_release() { sed -n 's/^const Release = "\([^"]*\)"$/\1/p' "$source_go"; }

dry_run=
print_pin=
pin_base=
version=
while [ $# -gt 0 ]; do
  arg="$1"; shift
  case "$arg" in
    --pin-pr) [ $# -gt 0 ] || { echo "go-release-check: --pin-pr takes the base commit" >&2; exit 2; }; pin_base="$1"; shift ;;
    --dry-run) dry_run=1 ;;
    --print-pin) print_pin=1 ;;
    -*) echo "usage: scripts/go-release-check.sh [--dry-run] <major>.<minor>.<patch>[-<pre-release>] | --print-pin" >&2; exit 2 ;;
    *) version="$arg" ;;
  esac
done

head_tree="$(git rev-parse HEAD:./ts)"
if [ -n "$pin_base" ]; then
  [ -z "$version$dry_run$print_pin" ] || { echo "go-release-check: --pin-pr takes only the base commit" >&2; exit 2; }
  git rev-parse -q --verify "$pin_base^{commit}" >/dev/null || { echo "go-release-check: no such base commit $pin_base" >&2; exit 1; }
  top="$(git rev-parse --show-toplevel)"
  # The viewer version a go.mod requires at a commit; empty when it has none.
  # The viewer version a go.mod requires at a commit, read by go's own parser: empty when the commit has no
  # such file or no such requirement; a go.mod go cannot read stops the check.
  work="$(mktemp -d)"
  trap 'rm -rf "$work"' EXIT
  pin_at() {
    git -C "$top" cat-file -e "$1:$2" 2>/dev/null || return 0
    git -C "$top" show "$1:$2" > "$work/go.mod" && go mod edit -json "$work/go.mod" > "$work/mod.json" \
      || { echo "go-release-check: $2 at $1 cannot be read" >&2; return 1; }
    jq -r '[.Require[]? | select(.Path | endswith("/report/viewer/go")) | .Version][0] // empty' "$work/mod.json"
  }
  moved=
  for mod in report/go/go.mod deal/go/go.mod; do
    new="$(pin_at HEAD "$mod")"
    old="$(pin_at "$pin_base" "$mod")"
    [ "$new" = "$old" ] || moved="$moved $new"
  done
  [ -n "$moved" ] || { echo "go-release-check: the viewer pin did not move"; exit 0; }
  for pinned in $(printf '%s\n' $moved | sort -u); do
    case "$pinned" in
      *-*-????????????) commit="${pinned##*-}" ;;
      *) commit="report/viewer/go/$pinned" ;;
    esac
    record="$(git show "$commit:./$source_go")" \
      || { echo "go-release-check: the pinned commit $commit cannot be read" >&2; exit 1; }
    built="$(printf '%s\n' "$record" | sed -n 's/^const TsTree = "\([0-9a-f]\{40\}\)"$/\1/p')"
    # The release the pinned runtime states, not HEAD's manifest, which a later commit can move back.
    release="$(printf '%s\n' "$record" | sed -n 's/^const Release = "\([^"]*\)"$/\1/p')"
    if [ -z "$release" ] || git rev-parse -q --verify "refs/tags/actionstate/v$release" >/dev/null; then
      echo "go-release-check: the pinned $pinned states release '$release': no release is waiting for this pin"; continue
    fi
    if [ "$built" != "$head_tree" ]; then
      echo "go-release-check: actionstate/v$release is prepared and not tagged, and ts/ here is not what the runtime at the pinned $pinned was built from. Commits that changed ts/ since:" >&2
      git log --format='  %h %s' "$commit..HEAD" -- ts >&2
      echo "go-release-check: refresh the runtime for them in a new release-prep commit (or revert them), then rebase ${PIN_PR:-this pin pull request} on it and pin that commit" >&2
      exit 1
    fi
  done
  echo "go-release-check: no waiting release's ts/ differs from the pinned viewer's"
  exit 0
fi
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
    || { echo "go-release-check: $head is not on origin/main (fetch it first? a prepared branch uses --dry-run)" >&2; exit 1; }
fi

[ "$(recorded TsTree)" = "$head_tree" ] \
  || { echo "go-release-check: go/pageruntime was built from ts/ tree $(recorded TsTree), not HEAD's $head_tree; run scripts/pageruntime.sh --write" >&2; exit 1; }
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
