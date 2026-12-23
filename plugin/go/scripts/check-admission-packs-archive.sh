#!/usr/bin/env bash
# check-admission-packs-archive.sh VERSION DIST -- the release's admission packs
# (release-build.sh, actionstate#2881): the archive holds exactly the asg/
# admission packs of packs/catalog.json, each with the repository's compiled
# bytes and the label `example`, their catalog entries with the archive's own
# paths, and nothing else; the release's capsule-engine accepts each one with its
# listed definition_digest. Runs the engine of this machine's target.
set -euo pipefail

VERSION="${1:?release version}"
DIST=$(cd "${2:?release-build.sh output directory}" && pwd)
ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
engine="$DIST/capsule-engine-$VERSION-$(go env GOOS)-$(go env GOARCH)"
archive="$DIST/admission-packs-$VERSION.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() { echo "admission-packs: $1" >&2; exit 1; }
# The repository's entries, as the archive must state them.
shipped='.packs[] | select(.scope == "admission" and (.id | startswith("asg/")))'
want=$(jq -S "{catalog, packs: [$shipped | (.path | split(\"/\") | last) as \$d | del(.source) | .path = \$d | .compiled = \$d]}" "$ROOT/packs/catalog.json")
jq -e '(.packs | length) > 0 and all(.packs[]; .label == "example")' <<<"$want" > /dev/null ||
  fail "packs/catalog.json lists no asg/ admission pack, or one not labelled example"

# The members, before anything is unpacked: exactly these folders and files.
members=$( { printf '%s\n' admission-packs/ admission-packs/catalog.json
  jq -r '.packs[] | "admission-packs/\(.path)/", "admission-packs/\(.path)/pack-definition.json"' <<<"$want"; } | LC_ALL=C sort)
got=$(tar -tzf "$archive" | LC_ALL=C sort)
[[ "$got" == "$members" ]] || fail "the archive's members are not the expected ones: $got"
! tar -tvzf "$archive" | grep -qv '^[d-]' || fail "the archive holds a member that is neither a file nor a folder"

tar -xzf "$archive" -C "$tmp"
packs=$tmp/admission-packs
stated=$(jq -S . "$packs/catalog.json") || fail "the archive's catalog.json is not JSON"
[[ "$stated" == "$want" ]] || fail "the archive's catalog.json is not the repository's entries"
while read -r id dir digest; do
  source=$(jq -r --arg id "$id" '.packs[] | select(.id == $id) | .compiled' "$ROOT/packs/catalog.json")
  cmp "$packs/$dir/pack-definition.json" "$ROOT/$source/pack-definition.json" || fail "$id differs from the repository's compiled pack"
  "$engine" admission validate --pack "$packs/$dir/pack-definition.json" --pack-id "$id" --digest "$digest" > /dev/null ||
    fail "capsule-engine refuses $id"
done < <(jq -r '.packs[] | "\(.id) \(.compiled) \(.definition_digest)"' <<<"$want")
echo "admission-packs: $(jq '.packs | length' <<<"$want") packs"
