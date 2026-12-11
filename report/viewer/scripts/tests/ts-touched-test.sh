#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/ts-touched.sh on a throwaway repository, and the ts/ run step
# of scripts/ci-local.sh on another, with stand-ins for every tool it calls.
set -euo pipefail
root="$(git rev-parse --show-toplevel)"
script="$root/scripts/ts-touched.sh"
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

# ts-direct: the test files that changed, name a changed file or import one.
mkdir -p "$work/ts/test/helpers"
echo 'import { a } from "../src/a.js";' > "$work/ts/test/imports.test.ts"
printf 'import {\n  a,\n} from "../src/a.js";\n' > "$work/ts/test/imports-long.test.ts"
echo 'const a = await import("../src/a.js");' > "$work/ts/test/imports-later.test.ts"
echo 'export * from "../../src/a.js";' > "$work/ts/test/helpers/uses-a.ts"
echo 'import "./helpers/uses-a.js";' > "$work/ts/test/indirect.test.ts"
echo '// as "../src/a.js" does' > "$work/ts/test/comment.test.ts"
suite ts-direct "a source's direct importers, not theirs" ts/src/a.ts \
  $'test/imports-later.test.ts\ntest/imports-long.test.ts\ntest/imports.test.ts'
suite ts-direct "a helper's direct importers" ts/test/helpers/uses-a.ts "test/indirect.test.ts"
suite ts-direct "a changed test" ts/test/indirect.test.ts "test/indirect.test.ts"
suite ts-direct "a deleted test" ts/test/gone.test.ts ""
suite ts-direct "a fixture's reader" ts/test/testdata/specs.json "test/chart.test.ts"
suite ts-direct "a file outside ts/ by name" go/receipt/receipt.css "test/css.test.ts"
suite ts-direct "never ALL" ts/package-lock.json ""

# scripts/ci-local.sh itself: which files it hands vitest.
repo="$tmp/a local run"
bin="$tmp/bin"
mkdir -p "$repo/scripts" "$repo/ts/src" "$repo/ts/test" "$repo/go/pageruntime" "$repo/go/emitter" "$repo/.venv/bin" "$bin"
cp "$root/scripts/ci-local.sh" "$root/scripts/ts-touched.sh" "$repo/scripts/"
printf '#!/bin/sh\n' > "$repo/scripts/pageruntime.sh"
printf '#!/bin/sh\n' > "$repo/scripts/downstream-wording-check.sh"
for tool in pip ruff pytest; do printf '#!/bin/sh\n' > "$repo/.venv/bin/$tool"; done
for tool in npm python3 go gofmt; do printf '#!/bin/sh\n' > "$bin/$tool"; done
# npx: the listing writes $FAKE_RELATED, a vitest run records its arguments,
# one a line, and its worker count, and everything else passes.
cat > "$bin/npx" <<'EOF'
#!/bin/bash
while [ $# -gt 0 ] && [ "$1" != -- ]; do shift; done
shift
case "$1 $2" in
  "node --input-type=module")
    cat > /dev/null
    [ -z "${FAKE_LIST_EXIT:-}" ] || exit "$FAKE_LIST_EXIT"
    cp "$FAKE_RELATED" "$4" ;;
  "npx vitest")
    shift 2
    printf '%s\n' "$@" > "$FAKE_LOG"
    echo "${VITEST_MAX_WORKERS:-}" > "$FAKE_LOG.workers"
    exit "${FAKE_EXIT:-0}" ;;
