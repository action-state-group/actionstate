"""judge/report.sh's own wiring, run for real against stand-ins.

A temp copy of the repo's compiler/ and judge/ has run_daily.py, rollup_day.py and run_case_set.py replaced
by stubs (rollup_day writes one Result v0 per day in STUB_DAYS, the way the
real one writes every day in the book under the pin), and --capsulectl is a
stub that records the Result handed to `book result build`. That isolates
what report.sh itself decides: which days it reports, which files it reads
from --work, the judge backend it sets, and the title it seals.
"""
import hashlib
import json
import os
import pathlib
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
BASH = shutil.which("bash")


def _system_bash_3():
    """macOS's /bin/bash, which is still bash 3.2, when this machine has it: report.sh
    must run there, and a bash 5 earlier on PATH (Homebrew, or Linux CI) would hide a
    bash-4-only construct."""
    if not os.path.exists("/bin/bash"):
        return None
    out = subprocess.run(["/bin/bash", "-c", "echo ${BASH_VERSINFO[0]}"], capture_output=True, text=True)
    return "/bin/bash" if out.stdout.strip() == "3" else None


BASH_3 = _system_bash_3()

STUB_RUN_DAILY = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
argv = sys.argv[1:]
if "--check-shelf" in argv:  # the once-per-report strict read of the range's case books, before any day
    with open(os.environ["STUB_LOG"], "a") as f:
        f.write(json.dumps({"script": "check_shelf", "argv": argv}) + "\n")
    if os.environ.get("STUB_CHECK_SHELF_FAILS"):
        print('{"evidence_unavailable": "get failed"}')
        sys.exit(2)
    sys.exit(0)
import datetime
first = datetime.date.fromisoformat(argv[argv.index("--date") + 1])
last = datetime.date.fromisoformat(argv[argv.index("--through") + 1]) if "--through" in argv else first
# One process for the range, as the real script runs it: each day is logged as a call of that day alone.
for n in range((last - first).days + 1):
    day = (first + datetime.timedelta(days=n)).isoformat()
    day_argv = [a for k, a in enumerate(argv) if a != "--through" and (k == 0 or argv[k - 1] != "--through")]
    day_argv[day_argv.index("--date") + 1] = day
    out = pathlib.Path(argv[argv.index("--out") + 1]) / f"day-{day}"
    out.mkdir(parents=True, exist_ok=True)
    # The day's cases: one for a day the stub's rollup writes a result for, and for a day named in
    # STUB_CASES_NO_RESULT (cases the rollup left out); none otherwise.
    cases = 1 if day in os.environ.get("STUB_DAYS", "").split(",") + os.environ.get("STUB_CASES_NO_RESULT", "").split(",") else 0
    (out / "run.json").write_text(json.dumps({"day": day, "cases": cases}))
    if day in os.environ.get("STUB_FAIL_DAY", "").split(","):
        print('{"evidence_unavailable": "stub: this day cannot be run"}')
        sys.exit(2)
    with open(os.environ["STUB_LOG"], "a") as f:
        f.write(json.dumps({"script": "run_daily", "JEV_JUDGE_BACKEND": os.environ.get("JEV_JUDGE_BACKEND"),
                            "argv": day_argv}) + "\n")
'''

STUB_ROLLUP_DAY = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from result_v0 import build_result_v0_for_day
argv = sys.argv[1:]
out = pathlib.Path(argv[argv.index("--out") + 1])
out.mkdir(parents=True, exist_ok=True)
with open(os.environ["STUB_LOG"], "a") as f:
    f.write(json.dumps({"script": "rollup_day", "JEV_JUDGE_BACKEND": os.environ.get("JEV_JUDGE_BACKEND"),
                        "argv": argv}) + "\n")
for day in filter(None, os.environ.get("STUB_DAYS", "").split(",")):
    doc = build_result_v0_for_day(f"day:{day}", [(f"case-{day}", {"c1": "met"}, {"c1": ["ab" * 32]},
                                                  {"c1": "judged"})],
                                  f"{day}T23:59:59Z", ("c1",), "stub-pack@1")
    (out / f"result-v0-{day}.json").write_text(json.dumps(doc))
if os.environ.get("STUB_CALIBRATION"):
    (out / "calibration-records.json").write_text(os.environ["STUB_CALIBRATION"])
if os.environ.get("STUB_CALIBRATION_BODIES"):
    # The profile book's records in log order, through the real calibration_records, as
    # judge/rollup_day.py writes calibration-records.json.
    from calibration_claims import calibration_records
    bodies = [tuple(pair) for pair in json.loads(os.environ["STUB_CALIBRATION_BODIES"])]
    (out / "calibration-records.json").write_text(json.dumps(calibration_records(
        bodies, os.environ["STUB_CALIBRATION_PREFIX"], os.environ["STUB_CALIBRATION_PIN"])))
'''

STUB_CAPSULECTL = r'''#!/usr/bin/env python3
import json, os, shutil, sys
argv = sys.argv[1:]
def opt(name):
    return argv[argv.index(name) + 1]
cap = os.environ["STUB_CAPTURE"]
with open(os.path.join(cap, "calls.log"), "a") as f:  # every call, a probe or a read included
    f.write(json.dumps(argv) + "\n")
if os.environ.get("STUB_R1_AT") and " ".join(argv).startswith(os.environ["STUB_R1_AT"]):
    print(json.dumps({"spec_version": "capsule-cli-result/v1", "error_class": "conflict", "requirement": "conflict",
                      "reason": "from capsulectl", "retryable": False, "available_actions": []}, indent=2))
    sys.exit(2)
if argv[:3] == ["book", "result", "build"]:
    shutil.copy(opt("--result"), os.path.join(cap, "sealed-result.json"))
    if "--plan" in argv:
        shutil.copy(opt("--plan"), os.path.join(cap, "plan.json"))
    shutil.copy(opt("--result"), opt("--out"))
    print(json.dumps({"record_id": "rec-1"}))
elif argv[:4] == ["book", "record", "append", "rows"]:
    if "--help" in argv:
        # A capsulectl without the batch verb prints `append`'s own help and exits 0.
        print("Usage:\n  capsulectl book record append [command]" if os.environ.get("STUB_NO_ROWS_VERB")
              else "Flags:\n      --file string   The rows, JSON Lines")
    else:
        lines = [json.loads(l) for l in sys.stdin.read().splitlines()]
        written = 1 if os.environ.get("STUB_APPEND_FAILS") else len(lines)
        with open(cap + "/appends.log", "a") as f:
            f.write("".join(json.dumps(l) + "\n" for l in lines[:written]))
        with open(cap + "/rows-calls.log", "a") as f:
            f.write("1\n")
        receipts = [{"record_id": f"r{n}", "seq": n, "book_id": "book-1", "already_recorded": False}
                    for n in range(1, written + 1)]
        if os.environ.get("STUB_APPEND_FAILS"):
            print(json.dumps({"rows": receipts, "failed": {"line": 2, "error": "the store is locked"}}))
            sys.exit("book record append rows: the store is locked")
        print(json.dumps({"rows": receipts}))
elif argv[:3] == ["book", "case", "list"]:
    if os.environ.get("STUB_CASE_LIST_FAILS"):
        sys.exit("store cannot be opened")
    if os.environ.get("STUB_CASE_LIST_ANSWER"):
        print(os.environ["STUB_CASE_LIST_ANSWER"])
        sys.exit(0)
    # A profile with no case shelf: the verb answers an empty list, as capsulectl does.
    print(json.dumps({"cases": [{"case": c} for c in filter(None, os.environ.get("STUB_CASE_BOOKS", "").split(","))]}))
elif argv[:3] == ["book", "window", "list"]:
    sys.exit("this store is not split by window")
elif argv[:3] == ["book", "report", "check"]:
    print(json.dumps({"page": "match", "bundle_verification": "VALID"}))
elif argv[:2] == ["profile", "show"]:
    print(json.dumps({"Checkpoint": {"TrustedKeys": os.environ.get("STUB_TRUSTED", "cd" * 32).split(",")}}))
elif argv[:3] == ["cll", "checkpoint", "create"]:
    print("{}")
elif argv[:1] == ["disclose"]:
    json.dump({"records": [], "completeness_certificate": {"memberships": {}}}, open(opt("--out"), "w"))
elif argv[:3] == ["book", "report", "build"]:
    if "--help" in argv:
        # As cobra lists flags; a capsulectl without --charts (#916) lists none.
        print("      --receipts string\n      --require-receipt-state")
        if not os.environ.get("STUB_NO_CHARTS"):
            print("      --charts string   A JSON list of view entries")
        if not os.environ.get("STUB_NO_CONTRACT"):
            print("      --contract string\n      --contract-digest string")
        sys.exit(0)
    with open(os.path.join(cap, "report-builds.log"), "a") as f:
        f.write(json.dumps(argv) + "\n")
    if os.path.exists(opt("--out")):  # as capsulectl: --out is a new file
        sys.exit("--out " + opt("--out") + " already exists; nothing was overwritten; pass another path")
    if "--charts" in argv:
        if os.environ.get("STUB_REFUSE_CHARTS"):
            open(opt("--out"), "w").write("<html>partial</html>")  # what a refused build may leave behind
            print(os.environ.get("STUB_BUILD_PRINTS", "{}"))
            sys.exit(os.environ["STUB_REFUSE_CHARTS"])
        shutil.copy(opt("--charts"), os.path.join(cap, "charts.json"))
    if "--charts" not in argv and os.environ.get("STUB_REFUSE_PLAIN"):
        sys.exit(os.environ["STUB_REFUSE_PLAIN"])
    shutil.copy(opt("--presentation"), os.path.join(cap, "page-presentation.json"))
    open(opt("--out"), "w").write("<html></html>")
    print(os.environ.get("STUB_BUILD_PRINTS", "{}"))
else:
    sys.exit("stub capsulectl: unexpected call " + " ".join(argv))
'''


