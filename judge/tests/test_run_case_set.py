"""Tests for scripts/run_case_set.py over a small case set (three case books), with a stand-in
capsulectl that keeps the shelf in one JSON file and a stand-in judge that counts its calls.
The real sequence is checked by hand against capsulectl (docs in the script's own docstring).

    python3 -m unittest discover -s tests -p 'test_run_case_set.py'
"""
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))

import run_case_set  # noqa: E402
from capsulectl_calls import EvidenceUnavailable  # noqa: E402
from result_v0 import CASE_SEPARATOR  # noqa: E402

SPEC = ROOT / "packs" / "tau2-outcomes" / "compiled" / "compiled.json"
KEY = "ab" * 32

# The stand-in capsulectl. State: books {case: [{capsule_id, action_id, body}]}, results [...],
# refuse_selected (the size limit), checkpoint count. A record id is a hash of the case, its
# length and the payloads mode, so a book that grew has a new case_bundle, as in capsulectl.
FAKE_CAPSULECTL = r'''
import hashlib, json, os, sys
STATE = os.environ["FAKE_STATE"]
st = json.load(open(STATE))
argv = sys.argv[1:]
opts = {}
for i, a in enumerate(argv):
    if a.startswith("--") and i + 1 < len(argv):
        opts[a] = argv[i + 1]
h = lambda s: hashlib.sha256(s.encode()).hexdigest()
def save():
    json.dump(st, open(STATE, "w"))
def out(o):
    print(json.dumps(o))
    save()
    sys.exit(0)
verb = argv[:4] if argv[:3] == ["book", "case", "set"] else argv[:3] if argv[:2] in (["book", "case"], ["book", "result"], ["book", "report"], ["cll", "checkpoint"]) else argv[:2] if argv[:2] == ["judge", "pin"] else argv[:2] if argv[:2] == ["profile", "show"] else argv[:1]
if verb == ["judge", "pin"]:
    out({"judge_pin_digest": h(open(argv[2]).read())})
if verb == ["profile", "show"]:
    out({"Operator": "tau2-demo"})
if verb == ["book", "case", "set", "seal"]:
    mode = opts["--payloads"]
    st["seal_args"].append({k: v for k, v in opts.items() if k in ("--from", "--to", "--cases", "--payloads")})
    if st.get("refuse_seal"):
        sys.stderr.write("case bundles 9.4 MiB leave no room under 8 MiB; narrower: --cases person=<id>\n")
        sys.exit(1)
    cases = []
    for case, recs in sorted(st["books"].items()):
        rid = h(f"{case}|{len(recs)}|{mode}")
        st["bundles"][rid] = {"bundle_kind": "evidence-bundle/v2",
                              "records": [{"capsule_id": r["capsule_id"], "action_id": r["action_id"],
                                           "timestamp": "2026-12-02T00:00:00Z",
                                           "provenance_mode": {"source_asserted_at": r.get("day", "2026-12-02") + "T10:00:00Z"}}
                                          for r in recs]}
        cases.append({"case": case, "log_id": "p/case/" + case, "entries": len(recs), "record": rid})
    out({"set": h("set|" + "|".join(c["record"] for c in cases)), "cases": cases, "payloads": mode,
         "selection": opts["--cases"]})
if verb == ["get"]:
    cid = opts["--capsule-id"]
    if cid in st["bundles"]:
        out({"artifacts": [{"name": "payload-1", "content": st["bundles"][cid]}]})
    for recs in st["books"].values():
        for r in recs:
            if r["capsule_id"] == cid:
                out({"artifacts": [{"name": "payload", "content": r["body"]}],
                     "capsule": {"provenance_mode": r.get("provenance_mode")}})
    sys.stderr.write("no payload\n"); sys.exit(1)
if verb == ["book", "case", "publish"]:
    req = json.load(open(opts["--request"]))
    cid = h(json.dumps(req, sort_keys=True))
    book = st["books"][opts["--case"]]
    if not any(r["capsule_id"] == cid for r in book):
        book.append({"capsule_id": cid, "action_id": req["capsule"]["ActionID"], "body": req["payload"]})
    out({"capsule_id": cid})
if argv[:3] == ["book", "record", "append"]:
    if "--help" in argv:
        out({})
    row = {"kind": argv[3], "at": opts["--at"], "case": opts.get("--case-id"), "verdict": opts.get("--verdict"),
           "pack": opts.get("--pack")}
    if row not in st["rows"]:
        st["rows"].append(row)
    # A row already held answers with the seq it was written at, as capsulectl does.
    out({"book_id": "p", "seq": 100 + st["rows"].index(row), "record_id": h(json.dumps(row))})
if verb == ["book", "result", "build"]:
    doc = json.load(open(opts["--result"]))
    st["plans"].append(json.load(open(opts["--plan"])) if "--plan" in opts else None)
    st["results"].append(doc)
    json.dump(doc, open(opts["--out"], "w"))
    out({"record_id": h(json.dumps(doc, sort_keys=True))})
if verb == ["cll", "checkpoint", "create"]:
    st["checkpoints"] += 1
    out({"ok": True})
if argv[:1] == ["disclose"]:
    if os.path.exists(opts["--out"]):  # capsulectl does not write over a file an earlier run left
        sys.stderr.write("operation failed (sensitive details suppressed)\n")
        sys.exit(1)
    json.dump({"records": [], "bundle_kind": "evidence-bundle/v2"}, open(opts["--out"], "w"))
    out({"ok": True})
if argv[:1] == ["verify"]:
    out({"verdict": "VALID"})
if verb == ["book", "report", "check"]:
    out({"page": "mismatch" if os.environ.get("CHECK_MISMATCH") else "match", "verification": "VALID"})
if verb == ["book", "report", "build"]:
    st["seal_flags"] = st.get("seal_flags", []) + ["--seal" in argv]
    if "--charts" in opts and os.environ.get("CHARTS_WINDOW_REFUSED"):
        sys.stderr.write("charts[0]: the filled view is refused: view-window-not-months: a calendar's window runs from a month's first day\n")
        sys.exit(2)
    st["charts"] = st.get("charts", []) + [json.load(open(opts["--charts"])) if "--charts" in opts else None]
    if os.path.exists(opts["--out"]):
        sys.stderr.write("operation failed (sensitive details suppressed)\n")
        sys.exit(1)
    open(opts["--out"], "w").write("<html>page</html>")
    out({"page": "written", "verdict": "VALID"})
if verb == ["book", "report", "coverage"]:
    out({"covered": True, "findings": []})
sys.stderr.write("fake capsulectl: unsupported " + repr(argv) + "\n")
sys.exit(2)
'''

