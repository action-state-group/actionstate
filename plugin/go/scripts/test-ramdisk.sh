#!/usr/bin/env bash
# scripts/run-tmp.py's ramdisk command (actionstate#4365), run by test.sh. Off macOS only the fallback runs.
# The single-quoted scripts expand in the command under test.
# shellcheck disable=SC2016
set -euo pipefail

root=$(cd "$(dirname "$0")/../../.." && pwd)
runtmp=$root/scripts/run-tmp.py
work=$(mktemp -d)
# A short base of its own, so this test never touches the disks of a real run.
base=$(mktemp -d /tmp/eb-rdt.XXXXXX)
killed=""
cleanup() {
  [[ -z "$killed" ]] || kill -9 "$killed" 2>/dev/null || true
  python3 "$runtmp" sweep-disks "$base" >/dev/null 2>&1 || true
  rm -rf "$work"
  # Never recursive: whatever a disk still holds, or a failed case left, stays for a look.
  rmdir "$base" 2>/dev/null || true
}
trap cleanup EXIT
export CAPSULE_TEST_RAMDISK_ROOT=$base
# The caller's opt-out holds: no real disk is made then.
opted_out=${CAPSULE_TEST_RAMDISK:-}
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
st=0
CAPSULE_TEST_RAMDISK=0 ramdisk bash -c 'kill -TERM $$' >/dev/null || st=$?
((st == 143)) || fail "a command ended by SIGTERM came back as $st"
# An outer run's lease descriptor reaches the command.
out=$(CAPSULE_TEST_RAMDISK=0 ramdisk bash -c 'echo kept >&9' 9>"$work/outer" && cat "$work/outer")
[[ "$out" == *kept ]] || fail "the caller's descriptor 9 was closed"

# The eject's refusals and the lease's inheritance, with the commands faked.
python3 - "$runtmp" <<'PY'
import importlib.util, sys, types
spec = importlib.util.spec_from_file_location("run_tmp", sys.argv[1])
run_tmp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(run_tmp)


def fake(table):
    calls = []

    def run(command, **kw):
        calls.append((command, kw))
        out = {"mount": table, "hdiutil": "/dev/disk9\n"}.get(command[0], "")
        return types.SimpleNamespace(returncode=0, stdout=out, stderr="")

    run_tmp.subprocess.run = run
    return calls


import contextlib, io


def ejected(listed, table):
    calls = fake(table)
    run_tmp.devices = lambda _: listed
    try:
        run_tmp.eject("/dev/disk9", 1, "/r/mnt")
    except OSError:
        pass
    return [c[0] for c, _ in calls if c[0] in ("umount", "hdiutil")]


said = io.StringIO()
with contextlib.redirect_stderr(said):
    assert ejected(["/dev/disk10"], "") == [], "another disk of the same size was ejected"
assert "nothing ejected" in said.getvalue(), "a disk left alone was not reported"
assert ejected(["/dev/disk9"], "/dev/disk9 on /Volumes/other (hfs, local)\n") == [], "a disk mounted elsewhere was ejected"
assert ejected(["/dev/disk9"], "/dev/disk9 on /r/mnt (hfs, local)\n") == ["umount", "hdiutil"], "the run's disk was kept"
assert ejected(["/dev/disk9"], "") == [], "a disk not mounted in the run's folder was ejected"
calls = fake("/dev/disk9 on /r/mnt (hfs, local)\n")
run_tmp.devices = lambda _: ["/dev/disk9"]
run_tmp.eject("/dev/disk9", 1, "/r/mnt")
assert not any(set(c) & {"-f", "-force"} for c, _ in calls), f"an eject was forced: {calls}"
assert run_tmp.SECTORS * 512 <= 2 * 1024 ** 3, "a disk over 2 GiB"

pages = "Mach Virtual Memory Statistics: (page size of 16384 bytes)\n" + "".join(
    f"Pages {k}:  {n}.\n" for k, n in (("free", 10), ("inactive", 20), ("speculative", 1), ("purgeable", 1)))
run_tmp.subprocess.run = lambda *a, **k: types.SimpleNamespace(returncode=0, stdout=pages, stderr="")
assert run_tmp.free_memory() == 32 * 16384, run_tmp.free_memory()

import os, tempfile
folder = tempfile.mkdtemp()
calls = fake("")
run_tmp.os.mkdir = lambda _: None
run_tmp.make_disk(folder, 1)
assert len(calls) == 3 and all(kw.get("close_fds") is False for _, kw in calls), "a set-up step dropped the lease"
assert run_tmp.recorded(folder) == "/dev/disk9", "the attached device was not recorded"
os.unlink(os.path.join(folder, "device"))


