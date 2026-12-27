#!/usr/bin/env python3
# SPDX-License-Identifier: BSD-3-Clause
"""The fixture of test/case-second-judge.test.ts (actionstate#3585): a case set over two tau2 conversations where,
after a first run of judge/run_case_set.py, a second test judge (another judge pin) judged some of the rules
again: one result the other way round in each direction where the mock judge gave both, and one the same way.

From the repository root, with CAPSULECTL, CAPSULECTL_PLUGIN_ROOTS (capsulectl-book) and CAPSULE_ENGINE set, in an
environment with scripts/skills-requirements.txt:

    python report/viewer/ts/test/testdata/second-judge/generate.py

It writes case-set.json (the bundle the page is built from) and judgments.json (what was sealed a second time).
No model is called: both judges are the mock backend."""
import json
import os
import pathlib
import sys
import unittest

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parents[4].parent
sys.path[:0] = [str(ROOT / "judge" / "tests"), str(ROOT / "judge"), str(ROOT / "compiler")]

from capsulectl_calls import seal_request  # noqa: E402
from case_shelf import judge_pin_digest, read_shelf  # noqa: E402
from clause_report import is_clause_report  # noqa: E402
from run_case_set import publish_into_case  # noqa: E402
from test_run_case_set_sealed import _Shelf  # noqa: E402

SPEC = ROOT / "packs" / "airline-support-outcomes" / "compiled" / "compiled.json"
SECOND = "second-test-judge (mock backend, no model read the conversation)"
OTHER = {"met": "not_met", "not_met": "met"}


class Fixture(_Shelf):
    def build(self, out):
        return self.json(sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "t", "--spec",
                         str(SPEC), "--capsulectl", self.ctl, "--date", "2026-12-03", "--generated-at",
                         "2026-12-03T00:00:00Z", "--holder-checkpoint-key", self.checkpoint_key, "--payloads", "selected",
                         "--out", out)

    def runTest(self):
        self.build("first")
        saved, cwd = dict(os.environ), os.getcwd()
        os.environ.update(self.env)
        os.chdir(self.tmp)
        try:
            sealed = self.judge_again()
        finally:
            os.chdir(cwd)
            os.environ.clear()
            os.environ.update(saved)
        log = self.build("second")
        bundle = json.loads(pathlib.Path(self.tmp, log["bundle"]).read_text())
        (HERE / "case-set.json").write_text(json.dumps(bundle, separators=(",", ":")) + "\n")
        (HERE / "judgments.json").write_text(json.dumps(sealed, indent=1) + "\n")

    def judge_again(self):
        """Seal a second report for up to three rules: flip a met, flip a not_met, agree with another."""
        _, shelf = read_shelf(self.ctl, "t", "all", "none", None)
        reports = []
        for case in shelf:
            for body in case.bodies:
                body = body[1] if isinstance(body, (tuple, list)) else body
                if is_clause_report(body) and body.get("judge_pin") and body.get("verdict") in OTHER:
                    reports.append((case, body))
        reports.sort(key=lambda pair: (pair[1]["case_id"], pair[1]["clause_id"]))
        chosen = []
        for verdict, again in (("met", "not_met"), ("not_met", "met"), ("met", "met")):
            found = next((pair for pair in reports
                          if pair[1]["verdict"] == verdict and all(pair[1] is not c[1] for c in chosen)), None)
            if found:
                chosen.append((*found, again))
        self.assertTrue(any(a != b["verdict"] for _, b, a in chosen), "the mock judge decided nothing to differ from")
        self.assertTrue(any(a == b["verdict"] for _, b, a in chosen), "no result for the second judge to agree with")
        out = self.tmp / "twice"
        out.mkdir()
        sealed = []
        for number, (case, body, again) in enumerate(chosen):
            pin = dict(body["judge_pin"], model_id=SECOND)
            second = dict(body, verdict=again, judge_pin=pin, judge_pin_digest=judge_pin_digest(self.ctl, pin, out),
                          rationale=f"Scripted second verdict {number}; no model read the conversation.")
            rid = f"urn:evidencebook-skills:evaluation-report:{body['case_id']}:{body['clause_id']}:second"
            day = body["period"].removeprefix("day:")
            publish_into_case(self.ctl, "t", case.book_case,
                              seal_request(rid, "tau2-demo", "daily-judge-and-close", f"{day}T23:59:59Z", second),
                              out, f"second-{number}")
            sealed.append({"case": body["case_id"], "rule": body["clause_id"], "first": body["verdict"],
                           "second": again})
        return sealed


if __name__ == "__main__":
    result = unittest.TextTestRunner().run(Fixture())
    sys.exit(0 if result.wasSuccessful() else 1)
