"""judge/run_case_set.py --carry examples: the page carries the example cases only, the others are withheld from
the bundle by their case_bundle record and named, and the page's own size decides (docs/design/sealed-report-size.md).

    python3 -m unittest discover -s tests -p 'test_run_case_set_carry.py'
"""
import argparse
import base64
import json
import os
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import run_case_set  # noqa: E402
from capsulectl_calls import EvidenceUnavailable  # noqa: E402

PAYLOAD = "a" * 1000  # decoded bytes of each case's sealed bundle (c2 is smaller, below)

# A stand-in capsulectl for the verbs publish_report calls. `disclose` writes a bundle whose case_bundle records
# `rec-<case>` each commit one payload, left out for every --withhold-payload; `book report build` writes a page of
# FAKE_BASE bytes plus 1334 per payload the bundle carries (or FAKE_FIXED bytes when set). Every call is logged.
FAKE = r'''
import base64, json, os, sys
argv = sys.argv[1:]
with open(os.environ["FAKE_LOG"], "a") as f:
    f.write(json.dumps(argv) + "\n")
opts = {}
withheld = []
for i, a in enumerate(argv):
    if a == "--withhold-payload":
        withheld.append(argv[i + 1])
    elif a.startswith("--") and i + 1 < len(argv):
        opts[a] = argv[i + 1]
if argv[:3] == ["book", "result", "build"]:
    open(opts["--out"], "w").write("{}")
    print(json.dumps({"record_id": "result-1"}))
elif argv[:1] == ["disclose"]:
    sizes = json.loads(os.environ["FAKE_SIZES"])
    disclosures, payloads = {}, {}
    shared = [c for c in os.environ.get("FAKE_SHARED", "").split(",") if c]
    for case, n in sizes.items():
        record = "rec-shared" if case in shared else "rec-" + case
        digest = (shared[0] if case in shared else case) * 32
        disclosures[record] = {"agent_input": {"record_type": "case_bundle", "payload_commitments": [digest]}}
        if record not in withheld:
            payloads[digest] = base64.urlsafe_b64encode(os.urandom(n)).decode().rstrip("=")
    open(opts["--out"], "w").write(json.dumps({"disclosures": disclosures, "extensions": {"evidencebook/payloads": payloads}}))
elif argv[:1] == ["verify"]:
    print(json.dumps({"verdict": "VALID"}))
elif argv[:3] == ["book", "report", "build"]:
    bundle = json.load(open(opts["--bundle"]))
    carried = len(bundle["extensions"]["evidencebook/payloads"])
    fixed = os.environ.get("FAKE_FIXED")
    size = int(fixed) if fixed else int(os.environ["FAKE_BASE"]) + 1334 * carried
    open(opts["--out"], "w").write("x" * size)
    print(json.dumps({"page": "written"}))
elif argv[:3] == ["book", "report", "check"]:
    print(json.dumps({"page": "match", "verification": "VALID"}))
elif argv[:3] == ["book", "report", "coverage"]:
    print(json.dumps({"coverage": "ok"}))
else:
    print("{}")
'''

CLAIMS = [  # c1: rA not_met, rB met; c2: rA met, rB not_met; c3: rA met, rB met
    ("c1", "rA", "not_met"), ("c1", "rB", "met"),
    ("c2", "rA", "met"), ("c2", "rB", "not_met"),
    ("c3", "rA", "met"), ("c3", "rB", "met"),
]


