#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# What our own runs do with the viewer at main (evidencebook-skills#525), shared by setup.sh --main and the ard-demo CI
# job so both build the pages the same way. The viewer is report/viewer/ of the evidencebook checkout (evidencebook#1629);
# VIEWER_CHECKOUT below is that folder. Source it; it defines functions and runs nothing.
#
#   viewer_modfile MODULE_DIR VIEWER_CHECKOUT OUT_DIR [MODULE=FOLDER ...]
#     writes OUT_DIR/go.mod and go.sum: one of evidencebook's launcher modules (deal/go or report/go; it was capsulectl's
#     before evidencebook#1293) with capsule-viewer/go replaced by the viewer
#     folder's own go folder. Build with GOFLAGS=-modfile=OUT_DIR/go.mod (and no other change) and the receipt page the deal
#     plugin draws comes from that commit; evidencebook's own go.mod and go.sum are never written. The staged go.mod is
#     also tidied, so requirements the viewer's main raised past evidencebook's pins (a newer module both need) are
#     resolved there, never by a bump of evidencebook's manifest (evidencebook-skills#1120). Each MODULE=FOLDER is a further
#     replace, put in before that resolution so a module the caller has a checkout of is not fetched.
#     The page runtime the viewer's Go code embeds is refreshed only per release (asg-agent-team-ethan#1553), so a viewer
#     with scripts/pageruntime.sh is replaced by a work tree of its checkout's HEAD in OUT_DIR.viewer (or VIEWER_STAGE_DIR),
#     with the runtime built from that commit's own ts/. The checkout's files are never written.
#   viewer_modfiles EVIDENCEBOOK_CHECKOUT VIEWER_CHECKOUT OUT_DIR
#     viewer_modfile for each of evidencebook's launcher modules (deal/go, report/go; capsulectl's own is copied), the
#     folder plugin/go/scripts/release-build.sh reads as RELEASE_BUILD_MODFILES.
#   viewer_history_bundle VIEWER_CHECKOUT OUT_DIR
#     builds the History view's script from the checkout (ts/, the repository's own build), checks it against the
#     sha256 file the build writes beside it, and puts both in OUT_DIR, which pages.py reads (ARD_VIEWER_MAIN).

VIEWER_GO_MODULE=github.com/action-state-group/capsule-viewer/go
VIEWER_GO_MODULE_NEW=github.com/action-state-group/actionstate/report/viewer/go

viewer_staged() {  # VIEWER TREE: prints the viewer folder to build from. TREE.commit stamps a finished tree
  local viewer=$1 tree=$2 top prefix commit
  # VIEWER_ALREADY_STAGED: the caller passes a tree it staged itself (install_capsulectl.sh --main)
  if [ -n "${VIEWER_ALREADY_STAGED-}" ] || [ ! -x "$viewer/scripts/pageruntime.sh" ]; then echo "$viewer"; return 0; fi
  top=$(git -C "$viewer" rev-parse --show-toplevel) && prefix=$(git -C "$viewer" rev-parse --show-prefix) \
    && commit=$(git -C "$viewer" rev-parse HEAD) || return 1
  if [ "$(cat "$tree.commit" 2>/dev/null)" != "$commit" ] || [ ! -f "$tree/${prefix}go/go.mod" ]; then
    git -C "$top" worktree remove --force "$tree" >/dev/null 2>&1
    rm -rf "$tree" "$tree.commit" && git -C "$top" worktree prune \
      && git -C "$top" worktree add -q --detach "$tree" "$commit" >&2 \
      && (cd "$tree/${prefix}" && scripts/pageruntime.sh --stage >&2) \
      && printf '%s\n' "$commit" >"$tree.commit" || return 1
  fi
  prefix=${prefix%/}
  echo "$tree${prefix:+/$prefix}"
}

