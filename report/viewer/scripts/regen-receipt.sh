#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Regenerate the receipt's generated files, and clear a rebase or merge
# conflict in them with no hand edit (capsule-viewer#1308).
#
# `go generate` in go/receipt writes, from receipt_core.js, wording-en.json,
# receipt.css, seal-shapes.json, the kit stylesheets, ts/src/wording/dealing.en.json
# and the hand-edited manifests: the five receipt_<kind>.js scripts, each
# manifest's `executable` digests, kit.css and kit-dark.css (copies), and
# ts/src/receipt-core.generated.ts, receipt-core-words.generated.ts and
# seal-shapes.ts and amount-format.generated.ts (from amount-format.js). Two pull requests that change inputs can conflict in those
# outputs, though their source edits do not touch each other. After such a
# conflict:
#
#   scripts/regen-receipt.sh
#   git add <the files it lists>; git rebase --continue
#
# What it does, and refuses:
#   - an input with an unresolved conflict (receipt_core.js, wording-en.json,
#     receipt.css, seal-shapes.json, a kit stylesheet or dealing.en.json) stops it
#     before anything is written: resolve that by hand, `git add` it, run again;
#   - a conflicted generated output is overwritten by the generator, which
#     rewrites every byte of it;
#   - a conflicted manifest is merged three ways with its `executable` object
#     blanked in the base, ours and theirs, so both sides' hand-edited fields
#     merge as text and the digests are regenerated. A hand-edited field both
#     sides changed on adjacent lines still conflicts: it stops before anything
#     is written; resolve that manifest by hand (leave `executable` as it is),
#     `git add` it, run again;
#   - anything else conflicted is not this script's: it stops (`--ignore-others`,
#     which scripts/regen-goldens.sh passes, skips it: that script's own files
#     are conflicted too).
# Nothing is written until every check and merge has passed, and the merged
# manifests are valid JSON. It does not `git
# add` or continue the rebase. With nothing conflicted it just regenerates, and
# a second run changes nothing.
set -euo pipefail

# The viewer directory: the repository root standalone, report/viewer/ in evidencebook.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

kinds=(unilateral seller bilateral deal provider)
outputs=(go/receipt/kit.css go/receipt/kit-dark.css go/receipt/receipt-page.css
  ts/src/receipt-core.generated.ts ts/src/receipt-core-words.generated.ts ts/src/seal-shapes.ts
  ts/src/amount-format.generated.ts)
manifests=()
for k in "${kinds[@]}"; do
  outputs+=("go/receipt/receipt_$k.js")
  manifests+=("go/receipt/manifest-$k.json")
done
# The inputs the generator reads that a person edits (the kit stylesheets are
# also outputs here, as copies of their sources in src/capsule_viewer/static).
inputs=(go/receipt/receipt_core.js go/receipt/wording-en.json go/receipt/receipt.css
  go/receipt/seal-shapes.json go/receipt/amount-format.js src/capsule_viewer/static/kit.css
  src/capsule_viewer/static/kit-dark.css ts/src/wording/dealing.en.json)

ignore_others=0
case "${1:-}" in
  "") ;;
  --ignore-others) ignore_others=1 ;;
  *) echo "usage: scripts/regen-receipt.sh [--ignore-others]" >&2; exit 2 ;;
esac

fail() { echo "regen-receipt: $*" >&2; exit 1; }
in_list() { local x=$1; shift; for y in "$@"; do [ "$x" = "$y" ] && return 0; done; return 1; }

unmerged=$(git diff --relative --name-only --diff-filter=U)

# 1. Refuse before writing anything: an input, or a file that is not ours.
for f in $unmerged; do
  if in_list "$f" "${outputs[@]}" "${manifests[@]}"; then continue; fi
  if in_list "$f" "${inputs[@]}"; then
    fail "$f is an input of the generator and is still conflicted: resolve it by hand, git add it, run again"
  fi
  [ "$ignore_others" = 1 ] && continue
  fail "$f is conflicted and is not a receipt generated file: resolve it by hand first"
done
# An input resolved with its markers left in would be baked into every output.
for f in "${inputs[@]}"; do
  if [ -f "$f" ] && grep -qE '^(<<<<<<<|>>>>>>>) ' "$f"; then
    fail "$f still holds conflict markers"
  fi
done

# 2. Merge each conflicted manifest into a scratch directory first.
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
merged=()
for m in "${manifests[@]}"; do
  in_list "$m" $unmerged || continue
  for stage in 1 2 3; do
    git show ":$stage:./$m" >"$tmp/s$stage" 2>/dev/null \
      || fail "$m has no stage $stage (added or deleted on one side): resolve it by hand, git add it, run again"
  done
  for stage in 1 2 3; do
    python3 -I - "$tmp/s$stage" <<'PY' || fail "$m: no executable object to blank in stage $stage"
import re, sys
p = sys.argv[1]
s = open(p).read()
t, n = re.subn(r'"executable": \{.*?\n  \}', '"executable": null', s, count=1, flags=re.S)
if n != 1:
    sys.exit(1)
open(p, "w").write(t)
PY
  done
  # git merge-file: ours is stage 2, base 1, theirs 3; exit 0 only when clean.
  if ! git merge-file -p "$tmp/s2" "$tmp/s1" "$tmp/s3" >"$tmp/out-$(basename "$m")"; then
    fail "$m: both sides changed the same or adjacent hand-edited lines: resolve it by hand (leave executable as it is), git add it, run again"
  fi
  # A clean text merge can still be wrong (the same key added at two places):
  # the result must be one JSON object with no duplicate key.
  python3 -I - "$tmp/out-$(basename "$m")" <<'PY' || fail "$m: the merge is not one valid JSON object (a key added on both sides?): resolve it by hand (leave executable as it is), git add it, run again"
import json, sys
def no_dups(pairs):
    keys = [k for k, _ in pairs]
    if len(keys) != len(set(keys)):
        raise ValueError("duplicate key")
    return dict(pairs)
json.load(open(sys.argv[1]), object_pairs_hook=no_dups)
PY
  merged+=("$m")
done

# 3. Write the merged manifests, then regenerate: the generator overwrites every
# conflicted output whole, so no side of one needs taking first.
for m in ${merged[@]+"${merged[@]}"}; do cp "$tmp/out-$(basename "$m")" "$m"; done
(cd go && go generate ./receipt)

echo "regen-receipt: regenerated; git add these, then continue:"
printf '  %s\n' "${manifests[@]}" "${outputs[@]}"
