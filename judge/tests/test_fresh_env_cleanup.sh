#!/usr/bin/env bash
# The fresh-env suites (fresh_env.sh, fresh_env_report.sh, fresh_env_deals.sh, fresh_env_obligations.sh, fresh_env_outcomes.sh, quickstart_guide.sh) remove their own `mktemp -d` work folder
# on every exit path (evidencebook-skills#594, #598). Each case runs in its own TMPDIR and lists it before and after:
#   failure      the run stops early (a failing capsulectl) -> nothing left, the exit status kept
#   interrupt    SIGINT, then separately SIGTERM and SIGHUP, to the run's process group while it blocks -> 130 / 143 / 129, nothing left
#   late signal  SIGINT while the cleanup after a failed run is inside `rm` -> it finishes, the status kept (#1022)
#   KEEP_WORK=1  the folder stays (and is the only thing in TMPDIR); a log named by LOG_FILE survives a normal removal
#   success      the cleanup block each script carries, extracted and run to a normal exit, an exit 42 and over a read-only
#                tree (the Go module cache); a run that really succeeds needs the network and the published releases, so
#                the block is what this case checks, and the copies must stay identical
# macOS's `mktemp -d` ignores TMPDIR, so the scripts name a template under it (fresh-env.XXXXXX); that is what lets this test isolate them.
# Usage: judge/tests/test_fresh_env_cleanup.sh   (no network, no model; needs bash, git and python3)
set -uo pipefail
unset KEEP_WORK  # an outer KEEP_WORK=1 must not turn the default cases into keep cases

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
scripts=(fresh_env fresh_env_report fresh_env_deals fresh_env_obligations fresh_env_outcomes quickstart_guide)
base=$(mktemp -d)
trap 'chmod -R u+w "$base" 2>/dev/null; rm -rf "$base"' EXIT
fails=0
fail() { printf 'FAIL: %s\n' "$*"; fails=$((fails + 1)); }
ok() { printf 'ok: %s\n' "$*"; }

# a stub that says it is running, then blocks; the run's process group is signalled while it sleeps.
# Create READY with a shell builtin rather than external `touch` so /bin/sh cannot swallow SIGINT
# under Wait-and-Cooperative-Exit if SIGINT arrives just as `touch` exits 0 before `exec sleep 60`.
mkdir -p "$base/stubs"
printf '#!/bin/sh\n: >"$READY"\nexec sleep 60\n' >"$base/stubs/blocker"
chmod +x "$base/stubs/blocker"
ln -s blocker "$base/stubs/git"
# an `rm` that says it is running, then waits (at most 30s) until the signal has been sent, so it lands inside the cleanup
mkdir -p "$base/slow"
printf '#!/bin/sh\ntouch "$READY"\ni=0\nwhile [ ! -e "$READY.sent" ] && [ $i -lt 300 ]; do sleep 0.1; i=$((i + 1)); done\n[ -e "$READY.sent" ] || exit 1\nexec %s "$@"\n' "$(command -v rm)" >"$base/slow/rm"
chmod +x "$base/slow/rm"

# a tee that flushes late: it forwards its input, then at end of input waits a second and writes one more line to the log
# (the last argument), so a log read before the script waits for it lacks that line (#2148)
mkdir -p "$base/slowtee"
printf '#!/bin/sh\nfor last; do :; done\n%s "$@"\nsleep 1\necho tee-done >>"$last"\n' "$(command -v tee)" >"$base/slowtee/tee"
chmod +x "$base/slowtee/tee"

# after a run, report what is left of its process group. macOS can answer the signal-0 probe of our own group with EPERM
# rather than ESRCH (evidencebook-skills#983), so only the probe accepts it; a refused SIGKILL still fails the case.
cat >"$base/leftover.py" <<'PY'
import os, signal


def leftover(pgid, killpg=os.killpg):
    try:
        killpg(pgid, 0)
    except (ProcessLookupError, PermissionError):
        return "clean"
    try:
        killpg(pgid, signal.SIGKILL)
    except ProcessLookupError:
        pass  # gone since the probe, which did find it
    return "process-left"
PY

