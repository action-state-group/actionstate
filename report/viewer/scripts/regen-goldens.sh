#!/usr/bin/env bash
# Regenerate every committed file that a build of ts/ derives, in one step
# (capsule-viewer#1294): the pack digests in ts/src/contract-report-wording.ts,
# go/emitter/testdata/*, the vectors the
# Go and TS suites share and ts/test/goldens/contract-report/*.html.
#
# It first runs scripts/regen-receipt.sh, which rewrites the receipt's generated
# files (go/receipt, ts/src/receipt-core*.generated.ts, ts/src/seal-shapes.ts)
# and clears a conflict in them.
#
# After a rebase conflict in any of those files (or after a wording or style
# change), do not merge them by hand:
#
#   git checkout --theirs <each conflicted generated file>   # either side will do;
#                       # not ts/src/contract-report-wording.ts: leave its markers, the
#                       # digest table is rewritten here
#   scripts/regen-goldens.sh
#   git add <the generated files>; git rebase --continue
#
# Source edits (ts/src/*, wording packs) are never touched except the digest
# table, which is derived from the packs' bytes. Idempotent: a second run
# changes nothing.
#
#   scripts/regen-goldens.sh           text goldens and vectors (no browser)
#   scripts/regen-goldens.sh --pages   also redraw the page PNGs and their HTML
#                                      (those suites refuse to rewrite an HTML golden without
#                                      redrawing the PNGs beside it, so a conflict in
#                                      receipt-deal-v1-*.html or both-sides-checked.html needs --pages)
#                                      (needs Google Chrome or Chromium, CHROME_PATH)
#                                      The review PNGs under ts/test/goldens/evidence-graph/ (checked for width only, and
#                                      redrawn a few pixels differently by each Chrome) are drawn only when missing;
#                                      UPDATE_REVIEW_PNGS=1 redraws the ones that exist (#1445).
#
# The pixel goldens in tests/goldens are not redrawn here: they come from
# ci/visual/run.sh inside the pinned render environment (docs/visual-goldens.md).
set -euo pipefail

pages=0
case "${1:-}" in
  "") ;;
  --pages) pages=1 ;;
  *) echo "usage: scripts/regen-goldens.sh [--pages]" >&2; exit 2 ;;
esac

# Under the machine gate (asg-gate) ASG_GATE_CPUS holds this run's CPU share; vitest takes it as its worker cap.
[ -z "${ASG_GATE_CPUS:-}" ] || export VITEST_MAX_WORKERS="$ASG_GATE_CPUS"

# The install is checked first, so a missing one stops before any file is written.
[ -d "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/ts/node_modules" ] || { echo "regen-goldens: run 'npm ci' in ts/ first" >&2; exit 1; }

# 0. The receipt's own generated files (go generate in go/receipt, capsule-viewer#1308):
# the ts tests and goldens below read what it writes.
"$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/scripts/regen-receipt.sh" --ignore-others

cd "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/ts"

# Each stage reads what the one before it wrote, so the order is the point:
# 1. digests of the wording packs (the report goldens quote them);
# 2. the build (dist/ and the emitter IIFE the presentation vectors embed);
# 3. every golden writer, which also rewrites go/emitter/testdata/expected*.html
#    from the TypeScript constants. (go/emitter/runtime-style-hashes.txt is the
#    runtime build's output, committed only by a refresh, #946.)
node scripts/write-pack-digests.mjs
npm run build --silent

writers=$(grep -lE 'UPDATE_GOLDENS|UPDATE_PRESENTATION_GOLDENS|AAC_WRITE_GOLDEN|AAC_WRITE_VECTORS' test/*.test.ts)
if [ "$pages" = 0 ]; then
  # the three suites that redraw PNGs
  writers=$(printf '%s\n' "$writers" | grep -vE 'deal-failure-goldens|receipt-both-sides-goldens|report-page-goldens')
fi
# shellcheck disable=SC2086
env UPDATE_GOLDENS=1 UPDATE_PRESENTATION_GOLDENS=1 AAC_WRITE_GOLDEN=1 AAC_WRITE_VECTORS=1 \
  npx vitest run $writers

