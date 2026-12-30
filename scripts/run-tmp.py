"""The work folders of check runs (evidencebook#2724): a run killed outright skips its `trap`, so each run marks its
folder with a lease and the next one removes the marked folders whose run is gone.

    run-tmp.py mark DIR FD   FD is the calling shell's open DIR/.lease.new: lock it, then publish it as the lease. The
                             shell and every process it starts hold FD, so the lock ends with the last of them.
    run-tmp.py sweep ROOT    remove each folder of ROOT, of this user, whose lease no process holds. A folder with no
                             lease is never touched.
    run-tmp.py ramdisk -- CMD...
                             run CMD with EB_TEST_TMPDIR naming a folder on a RAM disk of its own, made for this run and
                             ejected after it (actionstate#4365). CMD and every process it starts hold the disk's
                             lease, so a run killed outright leaves it to the next one, which ejects only the disks
                             whose lease no process holds. Off macOS, with CAPSULE_TEST_RAMDISK=0 or when the disk
                             cannot be made, CMD runs without it and one line says why.
"""
import fcntl
import os
import shutil
import signal
import stat
import subprocess
import sys
import tempfile

LEASE = ".eb-run-lease"
MOUNT = "mnt"  # a RAM disk's mount point, inside its leased folder
RAMDISK_SECTORS = 8 * 1024 * 1024 * 2  # 8 GiB of 512-byte sectors; memory is taken only for blocks written


def mark(folder, fd):
    fcntl.flock(fd, fcntl.LOCK_EX)
    os.rename(os.path.join(folder, ".lease.new"), os.path.join(folder, LEASE))  # published locked


def eject(mnt):
    """Unmounts and ejects the RAM disk mounted at MNT. The device is read from the mount table, never stored, so a
    disk number that was reused after a restart is never ejected."""
    device = next((line.split(" on ", 1)[0] for line in subprocess.run(["mount"], capture_output=True, text=True,
                   check=True).stdout.splitlines() if f" on {mnt} (" in line), None)
    if device is None:
        raise OSError(f"{mnt} is mounted, but the mount table does not name its device")
    for command in (["umount", "-f", mnt], ["hdiutil", "detach", "-quiet", device]):
        done = subprocess.run(command, capture_output=True, text=True)
        if done.returncode:
            raise OSError(f"{' '.join(command)}: {done.stderr.strip() or done.returncode}")


def remove(folder):
    """FOLDER and its contents, the lease last, so that a removal stopped midway is taken up by a later sweep."""
    mnt = os.path.join(os.path.realpath(folder), MOUNT)
    if os.path.ismount(mnt):
        eject(mnt)
    for path, _, _ in os.walk(folder):  # a Go module cache is written read-only
        os.chmod(path, os.lstat(path).st_mode | stat.S_IRWXU)
    with os.scandir(folder) as entries:
        for entry in list(entries):
            if entry.name == LEASE:
                continue
            if entry.is_dir(follow_symlinks=False):
                shutil.rmtree(entry.path)
            else:
                os.unlink(entry.path)
    os.unlink(os.path.join(folder, LEASE))
    os.rmdir(folder)


def sweep(root):
    for name in os.listdir(root):
        folder = os.path.join(root, name)
        try:
            st = os.lstat(folder)
            if not stat.S_ISDIR(st.st_mode) or st.st_uid != os.getuid():
                continue
            fd = os.open(os.path.join(folder, LEASE), os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        except OSError:  # no lease, gone, or not ours to read
            continue
        try:
            if not stat.S_ISREG(os.fstat(fd).st_mode):
                continue
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except OSError:  # its run is live
                continue
            if not os.fstat(fd).st_nlink:  # another sweep removed it between the open and the lock
                continue
            try:
                remove(folder)
                print(f"removed {folder}, left by a run that is gone", flush=True)
            except OSError as e:
                print(f"could not remove {folder}: {e}", file=sys.stderr)
        finally:
            os.close(fd)


def make_disk(folder):
    """A new HFS+ file system on a RAM disk, mounted at FOLDER/mnt, and the mount point."""
    device = subprocess.run(["hdiutil", "attach", "-nomount", f"ram://{RAMDISK_SECTORS}"], capture_output=True,
                            text=True, check=True).stdout.strip()
    try:
        mnt = os.path.join(os.path.realpath(folder), MOUNT)
        os.mkdir(mnt)
        subprocess.run(["newfs_hfs", "-v", "eb-test", device], capture_output=True, check=True)
        subprocess.run(["mount", "-t", "hfs", "-o", "nobrowse", device, mnt], capture_output=True, check=True)
    except BaseException:
        subprocess.run(["hdiutil", "detach", "-quiet", device], capture_output=True)
        raise
    return mnt


def ramdisk(command, root=None):
    """Runs COMMAND with a RAM disk of its own, and returns its exit status."""
    env = dict(os.environ)
    env.pop("EB_TEST_TMPDIR", None)
    why = None
    if sys.platform != "darwin":
        why = "not macOS"
    elif env.get("CAPSULE_TEST_RAMDISK") == "0":
        why = "CAPSULE_TEST_RAMDISK=0"
    if why:
        print(f"test files stay on disk: {why}", flush=True)
        return subprocess.run(command, env=env).returncode
    # A short path: a test's socket name must fit in 104 bytes under it.
    root = root or env.get("CAPSULE_TEST_RAMDISK_ROOT") or f"/tmp/eb-ramdisk-{os.getuid()}"
    folder = fd = child = None
    caught = []

    def stop(signum, _frame):
        caught.append(signum)
        if child is not None:
            child.send_signal(signum)

    previous = {s: signal.signal(s, stop) for s in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)}
    try:
        try:
            os.makedirs(root, mode=0o700, exist_ok=True)
            sweep(root)
            folder = tempfile.mkdtemp(prefix="r.", dir=root)
            with open(os.path.join(folder, ".lease.new"), "w") as f:
                f.write("a test run holds this RAM disk\n")
            fd = os.open(os.path.join(folder, ".lease.new"), os.O_RDONLY)
            mark(folder, fd)
            env["EB_TEST_TMPDIR"] = make_disk(folder)
        except (OSError, subprocess.CalledProcessError) as e:
            print(f"test files stay on disk: no RAM disk ({e})", flush=True)
        if caught:
            return 128 + caught[0]
        child = subprocess.Popen(command, env=env, pass_fds=() if fd is None else (fd,))
        status = child.wait()
        if caught:
            return 128 + caught[0]
        return status if status >= 0 else 128 - status
    finally:
        if folder is not None:
            try:
                if fd is not None and os.path.exists(os.path.join(folder, LEASE)):
                    remove(folder)
                else:
                    shutil.rmtree(folder, ignore_errors=True)
            except OSError as e:
                print(f"could not remove {folder}: {e}; the next run takes it back", file=sys.stderr)
        if fd is not None:
            os.close(fd)
        for s, handler in previous.items():
            signal.signal(s, handler)


if __name__ == "__main__":
    if sys.argv[1] == "ramdisk":
        sys.exit(ramdisk(sys.argv[sys.argv.index("--") + 1:]))
    elif sys.argv[1] == "mark":
        mark(sys.argv[2], int(sys.argv[3]))
    else:
        sweep(sys.argv[2])
