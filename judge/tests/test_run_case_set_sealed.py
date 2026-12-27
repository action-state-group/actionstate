"""judge/run_case_set.py with a real capsulectl (#847, F): the designated rater's blind re-grades pair with the EU
Result's claims by report digest in the sealed bundle, ratings of other reports stay out, and the bundle
verifies VALID.

Two tau2 conversations go into case books as examples/quickstart/RUNBOOK.md steps 6 and 7 put them, the EU AI
Act pack judges them with the mock judge, and a human rating and calibration summary are sealed into the
profile's own book as judge/run_weekly.py seals them (judge/human_rating.py, judge/calibration_summary.py),
with one more rating of a report this Result does not rest on. The second run's bundle must carry the
calibration claim with the summary and the one paired rating, whose label differs from the judge's verdict.

    CAPSULECTL=<capsulectl> CAPSULECTL_PLUGIN_ROOTS=<folder holding capsulectl-book> \\
        python3 -m unittest tests.test_run_case_set_sealed
"""
import base64
import hashlib
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge"), str(ROOT / "compiler" / "tests")]

import pack_compile  # noqa: E402
from calibration_summary import calibration_summaries  # noqa: E402
from clause_report import is_clause_report  # noqa: E402
from human_rating import human_rating_record  # noqa: E402
from test_compiled_bytes import write_pack  # noqa: E402

EU = ROOT / "packs" / "eu-ai-act-obligations" / "compiled" / "compiled.json"
RESULTS = ROOT / "examples" / "airline-data" / "claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"
REPORT_ACTION = "urn:evidencebook-skills:evaluation-report:"
RATER = {"role": "tester", "qualification": "a stand-in for this test", "stated_by": "designator"}
WEEK = "week:2025-W45"  # 3 to 9 November 2025, the days the two conversations are replayed onto


def _book_capsulectl():
    ctl, roots = os.environ.get("CAPSULECTL"), os.environ.get("CAPSULECTL_PLUGIN_ROOTS")
    return ctl if ctl and roots else None


def _has_jevals():
    """The mock judge runs through judge/judges/jev_judge.py, which imports jevals (RUNBOOK step 1)."""
    import importlib.util
    return importlib.util.find_spec("jevals") is not None