# run_case NAME SCRIPT MODE [ENV...]: MODE is fail, int, term or keep; prints the status, leaves TMPDIR in $base/NAME
run_case() {
  local name=$1 script=$2 mode=$3
  shift 3
  mkdir -p "$base/$name/tmp"
  python3 -I - "$base/$name" "$repo/judge/tests/$script.sh" "$mode" "$@" <<'PY'
import os, signal, subprocess, sys, time
case, script, mode, *extra = sys.argv[1:]
sys.path.insert(0, os.path.dirname(case))
from leftover import leftover
env = dict(os.environ, TMPDIR=case + "/tmp", GH_TOKEN="x", READY=case + "/ready")
for kv in extra:
    k, v = kv.split("=", 1)
    env[k] = v
p = subprocess.Popen(["bash", script], env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                     stderr=open(case + "/err", "w"), start_new_session=True)
if mode in ("int", "term", "hup"):
    for _ in range(300):
        if os.path.exists(case + "/ready"):
            break
        time.sleep(0.1)
    else:
        os.killpg(p.pid, signal.SIGKILL)
        print("never-ready")
        sys.exit(0)
    sig = {"int": signal.SIGINT, "term": signal.SIGTERM, "hup": signal.SIGHUP}[mode]
    # The shell first, then the group: killpg signals one process at a time, and under load the child could die of it
    # before the shell had its own copy, so the shell went on to `fail` and exited 1 (evidencebook-skills#1022).
    os.kill(p.pid, sig)
    os.killpg(p.pid, sig)
    open(case + "/ready.sent", "w").close()
try:
    rc = p.wait(timeout=60)
except subprocess.TimeoutExpired:
    os.killpg(p.pid, signal.SIGKILL)
    rc = "timeout"
time.sleep(0.3)
print(rc, leftover(p.pid))
PY
}

# the leftover probe against a fake killpg: each row is what the probe and the kill raise, and the expected answer
if python3 -I - "$base" <<'PY'
import signal, sys
sys.path.insert(0, sys.argv[1])
from leftover import leftover

gone, eperm = ProcessLookupError, PermissionError
for probe, kill, want, signals in (
    (gone, None, "clean", [0]),
    (eperm, None, "clean", [0]),
    (None, None, "process-left", [0, signal.SIGKILL]),
    (None, gone, "process-left", [0, signal.SIGKILL]),
    (None, eperm, eperm, [0, signal.SIGKILL]),
):
    sent = []

    def killpg(pgid, sig):
        sent.append(sig)
        error = probe if sig == 0 else kill
        if error:
            raise error

    try:
        got = leftover(1, killpg)
    except OSError as e:
        got = type(e)
    if (got, sent) != (want, signals):
        sys.exit(f"probe {probe}, kill {kill}: got {got} after {sent}")
PY
then ok "leftover probe: EPERM is accepted from the probe only, live members are reported and killed"
else fail "leftover probe"; fi

