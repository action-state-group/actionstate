#!/usr/bin/env bash
# test-check-viewer-runtime.sh -- check-viewer-runtime.sh passes on the pins as they are, and fails naming
# internal/plugin when the tree's page runtime is one the pins do not carry (actionstate#4103), in a copy.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

"$here/check-viewer-runtime.sh" "$root" > "$work/clean.log" 2>&1 || { cat "$work/clean.log"; echo "FAIL: the pins as committed do not pass" >&2; exit 1; }

# A copy whose tree carries a runtime no pinned viewer has, as after a release refreshes it and before the pins move.
cp -R "$root/plugin" "$root/deal" "$root/report" "$root/internal" "$root/judge" "$work/"
echo 0000000000000000000000000000000000000000000000000000000000000000 > "$work/report/viewer/go/pageruntime/evidence-graph.iife.js.sha256"
if "$here/check-viewer-runtime.sh" "$work" > "$work/stale.log" 2>&1; then
  cat "$work/stale.log"; echo "FAIL: stale pins passed" >&2; exit 1
fi
grep -q 'internal/plugin builds pages' "$work/stale.log" || { cat "$work/stale.log"; echo "FAIL: the refusal does not name internal/plugin" >&2; exit 1; }
echo "ok: the pins pass as committed, and a runtime they do not carry is refused"
