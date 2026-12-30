#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# Set up the outcome report quickstart on this machine, once (RUNBOOK.md, "1. Set up, once"; evidencebook-skills#837).
#
#   f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
#   ~/outcome-report/evidencebook-skills/examples/quickstart/setup.sh
#
# It checks the tools the runbook needs, clones this repository into ~/outcome-report/evidencebook-skills (or moves an
# unchanged checkout there to the current main), installs the latest capsulectl release and its book plugin with
# install_capsulectl.sh, and makes the checkout's Python environment. Run it again at any time: it skips what is already
# done, and moves to a newer capsulectl release when one is published (it asks GitHub, so it needs the network).
#
# Two modes (evidencebook-skills#1007). The default installs the latest published release: what a person outside Action
# State gets. --main (or QUICKSTART_SETUP_MAIN=1) is for our own runs: it resolves evidencebook at its
# current origin/main, builds capsulectl and its book plugin (with the viewer's page: the viewer is report/viewer of that
# checkout) from it (install_capsulectl.sh --main), and records the commits in resolved.txt beside the checkout. It needs Go, Node and
# npm. A main that cannot be fetched or built stops the set-up naming it; nothing falls back to a release or an older
# main. --main --update does only the resolving, building and recording.
#
#   QUICKSTART_DIR  the folder that holds the checkout (default ~/outcome-report)
#   QUICKSTART_REF  a commit or branch of this repository to set up instead of main (to try a change before it merges)
#
# The whole script is functions, and main runs on the last line: bash reads all of it before running any, so moving the
# checkout this file lives in cannot change the code that is running, and a download cut short runs nothing.

