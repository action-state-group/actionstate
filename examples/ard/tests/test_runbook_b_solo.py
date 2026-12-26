# SPDX-License-Identifier: Apache-2.0
"""RUNBOOK-B-SOLO.md, the page a person follows alone (actionstate#3543), held to RUNBOOK-B.md and to one version."""
from __future__ import annotations

import re
from pathlib import Path

import pytest

ARD = Path(__file__).resolve().parents[1]
SOLO = (ARD / "RUNBOOK-B-SOLO.md").read_text()
B = (ARD / "RUNBOOK-B.md").read_text()
PASTE = SOLO.split("````text\n", 1)[1].split("\n````", 1)[0]


def _run(page: str, n: int) -> str:
    m = re.search(rf"^### Run {n}\. .*?(?=^### |^## |\Z)", page, re.M | re.S)
    assert m, f"no Run {n}"
    return m.group(0).strip()


@pytest.mark.parametrize("n", range(1, 18))
def test_each_run_reads_as_in_runbook_b(n):
    assert _run(SOLO, n) == _run(B, n)


def test_the_page_names_one_full_commit_everywhere():
    named = set(re.findall(r"\b[0-9a-f]{40}\b", SOLO))
    assert len(named) == 1, named  # a short SHA in a ref variable is read as a branch name
    (sha,) = named
    assert f"ARD_SKILLS_REF={sha}" in PASTE and f"ARD_EVIDENCEBOOK_REF={sha}" in PASTE and f"/{sha}/examples/ard/setup.sh" in PASTE


def test_the_paste_uses_its_own_data_folder_scenario_b_and_the_simulated_rail():
    # ARD_DEMO_DIR is the default: open-windows.py does not hand it to the windows, which would read ~/ard-demo anyway
    for word in ("ARD_DEMO_DIR=$HOME/ard-demo ", "ARD_HOME=$HOME/ard-solo-home ", "ARD_ACP_PREFIX=$HOME/ard-demo/acp ",
                 "ARD_SCENARIO=b", "ARD_MAIN_RESOLVED=1"):
        assert word in PASTE
    for command in (r"demo\.py seed", r"open-windows\.py"):
        lines = [line for line in PASTE.splitlines() if re.search(command, line)]
        assert lines and all("--rail fake" in line for line in lines), lines


def test_the_paste_asks_for_no_secret():
    assert "Never ask me for a password, key or token" in PASTE
    assert "Type nothing into Goose" in PASTE
