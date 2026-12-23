"""The work folders of check runs (evidencebook#2724): a run killed outright skips its `trap`, so each run marks its
folder with a lease and the next one removes the marked folders whose run is gone.

    run-tmp.py mark DIR FD   FD is the calling shell's open DIR/.lease.new: lock it, then publish it as the lease. The
                             shell and every process it starts hold FD, so the lock ends with the last of them.
    run-tmp.py sweep ROOT    remove each folder of ROOT, of this user, whose lease no process holds. A folder with no
                             lease is never touched.
"""
import fcntl
import os
import shutil
import stat
import sys

LEASE = ".eb-run-lease"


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


if __name__ == "__main__":
    if sys.argv[1] == "mark":
        mark(sys.argv[2], int(sys.argv[3]))
    else:
        sweep(sys.argv[2])
