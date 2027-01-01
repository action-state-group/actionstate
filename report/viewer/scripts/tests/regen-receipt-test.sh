#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/regen-receipt.sh on the real thing (capsule-viewer#1308): two
# branches each change a receipt input (the core script, the receipt's own
# stylesheet) and a different hand-edited field of the same manifest; the second
# is rebased over the first and conflicts in generated files and in that
# manifest; the conflict is cleared with the script alone, no hand edit. Then:
# both sides' manifest fields and source edits are in, `go test ./receipt/...`
# passes (it fails on a stale output, see the last check) and a second run changes
# nothing. Also: a conflict in an input stops the script with the worktree and
# the index untouched. Needs Go and python3. Runs on a clone, never in the checkout.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d)"
# A failed cleanup must not fail a passing run (capsule-viewer#1359): the clone
# also runs with background maintenance off, so nothing writes while it goes.
trap 'rm -rf "$tmp" || true' EXIT
fail() { echo "regen-receipt-test: $*" >&2; exit 1; }

# Everything the script writes, by explicit path (the checkout's own rule: never add all).
generated=(go/receipt ts/src/receipt-core.generated.ts ts/src/receipt-core-words.generated.ts ts/src/seal-shapes.ts)
snap() { { git status --porcelain; git diff; git ls-files -s; } | shasum -a 256; }
stage() { git add -u && git add -- "${generated[@]}"; }

# A standalone repository holding the viewer's committed tree as its root (the
# viewer is report/viewer/ in evidencebook; the scripts under test run as in their
# own clone). git archive reads the subtree from the git root.
mkdir "$tmp/r"
git -C "$tmp/r" init -q --initial-branch=main
# Set before the first commit: a commit's background maintenance removes empty object folders while the next command writes there.
git -C "$tmp/r" config maintenance.auto false
git -C "$tmp/r" config gc.auto 0
git -C "$(git -C "$root" rev-parse --show-toplevel)" archive --format=tar "HEAD:$(git -C "$root" rev-parse --show-prefix | sed 's#/$##')" | tar -x -C "$tmp/r"
git -C "$tmp/r" add .
git -C "$tmp/r" -c user.name=t -c user.email=t@example.com commit -q --no-gpg-sign -m "the viewer's committed tree"
cd "$tmp/r"
git config user.email t@example.com; git config user.name t
# The files under test, as they are in the checkout (committed or not).
files=(scripts/regen-receipt.sh scripts/regen-goldens.sh scripts/tests/regen-receipt-test.sh)
for f in "${files[@]}"; do cp "$root/$f" "$f"; done
git add -- "${files[@]}" && git commit -q --allow-empty -m "files under test"
base=$(git rev-parse HEAD)
# A clean tree, on the oldest bash a person's machine may run it with (macOS ships 3.2, which
# treats an empty array as unset under set -u).
/bin/bash scripts/regen-receipt.sh >/dev/null || fail "the script fails on a clean tree"
[ -z "$(git status --porcelain)" ] || { git status --short; fail "a clean tree is not a fixed point"; }

core=go/receipt/receipt_core.js
anchor='^// It is the twin of the Python modules'
edit_core() { # <marker>
  sed -i.bak "s|$anchor|// $1\n&|" "$core" && rm "$core.bak"
  grep -q "// $1" "$core" || fail "the edit of $core did not apply"
}

# Branch a: a line in the core script, and the manifest's runtime_min.
git checkout -q -b a
edit_core "regen-a marker"
sed -i.bak 's|"runtime_min": "0.1.0"|"runtime_min": "0.0.9"|' go/receipt/manifest-seller.json && rm go/receipt/manifest-seller.json.bak
scripts/regen-receipt.sh >"$tmp/a.log" 2>&1 || { tail -20 "$tmp/a.log"; fail "regen on branch a failed"; }
stage && git commit -qm "a"

# Branch c, from the same base: the same place in the core script as a (an input conflict).
git checkout -q -b c "$base"
edit_core "regen-c marker"
scripts/regen-receipt.sh >"$tmp/c.log" 2>&1 || { tail -20 "$tmp/c.log"; fail "regen on branch c failed"; }
stage && git commit -qm "c"

