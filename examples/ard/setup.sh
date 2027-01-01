#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Functions passed to run() are invoked through "$@", which shellcheck cannot follow.
# shellcheck disable=SC2329
# Set up the ARD demo on this Mac, once (RUNBOOK.md, "Set up, once"; evidencebook-skills#364).
#
#   f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/evidencebook/main/examples/ard/setup.sh -o "$f" && /bin/bash "$f"
#   ~/ard-demo/evidencebook-skills/examples/ard/setup.sh [--real-rail]
#
# It checks what the demo needs and installs what is missing, installs the pinned tools, and stops once for the one
# step only a person can do: choosing the demo Goose's model and signing in. Run it again at any time: it skips
# everything already done, so on a set-up Mac it changes nothing until a newer release is published (it asks GitHub
# which is the latest, so it needs the network).
#
# Two modes (evidencebook-skills#513). The default installs the newest published release set: what a person outside Action
# State gets. --main (or ARD_SETUP_MAIN=1) is for our own runs: it resolves evidencebook at its current origin/main,
# builds from that checkout (capsule-engine from its engine/go), and prints and records the commits it
# built in $DEMO/resolved.txt. A dependency whose main does not build stops the set-up naming it; nothing falls back
# to an older release. --main also builds the viewer, which lives in the evidencebook checkout (its report/viewer/ folder,
# evidencebook#1629): the deal plugin, whose receipt page the viewer draws, is built against it, and the History page's script
# is built from it (examples/ard/main_viewer.sh). --main --update does only the resolving, building and recording: the refresh `demo.py reset`
# runs in main mode, so every internal run follows main without a full set-up.
#
# The whole script is functions, and main runs on the last line: bash reads all of it before running any, so moving
# the checkout this file lives in (step 2) cannot change the code that is running, and a download cut short runs
# nothing.

# What this run builds from or installs, resolved when it runs (evidencebook-skills#513, #1150), never fixed here, so no
# release or main of ours needs a re-pin: for a person outside Action State, the newest published release set (its
# capsulectl, capsule-cli, evidencebook commit, capsule-engine and capsule-viewer, each with the digest it names); in
# --main mode, the commit each repository's main is at. The commits are what the checkouts are moved to and what each
# built binary's version output is checked against; a release set-up checks every downloaded file against the set.
# release mode: the engine asset (capsule-engine-<capsulectl version>-<platform>) and its SHA-256 in the release set
ENGINE_ASSET=""
RELEASE_SET=""
ENGINE_DIGEST=""
LAUNCHER_ASSET=""  # release mode: the capsulectl-actionstate asset (the public rules-check launcher) and its SHA-256 in the release set
LAUNCHER_DIGEST=""
CORE_DIGEST=""  # release mode: the sha256 the set lists for the capsulectl core
ENGINE_FRESH=0  # 1: this run's capsulectl update also installed the engine, so the engine step says installed, not already installed
EVIDENCEBOOK_COMMIT=""
CAPSULE_CLI_COMMIT=""
CAPSULE_ENGINE_COMMIT=""
VIEWER_DIR=""  # --main only: the viewer, report/viewer/ of the evidencebook checkout (it moves with evidencebook's commit); a release brings its own with its capsulectl
# The versions of the third-party tools stay fixed, in the checkout's examples/release-set.pin (read_tool_pins): they are not ours
# to float.
GOOSE_VERSION=""
ACP_VERSION=""