# The stand-in judge: every clause "met"; counts its (non-describe) calls in JUDGE_COUNT.
FAKE_JUDGE = r'''
import hashlib, json, os, sys
req = json.load(sys.stdin)
if req.get("describe") is True:
    json.dump({"instruction_template_digest": hashlib.sha256(b"test judge").hexdigest()}, sys.stdout)
    sys.exit(0)
with open(os.environ["JUDGE_COUNT"], "a") as f:
    f.write(json.dumps(sorted(c["id"] for c in req["clauses"])) + "\n")
ans = {"verdict": os.environ.get("JUDGE_VERDICT", "met"), "rationale": "test judge"}
oos = set(filter(None, os.environ.get("JUDGE_OOS", "").split(",")))  # these clauses answer out_of_scope
json.dump({"answers": {c["id"]: ({"verdict": "out_of_scope", "rationale": "test judge"} if c["id"] in oos else ans)
                       for c in req["clauses"]}}, sys.stdout)
'''


DAYS = ("2026-11-30", "2026-12-01", "2026-12-01")
AIRLINE = ROOT / "packs" / "airline-support-outcomes" / "compiled" / "compiled.json"


def conversation(task_id):
    return {"case": {"benchmark": "tau2", "domain": "airline", "task_id": str(task_id), "trial": 0},
            "agent_interaction": {"messages": [{"role": "user", "content": "hi"}, {"role": "assistant", "content": "hello"}]},
            "provenance": {}}


