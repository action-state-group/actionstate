#!/bin/bash
# SPDX-License-Identifier: Apache-2.0
# The multi-role testbed in one step (evidencebook-skills#382): set-up (setup.sh, which skips what is already done),
# then every role on its own screen (testbed.py up). Arguments go to testbed.py up, such as --witness local.
#
#   ~/ard-demo/evidencebook-skills/examples/ard/testbed.sh [--main] [--witness public|local|off]
#
# --main, first, is setup.sh's: our own runs build evidencebook (with its engine) and capsule-viewer (and capsulectl from capsule-evidence) from their
# main (evidencebook-skills#513, #525), resolved again on every run; ARD_SETUP_MAIN=1 does the same. Without it the set-up
# installs the newest published release set.
#
# All of it is one function, run on the last line: bash reads the whole file first, so the set-up moving this checkout
# to its pinned commit cannot change the code that is running. The same fact is the catch: after the set-up moved the
# checkout, the running text is the OLD file. So the set-up's end hands over to the checkout's own copy once
# (ARD_TESTBED_SET_UP_DONE=1 makes that copy skip the set-up), and whatever this file does after the set-up is the
# updated file's (evidencebook-skills#542). A run started by a file from before that hand-over existed is covered by the
# marker setup.sh leaves for testbed.py instead.
set -euo pipefail

# The R1 failure object (capsule-cli-result/v1) for what stops here before setup.sh or testbed.py can print their own
# (#1799): python/evidencebook/failure.py's "not_set_up"; a test compares them.
not_set_up() {
  printf '%s\n' '{"available_actions": [], "error_class": "not_set_up", "reason": "Record keeping is not set up on this device yet.", "requirement": "not_set_up", "retryable": true, "spec_version": "capsule-cli-result/v1"}'
}

main() {
  # a relative ARD_DEMO_DIR is made absolute before anything changes folder, for the set-up and every command after it
  case "${ARD_DEMO_DIR:-}" in "" | /*) ;; *) export ARD_DEMO_DIR="$PWD/$ARD_DEMO_DIR" ;; esac
  local demo="${ARD_DEMO_DIR:-$HOME/ard-demo}"
  local skills="$demo/evidencebook-skills"
  local args=("$@")
  if [ "${ARD_TESTBED_SET_UP_DONE:-}" = 1 ]; then
    unset ARD_TESTBED_SET_UP_DONE  # the hand-over below is once, and nothing started later inherits it
    if [ "${1:-}" = --main ]; then shift; fi
  else
    # the set-up leaves the witness to testbed.py up, which measures it and offers the local one when it is slow
    local setup_args=()
    if [ "${1:-}" = --main ]; then setup_args=(--main); shift; fi
    # a setup.sh that ran ended with its own object; one that is not there could not
    ARD_SETUP_WITNESS=testbed /bin/bash "$skills/examples/ard/setup.sh" ${setup_args[@]+"${setup_args[@]}"} \
      || { local code=$?; [ -f "$skills/examples/ard/setup.sh" ] || not_set_up; exit "$code"; }
    ARD_TESTBED_SET_UP_DONE=1 exec /bin/bash "$skills/examples/ard/testbed.sh" ${args[@]+"${args[@]}"}
  fi
  # The paths every demo command needs (RUNBOOK.md, "In every terminal"): the set-up just put them there.
  export ARD_EVIDENCEBOOK="$demo/evidencebook" \
    CAPSULECTL_DEAL="$HOME/.local/lib/capsulectl/plugins/capsulectl-deal" \
    CAPSULE_ENGINE="$demo/bin/capsule-engine" \
    CAPSULECTL_ACTIONSTATE="$demo/bin/capsulectl-actionstate"
  cd "$skills" || { not_set_up; exit 1; }
  [ -x "$skills/.venv/bin/python" ] || not_set_up  # the exec below still says what is wrong and exits 126 or 127
  exec "$skills/.venv/bin/python" "$skills/examples/ard/testbed.py" up "$@"
}

main "$@"