ORG=https://github.com/action-state-group
# a relative ARD_DEMO_DIR is made absolute: the set-up changes folder
case "${ARD_DEMO_DIR:-}" in "" | /*) ;; *) export ARD_DEMO_DIR="$PWD/$ARD_DEMO_DIR" ;; esac
DEMO="${ARD_DEMO_DIR:-$HOME/ard-demo}"  # ARD_DEMO_DIR: another folder, which reset.py and pages.py read as well
VIEWER_SET="$DEMO/viewer-set"
VIEWER_MAIN="$DEMO/viewer-main"  # --main only: the History page script built from the viewer in evidencebook (pages.py reads it)
SKILLS="$DEMO/evidencebook-skills"
VPY="$SKILLS/.venv/bin/python"
LOCAL_BIN="$HOME/.local/bin"
PLUGINS="$HOME/.local/lib/capsulectl/plugins"
APP=${ARD_GOOSE_APP:-/Applications/Goose.app}  # ARD_GOOSE_APP: the tests' own folder, so they touch no real app
GOOSE_KEPT=""  # where this run keeps the Goose it replaces (goose_step)
CORE_V=""
CORE_NOTE=""
PLATFORM=darwin-arm64
REAL_RAIL=0
CONTINUED=0
MAIN_MODE=0
UPDATE_ONLY=0
case ${ARD_SETUP_MAIN:-0} in 1|true|yes) MAIN_MODE=1 ;; esac
PLUGIN_V=""
PLUGIN_URL=""  # the release the set's capsulectl component names
LOG=""
DOING=""
PROVIDER=""
EXTENSIONS_TURNED_OFF=0

say() { printf '%s\n' "$*"; }
# A step that is already done says so once; after the hand-over to the checkout's copy (step 2) the checks of "What
# you need" run again quietly.
already() { [ "$CONTINUED" = 1 ] && [ "${QUIET_STEP:-0}" = 1 ] || printf '  %s\n' "$*"; }
# Every failing exit ends with the R1 failure object (capsule-cli-result/v1) as the last line of stdout, after the text a
# person reads (#2591, #1799): on_exit prints it, so no failure path has to. A set-up that did not finish is
# not_set_up (run it again); a wrong option or variable is invalid_input; Ctrl-C is operation_failed. The three objects
# are python/evidencebook/failure.py's (this can fail before Python exists); a test compares them.
R1_CAUSE=not_set_up
r1_object() {
  case "$1" in
    input) printf '%s\n' '{"available_actions": [], "error_class": "invalid_input", "reason": "Something in the request was not right.", "requirement": "input", "retryable": false, "spec_version": "capsule-cli-result/v1"}' ;;
    other) printf '%s\n' '{"available_actions": [], "error_class": "operation_failed", "reason": "That step didn\u0027t finish. I\u0027ll check what happened before I try it again.", "requirement": "other", "retryable": false, "spec_version": "capsule-cli-result/v1"}' ;;
    *) printf '%s\n' '{"available_actions": [], "error_class": "not_set_up", "reason": "Record keeping is not set up on this device yet.", "requirement": "not_set_up", "retryable": true, "spec_version": "capsule-cli-result/v1"}' ;;
  esac
}
on_exit() {
  local status=$?
  [ -z "${LOG:-}" ] || [ "${KEEP_LOG:-0}" = 1 ] || rm -f "$LOG"
  [ "$status" = 0 ] || r1_object "$R1_CAUSE"
}
bad_input() { R1_CAUSE=input; stop "$@"; }
stop() {
  printf '\nSet-up stopped: %s\n' "$*" >&2
  exit 1
}
# Run one command of the current step with its output in the log. On a failure: which step, and where the details are.
run() {
  local status=0 interrupted=0
  # Ctrl-C reaches this script as well as the command (the whole foreground group gets it): note it, since the step's own
  # code may turn the command's death into a plain failure status.
  trap 'interrupted=1' INT
  "$@" >>"$LOG" 2>&1 || status=$?
  trap - INT
  # The person stopping the set-up is not a step that failed: no log to send to a helper, and no main to blame. The flag
  # counts whatever the status (a step may swallow the signal and return 0); a bare 143 without it is an ordinary failure.
  if [ "$interrupted" = 1 ] || [ "$status" = 130 ]; then
    printf '\nSet-up was interrupted while %s.\nRun this again when you are ready: it skips everything already done.\n' "$DOING" >&2
    R1_CAUSE=other
    exit 130
  fi
  if [ "$status" -ne 0 ]; then
    KEEP_LOG=1
    printf '\nSet-up stopped while %s.\nThe details are in %s; send that file to whoever helps you.\n' "$DOING" "$LOG" >&2
    printf 'Once it is fixed, run this again: it skips everything already done.\n' >&2
    exit 1
  fi
}
ask() {  # ask <prompt>: one line from the person; stop if there is none (the input was closed)
  printf '%s' "$1"
  read -r REPLY || stop "no answer was typed. Run this again when you are at the keyboard."
}

# Install one missing formula or cask, without upgrading anything already installed (a dependency it shares, or the
# formulae that depend on it): Sherlock2 on #364, install only what is missing.
brew_install() {
  HOMEBREW_NO_INSTALL_UPGRADE=1 HOMEBREW_NO_INSTALLED_DEPENDENTS_CHECK=1 HOMEBREW_NO_AUTO_UPDATE=1 brew install "$@"
}

# ---- What you need -------------------------------------------------------------------------------------------------
need() {  # need <command> <brew formula> <what it is>
  if command -v "$1" >/dev/null 2>&1; then
    already "$3: already installed"
  else
    say "  Installing $3 with Homebrew (brew install $2) ..."
    DOING="installing $3"
    run brew_install "$2"
  fi
}

prerequisites() {
  QUIET_STEP=1
  [ "$CONTINUED" = 1 ] || say "Checking what the demo needs (it installs only what is missing and upgrades nothing you have) ..."
  [ "$(uname -s)" = Darwin ] || stop "this demo runs on a Mac."
  [ "$(uname -m)" = arm64 ] || stop "this Mac is not Apple silicon, and the demo uses the Apple silicon build of Goose."
  if ! command -v brew >/dev/null 2>&1 && [ -x /opt/homebrew/bin/brew ]; then
    eval "$(/opt/homebrew/bin/brew shellenv)"
  fi
  if command -v brew >/dev/null 2>&1; then
    already "Homebrew: already installed"
  else
    say "  Installing Homebrew, the Mac's package manager. Its installer asks for this Mac's password (it uses sudo)."
    /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)" \
      && [ -x /opt/homebrew/bin/brew ] || stop "Homebrew did not install. Install it from https://brew.sh, then run this again."
    eval "$(/opt/homebrew/bin/brew shellenv)"
  fi
  need git git git
  need jq jq jq
  need go go Go
  need node node Node.js
  need npm node npm
  need tmux tmux "tmux (the testbed's screens run in it)"
  [ "$REAL_RAIL" = 0 ] || need cargo rust "Rust (the real rail)"
  [ "$MAIN_MODE" = 0 ] || command -v gtar >/dev/null 2>&1 || tar --version 2>/dev/null | grep 'GNU tar' >/dev/null || need gtar gnu-tar "GNU tar (the plugins' release build needs it)"
  command -v lsof >/dev/null 2>&1 || stop "lsof is missing. macOS ships it in /usr/sbin, and the demo's reset needs it."
  PY=""
  local p
  for p in python3 "$(brew --prefix)/bin/python3"; do
    if command -v "$p" >/dev/null 2>&1 && "$p" -c 'import sys; sys.exit(sys.version_info < (3, 10))' 2>/dev/null; then
      PY=$(command -v "$p"); break
    fi
  done
  if [ -n "$PY" ]; then
    already "Python 3.10 or later: already installed"
  else
    say "  Installing Python 3 with Homebrew (brew install python) ..."
    DOING="installing Python 3"
    run brew_install python
    PY="$(brew --prefix)/bin/python3"
  fi
  QUIET_STEP=0
}

# ---- Step 1b: which release set (everyone but --main) ----------------------------------------------------------------
# The newest published release set, resolved once (evidencebook-skills#1150; evidencebook's docs/RELEASE-SET.md): its
# capsulectl, capsule-cli, evidencebook commit, engine and capsule-viewer are the ones installed, each checked against the
# digest the set names. release_set.sh is sourced from the checkout this copy runs in (step 2 moved it already).
SET_FILE=""
resolve_release_set() {
  # shellcheck disable=SC1091  # the helper is checked on its own (examples/ard/tests/test_setup.py, test_shellcheck)
  . "$SKILLS/examples/ard/release_set.sh"
  # read by release_set.sh's functions
  # shellcheck disable=SC2034
  RS_ROOT=$SKILLS RS_CACHE="$DEMO/release-set" PYTHON3=$PY
  mkdir -p "$DEMO"
  SET_FILE="$DEMO/release-set.json"
  [ -z "${ARD_RELEASE_SET_FILE:-}" ] || say "  Using the release set in $ARD_RELEASE_SET_FILE (not the newest published one)."
  if ! rs_release "$SET_FILE" >"$LOG" 2>&1; then
    [ -z "${ARD_RELEASE_SET_FILE:-}" ] || stop "the release set in $ARD_RELEASE_SET_FILE could not be used. ($(tail -n 1 "$LOG"))"
    stop "could not resolve the newest release set from evidencebook. Check the network, then run this again. ($(tail -n 1 "$LOG"))"
  fi
  local tag
  # shellcheck disable=SC2015  # `stop` ends the script, so it runs only when one of the reads fails
  tag=$(rs_get "$SET_FILE" components.capsulectl.tag) && PLUGIN_V=${tag##*/} && PLUGIN_URL=$(plugin_release_url "$tag") \
    && EVIDENCEBOOK_COMMIT=$(rs_get "$SET_FILE" components.capsulectl.commit) \
    || stop "$SET_FILE does not name capsulectl."
  # The core: from set 6 it is capsule-evidence's own release with its own version (evidencebook#1950); an older set takes it
  # from capsule-cli's release, numbered as capsulectl is. Its digest is the one the set lists, either way.
  if CORE_TAG=$(rs_get "$SET_FILE" components.capsule-evidence-capsulectl.tag 2>/dev/null) && [ -n "$CORE_TAG" ]; then
    CORE_COMPONENT=capsule-evidence-capsulectl CORE_REPO=capsule-evidence CORE_V=${CORE_TAG#capsulectl/} CORE_URL="$ORG/capsule-evidence/releases/download/$CORE_TAG"
    CAPSULE_CLI_COMMIT=$(rs_get "$SET_FILE" components.capsule-evidence-capsulectl.commit) || stop "$SET_FILE names no commit for the capsulectl core."
  else
    CORE_COMPONENT=capsule-cli CORE_REPO=capsule-cli CORE_V=$PLUGIN_V CORE_URL="$ORG/capsule-cli/releases/download/$PLUGIN_V"
    CAPSULE_CLI_COMMIT=$(rs_get "$SET_FILE" components.capsule-cli.commit) || stop "$SET_FILE does not name capsule-cli."
  fi
  CORE_NOTE=""; [ "$CORE_V" = "$PLUGIN_V" ] || CORE_NOTE=", core $CORE_V"  # a split set names the core's own version
  RELEASE_SET=$(rs_get "$SET_FILE" release_set) || stop "$SET_FILE names no release set number."
  ENGINE_ASSET="capsule-engine-$PLUGIN_V-$PLATFORM"
  ENGINE_DIGEST=$(set_digest capsulectl "$ENGINE_ASSET") || stop "release set $RELEASE_SET lists no $ENGINE_ASSET."
  CORE_DIGEST=$(set_digest "$CORE_COMPONENT" "capsulectl-$CORE_V-$PLATFORM") || stop "release set $RELEASE_SET lists no capsulectl-$CORE_V-$PLATFORM for $CORE_COMPONENT."
  LAUNCHER_ASSET="capsulectl-actionstate-$PLUGIN_V-$PLATFORM"
  LAUNCHER_DIGEST=$(set_digest capsulectl "$LAUNCHER_ASSET") || stop "release set $RELEASE_SET lists no $LAUNCHER_ASSET."
  say "  Release set $RELEASE_SET: capsulectl $PLUGIN_V, core $CORE_V ($CORE_REPO ${CAPSULE_CLI_COMMIT:0:7}), evidencebook ${EVIDENCEBOOK_COMMIT:0:7}, $(engine_label)."
}
# plugin_release_url TAG: where the launchers' release is: a company release is actionstate/vX.Y.Z, an older one capsulectl/vX.Y.Z
plugin_release_url() {
  case $1 in
    actionstate/*) printf '%s\n' "$ORG/actionstate/releases/download/$1" ;;
    capsulectl/*) printf '%s\n' "$ORG/evidencebook/releases/download/$1" ;;
    *) return 1 ;;
  esac
}
# set_digest COMPONENT FILE: the sha256 the resolved set lists for that release file
set_digest() {
  local d
  d=$(rs_get "$SET_FILE" "components.$1.assets" 2>/dev/null) || return 1
  "$PY" -I -c 'import json,sys
print(json.load(open(sys.argv[1]))["components"][sys.argv[2]]["assets"][sys.argv[3]])' "$SET_FILE" "$1" "$2" 2>/dev/null
}
# viewer_set_at_pin, viewer_stage, viewer_publish: the History page's script of the set's capsule-viewer release, in
# $VIEWER_SET. It is downloaded and checked before capsulectl and its plugins are installed and put in place after, so a
# download that fails leaves the old set-up as it was.
viewer_set_at_pin() {
  [ "$(cat "$VIEWER_SET/set" 2>/dev/null)" = "$RELEASE_SET" ] \
    && (cd "$VIEWER_SET" && shasum -a 256 -c history-view.iife.js.sha256 >/dev/null 2>&1)
}
viewer_stage() {
  if viewer_set_at_pin; then return 0; fi
  DOING="downloading the History page's script of release set $RELEASE_SET"
  run rs_viewer "$SET_FILE" "$DEMO/dist/viewer-set"
}
viewer_publish() {
  rm -rf "$VIEWER_MAIN"  # a release run draws the History page with the set's script, never an earlier main's
  if viewer_set_at_pin; then return 0; fi
  if ! { mkdir -p "$VIEWER_SET" && rm -f "$VIEWER_SET/set" \
      && mv -f "$DEMO/dist/viewer-set/history-view.iife.js" "$DEMO/dist/viewer-set/history-view.iife.js.sha256" "$VIEWER_SET/" \
      && printf '%s\n' "$RELEASE_SET" >"$VIEWER_SET/set"; }; then
    stop "the History page's script could not be put in $VIEWER_SET."
  fi
}
engine_label() {  # what this run's capsule-engine is, for the lines that name versions: a release's asset, or main's commit
  if [ "$MAIN_MODE" = 1 ]; then printf 'capsule-engine %s' "${CAPSULE_ENGINE_COMMIT:0:7}"
  else printf 'capsule-engine asset %s (sha256 %s)' "$ENGINE_ASSET" "${ENGINE_DIGEST:0:7}"; fi
}

read_tool_pins() {
  # shellcheck disable=SC1091  # the helper is checked on its own (examples/ard/tests/test_setup.py, test_shellcheck)
  . "$SKILLS/examples/ard/release_set.sh"
  # shellcheck disable=SC2034  # read by release_set.sh's functions
  RS_ROOT=$SKILLS
  GOOSE_VERSION=$(rs_pin goose)
  ACP_VERSION=$(rs_pin acp)
  # shellcheck disable=SC2015  # `stop` ends the script, so it runs only when one of the two is missing
  [ -n "$GOOSE_VERSION" ] && [ -n "$ACP_VERSION" ] || stop "$SKILLS/release-set.pin names no Goose and adapter version."
}

# ---- Step 2: the code ----------------------------------------------------------------------------------------------
at_commit() {  # at_commit <repository> <commit, origin/<branch>, or a branch's name> [built]: clone it if missing; move it
  # there unless it is already there. "built" (a checkout the demo builds from) is refused when it has changes of its own, even at the target.
  local name=$1 want=$2 dir="$DEMO/$1" head target cloned=0
  if [ ! -d "$dir/.git" ]; then
    cloned=1  # just downloaded: it is not "already" anywhere (#1898 F4)
    [ ! -e "$dir" ] || stop "$dir is there but is not a git checkout. Move it aside, then run this again."
    if [ "$name" = evidencebook-skills ]; then say "  Downloading evidencebook-skills (the demo's own files: a checkout of evidencebook; the plugins are built from a second one, at the release set's commit, or with --main at main or the ref ARD_EVIDENCEBOOK_REF names) ..."; else say "  Downloading $name ..."; fi
    DOING="downloading $name"
    # evidencebook-skills now lives in evidencebook (its examples/ folder); the checkout keeps its folder name
    # blobless (#3371): the history's files are fetched when a checkout needs them, not all 1.7 GB up front, twice
    run git clone -q --filter=blob:none "$ORG/$([ "$name" = evidencebook-skills ] && echo evidencebook || echo "$name")" "$dir"
  fi
  if [ "$name" = evidencebook-skills ]; then  # a checkout from before the move: the same history, a new address
    case $(git -C "$dir" config --get remote.origin.url 2>/dev/null) in
      */action-state-group/evidencebook-skills | */action-state-group/evidencebook-skills.git | *:action-state-group/evidencebook-skills | *:action-state-group/evidencebook-skills.git)
        # only the organization's own old repository: a fork keeps its address; and nothing is changed in a checkout with changes of its own
        [ -z "$(git -C "$dir" status --porcelain --untracked-files=no)" ] \
          || stop "$dir has changes of its own, so it was not moved. Keep them elsewhere (git -C \"$dir\" stash), then run this again."
        say "  Moving $name to $ORG/evidencebook (it is part of evidencebook now) ..."
        git -C "$dir" remote set-url origin "$ORG/evidencebook" || stop "could not change origin of $dir. Move it aside, then run this again." ;;
    esac
  fi
  head=$(git -C "$dir" rev-parse HEAD)
  # a branch named without origin/ (ARD_SKILLS_REF=my-branch) is that branch on origin, never a local one (#1194)
  # anything but a full commit must be a branch there: a tag or a leftover local ref of the same name is never built
  if ! [[ $want =~ ^[0-9a-f]{40}$ ]] && [ "$want" = "${want#origin/}" ]; then
    git -C "$dir" ls-remote --exit-code origin "refs/heads/$want" >/dev/null 2>&1 \
      || stop "origin has no $want branch for $name (or could not be reached). Name a full commit or a branch that is on origin."
    want=origin/$want
  fi
  if [ "$want" = "${want#origin/}" ]; then  # a commit: no network when it is there already
    target=$want
    # the demo is built from these checkouts, so one with changes of its own is never built from, at the pin or not
    [ -z "$(git -C "$dir" status --porcelain --untracked-files=no)" ] \
      || stop "$dir has changes of its own, and the demo is built only from ${target:0:7}, unchanged. Keep them elsewhere (git -C \"$dir\" stash), then run this again."
    if [ "$head" = "$target" ]; then [ "$cloned" = 1 ] || already "$name: already at ${target:0:7}"; return 0; fi
    DOING="getting $name ${target:0:7}"
    run git -C "$dir" fetch -q origin "$target"
  else  # a branch: fetch it to see where it is now
    [ "${3:-}" != built ] || [ -z "$(git -C "$dir" status --porcelain --untracked-files=no)" ] \
      || stop "$dir has changes of its own, and the demo is built only from ${want#origin/}, unchanged. Keep them elsewhere (git -C \"$dir\" stash), then run this again."
    DOING="getting $name"
    run git -C "$dir" fetch -q --prune origin  # a branch deleted on origin must not be built from its old tracking ref
    # an exact ref name: origin/main~1 and the like are not a branch
    git -C "$dir" show-ref --verify -q "refs/remotes/$want" \
      || stop "origin has no ${want#origin/} branch for $name. Name a full commit or a branch that is on origin."
    target=$(git -C "$dir" rev-parse "refs/remotes/$want")
    if [ "$head" = "$target" ]; then [ "$cloned" = 1 ] || already "$name: already at ${target:0:7}"; return 0; fi
  fi
  [ -z "$(git -C "$dir" status --porcelain --untracked-files=no)" ] \
    || stop "$dir has changes of its own, so it was not moved. Keep them elsewhere (git -C \"$dir\" stash), then run this again."
  say "  Setting $name to ${target:0:7} ..."
  DOING="moving $name to ${target:0:7}"
  run git -C "$dir" checkout -q --detach "$target"
}

