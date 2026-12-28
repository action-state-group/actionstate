# SPDX-License-Identifier: Apache-2.0
"""watch-run.sh: a run just dispatched can answer 404 for a moment; that is waited out, nothing else is."""

from __future__ import annotations

import os
import subprocess
from pathlib import Path

SCRIPT = Path(__file__).parent / "scripts" / "watch-run.sh"

# A stand-in gh: `api` fails FAILS times with ERR, then answers (with --jq, the run's "attempt status conclusion", from
# STATES in turn, comma-separated, the last one again); `run watch` exits with WATCH_RC's codes in turn, the last one again.
GH = """#!/usr/bin/env bash
echo "$*" >>"$LOG"
nth() { local -a all; read -ra all <<<"$1"; local i=$(($2 - 1)); ((i < ${#all[@]})) || i=$((${#all[@]} - 1)); echo "${all[i]}"; }
if [[ "$1" == api && "$*" == *--jq* ]]; then
  IFS=, read -ra all <<<"$STATES"; i=$(($(grep -c -- '--jq' "$LOG") - 1)); ((i < ${#all[@]})) || i=$((${#all[@]} - 1))
  echo "${all[i]}"; exit 0
fi
if [[ "$1" == api ]]; then
  n=$(grep -c '^api ' "$LOG")
  if (( n <= FAILS )); then echo "gh: $ERR" >&2; exit 1; fi
  echo '{}'; exit 0
fi
exit "$(nth "$WATCH_RC" "$(grep -c '^run watch ' "$LOG")")"
"""


def watch(tmp_path, fails=0, err="Not Found (HTTP 404)", watch_rc=0, tries=5, states="1 completed failure", reruns=3):
    gh = tmp_path / "gh"
    gh.write_text(GH)
    gh.chmod(0o755)
    log = tmp_path / "log"
    env = {**os.environ, "PATH": f"{tmp_path}{os.pathsep}{os.environ['PATH']}", "LOG": str(log), "FAILS": str(fails),
           "ERR": err, "WATCH_RC": str(watch_rc), "GITHUB_REPOSITORY": "o/r", "WATCH_RUN_TRIES": str(tries),
           "WATCH_RUN_PAUSE": "0", "STATES": states, "WATCH_RUN_RERUN_TRIES": str(reruns), "WATCH_RUN_RERUN_PAUSE": "0"}
    proc = subprocess.run(["bash", str(SCRIPT), "42"], env=env, capture_output=True, text=True, timeout=60,
                          stdin=subprocess.DEVNULL)
    return proc, log.read_text().splitlines()


def test_a_404_on_a_new_run_is_waited_out_and_the_run_is_watched(tmp_path):
    proc, calls = watch(tmp_path, fails=3)
    assert proc.returncode == 0, proc.stderr
    assert calls == ["api repos/o/r/actions/runs/42"] * 4 + ["run watch 42 --interval 30 --exit-status"]


WATCH = "run watch 42 --interval 30 --exit-status"
STATE = 'api repos/o/r/actions/runs/42 --jq "\\(.run_attempt) \\(.status) \\(.conclusion)"'


def test_the_watched_runs_failure_is_the_result_when_nobody_reruns_it(tmp_path):
    proc, calls = watch(tmp_path, watch_rc=1)
    assert proc.returncode == 1
    assert calls[1:] == [WATCH] + [STATE] * 3
    # the whole run is named: --failed keeps the passed check job's "publish" answer, and would upload twice
    assert "(gh run rerun 42)" in proc.stderr and "--failed" not in proc.stderr


def test_a_rerun_of_a_failed_run_is_followed_to_its_success(tmp_path):
    proc, calls = watch(tmp_path, watch_rc="1 0", states="1 completed cancelled,2 queued ")
    assert proc.returncode == 0, proc.stderr
    assert calls[1:] == [WATCH, STATE, STATE, WATCH]


def test_a_rerun_that_fails_too_is_waited_on_again_and_then_fails(tmp_path):
    proc, calls = watch(tmp_path, watch_rc=1, states="2 completed failure")
    assert proc.returncode == 1
    assert calls[1:] == [WATCH] + [STATE] * 3


def test_a_watch_that_broke_off_is_watched_again(tmp_path):
    proc, calls = watch(tmp_path, watch_rc="1 0", states="1 in_progress ")
    assert proc.returncode == 0, proc.stderr
    assert calls[1:] == [WATCH, STATE, WATCH]


def test_a_watch_that_broke_off_on_a_run_that_then_passed_passes(tmp_path):
    proc, _ = watch(tmp_path, watch_rc=1, states="1 completed success")
    assert proc.returncode == 0, proc.stderr


def test_a_404_that_lasts_stops_without_watching(tmp_path):
    proc, calls = watch(tmp_path, fails=99, tries=3)
    assert proc.returncode == 1 and "HTTP 404" in proc.stderr
    assert len(calls) == 3


def test_another_error_is_not_retried(tmp_path):
    proc, calls = watch(tmp_path, fails=99, err="Resource not accessible (HTTP 403)")
    assert proc.returncode == 1 and "HTTP 403" in proc.stderr
    assert len(calls) == 1