def failing(command, **kw):
    raise run_tmp.subprocess.CalledProcessError(1, command)


run_tmp.subprocess.run = failing
try:
    run_tmp.make_disk(folder, 1)
except run_tmp.subprocess.CalledProcessError:
    pass
assert run_tmp.recorded(folder) is None, "a failed attach recorded a device, which a sweep would eject"
os.rmdir(folder)
PY

if [[ "$(uname -s)" != Darwin || "$opted_out" == 0 ]]; then
  printf 'test-ramdisk: fallback ok (no disk case off macOS or with CAPSULE_TEST_RAMDISK=0)\n'
  exit 0
fi

out=$(python3 - "$runtmp" <<'PY'
import importlib.util, sys
spec = importlib.util.spec_from_file_location("run_tmp", sys.argv[1])
run_tmp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(run_tmp)
run_tmp.free_memory = lambda: 2 * 1024 ** 3
sys.exit(run_tmp.ramdisk(["bash", "-c", 'echo "${EB_TEST_TMPDIR:-none}"']))
PY
)
[[ "$out" == *"2.0 GiB of memory free, under 8"*$'\n'none ]] || fail "with little memory free, got: $out"
[[ "$(disks)" == 0 ]] || fail "a disk was made with little memory free"

# With too little memory free right now no disk can be made, so the cases below have nothing to check.
if ! python3 - "$runtmp" <<'PY'
import importlib.util, sys
spec = importlib.util.spec_from_file_location("run_tmp", sys.argv[1])
run_tmp = importlib.util.module_from_spec(spec)
spec.loader.exec_module(run_tmp)
sys.exit(run_tmp.free_memory() < run_tmp.MIN_FREE)
PY
then
  printf 'test-ramdisk: fallback ok (too little memory free for the disk cases)\n'
  exit 0
fi

out=$(ramdisk bash -c 'touch "${EB_TEST_TMPDIR:?no disk}/a" && mount | grep -c " on $EB_TEST_TMPDIR (hfs"')
[[ "$out" == 1 ]] || fail "no file system of its own: $out"
[[ "$(disks)" == 0 && -z "$(ls -A "$base")" ]] || fail "a finished run left its disk"

st=0
ramdisk bash -c 'exit 7' || st=$?
((st == 7)) || fail "with a disk, the command's status 7 came back as $st"

# A second run sweeps while the first holds its disk, and leaves it.
out=$(ramdisk bash -c 'export first=${EB_TEST_TMPDIR:?no disk}; touch "$first/mine"
  python3 "$1" ramdisk -- bash -c "[[ \$EB_TEST_TMPDIR != \$first && -f \$first/mine ]] &&
    mount | grep -q \" on \$EB_TEST_TMPDIR (hfs\" && echo two" && [[ -f "$first/mine" ]] && echo kept' _ "$runtmp")
[[ "$out" == two$'\n'kept ]] || fail "a concurrent run did not get a disk of its own and leave the first: $out"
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

# A process the command leaves behind keeps the disk until it ends.
ramdisk bash -c 'sleep 60 >/dev/null 2>&1 & echo $! >"$1"' _ "$work/left"
child=$(cat "$work/left")
killed=$child
[[ "$(disks)" == 1 ]] || fail "a disk a left-over process uses was ejected"
kill -9 "$child"
killed=""
for _ in $(seq 100); do kill -0 "$child" 2>/dev/null || break; sleep 0.1; done

# A folder that is not a disk's is left alone, and so is what a check run marked.
mkdir -m 700 "$base/other" && echo 1 >"$base/other/.eb-run-lease"
ramdisk true
[[ -f "$base/other/.eb-run-lease" && "$(disks)" == 0 ]] || fail "the disk sweep touched another folder"
rm "$base/other/.eb-run-lease"
rmdir "$base/other"

# Killed outright: the disk stays while a child holds its lease, and the next run takes it back after.
rm -f "$work/up"
python3 "$runtmp" ramdisk -- bash -c 'echo $$ >"$1"; exec sleep 60' _ "$work/up" &
killed=$!
for _ in $(seq 300); do [[ -s "$work/up" ]] && break; sleep 0.1; done
child=$(cat "$work/up")
kill -9 "$killed"
wait "$killed" 2>/dev/null || true
killed=$child
ramdisk true
[[ "$(disks)" == 1 ]] || fail "a disk whose child still runs was ejected"
kill -9 "$child"
killed=""
for _ in $(seq 100); do kill -0 "$child" 2>/dev/null || break; sleep 0.1; done
ramdisk true
[[ "$(disks)" == 0 && -z "$(ls -A "$base")" ]] || fail "the next run did not take back a killed run's disk"
printf 'test-ramdisk: ok\n'
