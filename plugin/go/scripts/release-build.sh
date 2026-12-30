#!/usr/bin/env bash
# release-build.sh VERSION COMMIT OUTDIR -- the one build command for the
# release assets of the eleven launchers (capsulectl-book, -deal, -actionstate,
# and the eight that were capsule-cli's: -contract, -discover, -map,
# -settlement, -judge, -calibration, -presentation, -result) and of
# capsule-engine, used
# by release.yml, CI's dry run and local rebuilds. VERSION is the module
# version (v1.2.3), the tag without its capsulectl/ prefix.
#
# Reproducible, as capsule-cli's: CGO off, -trimpath, no VCS stamping, empty
# build id, and only the versions injected. The same Go toolchain (go.mod's
# `go` line) and the same inputs give byte-identical assets. Each launcher
# embeds the capsulectl core it builds against (capsule-cli#326, design note
# section 4.2): cli.CLIVersion and cli.CLICommit are that core's release and
# commit, read from go.mod, and cli.PluginVersion and cli.PluginCommit are
# this release's. The handshake reports the first as core_version and the
# second as version. The launchers carry the same version: one tag, one
# release (evidencebook#610).
#
# The launchers are built in their own modules: capsulectl-book in report/go,
# capsulectl-deal and contract, discover, map, settlement in deal/go, judge and
# calibration in judge/go, presentation and result in internal/plugin, and
# capsulectl-actionstate in plugin/go (evidencebook#1293, #1917),
# each with `go -C`. All must resolve one capsulectl core, since every launcher carries the core version read here: check-core-pins.sh holds
# it, and this script runs it before building. RELEASE_BUILD_MODFILES, when set to a
# folder, names a replacement go.mod per module (plugin/go/go.mod, deal-go/go.mod,
# report-go/go.mod, what examples/ard/main_viewer.sh's viewer_modfiles writes), so
# a build against capsule-viewer's main leaves every manifest in the repository alone.
#
# Assets:
#   capsulectl-<name>-VERSION-OS-ARCH for each launcher, one per target
#     (RELEASE_BUILD_LAUNCHERS_ONLY=1 prints the launchers, one per line, and
#     builds nothing);
#   capsule-engine-VERSION-OS-ARCH, one per target: capsule-engine's command at
#     the module version go.mod's tool line resolves to, named with this
#     release's VERSION (evidencebook-skills#939);
#   standard-history-VERSION.tar.gz, the History card module's files, to unpack
#     beside the book launcher;
#   deal-skill-VERSION.tar.gz, the skills/deal tree;
#   admission-packs-VERSION.tar.gz, the compiled asg/ admission packs, and a
#     catalog.json of their catalog entries (digest and label) whose paths are
#     the archive's own (actionstate#2881);
#   deal-view-VERSION.tar.gz, the presentation modules' files as the core
#     reads them beside the deal launcher (capsulectl-deal.d/: capsule-viewer's
#     x-deal-v0 receipt scripts and stylesheets), the bytes the binary embeds and its handshake states;
#   actionstate-view-VERSION.tar.gz, the same for capsulectl-actionstate
#     (capsulectl-actionstate.d/rules-wording.json, actionstate#3002);
#   SHA256SUMS over all of them.
# Every archive is deterministic (sorted entries, fixed mtime, owner 0:0,
# gzip -n). It needs GNU tar: TAR names it, else `tar` when that is GNU tar,
# else `gtar` (macOS: brew install gnu-tar); anything else is refused before
# the build starts.
set -euo pipefail

LAUNCHERS=(capsulectl-book capsulectl-deal capsulectl-actionstate capsulectl-contract capsulectl-discover capsulectl-map
  capsulectl-settlement capsulectl-judge capsulectl-calibration capsulectl-presentation capsulectl-result)
if [ -n "${RELEASE_BUILD_LAUNCHERS_ONLY:-}" ]; then
  printf '%s\n' "${LAUNCHERS[@]}"
  exit 0
fi