class CaseSetRun(unittest.TestCase):
    def setUp(self):
        self.dir = pathlib.Path(tempfile.mkdtemp(prefix="case-set-test-"))
        self.addCleanup(shutil.rmtree, self.dir, ignore_errors=True)
        (self.dir / "ctl.py").write_text(FAKE_CAPSULECTL)
        (self.dir / "judge.py").write_text(FAKE_JUDGE)
        wrapper = self.dir / "capsulectl"
        wrapper.write_text(f"#!/bin/sh\nexec {sys.executable} {self.dir / 'ctl.py'} \"$@\"\n")
        wrapper.chmod(0o755)
        self.state = self.dir / "state.json"
        self.books = {}
        for n in range(3):
            body = conversation(n)
            self.books[f"urn:tau2:airline:task-{n}:trial-0"] = [
                {"capsule_id": hashlib.sha256(json.dumps(body).encode()).hexdigest(), "day": DAYS[n],
                 "action_id": f"urn:tau2:airline:task-{n}:trial-0", "body": body}]
        self.save({"books": self.books, "bundles": {}, "results": [], "checkpoints": 0, "rows": [], "plans": [], "seal_args": []})
        self.count = self.dir / "judge-calls.txt"
        os.environ["FAKE_STATE"], os.environ["JUDGE_COUNT"] = str(self.state), str(self.count)
        self.addCleanup(os.environ.pop, "FAKE_STATE", None)
        self.addCleanup(os.environ.pop, "JUDGE_COUNT", None)

    def save(self, st):
        self.state.write_text(json.dumps(st))

    def load(self):
        return json.loads(self.state.read_text())

    def calls(self):
        return len(self.count.read_text().splitlines()) if self.count.exists() else 0

    spec = SPEC

    def run_case_set(self, out, *extra, model="test-judge/1"):
        argv = ["--profile", "p", "--spec", str(self.spec), "--capsulectl", str(self.dir / "capsulectl"),
                "--judge-cmd", f"{sys.executable} {self.dir / 'judge.py'}", "--judge-model-id", model,
                "--date", "2026-12-02", "--generated-at", "2026-12-02T23:59:59Z",
                "--out", str(self.dir / out), "--holder-checkpoint-key", KEY, *extra]
        proc = subprocess.run([sys.executable, str(ROOT / "scripts" / "run_case_set.py"), *argv],
                              capture_output=True, text=True)
        self.stderr = proc.stderr
        return proc.returncode, json.loads(proc.stdout)

    def test_the_whole_sequence_makes_one_result_one_bundle_one_page(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        st = self.load()
        self.assertEqual(len(st["results"]), 1, "one Result over the whole shelf")
        self.assertEqual(st["checkpoints"], 1)
        self.assertTrue((self.dir / "run" / "report.html").is_file())
        self.assertEqual(log["cases"], 3)
        self.assertEqual(log["coverage"], {"covered": True, "findings": []})
        for book in st["books"].values():
            self.assertEqual(len(book), 1 + 9, "the conversation plus nine judgments, published into its own case book")

    def test_every_claim_cites_its_case_bundle_and_the_set_and_no_case_book_digest(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        doc = self.load()["results"][0]
        none_seal = run_case_set.seal_set(str(self.dir / "capsulectl"), "p", "all", "none")
        records = {c["case"]: c["record"] for c in none_seal["cases"]}
        in_case_books = {r["capsule_id"] for book in self.load()["books"].values() for r in book}
        self.assertNotIn("coverage_report", doc, "judgments make the books not backfill-only")
        self.assertEqual(len(doc["claims"]), 27)
        for claim in doc["claims"]:
            case = claim["id"].split(CASE_SEPARATOR)[0]
            book_case = "urn:" + case
            want = [records[book_case], none_seal["set"]]
            self.assertEqual([e["digest"] for e in claim["evidence"]], want)
            self.assertEqual([e["digest"] for e in claim["presentation"]["evidence"]], want)
        self.assertFalse(in_case_books & set(json.dumps(doc).replace('"', " ").split()),
                         "no case-book Capsule id remains anywhere in the document")

    def test_a_rerun_judges_nothing_and_publishes_nothing_new(self):
        self.assertEqual(self.run_case_set("a")[0], 0)
        first_calls, first_books = self.calls(), self.load()["books"]
        self.assertEqual(first_calls, 3, "one batched judge call per case")
        code, log = self.run_case_set("b")
        self.assertEqual(code, 0, log)
        self.assertEqual(self.calls(), first_calls)
        self.assertEqual(self.load()["books"], first_books)

    def test_a_changed_judge_pin_judges_every_case_again(self):
        self.assertEqual(self.run_case_set("a")[0], 0)
        code, log = self.run_case_set("b", model="another-judge/2")
        self.assertEqual(code, 0, log)
        self.assertEqual(self.calls(), 6, "a report under the old pin is not reused")

    def test_an_interrupted_run_judges_only_what_is_missing(self):
        self.assertEqual(self.run_case_set("a")[0], 0)
        st = self.load()
        case = "urn:tau2:airline:task-1:trial-0"
        st["books"][case] = st["books"][case][:4]  # the publishing stopped after three judgments
        self.save(st)
        code, log = self.run_case_set("b")
        self.assertEqual(code, 0, log)
        self.assertEqual(self.calls(), 4)
        asked = json.loads(self.count.read_text().splitlines()[-1])
        self.assertEqual(len(asked), 6, "only the six clauses without a report were asked")
        self.assertEqual(len(self.load()["books"][case]), 10)

    def test_a_report_of_another_conversation_capsule_is_not_reused(self):
        self.assertEqual(self.run_case_set("a")[0], 0)
        st = self.load()
        case = "urn:tau2:airline:task-0:trial-0"
        st["books"][case][0]["capsule_id"] = "f" * 64  # the conversation Capsule changed
        self.save(st)
        self.assertEqual(self.run_case_set("b")[0], 0)
        self.assertEqual(self.calls(), 4, "the reports naming the old Capsule are judged again")
        self.assertEqual(self.run_case_set("c")[0], 0)
        self.assertEqual(self.calls(), 4, "and the run after that reuses the new ones: the old reports take no part")

    def test_an_old_source_report_with_another_verdict_is_no_conflict(self):
        self.assertEqual(self.run_case_set("a")[0], 0)
        st = self.load()
        case = "urn:tau2:airline:task-0:trial-0"
        st["books"][case][0]["capsule_id"] = "f" * 64
        for r in st["books"][case][1:]:
            r["body"]["verdict"] = "not_met"  # the old reports say something else
        self.save(st)
        code, log = self.run_case_set("b")
        self.assertEqual(code, 0, log)
        self.assertEqual(log["cases_skipped"], [])
        self.assertEqual(len(self.load()["results"][-1]["claims"]), 27)

    def test_a_size_refused_seal_stops_the_run_and_judges_nothing(self):
        st = self.load()
        st["refuse_seal"] = True
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2)
        self.assertIn("narrower", log["evidence_unavailable"])
        self.assertEqual(self.calls(), 0)
        self.assertEqual(self.load()["results"], [])

    def test_a_conversationless_case_book_is_refused(self):
        st = self.load()
        st["books"]["urn:tau2:airline:task-2:trial-0"] = []
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2)
        self.assertIn("conversation", log["evidence_unavailable"])

    def test_cite_case_bundles_refuses_a_claim_whose_case_has_no_record(self):
        doc = {"claims": [{"id": f"tau2:x{CASE_SEPARATOR}c", "evidence": [], "presentation": {"evidence": []}}]}
        with self.assertRaises(EvidenceUnavailable):
            run_case_set.cite_case_bundles(doc, {}, "s" * 64)


