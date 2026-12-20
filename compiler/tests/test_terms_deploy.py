"""`terms publish --deploy`, `rollback`, `switch-off` and `lint --deploy` (evidencebook#1726, #2152): a deploy
installs the checker, puts it in force and seals a signed record with the model capture and authorship; a judged
row with no real run's model capture is refused before anything is written; rollback and switch-off are recorded
and the private log keeps both. capsulectl is a stub that logs its calls, so these tests never touch a profile.

    python3 -m unittest discover -s compiler/tests -p 'test_terms_deploy.py'
"""
import contextlib
import io
import json
import os
import pathlib
import stat
import sys
import tempfile
import unittest
import unittest.mock

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
for sub in ("compiler", "compiler/studio", "compiler/evaluators"):
    sys.path.insert(0, str(ROOT / sub))

import case_eval  # noqa: E402
import terms  # noqa: E402

TRADES = ROOT / "vectors" / "skills" / "sticker-sale" / "trades.json"
GENERATED = "2026-12-20T12:00:00Z"
JUDGED_TRADES = json.loads(TRADES.read_text())["trades"]

STUB = """#!/bin/sh
echo "$@" >> "$STUB_LOG"
if [ "$1" = deal ] && [ "$2" = pin ]; then
  if [ "$3" = "--help" ]; then echo "--rules-checker"; exit 0; fi
  [ -n "$STUB_PIN_FAIL" ] && { echo "pin refused" >&2; exit 1; }
  exit 0
fi
if [ "$1" = seal ]; then
  [ -n "$STUB_SEAL_FAIL" ] && { echo "no key" >&2; exit 1; }
  while [ $# -gt 0 ]; do [ "$1" = "--output" ] && out="$2"; [ "$1" = "--request" ] && req="$2"; shift; done
  n=$(( $(cat "$STUB_COUNT" 2>/dev/null || echo 0) + 1 )); echo $n > "$STUB_COUNT"
  cp "$req" "$out"
  printf '{"capsule_id":"%064d"}\\n' $n
  exit 0
fi
exit 1
"""


def call(*argv):
    out = io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()):
        code = terms.main([str(a) for a in argv])
    return code, json.loads(out.getvalue())


class Recorder:
    def __call__(self, request):
        return {"verdict": "met"}


class Deploy(unittest.TestCase):
    def setUp(self):
        patcher = unittest.mock.patch.dict(os.environ)
        patcher.start()
        self.addCleanup(patcher.stop)
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        base = pathlib.Path(self.tmp.name)
        bindir = base / "bin"
        bindir.mkdir()
        (bindir / "capsulectl").write_text(STUB)
        (bindir / "capsulectl").chmod(0o755)
        self.stub_log = base / "stub.log"
        os.environ.update(PATH=f"{bindir}:{os.environ['PATH']}", HOME=str(base / "home"), STUB_LOG=str(self.stub_log),
                          STUB_COUNT=str(base / "count"), TYPESAFE_API_KEY="test-key")
        for name in ("CAPSULECTL_PLUGIN_ROOTS", "STUB_PIN_FAIL", "STUB_SEAL_FAIL", "OPENROUTER_API_KEY"):
            os.environ.pop(name, None)
        self.ws = base / "ws"
        code, res = call("init", "--deals", TRADES, "--workspace", self.ws, "--pack-id", "stickers")
        self.assertEqual(code, 0, res)
        self.src = pathlib.Path(res["pack"])

    def stub_calls(self):
        return self.stub_log.read_text().splitlines() if self.stub_log.exists() else []

    def deploy(self, *extra):
        return call("publish", self.src, "--deploy", "--authorship", "human", "--workspace", self.ws, *extra)

    def edit_version(self, version):
        text = self.src.read_text()
        self.src.write_text(text.replace("pack_version: 0.1.0", f"pack_version: {version}"))

    def log(self):
        return terms.read_log(self.ws.resolve(), "stickers")

    def make_judged(self):
        source = yaml.safe_load(self.src.read_text())
        source["judge"] = {"model_id": "jev-1.13.0"}
        source["rows"].append({"id": "matched_description", "statement": "The goods were as described.", "tier": "judged",
                               "proves": ["description"], "ask": {"derivation": "photos_of_goods"}})
        self.src.write_text(yaml.safe_dump(source, sort_keys=False))

    def run_judged(self, *extra):
        deals = self.ws / "sales.json"
        deals.write_text(json.dumps([dict(t, description=f"sticker {t['deal_id']}") for t in JUDGED_TRADES]))
        meta = {"model": "jev", "route": "test-route", "instruction_template_digest": "t" * 64}
        with unittest.mock.patch.object(case_eval, "pinned_judge", return_value=(Recorder(), meta, None)):
            return call("run", self.src, "--deals", deals, "--workspace", self.ws, "--generated-at", GENERATED,
                        "--judge", "live", *extra)


