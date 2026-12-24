#!/usr/bin/env bash
# test-check-deal-view-archive.sh BINARY ARCHIVE -- check-deal-view-archive.sh
# refuses an archive with a file the handshake states left out, changed or
# added (actionstate#3002: a release without rules-wording.json).
set -euo pipefail

BIN="${1:?plugin binary}"
ARCHIVE="${2:?NAME-view-VERSION.tar.gz}"
check="$(cd "$(dirname "$0")" && pwd)/check-deal-view-archive.sh"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

refused() { # label: repack $dir/tree and expect a refusal
  tar -czf "$dir/bad.tar.gz" -C "$dir/tree" .
  if "$check" "$BIN" "$dir/bad.tar.gz" >/dev/null 2>&1; then
    echo "not ok: the check passed an archive $1"
    exit 1
  fi
  echo "ok: an archive $1 is refused"
}
unpack() { rm -rf "$dir/tree" && mkdir "$dir/tree" && tar -xzf "$ARCHIVE" -C "$dir/tree"; }

unpack
one=$(cd "$dir/tree" && find . -type f | LC_ALL=C sort | head -1)
rm "$dir/tree/$one"
refused "with ${one#./} left out"
unpack
echo x >>"$dir/tree/$one"
refused "with ${one#./} changed"
unpack
echo x >"$dir/tree/extra"
refused "with an extra file"
