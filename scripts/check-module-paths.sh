#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Fails on any company module path or launcher folder reference that
# scripts/rename-module-paths.py renames (evidencebook#1294), listing each file:line.
# Not checked, on purpose: history files (changelogs, changelog.d, the design note),
# tag prefixes (capsulectl/v*, report/v*), capsule-viewer/go (#1629) and the root
# package github.com/action-state-group/evidencebook (capsule-evidence#537).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
org='github\.com/action-state-group/'
old="${org}(evidencebook/(capsulectl|deal/go|report/go|internal/plugin|internal/detrand|internal/shelfscript)|capsule-engine/go|evidencebook-skills/tests/aacverify)"
dir='(?<!capsule-evidence/)(?<![A-Za-z0-9_-])capsulectl/(go\.mod|go\.sum|scripts|testdata|cmd|internal|docs|examples|RELEASING\.md|README\.md|SKILL\.md|BACKFILL\.md|AGENTS\.md|CHANGELOG-deal\.md)'
excl=(':!changelog.d' ':!release-set' ':!CHANGELOG*.md' ':!**/CHANGELOG*.md' ':!docs/design/module-paths.md'
  ':!scripts/rename-module-paths.py' ':!scripts/check-module-paths.sh' ':!scripts/test-rename-module-paths.sh')
status=0
if git grep -n -E "$old" -- . "${excl[@]}"; then status=1; fi
if git grep -n -P "$dir" -- . "${excl[@]}"; then status=1; fi
if [ -e capsulectl/go.mod ]; then
  echo "capsulectl/go.mod exists: the launcher module lives in plugin/go"
  status=1
fi
if [ "$status" -ne 0 ]; then
  echo "check-module-paths: old module paths remain; run scripts/rename-module-paths.py" >&2
fi
exit "$status"