# ---- Step 3: capsulectl with the book and deal plugins -------------------------------------------------------------
capsulectl_at_pin() {
  local l
  # a release's core is the file the set names, not only one that says its version and commit (checked when it is downloaded, too)
  [ "$MAIN_MODE" = 1 ] || [ "$(shasum -a 256 "$LOCAL_BIN/capsulectl" 2>/dev/null | awk '{print $1}')" = "$CORE_DIGEST" ] || return 1
  "$LOCAL_BIN/capsulectl" --version 2>/dev/null | grep -F "capsulectl $CORE_V (commit $CAPSULE_CLI_COMMIT" >/dev/null || return 1
  for l in book deal; do  # each plugin names the evidencebook commit it was built from
    "$PLUGINS/capsulectl-$l" --version 2>/dev/null | grep -F "capsulectl-$l $PLUGIN_V (commit $EVIDENCEBOOK_COMMIT" >/dev/null || return 1
  done
  "$LOCAL_BIN/capsulectl" plugin ls 2>/dev/null | jq -e '.refused == []' >/dev/null 2>&1 || return 1
  [ -d "$PLUGINS/standard-history-module" ] && [ -d "$PLUGINS/capsulectl-deal.d" ]
}
installed_at_pin() { capsulectl_at_pin && launcher_at_pin; }  # capsulectl, its plugins and the rules-check launcher
# The rules-check launcher (capsulectl-actionstate) is the demo's own copy in $DEMO/bin, never in the plugin root: the
# actionstate.ai plugin of the same name lives there and a set-up must not replace it. A release's launcher is its asset (the
# installed file is the one the release set names); main's is the one release-build.sh built under $PLUGIN_V.
launcher_at_pin() {
  [ -x "$DEMO/bin/capsulectl-actionstate" ] || return 1
  if [ "$MAIN_MODE" = 0 ]; then
    [ "$(shasum -a 256 "$DEMO/bin/capsulectl-actionstate" | awk '{print $1}')" = "$LAUNCHER_DIGEST" ]
  else
    cmp -s "$DEMO/bin/capsulectl-actionstate" "$DEMO/dist/$PLUGIN_V/capsulectl-actionstate-$PLUGIN_V-$PLATFORM"
  fi
}
install_launcher() {  # the staged launcher put in place whole (a stop midway keeps the old one)
  local from
  if [ "$MAIN_MODE" = 0 ]; then from="$DEMO/dist/$PLUGIN_V/evidencebook/$LAUNCHER_ASSET"
  else from="$DEMO/dist/$PLUGIN_V/capsulectl-actionstate-$PLUGIN_V-$PLATFORM"; fi
  mkdir -p "$DEMO/bin" && install -m 0755 "$from" "$DEMO/bin/capsulectl-actionstate"
}
# fetch_release <url> <folder> <component> <file>...: each file into the folder, checked against the digest the release set
# lists for it under that component (a file the set does not list fails)
fetch_release() {
  local url=$1 dir=$2 component=$3 f want got
  shift 3
  rm -rf "$dir" && mkdir -p "$dir" || return 1
  for f in "$@"; do
    curl -fsSL -o "$dir/$f" "$url/$f" || return 1
    want=$(set_digest "$component" "$f") || { echo "release set $RELEASE_SET does not list $f"; return 1; }
    got=$(shasum -a 256 "$dir/$f") || return 1
    [ "${got%% *}" = "$want" ] || { echo "$f: FAILED (sha256 ${got%% *}, release set $RELEASE_SET lists $want)"; return 1; }
  done
}
download_release() {  # the core from its own release (capsule-evidence's from set 6), the plugins and their views from evidencebook's
  fetch_release "$CORE_URL" "$DEMO/dist/$PLUGIN_V/core" "$CORE_COMPONENT" \
    "capsulectl-$CORE_V-$PLATFORM" \
    && fetch_release "$PLUGIN_URL" "$DEMO/dist/$PLUGIN_V/evidencebook" capsulectl \
      "capsulectl-book-$PLUGIN_V-$PLATFORM" "capsulectl-deal-$PLUGIN_V-$PLATFORM" "$LAUNCHER_ASSET" \
      "standard-history-$PLUGIN_V.tar.gz" "deal-view-$PLUGIN_V.tar.gz" \
    && { engine_at_pin || stage_engine; }  # everything this update needs is downloaded and checked before anything is installed
}
install_release() {  # the views first, the plugins last: a plugin at the pin then means its views are from the same release
  local d="$DEMO/dist/$PLUGIN_V"
  install -m 0755 "$d/core/capsulectl-$CORE_V-$PLATFORM" "$LOCAL_BIN/capsulectl" \
    && tar -xzf "$d/evidencebook/standard-history-$PLUGIN_V.tar.gz" -C "$PLUGINS" \
    && tar -xzf "$d/evidencebook/deal-view-$PLUGIN_V.tar.gz" -C "$PLUGINS" \
    && "$LOCAL_BIN/capsulectl" plugin install "$d/evidencebook/capsulectl-book-$PLUGIN_V-$PLATFORM" \
    && "$LOCAL_BIN/capsulectl" plugin install "$d/evidencebook/capsulectl-deal-$PLUGIN_V-$PLATFORM" \
    && install_launcher \
    && { engine_at_pin || install_engine; }
}
capsulectl_step() {
  say "capsulectl and its book and deal plugins ..."
  if installed_at_pin; then already "already installed ($PLUGIN_V$CORE_NOTE)"; return 0; fi
  say "  Downloading the $PLUGIN_V release ..."
  engine_at_pin || ENGINE_FRESH=1  # the update downloads and installs the engine with the rest
  mkdir -p "$LOCAL_BIN" "$PLUGINS"
  DOING="downloading the capsulectl $PLUGIN_V release"; run download_release
  DOING="installing capsulectl and its book and deal plugins"; run install_release
  DOING="checking capsulectl and its plugins"; run installed_at_pin
  say "  Installed $PLUGIN_V$CORE_NOTE."
}

