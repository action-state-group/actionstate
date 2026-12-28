# SPDX-License-Identifier: Apache-2.0
"""Where the demo keeps its own folders, stated once (actionstate#3804): a folder's own variable wins; else, with
``ARD_DEMO_DIR`` set, it is inside that folder, so a run leaves nothing of its own in the home folder; else the usual place.
The exceptions are not the demo's to place: capsulectl loads plugins from the person's own ``~/.local`` only, and Goose
keeps its saved recipes and last-used folders where it keeps them (the demo writes its Maya recipe and work folder there)."""
from __future__ import annotations

import hashlib
import json
import os
import shlex
import sys
from pathlib import Path

DEMO_DIR_DEFAULT = "~/ard-demo"  # setup.sh's DEMO
HOME_DEFAULT = "~/.config/ard-commerce-demo"
GOOSE_ROOT_DEFAULT = "~/.config/ard-commerce-goose"


def _moved() -> str:
    """``ARD_DEMO_DIR`` as an absolute path, ``""`` when unset: a command run from another folder means the same one."""
    value = os.environ.get("ARD_DEMO_DIR", "")
    return os.path.abspath(os.path.expanduser(value)) if value else ""


def demo_dir() -> Path:
    """Where ``setup.sh`` keeps its checkouts, builds and ``resolved.txt``."""
    return Path(_moved() or os.path.expanduser(DEMO_DIR_DEFAULT))


def _pick(var: str, moved_name: str, default: str) -> Path:
    if value := os.environ.get(var):
        return Path(value).expanduser()
    return Path(_moved()) / moved_name if _moved() else Path(default).expanduser()


def home(arg: str | None = None) -> Path:
    """The demo home, which reset deletes: ``ARD_HOME``, else ``--home`` (``arg``), else the default. Its name under
    ``ARD_DEMO_DIR`` is the usual one, so reset never deletes a folder with a general name."""
    if not os.environ.get("ARD_HOME") and arg:
        return Path(arg).expanduser()
    return _pick("ARD_HOME", os.path.basename(HOME_DEFAULT), HOME_DEFAULT)


def goose_root() -> Path:
    return _pick("ARD_GOOSE_ROOT", os.path.basename(GOOSE_ROOT_DEFAULT), GOOSE_ROOT_DEFAULT)


def acp_prefix() -> Path:
    """Where Goose's adapters are installed and started from."""
    return _pick("ARD_ACP_PREFIX", "acp", f"{DEMO_DIR_DEFAULT}/acp")


def testbed() -> Path:
    return _pick("ARD_TESTBED", "testbed", f"{DEMO_DIR_DEFAULT}/testbed")


def capsule_anchor() -> Path:
    return _pick("ARD_CAPSULE_ANCHOR", "capsule-anchor", f"{DEMO_DIR_DEFAULT}/capsule-anchor")


def shown(command: str) -> str:
    """A command or sentence that names ``~/ard-demo`` or ``$HOME/ard-demo``, naming the demo folder of this run."""
    if not _moved():
        return command
    folder = shlex.quote(_moved())
    for default, name in ((HOME_DEFAULT, "ard-commerce-demo"), (GOOSE_ROOT_DEFAULT, "ard-commerce-goose")):
        command = command.replace(default, shlex.quote(os.path.join(_moved(), name)))
    return command.replace("$HOME/ard-demo", folder).replace(DEMO_DIR_DEFAULT, folder)


def retype(command: str) -> str:
    """:func:`shown` for a command the person types again: it changes folder, so a relative ``ARD_DEMO_DIR`` in their
    shell would then name another one, and the command states the absolute one itself."""
    value = os.environ.get("ARD_DEMO_DIR", "")
    if not value or os.path.isabs(os.path.expanduser(value)):
        return shown(command)
    return f"export ARD_DEMO_DIR={shlex.quote(_moved())}; {shown(command)}"


#: What setup.sh puts outside the demo folder (install_release), under the person's ``~/.local``.
KEPT = ("bin/capsulectl", "lib/capsulectl/plugins/capsulectl-book", "lib/capsulectl/plugins/capsulectl-deal",
        "lib/capsulectl/plugins/capsulectl-deal.d", "lib/capsulectl/plugins/standard-history-module")
#: In the demo folder: what of :data:`KEPT` this folder's set-up put there, each as it left it.
KEPT_RECORD = "kept-ours.json"


def _copy(path: Path) -> str:
    """What tells this copy from a later one: each file's number and change time, which unpacking a release over it cannot
    keep (its write times are fixed by the release)."""
    stat = os.lstat(path)
    if not (path.is_dir() and not path.is_symlink()):
        return f"{stat.st_ino}:{stat.st_ctime_ns}"
    each = [f"{p.relative_to(path).as_posix()}:{_copy(p)}" for p in sorted(path.iterdir())]
    return hashlib.sha256("\n".join([str(stat.st_ino), *each]).encode()).hexdigest()


def outside(local: Path | None = None) -> dict[str, str]:
    """Each of :data:`KEPT` that is there, with its :func:`_copy`."""
    local = local or Path.home() / ".local"
    found = {}
    for name in KEPT:
        try:
            found[name] = _copy(local / name)
        except OSError:
            continue
    return found


def noted(demo: Path) -> dict[str, str] | None:
    try:
        record = json.loads((Path(demo) / KEPT_RECORD).read_text())
    except (OSError, ValueError):
        return None
    return record if isinstance(record, dict) else None


def note(demo: Path, before: dict[str, str], local: Path | None = None) -> None:
    """After an install: this folder's are what appeared during it, and what it had noted and the install rewrote. What was
    there already, from an interrupted set-up, another demo folder or the person, is not."""
    was = noted(demo) or {}
    ours = {name: now for name, now in outside(local).items() if name not in before or was.get(name) == before[name]}
    Path(demo).mkdir(parents=True, exist_ok=True)
    (Path(demo) / KEPT_RECORD).write_text(json.dumps(ours))


if __name__ == "__main__":  # setup.sh: ``folders.py outside``, then ``folders.py note <demo> <that output>``
    if sys.argv[1:] == ["outside"]:
        print(json.dumps(outside()))
    else:
        note(Path(sys.argv[2]), json.loads(sys.argv[3]))
