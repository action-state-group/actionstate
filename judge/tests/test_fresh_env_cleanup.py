"""Runs judge/tests/test_fresh_env_cleanup.sh so the unit-test discovery (fast.yml, scripts/skills-check.sh) covers it (#594)."""
import pathlib
import shutil
import subprocess
import unittest

HERE = pathlib.Path(__file__).resolve().parent


class FreshEnvCleanup(unittest.TestCase):
    @unittest.skipUnless(shutil.which("bash") and shutil.which("git"), "needs bash and git")
    def test_every_exit_path_removes_the_work_folder(self):
        r = subprocess.run(["bash", str(HERE / "test_fresh_env_cleanup.sh")], capture_output=True, text=True, timeout=600)
        self.assertEqual(r.returncode, 0, r.stdout + r.stderr)


if __name__ == "__main__":
    unittest.main()
