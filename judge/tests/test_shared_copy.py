"""A copy handed to someone else carries per-share contact handles and no raw customer id
(evidencebook-skills#950): judge/run_case_set.py and judge/report.sh take --subject-tier.

Over the stand-in shelf of judge/tests/test_run_case_set.py. Three conversations: two for one contact, one for
another. The tau2 user ids are synthetic and recognisable, so a byte grep of every output finds them.

    python3 -m unittest discover -s tests -p 'test_shared_copy.py'
"""
import hashlib
import json
import pathlib
import subprocess
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
sys.path.insert(0, str(ROOT / "judge" / "tests"))

import test_run_case_set as base  # noqa: E402
from result_v0 import CASE_SEPARATOR  # noqa: E402

SALT = bytes(range(1, 33))
USERS = ("synthetic_ann_1001", "synthetic_ann_1001", "synthetic_bob_2002")
PACK_MEMBER = "x-airline-support-outcomes"


def conversation(n):
    body = base.conversation(n)
    body["agent_interaction"]["messages"] = [
        {"role": "user", "content": f"hi, my user id is {USERS[n]}"},
        {"role": "assistant", "content": "", "tool_calls": [
            {"id": f"c{n}", "name": "get_user_details", "arguments": {"user_id": USERS[n]}}]},
        {"role": "tool", "tool_call_id": f"c{n}", "content": json.dumps({"user_id": USERS[n]})},
    ]
    return body