VERSION="${1:?version, e.g. v0.1.0}"
COMMIT="${2:?full commit sha}"
OUT="${3:?output directory}"
# VERSION is the tag without its capsulectl/ prefix, or a development name such as
# examples/ard/setup.sh's main-<short sha>. It names every asset, so the tag form
# capsulectl/v1.2.3 (a slash) would build the launchers and fail at the first archive name
# ("standard-history-capsulectl/v1.2.3.tar.gz"); refuse it here instead.
if [[ ! "$VERSION" =~ ^[0-9A-Za-z][0-9A-Za-z._-]*$ ]]; then
  echo "release-build.sh: VERSION '$VERSION' names the assets, so it may hold only letters, digits, '.', '_' and '-'; for a tag capsulectl/vX.Y.Z pass vX.Y.Z (here: ${VERSION#capsulectl/})." >&2
  exit 2
fi
CORE=github.com/action-state-group/capsule-evidence/capsulectl
PKG=$CORE/cli
TARGETS=(linux/amd64 linux/arm64 darwin/arm64)
ENGINE=github.com/action-state-group/actionstate/engine/go/cmd/capsule-engine

# The archives need GNU tar's --format=gnu, --mode and --mtime options; macOS's
# tar is bsdtar, which refuses them at the first archive.
is_gnu_tar() { local v; v=$("$1" --version 2> /dev/null) && grep -q 'GNU tar' <<< "${v%%$'\n'*}"; }
if [ -n "${TAR:-}" ]; then
  if ! is_gnu_tar "$TAR"; then
    echo "release-build.sh: TAR=$TAR is not GNU tar, which the archives need." >&2
    echo "Unset TAR to let this script find GNU tar (tar, then gtar), or set TAR=gtar after: brew install gnu-tar (macOS)." >&2
    exit 1
  fi
elif is_gnu_tar tar; then TAR=tar
elif command -v gtar > /dev/null && is_gnu_tar gtar; then TAR=gtar
else
  echo "release-build.sh: GNU tar is needed for the archives, and neither tar nor gtar is GNU tar." >&2
  echo "On macOS: brew install gnu-tar (it installs gtar, which this script then finds)." >&2
  echo "On Linux: install your distribution's tar package." >&2
  exit 1
fi
# RELEASE_BUILD_TAR_ONLY=1 prints the tar it would use and builds nothing
# (scripts/test-release-build-tar.sh).
if [ -n "${RELEASE_BUILD_TAR_ONLY:-}" ]; then
  echo "$TAR"
  exit 0
fi

