#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# scripts/runtime-states-version.sh <version> <runtime file>
#
# Exit 0 when the page runtime states `viewerVersion` <version> exactly. The
# runtime is minified (#1284), so the member is written `viewerVersion:"x.y.z",`;
# an unminified build writes `viewerVersion: "x.y.z",`. Both forms are matched
# as fixed strings, so a dot in the version stays a dot.
set -euo pipefail
[ "$#" = 2 ] || { echo "usage: scripts/runtime-states-version.sh <version> <runtime file>" >&2; exit 2; }
grep -Fq -e "viewerVersion: \"$1\"," -e "viewerVersion:\"$1\"," "$2"