esac
EOF
chmod +x "$repo"/scripts/*.sh "$repo"/.venv/bin/* "$bin"/*
: > "$repo/go/pageruntime/evidence-graph.iife.js"
: > "$repo/go/pageruntime/evidence-graph.iife.js.sha256"
: > "$repo/go/pageruntime/pageruntime.go"
: > "$repo/go/emitter/runtime-style-hashes.txt"
echo 'export const a = 1;' > "$repo/ts/src/a.ts"
echo 'import "../src/a.js";' > "$repo/ts/test/direct.test.ts"
echo 'import "../src/other.js";' > "$repo/ts/test/changed.test.ts"
printf '.venv\n' > "$repo/.gitignore"
git -C "$repo" init -q -b main
git -C "$repo" add -A
git -C "$repo" -c user.name=t -c user.email=t@example.test commit -qm base
git -C "$repo" remote add origin "$repo"
echo 'export const a = 2;' > "$repo/ts/src/a.ts"
echo '// changed' >> "$repo/ts/test/changed.test.ts"

related() { # count: the two direct files, then others up to the count
  { printf 'test/changed.test.ts\ntest/direct.test.ts\n'
    for ((i = 3; i <= $1; i++)); do echo "test/indirect-$i.test.ts"; done; } > "$tmp/related"
}
local_run() { # extra environment assignments; sets status, output and args
  rm -f "$tmp/vitest" "$tmp/vitest.workers"
  status=0
  output="$(cd "$repo" && env -u VITEST_MAX_WORKERS ASG_GATE_CPUS=7 PATH="$bin:$PATH" \
    AAC_CHROMIUM_PATH="$bin/npx" FAKE_RELATED="$tmp/related" FAKE_LOG="$tmp/vitest" "$@" \
    scripts/ci-local.sh 2>&1)" || status=$?
  args="$(cat "$tmp/vitest" 2>/dev/null || true)"
  workers="$(cat "$tmp/vitest.workers" 2>/dev/null || true)"
}
fail() { printf 'ts-touched-test: ci-local %s\n%s\n--- vitest got:\n%s\n' "$1" "$output" "$args" >&2; exit 1; }
today=$'related\n--run\n--passWithNoTests\nsrc/a.ts\ntest/changed.test.ts'
left="CI's ts job (.github/workflows/ci.yml)"

related 100
local_run
[ "$status" = 0 ] || fail "a small change: exit $status"
[ "$args" = "$today" ] || fail "a small change: not today's vitest related"
[ "$workers" = 6 ] || fail "a small change: $workers workers, want 6"
case "$output" in *"did not run here"*) fail "a small change: says files were left" ;; esac

related 101
local_run
[ "$status" = 0 ] || fail "a wide change: exit $status"
[ "$args" = $'run\ntest/changed.test.ts\ntest/direct.test.ts' ] \
  || fail "a wide change: not the changed and importing files"
[ "$workers" = 5 ] || fail "a wide change: $workers workers, want 5"
case "$output" in *"leaving 99 to $left"*"ci-local: 99 ts/ test files"*"$left runs them"*) ;; *) fail "a wide change: the count left to CI" ;; esac

local_run FAKE_EXIT=3
[ "$status" = 3 ] || fail "a failing wide run: exit $status, want 3"
case "$output" in *"check passed"*) fail "a failing wide run: says passed" ;; esac

local_run FAKE_LIST_EXIT=4
[ "$status" != 0 ] && [ -z "$args" ] || fail "a failing listing: exit $status, or vitest ran"
case "$output" in *"check passed"*) fail "a failing listing: says passed" ;; esac

# A related file whose path contains a named one runs too, so it is not left.
{ cat "$tmp/related"; echo test/direct.test.ts-more.test.ts; } > "$tmp/related.more"
mv "$tmp/related.more" "$tmp/related"
local_run
case "$output" in *"giving vitest the 2 "*"leaving 99 to "*) ;; *) fail "a path that contains a named one is counted as left" ;; esac

# A direct file vitest does not relate runs too, and is not subtracted.
{ echo test/direct.test.ts; for ((i = 2; i <= 101; i++)); do echo "test/indirect-$i.test.ts"; done; } > "$tmp/related"
local_run
case "$output" in *"giving vitest the 2 "*"leaving 100 to "*) ;; *) fail "the count left, from the two sets" ;; esac

# No file to name: vitest with no filter would run them all.
git -C "$repo" checkout -q ts/test/changed.test.ts
rm "$repo/ts/test/direct.test.ts"
git -C "$repo" -c user.name=t -c user.email=t@example.test commit -qm "no importer" ts/test/direct.test.ts
related 101
local_run
[ "$status" = 0 ] && [ -z "$args" ] || fail "no direct file: vitest still ran (exit $status)"
case "$output" in *"giving vitest the 0 "*"leaving 101 to "*) ;; *) fail "no direct file: the count" ;; esac
case "$output" in *"beside the ts/ tests"*) fail "no direct file: the other suites got a part of the share" ;; esac

echo '{}' > "$repo/ts/package-lock.json"
local_run
[ "$status" = 0 ] && [ "$args" = run ] || fail "ALL: not a bare vitest run (exit $status)"
echo "ts-touched-test: passed"