cd "$(dirname "$0")/.."
CAPSULECTL=$PWD
ROOT=$(cd ../.. && pwd)
# module_dir and module_modfile: where a launcher's module is and, under RELEASE_BUILD_MODFILES, its go.mod.
module_dir() {
  case "$1" in
    capsulectl-book) echo "$ROOT/report/go" ;;
    capsulectl-deal | capsulectl-contract | capsulectl-discover | capsulectl-map | capsulectl-settlement) echo "$ROOT/deal/go" ;;
    capsulectl-judge | capsulectl-calibration) echo "$ROOT/judge/go" ;;
    capsulectl-presentation | capsulectl-result) echo "$ROOT/internal/plugin" ;;
    *) echo "$CAPSULECTL" ;;
  esac
}
module_modfile() {  # a -modfile flag for the module in $1, or nothing
  [ -n "${RELEASE_BUILD_MODFILES:-}" ] || return 0
  case "$1" in
    "$ROOT/report/go") echo "-modfile=$RELEASE_BUILD_MODFILES/report-go/go.mod" ;;
    "$ROOT/deal/go") echo "-modfile=$RELEASE_BUILD_MODFILES/deal-go/go.mod" ;;
    "$ROOT/judge/go" | "$ROOT/internal/plugin") ;;  # no replacement: neither links the viewer
    *) echo "-modfile=$RELEASE_BUILD_MODFILES/capsulectl/go.mod" ;;
  esac
}
"$CAPSULECTL/scripts/check-core-pins.sh"
# A release tag is not built with a launcher on an older page runtime (actionstate#4103). Elsewhere it is a
# warning: a prepared release refreshes the runtime before report/viewer/go can be tagged and pinned.
if [ -z "${RELEASE_BUILD_MODFILES:-}" ] && ! "$CAPSULECTL/scripts/check-viewer-runtime.sh"; then
  case "${GITHUB_REF:-}" in
    refs/tags/actionstate/*) exit 1 ;;
    *) echo "::warning::a launcher builds pages with an older page runtime; a release tag would be refused" >&2 ;;
  esac
fi
core_flag=$(module_modfile "$CAPSULECTL")
core_version=$(go list ${core_flag:+"$core_flag"} -m -f '{{.Version}}' "$CORE")
core_commit=$(go mod download ${core_flag:+"$core_flag"} -json "$CORE@$core_version" | jq -er '.Origin.Hash')

mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
ldflags="-s -w -buildid= -X $PKG.CLIVersion=$core_version -X $PKG.CLICommit=$core_commit -X $PKG.PluginVersion=$VERSION -X $PKG.PluginCommit=$COMMIT"
for launcher in "${LAUNCHERS[@]}"; do
  dir=$(module_dir "$launcher")
  flag=$(module_modfile "$dir")
  for target in "${TARGETS[@]}"; do
    os=${target%/*} arch=${target#*/}
    GOOS=$os GOARCH=$arch CGO_ENABLED=0 go -C "$dir" build ${flag:+"$flag"} -trimpath -buildvcs=false \
      -ldflags "$ldflags" -o "$OUT/$launcher-$VERSION-$os-$arch" "./cmd/$launcher"
  done
done
engines=()
for target in "${TARGETS[@]}"; do
  os=${target%/*} arch=${target#*/}
  engines+=("capsule-engine-$VERSION-$os-$arch")
  GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build ${core_flag:+"$core_flag"} -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid=" -o "$OUT/capsule-engine-$VERSION-$os-$arch" "$ENGINE"
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# The History card module (capsuleviewer.standard-history/v0), unpacked into the
# plugin root beside capsulectl-book: standard-history-module/ holds the four
# files the handshake names, the bytes capsule-viewer's release bundle carries
# (report/go/internal/book/assets/standard-history, which SOURCE.txt names).
mkdir "$tmp/standard-history-module"
# The files are the ones the module's own handshake entry names.
files=()
history_assets=$ROOT/report/go/internal/book/assets/standard-history
while IFS= read -r f; do files+=("$f"); done < <(jq -r '.files[].path | sub("^standard-history-module/"; "")' "$history_assets/presentation.json")
for f in "${files[@]}"; do cp "$history_assets/$f" "$tmp/standard-history-module/"; done
(cd "$tmp" && { printf '%s\0' standard-history-module; for f in $(printf '%s\n' "${files[@]}" | LC_ALL=C sort); do printf '%s\0' "standard-history-module/$f"; done; } |
  "$TAR" --null --no-recursion -T - --format=gnu --owner=0 --group=0 --numeric-owner \
    --mode='u+rw,go=rX' --mtime='1970-01-01 00:00:00Z' -cf -) |
  gzip -n -9 >"$OUT/standard-history-$VERSION.tar.gz"

# The deal skill: the tree as committed, in a fixed order with fixed metadata.
(cd "$ROOT" && git ls-files -z skills/deal) | LC_ALL=C sort -z |
  "$TAR" -C "$ROOT" --null -T - --format=gnu --owner=0 --group=0 --numeric-owner \
    --mode='u+rw,go=rX' --mtime='1970-01-01 00:00:00Z' -cf - |
  gzip -n -9 >"$OUT/deal-skill-$VERSION.tar.gz"

# The published admission packs (no demo/ pack), with their catalog entries: each
# entry's paths are rewritten to the folder the archive holds, and the sources,
# which are not shipped, are left out.
mkdir "$tmp/admission-packs"
jq '{catalog, packs: [.packs[] | select(.scope == "admission" and (.id | startswith("asg/")))]}' \
  "$ROOT/packs/catalog.json" >"$tmp/admission-packs.json"
