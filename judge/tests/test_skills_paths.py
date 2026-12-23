"""A change to any single file the skills jobs read must start them (the `changes` job of .github/workflows/skills.yml).

The matcher is `.github/scripts/paths-changed.sh`; the list is the workflow's own `on.push.paths`. A file missing from
that list would let `skills result` pass without running the tests that read the file."""
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
WORKFLOW = ".github/workflows/skills.yml"

# Files outside the skills folders that a skills job reads or builds from.
READ_BY_JOBS = [
    ".github/workflows/hosted-sellers-deploy.yml",  # examples/ard/hosted/tests/test_deploy_workflow.py
    ".github/workflows/hosted-skew.yml",  # examples/ard/hosted/tests/test_skew_workflow.py
    "python/examples/goose/ctl.py",  # examples/ard/_paths.py: the demo imports the Goose reference
    "compiler/pack_compile.py",  # the hosted image copies the repository and imports the compiler
    "packs/catalog.json",
    "README.md",  # judge/tests/test_case_evaluation.py
    "scripts/run-tmp.py",  # skills-check.sh: the work folders' leases (evidencebook#2724)
    "scripts/skills-check.sh",
    "scripts/skills-requirements.txt",
    "engine/python/pyproject.toml",
    "plugin/go/go.mod",
    "deal/go/go.mod",  # the deal plugin the demo builds (evidencebook#1293)
    "report/go/go.mod",  # the book plugin the guide builds
]


class SkillsPaths(unittest.TestCase):
    def changed(self, path: str) -> str:
        out = subprocess.run(["bash", ".github/scripts/paths-changed.sh", WORKFLOW], cwd=ROOT, input=path + "\n",
                             capture_output=True, text=True, check=True)
        return out.stdout.strip()

    def test_each_file_the_jobs_read_starts_them(self):
        for path in READ_BY_JOBS:
            with self.subTest(path=path):
                self.assertEqual(self.changed(path), "true")

    def test_an_unrelated_file_does_not(self):
        self.assertEqual(self.changed("rust/evidencebook/src/lib.rs"), "false")

    def test_each_listed_file_exists(self):
        for path in READ_BY_JOBS:
            with self.subTest(path=path):
                self.assertTrue((ROOT / path).exists(), path)


if __name__ == "__main__":
    unittest.main()
