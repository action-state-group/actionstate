import os
import unittest


class Probe(unittest.TestCase):
    @unittest.skipUnless(os.environ.get("GITHUB_ACTIONS") == "true", "fails only in CI: a probe that a failing job blocks `skills result`")
    def test_a_failing_job_blocks_the_aggregate(self):
        self.fail("probe for evidencebook#1292: this PR is closed unmerged")