while IFS= read -r path; do
  mkdir "$tmp/admission-packs/${path##*/}"
  cp "$ROOT/$path/compiled/pack-definition.json" "$tmp/admission-packs/${path##*/}/"
done < <(jq -r '.packs[].path' "$tmp/admission-packs.json")
jq '.packs |= map((.path | split("/") | last) as $d | del(.source) | .path = $d | .compiled = $d)' \
  "$tmp/admission-packs.json" >"$tmp/admission-packs/catalog.json"
(cd "$tmp" && find admission-packs -print0 | LC_ALL=C sort -z |
  "$TAR" --null --no-recursion -T - --format=gnu --owner=0 --group=0 --numeric-owner \
    --mode='u+rw,go=rX' --mtime='1970-01-01 00:00:00Z' -cf -) |
  gzip -n -9 >"$OUT/admission-packs-$VERSION.tar.gz"

# The presentation modules, unpacked into the plugin root beside
# capsulectl-deal: the files its handshake states, written from the bytes the
# binary embeds (deal/go/scripts/dealviewfiles).
mkdir "$tmp/capsulectl-deal.d"
deal_dir=$(module_dir capsulectl-deal)
deal_flag=$(module_modfile "$deal_dir")
go -C "$deal_dir" run ${deal_flag:+"$deal_flag"} ./scripts/dealviewfiles "$tmp/capsulectl-deal.d"
(cd "$tmp" && { printf '%s\0' capsulectl-deal.d; for f in $(cd capsulectl-deal.d && ls | LC_ALL=C sort); do printf '%s\0' "capsulectl-deal.d/$f"; done; } |
  "$TAR" --null --no-recursion -T - --format=gnu --owner=0 --group=0 --numeric-owner \
    --mode='u+rw,go=rX' --mtime='1970-01-01 00:00:00Z' -cf -) |
  gzip -n -9 >"$OUT/deal-view-$VERSION.tar.gz"

# capsulectl-actionstate's presentation module, unpacked the same way beside that launcher (actionstate#3002): the
# build host's launcher writes it beside itself from the bytes it embeds, as `presentation install` does for a user.
mkdir "$tmp/actionstate-view"
actionstate_dir=$(module_dir capsulectl-actionstate)
actionstate_flag=$(module_modfile "$actionstate_dir")
go -C "$actionstate_dir" build ${actionstate_flag:+"$actionstate_flag"} -o "$tmp/actionstate-view/capsulectl-actionstate" ./cmd/capsulectl-actionstate
"$tmp/actionstate-view/capsulectl-actionstate" presentation install >/dev/null
(cd "$tmp/actionstate-view" && { printf '%s\0' capsulectl-actionstate.d; for f in $(cd capsulectl-actionstate.d && ls | LC_ALL=C sort); do printf '%s\0' "capsulectl-actionstate.d/$f"; done; } |
  "$TAR" --null --no-recursion -T - --format=gnu --owner=0 --group=0 --numeric-owner \
    --mode='u+rw,go=rX' --mtime='1970-01-01 00:00:00Z' -cf -) |
  gzip -n -9 >"$OUT/actionstate-view-$VERSION.tar.gz"

cd "$OUT"
launcher_assets=()
for launcher in "${LAUNCHERS[@]}"; do
  for target in "${TARGETS[@]}"; do launcher_assets+=("$launcher-$VERSION-${target%/*}-${target#*/}"); done
done
assets=("${launcher_assets[@]}" "${engines[@]}" standard-history-"$VERSION".tar.gz deal-skill-"$VERSION".tar.gz deal-view-"$VERSION".tar.gz actionstate-view-"$VERSION".tar.gz admission-packs-"$VERSION".tar.gz)
if command -v sha256sum >/dev/null; then
  sha256sum "${assets[@]}" > SHA256SUMS
else
  shasum -a 256 "${assets[@]}" > SHA256SUMS
fi
cat SHA256SUMS
