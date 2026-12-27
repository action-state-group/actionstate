#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# The release set this demo installs (evidencebook-skills#1150; evidencebook's docs/RELEASE-SET.md). Source it, or run it:
#
#   release_set.sh pinned OUT     the set examples/release-set.pin names, its manifest digest checked (release, deploy, hosted)
#   release_set.sh release OUT    the newest published set, resolved once (an outside install)
#   release_set.sh main OUT       every component at its main, resolved once (our own runs)
#   release_set.sh get SET PATH   one value of a resolved set, PATH as dotted keys (components.capsulectl.tag)
#   release_set.sh viewer SET DIR the History page's script of the set's capsule-viewer npm release, digest checked
#   release_set.sh pins           this repository against its pinned set (the drift check)
#
# The checking and resolving is evidencebook's scripts/release_set_drift.py, fetched at the commit examples/release-set.pin names;
# nothing here is a second version of it. Needs python3 and curl; `main` needs git.

RS_ROOT=${RS_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}
RS_RAW=${RS_RAW:-https://raw.githubusercontent.com}

rs_pin() { sed -n "s/^$1=\\(.*\\)\$/\\1/p" "$RS_ROOT/examples/release-set.pin" | head -n 1; }

# rs_tool: the folder holding evidencebook's drift script and its schema at the pinned commit; fetched once per commit.
# RS_TOOL names a folder to use instead (tests).
rs_tool() {
  local commit repo dir f
  if [ -n "${RS_TOOL:-}" ]; then printf '%s\n' "$RS_TOOL"; return 0; fi
  commit=$(rs_pin tool_commit) && repo=$(rs_pin repo) || return 1
  [[ "$commit" =~ ^[0-9a-f]{40}$ ]] || { echo "examples/release-set.pin names no tool_commit" >&2; return 1; }
  local cache="${XDG_CACHE_HOME:-$HOME/.cache}/ard-release-set"
  [ -z "${ARD_DEMO_DIR:-}" ] || cache="$ARD_DEMO_DIR/release-set"
  dir="${RS_CACHE:-$cache}/$commit"
  if [ ! -f "$dir/scripts/release_set_drift.py" ] || [ ! -f "$dir/release-set/schema.json" ]; then
    # each process stages in a folder of its own and publishes it by one rename, which never replaces a folder that is
    # there: two fetching at once never touch each other's files, and one already published is kept
    local stage
    mkdir -p "$(dirname "$dir")" && stage=$(mktemp -d "$dir.XXXXXX") && mkdir -p "$stage/scripts" "$stage/release-set" || return 1
    for f in scripts/release_set_drift.py release-set/schema.json; do
      curl -fsSL --retry 5 --retry-all-errors --connect-timeout 20 --max-time 120 -o "$stage/$f" "$RS_RAW/$repo/$commit/$f" \
        || { echo "could not download $f from $repo" >&2; rm -rf "$stage"; return 1; }
    done
    "${PYTHON3:-python3}" -I -c 'import os,sys
try:
    os.rename(sys.argv[1], sys.argv[2])
except OSError:
    pass' "$stage" "$dir"
    rm -rf "$stage"
    [ -f "$dir/scripts/release_set_drift.py" ] && [ -f "$dir/release-set/schema.json" ] \
      || { echo "$dir is incomplete; delete it, then run this again" >&2; return 1; }
  fi
  printf '%s\n' "$dir"
}

rs_get() {  # rs_get SET a.b.c
  "${PYTHON3:-python3}" -I -c 'import json,sys
v=json.load(open(sys.argv[1]))
for k in sys.argv[2].split("."): v=v[k]
print(v)' "$1" "$2"
}

# rs_digest SET: the manifest digest as the drift script computes it
rs_digest() {
  local tool
  tool=$(rs_tool) || return 1
  "${PYTHON3:-python3}" -I -c 'import json,sys
sys.path.insert(0, sys.argv[1] + "/scripts")
import release_set_drift as r
print(r.manifest_digest(json.load(open(sys.argv[2]))))' "$tool" "$1"
}

rs_pinned() {  # rs_pinned OUT
  local out=$1 n repo want got
  n=$(rs_pin release_set) && repo=$(rs_pin repo) && want=$(rs_pin manifest_sha256)
  [ -n "$n" ] && [ -n "$repo" ] && [ -n "$want" ] || { echo "examples/release-set.pin names no release set" >&2; return 1; }
  curl -fsSL --retry 5 --retry-all-errors --connect-timeout 20 --max-time 120 -o "$out.partial" "${RS_GITHUB:-https://github.com}/$repo/releases/download/release-set/v$n/release-set.json" \
    || { echo "could not download release-set/v$n" >&2; return 1; }
  got=$(rs_digest "$out.partial") || return 1
  [ "$got" = "$want" ] || { echo "release-set/v$n has manifest digest $got, examples/release-set.pin names $want" >&2; rm -f "$out.partial"; return 1; }
  mv -f "$out.partial" "$out"
}

# ARD_RELEASE_SET_FILE (an absolute path) names a set not published yet, so it can be run before release-set/vN is cut: it
# is validated as `manifest` does and used instead of the newest published one.
rs_release() {  # rs_release OUT
  local tool file=${ARD_RELEASE_SET_FILE:-}
  if [ -n "$file" ]; then
    [ -f "$file" ] || { echo "ARD_RELEASE_SET_FILE names no file: $file" >&2; return 1; }
    tool=$(rs_tool) && "${PYTHON3:-python3}" "$tool/scripts/release_set_drift.py" manifest "$file" >/dev/null && cp "$file" "$1"
    return
  fi
  tool=$(rs_tool) && "${PYTHON3:-python3}" "$tool/scripts/release_set_drift.py" resolve --release --repo "$(rs_pin repo)" "$1"
}

rs_main() {  # rs_main OUT
  local tool pinned
  tool=$(rs_tool) || return 1
  pinned="$1.pinned"
  rs_pinned "$pinned" && "${PYTHON3:-python3}" "$tool/scripts/release_set_drift.py" resolve --main "$pinned" "$1" && rm -f "$pinned"
}

# rs_viewer SET DIR: dist/history-view.iife.js of the set's capsule-viewer npm package, checked against the set's digest,
# with the .sha256 file pages.py reads. Both are staged and moved in, so a stop midway never leaves a script that looks whole.
rs_viewer() {
  local set=$1 dir=$2 pkg ver want got stage
  pkg=$(rs_get "$set" components.capsule-viewer-ts.npm.package) && ver=$(rs_get "$set" components.capsule-viewer-ts.npm.version) \
    && want=$("${PYTHON3:-python3}" -I -c 'import json,sys
print(json.load(open(sys.argv[1]))["components"]["capsule-viewer-ts"]["npm"]["files"]["dist/history-view.iife.js"])' "$set") || return 1
  mkdir -p "$dir" && stage=$(mktemp -d "$dir/.stage.XXXXXX") || return 1
  # shellcheck disable=SC2015  # the block runs when either the download or the unpacking fails
  curl -fsSL --retry 5 --retry-all-errors --connect-timeout 20 --max-time 120 -o "$stage/viewer.tgz" "${RS_NPM:-https://registry.npmjs.org}/$pkg/-/${pkg##*/}-$ver.tgz" \
    && tar -xzf "$stage/viewer.tgz" -C "$stage" package/dist/history-view.iife.js \
    || { echo "could not download $pkg $ver from npm" >&2; rm -rf "$stage"; return 1; }
  got=$(shasum -a 256 "$stage/package/dist/history-view.iife.js" 2>/dev/null || sha256sum "$stage/package/dist/history-view.iife.js")
  got=${got%% *}
  [ "$got" = "$want" ] || { echo "$pkg $ver's History script has sha256 $got, the release set names $want" >&2; rm -rf "$stage"; return 1; }
  printf '%s  history-view.iife.js\n' "$got" >"$stage/history-view.iife.js.sha256"
  rm -f "$dir/history-view.iife.js.sha256"
  mv -f "$stage/package/dist/history-view.iife.js" "$dir/history-view.iife.js" \
    && mv -f "$stage/history-view.iife.js.sha256" "$dir/history-view.iife.js.sha256"
  local rc=$?
  rm -rf "$stage"
  return $rc
}

rs_pins() {
  local tool dir rc
  tool=$(rs_tool) && dir=$(mktemp -d) || return 2
  rs_pinned "$dir/release-set.json" || { rm -rf "$dir"; return 1; }
  "${PYTHON3:-python3}" "$tool/scripts/release_set_drift.py" pins "$dir/release-set.json" "$RS_ROOT/examples/release-set-pins.json" --root "$RS_ROOT"
  rc=$?
  rm -rf "$dir"
  return $rc
}

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  set -euo pipefail
  cmd=${1:-}; shift || true
  case $cmd in
    pinned) rs_pinned "$1" ;;
    release) rs_release "$1" ;;
    main) rs_main "$1" ;;
    get) rs_get "$1" "$2" ;;
    viewer) rs_viewer "$1" "$2" ;;
    pins) rs_pins ;;
    *) echo "usage: release_set.sh pinned|release|main OUT | get SET PATH | viewer SET DIR | pins" >&2; exit 2 ;;
  esac
fi