# --main: capsulectl from capsule-evidence's main (the commit resolved with the others; capsule-cli's cmd/capsulectl moved
# into evidencebook#1917) and the book and deal plugins from the evidencebook checkout, each
# stamped with the commit it was built from, so capsulectl_at_pin (the pins now being the resolved commits) tells whether
# they are current. capsulectl names itself main-<commit>, not a release: it is a development build to the plugin host,
# which then accepts plugins built for the release core their go.mod pins (capsulectl-core-main.yml does the same).
launcher_dir() {  # the launcher module's folder in the evidencebook checkout; a main from before the move to plugin/go has it in capsulectl/ (transitional)
  if [ -f "$DEMO/evidencebook/plugin/go/go.mod" ]; then echo "$DEMO/evidencebook/plugin/go"; else echo "$DEMO/evidencebook/capsulectl"; fi
}
build_capsulectl_main() {  # in a copy of evidencebook's capsulectl module files, so the checkout is never touched
  local ce=github.com/action-state-group/capsule-evidence/capsulectl mod="$DEMO/dist/capsulectl-main.mod"
  mkdir -p "$LOCAL_BIN" "$DEMO/dist" && cp "$(launcher_dir)/go.mod" "$mod" && cp "$(launcher_dir)/go.sum" "${mod%.mod}.sum" \
    && (cd "$(launcher_dir)" && go get -modfile="$mod" "$ce/cmd/capsulectl@$CAPSULE_CLI_COMMIT" \
      && go build -modfile="$mod" -trimpath \
        -ldflags "-X $ce/cli.CLIVersion=$CORE_V -X $ce/cli.CLICommit=$CAPSULE_CLI_COMMIT" \
        -o "$LOCAL_BIN/capsulectl" "$ce/cmd/capsulectl")
}
build_plugins_main() {  # evidencebook's own release build, so the views come from the same commit as the launchers, with
  # capsule-viewer/go replaced by the viewer's folder of the same checkout (main_viewer.sh): the receipt page is that commit's
  local d="$DEMO/dist/$PLUGIN_V" mods="$DEMO/dist/modfile"
  rm -rf "$DEMO"/dist/main-* "$mods" && viewer_modfiles "$DEMO/evidencebook" "$VIEWER_DIR" "$mods" \
    && (cd "$(launcher_dir)" && RELEASE_BUILD_MODFILES="$mods" scripts/release-build.sh "$PLUGIN_V" "$EVIDENCEBOOK_COMMIT" "$d") \
    && tar -xzf "$d/standard-history-$PLUGIN_V.tar.gz" -C "$PLUGINS" \
    && tar -xzf "$d/deal-view-$PLUGIN_V.tar.gz" -C "$PLUGINS" \
    && cp "$d/capsulectl-book-$PLUGIN_V-$PLATFORM" "$d/capsulectl-book" \
    && cp "$d/capsulectl-deal-$PLUGIN_V-$PLATFORM" "$d/capsulectl-deal" \
    && "$LOCAL_BIN/capsulectl" plugin install "$d/capsulectl-book" \
    && "$LOCAL_BIN/capsulectl" plugin install "$d/capsulectl-deal" \
    && install_launcher  # beside the engine, not a plugin of this capsulectl (see launcher_at_pin)
}
# What the plugins and the History script were built from is stamped in $VIEWER_MAIN/built, removed before any rebuild and
# written last, so a stop midway is rebuilt. The viewer is a folder of the evidencebook checkout, so the stamp names that commit.
viewer_at_pin() {  # the stamp names this commit and the script still is the one its checksum names (a corrupted or half-deleted folder is rebuilt)
  [ "$(cat "$VIEWER_MAIN/built" 2>/dev/null)" = "$EVIDENCEBOOK_COMMIT" ] \
    && (cd "$VIEWER_MAIN" && shasum -a 256 -c history-view.iife.js.sha256 >/dev/null 2>&1)
}
capsulectl_main_step() {
  # shellcheck disable=SC1091  # the helper is checked on its own (examples/ard/tests/test_setup.py, test_shellcheck)
  . "$SKILLS/examples/ard/main_viewer.sh"  # from the checkout this copy runs in (step 2 moved it already)
  say "capsulectl and its book and deal plugins, built from main ..."
  if installed_at_pin && viewer_at_pin; then
    already "already built (capsule-evidence ${CAPSULE_CLI_COMMIT:0:7}, evidencebook ${EVIDENCEBOOK_COMMIT:0:7})"; return 0
  fi
  mkdir -p "$LOCAL_BIN" "$PLUGINS"
  rm -f "$VIEWER_MAIN/built"
  say "  Building capsulectl from capsule-evidence ${CAPSULE_CLI_COMMIT:0:7} ..."
  DOING="building capsulectl from capsule-evidence main (${CAPSULE_CLI_COMMIT:0:7})"; run build_capsulectl_main
  say "  Building the book and deal plugins from evidencebook ${EVIDENCEBOOK_COMMIT:0:7}, with its viewer ..."
  local eb_from=main
  [ -z "${ARD_EVIDENCEBOOK_REF:-}" ] || eb_from="at the ref tried"
  DOING="building the book and deal plugins from evidencebook $eb_from (${EVIDENCEBOOK_COMMIT:0:7}) with its viewer; either one may be the one that does not build"
  run build_plugins_main
  say "  Building the History page's script from the viewer in evidencebook ${EVIDENCEBOOK_COMMIT:0:7} ..."
  DOING="building the History page's script from the viewer in evidencebook (${EVIDENCEBOOK_COMMIT:0:7})"; run viewer_history_bundle "$VIEWER_DIR" "$VIEWER_MAIN"
  DOING="checking capsulectl and its plugins"; run installed_at_pin
  printf '%s\n' "$EVIDENCEBOOK_COMMIT" >"$VIEWER_MAIN/built"
}

