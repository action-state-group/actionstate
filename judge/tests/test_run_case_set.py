"""Tests for judge/run_case_set.py over a small case set (three case books), with a stand-in
capsulectl that keeps the shelf in one JSON file and a stand-in judge that counts its calls.
The real sequence is checked by hand against capsulectl (docs in the script's own docstring).

    python3 -m unittest discover -s tests -p 'test_run_case_set.py'
"""
import hashlib
import io
import json
import atexit
import contextlib
import os
from unittest import mock
import pathlib
import shlex
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import run_case_set  # noqa: E402
from capsulectl_calls import EvidenceUnavailable  # noqa: E402
from result_v0 import CASE_SEPARATOR  # noqa: E402

AIRLINE_SPEC = ROOT / "packs" / "airline-support-outcomes" / "compiled" / "compiled.json"


def _plain_pack():
    """A small test pack: the airline pack's compiled rules under an id of its own (so no calendar view, which
    is declared by pack id) with no contract_ref (so no published contract), for the runs that need neither."""
    folder = pathlib.Path(tempfile.mkdtemp(prefix="run-case-set-pack-"))
    atexit.register(shutil.rmtree, folder, ignore_errors=True)
    spec = json.loads(AIRLINE_SPEC.read_text())
    del spec["contract_ref"]
    spec["contract"] = "run-case-set-test/v1"
    (folder / "compiled.json").write_text(json.dumps(spec))
    return folder / "compiled.json"


SPEC = _plain_pack()
KEY = "ab" * 32