REPO_URL=${QUICKSTART_REPO_URL:-https://github.com/action-state-group/actionstate}  # another URL: tests only
ORG_URL=${QUICKSTART_ORG_URL:-https://github.com/action-state-group}  # --main's repositories; another URL: tests only
MAIN_REPOS=(evidencebook)  # the viewer is report/viewer of the evidencebook checkout (evidencebook#1629)
MAIN_MODE=0
UPDATE_ONLY=0
case ${QUICKSTART_SETUP_MAIN:-0} in 1|true|yes) MAIN_MODE=1 ;; esac
DIR="${QUICKSTART_DIR:-$HOME/outcome-report}"
case $DIR in /*) ;; *) DIR="$PWD/$DIR" ;; esac  # the printed cd line must work from any folder
SKILLS="$DIR/evidencebook-skills"
PACKAGES=(pyyaml rfc8785 jsonschema jevals==0.1.4)  # what the runbook's scripts import (judge/tests/quickstart_guide.sh installs the same)
CONTINUED=0
SCRIPT_SOURCE=${BASH_SOURCE[0]:-}  # non-empty only when read from a script file (empty when piped to bash via stdin)
RETRY_ENV=  # QUICKSTART_REF, QUICKSTART_DIR and QUICKSTART_SETUP_MAIN as set now, each "NAME=value " to put before the command
RETRY=  # retry command as a shell reads it back: what the older-Python stop tells a person to run again
UV_RETRY=  # the same without Homebrew or admin rights

say() { printf '%s\n' "$*"; }
# repo_id <url>: github.com/<owner>/<name> for the HTTPS and SSH spellings of a GitHub repository, so they compare
# equal; any other URL stays as written behind "url:", so no path can read as a GitHub repository (a stand-in in the tests)
repo_id() {
  local re='^(https://github\.com/|ssh://git@github\.com/|git@github\.com:)([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/?$'
  if [[ $1 =~ $re ]]; then
    local owner=${BASH_REMATCH[2]} name=${BASH_REMATCH[3]%.git}
    # this repository's earlier name, which GitHub redirects: a checkout under it keeps its own URL
    [ "$owner/$name" != action-state-group/evidencebook ] || name=actionstate
    printf 'github:%s/%s\n' "$owner" "$name"
  else printf 'url:%s\n' "$1"; fi
}
stop() {
  printf 'Set-up stopped: %s\n' "$*" >&2
  exit 1
}

# ---- What you need -------------------------------------------------------------------------------------------------
prerequisites() {
  local t tools=(git curl jq python3 shasum tar)
  [ "$MAIN_MODE" = 0 ] || tools+=(go node npm)
  for t in "${tools[@]}"; do
    command -v "$t" >/dev/null 2>&1 || stop "$t is not installed. Install it, then run this again."
  done
  # jevals 0.1.4 needs Python 3.10 or later
  python3 -c 'import sys; sys.exit(sys.version_info < (3, 10))' >/dev/null 2>&1 \
    || stop "python3 is older than 3.10, which the runbook's packages need. Install a newer Python 3 and put its folder first on PATH, then run this again. On a Mac with Homebrew: brew install python@3.12, then run: $RETRY
Without Homebrew or admin rights, this installs Python 3.12 in your own folder with uv and runs the set-up again: $UV_RETRY"
  python3 -c 'import venv, ensurepip' >/dev/null 2>&1 \
    || stop "python3 cannot make a virtual environment (its venv module is missing). Install it (on Debian or Ubuntu: sudo apt install python3-venv), then run this again."
}

# clone_history <url> <dir>: the whole history without old file contents, which git fetches if ever asked for
# (actionstate#2710). A path on this machine is cloned as it is: git would ignore the filter and warn.
clone_history() {
  local filter=--filter=blob:none
  case $1 in /*) filter= ;; esac
  git clone -q ${filter:+"$filter"} "$1" "$2"
}
# ---- The checkout --------------------------------------------------------------------------------------------------
# own_checkout <folder> <url>: stop unless the folder is the top of a checkout of that URL with no changes of its own
own_checkout() {
  local dir=$1 url=$2 origin untracked=${3:-no}
  # the folder itself must be a checkout's top, not a folder inside some other checkout
  [ -e "$dir/.git" ] && [ "$(cd "$dir" && git rev-parse --show-toplevel 2>/dev/null)" = "$(cd "$dir" && pwd -P)" ] \
    || stop "$dir is there but is not a git checkout. Move it aside, then run this again."
  # as written (not rewritten by insteadOf), and only one: git fetches from the first of several
  origin=$(git -C "$dir" config --get-all remote.origin.url 2>/dev/null) || origin=""
  [ "$(printf '%s\n' "$origin" | grep -c .)" -le 1 ] || stop "$dir has several URLs for origin. Move it aside, or set QUICKSTART_DIR to another folder, then run this again."
  [ "$(repo_id "$origin")" = "$(repo_id "$url")" ] \
    || stop "$dir is a checkout of ${origin:-no remote}, not $url. Move it aside, or set QUICKSTART_DIR to another folder, then run this again."
  [ -z "$(git -C "$dir" status --porcelain --untracked-files="$untracked")" ] \
    || stop "$dir has changes of its own, so it was not moved. Keep them elsewhere (git -C \"$dir\" stash), then run this again."
}
# move_origin <folder> <url>: a checkout made when this code lived in evidencebook-skills has that repository as origin;
# this repository holds the same history, so only the address changes (the move is said, then own_checkout checks as usual)
move_origin() {
  local dir=$1 url=$2 origin
  [ -e "$dir/.git" ] || return 0
  origin=$(git -C "$dir" config --get-all remote.origin.url 2>/dev/null) || return 0
  [ "$(repo_id "$origin")" = "github:action-state-group/evidencebook-skills" ] || return 0
  [ -z "$(git -C "$dir" status --porcelain --untracked-files=no)" ] \
    || stop "$dir has changes of its own, so it was not moved. Keep them elsewhere (git -C \"$dir\" stash), then run this again."
  say "Moving $dir to $url (evidencebook-skills is part of actionstate now) ..."
  git -C "$dir" remote set-url origin "$url" || stop "could not change origin of $dir. Move it aside, then run this again."
}
checkout_step() {
  local want head target
  if [ ! -e "$SKILLS" ]; then
    say "Downloading actionstate into $SKILLS ..."
    mkdir -p "$DIR" || stop "$DIR could not be made."
    clone_history "$REPO_URL" "$SKILLS" || stop "could not download $REPO_URL. Check the network, then run this again."
  fi
  move_origin "$SKILLS" "$REPO_URL"
  own_checkout "$SKILLS" "$REPO_URL"
  want=${QUICKSTART_REF:-main}
  # the ref is asked of origin now (a branch where it is today, or a commit such as a PR head), never taken from what an
  # earlier fetch left behind; a ref is a full commit id or a branch name, nothing else (no tag, no refspec)
  if [[ $want =~ ^[0-9a-f]{40}$ ]]; then
    git -C "$SKILLS" cat-file -e "$want^{commit}" 2>/dev/null || git -C "$SKILLS" fetch -q origin "$want" 2>/dev/null \
      || stop "could not get commit $want from $REPO_URL: it has no such commit, or the network is down."
    [ "$(git -C "$SKILLS" cat-file -t "$want")" = commit ] || stop "QUICKSTART_REF=$want is not a commit. Give a full commit id or a branch name (tags are not accepted)."
    target=$want
  else
    git check-ref-format --branch "$want" >/dev/null 2>&1 && [ "${want#-}" = "$want" ] \
      || stop "QUICKSTART_REF=$want is neither a full commit id nor a branch name."
    git -C "$SKILLS" fetch -q origin "refs/heads/$want" 2>/dev/null \
      || stop "could not get branch $want from $REPO_URL: it has no such branch, or the network is down."
    target=$(git -C "$SKILLS" rev-parse -q --verify "FETCH_HEAD^{commit}") || stop "could not read branch $want from $REPO_URL."
  fi
  head=$(git -C "$SKILLS" rev-parse HEAD)
  if [ "$head" = "$target" ]; then
    say "actionstate: already at ${target:0:7}"
  else
    say "Setting actionstate to ${target:0:7} ($want) ..."
    git -C "$SKILLS" checkout -q --detach "$target" || stop "could not move $SKILLS to ${target:0:7}."
  fi
}

# ---- capsulectl, its book plugin, and the Python environment -------------------------------------------------------
capsulectl_step() {
  say "capsulectl and its book plugin ..."
  bash "$SKILLS/examples/quickstart/install_capsulectl.sh" </dev/null \
    || stop "capsulectl was not installed (the lines above say why). Fix that, then run this again."
}
# ---- --main: our own runs ------------------------------------------------------------------------------------------
# main_checkout <name>: $DIR/<name> at the commit origin's main is at now (asked of origin, never what an earlier fetch left)
main_checkout() {
  local name=$1 dir="$DIR/$1" url="$ORG_URL/$1"
  if [ ! -e "$dir" ]; then
    say "  Downloading $name ..."
    clone_history "$url" "$dir" || stop "could not download $name from $url. Check the network, then run this again."
  fi
  own_checkout "$dir" "$url" normal  # a file of its own would be built under main's commit
  git -C "$dir" fetch -q origin refs/heads/main || stop "could not get $name's main from $url. Check the network, then run this again."
  git -C "$dir" checkout -q --detach FETCH_HEAD || stop "could not move $dir to $name's main."
  say "  $name main: $(git -C "$dir" rev-parse HEAD)"
}
main_step() {
  local name
  say "Resolving evidencebook (with its viewer) at main ..."
  for name in "${MAIN_REPOS[@]}"; do main_checkout "$name"; done
  say "capsulectl, its book plugin and evidencebook's own plugins (judge, contract, result, ...), built from main ..."
  bash "$SKILLS/examples/quickstart/install_capsulectl.sh" --main "$DIR" </dev/null \
    || stop "capsulectl was not built from main (the lines above say why). No release or older main was installed instead. Fix that, then run this again."
}
record_resolved() {
  local name built record core tmp=""
  built="evidencebook-skills $(git -C "$SKILLS" rev-parse HEAD)"
  record="evidencebook-skills: $(git -C "$SKILLS" rev-parse HEAD)"
  for name in "${MAIN_REPOS[@]}"; do
    built="$built, $name $(git -C "$DIR/$name" rev-parse HEAD)"
    record="$record"$'\n'"$name: $(git -C "$DIR/$name" rev-parse HEAD)"
  done
  # the core is capsule-evidence's main, built by install_capsulectl.sh; its commit is what the installed capsulectl reports
  core=$("$HOME/.local/bin/capsulectl" --version 2>/dev/null | sed -n 's/.*(commit \([0-9a-f]\{40\}\)).*/\1/p' | head -1)
  if [ -n "$core" ]; then built="$built, capsule-evidence $core"; record="$record"$'\n'"capsule-evidence: $core"; fi
  { tmp=$(mktemp "$DIR/resolved.XXXXXX") && printf 'mode: main\n%s\n' "$record" >"$tmp" && mv -f "$tmp" "$DIR/resolved.txt"; } \
    || { rm -f "${tmp:-}"; stop "$DIR/resolved.txt could not be written."; }
  say "Built from (main, recorded in $DIR/resolved.txt): $built."
}

