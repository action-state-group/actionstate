# SPDX-License-Identifier: Apache-2.0
"""A stand-in for evidencebook's scripts/release_set_drift.py in the set-up tests: ``resolve --release OUT`` gives the
stand-in GitHub's newest set ($STUB_DIR/set.json), and fails when $STUB_DIR/curl-fail says GitHub cannot be reached."""
import os
import shutil
import sys
from pathlib import Path

if __name__ == "__main__":
    stubs = Path(os.environ["STUB_DIR"])
    fail = stubs / "curl-fail"
    if sys.argv[1:3] != ["resolve", "--release"] or (fail.is_file() and "github.com" in fail.read_text()) \
            or not (stubs / "set.json").is_file():
        print("cannot read action-state-group/evidencebook: HTTP 503", file=sys.stderr)
        sys.exit(2)
    shutil.copy(stubs / "set.json", sys.argv[-1])
