"""The x-judgment-v1 names on what judge/ seals (evidencebook#1892): a judged report and a human rating cite what
they judged, name their judge and carry the member whose digests recompute from the published preimages; nothing
else does. Digests here are recomputed without the producer's code."""
import hashlib
import json
import os
import pathlib
import shutil
import subprocess
import sys
import unittest

import jsonschema

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "judge"), str(ROOT / "judge" / "judges"), str(ROOT / "judge" / "tests")]

from judge_pin import template_of  # noqa: E402
from judgment_names import judge_parameters, name_judgment  # noqa: E402
from recompute import OUT_OF_SCOPE_PRECHECKS  # noqa: E402
from run_daily import as_asked, valid_verdicts  # noqa: E402
from run_weekly import allowed_ratings, committed_by, delivered_packets, delivery_rated  # noqa: E402
from test_run_case_set import FAKE_JUDGE, ShelfFixture  # noqa: E402
from test_run_weekly import JUDGE_FIXTURE, OCT, WeeklyRun  # noqa: E402

SCHEMA = json.loads((ROOT / "schemas" / "judgment" / "judgment-extension-v1.json").read_text())
TEMPLATE = {"template": "Decide {claim} from {evidence}.", "options": ["met", "not_met"]}


def digest(value):
    """JSON-DIGEST for the values these records hold (ASCII keys, no floats)."""
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
                          .encode()).hexdigest()


def valid(definition, value):
    jsonschema.Draft202012Validator({"$ref": f"#/$defs/{definition}", "$defs": SCHEMA["$defs"]}).validate(value)


def publishing(judge_source, template):
    """A judge script that also publishes `template` as its instruction template object."""
    return (f"import io, json, sys\nraw = sys.stdin.read()\nif json.loads(raw).get('describe') is True:\n"
            f"    json.dump({{'instruction_template_digest': 'e' * 64, "
            f"'instruction_template': json.loads({json.dumps(template)!r})}}, sys.stdout)\n    sys.exit(0)\n"
            f"sys.stdin = io.StringIO(raw)\n" + judge_source)


def recording(wrapper, log):
    """Wrap a stand-in capsulectl so every seal request it is given is kept, one JSON line each."""
    real = wrapper.with_name("capsulectl.real")
    wrapper.rename(real)
    wrapper.write_text(f"#!{sys.executable}\nimport json, os, sys\nargv = sys.argv[1:]\n"
                       f"if '--request' in argv:\n"
                       f"    request = json.load(open(argv[argv.index('--request') + 1]))\n"
                       f"    open({str(log)!r}, 'a').write(json.dumps(request) + '\\n')\n"
                       f"os.execv({str(real)!r}, [{str(real)!r}, *argv])\n")
    wrapper.chmod(0o755)


