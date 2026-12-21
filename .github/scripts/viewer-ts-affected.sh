#!/usr/bin/env bash
# Which of the viewer's TypeScript tests (report/viewer/ts) a pull request runs
# (evidencebook#2505). Changed paths come on stdin, repository-root relative, as
# `git diff --name-only` prints them.
#
#   viewer-ts-affected.sh classify < changed   prints `related` or `full`, from the paths alone
#   viewer-ts-affected.sh plan OUT < changed   run in report/viewer/ts after `npm ci`: prints
#                                              mode=, shards= and tests= lines, and writes the
#                                              test files to run, one per line, to OUT
#
# `related` needs every changed path to be a TypeScript source in ts/src or a
# top-level ts/test/*.test.ts that still exists. Any other path (config, package
# files, fixtures, goldens, helpers, wording JSON, the python and Go files the
# tests read, this workflow, a path nobody mapped) is `full`, the whole suite on
# the five shards. A selection is the union of
#   - the tests vitest relates to the changed sources (its module graph),
#   - the tests that name a changed source file (report/viewer/scripts/ts-touched.sh),
#   - the changed test files,
#   - the tests that bundle ts/src with esbuild or scan it, directly or through a
#     helper, which no module graph shows.
# A changed source that no test reaches gives `full`, never a skip. Push to main
# and the nightly run everything; this decides only a pull request. A selection runs on
# ceil(selected/total*5) shards, at least three.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)
viewer=report/viewer
shards_full=5
# Shards 1 to 3 also run the format, typecheck, build, package and golden-regeneration
# steps (viewer.yml), so a reduced run keeps three.
shards_min=3

changed=$(mktemp)
trap 'rm -f "$changed"' EXIT
cat > "$changed"

# Whether $1, a repository-root path, is one a selection can stand for.
selectable() {
  case "$1" in
    "$viewer"/ts/src/*.ts) [[ -f "$root/$1" ]] ;;
    "$viewer"/ts/test/*/*) return 1 ;;
    "$viewer"/ts/test/*.test.ts) [[ -f "$root/$1" ]] ;;
    *) return 1 ;;
  esac
}

classify() {
  local p any=false
  while IFS= read -r p; do
    [[ -n "$p" ]] || continue
    # Paths outside the viewer, other than this workflow's own, never reach it.
    case "$p" in
      "$viewer"/*) ;;
      *) [[ "$p" != .github/workflows/viewer.yml && "$p" != .github/scripts/paths-changed.sh && "$p" != .github/scripts/viewer-ts-affected.sh ]] && continue ;;
    esac
    any=true
    selectable "$p" || { echo full; return; }
  done < "$changed"
  if [[ "$any" == true ]]; then echo related; else echo full; fi
}

# The tests that bundle ts/src or read its directory: named files under ts/test
# whose text says so, and every test that imports one of those helpers.
always_include() {
  cd "$root/$viewer/ts"
  local helpers h
  helpers=$(grep -lE 'esbuild|readdirSync\([^)]*src' test/helpers/*.ts 2>/dev/null || true)
  {
    grep -lE 'esbuild|readdirSync\([^)]*src' test/*.test.ts || true
    for h in $helpers; do
      h=$(basename "$h" .ts)
      grep -lE "helpers/$h(\\.js)?\"" test/*.test.ts || true
    done
  } | sort -u
}

# The files vitest relates to the changed sources, from its module graph,
# without running any (the listing report/viewer/scripts/ci-local.sh uses).
# VIEWER_TS_RELATED_LIST names a file to read instead, for this script's tests.
related_list() {
  if [[ -n "${VIEWER_TS_RELATED_LIST:-}" ]]; then cat "$VIEWER_TS_RELATED_LIST"; return; fi
  node --input-type=module - "$@" <<'JS'
import { createRequire } from "node:module";
import { relative, resolve } from "node:path";
import { pathToFileURL } from "node:url";
const changed = process.argv.slice(2);
const require = createRequire(resolve("package.json"));
const { createVitest } = await import(pathToFileURL(require.resolve("vitest/node")));
const vitest = await createVitest("test", {
  watch: false,
  related: changed.map((file) => resolve(file)),
});
try {
  const specs = await vitest.getRelevantTestSpecifications();
  for (const s of specs) console.log(relative(process.cwd(), s.moduleId));
} finally {
  await vitest.close();
}
JS
}

plan() {
  local out=${1:?usage: viewer-ts-affected.sh plan OUT}
  local mode
  mode=$(classify)
  if [[ "$mode" != related ]]; then
    : > "$out"
    echo "mode=full"; echo "shards=$shards_full"; echo "tests="
    return
  fi
  local srcs=() tests=() p
  while IFS= read -r p; do
    case "$p" in
      "$viewer"/ts/src/*) srcs+=("${p#"$viewer"/ts/}") ;;
      "$viewer"/ts/test/*.test.ts) tests+=("${p#"$viewer"/ts/}") ;;
    esac
  done < "$changed"

  local sel
  sel=$(mktemp)
  {
    printf '%s\n' ${tests[@]+"${tests[@]}"}
    if ((${#srcs[@]})); then
      # Tests that name a changed source file, and the tests vitest relates to it.
      (cd "$root/$viewer" && bash scripts/ts-touched.sh ts-direct < "$changed")
      (cd "$root/$viewer/ts" && related_list "${srcs[@]}") | grep '^test/.*\.test\.ts$' || true
      always_include
    fi
  } | sed '/^$/d' | sort -u > "$sel"

  # A source nothing reaches is not skipped: no test names it and the module
  # graph relates none to it.
  local reached
  for p in ${srcs[@]+"${srcs[@]}"}; do
    reached=$(cd "$root/$viewer" && bash scripts/ts-touched.sh ts-direct <<< "$viewer/ts/$p" | wc -l)
    if ((reached == 0)); then
      reached=$(cd "$root/$viewer/ts" && related_list "$p" | grep -c '^test/.*\.test\.ts$' || true)
    fi
    if ((reached == 0)); then
      rm -f "$sel"; : > "$out"
      echo "mode=full"; echo "shards=$shards_full"; echo "tests="
      return
    fi
  done

  local total selected n
  total=$(cd "$root/$viewer/ts" && find test -maxdepth 1 -name '*.test.ts' | wc -l | tr -d ' ')
  selected=$(wc -l < "$sel" | tr -d ' ')
  if ((selected == 0)); then
    rm -f "$sel"; : > "$out"
    echo "mode=full"; echo "shards=$shards_full"; echo "tests="
    return
  fi
  n=$(( (selected * shards_full + total - 1) / total ))
  ((n < shards_min)) && n=$shards_min
  ((n > shards_full)) && n=$shards_full
  cp "$sel" "$out"; rm -f "$sel"
  echo "mode=related"; echo "shards=$n"; echo "tests=$(tr '\n' ' ' < "$out" | sed 's/ $//')"
  echo "selected $selected of $total test files" >&2
}

case "${1:-}" in
  classify) classify ;;
  plan) shift; plan "$@" ;;
  *) echo "usage: viewer-ts-affected.sh classify|plan OUT < changed-paths" >&2; exit 2 ;;
esac
