# SPDX-License-Identifier: Apache-2.0
"""Run the named unittest tests and fail when any of them did not really run.

    python judge/tests/run_no_skip.py test_result_v0.SealedByCapsulectl test_run_case_set_sealed.RegradesSealed

The sealed Result tests skip themselves without a real capsulectl (CAPSULECTL, CAPSULECTL_PLUGIN_ROOTS) or
jevals, and unittest counts a skip as a pass. CI and scripts/skills-check.sh run them through this, so a missing
binary, plugin or package fails the job instead of passing it silently (evidencebook-skills#851).
Exits non-zero on a failure, an error, a skip (a skipped subTest included), an expected failure, an unexpected
success, or a name that holds no test.
"""
import pathlib
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent


def main(names):
    if not names:
        print("usage: run_no_skip.py TEST_NAME...", file=sys.stderr)
        return 2
    # the test modules import each other by bare name: both test folders are on the path, as pytest's rootdir has them
    for folder in (ROOT / "judge" / "tests", ROOT / "compiler" / "tests"):
        sys.path.insert(0, str(folder))
    loader = unittest.defaultTestLoader
    suites = {name: loader.loadTestsFromName(name) for name in names}
    # Each name must hold a test of its own: a class emptied or renamed is not covered by the others passing.
    problems = [f"no test in {name}" for name, suite in suites.items() if suite.countTestCases() == 0]
    result = unittest.TextTestRunner(verbosity=2).run(unittest.TestSuite(suites.values()))
    if not result.wasSuccessful():
        problems.append("a test failed or errored")
    for test, reason in result.skipped:
        problems.append(f"skipped: {test.id()}: {reason}")
    for test, _ in result.expectedFailures:
        problems.append(f"expected failure: {test.id()}")
    for test in result.unexpectedSuccesses:
        problems.append(f"unexpected success: {test.id()}")
    for p in problems:
        print(f"run_no_skip: {p}", file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
