#!/usr/bin/env bash
# Writes the stores actionstate/v0.52.2 leaves: paid (one payment settled, one
# failed, one in flight), interrupted (the last send stopped before its record
# was appended), and both sides of a deal with a refund. generate_test.go.txt
# and export.go.txt (a test seam for the stop) are run in a checkout of that tag.
#
# Usage: make.sh V0.52.2_CHECKOUT [OUT_DIR]. OUT_DIR defaults to this
# directory. In deal.yaml the store directory is written as @STORE@ and the materiality
# predicate's file as @PREDICATE@. Keys and
# ids are fresh on every run; the keys are this fixture's only.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tree="$1" out="${2:-$here}"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
cp "$here/generate_test.go.txt" "$tree/deal/go/internal/deal/zz_fixture_test.go"
cp "$here/export.go.txt" "$tree/deal/go/zz_export.go"
trap 'rm -f "$tree/deal/go/internal/deal/zz_fixture_test.go" "$tree/deal/go/zz_export.go"' EXIT
(cd "$tree/deal/go" && FIXTURE_OUT="$out" go test ./internal/deal -run '^TestMakePaidStores$' -count=1)
for f in "$out"/*/deal.yaml; do
  sed 's|^\([[:space:]]*predicate: \).*neutral\.json$|\1@PREDICATE@|' "$f" > "$f.new" && mv "$f.new" "$f"
done
