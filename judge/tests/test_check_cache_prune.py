"""scripts/skills-check.sh's dependency cache pruning (evidencebook-skills#988): src/ checkouts and bin/ binaries no run has
used for 3 days are removed, never one a live run has taken, one being filled, or anything through a symlink; past the size
cap the least recently used go too. And the work folders of killed runs, which the next run removes (scripts/run-tmp.py;
evidencebook#2724).

Needs bash 4.4 or later first on PATH, as check.sh itself does.

    python3 -m unittest tests.test_check_cache_prune
"""
import fcntl
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import time
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from test_check_sh import ROOT, Stubbed  # noqa: E402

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
    use_entry modfile/aaa-bbb-ccc
    checkout repo ref >"$OUT/taken"
    gobuild . tool ref ./pkg >>"$OUT/taken"
  fi
  echo "$tmp" >"$OUT/runner-tmp"
  : >"$OUT/job-done"
  [[ -z "${HOLD:-}" ]] || wait_release
  [[ -z "${ORPHAN:-}" ]] || { wait_release >/dev/null 2>&1 & }
}
"""

    def setUp(self):
        super().setUp()
        self.deps = self.dir / "deps"
        self.env.pop("ASG_GATE_TICKET", None)  # these tests may themselves run under the gate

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
        others = [self.deps / name / "x" for name in ("venv", "viewer-main", "release")]
        for other in others:
            other.mkdir(parents=True)
            age(other, OLD)
        run = self.run_check()
        self.assert_gone(src, out)
        self.assert_kept(*others)
        for path in (src, out):
            self.assertIn(f"check.sh: pruned {path} (unused for 3 days)", run.stdout)

    def seed_modfile(self, key, seconds):
        """A modfile entry with its viewer worktree and commit note, last used SECONDS ago."""
        parts = [self.deps / "modfile" / name for name in (key, f"{key}.viewer", f"{key}.viewer.commit")]
        for part in parts[:2]:
            part.mkdir(parents=True)
            (part / "file").write_text("x")
        parts[2].write_text("commit\n")
        for part in parts:
            age(part, seconds)
        return parts

    def test_an_unused_modfile_goes_with_its_viewer_worktree(self):
        old, recent = self.seed_modfile("aaa-bbb-ccc", 7 * 3600), self.seed_modfile("ddd-eee-fff", 3600)
        run = self.run_check()
        self.assert_gone(*old)
        self.assert_kept(*recent)
        self.assertIn(f"check.sh: pruned {old[0]} (unused for 6 hours)", run.stdout)

    def test_a_modfile_a_live_run_has_taken_is_kept(self):
        self.seed(RECENT)  # what the job's checkout and gobuild take
        parts = self.seed_modfile("aaa-bbb-ccc", 3600)
        self.start(TAKE="1", HOLD="1")
        self.wait_for(self.dir / "job-done")
        for part in parts:
            age(part, 7 * 3600)
        self.run_check()
        self.assert_kept(*parts)

    def worktree(self, repo, tree):
        git = ["git", "-C", str(repo), "-c", "user.name=t", "-c", "user.email=t@example.invalid"]
        repo.mkdir(parents=True)
        for args in (["init", "-q"], ["commit", "-q", "--allow-empty", "--no-gpg-sign", "-m", "x"],
                     ["worktree", "add", "-q", "--detach", str(tree)]):
            subprocess.run(git + args, check=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=30)
        return repo / ".git" / "worktrees" / tree.name

    def test_a_pruned_viewer_worktree_is_forgotten_by_its_source_and_no_other(self):
        ours, theirs = self.seed_modfile("aaa-bbb-ccc", 0), self.seed_modfile("ddd-eee-fff", 0)
        for parts in (ours, theirs):
            shutil.rmtree(parts[1])
        mine = self.worktree(self.deps / "src" / "viewer@ref", ours[1])
        outside = self.worktree(self.dir / "someone-elses", theirs[1])
        for part in ours + theirs:
            age(part, 7 * 3600)
        self.run_check()
        self.assert_gone(*ours, *theirs, mine)
        self.assert_kept(outside)

    def test_a_registration_under_a_linked_src_or_pointing_elsewhere_stays(self):
        linked = self.seed_modfile("aaa-bbb-ccc", 0)
        shutil.rmtree(linked[1])
        (self.dir / "elsewhere").mkdir()
        self.deps.mkdir(exist_ok=True)
        (self.deps / "src").symlink_to(self.dir / "elsewhere")
        outside = self.worktree(self.dir / "elsewhere" / "viewer@ref", linked[1])
        for part in linked:
            age(part, 7 * 3600)
        self.run_check()
        self.assert_gone(*linked)
        self.assert_kept(outside)
        (self.deps / "src").unlink()
        stale = self.seed_modfile("ddd-eee-fff", 0)
        shutil.rmtree(stale[1])
        mine = self.worktree(self.deps / "src" / "viewer@ref", stale[1])
        (mine / "gitdir").write_text(f"{self.dir / 'another-tree' / '.git'}\n")  # reused for another tree
        for part in stale:
            age(part, 7 * 3600)
        self.run_check()
        self.assert_gone(*stale)
        self.assert_kept(mine)

    def test_a_removal_stopped_midway_leaves_no_finished_stamp(self):
        modfile, viewer, stamp = self.seed_modfile("aaa-bbb-ccc", 7 * 3600)
        stuck = viewer / "stuck"
        stuck.mkdir()
        (stuck / "file").write_text("x")
        stuck.chmod(0o500)
        self.addCleanup(lambda: stuck.exists() and stuck.chmod(0o700))
        age(viewer, 7 * 3600)
        run = self.run_check()
        self.assertIn("could not prune", run.stderr)
        self.assert_gone(modfile, stamp)
        self.assert_kept(viewer)

    def test_the_size_cap_takes_a_recent_modfile_too(self):
        parts = self.seed_modfile("aaa-bbb-ccc", 3600)
        (parts[1] / "big").write_bytes(os.urandom(3 << 20))
        age(parts[1], 3600)
        self.run_check(CHECK_CACHE_MB="1")
        self.assert_gone(*parts)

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

    def test_a_gated_runs_prune_runs_outside_its_process_group(self):
        src, out = self.seed(OLD)
        log = self.deps / "prune.log"
        with open(self.deps / ".lock", "a") as lock:  # holds the prune back until the run has ended
            fcntl.flock(lock, fcntl.LOCK_EX)
            proc = subprocess.Popen([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo,
                                    env={**self.env, "ASG_GATE_TICKET": "1"}, stdout=subprocess.PIPE,
                                    stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL, text=True, start_new_session=True)
            said, _ = proc.communicate(timeout=60)
            self.assertEqual(proc.returncode, 0, said)
            self.assertIn(f"check.sh: the cache is pruned after this run (log: {log})", said)
            with self.assertRaises(ProcessLookupError):  # what the gate asks before it frees the run's place
                os.killpg(proc.pid, 0)
            self.assert_kept(src / ".pinned", out)
        deadline = time.monotonic() + 30
        while src.exists() or out.exists():
            self.assertLess(time.monotonic(), deadline, log.read_text())
            time.sleep(0.05)
        self.wait_for(log)
        while f"pruned {out}" not in log.read_text():
            self.assertLess(time.monotonic(), deadline, log.read_text())
            time.sleep(0.05)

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
        self.run_check(ASG_GATE_TICKET="1")
        self.assertFalse((away / "prune.log").exists(), "a gated run wrote its log through the link")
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

    def grow(self, path, kib, seconds):
        """Give the seeded entry PATH KIB of content and a last use SECONDS ago."""
        (path / "blob" if path.is_dir() else path).write_bytes(os.urandom(kib << 10))
        age(path, seconds)

    def test_over_the_size_cap_the_least_recently_used_go_first(self):
        src, out = self.seed(RECENT)
        self.grow(src, 3072, 7200)
        self.grow(out, 3072, 3600)
        run = self.run_check(CHECK_CACHE_MB="4")
        self.assert_gone(src)
        self.assert_kept(out)
        self.assertIn(f"check.sh: pruned {src} (the cache was over 4 MB)", run.stdout)

    def test_under_the_size_cap_nothing_recent_goes(self):
        src, out = self.seed(RECENT)
        self.grow(src, 1024, 7200)
        self.run_check(CHECK_CACHE_MB="64")
        self.assert_kept(src / ".pinned", out)

    def test_the_size_cap_never_removes_what_a_live_run_has_taken(self):
        src, out = self.seed(RECENT)
        self.grow(src, 3072, RECENT)
        reader = self.start(TAKE="1", HOLD="1")
        self.wait_for(self.dir / "job-done")
        run = self.run_check(CHECK_CACHE_MB="1")
        self.assert_kept(src / ".pinned", out)
        self.assertIn("over 1 MB: the rest is in use or not pruned", run.stdout)
        (self.dir / "release").touch()
        log, _ = reader.communicate(timeout=60)
        self.assertEqual(reader.returncode, 0, log)

    def test_a_cap_that_is_no_number_is_refused(self):
        run = subprocess.run([str(self.repo / "scripts" / "skills-check.sh")], cwd=self.repo,
                             env={**self.env, "CHECK_CACHE_MB": "40G"}, capture_output=True, text=True,
                             stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 2, run.stdout + run.stderr)
        self.assertIn("CHECK_CACHE_MB must be a number", run.stderr)

    def test_the_sweep_reads_only_the_checks_own_folder(self):
        def leftover(parent):  # as a killed run leaves it: a lease no process holds
            folder = pathlib.Path(tempfile.mkdtemp(prefix="left.", dir=parent))
            (folder / ".eb-run-lease").write_text("")
            self.addCleanup(shutil.rmtree, folder, True)
            return folder

        self.run_check()
        parent = pathlib.Path((self.dir / "runner-tmp").read_text().strip()).parent
        self.assertEqual(parent.name, f"ebck-{os.getuid()}")
        parent.mkdir(mode=0o700, exist_ok=True)  # removed with the run that left it empty
        mine, other = leftover(parent), leftover(parent.parent)
        self.run_check()
        self.assert_gone(mine)
        self.assert_kept(other / ".eb-run-lease")  # outside the check's folder: never looked at

    def test_a_run_that_ends_leaves_nothing_in_the_temp_folder(self):
        root = self.dir / "temp-root"  # as on Linux, where mktemp follows TMPDIR: a stand-in, for macOS too
        stand_in = self.dir / "stand-in" / "mktemp"
        root.mkdir()
        stand_in.parent.mkdir()
        stand_in.write_text(f'#!/bin/sh\n[ "$1" = -du ] && {{ echo "{root}/probe"; exit 0; }}\nexec {shutil.which("mktemp")} "$@"\n')
        stand_in.chmod(0o755)
        self.run_check(PATH=f"{stand_in.parent}{os.pathsep}{self.env['PATH']}")
        self.assertEqual(pathlib.Path((self.dir / "runner-tmp").read_text().strip()).parent.parent, root)
        self.assertEqual(list(root.iterdir()), [], "the run left something behind")

    def test_the_next_run_removes_a_killed_runs_work_folder_and_not_a_live_runs(self):
        killed = self.start(HOLD="1")
        self.wait_for(self.dir / "job-done")
        folder = pathlib.Path((self.dir / "runner-tmp").read_text().strip())
        self.addCleanup(shutil.rmtree, folder, True)
        self.run_check()
        self.assert_kept(folder / ".eb-run-lease")  # its run is live
        killed.kill()
        (self.dir / "release").touch()  # ends the job the killed runner leaves, which holds the lease too
        killed.communicate(timeout=60)
        deadline = time.monotonic() + 30
        while folder.exists():
            self.assertLess(time.monotonic(), deadline, f"{folder} was kept after its run was killed")
            self.run_check()


class PrePushSweep(unittest.TestCase):
    """scripts/pre-push.sh, in a repository with nothing changed and so no step, still removes a gone run's folder."""

    def test_it_removes_a_gone_runs_marked_folder(self):
        repo = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, repo, True)
        for name in ("scripts/pre-push.sh", "scripts/run-tmp.py", "scripts/go-test-reads.py", ".github/scripts/race-packages.sh"):
            (repo / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / name, repo / name)
        for module in ("test/interop", "plugin/go", "deal/go", "report/go"):  # race-packages.sh looks into each
            (repo / module).mkdir(parents=True)
            (repo / module / "go.mod").write_text(f"module example.invalid/{module}\n")
            (repo / module / "a.go").write_text("package a\n")
        git = ["git", "-C", str(repo), "-c", "user.name=t", "-c", "user.email=t@example.invalid"]
        for args in (["init", "-q"], ["add", "-A"], ["commit", "-q", "--no-gpg-sign", "-m", "x"],
                     ["update-ref", "refs/remotes/origin/main", "HEAD"]):
            subprocess.run(git + args, check=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=30)
        # A temp root of this test's own, so that no other run's sweep reaches the folder first: macOS mktemp ignores
        # TMPDIR, so a stand-in on PATH makes the script's folder there.
        aside = pathlib.Path(tempfile.mkdtemp())  # outside the checkout, which must stay clean
        self.addCleanup(shutil.rmtree, aside, True)
        root = aside / "temp-root"
        dead = root / f"ebck-{os.getuid()}" / "gone"
        dead.mkdir(parents=True)
        (dead / ".eb-run-lease").write_text("a check run holds this folder\n")
        stand_in = aside / "stand-in" / "mktemp"
        stand_in.parent.mkdir()
        stand_in.write_text(f'#!/bin/sh\n[ "$1" = -du ] && {{ echo "{root}/probe"; exit 0; }}\nexec {shutil.which("mktemp")} "$@"\n')
        stand_in.chmod(0o755)
        env = {k: v for k, v in os.environ.items() if not k.startswith(("PRE_PUSH_", "ASG_CHECK_", "GIT_"))}
        env["PATH"] = f"{stand_in.parent}{os.pathsep}{env['PATH']}"
        run = subprocess.run(["bash", str(repo / "scripts" / "pre-push.sh")], cwd=repo, env=env, capture_output=True,
                             text=True, stdin=subprocess.DEVNULL, timeout=60)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)
        self.assertFalse(dead.exists(), run.stdout + run.stderr)
        self.assertIn(f"{dead.name}, left by a run that is gone", run.stdout)
        self.assertNotIn("not swept", run.stderr)
        self.assertEqual(list(root.iterdir()), [], "the run left its own folder")