class CalendarRows(unittest.TestCase):
    """A pack that declares a calendar view gets its rows, dated by the day each case happened on, and
    the Result is built over the dataset plan that selects them; cases on two days stay one Result."""
    run_case_set = CaseSetRun.run_case_set
    setUp = CaseSetRun.setUp
    save, load, calls = CaseSetRun.save, CaseSetRun.load, CaseSetRun.calls
    spec = AIRLINE

    def test_rows_are_dated_by_the_days_of_the_cases_and_the_result_cites_a_plan(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        st = self.load()
        self.assertEqual(len(st["results"]), 1, "cases on two days are still one Result")
        self.assertEqual(log["calendar"], "rows appended")
        runs = sorted(r["at"] for r in st["rows"] if r["kind"] == "daily-run")
        self.assertEqual(runs, ["2026-11-30T00:00:00Z", "2026-12-01T00:00:00Z"], "dated at the day's start, never in the future")
        cases = sorted((r["at"][:10], r["case"]) for r in st["rows"] if r["kind"] == "case")
        self.assertEqual([d for d, _ in cases], ["2026-11-30", "2026-12-01", "2026-12-01"])
        window = [n for n in st["plans"][0]["nodes"] if n["operator"] == "traditional.window"][0]["params"]
        self.assertEqual((window["from"], window["to"]), ("2026-11-30", "2026-12-01"))
        self.assertRegex(st["plans"][0]["header"]["planner_id"], r"^(local|remote):[A-Za-z0-9][A-Za-z0-9_-]*$")

    def test_rows_and_plan_are_scoped_to_this_case_set_and_read_through_the_highest_seq(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        st = self.load()
        packs = {r["pack"] for r in st["rows"]}
        self.assertEqual(len(packs), 1)
        pack = packs.pop()
        self.assertRegex(pack, r"^airline-support-outcomes.*\+[0-9a-f]{16}$")
        nodes = {n["id"]: n for n in st["plans"][0]["nodes"]}
        self.assertEqual(nodes["pack"]["params"]["where"], [{"field": "statement.pack", "equal": pack}])
        self.assertEqual(nodes["population"]["params"]["through_seq"], 100 + len(st["rows"]) - 1)
        code, log = self.run_case_set("again")  # every row is held now and answers with its old seq
        self.assertEqual(code, 0, log)
        st = self.load()
        self.assertEqual(nodes["population"]["params"]["through_seq"], st["plans"][1]["nodes"][0]["params"]["through_seq"])

    def test_an_out_of_scope_verdict_the_contract_grants_rolls_up_as_a_claim(self):
        # #798: result_v0 refuses an ungranted out_of_scope verdict, so the run must pass the contract's grants
        # as rollup_day does. A judged airline clause that is not never_out_of_scope is granted.
        spec = json.loads(AIRLINE.read_text())
        granted = [c["id"] for c in spec["clauses"]
                   if c.get("tier") == "judged" and not c.get("never_out_of_scope")][:1]
        self.assertTrue(granted, "the airline pack has a granted judged clause")
        os.environ["JUDGE_OOS"] = granted[0]
        self.addCleanup(os.environ.pop, "JUDGE_OOS", None)
        code, log = self.run_case_set("oos")
        self.assertEqual(code, 0, log)
        claims = self.load()["results"][-1]["claims"]
        self.assertTrue(any(c.get("verdict") == "out_of_scope" for c in claims), "the granted verdict is a claim")

    def test_a_judge_pin_switched_and_back_keeps_the_calendar_to_the_current_verdicts(self):
        self.assertEqual(self.run_case_set("a")[0], 0)
        os.environ["JUDGE_VERDICT"] = "not_met"
        self.addCleanup(os.environ.pop, "JUDGE_VERDICT", None)
        self.assertEqual(self.run_case_set("b", model="judge-b/1")[0], 0)
        os.environ.pop("JUDGE_VERDICT")
        calls = self.calls()
        self.assertEqual(self.run_case_set("c")[0], 0)
        self.assertEqual(self.calls(), calls, "the third run reuses pin A's reports")
        st = self.load()
        plans = [n["params"]["where"][0]["equal"] for p in st["plans"] for n in p["nodes"] if n["id"] == "pack"]
        by_pack = {}
        for r in st["rows"]:
            if r["kind"] == "case":
                by_pack.setdefault(r["pack"], set()).add(r["verdict"])
        # C reuses A's reports, so it reads the same case set as B did; only the rows' own digest tells them apart.
        self.assertEqual(len(set(plans)), 3)
        self.assertEqual(by_pack[plans[1]], {"not_met"})
        self.assertNotIn("not_met", by_pack[plans[2]], "the third run's calendar holds its own verdicts only")

    def test_a_case_day_is_the_utc_day_of_a_time_with_an_offset(self):
        record = {"capsule_id": "c" * 64, "provenance_mode": {"source_asserted_at": "2026-12-01T23:30:00-06:00"}}
        self.assertEqual(run_case_set.case_day({"records": [record]}, "c" * 64), "2026-12-02")
        record["provenance_mode"]["source_asserted_at"] = "2026-12-02T01:30:00+05:00"
        self.assertEqual(run_case_set.case_day({"records": [record]}, "c" * 64), "2026-12-01")
        record["provenance_mode"]["source_asserted_at"] = "2026-12-01T10:00:00Z"
        self.assertEqual(run_case_set.case_day({"records": [record]}, "c" * 64), "2026-12-01")

    def test_a_case_belongs_to_the_day_of_its_first_source_row(self):
        def imp(earliest):
            return {"agent_input": {"record_type": "backfill_import", "statement": {"source_time_span": {"earliest": earliest}}}}
        noise = {"agent_input": {"record_type": "index_root", "statement": {"source_time_span": {"earliest": "2020-01-01T00:00:00Z"},
                                                                            "nested": {"source_time_span": {"earliest": "2019-01-01T00:00:00Z"}}}}}
        bundle = {"records": [{"capsule_id": "c" * 64, "provenance_mode": {"source_asserted_at": "2026-12-05T10:00:00Z"}}],
                  "disclosures": {"d": imp("2026-12-01T23:30:00-06:00"), "e": imp("2026-12-03T01:00:00Z"), "n": noise}}
        self.assertEqual(run_case_set.case_day(bundle, "c" * 64), "2026-12-02",
                         "the earliest import row, in UTC; other records' same-named fields do not count")
        del bundle["disclosures"]["d"], bundle["disclosures"]["e"]
        self.assertEqual(run_case_set.case_day(bundle, "c" * 64), "2026-12-05", "no timed import row: the conversation's time")

    def test_judged_claims_carry_the_judge_pin_and_recomputed_ones_none(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        result = json.loads((self.dir / "run" / "work" / "result-v0.json").read_text())
        judged = [c for c in result["claims"] if c["tier"] == "judged"]
        self.assertTrue(judged)
        for claim in judged:
            self.assertEqual(claim["x-judge-pin"]["pin_digest"], log["judge_pin_digest"])
            self.assertIn("pin", claim["x-judge-pin"])
        for claim in result["claims"]:
            if claim["tier"] != "judged":
                self.assertNotIn("pin_digest", claim.get("x-judge-pin", {}))

    def test_a_period_goes_to_every_seal_and_the_calendar_spans_it(self):
        code, log = self.run_case_set("run", "--from", "2026-11-28", "--to", "2026-12-03")
        self.assertEqual(code, 0, log)
        st = self.load()
        self.assertEqual({(a["--from"], a["--to"]) for a in st["seal_args"]}, {("2026-11-28", "2026-12-03")})
        self.assertEqual(len(st["seal_args"]), 2)
        window = [n for n in st["plans"][0]["nodes"] if n["operator"] == "traditional.window"][0]["params"]
        self.assertEqual((window["from"], window["to"]), ("2026-11-28", "2026-12-03"), "empty days read not run")

    def test_seal_builds_in_the_run_directory_and_hands_over_only_a_page_that_checks(self):
        code, log = self.run_case_set("sealed", "--seal")
        self.assertEqual(code, 0, log)
        self.assertEqual(self.load()["seal_flags"], [True])
        self.assertTrue((self.dir / "sealed" / "report.html").exists())
        self.assertEqual(self.run_case_set("plain")[0], 0)
        self.assertEqual(self.load()["seal_flags"], [True, False], "no --seal, no check")

    def test_a_sealed_page_that_does_not_match_is_not_handed_over(self):
        (self.dir / "bad").mkdir()
        (self.dir / "bad" / "report.html").write_text("an older page")
        os.environ["CHECK_MISMATCH"] = "1"
        self.addCleanup(os.environ.pop, "CHECK_MISMATCH", None)
        code, log = self.run_case_set("bad", "--seal")
        self.assertEqual(code, 2, log)
        self.assertIn("did not match", log["evidence_unavailable"])
        self.assertEqual((self.dir / "bad" / "report.html").read_text(), "an older page", "the new page is not handed over")

    def test_run_json_states_the_selection_and_a_failed_run_names_the_page_it_kept(self):
        code, log = self.run_case_set("sel", "--from", "2026-11-28", "--to", "2026-12-03")
        self.assertEqual(code, 0, log)
        self.assertEqual(log["selection"], {"cases": "all", "period": ["2026-11-28", "2026-12-03"], "payloads": "none"})
        self.assertEqual(log["page_of_this_run"], str(self.dir / "sel" / "report.html"))
        (self.dir / "kept").mkdir()
        (self.dir / "kept" / "report.html").write_text("an older page")
        os.environ["CHECK_MISMATCH"] = "1"
        self.addCleanup(os.environ.pop, "CHECK_MISMATCH", None)
        code, log = self.run_case_set("kept", "--seal")
        self.assertEqual(code, 2, log)
        on_disk = json.loads((self.dir / "kept" / "run.json").read_text())
        self.assertIsNone(on_disk["page_of_this_run"])
        self.assertIn("no page built", self.stderr)
        self.assertIn("earlier run is kept", self.stderr)
        self.assertEqual(on_disk["page_kept_from_earlier_run"]["sha256"], hashlib.sha256(b"an older page").hexdigest())

    def test_a_run_that_stops_early_leaves_the_earlier_page_where_it_was(self):
        (self.dir / "early").mkdir()
        (self.dir / "early" / "report.html").write_text("an older page")
        st = self.load()
        st["refuse_seal"] = True  # the first seal fails, before any page could be built
        self.save(st)
        code, _ = self.run_case_set("early", "--seal")
        self.assertNotEqual(code, 0)
        self.assertEqual((self.dir / "early" / "report.html").read_text(), "an older page")

    def test_a_second_run_into_the_same_folder_replaces_the_page(self):
        for seal in ((), ("--seal",)):
            self.assertEqual(self.run_case_set("again", *seal)[0], 0)
            self.assertEqual(self.run_case_set("again", *seal)[0], 0, "capsulectl does not write over the earlier run's files")
        self.assertEqual((self.dir / "again" / "report.html").read_text(), "<html>page</html>")

    def test_the_packs_chart_views_are_passed_to_report_build(self):
        self.assertEqual(self.run_case_set("charted")[0], 0)
        charts = self.load()["charts"][-1]
        self.assertTrue(charts and charts[0]["view"] == "calendar", "report build draws views only when given --charts")

    def test_a_viewer_that_refuses_the_calendar_window_gets_a_page_without_it_and_a_warning(self):
        os.environ["CHARTS_WINDOW_REFUSED"] = "1"
        self.addCleanup(os.environ.pop, "CHARTS_WINDOW_REFUSED", None)
        code, log = self.run_case_set("nowin")
        self.assertEqual(code, 0, log)
        self.assertIn("view-window-not-months", log["warning"])
        self.assertEqual(self.load()["charts"][-1], None)
        self.assertTrue((self.dir / "nowin" / "report.html").exists())

    def test_the_title_names_the_period_asked_for(self):
        self.assertEqual(self.run_case_set("p", "--from", "2026-11-28", "--to", "2026-12-03")[0], 0)
        self.assertTrue(self.load()["results"][-1]["view"]["title"].endswith("2026-11-28 to 2026-12-03 (UTC)"))
        self.assertEqual(self.run_case_set("q")[0], 0)
        self.assertTrue(self.load()["results"][-1]["view"]["title"].endswith("all cases on the shelf"))

    def test_payloads_selected_goes_to_the_final_seal_only_and_none_is_the_default(self):
        self.assertEqual(self.run_case_set("d")[0], 0)
        self.assertEqual([a["--payloads"] for a in self.load()["seal_args"]], ["none", "none"])
        st = self.load()
        st["seal_args"] = []
        self.save(st)
        code, log = self.run_case_set("sel", "--payloads", "selected")
        self.assertEqual(code, 0, log)
        self.assertEqual([a["--payloads"] for a in self.load()["seal_args"]], ["none", "selected"],
                         "the cases are listed from a headers-only seal; the Result cites the one the caller chose")

    def test_a_period_needs_both_dates(self):
        proc = subprocess.run([sys.executable, str(ROOT / "scripts" / "run_case_set.py"), "--profile", "p", "--spec",
                               str(SPEC), "--date", "2026-12-02", "--generated-at", "2026-12-02T23:59:59Z",
                               "--out", str(self.dir / "x"), "--holder-checkpoint-key", KEY, "--from", "2026-11-28"],
                              capture_output=True, text=True)
        self.assertEqual(proc.returncode, 2)
        self.assertIn("given together", proc.stderr)

    def test_a_pack_without_a_calendar_view_builds_no_plan(self):
        self.spec = SPEC
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        self.assertEqual(self.load()["plans"], [None])
        self.assertEqual(self.load()["rows"], [])


NO_JUDGE = ROOT / "scripts" / "specs" / "tau2-airline-no-judge.yaml"


def cancelling_conversation(task_id, amount):
    """A conversation that cancels one reservation whose payment history refunds `amount` of a charge."""
    result = {"reservation_id": f"R{task_id}", "payment_history": [{"payment_id": "p", "amount": amount},
                                                                   {"payment_id": "p", "amount": -amount}]}
    body = conversation(task_id)
    body["agent_interaction"]["messages"] += [
        {"role": "assistant", "content": None, "tool_calls": [
            {"id": f"c{task_id}", "name": "cancel_reservation", "arguments": {}, "requestor": "assistant"}]},
        {"role": "tool", "tool_call_id": f"c{task_id}", "content": json.dumps(result), "requestor": "assistant"}]
    return body


class NoJudgeSpec(unittest.TestCase):
    """A report-spec/v1 over the case set: no judge, nothing published into a case book, one Result whose
    every claim cites the case_bundle records of the conversations it rests on and the case_set."""
    run_case_set = CaseSetRun.run_case_set
    save, load, calls = CaseSetRun.save, CaseSetRun.load, CaseSetRun.calls
    spec = NO_JUDGE

    def setUp(self):
        CaseSetRun.setUp(self)
        st = self.load()
        for n, (case, recs) in enumerate(sorted(st["books"].items())):
            if n < 2:  # two of the three cancel a reservation; the third only talks
                body = cancelling_conversation(n, 100 + n)
                recs[0].update(body=body, capsule_id=hashlib.sha256(json.dumps(body).encode()).hexdigest())
            recs[0]["provenance_mode"] = {"mode": "backfilled"}
        self.save(st)

    def test_one_result_computed_from_the_conversations_citing_their_case_bundles(self):
        before = {c: len(r) for c, r in self.load()["books"].items()}
        code, log = self.run_case_set("run", "--from", "2026-11-30", "--to", "2026-12-01")
        self.assertEqual(code, 0, log)
        st = self.load()
        self.assertEqual({c: len(r) for c, r in st["books"].items()}, before, "nothing is published into a case book")
        self.assertEqual(self.calls(), 0, "no judge is called")
        self.assertIsNone(log["judge_backend"])
        self.assertEqual(log["metrics"]["conversation_count"], 3)
        self.assertEqual(log["metrics"]["cancellation_count"], 2)
        self.assertEqual(log["metrics"]["total_refunded"], 201)
        self.assertEqual(len(st["results"]), 1)
        doc = st["results"][0]
        # every conversation was imported, so the Result reads backfill-only, its evidence the case_bundles
        for requirement in doc["coverage_report"]["requirements"]:
            source = requirement["sources"][0]
            self.assertEqual((source["record_count"], source["backfilled_count"], source["contemporaneous_count"]), (3, 3, 0))
            self.assertEqual(len(source["evidence"]), 3)
            self.assertTrue({e["digest"] for e in source["evidence"]} <= set(self.load()["bundles"]))
        self.assertIn("2026-11-30 to 2026-12-01 (UTC)", doc["view"]["title"])
        seal = st["seal_args"]
        self.assertEqual([s["--payloads"] for s in seal], ["none"], "one seal, the one the Result cites")
        bundles = set(st["bundles"])
        conversations = {r[0]["capsule_id"] for r in st["books"].values()}
        for claim in doc["claims"]:
            cited = [e["digest"] for e in claim["evidence"]]
            self.assertTrue(cited[:-1], f"{claim['id']} cites no case_bundle")
            self.assertTrue(set(cited[:-1]) <= bundles, f"{claim['id']} cites a record that is not a case_bundle")
            self.assertFalse(set(cited) & conversations, f"{claim['id']} cites a case book's own record")
            self.assertEqual(claim["presentation"]["evidence"], claim["evidence"])
        self.assertEqual({c["requirement_ref"]: c["verdict"] for c in doc["claims"]}["refund_amount_matches_payment_record"], "met")

    def test_a_claim_cites_only_the_conversations_it_rests_on(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        doc = self.load()["results"][0]
        refund = next(c for c in doc["claims"] if c["requirement_ref"] == "refund_amount_matches_payment_record")
        every = next(c for c in doc["claims"] if c["requirement_ref"] == "every_conversation_has_tool_activity")
        self.assertEqual(len(refund["evidence"]), 3, "the two cancelling conversations' case_bundles and the set")
        self.assertEqual(len(every["evidence"]), 4, "all three conversations' case_bundles and the set")

    def test_a_conversation_stating_no_provenance_leaves_no_coverage_report(self):
        st = self.load()
        next(iter(st["books"].values()))[0].pop("provenance_mode")
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        self.assertNotIn("coverage_report", self.load()["results"][0])

    def test_payloads_selected_is_the_one_seal_the_claims_are_computed_from(self):
        code, log = self.run_case_set("run", "--payloads", "selected")
        self.assertEqual(code, 0, log)
        self.assertEqual([s["--payloads"] for s in self.load()["seal_args"]], ["selected"])

    def test_a_person_selection_is_not_titled_the_whole_shelf_nor_by_the_person(self):
        code, log = self.run_case_set("run", "--cases", "person=p1")
        self.assertEqual(code, 0, log)
        title = self.load()["results"][0]["view"]["title"]
        self.assertIn("one person's cases on the shelf", title)
        self.assertNotIn("p1", title)

    def test_a_malformed_spec_is_refused_before_anything_is_sealed(self):
        spec = self.dir / "broken.yaml"
        spec.write_text("spec_version: report-spec/v1\nclaims: [unclosed\n")
        self.spec = spec
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        self.assertIn("not valid YAML", log["evidence_unavailable"])
        self.assertEqual(self.load()["seal_args"], [])

    def test_a_record_source_is_refused_over_a_case_set(self):
        self.spec = ROOT / "scripts" / "specs" / "mesh-llm-settlement-draft.yaml"
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2)
        self.assertIn("case set holds conversations only", log["evidence_unavailable"])
        self.assertEqual(self.load()["seal_args"], [], "refused before anything is sealed")

    def test_a_spec_grouped_by_another_field_is_refused(self):
        spec = self.dir / "by-peer.yaml"
        spec.write_text(NO_JUDGE.read_text().replace("group_by: day", "group_by: case_id"))
        self.spec = spec
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2)
        self.assertIn("only group_by: day", log["evidence_unavailable"])
        self.assertEqual(self.load()["seal_args"], [], "refused before anything is sealed")

    def test_a_conversation_every_where_sets_aside_is_still_cited(self):
        # agent-activity-starter's three claims each set aside a conversation that made no tool call; the
        # third conversation here made none, and a case-set Result must still cite it
        self.spec = ROOT / "scripts" / "specs" / "agent-activity-starter.yaml"
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        st = self.load()
        doc = st["results"][0]
        bundles = set(st["bundles"])
        for claim in doc["claims"]:
            cited = {e["digest"] for e in claim["evidence"]}
            self.assertEqual(len(cited & bundles), 3, f"{claim['id']} cites every conversation it examined")
            self.assertEqual(claim["presentation"]["evidence"], claim["evidence"])

    def test_a_case_no_claim_cites_is_refused_before_the_result(self):
        spec = self.dir / "filtered.yaml"
        spec.write_text("""spec_version: report-spec/v1
id: filtered-only
version: 1
title: "filtered"
group_by: day
sources:
  - name: tasks
    kind: case
metrics:
  - name: busy
    source: tasks
    op: count
    where: "tool_call_count > 0"
claims:
  - id: some_busy
    kind: threshold
    metric: busy
    op: ">="
    value: 1
""")
        self.spec = spec
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        self.assertIn("must cite every case", log["evidence_unavailable"])
        self.assertEqual(self.load()["results"], [], "no Result is built")

    def test_cite_conversation_bundles_refuses_a_record_outside_the_set(self):
        doc = {"claims": [{"id": "x", "evidence": [{"digest_alg": "SHA-256", "digest": "c" * 64}]}],
               "coverage_report": {}}
        with self.assertRaises(EvidenceUnavailable):
            run_case_set.cite_conversation_bundles(doc, {}, "s" * 64)


if __name__ == "__main__":
    unittest.main()
