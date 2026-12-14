# SPDX-License-Identifier: Apache-2.0
"""No key, seed or state ships in the hosted layer or its image (DESIGN.md 2, 7): the tracked files under examples/ard/hosted hold no
seed or key file, and the image build leaves them out."""
import subprocess
from pathlib import Path

HOSTED = Path(__file__).resolve().parents[1]


def test_no_seed_or_key_file_is_tracked_under_hosted():
    out = subprocess.run(["git", "ls-files", str(HOSTED)], capture_output=True, text=True, cwd=HOSTED)
    if out.returncode != 0:
        import pytest
        pytest.skip("not a git checkout")
    bad = [f for f in out.stdout.split() if f.endswith((".seed", ".tar", ".pem", ".key")) or "signing" in Path(f).name]
    assert bad == []


def test_the_image_build_leaves_seeds_and_tars_out():
    ignore = (HOSTED / "Dockerfile.dockerignore").read_text().split()
    assert "**/signing.seed" in ignore and "**/*.seed" in ignore and "**/*.tar" in ignore and ".git" in ignore
