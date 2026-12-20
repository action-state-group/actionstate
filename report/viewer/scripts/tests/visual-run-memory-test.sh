#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests ci/visual/run.sh's memory floor (capsule-viewer#951) with a fake
# `docker` on PATH, on a copy of run.sh in a throwaway checkout layout (run.sh
# clears ts/test/visual/out of the checkout it sits in): a VM one byte under
# 3.5 GiB is refused and never reaches `docker run`; one at 3.5 GiB, and a
# 4 GiB Colima VM, reach it; a failing `docker info` fails with its own error
# shown and never reaches `docker run`, and so does an answer that is no number.
set -euo pipefail
src="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)/ci/visual"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/repo/ci/visual" "$work/repo/ts/test/visual/out" "$work/bin"
cp "$src/run.sh" "$src/env" "$work/repo/ci/visual/"
# The fake docker logs each subcommand and answers `info` with FAKE_MEM and a context name, or
# fails it when FAKE_MEM is "fail".
cat > "$work/bin/docker" <<'SH'
#!/usr/bin/env bash
echo "$1" >> "$FAKE_LOG"
case "$1" in
  info)
    if [ "$FAKE_MEM" = fail ]; then echo "Cannot connect to the Docker daemon (fake)" >&2; exit 1; fi
    echo "$FAKE_MEM fake-context" ;;
  run) exit 0 ;;
esac
SH
chmod +x "$work/bin/docker"

fails=0
# case <name> <FAKE_MEM> <want exit 0|1> <want a docker run 0|1> [stderr substring]
check() {
  local name=$1 mem=$2 want_rc=$3 want_run=$4 want_err=${5:-}
  local log="$work/$name.log" err="$work/$name.err" rc=0
  : > "$log"
  PATH="$work/bin:$PATH" FAKE_MEM="$mem" FAKE_LOG="$log" \
    "$work/repo/ci/visual/run.sh" 2> "$err" || rc=$?
  local ran=0
  grep -qx run "$log" && ran=1
  local ok=1
  [ "$rc" -eq 0 ] && [ "$want_rc" -ne 0 ] && ok=0
  [ "$rc" -ne 0 ] && [ "$want_rc" -eq 0 ] && ok=0
  [ "$ran" -ne "$want_run" ] && ok=0
  if [ -n "$want_err" ] && ! grep -qF "$want_err" "$err"; then ok=0; fi
  if [ "$ok" = 1 ]; then
    echo "ok    $name"
  else
    echo "FAIL  $name: exit $rc (want $want_rc), docker run called $ran (want $want_run)"
    sed 's/^/      /' "$err"
    fails=$((fails + 1))
  fi
}

check two-gib 2054766592 1 0 "context 'fake-context' has 2054766592 bytes"
check just-under 3758096383 1 0 "colima start <profile> --memory 4"
check at-floor 3758096384 0 1
check colima-4g 4095569920 0 1
check info-fails fail 1 0 "Cannot connect to the Docker daemon (fake)"
check not-a-number "" 1 0 "gave no memory size"

if [ "$fails" -ne 0 ]; then
  echo "visual-run-memory-test: $fails case(s) failed" >&2
  exit 1
fi
echo "visual-run-memory-test: all cases passed"