class CarryExamples(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(lambda: __import__("shutil").rmtree(self.tmp, ignore_errors=True))
        self.ctl = self.tmp / "fake-capsulectl"
        self.ctl.write_text("#!/usr/bin/env python3\n" + FAKE)
        self.ctl.chmod(0o755)
        self.log = self.tmp / "calls.log"
        self.result = self.tmp / "result.json"
        self.result.write_text(json.dumps({
            "view": {"title": "T"},
            "claims": [{"id": f"{c}::{r}", "verdict": v, "evidence": [{"digest": "rec-" + c}, {"digest": "set-1"}]}
                       for c, r, v in CLAIMS]}))
        self.work = self.tmp / "work"
        self.work.mkdir()
        self.out = self.tmp / "out" / "report.html"
        self.args = argparse.Namespace(capsulectl=str(self.ctl), profile="p", carry="examples", seal=False,
                                       wording=None, wording_digest=None, spec=None,
                                       holder_checkpoint_key="ab" * 32)
        self.env = {"FAKE_LOG": str(self.log), "FAKE_BASE": "500",
                    "FAKE_SIZES": json.dumps({"c1": 1000, "c2": 900, "c3": 1000})}
        patcher = mock.patch.dict(os.environ, self.env)
        patcher.start()
        self.addCleanup(patcher.stop)

    def publish(self):
        return run_case_set.publish_report(str(self.ctl), self.args, self.result, None, "outcome", self.work, self.out)

    def disclose_calls(self):
        calls = [json.loads(line) for line in self.log.read_text().splitlines()]
        return [c for c in calls if c[0] == "disclose"]

    def test_only_the_examples_are_carried_and_the_rest_are_withheld_by_record(self):
        with mock.patch.dict(os.environ, {"FAKE_BASE": "100"}):
            log = self.publish()
        self.assertEqual(log["carried"], ["c1", "c2"], "the greedy cover: c2 (smaller) first, then c1 for what is left")
        self.assertEqual(log["examples_not_carried"], [])
        first, base, built = self.disclose_calls()
        self.assertEqual([a for a in base if a == "--withhold-payload"], ["--withhold-payload"] * 3,
                         "the base page carries no case")
        self.assertNotIn("--withhold-payload", first, "the first disclose carries every case, to measure them")
        withheld = [built[i + 1] for i, a in enumerate(built) if a == "--withhold-payload"]
        self.assertEqual(withheld, ["rec-c3"])
        self.assertIn("selected", built)
        self.assertTrue(self.out.is_file())
        self.assertEqual(self.out.stat().st_size, 100 + 2 * 1334)

    def test_a_page_over_the_limit_is_rebuilt_with_the_budget_step_and_names_the_rules_it_leaves(self):
        # Exact page arithmetic: every case costs 1334 on the page, the base is 500, the limit 2000.
        with mock.patch.object(run_case_set, "PAGE_LIMIT_BYTES", 2000), \
                mock.patch("run_case_set.carry_within_budget", wraps=run_case_set.carry_within_budget) as budget:
            log = self.publish()
        self.assertEqual(budget.call_args.args[2], 500, "the base is the page less the carried cases' share")
        self.assertEqual(log["carried"], ["c1"], "the failed pair of rule A first, then nothing else fits")
        self.assertEqual(log["examples_not_carried"],
                         [{"rule": "rB", "verdict": "not_met"}, {"rule": "rA", "verdict": "met"}])
        self.assertEqual(len(self.disclose_calls()), 4, "measure, base, first build, budgeted build")
        self.assertEqual(self.out.stat().st_size, 500 + 1334)

    def test_a_record_two_cases_share_is_charged_to_each_whole(self):
        # c1 and c2 hold one 1334-byte record: carried alone, either brings all of it, so with a base of 500 and a
        # limit of 1800 neither fits (1834), and the page is built with no example rather than refused over it.
        self.result.write_text(json.dumps({"view": {"title": "T"}, "claims": [
            {"id": "c1::rA", "verdict": "not_met", "evidence": [{"digest": "rec-shared"}, {"digest": "set-1"}]},
            {"id": "c2::rA", "verdict": "met", "evidence": [{"digest": "rec-shared"}, {"digest": "set-1"}]}]}))
        env = {"FAKE_SHARED": "c1,c2", "FAKE_SIZES": json.dumps({"c1": 1000, "c2": 1000})}
        with mock.patch.dict(os.environ, env), mock.patch.object(run_case_set, "PAGE_LIMIT_BYTES", 1800):
            log = self.publish()
        self.assertEqual(log["carried"], [])
        self.assertEqual(self.out.stat().st_size, 500)

    def test_a_page_that_stays_over_the_limit_is_not_handed_over(self):
        with mock.patch.dict(os.environ, {"FAKE_FIXED": "5000"}), \
                mock.patch.object(run_case_set, "PAGE_LIMIT_BYTES", 3000):
            with self.assertRaises(EvidenceUnavailable) as caught:
                self.publish()
        self.assertIn("limit", str(caught.exception))
        self.assertFalse(self.out.exists(), "no page reaches --out")

    def test_only_the_final_page_is_sealed(self):
        # The budget step rebuilds the page: a seal writes the page's digest into the book, so every build but the
        # last is unsealed, and the sealed page is checked against the limit as it is handed over.
        self.args.seal = True
        with mock.patch.object(run_case_set, "PAGE_LIMIT_BYTES", 2000):
            self.publish()
        builds = [json.loads(line) for line in self.log.read_text().splitlines()]
        builds = [c for c in builds if c[:3] == ["book", "report", "build"]]
        self.assertEqual(["--seal" in b for b in builds], [False, False, False, True])
        # A measuring build leaves every case off; it names no book, so `report build` does not size them.
        self.assertEqual(["--profile" in b for b in builds], [False, False, False, True])

    def test_a_sealed_page_over_the_limit_is_not_handed_over(self):
        self.args.seal = True
        with mock.patch.dict(os.environ, {"FAKE_BASE": "100"}), mock.patch.object(run_case_set, "PAGE_LIMIT_BYTES", 2800):
            sizes = {}
            real = run_case_set.run
            def grow(ctl, *a, **k):
                out = real(ctl, *a, **k)
                if a[:3] == ("book", "report", "build") and "--seal" in a:
                    pathlib.Path(a[a.index("--out") + 1]).write_text("x" * 5000)
                return out
            with mock.patch.object(run_case_set, "run", side_effect=grow):
                with self.assertRaises(EvidenceUnavailable) as caught:
                    self.publish()
        self.assertIn("sealed page", str(caught.exception))
        self.assertFalse(self.out.exists())

    def test_a_case_with_no_bundle_in_the_first_disclose_cannot_be_measured(self):
        bundle = {"disclosures": {"rec-c1": {"agent_input": {"payload_commitments": ["d1"]}}},
                  "extensions": {"evidencebook/payloads": {}}}
        with self.assertRaises(EvidenceUnavailable) as caught:
            run_case_set.measure_cases(bundle, [{"id": "c1::rA", "evidence": [{"digest": "rec-c1"}]}])
        self.assertIn("cannot be measured", str(caught.exception))

    def test_measure_reads_every_case_bundle_a_claim_cites(self):
        raw = base64.urlsafe_b64encode(b"z" * 300).decode().rstrip("=")
        header = lambda d: {"agent_input": {"record_type": "case_bundle", "payload_commitments": [d]}}
        bundle = {"disclosures": {"r1": header("d1"), "r2": header("d2"), "set-1": {"agent_input": {"record_type": "case_set"}}},
                  "extensions": {"evidencebook/payloads": {"d1": raw, "d2": raw}}}
        claims = [{"id": "g::rA", "evidence": [{"digest": "r1"}, {"digest": "r2"}, {"digest": "set-1"}]}]
        records, decoded, text = run_case_set.measure_cases(bundle, claims)
        self.assertEqual(records, {"g": ["r1", "r2"]})
        self.assertEqual(decoded, {"g": 600})
        self.assertEqual(text, {"r1": len(raw), "r2": len(raw)})

    def test_claims_of_one_group_citing_different_bundles_are_all_measured(self):
        header = lambda d: {"agent_input": {"record_type": "case_bundle", "payload_commitments": [d]}}
        bundle = {"disclosures": {"r1": header("d1"), "r2": header("d2"), "r3": header("d3")},
                  "extensions": {"evidencebook/payloads": {"d1": "AAAA", "d2": "AAAA", "d3": "AAAA"}}}
        records, _, _ = run_case_set.measure_cases(bundle, [{"id": "g::rA", "evidence": [{"digest": "r1"}, {"digest": "r2"}]},
                                                            {"id": "g::rB", "evidence": [{"digest": "r1"}, {"digest": "r2"}, {"digest": "r3"}]}])
        self.assertEqual(records, {"g": ["r1", "r2", "r3"]})

    def test_a_case_bundle_shared_by_two_cases_stays_when_either_is_carried(self):
        header = {"agent_input": {"record_type": "case_bundle", "payload_commitments": ["d1"]}}
        bundle = {"disclosures": {"r1": header}, "extensions": {"evidencebook/payloads": {"d1": "AAAA"}}}
        records, _, _ = run_case_set.measure_cases(bundle, [{"id": "g1::rA", "evidence": [{"digest": "r1"}]},
                                                            {"id": "g2::rA", "evidence": [{"digest": "r1"}]}])
        self.assertEqual(records, {"g1": ["r1"], "g2": ["r1"]})

    def test_a_skipped_rule_is_not_listed_when_a_later_case_covers_it(self):
        verdicts = {"big": {"rA": "not_met"}, "small": {"rA": "met", "rB": "not_met"}, "other": {"rA": "not_met", "rB": "met"}}
        sizes = {"big": 500, "small": 10, "other": 20}
        # rA not_met is taken by `other` (smaller than big) and covers rB met as well; nothing is left uncovered
        # that a carried case covers.
        carried, uncovered = run_case_set.carry_within_budget(verdicts, sizes, 100, limit=200)
        for rule, verdict in uncovered:
            self.assertFalse(any(verdicts[c].get(rule) == verdict for c in carried))


if __name__ == "__main__":
    unittest.main()
