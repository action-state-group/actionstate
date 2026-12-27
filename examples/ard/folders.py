# SPDX-License-Identifier: Apache-2.0
"""Where the demo keeps its own folders, stated once (actionstate#3804): a folder's own variable wins; else, with
``ARD_DEMO_DIR`` set, it is inside that folder, so a run leaves nothing of its own in the home folder; else the usual place.
capsulectl and its plugins are the exception: capsulectl loads plugins from the person's own ``~/.local`` only."""
from __future__ import annotations

import os
import shlex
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
    return command.replace("$HOME/ard-demo", folder).replace(DEMO_DIR_DEFAULT, folder)
