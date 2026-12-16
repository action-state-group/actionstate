#!/usr/bin/env bash
# release-core-assets.sh VERSION DIST -- add the capsulectl core and the result
# and presentation launchers to the one release (evidencebook#895 item 4,
# evidencebook#1950).
#
# A person installs one capsulectl release: the core, the book, deal, result,
# presentation and actionstate plugins, one SHA256SUMS. None of these is rebuilt
# here besides the launchers release-build.sh builds:
#   - the core is capsule-evidence's published capsulectl release at the module
#     version capsulectl/go.mod requires (tag capsulectl/vX.Y.Z, built by its
#     capsulectl-release.yml);
#   - capsulectl-result and capsulectl-presentation are capsule-cli's published
#     release at the capsule-cli version go.mod requires.
# Their published binaries are checked and carried unchanged, so their digests are
# the ones their owners published and their own attestations still verify them.
# The launchers stay plugins; nothing is compiled into the core.
#
# VERSION is this release's own version (the launchers in DIST are named with
# it). It does not have to equal the core's: the release set and this script check
# the core pin instead (Steven's ruling u1669): every launcher's handshake must
# report the core's version as core_version.
# DIST holds release-build.sh's output. The script:
#   1. downloads the core binaries and bundle, and the result and presentation
#      binaries and bundle, each into a folder of its own, and checks them against
#      their lines of their release's SHA256SUMS (those lists never touch DIST's);
#   2. verifies each binary's build attestation with its release's bundle, bound
#      to the owner's release workflow, tag and the commit go.mod resolves;
#   3. runs the core for this machine: it must report that version and commit, and
#      every launcher for this machine (DIST's and the carried ones) must report
#      exactly the core's version as core_version, and install with no mismatch;
#   4. copies the binaries and the bundles into DIST and adds their lines to
#      DIST/SHA256SUMS.
# Run it after the plugins' own attestation, whose subjects name only the
# plugins' assets. Needs gh (GH_TOKEN for the download) and jq.
set -euo pipefail

VERSION="${1:?release version, e.g. v0.1.0}"
DIST="${2:?release-build.sh output directory}"
CORE=github.com/action-state-group/capsule-evidence/capsulectl
CORE_REPO=action-state-group/capsule-evidence
CORE_SIGNER=".github/workflows/capsulectl-release.yml"
CLI=github.com/action-state-group/capsule-cli
CLI_REPO=action-state-group/capsule-cli
CLI_SIGNER=".github/workflows/release.yml"
CLI_LAUNCHERS=(capsulectl-result capsulectl-presentation)
TARGETS=(linux-amd64 linux-arm64 darwin-arm64)
sha256() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }

DIST=$(cd "$DIST" && pwd)
cd "$(dirname "$0")/.."

# release_commit MODULE VERSION: the commit a Go module version was built from.
release_commit() {
  local commit
  commit=$(go mod download -json "$1@$2" | jq -r '.Origin.Hash // empty')
  test -n "$commit" || { echo "no commit for $1@$2" >&2; exit 1; }
  echo "$commit"
}

# fetch REPO TAG DIR PATTERN...: download the named files of a published release.
fetch() {
  local repo=$1 tag=$2 dir=$3 args=() p draft
  shift 3
  draft=$(gh release view "$tag" --repo "$repo" --json isDraft --jq .isDraft) \
    || { echo "$repo has no release $tag" >&2; exit 1; }
  test "$draft" = false || { echo "$repo $tag is not published" >&2; exit 1; }
  for p in "$@"; do args+=(--pattern "$p"); done
  gh release download "$tag" --repo "$repo" --dir "$dir" --pattern SHA256SUMS "${args[@]}"
}

# check_sums DIR LABEL NAME...: each NAME is a file in DIR and appears exactly once in
# DIR/SHA256SUMS, and its digest matches. The release also lists binaries that are not
# downloaded, so only the named lines are checked.
check_sums() {
  local dir=$1 label=$2 name
  shift 2
  for name in "$@"; do
    test -f "$dir/$name" || { echo "$label has no $name" >&2; exit 1; }
  done
  awk -v names="$*" '
    BEGIN { n = split(names, list, " "); for (i = 1; i <= n; i++) want[list[i]] = 0 }
    $2 in want { want[$2]++; print }
    END { for (name in want) if (want[name] != 1) exit 1 }
  ' "$dir/SHA256SUMS" > "$dir/checked.sums" \
    || { echo "$label's SHA256SUMS does not list each of its files once" >&2; exit 1; }
  (cd "$dir" && sha256 -c checked.sums) \
    || { echo "$label's files do not match its SHA256SUMS" >&2; exit 1; }
}

# attest FILE BUNDLE REPO SIGNER REF COMMIT
attest() {
  gh attestation verify "$1" --bundle "$2" --repo "$3" --signer-workflow "$3/$4" \
    --source-ref "$5" --source-digest "$6" > /dev/null \
    || { echo "$(basename "$1"): no build attestation from $3 at $5 ($6)" >&2; exit 1; }
}

core_version=$(go list -m -f '{{.Version}}' "$CORE")
core_commit=$(release_commit "$CORE" "$core_version")
cli_version=$(go list -m -f '{{.Version}}' "$CLI")
cli_commit=$(release_commit "$CLI" "$cli_version")