# ---- Step 4: capsule-engine and the Python environment -------------------------------------------------------------
engine_at_pin() {
  local info
  if [ "$MAIN_MODE" = 0 ]; then  # a release's engine is its asset: the installed file is the one the release set names
    [ -x "$DEMO/bin/capsule-engine" ] && [ "$(shasum -a 256 "$DEMO/bin/capsule-engine" | awk '{print $1}')" = "$ENGINE_DIGEST" ]
    return
  fi
  info=$(go version -m "$DEMO/bin/capsule-engine" 2>/dev/null) || return 1
  printf '%s\n' "$info" | grep -F "vcs.revision=$CAPSULE_ENGINE_COMMIT" >/dev/null && printf '%s\n' "$info" | grep -F "vcs.modified=false" >/dev/null
}
build_engine() {
  mkdir -p "$DEMO/bin" && (cd "$DEMO/evidencebook/engine/go" && go build -o "$DEMO/bin/capsule-engine" ./cmd/capsule-engine)
}
stage_engine() {  # the asset into $DEMO/dist/<version>/engine, checked against the release set's digest, nothing installed
  local d="$DEMO/dist/$PLUGIN_V/engine"
  fetch_release "$PLUGIN_URL" "$d" capsulectl "$ENGINE_ASSET"
}
install_engine() {  # the staged asset put in place whole (a stop midway keeps the old one)
  mkdir -p "$DEMO/bin" && install -m 0755 "$DEMO/dist/$PLUGIN_V/engine/$ENGINE_ASSET" "$DEMO/bin/capsule-engine"
}
download_engine() { stage_engine && install_engine; }
# The demo environment's pinned packages: installed by engine_and_venv_step, checked by venv_ready.
# dns-aid is the DNS-AID client of the discovery step (dns-aid-core 0.28.1, the version its source was read at).
VENV_PINS=("mcp==2.3.0" "dns-aid==0.28.1" "agent-action-capsule==0.30.0" "scitt-cose==0.8.3")
venv_ready() {
  [ -x "$VPY" ] && "$VPY" - "${VENV_PINS[@]}" >/dev/null 2>&1 <<'PY'
import sys
from importlib.metadata import version
for p in ("cryptography", "pyyaml", "rfc8785"):
    version(p)
sys.exit(any(version(name) != pinned for name, pinned in (pin.split("==") for pin in sys.argv[1:])))
PY
}
engine_and_venv_step() {
  say "capsule-engine ..."
  if [ "$ENGINE_FRESH" = 1 ] && engine_at_pin; then say "  Installed $ENGINE_ASSET from the capsulectl $PLUGIN_V release."
  elif engine_at_pin; then
    if [ "$MAIN_MODE" = 1 ]; then already "already built (${CAPSULE_ENGINE_COMMIT:0:7})"; else already "already installed ($ENGINE_ASSET)"; fi
  elif [ "$MAIN_MODE" = 0 ]; then
    say "  Downloading $ENGINE_ASSET ..."
    DOING="downloading and installing $ENGINE_ASSET"; run download_engine
    DOING="checking capsule-engine"; run engine_at_pin
  else
    say "  Building it ..."
    DOING="building capsule-engine"; run build_engine
    DOING="checking capsule-engine"; run engine_at_pin
  fi
  say "The demo's Python environment ..."
  if venv_ready; then already "already made"; return 0; fi
  say "  Making it ..."
  DOING="making the Python environment"
  # a venv cut short (python there, pip not) is made again
  "$VPY" -m pip --version >/dev/null 2>&1 || run "$PY" -m venv --clear "$SKILLS/.venv"
  run "$VPY" -m pip install -q cryptography pyyaml rfc8785 "${VENV_PINS[@]}"
  run venv_ready
}

# ---- Step 5: Goose Desktop -----------------------------------------------------------------------------------------
# pgrep -f also lists a process that only names that path in its arguments, a person's own shell included: each
# one's own executable is what counts, as in reset.py (actionstate#4527).
goose_running() {
  local pid pids name rc=0
  pids=$(pgrep -f "Goose.app/Contents/MacOS/Goose" 2>/dev/null) || rc=$?
  [ "$rc" -le 1 ] || stop "Could not check whether Goose runs (pgrep: $rc)."
  for pid in $pids; do
    name=$(ps -ww -o comm= -p "$pid" 2>/dev/null) || name=""
    case "$name" in *Goose.app/Contents/MacOS/Goose) return 0 ;; esac
    # a live process that cannot be named is neither Goose nor something else: nothing is done on a guess
    # (kill -0 fails for another user's live process too: only "No such process" means it is gone)
    if [ -z "$name" ]; then
      case "$(LC_ALL=C kill -0 "$pid" 2>&1)" in
        *"No such process"*) ;;
        *) stop "Could not check whether Goose runs (ps could not name pid $pid)." ;;
      esac
    fi
  done
  return 1
}
quit_goose() {
  goose_running || return 0
  say "  Quitting Goose ..."
  osascript -e 'quit app "Goose"' >/dev/null 2>&1 || true
  local _
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do goose_running || return 0; sleep 1; done
  stop "Goose did not quit. Quit it yourself (Goose menu, Quit Goose), then run this again."
}
install_goose() {
  local dl
  dl=$(mktemp -d "${TMPDIR:-/tmp}/ard-goose.XXXXXX") || return 1
  curl -fsSL -o "$dl/Goose.zip" "https://github.com/aaif-goose/goose/releases/download/v$GOOSE_VERSION/Goose-darwin-arm64.zip" \
    && ditto -x -k "$dl/Goose.zip" "$dl/x" && [ -d "$dl/x/Goose.app" ] \
    || return 1
  if [ -n "$GOOSE_KEPT" ]; then mkdir -p "${GOOSE_KEPT%/*}" && mv "$APP" "$GOOSE_KEPT" || return 1; fi
  if ! mv "$dl/x/Goose.app" "$APP"; then
    [ -z "$GOOSE_KEPT" ] || mv "$GOOSE_KEPT" "$APP"
    return 1
  fi
  rm -rf "$dl"
}
# Another Goose is in Applications, newer or older: nothing of it is quit or moved without a yes (#4321). It is
# kept, never removed, so that the person can go back.
ask_to_replace_goose() {  # ask_to_replace_goose <its version, or empty when unreadable>
  local have=${1:-unknown}
  GOOSE_KEPT="$HOME/ard-goose-before/Goose-$have.app"
  [ ! -e "$GOOSE_KEPT" ] || GOOSE_KEPT="${GOOSE_KEPT%.app}-$(date +%Y%m%d-%H%M%S).app"
  say "  Applications has Goose ${1:-of a version that cannot be read}. The demo needs Goose $GOOSE_VERSION."
  say "  Replacing it quits Goose and moves your copy to $GOOSE_KEPT."
  printf '  Replace it? [y/N] '
  read -r REPLY || REPLY=""
  say ""  # ends the prompt's line when no newline was echoed: the failure object must be a line of its own
  case $REPLY in
    y|Y|yes|Yes|YES) ;;
    *) stop "Goose was not quit or changed. The demo's windows need Goose $GOOSE_VERSION: run this again and answer y to replace it (your copy is kept)." ;;
  esac
}
goose_step() {
  local have
  say "Goose Desktop $GOOSE_VERSION ..."
  have=$(plutil -extract CFBundleShortVersionString raw "$APP/Contents/Info.plist" 2>/dev/null) || have=""
  if [ "$have" = "$GOOSE_VERSION" ]; then
    already "already installed"; return 0
  fi
  if [ -d "$APP" ]; then ask_to_replace_goose "$have"
  else say "  Installing it into Applications ..."; fi
  quit_goose
  DOING="downloading and installing Goose Desktop $GOOSE_VERSION"
  run install_goose
  [ -z "$GOOSE_KEPT" ] || say "  Your earlier Goose is in $GOOSE_KEPT."
}

