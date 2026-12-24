# SPDX-License-Identifier: Apache-2.0
"""Each pack compile has a folder of its own (evidencebook-skills#531).

A run's :class:`pack.Pack` names its compiled file, and every assessment reads it again. When the folder was shared by
version, another process of the same checkout compiling the same version (a hand run on the hosted witness) rewrote the
file with its own witness as the trust root, and the e2e's next assessment read ``card-witnessed`` as failed on a card
whose receipt had verified: GO became LIMIT."""
from __future__ import annotations

import atexit
import json
import os
import shutil
import subprocess
import sys
import uuid
from datetime import datetime, timezone
from pathlib import Path

import pytest

import buyer
import pack as packs
import party as pt
from test_units import card

HERE = Path(__file__).resolve().parents[1]
HOSTED = pt.HOSTED_WITNESS_KEY  # the one witness trust root of the pack source (``pack.starting``)
LOCAL = "ab" * 32


@pytest.fixture
def work():
    """A folder of its own under demo-ard/ for these compiles (the compiler's ``--out`` must sit in the checkout)."""
    folder = packs.skills_checkout() / "demo-ard" / f"pytest-pack-work-{uuid.uuid4().hex[:8]}"
    yield folder
    shutil.rmtree(folder, ignore_errors=True)


def compiled(key: str, work: Path) -> packs.Pack:
    text = packs.source_path().read_text()
    return packs.compile_source(text.replace(HOSTED, key), packs.version_of(text), work)


def trust_roots(p: packs.Pack) -> list[str]:
    return json.loads(p.path.read_text())["trust_roots"]["witnesses"]


def test_a_second_compile_of_the_same_version_leaves_the_first_packs_file_alone(work):
    mine = compiled(LOCAL, work)
    before = mine.path.read_bytes()
    other = compiled(HOSTED, work)  # another process's compile of this version, on the hosted witness
    assert other.path != mine.path and trust_roots(other) == [HOSTED]
    assert mine.path.read_bytes() == before and trust_roots(mine) == [LOCAL]


@pytest.mark.skipif(not os.environ.get("CAPSULE_ENGINE"), reason="CAPSULE_ENGINE names the evaluator")
def test_a_pack_trusting_the_runs_witness_still_admits_after_another_compile(work):
    """The #531 failure itself: the same card and input, GO before and after the other compile, never LIMIT on
    ``card-witnessed``."""
    mine = compiled(LOCAL, work)
    now = datetime(2026, 11, 25, tzinfo=timezone.utc)

    def decide() -> dict:
        d = buyer.inputs(buyer.Evidence("alder", card=card()), 1000, buyer.Own(), now)
        d["card"].update(witness=LOCAL, first_checkpoint_at="2026-11-24T00:00:00Z", latest_checkpoint_at="2026-11-24T23:00:00Z")
        return buyer.pt.decide(mine.path, d)

    assert decide()["verdict"] == "GO"
    compiled(HOSTED, work)
    got = decide()
    assert got["verdict"] == "GO", [r["row"] for r in got["rows"] if r.get("result") == "fail"]


def test_a_process_that_ends_removes_only_its_own_folders(work):
    """A long-running run's pack outlives another process that compiled the same version and ended."""
    mine = compiled(LOCAL, work)
    code = ("import sys, pack; p = pack.compile_source(open(sys.argv[1]).read(), sys.argv[2], pack.Path(sys.argv[3])); "
            "print(p.path)")
    src = work / "theirs.yaml"
    src.write_text(packs.source_path().read_text().replace(HOSTED, "cd" * 32))
    done = subprocess.run([sys.executable, "-c", code, str(src), packs.version_of(src.read_text()), str(work)], cwd=HERE,
                          capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=120,
                          env={**os.environ, "PYTHONPATH": str(HERE)})
    assert done.returncode == 0, done.stderr
    theirs = Path(done.stdout.strip().splitlines()[-1])
    assert theirs != mine.path and not theirs.parent.exists(), "the ended process's folder is gone"
    assert trust_roots(mine) == [LOCAL], "this process's pack is still there"


def test_a_refused_pack_leaves_no_folder_behind(work):
    with pytest.raises(packs.PackError):
        packs.compile_source("not: a pack\n", "9.9.9", work)
    assert not [p for p in work.glob("v9.9.9-*")]


@pytest.mark.skipif(not hasattr(os, "fork"), reason="needs os.fork")
def test_a_forked_child_that_ends_leaves_its_parents_folders(work):
    mine = compiled(LOCAL, work)
    pid = os.fork()
    if pid == 0:  # the child ends: the exit hooks it inherited run, then it leaves without pytest's cleanup
        atexit._run_exitfuncs()
        os._exit(0)
    _, status = os.waitpid(pid, 0)
    assert status == 0 and trust_roots(mine) == [LOCAL]
    assert os.access(os.environ["ARD_VIEWER_WORDS"], os.X_OK), "the child removed the words command of its parent (#3222)"
