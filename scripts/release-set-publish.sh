#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Publishes release set N from the manifest at COMMIT (docs/RELEASE-SET.md, "Cutting a set").
#
#   scripts/release-set-publish.sh COMMIT NOTES_FILE
#
# Push the annotated tag release-set/vN at COMMIT first. A published release here is immutable and its tag name cannot be used
# again, so the release is created as a draft, its asset is downloaded back and compared with the manifest at COMMIT, and it is
# published only when name and bytes (so release_set) agree. Afterwards `resolve --release` must return that set.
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
"$PY" "$ROOT/scripts/release_set_drift.py" manifest "$work/want/release-set.json" >/dev/null \
  || die "the manifest at $commit is not a valid set; nothing was created"
# tag_at_commit: the annotated tag named exactly, peeled, is COMMIT (ls-remote also matches refs that merely end so)
tag_at_commit() {
  local refs at
  refs=$(git -C "$ROOT" ls-remote "https://github.com/$REPO" "refs/tags/$tag" "refs/tags/$tag^{}") || die "could not read the tags of $REPO"
  at=$(printf '%s\n' "$refs" | awk -v r="refs/tags/$tag^{}" '$2 == r { print $1 }')
  [ -n "$at" ] || die "$REPO has no annotated tag $tag: push it at $commit first"
  [ "$at" = "$commit" ] || die "tag $tag is at $at, not $commit"
}
tag_at_commit

# the draft's id comes from the call that creates it and every later call names it, so no other draft of the tag can take its place
id=$(gh api -X POST "repos/$REPO/releases" -f tag_name="$tag" -f name="$tag" -F body=@"$notes" -F draft=true -f make_latest=false --jq .id) \
  || die "could not create the draft release $tag"
[[ "$id" =~ ^[0-9]+$ ]] || die "the new draft $tag has no id; not published"
gh api -X POST "https://uploads.github.com/repos/$REPO/releases/$id/assets?name=release-set.json" -H "Content-Type: application/json" \
  --input "$work/want/release-set.json" >/dev/null || die "could not upload the manifest to the draft; not published"
assets=$(gh api "repos/$REPO/releases/$id" --jq '.assets[] | "\(.id) \(.name)"') || die "could not read the draft's assets; not published"
[[ "$assets" =~ ^([0-9]+)\ release-set\.json$ ]] || die "the draft $tag carries \"$assets\", not release-set.json alone; not published"
gh api "repos/$REPO/releases/assets/${BASH_REMATCH[1]}" -H "Accept: application/octet-stream" >"$work/got/release-set.json" \
  || die "could not download the draft's asset; not published"
cmp -s "$work/want/release-set.json" "$work/got/release-set.json" \
  || die "the draft's release-set.json differs from the manifest at $commit; not published"
tag_at_commit

gh api -X PATCH "repos/$REPO/releases/$id" -F draft=false -f make_latest=false >/dev/null || die "could not publish $tag"
# GitHub's release list can lag the publish by some seconds, so a resolve that fails or returns an earlier set is asked again,
# ten times in all. This set at another commit or with another digest is wrong at once.
for attempt in 1 2 3 4 5 6 7 8 9 10; do
  rc=4
  if "$PY" "$ROOT/scripts/release_set_drift.py" resolve --release --repo "$REPO" "$work/resolved.json" >/dev/null; then
    rc=0
    "$PY" -I - "$ROOT" "$work/want/release-set.json" "$work/resolved.json" "$tag" "$commit" <<'PY' || rc=$?
import json, sys
root, want, got, tag, commit = sys.argv[1:6]
sys.path.insert(0, root + "/scripts")
import release_set_drift as rsd
r = json.load(open(got))["resolved"]
expected = {"from": tag, "commit": commit, "manifest_sha256": rsd.manifest_digest(json.load(open(want)))}
wrong = {k: r.get(k) for k, v in expected.items() if r.get(k) != v}
if wrong:
    print(f"resolved {wrong}, expected {expected}", file=sys.stderr)
    sys.exit(3 if int(r["from"].rsplit("/v", 1)[1]) < int(tag.rsplit("/v", 1)[1]) else 1)
PY
  fi
  case $rc in
    0) break ;;
    3 | 4) [ "$attempt" = 10 ] || { sleep "${RELEASE_SET_RETRY_SECONDS:-6}"; continue; } ;;
  esac
  die "$tag is published, but resolve --release does not return it: tell the coordinator at once"
done
echo "published $tag at $commit; resolve --release returns it"
