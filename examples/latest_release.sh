# SPDX-License-Identifier: Apache-2.0
# shellcheck shell=bash
# Which capsulectl release is the latest, asked of GitHub when a run starts (evidencebook-skills#513, #515). Source it:
#
#   . scripts/latest_release.sh
#   resolve_latest_capsulectl     # sets CAPSULECTL_VERSION, CAPSULE_CLI_COMMIT, EVIDENCEBOOK_COMMIT
#   resolve_latest_engine         # sets CAPSULE_ENGINE_TAG, CAPSULE_ENGINE_COMMIT
#
# The one rule for every install a person outside Action State runs (demo/ard/setup.sh, tests/fresh_env*.sh; the
# README blocks that must stay copy-pasteable carry the same rule inline and tests/test_latest_release.py checks them
# against this file): the latest capsulectl is the newest vX.Y.Z (no pre-release) that BOTH capsule-cli (tag vX.Y.Z) and
# evidencebook (tag capsulectl/vX.Y.Z) have published, one release giving both the same number. A lookup that fails for
# any reason but a 404 stops the run; nothing ever falls back to an older release. capsule-engine's latest is its newest
# go/vX.Y.Z tag.
#
# A failure calls latest_fail <message>, which the caller may define first (demo/ard/setup.sh does, to stop its set-up
# with its own wording); the default prints the message and exits the calling script.

ORG=${ORG:-https://github.com/action-state-group}
CAPSULECTL_VERSION=${CAPSULECTL_VERSION:-}
CAPSULE_ENGINE_TAG=${CAPSULE_ENGINE_TAG:-}
CAPSULE_CLI_COMMIT=${CAPSULE_CLI_COMMIT:-}
EVIDENCEBOOK_COMMIT=${EVIDENCEBOOK_COMMIT:-}
CAPSULE_ENGINE_COMMIT=${CAPSULE_ENGINE_COMMIT:-}

if ! declare -F latest_fail >/dev/null 2>&1; then
  latest_fail() {
    printf '\nStopped: %s\n' "$*" >&2
    exit 1
  }
fi

# release_status <repository> <tag>: 0 when that release is published (its SHA256SUMS answers 200), 1 when GitHub says it is
# not (404), 2 for anything else (no network, a server error): a failed probe never reads as "not published".
release_status() {
  local code
  code=$(curl -sSIL -o /dev/null -w '%{http_code}' "$ORG/$1/releases/download/$2/SHA256SUMS" 2>/dev/null) || return 2
  case $code in 200) return 0 ;; 404) return 1 ;; *) return 2 ;; esac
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

# The newest version that both capsule-cli and evidencebook have published, which can be older than a tag only one of
# them has so far, and the commits their tags name.
resolve_latest_capsulectl() {
  local v st tags
  # shellcheck disable=SC2034  # read by demo/ard/setup.sh, which names the step it was in when a command fails
  DOING="finding the latest capsulectl release"
  CAPSULECTL_VERSION=""
  tags=$(semver_tags evidencebook capsulectl/) || latest_fail "could not list evidencebook's capsulectl tags. Check the network, then run this again."
  for v in $tags; do
    st=0; release_status evidencebook "capsulectl/$v" || st=$?
    [ "$st" != 2 ] || latest_fail "could not ask GitHub whether evidencebook capsulectl/$v is published. Check the network, then run this again."
    [ "$st" = 0 ] || continue
    st=0; release_status capsule-cli "$v" || st=$?
    [ "$st" != 2 ] || latest_fail "could not ask GitHub whether capsule-cli $v is published. Check the network, then run this again."
    if [ "$st" = 0 ]; then CAPSULECTL_VERSION=$v; break; fi
  done
  [ -n "$CAPSULECTL_VERSION" ] \
    || latest_fail "found no capsulectl release that both capsule-cli and evidencebook have published. Check the network, then run this again."
  CAPSULE_CLI_COMMIT=$(tag_commit capsule-cli "$CAPSULECTL_VERSION") || latest_fail "capsule-cli has no tag $CAPSULECTL_VERSION."
  EVIDENCEBOOK_COMMIT=$(tag_commit evidencebook "capsulectl/$CAPSULECTL_VERSION") || latest_fail "evidencebook has no tag capsulectl/$CAPSULECTL_VERSION."
}

# capsule-engine's newest go/vX.Y.Z tag and the commit it names.
resolve_latest_engine() {
  local t tags
  tags=$(semver_tags capsule-engine go/) || latest_fail "could not list capsule-engine's go/ tags. Check the network, then run this again."
  t=$(printf '%s\n' "$tags" | head -1)
  [ -n "$t" ] || latest_fail "capsule-engine has no go/vX.Y.Z tag to build."
  CAPSULE_ENGINE_TAG=go/$t
  CAPSULE_ENGINE_COMMIT=$(tag_commit capsule-engine "$CAPSULE_ENGINE_TAG") || latest_fail "capsule-engine has no tag $CAPSULE_ENGINE_TAG."
}
