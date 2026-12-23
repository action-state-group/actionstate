#!/usr/bin/env bash
# test-check-admission-packs-archive.sh VERSION DIST -- check-admission-packs-archive.sh
# passes on DIST (a release-build.sh output) and refuses a copy of it whose
# archive has another member, a kept repository path, or changed pack bytes.
set -euo pipefail

VERSION="${1:?release version}"
DIST=$(cd "${2:?release-build.sh output directory}" && pwd)
check="$(cd "$(dirname "$0")" && pwd)/check-admission-packs-archive.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
name="admission-packs-$VERSION.tar.gz"

"$check" "$VERSION" "$DIST"

fresh() {
  rm -rf "$tmp/d" "$tmp/x"
  mkdir -p "$tmp/d" "$tmp/x"
  cp "$DIST"/capsule-engine-* "$tmp/d/"
  tar -xzf "$DIST/$name" -C "$tmp/x"
}
refused() { # refused WHAT MESSAGE TOP-LEVEL-MEMBERS...
  local what=$1 message=$2 out
  shift 2
  COPYFILE_DISABLE=1 tar -czf "$tmp/d/$name" -C "$tmp/x" "$@"
  if out=$("$check" "$VERSION" "$tmp/d" 2>&1); then echo "passed with $what" >&2; exit 1; fi
  grep -qF "$message" <<<"$out" || { echo "$what refused for another reason: $out" >&2; exit 1; }
  echo "refused: $what"
}
first=admission-baseline

fresh; mkdir -p "$tmp/x/demo"; echo '{}' > "$tmp/x/demo/pack-definition.json"
refused "a demo/ pack beside the folder" "members are not the expected ones" admission-packs demo

fresh; jq --arg d "$first" '(.packs[] | select(.compiled == $d) | .path) = "packs/" + $d' "$tmp/x/admission-packs/catalog.json" > "$tmp/c"
cp "$tmp/c" "$tmp/x/admission-packs/catalog.json"
refused "a repository path kept" "not the repository's entries" admission-packs

fresh; echo INVALID >> "$tmp/x/admission-packs/catalog.json"
refused "a catalog that is not JSON" "is not JSON" admission-packs

fresh; echo ' ' >> "$tmp/x/admission-packs/$first/pack-definition.json"
refused "changed pack bytes" "differs from the repository's compiled pack" admission-packs
