#!/usr/bin/env bash
# check-engine-assets.sh VERSION DIST -- DIST holds capsule-engine for every
# release target: the file, one SHA256SUMS line that matches it, and a binary
# built for that target from the capsule-engine/go version go.mod requires.
# Run by CI's release dry run and the release.
set -euo pipefail

VERSION="${1:?release version, e.g. v0.1.0}"
DIST="${2:?release-build.sh output directory}"
MODULE=github.com/action-state-group/actionstate/engine/go
TARGETS=(linux-amd64 linux-arm64 darwin-arm64)
if command -v sha256sum > /dev/null; then sum=(sha256sum); else sum=(shasum -a 256); fi

DIST=$(cd "$DIST" && pwd)
cd "$(dirname "$0")/.."
want=$(go list -m -f '{{.Version}}' "$MODULE")

for target in "${TARGETS[@]}"; do
  name="capsule-engine-$VERSION-$target"
  test -f "$DIST/$name" || { echo "$name is missing" >&2; exit 1; }
  line=$(awk -v n="$name" '$2 == n' "$DIST/SHA256SUMS")
  test "$(grep -c . <<<"$line")" = 1 || { echo "SHA256SUMS does not list $name once" >&2; exit 1; }
  test "$(cd "$DIST" && "${sum[@]}" "$name")" = "$line" || { echo "$name does not match SHA256SUMS" >&2; exit 1; }
  info=$(go version -m -json "$DIST/$name")
  got=$(jq -r '[.Path, .Main.Path, .Main.Version, ([.Settings[] | select(.Key == "GOOS" or .Key == "GOARCH")] | sort_by(.Key) | reverse | map(.Value) | join("-"))] | join(" ")' <<<"$info")
  expected="$MODULE/cmd/capsule-engine $MODULE $want $target"
  test "$got" = "$expected" || { echo "$name is \"$got\", not \"$expected\"" >&2; exit 1; }
done
echo "$DIST holds capsule-engine $want for ${TARGETS[*]}"
