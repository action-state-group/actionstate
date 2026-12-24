"""quickstart_guide.sh --main in CI builds from the checked-out commit, not the latest main (actionstate#3246)."""

from __future__ import annotations

import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

GUIDE = Path(__file__).with_name("quickstart_guide.sh")
BLOCK = re.search(r"# BEGIN CI main source.*?# END CI main source\n", GUIDE.read_text(), re.S).group(0)


def git(cwd: Path, *args: str) -> str:
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-C", str(cwd), *args],
                          check=True, capture_output=True, text=True).stdout.strip()


class CIMainSource(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)
        origin = self.tmp / "origin"
        origin.mkdir()
        git(origin, "init", "-q", "-b", "main")
        git(origin, "commit", "-q", "--allow-empty", "-m", "one")
        git(origin, "commit", "-q", "--allow-empty", "-m", "two")
        # CI's checkout: shallow, at a commit that is on no branch of the origin.
        self.repo = self.tmp / "repo"
        subprocess.run(["git", "clone", "-q", "--depth", "1", origin.as_uri(), str(self.repo)], check=True)
        git(self.repo, "commit", "-q", "--allow-empty", "-m", "the pull request's merge commit")

    def org_url(self, main: int, **env: str) -> str:
        work = Path(tempfile.mkdtemp(dir=self.tmp))
        script = f'set -euo pipefail\nMAIN={main} REPO="{self.repo}" work="{work}"\n{BLOCK}echo "${{QUICKSTART_ORG_URL:-}}"\n'
        clean = {k: v for k, v in os.environ.items() if k not in ("CI", "QUICKSTART_ORG_URL")}
        run = subprocess.run(["bash", "-c", script], check=True, capture_output=True, text=True, env={**clean, **env})
        return run.stdout.strip()

    def test_ci_builds_from_the_checked_out_commit(self) -> None:
        url = self.org_url(1, CI="true")
        cloned = self.tmp / "cloned"
        subprocess.run(["git", "clone", "-q", f"{url}/evidencebook", str(cloned)], check=True)
        self.assertEqual(git(cloned, "rev-parse", "origin/main"), git(self.repo, "rev-parse", "HEAD"))

    def test_outside_ci_or_without_main_setup_keeps_its_own_source(self) -> None:
        self.assertEqual(self.org_url(1), "")
        self.assertEqual(self.org_url(0, CI="true"), "")
        self.assertEqual(self.org_url(1, CI="true", QUICKSTART_ORG_URL="https://example.invalid"), "https://example.invalid")


if __name__ == "__main__":
    unittest.main()
