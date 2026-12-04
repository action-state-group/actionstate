"""scripts/run_case_set.py with a real capsulectl (#847, F): a person's blind re-grades pair with the EU
Result's claims by report digest in the sealed bundle, ratings of other reports stay out, and the bundle
verifies VALID.

Two tau2 conversations go into case books as demo/quickstart/RUNBOOK.md steps 6 and 7 put them, the EU AI
Act pack judges them with the mock judge, and a human rating and calibration summary are sealed into the
profile's own book as scripts/run_weekly.py seals them (scripts/human_rating.py, scripts/calibration_summary.py),
with one more rating of a report this Result does not rest on. The second run's bundle must carry the
calibration claim with the summary and the one paired rating, whose label differs from the judge's verdict.

    CAPSULECTL=<capsulectl> CAPSULECTL_PLUGIN_ROOTS=<folder holding capsulectl-book> \\
        python3 -m unittest tests.test_run_case_set_sealed
"""
import base64
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))

from calibration_summary import calibration_summaries  # noqa: E402
from clause_report import is_clause_report  # noqa: E402
from human_rating import human_rating_record  # noqa: E402

EU = ROOT / "packs" / "eu-ai-act-obligations" / "compiled" / "compiled.json"
RESULTS = ROOT / "airline-data" / "claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"
REPORT_ACTION = "urn:evidencebook-skills:evaluation-report:"
WEEK = "week:2025-W45"  # 3 to 9 November 2025, the days the two conversations are replayed onto


def _book_capsulectl():
    ctl, roots = os.environ.get("CAPSULECTL"), os.environ.get("CAPSULECTL_PLUGIN_ROOTS")
    return ctl if ctl and roots else None


def _has_jevals():
    """The mock judge runs through scripts/judges/jev_judge.py, which imports jevals (RUNBOOK step 1)."""
    import importlib.util
    return importlib.util.find_spec("jevals") is not None


@unittest.skipUnless(_book_capsulectl() and _has_jevals(),
                     "set CAPSULECTL and CAPSULECTL_PLUGIN_ROOTS (a capsulectl-book plugin), with jevals installed")
