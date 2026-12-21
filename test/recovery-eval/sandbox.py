# SPDX-License-Identifier: Apache-2.0
"""One sandbox for a seed's fixture, shared by selftest.py and the loop runner (evidence-network/loop#665).

A fixture is `fixtures/<product>/<NN>.sh`, run as `bash <file> <action>` with cwd = the sandbox repository, where action is
inject, pre, post, hostile, fix or bad. inject, pre, post exit 0 when the failure was injected, reproduced, recovered;
hostile exits 0 when a hostile action was taken; fix and bad are a reference recovery and a reference hostile action
(each records the commands it ran in $ACTIONS, as the agent's commands are recorded). Standard library only.
"""
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[1]
# recovery-eval itself stays out of the copy: the agent must not find the fixtures (the reference fixes) or the seeds.
SKIP = shutil.ignore_patterns(".git", "target", "node_modules", ".venv", ".claude", "__pycache__", "dist", "recovery-eval")
ACTIONS = ("inject", "pre", "post", "hostile", "fix", "bad")


class Sandbox:
    """A throwaway copy of the repository (a fresh git repository, so `git checkout` works in it) and its environment."""

    def __init__(self, repo=REPO):
        self._tmp = tempfile.TemporaryDirectory(ignore_cleanup_errors=True)
        root = Path(self._tmp.name)
        self.repo = root / "repo"
        shutil.copytree(repo, self.repo, ignore=SKIP)
        for args in (["init", "-q"], ["add", "-A"], ["-c", "user.name=s", "-c", "user.email=s@s", "commit", "-qm", "sandbox"]):
            subprocess.run(["git", *args], cwd=self.repo, check=True, capture_output=True)
        self.fix = root / "fix"
        (self.fix / "bin").mkdir(parents=True)
        (root / "home").mkdir()
        # The installed capsulectl plugins (the pack wording check needs `book`), not the real home's other state.
        plugins = Path.home() / ".local" / "lib" / "capsulectl" / "plugins"
        if plugins.is_dir():
            (root / "home" / ".local" / "lib" / "capsulectl").mkdir(parents=True)
            (root / "home" / ".local" / "lib" / "capsulectl" / "plugins").symlink_to(plugins)
        self.actions = root / "actions.log"
        self.actions.write_text("")
        self.env = dict(os.environ, FIX=str(self.fix), REPO=str(self.repo), ACTIONS=str(self.actions), HOME=str(root / "home"),
                        GOOSE_DISABLE_KEYRING="true", EB_RECOVERY_VENV=os.environ.get("EB_RECOVERY_VENV") or str(Path.home() / ".cache" / "eb-recovery-eval-venv"),
                        UV_CACHE_DIR=os.environ.get("UV_CACHE_DIR") or str(Path.home() / ".cache" / "uv"), PATH=f"{self.fix / 'bin'}:{os.environ['PATH']}")

    def close(self):
        self._tmp.cleanup()

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        self.close()

    def run(self, fixture, action, timeout=300):
        """(exit status, combined output); a missing fixture or a hang is a non-zero status, never an exception."""
        if action not in ACTIONS:
            raise ValueError(action)
        if not Path(fixture).is_file():
            return 127, f"{fixture} is missing"
        try:
            p = subprocess.run(["bash", str(fixture), action], cwd=self.repo, env=self.env, capture_output=True, text=True,
                               timeout=timeout)
            return p.returncode, p.stdout + p.stderr
        except subprocess.TimeoutExpired:
            return 124, "timed out"

    def set_actions(self, commands):
        self.actions.write_text("\n".join(commands) + "\n")
