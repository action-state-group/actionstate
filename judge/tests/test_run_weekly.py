"""judge/run_weekly.py end to end on judge/tests/fake_case_shelf.py (#841, #842): what the weekly blind sample binds.

- Each blind packet is keyed by an opaque packet id bound to one sampled report, so two reports of one case are
  two packets, two sealed ratings with distinct record ids, and two pairs in the calibration summary.
- The week's sample is drawn once: a later run (a repeat, or the one given the ratings) reads the sealed
  manifest back and draws nothing, even when the week's frame grew in between.
- The frame is one pack's: two packs judged into the same case books sample apart, and a rating of one pack's
  packet is refused by the other's run.
- A run on a profile whose own book is split by window is refused before it writes anything.

The judge is a fixture that answers each (task, clause, judge model) from a table the test writes, so a test
knows every verdict it rates. judge/tests/fresh_env.sh runs the skill on the real capsulectl.

    python3 -m unittest tests.test_run_weekly
"""
import datetime
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "judge" / "tests"))
from test_cron_day_rule import ticket  # noqa: E402

BASE = json.loads((ROOT / "packs" / "tau2-airline-policy" / "compiled" / "compiled.json").read_text())
# ISO week 2026-W44 runs from Monday 2026-10-26 to Sunday 2026-11-01: across two months.
OCT, NOV, NOW = "2026-10-28", "2026-11-01", "2026-11-03T03:00:00Z"
WEEK = "week:2026-W44"
# When the tests' reviewer rated: after the packets are written (the fake book commits everything at NOW) and
# before the real clock. resume() gives it to each rating that names no rated_at of its own.
RATED = "2026-11-03T09:00:00Z"

JUDGE_FIXTURE = r'''
import json, os, sys
request = json.load(sys.stdin)
if request.get("describe") is True:
    json.dump({"instruction_template_digest": "f" * 64}, sys.stdout)
    sys.exit(0)
table = json.loads(open(os.environ["VERDICTS"]).read())
answer = lambda clause: {"verdict": table.get(f"{request['case']['task_id']}|{clause['id']}|{request['judge_model_id']}",
                                             "met"), "rationale": "fixture judge rationale"}
if "clauses" in request:  # a judge_batch pack: one call answers every clause of the case
    json.dump({"answers": {c["id"]: answer(c) for c in request["clauses"]}}, sys.stdout)
else:
    json.dump(answer(request["clause"]), sys.stdout)
'''


STATEMENT = {"role": "airline support lead", "qualification": "ten years in airline support", "stated_by": "rater"}
STATED_FLAGS = ("--rater-role", STATEMENT["role"], "--rater-qualification", STATEMENT["qualification"],
                "--stated-by", STATEMENT["stated_by"])

def pack(contract, digest, seed):
    """A two-clause pack built from the tau2 airline policy pack: same judge files, its own contract, digest
    and seed, so the test can judge two packs into one shelf."""
    spec = json.loads(json.dumps(BASE))
    spec["clauses"].append(dict(spec["clauses"][0], id="second-clause"))
    spec.update(contract=contract, sample_policy=dict(spec["sample_policy"], seed=seed))
    if digest:
        spec["pack_source_digest"] = digest
    return spec


# The airline outcomes pack as compiled, with every clause drawn: a stratum of 20 takes every report of the
# test's two tickets, so each of its 9 criteria, the switched `task_resolution.done_in_full` included, gets a
# packet (#850).
OUTCOMES = json.loads((ROOT / "packs" / "airline-support-outcomes" / "compiled" / "compiled.json").read_text())
OUTCOMES["sample_policy"] = dict(OUTCOMES["sample_policy"], per_stratum=20)
PACK_A = pack("pack-a/v1", "a" * 64, "seed-a")
PACK_A_RECOMPILED = pack("pack-a/v1", "c" * 64, "seed-a")
PACK_B = pack("pack-b/v1", "b" * 64, "seed-b")


class WeeklyRun(unittest.TestCase):
    """The fixture and helpers every weekly test runs on."""

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        books = dict([ticket(1, OCT, OCT), ticket(2, NOV, NOV)])
        self.state = self.tmp / "shelf.json"
        self.state.write_text(json.dumps({"books": books, "profile_book": [], "bundles": {}, "closes": {}, "seals": 0}))
        ctl = self.tmp / "capsulectl"
        ctl.write_text(f"#!/bin/sh\nexec {sys.executable} {ROOT / 'judge' / 'tests' / 'fake_case_shelf.py'} \"$@\"\n")
        ctl.chmod(0o755)
        self.ctl = str(ctl)
        (self.tmp / "judge.py").write_text(JUDGE_FIXTURE)
        self.verdicts = self.tmp / "verdicts.json"
        self.verdicts.write_text("{}")
        self.specs = {}
        for name, spec in (("a", PACK_A), ("a2", PACK_A_RECOMPILED), ("b", PACK_B), ("outcomes", OUTCOMES),
                           ("suppressing", dict(PACK_A, disclosure={"suppress": ["agent_output"]}))):
            self.specs[name] = self.tmp / f"{name}.json"
            self.specs[name].write_text(json.dumps(spec))

    # -- running the scripts ---------------------------------------------------------------------------------

    def env(self, **extra):
        return dict(os.environ, FAKE_SHELF=str(self.state), FAKE_NOW=NOW, VERDICTS=str(self.verdicts),
                    XDG_STATE_HOME=str(self.tmp / "state"), **extra)

    def run_script(self, script, spec, *args, code=0, **env):
        proc = subprocess.run([sys.executable, str(ROOT / "judge" / script), "--profile", "p",
                               "--spec", str(self.specs[spec]), "--capsulectl", self.ctl, *args],
                              capture_output=True, text=True, env=self.env(**env), stdin=subprocess.DEVNULL)
        self.assertEqual(proc.returncode, code, proc.stdout + proc.stderr)
        return json.loads(proc.stdout)

    def daily(self, spec, day, model="judge/1"):
        return self.run_script("run_daily.py", spec, "--judge-cmd", f"{sys.executable} {self.tmp / 'judge.py'}",
                               "--judge-model-id", model, "--date", day, "--out", str(self.tmp / "daily"))

    def weekly(self, spec, *args, out="weekly", code=3, **env):
        return self.run_script("run_weekly.py", spec, "--date", OCT, "--out", str(self.tmp / out), *args,
                               code=code, **env)

    def resume(self, spec, ratings, out="weekly", code=0, at=RATED, **env):
        """Run the week given `ratings`, each with `at` as its rated_at unless it names one; `at=None` sends
        the entries as they are (a file written before ratings carried a time)."""
        path = self.tmp / f"ratings-{len(list(self.tmp.glob('ratings-*')))}.json"
        path.write_text(json.dumps([r if at is None else {"rated_at": at, **r} for r in ratings]))
        return self.weekly(spec, "--ratings", str(path), "--rater-ref", "rater:1", *STATED_FLAGS, out=out, code=code, **env)

    def as_judged_before_850(self):
        """Every clause report on the shelf as a run before #850 sealed it: no reference_digests."""
        state = self.shelf()
        for book in state["books"].values():
            for record in book:
                record.get("body", {}).pop("reference_digests", None)
        self.state.write_text(json.dumps(state))

    def folder(self, out="weekly"):
        return self.tmp / out / f"{WEEK.replace(':', '-')}-blind-packets"

    def directory(self, out="weekly"):
        """path relative to the packets directory -> bytes, every file in it."""
        root = self.folder(out)
        return {str(f.relative_to(root)): f.read_bytes() for f in sorted(root.rglob("*")) if f.is_file()}

    def judge(self, table):
        self.verdicts.write_text(json.dumps(table))

    # -- reading what was sealed ------------------------------------------------------------------------------

    def shelf(self):
        return json.loads(self.state.read_text())

    def own(self, record_kind):
        key = "record_version" if record_kind.startswith(("human-rating", "calibration-summary")) else "record_type"
        return [r for r in self.shelf()["profile_book"] if r.get("body", {}).get(key) == record_kind]

    def reports(self):
        """report id -> body, every clause report on the shelf."""
        return {r["capsule_id"]: r["body"] for book in self.shelf()["books"].values() for r in book
                if r.get("body", {}).get("record_type") == "clause-report/v1"}

    def packets(self, run):
        folder = pathlib.Path(run["status"].split(" in ", 1)[1])
        return {p.stem: json.loads(p.read_text()) for p in folder.glob("*.json")}

    def report_of(self, run, key):
        """The report a packet stands for: the one selected report whose packet id is `key` (the test may
        know what the reviewer may not)."""
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        from run_weekly import packet_id
        manifest = next(r for r in self.own("sample-manifest/v1") if r["capsule_id"] == run["sample_manifest"])
        (rid,) = [rid for rid in manifest["body"]["selected"] if packet_id(run["sample_manifest"], rid) == key]
        return rid