class DeployRecord(Deploy):
    def test_without_yes_only_the_plan_is_printed_and_nothing_is_pinned_or_sealed(self):
        code, res = self.deploy()
        self.assertEqual(code, 0, res)
        self.assertEqual((res["deployed"], res["in_force"]), (False, False))
        self.assertIn("--rules-checker", res["plan"])
        self.assertFalse([c for c in self.stub_calls() if c.startswith("seal") or "--rules-checker" in c and "--help" not in c])
        self.assertEqual(self.log(), [])

    def test_a_deploy_installs_pins_and_seals_the_signed_record_with_authorship(self):
        code, res = self.deploy("--yes")
        self.assertEqual(code, 0, res)
        self.assertEqual((res["deployed"], res["in_force"], res["authorship"]), (True, True, {"by": "human", "model": None}))
        self.assertIn("ERC-8004", res["erc8004"])
        calls = self.stub_calls()
        self.assertTrue(any(c.startswith("deal pin --profile deal --rules-checker") for c in calls), calls)
        self.assertTrue(calls[-1].startswith("seal --profile deal --request"), calls)
        record = json.loads(pathlib.Path(res["record"]).read_text())
        statement = json.loads(pathlib.Path(res["statement"]).read_text())
        self.assertEqual(record["capsule"]["Disposition"], {"Decision": "accept", "Approver": "human",
                                                           "HumanDisposed": True, "VerdictClass": "executed"})
        cited = {r["CitationPurpose"]: r["Digest"] for r in record["capsule"]["References"]}
        self.assertEqual(cited["pack_digest"], res["definition_digest"])
        self.assertEqual(cited["method_freeze"], terms.digest_of(statement))
        self.assertEqual(cited["authorship"], terms.digest_of(statement["authorship"]))
        self.assertEqual(cited["instruments"], terms.digest_of(statement["instruments"]))
        self.assertEqual((statement["definition_digest"], statement["previous_digest"]), (res["definition_digest"], None))
        self.assertEqual([(e["event"], e["digest"]) for e in self.log()], [("deploy", res["definition_digest"])])

    def test_the_authorship_is_required_and_belongs_to_deploy(self):
        code, res = call("publish", self.src, "--deploy", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("--authorship", res["error"])
        code, res = call("publish", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("go with --deploy", res["error"])
        self.assertFalse((self.ws / "published").exists())

    def test_a_plain_publish_is_still_a_rehearsal_that_seals_and_offers_nothing(self):
        code, res = call("publish", self.src, "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        self.assertFalse(res["in_force"])
        self.assertNotIn("erc8004", res)
        self.assertEqual([c for c in self.stub_calls() if not c.endswith("--help")], [])

    def test_a_failed_seal_leaves_no_record_and_restores_the_earlier_pin(self):
        self.assertEqual(self.deploy("--yes")[0], 0)
        first_pin = self.log()[0]["pin"]
        self.edit_version("0.2.0")
        os.environ["STUB_SEAL_FAIL"] = "1"
        code, res = self.deploy("--yes")
        self.assertEqual(code, 1)
        self.assertIn("earlier pin was restored", res["error"])
        self.assertEqual(len(self.log()), 1)
        self.assertTrue(self.stub_calls()[-1].endswith(f"--rules-checker {first_pin}"))

    def test_a_refused_pin_seals_nothing(self):
        os.environ["STUB_PIN_FAIL"] = "1"
        code, res = self.deploy("--yes")
        self.assertEqual(code, 1)
        self.assertIn("pin refused", res["error"])
        self.assertFalse([c for c in self.stub_calls() if c.startswith("seal")])
        self.assertEqual(self.log(), [])


class JudgedCapture(Deploy):
    def setUp(self):
        super().setUp()
        self.make_judged()

    def test_lint_deploy_names_each_judged_row_that_has_no_capture(self):
        code, res = call("lint", self.src, "--deploy", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertEqual(len(res["issues"]), 1)
        self.assertIn("row matched_description is judged", res["issues"][0])
        self.assertEqual(call("lint", self.src)[0], 0)  # plain lint is not a deploy

    def test_a_rehearsal_run_is_no_capture(self):
        self.assertEqual(self.run_judged("--dry-run")[0], 0)
        code, res = call("lint", self.src, "--deploy", "--workspace", self.ws)
        self.assertEqual(code, 1, res)

    def test_deploying_a_judged_row_with_no_capture_fails_and_writes_nothing(self):
        code, res = self.deploy("--yes")
        self.assertEqual(code, 1)
        self.assertIn("row matched_description is judged", res["error"])
        self.assertFalse((self.ws / "published").exists())
        self.assertEqual(self.stub_calls(), [])

    def test_a_real_judged_run_is_the_capture_and_the_record_pins_the_model(self):
        self.assertEqual(self.run_judged()[0], 0)
        self.assertEqual(call("lint", self.src, "--deploy", "--workspace", self.ws), (0, {"valid": True, "kind": "deal", "issues": []}))
        code, res = call("publish", self.src, "--deploy", "--authorship", "both", "--yes", "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        self.assertEqual(res["authorship"], {"by": "both", "model": "jev-1.13.0"})
        record = json.loads(pathlib.Path(res["record"]).read_text())
        self.assertEqual(record["model"], {"Provider": "test-route", "ModelID": "jev-1.13.0"})
        statement = json.loads(pathlib.Path(res["statement"]).read_text())
        self.assertEqual(statement["judge_pin"], {"model_id": "jev-1.13.0"})
        self.assertEqual(statement["instruments"]["capture"]["instruction_template_digest"], "t" * 64)

    def test_editing_the_pack_after_the_run_needs_a_new_capture(self):
        self.assertEqual(self.run_judged()[0], 0)
        self.edit_version("0.2.0")
        self.assertEqual(call("lint", self.src, "--deploy", "--workspace", self.ws)[0], 1)


class RollbackAndSwitchOff(Deploy):
    def two_deploys(self):
        self.assertEqual(self.deploy("--yes")[0], 0)
        self.edit_version("0.2.0")
        self.assertEqual(self.deploy("--yes")[0], 0)
        return self.log()

    def test_rollback_restores_the_previous_digest_and_records_it(self):
        first, second = self.two_deploys()
        self.assertEqual(second["digest"] != first["digest"], True)
        code, plan = call("rollback", self.src, "--workspace", self.ws)
        self.assertEqual((code, plan["rolled_back"]), (0, False))
        self.assertEqual(len(self.log()), 2)
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        self.assertEqual((res["definition_digest"], res["rolled_back_from"]), (first["digest"], second["digest"]))
        self.assertTrue(self.stub_calls()[-2].endswith(f"--rules-checker {first['pin']}"))
        last = self.log()[-1]
        self.assertEqual((last["event"], last["digest"]), ("rollback", first["digest"]))
        record = json.loads(pathlib.Path(res["record"]).read_text())
        self.assertIn(first["capsule_id"], [r["Digest"] for r in record["capsule"]["References"]])
        # the previous digest is whatever was in force before this one, so a second rollback goes forward again
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual((code, res["definition_digest"]), (0, second["digest"]))

    def test_a_single_deploy_has_nothing_to_roll_back_to(self):
        self.assertEqual(self.deploy("--yes")[0], 0)
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("no earlier deployed digest", res["error"])

    def test_switch_off_clears_the_pin_and_leaves_a_record_the_earlier_one_survives(self):
        self.assertEqual(self.deploy("--yes")[0], 0)
        deploy_record = pathlib.Path(self.ws.resolve() / "published" / "stickers" / self.log()[0]["record"])
        code, plan = call("switch-off", self.src, "--workspace", self.ws)
        self.assertEqual((code, plan["switched_off"]), (0, False))
        code, res = call("switch-off", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        self.assertEqual((res["switched_off"], res["in_force"]), (True, False))
        self.assertTrue(self.stub_calls()[-2].endswith('--rules-checker '))
        self.assertEqual([e["event"] for e in self.log()], ["deploy", "switch_off"])
        self.assertTrue(deploy_record.is_file())
        code, res = call("switch-off", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("nothing to switch off", res["error"])
        self.assertEqual(call("rollback", self.src, "--yes", "--workspace", self.ws)[0], 1)  # off: nothing in force


if __name__ == "__main__":
    unittest.main()