# The stand-in capsulectl. State: books {case: [{capsule_id, action_id, body}]}, results [...],
# refuse_selected (the size limit), checkpoint count. A record id is a hash of the case, its
# length and the payloads mode, so a book that grew has a new case_bundle, as in capsulectl.
FAKE_CAPSULECTL = r'''
import fcntl, hashlib, json, os, sys
STATE = os.environ["FAKE_STATE"]
# One process at a time, as the real store's one writer is: the scripts read a case's records and judge cases at the same time (#1080).
LOCK = open(STATE + ".lock", "w")
fcntl.flock(LOCK, fcntl.LOCK_EX)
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
def roll_on(verb_name):
    # The store's window rolls at the first write past its boundary: `rolls` = [{"on": a verb, "to": the new
    # window's book}], the first applied before that verb next writes (capsulectl opens the current window to write).
    rolls = st.get("rolls") or []
    if rolls and rolls[0]["on"] == verb_name:
        st.update(windowed=True, current_book=rolls.pop(0)["to"])
verb = argv[:4] if argv[:3] == ["book", "case", "set"] else argv[:3] if argv[:2] in (["book", "case"], ["book", "result"], ["book", "report"], ["cll", "checkpoint"]) else argv[:2] if argv[:2] == ["judge", "pin"] else argv[:2] if argv[:2] == ["profile", "show"] else argv[:1]
if verb == ["judge", "pin"]:
    out({"judge_pin_digest": h(open(argv[2]).read())})
if verb == ["profile", "show"]:
    out({"Operator": "tau2-demo"})
if verb == ["book", "case", "set", "seal"]:
    roll_on("seal")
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
    # A record's id commits to the book it is sealed in (evidencebook book.go seal: ActionID is the book's record
    # locator), so the same cases sealed in another window are another set.
    set_id = h("set|" + st.get("current_book", "p") + "|" + "|".join(c["record"] for c in cases))
    st.setdefault("set_books", {})[set_id] = st.get("current_book", "p")  # the book the seal wrote into
    # The case_set record's statement, as a disclosed bundle carries it (read by the companion comparison).
    st.setdefault("sets", {})[set_id] = {"cases": cases, "selection": {
        "kind": "all" if opts["--cases"] == "all" else "person",
        **({"period": {"from": opts["--from"], "to": opts["--to"]}} if "--from" in opts else {})}}
    out({"set": set_id, "cases": cases, "payloads": mode, "selection": opts["--cases"]})
def next_seq():
    st["seq"] = st.get("seq", 0) + 1
    return st["seq"]
if verb == ["get"]:
    roll_on("get")  # stands for another process's write while this run reads
    cid = opts["--capsule-id"]
    for own in st.get("own", []):
        if own["capsule_id"] == cid:
            out({"artifacts": [{"name": "payload", "content": own["body"]}]})
    if cid in st["bundles"] and cid not in st.get("purged", []):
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
if argv[:4] == ["book", "record", "append", "rows"]:
    if "--help" in argv:
        # A capsulectl without the batch verb prints `append`'s own help and exits 0.
        print("Usage:\n  capsulectl book record append [command]" if st.get("no_rows_verb")
              else "Flags:\n      --file string   The rows, JSON Lines")
        sys.exit(0)
    lines = [json.loads(l) for l in sys.stdin.read().splitlines()]
    # Every line is checked before the first row is written, so a refused one writes nothing.
    for number, line in enumerate(lines, 1):
        if line.get("rating_capsule_id") in st.get("refuse_adjudication", []):
            why = f"line {number}: the rating's body is withheld; nothing was written"
            print(json.dumps({"error": why}))
            sys.stderr.write(why + "\n")
            sys.exit(2)
    receipts = []
    for line in lines:
        roll_on("append")
        row = {"kind": line["type"], "at": line["at"], "case": line.get("case_id"), "verdict": line.get("verdict"),
               "report": line.get("report_digest"), "rating": line.get("rating_capsule_id"), "pack": line["pack"]}
        held = row in [{k: v for k, v in r.items() if k != "book"} for r in st["rows"]]
        if not held:
            st["rows"].append({**row, "book": st.get("current_book", "p")})
        n = [{k: v for k, v in r.items() if k != "book"} for r in st["rows"]].index(row)
        # A row already held answers with the book and seq it was written at, as capsulectl does.
        receipts.append({"book_id": st["rows"][n]["book"], "seq": 100 + n, "record_id": h(json.dumps(row)),
                         "already_recorded": held})
    st["rows_calls"] = st.get("rows_calls", 0) + 1
    out({"rows": receipts})
if argv[:3] == ["book", "window", "list"]:
    roll_on("list")  # stands for another process's write just before this read
    st["window_list_calls"] = st.get("window_list_calls", 0) + 1
    if st["window_list_calls"] in st.get("window_list_fail", []):
        sys.stderr.write("the store is locked\n")
        save()
        sys.exit(1)
    if not st.get("windowed"):
        sys.stderr.write("this profile's book store is not split by window\n")
        sys.exit(2)
    out({"windows": [{"log_id": "p/2026-11", "closed": True}, {"log_id": st.get("current_book", "p"), "closed": False}]})
if verb == ["book", "result", "build"]:
    roll_on("build")
    if st.get("refuse_build"):
        sys.stderr.write(st["refuse_build"] + "\n")
        save()
        sys.exit(2)
    doc = json.load(open(opts["--result"]))
    if "--plan" in opts:  # the plan is checked against the book before the citations are (resultplan.go)
        named = json.load(open(opts["--plan"]))["nodes"][0]["params"]["book_id"]
        if named != st.get("current_book", "p"):
            sys.stderr.write(f"--plan reads book {json.dumps(named)}, but this profile's book is "
                             f"{json.dumps(st.get('current_book', 'p'))}; a plan runs only over the book it names\n")
            save()
            sys.exit(2)
    # capsulectl resolves every cited digest in the current book only (resultbuild.go resolveResultCitations).
    for claim in doc["claims"]:
        for e in claim.get("evidence") or []:
            held_in = st.get("set_books", {}).get(e["digest"])
            if held_in is not None and held_in != st.get("current_book", "p"):
                sys.stderr.write(f"claim {claim['id']} cites {e['digest']} as evidence, which is not in this book "
                                 "(neither a published capsule nor a record id); a Result is sealed only over "
                                 "evidence the book holds\n")
                save()
                sys.exit(2)
    st["plans"].append(json.load(open(opts["--plan"])) if "--plan" in opts else None)
    st["results"].append(doc)
    json.dump(doc, open(opts["--out"], "w"))
    rid = h(json.dumps(doc, sort_keys=True))
    st.setdefault("result_records", []).append({"record_id": rid, "doc": doc, "sequence": next_seq()})
    out({"record_id": rid})
if verb == ["publish"]:  # into the profile's own book (the weekly skill's ratings and summaries)
    req = json.load(open(opts["--request"]))
    cid = h(json.dumps(req, sort_keys=True))
    st.setdefault("own", []).append({"capsule_id": cid, "body": req["payload"], "sequence": next_seq()})
    out({"capsule_id": cid})
if argv[:2] == ["cll", "list"]:
    after = int(opts.get("--after", "0"))
    if "--all" in argv:
        entries = [{"sequence": r["sequence"], "record_type": "evidence_result", "record_id": r["record_id"],
                    "capsule_carried": False} for r in st.get("result_records", [])]
    else:
        entries = [{"sequence": o["sequence"], "capsule_id": o["capsule_id"], "record_type": o.get("record_type", "own_capsule"),
                    "capsule_carried": True} for o in st.get("own", [])]
    entries = [e for e in entries if e["sequence"] > after]
    st["disclosed"] = st.get("disclosed", [])
    out({"entries": entries, "log_id": "p", "next_after": max([after] + [e["sequence"] for e in entries])})
if verb == ["cll", "checkpoint", "create"]:
    st["checkpoints"] += 1
    out({"ok": True})
if argv[:1] == ["disclose"]:
    if opts["--root"] in st.get("refuse_disclose", []):
        sys.stderr.write("bundle over the size limit\n")
        sys.exit(1)
    if os.path.exists(opts["--out"]):  # capsulectl does not write over a file an earlier run left
        sys.stderr.write("operation failed (sensitive details suppressed)\n")
        sys.exit(1)
    disclosures = {}
    for r in st.get("result_records", []):
        if r["record_id"] == opts["--root"]:
            disclosures[r["record_id"]] = {"agent_input": {"record_type": "evidence_result", "statement": r["doc"]}}
            cited = {e["digest"] for c in r["doc"]["claims"] for e in c.get("evidence") or []}
            for set_id, statement in st.get("sets", {}).items():
                if set_id in cited:
                    disclosures[set_id] = {"agent_input": {"record_type": "case_set", "statement": statement}}
    st["disclosed"] = st.get("disclosed", []) + [opts["--root"]]
    json.dump({"records": [], "bundle_kind": "evidence-bundle/v2", "disclosures": disclosures}, open(opts["--out"], "w"))
    out({"ok": True})
if argv[:1] == ["verify"]:
    out({"verdict": "VALID"})
if verb == ["book", "report", "check"]:
    out({"page": "mismatch" if os.environ.get("CHECK_MISMATCH") else "match", "bundle_verification": "VALID"})
if verb == ["book", "report", "build"]:
    if "--help" in argv:
        # capsulectl's flag list; one from before --contract (evidencebook report/contract.go) lists neither flag.
        print("Flags:\n" + ("" if st.get("no_charts_flag") else "      --charts string\n") + ("" if st.get("no_contract_flag") else
              "      --contract string   The compiled Evidence Contract v0 the Result cites\n"
              "      --contract-digest string   Lowercase hex SHA-256 of the --contract file's bytes\n"))
        sys.exit(0)
    # Every build's flags, saved before any refusal below, so a retried build is seen too.
    st["report_builds"] = st.get("report_builds", []) + [argv]
    if "--contract" in argv:  # the bytes the build read, as the run removes its copy when it ends
        st["contract_reads"] = st.get("contract_reads", []) + [open(argv[argv.index("--contract") + 1], "rb").read().hex()]
    save()
    st["seal_flags"] = st.get("seal_flags", []) + ["--seal" in argv]
    if "--charts" in opts and os.environ.get("CHARTS_WINDOW_REFUSED"):
        open(opts["--out"], "w").write("<html>partial</html>")  # what a refused build may leave behind
        sys.stderr.write(os.environ.get("CHARTS_REFUSAL", "charts[0]: the filled view is refused: view-window-not-months: a calendar's window runs from a month's first day") + "\n")
        sys.exit(2)
    st["charts"] = st.get("charts", []) + [json.load(open(opts["--charts"])) if "--charts" in opts else None]
    if os.path.exists(opts["--out"]):
        sys.stderr.write("operation failed (sensitive details suppressed)\n")
        sys.exit(1)
    open(opts["--out"], "w").write("<html>page</html>")
    out({"page": "written", "verdict": "VALID"})
if verb == ["book", "report", "coverage"]:
    out({"covered": True, "findings": []})
if verb == ["book", "report", "check-wording"]:  # capsulectl's own pack check: the pack must hash to its digest
    import hashlib
    got = hashlib.sha256(open(opts["--wording"], "rb").read()).hexdigest()
    if got != opts["--wording-digest"]:
        sys.stderr.write("--wording wording pack bytes do not hash to its wording_sha256\n")
        sys.exit(2)
    out({"wording_sha256": got, "entries": 1})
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


class ShelfFixture(unittest.TestCase):
    """The stand-in shelf, capsulectl and judge every run of these tests uses."""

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

    def run_case_set(self, out, *extra, model="test-judge/1", judge_cmd=None):
        argv = ["--profile", "p", "--spec", str(self.spec), "--capsulectl", str(self.dir / "capsulectl"),
                "--judge-cmd", judge_cmd or f"{sys.executable} {self.dir / 'judge.py'}", "--judge-model-id", model,
                "--date", "2026-12-02", "--generated-at", "2026-12-02T23:59:59Z",
                "--out", str(self.dir / out), "--holder-checkpoint-key", KEY, *extra]
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / "run_case_set.py"), *argv],
                              capture_output=True, text=True)
        self.stderr = proc.stderr
        return proc.returncode, json.loads(proc.stdout)


class DefaultJudgeCommand(unittest.TestCase):
    def test_a_checkout_path_with_a_space_stays_one_argument_and_runs(self):
        """#1102: Quickstart accepts a checkout path with a space; the default judge command split it in two."""
        with tempfile.TemporaryDirectory() as tmp:
            checkout = pathlib.Path(tmp) / "my checkout"
            judge = checkout / "judge" / "judges" / "jev_judge.py"
            judge.parent.mkdir(parents=True)
            judge.write_text("import sys\nprint('ran', len(sys.argv))\n")
            argv = shlex.split(run_case_set.default_judge_cmd(checkout))
            self.assertEqual(argv, ["python3", str(judge)])
            out = subprocess.run(argv, capture_output=True, text=True)
            self.assertEqual((out.returncode, out.stdout.strip()), (0, "ran 1"), out.stderr)

    def test_the_default_for_this_checkout_splits_into_the_interpreter_and_the_script(self):
        self.assertEqual(shlex.split(run_case_set.DEFAULT_JUDGE_CMD),
                         ["python3", str(ROOT / "judge" / "judges" / "jev_judge.py")])


class CaseSetRun(ShelfFixture):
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


class GoosePinnedCaseSet(ShelfFixture):
    """#711: a case-set Result judged by the pinned Goose judge (a fake goose, judge/tests/test_goose_judge.py)
    names the Goose version, provider, model and instruction digest on each judged claim, and the pin
    recomputes the same; an unpinned Goose judge seals nothing and builds no Result."""
    MODEL = "goose:claude-acp:claude-sonnet-5-5"

    def setUp(self):
        super().setUp()
        sys.path.insert(0, str(ROOT / "judge" / "tests"))
        import test_goose_judge as tg
        self.tg = tg
        control = self.dir / "goose-control.json"
        projects = self.dir / "claude-projects"  # where the fake writes the session record the judge checks
        control.write_text(json.dumps({"log": str(self.dir / "goose-calls.jsonl"), "projects": str(projects)}))
        env = mock.patch.dict(os.environ, {"GOOSE_JUDGE_CLAUDE_PROJECTS": str(projects)})
        env.start()
        self.addCleanup(env.stop)
        goose = self.dir / "goose"
        goose.write_text(tg.FAKE.format(python=sys.executable, control=str(control)))
        goose.chmod(0o755)
        self.pinned = f"{sys.executable} {tg.JUDGE} --goose {goose} " + " ".join(tg.PINNED)
        self.experiment = f"{sys.executable} {tg.JUDGE} --goose {goose}"

    def test_judged_claims_name_goose_and_the_pin_recomputes(self):
        import goose_judge
        from judge_pin import describe_judge, pin_input
        # --judge-backend live: a model reads the conversation (mock would mark the id as no model's).
        code, log = self.run_case_set("run", "--judge-backend", "live", model=self.MODEL, judge_cmd=self.pinned)
        self.assertEqual(code, 0, (log, self.stderr))
        result = json.loads((self.dir / "run" / "work" / "result-v0.json").read_text())
        judged = [c for c in result["claims"] if c["tier"] == "judged"]
        self.assertTrue(judged)
        recomputed = pin_input(json.loads(self.spec.read_text()), ROOT, self.MODEL, describe_judge(self.pinned))
        for claim in judged:
            pin = claim["x-judge-pin"]["pin"]
            self.assertEqual(pin, recomputed)
            self.assertEqual(claim["x-judge-pin"]["pin_digest"], log["judge_pin_digest"])
            params = pin["sampling_params"]
            self.assertEqual((pin["model_id"], params["goose_version"], params["goose_provider"], params["goose_model"],
                              params["instruction_template_digest"]),
                             (self.MODEL, "1.59.2", "claude-acp", "claude-sonnet-5-5",
                              goose_judge.instruction_template_digest()))

    def test_an_unpinned_goose_judge_seals_nothing(self):
        for model in (self.MODEL, self.tg.goose_judge.EXPERIMENT_MODEL_ID):
            code, log = self.run_case_set("run", "--judge-backend", "live", model=model, judge_cmd=self.experiment)
            self.assertNotEqual(code, 0)
            self.assertIn("experiment", json.dumps(log))
            self.assertFalse((self.dir / "run" / "work" / "result-v0.json").exists())
            self.assertFalse((self.dir / "goose-calls.jsonl").exists(), "no Goose call was made")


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
        self.assertEqual(log["calendar"], "drawn")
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

    # #916: a pack that declares a calendar view gets its calendar or no page (Sherlock2's answer), and an
    # earlier page at --out stays as it was.
    def refused(self, out, refusal=None):
        os.environ["CHARTS_WINDOW_REFUSED"] = "1"
        self.addCleanup(os.environ.pop, "CHARTS_WINDOW_REFUSED", None)
        if refusal:
            os.environ["CHARTS_REFUSAL"] = refusal
            self.addCleanup(os.environ.pop, "CHARTS_REFUSAL", None)
        return self.run_case_set(out, "--seal")

    def assert_stopped(self, code, log, out, earlier, *parts):
        self.assertEqual(code, 2, log)
        for part in ("capsulectl v0.1.7", "no page was written or replaced", *parts):
            self.assertIn(part, log["evidence_unavailable"])
        self.assertIsNone(log["page_of_this_run"])
        page = self.dir / out / "report.html"
        if earlier is None:
            self.assertFalse(page.exists())
            self.assertNotIn("page_kept_from_earlier_run", log)
        else:
            self.assertEqual(page.read_bytes(), earlier)
            self.assertEqual(log["page_kept_from_earlier_run"]["sha256"], hashlib.sha256(earlier).hexdigest())

    def test_an_older_viewers_refusal_of_the_window_stops_the_run_and_is_never_rebuilt_without_it(self):
        code, log = self.refused("nowin")
        self.assert_stopped(code, log, "nowin", None, "view-window-not-months")
        builds = self.load()["report_builds"]
        self.assertEqual(len(builds), 1, "never rebuilt without the calendar")
        self.assertIn("--charts", builds[0])
        self.assertEqual(log["calendar"], "none: the rows are in the book but no page drew them (evidence_unavailable says why)")

    def test_a_refused_calendar_keeps_the_page_an_earlier_run_left(self):
        code, log = self.run_case_set("out")
        self.assertEqual(code, 0, log)
        earlier = (self.dir / "out" / "report.html").read_bytes()
        code, log = self.refused("out")
        self.assert_stopped(code, log, "out", earlier, "view-window-not-months")

    def test_an_empty_lane_refused_by_a_capsulectl_before_1226_stops_the_run(self):
        code, log = self.refused("lane", "chart-unsupported-member: /usermeta/capsule/values must be a list of groups")
        self.assert_stopped(code, log, "lane", None, "must be a list of groups")

    def test_any_other_charted_refusal_stops_the_run_as_before(self):
        code, log = self.refused("other", "chart-unsupported-member: /usermeta/capsule/x-other")
        self.assertEqual(code, 2, log)
        self.assertIn("x-other", log["evidence_unavailable"])
        self.assertNotIn("v0.1.7", log["evidence_unavailable"])
        self.assertFalse((self.dir / "other" / "report.html").exists())

    def assert_refused_before_anything_is_sealed(self, code, log, missing):
        self.assertEqual(code, 2, log)
        self.assertIn("nothing was judged or sealed", log["evidence_unavailable"])
        self.assertIn(missing, log["evidence_unavailable"])
        self.assertIn("capsulectl v0.1.7", log["evidence_unavailable"])
        st = self.load()
        self.assertEqual((st["seal_args"], st["results"], st["rows"], st.get("report_builds", [])), ([], [], [], []))
        self.assertEqual(log["calendar"], "none: this capsulectl cannot draw the pack's calendar view")

    def test_a_capsulectl_without_the_batch_append_is_refused_before_anything_is_sealed(self):
        st = self.load()
        st["no_rows_verb"] = True
        self.save(st)
        code, log = self.run_case_set("norows")
        self.assert_refused_before_anything_is_sealed(code, log, "no `book record append rows`")

    def test_a_capsulectl_without_charts_is_refused_before_anything_is_sealed(self):
        st = self.load()
        st["no_charts_flag"] = True
        self.save(st)
        code, log = self.run_case_set("nocharts")
        self.assert_refused_before_anything_is_sealed(code, log, "has no --charts")

    def test_chart_views_that_cannot_be_written_stop_the_run(self):
        # In this process, so the chart views can be made to fail; capsulectl is still the stub.
        import contextlib
        import io
        import calendar_rows
        import run_case_set
        argv = ["--profile", "p", "--spec", str(self.spec), "--capsulectl", str(self.dir / "capsulectl"),
                "--judge-cmd", f"{sys.executable} {self.dir / 'judge.py'}", "--judge-model-id", "test-judge/1",
                "--date", "2026-12-02", "--generated-at", "2026-12-02T23:59:59Z",
                "--out", str(self.dir / "noviews"), "--holder-checkpoint-key", KEY]
        stdout, stderr = io.StringIO(), io.StringIO()
        with mock.patch.object(calendar_rows, "write_charts", return_value=False), \
                contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
            code = run_case_set.main(argv)
        log = json.loads(stdout.getvalue())
        self.assertEqual(code, 2, log)
        self.assertIn("chart views could not be written", log["evidence_unavailable"])
        self.assertFalse((self.dir / "noviews" / "report.html").exists())
        # A write error is the same stop, recorded in this run's run.json, never a crash that leaves an earlier one.
        stdout = io.StringIO()
        with mock.patch.object(calendar_rows, "write_charts", side_effect=IsADirectoryError(21, "Is a directory")), \
                contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(io.StringIO()):
            code = run_case_set.main(argv)
        log = json.loads(stdout.getvalue())
        self.assertEqual(code, 2, log)
        self.assertIn("Is a directory", log["evidence_unavailable"])
        self.assertEqual(json.loads((self.dir / "noviews" / "run.json").read_text())["evidence_unavailable"],
                         log["evidence_unavailable"])

    def test_the_title_names_the_period_asked_for(self):
        self.assertEqual(self.run_case_set("p", "--from", "2026-11-28", "--to", "2026-12-03")[0], 0)
        self.assertTrue(self.load()["results"][-1]["view"]["title"].endswith("2026-11-28 to 2026-12-03 (UTC)"))
        self.assertEqual(self.run_case_set("q")[0], 0)
        self.assertTrue(self.load()["results"][-1]["view"]["title"].endswith(": all 3 conversations in these records"))

    def test_a_one_day_period_names_the_day_once_and_an_explicit_label_or_title_is_kept(self):
        day = ("--from", "2026-12-01", "--to", "2026-12-01")
        self.assertEqual(self.run_case_set("d1", *day)[0], 0)
        self.assertEqual(self.load()["results"][-1]["view"]["title"], "Airline support outcomes \u2014 2026-12-01 (UTC)")
        self.assertEqual(self.run_case_set("d2", *day, "--period-label", "the first of December")[0], 0)
        self.assertEqual(self.load()["results"][-1]["view"]["title"],
                         "Airline support outcomes \u2014 the first of December")
        self.assertEqual(self.run_case_set("d3", *day, "--title", "Our title")[0], 0)
        self.assertEqual(self.load()["results"][-1]["view"]["title"], "Our title")
        self.assertEqual(self.run_case_set("d4", "--from", "2026-11-30", "--to", "2026-12-01")[0], 0)
        self.assertEqual(self.load()["results"][-1]["view"]["title"],
                         "Airline support outcomes \u2014 2026-11-30 to 2026-12-01 (UTC)")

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

    def test_carry_examples_seals_the_conversation_text_and_refuses_payloads_none(self):
        # The fixture's capsulectl does not disclose case_bundle headers, so the page step stops; the seals ran first.
        self.run_case_set("ex", "--carry", "examples")
        self.assertEqual([a["--payloads"] for a in self.load()["seal_args"]], ["none", "selected"],
                         "the example cases carry their conversation text, so --carry examples implies selected")
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "p", "--spec",
                               str(SPEC), "--date", "2026-12-02", "--generated-at", "2026-12-02T23:59:59Z",
                               "--out", str(self.dir / "x"), "--holder-checkpoint-key", KEY, "--carry", "examples",
                               "--payloads", "none"], capture_output=True, text=True)
        self.assertEqual(proc.returncode, 2)
        self.assertIn("--carry examples needs --payloads selected", proc.stderr)
        proc = subprocess.run(proc.args[:-4] + ["--fetch-endpoint", "https://cases.example"], capture_output=True,
                              text=True)
        self.assertEqual(proc.returncode, 2)
        self.assertIn("--fetch-endpoint needs --seal", proc.stderr)

    def test_a_period_needs_both_dates(self):
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "p", "--spec",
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
        self.assertEqual(log["calendar"], "none: the pack declares no calendar view")


class ContractHandoff(ShelfFixture):
    """capsule-viewer#1044: the page is built with the pack's published contract, checked before anything is
    judged or sealed; a refusal writes nothing to the book."""
    spec = AIRLINE

    def builds(self):
        return self.load().get("report_builds", [])

    def assert_nothing_written(self, code, log):
        self.assertEqual(code, 2, log)
        self.assertIn("nothing was judged or sealed", log["evidence_unavailable"])
        st = self.load()
        self.assertEqual(self.calls(), 0, "no case was judged")
        self.assertEqual((st["seal_args"], st["results"], st["rows"], self.builds()), ([], [], [], []))

    def test_the_published_contract_and_its_file_digest_reach_every_build(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        source = ROOT / "compiler" / "contracts" / "airline-support-outcomes" / "1.7.0.json"
        digest = hashlib.sha256(source.read_bytes()).hexdigest()
        self.assertEqual(log["contract"], {"contract_ref": "airline-support-outcomes@1.7.0", "sha256": digest})
        builds = self.builds()
        self.assertEqual(len(builds), 1)
        for argv in builds:
            snapshot = pathlib.Path(argv[argv.index("--contract") + 1])
            self.assertEqual(argv[argv.index("--contract-digest") + 1], digest)
            self.assertTrue(snapshot.is_relative_to((self.dir / "run").resolve()), "a snapshot in the run directory")
            self.assertFalse(snapshot.exists(), "the run removes its copy when it ends")
        self.assertEqual(self.load()["contract_reads"], [source.read_bytes().hex()], "the build read the checked bytes")

    def test_a_pack_with_no_published_contract_builds_untiered(self):
        self.spec = SPEC
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        self.assertEqual(log["contract"], "none (no contract is published for run-case-set-test/v1@1)")
        self.assertFalse(any("--contract" in argv for argv in self.builds()))

    def test_a_contract_whose_tiers_differ_from_the_pack_writes_nothing(self):
        spec = json.loads(AIRLINE.read_text())
        spec["clauses"][0]["requirement_tier"] = "informational"
        self.spec = self.dir / "compiled.json"
        self.spec.write_text(json.dumps(spec))
        code, log = self.run_case_set("run")
        self.assert_nothing_written(code, log)
        self.assertIn(f"{spec['clauses'][0]['id']} (informational in the pack, must_have in the contract)",
                      log["evidence_unavailable"])
        self.assertIsNone(log["page_of_this_run"])

    def test_a_capsulectl_without_contract_writes_nothing_for_a_pack_with_an_informational_rule(self):
        self.spec = ROOT / "packs" / "eu-ai-act-obligations" / "compiled" / "compiled.json"
        st = self.load()
        st["no_contract_flag"] = True
        self.save(st)
        code, log = self.run_case_set("run")
        self.assert_nothing_written(code, log)
        self.assertIn("has no --contract, so the page would count", log["evidence_unavailable"])

    def test_a_capsulectl_without_contract_builds_untiered_and_says_so_otherwise(self):
        st = self.load()
        st["no_contract_flag"] = True
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        self.assertFalse(any("--contract" in argv for argv in self.builds()))
        self.assertIn("has no --contract; the page is built without airline-support-outcomes@1.7.0's tiers", self.stderr)
        self.assertIn("has no --contract", log["contract"])


NO_JUDGE = ROOT / "compiler" / "specs" / "tau2-airline-no-judge.yaml"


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
        # A report spec has no compiled contract: no handoff, no --contract (capsule-viewer#1044).
        self.assertNotIn("contract", log)
        self.assertTrue(st["report_builds"])
        self.assertFalse(any("--contract" in argv or "--help" in argv for argv in st["report_builds"]))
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

    def test_a_roll_the_builds_own_write_triggers_is_named_without_a_judge(self):
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-02", rolls=[{"on": "build", "to": "p/2026-12-03"}])
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        self.assertIsNone(log["page_of_this_run"])
        for part in ("window rolled", "p/2026-12-02", "p/2026-12-03", "Rerun", "which is not in this book"):
            self.assertIn(part, log["evidence_unavailable"])

    def test_a_window_read_that_fails_keeps_the_run_or_the_build_error_unchanged(self):
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-02", window_list_fail=[1])
        self.save(st)
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        # The read after a failed build is the second: it fails, so capsulectl's refusal is returned as it was.
        st = self.load()
        st.update(window_list_calls=0, window_list_fail=[2], rolls=[{"on": "build", "to": "p/2026-12-03"}])
        self.save(st)
        code, log = self.run_case_set("second")
        self.assertEqual(code, 2, log)
        self.assertIn("which is not in this book", log["evidence_unavailable"])
        self.assertNotIn("window rolled", log["evidence_unavailable"])

    def test_a_roll_after_the_seal_while_the_cases_are_read_is_named(self):
        # Another process's write opens the next window while this run reads the sealed cases.
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-02", rolls=[{"on": "get", "to": "p/2026-12-03"}])
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        for part in ("window rolled", "it was p/2026-12-02 before", "the newest window is p/2026-12-03",
                     "which is not in this book"):
            self.assertIn(part, log["evidence_unavailable"])

    def test_a_refusal_that_names_no_book_says_only_the_newest_window_seen(self):
        # The build refuses in p/2026-12-03, and another write opens p/2026-12-04 before the run reads the window
        # again: the refusal does not say which book the build wrote into, so none is claimed.
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-02",
                  rolls=[{"on": "build", "to": "p/2026-12-03"}, {"on": "list", "to": "p/2026-12-04"}])
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        message = log["evidence_unavailable"]
        self.assertIn("after `book result build` refused, the newest window is p/2026-12-04", message)
        self.assertNotIn("wrote into", message)

    def test_a_person_selection_is_not_titled_the_whole_shelf_nor_by_the_person(self):
        code, log = self.run_case_set("run", "--cases", "person=p1")
        self.assertEqual(code, 0, log)
        title = self.load()["results"][0]["view"]["title"]
        # the stand-in shelf hands back its three books whatever --cases names
        self.assertTrue(title.endswith(": all 3 conversations of one person in these records"), title)
        self.assertNotIn("shelf", title)
        self.assertNotIn("p1", title)

    def test_the_title_counts_the_conversations_with_claims_not_the_selected_ones(self):
        real = run_case_set.day_document

        def one_short(*a, **kw):
            document, skipped = real(*a, **kw)
            first = document["claims"][0]["id"].split(CASE_SEPARATOR)[0]
            document["claims"] = [c for c in document["claims"] if c["id"].split(CASE_SEPARATOR)[0] != first]
            return document, skipped

        argv = ["--profile", "p", "--spec", str(SPEC), "--capsulectl", str(self.dir / "capsulectl"),
                "--judge-cmd", f"{sys.executable} {self.dir / 'judge.py'}", "--judge-model-id", "test-judge/1",
                "--date", "2026-12-02", "--generated-at", "2026-12-02T23:59:59Z",
                "--out", str(self.dir / "short"), "--holder-checkpoint-key", KEY]
        # in-process, so this run's environment is the test's
        with mock.patch.object(run_case_set, "day_document", one_short), mock.patch.dict(os.environ), \
                contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            run_case_set.main(argv)
        title = self.load()["results"][-1]["view"]["title"]
        self.assertTrue(title.endswith(": 2 of 3 conversations in these records"), title)

    def test_a_whole_selection_title_counts_what_has_a_result(self):
        spec = {"title": "T"}
        for cases, covered, total, said in (
                ("all", 1, 1, "1 conversation"), ("person=p1", 1, 1, "1 conversation"),
                ("all", 3, 3, "all 3 conversations in these records"),
                ("person=p1", 2, 2, "all 2 conversations of one person in these records"),
                ("all", 2, 3, "2 of 3 conversations in these records"),
                ("person=p1", 1, 2, "1 of one person's conversations in these records")):
            self.assertEqual(run_case_set.selection_title(spec, cases, covered, total), f"T: {said}")

    def test_a_report_spec_is_known_by_its_content_not_only_its_file_name(self):
        # judge/report.sh decides by content; a spec named spec.YAML or with no extension must take the same path
        for name in ("spec.YAML", "spec", "spec.txt", "spec.yml"):
            spec = self.dir / name
            spec.write_text(NO_JUDGE.read_text())
            self.assertTrue(run_case_set.reads_as_report_spec(spec), name)
        pack = self.dir / "contract.json"
        pack.write_text(json.dumps({"clauses": [{"id": "c1"}], "judge": {"model_id": "m"}}))
        self.assertFalse(run_case_set.reads_as_report_spec(pack))
        self.assertFalse(run_case_set.reads_as_report_spec(self.dir / "missing"))

    def test_a_malformed_spec_is_refused_before_anything_is_sealed(self):
        spec = self.dir / "broken.yaml"
        spec.write_text("spec_version: report-spec/v1\nclaims: [unclosed\n")
        self.spec = spec
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        self.assertIn("not valid YAML", log["evidence_unavailable"])
        self.assertEqual(self.load()["seal_args"], [])

    def test_a_record_source_is_refused_over_a_case_set(self):
        self.spec = ROOT / "compiler" / "specs" / "mesh-llm-settlement-draft.yaml"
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
        self.spec = ROOT / "compiler" / "specs" / "agent-activity-starter.yaml"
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


class EuOutputGaps(ShelfFixture):
    """#847: the suite each conversation names (B), the companion report over the same sessions (E) and the
    human re-grades paired with this Result's claims by report digest (F), as `x-` members of the Result."""

    def _publish_own(self, body, record_type="own_capsule"):
        st = self.load()
        cid = hashlib.sha256(json.dumps([body, record_type], sort_keys=True).encode()).hexdigest()
        st["seq"] = st.get("seq", 0) + 1
        st.setdefault("own", []).append({"capsule_id": cid, "body": body, "sequence": st["seq"], "record_type": record_type})
        self.save(st)
        return cid

    def _reports(self):
        """{(case id, clause id): report capsule id} of the reports the books hold."""
        return {(r["body"]["case_id"], r["body"]["clause_id"]): r["capsule_id"]
                for book in self.load()["books"].values() for r in book
                if r["action_id"].startswith(run_case_set.REPORT_ACTION)}

    def test_the_suite_each_conversation_names_is_counted_and_an_unstated_one_apart(self):
        st = self.load()
        suite = {"name": "tau2-bench", "revision": "c30d59aa", "revision_from": "results file info.git_commit"}
        for n, book in enumerate(sorted(st["books"])):
            if n < 2:
                st["books"][book][0]["body"]["provenance"]["suite"] = suite
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        stated = self.load()["results"][0]["x-evaluation-suite"]
        self.assertEqual(stated["suites"], [{**suite, "cases": 2}])
        self.assertEqual(stated["cases_not_stating"], 1, "a conversation that names no suite is never counted as one")

    def test_only_the_suite_identity_reaches_the_result(self):
        st = self.load()
        for book in st["books"].values():
            book[0]["body"]["provenance"]["suite"] = {"name": "tau2-bench", "revision": "c30d59aa",
                                                      "revision_from": "results file info.git_commit",
                                                      "debug": "the customer said: my card is 4111"}
        first, second = sorted(st["books"])[:2]
        st["books"][first][0]["body"]["provenance"]["suite"] = {"name": "tau2 bench <b>", "revision": "x"}
        st["books"][second][0]["body"]["provenance"]["suite"] = {"name": "tau2-bench", "revision": "c30d59aa",
                                                                 "revision_from": ["results file info.git_commit"]}
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        stated = self.load()["results"][0]["x-evaluation-suite"]
        self.assertCountEqual(stated["suites"], [{"name": "tau2-bench", "cases": 1},
                                                 {"name": "tau2-bench", "revision": "c30d59aa",
                                                  "revision_from": "results file info.git_commit", "cases": 1}],
                         "a revision whose source is not one of the known strings is not stated")
        self.assertEqual(stated["cases_not_stating"], 1, "a malformed name is not a suite")
        self.assertNotIn("4111", json.dumps(self.load()["results"][0]))

    def test_no_rating_in_the_book_is_an_explicit_empty_state(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        doc = self.load()["results"][0]
        self.assertEqual(doc["x-human-regrades"]["state"], "none")
        self.assertEqual((doc["x-human-regrades"]["pairs"], doc["x-human-regrades"]["summaries"]), ([], []))
        self.assertFalse([c for c in doc["claims"] if c.get("type") == "calibration"])
        self.assertNotIn("x-case-set-comparison", doc, "the test pack names no companion report")

    def test_ratings_pair_with_claims_by_report_digest_and_others_are_not_cited(self):
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        pin, contract = log["judge_pin_digest"], json.loads(SPEC.read_text())["contract"]
        reports = self._reports()
        (case, clause), report = sorted(reports.items())[0]
        week = "week:2026-W49"  # the cases' days, 2026-11-30 and 2026-12-01
        summary = self._publish_own({"record_version": "calibration-summary/v1",
                                     "record_id": f"urn:evidencebook-skills:calibration-summary:{contract}:{week}:{pin[:16]}",
                                     "judge_pin": {"digest": pin}, "computed_at": "2026-12-06T23:59:59Z"})
        def rating(digest, label, week=week):
            return self._publish_own({"record_version": "human-rating/v1", "record_id": f"urn:r:{digest[:8]}:{week}",
                                      "case": {"digest": digest}, "label": label})
        paired = rating(report, "not_met")
        other = rating("f" * 64, "met")  # a rating of a report this Result does not rest on
        lone = rating(reports[sorted(reports)[1]], "met", week="week:2026-W40")  # its week has no summary here
        code, log = self.run_case_set("second")
        self.assertEqual(code, 0, log)
        doc = self.load()["results"][-1]
        regrades = doc["x-human-regrades"]
        self.assertEqual(regrades["state"], "rated")
        claim_id = f"{case}{CASE_SEPARATOR}{clause}"
        self.assertEqual([(p["claim"], p["report"], p["rating"]) for p in regrades["pairs"]], [(claim_id, report, paired)])
        self.assertEqual(regrades["summaries"], [summary])
        self.assertEqual(regrades["unpaired_ratings"], 1, "a rating of this Result's report with no summary is counted")
        calibration = [c for c in doc["claims"] if c.get("type") == "calibration"]
        self.assertEqual(len(calibration), 1)
        cited = [e["digest"] for e in calibration[0]["evidence"]]
        self.assertEqual(cited, [summary, paired], "the summary, then only the ratings of this Result's reports")
        self.assertNotIn(other, cited)
        self.assertNotIn(lone, cited)
        # The calendar read only the case claims: every row names a case, none a calibration claim.
        self.assertTrue(all(c.get("type") != "calibration" or c["id"].startswith("calibration-") for c in doc["claims"]))

    def test_a_rating_whose_summary_is_not_sealed_yet_is_said_so(self):
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        report = sorted(self._reports().values())[0]
        self._publish_own({"record_version": "human-rating/v1", "record_id": "urn:r:1:week:2026-W49",
                           "case": {"digest": report}, "label": "met"})
        code, log = self.run_case_set("second")
        self.assertEqual(code, 0, log)
        regrades = self.load()["results"][-1]["x-human-regrades"]
        self.assertEqual((regrades["state"], regrades["unpaired_ratings"], regrades["pairs"]),
                         ("rated_awaiting_summary", 1, []))

    def test_a_week_rated_in_two_sittings_cites_each_rating_once(self):
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        pin, contract = log["judge_pin_digest"], json.loads(SPEC.read_text())["contract"]
        reports = sorted(self._reports().values())
        prefix = f"urn:evidencebook-skills:calibration-summary:{contract}:week:2026-W49"
        # Both sittings stamp the week's end, as run_weekly.py does; the later one in the log stands.
        self._publish_own({"record_version": "calibration-summary/v1", "record_id": f"{prefix}:z",
                           "judge_pin": {"digest": pin}, "computed_at": "2026-12-06T23:59:59Z"})
        ratings = [self._publish_own({"record_version": "human-rating/v1", "record_id": f"urn:r:{n}:week:2026-W49",
                                      "case": {"digest": reports[n]}, "label": "met"}) for n in range(2)]
        newest = self._publish_own({"record_version": "calibration-summary/v1", "record_id": f"{prefix}:a",
                                    "judge_pin": {"digest": pin}, "computed_at": "2026-12-06T23:59:59Z"})
        code, log = self.run_case_set("second")
        self.assertEqual(code, 0, log)
        regrades = self.load()["results"][-1]["x-human-regrades"]
        self.assertEqual(regrades["summaries"], [newest], "the newest summary of the week stands for it")
        self.assertEqual(sorted(p["rating"] for p in regrades["pairs"]), sorted(ratings))

    def test_a_summary_published_into_the_book_is_never_cited(self):
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        pin, contract = log["judge_pin_digest"], json.loads(SPEC.read_text())["contract"]
        report = sorted(self._reports().values())[0]
        summary = {"record_version": "calibration-summary/v1",
                   "record_id": f"urn:evidencebook-skills:calibration-summary:{contract}:week:2026-W49:x",
                   "judge_pin": {"digest": pin}, "computed_at": "2026-12-06T23:59:59Z"}
        own = self._publish_own(summary)
        rating = self._publish_own({"record_version": "human-rating/v1", "record_id": "urn:r:1:week:2026-W49",
                                    "case": {"digest": report}, "label": "met"})
        self._publish_own(summary, record_type="published_capsule")  # later in the log, from elsewhere (#858)
        code, log = self.run_case_set("second")
        self.assertEqual(code, 0, log)
        regrades = self.load()["results"][-1]["x-human-regrades"]
        self.assertEqual(regrades["summaries"], [own])
        self.assertEqual([p["rating"] for p in regrades["pairs"]], [rating])

    def test_a_summary_with_no_rating_reads_sampled_none_rated(self):
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        contract = json.loads(SPEC.read_text())["contract"]
        self._publish_own({"record_version": "calibration-summary/v1",
                           "record_id": f"urn:evidencebook-skills:calibration-summary:{contract}:week:2026-W49:x",
                           "judge_pin": {"digest": log["judge_pin_digest"]}, "computed_at": "2026-12-06T23:59:59Z"})
        code, log = self.run_case_set("second")
        self.assertEqual(code, 0, log)
        self.assertEqual(self.load()["results"][-1]["x-human-regrades"]["state"], "sampled_none_rated")


class RegradeRows(ShelfFixture):
    """#862: each paired re-grade whose label and verdict are both met or not_met is an `adjudication` row on the
    day it was rated, in the same pack as the case rows and through the plan's seq; the others are counted."""
    spec = AIRLINE
    _publish_own, _reports = EuOutputGaps._publish_own, EuOutputGaps._reports

    def rate(self, pin, ratings):
        """A week-49 summary and one rating per (report, label, rated_at), as judge/run_weekly.py seals them."""
        contract = json.loads(AIRLINE.read_text())["contract"]
        self._publish_own({"record_version": "calibration-summary/v1",
                           "record_id": f"urn:evidencebook-skills:calibration-summary:{contract}:week:2026-W49:{pin[:16]}",
                           "judge_pin": {"digest": pin}, "computed_at": "2026-12-06T23:59:59Z"})
        return [self._publish_own({"record_version": "human-rating/v1", "record_id": f"urn:r:{n}:week:2026-W49",
                                   "case": {"digest": report}, "label": label, "rated_at": at, "blind": True,
                                   "rater_ref": "rater-1"})
                for n, (report, label, at) in enumerate(ratings)]

    def judged(self):
        """The judged clause reports (a recomputed one names no judge pin), by capsule id."""
        return sorted(r["capsule_id"] for book in self.load()["books"].values() for r in book
                      if r["action_id"].startswith(run_case_set.REPORT_ACTION) and r["body"].get("judge_pin_digest"))

    def regrade_rows(self):
        return [r for r in self.load()["rows"] if r["kind"] == "adjudication"]

    def test_only_countable_pairs_in_the_window_are_appended_and_the_rest_are_counted(self):
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        a, b, c = self.judged()[:3]
        counted, neither, late = self.rate(log["judge_pin_digest"], [
            (a, "not_met", "2026-12-01T09:30:00Z"),       # the judge said met: a re-grade that differs
            (b, "not_evaluable", "2026-12-01T10:00:00Z"),  # neither agreement nor disagreement
            (c, "met", "2026-12-06T23:59:59Z")])           # rated after the calendar's last day
        code, log = self.run_case_set("second")
        self.assertEqual(code, 0, log)
        rows = self.regrade_rows()
        self.assertEqual([(r["at"], r["report"], r["rating"]) for r in rows], [("2026-12-01T09:30:00Z", a, counted)],
                         "one row, dated by rated_at, with no agreement passed")
        self.assertNotIn(late, {r["rating"] for r in rows}, "a rating outside the window is not appended")
        self.assertEqual(log["adjudication_rows"], {"left_out": 1, "outside_window": 1,
                                                    "appended": 1, "already_recorded": 0})
        plan = self.load()["plans"][-1]
        nodes = {n["id"]: n for n in plan["nodes"]}
        self.assertIn("adjudication", nodes["population"]["params"]["record_types"])
        self.assertEqual(nodes["pack"]["params"]["where"][0]["equal"], rows[0]["pack"], "the case rows' pack")
        self.assertEqual(nodes["population"]["params"]["through_seq"], 100 + len(self.load()["rows"]) - 1)
        # The calibration claim is not a case: it is in the Result but never in a per-day row.
        self.assertTrue(any(c.get("type") == "calibration" for c in self.load()["results"][-1]["claims"]))
        code, log = self.run_case_set("third")
        self.assertEqual(code, 0, log)
        self.assertEqual(len(self.regrade_rows()), 1, "a re-run adds no row")
        self.assertEqual((log["adjudication_rows"]["appended"], log["adjudication_rows"]["already_recorded"]), (0, 1))

    def test_a_recomputed_report_or_an_uncountable_verdict_has_no_row(self):
        body = {"label": "met", "rated_at": "2026-12-01T09:30:00Z"}
        rows, counts = run_case_set.adjudication_rows(
            [("judged", "g1", body), ("recomputed", "g2", body), ("undecided", "g3", body),
             ("judged", "g4", {"label": "met", "rated_at": "2026-12-01T23:59:59+00:00"}),
             ("judged", "g5", {"label": "met", "rated_at": "2026-12-02T00:30:00+01:00"})],
            {"judged": "not_met", "undecided": "not_evaluable"}, "2026-11-30", "2026-12-01")
        self.assertEqual([r[2]["rating_capsule_id"] for r in rows], ["g1", "g4", "g5"],
                         "a rated_at is placed on its UTC day: 00:30+01:00 is the 1st")
        self.assertEqual(counts, {"left_out": 2, "outside_window": 0})
        for bad in (None, "yesterday", "2026-12-01T09:30:00", "0001-01-01T00:00:00+01:00"):
            with self.assertRaises(EvidenceUnavailable, msg=bad):
                run_case_set.adjudication_rows([("judged", "g", {"label": "met", "rated_at": bad})],
                                               {"judged": "met"}, "2026-11-30", "2026-12-01")

    def test_an_append_the_capsulectl_refuses_stops_the_run_and_delivers_no_page(self):
        code, log = self.run_case_set("out")
        self.assertEqual(code, 0, log)
        page = (self.dir / "out" / "report.html").read_bytes()
        first, second = self.rate(log["judge_pin_digest"], [(self.judged()[0], "not_met", "2026-12-01T09:30:00Z"),
                                                            (self.judged()[1], "met", "2026-11-30T12:00:00Z")])
        st = self.load()
        st["refuse_adjudication"] = [second]
        st["rows_calls"] = 0
        self.save(st)
        results = len(st["results"])
        code, log = self.run_case_set("out")
        self.assertEqual(code, 2, log)
        self.assertIn("withheld", log["evidence_unavailable"])
        self.assertRegex(log["evidence_unavailable"], r"line \d+: ", "the refused line is named")
        self.assertEqual(self.regrade_rows(), [], "a refused line writes nothing")
        self.assertIsNone(log["page_of_this_run"])
        self.assertEqual((self.dir / "out" / "report.html").read_bytes(), page, "the earlier page stays as it was")
        self.assertEqual(len(self.load()["results"]), results, "no Result is built")
        st = self.load()
        st["refuse_adjudication"] = []
        self.save(st)
        code, log = self.run_case_set("out")
        self.assertEqual(code, 0, log)
        self.assertEqual(sorted(r["rating"] for r in self.regrade_rows()), sorted([first, second]), "no row twice")
        self.assertEqual((log["adjudication_rows"]["appended"], log["adjudication_rows"]["already_recorded"]), (2, 0))
        self.assertEqual(self.load()["rows_calls"], 1, "one batch call writes the whole calendar")

    def test_a_run_after_the_window_rolled_seals_its_rows_afresh_and_draws_the_calendar(self):
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12")  # the store rolled: the first run's rows are in book "p"
        self.save(st)
        code, log = self.run_case_set("second")
        self.assertEqual(code, 0, log)
        self.assertEqual(log["calendar"], "drawn")
        # The case set sealed in the new window is another set, so its rows carry another tag and are sealed there.
        self.assertEqual(self.load()["plans"][-1]["nodes"][0]["params"]["book_id"], "p/2026-12")
        tags = {r["pack"] for r in self.load()["rows"]}
        self.assertEqual({r["book"] for r in self.load()["rows"] if r["pack"] == self.load()["plans"][-1]["nodes"][2]["params"]["where"][0]["equal"]}, {"p/2026-12"})
        self.assertEqual(len(tags), 2)

    def test_rows_split_across_two_books_stop_the_run(self):
        # The window rolls at the first calendar row and again at the second, so the rows are in two books.
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-01",
                  rolls=[{"on": "append", "to": "p/2026-12-02"}, {"on": "append", "to": "p/2026-12-03"}])
        self.save(st)
        code, log = self.run_case_set("split")
        self.assertEqual(code, 2, log)
        self.assertEqual(self.load()["results"], [], "no Result is built")
        self.assertIn("the calendar's plan reads one book", log["evidence_unavailable"])
        self.assertIn("Rerun", log["evidence_unavailable"])
        self.assertFalse((self.dir / "split" / "report.html").exists())
        self.assertEqual(log["calendar"], "none: the run stopped before the calendar was planned")

    def test_a_windowed_store_plans_over_its_current_window(self):
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12")
        self.save(st)
        code, log = self.run_case_set("first")
        self.assertEqual(code, 0, log)
        population = self.load()["plans"][-1]["nodes"][0]["params"]
        self.assertEqual(population["book_id"], "p/2026-12")


class WindowRoll(ShelfFixture):
    """#864: the store's window rolls between `book case set seal` and `book result build`, so the case set is in
    the earlier window's book and the build, which resolves citations in the current book only, refuses. The run
    stops through its error path with a refusal that names the roll, the two windows and the rerun. The pack
    declares a calendar, so the run appends its rows between the seal and the build."""
    spec = AIRLINE

    def start_windowed(self, roll_on, to="p/2026-12-03"):
        # A day window, not a month: the detection compares books, whatever the period (window_cmd.go:66-70).
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-02", rolls=[{"on": roll_on, "to": to}])
        self.save(st)

    def assert_refused_for_the_roll(self, code, log, out, refusal):
        self.assertEqual(code, 2, log)
        self.assertIsNone(log["page_of_this_run"])
        message = log["evidence_unavailable"]
        for part in ("window rolled", "it was p/2026-12-02 before the case set was sealed", "p/2026-12-03",
                     "Rerun", "no Result and no page", refusal):
            self.assertIn(part, message)
        self.assertIn("window rolled", self.stderr)
        self.assertFalse((self.dir / out / "report.html").exists(), "no page is built")

    def test_a_roll_between_the_seal_and_the_build_is_named(self):
        self.start_windowed("append")  # the calendar rows are the first write past the boundary
        code, log = self.run_case_set("run")
        # The rows and the plan are in the new window; the case set the Result cites is not.
        self.assert_refused_for_the_roll(code, log, "run", "which is not in this book")
        self.assertEqual(self.load()["results"], [], "no Result is built")

    def test_a_roll_the_builds_own_first_write_triggers_is_named(self):
        self.start_windowed("build")
        code, log = self.run_case_set("run")
        # The plan names the earlier window's book, and capsulectl refuses it before the citations.
        self.assert_refused_for_the_roll(code, log, "run", '--plan reads book "p/2026-12-02"')

    def test_the_earlier_page_is_kept_when_a_roll_stops_the_run(self):
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)
        page = (self.dir / "run" / "report.html").read_bytes()
        self.start_windowed("build")
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        self.assertEqual(log["page_kept_from_earlier_run"]["sha256"], hashlib.sha256(page).hexdigest())
        self.assertEqual((self.dir / "run" / "report.html").read_bytes(), page)

    def test_an_ordinary_build_error_is_returned_unchanged(self):
        for windowed in (True, False):
            with self.subTest(windowed=windowed):
                st = self.load()
                st.update(refuse_build="claim c1: evidence is malformed", windowed=windowed, current_book="p/2026-12-02")
                self.save(st)
                code, log = self.run_case_set(f"run-{windowed}")
                self.assertEqual(code, 2, log)
                self.assertIn("claim c1: evidence is malformed", log["evidence_unavailable"])
                self.assertNotIn("window rolled", log["evidence_unavailable"])

    def test_an_unrelated_build_error_is_not_blamed_on_a_roll(self):
        self.start_windowed("build")
        st = self.load()
        st["refuse_build"] = "--plan: open calendar-plan.json: no such file or directory"
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        self.assertIn("no such file or directory", log["evidence_unavailable"])
        self.assertNotIn("window rolled", log["evidence_unavailable"])

    def test_two_rolls_name_the_window_before_the_seal_and_the_one_the_build_wrote_into(self):
        # The seal is the first write past one boundary and the build past the next: the build's book is the one
        # capsulectl's plan refusal names, never a window read later.
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-01",
                  rolls=[{"on": "seal", "to": "p/2026-12-02"}, {"on": "build", "to": "p/2026-12-03"}])
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 2, log)
        for part in ("it was p/2026-12-01 before the case set was sealed", "`book result build` wrote into p/2026-12-03",
                     '--plan reads book "p/2026-12-02"'):
            self.assertIn(part, log["evidence_unavailable"])

    def test_a_window_list_that_fails_never_stops_the_run(self):
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-02", window_list_fail=[1])  # the read before the seal
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)

    def test_a_store_that_does_not_roll_builds_as_before(self):
        st = self.load()
        st.update(windowed=True, current_book="p/2026-12-02")
        self.save(st)
        code, log = self.run_case_set("run")
        self.assertEqual(code, 0, log)


class OtherBookRefusal(unittest.TestCase):
    """#864: only capsulectl's own refusals of a record or plan the written book does not hold are renamed."""

    def test_capsulectls_refusals_are_recognized(self):
        cases = {
            'claim c1 cites ab12 as evidence, which is not in this book (neither a published capsule nor a record id); '
            'a Result is sealed only over evidence the book holds': (True, None),
            '--plan reads book "p/2026-12", but this profile\'s book is "p/2027-01"; a plan runs only over the book '
            'it names': (True, "p/2027-01"),
            "the Result is refused: claims[3] cites ab12cd34..., which names no record among the records supplied; "
            "its kind cannot be read": (True, None),
        }
        # A claim id may say anything, a file error's words too: the refusal is still recognized.
        cases['claim 2026-12-02::permission denied: no such file or directory cites ab12 as evidence, which is not '
              'in this book (neither a published capsule nor a record id)'] = (True, None)
        for message, want in cases.items():
            for lead in ("", "capsulectl: "):  # as capsulectl prints it (capsule-cli cli/narration.go exitTo)
                self.assertEqual(run_case_set.other_book_refusal("capsulectl book exited 2: " + lead + message), want,
                                 message)

    def test_the_missing_record_line_a_real_result_build_printed(self):
        # The file report/go/internal/book's tests pin, printed by a real `book result build`.
        printed = (pathlib.Path(__file__).resolve().parents[2]
                   / "report/go/internal/book/testdata/missing-record-refusal.txt").read_text().strip()
        self.assertEqual(run_case_set.other_book_refusal("capsulectl book exited 2: " + printed), (True, None))
        self.assertEqual(run_case_set.other_book_refusal(
            "capsulectl book exited 2: capsulectl-book: the Result does not cross-check: 3 finding(s)"), (False, None))

    def test_an_older_capsulectls_findings_with_another_beside_them_are_not(self):
        missing = ("claims[0] cites ab12cd34ef56..., which names no record among the records supplied; "
                   "its kind cannot be read")
        summary = "claims[0] cites 0 calibration-summary/v1 record(s); a calibration claim cites exactly one"
        lead = "capsulectl book exited 2: capsulectl-book: the Result does not cross-check: "
        self.assertEqual(run_case_set.other_book_refusal(lead + missing + "; " + summary), (True, None))
        for other in ("evaluated_population 7, but 1 in-force claim(s)", summary.replace("claims[0]", "claims[1]")):
            self.assertEqual(run_case_set.other_book_refusal(lead + missing + "; " + other), (False, None), other)

    def test_other_errors_are_not(self):
        for message in ("--plan: open /tmp/which is not in this book/plan.json: no such file or directory",
                        "input file not found: /tmp/claim c1 cites ab12 as evidence, which is not in this book "
                        "(neither a published capsule nor a record id)/plan.json",
                        "cannot read input file: /tmp/cites ab12cd34..., which names no record among the records "
                        "supplied/plan.json",
                        "capsulectl book exited 2: capsulectl: open /tmp/--plan reads book \"a\", but this profile's "
                        "book is \"b\"/plan.json: permission denied",
                        "capsulectl book exited 2: capsulectl: --plan: open /tmp/claim c1 cites ab as evidence, which "
                        "is not in this book (neither a published capsule nor a record id): no such file or directory",
                        "claims[0]: the headline does not recompute", ""):
            self.assertEqual(run_case_set.other_book_refusal(message), (False, None), message)

    def test_a_window_read_that_cannot_start_reads_as_unknown(self):
        self.assertIsNone(run_case_set.window_now("/nonexistent/capsulectl", "p"))


class CompanionComparison(ShelfFixture):
    """E (#847): an EU Result binds the newest airline Result over the same `all` selection and period, read
    from the book, and says the two cover the same (case book, conversation Capsule) members only when they do."""

    spec = AIRLINE
    EU = {"contract": "eu-ai-act-obligations/v1"}

    def _args(self, cases="all", period=("2026-11-30", "2026-12-01")):
        import types
        return types.SimpleNamespace(profile="p", cases=cases, period=period)

    def _members(self):
        return [(book, recs[0]["capsule_id"]) for book, recs in self.load()["books"].items()]

    def _compare(self, members=None, **kw):
        work = self.dir / "work-eu"
        work.mkdir(exist_ok=True)
        return run_case_set.companion_comparison(str(self.dir / "capsulectl"), self._args(**kw), self.EU,
                                                 self._members() if members is None else members, work)

    def _airline(self, out, *extra):
        code, log = self.run_case_set(out, "--from", "2026-11-30", "--to", "2026-12-01", *extra)
        self.assertEqual(code, 0, log)
        return log["result_record"]

    def test_the_newest_matching_airline_result_is_bound_and_the_same_members_are_said_so(self):
        self._airline("older")
        newest = self._airline("newer", "--title", "again")
        got = self._compare()
        self.assertEqual(got["result"], newest)
        self.assertTrue(got["same_members"])
        self.assertEqual(got["members"], {"here": 3, "there": 3, "in_both": 3})
        self.assertEqual((got["only_here"], got["only_there"], got["conversation_differs"]), ([], [], []))

    def test_differing_members_are_never_claimed_equal(self):
        self._airline("run")
        members = self._members()
        extra = members + [("urn:tau2:airline:task-9:trial-0", "e" * 64)]
        got = self._compare(members=extra)
        self.assertFalse(got["same_members"])
        self.assertEqual(got["only_here"], ["urn:tau2:airline:task-9:trial-0"])
        swapped = [(members[0][0], "d" * 64)] + members[1:]
        got = self._compare(members=swapped)
        self.assertFalse(got["same_members"])
        self.assertEqual(got["conversation_differs"], [members[0][0]])
        self.assertEqual(got["members"]["in_both"], 2)

    def test_another_period_a_person_selection_and_an_unrelated_pack_are_not_bound(self):
        self._airline("run")
        self.assertIsNone(self._compare(period=("2026-11-01", "2026-11-30"))["result"])
        self.assertIsNone(self._compare(cases="person=p1")["result"])
        st = self.load()
        unrelated = dict(st["result_records"][-1], record_id="u" * 64, sequence=99,
                         doc={**st["result_records"][-1]["doc"], "claims": [
                             dict(c, contract_ref="other-pack@9.9.9") for c in st["result_records"][-1]["doc"]["claims"]]})
        st["result_records"].append(unrelated)
        self.save(st)
        self.assertEqual(self._compare()["result"], st["result_records"][-2]["record_id"],
                         "a newer Result of another pack is read and passed over")

    def test_a_match_behind_many_newer_results_is_found(self):
        bound = self._airline("run")
        st = self.load()
        for n in range(6):
            st["result_records"].append(dict(st["result_records"][0], record_id=f"{n}" * 64, sequence=100 + n,
                                             doc={**st["result_records"][0]["doc"], "claims": [
                                                 dict(c, contract_ref="other-pack@1") for c in st["result_records"][0]["doc"]["claims"]]}))
        before = len(st.get("disclosed", []))
        self.save(st)
        self.assertEqual(self._compare()["result"], bound)
        self.assertEqual(len(self.load()["disclosed"]) - before, 7, "each Result read until the match is one disclosure")

    def test_a_result_that_cannot_be_read_never_stops_the_report(self):
        bound = self._airline("run")
        st = self.load()
        st["result_records"].append(dict(st["result_records"][0], record_id="9" * 64, sequence=100))
        st["refuse_disclose"] = ["9" * 64]
        self.save(st)
        got = self._compare()
        self.assertEqual(got["result"], bound, "a newer Result over the size limit is passed over")
        self.assertEqual(got["results_unreadable"], ["9" * 64], "and named, so the binding is not read as the newest")
        st = self.load()
        st["refuse_disclose"].append(bound)
        self.save(st)
        got = self._compare()
        self.assertIsNone(got["result"])
        self.assertEqual(sorted(got["results_unreadable"]), sorted(["9" * 64, bound]))
        self.assertIn("incomplete", got["note"])

    def test_a_match_whose_case_bundle_cannot_be_read_is_passed_over(self):
        bound = self._airline("run")
        st = self.load()
        st["purged"] = sorted(st["bundles"])
        self.save(st)
        got = self._compare()
        self.assertIsNone(got["result"])
        self.assertEqual(got["results_unreadable"], [bound])

    def test_a_tier_b_capsule_beside_the_conversation_changes_nothing(self):
        self._airline("run")
        st = self.load()
        for bundle in st["bundles"].values():
            bundle["records"].append({"capsule_id": "b" * 64, "action_id": "urn:tau2:airline:handoff:1"})
        self.save(st)
        got = self._compare()
        self.assertTrue(got["same_members"], got)
        self.assertEqual(got["conversation_differs"], [])

    def test_no_companion_result_says_where_it_looked(self):
        got = self._compare()
        self.assertIsNone(got["result"])
        self.assertEqual(got["searched"]["log"], "p")
        self.assertIn("newest window", got["searched"]["scope"])
        self.assertIn("airline-support-outcomes", got["note"])

    def test_compare_members(self):
        a, b = [("x", "1"), ("y", "2")], [("y", "2"), ("x", "1")]
        self.assertTrue(run_case_set.compare_members(a, b)["same_members"])
        self.assertFalse(run_case_set.compare_members(a, b[:1])["same_members"])
        got = run_case_set.compare_members(a, [("x", None), ("y", "2")])
        self.assertFalse(got["same_members"], "a book whose conversation is not in the other's bundle is never the same")
        self.assertEqual(got["conversation_differs"], ["x"])
        self.assertEqual(run_case_set.member_there("x", {"records": [{"capsule_id": "1"}, {"capsule_id": "t"}]}, "1"),
                         ("x", "1"))
        self.assertEqual(run_case_set.member_there("x", {"records": [{"capsule_id": "2"}]}, "1"), ("x", None))


class ExampleCases(unittest.TestCase):
    """Which cases a page carries in full (evidencebook#2102, docs/design/sealed-report-size.md): per rule, one case
    that failed it and one that met it, deduped, under the page limit."""

    def claims(self, table):
        return [{"id": f"{case}{CASE_SEPARATOR}{rule}", "verdict": v} for case, rules in table.items()
                for rule, v in rules.items()]

    TABLE = {
        "c1": {"r1": "not_met", "r2": "met", "r3": "not_evaluable"},
        "c2": {"r1": "not_met", "r2": "not_met", "r3": "out_of_scope"},
        "c3": {"r1": "met", "r2": "met", "r3": "not_met"},
        "c4": {"r1": "out_of_scope", "r2": "not_evaluable", "r3": "met"},
    }

    def test_verdicts_come_from_the_claim_ids(self):
        self.assertEqual(run_case_set.case_verdicts(self.claims({"c1": {"r1": "met"}})), {"c1": {"r1": "met"}})

    def test_every_available_pair_is_covered_once_met_only_rules_included(self):
        v = run_case_set.case_verdicts(self.claims(self.TABLE))
        carried = run_case_set.example_cases(v, {c: 100 for c in v})
        self.assertEqual(len(carried), len(set(carried)))
        need = {(r, x) for rules in v.values() for r, x in rules.items() if x in ("met", "not_met")}
        got = {(r, x) for c in carried for r, x in v[c].items() if x in ("met", "not_met")}
        self.assertEqual(got, need)
        self.assertIn(("r3", "met"), got)  # r3 is met by one case only, a not_evaluable one never stands for it

    def test_a_case_not_evaluable_or_out_of_scope_is_no_example_of_the_rule(self):
        v = {"c1": {"r": "not_evaluable"}, "c2": {"r": "out_of_scope"}}
        self.assertEqual(run_case_set.example_cases(v, {"c1": 1, "c2": 1}), [])

    def test_ties_go_to_the_smaller_bundle_then_the_case_id_whatever_the_input_order(self):
        v = {"b": {"r": "met"}, "a": {"r": "met"}, "c": {"r": "met"}}
        sizes = {"a": 20, "b": 10, "c": 10}
        self.assertEqual(run_case_set.example_cases(v, sizes), ["b"])
        self.assertEqual(run_case_set.example_cases(dict(reversed(list(v.items()))), sizes), ["b"])

    def test_greedy_takes_the_case_that_serves_most_pairs(self):
        v = {"big": {"r1": "met", "r2": "met", "r3": "met"}, "x": {"r1": "met"}, "y": {"r2": "met"}}
        self.assertEqual(run_case_set.example_cases(v, {"big": 900, "x": 1, "y": 1}), ["big"])

    def test_under_the_limit_the_cover_is_carried_whole(self):
        v = run_case_set.case_verdicts(self.claims(self.TABLE))
        sizes = {c: 100 for c in v}
        carried, uncovered = run_case_set.carry_within_budget(v, sizes, base=1000, limit=10_000)
        self.assertEqual(carried, run_case_set.example_cases(v, sizes))
        self.assertEqual(uncovered, [])

    def test_a_day_where_every_rule_fails_stays_under_the_limit_and_names_what_it_left_out(self):
        rules = [f"r{i:02d}" for i in range(36)]
        v = {f"c{i:02d}": {r: ("not_met" if r == rules[i] else "out_of_scope") for r in rules} for i in range(36)}
        v["m"] = {r: "met" for r in rules}
        sizes = {c: 155_000 for c in v}
        carried, uncovered = run_case_set.carry_within_budget(v, sizes, base=2_100_000)
        self.assertLess(2_100_000 + sum(sizes[c] for c in carried), run_case_set.PAGE_LIMIT_BYTES)
        self.assertEqual(len(carried), 5)  # 0.9 MB of room, 155 KB a case
        # not_met examples are taken before met ones, in rule order
        self.assertEqual(carried, [f"c{i:02d}" for i in range(5)])
        self.assertEqual(sorted(uncovered), sorted([(r, "not_met") for r in rules[5:]] + [(r, "met") for r in rules]))

    def test_the_limit_is_strict(self):
        v = {"c": {"r": "met"}}
        with self.assertRaises(EvidenceUnavailable):
            run_case_set.carry_within_budget(v, {"c": 1}, base=run_case_set.PAGE_LIMIT_BYTES)
        carried, _ = run_case_set.carry_within_budget(v, {"c": 1}, base=run_case_set.PAGE_LIMIT_BYTES - 2)
        self.assertEqual(carried, ["c"])
        # a case that would bring the page to exactly the limit is not added
        carried, uncovered = run_case_set.carry_within_budget(v, {"c": 2}, base=run_case_set.PAGE_LIMIT_BYTES - 2)
        self.assertEqual((carried, uncovered), ([], [("r", "met")]))


if __name__ == "__main__":
    unittest.main()
