#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/ts-touched.sh on a throwaway repository.
set -euo pipefail
script="$(git rev-parse --show-toplevel)/scripts/ts-touched.sh"
# A space in the path, as a worktree may have.
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
work="$tmp/a work tree"
mkdir "$work"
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

# The root js, python and go suites.
mkdir -p "$work/js-tests" "$work/tests" "$work/src/capsule_viewer" "$work/go/pageruntime" "$work/go/page" "$work/go/other"
echo 'readFileSync("../go/receipt/receipt.css")' > "$work/js-tests/slot.test.js"
echo 'open("go/receipt/receipt.css")' > "$work/tests/test_css.py"
printf 'module example.test/m\n\ngo 1.22\n' > "$work/go/go.mod"
echo 'package pageruntime' > "$work/go/pageruntime/p.go"
printf 'package page\n' > "$work/go/page/page.go"
printf 'package page\n\nimport _ "example.test/m/pageruntime"\n' > "$work/go/page/page_test.go"
printf 'package other\n\nconst css = "receipt.css"\n' > "$work/go/other/other.go"

suite() { # suite, name, changed paths, expected output
  local got
  # shellcheck disable=SC2086 # $3 is a list of paths
  got="$(cd "$work" && printf '%s\n' $3 | "$script" "$1")"
  [ "$got" = "$4" ] || { printf 'ts-touched-test: %s %s: got [%s], want [%s]\n' "$1" "$2" "$got" "$4" >&2; exit 1; }
}
suite js "a style names the root test that reads it" go/receipt/receipt.css "js-tests/slot.test.js"
suite js "a receipt module is read by a built name" go/receipt/receipt_deal.js ALL
suite js "a python source renders the pages" src/capsule_viewer/page.py ALL
suite js "an unread file selects nothing" scripts/other.sh ""
suite py "a style names its test" go/receipt/receipt.css "tests/test_css.py"
suite py "a changed test" tests/test_css.py "tests/test_css.py"
suite py "a source change runs everything" src/capsule_viewer/base_viewer.py ALL
suite py "a helper change runs everything" tests/helpers.py ALL
suite py "an unread file selects nothing" ts/src/a.ts ""
suite go "a ts source reaches the page runtime and its importers" ts/src/a.ts $'./page\n./pageruntime'
suite go "a named file selects its package" go/receipt/receipt.css "./other"
suite go "a package file selects its package" go/other/other.go "./other"
suite go "two packages at once" "go/other/other.go go/page/page.go" $'./other\n./page'
suite js "the root lock file" package-lock.json ALL
suite js "the agent-action-capsule version" ts/package.json ALL
suite go "the runtime's build script" ts/scripts/build-iife.mjs $'./page\n./pageruntime'
echo 'open("history-card.md")' > "$work/tests/test_doc.py"
suite py "a document a test reads" docs/design/history-card.md "tests/test_doc.py"
suite py "the release helper" .github/release.py ".github/test_release.py"
suite go "the package check builds no runtime" ts/scripts/check-package.mjs ""
suite go "a module file change runs everything" go/go.mod ALL
suite go "an unread file selects nothing" scripts/other.sh ""
echo "ts-touched-test: passed"