venv_ready() {
  [ -x "$SKILLS/.venv/bin/python" ] && [ -f "$SKILLS/.venv/bin/activate" ] && [ -r "$SKILLS/.venv/bin/activate" ] && "$SKILLS/.venv/bin/python" - "${PACKAGES[@]}" >/dev/null 2>&1 <<'PY'
import sys
from importlib.metadata import version
for p in sys.argv[1:]:
    name, _, pin = p.partition("==")
    v = version(name)
    if pin and v != pin:
        sys.exit(1)
PY
}
venv_step() {
  say "The checkout's Python environment (.venv) ..."
  if venv_ready; then say "  already made"; return 0; fi
  # a venv cut short (python there, pip or activate not) is made again
  { [ -f "$SKILLS/.venv/bin/activate" ] && [ -r "$SKILLS/.venv/bin/activate" ] && "$SKILLS/.venv/bin/python" -m pip --version >/dev/null 2>&1; } \
    || python3 -m venv --clear "$SKILLS/.venv" \
    || stop "the Python environment could not be made in $SKILLS/.venv."
  PIP_DISABLE_PIP_VERSION_CHECK=1 "$SKILLS/.venv/bin/python" -m pip install --quiet "${PACKAGES[@]}" \
    || stop "the Python packages did not install into $SKILLS/.venv (the lines above say why)."
  venv_ready || stop "the Python environment in $SKILLS/.venv is missing a package after the install."
}

