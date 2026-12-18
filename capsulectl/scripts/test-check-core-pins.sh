#!/usr/bin/env bash
# test-check-core-pins.sh -- check-core-pins.sh passes on the pins as they are and
# fails, naming the module, when one module drifts (a deliberate drift in a copy).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

"$here/check-core-pins.sh" "$root" > "$work/clean.log" 2>&1 || { cat "$work/clean.log"; echo "FAIL: the pins as committed do not pass" >&2; exit 1; }

# A copy holding just the three modules' manifests, report/go's capsule-cli pin moved.
for m in capsulectl deal/go report/go; do
  mkdir -p "$work/copy/$m"
  cp "$root/$m/go.mod" "$root/$m/go.sum" "$work/copy/$m/"
done
sed -i.bak 's|\(github.com/action-state-group/capsule-cli\) v[0-9.]*|\1 v0.1.15|' "$work/copy/report/go/go.mod"
if "$here/check-core-pins.sh" "$work/copy" > "$work/drift.log" 2>&1; then
  cat "$work/drift.log"; echo "FAIL: a drifted capsule-cli pin in report/go passed" >&2; exit 1
fi
grep -q 'report/go' "$work/drift.log" || { cat "$work/drift.log"; echo "FAIL: the refusal does not name report/go" >&2; exit 1; }
echo "ok: the pins pass as committed, and a capsule-cli drift in report/go is refused"
