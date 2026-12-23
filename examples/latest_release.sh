# SPDX-License-Identifier: Apache-2.0
# shellcheck shell=bash
# Which capsulectl release is the latest, asked of GitHub when a run starts (evidencebook-skills#513, #515). Source it:
#
#   . examples/latest_release.sh
#   resolve_latest_capsulectl_release     # sets CAPSULECTL_VERSION, EVIDENCEBOOK_COMMIT
#
# The one rule for every install a person outside Action State runs (examples/quickstart/install_capsulectl.sh; the README
# blocks that must stay copy-pasteable carry the same rule inline and judge/tests/test_latest_release.py checks them against
# this file): the latest capsulectl is the newest company release, a published final actionstate/vX.Y.Z (no pre-release, so
# a rehearsal's rc or a tag with no release never counts, evidencebook#1297). Until one exists it is the newest
# vX.Y.Z evidencebook has published as capsulectl/vX.Y.Z. The core inside a release has its own version (the one
# capsulectl-<core>-<platform> line of its SHA256SUMS). A lookup that fails for any reason but a 404 stops the run; nothing
# ever falls back to an older release, and once a company release exists there is no way back to capsulectl/v*.
#
# A failure calls latest_fail <message>, which the caller may define first (examples/ard/setup.sh does, to stop its set-up
# with its own wording); the default prints the message and exits the calling script.

ORG=${ORG:-https://github.com/action-state-group}
CAPSULECTL_VERSION=${CAPSULECTL_VERSION:-}
CAPSULECTL_TAG=${CAPSULECTL_TAG:-}
EVIDENCEBOOK_COMMIT=${EVIDENCEBOOK_COMMIT:-}

if ! declare -F latest_fail >/dev/null 2>&1; then
  latest_fail() {
    printf '\nStopped: %s\n' "$*" >&2
    exit 1
  }
fi

# release_status <repository> <tag>: 0 when that release is published (its SHA256SUMS answers 200; a company release counts
# when either its pairing.json or its SHA256SUMS does, so one missing a file never sends the run back to an older release),
# 1 when GitHub says it is not (404), 2 for anything else (no network, a server error): a failed probe never reads as "not
# published".
release_status() {
  local code file
  for file in pairing.json SHA256SUMS; do
    case $2/$file in actionstate/*) ;; */pairing.json) continue ;; esac
    code=$(curl -sSIL -o /dev/null -w '%{http_code}' "$ORG/$1/releases/download/$2/$file" 2>/dev/null) || return 2
    case $code in 200) return 0 ;; 404) ;; *) return 2 ;; esac
  done
  return 1
}
# Each git call is captured and its status checked before the output is read: a listing that fails part-way must stop
# the run, never be taken as the whole list (that would pick an older release).
tag_commit() {  # tag_commit <repository> <tag>: the commit the tag names (the peeled one for an annotated tag)
  local out c
  out=$(git ls-remote "$ORG/$1" "refs/tags/$2" "refs/tags/$2^{}") || return 1
  c=$(printf '%s\n' "$out" | awk 'END { print $1 }')
  [ -n "$c" ] || return 1
  printf '%s\n' "$c"
}
semver_tags() {  # semver_tags <repository> <tag prefix>: its vX.Y.Z tags under the prefix, newest first (no pre-releases)
  local out
  out=$(git ls-remote --tags "$ORG/$1" "refs/tags/$2v*") || return 1
  printf '%s\n' "$out" | awk '{ print $2 }' | sed -n "s#^refs/tags/$2\(v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)\$#\1#p" | sort -V -r
}

# ---- Per component, for the quickstart (evidencebook#2048) ---------------------------------------------------------------
# Since evidencebook#1950 an evidencebook capsulectl release carries a capsulectl core with its own version (capsule-evidence's),
# beside capsule-cli plugins released under capsule-cli's numbers, so the two repositories no longer share one version.
# examples/quickstart/install_capsulectl.sh therefore asks each repository for what it publishes, and checks every plugin's
# core_version against the core it installs (capsulectl plugin install refuses a mismatch). The README blocks that carry the
# rule inline read the core's version from the release's SHA256SUMS the same way.

# newest_published <tag prefix> <repository>: the newest vX.Y.Z (no pre-release) the repository has published under that tag
# prefix, on stdout, or nothing when it has none. A lookup that fails stops the run.
newest_published() {
  local v st tags
  tags=$(semver_tags "$2" "$1") || latest_fail "could not list $2's ${1%/} tags. Check the network, then run this again."
  for v in $tags; do
    st=0; release_status "$2" "$1$v" || st=$?
    [ "$st" != 2 ] || latest_fail "could not ask GitHub whether $2 $1$v is published. Check the network, then run this again."
    if [ "$st" = 0 ]; then printf '%s\n' "$v"; return 0; fi
  done
}

# resolve_latest_capsulectl_release: the release a person installs. Sets CAPSULECTL_VERSION (the plugins' and archives'
# version; the core inside it has its own), CAPSULECTL_TAG (actionstate/vX.Y.Z for a company release, else
# capsulectl/vX.Y.Z) and EVIDENCEBOOK_COMMIT.
resolve_latest_capsulectl_release() {
  local v repo=actionstate prefix=actionstate/
  # shellcheck disable=SC2034  # read by callers that name the step a command failed in
  DOING="finding the latest capsulectl release"
  v=$(newest_published "$prefix" "$repo") || exit 1
  if [ -z "$v" ]; then
    repo=evidencebook prefix=capsulectl/
    v=$(newest_published "$prefix" "$repo") || exit 1
  fi
  [ -n "$v" ] || latest_fail "no published capsulectl release was found. Check the network, then run this again."
  CAPSULECTL_VERSION=$v CAPSULECTL_TAG=$prefix$v
  EVIDENCEBOOK_COMMIT=$(tag_commit "$repo" "$prefix$v") || latest_fail "$repo has no tag $prefix$v."
}

# published_capsule_cli_releases: every vX.Y.Z release capsule-cli has published, newest first, one per line. A failed lookup stops the
# run, as above.
published_capsule_cli_releases() {
  local v st tags
  tags=$(semver_tags capsule-cli "") || latest_fail "could not list capsule-cli's tags. Check the network, then run this again."
  for v in $tags; do
    st=0; release_status capsule-cli "$v" || st=$?
    [ "$st" != 2 ] || latest_fail "could not ask GitHub whether capsule-cli $v is published. Check the network, then run this again."
    if [ "$st" = 0 ]; then printf '%s\n' "$v"; fi
  done
}
