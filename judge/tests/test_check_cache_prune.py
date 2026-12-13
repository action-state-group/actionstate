"""scripts/skills-check.sh's dependency cache pruning (evidencebook-skills#988): src/ checkouts and bin/ binaries no run has
used for 3 days are removed, never one a live run has taken, one being filled, or anything through a symlink.

Needs bash 4.4 or later first on PATH, as check.sh itself does.

    python3 -m unittest tests.test_check_cache_prune
"""
import fcntl
import os
import pathlib
import subprocess
import sys
import time
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from test_check_sh import Stubbed  # noqa: E402

OLD = 4 * 86400
RECENT = 2 * 86400


def age(path, seconds):
    t = time.time() - seconds
    os.utime(path, (t, t), follow_symlinks=False)


class Prune(Stubbed):
    # Every job passes at once but unit, which can take the two entries through check.sh's own checkout and gobuild
    # (TAKE), then wait for the test (HOLD), or leave a process behind that outlives the run (ORPHAN). Both waits end
    # by themselves after 60 seconds.
    STUBS = r"""
for j in "${jobs[@]}"; do eval "job_${j//-/_}() { :; }"; done
wait_release() { local end=$((SECONDS + 60)); while [[ ! -e "$OUT/release" ]] && ((SECONDS < end)); do sleep 0.1; done; }
job_unit() {
  if [[ -n "${TAKE:-}" ]]; then
    checkout repo ref >"$OUT/taken"
    gobuild . tool ref ./pkg >>"$OUT/taken"
  fi
  : >"$OUT/job-done"
  [[ -z "${HOLD:-}" ]] || wait_release
  [[ -z "${ORPHAN:-}" ]] || { wait_release >/dev/null 2>&1 & }
}
"""

    def setUp(self):
        super().setUp()
        self.deps = self.dir / "deps"

    def seed(self, seconds, root=None):
        """A complete src/ checkout and bin/ binary, last used SECONDS ago."""
        root = root or self.deps
        src, out = root / "src" / "repo@ref", root / "bin" / "tool@ref"
        src.mkdir(parents=True)
        (src / ".pinned").write_text("ref\n")
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text("built once\n")
        out.chmod(0o755)
        age(src, seconds)
        age(out, seconds)
        return src, out

    def run_check(self, **env):
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo, env={**self.env, **env},
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        return run

    def start(self, **env):
        proc = subprocess.Popen([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo, env={**self.env, **env},
                                stdout=subprocess.PIPE, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL, text=True)

        def stop():
            (self.dir / "release").touch()
            if proc.poll() is None:
                proc.terminate()
            proc.communicate(timeout=60)
        self.addCleanup(stop)
        return proc

    def wait_for(self, path):
        deadline = time.monotonic() + 30
        while not path.exists():
            self.assertLess(time.monotonic(), deadline, f"{path} never appeared")
            time.sleep(0.05)

    def assert_kept(self, *paths):
        for path in paths:
            self.assertTrue(os.path.lexists(path), f"{path} was removed")

    def assert_gone(self, *paths):
        for path in paths:
            self.assertFalse(os.path.lexists(path), f"{path} was kept")

    def test_an_old_entry_is_removed_and_logged(self):
        src, out = self.seed(OLD)
        others = [self.deps / name / "x" for name in ("venv", "modfile", "viewer-main", "release")]
        for other in others:
            other.mkdir(parents=True)
            age(other, OLD)
        run = self.run_check()
        self.assert_gone(src, out)
        self.assert_kept(*others)
        for path in (src, out):
            self.assertIn(f"check.sh: pruned {path} (unused for 3 days)", run.stdout)

    def test_a_recent_entry_is_kept(self):
        src, out = self.seed(RECENT)
        run = self.run_check()
        self.assert_kept(src / ".pinned", out)
        self.assertNotIn("pruned", run.stdout)

    def test_reusing_an_entry_makes_it_recent_without_filling_it_again(self):
        src, out = self.seed(OLD)
        self.run_check(TAKE="1")
        self.assertEqual((self.dir / "taken").read_text().splitlines(), [str(src), str(out)])
        self.assertEqual(out.read_text(), "built once\n")
        for path in (src, out):
            self.assertLess(time.time() - path.stat().st_mtime, 60, path)
        self.run_check()  # the run that took them has ended: they stay for their new age alone
        self.assert_kept(src / ".pinned", out)

    def test_an_entry_being_filled_under_the_fill_lock_is_left_alone(self):
        self.deps.mkdir()
        with open(self.deps / ".lock", "a") as lock:  # another run, filling
            fcntl.flock(lock, fcntl.LOCK_EX)
            src, partial = self.deps / "src" / "repo@ref", self.deps / "bin" / "tool@ref.partial"
            src.mkdir(parents=True)
            partial.parent.mkdir()
            partial.write_text("half\n")
            age(src, OLD)
            age(partial, OLD)
            proc = self.start()
            self.wait_for(self.dir / "job-done")
            with self.assertRaises(subprocess.TimeoutExpired):  # its prune waits for the lock
                proc.wait(timeout=2)
            self.assert_kept(src, partial)
            (src / ".pinned").write_text("ref\n")  # the fill ends
            out = self.deps / "bin" / "tool@ref"
            partial.rename(out)
            os.utime(out)
        proc.communicate(timeout=60)
        self.assertEqual(proc.returncode, 0)
        self.assert_kept(src / ".pinned", out)

    def test_taking_a_filled_entry_does_not_wait_for_the_fill_lock(self):
        src, out = self.seed(RECENT)
        with open(self.deps / ".lock", "a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            proc = self.start(TAKE="1")
            self.wait_for(self.dir / "job-done")
            self.assertEqual((self.dir / "taken").read_text().splitlines(), [str(src), str(out)])
        log, _ = proc.communicate(timeout=60)
        self.assertEqual(proc.returncode, 0, log)

    def test_a_lock_that_cannot_be_taken_leaves_the_checks_result(self):
        src, out = self.seed(OLD)
        (self.deps / ".lock").mkdir()
        run = self.run_check()
        self.assert_kept(src / ".pinned", out)
        self.assertIn("check.sh: the cache was not pruned", run.stderr)
        self.assertIn("check.sh: all jobs passed", run.stdout)

    def test_the_file_system_root_is_refused_as_the_cache(self):
        for root in ("/", "///", "/./", "/..", "/tmp/../.."):
            self.env["CHECK_DEPS"] = root
            run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo, env=self.env,
                                 capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=60)
            self.assertEqual(run.returncode, 2, root)
            self.assertIn("the cache cannot be /", run.stderr)

    def test_an_entry_a_live_run_has_taken_survives_another_runs_prune(self):
        src, out = self.seed(RECENT)
        reader = self.start(TAKE="1", HOLD="1")
        self.wait_for(self.dir / "job-done")
        age(src, OLD)  # old by its mtime, so only the reader's lease protects it
        age(out, OLD)
        self.run_check()
        self.assert_kept(src / ".pinned", out)
        (self.dir / "release").touch()
        log, _ = reader.communicate(timeout=60)
        self.assertEqual(reader.returncode, 0, log)
        age(src, OLD)
        age(out, OLD)
        self.run_check()
        self.assert_gone(src, out)

    def test_a_process_that_outlives_its_run_still_protects_what_the_run_took(self):
        src, out = self.seed(RECENT)
        self.addCleanup((self.dir / "release").touch)
        self.run_check(TAKE="1", ORPHAN="1")
        age(src, OLD)
        age(out, OLD)
        self.run_check()
        self.assert_kept(src / ".pinned", out)
        (self.dir / "release").touch()
        deadline = time.monotonic() + 30
        while src.exists():
            self.assertLess(time.monotonic(), deadline, "kept after the orphan ended")
            self.run_check()
        self.assert_gone(src, out)

    def test_a_lease_that_cannot_be_read_stops_the_prune(self):
        src, out = self.seed(OLD)
        (self.deps / "runs" / "unreadable").mkdir(parents=True)
        run = self.run_check()
        self.assert_kept(src / ".pinned", out)
        self.assertIn("check.sh: the cache was not pruned", run.stderr)

    def test_an_ended_runs_old_lease_is_removed(self):
        lease = self.deps / "runs" / "run.ended"
        lease.parent.mkdir(parents=True)
        lease.write_text("src/repo@ref\n")
        age(lease, OLD)
        src, out = self.seed(OLD)
        self.run_check()
        self.assert_gone(lease, src, out)

    def outside(self):
        """Old entries outside the cache, for symlinks to point at."""
        away = self.dir / "outside"
        return away, self.seed(OLD, away)

    def test_a_symlinked_entry_and_a_symlink_inside_a_checkout_are_not_followed(self):
        away, (target, binary) = self.outside()
        src, out = self.seed(OLD)
        (src / "link").symlink_to(target)
        age(src, OLD)
        links = [self.deps / "src" / "linked@ref", self.deps / "bin" / "linked@ref"]
        links[0].symlink_to(target)
        links[1].symlink_to(binary)
        for link in links:
            age(link, OLD)
        self.run_check()
        self.assert_gone(src, out)
        self.assert_kept(*links, target / ".pinned", binary)

    def assert_left_alone(self, target, binary):
        before = [p.stat().st_mtime for p in (target, binary)]
        self.run_check()
        self.assert_kept(target / ".pinned", binary)
        self.run_check(TAKE="1")  # taking an entry through the link does not touch it either
        self.assertEqual([p.stat().st_mtime for p in (target, binary)], before)

    def test_a_symlinked_src_or_bin_is_left_alone(self):
        away, (target, binary) = self.outside()
        self.deps.mkdir()
        (self.deps / "src").symlink_to(away / "src")
        (self.deps / "bin").symlink_to(away / "bin")
        self.assert_left_alone(target, binary)

    def test_a_symlinked_cache_root_is_left_alone(self):
        away, (target, binary) = self.outside()
        self.deps.symlink_to(away)
        for root in (f"{self.deps}/", f"{self.deps}/.", str(self.deps)):
            self.env["CHECK_DEPS"] = root
            self.run_check()
            self.assert_kept(target / ".pinned", binary)
        self.assertFalse((away / ".lock").exists() or (away / ".use").exists(), "the prune wrote through the link")
        self.assert_left_alone(target, binary)

    def test_a_symlinked_lock_file_stops_the_prune(self):
        src, out = self.seed(OLD)
        (self.deps / ".lock").touch()
        (self.deps / ".use").symlink_to(self.deps / ".lock")  # locking both would wait for itself for ever
        self.run_check()
        self.assert_kept(src / ".pinned", out)

    def test_a_symlinked_runs_directory_is_left_alone(self):
        away = self.dir / "outside"
        away.mkdir()
        (away / "old").write_text("not a lease\n")
        age(away / "old", OLD)
        src, out = self.seed(OLD)
        (self.deps / "runs").symlink_to(away)
        self.run_check()
        self.assert_kept(away / "old", src / ".pinned", out)


if __name__ == "__main__":
    unittest.main()
