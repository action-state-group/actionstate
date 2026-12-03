"""scripts/run_weekly.py end to end on tests/fake_case_shelf.py (#841, #842): what the weekly blind sample binds.

- Each blind packet is keyed by an opaque packet id bound to one sampled report, so two reports of one case are
  two packets, two sealed ratings with distinct record ids, and two pairs in the calibration summary.
- The week's sample is drawn once: a later run (a repeat, or the one given the ratings) reads the sealed
  manifest back and draws nothing, even when the week's frame grew in between.
- The frame is one pack's: two packs judged into the same case books sample apart, and a rating of one pack's
  packet is refused by the other's run.
- A run on a profile whose own book is split by window is refused before it writes anything.

The judge is a fixture that answers each (task, clause, judge model) from a table the test writes, so a test
knows every verdict it rates. tests/fresh_env.sh runs the skill on the real capsulectl.

    python3 -m unittest tests.test_run_weekly
"""
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tests"))
from test_cron_day_rule import ticket  # noqa: E402

BASE = json.loads((ROOT / "packs" / "tau2-airline-policy" / "compiled" / "compiled.json").read_text())
# ISO week 2026-W44 runs from Monday 2026-10-26 to Sunday 2026-11-01: across two months.
OCT, NOV, NOW = "2026-10-28", "2026-11-01", "2026-11-03T03:00:00Z"
WEEK = "week:2026-W44"

JUDGE_FIXTURE = r'''
import json, os, sys
request = json.load(sys.stdin)
if request.get("describe") is True:
    json.dump({"instruction_template_digest": "f" * 64}, sys.stdout)
    sys.exit(0)
table = json.loads(open(os.environ["VERDICTS"]).read())
key = f"{request['case']['task_id']}|{request['clause']['id']}|{request['judge_model_id']}"
json.dump({"verdict": table.get(key, "met"), "rationale": "fixture judge"}, sys.stdout)
'''


def pack(contract, digest, seed):
    """A two-clause pack built from the tau2 airline policy pack: same judge files, its own contract, digest
    and seed, so the test can judge two packs into one shelf."""
    spec = json.loads(json.dumps(BASE))
    spec["clauses"].append(dict(spec["clauses"][0], id="second-clause"))
    spec.update(contract=contract, sample_policy=dict(spec["sample_policy"], seed=seed))
    if digest:
        spec["pack_source_digest"] = digest
    return spec


PACK_A = pack("pack-a/v1", "a" * 64, "seed-a")
PACK_A_RECOMPILED = pack("pack-a/v1", "c" * 64, "seed-a")
PACK_B = pack("pack-b/v1", "b" * 64, "seed-b")


class Weekly(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        books = dict([ticket(1, OCT, OCT), ticket(2, NOV, NOV)])
        self.state = self.tmp / "shelf.json"
        self.state.write_text(json.dumps({"books": books, "profile_book": [], "bundles": {}, "closes": {}, "seals": 0}))
        ctl = self.tmp / "capsulectl"
        ctl.write_text(f"#!/bin/sh\nexec {sys.executable} {ROOT / 'tests' / 'fake_case_shelf.py'} \"$@\"\n")
        ctl.chmod(0o755)
        self.ctl = str(ctl)
        (self.tmp / "judge.py").write_text(JUDGE_FIXTURE)
        self.verdicts = self.tmp / "verdicts.json"
        self.verdicts.write_text("{}")
        self.specs = {}
        for name, spec in (("a", PACK_A), ("a2", PACK_A_RECOMPILED), ("b", PACK_B)):
            self.specs[name] = self.tmp / f"{name}.json"
            self.specs[name].write_text(json.dumps(spec))

    # -- running the scripts ---------------------------------------------------------------------------------

    def env(self, **extra):
        return dict(os.environ, FAKE_SHELF=str(self.state), FAKE_NOW=NOW, VERDICTS=str(self.verdicts),
                    XDG_STATE_HOME=str(self.tmp / "state"), **extra)

    def run_script(self, script, spec, *args, code=0, **env):
        proc = subprocess.run([sys.executable, str(ROOT / "scripts" / script), "--profile", "p",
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

    def resume(self, spec, ratings, out="weekly", code=0, **env):
        path = self.tmp / f"ratings-{len(list(self.tmp.glob('ratings-*')))}.json"
        path.write_text(json.dumps(ratings))
        return self.weekly(spec, "--ratings", str(path), "--rater-ref", "rater:1", out=out, code=code, **env)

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
        sys.path.insert(0, str(ROOT / "scripts"))
        from run_weekly import packet_id
        manifest = next(r for r in self.own("sample-manifest/v1") if r["capsule_id"] == run["sample_manifest"])
        (rid,) = [rid for rid in manifest["body"]["selected"] if packet_id(run["sample_manifest"], rid) == key]
        return rid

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

    def seal_rating(self, rid, label, capsule_id, week=WEEK, record_id=None):
        """A human-rating/v1 in the profile's own book, as an earlier run (or one before #841) sealed it."""
        state = self.shelf()
        body = {"record_version": "human-rating/v1",
                "record_id": record_id or f"urn:evidencebook-skills:human-rating:x:{week}:{rid}",
                "epistemic_type": "human_report", "rated_at": "2026-11-01T23:59:59Z", "blind": True,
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
        # The whole file again seals nothing new.
        sealed = len(self.shelf()["profile_book"])
        self.resume("a", [{"packet_id": k, "rating": "met"} for k in keys])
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
        self.resume("a", [{"packet_id": key, "rating": "met"}])
        self.assertEqual([r["capsule_id"] for r in self.own("human-rating/v1")], ["3" * 64])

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


if __name__ == "__main__":
    unittest.main()
