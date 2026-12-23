#!/usr/bin/env bash
# check-admission-packs-archive.sh VERSION DIST -- the release's admission packs
# (release-build.sh, actionstate#2881): the archive holds exactly the asg/
# admission packs of packs/catalog.json, each with the repository's compiled
# bytes and the label `example`, and the release's capsule-engine accepts each
# one with its listed definition_digest. Runs the engine of this machine's target.
set -euo pipefail

VERSION="${1:?release version}"
DIST=$(cd "${2:?release-build.sh output directory}" && pwd)
ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
engine="$DIST/capsule-engine-$VERSION-$(go env GOOS)-$(go env GOARCH)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tar -xzf "$DIST/admission-packs-$VERSION.tar.gz" -C "$tmp"
packs=$tmp/admission-packs
fail() { echo "admission-packs: $1" >&2; exit 1; }

want=$(jq -r '.packs[] | select(.scope == "admission" and (.id | startswith("asg/"))) | "\(.id) \(.definition_digest)"' "$ROOT/packs/catalog.json" | sort)
[[ -n "$want" ]] || fail "packs/catalog.json lists no asg/ admission pack"
[[ "$(jq -r '.packs[] | "\(.id) \(.definition_digest)"' "$packs/catalog.json" | sort)" == "$want" ]] || fail "the catalog does not list exactly them"
jq -e 'all(.packs[]; .label == "example")' "$packs/catalog.json" > /dev/null || fail "a pack is not labelled example"
files=$( (cd "$packs" && find . -type f) | sort)
[[ "$files" == "$( { echo ./catalog.json; jq -r '.packs[] | "./\(.compiled)/pack-definition.json"' "$packs/catalog.json"; } | sort)" ]] ||
  fail "the archive holds other files: $files"
while read -r id dir digest; do
  source=$(jq -r --arg id "$id" '.packs[] | select(.id == $id) | .compiled' "$ROOT/packs/catalog.json")
  cmp "$packs/$dir/pack-definition.json" "$ROOT/$source/pack-definition.json" || fail "$id differs from the repository's compiled pack"
  "$engine" admission validate --pack "$packs/$dir/pack-definition.json" --pack-id "$id" --digest "$digest" > /dev/null ||
    fail "capsule-engine refuses $id"
done < <(jq -r '.packs[] | "\(.id) \(.compiled) \(.definition_digest)"' "$packs/catalog.json")
echo "admission-packs: $(jq '.packs | length' "$packs/catalog.json") packs"
