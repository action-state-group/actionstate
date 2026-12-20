#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/runtime-states-version.sh (the release check's runtime version test).
set -euo pipefail
script="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)/scripts/runtime-states-version.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

check() { # name, runtime text, version, want (0 or 1)
  printf '%s\n' "$2" > "$tmp/runtime.js"
  local got=0
  "$script" "$3" "$tmp/runtime.js" || got=$?
  [ "$got" = "$4" ] || { printf 'runtime-states-version-test: %s: exit %s, want %s\n' "$1" "$got" "$4" >&2; exit 1; }
}
check "an unminified runtime" 'var b = { viewerVersion: "0.33.1", x: 1 };' 0.33.1 0
check "a minified runtime" 'var b={viewerVersion:"0.33.1",x:1};' 0.33.1 0
check "another version" 'var b={viewerVersion:"0.33.2",x:1};' 0.33.1 1
check "a longer version with the same start" 'var b={viewerVersion:"0.33.10",x:1};' 0.33.1 1
check "a dot is not a wildcard" 'var b={viewerVersion:"0x33x1",x:1};' 0.33.1 1
check "no version member" 'var b={verifierVersion:"0.33.1",x:1};' 0.33.1 1
echo "runtime-states-version-test: ok"