class _Shelf(unittest.TestCase):
    """A profile whose shelf holds the tau2 conversations of TASKS as case books, as examples/quickstart/RUNBOOK.md
    steps 6 and 7 put them, from a test copy of the results file that records them one a day from 3 November 2025
    (judge/tests/tau2_retime.py)."""
    TASKS = "0,1"

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="regrades-sealed-"))
        self.keep_until(shutil.rmtree, self.tmp, ignore_errors=True)
        (self.tmp / "home" / ".config").mkdir(parents=True)
        # The judge command is `python3 judge/judges/jev_judge.py`: this interpreter, which has jevals, first.
        self.env = dict(os.environ, HOME=str(self.tmp / "home"), XDG_CONFIG_HOME=str(self.tmp / "home" / ".config"),
                        PATH=f"{pathlib.Path(sys.executable).parent}{os.pathsep}{os.environ.get('PATH', '')}")
        self.ctl = _book_capsulectl()
        keys = {}
        for name in ("producer", "checkpoint"):
            keys[name] = self.json(self.ctl, "key", "generate", "--output", str(self.tmp / f"{name}.seed"))["public_key"]
        self.checkpoint_key = keys["checkpoint"]
        self.sh(self.ctl, "profile", "create", "--name", "t", "--type", "jsonl", "--jsonl-path", "./store",
                "--namespace", "tau2", "--log-id", "tau2-airline", "--log", "book", "--operator", "tau2-demo",
                "--signing-key-file", "producer.seed", "--trusted-key", keys["producer"],
                "--checkpoint-signing-key-file", "checkpoint.seed", "--checkpoint-trusted-key", keys["checkpoint"])
        self.sh(self.ctl, "store", "init", "--profile", "t")
        reader = str(ROOT / "examples" / "quickstart" / "tau2_reader.py")
        self.sh(sys.executable, str(ROOT / "judge" / "tests" / "tau2_retime.py"), str(RESULTS), "results.json", self.TASKS,
                "2025-11-03", "1")
        self.sh(sys.executable, reader, "rows", "--results", "results.json", "--tasks", self.TASKS, "--no-handoff",
                "--out", "tau2")
        (self.tmp / "tau2" / "pass.json").write_text(self.sh(
            self.ctl, "book", "backfill", "run", "--profile", "t", "--case-books", "--source", "tau2/rows.jsonl"))
        self.sh(sys.executable, reader, "cases", "--plan", "tau2", "--pass", "tau2/pass.json")
        for conv in json.loads((self.tmp / "tau2" / "plan.json").read_text())["conversations"]:
            self.sh(self.ctl, "book", "case", "publish", "--profile", "t", "--case", conv["book_id"],
                    "--request", f"tau2/requests/task-{conv['task_id']}.json")

    def keep_until(self, *cleanup, **kwargs):
        """When the shelf's folder is removed: with the test that made it."""
        self.addCleanup(*cleanup, **kwargs)

    def sh(self, *argv):
        proc = subprocess.run(argv, capture_output=True, text=True, env=self.env, cwd=self.tmp, stdin=subprocess.DEVNULL)
        self.assertEqual(proc.returncode, 0, f"{argv[:4]}: {proc.stdout[-2000:]} {proc.stderr[-2000:]}")
        return proc.stdout

    def json(self, *argv):
        return json.loads(self.sh(*argv))

    def page_text(self, page):
        """The page as headless Chrome draws it (the viewer draws the calendar in the browser), as
        judge/tests/quickstart_guide.sh reads it."""
        chrome = next((c for c in (os.environ.get("CHROME"), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
                                   "google-chrome", "chromium", "chrome") if c and shutil.which(c)), None)
        self.assertIsNotNone(chrome, "page text: NOT RUN (no Chrome; set CHROME), so this is not a pass")
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / "tests" / "dump_dom.py"), chrome, f"file://{self.tmp / page}",
                               str(self.tmp / "chrome")], capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=300)
        # A dump that failed is its own failure, never an empty page whose assertions then fail (actionstate#3514).
        self.assertEqual(proc.returncode, 0, f"dump_dom exit {proc.returncode}: {proc.stderr[-2000:]}")
        dom = proc.stdout
        body = dom[dom.find("<body"):]
        return re.sub(r"<script.*?</script>", "", body, flags=re.S)


class PageText(unittest.TestCase):
    """page_text when dump_dom.py gets no page (actionstate#3514)."""

    def test_a_failed_dump_is_named_not_read_as_an_empty_page(self):
        shelf = _Shelf("setUp")
        shelf.tmp = pathlib.Path(tempfile.mkdtemp(prefix="page-text-"))
        self.addCleanup(shutil.rmtree, shelf.tmp, ignore_errors=True)
        chrome = shelf.tmp / "chrome"  # a Chrome that dies at once
        chrome.write_text("#!/bin/sh\nexit 1\n")
        chrome.chmod(0o755)
        with mock.patch.dict(os.environ, CHROME=str(chrome)), self.assertRaisesRegex(AssertionError, "dump_dom exit 1: dump_dom: "):
            shelf.page_text("nothing.html")


@unittest.skipUnless(_book_capsulectl() and _has_jevals(),
                     "set CAPSULECTL and CAPSULECTL_PLUGIN_ROOTS (a capsulectl-book plugin), with jevals installed")
