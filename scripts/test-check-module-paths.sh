#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Tests scripts/check-module-paths.sh on a small throwaway repository (evidencebook#1294):
# the check fails on an old module path, a launcher folder left behind, or the folder as a
# bare word, and passes on the new paths, a released-tag install and the files it excludes.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
git init -q .
git config user.email t@example.invalid
git config user.name t
mkdir -p docs/design release-set scripts plugin/go deal/go
cp "$here/check-module-paths.sh" scripts/
org=github.com/action-state-group
printf 'module %s/actionstate/plugin/go\n' "$org" > plugin/go/go.mod
printf '(cd "$root" && go install %s/evidencebook/capsulectl/cmd/capsulectl-deal@v0.1.4)\n' "$org" > deal/go/old-install.sh
printf 'Run `plugin/go/scripts/test.sh` and keep tag capsulectl/v0.1.16 as is.\n' > README.md
printf 'The old module %s/capsule-engine/go is history here.\n' "$org" > CHANGELOG.md
printf 'old %s/capsule-engine/go stays in the note\n' "$org" > docs/design/module-paths.md
printf '{"go_module": "%s/capsule-engine/go"}\n' "$org" > release-set/release-set.json
git add CHANGELOG.md README.md deal docs plugin release-set scripts

fail() { echo "FAIL: $*" >&2; exit 1; }
check() { scripts/check-module-paths.sh >/dev/null 2>&1; }

check || fail "the check failed on new paths and excluded files"

# an old module path, then a launcher folder reference
for stale in "import \"$org/evidencebook/deal/go\"" "require $org/capsule-engine/go v0.9.1" 'see capsulectl/scripts/test.sh'; do
  printf '%s\n' "$stale" > deal/go/stale.txt
  git add deal/go/stale.txt
  if check; then fail "the check passed with an old path left: $stale"; fi
done
git rm -qf deal/go/stale.txt

# the launcher folder left behind as a bare word (evidencebook#2216); the tool's own name is not one
printf 'Run capsulectl deal or `for c in capsulectl-book`.\nrun: capsulectl plugin list\nTOOL_MODULES=(capsulectl x)\ncheck_pkgs_of capsulectl\ncd capsulectl-book\nps -C capsulectl -o pid=\n' > plugin/go/tool.sh
git add plugin/go/tool.sh
check || fail "the check took the tool's name for the folder"
for stale in 'cctl_all=$(pkgs_of capsulectl)' 'MODULES=(capsulectl:capsulectl deal/go:x)' 'for m in capsulectl deal/go; do :; done' 'M=${CAPSULE_TEST_MODULE:-capsulectl}' \
  'CAPSULE_TEST_MODULE=capsulectl bash t.sh' 'module_dir=capsulectl' '        working-directory: capsulectl' '(cd capsulectl && go build)' 'git ls-files capsulectl deal/go' 'go -C capsulectl vet ./...'; do
  printf '%s\n' "$stale" > plugin/go/stale.sh
  git add plugin/go/stale.sh
  if check; then fail "the check passed a bare folder word: $stale"; fi
done
git rm -qf plugin/go/stale.sh

# a launcher module back at its old folder
mkdir capsulectl
printf 'module x\n' > capsulectl/go.mod
if check; then fail "the check passed with capsulectl/go.mod"; fi

echo "ok: check-module-paths"