viewer_modfile() {  # built beside OUT_DIR, checked, and moved in whole: a stop midway never leaves a go.mod without its replacement
  local ctl=$1 viewer=$2 out=$3 stage="$3.partial.$$" extra=() m declared mod
  shift 3
  # The viewer's module was renamed (evidencebook#1294): Go refuses a replace whose folder declares another path than the one
  # required, so a launcher still on the old path (a main from before its importers moved) keeps its pinned viewer and takes
  # no replace. Transitional: drop the old path once no such main is built.
  declared=$(awk '$1 == "module" { print $2; exit }' "$viewer/go/go.mod")
  mod=$VIEWER_GO_MODULE
  local pinned=
  if grep -qF "$VIEWER_GO_MODULE_NEW " "$ctl/go.mod"; then
    mod=$VIEWER_GO_MODULE_NEW
  elif [ "$declared" = "$VIEWER_GO_MODULE_NEW" ] && grep -qF "$VIEWER_GO_MODULE " "$ctl/go.mod"; then
    echo "viewer_modfile: $ctl requires $VIEWER_GO_MODULE but $viewer/go declares $declared: no viewer replace, the pinned viewer is used" >&2
    pinned=1
  fi
  if [ -z "$pinned" ]; then
    viewer=$(viewer_staged "$viewer" "${VIEWER_STAGE_DIR:-$out.viewer}") || return 1
    extra+=(-replace "$mod=$viewer/go")
  fi
  for m in "$@"; do extra+=(-replace "$m"); done  # expanded guarded below: a bare empty array fails under set -u on bash 3.2 (macOS)
  rm -rf "$stage" && mkdir -p "$stage" && cp "$ctl/go.mod" "$ctl/go.sum" "$stage/" \
    && { [ ${#extra[@]} -eq 0 ] || (cd "$ctl" && go mod edit -modfile="$stage/go.mod" "${extra[@]}"); } \
    && { [ -n "$pinned" ] || go mod edit -json "$stage/go.mod" \
      | jq -e --arg m "$mod" --arg p "$viewer/go" '(.Replace // []) | any(.Old.Path == $m and .New.Path == $p)' >/dev/null; } \
    && { [ -n "$pinned" ] || (cd "$ctl" && go mod tidy -modfile="$stage/go.mod"); } \
    && rm -rf "$out" && mv "$stage" "$out"
  local rc=$?
  rm -rf "$stage"
  return $rc
}

# The three launcher modules' replacement manifests for one release build (evidencebook#1293): capsulectl's own
# (it never links capsule-viewer), and deal/go's and report/go's with the viewer replaced, in OUT_DIR/capsulectl,
# OUT_DIR/deal-go and OUT_DIR/report-go, the layout plugin/go/scripts/release-build.sh reads through
# RELEASE_BUILD_MODFILES. All three are in or none: a stop midway leaves OUT_DIR absent.
viewer_modfiles() {  # EVIDENCEBOOK_CHECKOUT VIEWER_CHECKOUT OUT_DIR
  local eb=$1 viewer=$2 out=$3 stage="$3.partial.$$" ctl="$1/plugin/go"
  local VIEWER_STAGE_DIR="$3.viewer"  # one staged viewer for both modules, outside the folder that is moved in
  [ -f "$ctl/go.mod" ] || ctl="$1/capsulectl"  # a main from before the launcher module moved to plugin/go (transitional: drop once no such main is built)
  rm -rf "$stage" && mkdir -p "$stage/capsulectl" \
    && cp "$ctl/go.mod" "$ctl/go.sum" "$stage/capsulectl/" \
    && viewer_modfile "$eb/deal/go" "$viewer" "$stage/deal-go" \
    && viewer_modfile "$eb/report/go" "$viewer" "$stage/report-go" \
    && rm -rf "$out" && mv "$stage" "$out"
  local rc=$?
  rm -rf "$stage"
  return $rc
}

viewer_history_bundle() {
  local viewer=$1 out=$2 dist stage
  dist="$viewer/ts/dist"
  (cd "$viewer/ts" && npm ci --no-audit --no-fund && npm run build) || return 1
  (cd "$dist" && shasum -a 256 -c history-view.iife.js.sha256) || return 1
  # staged beside the target and moved in, so a stop midway never leaves a script without its checksum
  mkdir -p "$out" && stage=$(mktemp -d "$out/.stage.XXXXXX") || return 1
  cp "$dist/history-view.iife.js" "$dist/history-view.iife.js.sha256" "$stage/" \
    && mv -f "$stage/history-view.iife.js" "$out/history-view.iife.js" \
    && mv -f "$stage/history-view.iife.js.sha256" "$out/history-view.iife.js.sha256"
  local rc=$?
  rm -rf "$stage"
  return $rc
}