def requests(log):
    return [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []


def references(request):
    return [r for r in request["capsule"].get("References") or [] if r["CitationPurpose"] == "judged_from"]


class Named(unittest.TestCase):
    def check_member(self, request, parameters_definition, rubric, parameters):
        (member,) = request["capsule"]["ComputeMembers"]
        self.assertEqual(member["Name"], "x-judgment-v1")
        value = member["Value"]
        valid("JudgmentMember", value)
        valid("RubricDocument", rubric)
        valid(parameters_definition, parameters)
        self.assertEqual(value["rubric_digest"], digest(rubric))
        self.assertEqual(value["judge_parameters_digest"], digest(parameters))
        return value


class CaseSetJudgments(ShelfFixture, Named):
    def setUp(self):
        super().setUp()
        self.log = self.dir / "requests.jsonl"
        recording(self.dir / "capsulectl", self.log)

    def reports(self):
        return [r for r in requests(self.log) if r["payload"].get("record_type") == "clause-report/v1"]

    def test_a_judged_report_is_a_named_judgment_and_a_recomputed_one_is_not(self):
        (self.dir / "judge.py").write_text(publishing(FAKE_JUDGE, TEMPLATE))
        self.run_case_set("run")
        judged = [r for r in self.reports() if r["payload"]["epistemic_type"] == "semantic_judgment"]
        self.assertTrue(judged, self.stderr)
        for request in judged:
            body = request["payload"]
            self.assertEqual([r["Digest"] for r in references(request)], [body["source_capsule_id"]])
            self.assertEqual(request["capsule"]["Developer"], body["judge_pin"]["model_id"])
            self.assertEqual(request["agent_output"],
                             {k: body[k] for k in ("verdict", "rationale") if body[k]})
            valid("JudgeAnswerWithOutOfScope", request["agent_output"])
            value = self.check_member(request, "JudgeParameters", body["rubric"], body["judge_parameters"])
            self.assertEqual(value["model_hosting"], "hosted")
            self.assertEqual(body["rubric"]["criteria"], [{"id": body["clause_id"], "claim": body["clause_claim"]}])
            self.assertEqual(body["judge_parameters"]["instruction_template_digest"], digest(TEMPLATE))
            self.assertEqual(body["judge_parameters"]["axes_digest"], body["judge_pin"]["axes_digest"])
            # The record it cites may be the newest in its log: a verdict is never chained onto it.
            self.assertNotIn("Chain", request["capsule"])
            self.assertNotIn("chain", request)
        for request in self.reports():
            if request["payload"]["epistemic_type"] != "semantic_judgment":
                self.assertEqual(references(request), [])
                self.assertNotIn("ComputeMembers", request["capsule"])
                self.assertNotIn("agent_output", request)

    def test_a_judge_that_publishes_no_template_seals_no_member(self):
        self.run_case_set("run")
        judged = [r for r in self.reports() if r["payload"]["epistemic_type"] == "semantic_judgment"]
        self.assertTrue(judged, self.stderr)
        for request in judged:
            self.assertEqual(len(references(request)), 1)
            self.assertNotIn("ComputeMembers", request["capsule"])
            self.assertNotIn("rubric", request["payload"])
            self.assertNotIn("judge_parameters", request["payload"])


class RatingJudgments(WeeklyRun, Named):
    def setUp(self):
        super().setUp()
        (self.tmp / "judge.py").write_text(publishing(JUDGE_FIXTURE, TEMPLATE))
        self.log = self.tmp / "requests.jsonl"
        recording(pathlib.Path(self.ctl), self.log)

    def export(self):
        self.daily("outcomes", OCT)
        packets = self.packets(self.weekly("outcomes"))
        self.assertTrue(packets)
        return packets

    def delivered_digests(self, record_id):
        (record,) = [r for r in self.shelf()["profile_book"] if r["capsule_id"] == record_id]
        return [i["digest"] for i in record["body"]["inputs"] if i["role"].startswith("packet-")]

    def ratings(self):
        return [r for r in requests(self.log) if r["payload"].get("record_version") == "human-rating/v1"]

    def delivery_records(self):
        """The ids of the profile book's records of delivered blind packets."""
        return [r["capsule_id"] for r in self.shelf()["profile_book"]
                if any(i.get("role", "").startswith("packet-") for i in r.get("body", {}).get("inputs") or [])]

    def test_a_rating_names_its_packet_after_the_folder_is_removed(self):
        packets = self.export()
        shutil.rmtree(self.folder())
        self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in packets])
        reports = self.reports()
        self.assertEqual(len(self.ratings()), len(packets))
        sealed = {digest(packet) for packet in packets.values()}
        for request in self.ratings():
            report = reports[request["payload"]["case"]["digest"]]
            # A rating cites the record that delivered its packet, in the rating's own book, not the conversation.
            (cited,) = [r["Digest"] for r in references(request)]
            self.assertNotEqual(cited, report["source_capsule_id"])
            self.assertIn(cited, self.delivery_records())
            self.assertEqual(request["capsule"]["Developer"], request["payload"]["rater"]["role"])
            (member,) = request["capsule"]["ComputeMembers"]
            self.assertNotIn("model_hosting", member["Value"])
            # The payload stays the closed human-rating/v1: the preimages are read from what is already sealed.
            self.assertNotIn("judge_parameters", request["payload"])
            candidates = [{"protocol": "evidencebook-skills/weekly-blind-expert/blind-v1", "packet_digest": d}
                          for d in sealed]
            (parameters,) = [p for p in candidates if digest(p) == member["Value"]["judge_parameters_digest"]]
            self.check_member(request, "ExpertProtocolParameters", report["rubric"], parameters)
            # What a reader recomputes: the packet is one the cited record delivered.
            self.assertIn(parameters["packet_digest"], self.delivered_digests(cited))

    def test_a_sealed_rating_is_not_moved_to_another_packet(self):
        packets = self.export()
        ratings = [{"packet_id": k, "rating": "met"} for k in sorted(packets)]
        self.resume("outcomes", ratings)
        sealed = len(self.ratings())
        # The same file again, naming the packet that was rated, seals nothing and is accepted.
        self.resume("outcomes", [dict(r, packet_digest=digest(packets[r["packet_id"]])) for r in ratings])
        refused = self.resume("outcomes", [dict(ratings[0], packet_digest="0" * 64), *ratings[1:]], code=2)
        self.assertIn("rated on another packet", json.dumps(refused))
        self.assertEqual(len(self.ratings()), sealed)

    def test_a_rating_of_a_packet_the_record_did_not_deliver_is_refused(self):
        packets = self.export()
        refused = self.resume("outcomes", [{"packet_id": k, "rating": "met", "packet_digest": "0" * 64}
                                           for k in packets], code=2)
        self.assertIn("packet_digest", json.dumps(refused))
        self.assertEqual(self.ratings(), [])

    def test_a_replaced_packet_is_refused(self):
        packets = self.export()
        key = sorted(packets)[0]
        (self.folder() / f"{key}.json").write_text(json.dumps(dict(packets[key], clause_claim="something else")))
        refused = self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in packets], code=2)
        self.assertIn("differs from the one", json.dumps(refused))
        # A null packet_digest names nothing, so the folder is still compared.
        refused = self.resume("outcomes", [{"packet_id": k, "rating": "met", "packet_digest": None} for k in packets],
                              code=2)
        self.assertIn("differs from the one", json.dumps(refused))
        self.assertEqual(self.ratings(), [])

    def test_a_delivery_record_without_packet_digests_is_refused(self):
        packets = self.export()
        state = self.shelf()
        for record in state["profile_book"]:
            if record.get("body", {}).get("action") == "blind-packets":
                record["body"]["inputs"] = [i for i in record["body"]["inputs"] if i["role"] == "sample_manifest"]
        self.state.write_text(json.dumps(state))
        refused = self.resume("outcomes", [{"packet_id": k, "rating": "met"} for k in packets], code=2)
        self.assertIn("carries the digest of packet", json.dumps(refused))
        self.assertEqual(self.ratings(), [])


