#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/ts-touched.sh on a throwaway repository.
set -euo pipefail
script="$(git rev-parse --show-toplevel)/scripts/ts-touched.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
git -C "$work" init -q
mkdir -p "$work/ts/src" "$work/ts/test/testdata" "$work/ts/scripts" "$work/go/receipt"
echo 'export const a = 1;' > "$work/ts/src/a.ts"
echo '{}' > "$work/ts/test/testdata/specs.json"
echo 'readFileSync("testdata/specs.json")' > "$work/ts/test/chart.test.ts"
echo 'readFileSync("../go/receipt/receipt.css")' > "$work/ts/test/css.test.ts"
: > "$work/go/receipt/receipt.css"

check() { # name, changed paths, expected output
  local got
  # shellcheck disable=SC2086 # $2 is a list of paths
  got="$(cd "$work" && printf '%s\n' $2 | "$script")"
  [ "$got" = "$3" ] || { printf 'ts-touched-test: %s: got [%s], want [%s]\n' "$1" "$got" "$3" >&2; exit 1; }
}
echo '// built to dist/evidence-graph.iife.js' > "$work/ts/src/browser.ts"
echo 'readFileSync(new URL("./shell.html", import.meta.url))' > "$work/ts/src/emitter.ts"
: > "$work/ts/src/shell.html"
check "a source that reads a template" ts/src/shell.html $'src/emitter.ts\nsrc/shell.html'
check "a source comment naming a file is not a reader" go/pageruntime/evidence-graph.iife.js ""
check "a changed module" ts/src/a.ts "src/a.ts"
check "a fixture names its reader" ts/test/testdata/specs.json $'test/chart.test.ts\ntest/testdata/specs.json'
check "a file outside ts/ names its reader" go/receipt/receipt.css "test/css.test.ts"
check "a deleted ts file is not passed on" ts/src/gone.ts ""
echo 'readFileSync("README.md")' > "$work/ts/test/readme.test.ts"
check "prose outside ts/ selects nothing" "README.md docs/x.md" ""
check "a vectors README names its reader" vectors/README.md "test/readme.test.ts"
check "an unread file selects nothing" scripts/other.sh ""
check "a dependency change runs everything" "ts/src/a.ts ts/package-lock.json" ALL
check "no change" "" ""
echo "ts-touched-test: passed"
