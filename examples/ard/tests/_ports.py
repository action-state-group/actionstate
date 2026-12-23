# SPDX-License-Identifier: Apache-2.0
"""A free ``ARD_STAGE_PORT`` for a test run (evidencebook#2533): the stage listens on the base, and both sellers' sites and
MCP endpoints and the adjudicator's beside it (:func:`reset.demo_ports`), so all six must be free. A fixed default is shared by every checkout
and every process on the machine. ``python _ports.py`` prints one base (scripts/skills-check.sh)."""
from __future__ import annotations

import fcntl
import os
import random
import socket
from pathlib import Path

#: The base, the two sellers' sites, their two MCP endpoints and the adjudicator's, in both scenarios (reset.SELLER_PORT_OFFSETS, MCP_PORT_OFFSETS).
OFFSETS = (0, 10, 11, 20, 21, 22)
#: Stage bases are multiples of BLOCK below SINGLES, and single ports lie from SINGLES to TOP: all below the ports Linux
#: (32768 up) and macOS (49152 up) hand out to outgoing connections, so none is taken between the pick and the bind.
LOW, SINGLES, TOP, BLOCK = 20000, 28000, 32768, 32
#: The claims this process holds until it ends, by the number claimed.
_HELD: dict = {}
#: The claim files, one folder per user for every run on the machine: not TMPDIR, which is one job's own (and which the
#: repository's check refuses to find files left in).
CLAIMS = Path("/tmp") / f"ard-test-ports-{os.getuid()}"


def _claim(number: int, offsets: tuple[int, ...]) -> bool:
    """Take ``number`` for this process, if no test run holds it and every port ``number + offset`` is free now."""
    CLAIMS.mkdir(mode=0o700, exist_ok=True)
    lock = open(CLAIMS / str(number), "a")
    held = []
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        for offset in offsets:
            s = socket.socket()
            held.append(s)
            s.bind(("127.0.0.1", number + offset))
    except OSError:
        lock.close()
        return False
    finally:
        for s in held:
            s.close()
    _HELD[number] = lock
    return True


def release(number: int) -> None:
    """Give a claim back (the port tests themselves)."""
    _HELD.pop(number).close()


def free_base(tries: int = 200) -> int:
    """A stage base whose ports are all free now and that no other test run is handed while this process lives."""
    for _ in range(tries):
        base = random.randrange(LOW // BLOCK, SINGLES // BLOCK) * BLOCK
        if _claim(base, OFFSETS):
            return base
    raise RuntimeError("no free ARD_STAGE_PORT")


def free_port(tries: int = 200) -> int:
    """One port for a server a test starts itself, held the same way."""
    for _ in range(tries):
        port = random.randrange(SINGLES, TOP)
        if _claim(port, (0,)):
            return port
    raise RuntimeError("no free port")


if __name__ == "__main__":
    print(free_base())