class Preimages(unittest.TestCase):
    PIN = {"model_id": "m", "axes_digest": "a" * 64,
           "sampling_params": {"instruction_template_digest": "b" * 64, "goose_provider": "p", "goose_model": "g",
                               "goose_version": "1.0", "min_confidence_micros": 700000}}

    def test_the_parameters_leave_the_judges_identity_out(self):
        parameters = judge_parameters(TEMPLATE, self.PIN, batched=True)
        self.assertEqual(parameters["sampling_params"], {"goose_version": "1.0", "criteria_batched": True})
        self.assertEqual(parameters["min_confidence_micros"], 700000)
        valid("JudgeParameters", parameters)
        self.assertIsNone(judge_parameters(None, self.PIN, batched=False))

    def test_a_fraction_in_the_sampling_params_is_refused(self):
        pin = dict(self.PIN, sampling_params={"temperature": 0.2})
        with self.assertRaisesRegex(ValueError, "temperature"):
            judge_parameters(TEMPLATE, pin, batched=False)

    def test_the_rubric_digest_does_not_depend_on_the_process(self):
        # The verdicts arrive as a set, whose order differs between processes.
        code = ("from judgment_names import rubric_document; from skill_record import json_digest; "
                "print(json_digest(rubric_document('c/v1', 'a', 'claim', {'met', 'not_met', 'not_evaluable', "
                "'out_of_scope'})))")
        seen = {subprocess.run([sys.executable, "-c", code], capture_output=True, text=True, check=True,
                               env=dict(os.environ, PYTHONHASHSEED=str(seed),
                                        PYTHONPATH=os.pathsep.join([str(ROOT / "judge"), str(ROOT / "compiler")]))
                               ).stdout for seed in range(8)}
        self.assertEqual(len(seen), 1)

    def test_the_rubric_offers_what_the_judge_was_asked(self):
        clause = {"id": "a", "recompute_precheck": sorted(OUT_OF_SCOPE_PRECHECKS)[0]}
        self.assertNotIn("out_of_scope", valid_verdicts(as_asked(clause), True))
        self.assertIn("out_of_scope", valid_verdicts(as_asked({"id": "b"}), True))

    def test_only_an_object_is_an_instruction_template(self):
        for published in ("text", 3, ["a"], None):
            self.assertIsNone(template_of({"instruction_template": published}))
        self.assertEqual(template_of({"instruction_template": TEMPLATE}), TEMPLATE)

    def test_a_rationale_that_is_not_text_stays_out_of_the_answer(self):
        request = name_judgment({"capsule": {}, "payload": {}}, "j", "met", 42, "c" * 64)
        self.assertEqual(request["agent_output"], {"verdict": "met"})

    def test_deliveries_that_differ_need_the_rating_to_name_its_packet(self):
        deliveries = [(1, ("aa", "c1")), (2, ("bb", "c2"))]
        self.assertEqual(delivery_rated(deliveries, 1), ("aa", "c1"))
        with self.assertRaisesRegex(ValueError, "packet_digest"):
            delivery_rated(deliveries, 3)
        self.assertEqual(delivery_rated(deliveries, 3, "aa"), ("aa", "c1"))
        with self.assertRaisesRegex(ValueError, "packet_digest"):
            delivery_rated(deliveries, 3, "cc")
        # The same content delivered twice is one packet: the last record is cited.
        self.assertEqual(delivery_rated([(1, ("aa", "c1")), (2, ("aa", "c2"))], 3), ("aa", "c2"))

    def test_a_rating_is_of_the_delivery_before_it(self):
        deliveries = [(1, ("aa", "c1")), (3, ("aa", "c2"))]
        self.assertEqual(delivery_rated(deliveries, 2), ("aa", "c1"))
        self.assertEqual(delivery_rated(deliveries, 3), ("aa", "c2"))
        self.assertIsNone(delivery_rated(deliveries, 0))

    def test_a_reviewer_is_offered_what_the_judge_was(self):
        spec = {"switches": {"out_of_scope_verdict": True},
                "clauses": [{"id": "a", "recompute_precheck": sorted(OUT_OF_SCOPE_PRECHECKS)[0]}, {"id": "b"}]}
        self.assertNotIn("out_of_scope", allowed_ratings(spec, "a"))
        self.assertIn("out_of_scope", allowed_ratings(spec, "b"))

    def test_a_delivery_a_fraction_of_a_microsecond_later_is_later(self):
        rated = committed_by("2026-11-03T09:00:00.123456Z", "t")
        self.assertGreater(committed_by("2026-11-03T09:00:00.123456900Z", "t"), rated)
        self.assertEqual(committed_by("2026-11-03T09:00:00.123456000Z", "t"), rated)

    def test_deliveries_keep_their_order_within_a_microsecond(self):
        first, second = "2026-11-03T09:00:00.1234569Z", "2026-11-03T09:00:00.123457Z"
        records = [(c, None, {"inputs": [{"role": "packet-k", "digest": d}]}, at)
                   for c, d, at in (("c1", "ff", first), ("c2", "aa", second))]
        (deliveries,) = delivered_packets(records, {"c1": first, "c2": second}).values()
        self.assertEqual([value for _, value in deliveries], [("ff", "c1"), ("aa", "c2")])

    def test_the_vectors_member_is_what_the_producer_builds(self):
        vectors = json.loads((ROOT / "testdata" / "judgment" / "vectors.json").read_text())
        (case,) = [c for c in vectors["cases"] if c["id"] == "pos-ai-judge"]
        values = case["preimages"]["values"]
        sealed = case["capsule"]["model_attestation"]["compute_attestation"]["x-judgment-v1"]
        request = name_judgment({"capsule": {}, "payload": {}}, "example-judge-model", "met", "r", "c" * 64,
                                values["rubric"], sealed["rubric_version"], values["judge_parameters"])
        self.assertEqual(request["capsule"]["ComputeMembers"][0]["Value"], sealed)

    def test_each_shipped_judge_publishes_the_template_its_pin_digests(self):
        import cli_judge
        import goose_judge
        import jev_judge
        for judge in (cli_judge, goose_judge, jev_judge):
            template = judge.instruction_template("transcript")
            self.assertEqual(judge.instruction_template_digest("transcript"),
                             hashlib.sha256(json.dumps(template, sort_keys=True).encode()).hexdigest())


if __name__ == "__main__":
    unittest.main()
