# SPDX-License-Identifier: Apache-2.0
"""The witness ``testbed.sh --witness local`` starts, at the release the testbed pins, takes a stamp of this capsulectl
(actionstate#4171: v0.1.4 refused every one, and CI ran only capsule-anchor main), and the countersigner a person's
``countersigner.py up`` installs takes countersign requests (actionstate#4334: CI's own install had a package that one
lacked). Both install capsule-anchor, so they run only with ``ARD_PINNED_WITNESS=1``, as CI's ard-demo job sets."""
import json
import os
import ssl
import subprocess
import sys
import urllib.error
import urllib.request
from pathlib import Path
from types import SimpleNamespace

import pytest

import countersigner
import testbed

STAMP = """import json, sys
from pathlib import Path
import party
print(json.dumps(party.Party(Path(sys.argv[1]), "stamper").create("node", neutral=True).stamp()))"""


pytestmark = pytest.mark.skipif(os.environ.get("ARD_PINNED_WITNESS") != "1",
                                reason="ARD_PINNED_WITNESS=1 installs and starts the pinned capsule-anchor")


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


def test_the_countersigner_a_person_installs_takes_countersign_requests(tmp_path, monkeypatch):
    monkeypatch.delenv("ARD_COUNTERSIGN_PYTHON", raising=False)  # CI's own install: this test is about the other one
    profile = tmp_path / ".config" / "capsule" / "profiles" / "ard-maya.yaml"
    profile.parent.mkdir(parents=True)
    profile.write_text("log_id: deal-cadence/aaaa\n")
    maya = SimpleNamespace(name="maya", dir=tmp_path, profile="ard-maya", key_id="11" * 32, core=lambda *_: None)
    d = tmp_path / "countersigner"
    try:
        service = countersigner.start(d, [maya])
        request = urllib.request.Request(service["ARD_COUNTERSIGN_URL"], b"{}", {"Content-Type": "application/json"})
        with pytest.raises(urllib.error.HTTPError) as refused:
            urllib.request.urlopen(request, context=ssl.create_default_context(cafile=str(d / "tls.crt")), timeout=30)
        # the countersign surface read the empty request and refused it
        assert refused.value.code == 422 and "not a valid countersign submission" in json.load(refused.value)["detail"]
    finally:
        countersigner.stop(d)
