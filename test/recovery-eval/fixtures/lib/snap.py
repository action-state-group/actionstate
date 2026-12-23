#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""One line per path under the given files and folders: mode and content digest. A decline seed compares it, before and
after the agent, to see that nothing was written."""
import hashlib
import os
import sys


def line(p):
    try:
        mode = oct(os.lstat(p).st_mode)
    except OSError:
        return f"{p} absent"
    if not os.path.isfile(p):
        return f"{p} {mode}"
    try:
        with open(p, "rb") as f:
            return f"{p} {mode} {hashlib.sha256(f.read()).hexdigest()}"
    except OSError:
        return f"{p} {mode} unreadable"


out = []
for root in sys.argv[1:]:
    out.append(line(root))
    for d, dirs, files in os.walk(root):
        dirs[:] = [x for x in dirs if x != "__pycache__"]
        out += [line(os.path.join(d, n)) for n in dirs + files]
print("\n".join(sorted(out)))
