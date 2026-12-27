# SPDX-License-Identifier: Apache-2.0
"""judge_bundle.py says when it judged a whole case set as one, and how many case books it lists and carries (actionstate#3497)."""
from __future__ import annotations

import contextlib
import hashlib
import io
import unittest

from test_judge_bundle import compiled_pack, judge_bundle

ROOT_ID, CASE_ID = "a" * 64, "b" * 64
NOTE = "case set, judged once"
# Two carried payloads, filed under the sha256 of their bytes as base64url without padding (actionstate#3799).
D1, D2 = hashlib.sha256(b"{}").hexdigest(), hashlib.sha256(b"[]").hexdigest()


def case_set_bundle(**completeness):
    header = {"record_type": "case_set", "statement": {"cases": [{"record": CASE_ID}, {"record": "c" * 64}]}}
    return {"bundle_kind": "evidence-bundle/v2", "root": ROOT_ID,
            "records": [{"capsule_id": ROOT_ID}, {"capsule_id": CASE_ID}],
            "completeness": {"records_mode": "complete", "payloads_mode": "selected", "missing": [], **completeness},
            "disclosures": {ROOT_ID: {"agent_input": header}, CASE_ID: {"agent_input": {"record_type": "note"}}}}


def sealed_case(bundle):
    """The case record sealing its header and named by its own content, as a carried payload needs."""
    record = bundle["records"][1]
    entry = bundle["disclosures"].pop(record["capsule_id"])
    record["model_attestation"] = {"compute_attestation": {
        "agent_input_digest": judge_bundle.deal_store._sha256_jcs(entry["agent_input"])}}
    record["capsule_id"] = judge_bundle.deal_store.record_identity(record)
    bundle["disclosures"][record["capsule_id"]] = entry
    for case in bundle["disclosures"][ROOT_ID]["agent_input"]["statement"]["cases"]:
        if case["record"] == CASE_ID:
            case["record"] = record["capsule_id"]


class JudgedSetNote(unittest.TestCase):
    def stderr_of(self, bundle, capsule_id=None):
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            judge_bundle.run_judged(compiled_pack(), bundle, None, capsule_id, "jev-1.13.0",
                                    "2026-10-08T00:00:00Z", backend="mock")
        return err.getvalue()

    def test_a_judged_set_says_how_many_case_books_it_held(self):
        self.assertIn("note: this is a case set, judged once as a whole. It lists 2 case books; this copy carries 0 of "
                      "them. To judge one record, pass --capsule-id ID.", self.stderr_of(case_set_bundle()))

    def test_a_carried_case_book_is_counted_and_one_is_singular(self):
        bundle = case_set_bundle()
        bundle["disclosures"][CASE_ID] = {"agent_input": {"record_type": "case_bundle", "payload_commitments": [D1]}}
        bundle["extensions"] = {"evidencebook/payloads": {D1: "e30"}}
        sealed_case(bundle)
        self.assertIn("It lists 2 case books; this copy carries 1 of them.", self.stderr_of(bundle))
        bundle["disclosures"][ROOT_ID]["agent_input"]["statement"]["cases"] = [{"record": bundle["records"][1]["capsule_id"]}]
        self.assertIn("It lists 1 case book; this copy carries 1 of them.", self.stderr_of(bundle))

    def test_only_a_case_bundle_with_its_one_payload_is_counted_as_carried(self):
        for record in ({"record_type": "note", "payload_commitments": [D1]},
                       {"record_type": "case_bundle", "payload_commitments": [D1, D2]},
                       {"record_type": "case_bundle", "payload_commitments": ["absent"]},
                       {"record_type": "case_bundle", "payload_commitments": [[D1]]}):
            bundle = case_set_bundle()
            bundle["disclosures"][CASE_ID] = {"agent_input": record}
            bundle["extensions"] = {"evidencebook/payloads": {D1: "e30", D2: "W10"}}
            with self.subTest(record=record):
                self.assertIn("this copy carries 0 of them.", self.stderr_of(bundle))

    def test_one_record_of_a_set_says_nothing(self):
        self.assertNotIn(NOTE, self.stderr_of(case_set_bundle(), CASE_ID))

    def test_a_set_that_was_not_judged_says_nothing(self):
        withheld = case_set_bundle(payloads_mode="none")
        del withheld["disclosures"]
        empty = {**case_set_bundle(), "disclosures": {}}
        for name, bundle in (("withheld", withheld), ("nothing disclosed", empty),
                             ("declared incomplete", case_set_bundle(records_mode="declared_incomplete"))):
            with self.subTest(name):
                self.assertNotIn(NOTE, self.stderr_of(bundle))

    def test_a_root_that_is_not_a_readable_set_says_nothing(self):
        for header in ({"record_type": "case_bundle"}, {"record_type": "case_set"},
                       {"record_type": "case_set", "statement": {"cases": 2}}, "text"):
            bundle = case_set_bundle()
            bundle["disclosures"][ROOT_ID] = {"agent_input": header}
            with self.subTest(header=header):
                self.assertNotIn(NOTE, self.stderr_of(bundle))


if __name__ == "__main__":
    unittest.main()
