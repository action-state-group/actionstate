"""Where judge/report.sh's judged path gets its judge model id (#848).

An explicit --judge-model-id wins, else the pack's own judge.model_id; a pack with neither
(the two tau2 packs) is refused with a plain message before anything is judged, never a
Python traceback. Runs report.sh against judge/tests/test_report_sh.py's stand-ins; the harness
is reached through its module so `unittest discover` does not collect its tests twice.
"""
import pathlib
import shutil
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import test_report_sh as harness  # noqa: E402

AIRLINE_PACK = harness.ROOT / "packs" / "tau2-airline-policy" / "compiled" / "compiled.json"


@unittest.skipIf(harness.BASH is None or shutil.which("jq") is None, "needs bash and jq")
class ReportShJudgeModelId(unittest.TestCase):
    bash = harness.BASH
    setUp = harness.ReportShJudgedPath.setUp
    run_report = harness.ReportShJudgedPath.run_report
    calls = harness.ReportShJudgedPath.calls

    def model_ids_given(self, script):
        return {c["argv"][c["argv"].index("--judge-model-id") + 1] for c in self.calls(script)}

    def test_a_pack_with_no_model_id_is_refused_before_anything_is_judged(self):
        self.spec = AIRLINE_PACK
        proc = self.run_report("--date", "2026-10-01")
        self.assertNotEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertNotIn("Traceback", proc.stderr)
        self.assertIn("report.sh: FAIL --", proc.stderr)
        self.assertIn("judge.model_id", proc.stderr)
        self.assertIn("--judge-model-id", proc.stderr)
        # No stand-in for the judging steps ran: none of them wrote its log line.
        self.assertFalse(self.log.exists(), self.log.exists() and self.log.read_text())

    def test_an_explicit_model_id_runs_a_pack_with_none(self):
        self.spec = AIRLINE_PACK
        proc = self.run_report("--date", "2026-10-01", "--judge-model-id", "jev-1.13.0")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.model_ids_given("run_daily"),
                         {"jev-1.13.0 (mock backend, no model read the conversation)"})

    def test_the_pack_model_id_is_used_when_none_is_given(self):
        proc = self.run_report("--date", "2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.model_ids_given("run_daily"),
                         {"jev-1.13.0 (mock backend, no model read the conversation)"})

    def test_an_explicit_model_id_wins_over_the_pack(self):
        proc = self.run_report("--date", "2026-10-01", "--judge-model-id", "other-model")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.model_ids_given("run_daily"),
                         {"other-model (mock backend, no model read the conversation)"})


@unittest.skipIf(harness.BASH_3 is None or shutil.which("jq") is None, "needs /bin/bash 3.x (macOS) and jq")
class ReportShJudgeModelIdBash3(ReportShJudgeModelId):
    """Every case above again under bash 3.2."""
    bash = harness.BASH_3


if __name__ == "__main__":
    unittest.main()
