#!/usr/bin/env bash
# Which tests a change touches, for scripts/ci-local.sh. Reads changed paths
# (from the repository root) on stdin and prints either ALL, or what to run:
#
#   scripts/ts-touched.sh [ts]  files (from ts/) to hand to `vitest related`
#   scripts/ts-touched.sh ts-direct
#                               ts/ test files (from ts/) that changed, name a
#                               changed file or import one directly, which
#                               ci-local.sh runs alone when `related` reaches
#                               too many files; never ALL
#   scripts/ts-touched.sh js    files (from the root) to hand to `vitest related`
#   scripts/ts-touched.sh py    test files to hand to pytest
#   scripts/ts-touched.sh go    package directories (from go/) to hand to go test
#
# When a source under ts/src/ changed (a pack, a page text), ts and ts-direct
# also take every golden test (one with an UPDATE_GOLDENS-like switch, as
# scripts/regen-goldens.sh finds them): it draws whole pages and can name none
# of them (actionstate#4505). TS_TOUCHED_NO_GOLDENS=1 leaves them out, for
# CI's count of the tests that reach a source.
#
# A suite takes each of its changed files, and every file of the suite that
# names a changed file outside a comment, wherever the changed file lives, since
# many tests read fixtures, pages and styles from disk, which no module graph
# sees. A README.md outside ts/, vectors/ and testdata selects nothing. A file
# reached only by a computed name can be missed here; ci.yml runs every suite on
# every pull request.
#
# A change to ts/package.json or ts/package-lock.json that is only the package's
# own version, as a release makes, selects the files that name them and not ALL
# (actionstate#3333). The base is ASG_CHECK_BASE, else the merge base with
# origin/main, as in ci-local.sh; with neither, the change selects ALL.
set -euo pipefail
# Paths on stdin are relative to the git root. The viewer is the repository root
# in a standalone clone and report/viewer/ in evidencebook, so work from the
# nearest directory above the caller's that holds ts/ and go/ and read the
# paths under its prefix from the git root.
root="$PWD"
while ! { [ -d "$root/ts" ] && [ -d "$root/go" ]; } && [ "$root" != / ]; do root="$(dirname "$root")"; done
cd "$(cd "$root" && pwd -P)"
prefix="$(git rev-parse --show-prefix)"

suite="${1:-ts}"
case "$suite" in
  ts | ts-direct | js | py | go) ;;
  *) echo "usage: scripts/ts-touched.sh [ts|ts-direct|js|py|go] < changed-paths" >&2; exit 2 ;;
esac

all() { echo ALL; exit 0; }

# Whether $1, a package.json or lock file under the viewer, differs from the
# base only in the package's own version.
version_only() {
  local base
  [ -f "$1" ] || return 1
  base="${ASG_CHECK_BASE:-$(git merge-base HEAD origin/main 2>/dev/null)}" || return 1
  git show "$base:$prefix$1" 2>/dev/null | node -e '
    const fs = require("fs");
    const rest = (text) => {
      const o = JSON.parse(text);
      delete o.version;
      delete o.packages?.[""]?.version;
      return JSON.stringify(o);
    };
    process.exit(rest(fs.readFileSync(0, "utf8")) === rest(fs.readFileSync(process.argv[1], "utf8")) ? 0 : 1);
  ' "$1" 2>/dev/null
}