core_dir=$(mktemp -d)
cli_dir=$(mktemp -d)
trap 'rm -rf "$core_dir" "$cli_dir"' EXIT

core_tag="capsulectl/$core_version"
core_bundle="capsulectl-$core_version.sigstore.json"
core_files=("$core_bundle")
for target in "${TARGETS[@]}"; do core_files+=("capsulectl-$core_version-$target"); done
fetch "$CORE_REPO" "$core_tag" "$core_dir" "${core_files[@]}"
check_sums "$core_dir" "capsule-evidence $core_tag" "${core_files[@]}"
for target in "${TARGETS[@]}"; do
  attest "$core_dir/capsulectl-$core_version-$target" "$core_dir/$core_bundle" "$CORE_REPO" "$CORE_SIGNER" \
    "refs/tags/$core_tag" "$core_commit"
done

# capsule-cli's bundle is named for the core it built (capsulectl-VERSION.sigstore.json);
# it is carried as capsulectl-plugins-VERSION.sigstore.json so that it cannot share a
# name with the core's bundle when the two versions are equal.
cli_bundle="capsulectl-$cli_version.sigstore.json"
cli_files=("$cli_bundle")
for launcher in "${CLI_LAUNCHERS[@]}"; do
  for target in "${TARGETS[@]}"; do cli_files+=("$launcher-$cli_version-$target"); done
done
fetch "$CLI_REPO" "$cli_version" "$cli_dir" "${cli_files[@]}"
check_sums "$cli_dir" "capsule-cli $cli_version" "${cli_files[@]}"
for launcher in "${CLI_LAUNCHERS[@]}"; do
  for target in "${TARGETS[@]}"; do
    attest "$cli_dir/$launcher-$cli_version-$target" "$cli_dir/$cli_bundle" "$CLI_REPO" "$CLI_SIGNER" \
      "refs/tags/$cli_version" "$cli_commit"
  done
done

host="$(go env GOHOSTOS)-$(go env GOHOSTARCH)"
core_bin="$core_dir/capsulectl-$core_version-$host"
if [ -f "$core_bin" ]; then
  chmod +x "$core_bin"
  got=$("$core_bin" --version)
  want="capsulectl $core_version (commit $core_commit)"
  test "$got" = "$want" || { echo "the core reports \"$got\", not \"$want\"" >&2; exit 1; }
  launchers=()
  for launcher in capsulectl-book capsulectl-deal capsulectl-actionstate; do
    launchers+=("$DIST/$launcher-$VERSION-$host")
  done
  for launcher in "${CLI_LAUNCHERS[@]}"; do
    chmod +x "$cli_dir/$launcher-$cli_version-$host"
    launchers+=("$cli_dir/$launcher-$cli_version-$host")
  done
  home=$(mktemp -d)
  for launcher in "${launchers[@]}"; do
    # Exactly the core's version, not merely a nonempty one: a plugin built against another
    # core reports that core's version, and an unset one reports none (the installer skips
    # a plugin that reports no core_version).
    meta=$("$launcher" cli-plugin-metadata) || { rm -rf "$home"; echo "$(basename "$launcher") has no handshake" >&2; exit 1; }
    seen=$(jq -r '.core_version // empty' <<<"$meta")
    test "$seen" = "$core_version" \
      || { rm -rf "$home"; echo "$(basename "$launcher") reports core_version \"$seen\", not the core's $core_version" >&2; exit 1; }
    HOME="$home" XDG_CONFIG_HOME="$home/.config" XDG_DATA_HOME="$home/.local/share" \
      CAPSULECTL_PLUGIN_ROOTS="$home/.local/lib/capsulectl/plugins" \
      "$core_bin" plugin install "$launcher" > /dev/null \
      || { rm -rf "$home"; echo "the core $core_version refused $(basename "$launcher")" >&2; exit 1; }
  done
  rm -rf "$home"
else
  echo "no core build for $host: the version and install checks ran on none" >&2
  exit 1
fi

for target in "${TARGETS[@]}"; do
  cp "$core_dir/capsulectl-$core_version-$target" "$DIST/"
  chmod 0755 "$DIST/capsulectl-$core_version-$target"
done
cp "$core_dir/$core_bundle" "$DIST/"
carried=("${TARGETS[@]/#/capsulectl-$core_version-}" "$core_bundle")
for launcher in "${CLI_LAUNCHERS[@]}"; do
  for target in "${TARGETS[@]}"; do
    cp "$cli_dir/$launcher-$cli_version-$target" "$DIST/"
    chmod 0755 "$DIST/$launcher-$cli_version-$target"
    carried+=("$launcher-$cli_version-$target")
  done
done
plugins_bundle="capsulectl-plugins-$cli_version.sigstore.json"
cp "$cli_dir/$cli_bundle" "$DIST/$plugins_bundle"
carried+=("$plugins_bundle")
(cd "$DIST" && sha256 "${carried[@]}" >> SHA256SUMS)
echo "added capsulectl $core_version ($core_commit) and capsule-cli $cli_version's ${CLI_LAUNCHERS[*]} to $DIST"
