# SPDX-License-Identifier: Apache-2.0
"""Tests of readers.py, the differentials' side of the `readers` marker."""

import contextlib
import io
import unittest

import readers

GO_AND_PYTHON = {"readers": ["go", "python"]}


def marked(case, n=1):
    return [("made-up", case, range(n))]


class Readers(unittest.TestCase):
    def test_unmarked_case_lacks_no_side(self):
        self.assertEqual(readers.lacking({"name": "x"}, readers.NAMES), [])
        self.assertEqual(readers.lacking(GO_AND_PYTHON, readers.NAMES), ["rust"])

    def test_bad_names_fail(self):
        for listed in (["go", "ruby"], ["rust"], [], "go"):
            with self.assertRaises(ValueError):
                readers.lacking({"readers": listed}, readers.NAMES)

    def test_refusals(self):
        for answer in ('{"error":true}', '{"stage":"schema"}', '"schema"', '"refused"', '["record","why"]',
                       '["agreement","why"]', '{"valid":false}'):
            self.assertTrue(readers.refusal(answer), answer)
        for answer in ('"ok"', '"skip"', '{"rows":[]}', '{"key_id":"k","report":{}}'):
            self.assertFalse(readers.refusal(answer), answer)

    def test_unlisted_side_that_accepts_fails(self):
        wrong = readers.check(marked(GO_AND_PYTHON), {"go": ['"ok"'], "python": ['"ok"'], "rust": ['"ok"']})
        self.assertEqual(len(wrong), 1)
        self.assertIn("rust accepts it", wrong[0])

    def test_unlisted_side_that_refuses_passes(self):
        answers = {"go": ['"ok"'], "python": ['"ok"'], "rust": ['"schema"']}
        self.assertEqual(readers.check(marked(GO_AND_PYTHON), answers), [])

    def test_one_refused_record_refuses_the_case(self):
        answers = {"go": ['{"rows":[]}', '"ok"'], "rust": ['{"rows":[]}', '"schema"']}
        self.assertEqual(readers.check(marked(GO_AND_PYTHON, 2), answers), [])

    def test_an_ok_is_not_undone_by_a_refused_record(self):
        answers = {"go": ['"ok"', '"ok"'], "rust": ['"ok"', '"schema"']}
        self.assertIn("rust accepts it", readers.check(marked(GO_AND_PYTHON, 2), answers)[0])

    def test_listed_side_agrees_with_go_and_none_skips(self):
        self.assertIn("disagree", readers.check(marked(GO_AND_PYTHON), {
            "go": ['"ok"'], "python": ['"schema"'], "rust": ['"schema"']})[0])
        self.assertIn("skips", readers.check(marked(GO_AND_PYTHON), {"go": ['"ok"'], "rust": ['"skip"']})[0])

    def test_a_listed_side_gives_what_the_vector_states(self):
        stated = [("made-up", GO_AND_PYTHON, range(1), '"ok"')]
        refused = {"go": ['"refused"'], "python": ['"refused"'], "rust": ['"refused"']}
        self.assertEqual(len(readers.check(stated, refused)), 2)
        self.assertEqual(readers.check(stated, {"go": ['"ok"'], "python": ['"ok"'], "rust": ['"refused"']}), [])

    def test_the_count_is_printed(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            self.assertFalse(readers.report("seed 1", marked(GO_AND_PYTHON), {"go": ['"ok"'], "rust": ['"schema"']}))
            self.assertTrue(readers.report("seed 2", marked(GO_AND_PYTHON), {"go": ['"ok"'], "rust": ['"ok"']}))
        self.assertIn("seed 1: 1 shared cases a side does not have, 0 unexpected results", out.getvalue())
        self.assertIn("seed 2: 1 shared cases a side does not have, 1 unexpected results", out.getvalue())


if __name__ == "__main__":
    unittest.main()
