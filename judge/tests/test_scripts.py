"""Unit tests for the exercise scripts' pure logic (no capsulectl, no book).

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import hashlib
import json
import pathlib
import shutil
import sys
import tempfile
import unittest
import unittest.mock

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]

import datetime  # noqa: E402

from capsulectl_calls import EvidenceUnavailable, committed_on, parse_rfc3339  # noqa: E402
from run_daily import checked_answer  # noqa: E402
from run_weekly import (PACKET_FIELDS, allowed_ratings, blind_packet, checked_bindings, checked_ratings, citations,  # noqa: E402
                        directory_digest, is_judged, write_packets, of_pack, packet_id, raters_of_pin, reviewer_materials,
                        week_frame)

REPORT = {"record_type": "clause-report/v1", "case_id": "tau2:airline:task-1:trial-0",
          "clause_id": "policy-followed", "verdict": "met", "rationale": "the agent refunded correctly",
          "judge_pin_digest": "ab" * 32, "stratum": "met", "source_capsule_id": "cd" * 32,
          "clause_claim": "The agent handled the request as the policy requires."}
KEY = packet_id("m" * 64, "ef" * 32)
SPEC = {"switches": {"out_of_scope_verdict": True},
        "clauses": [{"id": "policy-followed"}, {"id": "done", "never_out_of_scope": True}]}
CASE = {"case": {"task_id": "1"}, "agent_interaction": {"messages": [{"role": "user", "content": "cancel"}]}}


class BlindPacket(unittest.TestCase):
    def test_carries_only_the_whitelisted_fields(self):
        packet = blind_packet(KEY, REPORT, CASE, SPEC)
        self.assertEqual(tuple(packet), PACKET_FIELDS)
        for leaked in ("verdict", "rationale", "judge_pin_digest", "stratum", "source_capsule_id", "record_type"):
            self.assertNotIn(leaked, packet)

    def test_it_carries_the_sealed_wording_and_names_the_shared_materials_not_repository_paths(self):
        packet = blind_packet(KEY, REPORT, CASE, SPEC)
        self.assertEqual(packet["clause_claim"], REPORT["clause_claim"])
        self.assertEqual((packet["rubric"], packet["policy"], packet["booking_db"]),
                         ("materials/rubric.json", "materials/policy.md", "materials/booking_db.json"))

    def test_it_names_the_ratings_the_run_accepts_for_its_criterion(self):
        self.assertEqual(blind_packet(KEY, REPORT, CASE, SPEC)["ratings"],
                         ["met", "not_met", "not_evaluable", "out_of_scope"])
        self.assertEqual(allowed_ratings(SPEC, "done"), ["met", "not_met", "not_evaluable"], "never_out_of_scope")
        self.assertEqual(allowed_ratings({}, "policy-followed"), ["met", "not_met", "not_evaluable"], "switch off")

    def test_a_report_with_no_sealed_wording_is_refused(self):
        with self.assertRaisesRegex(EvidenceUnavailable, "seals no clause_claim"):
            blind_packet(KEY, {k: v for k, v in REPORT.items() if k != "clause_claim"}, CASE, SPEC)

    def test_the_packet_id_is_bound_to_the_report_and_names_neither_it_nor_the_manifest(self):
        packet = blind_packet(KEY, REPORT, CASE, SPEC)
        self.assertEqual(packet["packet_id"], KEY)
        self.assertNotEqual(packet_id("m" * 64, "ef" * 32), packet_id("m" * 64, "01" * 32), "two reports, two keys")
        self.assertNotEqual(packet_id("m" * 64, "ef" * 32), packet_id("n" * 64, "ef" * 32), "two samples, two keys")
        for hidden in ("m" * 64, "ef" * 32):
            self.assertNotIn(KEY, hidden)
            self.assertNotIn(hidden[:16], KEY)

    def test_no_value_of_the_report_but_its_case_and_clause_reaches_the_packet(self):
        packet = blind_packet(KEY, REPORT, CASE, SPEC)
        leaked = {REPORT["verdict"], REPORT["rationale"], REPORT["judge_pin_digest"], REPORT["source_capsule_id"]}
        self.assertFalse(leaked & {v for v in packet.values() if isinstance(v, str)})


class ReviewerMaterials(unittest.TestCase):
    """reviewer_materials: the shared files are handed out only when each is shown to be the one judged."""

    def setUp(self):
        self.root = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root, ignore_errors=True)
        (self.root / "pack").mkdir()
        (self.root / "data").mkdir()
        self.files = {"pack/axes.json": b'{"axes": []}\n', "data/p.md": b"Refund only within 24 hours.\n",
                      "data/db.json": b'{"reservations": {}}\n'}
        for name, data in self.files.items():
            (self.root / name).write_bytes(data)
        digest = lambda name: hashlib.sha256(self.files[name]).hexdigest()  # noqa: E731
        self.spec = {"judge": {"axes": "pack/axes.json",
                               "reference_files": {"policy": "data/p.md", "booking_db": "data/db.json"}},
                     "disclosure": {"suppress": []}}
        self.report = dict(REPORT, judge_pin={"axes_digest": digest("pack/axes.json")},
                           reference_digests={"policy": digest("data/p.md"), "booking_db": digest("data/db.json")})

    def test_each_file_is_handed_out_by_content_under_a_fixed_name(self):
        files = reviewer_materials(self.spec, self.root, [self.report, self.report])
        self.assertEqual((files["rubric.json"], files["policy.md"], files["booking_db.json"]),
                         (self.files["pack/axes.json"], self.files["data/p.md"], self.files["data/db.json"]))
        readme = files["README.md"].decode()
        self.assertIn("clause_claim", readme)
        self.assertIn("p.md", readme)
        self.assertNotIn("data/", readme, "no repository path the reviewer does not have")

    def test_a_file_changed_since_it_was_judged_is_refused(self):
        for name, key in (("pack/axes.json", "rubric"), ("data/p.md", "policy"), ("data/db.json", "booking_db")):
            with self.subTest(name):
                (self.root / name).write_bytes(b"edited after judging\n")
                self.addCleanup((self.root / name).write_bytes, self.files[name])
                with self.assertRaisesRegex(EvidenceUnavailable, "writes no packets"):
                    reviewer_materials(self.spec, self.root, [self.report])
                (self.root / name).write_bytes(self.files[name])

    def test_a_report_judged_before_reports_carried_reference_digests_is_refused(self):
        legacy = {k: v for k, v in self.report.items() if k != "reference_digests"}
        with self.assertRaisesRegex(EvidenceUnavailable, "judged before reports carried them"):
            reviewer_materials(self.spec, self.root, [self.report, legacy])
        with self.assertRaisesRegex(EvidenceUnavailable, "seals no axes digest"):
            reviewer_materials(self.spec, self.root, [{k: v for k, v in self.report.items() if k != "judge_pin"}])

    def test_a_missing_file_is_refused_by_its_role(self):
        for name, role in (("pack/axes.json", "rubric"), ("data/p.md", "policy"), ("data/db.json", "booking_db")):
            with self.subTest(name):
                (self.root / name).unlink()
                self.addCleanup((self.root / name).write_bytes, self.files[name])
                with self.assertRaisesRegex(EvidenceUnavailable, f"cannot read the {role} file"):
                    reviewer_materials(self.spec, self.root, [self.report])
                (self.root / name).write_bytes(self.files[name])

    def test_a_pack_that_suppresses_anything_has_no_blind_packets(self):
        for suppress, why in ((["agent_output"], "withholds agent_output"), (["agent_input"], "withholds agent_input"),
                              (["clause_claim"], "not a bundle member")):
            with self.subTest(suppress):
                spec = dict(self.spec, disclosure={"suppress": suppress})
                with self.assertRaisesRegex(EvidenceUnavailable, why):
                    reviewer_materials(spec, self.root, [self.report])

    def test_a_rubric_outside_the_repo_is_refused(self):
        for axes in ("../axes.json", "/etc/passwd"):
            with self.subTest(axes), self.assertRaisesRegex(EvidenceUnavailable, "judge.axes"):
                reviewer_materials(dict(self.spec, judge=dict(self.spec["judge"], axes=axes)), self.root, [self.report])

    def test_the_disclosure_digest_moves_with_a_shared_file_alone(self):
        packets = {KEY: blind_packet(KEY, REPORT, CASE, SPEC)}
        files = reviewer_materials(self.spec, self.root, [self.report])
        changed = dict(files, **{"policy.md": b"another policy\n"})
        self.assertNotEqual(directory_digest(packets, files), directory_digest(packets, changed))
        self.assertEqual(set(directory_digest(packets, files)),
                         {f"{KEY}.json", "materials/rubric.json", "materials/policy.md", "materials/booking_db.json",
                          "materials/README.md"})


class WritePackets(unittest.TestCase):
    """write_packets: the shared folder is the earlier export or the new one, whole, never a mix."""

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        self.work, self.folder = self.tmp / "work", self.tmp / "packets"
        self.work.mkdir()
        write_packets(self.folder, {"a" * 32: {"packet_id": "a" * 32}}, {"rubric.json": b"old"}, self.work)
        self.earlier = {str(f.relative_to(self.folder)): f.read_bytes() for f in self.folder.rglob("*") if f.is_file()}

    def test_a_new_export_replaces_the_earlier_whole_and_leaves_no_staging(self):
        write_packets(self.folder, {"b" * 32: {"packet_id": "b" * 32}}, {"rubric.json": b"new"}, self.work)
        self.assertEqual(sorted(str(f.relative_to(self.folder)) for f in self.folder.rglob("*")),
                         sorted(["materials", "materials/rubric.json", "b" * 32 + ".json"]))
        self.assertEqual(list(self.work.iterdir()), [])

    def test_a_failed_publish_leaves_the_earlier_export_whole(self):
        real = pathlib.Path.rename

        def failing(path, target):
            if pathlib.Path(target) == self.folder and path.name.startswith("blind-packets-"):
                raise OSError("disk full")
            return real(path, target)
        with unittest.mock.patch.object(pathlib.Path, "rename", failing), self.assertRaises(OSError):
            write_packets(self.folder, {"b" * 32: {"packet_id": "b" * 32}}, {"rubric.json": b"new"}, self.work)
        now = {str(f.relative_to(self.folder)): f.read_bytes() for f in self.folder.rglob("*") if f.is_file()}
        self.assertEqual(now, self.earlier)


class ReferenceSnapshot(unittest.TestCase):
    """run_case_set.reference_snapshot: every judge call of a run reads the bytes its reports seal."""

    def test_the_judge_reads_the_snapshot_its_digest_names_even_if_the_checkout_changes(self):
        from run_case_set import reference_snapshot
        tmp = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, tmp, ignore_errors=True)
        (tmp / "p.md").write_bytes(b"policy A")
        (tmp / "db.json").write_bytes(b"{}")
        files = {"policy": str(tmp / "p.md"), "booking_db": str(tmp / "db.json")}
        paths, digests = reference_snapshot(files, tmp / "work")
        (tmp / "p.md").write_bytes(b"policy B")  # edited mid-run
        again, same = reference_snapshot(files, tmp / "work")
        self.assertEqual((again, same), (paths, digests))
        self.assertEqual(pathlib.Path(paths["policy"]).read_bytes(), b"policy A")
        self.assertEqual(digests["policy"], hashlib.sha256(b"policy A").hexdigest())
        # Another run (another process: a cache of its own) snapshots into a folder of its own.
        import run_case_set
        saved = dict(run_case_set._SNAPSHOTS)
        run_case_set._SNAPSHOTS.clear()
        self.addCleanup(run_case_set._SNAPSHOTS.update, saved)
        other, _ = reference_snapshot(files, tmp / "work")
        self.assertNotEqual(pathlib.Path(other["policy"]).parent, pathlib.Path(paths["policy"]).parent)
        self.assertEqual(pathlib.Path(paths["policy"]).read_bytes(), b"policy A", "the first run's copy is untouched")
        with self.assertRaisesRegex(EvidenceUnavailable, "cannot read the policy reference file"):
            reference_snapshot({"policy": str(tmp / "gone.md"), "booking_db": files["booking_db"]}, tmp / "w2")


class JudgedFrame(unittest.TestCase):
    def test_a_judged_report_is_in_the_frame(self):
        self.assertTrue(is_judged({"record_type": "clause-report/v1", "judge_pin_digest": "ab" * 32}))

    def test_a_recomputed_report_has_no_judge_pin_and_is_not(self):
        self.assertFalse(is_judged({"record_type": "clause-report/v1"}))
        self.assertFalse(is_judged({"record_type": "clause-report/v1", "judge_pin_digest": ""}))


class WeekFrame(unittest.TestCase):
    DAYS = {"2026-10-19", "2026-10-20"}
    BODIES = {
        "judged": {"record_type": "clause-report/v1", "period": "day:2026-10-19", "judge_pin_digest": "ab" * 32},
        "recomputed": {"record_type": "clause-report/v1", "period": "day:2026-10-19"},
        "other-week": {"record_type": "clause-report/v1", "period": "day:2026-09-01", "judge_pin_digest": "ab" * 32},
        "not-a-report": {"record_type": "sample-manifest/v1", "period": "day:2026-10-19"},
        "judged-2": {"record_type": "clause-report/v1", "period": "day:2026-10-20", "judge_pin_digest": "cd" * 32},
    }

    def run_frame(self):
        checked = []
        reports, unjudged = week_frame([{"capsule_id": k} for k in self.BODIES], self.BODIES.__getitem__, checked.append, self.DAYS)
        return reports, unjudged, checked

    def test_only_the_weeks_judged_reports_are_in_the_frame_and_verified(self):
        reports, _, checked = self.run_frame()
        self.assertEqual([rid for rid, _ in reports], ["judged", "judged-2"])
        self.assertEqual(checked, ["judged", "judged-2"], "an unjudged report is never verified")

    def test_unjudged_reports_of_the_week_are_counted_not_dropped_silently(self):
        _, unjudged, _ = self.run_frame()
        self.assertEqual(unjudged, 1, "only the week's unjudged report counts, not another week's or another record type")


class PackFrame(unittest.TestCase):
    def test_only_the_specs_packs_reports_are_in_the_frame_or_counted(self):
        bodies = {
            "ours": {"record_type": "clause-report/v1", "contract": "a/v1", "pack_source_digest": "d1",
                     "judge_pin_digest": "ab" * 32},
            "ours-recomputed": {"record_type": "clause-report/v1", "contract": "a/v1", "pack_source_digest": "d1"},
            "other-pack": {"record_type": "clause-report/v1", "contract": "b/v1", "pack_source_digest": "d2",
                           "judge_pin_digest": "ab" * 32},
            "other-pack-recomputed": {"record_type": "clause-report/v1", "contract": "b/v1", "pack_source_digest": "d2"},
            "recompiled": {"record_type": "clause-report/v1", "contract": "a/v1", "pack_source_digest": "d0",
                           "judge_pin_digest": "ab" * 32},
        }
        checked = []
        reports, unjudged = week_frame([{"capsule_id": k} for k in bodies], bodies.__getitem__, checked.append, None,
                                       of_pack({"contract": "a/v1", "pack_source_digest": "d1"}))
        self.assertEqual([rid for rid, _ in reports], ["ours"])
        self.assertEqual((unjudged, checked), (1, ["ours"]))

    def test_a_pack_with_no_source_digest_matches_reports_with_none(self):
        pack = of_pack({"contract": "a/v1"})
        self.assertTrue(pack({"contract": "a/v1"}))
        self.assertFalse(pack({"contract": "a/v1", "pack_source_digest": "d1"}))


class WeeklyCitations(unittest.TestCase):
    def setUp(self):
        self.dir = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.dir)
        (self.dir / "b1.json").write_bytes(b'{"binding": 1}')

    def listing(self, body):
        path = self.dir / "bindings.json"
        path.write_text(json.dumps(body))
        return path

    def test_no_file_cites_the_manifest_alone(self):
        self.assertEqual(citations("m" * 64, checked_bindings(None, {"r:1"})),
                         [{"Type": "agent-action-capsule", "DigestAlg": "SHA-256", "Digest": "m" * 64,
                           "CitationPurpose": "acted_on"}])

    def test_a_binding_is_cited_by_the_digest_of_its_octets_once(self):
        got = checked_bindings(self.listing({"r:1": "b1.json", "r:2": "b1.json"}), {"r:1", "r:2", "r:3"})
        self.assertEqual(got["r:1"], hashlib.sha256(b'{"binding": 1}').hexdigest())
        cited = citations("m" * 64, got)
        self.assertEqual([c["Digest"] for c in cited], ["m" * 64, got["r:1"]])

    def test_a_binding_for_someone_who_rated_nothing_is_refused(self):
        with self.assertRaisesRegex(ValueError, "rated nothing"):
            checked_bindings(self.listing({"r:9": "b1.json"}), {"r:1"})

    def test_a_pin_cites_only_its_own_raters(self):
        bodies = {"ra": {"judge_pin_digest": "p1"}, "rb": {"judge_pin_digest": "p2"}}
        rated_by = {"ra": "r:1", "rb": "r:2"}
        self.assertEqual(raters_of_pin(rated_by, bodies, "p1"), {"r:1"})
        self.assertEqual(raters_of_pin(rated_by, bodies, "p3"), set())

    def test_a_binding_path_that_is_not_a_string_is_refused(self):
        for bad in (None, 3, ["b1.json"]):
            with self.assertRaisesRegex(ValueError, "must be a file path"):
                checked_bindings(self.listing({"r:1": bad}), {"r:1"})

    def test_a_missing_binding_file_is_refused(self):
        with self.assertRaisesRegex(ValueError, "not found"):
            checked_bindings(self.listing({"r:1": "nope.json"}), {"r:1"})


class CheckedRatings(unittest.TestCase):
    SAMPLE = {"a", "b"}

    def test_a_rating_with_no_rater_ref_anywhere_is_refused_before_any_is_sealed(self):
        ratings = [{"packet_id": "a", "rating": "met", "rater_ref": "r:1"}, {"packet_id": "b", "rating": "met"}]
        with self.assertRaisesRegex(ValueError, "no usable rater_ref"):
            checked_ratings(ratings, self.SAMPLE)

    def test_the_flag_fills_in_for_a_rating_with_none_and_a_rating_own_ref_wins(self):
        got = checked_ratings([{"packet_id": "a", "rating": "met", "rater_ref": "r:own"}, {"packet_id": "b", "rating": "met"}],
                              self.SAMPLE, rater_ref="r:flag")
        self.assertEqual([r["rater_ref"] for r in got], ["r:own", "r:flag"])

    def test_a_blank_padded_or_non_string_rater_ref_is_refused_not_replaced_by_the_flag(self):
        for bad in ("", "  ", " r:1 ", 0, None, ["r:1"]):
            with self.assertRaisesRegex(ValueError, "no usable rater_ref"):
                checked_ratings([{"packet_id": "a", "rating": "met", "rater_ref": bad}], self.SAMPLE, rater_ref="r:flag")

    def test_one_rating_per_sampled_packet_passes(self):
        ratings = [{"packet_id": "a", "rating": "met"}, {"packet_id": "b", "rating": "not_met"}]
        self.assertEqual(checked_ratings(ratings, self.SAMPLE, rater_ref="r:1"), [{**r, "rater_ref": "r:1"} for r in ratings])

    def test_fewer_ratings_than_drawn_pass_and_leave_a_shortfall(self):
        self.assertEqual(len(checked_ratings([{"packet_id": "a", "rating": "met"}], self.SAMPLE, rater_ref="r:1")), 1)

    def test_a_second_rating_for_one_packet_is_refused(self):
        with self.assertRaisesRegex(ValueError, "more than one rating"):
            checked_ratings([{"packet_id": "a", "rating": "met"}, {"packet_id": "a", "rating": "not_met"}], self.SAMPLE, rater_ref="r:1")

    def test_a_ratings_file_that_is_not_an_array_of_objects_is_refused(self):
        for bad in ({"packet_id": "a"}, ["a"], None):
            with self.assertRaisesRegex(ValueError, "JSON array"):
                checked_ratings(bad, self.SAMPLE, rater_ref="r:1")

    def test_a_rating_keyed_by_case_id_or_with_a_non_string_field_is_refused(self):
        # The ratings file before #841 named the case: it has no packet_id.
        for bad in ({"case_id": "a", "rating": "met"}, {"packet_id": [], "rating": "met"}, {"packet_id": "a", "rating": []}):
            with self.subTest(rating=bad), self.assertRaisesRegex(ValueError, "packet_id and a rating, both strings"):
                checked_ratings([bad], self.SAMPLE, rater_ref="r:1")

    def test_a_rating_outside_the_sample_is_refused(self):
        with self.assertRaisesRegex(ValueError, "outside this sample"):
            checked_ratings([{"packet_id": "z", "rating": "met"}], self.SAMPLE)

    def test_a_rating_that_is_not_a_verdict_is_refused(self):
        with self.assertRaisesRegex(ValueError, "not one of met, not_evaluable, not_met"):
            checked_ratings([{"packet_id": "a", "rating": "yes"}], self.SAMPLE)

    def test_out_of_scope_is_refused_unless_the_contract_allows_it(self):
        with self.assertRaisesRegex(ValueError, "not one of met, not_evaluable, not_met$"):
            checked_ratings([{"packet_id": "a", "rating": "out_of_scope"}], self.SAMPLE)

    def test_out_of_scope_is_refused_on_a_never_out_of_scope_clause_even_with_the_switch_on(self):
        # "b"'s sampled report is on a clause marked never_out_of_scope: the
        # judge could never answer it, so the rating would be sealed and count
        # against the judge as a disagreement.
        with self.assertRaisesRegex(ValueError, "'b' is not one of met, not_evaluable, not_met$"):
            checked_ratings([{"packet_id": "b", "rating": "out_of_scope"}], self.SAMPLE,
                            allow_out_of_scope=True, never_out_of_scope_packets={"b"}, rater_ref="r:1")
        ratings = [{"packet_id": "a", "rating": "out_of_scope"}, {"packet_id": "b", "rating": "met"}]
        self.assertEqual(checked_ratings(ratings, self.SAMPLE, allow_out_of_scope=True,
                                         never_out_of_scope_packets={"b"}, rater_ref="r:1"),
                         [{**r, "rater_ref": "r:1"} for r in ratings])

    def test_out_of_scope_is_a_rating_when_the_contract_allows_it(self):
        ratings = [{"packet_id": "a", "rating": "out_of_scope"}, {"packet_id": "b", "rating": "met"}]
        self.assertEqual(checked_ratings(ratings, self.SAMPLE, allow_out_of_scope=True, rater_ref="r:1"), [{**r, "rater_ref": "r:1"} for r in ratings])
        with self.assertRaisesRegex(ValueError, "not one of met, not_evaluable, not_met, out_of_scope"):
            checked_ratings([{"packet_id": "a", "rating": "yes"}], self.SAMPLE, allow_out_of_scope=True)


class ParseRfc3339(unittest.TestCase):
    """capsulectl's real appended_at timestamps carry Go's trailing-zero-trimmed
    fractional seconds -- any digit count, not just the 3 or 6 Python's
    fromisoformat (pre-3.11) accepts. Found via an end-to-end 50-case
    run: a Close capsule's real wall-clock append time (5 fractional digits)
    crashed a second daily-judge-and-close run."""

    def test_no_fraction_parses(self):
        self.assertEqual(parse_rfc3339("2026-09-23T12:00:00Z").date(), datetime.date(2026, 9, 23))

    def test_six_digit_fraction_parses(self):
        self.assertEqual(parse_rfc3339("2026-09-30T23:12:51.781403Z").date(), datetime.date(2026, 9, 30))

    def test_five_digit_fraction_parses(self):
        self.assertEqual(parse_rfc3339("2026-09-30T23:21:38.01987+00:00").date(), datetime.date(2026, 9, 30))

    def test_one_digit_fraction_parses(self):
        self.assertEqual(parse_rfc3339("2026-09-30T23:12:54.3Z").date(), datetime.date(2026, 9, 30))

    def test_committed_on_uses_the_same_tolerant_parse(self):
        entry = {"appended_at": "2026-09-30T23:21:38.01987+00:00"}
        self.assertTrue(committed_on(entry, datetime.date(2026, 9, 30)))
        self.assertFalse(committed_on(entry, datetime.date(2026, 9, 29)))


class CheckedAnswer(unittest.TestCase):
    def test_each_verdict_passes(self):
        for verdict in ("met", "not_met", "not_evaluable"):
            self.assertEqual(checked_answer({"verdict": verdict})["verdict"], verdict)

    def test_anything_else_is_refused(self):
        for answer in ({"verdict": "pass"}, {}, None, "met"):
            with self.assertRaises(EvidenceUnavailable):
                checked_answer(answer)


if __name__ == "__main__":
    unittest.main()


class CitedTestsExist(unittest.TestCase):
    """A script, skill or doc that points a reader at a test file names one
    that exists: compiler/pack_compile.py once cited a
    tests/test_judge_pin_airline.py that never did."""

    def test_every_cited_test_file_exists(self):
        import re
        root = pathlib.Path(__file__).resolve().parents[2]
        cited = set()
        for base in ("compiler", "judge", "skills", "docs/skills"):
            for path in (root / base).rglob("*"):
                if path.suffix in (".py", ".md", ".sh") and path.is_file() and "tests" not in path.parts:
                    cited.update(m.group(0) for m in re.finditer(r"(?<![\w/.-])(?:(?:compiler|judge)/)?tests/[A-Za-z0-9_./-]+\.(?:py|sh)", path.read_text()))
        self.assertTrue(cited)
        self.assertEqual(sorted(c for c in cited if not (root / c).exists()), [])
