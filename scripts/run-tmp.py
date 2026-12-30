"""The work folders of check runs (evidencebook#2724): a run killed outright skips its `trap`, so each run marks its
folder with a lease and the next one removes the marked folders whose run is gone.

    run-tmp.py mark DIR FD   FD is the calling shell's open DIR/.lease.new: lock it, then publish it as the lease. The
                             shell and every process it starts hold FD, so the lock ends with the last of them.
    run-tmp.py sweep ROOT    remove each folder of ROOT, of this user, whose lease no process holds. A folder with no
                             lease is never touched.
    run-tmp.py ramdisk -- CMD...
                             run CMD with EB_TEST_TMPDIR naming a folder on a RAM disk of its own, made for this run and
                             ejected after it (actionstate#4365). The disk's folder, under a root only this user can
                             write, holds a lease that CMD and every process it starts hold, and records the disk's
                             size, which is drawn at random: only a ram:// disk of exactly that size is ever ejected.
                             A run killed outright leaves the disk to the next one. Off macOS, with
                             CAPSULE_TEST_RAMDISK=0 or when the disk cannot be made, CMD runs without it and one line
                             says why. A disk is at most 2 GiB, and none is made with less than 8 GiB of memory
                             free.
    run-tmp.py sweep-disks ROOT
                             only the clean-up of ramdisk's ROOT: eject the disks no process holds.
"""
import fcntl
import os
import plistlib
import random
import shutil
import signal
import stat
import subprocess
import sys
import tempfile

LEASE = ".eb-run-lease"
DISK_LEASE = ".eb-ramdisk-lease"  # its content is the disk's size in sectors, which names it
DEVICE = "device"  # the disk's device, written once attach has returned it
MOUNT = "mnt"  # a RAM disk's mount point, inside its folder
SECTORS = 2 * 1024 * 1024 * 2  # at most 2 GiB of 512-byte sectors; memory is taken only for blocks written
SPREAD = 100_000  # up to 49 MiB less, so that two disks do not share a size
MIN_FREE = 8 * 1024 ** 3  # no disk is made with less memory than this free


def mark(folder, fd):
    fcntl.flock(fd, fcntl.LOCK_EX)
    os.rename(os.path.join(folder, ".lease.new"), os.path.join(folder, LEASE))  # published locked


def remove(folder):
    """FOLDER and its contents, the lease last, so that a removal stopped midway is taken up by a later sweep."""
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


def devices(sectors):
    """The devices of the ram:// disks of exactly SECTORS sectors, as hdiutil lists them now."""
    listed = subprocess.run(["hdiutil", "info", "-plist"], capture_output=True, check=True).stdout
    return [entity["dev-entry"] for image in plistlib.loads(listed)["images"]
            if image.get("image-path") == f"ram://{sectors}"
            for entity in image["system-entities"] if "dev-entry" in entity]


def eject(device, sectors, mnt):
    """Unmounts and ejects DEVICE, the one attach gave this run, only while it is still the ram:// disk of SECTORS
    sectors and mounted at MNT. Anything else is left as it is; a disk of that size that is not at MNT is reported.
    Nothing is forced."""
    if device not in devices(sectors):
        print(f"{device} is not a ram:// disk of {sectors} sectors: nothing ejected", file=sys.stderr)
        return
    table = subprocess.run(["mount"], capture_output=True, text=True, check=True).stdout.splitlines()
    if not any(line.startswith(f"{device} on {mnt} (") for line in table):
        raise OSError(f"{device} is not mounted at {mnt}: left as it is")
    for command in (["umount", mnt], ["hdiutil", "detach", "-quiet", device]):
        done = subprocess.run(command, capture_output=True, text=True)
        if done.returncode:
            raise OSError(f"{' '.join(command)}: {done.stderr.strip() or done.returncode}")


def free_memory():
    """Bytes of memory free or reclaimable now, from vm_stat (macOS)."""
    out = subprocess.run(["vm_stat"], capture_output=True, text=True, check=True).stdout
    page = int(out.split("page size of ", 1)[1].split()[0])
    pages = dict(line.split(":", 1) for line in out.splitlines()[1:] if ":" in line)
    return page * sum(int(pages[f"Pages {kind}"].strip(" .")) for kind in ("free", "inactive", "speculative",
                                                                            "purgeable"))


def recorded(folder):
    """The device recorded in FOLDER, None when attach never returned one."""
    try:
        with open(os.path.join(folder, DEVICE)) as f:
            return f.read() or None
    except FileNotFoundError:
        return None


def private(root):
    """True for a folder of this user that no other user can write."""
    st = os.lstat(root)
    return stat.S_ISDIR(st.st_mode) and st.st_uid == os.getuid() and not st.st_mode & (stat.S_IWGRP | stat.S_IWOTH)


