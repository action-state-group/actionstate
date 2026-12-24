#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Install what a hosted seller image needs, the way examples/ard/setup.sh installs it for a guest, from the one release set
# examples/release-set.pin names (evidencebook-skills#1150): capsulectl, the launchers the set lists and the views and capsule-engine, each
# file checked against the digest the set lists, and the evidencebook checkout at the set's capsulectl commit. Writes
# ~/ard-hosted-build (what /build.json reports): the set (number and manifest digest), the versions and commits, the engine
# asset and its digest, and the demo commit this image was built from (DEMO_SHA), nothing else.
# Usage: DEMO_SHA=<sha> install_release.sh <repository root>
set -euo pipefail
RS_ROOT=$1
# GitHub rate-limits downloads (429) and one refusal failed a whole build: every download here, release_set.sh's too,
# is tried again after a pause.
curl() { command curl --retry 5 --retry-delay 20 "$@"; }
ORG=${ORG:-https://github.com/action-state-group}
# shellcheck source=/dev/null
. "$RS_ROOT/examples/ard/release_set.sh"
D=$(mktemp -d)
rs_pinned "$D/release-set.json"
TAG=$(rs_get "$D/release-set.json" components.capsulectl.tag)
V=${TAG##*/}
case $TAG in  # a company release is actionstate/vX.Y.Z, an older one capsulectl/vX.Y.Z
  actionstate/*) REL="$ORG/actionstate/releases/download/$TAG" ;;
  capsulectl/*) REL="$ORG/evidencebook/releases/download/$TAG" ;;
  *) echo "the release set names an unknown capsulectl tag $TAG" >&2; exit 1 ;;
esac
# The capsulectl core: from set 6 its own release, capsule-evidence's capsulectl/vX.Y.Z, listed as capsule-evidence-capsulectl; before,
# capsule-cli's release of the same number (docs/RELEASE-SET.md). The set decides which, and the digest is the set's either way.
# One rule, the workflow's too (hosted-sellers-deploy.yml, resolve): the set carries the core's own entry or it does not. A set that does
# is read whole, and a missing tag, commit or digest stops the build; one that does not keeps capsule-cli's.
if python3 -I -c 'import json,sys; sys.exit("capsule-evidence-capsulectl" not in json.load(open(sys.argv[1]))["components"])' "$D/release-set.json"; then
  CORE=capsule-evidence-capsulectl
  CORE_TAG=$(rs_get "$D/release-set.json" components.capsule-evidence-capsulectl.tag)
  CORE_V=${CORE_TAG#capsulectl/} CORE_URL="$ORG/capsule-evidence/releases/download/$CORE_TAG"
else
  CORE=capsule-cli CORE_V=$V CORE_URL="$ORG/capsule-cli/releases/download/$V"
fi
CORE_COMMIT=$(rs_get "$D/release-set.json" "components.$CORE.commit")
EVIDENCEBOOK_COMMIT=$(rs_get "$D/release-set.json" components.capsulectl.commit)
case "$(uname -m)" in  # Cloud Run runs amd64; a laptop build (Colima) is arm64: the release has both
  x86_64) PLATFORM=linux-amd64 ;;
  aarch64|arm64) PLATFORM=linux-arm64 ;;
  *) echo "no capsulectl release for $(uname -m)" >&2; exit 1 ;;
esac
BIN="$HOME/.local/bin" PLUGINS="$HOME/.local/lib/capsulectl/plugins"
mkdir -p "$BIN" "$PLUGINS"
fetch() {  # fetch <url> <component> <file>...: each file checked against the digest the set lists for it
  local url=$1 component=$2 f want; shift 2
  for f in "$@"; do
    curl -fsSL -o "$D/$f" "$url/$f"
    want=$(python3 -I -c 'import json,sys
print(json.load(open(sys.argv[1]))["components"][sys.argv[2]]["assets"][sys.argv[3]])' "$D/release-set.json" "$component" "$f") \
      || { echo "the release set lists no $f" >&2; exit 1; }
    (cd "$D" && printf '%s  %s\n' "$want" "$f" | sha256sum -c -)
  done
}
fetch "$CORE_URL" "$CORE" "capsulectl-$CORE_V-$PLATFORM"
# A company set lists every launcher (judge and the others that were capsule-cli's too, actionstate#2456): install each one it
# lists for this platform. An older set has the book and deal plugins only.
LAUNCHERS=(book deal)
case $TAG in actionstate/*)
  names=$(python3 -I -c 'import json,re,sys
assets = json.load(open(sys.argv[1]))["components"]["capsulectl"]["assets"]
pat = re.compile("capsulectl-([a-z]+)-" + re.escape(sys.argv[2] + "-" + sys.argv[3]) + "$")
names = sorted(m.group(1) for m in map(pat.match, assets) if m)
if not names:
    sys.exit("the release set lists no launcher for " + sys.argv[3])
print(" ".join(names))' "$D/release-set.json" "$V" "$PLATFORM")  # a failure here stops the build: no image without them
  read -ra LAUNCHERS <<<"$names" ;;
esac
PLUGIN_FILES=()
for p in "${LAUNCHERS[@]}"; do PLUGIN_FILES+=("capsulectl-$p-$V-$PLATFORM"); done
fetch "$REL" capsulectl "${PLUGIN_FILES[@]}" "standard-history-$V.tar.gz" "deal-view-$V.tar.gz" "capsule-engine-$V-$PLATFORM"
for f in "${PLUGIN_FILES[@]}"; do chmod 0755 "$D/$f"; done  # curl leaves a download unexecutable
install -m 0755 "$D/capsulectl-$CORE_V-$PLATFORM" "$BIN/capsulectl"
install -m 0755 "$D/capsule-engine-$V-$PLATFORM" "$BIN/capsule-engine"
tar -xzf "$D/standard-history-$V.tar.gz" -C "$PLUGINS"
tar -xzf "$D/deal-view-$V.tar.gz" -C "$PLUGINS"
for f in "${PLUGIN_FILES[@]}"; do "$BIN/capsulectl" plugin install "$D/$f"; done
# That one commit and no history: the whole clone was 2.1 GB of the image (evidencebook#1744).
git init -q "$HOME/evidencebook"
git -C "$HOME/evidencebook" remote add origin "$ORG/evidencebook"
for try in 1 2 3 4 5; do
  git -C "$HOME/evidencebook" fetch -q --depth 1 origin "$EVIDENCEBOOK_COMMIT" && break
  [ "$try" != 5 ] || { echo "could not fetch evidencebook $EVIDENCEBOOK_COMMIT" >&2; exit 1; }
  sleep 20
done
git -C "$HOME/evidencebook" checkout -q --detach FETCH_HEAD
{ echo "evidencebook-skills: ${DEMO_SHA:-unknown}"; echo "release-set: $(rs_pin release_set) $(rs_pin manifest_sha256)"; echo "capsulectl: $V"; echo "$CORE: $CORE_COMMIT"; echo "evidencebook: $EVIDENCEBOOK_COMMIT"
  echo "capsule-engine: capsule-engine-$V-$PLATFORM $(sha256sum "$BIN/capsule-engine" | cut -d' ' -f1)"; } > "$HOME/ard-hosted-build"
