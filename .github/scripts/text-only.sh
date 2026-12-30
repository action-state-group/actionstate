#!/usr/bin/env bash
# Filters the changed files a workflow plans from, so that editing text no job reads starts no job.
# Reads `git diff --no-renames --name-status -z` on stdin and prints the paths that still matter, one a line.
# A path is dropped only when it was modified and is on the mode's list; an added or deleted file is always
# kept, since directory walks, checksum sets and link checks see it.
#
#   git diff --no-renames --name-status -z HEAD^1 HEAD | text-only.sh unread|ci
#
# unread: text that no job of ci.yml, skills.yml or capsulectl.yml reads (skills.yml, capsulectl.yml). A file
#   goes on this list only after checking the tests and scripts that walk directories, which name no file.
# ci: unread, and the Markdown that skills.yml and capsulectl.yml read but ci.yml does not.
# The private chat link scan and the library pins run in ci.yml's `CI scripts` job, which no list skips.
set -euo pipefail

mode=${1-}
[[ $mode == unread || $mode == ci ]] || { echo "usage: text-only.sh unread|ci < name-status-z" >&2; exit 2; }

unread() {
  case $1 in
    # Named by judge/tests as a link target.
    docs/design/2712-found-later.md) return 1 ;;
    CHANGELOG.md | CLAUDE.md | CONTRIBUTING.md | RELEASING.md | SECURITY.md) return 0 ;;
    changelog.d/*.md) return 0 ;;
    docs/ADAPTERS.md | docs/PORT-PARITY.md | docs/PRD-EVIDENCE-INTEROP.md | docs/RELEASE-SET.md | docs/design.md) return 0 ;;
    docs/design/*.md | docs/start/*.md | docs/verification/*.md | docs/spikes/*.md) return 0 ;;
  esac
  return 1
}

skipped() {
  unread "$1" && return 0
  [[ $mode == ci ]] || return 1
  case $1 in
    skills/*.md | examples/*.md | compiler/*.md | judge/*.md | packs/*.md) return 0 ;;
  esac
  return 1
}

while IFS= read -r -d '' status; do
  IFS= read -r -d '' path || { echo "text-only.sh: a status without a path" >&2; exit 1; }
  [[ $status =~ ^[A-Z][0-9]*$ ]] || { echo "text-only.sh: not a git status: $status" >&2; exit 1; }
  if [[ $path == *$'\n'* ]]; then echo "a changed path holds a newline; rename it" >&2; exit 1; fi
  if [[ $status == M ]] && skipped "$path"; then continue; fi
  printf '%s\n' "$path"
done