class Sweep(unittest.TestCase):
    """run-tmp.py sweep over a root of its own."""

    def setUp(self):
        self.root = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root, True)

    def folder(self, name, lease=True):
        d = self.root / name
        (d / "sub").mkdir(parents=True)
        (d / "sub" / "file").write_text("x")
        if lease:
            (d / ".eb-run-lease").write_text("a check run holds this folder\n")
        return d

    def sweep(self):
        return subprocess.run([sys.executable, str(ROOT / "scripts" / "run-tmp.py"), "sweep", str(self.root)],
                              capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=30, check=True)

    def test_only_a_marked_folder_nobody_holds_is_removed(self):
        dead, live, unmarked = self.folder("dead"), self.folder("live"), self.folder("unmarked", lease=False)
        (dead / "sub").chmod(0o500)  # as a Go module cache is written
        (dead / "link").symlink_to(unmarked)
        (self.root / "linked").symlink_to(unmarked)
        (self.root / "a-file").write_text("x")
        with open(live / ".eb-run-lease") as held:
            fcntl.flock(held, fcntl.LOCK_EX)
            run = self.sweep()
        self.assertFalse(dead.exists(), run.stderr)
        for kept in (live / "sub" / "file", unmarked / "sub" / "file", self.root / "linked", self.root / "a-file"):
            self.assertTrue(os.path.lexists(kept), f"{kept} was removed")
        self.assertEqual(run.stdout, f"removed {dead}, left by a run that is gone\n")

    def test_a_lease_that_is_no_file_marks_nothing_and_the_sweep_goes_on(self):
        odd = self.folder("odd", lease=False)
        (odd / ".eb-run-lease").mkdir()
        dead = [self.folder(f"dead{i}") for i in range(4)]  # whichever order the root is listed in, some follow it
        self.sweep()
        self.assertTrue((odd / "sub" / "file").exists())
        self.assertEqual([d for d in dead if d.exists()], [])

    def test_a_lease_that_is_a_symlink_marks_nothing(self):
        other, aim = self.folder("other"), self.folder("aim", lease=False)
        (aim / ".eb-run-lease").symlink_to(other / ".eb-run-lease")
        with open(other / ".eb-run-lease") as held:
            fcntl.flock(held, fcntl.LOCK_EX)
            self.sweep()
        self.assertTrue((aim / "sub" / "file").exists())


if __name__ == "__main__":
    unittest.main()
