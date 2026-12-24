#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Fails on any company module path or launcher folder reference that
# scripts/rename-module-paths.py renames (evidencebook#1294), listing each file:line.
# Not checked, on purpose: the viewer's sources and the pages built from them (comments that ship in pinned page
# bytes), history files (changelogs, changelog.d, the design note),
# tag prefixes (capsulectl/v*, report/v*), capsule-viewer/go (#1629) and the root
# package github.com/action-state-group/evidencebook (capsule-evidence#537), and an install of a
# released tag (`go install <path>@v0.1.4`), which names the path that tag declared.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
org='github\.com/action-state-group/'
old="${org}(evidencebook/(capsulectl|deal/go|report/go|internal/plugin)|capsule-engine/go|evidencebook-skills/tests/aacverify)"
dir='(?<!skills/)(?<!main/)(?<!capsule-evidence/)(?<!capsule-evidence.s )(?<![A-Za-z0-9_-])(?<!MODFILES/)(?<!stage/)capsulectl/(\*\*|dist/|go\\\.\(mod\|sum\)|go\.mod|go\.sum|scripts|testdata|cmd|internal|docs|examples|RELEASING\.md|README\.md|SKILL\.md|BACKFILL\.md|AGENTS\.md|CHANGELOG-deal\.md)'
# The launcher folder named as a bare word, in the forms CI and the release scripts use. Bare "capsulectl"
# elsewhere is the tool's name, not a folder.
bare='(?<![A-Za-z0-9_])(pkgs_of +|MODULES=\(|CAPSULE_TEST_MODULE(:-|=)|module_dir=|working-directory: +|cd +|git ls-files +|(go|git) +-C +)capsulectl(?=[ :;)}&|]|$)|for [a-z_]+ in capsulectl +deal/go'
excl=(':!changelog.d' ':!release-set' ':!CHANGELOG*.md' ':!**/CHANGELOG*.md' ':!docs/design/module-paths.md'
  ':!judge/tests/test_install_capsulectl_shared_module.py' ':!scripts/release_set_drift.py' ':!scripts/test_release_set_drift.py' ':!.github/test_release_plan.py' ':!report/viewer' ':!examples/tau2-live/sample' ':!examples/tau2-live/range/fixture' ':!examples/tau2-live/README.md' ':!plugin/go/testdata/presentation' ':!scripts/rename-module-paths.py' ':!scripts/check-module-paths.sh' ':!scripts/test-rename-module-paths.sh')
status=0
# git grep exits 0 on a match, 1 on none; any other status is an error, never "clean".
grepcheck() {
  local rc=0 out
  out=$(git grep -n "$@") || rc=$?
  if [ "$rc" -gt 1 ]; then echo "check-module-paths: git grep failed ($rc)" >&2; exit 2; fi
  # An install of a released tag names the path that tag declared (`go install <path>@v0.1.4`): not a leftover.
  out=$(printf '%s\n' "$out" | grep -Ev '(go install [^ ]*|capsulectl-deal)@v[0-9]' || true)
  if [ -n "$out" ]; then printf '%s\n' "$out"; status=1; fi
}
grepcheck -E "$old" -- . "${excl[@]}"
# capsule-cli's skill folder skills/capsulectl and its links to capsule-evidence's capsulectl/ folder are not this launcher's.
grepcheck -P "$dir" -- . "${excl[@]}" ':!capsule-cli/cmd/skillgen' ':!capsule-cli/docs/CHECK-PLUGIN.md' ':!capsule-cli/docs/PR-CAPSULE-PROFILE.md' ':!capsule-cli/skills' ':!capsule-cli/README.md'
grepcheck -P "$bare" -- '*.sh' '*.yml' '*.yaml' "${excl[@]}"
if [ -e capsulectl/go.mod ]; then
  echo "capsulectl/go.mod exists: the launcher module lives in plugin/go"
  status=1
fi
if [ "$status" -ne 0 ]; then
  echo "check-module-paths: old module paths remain; run scripts/rename-module-paths.py" >&2
fi
exit "$status"