# ---- Steps 6 to 9: the demo's own Goose, its model and its extensions ----------------------------------------------
# Reads the demo Goose's settings with open-windows.py's own code, so this script checks exactly what open-windows.py
# checks before it opens the windows. Prints one JSON object; "off" also turns every extension off (step 9).
goose_status() {  # goose_status [off]
  "$VPY" - "$SKILLS/examples/ard/goose/open-windows.py" "${1:-}" <<'PY'
import importlib.util, json, os, sys, tempfile
spec = importlib.util.spec_from_file_location("ow", sys.argv[1])
ow = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ow)
root = ow.goose_root()
out = {"root": str(root), "changed": False}
try:
    if sys.argv[2] == "off":
        # every extension on in the settings Goose runs on (the system file's too), switched off in the demo
        # Goose's own file, which Goose reads last; the file is replaced whole, so a stop midway leaves the old one
        import yaml
        on = [k for k, v in ow.goose_config(root)["extensions"].items()
              if isinstance(v, dict) and v.get("enabled") and k not in ow.KEPT_ON]
        if on:
            f = root / "config" / "config.yaml"
            doc = ow._yaml(f)
            ext = doc.setdefault("extensions", {}) or {}
            doc["extensions"] = ext
            for k in on:
                ext[k] = {**(ext.get(k) or {}), "enabled": False}
            tmp = None
            try:
                f.parent.mkdir(parents=True, exist_ok=True)
                fd, tmp = tempfile.mkstemp(dir=f.parent, prefix=".config.yaml.")
                with os.fdopen(fd, "w") as fh:
                    fh.write(yaml.safe_dump(doc, sort_keys=False, allow_unicode=True))
                os.replace(tmp, f)
            except OSError as exc:
                if tmp and os.path.exists(tmp):
                    os.unlink(tmp)
                raise ow.ConfigError(f"{f} could not be written ({exc.strerror or exc})") from exc
            out["changed"] = True
    cfg = ow.goose_config(root)
    out["on"] = sorted(str(v.get("display_name") or k) for k, v in cfg["extensions"].items()
                       if isinstance(v, dict) and v.get("enabled") and k not in ow.KEPT_ON)
except ow.ConfigError as exc:
    out["error"] = str(exc)
problem, provider = ow.check_provider(root)
out["problem"], out["provider"] = problem, provider
# the person's step is needed when no provider is chosen yet or the one chosen runs its own agent; any other problem
# is the script's to fix (the adapter, the extensions) or a message to show
extra = ow.launchd_env("GOOSE_ADDITIONAL_CONFIG_FILES")
chosen = ow.launchd_env("GOOSE_PROVIDER") or ow.provider_of(cfg) if "error" not in out else None
out["needs_choice"] = not extra and "error" not in out and (not chosen or chosen in ow.AGENT_PROVIDERS)
out["provider"] = provider or chosen
print(json.dumps(out))
PY
}
field() { printf '%s' "$1" | jq -r "$2"; }

