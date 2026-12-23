# SPDX-License-Identifier: Apache-2.0
"""A free ``ARD_STAGE_PORT`` for a test run (evidencebook#2533): the stage listens on the base, and both sellers' sites and
MCP endpoints and the adjudicator's beside it (:func:`reset.demo_ports`), so all six must be free. A fixed default is shared by every checkout
and every process on the machine. ``python _ports.py`` prints one base (scripts/skills-check.sh)."""
from __future__ import annotations

import random
import socket

#: The base, the two sellers' sites, their two MCP endpoints and the adjudicator's, in both scenarios (reset.SELLER_PORT_OFFSETS, MCP_PORT_OFFSETS).
OFFSETS = (0, 10, 11, 20, 21, 22)


def free_base(tries: int = 200) -> int:
    """A base whose six ports are all free now, below the range the system hands out to outgoing connections."""
    for _ in range(tries):
        base = random.randrange(20000, 45000)
        held = []
        try:
            for offset in OFFSETS:
                s = socket.socket()
                held.append(s)
                s.bind(("127.0.0.1", base + offset))
        except OSError:
            continue
        finally:
            for s in held:
                s.close()
        return base
    raise RuntimeError("no free ARD_STAGE_PORT")


if __name__ == "__main__":
    print(free_base())
