#!/usr/bin/env bash
# The fresh-env suites (fresh_env.sh, fresh_env_report.sh, fresh_env_outcomes.sh, fresh_env_deals.sh, fresh_env_obligations.sh, quickstart_guide.sh) remove their own `mktemp -d` work folder
# on every exit path (evidencebook-skills#594, #598). Each case runs in its own TMPDIR and lists it before and after:
#   failure      the run stops early (unreachable SKILLS_REPO, failing capsulectl) -> nothing left, the exit status kept
#   interrupt    SIGINT, then separately SIGTERM and SIGHUP, to the run's process group while it blocks -> 130 / 143 / 129, nothing left
#   KEEP_WORK=1  the folder stays (and is the only thing in TMPDIR); a log named by LOG_FILE survives a normal removal
#   success      the cleanup block each script carries, extracted and run to a normal exit, an exit 42 and over a read-only
#                tree (the Go module cache); a run that really succeeds needs the network and the published releases, so
#                the block is what this case checks, and the six copies must stay identical
# macOS's `mktemp -d` ignores TMPDIR, so the scripts name a template under it (fresh-env.XXXXXX); that is what lets this test isolate them.
# Usage: tests/test_fresh_env_cleanup.sh   (no network, no model; needs bash, git and python3)
set -uo pipefail
unset KEEP_WORK  # an outer KEEP_WORK=1 must not turn the default cases into keep cases

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
scripts=(fresh_env fresh_env_report fresh_env_outcomes fresh_env_deals fresh_env_obligations quickstart_guide)
base=$(mktemp -d)
trap 'chmod -R u+w "$base" 2>/dev/null; rm -rf "$base"' EXIT
fails=0
fail() { printf 'FAIL: %s\n' "$*"; fails=$((fails + 1)); }
ok() { printf 'ok: %s\n' "$*"; }

# a stub that says it is running, then blocks; the run's process group is signalled while it sleeps
mkdir -p "$base/stubs"
printf '#!/bin/sh\ntouch "$READY"\nexec sleep 60\n' >"$base/stubs/blocker"
chmod +x "$base/stubs/blocker"
ln -s blocker "$base/stubs/git"

# run_case NAME SCRIPT MODE [ENV...]: MODE is fail, int, term or keep; prints the status, leaves TMPDIR in $base/NAME
run_case() {
  local name=$1 script=$2 mode=$3
  shift 3
  mkdir -p "$base/$name/tmp"
  python3 -I - "$base/$name" "$repo/tests/$script.sh" "$mode" "$@" <<'PY'
import os, signal, subprocess, sys, time
case, script, mode, *extra = sys.argv[1:]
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
    os.killpg(p.pid, {"int": signal.SIGINT, "term": signal.SIGTERM, "hup": signal.SIGHUP}[mode])
try:
    rc = p.wait(timeout=60)
except subprocess.TimeoutExpired:
    os.killpg(p.pid, signal.SIGKILL)
    rc = "timeout"
time.sleep(0.3)
try:
    os.killpg(p.pid, 0)
    left = "process-left"
    os.killpg(p.pid, signal.SIGKILL)
except ProcessLookupError:
    left = "clean"
print(rc, left)
PY
}