# Branch b, from the same base: the receipt's own stylesheet, and the manifest's
# priority (next to its executable object, which a changes too).
git checkout -q -b b "$base"
printf '[data-receipt-module] .regen-b{margin:0}\n' >> go/receipt/receipt.css
sed -i.bak 's|"priority": 1,|"priority": 2,|' go/receipt/manifest-seller.json && rm go/receipt/manifest-seller.json.bak
scripts/regen-receipt.sh >"$tmp/b.log" 2>&1 || { tail -20 "$tmp/b.log"; fail "regen on branch b failed"; }
stage && git commit -qm "b"

# 1. The input conflict: c over a changes the same line of receipt_core.js.
git checkout -q c
if git rebase a >"$tmp/rebase-c.log" 2>&1; then fail "rebasing c over a did not conflict"; fi
git diff --name-only --diff-filter=U | grep -qx "$core" || fail "$core did not conflict"
before=$(snap)
if scripts/regen-receipt.sh >"$tmp/input.log" 2>&1; then fail "the script ran over a conflicted input"; fi
grep -q "input of the generator" "$tmp/input.log" || { cat "$tmp/input.log"; fail "the refusal does not name the input"; }
[ "$before" = "$(snap)" ] || fail "the refused run changed the worktree or the index"
git rebase --abort

# 2. The rebase the script clears: b over a conflicts in generated files and the manifest.
git checkout -q b
if git rebase a >"$tmp/rebase.log" 2>&1; then fail "the rebase did not conflict: the test changes no shared generated bytes"; fi
conflicted=$(git diff --name-only --diff-filter=U)
[ -n "$conflicted" ] || { cat "$tmp/rebase.log"; fail "the rebase stopped without a conflict"; }
echo "conflicted:"; echo "$conflicted"
grep -q '^go/receipt/receipt_seller.js$' <<<"$conflicted" || fail "a generated script did not conflict"
grep -q '^ts/src/receipt-core.generated.ts$' <<<"$conflicted" || fail "the ts copy did not conflict"
grep -q '^go/receipt/manifest-seller.json$' <<<"$conflicted" || fail "the manifest did not conflict"
# Only generated paths conflict: the source edits of the two branches merged.
for f in $conflicted; do
  case "$f" in
    go/receipt/receipt_core.js | go/receipt/receipt.css | go/receipt/wording-en.json) fail "a source file conflicts, which regen cannot resolve: $f" ;;
  esac
done

scripts/regen-receipt.sh >"$tmp/resolve.log" 2>&1 || { tail -30 "$tmp/resolve.log"; fail "regen after the conflict failed"; }
stage
[ -z "$(git diff --name-only --diff-filter=U)" ] || fail "a file is still unmerged"
GIT_EDITOR=true git rebase --continue >/dev/null 2>&1 || fail "rebase --continue failed"

# Both branches' edits are in, nothing was edited by hand, no marker is left.
{ grep -q 'regen-a marker' "$core" && grep -q 'regen-b' go/receipt/receipt.css; } || fail "a source edit was lost"
grep -q '"runtime_min": "0.0.9"' go/receipt/manifest-seller.json || fail "a's hand-edited manifest field was lost"
grep -q '"priority": 2,' go/receipt/manifest-seller.json || fail "b's hand-edited manifest field was lost"
if grep -rlE '^(<<<<<<<|>>>>>>>) ' go/receipt ts/src/receipt-core.generated.ts; then fail "a conflict marker is left"; fi
(cd go && go test ./receipt/...) >"$tmp/go.log" 2>&1 || { tail -20 "$tmp/go.log"; fail "go receipt tests fail after the regen"; }
scripts/regen-receipt.sh >"$tmp/again.log" 2>&1 || { tail -20 "$tmp/again.log"; fail "second regen failed"; }
[ -z "$(git status --porcelain)" ] || { git status --short; fail "a second regen changed files"; }

