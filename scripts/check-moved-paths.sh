#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Fails when code that moved out of this repository comes back as a second copy. The root module went to
# capsule-evidence (capsule-evidence#537, #2543; docs/design/module-paths.md), and the capsulectl core with it.
# Module paths and launcher folders that were renamed are scripts/check-module-paths.sh's.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
status=0
moved=$(git ls-files -- ':(glob)*.go' go.mod adapter cli cmd/evidencebook cmd/capsule-adapt store evidenceplan \
  internal/detrand internal/shelfscript test/interop/shelf \
  inferencehistory personalhistorybasic personalhistoryoutcome witness)
if [ -n "$moved" ]; then
  printf '%s\n' "$moved" | sed 's/$/: this code moved to capsule-evidence; depend on it there/'
  status=1
fi
exit "$status"
