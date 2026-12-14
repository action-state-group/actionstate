"""judge/report.sh's shared-copy path (evidencebook-skills#950): --subject-tier reaches the script that
builds the Result, and a shared build that could carry a customer id, or has no salt or share id, is refused
before the first judgment. Runs report.sh against judge/tests/test_report_sh.py's stand-ins; the harness is reached
through its module so `unittest discover` does not collect its tests twice.
"""
import pathlib
import shutil
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import test_report_sh as harness  # noqa: E402

SALT = bytes(range(1, 33))


@unittest.skipIf(harness.BASH is None or shutil.which("jq") is None, "needs bash and jq")
class ReportShSharedCopy(unittest.TestCase):
    bash = harness.BASH
    setUp = harness.ReportShJudgedPath.setUp
    run_report = harness.ReportShJudgedPath.run_report
    calls = harness.ReportShJudgedPath.calls
    books = {"STUB_CASE_BOOKS": "urn:a,urn:b"}

    def salt(self):
        path = self.tmp / "subject-salt"
        path.write_bytes(SALT)
        return str(path)

    def shared(self, *extra, share="share-0001", keep_out=False):
        return self.run_report("--date", "2026-10-01", "--subject-tier", "shared", "--subject-salt-file", self.salt(),
                               *(["--subject-share-id", share] if share else []), *extra, env_extra=self.books,
                               keep_out=keep_out)

    def assert_refused_before_judging(self, proc, text):
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        self.assertIn(text, proc.stderr)
        self.assertFalse(self.log.exists(), "no judge, rollup or case-set step ran")
        self.assertFalse((self.tmp / "report.html").exists(), "no copy was delivered")

    def test_a_shared_build_passes_tier_salt_file_and_share_id_to_the_case_set_run(self):
        proc = self.shared()
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        (call,) = self.calls("run_case_set")
        argv = call["argv"]
        self.assertEqual([argv[argv.index(k) + 1] for k in ("--subject-tier", "--subject-salt-file", "--subject-share-id")],
                         ["shared", str(self.tmp / "subject-salt"), "share-0001"])
        for out in (proc.stdout, proc.stderr):
            self.assertNotIn(SALT.hex(), out)

    def test_the_operator_copy_passes_tier_operator_and_no_share_id(self):
        proc = self.run_report("--date", "2026-10-01", "--subject-tier", "operator", "--subject-salt-file", self.salt(),
                               env_extra=self.books)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        (call,) = self.calls("run_case_set")
        self.assertEqual(call["argv"][call["argv"].index("--subject-tier") + 1], "operator")
        self.assertNotIn("--subject-share-id", call["argv"])

    def test_no_tier_adds_no_subject_flags(self):
        proc = self.run_report("--date", "2026-10-01", env_extra=self.books)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        (call,) = self.calls("run_case_set")
        self.assertFalse([a for a in call["argv"] if a.startswith("--subject")])

    def test_a_shared_build_with_no_salt_or_share_id_is_refused_before_anything_is_judged(self):
        self.assert_refused_before_judging(self.shared(share=None), "needs a non-empty share id")
        self.assert_refused_before_judging(self.shared(share=" "), "needs a non-empty share id")
        proc = self.run_report("--date", "2026-10-01", "--subject-tier", "shared", "--subject-share-id", "x1",
                               env_extra=self.books)
        self.assert_refused_before_judging(proc, "needs --subject-salt-file")
        short = self.tmp / "short"
        short.write_bytes(b"short")
        proc = self.run_report("--date", "2026-10-01", "--subject-tier", "shared", "--subject-share-id", "x1",
                               "--subject-salt-file", str(short), env_extra=self.books)
        self.assert_refused_before_judging(proc, "at least 16 bytes")
        proc = self.run_report("--date", "2026-10-01", "--subject-share-id", "x1", env_extra=self.books)
        self.assert_refused_before_judging(proc, "go with --subject-tier")

    def test_a_shared_build_refuses_attached_input_originals(self):
        self.assert_refused_before_judging(self.shared("--attach-input-originals"), "--attach-input-originals")

    def test_a_refused_shared_build_with_seal_leaves_no_earlier_page_at_out(self):
        for extra, share in ((("--seal",), None), (("--seal", "--attach-input-originals"), "x1")):
            (self.tmp / "report.html").write_text("an earlier operator page")
            proc = self.shared(*extra, share=share, keep_out=True)
            self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
            self.assertFalse((self.tmp / "report.html").exists(), "the earlier page is not left as this copy")
            self.assertFalse(self.log.exists(), "no judge, rollup or case-set step ran")

    def test_a_shared_build_over_a_profile_with_no_case_books_is_refused_before_judging(self):
        proc = self.run_report("--date", "2026-10-01", "--subject-tier", "shared", "--subject-salt-file", self.salt(),
                               "--subject-share-id", "x1", env_extra={"STUB_CASE_BOOKS": ""})
        self.assertNotEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertIn("applies to a report over case books", proc.stderr)
        self.assertFalse(self.log.exists(), "no judge, rollup or case-set step ran")
        self.assertFalse((self.tmp / "report.html").exists())

    def test_an_operator_build_over_a_profile_with_no_case_books_passes_the_flags_to_the_rollup(self):
        proc = self.run_report("--date", "2026-10-01", "--subject-tier", "operator", "--subject-salt-file", self.salt(),
                               env_extra={"STUB_CASE_BOOKS": ""})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        (call,) = self.calls("rollup_day")
        argv = call["argv"]
        self.assertEqual([argv[argv.index(k) + 1] for k in ("--subject-tier", "--subject-salt-file")],
                         ["operator", str(self.tmp / "subject-salt")])

    def test_a_refused_tier_on_a_report_spec_with_seal_leaves_no_earlier_page(self):
        self.spec = harness.ROOT / "compiler" / "specs" / "tau2-airline-no-judge.yaml"
        (self.tmp / "report.html").write_text("an earlier operator page")
        proc = self.shared("--seal", keep_out=True)
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        self.assertFalse((self.tmp / "report.html").exists())

    def test_a_tier_on_a_pack_with_no_row_per_conversation_is_refused(self):
        self.spec = harness.ROOT / "compiler" / "specs" / "tau2-airline-no-judge.yaml"
        proc = self.shared()
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        self.assertIn("applies to a judged pack", proc.stderr)
        self.assertFalse((self.tmp / "report.html").exists())


if __name__ == "__main__":
    unittest.main()