main() {
  set -euo pipefail
  local arg retry_args=""
  for arg in QUICKSTART_REF QUICKSTART_DIR QUICKSTART_SETUP_MAIN; do
    [ -z "${!arg+x}" ] || RETRY_ENV+=$(printf '%s=%q ' "$arg" "${!arg}")
  done
  if [ "$#" -gt 0 ]; then
    retry_args=$(printf ' %q' "$@")
  fi
  # Two ways to a newer Python: Homebrew's, and uv's, which needs no admin rights (actionstate#4065).
  local brew_path="PATH=\"\$(brew --prefix python@3.12)/libexec/bin:\$PATH\""
  local uv="\"\$HOME/.local/bin/uv\""
  local uv_get="curl -LsSf https://astral.sh/uv/install.sh | UV_INSTALL_DIR=\"\$HOME/.local/bin\" sh && $uv python install 3.12 && py=\"\$($uv python find --managed-python 3.12)\" && "
  local uv_path="PATH=\"\$(dirname \"\$py\"):\$PATH\""
  local rest
  if [ -n "$SCRIPT_SOURCE" ] && [ -f "$SCRIPT_SOURCE" ] && [ -r "$SCRIPT_SOURCE" ]; then
    rest="${RETRY_ENV}/bin/bash $(printf '%q' "$0")${retry_args}"
    RETRY="$brew_path $rest"
    UV_RETRY="$uv_get$uv_path $rest"
  else
    local get="f=\$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o \"\$f\" && "
    rest="${RETRY_ENV}/bin/bash \"\$f\"${retry_args}"
    RETRY="$get$brew_path $rest"
    UV_RETRY="$uv_get$get$uv_path $rest"
  fi
  for arg in ${1+"$@"}; do
    case "$arg" in
      --main) MAIN_MODE=1 ;;
      --update) UPDATE_ONLY=1 ;;  # with --main: resolve, build and record, nothing else
      --continue) CONTINUED=1 ;;  # set by this script when it hands over to the checkout's copy
      -h|--help) say "Sets up the outcome report quickstart (examples/quickstart/RUNBOOK.md, \"1. Set up, once\"). Run it again at any time: it skips what is done."
                 say "  QUICKSTART_DIR=<folder>  hold the checkout there instead of ~/outcome-report"
                 say "  QUICKSTART_REF=<ref>     set up that commit or branch of actionstate instead of main"
                 say "  --main                   Action State's own runs: build capsulectl from capsule-evidence main and its book and actionstate plugins (with the viewer's page, from report/viewer) from actionstate main (needs Go, Node and npm)"
                 say "  QUICKSTART_SETUP_MAIN=1  the same as --main"
                 say "  --update                 with --main: only resolve main again, rebuild and record the commits"; return 0 ;;
      *) stop "unknown option $arg (the options are --main and --update; see --help)." ;;
    esac
  done
  [ "$UPDATE_ONLY" = 0 ] || [ "$MAIN_MODE" = 1 ] || stop "--update is for --main only: a release set-up has nothing to follow."
  prerequisites
  if [ "$CONTINUED" = 0 ]; then
    checkout_step
    # The checkout's own copy of this script does the rest, as of the commit just checked out.
    # --main is passed as an option even when the variable asked for it: a checkout whose copy does not know the mode
    # then stops, instead of installing a release
    [ "$MAIN_MODE" = 0 ] || set -- --main ${1+"$@"}
    exec /bin/bash "$SKILLS/examples/quickstart/setup.sh" --continue ${1+"$@"}
  fi
  rm -f "$DIR/resolved.txt"  # it says what is installed, so it goes before anything changes that
  if [ "$MAIN_MODE" = 1 ]; then
    main_step
    record_resolved
    if [ "$UPDATE_ONLY" = 1 ]; then say "Done: capsulectl is rebuilt from the main commits above."; return 0; fi
  else
    capsulectl_step
  fi
  venv_step
  say ""
  say "Set-up is done at actionstate $(git -C "$SKILLS" rev-parse --short=7 HEAD), $("$HOME/.local/bin/capsulectl" --version)."
  say "Next, in this terminal and in every new one you use for the runbook, type these two lines:"
  say ""
  # activate first (it resets PATH when a venv was already active), then put the venv ahead of ~/.local/bin
  # under HOME it reads as the runbook's step 2 shows it (~/...); elsewhere the full path, quoted for the shell
  case $SKILLS in
    "$HOME"/*) say "  cd ~/$(printf '%q' "${SKILLS#"$HOME"/}") && . .venv/bin/activate" ;;
    *) say "  cd $(printf '%q' "$SKILLS") && . .venv/bin/activate" ;;
  esac
  say "  export PATH=\"\$VIRTUAL_ENV/bin:\$HOME/.local/bin:\$PATH\""
}

main ${1+"$@"}
exit