def sweep_disks(root):
    """Ejects the disk and removes the folder of each run of ROOT whose lease no process holds."""
    if not private(root):
        raise OSError(f"{root} is not a private folder of this user")
    for name in os.listdir(root):
        folder = os.path.join(root, name)
        try:
            if not private(folder):
                continue
            fd = os.open(os.path.join(folder, DISK_LEASE), os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        except OSError:  # no lease, gone, or not ours to read
            continue
        try:
            try:
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except OSError:  # its run is live
                continue
            st = os.fstat(fd)
            if not stat.S_ISREG(st.st_mode) or not st.st_nlink:  # or another sweep removed it
                continue
            try:
                sectors = int(os.read(fd, 32))
                if not SECTORS - SPREAD < sectors <= SECTORS:
                    continue
                mnt = os.path.join(os.path.realpath(folder), MOUNT)
                # Only the recorded device is ever ejected. A run killed before the record leaves a disk nothing was
                # written to, which takes no memory and goes at the next restart.
                device = recorded(folder)
                if device:
                    eject(device, sectors, mnt)
                else:
                    print(f"{folder} records no device: nothing ejected", file=sys.stderr)
                if os.path.lexists(mnt):
                    os.rmdir(mnt)  # empty once ejected; never a recursive removal of what is mounted
                if os.path.lexists(os.path.join(folder, DEVICE)):
                    os.unlink(os.path.join(folder, DEVICE))
                os.unlink(os.path.join(folder, DISK_LEASE))  # last, so a removal stopped midway is taken up again
                os.rmdir(folder)
            except (OSError, ValueError, subprocess.CalledProcessError) as e:
                print(f"could not remove {folder}: {e}", file=sys.stderr)
        finally:
            os.close(fd)


def make_disk(folder, sectors):
    """A new HFS+ file system on a RAM disk of SECTORS sectors, mounted at FOLDER/mnt, and the mount point."""
    # close_fds=False here and below: the lease stays held while the disk is being made, even if this process dies.
    device = subprocess.run(["hdiutil", "attach", "-nomount", f"ram://{sectors}"], capture_output=True, text=True,
                            check=True, close_fds=False).stdout.strip()
    with open(os.path.join(folder, DEVICE), "w") as f:
        f.write(device)
    mnt = os.path.join(os.path.realpath(folder), MOUNT)
    os.mkdir(mnt)
    subprocess.run(["newfs_hfs", "-v", "eb-test", device], capture_output=True, check=True, close_fds=False)
    subprocess.run(["mount", "-t", "hfs", "-o", "nobrowse", device, mnt], capture_output=True, check=True,
                   close_fds=False)
    return mnt


def ramdisk(command):
    """Runs COMMAND with a RAM disk of its own where one can be made, and returns its exit status."""
    env = dict(os.environ)
    env.pop("EB_TEST_TMPDIR", None)
    why = None
    if sys.platform != "darwin":
        why = "not macOS"
    elif env.get("CAPSULE_TEST_RAMDISK") == "0":
        why = "CAPSULE_TEST_RAMDISK=0"
    child = fd = root = None
    caught = []

    def stop(signum, _frame):
        caught.append(signum)
        if child is not None:
            child.send_signal(signum)

    previous = {s: signal.signal(s, stop) for s in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP)}
    try:
        if why is None:
            try:
                # A short path: a test's socket name must fit in 104 bytes under it.
                root = env.get("CAPSULE_TEST_RAMDISK_ROOT") or f"/tmp/eb-ramdisk-{os.getuid()}"
                os.makedirs(root, mode=0o700, exist_ok=True)
                sweep_disks(root)  # first: a killed run's disk holds memory this run may need
                free = free_memory()
                least = int(env.get("CAPSULE_TEST_RAMDISK_MIN_FREE") or MIN_FREE)  # in bytes; its own test sets it
                if free < least:
                    raise OSError(f"{free / 1024 ** 3:.1f} GiB of memory free, under {least / 1024 ** 3:.0f}")
                folder = tempfile.mkdtemp(prefix="r.", dir=root)
                sectors = SECTORS - random.SystemRandom().randrange(SPREAD)
                new = os.path.join(folder, ".lease.new")
                with open(new, "w") as f:
                    f.write(str(sectors))
                fd = os.open(new, os.O_RDONLY)
                fcntl.flock(fd, fcntl.LOCK_EX)
                os.set_inheritable(fd, True)  # the command and its processes hold the lease too
                os.rename(new, os.path.join(folder, DISK_LEASE))  # published locked, before the disk exists
                env["EB_TEST_TMPDIR"] = make_disk(folder, sectors)
            except (OSError, ValueError, KeyError, IndexError, subprocess.CalledProcessError) as e:
                why = f"no RAM disk ({e})"
        if why:
            print(f"test files stay on disk: {why}", flush=True)
        if caught:
            return 128 + caught[0]
        # close_fds=False keeps the descriptors the caller passed on, such as an outer run's lease.
        child = subprocess.Popen(command, env=env, close_fds=False)
        status = child.wait()
        if caught:
            return 128 + caught[0]
        return status if status >= 0 else 128 - status
    finally:
        if fd is not None:
            os.close(fd)
            # Ejects it now unless a process the command left behind still holds the lease.
            sweep_disks(root)
        for s, handler in previous.items():
            signal.signal(s, handler)


if __name__ == "__main__":
    if sys.argv[1] == "ramdisk":
        sys.exit(ramdisk(sys.argv[sys.argv.index("--") + 1:]))
    elif sys.argv[1] == "sweep-disks":
        sweep_disks(sys.argv[2])
    elif sys.argv[1] == "mark":
        mark(sys.argv[2], int(sys.argv[3]))
    else:
        sweep(sys.argv[2])
