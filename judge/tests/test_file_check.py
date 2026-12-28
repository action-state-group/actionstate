"""The judge verifies a bundle file before a model reads it (actionstate#3799)."""

import json
import os
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "judge"))
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import file_check  # noqa: E402
import verify_stub  # noqa: E402

PLAIN = {"bundle_kind": "evidence-bundle/v2", "extensions": {"evidencebook/payloads": {}}}
DEAL = {"bundle_kind": "evidence-bundle/v2", "extensions": {"x-deal-v1": {}}}


class TheFileIsVerifiedBeforeItIsJudged(unittest.TestCase):
    def setUp(self):
        self.addCleanup(verify_stub.install())
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.log = pathlib.Path(scratch.name) / "log"

    def check(self, bundle=PLAIN, out='{"verdict": "VALID"}', code=0, err=""):
        env = {"FAKE_VERIFY_OUT": out, "FAKE_VERIFY_EXIT": str(code), "FAKE_VERIFY_ERR": err,
               "FAKE_VERIFY_LOG": str(self.log)}
        with mock.patch.dict(os.environ, env):
            return file_check.check(json.dumps(bundle).encode(), bundle)

    def test_each_kind_of_bundle_goes_to_its_verify_with_the_judged_bytes(self):
        self.assertEqual(self.check(PLAIN)["by"], "capsulectl verify")
        self.assertEqual(self.check(DEAL)["by"], "capsulectl deal verify")
        asked = self.log.read_text().splitlines()
        self.assertEqual(asked, ["verify --bundle", json.dumps(PLAIN), "deal verify --bundle", json.dumps(DEAL)])

    def test_invalid_is_refused(self):
        with self.assertRaisesRegex(file_check.Refused, "reads this file as INVALID, so nothing was judged"):
            self.check(out='{"verdict": "INVALID"}', code=1)

    def test_incomplete_is_judged_and_says_what_was_not_checked(self):
        out = json.dumps({"verdict": "INCOMPLETE", "witnesses": {"status": "withheld"},
                          "checkpoint": {"status": "pass"},
                          "extensions": [{"kind": "x-deal-report/v0", "status": "uninterpreted"}]})
        got = self.check(out=out, code=3)
        self.assertEqual(got["unchecked"], ["witnesses", "x-deal-report/v0"])
        self.assertIn("INCOMPLETE. Not fully checked: witnesses, x-deal-report/v0.", file_check.words(got))

    def test_a_part_that_passed_with_findings_is_named(self):
        out = json.dumps({"verdict": "INCOMPLETE", "checkpoint": {"status": "pass", "findings": []},
                          "extensions": [{"kind": "evidencebook/payloads", "status": "pass",
                                          "findings": ["no record in this file names the contents"]}]})
        self.assertEqual(self.check(out=out, code=3)["unchecked"], ["evidencebook/payloads"])
        bare = self.check(out='{"verdict": "INCOMPLETE"}', code=3)
        self.assertTrue(file_check.words(bare).endswith("INCOMPLETE. See capsulectl's output."))
        self.assertEqual(bare["output"], '{"verdict": "INCOMPLETE"}')

    def test_anything_else_is_refused(self):
        for out, code in (("", 2), ("not json", 0), ('{"verdict": "MAYBE"}', 0)):
            with self.subTest(out=out, code=code), self.assertRaisesRegex(file_check.Refused, "could not check"):
                self.check(out=out, code=code, err="Error: no")

    def test_without_the_tool_or_the_deal_plugin_it_names_the_install(self):
        with self.assertRaisesRegex(file_check.Refused, "cannot check a deal file, so nothing was judged. Install the "
                                                        "deal part: .*install_capsulectl.sh"):
            self.check(DEAL, out="", code=2, err='Error: unknown command "deal" for "capsulectl"')
        with mock.patch.dict(os.environ, {"PATH": str(self.log.parent)}), mock.patch.object(
                file_check.shutil, "which", return_value=None):
            os.environ.pop("CAPSULECTL")
            with self.assertRaisesRegex(file_check.Refused, "capsulectl is not installed.*--skip-verify"):
                file_check.check(b"{}", PLAIN)

    def test_a_deal_plugin_older_than_the_floor_never_says_invalid(self):
        with mock.patch.dict(os.environ, {"FAKE_DEAL_VERSION": "capsulectl-deal v0.45.0 (commit x)"}):
            with self.assertRaisesRegex(file_check.Refused, "capsulectl is too old to check this file, so nothing was judged"):
                self.check(DEAL, out='{"verdict": "INVALID"}', code=1)
            self.assertEqual(self.check(PLAIN)["verdict"], "VALID")
        for version, old in (("v0.46.0-rc.1", True), ("v0.47.0-rc.1", True), ("v0.47.0-dev1", True), ("v0.47.0", False), ("0.1.0-dev", False)):
            said = {"FAKE_DEAL_VERSION": f"capsulectl-deal {version} (commit x)"}
            with self.subTest(version=version), mock.patch.dict(os.environ, said):
                if old:
                    self.assertRaisesRegex(file_check.Refused, "too old", self.check, DEAL)
                else:
                    self.check(DEAL)

    def test_a_capsulectl_that_does_not_finish_is_not_called_uninstalled(self):
        for error in (OSError("exec format error"), file_check.subprocess.TimeoutExpired("capsulectl", 300)):
            with self.subTest(error=error), mock.patch.object(file_check.subprocess, "run", side_effect=error):
                with self.assertRaisesRegex(file_check.Refused, "did not finish checking this file"):
                    self.check()

    def test_the_lines_a_reader_is_told(self):
        self.assertEqual(file_check.words(self.check()),
                         "The file was checked with capsulectl before the model read it: VALID.")
        self.assertEqual(file_check.words(file_check.skipped()),
                         "The file was not checked before the model read it. This ruling may rest on records "
                         "that were changed.")


if __name__ == "__main__":
    unittest.main()