# 3. A clean text merge that is not valid JSON: both sides add the same key to the
# deal manifest at different places, so git merges it, and the result has a duplicate key.
git checkout -q -b d1 "$base"
edit_core "regen-d1 marker"
sed -i.bak 's|^  "id": \(.*\)$|  "id": \1\n  "x_regen": 1,|' go/receipt/manifest-deal.json && rm go/receipt/manifest-deal.json.bak
scripts/regen-receipt.sh >"$tmp/d1.log" 2>&1 || { tail -20 "$tmp/d1.log"; fail "regen on branch d1 failed"; }
stage && git commit -qm "d1"
git checkout -q -b d2 "$base"
printf '[data-receipt-module] .regen-d2{margin:0}\n' >> go/receipt/receipt.css
sed -i.bak 's|^  "runtime_min": \(.*\)$|  "runtime_min": \1\n  "x_regen": 1,|' go/receipt/manifest-deal.json && rm go/receipt/manifest-deal.json.bak
scripts/regen-receipt.sh >"$tmp/d2.log" 2>&1 || { tail -20 "$tmp/d2.log"; fail "regen on branch d2 failed"; }
stage && git commit -qm "d2"
if git rebase d1 >"$tmp/rebase-d.log" 2>&1; then fail "rebasing d2 over d1 did not conflict"; fi
git diff --name-only --diff-filter=U | grep -qx 'go/receipt/manifest-deal.json' || fail "the deal manifest did not conflict"
before=$(snap)
if scripts/regen-receipt.sh >"$tmp/dup.log" 2>&1; then fail "the script wrote a manifest with a duplicate key"; fi
grep -q "not one valid JSON object" "$tmp/dup.log" || { cat "$tmp/dup.log"; fail "the refusal does not name the invalid merge"; }
[ "$before" = "$(snap)" ] || fail "the refused run changed the worktree or the index"
git rebase --abort

# 4. A generated output deleted on the branch rebased onto (a modify/delete conflict,
# no "ours" stage): the generator writes it again, so the rebase completes.
git checkout -q -b e1 "$base"
edit_core "regen-e1 marker"
scripts/regen-receipt.sh >"$tmp/e1.log" 2>&1 || { tail -20 "$tmp/e1.log"; fail "regen on branch e1 failed"; }
stage && git commit -qm "e1"
git rm -q go/receipt/receipt_seller.js && git commit -qm "e1 deletes a generated script"
git checkout -q -b e2 "$base"
printf '[data-receipt-module] .regen-e2{margin:0}\n' >> go/receipt/receipt.css
scripts/regen-receipt.sh >"$tmp/e2.log" 2>&1 || { tail -20 "$tmp/e2.log"; fail "regen on branch e2 failed"; }
stage && git commit -qm "e2"
if git rebase e1 >"$tmp/rebase-e.log" 2>&1; then fail "rebasing e2 over e1 did not conflict"; fi
git ls-files -u go/receipt/receipt_seller.js | grep -q ' 2	' && fail "the delete/modify case has a stage 2: the test proves nothing"
git ls-files -u go/receipt/receipt_seller.js | grep -q ' 3	' || fail "receipt_seller.js is not in the delete/modify conflict"
scripts/regen-receipt.sh >"$tmp/resolve-e.log" 2>&1 || { tail -30 "$tmp/resolve-e.log"; fail "regen over a delete/modify conflict failed"; }
stage
[ -z "$(git diff --name-only --diff-filter=U)" ] || fail "a file is still unmerged after the delete/modify regen"
GIT_EDITOR=true git rebase --continue >/dev/null 2>&1 || fail "rebase --continue failed after the delete/modify conflict"
[ -f go/receipt/receipt_seller.js ] || fail "the deleted script was not regenerated"
(cd go && go test ./receipt/...) >"$tmp/go-e.log" 2>&1 || { tail -20 "$tmp/go-e.log"; fail "go receipt tests fail after the delete/modify regen"; }

# 5. CI still rejects a stale committed output: one byte of a generated script.
git checkout -q -b stale "$base"
printf '\n' >> go/receipt/receipt_seller.js
git commit -qam "a stale committed output"
# The test is the generator module's own (actionstate#4671); count=1, as it reads files outside that module.
if (cd go && go -C receipt/internal/gen test -count=1 -run TestGeneratedFilesAreCurrent .) >"$tmp/stale.log" 2>&1; then
  fail "a stale committed output passed TestGeneratedFilesAreCurrent"
fi
grep -q 'receipt_seller.js is stale' "$tmp/stale.log" || { tail -20 "$tmp/stale.log"; fail "the test failed, but not on the stale output"; }
echo "regen-receipt-test: ok"