class SharedCopy(base.ShelfFixture):
    spec = base.AIRLINE

    def setUp(self):
        super().setUp()
        st = self.load()
        for n, recs in enumerate(st["books"].values()):
            recs[0]["body"] = conversation(n)
            recs[0]["capsule_id"] = hashlib.sha256(json.dumps(recs[0]["body"]).encode()).hexdigest()
        self.save(st)
        self.salt = self.dir / "subject-salt"
        self.salt.write_bytes(SALT)

    def shared(self, out, share, *extra):
        return self.run_case_set(out, "--subject-tier", "shared", "--subject-salt-file", str(self.salt),
                                 "--subject-share-id", share, *extra)

    def history(self, doc):
        return doc[PACK_MEMBER]["subject_history"]

    def handles(self, doc):
        conv = self.history(doc)["conversations"]
        return {cid.split(CASE_SEPARATOR)[0] if CASE_SEPARATOR in cid else cid: e.get("customer_handle")
                for cid, e in conv.items()}

    def test_two_shares_group_the_same_conversations_and_share_no_handle(self):
        results = []
        for out, share in (("a", "share-a-0001"), ("b", "share-b-0002")):
            code, log = self.shared(out, share)
            self.assertEqual(code, 0, log)
            results.append(self.load()["results"][-1])
        a, b = (self.handles(r) for r in results)
        self.assertEqual(sorted(a), sorted(b), "the same conversations are in both copies")
        ann0, ann1, bob = "tau2:airline:task-0:trial-0", "tau2:airline:task-1:trial-0", "tau2:airline:task-2:trial-0"
        for handles in (a, b):
            self.assertEqual(sorted(handles), [ann0, ann1, bob])
            self.assertEqual(handles[ann0], handles[ann1], "one contact's two conversations group together")
            self.assertNotEqual(handles[ann0], handles[bob])
        self.assertFalse(set(a.values()) & set(b.values()), "no handle is the same in two copies")
        for r in results:
            scope = self.history(r)["handle_scope"]
            self.assertEqual((scope["tier"], scope["salting"]), ("shared", "per-share"))

    def test_the_operator_copy_is_tier_operator(self):
        code, log = self.run_case_set("op", "--subject-tier", "operator", "--subject-salt-file", str(self.salt))
        self.assertEqual(code, 0, log)
        scope = self.history(self.load()["results"][-1])["handle_scope"]
        self.assertEqual((scope["tier"], scope["salting"]), ("operator", "per-pack"))
        self.assertEqual(log["subject_tier"], "operator")

    def test_no_output_holds_a_raw_user_id_or_the_salt(self):
        code, log = self.shared("a", "share-a-0001")
        self.assertEqual(code, 0, log)
        blobs = [self.stderr.encode(), json.dumps(log).encode(), json.dumps(self.load()["results"]).encode()]
        blobs += [p.read_bytes() for p in (self.dir / "a").rglob("*") if p.is_file()]
        for blob in blobs:
            for needle in (*(u.encode() for u in USERS), SALT, SALT.hex().encode(), b"share-a-0001"):
                self.assertNotIn(needle, blob)
        for blob in blobs:
            self.assertNotIn(str(self.salt).encode(), blob, "the salt file's path is in no output either")

    def test_a_shared_build_with_no_salt_or_share_id_refuses_and_delivers_nothing(self):
        short = self.dir / "short"
        short.write_bytes(b"short")
        bad = [("--subject-tier", "shared", "--subject-share-id", "x1"),
               ("--subject-tier", "shared", "--subject-salt-file", str(self.salt)),
               ("--subject-tier", "shared", "--subject-salt-file", str(self.salt), "--subject-share-id", "  "),
               ("--subject-tier", "shared", "--subject-salt-file", str(short), "--subject-share-id", "x1"),
               ("--subject-tier", "shared", "--subject-salt-file", str(self.dir / "none"), "--subject-share-id", "x1"),
               ("--subject-tier", "operator", "--subject-salt-file", str(self.salt), "--subject-share-id", "x1"),
               ("--subject-salt-file", str(self.salt))]
        for i, argv in enumerate(bad):
            proc = subprocess.run([sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "p",
                                   "--spec", str(self.spec), "--capsulectl", str(self.dir / "capsulectl"),
                                   "--date", "2026-12-02", "--generated-at", "2026-12-02T23:59:59Z",
                                   "--out", str(self.dir / f"bad{i}"), "--holder-checkpoint-key", base.KEY, *argv],
                                  capture_output=True, text=True)
            self.assertEqual(proc.returncode, 2, (argv, proc.stderr))
            self.assertFalse((self.dir / f"bad{i}").exists(), "nothing was written")
        st = self.load()
        self.assertEqual((st["results"], st["seal_args"], self.calls()), ([], [], 0), "nothing judged, sealed or built")

    def test_a_shared_build_refuses_what_puts_a_customer_id_in_the_copy(self):
        for extra in (("--payloads", "selected"), ("--cases", "person=synthetic_ann_1001")):
            code = subprocess.run(
                [sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "p", "--spec", str(self.spec),
                 "--capsulectl", str(self.dir / "capsulectl"), "--date", "2026-12-02",
                 "--generated-at", "2026-12-02T23:59:59Z", "--out", str(self.dir / "refused"),
                 "--holder-checkpoint-key", base.KEY, "--subject-tier", "shared", "--subject-salt-file", str(self.salt),
                 "--subject-share-id", "x1", *extra], capture_output=True, text=True)
            self.assertEqual(code.returncode, 2, code.stderr)
            self.assertNotIn("synthetic_ann_1001", code.stderr.replace(f"person=synthetic_ann_1001", ""))
        self.assertEqual((self.load()["seal_args"], self.calls()), ([], 0))

    def test_a_salt_that_cannot_be_read_is_refused_without_its_path(self):
        import subject_history
        from rollup import RollupError
        gone = str(self.dir / "gone-salt-file")
        with self.assertRaises(RollupError) as caught:
            subject_history.read_subject_args("shared", gone, "x1")
        self.assertNotIn("gone-salt-file", str(caught.exception))

    def test_a_report_spec_has_no_row_per_conversation_so_a_tier_is_refused(self):
        spec = ROOT / "compiler" / "specs" / "tau2-airline-no-judge.yaml"
        proc = subprocess.run(
            [sys.executable, str(ROOT / "judge" / "run_case_set.py"), "--profile", "p", "--spec", str(spec),
             "--capsulectl", str(self.dir / "capsulectl"), "--date", "2026-12-02",
             "--generated-at", "2026-12-02T23:59:59Z", "--out", str(self.dir / "spec"),
             "--holder-checkpoint-key", base.KEY, "--subject-tier", "operator", "--subject-salt-file", str(self.salt)],
            capture_output=True, text=True)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertEqual(self.load()["seal_args"], [])


if __name__ == "__main__":
    unittest.main()
