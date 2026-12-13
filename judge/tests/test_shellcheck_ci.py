"""CI jobs that run shellcheck tests: each installs the one pinned shellcheck through .github/scripts/use-shellcheck.sh
and then checks, before those tests, that it is the one they call (evidencebook-skills#1138). The runner images' own
shellcheck would let a new image turn pull requests red with no change here (#1129, #1130).

    python3 -m unittest tests.test_shellcheck_ci
"""
import os
import pathlib
import re
import subprocess
import tarfile
import tempfile
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
HELPER = ROOT / ".github" / "scripts" / "use-shellcheck.sh"
WORKFLOWS = ROOT / ".github" / "workflows"
INSTALL = "bash .github/scripts/use-shellcheck.sh"
CHECK = INSTALL + " --check"
# job -> the first step that runs its shellcheck tests
JOBS = {("skills.yml", "unit"): "python -m pytest -q -rs -n 4 --dist loadscope compiler/tests judge/tests",
        ("skills.yml", "ard-demo"): "the demo's tests",
        ("skills.yml", "macos-bash3"): "the two Bash 3 classes, a skip failing the job"}


def load(name):
    return yaml.safe_load((WORKFLOWS / name).read_text())


class WorkflowsUseThePinnedShellcheck(unittest.TestCase):
    def test_each_job_installs_and_checks_before_its_tests(self):
        for (workflow, name), tests in JOBS.items():
            with self.subTest(job=name):
                steps = load(workflow)["jobs"][name]["steps"]
                runs = [str(s.get("run", "")).strip() for s in steps]
                install, check = runs.index(INSTALL), runs.index(CHECK)
                first = next(i for i, s in enumerate(steps) if tests in (s.get("name"), str(s.get("run", "")).strip()))
                self.assertTrue(install < check < first, (install, check, first))

    def test_ard_demo_tests_need_the_check_to_pass(self):
        steps = {s.get("name"): s for s in load("skills.yml")["jobs"]["ard-demo"]["steps"]}
        install, check = steps["install the pinned shellcheck"], steps["the shellcheck the tests call"]
        for step in (install, check):  # the local leg only, even after a failed countersigner install
            self.assertIn("matrix.witness == 'local' && !cancelled()", step["if"])
        self.assertIn(f"steps.{install['id']}.outcome == 'success'", check["if"])
        self.assertIn(f"steps.{check['id']}.outcome == 'success'", steps["the demo's tests"]["if"])

    def test_no_workflow_holds_a_version_of_its_own(self):
        for path in WORKFLOWS.glob("*.yml"):
            self.assertNotIn("SHELLCHECK_VERSION", path.read_text(), path.name)
            self.assertNotIn("koalaman/shellcheck", path.read_text(), path.name)

    def test_tests_yml_main_push_filter_names_the_helper(self):
        doc = load("skills.yml")
        paths = (doc.get(True) or doc.get("on"))["push"]["paths"]
        self.assertIn(".github/scripts/use-shellcheck.sh", paths)


class Helper(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = pathlib.Path(tmp.name).resolve()
        self.bin, self.temp, self.path_file = self.tmp / "bin", self.tmp / "temp", self.tmp / "path"
        self.bin.mkdir()
        self.temp.mkdir()
        self.version = next(l.split("=", 1)[1] for l in HELPER.read_text().splitlines() if l.startswith("version="))

    def stub(self, name, body, where=None):
        where = where or self.bin
        where.mkdir(exist_ok=True)
        path = where / name
        path.write_text("#!/bin/sh\n" + body + "\n")
        path.chmod(0o755)

    def machine(self, system, arch):
        """A runner of this kind, whose download is a small archive holding a stand-in shellcheck."""
        self.stub("uname", f'if [ "$1" = -s ]; then echo {system}; else echo {arch}; fi')
        top = self.tmp / "src" / f"shellcheck-v{self.version}"
        top.parent.mkdir()
        self.stub("shellcheck", f"echo 'version: {self.version}'", where=top)
        archive = self.tmp / "release.tar.gz"
        with tarfile.open(archive, "w:gz") as tar:
            tar.add(top, arcname=top.name)
        self.stub("curl", f'while [ "$1" != -o ]; do shift; done; cp "{archive}" "$2"; echo "$3" > "{self.tmp}/url"')

    def run_helper(self, *args, path=()):
        env = {**os.environ, "PATH": os.pathsep.join([*map(str, path), str(self.bin), os.environ["PATH"]]),
               "RUNNER_TEMP": str(self.temp), "GITHUB_PATH": str(self.path_file)}
        return subprocess.run(["bash", str(HELPER), *args], env=env, capture_output=True, text=True)

    def test_installs_the_platforms_archive_and_the_check_passes(self):
        # the hashes are read from the helper, so an upgrade changes them in one place
        hashes = dict(re.findall(r"platform=(\S+) sha256=([0-9a-f]{64})", HELPER.read_text()))
        self.assertEqual(len(set(hashes.values())), 2, hashes)
        for system, arch, platform in (("Linux", "x86_64", "linux.x86_64"), ("Darwin", "arm64", "darwin.aarch64")):
            with self.subTest(platform=platform):
                sha = hashes[platform]
                self.setUp()
                self.machine(system, arch)
                self.stub("shasum", f'cat > "{self.tmp}/sum"')  # the stand-in archive cannot have the release's hash
                run = self.run_helper()
                self.assertEqual(run.returncode, 0, run.stderr)
                archive = f"shellcheck-v{self.version}.{platform}.tar.gz"
                self.assertEqual((self.tmp / "url").read_text().strip(),
                                 f"https://github.com/koalaman/shellcheck/releases/download/v{self.version}/{archive}")
                self.assertEqual((self.tmp / "sum").read_text(), f"{sha}  {self.temp}/{archive}\n")
                added = self.path_file.read_text().strip()
                check = self.run_helper("--check", path=[added])
                self.assertEqual(check.returncode, 0, check.stderr)
                self.assertIn(f"version: {self.version}", check.stdout)

    def test_a_wrong_checksum_installs_nothing(self):
        self.machine("Linux", "x86_64")
        run = self.run_helper()
        self.assertNotEqual(run.returncode, 0)
        self.assertFalse(self.path_file.exists())
        self.assertFalse((self.temp / f"shellcheck-v{self.version}").exists())

    def test_an_unpinned_platform_fails(self):
        self.machine("Linux", "aarch64")
        run = self.run_helper()
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("no pinned shellcheck for Linux aarch64", run.stderr)
        self.assertFalse(self.path_file.exists())

    def test_check_refuses_another_binary(self):
        self.stub("shellcheck", f"echo 'version: {self.version}'")
        run = self.run_helper("--check")
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("not " + str(self.temp), run.stderr)
        self.assertEqual(run.stdout, "", "the other binary was run")

    def test_check_refuses_another_version(self):
        pinned = self.temp / f"shellcheck-v{self.version}"
        self.stub("shellcheck", "echo 'version: 0.0.1'", where=pinned)
        run = self.run_helper("--check", path=[pinned])
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("is not version", run.stderr)


if __name__ == "__main__":
    unittest.main()
