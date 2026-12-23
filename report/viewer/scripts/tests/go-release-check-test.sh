#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/go-release-check.sh against a standalone copy of the committed
# viewer tree with its own origin (run where scripts/pageruntime.sh passes;
# uncommitted changes are not tested). Held here:
#   --print-pin prints the recorded Commit from HEAD and fails when TsTree is not
#     HEAD's ts/ tree;
#   the check reads no ts/v<version> tag (none exists in the fixture), refuses a
#     commit that is not on origin/main unless --dry-run, a version the runtime
#     does not state, and a runtime whose recorded Release is not the version;
#   a runtime written by the release flow (CAPSULE_VIEWER_RELEASE=<version>
#     scripts/pageruntime.sh --write) passes, with and without --dry-run;
#   a stale runtime paired with a hand-edited TsTree fails, because the rebuild of
#     HEAD's ts/ does not reproduce it.
# The module's own vet and tests are the Go module's job: `go` is a stub here.
set -euo pipefail

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
unset CAPSULE_VIEWER_PIN_COMMIT CAPSULE_VIEWER_RELEASE

viewer="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail() { echo "go-release-check-test: $*" >&2; exit 1; }

mkdir "$work/bin"
printf '#!/bin/sh\nexit 0\n' > "$work/bin/go"
chmod +x "$work/bin/go"
export PATH="$work/bin:$PATH"

prefix="$(git -C "$viewer" rev-parse --show-prefix)"
repo="$work/viewer"
mkdir "$repo"
git -C "$(git -C "$viewer" rev-parse --show-toplevel)" archive --format=tar "HEAD:${prefix%/}" | tar -x -C "$repo"
git -C "$repo" init --quiet --initial-branch=main
git -C "$repo" add .
git -C "$repo" commit --quiet --no-gpg-sign -m "the viewer's committed tree"
git clone --quiet --bare --no-local "$repo" "$work/origin.git"
git -C "$repo" remote add origin "$work/origin.git"
git -C "$repo" fetch --quiet origin
git -C "$repo" branch --set-upstream-to=origin/main main >/dev/null
record() { sed -n "s/^const $1 = \"\\([^\"]*\\)\"\$/\\1/p" "$repo/go/pageruntime/pageruntime.go"; }
version="$(sed -n 's/.*"version": "\([^"]*\)".*/\1/p' "$repo/ts/package.json" | head -1)"
check() { (cd "$repo" && scripts/go-release-check.sh "$@"); }
commit_all() { git -C "$repo" commit --quiet --no-gpg-sign -am "$1"; }

# --print-pin: HEAD's record, only when it is for HEAD's ts/ (the committed tree may be either).
if [ "$(git -C "$repo" rev-parse HEAD:./ts)" = "$(record TsTree)" ]; then
  [ "$(check --print-pin)" = "$(record Commit)" ] || fail "--print-pin did not print the recorded Commit"
else
  if check --print-pin >"$work/out" 2>"$work/err"; then fail "--print-pin passed with a stale record"; fi
  [ ! -s "$work/out" ] || fail "--print-pin printed on stdout while failing"
  grep -q "is not HEAD's ts/ tree" "$work/err" || { cat "$work/err" >&2; fail "--print-pin failed for another reason"; }
fi
if check --print-pin --dry-run >/dev/null 2>&1; then fail "--print-pin took --dry-run"; fi
if check --dry-run 9.9.9 >"$work/out" 2>"$work/err"; then fail "the check passed with a stale record"; fi

# Stale, then refreshed by the release flow: nothing says a release until it writes one.
sed -i.bak 's/^const Release = "[^"]*"$/const Release = ""/' "$repo/go/pageruntime/pageruntime.go"; rm -f "$repo/go/pageruntime/pageruntime.go.bak"
commit_all "an unreleased record" || true
(cd "$repo" && CAPSULE_VIEWER_RELEASE="$version" scripts/pageruntime.sh --write) >"$work/out" 2>&1 || { cat "$work/out" >&2; fail "--write by the release flow failed"; }
[ "$(record Release)" = "$version" ] || fail "--write did not record Release $version"
commit_all "the release flow's refresh"
pin="$(check --print-pin)"
[ "$pin" = "$(record Commit)" ] || fail "--print-pin did not print the refreshed Commit"

# Not on origin/main, yet: refused without --dry-run; the prepared branch passes with it.
if check "$version" >"$work/out" 2>"$work/err"; then fail "the check passed a commit that is not on origin/main"; fi
grep -q "not on origin/main" "$work/err" || { cat "$work/err" >&2; fail "the check failed for another reason off main"; }
check --dry-run "$version" >"$work/out" 2>&1 || { cat "$work/out" >&2; fail "--dry-run failed on a release written by the release flow"; }
git -C "$repo" push --quiet origin main
check "$version" >"$work/out" 2>&1 || { cat "$work/out" >&2; fail "the check failed on a release commit on origin/main"; }
# A version the runtime does not state, and a record that states another release.
if check --dry-run 9.9.9 >"$work/out" 2>"$work/err"; then fail "the check passed a version the runtime does not state"; fi
sed -i.bak 's/^const Release = "[^"]*"$/const Release = ""/' "$repo/go/pageruntime/pageruntime.go"; rm -f "$repo/go/pageruntime/pageruntime.go.bak"
commit_all "a record that states no release"
if check --dry-run "$version" >"$work/out" 2>"$work/err"; then fail "the check passed a runtime that states no release"; fi
grep -q "states release '', not $version" "$work/err" || { cat "$work/err" >&2; fail "the check failed for another reason on a runtime with no release"; }
git -C "$repo" revert --no-edit --no-gpg-sign HEAD >/dev/null

# A stale runtime paired with a hand-edited TsTree: ts/ changed in code the build keeps.
echo 'export const goReleaseCheckTest = 1;' >> "$repo/ts/src/browser.ts"
commit_all "change ts"
sed -i.bak "s/^const TsTree = \"[0-9a-f]*\"\$/const TsTree = \"$(git -C "$repo" rev-parse HEAD:./ts)\"/" "$repo/go/pageruntime/pageruntime.go"; rm -f "$repo/go/pageruntime/pageruntime.go.bak"
commit_all "edit TsTree only"
if check --dry-run "$version" >"$work/out" 2>"$work/err"; then fail "the check passed a stale runtime paired with an edited TsTree"; fi
grep -q "is not the runtime built at" "$work/err" || { cat "$work/err" >&2; fail "the check failed for another reason on the edited TsTree"; }
# A ts/ changed after the runtime was built: the refusal names the file and the pull request to rebase.
git -C "$repo" revert --no-edit --no-gpg-sign HEAD >/dev/null
echo 'export const afterThePrep = 1;' >> "$repo/ts/src/browser.ts"
commit_all "a viewer change after the prep merge"
if check --dry-run "$version" >"$work/out" 2>"$work/err"; then fail "the check passed a ts/ changed since the runtime was built"; fi
grep -qx '  src/browser.ts' "$work/err" && grep -q "rebase the pull request that changed report/viewer/ts" "$work/err" \
  || { cat "$work/err" >&2; fail "the refusal did not name what differs and what to rebase"; }
echo "go-release-check-test: ok"
