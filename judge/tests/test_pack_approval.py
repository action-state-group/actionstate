"""#3944: what a person's yes to a compiled judge spec seals, and what a run reads of it."""

import contextlib
import io
import json
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
import pack_approval  # noqa: E402

TEMPLATE, OTHER = "a" * 64, "b" * 64


class Book:
    """A profile's own log: what publish() sealed, read back as status() reads it."""

    def __init__(self):
        self.records = []

    def publish(self, _ctl, _profile, request, _work, _name):
        record_id = f"{len(self.records) + 1:064d}"
        self.records.append(("own_capsule", record_id, request))
        return record_id

    def list_capsules(self, _ctl, _profile):
        return [{"record_type": kind, "capsule_id": i} for kind, i, _ in self.records]

    def payload(self, _ctl, _profile, record_id):
        return next(r["payload"] for _, i, r in self.records if i == record_id)


class Approval(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = pathlib.Path(tmp.name)
        self.spec = self.tmp / "compiled.json"
        self.write_spec("Ask before cancelling.")
        self.book = Book()
        for name in ("publish", "list_capsules", "payload"):
            patcher = mock.patch.object(pack_approval, name, getattr(self.book, name))
            patcher.start()
            self.addCleanup(patcher.stop)
        for name, value in (("run", lambda *a: {"Operator": "me"}), ("describe_judge", lambda cmd: TEMPLATE)):
            patcher = mock.patch.object(pack_approval, name, value)
            patcher.start()
            self.addCleanup(patcher.stop)

    def write_spec(self, claim):
        self.spec.write_text(json.dumps({"contract": "demo", "clauses": [{"id": "c.one", "claim": claim}]}))

    def seal(self, *extra, action="approve", at="2026-12-28T10:00:00Z"):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = pack_approval.main([action, "--profile", "p", "--spec", str(self.spec), "--at", at,
                                       "--work", str(self.tmp / "work"), *extra])
        self.assertEqual(code, 0)
        return json.loads(out.getvalue())

    def status(self, template=TEMPLATE):
        return pack_approval.status("capsulectl", "p", self.spec, template)["status"]

    def test_without_yes_the_criteria_are_shown_and_nothing_is_sealed(self):
        shown = self.seal("--judge-cmd", "judge")
        self.assertEqual(shown["criteria"], [{"id": "c.one", "claim": "Ask before cancelling."}])
        self.assertEqual((shown["sealed"], self.book.records, self.status()), (False, [], "not_approved"))

    def test_a_persons_yes(self):
        self.seal("--yes", "--judge-cmd", "judge")
        self.assertEqual(self.status(), "approved")
        [(_, _, request)] = self.book.records
        self.assertEqual(request["capsule"]["Disposition"]["Approver"], "human")
        self.assertTrue(request["capsule"]["Disposition"]["HumanDisposed"])
        self.assertNotIn("name", json.dumps(request["payload"]))

    def test_a_skip_never_reads_as_a_yes(self):
        self.seal(action="skip")
        [(_, _, request)] = self.book.records
        self.assertNotIn("Disposition", request["capsule"])
        self.assertEqual(self.status(), "skipped")

    def test_an_edit_after_the_yes_is_not_approved(self):
        self.seal("--yes", "--judge-cmd", "judge")
        self.write_spec("Never cancel.")
        self.assertEqual(self.status(), "not_approved")

    def test_changed_run_time_wording_covers_the_criteria_only(self):
        self.seal("--yes", "--judge-cmd", "judge")
        self.assertEqual(self.status(OTHER), "criteria_only")

    def test_without_a_judge_command_the_runs_default_one_is_covered(self):
        self.seal("--yes")
        self.assertEqual(self.status(), "approved")

    def test_a_record_the_profile_did_not_seal_is_not_an_approval(self):
        self.seal("--yes", "--judge-cmd", "judge")
        self.book.records = [("published_capsule", i, r) for _, i, r in self.book.records]
        self.assertEqual(self.status(), "not_approved")

    def test_the_newest_record_wins(self):
        self.seal("--yes", "--judge-cmd", "judge")
        self.seal(action="skip", at="2026-12-28T11:00:00Z")
        self.assertEqual(self.status(), "skipped")

    def test_every_claim_states_the_status(self):
        document = pack_approval.annotate({"claims": [{"id": "a"}, {"id": "b"}]}, {"status": "not_approved"})
        self.assertEqual([c["x-spec-approval"] for c in document["claims"]], [{"status": "not_approved"}] * 2)


if __name__ == "__main__":
    unittest.main()
