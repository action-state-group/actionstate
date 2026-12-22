#!/usr/bin/env bash
# test-check-engine-assets.sh VERSION DIST -- check-engine-assets.sh passes on
# DIST (a release-build.sh output) and refuses a copy of it with an engine
# missing, unlisted, or built for another target.
set -euo pipefail

VERSION="${1:?release version}"
DIST=$(cd "${2:?release-build.sh output directory}" && pwd)
check="$(cd "$(dirname "$0")" && pwd)/check-engine-assets.sh"
if command -v sha256sum > /dev/null; then sum=(sha256sum); else sum=(shasum -a 256); fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
arm="capsule-engine-$VERSION-linux-arm64"

"$check" "$VERSION" "$DIST"

fresh() { rm -rf "$tmp/d"; mkdir "$tmp/d"; cp "$DIST"/capsule-engine-* "$DIST/SHA256SUMS" "$tmp/d/"; }
refused() { # refused WHAT MESSAGE
  if out=$("$check" "$VERSION" "$tmp/d" 2>&1); then echo "passed with $1" >&2; exit 1; fi
  grep -qF "$2" <<<"$out" || { echo "$1 refused for another reason: $out" >&2; exit 1; }
}

fresh; rm "$tmp/d/$arm"
refused "a missing engine" "$arm is missing"

fresh; grep -v " $arm\$" "$DIST/SHA256SUMS" > "$tmp/d/SHA256SUMS"
refused "an unlisted engine" "SHA256SUMS does not list $arm once"

fresh; cp "$DIST/capsule-engine-$VERSION-linux-amd64" "$tmp/d/$arm"
refused "a changed engine" "$arm does not match SHA256SUMS"

(cd "$tmp/d" && { grep -v " $arm\$" "$DIST/SHA256SUMS"; "${sum[@]}" "$arm"; } > SHA256SUMS)
refused "an amd64 binary under the arm64 name" "$arm is \""
echo "check-engine-assets.sh refuses each broken set"