STUB_RUN_CASE_SET = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
argv = sys.argv[1:]
with open(os.environ["STUB_LOG"], "a") as f:
    f.write(json.dumps({"script": "run_case_set", "JEV_JUDGE_BACKEND": os.environ.get("JEV_JUDGE_BACKEND"),
                        "argv": argv}) + "\n")
if os.environ.get("STUB_CASE_SET_ANCHOR") == "check":
    print(json.dumps({"evidence_unavailable": "the bundle is not anchored under the given holder checkpoint key (x)"}))
    sys.exit(2)
if os.environ.get("STUB_CASE_SET_ANCHOR") == "case":
    print(json.dumps({"evidence_unavailable": "case urn:a: its bundle is not anchored under the holder checkpoint key the "
                                              "set is checked under (ab); a case bundle under another key is not the holder's case"}))
    sys.exit(2)
out = pathlib.Path(argv[argv.index("--out") + 1])
out.mkdir(parents=True, exist_ok=True)
(out / "report.html").write_text("<html>case set</html>")
(out / "run.json").write_text(json.dumps({"calendar": os.environ.get("STUB_CASE_SET_CALENDAR", "drawn")}))
print(json.dumps({"cases": 1, "reports_new": 0}))
'''


STUB_REPORT_SPEC = r'''#!/usr/bin/env python3
import json, os, sys
with open(os.environ["STUB_LOG"], "a") as f:
    f.write(json.dumps({"script": "report_spec", "argv": sys.argv[1:]}) + "\n")
