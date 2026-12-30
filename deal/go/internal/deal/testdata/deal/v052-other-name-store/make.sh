#!/usr/bin/env bash
# Writes a buyer's x-deal-v1 store as actionstate/v0.52.0 does: a deal the shop
# offered, the shop's agreement naming another key than the buyer's, and a
# payment sent and settled. generate_test.go.txt is run in a checkout of that tag; it sets
# the other key in the shop's store before the shop agrees.
#
# FIXTURE_CASE=later-wrong writes the other case (../v052-later-wrong-store):
# the shop's first agreement names the buyer, the second names another key,
# and a record of the buyer's names the second.
#
# Usage: make.sh V0.52.0_CHECKOUT [OUT_DIR]. OUT_DIR defaults to this
# directory. The store directory in deal.yaml is written as @STORE@. Keys and
# ids are fresh on every run; the keys are this fixture's only.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tree="$1" out="${2:-$here}"
cp "$here/generate_test.go.txt" "$tree/deal/go/internal/deal/zz_fixture_test.go"
trap 'rm -f "$tree/deal/go/internal/deal/zz_fixture_test.go"' EXIT
(cd "$tree/deal/go" && FIXTURE_OUT="$out" go test ./internal/deal -run '^TestMakeOtherNameStore$' -count=1)