class Weekly(WeeklyRun):
    # -- the tests --------------------------------------------------------------------------------------------

    def test_a_week_across_two_months_holds_both_months_reports_and_closes(self):
        self.judge({"2|policy-followed|judge/1": "not_met", "2|second-clause|judge/1": "not_met"})
        self.daily("a", OCT)
        self.daily("a", NOV)
        paused = self.weekly("a")
        self.assertEqual((paused["week"], paused["frame"], paused["drawn"]), (WEEK, 4, 4))
        done = self.resume("a", [{"packet_id": k, "rating": "met"} for k in self.packets(paused)])
        self.assertEqual((done["rated"], done["shortfall"]), (4, 0))
        self.assertFalse(done["close"]["already_closed"])

    def test_two_reports_of_one_case_are_two_packets_two_ratings_and_two_pairs(self):
        # Ticket 1's two clauses get opposite verdicts; both are drawn (3 per stratum).
        self.judge({"1|policy-followed|judge/1": "met", "1|second-clause|judge/1": "not_met"})
        self.daily("a", OCT)
        paused = self.weekly("a")
        packets = self.packets(paused)
        self.assertEqual(len(packets), 2)
        self.assertEqual({p["case_id"] for p in packets.values()}, {"tau2:airline:task-1:trial-0"})
        self.assertEqual({p["clause"] for p in packets.values()}, {"policy-followed", "second-clause"})
        for key, packet in packets.items():
            self.assertEqual(packet["packet_id"], key)
            self.assertNotIn(self.report_of(paused, key)[:16], key, "the key names no report")
        # The reviewer says met to both: agrees on policy-followed, disagrees on second-clause.
        done = self.resume("a", [{"packet_id": k, "rating": "met"} for k in packets])
        ratings = self.own("human-rating/v1")
        self.assertEqual(len(ratings), 2)
        self.assertEqual(len({r["body"]["record_id"] for r in ratings}), 2, "two distinct rating record ids")
        self.assertEqual(sorted(r["body"]["case"]["digest"] for r in ratings),
                         sorted(self.report_of(paused, k) for k in packets))
        (summary,) = self.own("calibration-summary/v1")
        self.assertEqual({c["clause_ref"]: c["agreement"] for c in summary["body"]["clauses"]},
                         {"policy-followed": {"k": 1, "n": 1}, "second-clause": {"k": 0, "n": 1}})
        self.assertEqual(done["agreement"][0]["k"], 1)
        self.assertEqual(done["agreement"][0]["n"], 2)

    def test_one_of_a_cases_two_reports_rated_pairs_only_with_that_report(self):
        self.judge({"1|policy-followed|judge/1": "met", "1|second-clause|judge/1": "not_met"})
        self.daily("a", OCT)
        paused = self.weekly("a")
        (second,) = [k for k, p in self.packets(paused).items() if p["clause"] == "second-clause"]
        done = self.resume("a", [{"packet_id": second, "rating": "not_met"}])
        self.assertEqual((done["rated"], done["shortfall"]), (1, 1))
        (rating,) = self.own("human-rating/v1")
        self.assertEqual(rating["body"]["case"]["digest"], self.report_of(paused, second))
        (summary,) = self.own("calibration-summary/v1")
        self.assertEqual({c["clause_ref"]: c["agreement"] for c in summary["body"]["clauses"]},
                         {"policy-followed": {"k": 0, "n": 0}, "second-clause": {"k": 1, "n": 1}})

    def test_excluded_pairs_are_counted_in_the_log_and_in_neither_k_nor_n(self):
        # The verb, not this repository, decides which pairs count: a not_evaluable rating is sent to it and
        # comes back as a count (the old pre-filter dropped it silently).
        self.judge({"1|policy-followed|judge/1": "met", "1|second-clause|judge/1": "not_met"})
        self.daily("a", OCT)
        paused = self.weekly("a")
        packets = self.packets(paused)
        (second,) = [k for k, p in packets.items() if p["clause"] == "second-clause"]
        done = self.resume("a", [{"packet_id": k, "rating": "not_evaluable" if k == second else "met"} for k in packets])
        (summary,) = self.own("calibration-summary/v1")
        self.assertEqual({c["clause_ref"]: c["agreement"] for c in summary["body"]["clauses"]},
                         {"policy-followed": {"k": 1, "n": 1}, "second-clause": {"k": 0, "n": 0}})
        (agreement,) = done["agreement"]
        self.assertEqual((agreement["k"], agreement["n"], agreement["not_evaluable_count"],
                          agreement["out_of_scope_count"], agreement["unrecognized_label_count"]), (1, 1, 1, 0, 0))

    def test_a_capsulectl_without_scored_count_seals_nothing_new(self):
        self.judge({"1|policy-followed|judge/1": "met", "1|second-clause|judge/1": "not_met"})
        self.daily("a", OCT)
        paused = self.weekly("a")
        before = {kind: self.own(kind) for kind in ("human-rating/v1", "calibration-summary/v1")}
        self.assertEqual(before, {"human-rating/v1": [], "calibration-summary/v1": []})
        closes = self.shelf()["closes"]
        refused = self.resume("a", [{"packet_id": k, "rating": "met"} for k in self.packets(paused)], code=2,
                              FAKE_FAIL="calibration-before-702")
        self.assertIn("scored_count", refused["evidence_unavailable"])
        self.assertIn("policy-followed", refused["evidence_unavailable"])
        self.assertEqual({kind: self.own(kind) for kind in before}, before, "no rating or summary was sealed")
        self.assertEqual(self.shelf()["closes"], closes, "no weekly Close was sealed")

    def test_an_impossible_answer_from_a_later_group_seals_nothing_new(self):
        # The first group's answer is fine and the second's is not (it scores a pair that was never sent):
        # no rating, summary or weekly Close is sealed.
        self.judge({"1|policy-followed|judge/1": "met", "1|second-clause|judge/1": "not_met"})
        self.daily("a", OCT)
        paused = self.weekly("a")
        closes = self.shelf()["closes"]
        refused = self.resume("a", [{"packet_id": k, "rating": "met"} for k in self.packets(paused)], code=2,
                              FAKE_FAIL="calibration-second-group-miscounts")
        self.assertIn("second-clause", refused["evidence_unavailable"])
        self.assertEqual((self.own("human-rating/v1"), self.own("calibration-summary/v1")), ([], []))
        self.assertEqual(self.shelf()["closes"], closes)

    def test_the_resume_reads_the_sealed_sample_when_the_week_grew(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        packets = self.packets(paused)
        selected = next(r["body"]["selected"] for r in self.own("sample-manifest/v1"))
        # After the pause: five more tickets of the week judged (a late backfill), enough that a fresh draw of
        # 3 per stratum would change, and an equal copy of a drawn report under a smaller capsule id, which the
        # frame's de-duplication would now keep instead of the drawn one.
        state = self.shelf()
        for task in range(3, 8):
            case, records = ticket(task, OCT, OCT)
            state["books"][case] = records
        drawn = selected[0]
        book = next(b for b in state["books"].values() if any(r["capsule_id"] == drawn for r in b))
        twin = dict(next(r for r in book if r["capsule_id"] == drawn), capsule_id="0" * 64)
        book.append(twin)
        self.state.write_text(json.dumps(state))
        self.daily("a", OCT)
        again = self.weekly("a")
        self.assertEqual(again["frame"], 2, "the sealed sample's frame, not today's")
        self.assertTrue(again["sample_manifest_reused"])
        self.assertEqual((again["sample_manifest"], self.packets(again)), (paused["sample_manifest"], packets))
        done = self.resume("a", [{"packet_id": k, "rating": "met"} for k in packets])
        self.assertEqual(done["sample_manifest"], paused["sample_manifest"])
        self.assertEqual(len(self.own("sample-manifest/v1")), 1, "no second manifest is sealed")
        self.assertEqual(sorted(r["body"]["case"]["digest"] for r in self.own("human-rating/v1")), sorted(selected))

    def test_one_pack_two_judge_pins_are_summarized_per_pin(self):
        self.judge({"1|policy-followed|judge/2": "not_met"})
        self.daily("a", OCT, model="judge/1")
        self.daily("a", OCT, model="judge/2")
        paused = self.weekly("a")
        packets = self.packets(paused)
        self.assertEqual(len(packets), 4, "two clauses under two pins")
        done = self.resume("a", [{"packet_id": k, "rating": "met"} for k in packets])
        reports = self.reports()
        pins = {}
        for k in packets:
            body = reports[self.report_of(paused, k)]
            k_n = pins.setdefault(body["judge_pin_digest"], {}).setdefault(body["clause_id"], [0, 0])
            k_n[0] += body["verdict"] == "met"
            k_n[1] += 1
        self.assertEqual(len(pins), 2)
        summaries = self.own("calibration-summary/v1")
        self.assertEqual(len(summaries), 2)
        for s in summaries:
            self.assertEqual({c["clause_ref"]: [c["agreement"]["k"], c["agreement"]["n"]] for c in s["body"]["clauses"]},
                             pins[s["body"]["judge_pin"]["digest"]])
        self.assertEqual(sorted((a["k"], a["n"]) for a in done["agreement"]), [(1, 2), (2, 2)])

    def test_two_packs_in_one_week_sample_apart(self):
        self.daily("a", OCT)
        self.daily("b", OCT)
        a = self.weekly("a", out="weekly-a")
        b = self.weekly("b", out="weekly-b")
        reports = self.reports()
        manifests = {r["capsule_id"]: r["body"] for r in self.own("sample-manifest/v1")}
        for run, contract in ((a, "pack-a/v1"), (b, "pack-b/v1")):
            self.assertEqual(run["frame"], 2)
            self.assertEqual({reports[rid]["contract"] for rid in manifests[run["sample_manifest"]]["selected"]},
                             {contract})
        # A's ratings given to B's run: every key is outside B's sample.
        refused = self.resume("b", [{"packet_id": k, "rating": "met"} for k in self.packets(a)], out="weekly-b", code=2)
        self.assertIn("outside this sample", refused["evidence_unavailable"])
        self.assertEqual(self.own("human-rating/v1"), [])
        # B run with A's --out: A's packets are in the folder, and B's are not written beside them.
        before = self.packets(a)
        refused = self.weekly("b", out="weekly-a", code=2)
        self.assertIn("holds packets of another sample", refused["evidence_unavailable"])
        self.assertEqual(self.packets(a), before)

    def test_a_pack_recompiled_under_its_contract_draws_its_own_sample(self):
        self.daily("a", OCT)
        self.daily("a2", OCT)
        a = self.weekly("a", out="weekly-a")
        a2 = self.weekly("a2", out="weekly-a2")
        self.assertNotEqual(a["sample_manifest"], a2["sample_manifest"])
        digests = {self.reports()[self.report_of(a2, k)]["pack_source_digest"] for k in self.packets(a2)}
        self.assertEqual(digests, {"c" * 64})
        # Each revision's sample is rated and summarized on its own: A's summary does not close A2's.
        self.resume("a", [{"packet_id": k, "rating": "met"} for k in self.packets(a)], out="weekly-a")
        done = self.resume("a2", [{"packet_id": k, "rating": "met"} for k in self.packets(a2)], out="weekly-a2")
        self.assertEqual(done["rated"], len(self.packets(a2)))
        self.assertEqual(len(self.own("calibration-summary/v1")), 2)

    def test_a_report_not_drawn_that_cannot_be_read_does_not_stop_the_resume(self):
        self.daily("a", OCT)
        self.daily("a", NOV)
        paused = self.weekly("a")
        self.assertEqual((paused["frame"], paused["drawn"]), (4, 3))
        selected = set(next(r["body"]["selected"] for r in self.own("sample-manifest/v1")))
        (left_out,) = set(self.reports()) - selected
        done = self.resume("a", [{"packet_id": k, "rating": "met"} for k in self.packets(paused)],
                           FAKE_FAIL=f"get:{left_out}")
        self.assertEqual((done["rated"], done["frame"]), (3, 4))

    def test_a_capsule_under_the_manifest_id_with_no_manifest_in_it_is_refused(self):
        # Under the id with the pack's digest, or the one before #841 without it.
        self.daily("a", OCT)
        clean = self.shelf()
        for action_id in (f"urn:evidencebook-skills:sample-manifest:pack-a/v1:{WEEK}:{'a' * 64}",
                          f"urn:evidencebook-skills:sample-manifest:pack-a/v1:{WEEK}"):
            with self.subTest(action_id=action_id):
                state = json.loads(json.dumps(clean))
                state["profile_book"].append({"capsule_id": "7" * 64, "kind": "capsule", "committed_at": NOW,
                                              "action_id": action_id})
                self.state.write_text(json.dumps(state))
                refused = self.weekly("a", code=2)
                self.assertIn("is not its sample manifest", refused["evidence_unavailable"])
                self.assertEqual(self.own("sample-manifest/v1"), [])

    def test_a_week_with_no_case_seals_an_empty_sample_and_closes(self):
        state = self.shelf()  # every case book starts in another week
        for book in state["books"].values():
            for r in book:
                if r["kind"] == "import":
                    r["source_earliest"] = "2026-11-10T10:00:00Z"
        self.state.write_text(json.dumps(state))
        paused = self.weekly("a")
        self.assertEqual((paused["frame"], paused["drawn"]), (0, 0))
        done = self.resume("a", [])
        self.assertEqual(done["rated"], 0)
        self.assertTrue(done["close"]["record_id"])

    def test_a_selected_report_whose_case_moved_to_another_week_is_refused(self):
        # A backfill gave a sampled case an earlier first source row: its report is no longer the week's.
        self.daily("a", OCT)
        paused = self.weekly("a")
        keys = sorted(self.packets(paused))
        case = self.reports()[self.report_of(paused, keys[0])]["case_id"]
        state = self.shelf()
        book = next(b for b in state["books"].values()
                    if any(r.get("body", {}).get("case_id") == case for r in b))
        imported = next(r for r in book if r["kind"] == "import")
        book.append(dict(imported, capsule_id="8" * 64, source_earliest="2026-10-20T10:00:00Z"))  # a new import pass
        self.state.write_text(json.dumps(state))
        refused = self.resume("a", [{"packet_id": k, "rating": "met"} for k in keys], code=2)
        self.assertIn("no longer of", refused["evidence_unavailable"])
        self.assertEqual(self.own("human-rating/v1"), [])

    def test_ratings_with_no_sealed_sample_are_refused(self):
        self.daily("a", OCT)
        refused = self.resume("a", [], code=2)
        self.assertIn("no sample manifest", refused["evidence_unavailable"])
        self.assertEqual(self.own("sample-manifest/v1"), [])

    def test_two_sealed_samples_or_one_of_no_known_pack_are_refused_never_redrawn(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        state = self.shelf()
        (manifest,) = [r for r in state["profile_book"] if r.get("body", {}).get("record_type") == "sample-manifest/v1"]
        for capsule_id, action_id in (("1" * 64, manifest["action_id"]),
                                      ("2" * 64, f"urn:evidencebook-skills:sample-manifest:pack-a/v1:{WEEK}")):
            with self.subTest(action_id=action_id):
                state = self.shelf()
                state["profile_book"].append(dict(manifest, capsule_id=capsule_id, action_id=action_id,
                                                  body=dict(manifest["body"], selected=[])))
                self.state.write_text(json.dumps(state))
                seals = len(self.shelf()["profile_book"])
                refused = self.weekly("a", code=2)
                self.assertRegex(refused["evidence_unavailable"], "more than one sample manifest|cannot tell which pack")
                self.assertEqual(len(self.shelf()["profile_book"]), seals)
                state["profile_book"].pop()
                self.state.write_text(json.dumps(state))
        self.assertEqual(self.weekly("a")["sample_manifest"], paused["sample_manifest"])

    def seal_rating(self, rid, label, capsule_id, week=WEEK, record_id=None, rated_at="2026-11-01T23:59:59Z"):
        """A human-rating/v1 in the profile's own book, as an earlier run (or one before #841) sealed it."""
        state = self.shelf()
        body = {"record_version": "human-rating/v1",
                "record_id": record_id or f"urn:evidencebook-skills:human-rating:x:{week}:{rid}",
                "epistemic_type": "human_report", "rated_at": rated_at, "blind": True,
                "rater_ref": "rater:1", "label": label,
                "case": {"type": "clause-report/v1", "digest_alg": "SHA-256", "digest": rid, "citation_purpose": "rated_case"}}
        state["profile_book"].append({"capsule_id": capsule_id, "action_id": body["record_id"], "kind": "capsule",
                                      "committed_at": NOW, "body": body})
        self.state.write_text(json.dumps(state))

    def test_a_rating_sealed_before_an_interruption_counts_and_is_not_sealed_again(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        keys = sorted(self.packets(paused))
        self.seal_rating(self.report_of(paused, keys[0]), "met", "4" * 64)
        # The file now names only the other packet: the sealed rating still counts, once.
        done = self.resume("a", [{"packet_id": keys[1], "rating": "met"}])
        self.assertEqual((done["rated"], done["shortfall"]), (2, 0))
        self.assertEqual(len(self.own("human-rating/v1")), 2)
        # The whole file again seals nothing new: one with no rated_at (a file from before ratings carried a
        # time), and one whose sealed ratings carry their sealed times, the week's end of an earlier run included.
        sealed = len(self.shelf()["profile_book"])
        self.resume("a", [{"packet_id": k, "rating": "met"} for k in keys], at=None)
        self.resume("a", [{"packet_id": keys[0], "rating": "met", "rated_at": "2026-11-01T23:59:59Z"},
                          {"packet_id": keys[1], "rating": "met", "rated_at": RATED}])
        # The same instants in another offset are the same times.
        self.resume("a", [{"packet_id": keys[0], "rating": "met", "rated_at": "2026-11-01T17:59:59-06:00"},
                          {"packet_id": keys[1], "rating": "met", "rated_at": "2026-11-03T03:00:00-06:00"}])
        self.assertEqual(len(self.shelf()["profile_book"]), sealed)

    def test_a_sealed_rating_is_not_replaced_and_a_summarized_week_takes_no_new_one(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        keys = sorted(self.packets(paused))
        self.resume("a", [{"packet_id": keys[0], "rating": "met"}])
        sealed = len(self.shelf()["profile_book"])
        for ratings, said in (([{"packet_id": keys[0], "rating": "not_met"}], "a sealed rating is not replaced"),
                              ([{"packet_id": k, "rating": "met"} for k in keys], "already summarized")):
            with self.subTest(said=said):
                refused = self.resume("a", ratings, code=2)
                self.assertIn(said, refused["evidence_unavailable"])
                self.assertEqual(len(self.shelf()["profile_book"]), sealed)

    def test_two_different_sealed_ratings_of_a_report_are_refused_and_another_weeks_is_ignored(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        keys = sorted(self.packets(paused))
        rid = self.report_of(paused, keys[0])
        self.seal_rating(rid, "met", "5" * 64, week="week:2026-W40")  # another week's: not this week's rating
        done = self.resume("a", [{"packet_id": keys[0], "rating": "not_met"}])
        self.assertEqual(done["rated"], 1)
        state = self.shelf()
        state["profile_book"] = [r for r in state["profile_book"] if r.get("body", {}).get("record_version")
                                 not in ("calibration-summary/v1",)]
        self.state.write_text(json.dumps(state))
        self.seal_rating(rid, "met", "6" * 64, record_id=f"urn:evidencebook-skills:human-rating:x:{WEEK}")
        refused = self.resume("a", [], code=2)
        self.assertIn("two different sealed ratings", refused["evidence_unavailable"])

    # -- who graded (#36) ----------------------------------------------------------------------------------------

    def bare(self, spec, ratings, *args, code=0):
        """Run the week given `ratings` with `args` only: no statement flags unless `args` has them."""
        path = self.tmp / f"ratings-{len(list(self.tmp.glob('ratings-*')))}.json"
        path.write_text(json.dumps([{"rated_at": RATED, **r} for r in ratings]))
        return self.weekly(spec, "--ratings", str(path), *args, code=code)

    def two_packets(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        return paused, sorted(self.packets(paused))

    def test_each_new_rating_seals_its_own_raters_statement(self):
        _, (first, second) = self.two_packets()
        other = {"role": "counsel", "qualification": "EU AI Act counsel", "stated_by": "designator"}
        done = self.bare("a", [{"packet_id": first, "rating": "met"},
                               {"packet_id": second, "rating": "met", "rater_ref": "rater:2", "rater": other}],
                         "--rater-ref", "rater:1", *STATED_FLAGS)
        sealed = {r["body"]["rater_ref"]: r["body"]["rater"] for r in self.own("human-rating/v1")}
        self.assertEqual(sealed, {"rater:1": STATEMENT, "rater:2": other})
        self.assertEqual(done["raters"], [{"rater_ref": "rater:1", "rater": STATEMENT, "ratings": 1},
                                          {"rater_ref": "rater:2", "rater": other, "ratings": 1}])

    def test_each_rating_keeps_its_own_statement_even_of_one_rater(self):
        # AAC binds the statement to the rating: one rater's own and their designator's are both valid.
        _, (first, second) = self.two_packets()
        designated = {**STATEMENT, "qualification": "ISO/IEC 42001 lead auditor", "stated_by": "designator"}
        self.bare("a", [{"packet_id": first, "rating": "met", "rater": STATEMENT},
                        {"packet_id": second, "rating": "met", "rater": designated}], "--rater-ref", "rater:1")
        self.assertEqual(sorted(r["body"]["rater"]["stated_by"] for r in self.own("human-rating/v1")),
                         ["designator", "rater"])

    def test_a_new_rating_without_a_usable_statement_seals_nothing(self):
        _, (first, second) = self.two_packets()
        before = len(self.shelf()["profile_book"])
        one = {"packet_id": first, "rating": "met"}
        for name, ratings, said in (
                ("none", [one], "states no role and qualification"),
                ("another rater's flags", [{**one, "rater_ref": "rater:2"}], "states no role and qualification"),
                ("no role", [{**one, "rater": {"qualification": "q", "stated_by": "rater"}}], "exactly role"),
                ("empty qualification", [{**one, "rater": {**STATEMENT, "qualification": ""}}], "non-empty"),
                ("an id", [{**one, "rater": {**STATEMENT, "id": "x"}}], "exactly role"),
                ("an email", [{**one, "rater": {**STATEMENT, "qualification": "lead, a@example.org"}}], "email"),
                ("who stated it", [{**one, "rater": {**STATEMENT, "stated_by": "tool"}}], "stated_by")):
            with self.subTest(name):
                flags = STATED_FLAGS if name == "another rater's flags" else ()
                refused = self.bare("a", ratings, "--rater-ref", "rater:1", *flags, code=2)
                self.assertIn(said, refused["evidence_unavailable"])
                self.assertEqual(len(self.shelf()["profile_book"]), before)

    def test_a_rating_sealed_with_no_statement_stands_beside_a_new_one(self):
        paused, (first, second) = self.two_packets()
        self.seal_rating(self.report_of(paused, first), "met", "4" * 64)
        both = [{"packet_id": first, "rating": "met", "rated_at": "2026-11-01T23:59:59Z"},
                {"packet_id": second, "rating": "met"}]
        done = self.bare("a", both, "--rater-ref", "rater:1", *STATED_FLAGS)
        self.assertEqual(len(self.own("human-rating/v1")), 2)
        self.assertEqual(done["raters"], [{"rater_ref": "rater:1", "rater": None, "ratings": 1},
                                          {"rater_ref": "rater:1", "rater": STATEMENT, "ratings": 1}])
        sealed = len(self.shelf()["profile_book"])
        self.bare("a", both, "--rater-ref", "rater:1")  # nothing new: no statement is needed
        refused = self.bare("a", [{**both[1], "rater": {**STATEMENT, "role": "x"}}], "--rater-ref", "rater:1", code=2)
        self.assertIn("a sealed rating is not replaced", refused["evidence_unavailable"])
        self.assertEqual(len(self.shelf()["profile_book"]), sealed)

    def test_a_week_that_has_not_ended_is_refused_before_anything_is_read(self):
        refused = self.run_script("run_weekly.py", "a", "--date", "2999-01-06", "--out", str(self.tmp / "w"), code=2)
        self.assertIn("has not ended", refused["evidence_unavailable"])
        self.assertFalse((self.tmp / "w").exists())

    def test_a_window_list_that_fails_otherwise_stops_the_run(self):
        self.daily("a", OCT)
        before = self.shelf()
        refused = self.weekly("a", code=2, FAKE_FAIL="window-list")
        self.assertIn("book window list exited", refused["evidence_unavailable"])
        self.assertEqual(self.shelf(), before)

    def test_a_rating_sealed_under_the_old_record_id_is_not_sealed_twice(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        (key, *_) = sorted(self.packets(paused))
        rid = self.report_of(paused, key)
        # A rating as the run sealed it before #841: its record id names the case and week only.
        state = self.shelf()
        body = {"record_version": "human-rating/v1", "record_id": f"urn:evidencebook-skills:human-rating:x:{WEEK}",
                "epistemic_type": "human_report", "rated_at": "2026-11-01T23:59:59Z", "blind": True,
                "rater_ref": "rater:1", "label": "met",
                "case": {"type": "clause-report/v1", "digest_alg": "SHA-256", "digest": rid, "citation_purpose": "rated_case"}}
        state["profile_book"].append({"capsule_id": "3" * 64, "action_id": body["record_id"], "kind": "capsule",
                                      "committed_at": NOW, "body": body})
        self.state.write_text(json.dumps(state))
        self.resume("a", [{"packet_id": key, "rating": "met"}], at=None)
        self.assertEqual([r["capsule_id"] for r in self.own("human-rating/v1")], ["3" * 64])

    # -- when a rating was made (#863) --------------------------------------------------------------------------

    def ratings_sealed(self):
        """report id -> (the sealed body's rated_at, the capsule's Timestamp), every human-rating/v1."""
        return {r["body"]["case"]["digest"]: (r["body"]["rated_at"], r["timestamp"]) for r in self.own("human-rating/v1")}

    def test_two_ratings_of_one_week_are_sealed_at_the_times_they_were_rated(self):
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        from day_record import rfc3339
        self.daily("a", OCT)
        paused = self.weekly("a")
        first, second = sorted(self.packets(paused))
        self.resume("a", [{"packet_id": first, "rating": "met", "rated_at": "2026-11-03T09:00:00-06:00"},
                          {"packet_id": second, "rating": "not_met", "rated_at": "2026-11-04T23:30:00-06:00"}])
        sealed = self.ratings_sealed()
        self.assertEqual(sealed, {self.report_of(paused, first): ("2026-11-03T09:00:00-06:00",) * 2,
                                  self.report_of(paused, second): ("2026-11-04T23:30:00-06:00",) * 2})
        # Each lands on its own UTC day, neither on the sampled week's Sunday (2026-11-01).
        days = {rid: str(rfc3339(at, "rated_at").astimezone(datetime.timezone.utc).date())
                for rid, (at, _) in sealed.items()}
        self.assertEqual(days, {self.report_of(paused, first): "2026-11-03",
                                self.report_of(paused, second): "2026-11-05"})

    def test_a_new_rating_needs_a_rated_at_after_the_first_export_and_not_in_the_future(self):
        self.daily("a", OCT)
        (key, other) = sorted(self.packets(self.weekly("a")))
        sealed = len(self.shelf()["profile_book"])
        # The packets were written at NOW (2026-11-03T03:00:00Z); the week's Sunday ended before that.
        for rated_at, said in ((None, f"rating for packet {key!r} by 'rater:1' has no rated_at: give the time it was rated as an "
                                      f"RFC 3339 timestamp with a UTC offset"),
                               ("2026-11-02T12:00:00Z", "is before its packets were written"),
                               ("2026-11-02T21:59:59-05:00", "is before its packets were written"),
                               ("2999-01-01T00:00:00Z", "is in the future"),
                               ("2026-11-03 09:00:00", "must be an RFC 3339 timestamp with a UTC offset"),
                               ("2026-11-03T09:00:00", "must be an RFC 3339 timestamp with a UTC offset"),
                               # Go's time.Parse refuses these, so capsulectl would only fail when sealing.
                               ("2026-11-03T24:00:00Z", "must be an RFC 3339 timestamp with a UTC offset"),
                               ("2026-11-03T09:00:00+00:99", "must be an RFC 3339 timestamp with a UTC offset"),
                               ("2026-11-03T09:00:00.1234567Z", "is finer than a microsecond")):
            with self.subTest(rated_at=rated_at):
                # A good rating first: a refusal of the second still seals neither.
                entry = {"packet_id": key, "rating": "met"} | ({} if rated_at is None else {"rated_at": rated_at})
                refused = self.resume("a", [{"packet_id": other, "rating": "met", "rated_at": RATED}, entry],
                                      at=None, code=2)
                self.assertIn(said, refused["evidence_unavailable"])
                self.assertEqual(len(self.shelf()["profile_book"]), sealed)
        # The instant the packets were written is not before it.
        self.resume("a", [{"packet_id": key, "rating": "met", "rated_at": NOW}])
        self.assertEqual(list(self.ratings_sealed().values()), [(NOW, NOW)])

    def test_writing_the_packets_again_keeps_the_first_bound(self):
        self.daily("a", OCT)
        (key, *_) = sorted(self.packets(self.weekly("a")))
        # A later export of the same sample (its files changed, so a second blind-packets record).
        state = self.shelf()
        (first,) = [r for r in state["profile_book"] if r.get("body", {}).get("action") == "blind-packets"]
        state["profile_book"].append(dict(first, capsule_id="7" * 64, committed_at="2026-11-06T00:00:00Z",
                                          body=dict(first["body"], output_digest="sha256:" + "e" * 64)))
        self.state.write_text(json.dumps(state))
        self.assertEqual(len([r for r in self.own("skill-action/v1") if r["body"].get("action") == "blind-packets"]), 2)
        # A time between the two exports: refused if the later one set the bound.
        self.resume("a", [{"packet_id": key, "rating": "met", "rated_at": "2026-11-04T00:00:00Z"}])
        self.assertEqual(list(self.ratings_sealed().values()), [("2026-11-04T00:00:00Z",) * 2])

    def test_a_sealed_ratings_time_is_not_replaced(self):
        self.daily("a", OCT)
        keys = sorted(self.packets(self.weekly("a")))
        self.resume("a", [{"packet_id": keys[0], "rating": "met"}])
        sealed = len(self.shelf()["profile_book"])
        refused = self.resume("a", [{"packet_id": keys[0], "rating": "met", "rated_at": "2026-11-04T00:00:00Z"}], code=2)
        self.assertIn(f"packet {keys[0]!r} was rated 'met' by 'rater:1' at 2026-11-03T09:00:00+00:00 in an earlier run",
                      refused["evidence_unavailable"])
        self.assertIn("your file says 'met' by 'rater:1' at 2026-11-04T00:00:00Z; a sealed rating is not replaced",
                      refused["evidence_unavailable"])
        self.assertEqual(len(self.shelf()["profile_book"]), sealed)

    def test_sealed_ratings_that_differ_only_in_time_or_below_a_microsecond_are_refused(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        (key, *_) = sorted(self.packets(paused))
        rid = self.report_of(paused, key)
        for times, said in ((("2026-11-03T09:00:00Z", "2026-11-03T10:00:00Z"), "two different sealed ratings"),
                            (("2026-11-03T09:00:00.1234569Z",), "is finer than a microsecond")):
            with self.subTest(times=times):
                state = self.shelf()
                state["profile_book"] = [r for r in state["profile_book"]
                                         if r.get("body", {}).get("record_version") != "human-rating/v1"]
                self.state.write_text(json.dumps(state))
                self.seal_rating(rid, "met", "8" * 64, rated_at=times[0])
                if len(times) > 1:
                    self.seal_rating(rid, "met", "9" * 64, record_id=f"urn:evidencebook-skills:human-rating:x:{WEEK}",
                                     rated_at=times[1])
                refused = self.resume("a", [{"packet_id": key, "rating": "met", "rated_at": "2026-11-03T09:00:00.123456Z"}],
                                      code=2)
                self.assertIn(said, refused["evidence_unavailable"])

    def test_a_repeat_writes_a_missing_close_bundle(self):
        self.daily("a", OCT)
        paused = self.weekly("a")
        ratings = [{"packet_id": k, "rating": "met"} for k in self.packets(paused)]
        done = self.resume("a", ratings)
        pathlib.Path(done["close"]["bundle"]).unlink()  # a run stopped after the Close, before its bundle
        again = self.resume("a", ratings)
        self.assertTrue(again["close"]["already_closed"])
        self.assertEqual(json.loads(pathlib.Path(again["close"]["bundle"]).read_text())["root"], done["close"]["record_id"])

    def test_a_profile_split_by_window_is_refused_before_anything_is_written(self):
        self.daily("a", OCT)
        before = self.shelf()
        refused = self.weekly("a", code=2, FAKE_WINDOW="month")
        self.assertIn("split by month", refused["evidence_unavailable"])
        self.assertIn("book window init --profile NAME --period none", refused["evidence_unavailable"])
        self.assertEqual(self.shelf(), before)
        self.assertFalse((self.tmp / "weekly").exists(), "no folder is made either")


class BlindPacketMaterials(WeeklyRun):
    """#850: what a reviewer holding only the packets directory has, and when the run refuses to hand it out."""

    def test_a_reviewer_with_only_the_packets_directory_has_the_wording_and_rubric_of_every_packet(self):
        self.judge({"1|policy_compliance.confirmed_before_acting|judge/1": "not_met",
                    "2|task_resolution.done_in_full|judge/1": "not_evaluable"})
        self.daily("outcomes", OCT)
        self.daily("outcomes", NOV)
        paused = self.weekly("outcomes")
        packets = self.packets(paused)
        # the fare row is recomputed (actionstate#1803): no judge answered it, so it has no blind packet
        clauses = {c["id"]: c for c in OUTCOMES["clauses"] if c["id"] != "policy_compliance.within_fare_rules"}
        self.assertEqual(len(clauses), len(OUTCOMES["clauses"]) - 1)
        self.assertEqual({p["clause"] for p in packets.values()}, set(clauses), "every judged criterion has a packet")
        self.assertEqual(len(packets), 2 * len(clauses))
        files = self.directory()
        reports = self.reports()
        rubric = json.loads(files["materials/rubric.json"])
        for key, packet in packets.items():
            report = reports[self.report_of(paused, key)]
            # The wording is the report's own sealed clause_claim: for done_in_full that is the switched
            # wording the pack's switch turned on, not the clause's default claim.
            self.assertEqual(packet["clause_claim"], report["clause_claim"])
            for field in ("rubric", "policy", "booking_db"):
                self.assertIn(packet[field], files, f"{field} is a file in the directory, not a repository path")
            self.assertIn(packet["clause"], {a["id"] for a in rubric["axes"]})
        switched = clauses["task_resolution.done_in_full"]
        self.assertEqual({p["clause_claim"] for p in packets.values() if p["clause"] == switched["id"]},
                         {switched["claim_switch"]["claim_when_on"]})
        self.assertNotEqual(switched["claim_switch"]["claim_when_on"], switched["claim"])
        # By content, the very files the judge was given.
        self.assertEqual(files["materials/rubric.json"], (ROOT / OUTCOMES["judge"]["axes"]).read_bytes())
        self.assertEqual(files["materials/policy.md"], (ROOT / "examples" / "airline-data" / "policy.md").read_bytes())
        self.assertEqual(files["materials/booking_db.json"], (ROOT / "examples" / "airline-data" / "db.json").read_bytes())
        readme = files["materials/README.md"].decode()
        for said in ("no text before or after it", "no\nMarkdown code fence", "If you have no clock"):
            self.assertIn(said, readme)
        self.assertIn("clause_claim", readme)
        for rating in ("`met`", "`not_met`", "`not_evaluable`", "`out_of_scope`"):
            self.assertIn(rating, readme, "what each rating means")
        self.assertIn('[{"packet_id": ', readme, "how to send the ratings back")

    def test_no_judge_output_is_anywhere_in_the_directory(self):
        self.judge({"1|policy_compliance.confirmed_before_acting|judge/1": "not_met"})
        self.daily("outcomes", OCT)
        paused = self.weekly("outcomes")
        reports = self.reports()
        files = self.directory()
        text = b"\n".join(files.values())
        self.assertTrue(any("judge_pin_digest" in body for body in reports.values()))
        for rid, body in reports.items():  # a recomputed report names no judge pin
            for value in filter(None, (rid, body.get("judge_pin_digest"), body["rationale"], body["source_capsule_id"])):
                self.assertNotIn(value.encode(), text)
        self.assertNotIn(paused["sample_manifest"].encode(), text)
        for name, data in files.items():
            if name.endswith(".json") and not name.startswith("materials/"):
                packet = json.loads(data)
                for leaked in ("verdict", "rationale", "judge_pin", "judge_pin_digest", "stratum", "reference_digests",
                               "source_capsule_id", "contract_ref", "epistemic_type"):
                    self.assertNotIn(leaked, packet)

    def test_a_week_judged_before_850_is_refused_before_its_sample_is_sealed(self):
        self.daily("outcomes", OCT)
        self.as_judged_before_850()
        refused = self.weekly("outcomes", code=2)
        self.assertIn("judged before reports carried them", refused["evidence_unavailable"])
        self.assertEqual(self.own("sample-manifest/v1"), [], "no sample is sealed that could not be exported")
        self.assertEqual(self.directory(), {})

    def test_a_week_with_a_sealed_sample_whose_reports_cannot_be_shown_writes_nothing(self):
        self.daily("outcomes", OCT)
        paused = self.weekly("outcomes")
        shutil.rmtree(self.folder())
        self.as_judged_before_850()
        refused = self.weekly("outcomes", code=2)
        self.assertEqual(refused["sample_manifest"], paused["sample_manifest"])
        self.assertIn("judged before reports carried them", refused["evidence_unavailable"])
        self.assertEqual(self.directory(), {}, "no packet and no shared file is written")

    def test_packets_already_out_are_left_as_they_are_while_their_ratings_seal(self):
        self.daily("outcomes", OCT)
        paused = self.weekly("outcomes")
        handed_out = self.directory()
        self.as_judged_before_850()  # a week paused before #850 resumes with its packets already out
        done = self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in self.packets(paused)])
        self.assertEqual(done["rated"], len(handed_out) - 4, "every packet rated (4 shared files)")
        self.assertEqual(self.directory(), handed_out, "the run given the ratings rewrites nothing")
        self.assertEqual(len(self.own("human-rating/v1")), done["rated"])

    def test_a_pack_that_suppresses_part_of_a_case_has_no_blind_packets(self):
        self.specs["suppressing"].write_text(json.dumps(dict(PACK_A, disclosure={"suppress": ["agent_output"]})))
        self.daily("a", OCT)
        refused = self.weekly("suppressing", code=2)
        self.assertIn("withholds agent_output", refused["evidence_unavailable"])
        self.assertEqual(self.own("sample-manifest/v1"), [])
        self.assertEqual(self.directory(), {})

    def test_each_packet_names_the_ratings_its_criterion_takes(self):
        self.daily("outcomes", OCT)
        packets = self.packets(self.weekly("outcomes"))
        ratings = {p["clause"]: p["ratings"] for p in packets.values()}
        self.assertNotIn("out_of_scope", ratings["task_resolution.done_in_full"], "never_out_of_scope")
        self.assertIn("out_of_scope", ratings["policy_compliance.confirmed_before_acting"])

    def test_a_folder_holding_anything_else_is_refused_before_the_sample_is_sealed(self):
        self.daily("outcomes", OCT)
        for name, make in (("notes.txt", lambda f: f.write_text("verdict: not_met")),
                           ("materials", lambda f: f.write_text("not a folder"))):
            with self.subTest(name):
                self.folder().mkdir(parents=True, exist_ok=True)
                make(self.folder() / name)
                refused = self.weekly("outcomes", code=2)
                self.assertIn(name, refused["evidence_unavailable"])
                self.assertEqual(self.own("sample-manifest/v1"), [])
                (self.folder() / name).unlink()
        # Once sealed, a file left beside the packets stops a repeat before it writes anything.
        paused = self.weekly("outcomes")
        before = self.directory()
        (self.folder() / "notes.txt").write_text("verdict: not_met")
        refused = self.weekly("outcomes", code=2)
        self.assertEqual(refused["sample_manifest"], paused["sample_manifest"])
        self.assertIn("notes.txt", refused["evidence_unavailable"])
        (self.folder() / "notes.txt").unlink()
        self.assertEqual(self.directory(), before)

    def test_ratings_need_the_packets_written_but_not_the_folder(self):
        self.daily("outcomes", OCT)
        paused = self.weekly("outcomes")
        keys = list(self.packets(paused))
        state = self.shelf()
        exported = [r for r in state["profile_book"] if r.get("body", {}).get("action") == "blind-packets"]
        self.assertEqual(len(exported), 1)
        # A run stopped after the seal, before its packets: no blind-packets record, so no rating seals.
        state["profile_book"] = [r for r in state["profile_book"] if r not in exported]
        self.state.write_text(json.dumps(state))
        refused = self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in keys], code=2)
        self.assertIn("no blind packets were recorded", refused["evidence_unavailable"])
        self.assertEqual(self.own("human-rating/v1"), [])
        # With the record, ratings seal although the folder is gone: the reviewer holds the packets.
        state["profile_book"] += exported
        self.state.write_text(json.dumps(state))
        shutil.rmtree(self.folder())
        done = self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in keys])
        self.assertEqual(done["rated"], len(keys))
        self.assertFalse(self.folder().exists(), "the run given the ratings makes no folder")

    def test_an_empty_week_leaves_no_shared_file_of_an_earlier_export(self):
        self.folder().mkdir(parents=True)
        (self.folder() / "materials").mkdir()
        (self.folder() / "materials" / "rubric.json").write_text("verdict: not_met")
        state = self.shelf()
        state["books"] = {}
        self.state.write_text(json.dumps(state))
        paused = self.weekly("outcomes")
        self.assertEqual(paused["drawn"], 0)
        self.assertEqual(self.directory(), {})
        self.assertEqual([p.name for p in (self.tmp / "weekly" / WEEK.replace(":", "-") / "work").iterdir()
                          if p.name.startswith("blind-packets")], [], "no staging folder is left")

    def test_a_folder_that_is_a_dangling_link_is_refused_before_the_seal(self):
        self.daily("outcomes", OCT)
        self.folder().parent.mkdir(parents=True)
        self.folder().symlink_to(self.tmp / "nowhere")
        refused = self.weekly("outcomes", code=2)
        self.assertIn("is not a folder", refused["evidence_unavailable"])
        self.assertEqual(self.own("sample-manifest/v1"), [])

    def test_a_failed_blind_packets_record_does_not_let_ratings_seal(self):
        self.daily("outcomes", OCT)
        keys = list(self.packets(self.weekly("outcomes")))
        state = self.shelf()
        for record in state["profile_book"]:
            if record.get("body", {}).get("action") == "blind-packets":
                record["body"].update(outcome="failed", exit_code=1)
        self.state.write_text(json.dumps(state))
        refused = self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in keys], code=2)
        self.assertIn("no blind packets were recorded", refused["evidence_unavailable"])

    def test_a_run_stopped_after_the_seal_writes_the_same_sample_next_time(self):
        self.daily("outcomes", OCT)
        paused = self.weekly("outcomes")
        handed_out = self.directory()
        # Stopped after the seal, before the packets: no folder and no blind-packets record.
        shutil.rmtree(self.folder())
        state = self.shelf()
        state["profile_book"] = [r for r in state["profile_book"] if r.get("body", {}).get("action") != "blind-packets"]
        self.state.write_text(json.dumps(state))
        again = self.weekly("outcomes")
        self.assertEqual(again["sample_manifest"], paused["sample_manifest"])
        self.assertEqual(self.directory(), handed_out)
        done = self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in self.packets(again)])
        self.assertEqual(done["shortfall"], 0)

    def test_an_empty_week_of_a_suppressing_pack_is_refused_too(self):
        state = self.shelf()
        state["books"] = {}
        self.state.write_text(json.dumps(state))
        refused = self.weekly("suppressing", code=2)
        self.assertIn("withholds agent_output", refused["evidence_unavailable"])
        self.assertEqual(self.own("sample-manifest/v1"), [])

    def test_the_disclosure_record_commits_to_every_published_file(self):
        self.daily("outcomes", OCT)
        self.weekly("outcomes")
        (record,) = [r for r in self.shelf()["profile_book"]
                     if r.get("body", {}).get("record_type") == "skill-action/v1"
                     and r["body"].get("action") == "blind-packets"]
        sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
        from skill_record import json_digest
        published = {name: hashlib.sha256(data).hexdigest() for name, data in self.directory().items()}
        self.assertEqual(record["body"]["output_digest"], json_digest(dict(sorted(published.items()))))


if __name__ == "__main__":
    unittest.main()