for s in "${scripts[@]}"; do
  # the early stop each script has before any network: the capsulectl probe
  stop=(CAPSULECTL=/usr/bin/false)
  block=(CAPSULECTL="$base/stubs/blocker")

  out=$(run_case "$s-fail" "$s" fail "${stop[@]}")
  rc=${out%% *}
  if [[ $rc != 0 && $rc != timeout && $out == *clean && -z "$(ls -A "$base/$s-fail/tmp")" ]]; then ok "$s: a failed run (exit $rc) leaves TMPDIR empty"
  else fail "$s: failed run: '$out', TMPDIR: $(ls -A "$base/$s-fail/tmp" | tr '\n' ' ')"; fi

  out=$(run_case "$s-keep" "$s" fail "${stop[@]}" KEEP_WORK=1)
  n=$(ls -A "$base/$s-keep/tmp" | wc -l | tr -d ' ')
  kept=$(ls -A "$base/$s-keep/tmp" | head -1)
  rc=${out%% *}
  if [[ $rc != 0 && $rc != timeout && $out == *clean && $n == 1 ]] && grep -qF "KEEP_WORK=1: kept $base/$s-keep/tmp/$kept" "$base/$s-keep/err"; then ok "$s: KEEP_WORK=1 keeps the folder and prints its path"
  else fail "$s: KEEP_WORK=1: '$out', left $n entries or printed no path: $(cat "$base/$s-keep/err")"; fi

  # keep also on a signal
  mkdir -p "$base/$s-keepint/tmp"
  out=$(PATH="$base/stubs:$PATH" run_case "$s-keepint" "$s" int "${block[@]}" KEEP_WORK=1)
  if [[ $out == "130 clean" && $(ls -A "$base/$s-keepint/tmp" | wc -l | tr -d ' ') == 1 ]] && grep -q "KEEP_WORK=1: kept" "$base/$s-keepint/err"; then ok "$s: KEEP_WORK=1 keeps the folder on SIGINT"
  else fail "$s: keep on SIGINT: '$out'"; fi

  # the log file is the script's first argument, run directly (the python harness passes none)
  mkdir -p "$base/$s-ext/tmp"
  (cd "$repo" && TMPDIR="$base/$s-ext/tmp" GH_TOKEN=x env "${stop[@]}" bash "judge/tests/$s.sh" "$base/$s-ext/kept.log" >/dev/null 2>&1 </dev/null)
  if [[ -s "$base/$s-ext/kept.log" && -z "$(ls -A "$base/$s-ext/tmp")" ]]; then ok "$s: the log named on the command line survives, the folder is gone"
  else fail "$s: external log missing or folder left"; fi

  # the same check with a tee that flushes a second late, run the moment the script returns (#2148): the script waits for it
  mkdir -p "$base/$s-slowtee/tmp"
  (cd "$repo" && PATH="$base/slowtee:$PATH" TMPDIR="$base/$s-slowtee/tmp" GH_TOKEN=x env "${stop[@]}" bash "judge/tests/$s.sh" "$base/$s-slowtee/kept.log" >/dev/null 2>&1 </dev/null)
  if grep -qx tee-done "$base/$s-slowtee/kept.log" && [[ -z "$(ls -A "$base/$s-slowtee/tmp")" ]]; then ok "$s: the log is complete when the script returns, even with a late tee"
  else fail "$s: with a late tee the log lacked the late tee's last line or the folder was left"; fi

  for sig in int term hup; do
    want=130
    [[ $sig == term ]] && want=143
    [[ $sig == hup ]] && want=129
    mkdir -p "$base/$s-$sig/tmp"
    out=$(PATH="$base/stubs:$PATH" run_case "$s-$sig" "$s" "$sig" "${block[@]}")
    if [[ $out == "$want clean" && -z "$(ls -A "$base/$s-$sig/tmp")" ]]; then ok "$s: SIG$(printf %s "$sig" | tr a-z A-Z) exits $want and leaves TMPDIR empty, no process left"
    else fail "$s: $sig: '$out', TMPDIR: $(ls -A "$base/$s-$sig/tmp" | tr '\n' ' ')"; fi
  done

  # a group signal that reaches the shell late, while it is already cleaning up after its dead child (#1022): the block's
  # cleanup, held inside `rm`, is signalled; it must finish and keep the status it was exiting with
  mkdir -p "$base/$s-late/tmp"
  out=$(PATH="$base/slow:$PATH" run_case "$s-late" "$s" int "${stop[@]}")
  rc=${out%% *}
  if [[ $rc == 1 && $out == *clean && -z "$(ls -A "$base/$s-late/tmp")" ]]; then ok "$s: a SIGINT during cleanup does not stop it"
  else fail "$s: SIGINT during cleanup: '$out', TMPDIR: $(ls -A "$base/$s-late/tmp" | tr '\n' ' ')"; fi

  # the cleanup block, extracted
  sed -n '/^# BEGIN work-dir cleanup/,/^# END work-dir cleanup/p' "$repo/judge/tests/$s.sh" >"$base/$s.block"
  if [[ $(wc -l <"$base/$s.block") -lt 10 ]]; then fail "$s: no cleanup block between its BEGIN and END markers"; continue; fi
  if ! grep -q "^trap cleanup_work EXIT" "$base/$s.block" || ! grep -q "^trap 'cleanup_work 130' INT" "$base/$s.block" || ! grep -q "^trap 'cleanup_work 143' TERM" "$base/$s.block" || ! grep -q "^trap 'cleanup_work 129' HUP" "$base/$s.block"; then
    fail "$s: the cleanup block lacks an EXIT, INT or TERM trap"
  fi
  harness() { # harness BLOCK EXITCODE [KEEP]: a work folder with a read-only tree, the block, then exit
    TMPDIR="$base/h" KEEP_WORK="${3:-}" bash -c 'set -euo pipefail
      work=$(mktemp -d "$TMPDIR/work.XXXXXX"); 
      mkdir -p "$work/go/pkg/mod/x"; : >"$work/go/pkg/mod/x/f"; chmod a-w "$work/go/pkg/mod/x/f" "$work/go/pkg/mod/x" "$work/go/pkg/mod"
      . "$1"
      exit "$2"' _ "$1" "$2"
    return $?
  }
  mkdir -p "$base/h"
  harness "$base/$s.block" 0; rc=$?
  if [[ $rc == 0 && -z "$(ls -A "$base/h")" ]]; then ok "$s: success path removes a read-only tree, exit 0"; else fail "$s: success path: rc $rc, left: $(ls -A "$base/h")"; fi
  harness "$base/$s.block" 42; rc=$?
  if [[ $rc == 42 && -z "$(ls -A "$base/h")" ]]; then ok "$s: the exit status 42 is kept"; else fail "$s: status: rc $rc"; fi
  harness "$base/$s.block" 0 0; rc=$?
  if [[ $rc == 0 && -z "$(ls -A "$base/h")" ]]; then ok "$s: KEEP_WORK=0 still removes"; else fail "$s: KEEP_WORK=0 kept the folder"; fi
  harness "$base/$s.block" 0 1 2>"$base/h.err"; rc=$?
  if [[ $rc == 0 && "$(cat "$base/h.err")" == "KEEP_WORK=1: kept $base/h/work."* && $(ls -A "$base/h" | wc -l | tr -d ' ') == 1 ]]; then ok "$s: KEEP_WORK=1 keeps it"; chmod -R u+w "$base/h"; rm -rf "$base/h"/*; else fail "$s: KEEP_WORK=1 success path"; fi
  # a tee that never ends (#2148): the wait is bounded, says so on fd 3, and a would-be success becomes exit 1; other statuses are kept
  tee_harness() { # EXITCODE [VAR=VALUE...]
    local code=$1
    shift
    rm -f "$base/h.pid"
    env TMPDIR="$base/h" TEE_WAIT_TENTHS=2 "$@" bash -c 'set -euo pipefail
      work=$(mktemp -d "$TMPDIR/work.XXXXXX")
      /bin/sleep "${TEE_LIFE:-20}" & tee_pid=$!
      echo "$tee_pid" >"$TMPDIR/../h.pid"
      . "$1"
      exit "$2"' _ "$base/$s.block" "$code" 2>"$base/h.err"
    local r=$?
    kill "$(cat "$base/h.pid")" 2>/dev/null
    return $r
  }
  tee_harness 0; rc=$?
  if [[ $rc == 1 && -z "$(ls -A "$base/h")" ]] && grep -q "the log is incomplete, tee still running" "$base/h.err"; then ok "$s: a tee that never ends is reported and exit 0 becomes 1"
  else fail "$s: stuck tee, exit 0: rc $rc, err: $(cat "$base/h.err")"; fi
  tee_harness 42; rc=$?
  if [[ $rc == 42 && -z "$(ls -A "$base/h")" ]]; then ok "$s: a stuck tee keeps a nonzero status (42)"; else fail "$s: stuck tee, exit 42: rc $rc"; fi
  tee_harness 0 TEE_WAIT_TENTHS=08 TEE_LIFE=0.4; rc=$?
  if [[ $rc == 0 && -z "$(ls -A "$base/h")" ]]; then ok "$s: TEE_WAIT_TENTHS=08 is read as decimal (a tee that ends within 0.8 s is waited for)"; else fail "$s: TEE_WAIT_TENTHS=08: rc $rc, err: $(cat "$base/h.err")"; fi
  tee_harness 42 TEE_WAIT_TENTHS=bad; rc=$?
  if [[ $rc == 42 && -z "$(ls -A "$base/h")" ]]; then ok "$s: a bad TEE_WAIT_TENTHS does not abort the cleanup"; else fail "$s: bad TEE_WAIT_TENTHS: rc $rc, left: $(ls -A "$base/h")"; fi
  mkdir -p "$base/nosleep"
  printf '#!/bin/sh\necho called >>"%s"\nexit 1\n' "$base/nosleep/called" >"$base/nosleep/sleep"
  chmod +x "$base/nosleep/sleep"
  rm -f "$base/nosleep/called"
  tee_harness 42 PATH="$base/nosleep:$PATH"; rc=$?
  if [[ $rc == 42 && -z "$(ls -A "$base/h")" && -s "$base/nosleep/called" ]]; then ok "$s: a failing sleep does not abort the cleanup"; else fail "$s: failing sleep: rc $rc, left: $(ls -A "$base/h")"; fi
done

same=1
for s in "${scripts[@]}"; do cmp -s "$base/${scripts[0]}.block" "$base/$s.block" || same=0; done
if [[ $same == 1 ]]; then ok "the ${#scripts[@]} cleanup blocks are identical"; else fail "the cleanup blocks differ between the scripts"; fi

if [[ $fails -ne 0 ]]; then printf '\n%d check(s) failed\n' "$fails"; exit 1; fi
printf '\nall checks passed\n'
