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

    def run(self, _ctl, verb, *args):
        if verb != "get":
            return {"Operator": "me"}
        request = next(r for _, i, r in self.records if i == args[-1])
        said = request["capsule"].get("Disposition")
        return {"capsule": {"disposition": {"decision": said["Decision"], "approver": said["Approver"],
                                            "human_disposed": said["HumanDisposed"]}} if said else {}}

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
        for name, value in (("run", self.book.run), ("describe_judge", lambda cmd: TEMPLATE)):
            patcher = mock.patch.object(pack_approval, name, value)
            patcher.start()
            self.addCleanup(patcher.stop)

    def write_spec(self, claim, switches=None):
        clause = {"id": "c.one", "claim": claim, "tier": "judged",
                  "claim_switch": {"flag": "wider", "claim_when_on": "A correct refusal counts."}}
        self.spec.write_text(json.dumps({"contract": "demo", "switches": switches or {}, "clauses": [clause]}))

    def yes(self, *extra, **kw):
        """Preview, then the yes naming what was shown."""
        return self.seal("--yes", self.seal(*extra, **kw)["shown"], *extra, **kw)

    def seal(self, *extra, action="approve", at="2026-12-28T10:00:00Z"):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = pack_approval.main([action, "--profile", "p", "--spec", str(self.spec), "--at", at,
                                       "--work", str(self.tmp / "work"), *extra])
        self.assertEqual(code, 0)
        return json.loads(out.getvalue())

    def status(self, template=TEMPLATE):
        digest = pack_approval.spec_digest_of(self.spec.read_bytes())
        return pack_approval.status("capsulectl", "p", digest, template)["status"]

    def test_without_yes_the_criteria_are_shown_and_nothing_is_sealed(self):
        shown = self.seal("--judge-cmd", "judge")
        self.assertEqual(shown["criteria"], [{"id": "c.one", "claim": "Ask before cancelling.", "tier": "judged"}])
        self.assertEqual((shown["sealed"], self.book.records, self.status()), (False, [], "not_approved"))

    def test_the_preview_shows_the_wording_the_switches_select(self):
        self.write_spec("Done as asked.", {"wider": True})
        self.assertEqual(self.seal()["criteria"][0]["claim"], "A correct refusal counts.")

    def test_a_yes_to_what_was_not_shown_is_refused(self):
        shown = self.seal()["shown"]
        self.write_spec("Never cancel.")
        with contextlib.redirect_stderr(io.StringIO()):
            code = pack_approval.main(["approve", "--profile", "p", "--spec", str(self.spec), "--yes", shown,
                                       "--at", "2026-12-28T10:00:00Z", "--work", str(self.tmp / "work")])
        self.assertEqual((code, self.book.records), (2, []))

    def test_a_record_that_says_approved_without_a_persons_disposition_is_no_yes(self):
        self.yes()
        del self.book.records[0][2]["capsule"]["Disposition"]
        self.assertEqual(self.status(), "not_approved")

    def test_a_persons_yes(self):
        self.yes("--judge-cmd", "judge")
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
        self.yes("--judge-cmd", "judge")
        self.write_spec("Never cancel.")
        self.assertEqual(self.status(), "not_approved")

    def test_changed_run_time_wording_covers_the_criteria_only(self):
        self.yes("--judge-cmd", "judge")
        self.assertEqual(self.status(OTHER), "criteria_only")

    def test_without_a_judge_command_the_runs_default_one_is_covered(self):
        self.yes()
        self.assertEqual(self.status(), "approved")

    def test_a_record_the_profile_did_not_seal_is_not_an_approval(self):
        self.yes("--judge-cmd", "judge")
        self.book.records = [("published_capsule", i, r) for _, i, r in self.book.records]
        self.assertEqual(self.status(), "not_approved")

    def test_the_newest_record_wins(self):
        self.yes("--judge-cmd", "judge")
        self.seal(action="skip", at="2026-12-28T11:00:00Z")
        self.assertEqual(self.status(), "skipped")

    def test_a_verdict_asked_other_wording_is_not_approved(self):
        spec = json.loads(self.spec.read_text())
        report = {"record_type": "clause-report/v1", "clause_id": "c.one"}
        bodies = [("r1", dict(report, clause_claim="Ask before cancelling.")),
                  ("r2", dict(report, clause_claim="Older wording."))]
        claims = [{"id": "a", "evidence": [{"digest": "r1"}]}, {"id": "b", "evidence": [{"digest": "r2"}]}]
        pack_approval.annotate(claims, {"status": "approved"}, spec, bodies)
        self.assertEqual([c["x-spec-approval"]["status"] for c in claims], ["approved", "not_approved"])
        # A case-set claim cites its case bundle, not its report.
        claims = [{"id": "b", "evidence": [{"digest": "bundle"}]}]
        pack_approval.annotate(claims, {"status": "approved"}, spec, bodies, {"b": "r2"})
        self.assertEqual(claims[0]["x-spec-approval"]["status"], "not_approved")


if __name__ == "__main__":
    unittest.main()
