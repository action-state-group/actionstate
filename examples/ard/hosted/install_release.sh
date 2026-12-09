#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Install what a hosted seller image needs, the way demo/ard/setup.sh installs it for a guest: the newest capsulectl release
# that both capsule-cli and evidencebook published (scripts/latest_release.sh), each file checked against its release's
# SHA256SUMS, the capsule-engine asset of that same release (evidencebook's capsulectl/vX.Y.Z, the one setup.sh installs for a
# guest), and the evidencebook checkout at the commit of that release's tag. Writes ~/ard-hosted-build (what /build.json
# reports): the versions and commits, the engine asset and its digest (and the demo commit this image was built from,
# DEMO_SHA), nothing else.
# Usage: DEMO_SHA=<sha> install_release.sh <latest_release.sh>
set -euo pipefail
LATEST=$1
. "$LATEST"
resolve_latest_capsulectl
V=$CAPSULECTL_VERSION
case "$(uname -m)" in  # Cloud Run runs amd64; a laptop build (Colima) is arm64: the release has both
  x86_64) PLATFORM=linux-amd64 ;;
  aarch64|arm64) PLATFORM=linux-arm64 ;;
  *) echo "no capsulectl release for $(uname -m)" >&2; exit 1 ;;
esac
BIN="$HOME/.local/bin" PLUGINS="$HOME/.local/lib/capsulectl/plugins" D=$(mktemp -d)
mkdir -p "$BIN" "$PLUGINS"
fetch() {  # fetch <url> <file>...: each file checked against that release's SHA256SUMS
  local url=$1 f line; shift
  curl -fsSL -o "$D/SHA256SUMS" "$url/SHA256SUMS"
  for f in "$@"; do
    curl -fsSL -o "$D/$f" "$url/$f"
    line=$(awk -v f="$f" '$2 == f && $1 ~ /^[0-9a-f]+$/ && length($1) == 64' "$D/SHA256SUMS")
    [ -n "$line" ] || { echo "$f is not in $url/SHA256SUMS" >&2; exit 1; }
    (cd "$D" && printf '%s\n' "$line" | sha256sum -c -)
  done
}
fetch "$ORG/capsule-cli/releases/download/$V" "capsulectl-$V-$PLATFORM"
fetch "$ORG/evidencebook/releases/download/capsulectl/$V" "capsulectl-book-$V-$PLATFORM" "capsulectl-deal-$V-$PLATFORM" \
  "standard-history-$V.tar.gz" "deal-view-$V.tar.gz" "capsule-engine-$V-$PLATFORM"
chmod 0755 "$D/capsulectl-book-$V-$PLATFORM" "$D/capsulectl-deal-$V-$PLATFORM"  # curl leaves a download unexecutable
install -m 0755 "$D/capsulectl-$V-$PLATFORM" "$BIN/capsulectl"
install -m 0755 "$D/capsule-engine-$V-$PLATFORM" "$BIN/capsule-engine"
tar -xzf "$D/standard-history-$V.tar.gz" -C "$PLUGINS"
tar -xzf "$D/deal-view-$V.tar.gz" -C "$PLUGINS"
"$BIN/capsulectl" plugin install "$D/capsulectl-book-$V-$PLATFORM"
"$BIN/capsulectl" plugin install "$D/capsulectl-deal-$V-$PLATFORM"
git clone -q "$ORG/evidencebook" "$HOME/evidencebook"
git -C "$HOME/evidencebook" checkout -q --detach "$EVIDENCEBOOK_COMMIT"
{ echo "evidencebook-skills: ${DEMO_SHA:-unknown}"; echo "capsulectl: $V"; echo "capsule-cli: $CAPSULE_CLI_COMMIT"; echo "evidencebook: $EVIDENCEBOOK_COMMIT"
  echo "capsule-engine: capsule-engine-$V-$PLATFORM $(sha256sum "$BIN/capsule-engine" | cut -d' ' -f1)"; } > "$HOME/ard-hosted-build"
