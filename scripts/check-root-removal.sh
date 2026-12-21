#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Fails when a Go file outside the files that stay in the root module still imports the
# root package or a moved package under its old path, or when a moved path still exists
# (scripts/remove-root-module.py, evidencebook#1294).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
root='github\.com/action-state-group/evidencebook'
stays=(':!facade.go' ':!example_guide_test.go' ':!goose_reply_limit_test.go' ':!parity_test.go'
  ':!port_parity_test.go' ':!store_fixtures_test.go' ':!adapter' ':!test/interop/personal-history' ':!testdata/personal-history-basic-v0/producer' ':!cmd/evidencebook' ':!evidenceplan'
  ':!inferencehistory' ':!personalhistorybasic' ':!personalhistoryoutcome' ':!witness'
  ':!internal/detrand' ':!internal/shelfscript' ':!docs/design/module-paths.md' ':!changelog.d')
status=0
rc=0
git grep -n -E "^[[:space:]]*(import[[:space:]]+)?([A-Za-z_.]+[[:space:]]+)?\"($root|$root/(agentact|rowstatus|standardhistory))\"[[:space:]]*$" -- '*.go' "${stays[@]}" || rc=$?
# 0: a match; 1: none; anything else is an error, never "clean".
if [ "$rc" -eq 0 ]; then status=1; elif [ "$rc" -ne 1 ]; then echo "check-root-removal: git grep failed ($rc)" >&2; exit 2; fi
for p in standardhistory agentact rowstatus standard_history_host.go standard_history_test.go test/interop/row-status; do
  if [ -e "$p" ]; then echo "$p still exists: scripts/remove-root-module.py moves it"; status=1; fi
done
if [ "$status" -ne 0 ]; then
  echo "check-root-removal: the root package is still imported; run scripts/remove-root-module.py" >&2
fi
exit "$status"
