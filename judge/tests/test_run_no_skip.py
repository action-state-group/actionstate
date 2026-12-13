"""judge/tests/run_no_skip.py: a test that did not really run fails the run (evidencebook-skills#851)."""
import pathlib
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest

RUNNER = pathlib.Path(__file__).resolve().parent / "run_no_skip.py"

SAMPLE = textwrap.dedent("""
    import unittest

    class Passes(unittest.TestCase):
        def test_ok(self):
            pass

    class Skips(unittest.TestCase):
        @unittest.skip("no capsulectl")
        def test_skipped(self):
            pass

    class SubTestSkips(unittest.TestCase):
        def test_sub(self):
            with self.subTest(n=1):
                self.skipTest("no jevals")

    class Empty(unittest.TestCase):
        pass

    class ExpectedFailure(unittest.TestCase):
        @unittest.expectedFailure
        def test_xfail(self):
            self.fail()

    class UnexpectedSuccess(unittest.TestCase):
        @unittest.expectedFailure
        def test_xpass(self):
            pass

    class Fails(unittest.TestCase):
        def test_fail(self):
            self.fail("broken")
""")


class RunNoSkip(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="run-no-skip-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        (self.tmp / "sample_mod.py").write_text(SAMPLE)

    def run_names(self, *classes):
        names = [f"sample_mod.{c}" for c in classes]
        return subprocess.run([sys.executable, str(RUNNER), *names], cwd=self.tmp, capture_output=True, text=True,
                              env={"PYTHONPATH": str(self.tmp), "PATH": ""})

    def test_tests_that_all_pass_pass(self):
        r = self.run_names("Passes")
        self.assertEqual(r.returncode, 0, r.stderr)

    def test_each_way_of_not_really_running_fails(self):
        for cls, says in [("Skips", "skipped: sample_mod.Skips.test_skipped: no capsulectl"),
                          ("SubTestSkips", "skipped:"),
                          ("ExpectedFailure", "expected failure: sample_mod.ExpectedFailure.test_xfail"),
                          ("UnexpectedSuccess", "unexpected success: sample_mod.UnexpectedSuccess.test_xpass"),
                          ("Fails", "a test failed or errored")]:
            with self.subTest(cls=cls):
                r = self.run_names("Passes", cls)
                self.assertEqual(r.returncode, 1, r.stderr)
                self.assertIn(says, r.stderr)

    def test_an_empty_class_fails_though_another_passes(self):
        r = self.run_names("Passes", "Empty")
        self.assertEqual(r.returncode, 1, r.stderr)
        self.assertIn("no test in sample_mod.Empty", r.stderr)

    def test_a_missing_name_fails(self):
        r = self.run_names("Passes", "Gone")
        self.assertNotEqual(r.returncode, 0, r.stderr)

    def test_no_names_is_a_usage_error(self):
        r = subprocess.run([sys.executable, str(RUNNER)], capture_output=True, text=True)
        self.assertEqual(r.returncode, 2)


if __name__ == "__main__":
    unittest.main()