print(json.dumps({"spec": "stub", "groups": []}))
'''


def _exe(path, text):
    path.write_text(text)
    path.chmod(path.stat().st_mode | stat.S_IXUSR)



@unittest.skipIf(BASH is None or shutil.which("jq") is None, "needs bash and jq")
class ReportShJudgedPath(unittest.TestCase):
    bash = BASH

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-report-sh-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        for _d in ("compiler", "judge", "wording", "python/evidencebook"):
            shutil.copytree(ROOT / _d, self.tmp / _d, ignore=shutil.ignore_patterns("tests", "__pycache__"))
        _exe(self.tmp / "judge" / "run_daily.py", STUB_RUN_DAILY)
        _exe(self.tmp / "judge" / "rollup_day.py", STUB_ROLLUP_DAY)
        _exe(self.tmp / "judge" / "run_case_set.py", STUB_RUN_CASE_SET)
        self.ctl = self.tmp / "capsulectl"
        _exe(self.ctl, STUB_CAPSULECTL)
        # A compiled pack contract NOT named compiled.json: no presentation
        # block, so the presentation-digest steps are skipped here (they are
        # tested in compiler/tests/test_presentation_digest.py).
        self.spec = self.tmp / "contract.json"
        self.spec.write_text(json.dumps({"contract": "stub-pack", "clauses": [{"id": "c1"}],
                                         "judge": {"model_id": "jev-1.13.0"}}))
        self.capture = self.tmp / "capture"
        self.capture.mkdir()
        self.log = self.tmp / "stub.log"

    def run_report(self, *args, days="2026-10-01,2026-10-02", env_extra=None, work=None, keep_out=False, out=None):
        """report.sh with the stubs. Each call starts with no page at --out (as a fresh run does), unless
        keep_out: a page an earlier call left there stays."""
        if not keep_out:
            (self.tmp / "report.html").unlink(missing_ok=True)
        env = dict(os.environ)
        env.pop("JEV_JUDGE_BACKEND", None)
        env.update({"STUB_LOG": str(self.log), "STUB_CAPTURE": str(self.capture), "STUB_DAYS": days,
                    "PATH": f"{pathlib.Path(sys.executable).parent}{os.pathsep}{env.get('PATH', '')}"})
        env.update(env_extra or {})
        cmd = [self.bash, str(self.tmp / "judge" / "report.sh"), "--spec", str(self.spec), "--profile", "p",
               "--out", str(out or self.tmp / "report.html"), "--capsulectl", str(self.ctl),
               "--work", str(work or self.tmp / "work"), *args]
        return subprocess.run(cmd, capture_output=True, text=True, env=env, timeout=120)

    def sealed(self):
        return json.loads((self.capture / "sealed-result.json").read_text())

    def calls(self, script):
        return [json.loads(line) for line in self.log.read_text().splitlines()
                if json.loads(line)["script"] == script]

    # Every failed run ends its stdout with one capsule-cli-result/v1 object (evidencebook#2430, R1).
    # First the refusals before anything reaches capsulectl; the bash 3.2 subclass runs them again.
    def refuse(self, status, *argv):
        with tempfile.TemporaryDirectory() as cwd:
            done = subprocess.run([self.bash, str(ROOT / "judge" / "report.sh"), *argv], capture_output=True, text=True,
                                  stdin=subprocess.DEVNULL, cwd=cwd)
        self.assertEqual(done.returncode, status, done.stderr)
        objects = [json.loads(line) for line in done.stdout.splitlines() if line.startswith("{")]
        self.assertEqual(len(objects), 1, done.stdout)
        self.assertTrue(done.stdout.rstrip().splitlines()[-1].startswith("{"), done.stdout)
        self.assertEqual((objects[0]["spec_version"], objects[0]["error_class"]),
                         ("capsule-cli-result/v1", "invalid_input"))
        return done

    def test_missing_malformed_and_refused_input(self):
        spec = ROOT / "packs" / "airline-support-outcomes" / "compiled" / "compiled.json"
        with tempfile.TemporaryDirectory() as d:
            d = pathlib.Path(d)
            (d / "bad.yaml").write_text("just: text\n")
            (d / "compiled.json").write_bytes(spec.read_bytes())  # alone, so no pack wording is checked first

            def args(spec, out, date="2026-01-05"):
                return ["--spec", str(spec), "--profile", "p", "--date", date, "--out", str(d / out),
                        "--capsulectl", "/no/such"]

            for name, status, argv in [("no arguments", 2, []), ("missing spec", 2, args(d / "none.json", "r.html")),
                                       ("page name", 2, args(spec, "r.txt")), ("not a spec", 1, args(d / "bad.yaml", "r.html")),
                                       ("bad date", 1, args(d / "compiled.json", "r.html", "yesterday"))]:
                with self.subTest(name):
                    self.refuse(status, *argv)

    def test_an_option_with_no_value_keeps_status_1(self):
        self.refuse(1, "--spec")

    def test_an_option_that_takes_no_value_still_prints_the_usage(self):
        for option in ("--help", "--no-such-option"):
            with self.subTest(option):
                self.assertIn("usage: report.sh", self.refuse(2, option).stderr)

    def objects(self, proc):
        found, decoder = [], json.JSONDecoder()
        text = proc.stdout
        for m in re.finditer(r"(?m)^\{", text):
            value, _ = decoder.raw_decode(text, m.start())
            if isinstance(value, dict) and value.get("spec_version") == "capsule-cli-result/v1":
                found.append(value)
        return found

    def test_a_capsulectl_steps_own_object_is_passed_on_once(self):
        for command in ("profile show", "book case list", "book result build", "cll checkpoint create", "disclose"):
            with self.subTest(command=command):
                env = {"STUB_R1_AT": command}
                if command == "profile show":
                    env["STUB_CASE_BOOKS"] = "a"
                proc = self.run_report("--date", "2026-10-01", days="2026-10-01", env_extra=env)
                # The case listing failing stops the run with 1, as before; the others keep capsulectl's own status.
                self.assertEqual(proc.returncode, 1 if command == "book case list" else 2, proc.stderr)
                self.assertEqual([o["reason"] for o in self.objects(proc)], ["from capsulectl"], proc.stdout)

    def test_a_failed_capability_probe_passes_capsulectls_object_on(self):
        receipts = self.tmp / "receipts.json"
        receipts.write_text("[]")
        deals = self.tmp / "deals.json"
        deals.write_text(json.dumps({"evaluator": "inference_deals", "clauses": []}))
        for name, extra in (("receipts", ("--receipts", str(receipts))), ("settlement", ("--spec", str(deals)))):
            with self.subTest(name):
                proc = self.run_report("--date", "2026-10-01", *extra, days="2026-10-01",
                                       env_extra={"STUB_R1_AT": "book report build --help"})
                self.assertEqual(proc.returncode, 2, proc.stderr)
                self.assertEqual([o["reason"] for o in self.objects(proc)], ["from capsulectl"], proc.stdout)

    def test_a_failed_page_build_or_check_passes_capsulectls_object_on(self):
        for command, args in (("book report build --profile", ()), ("book report check", ("--seal",))):
            with self.subTest(command):
                proc = self.run_report("--date", "2026-10-01", *args, days="2026-10-01",
                                       env_extra={"STUB_R1_AT": command})
                self.assertEqual(proc.returncode, 1, proc.stderr)
                self.assertEqual([o["reason"] for o in self.objects(proc)], ["from capsulectl"], proc.stdout)

    def test_an_object_that_cannot_be_printed_is_said_on_stderr(self):
        (self.tmp / "python" / "evidencebook" / "failure.py").unlink()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", env_extra={"STUB_FAIL_DAY": "2026-10-01"})
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertIn("the failure object could not be printed", proc.stderr)

    def test_cdpath_does_not_lose_the_object(self):
        done = subprocess.run([self.bash, "judge/report.sh", "--spec"], cwd=ROOT, env={**os.environ, "CDPATH": "."},
                              capture_output=True, text=True, stdin=subprocess.DEVNULL)
        self.assertEqual(done.returncode, 1, done.stderr)
        self.assertEqual([o["error_class"] for o in self.objects(done)], ["invalid_input"], done.stdout)

    def test_a_late_failure_prints_one_object_and_leaves_no_build_folder(self):
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", env_extra={"STUB_FAIL_DAY": "2026-10-01"})
        self.assertEqual(proc.returncode, 1, proc.stderr)
        self.assertEqual([o["error_class"] for o in self.objects(proc)], ["operation_failed"], proc.stdout)
        self.assertEqual(list(self.tmp.rglob(".report-build.*")), [])

    def test_a_case_shelf_is_reported_by_run_case_set_over_the_range_after_the_daily_runs(self):
        books = {"STUB_CASE_BOOKS": "urn:a,urn:b"}
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-02", "--seal", "--title", "T",
                               env_extra=books)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual([c["argv"][c["argv"].index("--date") + 1] for c in self.calls("run_daily")],
                         ["2026-10-01", "2026-10-02"])
        self.assertEqual(self.calls("rollup_day"), [], "a Result over case books cites case bundles: not rollup_day's")
        (call,) = self.calls("run_case_set")
        argv = call["argv"]
        given = {k: argv[argv.index(k) + 1] for k in ("--from", "--to", "--date", "--generated-at",
                                                      "--holder-checkpoint-key", "--judge-backend",
                                                      "--judge-model-id", "--period-label", "--title")}
        self.assertEqual(given, {"--from": "2026-10-01", "--to": "2026-10-02", "--date": "2026-10-02",
                                 "--generated-at": "2026-10-02T23:59:59Z", "--holder-checkpoint-key": "cd" * 32,
                                 "--judge-backend": "mock", "--judge-model-id": "jev-1.13.0",
                                 "--period-label": "2026-10-01 to 2026-10-02", "--title": "T"})
        self.assertIn("--seal", argv)
        self.assertIn("--reuse-only", argv)
        # Not given, so run_case_set.py's own default judge command, the one run_daily.py was given.
        self.assertNotIn("--judge-cmd", argv)
        self.assertEqual((self.tmp / "report.html").read_text(), "<html>case set</html>")
        self.assertEqual(self.record()["calendar"], "drawn", "run_case_set.py's run.json says how the page went")

    def test_the_range_s_case_books_are_read_once_before_any_day_and_a_failed_read_stops_the_report_first(self):
        # The daily runs read a book only when their day needs it, so the report reads every book of the range once,
        # strictly, before it judges or seals anything (evidencebook#2477).
        books = {"STUB_CASE_BOOKS": "urn:a,urn:b"}
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-02", "--seal", "--title", "T", env_extra=books)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        order = [json.loads(l)["script"] for l in self.log.read_text().splitlines()]
        self.assertEqual(order[:3], ["check_shelf", "run_daily", "run_daily"])
        (check,) = self.calls("check_shelf")
        argv = check["argv"]
        self.assertEqual([argv[argv.index(k) + 1] for k in ("--from", "--to")], ["2026-10-01", "2026-10-02"])
        self.log.unlink()
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-02", "--seal", "--title", "T",
                               env_extra=dict(books, STUB_CHECK_SHELF_FAILS="1"))
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("cannot be read", proc.stderr)
        self.assertEqual([c["script"] for c in map(json.loads, self.log.read_text().splitlines())], ["check_shelf"],
                         "no day was judged and nothing was reported after the failed read")

    def test_a_one_day_case_shelf_is_labelled_with_the_day_once_and_a_named_period_keeps_its_window(self):
        books = {"STUB_CASE_BOOKS": "urn:a,urn:b"}
        proc = self.run_report("--date", "2026-10-05", "--seal", env_extra=books)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        (call,) = self.calls("run_case_set")
        argv = call["argv"]
        self.assertEqual([argv[argv.index(k) + 1] for k in ("--from", "--to", "--period-label")],
                         ["2026-10-05", "2026-10-05", "2026-10-05 (UTC)"])
        proc = self.run_report("--date", "2026-10-05", "--period", "week", "--now", "2026-10-06T00:00:00Z",
                               days="2026-10-05", env_extra=books)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        argv = self.calls("run_case_set")[-1]["argv"]
        self.assertEqual(argv[argv.index("--period-label") + 1],
                         "2026-10-05 to 2026-10-05 (week, through 2026-10-05, period open)")

    def test_a_case_shelf_with_a_calendar_pack_and_a_capsulectl_without_charts_stops_before_judging(self):
        self.calendar_pack()
        earlier = self.earlier_page()
        proc = self.run_report("--date", "2026-10-01", "--seal", keep_out=True,
                               env_extra={"STUB_CASE_BOOKS": "urn:a", "STUB_NO_CHARTS": "1"})
        self.assert_stopped_before_judging(proc, "has no --charts", earlier, seal=True)
        self.assertFalse(self.log.exists(), "neither the daily runs nor run_case_set.py ran")

    def test_a_case_shelf_run_that_builds_no_page_keeps_the_earlier_page_and_records_why(self):
        earlier = self.earlier_page()
        proc = self.run_report("--date", "2026-10-01", keep_out=True,
                               env_extra={"STUB_CASE_BOOKS": "urn:a", "STUB_CASE_SET_ANCHOR": "check"})
        self.assertNotEqual(proc.returncode, 0)
        self.assertEqual((self.tmp / "report.html").read_bytes(), earlier)
        self.assertTrue(self.record()["calendar"].startswith("none: run_case_set.py built no page"))

    def test_a_case_shelf_refuses_what_run_case_set_cannot_carry_and_an_unclear_holder_key(self):
        books = {"STUB_CASE_BOOKS": "urn:a"}
        proc = self.run_report("--date", "2026-10-01", "--attach-input-originals", env_extra=books)
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("do not apply to a report over case books", proc.stderr + proc.stdout)
        proc = self.run_report("--date", "2026-10-01", env_extra=dict(books, STUB_TRUSTED=f"{'cd' * 32},{'ef' * 32}"))
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("does not trust exactly one checkpoint key: give --holder-checkpoint-key", proc.stderr + proc.stdout)
        # Both refused before a day is judged: a judge is never paid for a report that cannot be built.
        self.assertFalse(self.log.exists() and self.calls("run_daily"), "refused only after judging")
        self.assertFalse(self.log.exists() and self.calls("run_case_set"))
        # An explicit key is passed on as given; the page check, not report.sh, says whether it is the anchor's.
        proc = self.run_report("--date", "2026-10-01", "--holder-checkpoint-key", "AB" * 32,
                               env_extra=dict(books, STUB_TRUSTED=f"{'cd' * 32},{'ef' * 32}"))
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        (call,) = self.calls("run_case_set")
        self.assertEqual(call["argv"][call["argv"].index("--holder-checkpoint-key") + 1], "AB" * 32)

    def test_a_refused_holder_key_says_the_judgments_are_kept(self):
        for where in ("case", "check"):  # a case bundle under another key, or the set's anchor
            proc = self.run_report("--date", "2026-10-01", "--holder-checkpoint-key", "ab" * 32,
                                   env_extra={"STUB_CASE_BOOKS": "urn:a", "STUB_CASE_SET_ANCHOR": where})
            self.assertNotEqual(proc.returncode, 0, where)
            out = proc.stderr + proc.stdout
            self.assertIn("capsulectl refused the set under --holder-checkpoint-key", out, where)
            self.assertIn("judgments and Closes are kept", out, where)
            self.assertIn("a rerun judges nothing again", out, where)

    def test_a_shelf_that_cannot_be_read_stops_before_any_judging(self):
        proc = self.run_report("--date", "2026-10-01", env_extra={"STUB_CASE_LIST_FAILS": "1"})
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("book case list failed", proc.stderr + proc.stdout)
        self.assertFalse(self.log.exists() and self.calls("run_daily"), "a failed shelf read was taken for no shelf")
        for answer in ("{}", '{"cases": null}', '{"cases": {}}'):
            proc = self.run_report("--date", "2026-10-01", env_extra={"STUB_CASE_LIST_ANSWER": answer})
            self.assertNotEqual(proc.returncode, 0, answer)
            self.assertIn("book case list failed", proc.stderr + proc.stdout)
            self.assertFalse(self.log.exists() and self.calls("run_daily"), answer)

    def test_a_two_day_book_reports_only_the_day_asked_for(self):
        proc = self.run_report("--date", "2026-10-02")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        claim_ids = [c["id"] for c in self.sealed()["claims"]]
        self.assertTrue(claim_ids)
        self.assertTrue(all("2026-10-02" in cid for cid in claim_ids), claim_ids)

    def test_the_weeks_calibration_records_are_cited_in_the_sealed_result_even_for_one_day(self):
        records = {"summaries": [{"capsule_id": "s1", "week": "week:2026-W40", "computed_at": "2026-10-04T23:59:59Z"}],
                   "ratings": [{"capsule_id": "r1", "week": "week:2026-W40", "case_digest": "ab" * 32},
                               {"capsule_id": "r2", "week": "week:2026-W40", "case_digest": "ef" * 32}]}
        proc = self.run_report("--date", "2026-10-02", env_extra={"STUB_CALIBRATION": json.dumps(records)})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        claims = self.sealed()["claims"]
        calibration = [c for c in claims if c.get("type") == "calibration"]
        self.assertEqual(len(calibration), 1)
        self.assertEqual([e["digest"] for e in calibration[0]["evidence"]], ["s1", "r1"])  # r2 rates no cited report
        self.assertEqual(len(claims), 2)

    def test_a_week_with_two_summaries_cites_its_newest_and_each_rating_once(self):
        # Two sittings sealed two summaries for one week and pin before #853, both stamped
        # with the week's end; summary-id order ("a" < "z") is the reverse of log order, so
        # only log order picks the newest (#852).
        pin, prefix = "aa" * 32, "urn:evidencebook-skills:calibration-summary:stub-pack:"
        summary = {"record_version": "calibration-summary/v1", "computed_at": "2026-10-04T23:59:59Z",
                   "judge_pin": {"digest": pin}}
        rating = {"record_version": "human-rating/v1", "record_id": "urn:r:1:week:2026-W40",
                  "case": {"digest": "ab" * 32}}
        bodies = [["z-older", dict(summary, record_id=f"{prefix}week:2026-W40:{pin[:16]}")],
                  ["r1", rating],
                  ["a-newer", dict(summary, record_id=f"{prefix}week:2026-W40:{pin[:16]}")]]
        proc = self.run_report("--date", "2026-10-02", env_extra={
            "STUB_CALIBRATION_BODIES": json.dumps(bodies), "STUB_CALIBRATION_PREFIX": prefix,
            "STUB_CALIBRATION_PIN": pin})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        claims = self.sealed()["claims"]
        calibration = [c for c in claims if c.get("type") == "calibration"]
        self.assertEqual([[e["digest"] for e in c["evidence"]] for c in calibration], [["a-newer", "r1"]])
        self.assertEqual(len(claims), 2)

    def test_a_week_outside_the_window_is_not_cited(self):
        records = {"summaries": [{"capsule_id": "s1", "week": "week:2026-W45", "computed_at": "2026-11-08T23:59:59Z"}],
                   "ratings": []}
        proc = self.run_report("--date", "2026-10-02", env_extra={"STUB_CALIBRATION": json.dumps(records)})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertFalse([c for c in self.sealed()["claims"] if c.get("type") == "calibration"])

    def test_a_range_takes_every_day_in_it_and_nothing_outside(self):
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-02",
                               days="2026-09-30,2026-10-01,2026-10-02,2026-10-03")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        days = sorted({c["id"].split("::")[0] for c in self.sealed()["claims"]})
        self.assertEqual(days, ["case-2026-10-01", "case-2026-10-02"])

    def test_a_day_in_the_range_with_no_result_is_an_empty_day_not_a_failure(self):
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-03", days="2026-10-01,2026-10-03")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertIn("empty days, shown as not run", proc.stdout)
        days = sorted({c["id"].split("::")[0] for c in self.sealed()["claims"]})
        self.assertEqual(days, ["case-2026-10-01", "case-2026-10-03"])
        empty = list(self.tmp.glob("work/last-run/empty-days.txt"))
        self.assertEqual(empty[0].read_text().split(), ["2026-10-02"])

    def test_a_range_with_one_populated_day_still_states_the_requested_range(self):
        spec = json.loads(self.spec.read_text())
        spec["title"] = "Stub pack"
        self.spec.write_text(json.dumps(spec))
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-03", days="2026-10-02")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.sealed()["view"]["title"], "Stub pack — 2026-10-01 to 2026-10-03")

    def test_a_day_whose_cases_the_rollup_left_out_is_not_an_empty_day(self):
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-03", days="2026-10-01,2026-10-03",
                               env_extra={"STUB_CASES_NO_RESULT": "2026-10-02"})
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("no judged result for 2026-10-02", proc.stderr)
        self.assertFalse((self.capture / "sealed-result.json").exists())

    def calendar_pack(self):
        """The spec as the airline pack, whose chart_views declaration has a calendar."""
        spec = self.tmp / "calendar-pack.json"  # not compiled.json: no presentation block to seal here
        spec.write_text(json.dumps({"contract": "airline-support-outcomes/v1", "contract_ref": "airline-support-outcomes@9",
                                    "clauses": [{"id": "c1"}], "judge": {"model_id": "jev-1.13.0"}}))
        self.spec = spec

    def appends(self):
        return [json.loads(l) for l in (self.capture / "appends.log").read_text().splitlines()]

    def test_a_calendar_pack_has_its_days_rows_appended_and_the_result_built_over_the_plan(self):
        self.calendar_pack()
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-03", days="2026-10-01,2026-10-03")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual((self.capture / "rows-calls.log").read_text(), "1\n", "one call for every row")
        kinds = [a["type"] for a in self.appends()]
        self.assertEqual(kinds, ["daily-run", "case", "daily-run", "case"])  # 10-02 is empty: no daily_run
        # One tag on every row and in the plan's filter: the contract_ref and a digest of the rows (#1044), so a
        # rerun with other verdicts, or before an informational rule was set aside, is never counted with these.
        tags = {a["pack"] for a in self.appends()}
        self.assertEqual(len(tags), 1, tags)
        tag = tags.pop()
        self.assertRegex(tag, r"^airline-support-outcomes@9\+[0-9a-f]{16}$")
        plan = json.loads((self.capture / "plan.json").read_text())
        self.assertEqual(plan["nodes"][2]["params"]["where"], [{"field": "statement.pack", "equal": tag}])
        window = [n for n in plan["nodes"] if n["operator"] == "traditional.window"][0]["params"]
        self.assertEqual((window["from"], window["to"]), ("2026-10-01", "2026-10-03"))
        self.assertEqual(plan["nodes"][0]["params"]["through_seq"], 4)

    # The pack's published contract goes to the page build (capsule-viewer#1044). The temp copy of compiler/ and judge/ reads
    # its contracts from the temp folder's compiler/contracts/ (compiler/published_contracts.py CONTRACTS_DIR).
    def publish(self, ref, tiers):
        id_, _, version = ref.partition("@")
        path = self.tmp / "compiler" / "contracts" / id_ / f"{version}.json"
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps({"id": id_, "version": version,
                                    "requirements": [{"id": c, "tier": t} for c, t in tiers.items()]}))
        return path

    def pack(self, informational=False):
        """The calendar pack, its one clause marked informational when asked."""
        self.calendar_pack()
        spec = json.loads(self.spec.read_text())
        if informational:
            spec["clauses"][0]["requirement_tier"] = "informational"
        self.spec.write_text(json.dumps(spec))

    def builds(self):
        path = self.capture / "report-builds.log"
        return [json.loads(l) for l in path.read_text().splitlines()] if path.exists() else []

    def ctl_calls(self):
        path = self.capture / "calls.log"
        return [json.loads(l) for l in path.read_text().splitlines()] if path.exists() else []

    def assert_nothing_judged_or_read(self, proc):
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        self.assertIn("nothing was judged", proc.stderr)
        self.assertFalse(self.log.exists() and self.calls("run_daily"), "no day was judged")
        # Only the build's own --help probe may have run: no shelf read, no write to the book.
        self.assertTrue(all(c == ["book", "report", "build", "--help"] for c in self.ctl_calls()), self.ctl_calls())
        self.assertFalse((self.tmp / "report.html").exists())

    def test_a_published_contract_goes_to_every_page_build_with_its_file_digest(self):
        self.pack(informational=True)
        source = self.publish("airline-support-outcomes@9", {"c1": "informational"})
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        builds = self.builds()
        self.assertEqual(len(builds), 1)
        digest = hashlib.sha256(source.read_bytes()).hexdigest()
        for argv in builds:
            snapshot = pathlib.Path(argv[argv.index("--contract") + 1])
            self.assertEqual(argv[argv.index("--contract-digest") + 1], digest)
            self.assertEqual(snapshot.read_bytes(), source.read_bytes())
            self.assertTrue(snapshot.is_relative_to((self.tmp / "work").resolve()), "a snapshot in the run directory")

    def test_the_contract_flags_survive_a_work_folder_whose_path_holds_a_newline(self):
        self.pack()
        source = self.publish("airline-support-outcomes@9", {"c1": "must_have"})
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", work=self.tmp / "wo\nrk")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        (argv,) = self.builds()
        snapshot = argv[argv.index("--contract") + 1]
        self.assertIn("wo\nrk", snapshot)
        self.assertEqual(pathlib.Path(snapshot).read_bytes(), source.read_bytes())
        self.assertEqual(argv[argv.index("--contract-digest") + 1], hashlib.sha256(source.read_bytes()).hexdigest())

    def test_a_pack_with_no_published_contract_builds_untiered_as_before(self):
        self.pack()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertTrue(self.builds())
        self.assertFalse(any("--contract" in argv for argv in self.builds()))
        self.assertNotIn("--contract", proc.stderr)

    def test_an_informational_rule_with_no_published_contract_is_refused_before_anything_is_judged(self):
        self.pack(informational=True)
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assert_nothing_judged_or_read(proc)
        self.assertIn("no contract is published for airline-support-outcomes@9", proc.stderr)

    def test_a_contract_whose_tiers_differ_from_the_pack_is_refused_before_anything_is_judged(self):
        self.pack()
        self.publish("airline-support-outcomes@9", {"c1": "informational"})
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assert_nothing_judged_or_read(proc)
        self.assertIn("c1 (must_have in the pack, informational in the contract)", proc.stderr)

    def test_a_capsulectl_without_contract_is_refused_when_the_pack_marks_a_rule_informational(self):
        self.pack(informational=True)
        self.publish("airline-support-outcomes@9", {"c1": "informational"})
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", env_extra={"STUB_NO_CONTRACT": "1"})
        self.assert_nothing_judged_or_read(proc)
        self.assertIn("has no --contract, so the page would count c1", proc.stderr)

    def test_a_capsulectl_without_contract_builds_untiered_and_says_so_when_no_rule_is_informational(self):
        self.pack()
        self.publish("airline-support-outcomes@9", {"c1": "must_have"})
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", env_extra={"STUB_NO_CONTRACT": "1"})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertFalse(any("--contract" in argv for argv in self.builds()))
        self.assertIn("has no --contract; the page is built without airline-support-outcomes@9's tiers", proc.stderr)

    def test_the_calendar_packs_chart_views_are_passed_to_the_page_build(self):
        self.calendar_pack()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        charts = json.loads((self.capture / "charts.json").read_text())
        self.assertEqual([c["view"] for c in charts], ["calendar"])

    def test_any_other_chart_refusal_stops_the_run(self):
        self.calendar_pack()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01",
                               env_extra={"STUB_REFUSE_CHARTS": "chart-unsupported-member: /usermeta/capsule/x-other"})
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("chart-unsupported-member", proc.stderr)
        self.assertFalse((self.tmp / "report.html").exists())

    def test_a_day_whose_run_fails_stops_the_run_and_says_which(self):
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", env_extra={"STUB_FAIL_DAY": "2026-10-01"})
        self.assertEqual(proc.returncode, 1, proc.stderr + proc.stdout)
        self.assertIn("daily judge-and-close failed", proc.stderr)  # run_daily.py itself names the day (test_run_daily_day_read.py)
        self.assertFalse((self.tmp / "report.html").exists())

    # #916: a pack that declares a calendar view gets its calendar or no page (Sherlock2's answer): never a page
    # rebuilt without it. A stopped run writes nothing to --out: without --seal an earlier page there stays, and
    # with --seal it is removed first, as --seal's own contract says (#69).
    def record(self):
        return json.loads((self.tmp / "work" / "last-run" / "calendar.json").read_text())

    def earlier_page(self):
        (self.tmp / "report.html").write_text("<html>the page an earlier run sealed</html>")
        return (self.tmp / "report.html").read_bytes()

    def test_a_drawn_calendar_is_recorded_in_the_runs_calendar_record(self):
        self.calendar_pack()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.record(), {"calendar": "drawn", "calendar_view_declared": True})

    def test_a_pack_without_a_calendar_view_records_why_it_has_none(self):
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.record(), {"calendar": "none: the pack declares no calendar view",
                                         "calendar_view_declared": False})

    def assert_out(self, seal, earlier):
        if seal or earlier is None:
            self.assertFalse((self.tmp / "report.html").exists())
        else:
            self.assertEqual((self.tmp / "report.html").read_bytes(), earlier)

    def assert_stopped_before_judging(self, proc, missing, earlier, seal):
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        self.assertIn(missing, proc.stderr)
        self.assertIn("capsulectl v0.1.7", proc.stderr)
        self.assertFalse(self.log.exists() and self.calls("run_daily"), "no day was judged")
        self.assertFalse((self.capture / "appends.log").exists(), "nothing was written to the book")
        self.assertEqual(self.builds(), [])
        self.assert_out(seal, earlier)
        self.assertTrue(self.record()["calendar"].startswith("none: this capsulectl cannot draw"))
        self.assertTrue(self.record()["calendar_view_declared"])

    def test_a_capsulectl_without_the_batch_append_stops_before_anything_is_judged(self):
        self.calendar_pack()
        earlier = self.earlier_page()
        proc = self.run_report("--date", "2026-10-01", "--seal", days="2026-10-01", keep_out=True,
                               env_extra={"STUB_NO_ROWS_VERB": "1"})
        self.assert_stopped_before_judging(proc, "no `book record append rows`", earlier, seal=True)

    def test_a_capsulectl_without_charts_stops_before_anything_is_judged(self):
        self.calendar_pack()
        earlier = self.earlier_page()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", keep_out=True,
                               env_extra={"STUB_NO_CHARTS": "1"})
        self.assert_stopped_before_judging(proc, "has no --charts", earlier, seal=False)

    def assert_refused_calendar_stops(self, refusal, seal, earlier):
        self.calendar_pack()
        (self.tmp / "report.html").unlink(missing_ok=True)
        if earlier is not None:
            (self.tmp / "report.html").write_bytes(earlier)
        proc = self.run_report("--date", "2026-10-01", *(["--seal"] if seal else []), days="2026-10-01",
                               keep_out=True, env_extra={"STUB_REFUSE_CHARTS": refusal})
        self.assertNotEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertIn("capsulectl v0.1.7", proc.stderr)
        self.assertIn("no page was handed over to --out", proc.stderr)
        (build,) = self.builds()  # one build, with the calendar: never rebuilt without it
        self.assertIn("--charts", build)
        self.assert_out(seal, earlier)
        self.assertEqual(sorted(p.name for p in self.tmp.iterdir() if p.name.startswith(".report-build")), [],
                         "the build's own folder beside --out is removed")
        self.assertTrue(self.record()["calendar"].startswith("none: this capsulectl's viewer refused"))

    def test_an_older_viewers_refusal_of_the_window_stops_the_run_sealed_or_not(self):
        refusal = "charts[0]: the filled view is refused: view-window-not-months: 2026-10-01 to 2026-10-01"
        for seal in (True, False):
            for earlier in (b"<html>the page an earlier run left</html>", None):
                with self.subTest(seal=seal, earlier=earlier is not None):
                    shutil.rmtree(self.capture); self.capture.mkdir()
                    self.assert_refused_calendar_stops(refusal, seal, earlier)

    def test_an_empty_lane_refused_by_a_capsulectl_before_1226_stops_the_run(self):
        refusal = "charts[0]: the filled chart is refused: chart-unsupported-member: /usermeta/capsule/values must be a list of groups"
        self.assert_refused_calendar_stops(refusal, True, b"<html>earlier</html>")

    def test_a_page_reaches_out_under_its_own_name_and_an_unsealed_out_is_never_overwritten(self):
        self.calendar_pack()
        out = self.tmp / "weekly report.html"
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        # The build wrote the page under its final file name, which the page names in its verify line.
        (build,) = self.builds()
        self.assertEqual(pathlib.Path(build[build.index("--out") + 1]).name, "report.html")
        # Unsealed, an existing --out is refused after the build, as `book report build --out` refuses it.
        shutil.rmtree(self.capture); self.capture.mkdir()
        out.write_text("<html>someone else's page</html>")
        cmd_out = ["--out", str(out)]
        proc = self.run_report("--date", "2026-10-01", *cmd_out, days="2026-10-01")
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("nothing was overwritten", proc.stderr)
        self.assertEqual(out.read_text(), "<html>someone else's page</html>")
        (build,) = self.builds()
        self.assertEqual(pathlib.Path(build[build.index("--out") + 1]).name, "weekly report.html")
        # Sealed, the checked page replaces it.
        proc = self.run_report("--date", "2026-10-01", "--seal", *cmd_out, days="2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(out.read_text(), "<html></html>")

    def test_calendar_rows_that_cannot_be_appended_stop_the_run_before_any_build(self):
        self.calendar_pack()
        earlier = self.earlier_page()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", keep_out=True,
                               env_extra={"STUB_APPEND_FAILS": "1"})
        self.assertEqual(proc.returncode, 1, proc.stderr + proc.stdout)
        self.assertIn("the store is locked", proc.stderr)
        self.assertIn("line 2: ", proc.stderr)
        self.assertEqual(self.builds(), [], "a partial receipt list never reaches a plan or a page")
        self.assertFalse((self.capture / "sealed-result.json").exists(), "no Result is sealed")
        self.assertEqual((self.tmp / "report.html").read_bytes(), earlier)
        self.assertTrue(self.record()["calendar"].startswith("none: the calendar rows could not be appended"))

    def test_chart_views_that_cannot_be_written_stop_the_run_before_the_page_build(self):
        self.calendar_pack()
        rows = self.tmp / "judge" / "calendar_rows.py"
        rows.write_text(rows.read_text().replace("return 0 if write_charts(args.spec, args.out) else 3",
                                                 'sys.exit("charts: cannot write")'))
        earlier = self.earlier_page()
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01", keep_out=True)
        self.assertEqual(proc.returncode, 1, proc.stderr + proc.stdout)
        self.assertIn("charts: cannot write", proc.stderr)
        self.assertEqual(self.builds(), [])
        self.assertEqual((self.tmp / "report.html").read_bytes(), earlier)
        self.assertTrue(self.record()["calendar"].startswith("none: the pack's chart views could not be written"))

    def test_an_out_that_is_a_directory_or_a_link_to_one_is_refused_before_anything_is_judged(self):
        target = self.tmp / "reports"
        target.mkdir()
        link = self.tmp / "reports-link"
        link.symlink_to(target)
        for out in (target, link):
            for seal in (False, True):
                shutil.rmtree(self.capture); self.capture.mkdir()
                proc = self.run_report("--date", "2026-10-01", "--out", str(out), *(["--seal"] if seal else []),
                                       days="2026-10-01")
                self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
                self.assertIn("is a directory", proc.stderr)
                self.assertEqual(self.builds(), [], "refused before anything is judged")
                self.assertTrue(link.is_symlink() and target.is_dir())

    def test_a_build_that_wrote_the_page_and_failed_keeps_it_in_the_run_directory(self):
        self.calendar_pack()
        proc = self.run_report("--date", "2026-10-01", "--seal", days="2026-10-01",
                               env_extra={"STUB_REFUSE_CHARTS": "book report build: seal: the store is locked",
                                          "STUB_BUILD_PRINTS": json.dumps({"report": "staged"})})
        self.assertEqual(proc.returncode, 1, proc.stderr + proc.stdout)
        self.assertFalse((self.tmp / "report.html").exists())
        run = (self.tmp / "work" / "last-run").resolve()
        self.assertTrue((run / "report.html").is_file())
        self.assertEqual(pathlib.Path(json.loads((run / "report-build.json").read_text())["report"]).resolve(),
                         run / "report.html")
        for told in (proc.stderr, self.record()["calendar"]):
            self.assertIn("no page was handed over to --out (the page the build wrote stays in", told)
        self.assertFalse(list(self.tmp.glob(".report-build.*")), "the private folder is removed")

    def test_the_build_record_names_the_page_at_out(self):
        # The real build prints {"report": <its --out>, ...}: the staged path, removed on exit.
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01",
                               env_extra={"STUB_BUILD_PRINTS": json.dumps({"report": "staged", "page": "written"})})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        build = json.loads((self.tmp / "work" / "last-run" / "report-build.json").read_text())
        self.assertEqual(build["report"], str(self.tmp / "report.html"))
        self.assertIn(json.dumps(build, indent=2), proc.stdout, "stdout names the page at --out too")
        self.assertNotIn('"staged"', proc.stdout)

    def test_a_case_shelf_rerun_without_seal_replaces_its_page_as_before(self):
        books = {"STUB_CASE_BOOKS": "urn:a"}
        for _ in range(2):
            proc = self.run_report("--date", "2026-10-01", keep_out=True, env_extra=books)
            self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual((self.tmp / "report.html").read_text(), "<html>case set</html>")

    def test_the_deterministic_path_refuses_a_pack_that_declares_a_calendar_view(self):
        self.spec.write_text(json.dumps({"contract": "airline-support-outcomes/v1", "clauses": [{"id": "c1"}],
                                         "evaluator": "stub_eval"}))
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")
        self.assertEqual(proc.returncode, 1, proc.stderr + proc.stdout)
        self.assertIn("does not draw; nothing was evaluated", proc.stderr)

    def test_no_chart_views_are_passed_without_the_calendar_plan(self):
        proc = self.run_report("--date", "2026-10-01", days="2026-10-01")  # the stub pack declares no calendar
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertFalse((self.capture / "charts.json").exists())

    def test_a_week_plan_window_is_the_weeks_days_through_the_given_date(self):
        self.calendar_pack()
        proc = self.run_report("--date", "2026-10-07", "--period", "week", "--now", "2026-10-08T00:00:00Z", days="2026-10-05,2026-10-06,2026-10-07,2026-10-08")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        plan = json.loads((self.capture / "plan.json").read_text())
        window = [n for n in plan["nodes"] if n["operator"] == "traditional.window"][0]["params"]
        self.assertEqual((window["from"], window["to"]), ("2026-10-05", "2026-10-07"))

    def test_a_pack_without_a_calendar_appends_nothing(self):
        proc = self.run_report("--date", "2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertFalse((self.capture / "appends.log").exists())
        self.assertFalse((self.capture / "plan.json").exists())

    def test_a_range_with_no_result_on_any_day_still_stops_the_run(self):
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-03", days="")
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("nothing to report on", proc.stderr)
        self.assertFalse((self.capture / "sealed-result.json").exists())

    def reported_days(self):
        return sorted({c["id"].split("::")[0][5:] for c in self.sealed()["claims"]})

    def test_a_week_is_the_iso_week_monday_to_sunday(self):
        # 2026-10-07 is a Wednesday; the week is 10-05 (Mon) to 10-11 (Sun), and the whole week is over.
        days = ",".join(f"2026-10-{d:02d}" for d in range(1, 15))
        proc = self.run_report("--date", "2026-10-07", "--period", "week", "--now", "2026-10-08T00:00:00Z", days=days)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), [f"2026-10-{d:02d}" for d in (5, 6, 7)])  # open: through 10-07

    def test_a_closed_week_covers_all_seven_days(self):
        days = ",".join(f"2026-10-{d:02d}" for d in range(1, 15))
        proc = self.run_report("--date", "2026-10-11", "--period", "week", days=days)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), [f"2026-10-{d:02d}" for d in range(5, 12)])
        self.assertTrue(self.sealed()["view"]["title"].endswith("2026-10-05 to 2026-10-11 (week)"))

    def test_a_period_that_has_ended_covers_its_whole_window_whatever_date_inside_it_is_given(self):
        # 2026-11-23 to 11-29 is over by the real clock: a mid-week --date must not cap it.
        days = ",".join(f"2026-11-{d:02d}" for d in range(20, 31))
        proc = self.run_report("--date", "2026-11-25", "--period", "week", days=days)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), [f"2026-11-{d:02d}" for d in range(23, 30)])
        self.assertTrue(self.sealed()["view"]["title"].endswith("2026-11-23 to 2026-11-29 (week)"))
        # The same date, with the clock inside that week: still open, through --date.
        proc = self.run_report("--date", "2026-11-25", "--period", "week", "--now", "2026-11-26T00:00:00Z", days=days)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), [f"2026-11-{d:02d}" for d in (23, 24, 25)])

    def test_now_is_read_as_a_utc_date_and_a_bad_one_is_refused(self):
        days = ",".join(f"2026-11-{d:02d}" for d in range(20, 31))
        # 2026-11-30T00:30+02:00 is still 2026-11-29 in UTC: the week ending 11-29 has not ended.
        proc = self.run_report("--date", "2026-11-25", "--period", "week", "--now", "2026-11-30T00:30:00+02:00", days=days)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), [f"2026-11-{d:02d}" for d in (23, 24, 25)])
        self.assertTrue(self.sealed()["view"]["title"].endswith("(week, through 2026-11-25, period open)"))
        proc = self.run_report("--date", "2026-11-25", "--period", "week", "--now", "yesterday", days=days)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertIn("not an RFC 3339 time", proc.stderr)

    def test_a_month_is_the_calendar_month_and_an_open_one_says_so(self):
        days = ",".join(f"2026-09-{d:02d}" for d in range(28, 31)) + "," + ",".join(f"2026-10-{d:02d}" for d in range(1, 10))
        proc = self.run_report("--date", "2026-10-04", "--period", "month", "--now", "2026-10-05T00:00:00Z", days=days)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), [f"2026-10-0{d}" for d in range(1, 5)])
        self.assertTrue(self.sealed()["view"]["title"].endswith("2026-10-01 to 2026-10-04 (month, through 2026-10-04, period open)"))

    def test_a_quarter_runs_from_the_quarter_start_and_a_december_month_ends_on_the_31st(self):
        proc = self.run_report("--date", "2026-11-02", "--period", "quarter", "--now", "2026-11-03T00:00:00Z", days="2026-09-30,2026-10-01,2026-10-02,2026-11-02,2026-11-03")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), ["2026-10-01", "2026-10-02", "2026-11-02"])  # empty days are not run
        proc = self.run_report("--date", "2025-12-31", "--period", "month", days="2025-12-01,2025-12-31,2026-01-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.reported_days(), ["2025-12-01", "2025-12-31"])
        self.assertTrue(self.sealed()["view"]["title"].endswith("2025-12-01 to 2025-12-31 (month)"))

    def test_a_period_with_one_day_still_states_its_window(self):
        proc = self.run_report("--date", "2026-10-05", "--period", "week", "--now", "2026-10-06T00:00:00Z", days="2026-10-05")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertTrue(self.sealed()["view"]["title"].endswith("2026-10-05 to 2026-10-05 (week, through 2026-10-05, period open)"))

    def test_a_day_that_has_not_ended_is_refused_before_anything_is_judged(self):
        for args in (("--date", "2999-01-01"), ("--date", "2999-01-01", "--period", "week")):
            proc = self.run_report(*args, days="2999-01-01")
            self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
            self.assertIn("has not ended yet", proc.stderr)
            self.assertFalse(self.log.exists() and self.log.read_text().strip(), "something ran before the refusal")

    def test_the_boundary_is_todays_utc_date_and_a_window_crossing_it_is_refused_whole(self):
        import datetime
        today = datetime.datetime.now(datetime.timezone.utc).date()
        yesterday = today - datetime.timedelta(days=1)
        proc = self.run_report("--date", str(yesterday), days=str(yesterday))
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.log.unlink()
        for args in (("--date", str(today)), ("--date", str(yesterday), "--to", str(today))):
            proc = self.run_report(*args, days=f"{yesterday},{today}")
            self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
            self.assertIn(str(today), proc.stderr)
            self.assertFalse(self.log.exists() and self.log.read_text().strip(), "something ran before the refusal")

    def test_period_and_to_are_refused_together_and_an_unknown_period_too(self):
        for args in (("--period", "week", "--to", "2026-10-09"), ("--period", "year")):
            proc = self.run_report("--date", "2026-10-07", *args)
            self.assertEqual(proc.returncode, 2, proc.stderr)

    def test_a_reused_work_dir_never_mixes_in_an_earlier_runs_results(self):
        work = self.tmp / "work"
        stale = work / "rollup"
        stale.mkdir(parents=True)
        (stale / "result-v0-2026-09-01.json").write_text("{}")
        (stale / "result-v0-merged.json").write_text("{}")
        first = self.run_report("--date", "2026-10-01", work=work)
        self.assertEqual(first.returncode, 0, first.stderr + first.stdout)
        second = self.run_report("--date", "2026-10-02", work=work)
        self.assertEqual(second.returncode, 0, second.stderr + second.stdout)
        days = {c["id"].split("::")[0] for c in self.sealed()["claims"]}
        self.assertEqual(days, {"case-2026-10-02"})
        self.assertEqual(len(list(work.glob("run.*"))), 2)
        # --work/last-run is the newest run's directory.
        last = work / "last-run"
        self.assertTrue(last.is_symlink())
        claims = json.loads((last / "rollup" / "result-v0-2026-10-02.json").read_text())["claims"]
        self.assertTrue(all("2026-10-02" in c["id"] for c in claims))

    def test_live_sets_the_real_backend_even_with_an_inherited_mock(self):
        proc = self.run_report("--date", "2026-10-01", "--judge-backend", "live",
                               env_extra={"JEV_JUDGE_BACKEND": "mock", "TYPESAFE_API_KEY": "test-key"})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        for script in ("run_daily", "rollup_day"):
            self.assertEqual({c["JEV_JUDGE_BACKEND"] for c in self.calls(script)}, {"jev"}, script)
        argv = self.calls("run_daily")[0]["argv"]
        self.assertEqual(argv[argv.index("--judge-model-id") + 1], "jev-1.13.0")

    def sealed_model_id_and_pin(self, env_extra):
        """What run_daily.py / rollup_day.py are handed as --judge-model-id on the live route, and
        the judge pin input a pin over it would seal (judge/judge_pin.py, the same function
        run_daily.py calls)."""
        proc = self.run_report("--date", "2026-10-01", "--judge-backend", "live", env_extra=env_extra)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        ids = set()
        for script in ("run_daily", "rollup_day"):
            argv = self.calls(script)[-1]["argv"]
            ids.add(argv[argv.index("--judge-model-id") + 1])
        self.assertEqual(len(ids), 1, ids)
        model_id = ids.pop()
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        try:
            from judge_pin import pin_input
        finally:
            sys.path.pop(0)
        spec = {"pack_source_digest": "a" * 64,
                "judge": {"prompt": "packs/airline-support-outcomes/compiled/judge-prompt.md",
                          "axes": "packs/airline-support-outcomes/compiled/axes.json", "sampling_params": {"temperature": 0}}}
        return model_id, pin_input(spec, ROOT, model_id, "d" * 64)

    def test_live_on_openrouter_seals_the_route_in_the_judge_pin(self):
        env = {"OPENROUTER_API_KEY": "unit-test-placeholder-never-sent-anywhere"}
        env.update({"TYPESAFE_API_KEY": ""})
        model_id, pin = self.sealed_model_id_and_pin(env)
        self.assertEqual(model_id, "jev-1.13.0 (openrouter: typesafe/jev-1.13, patch build not pinned)")
        self.assertEqual(pin["model_id"], model_id)
        self.assertIn("openrouter", pin["model_id"])
        bare = self.sealed_model_id_and_pin({"TYPESAFE_API_KEY": "test-key"})
        self.assertEqual(bare[0], "jev-1.13.0")  # the TypeSafe route is unchanged
        self.assertNotEqual(bare[1], pin)

    def test_mock_sets_the_mock_backend_and_marks_the_model_id(self):
        proc = self.run_report("--date", "2026-10-01", env_extra={"JEV_JUDGE_BACKEND": "jev"})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        for script in ("run_daily", "rollup_day"):
            self.assertEqual({c["JEV_JUDGE_BACKEND"] for c in self.calls(script)}, {"mock"}, script)
        argv = self.calls("run_daily")[0]["argv"]
        self.assertIn("mock backend", argv[argv.index("--judge-model-id") + 1])

    def test_title_is_sealed_in_the_result_not_replaced_after(self):
        proc = self.run_report("--date", "2026-10-01", "--title", "October, airline support")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.sealed()["view"]["title"], "October, airline support")
        page = json.loads((self.capture / "page-presentation.json").read_text())
        self.assertEqual(page["title"], "October, airline support")

    def test_a_range_is_titled_with_the_pack_title(self):
        spec = json.loads(self.spec.read_text())
        spec["title"] = "Stub pack"
        self.spec.write_text(json.dumps(spec))
        proc = self.run_report("--date", "2026-10-01", "--to", "2026-10-02")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.sealed()["view"]["title"], "Stub pack — 2026-10-01 to 2026-10-02")

    def test_without_title_the_page_shows_the_sealed_results_own(self):
        proc = self.run_report("--date", "2026-10-01")
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        page = json.loads((self.capture / "page-presentation.json").read_text())
        self.assertEqual(page["title"], self.sealed()["view"]["title"])



# The stub capsulectl above, also serving a profile's own book of clause reports: `judge pin`
# answers STUB_PIN, `cll list` pages through the capsule ids of STUB_RECORDS (a JSON file,
# {capsule_id: payload}) and `get` returns one of them as its payload artifact, the shapes
# judge/capsulectl_calls.py reads, and `profile show` names an operator (judge/run_daily.py reads
# it before it finds no case books). A capsule it does not hold (the case record a report
# cites) is refused, which provenance_mode_of() reads as "states no mode".
STUB_CAPSULECTL_WITH_BOOK = STUB_CAPSULECTL.replace(
    'if argv[:3] == ["book", "result", "build"]:', r'''records = json.load(open(os.environ["STUB_RECORDS"]))