# The suite's files that name $1 outside a comment.
naming() {
  local dirs=() include=() d
  case "$suite" in
    ts) dirs=(ts/src ts/scripts ts/test); include=(--include='*.ts' --include='*.mjs') ;;
    ts-direct) dirs=(ts/test); include=(--include='*.ts') ;;
    js) dirs=(js-tests); include=(--include='*.js') ;;
    py) dirs=(tests); include=(--include='*.py') ;;
    go) dirs=(go); include=(--include='*.go') ;;
  esac
  local present=()
  for d in "${dirs[@]}"; do [ ! -d "$d" ] || present+=("$d"); done
  [ ${#present[@]} -gt 0 ] || return 0
  grep -rHF "${include[@]}" -- "$1" "${present[@]}" \
    | grep -vE '^[^:]*:[[:space:]]*(//|/?\*|#)' | cut -d: -f1 || true
}

out=""
add() { [ -z "$1" ] || out+="$1"$'\n'; }

while IFS= read -r path; do
  [ -n "$path" ] || continue
  base="$(basename "$path")"
  bumped=false
  case "$suite:$path" in
    ts:ts/package.json | ts:ts/package-lock.json | js:ts/package.json)
      ! version_only "$path" || bumped=true ;;
  esac
  # Changes that reach a suite by more than a file name run all of it.
  $bumped || case "$suite:$path" in
    ts:ts/package.json | ts:ts/package-lock.json | ts:ts/vitest.config.ts | ts:ts/tsconfig*.json) all ;;
    js:package.json | js:package-lock.json | js:vitest.config.* | js:src/*) all ;;
    # Names the agent-action-capsule version the shape comparisons read.
    js:ts/package.json) all ;;
    # Receipt modules and manifests are read by names built from the kind.
    js:go/receipt/receipt_*.js | js:go/receipt/manifest-*.json) all ;;
    py:go/receipt/receipt_*.js | py:go/receipt/manifest-*.json) all ;;
    # The package re-exports its modules, and tests import helpers without a
    # file extension.
    py:src/* | py:pyproject.toml | py:*conftest.py) all ;;
    py:tests/test_*.py) ;;
    py:tests/*) all ;;
    go:go/go.mod | go:go/go.sum) all ;;
  esac
  # A name like README.md would select every test that reads its own.
  case "$path" in
    ts/* | vectors/* | */testdata/*) ;;
    README.md | */README.md) continue ;;
  esac

  case "$suite:$path" in
    # A bumped package file is not handed to `vitest related`, which reruns
    # everything for a package.json.
    ts:ts/* | ts-direct:ts/test/*) $bumped || [ ! -f "$path" ] || add "$path" ;;
    js:js-tests/*) [ ! -f "$path" ] || add "$path" ;;
    py:tests/test_*.py) [ ! -f "$path" ] || add "$path" ;;
    go:go/*)
      # The nearest directory that is a package.
      d="$(dirname "$path")"
      while [ "$d" != go ] && ! compgen -G "$d/*.go" > /dev/null; do d="$(dirname "$d")"; done
      [ "$d" = go ] || add "$d/-"
      ;;
    # The go tests read the page runtime built from ts/ (scripts/pageruntime.sh).
    go:ts/src/* | go:ts/scripts/build-iife.mjs | go:ts/scripts/built-commit.mjs | go:ts/package.json | go:ts/package-lock.json) add "go/pageruntime/-" ;;
  esac

  case "$suite:$path" in
    ts:ts/src/* | ts-direct:ts/src/*)
      [ -n "${TS_TOUCHED_NO_GOLDENS:-}" ] ||
        add "$(grep -lE 'UPDATE_GOLDENS|UPDATE_PRESENTATION_GOLDENS|AAC_WRITE_GOLDEN|AAC_WRITE_VECTORS' ts/test/*.test.ts 2>/dev/null || true)" ;;
  esac

  names="$(naming "$base")"
  # An import names a TypeScript source by its built name.
  case "$suite:$path" in
    ts-direct:ts/*.ts) names+=$'\n'"$(naming "/${base%.ts}.js\"")" ;;
  esac
  # Fixtures are often read by a name built from their stem or directory.
  case "$suite:$path" in
    js:*/testdata/* | js:*/goldens/* | js:vectors/* | go:*/testdata/* | go:vectors/*)
      for part in "${base%%.*}" "$(basename "$(dirname "$path")")"; do
        names+=$'\n'"$(naming "\"$part\"")"
      done
      ;;
  esac
  add "$(printf '%s\n' "$names" | sed '/^$/d')"
done < <(awk -v p="$prefix" 'index($0, p) == 1 { print substr($0, length(p) + 1) }')

selected="$(printf '%s' "$out" | sed '/^$/d' | sort -u)"
[ -n "$selected" ] || exit 0
case "$suite" in
  ts) printf '%s\n' "$selected" | sed 's#^ts/##' ;;
  ts-direct) printf '%s\n' "$selected" | sed -n 's#^ts/\(test/.*\.test\.ts\)$#\1#p' ;;
  js) printf '%s\n' "$selected" ;;
  py)
    # A helper that names the file is imported by tests this cannot see.
    if grep -vqE '(^|/)test_[^/]*\.py$' <<<"$selected"; then all; fi
    printf '%s\n' "$selected"
    ;;
  go)
    # The packages holding a selected file, and every package whose code or
    # tests import one of them, directly or not.
    dirs="$(printf '%s\n' "$selected" | sed 's#/[^/]*$##; s#^go$#.#; s#^go/##' | sort -u | tr '\n' ' ')"
    cd go
    graph="$(go list -f '{{.Dir}}{{"\t"}}{{.ImportPath}}{{"\t"}}{{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./...)"
    printf '%s\n' "$graph" | awk -F '\t' -v root="$(pwd -P)" -v dirs="$dirs" '
      BEGIN { n = split(dirs, d, " "); for (i = 1; i <= n; i++) want[d[i]] = 1 }
      {
        rel = $1; if (rel == root) rel = "."; else rel = substr(rel, length(root) + 2)
        dir[$2] = rel
        imports[$2] = $3
        if (rel in want) hit[$2] = 1
      }
      END {
        do {
          more = 0
          for (p in dir) if (!(p in hit)) {
            m = split(imports[p], q, " ")
            for (i = 1; i <= m; i++) if (q[i] in hit) { hit[p] = 1; more = 1; break }
          }
        } while (more)
        for (p in hit) print (dir[p] == "." ? "." : "./" dir[p])
      }' | sort
    ;;
esac
