#!/usr/bin/env bash
# scripts/run-tmp.py's ramdisk command (actionstate#4365), run by test.sh. Off macOS only the fallback runs.
set -euo pipefail

root=$(cd "$(dirname "$0")/../../.." && pwd)
runtmp=$root/scripts/run-tmp.py
work=$(mktemp -d)
# A short base of its own, so this test never touches the disks of a real run.
base=$(mktemp -d /tmp/eb-rdt.XXXXXX)
killed=""
cleanup() {
  [[ -z "$killed" ]] || kill -9 "$killed" 2>/dev/null || true
  python3 "$runtmp" sweep "$base" >/dev/null 2>&1 || true
  rm -rf "$work" "$base"
}
trap cleanup EXIT
export CAPSULE_TEST_RAMDISK_ROOT=$base
unset CAPSULE_TEST_RAMDISK

fail() {
  printf 'test-ramdisk: %s\n' "$1" >&2
  exit 1
}
ramdisk() { python3 "$runtmp" ramdisk -- "$@"; }
disks() { mount | grep -c " on /private$base/r\." || true; }
# shellcheck disable=SC2016 # expands in the command under test
show='printf "%s" "${EB_TEST_TMPDIR:-none}"'

out=$(CAPSULE_TEST_RAMDISK=0 ramdisk bash -c "$show")
[[ "$out" == "test files stay on disk: "*$'\n'none ]] || fail "switched off, the command got: $out"
st=0
CAPSULE_TEST_RAMDISK=0 ramdisk bash -c 'exit 7' >/dev/null || st=$?
((st == 7)) || fail "the command's status 7 came back as $st"

if [[ "$(uname -s)" != Darwin ]]; then
  printf 'test-ramdisk: fallback ok (the disk cases are macOS only)\n'
  exit 0
fi

out=$(ramdisk bash -c 'touch "$EB_TEST_TMPDIR/a" && mount | grep -c " on $EB_TEST_TMPDIR (hfs"')
[[ "$out" == 1 ]] || fail "no file system of its own: $out"
[[ "$(disks)" == 0 && -z "$(ls -A "$base")" ]] || fail "a finished run left its disk"

st=0
ramdisk bash -c 'exit 7' || st=$?
((st == 7)) || fail "with a disk, the command's status 7 came back as $st"

# A second run sweeps while the first holds its disk, and leaves it.
out=$(ramdisk bash -c 'first=$EB_TEST_TMPDIR; touch "$first/mine"
  second=$(python3 "$1" ramdisk -- bash -c "printf %s \"\$EB_TEST_TMPDIR\"")
  [[ "$second" != "$first" && -f "$first/mine" ]] && echo kept' _ "$runtmp")
[[ "$out" == kept ]] || fail "a concurrent run did not keep the first disk: $out"
[[ "$(disks)" == 0 ]] || fail "concurrent runs left a disk"

# An interrupt: the command gets the signal and the disk is ejected.
python3 "$runtmp" ramdisk -- bash -c 'touch "$1"; exec sleep 60' _ "$work/up" &
killed=$!
for _ in $(seq 300); do [[ -f "$work/up" ]] && break; sleep 0.1; done
kill -TERM "$killed"
st=0
wait "$killed" || st=$?
killed=""
((st == 143)) || fail "an interrupted run returned $st"
[[ "$(disks)" == 0 ]] || fail "an interrupted run left its disk"

# Killed outright: the disk stays while a child holds its lease, and the next run takes it back after.
rm -f "$work/up"
python3 "$runtmp" ramdisk -- bash -c 'echo $$ >"$1"; exec sleep 60' _ "$work/up" &
killed=$!
for _ in $(seq 300); do [[ -s "$work/up" ]] && break; sleep 0.1; done
child=$(cat "$work/up")
kill -9 "$killed"
wait "$killed" 2>/dev/null || true
killed=$child
python3 "$runtmp" sweep "$base" >/dev/null
[[ "$(disks)" == 1 ]] || fail "a disk whose child still runs was ejected"
kill -9 "$child"
killed=""
for _ in $(seq 100); do kill -0 "$child" 2>/dev/null || break; sleep 0.1; done
ramdisk true
[[ "$(disks)" == 0 && -z "$(ls -A "$base")" ]] || fail "the next run did not take back a killed run's disk"
printf 'test-ramdisk: ok\n'
