#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Make the cached known-good deal the ard fixtures copy (lib.sh), from the repository root: a fixture action has 300 s and the
# first generation takes about three minutes, so selftest and the runner run this first.
set -euo pipefail
REPO=$(cd "$(dirname "$0")/../../../.." && pwd)
FIX=$(mktemp -d); trap 'rm -rf "$FIX"' EXIT
export FIX REPO ACTIONS=/dev/null
mkdir -p "$FIX/bin"
cd "$REPO"
# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
build
echo "cached: $CACHE_ROOT/ard-$(cache_key)"