class RegradesSealed(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="regrades-sealed-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        (self.tmp / "home" / ".config").mkdir(parents=True)
        # The judge command is `python3 scripts/judges/jev_judge.py`: this interpreter, which has jevals, first.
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
        reader = str(ROOT / "demo" / "quickstart" / "tau2_reader.py")
        self.sh(sys.executable, reader, "rows", "--results", str(RESULTS), "--tasks", "0,1", "--no-handoff",
                "--replay-from", "2025-11-03", "--out", "tau2")
        (self.tmp / "tau2" / "pass.json").write_text(self.sh(
            self.ctl, "book", "backfill", "run", "--profile", "t", "--case-books", "--source", "tau2/rows.jsonl"))
        self.sh(sys.executable, reader, "cases", "--plan", "tau2", "--pass", "tau2/pass.json")
        for conv in json.loads((self.tmp / "tau2" / "plan.json").read_text())["conversations"]:
            self.sh(self.ctl, "book", "case", "publish", "--profile", "t", "--case", conv["book_id"],
                    "--request", f"tau2/requests/task-{conv['task_id']}.json")

    def sh(self, *argv):
        proc = subprocess.run(argv, capture_output=True, text=True, env=self.env, cwd=self.tmp, stdin=subprocess.DEVNULL)
        self.assertEqual(proc.returncode, 0, f"{argv[:4]}: {proc.stdout[-2000:]} {proc.stderr[-2000:]}")
        return proc.stdout

    def json(self, *argv):
        return json.loads(self.sh(*argv))

    def run_eu(self, out, period=("2025-11-03", "2025-11-09"), ctl=None):
        log = self.json(sys.executable, str(ROOT / "scripts" / "run_case_set.py"), "--profile", "t", "--spec", str(EU),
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
        label = "met" if verdict == "not_met" else "not_met"  # the person reads it the other way
        rating = human_rating_record(report["case_id"], WEEK, report_id, label, "rater-1", "2025-11-09T23:59:59Z")
        rating_id = self.publish_own(rating)
        other_id = self.publish_own(human_rating_record("tau2:airline:task-9:trial-0", WEEK, "f" * 64, "met",
                                                        "rater-1", "2025-11-09T23:59:59Z"))
        for summary in calibration_summaries([(report_id, report)], [{"report_id": report_id, "rating": label}],
                                             json.loads(EU.read_text())["contract"], WEEK, "2025-11-09T23:59:59Z"):
            summary_id = self.publish_own(summary)

        second = self.run_eu("second")
        self.assertEqual(second["human_regrades"], "rated")
        bundle = json.loads((self.tmp / "second" / "work" / "bundle-wired.json").read_text())
        result = next(d["agent_input"]["statement"] for d in bundle["disclosures"].values()
                      if d["agent_input"].get("record_type") == "evidence_result")
        regrades = result["x-human-regrades"]
        self.assertEqual(regrades["summaries"], [summary_id])
        self.assertEqual([(p["report"], p["rating"]) for p in regrades["pairs"]], [(report_id, rating_id)])
        claim = next(c for c in result["claims"] if c["id"] == regrades["pairs"][0]["claim"])
        self.assertEqual(claim["verdict"], verdict, "the pair's judged side is the claim's own verdict")
        calibration = [c for c in result["claims"] if c.get("type") == "calibration"]
        self.assertEqual([[e["digest"] for e in c["evidence"]] for c in calibration], [[summary_id, rating_id]])
        # The person's side is in the bundle: the rating record itself, with its label.
        carried = {r["capsule_id"] for r in bundle["records"]}
        self.assertIn(rating_id, carried)
        payloads = [json.loads(base64.urlsafe_b64decode(v + "=" * (-len(v) % 4)))
                    for v in bundle["extensions"]["evidencebook/payloads"].values()]
        ratings = [b for b in payloads if isinstance(b, dict) and b.get("record_id") == rating["record_id"]]
        self.assertEqual([(r["label"], r["case"]["digest"]) for r in ratings], [(label, report_id)],
                         "the person's label is in the bundle, citing the report the claim rests on")
        # The bundle lists every record of the log segment it proves complete, so "out" means never cited:
        # no claim's evidence and no pair names a rating of a report this Result does not rest on.
        self.assertNotIn(other_id, {e["digest"] for c in result["claims"] for e in c["evidence"]})
        self.assertNotIn(other_id, {p["rating"] for p in regrades["pairs"]})
        verified = self.json(self.ctl, "verify", "--profile", "t", "--bundle", "second/work/bundle.json")
        self.assertEqual(verified["verdict"], "VALID")

    def records_of(self, record_type):
        entries, after = [], 0
        while True:
            page = self.json(self.ctl, "cll", "list", "--profile", "t", "--all", "--after", str(after), "--limit", "1000")
            if not page.get("entries"):
                return [e for e in entries if e.get("record_type") == record_type]
            entries += page["entries"]
            after = page["next_after"]

    def page_text(self, page):
        """The page as headless Chrome draws it (the viewer draws the calendar in the browser), as
        tests/quickstart_guide.sh reads it."""
        chrome = next((c for c in (os.environ.get("CHROME"), "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
                                   "google-chrome", "chromium", "chrome") if c and shutil.which(c)), None)
        self.assertIsNotNone(chrome, "page text: NOT RUN (no Chrome; set CHROME), so this is not a pass")
        dom = subprocess.run([chrome, "--headless=new", "--use-mock-keychain", "--password-store=basic",
                              f"--user-data-dir={self.tmp / 'chrome'}", "--disable-gpu", "--window-size=1280,2400",
                              "--virtual-time-budget=60000", "--dump-dom", f"file://{self.tmp / page}"],
                             capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=300).stdout
        body = dom[dom.find("<body"):]
        return re.sub(r"<script.*?</script>", "", body, flags=re.S)

    def test_the_calendar_counts_the_regrades_of_its_window(self):
        """#862: a re-grade on a day with a run is `◆ 1` in that day's cell, one on a day with none is counted as
        unplaced, one outside the window and one whose label is neither met nor not_met get no row, the EU
        timeline still builds, and a capsulectl without the kind still builds the case calendar."""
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
        ids = [self.publish_own(human_rating_record(body["case_id"], WEEK, rid, label, "rater-1", at))
               for (rid, body), label, at in ratings]
        contract = json.loads(EU.read_text())["contract"]
        for summary in calibration_summaries([r for r, _, _ in ratings],
                                             [{"report_id": r[0], "rating": label} for r, label, _ in ratings],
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
        self.assertEqual(second["calendar"], "rows appended")
        self.assertEqual(second["adjudication_rows"], {"left_out": 1, "outside_window": 1, "appended": 2,
                                                       "already_recorded": 0})
        self.assertNotIn("warning", second)
        self.assertEqual(len(self.records_of("adjudication")), 2, "the late and the neither rating have no row")
        text = self.page_text("second/report.html")
        cell = re.search(r'data-day="2025-11-04".*?</td>', text, flags=re.S).group(0)
        self.assertIn('data-adjudications="1"', cell)
        self.assertIn("◆</span> 1 adjudication recorded", cell)
        self.assertNotIn("data-adjudications", re.search(r'data-day="2025-11-20".*?</td>', text, flags=re.S).group(0))
        self.assertIn("1 record is dated on a day that did not run, so it is in no cell", text,
                      "the re-grade of the 20th, a day with no run, is counted as unplaced")
        self.assertNotIn("2025-12-02", text, "the late re-grade is not in the dataset")
        # The EU timeline builds over a dataset with adjudication rows: they carry no statement.phase, so its
        # close-out lane selects none (evidencebook report/charts.go, capsule-viewer ts/src/chart-spec.ts).
        self.assertIn('data-view="timeline"', text)

        # A capsulectl-book without the kind (as 36ce461 answers): its help for `adjudication` is the parent's,
        # and the kind is unknown. The case calendar is still built and run.json says why no row was appended.
        older = self.tmp / "older-capsulectl"
        older.write_text(f"""#!/bin/sh
if [ "$1 $2 $3 $4" = "book record append adjudication" ]; then
  shift 4
  case " $* " in *" --help "*) exec "{self.ctl}" book record append --help ;; esac
  echo 'unknown command "adjudication" for "capsulectl book record append"' >&2
  exit 2
fi
exec "{self.ctl}" "$@"
""")
        older.chmod(0o755)
        third = self.run_eu("third", period, ctl=str(older))
        self.assertEqual(third["calendar"], "rows appended")
        self.assertIn("no `book record append adjudication`", third["adjudication_rows"]["skipped"])
        text = self.page_text("third/report.html")
        self.assertIn('data-view="calendar"', text)
        self.assertNotIn("data-adjudications", text, "this calendar selects no re-grade row")


if __name__ == "__main__":
    unittest.main()
