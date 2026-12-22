#!/usr/bin/env bash
# test-check-core-pins.sh -- check-core-pins.sh passes on the pins as they are and
# fails, naming the module, when one module drifts (a deliberate drift in a copy).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

"$here/check-core-pins.sh" "$root" > "$work/clean.log" 2>&1 || { cat "$work/clean.log"; echo "FAIL: the pins as committed do not pass" >&2; exit 1; }

# A copy holding the five modules' manifests, report/go's core pin moved.
for m in plugin/go deal/go report/go internal/plugin judge/go; do
  mkdir -p "$work/copy/$m"
  cp "$root/$m/go.mod" "$root/$m/go.sum" "$work/copy/$m/"
done
sed -i.bak 's|\(github.com/action-state-group/capsule-evidence/capsulectl\) v[0-9.]*|\1 v0.1.15|' "$work/copy/report/go/go.mod"
if "$here/check-core-pins.sh" "$work/copy" > "$work/drift.log" 2>&1; then
  cat "$work/drift.log"; echo "FAIL: a drifted core pin in report/go passed" >&2; exit 1
fi
grep -q 'report/go' "$work/drift.log" || { cat "$work/drift.log"; echo "FAIL: the refusal does not name report/go" >&2; exit 1; }
# internal/plugin carries the core only: a core pin drifted there alone is refused, naming it.
rm -rf "$work/copy2" && cp -R "$work/copy" "$work/copy2"
cp "$root/report/go/go.mod" "$work/copy2/report/go/go.mod"
sed -i.bak 's|\(github.com/action-state-group/capsule-evidence/capsulectl\) v[0-9.]*|\1 v0.1.15|' "$work/copy2/internal/plugin/go.mod"
if "$here/check-core-pins.sh" "$work/copy2" > "$work/drift2.log" 2>&1; then
  cat "$work/drift2.log"; echo "FAIL: a drifted core pin in internal/plugin passed" >&2; exit 1
fi
grep -q 'internal/plugin' "$work/drift2.log" || { cat "$work/drift2.log"; echo "FAIL: the refusal does not name internal/plugin" >&2; exit 1; }
echo "ok: the pins pass as committed, a core drift in report/go and a core drift in internal/plugin are refused"
