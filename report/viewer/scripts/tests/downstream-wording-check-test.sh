#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/downstream-wording-check.sh on a throwaway repository and fake
# downstream checkouts: a removed string a downstream repository uses is
# reported and fails; an unused one is not; a pull request of that repository
# acknowledges it; a pull request of another repository does not; a moved or
# still-present string is not removed; a short label in a JSON pack is
# searched; an unreachable repository is skipped, or fails under --strict.
set -euo pipefail

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
script="$(git rev-parse --show-toplevel)/scripts/downstream-wording-check.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

repo="$work/viewer"
down="$work/down"
mkdir -p "$repo/go/receipt" "$repo/ts/src" "$down/evidencebook-skills" "$down/capsule-cli"
git -C "$repo" init -q -b main
cat > "$repo/ts/src/words.ts" <<'TS'
export const A = "Time-stamped by {witness}";
export const B = "A line nobody else uses";
export const C = "Shared line stays here";
export const D = "Shared line stays here";
TS
cat > "$repo/go/receipt/wording-en.json" <<'JSON'
{ "badge.demo": "DEMO", "badge.other": "Plain label" }
JSON
git -C "$repo" add -A && git -C "$repo" commit -q -m base
git -C "$repo" update-ref refs/remotes/origin/main HEAD

echo 'expect(page).toContain("Time-stamped by")' > "$down/evidencebook-skills/e2e.ts"
echo 'Shared line stays here' > "$down/capsule-cli/notes.txt"
echo 'the DEMO badge' > "$down/capsule-cli/readme.md"

fail() { echo "downstream-wording-check-test: $*" >&2; exit 1; }
run() { (cd "$repo" && "$script" --repos-dir "$down" "$@" 2>&1); }

# No change: nothing to search.
out="$(run)" || fail "an unchanged tree failed: $out"
case "$out" in *"no wording string removed"*) ;; *) fail "unchanged: $out" ;; esac

# A removed string a downstream repository uses is reported with repo:path:line, and fails.
sed -i.bak 's/Time-stamped by {witness}/Witness time stamp: {witness}/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
if out="$(run)"; then fail "a used removed string passed: $out"; fi
case "$out" in *"action-state-group/evidencebook-skills:e2e.ts:1:"*) ;; *) fail "hit not reported as repo:path:line: $out" ;; esac

# A pull request of that repository, by --ack or in the body, acknowledges it.
out="$(run --ack https://github.com/action-state-group/evidencebook-skills/pull/733)" || fail "ack failed: $out"
echo 'Fixes https://github.com/action-state-group/evidencebook-skills/pull/733' > "$work/body.md"
out="$(run --pr-body-file "$work/body.md")" || fail "body ack failed: $out"

# A pull request of another repository does not.
if out="$(run --ack https://github.com/action-state-group/capsule-cli/pull/9)"; then
  fail "an ack for another repository passed: $out"
fi

# A removed string no downstream repository uses is listed, not reported as a hit.
git -C "$repo" checkout -q -- ts/src/words.ts
sed -i.bak 's/A line nobody else uses/A different line/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
out="$(run)" || fail "an unused removed string failed: $out"
case "$out" in *"A line nobody else uses"*"no downstream use"*) ;; *) fail "unused: $out" ;; esac

# A string still present once (a duplicate went) is removed; both copies kept is not.
git -C "$repo" checkout -q -- ts/src/words.ts
sed -i.bak '/^export const D/d' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
if out="$(run)"; then fail "a removed duplicate passed: $out"; fi
case "$out" in *"capsule-cli:notes.txt:1:"*) ;; *) fail "duplicate not reported: $out" ;; esac
git -C "$repo" checkout -q -- ts/src/words.ts

# A string moved to another wording file is not removed.
sed -i.bak '/^export const A/d' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
echo 'export const A2 = "Time-stamped by {witness}";' > "$repo/ts/src/more.ts"
git -C "$repo" add -A
out="$(run)" || fail "a moved string failed: $out"
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq

# A short label in a JSON pack is searched as a whole word.
sed -i.bak 's/"DEMO"/"SAMPLE"/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
if out="$(run)"; then fail "a removed JSON label passed: $out"; fi
case "$out" in *"capsule-cli:readme.md:1:"*) ;; *) fail "JSON label not reported: $out" ;; esac
git -C "$repo" checkout -q -- go/receipt/wording-en.json

# A three-letter pack label is searched too, and a renamed wording file keeps its old strings.
echo 'the Met column' > "$down/capsule-cli/table.md"
sed -i.bak 's/"Plain label"/"Met"/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
git -C "$repo" commit -q -am met && git -C "$repo" update-ref refs/remotes/origin/main HEAD
sed -i.bak 's/"Met"/"Done"/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
if out="$(run)"; then fail "a removed short label passed: $out"; fi
case "$out" in *"capsule-cli:table.md:1:"*) ;; *) fail "short label not reported: $out" ;; esac
git -C "$repo" mv go/receipt/wording-en.json go/receipt/wording-fr.json
if out="$(run)"; then fail "a renamed file with a changed string passed: $out"; fi
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq
git -C "$repo" mv go/receipt/wording-en.json go/receipt/wording-fr.json
out="$(run)" || fail "a pure rename failed: $out"
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq
sed -i.bak 's/Time-stamped by {witness}/Witness time stamp: {witness}/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"

# A repository that cannot be searched is skipped by default and fails under --strict.
sed -i.bak 's/Time-stamped by {witness}/Witness time stamp: {witness}/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
rm -rf "$down/evidencebook-skills"
out="$(run)" || fail "a skipped repository failed: $out"
case "$out" in *SKIPPED*) ;; *) fail "no SKIPPED line: $out" ;; esac
if out="$(run --strict)"; then fail "--strict passed with a repository not searched: $out"; fi

echo "downstream-wording-check-test: ok"
