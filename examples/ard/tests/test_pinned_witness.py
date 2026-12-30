# SPDX-License-Identifier: Apache-2.0
"""The witness ``testbed.sh --witness local`` starts, at the release the testbed pins, takes a stamp of this capsulectl
(actionstate#4171: v0.1.4 refused every one, and CI ran only capsule-anchor main). It clones capsule-anchor and installs it, so
it runs only with ``ARD_PINNED_WITNESS=1``, as CI's ard-demo job sets."""
import json
import os
import subprocess
import sys
from pathlib import Path

import pytest

import testbed

STAMP = """import json, sys
from pathlib import Path
import party
print(json.dumps(party.Party(Path(sys.argv[1]), "stamper").create("node", neutral=True).stamp()))"""


@pytest.mark.skipif(os.environ.get("ARD_PINNED_WITNESS") != "1", reason="ARD_PINNED_WITNESS=1 starts the pinned witness")
def test_the_witness_the_testbed_pins_takes_a_stamp(tmp_path, monkeypatch):
    monkeypatch.setenv("ARD_CAPSULE_ANCHOR", str(tmp_path / "capsule-anchor"))
    monkeypatch.setattr(testbed, "state_dir", lambda: tmp_path / "testbed")
    try:
        env = {**os.environ, **testbed.start_witness()}  # a process of its own: party reads the witness as it is imported
        run = subprocess.run([sys.executable, "-c", STAMP, str(tmp_path / "home")], env=env, cwd=Path(testbed.__file__).parent,
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=120)
        assert run.returncode == 0, run.stderr
        tick = json.loads(run.stdout.splitlines()[-1])
        assert tick["delivered"] and not tick["pending"], tick
    finally:
        testbed.stop_witness()
