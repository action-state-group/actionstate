# SPDX-License-Identifier: Apache-2.0
"""Pin stdin JSON decoding, error reporting, and exit-code behavior of cli_judge.main and goose_judge.main."""
import io
import json
import pathlib
import sys
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "judge" / "judges"))

import cli_judge  # noqa: E402
import goose_judge  # noqa: E402


class TestCliAndGooseMainPin(unittest.TestCase):
    def _run_main(self, fn, argv, stdin_text):
        out = io.StringIO()
        err = io.StringIO()
        with (
            mock.patch.object(sys, "stdin", io.StringIO(stdin_text)),
            mock.patch.object(sys, "stdout", out),
            mock.patch.object(sys, "stderr", err),
        ):
            rc = fn(argv)
        return rc, out.getvalue(), err.getvalue()

    def test_invalid_json_stdin(self):
        for fn, argv in (
            (cli_judge.main, ["--cli", "claude", "--model", "m"]),
            (goose_judge.main, []),
        ):
            rc, out, err = self._run_main(fn, argv, "{bad json")
            self.assertEqual(rc, 1)
            self.assertEqual(out, "")
            self.assertIn("request on stdin is not valid JSON:", err)

    def test_malformed_request_error(self):
        with mock.patch.object(cli_judge, "judge", side_effect=KeyError("clause")):
            rc, out, err = self._run_main(
                cli_judge.main, ["--cli", "claude", "--model", "m"], "{}"
            )
            self.assertEqual(rc, 1)
            self.assertEqual(out, "")
            self.assertIn("malformed judge request: KeyError: 'clause'", err)

        with mock.patch.object(goose_judge.Goose, "answer", side_effect=ValueError("bad field")):
            rc, out, err = self._run_main(goose_judge.main, [], "{}")
            self.assertEqual(rc, 1)
            self.assertEqual(out, "")
            self.assertIn("malformed judge request: ValueError: bad field", err)

    def test_judge_error_prints_message_and_exits_one(self):
        with mock.patch.object(cli_judge, "judge", side_effect=cli_judge.JudgeError("boom cli")):
            rc, out, err = self._run_main(
                cli_judge.main, ["--cli", "claude", "--model", "m"], "{}"
            )
            self.assertEqual(rc, 1)
            self.assertEqual(out, "")
            self.assertEqual(err.strip(), "boom cli")

        with mock.patch.object(goose_judge.Goose, "answer", side_effect=cli_judge.JudgeError("boom goose")):
            rc, out, err = self._run_main(goose_judge.main, [], "{}")
            self.assertEqual(rc, 1)
            self.assertEqual(out, "")
            self.assertEqual(err.strip(), "boom goose")

    def test_valid_request_writes_json_and_exits_zero(self):
        rc, out, err = self._run_main(
            cli_judge.main,
            ["--cli", "claude", "--model", "m"],
            json.dumps({"describe": True, "mode": "transcript"}),
        )
        self.assertEqual(rc, 0)
        self.assertEqual(err, "")
        parsed = json.loads(out)
        self.assertEqual(parsed["pinned_model_name"], "claude-cli")
        self.assertEqual(parsed["pinned_model_version"], "m")

        with mock.patch.object(goose_judge.Goose, "answer", return_value={"verdict": "met"}):
            rc, out, err = self._run_main(goose_judge.main, [], "{}")
            self.assertEqual(rc, 0)
            self.assertEqual(err, "")
            self.assertEqual(json.loads(out), {"verdict": "met"})


if __name__ == "__main__":
    unittest.main()
