#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Publishes release set N from the manifest at COMMIT (docs/RELEASE-SET.md, "Cutting a set").
#
#   scripts/release-set-publish.sh COMMIT NOTES_FILE
#
# Push the annotated tag release-set/vN at COMMIT first. A published release here is immutable and its tag name cannot be used
# again, so the release is created as a draft, its asset is downloaded back and compared with the manifest at COMMIT, and it is
# published only when name, bytes and release_set agree. Afterwards `resolve --release` must return that set.
# A check that fails before publishing leaves the draft, which nothing resolves; delete it, fix, and run again.
set -euo pipefail

die() { echo "release-set-publish.sh: $*" >&2; exit 1; }
[ $# -eq 2 ] || die "usage: release-set-publish.sh COMMIT NOTES_FILE"
commit=$1 notes=$2
[[ "$commit" =~ ^[0-9a-f]{40}$ ]] || die "COMMIT must be the full 40-character commit, not $commit"
[ -s "$notes" ] || die "the notes file $notes is missing or empty"
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
REPO=action-state-group/actionstate
PY=${PYTHON3:-python3}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/want" "$work/got"

git -C "$ROOT" show "$commit:release-set/release-set.json" >"$work/want/release-set.json" || die "no release-set/release-set.json at $commit"
n=$("$PY" -I -c 'import json,sys; print(int(json.load(open(sys.argv[1]))["release_set"]))' "$work/want/release-set.json") \
  || die "the manifest at $commit names no release_set"
tag=release-set/v$n
refs=$(git -C "$ROOT" ls-remote "https://github.com/$REPO" "refs/tags/$tag" "refs/tags/$tag^{}") || die "could not read the tags of $REPO"
at=$(printf '%s\n' "$refs" | awk 'END { print $1 }')
[ -n "$at" ] || die "$REPO has no tag $tag: push it at $commit first"
[ "$at" = "$commit" ] || die "tag $tag is at $at, not $commit"

gh release create "$tag" "$work/want/release-set.json" -R "$REPO" --draft --verify-tag --latest=false --title "$tag" --notes-file "$notes" >/dev/null \
  || die "could not create the draft release $tag"
names=$(gh release view "$tag" -R "$REPO" --json assets --jq '.assets[].name') || die "could not read the draft's assets"
[ "$names" = release-set.json ] || die "the draft $tag carries \"$names\", not release-set.json alone; not published"
gh release download "$tag" -R "$REPO" --pattern release-set.json --dir "$work/got" || die "could not download the draft's asset; not published"
cmp -s "$work/want/release-set.json" "$work/got/release-set.json" \
  || die "the draft's release-set.json differs from the manifest at $commit; not published"
[ "$("$PY" -I -c 'import json,sys; print(json.load(open(sys.argv[1]))["release_set"])' "$work/got/release-set.json")" = "$n" ] \
  || die "the draft's release-set.json is not release set $n; not published"

gh release edit "$tag" -R "$REPO" --draft=false --latest=false >/dev/null || die "could not publish $tag"
"$PY" "$ROOT/scripts/release_set_drift.py" resolve --release --repo "$REPO" "$work/resolved.json" >/dev/null \
  || die "$tag is published, but resolve --release fails: tell the coordinator at once"
"$PY" -I - "$ROOT" "$work/want/release-set.json" "$work/resolved.json" "$tag" "$commit" <<'PY' || die "$tag is published, but resolve --release does not return it: tell the coordinator at once"
import json, sys
root, want, got, tag, commit = sys.argv[1:6]
sys.path.insert(0, root + "/scripts")
import release_set_drift as rsd
r = json.load(open(got))["resolved"]
expected = {"from": tag, "commit": commit, "manifest_sha256": rsd.manifest_digest(json.load(open(want)))}
wrong = {k: r.get(k) for k, v in expected.items() if r.get(k) != v}
if wrong:
    sys.exit(f"resolved {wrong}, expected {expected}")
PY
echo "published $tag at $commit; resolve --release returns it"
