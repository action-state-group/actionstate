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
import shutil
import stat
import subprocess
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
  python3 - "$6" "$STUB_DOCTOR" <<'PY'
import hashlib, json, os, sys
pin, doctor = sys.argv[1], sys.argv[2]
if not pin:
    os.path.exists(doctor) and os.remove(doctor)
else:
    spec = json.load(open(pin))
    sha = hashlib.sha256(open(spec["command"][0], "rb").read()).hexdigest()
    json.dump({"profile": {"rules_checker": {"sha256": sha, "definition_digests": [spec["definition_digest"]]}}}, open(doctor, "w"))
PY
  exit 0
fi
if [ "$1" = doctor ]; then
  if [ -f "$STUB_DOCTOR" ]; then cat "$STUB_DOCTOR"; else echo '{"profile":{}}'; fi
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
                          STUB_COUNT=str(base / "count"), STUB_DOCTOR=str(base / "doctor.json"), TYPESAFE_API_KEY="test-key")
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
        return terms.read_log(self.ws.resolve(), "deal")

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
        self.assertEqual(record["capsule"]["Developer"], "human")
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
        code, res = call("publish", self.src, "--deploy", "--authorship", "model", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("--model", res["error"])
        code, res = call("publish", self.src, "--deploy", "--authorship", "human", "--model", "m", "--workspace", self.ws)
        self.assertEqual(code, 1)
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
        self.assertIn("the earlier pin was put back", res["error"])
        self.assertEqual(len(self.log()), 1)
        self.assertTrue(self.stub_calls()[-1].endswith(f"--rules-checker {first_pin}"))

    def test_a_failed_first_seal_clears_the_pin_it_put_in_force(self):
        os.environ["STUB_SEAL_FAIL"] = "1"
        code, res = self.deploy("--yes")
        self.assertEqual(code, 1)
        self.assertIn("the pin was cleared", res["error"])
        self.assertTrue(self.stub_calls()[-1].endswith("--rules-checker "))
        self.assertEqual(self.log(), [])

    def test_the_records_and_the_log_are_the_owners_alone(self):
        code, res = self.deploy("--yes")
        self.assertEqual(code, 0, res)
        for path in (res["record"], res["statement"], self.ws / "deploy" / "deal.jsonl"):
            self.assertEqual(stat.S_IMODE(os.stat(path).st_mode), 0o600, path)
        self.assertEqual(stat.S_IMODE(os.stat(self.ws / "deploy").st_mode), 0o700)

    def test_a_model_author_does_not_change_who_approved(self):
        code, res = call("publish", self.src, "--deploy", "--authorship", "model", "--model", "claude-test-1", "--yes",
                         "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        capsule = json.loads(pathlib.Path(res["record"]).read_text())["capsule"]
        self.assertEqual((capsule["Developer"], capsule["Disposition"]["Approver"], capsule["Disposition"]["HumanDisposed"]),
                         ("model", "human", True))

    def test_a_statement_that_cannot_be_kept_fails_the_deploy_and_puts_the_pin_back(self):
        real = terms.keep_private

        def refuse_statement(ws, pack_id, name, raw):
            if "statement" in name:
                raise OSError("disk full")
            return real(ws, pack_id, name, raw)
        with unittest.mock.patch.object(terms, "keep_private", refuse_statement):
            code, res = self.deploy("--yes")
        self.assertEqual(code, 1)
        self.assertIn("disk full", res["error"])
        self.assertEqual(self.log(), [])
        self.assertEqual(sorted((self.ws / "published" / "stickers").glob("deploy*.json")), [])  # no orphan record
        self.assertTrue(self.stub_calls()[-1].endswith("--rules-checker "))

    def test_the_pin_is_put_back_even_when_removing_the_orphan_fails(self):
        real = terms.keep_private

        def refuse_statement(ws, pack_id, name, raw):
            if "statement" in name:
                raise OSError("disk full")
            return real(ws, pack_id, name, raw)
        with unittest.mock.patch.object(terms, "keep_private", refuse_statement), \
                unittest.mock.patch.object(pathlib.Path, "unlink", side_effect=OSError("busy")):
            code, res = self.deploy("--yes")
        self.assertEqual(code, 1)
        self.assertIn("could not be removed", res["error"])
        self.assertTrue(self.stub_calls()[-1].endswith("--rules-checker "))

    def test_an_existing_loose_log_and_folder_are_made_owner_only(self):
        (self.ws / "deploy").mkdir(mode=0o755)
        (self.ws / "deploy" / "deal.jsonl").write_text("")
        os.chmod(self.ws / "deploy" / "deal.jsonl", 0o644)
        self.assertEqual(self.deploy("--yes")[0], 0)
        self.assertEqual(stat.S_IMODE(os.stat(self.ws / "deploy" / "deal.jsonl").st_mode), 0o600)
        self.assertEqual(stat.S_IMODE(os.stat(self.ws / "deploy").st_mode), 0o700)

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

    def test_a_later_rehearsal_does_not_take_the_real_capture_away(self):
        self.assertEqual(self.run_judged()[0], 0)
        self.assertEqual(self.run_judged("--dry-run")[0], 0)
        self.assertEqual(call("lint", self.src, "--deploy", "--workspace", self.ws)[0], 0)

    def test_deploying_a_judged_row_with_no_capture_fails_and_writes_nothing(self):
        code, res = self.deploy("--yes")
        self.assertEqual(code, 1)
        self.assertIn("row matched_description is judged", res["error"])
        self.assertFalse((self.ws / "published").exists())
        self.assertEqual(self.stub_calls(), [])

    def test_a_real_judged_run_is_the_capture_and_the_record_pins_the_model(self):
        self.assertEqual(self.run_judged()[0], 0)
        self.assertEqual(call("lint", self.src, "--deploy", "--workspace", self.ws), (0, {"valid": True, "kind": "deal", "issues": []}))
        code, res = call("publish", self.src, "--deploy", "--authorship", "both", "--model", "claude-test-1", "--yes",
                         "--workspace", self.ws)
        self.assertEqual(code, 0, res)
        self.assertEqual(res["authorship"], {"by": "both", "model": "claude-test-1"})  # the writer, not the judge
        record = json.loads(pathlib.Path(res["record"]).read_text())
        self.assertEqual(record["model"], {"Provider": "test-route", "ModelID": "jev"})  # what the judge reported
        statement = json.loads(pathlib.Path(res["statement"]).read_text())
        self.assertEqual(statement["judge_pin"], {"model_id": "jev-1.13.0"})
        self.assertEqual(statement["instruments"]["capture"]["instruction_template_digest"], "t" * 64)

    def test_a_workspace_from_before_real_runs_keeps_its_capture_through_a_rehearsal(self):
        self.assertEqual(self.run_judged()[0], 0)
        folder = self.ws / "packs" / "stickers"
        state = json.loads((folder / "workspace.json").read_text())
        state.pop("real_runs")
        (folder / "workspace.json").write_text(json.dumps(state))
        self.assertEqual(self.run_judged("--dry-run")[0], 0)
        self.assertEqual(call("lint", self.src, "--deploy", "--workspace", self.ws)[0], 0)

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

    def test_rollback_refuses_files_that_changed_since_the_deploy(self):
        first, _ = self.two_deploys()
        pathlib.Path(first["copy"]).write_text("#!/bin/sh\nexit 0\n")
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("no longer match", res["error"])
        self.assertEqual(len(self.log()), 2)

    def test_rollback_refuses_a_changed_installed_checker_or_pin_file(self):
        first, _ = self.two_deploys()
        installed = pathlib.Path(first["installed"])
        original = installed.read_bytes()
        installed.write_text("#!/bin/sh\nexit 0\n")
        self.assertEqual(call("rollback", self.src, "--yes", "--workspace", self.ws)[0], 1)
        installed.write_bytes(original)
        pathlib.Path(first["pin"]).write_text("{}")
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual((code, "no longer match" in res["error"]), (1, True))

    def test_the_pin_is_the_profiles_so_another_pack_cannot_be_rolled_back_or_switched_off_here(self):
        self.assertEqual(self.deploy("--yes")[0], 0)
        code, res = call("init", "--deals", TRADES, "--workspace", self.ws, "--pack-id", "other")
        other_src = pathlib.Path(res["pack"])
        self.assertEqual(call("publish", other_src, "--deploy", "--authorship", "human", "--yes", "--workspace", self.ws)[0], 0)
        code, res = call("switch-off", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("has other in force", res["error"])
        self.assertEqual(call("switch-off", other_src, "--yes", "--workspace", self.ws)[0], 0)

    def test_rollback_and_switch_off_keep_the_packs_authorship(self):
        for version in ("0.1.0", "0.2.0"):
            self.edit_version(version)
            code, res = call("publish", self.src, "--deploy", "--authorship", "model", "--model", "m-1", "--yes",
                             "--workspace", self.ws)
            self.assertEqual(code, 0, res)
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(json.loads(pathlib.Path(res["record"]).read_text())["capsule"]["Developer"], "model")
        code, res = call("switch-off", self.src, "--yes", "--workspace", self.ws)
        capsule = json.loads(pathlib.Path(res["record"]).read_text())["capsule"]
        self.assertEqual((capsule["Developer"], capsule["Disposition"]["Approver"]), ("model", "human"))

    def test_an_empty_published_source_is_a_refusal_not_a_crash(self):
        first, _ = self.two_deploys()
        (self.ws / first["published"] / "pack-source.yaml").write_text("")
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual((code, "no longer match" in res["error"]), (1, True))

    def test_a_pin_changed_outside_terms_is_never_rolled_back_or_switched_off(self):
        self.two_deploys()
        pathlib.Path(os.environ["STUB_DOCTOR"]).write_text(json.dumps(
            {"profile": {"rules_checker": {"sha256": "f" * 64, "definition_digests": ["e" * 64]}}}))  # a plain install of another checker
        for verb in ("rollback", "switch-off"):
            code, res = call(verb, self.src, "--yes", "--workspace", self.ws)
            self.assertEqual(code, 1)
            self.assertIn("changed outside `terms`", res["error"])
        self.assertEqual(len(self.log()), 2)
        pathlib.Path(os.environ["STUB_DOCTOR"]).unlink()  # nothing pinned at all
        self.assertEqual(call("switch-off", self.src, "--yes", "--workspace", self.ws)[0], 1)

    def test_a_pin_with_extra_digests_is_not_the_deployed_one(self):
        self.two_deploys()
        doctor = pathlib.Path(os.environ["STUB_DOCTOR"])
        data = json.loads(doctor.read_text())
        data["profile"]["rules_checker"]["definition_digests"].append("e" * 64)
        doctor.write_text(json.dumps(data))
        self.assertEqual(call("switch-off", self.src, "--yes", "--workspace", self.ws)[0], 1)

    def test_a_single_deploy_has_nothing_to_roll_back_to(self):
        self.assertEqual(self.deploy("--yes")[0], 0)
        code, res = call("rollback", self.src, "--yes", "--workspace", self.ws)
        self.assertEqual(code, 1)
        self.assertIn("no earlier deployed digest", res["error"])

    def test_switch_off_clears_the_pin_and_leaves_a_record_the_earlier_one_survives(self):
        self.assertEqual(self.deploy("--yes")[0], 0)
        deploy_record = self.ws.resolve() / "published" / "stickers" / self.log()[0]["record"]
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
        self.assertIn("nothing is in force", res["error"])
        self.assertEqual(call("rollback", self.src, "--yes", "--workspace", self.ws)[0], 1)  # off: nothing in force


class RealSeal(unittest.TestCase):
    """The record is a real capsule: sealed by the installed capsulectl with a profile's own key, and verified
    offline from the file. Skipped when capsulectl is not installed."""

    def test_a_sealed_decision_verifies_offline(self):
        real = shutil.which("capsulectl")
        if not real:
            self.skipTest("capsulectl is not installed")
        with tempfile.TemporaryDirectory() as tmp, unittest.mock.patch.dict(os.environ):
            os.environ.update(HOME=tmp, XDG_CONFIG_HOME=f"{tmp}/c", XDG_DATA_HOME=f"{tmp}/d")
            run = lambda *a: subprocess.run([real, *a], capture_output=True, text=True, stdin=subprocess.DEVNULL)  # noqa: E731
            seed = f"{tmp}/k.seed"
            made = run("key", "generate", "-o", seed)
            self.assertEqual(made.returncode, 0)
            public = json.loads(made.stdout)["public_key"]
            self.assertEqual(run("profile", "create", "--name", "t", "--type", "jsonl", "--jsonl-path", f"{tmp}/jl",
                                 "--signing-key-file", seed, "--operator", "terms").returncode, 0)
            self.assertEqual(run("profile", "update", "--profile", "t", "--trusted-key", public).returncode, 0)
            digest = "0" * 63 + "1"
            capsule_id, raw = terms.seal("t", terms.decision("deploy", "p", digest, "human", [("pack_digest", digest)],
                                                             "2026-12-20T00:00:00Z"), {"Provider": "x", "ModelID": "m"})
            path = pathlib.Path(tmp, "record.json")
            path.write_bytes(raw)
            checked = run("verify", "--profile", "t", "--capsule", str(path))
            self.assertEqual(checked.returncode, 0, checked.stdout + checked.stderr)
            self.assertIn(capsule_id, json.loads(raw)["capsule_id"])


if __name__ == "__main__":
    unittest.main()