install_acp() {  # step 6: the demo's own Claude Code adapter, pinned, under ~/ard-demo (never npm install -g)
  local pkg="$DEMO/acp/node_modules/@agentclientprotocol/claude-agent-acp/package.json"
  if [ "$(jq -r .version "$pkg" 2>/dev/null)" = "$ACP_VERSION" ] && [ -x "$DEMO/acp/node_modules/.bin/claude-agent-acp" ]; then
    already "the demo's Claude Code adapter: already installed ($ACP_VERSION)"
  else
    say "  Installing the demo's own Claude Code adapter $ACP_VERSION into $DEMO/acp (only the demo uses it) ..."
    DOING="installing the Claude Code adapter"
    run npm install --prefix "$DEMO/acp" "@agentclientprotocol/claude-agent-acp@$ACP_VERSION"
  fi
}
# install_words: the viewer's own `capsule-viewer-words` command (capsule-viewer#845) under $DEMO/viewer-words (never
# npm install -g). The chat prints its lines instead of keeping a copy of the wording (evidencebook#1780). A release run
# installs the npm version of the set's capsule-viewer release; a --main run builds it from the viewer in the evidencebook
# checkout, as every other part of --main is, so it takes the arguments main's demo sends.
words_from_main() {  # packs $VIEWER_DIR/ts and installs that; built-from exists before the install, and names the commit after it
  local pack="$DEMO/dist/viewer-words"
  rm -rf "$pack" "$DEMO/viewer-words" && mkdir -p "$pack" || return 1
  (cd "$VIEWER_DIR/ts" && npm ci --no-audit --no-fund && npm pack --ignore-scripts --pack-destination "$pack") || return 1
  # empty first: a run stopped during the install is never taken for a release's
  mkdir -p "$DEMO/viewer-words" && : >"$DEMO/viewer-words/built-from" \
    && npm install --prefix "$DEMO/viewer-words" "$pack"/*.tgz \
    && printf '%s\n' "$EVIDENCEBOOK_COMMIT" >"$DEMO/viewer-words/built-from"
}
install_words() {
  local ver="" bin="$DEMO/viewer-words/node_modules/.bin/capsule-viewer-words"
  if [ "$MAIN_MODE" = 1 ]; then
    if [ -x "$bin" ] && [ "$(cat "$DEMO/viewer-words/built-from" 2>/dev/null)" = "$EVIDENCEBOOK_COMMIT" ]; then
      already "the viewer's words command: already built (evidencebook ${EVIDENCEBOOK_COMMIT:0:7})"; return 0
    fi
    say "  Building the viewer's words command from evidencebook ${EVIDENCEBOOK_COMMIT:0:7} ..."
    DOING="building capsule-viewer-words from the viewer in evidencebook (${EVIDENCEBOOK_COMMIT:0:7})"
    run words_from_main
    return 0
  fi
  if [ -n "$SET_FILE" ] && [ -f "$SET_FILE" ]; then ver=$(rs_get "$SET_FILE" components.capsule-viewer-ts.npm.version 2>/dev/null) || ver=""; fi
  [ -n "$ver" ] || stop "the release set names no capsule-viewer npm version, so the viewer's words command cannot be installed."
  # one a --main run built carries the same version number as a release, so it is installed again
  if [ ! -f "$DEMO/viewer-words/built-from" ] && [ -x "$bin" ] \
    && [ "$(jq -r .version "$DEMO/viewer-words/node_modules/@action-state-group/capsule-viewer/package.json" 2>/dev/null)" = "$ver" ]; then
    already "the viewer's words command: already installed ($ver)"
  else
    say "  Installing the viewer's words command $ver into $DEMO/viewer-words ..."
    DOING="installing capsule-viewer-words $ver"
    rm -rf "$DEMO/viewer-words"
    run npm install --prefix "$DEMO/viewer-words" "@action-state-group/capsule-viewer@$ver"
  fi
}
claude_signed_in() { claude auth status 2>/dev/null | jq -e '.loggedIn == true' >/dev/null 2>&1; }
need_login_keychain() {  # $1: what did not happen. A sign-in cannot be saved on a HOME with no login keychain (#1126)
  security login-keychain >/dev/null 2>&1 \
    || stop "$1 This macOS session cannot read a login keychain, where Claude Code saves the sign-in (HOME is $HOME). Run the set-up from your own macOS account, with HOME set to your user folder, then run it again."
}
claude_sign_in_failed() {  # with no keychain another try cannot help
  need_login_keychain "$1"
  stop "$1 Run this again to try once more."
}
claude_code() {  # the claude CLI and its sign-in, for Claude Code ACP
  if command -v claude >/dev/null 2>&1; then already "Claude Code: already installed"
  else
    say "  Installing Claude Code with Homebrew (brew install --cask claude-code) ..."
    DOING="installing Claude Code"
    run brew_install --cask claude-code
  fi
  if claude_signed_in; then already "Claude Code: already signed in"; return 0; fi
  need_login_keychain "Claude Code is not signed in."  # before the sign-in opens a browser page and macOS a keychain dialog
  say "  Sign in to Claude Code: a browser page opens; sign in there with your Claude account, then come back here."
  claude auth login || claude_sign_in_failed "the Claude Code sign-in did not finish."
  claude_signed_in || claude_sign_in_failed "Claude Code is still not signed in."
}

start_demo_goose() {
  DOING="starting the demo's own Goose"
  run "$VPY" "$SKILLS/examples/ard/goose/open-windows.py" --goose-only
}

# Set-up step 8, the person's one step: choose the model, sign in, check that it answers.
choose_model() {
  local choice status
  say ""
  say "One step is yours: choose the model the demo's Goose windows use."
  say "  1  Claude Code (your Claude subscription)"
  say "  2  Another provider: ChatGPT Codex (a ChatGPT sign-in) or an API key (Google, OpenAI, Anthropic and others)"
  while :; do
    ask "Type 1 or 2, then press Return: "
    choice=$REPLY
    case "$choice" in 1|2) break ;; esac
  done
  if [ "$choice" = 1 ]; then install_acp; claude_code; QUIET_STEP=1; fi
  quit_goose
  say "  Starting the demo's own Goose ..."
  start_demo_goose
  say ""
  # it opens at 676x400, where step 2's Continue sits below the window's edge (#1898 F3; Sherlock2's words, Buzz 3b39abbc)
  say "The Goose window that just opened is small and hides some buttons. Make it bigger first by dragging a bottom corner. Then, in that window:"
  say "  1. Click Connect to a Provider."
  if [ "$choice" = 1 ]; then
    say "  2. Type claude in the search box, pick Claude Code ACP, wait for \"ACP adapter found\", then click Continue."
  else
    say "  2. Pick your provider and follow its screens: ChatGPT Codex, then sign in; or Google, OpenAI or Anthropic,"
    say "     then paste your API key. Only the demo's Goose keeps it."
  fi
  say "  3. On the privacy screen, untick \"Share anonymous usage data\" if you like, then click Get Started."
  say "  4. Type hello in the chat and check that it answers."
  while :; do
    ask "When it has answered, press Return here: "
    quit_goose
    status=$(goose_status off) || stop "the demo Goose's settings could not be read."
    [ "$(field "$status" '.error // ""')" = "" ] || stop "$(field "$status" .error)"
    [ "$(field "$status" .changed)" = false ] || EXTENSIONS_TURNED_OFF=1
    if [ "$(field "$status" .needs_choice)" = false ]; then break; fi
    say ""
    # with no model chosen yet, open-windows.py's message points at a command; this step is where the person is
    if [ "$(field "$status" '.provider // ""')" = "" ]; then say "  Not yet: no model is chosen in the demo's Goose."
    else say "  Not yet: $(field "$status" .problem)."; fi
    say "  Starting the demo's Goose again: choose the model as above."
    start_demo_goose
  done
}

goose_settings_step() {
  local status provider
  status=$(goose_status) || stop "the demo Goose's settings could not be read."
  say "The demo's own Goose (its settings: $(field "$status" .root); your own Goose is never changed) ..."
  [ "$(field "$status" '.error // ""')" = "" ] || stop "$(field "$status" .error)"
  if [ "$(field "$status" .needs_choice)" = true ]; then
    choose_model
  else
    already "model: already chosen ($(field "$status" .provider))"
  fi
  status=$(goose_status) || stop "the demo Goose's settings could not be read."
  provider=$(field "$status" '.provider // ""')
  if [ "$provider" = claude-acp ]; then install_acp; claude_code; fi
  QUIET_STEP=0
  # step 9: every extension off, so each window's agent has only its own demo tools and cannot click the payment dialog
  if [ "$(field "$status" '.on | length')" != 0 ]; then
    quit_goose
    status=$(goose_status off) || stop "the demo Goose's settings could not be read."
    [ "$(field "$status" '.error // ""')" = "" ] || stop "$(field "$status" .error)"
    EXTENSIONS_TURNED_OFF=1
  fi
  # the scheduler stays on (open-windows.py KEPT_ON): the line says so, not "every" (#1898 F2)
  if [ "$EXTENSIONS_TURNED_OFF" = 1 ]; then say "  Turned off every Goose extension in the demo's Goose except the scheduler, which stays on."
  else already "Goose extensions: already all off except the scheduler"; fi
  [ "$(field "$status" '.on | length')" = 0 ] \
    || stop "these Goose extensions are still on: $(field "$status" '.on | join(", ")'). One switched on in /etc/goose/config.yaml cannot be switched off here; ask whoever looks after this Mac."
  status=$(goose_status) || stop "the demo Goose's settings could not be read."
  [ "$(field "$status" '.problem // ""')" = "" ] || stop "$(field "$status" .problem)"
  PROVIDER=$(field "$status" .provider)
  case "$PROVIDER" in  # Sherlock2 on #365: the summary names the provider, by the name its screen shows
    claude-acp) PROVIDER="Claude Code (adapter $ACP_VERSION)" ;;
    chatgpt_codex) PROVIDER="ChatGPT Codex" ;;
    google) PROVIDER=Google ;;
    openai) PROVIDER=OpenAI ;;
    anthropic) PROVIDER=Anthropic ;;
  esac
}

# Last: a real stamp on a throwaway log, so a witness whose home page answers but that takes no stamps stops the set-up
# here and not in the middle of a run (evidencebook-skills#359; examples/ard/witness_check.py).
witness_step() {
  # testbed.sh hands this check to the testbed, which measures the hosted witness and offers the local one when it is
  # slow (evidencebook-skills#382): a slow or refusing hosted witness must not stop the set-up before that offer
  if [ "${ARD_SETUP_WITNESS:-}" = testbed ]; then
    say "Witness: no test stamp here. The testbed sets up the witness next."
    return 0
  fi
  say "Action State's witness: one test stamp (it can take up to a minute) ..."
  local out
  if out=$(ARD_EVIDENCEBOOK="$DEMO/evidencebook" CAPSULECTL_DEAL="$PLUGINS/capsulectl-deal" \
           "$VPY" "$SKILLS/examples/ard/witness_check.py" 2>&1); then
    say "  $out"
  else
    stop "$out"
  fi
}

# The commits this set-up built from, printed and kept in $DEMO/resolved.txt (a hand run's or CI's record of what "main"
# meant that day). It is written whole and only after every build passed, so a stop midway leaves the last good record.
record_resolved() {
  local mode=release tmp built digest=""
  [ "$MAIN_MODE" = 0 ] || mode=main
  if [ "$MAIN_MODE" = 1 ]; then
    digest=$(awk '{print $1}' "$VIEWER_MAIN/history-view.iife.js.sha256")
    [ "${#digest}" = 64 ] || stop "the History script's checksum in $VIEWER_MAIN is missing or unreadable; run this again."
  fi
  tmp=$(mktemp "$DEMO/resolved.XXXXXX") || stop "$DEMO/resolved.txt could not be written."
  {
    printf 'mode: %s\n' "$mode"
    [ "$MAIN_MODE" = 1 ] || printf 'release-set: %s\ncapsulectl: %s\ncapsule-engine-asset: %s\ncapsule-engine-sha256: %s\ncapsulectl-actionstate-asset: %s\ncapsulectl-actionstate-sha256: %s\n' "$RELEASE_SET" "$PLUGIN_V" "$ENGINE_ASSET" "$ENGINE_DIGEST" "$LAUNCHER_ASSET" "$LAUNCHER_DIGEST"
    # the full commit of a tried evidencebook-skills ref (ARD_SKILLS_REF), so a later --update stays on it even if the branch moves
    [ "$MAIN_MODE" = 0 ] || [ -z "${ARD_SKILLS_REF:-}" ] || printf 'evidencebook-skills-ref: %s\n' "$(git -C "$SKILLS" rev-parse HEAD)"
    [ "$MAIN_MODE" = 0 ] || [ -z "${ARD_EVIDENCEBOOK_REF:-}" ] || printf 'evidencebook-ref: %s\n' "$EVIDENCEBOOK_COMMIT"
    printf 'evidencebook: %s\n%s: %s\n' "$EVIDENCEBOOK_COMMIT" "${CORE_REPO:-capsule-cli}" "$CAPSULE_CLI_COMMIT"
    [ -z "$CORE_NOTE" ] || printf 'capsulectl-core: %s\n' "$CORE_V"
    [ "$MAIN_MODE" = 0 ] || printf 'capsule-engine: %s\n' "$CAPSULE_ENGINE_COMMIT"
    if [ "$MAIN_MODE" = 1 ]; then  # the repository's name is the key, as for the others; the script's digest is what pages.py reads
      printf 'capsule-viewer-history-sha256: %s\n' "$digest"
    fi
  } >"$tmp" || stop "$DEMO/resolved.txt could not be written."
  mv -f "$tmp" "$DEMO/resolved.txt" || stop "$DEMO/resolved.txt could not be written."
  built="evidencebook-skills $(git -C "$SKILLS" rev-parse --short=7 HEAD), evidencebook $EVIDENCEBOOK_COMMIT, ${CORE_REPO:-capsule-cli} $CAPSULE_CLI_COMMIT, $([ "$MAIN_MODE" = 0 ] && engine_label || echo "capsule-engine $CAPSULE_ENGINE_COMMIT")"
  say "Built from ($mode, recorded in $DEMO/resolved.txt): $built."
}

main() {
  set -euo pipefail
  trap on_exit EXIT
  local arg
  for arg in ${1+"$@"}; do
    case "$arg" in
      --real-rail) REAL_RAIL=1 ;;
      --main) MAIN_MODE=1 ;;
      --update) UPDATE_ONLY=1 ;;  # with --main: resolve, build what moved and record, nothing else (demo.py reset)
      --continue) CONTINUED=1 ;;  # set by this script when it hands over to the checkout's copy (step 2)
      -h|--help) say "Sets up the ARD demo on this Mac (RUNBOOK.md, \"Set up, once\"). Run it again at any time: it skips what is done."
                 say "  --real-rail  also check for Rust, which the real rail needs"
                 say "  --main       Action State's own runs: build evidencebook, with its viewer and its capsule-engine (and capsulectl from capsule-evidence), from their main"
                 say "  --update     with --main: only resolve main again, rebuild what moved and record it (no Goose or witness step)"; return 0 ;;
      *) bad_input "unknown option $arg (the options are --real-rail, --main and --update)." ;;
    esac
  done
  [ "$UPDATE_ONLY" = 0 ] || [ "$MAIN_MODE" = 1 ] || bad_input "--update is for --main only: a release set-up has nothing to follow."
  [ "$MAIN_MODE" = 1 ] || [ -z "${ARD_EVIDENCEBOOK_REF:-}" ] \
    || bad_input "ARD_EVIDENCEBOOK_REF is for --main only: a release set-up builds nothing from it. Unset it, or add --main."
  [ "$MAIN_MODE" = 0 ] || [ -z "${ARD_RELEASE_SET_FILE:-}" ] \
    || bad_input "ARD_RELEASE_SET_FILE is for a release set-up only: --main resolves no release set. Unset it, or drop --main."
  # A set-up that fails or is stopped leaves no marker (see the end of this function); --update is the reset's own call.
  [ "$UPDATE_ONLY" = 1 ] || rm -f "$DEMO/.main-resolved"
  LOG=$(mktemp "${TMPDIR:-/tmp}/ard-setup.XXXXXX")
  KEEP_LOG=0
  prerequisites
  if [ "$CONTINUED" = 0 ]; then
    say "Getting the code into $DEMO ..."
    mkdir -p "$DEMO"
    # evidencebook-skills runs at main; ARD_SKILLS_REF names another ref, only to try a branch before it merges. The ref tried
    # is recorded in resolved.txt (record_resolved), and --update (the reset's call, in a terminal without the variable) keeps
    # it unless ARD_SKILLS_REF names another (#669). Exported so the checkout's own copy, which writes the record, sees it.
    local skills_ref=${ARD_SKILLS_REF:-}
    if [ -z "$skills_ref" ] && [ "$UPDATE_ONLY" = 1 ] && [ -f "$DEMO/resolved.txt" ]; then
      skills_ref=$(awk -F': ' '$1 == "evidencebook-skills-ref" {print $2}' "$DEMO/resolved.txt")
    fi
    if [ -n "$skills_ref" ]; then export ARD_SKILLS_REF="$skills_ref"; else unset ARD_SKILLS_REF; fi
    at_commit evidencebook-skills "${skills_ref:-origin/main}"
    # The checkout's own copy of this script does the rest, with the pins of the commit just checked out.
    rm -f "$LOG"
    exec /bin/bash "$SKILLS/examples/ard/setup.sh" --continue ${1+"$@"}
  fi
  read_tool_pins
  if [ "$MAIN_MODE" = 1 ]; then
    # the plugins are built from evidencebook at main; ARD_EVIDENCEBOOK_REF names another ref, only to try a branch before it
    # merges, with ARD_SKILLS_REF's rules: its commit is recorded (record_resolved) and --update keeps it (#2160)
    local eb_ref=${ARD_EVIDENCEBOOK_REF:-}
    if [ -z "$eb_ref" ] && [ "$UPDATE_ONLY" = 1 ] && [ -f "$DEMO/resolved.txt" ]; then
      eb_ref=$(awk -F': ' '$1 == "evidencebook-ref" {print $2}' "$DEMO/resolved.txt")
    fi
    if [ -n "$eb_ref" ]; then
      export ARD_EVIDENCEBOOK_REF="$eb_ref"
      say "Resolving evidencebook at the ref tried, $eb_ref ..."
    else
      unset ARD_EVIDENCEBOOK_REF
      say "Resolving evidencebook at main, and capsule-evidence's capsulectl ..."
    fi
    at_commit evidencebook "${eb_ref:-origin/main}" built
    EVIDENCEBOOK_COMMIT=$(git -C "$DEMO/evidencebook" rev-parse HEAD)
    VIEWER_DIR="$DEMO/evidencebook/report/viewer"
    # a ref from before the viewer moved into evidencebook (evidencebook#1629) has no report/viewer to build from
    [ -d "$VIEWER_DIR/ts" ] || stop "evidencebook at ${EVIDENCEBOOK_COMMIT:0:7} has no report/viewer (it is from before the viewer moved into evidencebook, evidencebook#1629). Name a ref after that move in ARD_EVIDENCEBOOK_REF, or leave it unset for main."
    # the core: capsule-evidence's main, which the book build and this script's stamps name as the core's commit (the name
    # CAPSULE_CLI_COMMIT is kept for the released paths)
    CORE_REPO=capsule-evidence
    CAPSULE_CLI_COMMIT=$(git ls-remote "$ORG/capsule-evidence.git" refs/heads/main | cut -f1) || CAPSULE_CLI_COMMIT=
    [[ "$CAPSULE_CLI_COMMIT" =~ ^[0-9a-f]{40}$ ]] || stop "git ls-remote gave no commit for capsule-evidence main."
    CAPSULE_ENGINE_COMMIT=$EVIDENCEBOOK_COMMIT  # the engine is engine/go of that checkout
    CORE_V="main-${CAPSULE_CLI_COMMIT:0:7}"
    PLUGIN_V="main-${EVIDENCEBOOK_COMMIT:0:7}"
  else
    say "$([ -n "${ARD_RELEASE_SET_FILE:-}" ] && echo "Reading the named release set ..." || echo "Finding the newest release set ...")"
    resolve_release_set
    viewer_stage  # before the checkout moves, so a download that fails leaves the old set-up as it was
    at_commit evidencebook "$EVIDENCEBOOK_COMMIT"
  fi
  export GOTOOLCHAIN=auto PATH="$LOCAL_BIN:$PATH"
  # what this set-up's own install puts outside $DEMO, for `demo.py reset --end-of-run` (#3804, folders.note)
  local kept="$SKILLS/examples/ard/folders.py" outside="{}"
  [ ! -f "$kept" ] || outside=$("$PY" "$kept" outside) || stop "Could not look at what of capsulectl is already here."
  if [ "$MAIN_MODE" = 1 ]; then capsulectl_main_step; else capsulectl_step; viewer_publish; fi
  [ ! -f "$kept" ] || "$PY" "$kept" note "$DEMO" "$outside" || stop "Could not write in $DEMO."
  engine_and_venv_step
  install_words
  record_resolved  # before Goose and the witness, which need a person: the commits are on record whatever stops later
  if [ "$UPDATE_ONLY" = 1 ]; then say "Main is followed: the demo is built from the commits above."; return 0; fi
  goose_step
  goose_settings_step
  witness_step
  say ""
  say "Set-up is done at evidencebook-skills $(git -C "$SKILLS" rev-parse --short=7 HEAD), capsulectl $([ "$MAIN_MODE" = 1 ] && echo "$CORE_V" || echo "$PLUGIN_V$CORE_NOTE") (${CORE_REPO:-capsule-cli} ${CAPSULE_CLI_COMMIT:0:7}, plugins built from evidencebook ${EVIDENCEBOOK_COMMIT:0:7}), $(engine_label), Goose Desktop $GOOSE_VERSION, provider $PROVIDER."
  # testbed.sh runs the set-up and then brings everything up itself: no page to go to next
  [ "${ARD_SETUP_WITNESS:-}" = testbed ] || say "Next: \"In every terminal\" in the RUNBOOK."
  # Tell the run's reset that this set-up has just resolved and built main, so it does not print it all again (#542). A child
  # cannot set its parent's environment, so it is a file, and only this path reaches a testbed.sh that started before the
  # fix (the running file is the old text, which sets no flag; it still runs this copy of the set-up and the new testbed.py).
  # It names the checkout commit, the time and the testbed.sh process (our parent, which becomes testbed.py by exec).
  if [ "${ARD_SETUP_WITNESS:-}" = testbed ] && [ "$MAIN_MODE" = 1 ]; then
    printf '%s %s %s\n' "$(git -C "$SKILLS" rev-parse HEAD)" "$(date +%s)" "$PPID" > "$DEMO/.main-resolved.tmp" &&
      mv -f "$DEMO/.main-resolved.tmp" "$DEMO/.main-resolved"
  fi
}

main ${1+"$@"}
exit
