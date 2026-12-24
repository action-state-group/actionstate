#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Draw a checkout's page screenshots into a folder, with that checkout's own
# harness: draw.sh <checkout>/report/viewer <out>. A commit from before
# docs/visual-goldens.md's base-and-head comparison draws into
# ts/test/goldens/visual under UPDATE_GOLDENS=1; a later one into
# ts/test/visual/drawn.
set -euo pipefail
viewer="${1:?usage: draw.sh <report/viewer> <out>}" out="${2:?usage: draw.sh <report/viewer> <out>}"
drawn="$viewer/ts/test/visual/drawn" committed="$viewer/ts/test/goldens/visual"
rm -rf "$drawn" "$committed" "$out"
if [ ! -e "$viewer/ci/visual/draw.sh" ]; then mkdir -p "$committed"; fi
UPDATE_GOLDENS=1 "$viewer/ci/visual/run.sh"
mkdir -p "$out"
from="$drawn"
[ -d "$from" ] || from="$committed"
cp "$from"/*.png "$out"/
