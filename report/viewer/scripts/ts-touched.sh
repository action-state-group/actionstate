#!/usr/bin/env bash
# Which ts/ tests a change touches, for scripts/ci-local.sh. Reads changed
# paths (from the repository root) on stdin and prints either ALL, or the files
# (from ts/) to hand to `vitest related`: each changed file under ts/, and every
# ts/ source, script or test file that names a changed file outside a comment,
# wherever the changed file lives, since many tests read fixtures, pages and styles with readFileSync, which
# vitest's module graph does not see; prose (*.md) outside ts/, vectors/ and
# testdata selects nothing. A file reached only by a computed name is
# missed here; ci.yml's ts job runs the whole suite on every pull request.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

out=""
while IFS= read -r path; do
  [ -n "$path" ] || continue
  case "$path" in
    ts/package.json | ts/package-lock.json | ts/vitest.config.ts | ts/tsconfig*.json) echo ALL; exit 0 ;;
  esac
  # Prose elsewhere is read by no test, and a name like README.md would select
  # every test that reads its own.
  case "$path" in
    ts/* | vectors/* | */testdata/*) ;;
    *.md) continue ;;
  esac
  case "$path" in
    ts/*) [ -f "$path" ] && out+="${path#ts/}"$'\n' ;;
  esac
  # file:line matches, without the lines that only mention the name in a comment
  names="$(grep -rHF --include='*.ts' --include='*.mjs' -- "$(basename "$path")" ts/src ts/scripts ts/test \
    | grep -vE '^[^:]*:[[:space:]]*(//|/?\*)' | cut -d: -f1 || true)"
  [ -z "$names" ] || out+="$(printf '%s\n' "$names" | sed 's#^ts/##')"$'\n'
done
printf '%s' "$out" | sort -u
