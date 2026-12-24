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
rm -rf "$drawn" "$out"
# Only a harness from before this one wrote the folder of committed pictures,
# and it is only ever run in a scratch checkout of an older commit.
if [ ! -e "$viewer/ci/visual/draw.sh" ]; then
  rm -rf "$committed"
  mkdir -p "$committed"
fi
status=0
UPDATE_GOLDENS=1 "$viewer/ci/visual/run.sh" || status=$?
# What was drawn is kept even when a case failed: it is what shows why.
mkdir -p "$out"
# The older folder only for the harness that writes it: in a newer checkout it
# may still hold committed pictures, which are no drawing of this run.
from="$drawn"
[ -e "$viewer/ci/visual/draw.sh" ] || [ -d "$drawn" ] || from="$committed"
cp "$from"/*.png "$out"/ || [ "$status" -ne 0 ]
exit "$status"
