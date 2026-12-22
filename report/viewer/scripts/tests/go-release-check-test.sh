#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/go-release-check.sh against a standalone copy of the committed
# viewer tree (run where scripts/pageruntime.sh passes; uncommitted changes are not
# tested): --print-pin prints the recorded Commit and fails when TsTree is not
# HEAD's ts/ tree; the check reads no ts/v<version> tag (none exists in the
# fixture), skips its origin/main check only with --dry-run, refuses a version the
# runtime does not state, refuses a runtime whose recorded Release is not the
# version, and refuses a stale runtime paired with an edited TsTree and Release,
# which a rebuild of HEAD's ts/ does not reproduce.
set -euo pipefail

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
unset CAPSULE_VIEWER_PIN_COMMIT

viewer="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "go-release-check-test: $*" >&2; exit 1; }

prefix="$(git -C "$viewer" rev-parse --show-prefix)"
repo="$work/viewer"
mkdir "$repo"
git -C "$(git -C "$viewer" rev-parse --show-toplevel)" archive --format=tar "HEAD:${prefix%/}" | tar -x -C "$repo"
git -C "$repo" init --quiet --initial-branch=main
git -C "$repo" add .
git -C "$repo" commit --quiet --no-gpg-sign -m "the viewer's committed tree"
record() { sed -n "s/^const $1 = \"\\([0-9a-f]\\{40\\}\\)\"\$/\\1/p" "$repo/go/pageruntime/pageruntime.go"; }
version="$(sed -n 's/.*"version": "\([^"]*\)".*/\1/p' "$repo/ts/package.json" | head -1)"
check() { (cd "$repo" && scripts/go-release-check.sh "$@"); }

# A record that is not HEAD's ts/ tree (main between two releases): --print-pin refuses.
if [ "$(git -C "$repo" rev-parse HEAD:./ts)" = "$(record TsTree)" ]; then
  out="$(check --print-pin)" || fail "--print-pin failed on a fresh record"
  [ "$out" = "$(record Commit)" ] || fail "--print-pin printed '$out', not the recorded Commit"
else
  if check --print-pin >"$work/out" 2>"$work/err"; then fail "--print-pin passed with a stale record"; fi
  [ ! -s "$work/out" ] || fail "--print-pin printed on stdout while failing"
  grep -q "is not HEAD's ts/ tree" "$work/err" || { cat "$work/err" >&2; fail "--print-pin failed for another reason"; }
fi
if check --print-pin --dry-run >/dev/null 2>&1; then fail "--print-pin took --dry-run"; fi

# Not on origin/main, and no origin at all: refused without --dry-run; --dry-run goes on.
if check "$version" >"$work/out" 2>"$work/err"; then fail "the check passed with no origin/main"; fi
grep -q "not on origin/main" "$work/err" || { cat "$work/err" >&2; fail "the check failed for another reason without --dry-run"; }
if check --dry-run 9.9.9 >"$work/out" 2>"$work/err"; then fail "the check passed a version the runtime does not state"; fi
if grep -q "not on origin/main" "$work/err"; then fail "--dry-run still checked origin/main"; fi

# A stale runtime paired with an edited TsTree: HEAD's ts/ changed, the runtime did not.
echo "// changed" >> "$repo/ts/src/browser.ts"
git -C "$repo" commit --quiet --no-gpg-sign -am "change ts"
tree="$(git -C "$repo" rev-parse HEAD:./ts)"
# Before the Release line says this version, the check refuses a runtime that states no release.
sed -i.bak "s/^const TsTree = \"[0-9a-f]*\"\$/const TsTree = \"$tree\"/" "$repo/go/pageruntime/pageruntime.go"
rm -f "$repo/go/pageruntime/pageruntime.go.bak"
git -C "$repo" commit --quiet --no-gpg-sign -am "edit TsTree only"
if check --dry-run "$version" >"$work/out" 2>"$work/err"; then fail "the check passed a runtime that states no release"; fi
grep -q "states release '', not $version" "$work/err" || { cat "$work/err" >&2; fail "the check failed for another reason on a runtime with no release"; }
sed -i.bak "s/^const Release = \"[^\"]*\"\$/const Release = \"$version\"/" "$repo/go/pageruntime/pageruntime.go"
rm -f "$repo/go/pageruntime/pageruntime.go.bak"
git -C "$repo" commit --quiet --no-gpg-sign -am "edit TsTree and Release only"
[ "$(check --print-pin)" = "$(record Commit)" ] || fail "--print-pin did not print the recorded Commit after the TsTree edit"
if check --dry-run "$version" >"$work/out" 2>"$work/err"; then fail "the check passed a stale runtime paired with an edited TsTree"; fi
grep -q "is not the runtime built at" "$work/err" || { cat "$work/err" >&2; fail "the check failed for another reason on the edited TsTree"; }
echo "go-release-check-test: ok"