if argv[:2] == ["judge", "pin"]:
    print(json.dumps({"judge_pin_digest": os.environ["STUB_PIN"]}))
elif argv[:2] == ["cll", "list"]:
    after = int(opt("--after"))
    ids = list(records)[after:]
    print(json.dumps({"entries": [{"capsule_id": c} for c in ids], "next_after": after + len(ids)}))
elif argv[:1] == ["get"]:
    body = records.get(opt("--capsule-id"))
    if body is None:
        sys.exit("stub capsulectl: no such capsule")
    print(json.dumps({"artifacts": [{"name": "payload", "content": body}]}))
elif argv[:2] == ["profile", "show"]:
    print(json.dumps({"Operator": "stub-operator", "Checkpoint": {"TrustedKeys": ["cd" * 32]}}))
elif argv[:3] == ["book", "result", "build"]:''', 1)


@unittest.skipIf(BASH is None or shutil.which("jq") is None, "needs bash and jq")
class ReportShRealRollupOnAClauseWithoutCheckId(unittest.TestCase):
    """report.sh's judged path on a profile with no case books runs the real judge/rollup_day.py
    and judge/run_daily.py (only capsulectl stands in) over packs/tau2-airline-policy/compiled/compiled.json,
    whose one clause carries no check_id. It stopped with KeyError: 'check_id' (evidencebook-skills#840)."""
    DAY = "2026-10-01"
    PIN = "ef" * 32
    CASE = "tau2:airline:task-1:trial-0"
    REPORT_CAPSULE = "aa" * 32
    CASE_CAPSULE = "ca" * 32
    PACK = pathlib.Path("packs") / "tau2-airline-policy" / "compiled"

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-report-sh-airline-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        for _d in ("compiler", "judge", "wording"):
            shutil.copytree(ROOT / _d, self.tmp / _d, ignore=shutil.ignore_patterns("tests", "__pycache__"))
        # The pack at its own repo-relative path: the real rollup reads the judge prompt and axes from
        # the root its compiler/ and judge/ sit in.
        shutil.copytree(ROOT / self.PACK, self.tmp / self.PACK)
        self.spec = self.tmp / self.PACK / "compiled.json"
        self.ctl = self.tmp / "capsulectl"
        _exe(self.ctl, STUB_CAPSULECTL_WITH_BOOK)
        self.capture = self.tmp / "capture"
        self.capture.mkdir()
        for _d in ("judge", "compiler"):
            sys.path.insert(0, str(ROOT / _d))
            self.addCleanup(sys.path.remove, str(ROOT / _d))
        from run_daily import build_report
        spec = json.loads(self.spec.read_text())
        clause = spec["clauses"][0]
        # The clause report the daily skill sealed earlier, as judge/run_daily.py builds it.
        report = build_report(clause, {}, {"verdict": "met", "rationale": "followed the policy"}, spec["contract"],
                              self.CASE, self.CASE_CAPSULE, None, self.DAY, judge_pin=None)
        report["judge_pin_digest"] = self.PIN
        self.records = self.tmp / "records.json"
        self.records.write_text(json.dumps({self.REPORT_CAPSULE: report}))

    def run_report(self):
        env = dict(os.environ)
        env.pop("JEV_JUDGE_BACKEND", None)
        # The real run_daily.py takes the profile's shelf lock under XDG_STATE_HOME: this test's own, never the user's.
        env.update({"STUB_CAPTURE": str(self.capture), "STUB_RECORDS": str(self.records), "STUB_PIN": self.PIN,
                    "XDG_STATE_HOME": str(self.tmp / "state"),
                    "PATH": f"{pathlib.Path(sys.executable).parent}{os.pathsep}{env.get('PATH', '')}"})
        # The contract names no judge model id, so it is given (report.sh reads it from the pack otherwise).
        cmd = [BASH, str(self.tmp / "judge" / "report.sh"), "--spec", str(self.spec), "--profile", "p",
               "--out", str(self.tmp / "report.html"), "--capsulectl", str(self.ctl),
               "--work", str(self.tmp / "work"), "--date", self.DAY, "--judge-model-id", "jev-1.13.0"]
        return subprocess.run(cmd, capture_output=True, text=True, env=env, timeout=120)

    def test_the_report_holds_the_clause_verdict(self):
        proc = self.run_report()
        self.assertNotIn("KeyError", proc.stderr + proc.stdout)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        sealed = json.loads((self.capture / "sealed-result.json").read_text())
        claims = [c for c in sealed["claims"] if c.get("requirement_ref") == "policy-followed"]
        self.assertEqual([c["id"] for c in claims], [f"{self.CASE}::policy-followed"])
        self.assertEqual(claims[0]["verdict"], "met")
        self.assertIn({"digest_alg": "SHA-256", "digest": self.REPORT_CAPSULE}, claims[0]["evidence"])


@unittest.skipIf(BASH is None or shutil.which("jq") is None, "needs bash and jq")
class ReportShNoJudgePath(unittest.TestCase):
    """A report-spec/v1 (no judge) report: a profile with case books keeps its conversations there, which
    report_spec.py's book reader does not see, so report.sh builds the page with judge/run_case_set.py as for a
    judged pack (evidencebook#1908); a profile without them keeps the legacy-log path."""
    bash = BASH
    run_report = ReportShJudgedPath.run_report
    calls = ReportShJudgedPath.calls

    def setUp(self):  # the judged class's fixtures, then a no-judge spec and a report_spec.py stub
        ReportShJudgedPath.setUp(self)
        _exe(self.tmp / "judge" / "report_spec.py", STUB_REPORT_SPEC)
        self.spec = self.tmp / "spec.yaml"
        self.spec.write_text("spec_version: report-spec/v1\nid: stub\nversion: 1\n")

    def test_an_out_not_named_like_a_page_is_refused_before_anything_runs(self):
        # a page named without .html opens in a browser as source
        proc = self.run_report("--date", "2026-10-01", "--seal", out=self.tmp / "nojudge-page",
                               env_extra={"STUB_CASE_BOOKS": "urn:a"})
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertIn("end it in .html", proc.stderr)
        self.assertFalse(self.log.exists() and self.log.read_text().strip(), "nothing was run")

    def test_a_profile_with_case_books_is_reported_by_run_case_set_not_the_book_reader(self):
        proc = self.run_report("--date", "2026-10-01", "--seal", "--title", "T", env_extra={"STUB_CASE_BOOKS": "urn:a,urn:b"})
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        self.assertEqual(self.calls("report_spec"), [], "the book reader sees no case book's conversation")
        self.assertEqual(self.calls("run_daily"), [])
        (call,) = self.calls("run_case_set")
        argv = call["argv"]
        given = {k: argv[argv.index(k) + 1] for k in ("--spec", "--from", "--to", "--date", "--generated-at",
                                                      "--holder-checkpoint-key", "--period-label", "--title")}
        self.assertEqual(given, {"--spec": str(self.spec), "--from": "2026-10-01", "--to": "2026-10-01",
                                 "--date": "2026-10-01", "--generated-at": "2026-10-01T23:59:59Z",
                                 "--holder-checkpoint-key": "cd" * 32, "--period-label": "2026-10-01 to 2026-10-01",
                                 "--title": "T"})
        self.assertIn("--seal", argv)
        for judged_only in ("--reuse-only", "--judge-backend", "--judge-model-id", "--judge-cmd"):
            self.assertNotIn(judged_only, argv)
        self.assertEqual((self.tmp / "report.html").read_text(), "<html>case set</html>")

    def test_a_profile_without_case_books_keeps_the_book_reader(self):
        proc = self.run_report("--date", "2026-10-01")
        self.assertIn("report_spec.py: deterministic claims", proc.stdout)
        self.assertEqual(len(self.calls("report_spec")), 1)
        self.assertEqual(self.calls("run_case_set"), [])

    def test_case_books_refuse_what_run_case_set_cannot_carry_and_an_unclear_holder_key(self):
        books = {"STUB_CASE_BOOKS": "urn:a"}
        proc = self.run_report("--date", "2026-10-01", "--attach-input-originals", env_extra=books)
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("do not apply to a report over case books", proc.stderr + proc.stdout)
        proc = self.run_report("--date", "2026-10-01", env_extra=dict(books, STUB_TRUSTED=f"{'cd' * 32},{'ef' * 32}"))
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("does not trust exactly one checkpoint key", proc.stderr + proc.stdout)
        self.assertFalse(self.log.exists() and (self.calls("run_case_set") or self.calls("report_spec")))

    def test_a_shelf_that_cannot_be_read_is_not_taken_for_no_shelf(self):
        proc = self.run_report("--date", "2026-10-01", env_extra={"STUB_CASE_LIST_FAILS": "1"})
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("book case list failed", proc.stderr + proc.stdout)
        self.assertFalse(self.log.exists() and self.calls("report_spec"))


@unittest.skipIf(BASH_3 is None or shutil.which("jq") is None, "needs /bin/bash 3.x (macOS) and jq")
class ReportShJudgedPathBash3(ReportShJudgedPath):
    """Every case above again under bash 3.2."""
    bash = BASH_3


if __name__ == "__main__":
    unittest.main()
