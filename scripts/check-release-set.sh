#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# check-release-set.sh [--artifacts FILE...] -- evidencebook against the release set it pins (release-set.pin,
# docs/RELEASE-SET.md). The manifest is read from that set's release, never from the checkout, and the checker refuses
# it unless its digest is the pinned one. Without --artifacts it checks the pins (go.mod and install files); with it,
# the built binaries. Needs python3, go and gh (GH_TOKEN, and GITHUB_TOKEN for the checker's own reads).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
files=()
if [ "${1:-}" = --artifacts ]; then
  shift
  [ $# -gt 0 ] || { echo "--artifacts names no file" >&2; exit 2; }
  files=("$@")
elif [ $# -gt 0 ]; then
  echo "usage: $0 [--artifacts FILE...]" >&2
  exit 2
fi

set_number=$(sed -n 's/^release_set=\([0-9][0-9]*\)$/\1/p' "$root/release-set.pin")
[ -n "$set_number" ] || { echo "release-set.pin names no release set" >&2; exit 2; }
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
gh release download "release-set/v$set_number" --repo action-state-group/actionstate --pattern release-set.json --dir "$dir" \
  || { echo "cannot read the manifest of release-set/v$set_number" >&2; exit 2; }

if [ ${#files[@]} -eq 0 ]; then
  python3 "$root/scripts/release_set_drift.py" pins "$dir/release-set.json" "$root/release-set-pins.json" --root "$root"
else
  python3 "$root/scripts/release_set_drift.py" artifacts "$dir/release-set.json" "${files[@]}" \
    --pins "$root/release-set-pins.json" --root "$root"
fi