class RegradesSealed(_Shelf):
    def run_eu(self, out, period=("2025-11-03", "2025-11-09"), ctl=None):
        log = self.json(sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "t", "--spec", str(EU),
                        "--capsulectl", ctl or self.ctl, "--date", "2026-12-03", "--generated-at", "2026-12-03T00:00:00Z",
                        "--holder-checkpoint-key", self.checkpoint_key, "--from", period[0], "--to", period[1],
                        "--seal", "--out", out)
        self.assertEqual(log["report_build"]["verdict"], "VALID", log)
        return log

    def judged_reports(self, period):
        """[(capsule id, body)] of the judged clause reports on the shelf that decided met or not_met."""
        from case_shelf import read_shelf  # noqa: E402
        saved, cwd = {k: os.environ.get(k) for k in ("HOME", "XDG_CONFIG_HOME")}, os.getcwd()
        os.environ.update(HOME=self.env["HOME"], XDG_CONFIG_HOME=self.env["XDG_CONFIG_HOME"])
        os.chdir(self.tmp)
        try:
            _, shelf = read_shelf(self.ctl, "t", "all", "none", period)
        finally:
            os.chdir(cwd)
            for k, v in saved.items():
                os.environ.pop(k) if v is None else os.environ.__setitem__(k, v)
        return sorted((cid, body) for case in shelf for cid, body in case.bodies
                      if is_clause_report(body) and body.get("judge_pin_digest") and body.get("verdict") in ("met", "not_met"))

    def publish_own(self, record):
        request = self.tmp / f"own-{len(list(self.tmp.glob('own-*')))}.json"
        request.write_text(json.dumps({
            "spec_version": "capsule-seal-request/v1",
            "capsule": {"ActionID": record["record_id"], "ActionType": "fyi", "Operator": "tau2-demo",
                        "Developer": "evidencebook-skills/weekly-blind-expert", "Timestamp": "2025-11-09T23:59:59Z"},
            "payload": record}))
        return self.json(self.ctl, "publish", "--profile", "t", "--request", str(request))["capsule_id"]

    def test_ratings_pair_by_report_digest_others_are_excluded_and_the_bundle_verifies(self):
        first = self.run_eu("first")
        self.assertEqual(first["human_regrades"], "none")
        sealed = json.loads((self.tmp / "first" / "work" / "result-sealed.json").read_text())
        self.assertEqual(sealed["x-human-regrades"]["state"], "none")
        # The judged reports of this Result, by capsule id: the case books' own records (shelf reader).
        judged = self.judged_reports(("2025-11-03", "2025-11-09"))
        self.assertTrue(judged, "the mock judge decided at least one judged clause met or not met")
        report_id, report = judged[0]
        verdict = report["verdict"]
        label = "met" if verdict == "not_met" else "not_met"  # the rater reads it the other way
        # A model session may be the designated rater (the quickstart's demo-model-session), so the note must not say a person.
        rating = human_rating_record(report["case_id"], WEEK, report_id, label, "demo-model-session",
                                     "2025-11-09T23:59:59Z", RATER)
        rating_id = self.publish_own(rating)
        other_id = self.publish_own(human_rating_record("tau2:airline:task-9:trial-0", WEEK, "f" * 64, "met",
                                                        "rater-1", "2025-11-09T23:59:59Z", RATER))
        # The one pair differs by construction (met against not_met): k 0 of n 1, as the verb would score it.
        for summary in calibration_summaries([(report_id, report)],
                                             {(report["judge_pin_digest"], report["clause_id"]): (0, 1)},
                                             json.loads(EU.read_text())["contract"], WEEK, "2025-11-09T23:59:59Z"):
            summary_id = self.publish_own(summary)

        second = self.run_eu("second")
        self.assertEqual(second["human_regrades"], "rated")
        # Only the cited rating speaks for the grader, not the other one in the book (#36).
        self.assertEqual(second["graders"], [{"rater_ref": "demo-model-session", "rater": RATER, "ratings": 1}])
        bundle = json.loads((self.tmp / "second" / "work" / "bundle-wired.json").read_text())
        result = next(d["agent_input"]["statement"] for d in bundle["disclosures"].values()
                      if d["agent_input"].get("record_type") == "evidence_result")
        regrades = result["x-human-regrades"]
        self.assertEqual(regrades["summaries"], [summary_id])
        self.assertIn("the designated rater's blind re-grade", regrades["note"])
        self.assertNotIn("person", regrades["note"])
        self.assertEqual([(p["report"], p["rating"]) for p in regrades["pairs"]], [(report_id, rating_id)])
        claim = next(c for c in result["claims"] if c["id"] == regrades["pairs"][0]["claim"])
        self.assertEqual(claim["verdict"], verdict, "the pair's judged side is the claim's own verdict")
        calibration = [c for c in result["claims"] if c.get("type") == "calibration"]
        self.assertEqual([[e["digest"] for e in c["evidence"]] for c in calibration], [[summary_id, rating_id]])
        # The rater's side is in the bundle: the rating record itself, with its label.
        carried = {r["capsule_id"] for r in bundle["records"]}
        self.assertIn(rating_id, carried)
        payloads = [json.loads(base64.urlsafe_b64decode(v + "=" * (-len(v) % 4)))
                    for v in bundle["extensions"]["evidencebook/payloads"].values()]
        ratings = [b for b in payloads if isinstance(b, dict) and b.get("record_id") == rating["record_id"]]
        self.assertEqual([(r["label"], r["case"]["digest"]) for r in ratings], [(label, report_id)],
                         "the rater's label is in the bundle, citing the report the claim rests on")
        # The bundle lists every record of the log segment it proves complete, so "out" means never cited:
        # no claim's evidence and no pair names a rating of a report this Result does not rest on.
        self.assertNotIn(other_id, {e["digest"] for c in result["claims"] for e in c["evidence"]})
        self.assertNotIn(other_id, {p["rating"] for p in regrades["pairs"]})
        verified = self.json(self.ctl, "verify", "--profile", "t", "--bundle", "second/work/bundle.json")
        self.assertEqual(verified["verdict"], "VALID")

    def test_a_batch_of_calendar_rows_is_written_once_by_a_real_capsulectl(self):
        """#1096: calendar_rows.append_rows against `book record append rows`; the same rows again add nothing."""
        import calendar_rows  # noqa: E402
        rows = [("daily_run", "2025-11-03T23:59:59Z", {"judgment": "met"}),
                ("case", "2025-11-03T23:59:59Z", {"case": "a", "verdict": "met"}),
                ("case", "2025-11-03T23:59:59Z", {"case": "b", "verdict": "not_met"})]
        saved, cwd = dict(os.environ), os.getcwd()
        os.environ.update(self.env)
        os.chdir(self.tmp)
        try:
            first = calendar_rows.append_rows(self.ctl, "t", rows, "batch-pack")
            again = calendar_rows.append_rows(self.ctl, "t", rows, "batch-pack")
        finally:
            os.chdir(cwd)
            os.environ.clear()
            os.environ.update(saved)
        self.assertEqual([r.get("already_recorded", False) for r in first], [False] * 3)
        self.assertEqual([r.get("already_recorded", False) for r in again], [True] * 3)
        self.assertEqual([(r["record_id"], r["book_id"], r["seq"]) for r in again],
                         [(r["record_id"], r["book_id"], r["seq"]) for r in first])
        self.assertEqual(len(self.records_of("case")), 2)

    def records_of(self, record_type):
        entries, after = [], 0
        while True:
            page = self.json(self.ctl, "cll", "list", "--profile", "t", "--all", "--after", str(after), "--limit", "1000")
            if not page.get("entries"):
                return [e for e in entries if e.get("record_type") == record_type]
            entries += page["entries"]
            after = page["next_after"]

    def test_the_calendar_counts_the_regrades_of_its_window(self):
        """#862: a re-grade on a day with a run is `◆ 1` in that day's cell, one on a day with none is counted as
        unplaced, one outside the window and one whose label is neither met nor not_met get no row, and the EU
        timeline still builds."""
        period = ("2025-11-01", "2025-11-30")  # whole months: the viewer draws month windows
        self.run_eu("first", period)
        judged = self.judged_reports(period)
        self.assertGreaterEqual(len(judged), 4, "the mock judge decided four clauses met or not met")
        days = {body["period"] for _, body in judged}
        self.assertEqual(days, {"day:2025-11-03", "day:2025-11-04"}, "the two conversations ran on the 3rd and 4th")
        flip = {"met": "not_met", "not_met": "met"}
        ratings = [(judged[0], flip[judged[0][1]["verdict"]], "2025-11-04T15:00:00Z"),  # differs, a day with a run
                   (judged[1], judged[1][1]["verdict"], "2025-11-20T10:00:00Z"),        # concurs, a day with no run
                   (judged[2], judged[2][1]["verdict"], "2025-12-02T10:00:00Z"),        # after the window
                   (judged[3], "not_evaluable", "2025-11-04T16:00:00Z")]                # neither
        ids = [self.publish_own(human_rating_record(body["case_id"], WEEK, rid, label, "rater-1", at, RATER))
               for (rid, body), label, at in ratings]
        contract = json.loads(EU.read_text())["contract"]
        tallies = {}
        for (rid, body), label, _ in ratings:  # the verb's rule: a pair counts only when both are met or not_met
            tally = tallies.setdefault((body["judge_pin_digest"], body["clause_id"]), [0, 0])
            if {label, body["verdict"]} <= {"met", "not_met"}:
                tally[1] += 1
                tally[0] += label == body["verdict"]
        for summary in calibration_summaries([r for r, _, _ in ratings],
                                             {key: tuple(v) for key, v in tallies.items()},
                                             contract, WEEK, "2025-11-09T23:59:59Z"):
            self.publish_own(summary)

        # Sherlock2's refusal rule on evidencebook#1285, on this capsulectl: a not_evaluable pair seals nothing.
        refused = subprocess.run([self.ctl, "book", "record", "append", "adjudication", "--at", ratings[3][2],
                                  "--report-digest", judged[3][0], "--rating-capsule-id", ids[3], "--pack", "probe",
                                  "--profile", "t"], capture_output=True, text=True, env=self.env, cwd=self.tmp,
                                 stdin=subprocess.DEVNULL)
        self.assertNotEqual(refused.returncode, 0, refused.stdout)
        self.assertIn("not both met or not_met", refused.stderr + refused.stdout)
        self.assertEqual(self.records_of("adjudication"), [])

        second = self.run_eu("second", period)
        self.assertEqual(second["calendar"], "drawn")
        self.assertEqual(second["adjudication_rows"], {"left_out": 1, "outside_window": 1, "appended": 2,
                                                       "already_recorded": 0})
        self.assertNotIn("warning", second)
        self.assertEqual(len(self.records_of("adjudication")), 2, "the late and the neither rating have no row")
        text = self.page_text("second/report.html")
        found = re.search(r'data-day="2025-11-04".*?</td>', text, flags=re.S)
        self.assertIsNotNone(found, f"no cell for 2025-11-04 in {len(text)} characters of page; its end: {text[-300:]!r}")
        cell = found.group(0)
        self.assertIn('data-adjudications="1"', cell)
        self.assertIn("◆</span> 1 adjudication recorded", cell)
        # #1233: the cell's count is the pack's declared word ("{n} session"), not the viewer's default ("case")
        self.assertIn('<b class="cv-n">1</b><span class="cv-u"> session</span>', cell)
        # Sherlock2 (#1845): the page says what the counts do not claim, under the card's title
        self.assertIn("Not a finding that the AI system complies, or does not comply, with the EU AI Act.",
                      re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", text)))
        self.assertNotIn("data-adjudications", re.search(r'data-day="2025-11-20".*?</td>', text, flags=re.S).group(0))
        self.assertIn("1 record is dated on a day that did not run, so it is in no cell", text,
                      "the re-grade of the 20th, a day with no run, is counted as unplaced")
        self.assertNotIn("2025-12-02", text, "the late re-grade is not in the dataset")
        # The EU timeline builds over a dataset with adjudication rows: they carry no statement.phase, so its
        # close-out lane selects none (evidencebook report/charts.go, capsule-viewer ts/src/chart-spec.ts).
        self.assertIn('data-view="timeline"', text)


FIXTURE = ROOT / "vectors" / "skills" / "informational-pack"
INFORMATIONAL = "courtesy.courteous_tone"
CASE_A, CASE_B, CASE_C = (f"tau2:airline:task-{n}:trial-0" for n in range(3))


# What the shelf shared by the two classes below leaves, removed by tearDownModule: pytest, which the skills
# checks run this module under, calls that and not unittest's addModuleCleanup.
_AT_MODULE_END = []


def tearDownModule():
    for (cleanup, *args), kwargs in _AT_MODULE_END:
        cleanup(*args, **kwargs)
    _AT_MODULE_END.clear()
    _InformationalPack._built = None


class _InformationalPack(_Shelf):
    """capsule-viewer#1044 end to end: the fixture pack (vectors/skills/informational-pack) judged by its table
    judge over three conversations and reported through judge/report.sh (its case-shelf path, so through
    judge/run_case_set.py too) with a real capsulectl, at two versions: 0.1.0 with one rule marked
    informational, 0.2.0 without it. Case A meets both must-have rules and not the informational one, case B
    misses a must-have rule, and case C has only the informational rule apply. The pack compiles under the
    airline-support-outcomes id in a temporary copy of the repository, with its contracts published there,
    so the airline calendar declaration draws its calendar; nothing is written under this repository.

    The shelf and its reports are built once in a process for the two classes (actionstate#3604), which read the
    same pages for different claims."""
    TASKS = "0,1,2"
    _built = None

    def setUp(self):
        pass  # runs() builds the shelf, once

    def keep_until(self, *cleanup, **kwargs):
        _AT_MODULE_END.append((cleanup, kwargs))

    def runs(self):
        """What each of three report.sh runs on one shelf left: 0.1.0, 0.1.0 again, then 0.2.0. Between the first
        two the book gets the rows the code before capsule-viewer#1044 wrote for the first run's case set."""
        if _InformationalPack._built is None:
            self.build_shelf()
            built = []
            for version in ("0.1.0", "0.1.0", "0.2.0"):
                log, work, page = self.report(version)
                dom = self.page_text(page)
                built.append({
                    "version": version, "log": log, "dom": dom, "calendar": self.calendar(work),
                    "claims": {c["id"]: c["verdict"]
                               for c in json.loads((work / "result-sealed.json").read_text())["claims"]},
                    "contract": hashlib.sha256(self.contract(version).read_bytes()).hexdigest(),
                    "cited_by_a": self.cited_by(dom, work, CASE_A),
                    # the address that opens case C, so its body is drawn; the middle run's is read by no test
                    "case_c": None if len(built) == 1 else self.page_text(f"{page}#case-{CASE_C}"),
                })
                if len(built) == 1:
                    self.seed_case_set_rows(work, version)
            _InformationalPack._built = built
        return _InformationalPack._built

    def build_shelf(self):
        super().setUp()
        self.repo = self.tmp / "repo"
        for _d in ("compiler", "judge", "wording"):
            shutil.copytree(ROOT / _d, self.repo / _d, ignore=shutil.ignore_patterns("tests", "__pycache__"))
        (self.repo / "examples" / "airline-data").mkdir(parents=True)
        for name in ("policy.md", "db.json"):  # run_daily.py DEFAULT_REFERENCE_FILES
            shutil.copy(ROOT / "examples" / "airline-data" / name, self.repo / "examples" / "airline-data" / name)
        source = (FIXTURE / "pack-source.yaml").read_text()
        versions = {"0.1.0": source,
                    "0.2.0": source[:source.index("  - id: courtesy")] + source[source.index("\njudge:") + 1:]}
        self.assertNotIn("courteous_tone", versions["0.2.0"])
        self.specs = {}
        for version, text in versions.items():
            src = self.tmp / f"pack-{version}.yaml"
            src.write_text(text.replace('pack_version: "0.1.0"', f'pack_version: "{version}"'))
            out = self.repo / "packs" / f"fixture-{version}" / "compiled"
            write_pack(pack_compile.load_source(src.read_text()), out, f"packs/fixture-{version}/compiled")
            self.sh(sys.executable, str(self.repo / "compiler" / "evidence_contract.py"), "publish", str(src))
            self.specs[version] = out / "compiled.json"

    def contract(self, version):
        return self.repo / "compiler" / "contracts" / "airline-support-outcomes" / f"{version}.json"

    @staticmethod
    def disclosures(work):
        """{digest: agent_input} of the run's sealed bundle."""
        bundle = json.loads((work / "bundle-wired.json").read_text())
        return {k: d.get("agent_input") or {} for k, d in bundle["disclosures"].items()}

    def cited_by(self, dom, work, case):
        """The "Cited by" line inside `case`'s case bundle record, whose fold carries the full digest (its heading
        shows only a short form): the verdict of each rule that cites it."""
        (digest,) = [k for k, i in self.disclosures(work).items() if i.get("record_type") == "case_bundle"
                     and (i.get("statement") or {}).get("case") == f"urn:{case}"]
        line = re.search(rf'<details[^>]*\sdata-record="{digest}"[^>]*>(?:(?!</?details).)*?'
                         r'<p class="cv-cited-by"[^>]*>Cited by: (.*?)</p>', dom, re.S)
        self.assertIsNotNone(line, f"no Cited by line under {case}'s record")
        return re.sub(r"<[^>]+>", "", line.group(1))

    def seed_case_set_rows(self, work, version):
        """Append this report's calendar rows as the case-set path wrote them before #1044: tagged by the contract_ref,
        the case set's id and a digest of rows that count the informational rule (so case A read not met, and case C,
        whose only applying rule is informational, met)."""
        sys.path.insert(0, str(self.repo / "judge"))
        import calendar_rows
        (set_id,) = [k for k, i in self.disclosures(work).items() if i.get("record_type") == "case_set"]
        claims = json.loads((work / "result-sealed.json").read_text())["claims"]
        rows = []
        for day, case in (("2025-11-03", CASE_A), ("2025-11-04", CASE_B), ("2025-11-05", CASE_C)):
            mine = [c for c in claims if c["id"].startswith(case + "::")]
            rows += [(kind, f"{day}T00:00:00Z", st) for kind, _, st in calendar_rows.day_rows(day, {"claims": mine})]
        self.assertEqual([st["verdict"] for kind, _, st in rows if kind == "case"], ["not_met", "not_met", "met"])
        digest = hashlib.sha256(json.dumps(rows, sort_keys=True).encode()).hexdigest()
        tag = f"airline-support-outcomes@{version}+{set_id[:8]}{digest[:8]}"
        for kind, at, st in rows:
            extra = ["--judgment", st["judgment"]] if kind == "daily_run" else ["--case-id", st["case"], "--verdict", st["verdict"]]
            appended = self.json(self.ctl, "book", "record", "append", kind.replace("_", "-"), "--at", at, *extra,
                                 "--pack", tag, "--profile", "t")
            self.assertFalse(appended.get("already_recorded"), "the older rows are new rows in the book")

    def report(self, version):
        """report.sh --seal over November 2025 at `version`: (run_case_set.py's run.json, its work folder, page)."""
        page = self.tmp / f"page-{version}.html"
        self.sh("bash", str(self.repo / "judge" / "report.sh"), "--spec", str(self.specs[version]), "--profile", "t",
                "--date", "2025-11-03", "--period", "month", "--out", str(page), "--work", str(self.tmp / f"work-{version}"),
                "--capsulectl", self.ctl, "--judge-cmd", f"{sys.executable} {FIXTURE / 'judge.py'}", "--seal")
        run = (self.tmp / f"work-{version}" / "last-run").resolve() / "case-set"
        return json.loads((run / "run.json").read_text()), run / "work", page

    @staticmethod
    def calendar(work):
        """[(case, verdict)] of the case rows the sealed calendar dataset selects (the bundle's dataset
        statement lists them by seq; each row's own record carries its statement)."""
        bundle = json.loads((work / "bundle-wired.json").read_text())
        inputs = [d.get("agent_input") or {} for d in bundle["disclosures"].values()]
        dataset = next(i["statement"]["rows"] for i in inputs if isinstance(i.get("statement"), dict)
                       and isinstance(i["statement"].get("rows"), list))
        seqs = {r["seq"] for r in dataset if r["record_type"] == "case"}
        return sorted((i["statement"]["case"], i["statement"]["verdict"]) for i in inputs
                      if i.get("record_type") == "case" and i.get("seq") in seqs)


@unittest.skipUnless(_book_capsulectl() and _has_jevals(),
                     "set CAPSULECTL and CAPSULECTL_PLUGIN_ROOTS (a capsulectl-book plugin), with jevals installed")
class InformationalPackSealed(_InformationalPack):
    def test_the_page_reads_the_published_contract_and_the_calendar_agrees_with_the_rollup(self):
        texts = {}
        # 0.1.0 twice: between the runs the book gets the rows the code before #1044 wrote for this case set, so the
        # second run shows they, and the first run's own rows, never count a case twice. Then 0.2.0, without the rule.
        for run in self.runs():
            version, log = run["version"], run["log"]
            digest, ref = run["contract"], f"airline-support-outcomes@{version}"
            self.assertEqual(log["contract"], {"contract_ref": ref, "sha256": digest})
            build = log["report_build"]
            self.assertEqual((build["contract_ref"], build["contract_sha256"], build["verdict"]), (ref, digest, "VALID"),
                             "capsulectl read the contract the run checked")
            # Each case once, older rows left out, and the informational rule set aside as the rollup sets it.
            self.assertEqual(run["calendar"], [(CASE_A, "met"), (CASE_B, "not_met"), (CASE_C, "not_evaluable")], version)
            self.assertEqual(run["claims"].get(f"{CASE_A}::{INFORMATIONAL}"), "not_met" if version == "0.1.0" else None)
            text = re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", run["dom"]))
            # Case A's own line on the page: its informational rule shown with its verdict, at 0.1.0 only.
            cited = run["cited_by_a"]
            if version == "0.1.0":
                self.assertIn("Courteous tone · not met: 1", cited)
            else:
                self.assertNotIn("Courteous tone", cited)
            texts[version] = text
        # The second 0.1.0 run seals a new case set (the first run's seal added its reports to the books), so the
        # older rows' set prefix keeps them out here; rows of one set with other verdicts get another tag through
        # their digest (RowsTag, judge/tests/test_calendar_rows.py).
        # The deciding figures of cases A and B are the same with and without the informational rule. The fixture
        # uses a mock judge, so the sentence its verdicts counted names "Mock judge" (capsule-viewer#1346).
        for version, text in texts.items():
            self.assertIn("Mock judge: 1 of 3 conversations met every rule that applied to them.", text, version)
            self.assertIn("1 missed at least one.", text, version)
        self.assertIn("3 informational rule checks are reported apart", texts["0.1.0"])
        self.assertRegex(texts["0.1.0"], r"Courteous tone Informational Judged")
        self.assertNotIn("Courteous tone", texts["0.2.0"])


def _text(html):
    return re.sub(r"\s+", " ", re.sub(r"<[^>]+>", " ", html))


# Step B (capsule-viewer#1044, the viewer's build step, capsule-viewer#1058): how the page reads case C, a conversation
# where only an informational rule applied. The words are capsule-viewer's `*.none-counted` and
# `calendar.legend.informational` (ts/src/wording/contract-report-outcomes.en.json), drawn by the page runtime in the
# capsulectl this runs with (evidencebook-skills#957).
@unittest.skipUnless(_book_capsulectl() and _has_jevals(),
                     "set CAPSULECTL and CAPSULECTL_PLUGIN_ROOTS (a capsulectl-book plugin), with jevals installed")
class InformationalPageStepB(_InformationalPack):
    def case_card(self, dom, case):
        """`case`'s own conversation card, with the folds nested in it."""
        start = re.search(rf'<details[^>]*\sdata-case-card=""[^>]*\sdata-conversation="{re.escape(case)}"[^>]*>', dom)
        cards = dom.count('data-case-card=""')
        self.assertIsNotNone(start, f"no conversation card for {case}: {cards} cards in {len(dom)} characters")
        depth = 0
        for tag in re.compile(r"<(/?)details\b[^>]*>").finditer(dom, start.start()):
            depth += -1 if tag.group(1) else 1
            if not depth:
                return dom[start.start():tag.end()]
        self.fail(f"the card of {case} never closes")

    def line(self, card, mark):
        """The words of the card's own element carrying `mark`."""
        found = re.search(rf'<(span|p)[^>]*\s{mark}[^>]*>(.*?)</\1>', card, re.S)
        self.assertIsNotNone(found, f"no {mark} in the card")
        return _text(found.group(2)).strip()

    def test_a_case_with_only_informational_results_reads_as_such(self):
        first, _, last = self.runs()
        doms = {"0.1.0": first["case_c"], "0.2.0": last["case_c"]}
        card, text = self.case_card(doms["0.1.0"], CASE_C), _text(doms["0.1.0"])
        self.assertIn('data-status="none-counted"', card)
        self.assertEqual(self.line(card, 'data-pill="none-counted"'), "only informational rules applied")
        self.assertEqual(self.line(card, 'class="cwhy"'), "only informational rules applied; they never decide the result")
        # capsule-viewer#1568 renames "resolved" to "met"; the pinned viewer may be on either side
        self.assertRegex(self.line(card, 'data-why="none-counted"'),
                         r"^Only informational rules applied to this conversation, so it counts as neither (resolved|met) nor missed\.$")
        for words in ("1 Informational only · Mock judge · of 3 conversations", "1 had only informational rules that applied."):
            self.assertIn(words, text)
        # capsule-viewer#1365 renames the legend's "case" to "conversation"; the pinned viewer may be on either side
        self.assertRegex(text, r"A (case|conversation) where only informational rules applied is drawn as could not decide\.")
        self.assertNotIn("Nothing applied", text)
        card, text = self.case_card(doms["0.2.0"], CASE_C), _text(doms["0.2.0"])
        self.assertIn('data-status="nothing-applied"', card)
        self.assertEqual(self.line(card, 'data-pill="nothing-applied"'), "no rule applied")
        self.assertRegex(self.line(card, 'data-why="nothing-applied"'),
                         r"^No rule applied to this conversation, so nothing was checked\. It is neither (resolved|met) nor missed\.$")
        self.assertIn("1 Nothing applied · Mock judge · of 3 conversations", text)
        self.assertNotIn("nly informational rules", text)
        self.assertNotIn("Informational only", text)


if __name__ == "__main__":
    unittest.main()