for s in "${scripts[@]}"; do
  # the early stop each script has before any network: git clone of a missing path, or the capsulectl probe (report, deals, obligations, quickstart_guide)
  if [[ $s == fresh_env_report || $s == fresh_env_deals || $s == fresh_env_obligations || $s == quickstart_guide ]]; then
    stop=(CAPSULECTL=/usr/bin/false)
    block=(CAPSULECTL="$base/stubs/blocker")
  else
    stop=(SKILLS_REPO=/nonexistent/skills)
    block=(SKILLS_REPO=/nonexistent/skills)
  fi

  out=$(run_case "$s-fail" "$s" fail "${stop[@]}")
  rc=${out%% *}
  if [[ $rc != 0 && $rc != timeout && $out == *clean && -z "$(ls -A "$base/$s-fail/tmp")" ]]; then ok "$s: a failed run (exit $rc) leaves TMPDIR empty"
  else fail "$s: failed run: '$out', TMPDIR: $(ls -A "$base/$s-fail/tmp" | tr '\n' ' ')"; fi

  out=$(run_case "$s-keep" "$s" fail "${stop[@]}" KEEP_WORK=1)
  n=$(ls -A "$base/$s-keep/tmp" | wc -l | tr -d ' ')
  kept=$(ls -A "$base/$s-keep/tmp" | head -1)
  if [[ $n == 1 ]] && grep -qF "KEEP_WORK=1: kept $base/$s-keep/tmp/$kept" "$base/$s-keep/err"; then ok "$s: KEEP_WORK=1 keeps the folder and prints its path"
  else fail "$s: KEEP_WORK=1 left $n entries or printed no path: $(cat "$base/$s-keep/err")"; fi

  # keep also on a signal
  mkdir -p "$base/$s-keepint/tmp"
  out=$(PATH="$base/stubs:$PATH" run_case "$s-keepint" "$s" int "${block[@]}" KEEP_WORK=1)
  if [[ $out == "130 clean" && $(ls -A "$base/$s-keepint/tmp" | wc -l | tr -d ' ') == 1 ]] && grep -q "KEEP_WORK=1: kept" "$base/$s-keepint/err"; then ok "$s: KEEP_WORK=1 keeps the folder on SIGINT"
  else fail "$s: keep on SIGINT: '$out'"; fi

  # the log file is the script's first argument, run directly (the python harness passes none)
  mkdir -p "$base/$s-ext/tmp"
  (cd "$repo" && TMPDIR="$base/$s-ext/tmp" GH_TOKEN=x env "${stop[@]}" bash "tests/$s.sh" "$base/$s-ext/kept.log" >/dev/null 2>&1 </dev/null)
  if [[ -s "$base/$s-ext/kept.log" && -z "$(ls -A "$base/$s-ext/tmp")" ]]; then ok "$s: the log named on the command line survives, the folder is gone"
  else fail "$s: external log missing or folder left"; fi

  for sig in int term hup; do
    want=130
    [[ $sig == term ]] && want=143
    [[ $sig == hup ]] && want=129
    mkdir -p "$base/$s-$sig/tmp"
    out=$(PATH="$base/stubs:$PATH" run_case "$s-$sig" "$s" "$sig" "${block[@]}")
    if [[ $out == "$want clean" && -z "$(ls -A "$base/$s-$sig/tmp")" ]]; then ok "$s: SIG${sig^^} exits $want and leaves TMPDIR empty, no process left"
    else fail "$s: $sig: '$out', TMPDIR: $(ls -A "$base/$s-$sig/tmp" | tr '\n' ' ')"; fi
  done

  # the cleanup block, extracted
  sed -n '/^# BEGIN work-dir cleanup/,/^# END work-dir cleanup/p' "$repo/tests/$s.sh" >"$base/$s.block"
  if [[ $(wc -l <"$base/$s.block") -lt 10 ]]; then fail "$s: no cleanup block between its BEGIN and END markers"; continue; fi
  if ! grep -q "^trap cleanup_work EXIT" "$base/$s.block" || ! grep -q "^trap 'exit 130' INT" "$base/$s.block" || ! grep -q "^trap 'exit 143' TERM" "$base/$s.block" || ! grep -q "^trap 'exit 129' HUP" "$base/$s.block"; then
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
done

same=1
for s in "${scripts[@]}"; do cmp -s "$base/fresh_env.block" "$base/$s.block" || same=0; done
if [[ $same == 1 ]]; then ok "the ${#scripts[@]} cleanup blocks are identical"; else fail "the cleanup blocks differ between the scripts"; fi

if [[ $fails -ne 0 ]]; then printf '\n%d check(s) failed\n' "$fails"; exit 1; fi
printf '\nall checks passed\n'
