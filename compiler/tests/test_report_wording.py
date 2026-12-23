"""report.sh --wording and the committed settlement wording pack (evidencebook-skills#102).

Three groups. (1) compiler/wording_pack.py asks capsulectl's `book report check-wording` (a stub here for the
call shape, the real binary where one has the verb) and refuses what it refuses. (2) report.sh passes the pack to
`book report build` on each path, adds the contract-report/v1 opt-in only on the
evaluator path, and refuses a bad pack before anything is written to the book.
(3) The committed pack covers every row of packs/inference-deals and says
nothing the viewer locks. What the page then SHOWS is checked in a real browser
by judge/tests/fresh_env_deals.sh, which needs a capsulectl-book carrying --wording.
"""
import hashlib
import json
import os
import pathlib
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
import wire_presentation  # noqa: E402
import wording_pack  # noqa: E402

BASH = shutil.which("bash")
PACK = ROOT / "compiler" / "wording" / "inference-deals-settlement-en.json"
PACK_DIGEST = ROOT / "compiler" / "wording" / "inference-deals-settlement-en.sha256"
COMPILED = ROOT / "packs" / "inference-deals" / "compiled" / "compiled.json"

STUB_EVALUATOR = r'''#!/usr/bin/env python3
import json, pathlib, sys
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2] / "judge"))
from result_v0 import build_result_v0_for_day
argv = sys.argv[1:]
out = pathlib.Path(argv[argv.index("--out") + 1])
out.mkdir(parents=True, exist_ok=True)
doc = build_result_v0_for_day("day:2026-10-01", [("case-1", {"c1": "met"}, {"c1": ["ab" * 32]}, {"c1": "judged"})],
                              "2026-10-01T23:59:59Z", ("c1",), "stub-pack@1")
(out / "result-v0-2026-10-01.json").write_text(json.dumps(doc))
'''

# Records the argv of `book report build` and the bundle it was handed, and writes a
# bundle with no extensions, the way `disclose` does for a pack with no presentation.json.
STUB_CAPSULECTL = r'''#!/usr/bin/env python3
import json, os, shutil, sys
argv = sys.argv[1:]
def opt(name):
    return argv[argv.index(name) + 1]
cap = os.environ["STUB_CAPTURE"]
with open(os.path.join(cap, "calls.log"), "a") as f:
    f.write(json.dumps(argv) + "\n")
if argv[:3] == ["book", "report", "check-wording"]:
    import hashlib
    if os.environ.get("STUB_WARNING"):  # the core's warnings go to stderr beside the JSON answer
        print(os.environ["STUB_WARNING"], file=sys.stderr)
    try:
        got = hashlib.sha256(open(opt("--wording"), "rb").read()).hexdigest()
    except OSError as e:
        sys.exit(f"capsulectl: {e}")
    if got != opt("--wording-digest"):
        sys.exit("capsulectl-book: --wording wording pack bytes do not hash to its wording_sha256")
    print(json.dumps({"spec_version": "capsule-cli-result/v1", "wording_sha256": got, "entries": 1}))
elif argv[:3] == ["book", "result", "build"]:
    shutil.copy(opt("--result"), opt("--out"))
    print(json.dumps({"record_id": "rec-1"}))
elif argv[:3] == ["book", "case", "list"]:
    print(json.dumps({"cases": []}))  # a profile with no case shelf, as capsulectl answers
elif argv[:3] == ["cll", "checkpoint", "create"]:
    print("{}")
elif argv[:1] == ["disclose"]:
    json.dump({"records": [], "completeness_certificate": {"memberships": {}}}, open(opt("--out"), "w"))
elif argv[:3] == ["book", "report", "build"]:
    shutil.copy(opt("--bundle"), os.path.join(cap, "built-bundle.json"))
    open(opt("--out"), "w").write("<html></html>")
    print("{}")
else:
    sys.exit("stub capsulectl: unexpected call " + " ".join(argv))
'''


def _exe(path, text):
    path.write_text(text)
    path.chmod(path.stat().st_mode | stat.S_IXUSR)


def _sha(path):
    return hashlib.sha256(pathlib.Path(path).read_bytes()).hexdigest()


def real_capsulectl():
    """The capsulectl the real-binary tests ask ($CAPSULECTL, else PATH), or None when it lacks check-wording
    (judged through the selected dispatcher, not through PATH alone: CI hands its build in through CAPSULECTL)."""
    binary = wording_pack.selected_capsulectl()
    try:
        proc = subprocess.run([binary, *wording_pack.VERB, "--help"], capture_output=True, text=True, timeout=60,
                              stdin=subprocess.DEVNULL)
    except OSError:
        return None
    return binary if proc.returncode == 0 and "--wording-digest" in proc.stdout else None


class WordingPackCheck(unittest.TestCase):
    """check() runs capsulectl's verb and relays its answer; the stub stands in for the binary."""

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-wording-pack-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        self.ctl = self.tmp / "capsulectl"
        _exe(self.ctl, STUB_CAPSULECTL)
        self.capture = self.tmp / "capture"
        self.capture.mkdir()
        env = mock.patch.dict(os.environ, {"STUB_CAPTURE": str(self.capture)})
        env.start()
        self.addCleanup(env.stop)

    def write(self, doc):
        path = self.tmp / "pack.json"
        path.write_text(doc if isinstance(doc, str) else json.dumps(doc))
        return path

    def good(self):
        return {"wording_pack_version": "aac.wording-pack/v0", "id": "x/v0", "locale": "en",
                "entries": {"report.title": "T"}}

    def calls(self):
        log = self.capture / "calls.log"
        return [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []

    def test_a_good_pack_passes_through_the_verb_and_is_returned_parsed(self):
        path = self.write(self.good())
        self.assertEqual(wording_pack.check(path, _sha(path), str(self.ctl))["id"], "x/v0")
        (call,) = self.calls()
        self.assertEqual(call[:3], ["book", "report", "check-wording"])
        self.assertEqual(call[call.index("--wording-digest") + 1], _sha(path))

    def test_a_digest_that_does_not_match_is_the_verbs_refusal_relayed(self):
        path = self.write(self.good())
        with self.assertRaisesRegex(wording_pack.PackError, "do not hash to its wording_sha256"):
            wording_pack.check(path, "0" * 64, str(self.ctl))

    def test_the_capsulectl_is_the_argument_then_the_environment_then_path(self):
        self.assertEqual(wording_pack.selected_capsulectl("a"), "a")
        with mock.patch.dict(os.environ, {"CAPSULECTL": "b"}):
            self.assertEqual(wording_pack.selected_capsulectl(), "b")
            self.assertEqual(wording_pack.selected_capsulectl("a"), "a")
        with mock.patch.dict(os.environ):
            os.environ.pop("CAPSULECTL", None)
            self.assertEqual(wording_pack.selected_capsulectl(), "capsulectl")

    def test_a_missing_capsulectl_is_a_pack_error_naming_it(self):
        path = self.write(self.good())
        with self.assertRaisesRegex(wording_pack.PackError, "cannot run .*no-such-capsulectl"):
            wording_pack.check(path, _sha(path), str(self.tmp / "no-such-capsulectl"))

    def test_a_capsulectl_that_has_no_verb_is_refused_even_when_it_exits_zero(self):
        # an older plugin prints its parent's help and exits 0
        old = self.tmp / "old-capsulectl"
        _exe(old, "#!/bin/sh\necho 'Usage: capsulectl book report [command]'\n")
        path = self.write(self.good())
        with self.assertRaisesRegex(wording_pack.PackError, "has no `capsulectl book report check-wording`"):
            wording_pack.check(path, _sha(path), str(old))

    def test_a_pack_that_cannot_be_read_is_a_pack_error(self):
        with self.assertRaisesRegex(wording_pack.PackError, "cannot read the wording pack"):
            wording_pack.check(self.tmp / "nope.json", "0" * 64, str(self.ctl))
        self.assertEqual(self.calls(), [], "the verb is not asked about a file that is not there")

    def test_the_pack_returned_is_the_one_the_verb_checked(self):
        # a verb that replaces the file while it runs: the caller still gets the bytes that were checked
        path = self.write(self.good())
        racing = self.tmp / "racing-capsulectl"
        _exe(racing, STUB_ANSWERING.replace("PRE", f"open({str(path)!r}, 'w').write('{{}}')"))
        pack = wording_pack.check(path, _sha(path), str(racing))
        self.assertEqual(pack["id"], "x/v0")

    def test_no_room_for_the_checked_copy_is_a_pack_error_and_does_not_blame_capsulectl(self):
        path = self.write(self.good())
        disk_full = OSError(28, "No space left on device")
        with mock.patch.object(wording_pack.tempfile, "TemporaryDirectory", side_effect=disk_full):
            with self.assertRaisesRegex(wording_pack.PackError, "cannot make room.*No space left") as ctx:
                wording_pack.check(path, _sha(path), str(self.ctl))
        self.assertNotIn("put a capsulectl", str(ctx.exception))
        with mock.patch.object(pathlib.Path, "write_bytes", side_effect=disk_full):
            with self.assertRaisesRegex(wording_pack.PackError, "cannot write a copy.*No space left") as ctx:
                wording_pack.check(path, _sha(path), str(self.ctl))
        self.assertNotIn("put a capsulectl", str(ctx.exception))

    def test_the_same_bytes_are_asked_once(self):
        pack = self.good()
        pack["id"] = "memo/v0"
        path = self.write(pack)
        wording_pack.check(path, _sha(path), str(self.ctl))
        wording_pack.check(path, _sha(path), str(self.ctl))
        self.assertEqual(len(self.calls()), 1)

    def test_text_the_verb_accepts_but_that_is_not_json_is_a_pack_error_not_a_traceback(self):
        path = self.write("not json")
        accepting = self.tmp / "accepting-capsulectl"
        _exe(accepting, STUB_ANSWERING.replace("PRE", "pass"))
        with self.assertRaisesRegex(wording_pack.PackError, "not JSON"):
            wording_pack.check(path, _sha(path), str(accepting))


# A verb that runs PRE (its statement), then answers for the digest it was given.
STUB_ANSWERING = r'''#!/usr/bin/env python3
import json, sys
argv = sys.argv[1:]
PRE
print(json.dumps({"wording_sha256": argv[argv.index("--wording-digest") + 1]}))
'''


@unittest.skipIf(real_capsulectl() is None,
                 "no capsulectl with `book report check-wording` ($CAPSULECTL, else PATH); CI runs these, never skipped")
class RealCapsulectlWording(unittest.TestCase):
    """The pack check is capsulectl's own, so a refusal is the viewer's: one pack it refuses, one it accepts."""

    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-wording-real-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)

    def check(self, doc):
        path = self.tmp / "pack.json"
        path.write_text(json.dumps(doc))
        return wording_pack.check(path, _sha(path))

    def good(self):
        return {"wording_pack_version": "aac.wording-pack/v0", "id": "x/v0", "locale": "en",
                "entries": {"report.title": "T"}}

    def test_a_good_pack_is_accepted(self):
        self.assertEqual(self.check(self.good())["id"], "x/v0")

    def test_an_empty_id_is_refused(self):  # capsule-viewer#1386
        pack = self.good()
        pack["id"] = ""
        with self.assertRaises(wording_pack.PackError):
            self.check(pack)

    def test_an_invisible_character_in_an_entry_is_refused(self):
        pack = self.good()
        pack["entries"]["report.title"] = "T\u200bU"
        with self.assertRaises(wording_pack.PackError):
            self.check(pack)

    def test_a_key_the_report_views_do_not_read_is_refused(self):  # evidencebook#1821
        pack = self.good()
        pack["entries"] = {"calendar.activty.other": "{n} sessions"}
        with self.assertRaises(wording_pack.PackError):
            self.check(pack)


class CommittedSettlementPack(unittest.TestCase):
    pack = json.loads(PACK.read_text())
    compiled = json.loads(COMPILED.read_text())

    def test_its_digest_is_the_one_committed_beside_it(self):
        self.assertEqual(PACK_DIGEST.read_text().strip(), _sha(PACK))

    @unittest.skipIf(real_capsulectl() is None, "no capsulectl with `book report check-wording`; CI runs this, never skipped")
    def test_capsulectl_accepts_it(self):
        wording_pack.check(PACK, PACK_DIGEST.read_text().strip())

    def test_it_names_every_row_and_group_of_the_pack_and_no_other(self):
        entries = self.pack["entries"]
        clause_ids = [c["id"] for c in self.compiled["clauses"]]
        # The viewer groups a row by the part of its requirement_ref before the first dot.
        groups = {c["id"].split(".", 1)[0] for c in self.compiled["clauses"]}
        for cid in clause_ids:
            for part in ("label", "detail", "not_evaluable"):
                self.assertIn(f"row.{cid}.{part}", entries)
        for group in groups:
            self.assertIn(f"group.{group}.title", entries)
        # row.<ref>.<part>, or row.<ref>.reason.<code> (capsule-viewer contract-report-module-v1 section 3)
        rows = {k[len("row."):].split(".reason.")[0] if ".reason." in k else k[len("row."):].rsplit(".", 1)[0]
                for k in entries if k.startswith("row.")}
        self.assertEqual(rows, set(clause_ids), "a row key for a clause the pack does not have shows nowhere")

    def test_it_words_every_reason_the_evaluator_can_write_on_a_row(self):
        # AAC evidence-result-v0 section 4.4's four registered tokens: a capsule token can sit on any
        # row (the deal is not judged); a counterparty-leg token only on a row with a grade, which
        # is every row but the model row (judge_deal gives that row no grade_extras).
        entries = self.pack["entries"]
        capsule = ("capsule_signature_did_not_verify", "capsule_signer_not_trusted")
        leg = ("counterparty_leg_signature_did_not_verify", "counterparty_leg_signer_not_trusted")
        for cid in (c["id"] for c in self.compiled["clauses"]):
            for token in capsule + (leg if cid != "come_through.served_named_model" else ()):
                self.assertIn(f"row.{cid}.reason.{token}", entries)
        reasons = {k.rsplit(".", 1)[1] for k in entries if ".reason." in k}
        self.assertEqual(reasons, set(capsule + leg), "a reason word for a token AAC does not register")
        for k, v in entries.items():
            if ".reason." not in k:
                continue
            # Sherlock2's tailoring (Buzz 0d45230a): a capsule reason says what became of the row, a leg
            # reason names the record and the grade the buyer sees beside it, and both say "this report".
            if k.rsplit(".", 1)[1] in leg:
                self.assertIn("so this row stays self-attested", v)
                self.assertIn("record", v)
            else:
                self.assertIn("so this row can't be judged", v)
            if k.endswith("_not_trusted"):
                self.assertIn("outside the keys this report trusts", v)
                self.assertIn("not a sign of tampering", v)
            self.assertNotIn("producer", v)

    def test_it_keeps_clear_of_what_the_viewer_locks(self):
        # grade, status, sufficiency and requirement_tier words state what the sealed claim says
        # about its own evidence; a pack that rewords one is dropped whole by the page and the page
        # still seals and checks, so nothing but this test would notice.
        locked = ("grade.", "status.", "sufficiency.", "requirement_tier.", "core.", "front.", "card.mark.")
        self.assertEqual([k for k in self.pack["entries"] if k.startswith(locked)], [])

    def test_every_verdict_word_is_its_own(self):
        words = {k: v for k, v in self.pack["entries"].items() if k.startswith("verdict.")}
        self.assertEqual(sorted(words), ["verdict.met", "verdict.not_evaluable", "verdict.not_met", "verdict.out_of_scope"])
        self.assertEqual(len({v.lower() for v in words.values()}), len(words))

    def test_it_has_no_score_percentage_or_grade_letter(self):
        # the reason words say why a grade stayed where it is ("does not raise the grade"); they name
        # no grade level, so "grade " is checked outside them
        text = " ".join(v for k, v in self.pack["entries"].items() if ".reason." not in k).lower()
        for word in ("%", "percent", "score", "grade ", "rating", "rated"):
            self.assertNotIn(word, text)
        reasons = " ".join(v for k, v in self.pack["entries"].items() if ".reason." in k).lower()
        for word in ("%", "percent", "score", "rating", "rated"):
            self.assertNotIn(word, reasons)

    def test_a_row_label_does_not_promise_more_than_the_evaluator_checks(self):
        entries = self.pack["entries"]
        self.assertIn("a referee's ruling", entries["row.come_through.served_named_model.label"])
        self.assertIn("referee", entries["row.come_through.served_named_model.detail"])
        self.assertIn("does not show that the answer was good", entries["row.come_through.served_as_agreed.detail"])
        self.assertIn("which no one else has checked", entries["row.come_through.served_named_model.detail"])

    def test_an_undecided_row_says_why_a_deal_can_be_undecided(self):
        # #187: a record whose signature fails, or whose signer is not trusted, makes the deal
        # undecided; the page must not blame the records' content, nor call it tampering.
        entries = self.pack["entries"]
        for cid in (c["id"] for c in self.compiled["clauses"]):
            note = entries[f"row.{cid}.not_evaluable"]
            self.assertIn("signature did not verify", note)
            self.assertIn("not a sign of tampering", note)
        self.assertIn("not a sign of tampering", entries["report.summary"])

    def test_it_uses_no_placeholder(self):
        # A row word has no slot the page could fill, and a stray {x} would show as text.
        self.assertFalse([k for k, v in self.pack["entries"].items() if "{" in v or "}" in v])


class OptIn(unittest.TestCase):
    def test_it_adds_only_the_empty_contract_report_block(self):
        bundle = {"records": [], "extensions": {"other/v1": {"a": 1}}}
        wired = wire_presentation.opt_in(bundle)
        self.assertEqual(wired["extensions"], {"other/v1": {"a": 1}, "contract-report/v1": {}})
        self.assertNotIn("contract-report/v1", bundle["extensions"], "the input is not modified")

    def test_a_bundle_with_no_extensions_gets_one(self):
        self.assertEqual(wire_presentation.opt_in({"records": []})["extensions"], {"contract-report/v1": {}})

    def test_one_that_already_has_it_is_refused_not_overwritten(self):
        with self.assertRaises(wire_presentation.WireError):
            wire_presentation.opt_in({"extensions": {"contract-report/v1": {}}})

    def test_a_bundle_that_is_not_an_object_is_refused(self):
        with self.assertRaises(wire_presentation.WireError):
            wire_presentation.opt_in([])


@unittest.skipIf(BASH is None or shutil.which("jq") is None, "needs bash and jq")
class ReportShWording(unittest.TestCase):
    def setUp(self):
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="test-report-wording-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)
        for _d in ("compiler", "judge", "wording"):
            shutil.copytree(ROOT / _d, self.tmp / _d, ignore=shutil.ignore_patterns("tests", "__pycache__"))
        _exe(self.tmp / "compiler" / "evaluators" / "stub_eval.py", STUB_EVALUATOR)
        self.ctl = self.tmp / "capsulectl"
        _exe(self.ctl, STUB_CAPSULECTL)
        self.capture = self.tmp / "capture"
        self.capture.mkdir()
        self.spec = self.tmp / "eval.json"
        self.spec.write_text(json.dumps({"contract": "stub-pack", "clauses": [{"id": "c1"}], "evaluator": "stub_eval",
                                         "presentation": {"card": "settlement"}}))

    def run_report(self, *args, spec=None, ctl=None):
        env = dict(os.environ)
        env.update({"STUB_CAPTURE": str(self.capture),
                    "PATH": f"{pathlib.Path(sys.executable).parent}{os.pathsep}{env.get('PATH', '')}"})
        cmd = [BASH, str(self.tmp / "judge" / "report.sh"), "--spec", str(spec or self.spec), "--profile", "p",
               "--date", "2026-10-01", "--out", str(self.tmp / "report.html"), "--capsulectl", str(ctl or self.ctl),
               "--work", str(self.tmp / "work"), *args]
        return subprocess.run(cmd, capture_output=True, text=True, env=env, timeout=120)

    def build_argv(self):
        calls = [json.loads(line) for line in (self.capture / "calls.log").read_text().splitlines()]
        builds = [c for c in calls if c[:3] == ["book", "report", "build"]]
        self.assertEqual(len(builds), 1)
        return builds[0]

    def built_extensions(self):
        return json.loads((self.capture / "built-bundle.json").read_text()).get("extensions", {})

    def only_wording_checks(self):
        """The capsulectl calls the run made, all of them the pack check: nothing was written to the book."""
        log = self.capture / "calls.log"
        calls = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
        self.assertTrue(all(c[:3] == ["book", "report", "check-wording"] for c in calls), calls)
        return "nothing but the check reached capsulectl"

    def digest_args(self):
        return ["--wording", str(PACK), "--wording-digest", _sha(PACK)]

    def test_a_warning_the_core_prints_is_shown_and_not_read_as_the_answer(self):
        warning = "capsulectl: warning: capsulectl-book is built for capsulectl 0.1.0-dev, this capsulectl is v0.1.24"
        with mock.patch.dict(os.environ, {"STUB_WARNING": warning}):
            proc = self.run_report(*self.digest_args())
        self.assertNotIn("needs a capsulectl that has", proc.stderr)
        self.assertIn(warning, proc.stderr)
        argv = self.build_argv()
        self.assertEqual(argv[argv.index("--wording-digest") + 1], _sha(PACK))

    def test_a_plugin_without_the_verb_beside_a_warning_still_gets_both_messages(self):
        old = self.tmp / "old-capsulectl"
        _exe(old, "#!/bin/sh\necho 'capsulectl: warning: capsulectl-book is built for another release' >&2\n"
                  "echo 'Usage: capsulectl book report [command]'\n")
        proc = self.run_report(*self.digest_args(), ctl=old)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertIn("warning: capsulectl-book is built for another release", proc.stderr)
        self.assertIn("needs a capsulectl that has 'book report check-wording'", proc.stderr)

    def test_the_evaluator_path_passes_the_pack_and_opts_into_the_contract_report(self):
        proc = self.run_report(*self.digest_args())
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        argv = self.build_argv()
        self.assertEqual(argv[argv.index("--wording") + 1], str(PACK))
        self.assertEqual(argv[argv.index("--wording-digest") + 1], _sha(PACK))
        self.assertEqual(self.built_extensions(), {"contract-report/v1": {}})

    def test_a_correctly_digested_pack_that_overrides_one_of_the_four_words_is_refused_before_any_build(self):
        # The shared base layer owns the four words (evidencebook#1725); capsulectl accepts the bytes, report.sh still refuses.
        pack = json.loads(PACK.read_text())
        pack["entries"]["verdict.not_evaluable"] = "Couldn't tell"
        bad = self.tmp / "override.json"
        bad.write_text(json.dumps(pack))
        proc = self.run_report("--wording", str(bad), "--wording-digest", _sha(bad))
        self.assertEqual(proc.returncode, 2, proc.stderr + proc.stdout)
        self.assertIn("verdict.not_evaluable", proc.stderr)
        self.assertIn("nothing was written", proc.stderr)
        self.only_wording_checks()

    def test_without_the_pack_the_evaluator_page_is_unchanged(self):
        proc = self.run_report()
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        argv = self.build_argv()
        self.assertNotIn("--wording", argv)
        self.assertNotIn("--wording-digest", argv)
        self.assertEqual(self.built_extensions(), {})

    def test_seal_and_wording_together_reach_the_same_build(self):
        # The stub has no `report check`, so the run stops there; what matters is the one build call.
        self.run_report("--seal", *self.digest_args())
        argv = self.build_argv()
        self.assertIn("--seal", argv)
        self.assertEqual(argv[argv.index("--wording-digest") + 1], _sha(PACK))

    @unittest.skipUnless(os.path.exists("/bin/bash"), "no system bash")
    def test_the_flag_paths_run_under_the_system_bash(self):
        # macOS's /bin/bash is 3.2, where an empty array under `set -u` and `mapfile` break.
        for case in ([], self.digest_args()):
            shutil.rmtree(self.capture); self.capture.mkdir()
            (self.tmp / "r.html").unlink(missing_ok=True)  # each run starts with no page at --out (#916)
            env = dict(os.environ, STUB_CAPTURE=str(self.capture),
                       PATH=f"{pathlib.Path(sys.executable).parent}{os.pathsep}{os.environ.get('PATH', '')}")
            proc = subprocess.run(["/bin/bash", str(self.tmp / "judge" / "report.sh"), "--spec", str(self.spec),
                                   "--profile", "p", "--date", "2026-10-01", "--out", str(self.tmp / "r.html"),
                                   "--capsulectl", str(self.ctl), "--work", str(self.tmp / "w3"), *case],
                                  capture_output=True, text=True, env=env, timeout=120)
            self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
            self.assertEqual("--wording" in self.build_argv(), bool(case))

    def test_the_two_flags_come_together(self):
        for args in (["--wording", str(PACK)], ["--wording-digest", _sha(PACK)]):
            proc = self.run_report(*args)
            self.assertEqual(proc.returncode, 2, proc.stderr)
            self.assertIn("come together", proc.stderr)
            self.assertFalse((self.capture / "calls.log").exists())

    def test_a_wrong_digest_stops_the_run_before_anything_is_written_to_the_book(self):
        proc = self.run_report("--wording", str(PACK), "--wording-digest", "0" * 64)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertIn("do not hash", proc.stderr)
        self.assertEqual(self.only_wording_checks(), "nothing but the check reached capsulectl")

    def test_a_wrong_digest_with_seal_still_removes_an_earlier_page(self):
        # report.sh's own contract: a failed --seal run leaves no page at --out.
        out = self.tmp / "report.html"
        out.write_text("<html>an earlier page</html>")
        proc = self.run_report("--seal", "--wording", str(PACK), "--wording-digest", "0" * 64)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertFalse(out.exists())

    def test_a_missing_pack_stops_the_run_the_same_way(self):
        proc = self.run_report("--wording", str(self.tmp / "nope.json"), "--wording-digest", "0" * 64)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertEqual(self.only_wording_checks(), "nothing but the check reached capsulectl")

    def test_a_capsulectl_without_the_verb_stops_the_run_before_anything_is_written(self):
        old = self.tmp / "old-capsulectl"
        _exe(old, "#!/bin/sh\necho 'Usage: capsulectl book report [command]'\n")
        env = dict(os.environ, PATH=f"{pathlib.Path(sys.executable).parent}{os.pathsep}{os.environ.get('PATH', '')}")
        proc = subprocess.run([BASH, str(self.tmp / "judge" / "report.sh"), "--spec", str(self.spec), "--profile", "p",
                               "--date", "2026-10-01", "--out", str(self.tmp / "o.html"), "--capsulectl", str(old),
                               "--work", str(self.tmp / "w"), *self.digest_args()],
                              capture_output=True, text=True, env=env, timeout=120)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertIn("needs a capsulectl that has 'book report check-wording'", proc.stderr)
        self.assertFalse((self.tmp / "o.html").exists())

    def pack_dir_with_wording(self):
        """A judged pack's compiled folder: compiled.json, presentation.json and the wording pack beside them."""
        folder = self.tmp / "pack" / "compiled"
        folder.mkdir(parents=True)
        (folder / "compiled.json").write_text(json.dumps({"contract": "stub-pack", "clauses": [{"id": "c1"}],
                                                          "judge": {"model_id": "jev-1.13.0"}}))
        (folder / "presentation.json").write_text(json.dumps({"contract-report/v1": {}}))
        shutil.copy(PACK, folder / "wording.en.json")
        (folder / "wording.en.sha256").write_text(_sha(PACK) + "\n")
        return folder

    def test_the_packs_own_wording_is_checked_before_the_run_directory_exists(self):
        old = self.tmp / "old-capsulectl"
        _exe(old, "#!/bin/sh\necho 'Usage: capsulectl book report [command]'\n")
        folder = self.pack_dir_with_wording()
        work = self.tmp / "own-work"
        env = dict(os.environ, PATH=f"{pathlib.Path(sys.executable).parent}{os.pathsep}{os.environ.get('PATH', '')}")
        proc = subprocess.run([BASH, str(self.tmp / "judge" / "report.sh"), "--spec", str(folder / "compiled.json"),
                               "--profile", "p", "--date", "2026-10-01", "--out", str(self.tmp / "o.html"),
                               "--capsulectl", str(old), "--work", str(work)],
                              capture_output=True, text=True, env=env, timeout=120)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertIn("needs a capsulectl that has 'book report check-wording'", proc.stderr)
        self.assertFalse(work.exists(), "no run directory, no last-run link: nothing was written")
        # the digest file the compiler writes ends in a newline, but one that does not is read the same way
        (folder / "wording.en.sha256").write_text(_sha(PACK))
        proc = subprocess.run([BASH, str(self.tmp / "judge" / "report.sh"), "--spec", str(folder / "compiled.json"),
                               "--profile", "p", "--date", "2026-10-01", "--out", str(self.tmp / "o.html"),
                               "--capsulectl", str(old), "--work", str(work)],
                              capture_output=True, text=True, env=env, timeout=120)
        self.assertEqual(proc.returncode, 2, proc.stderr)
        self.assertFalse(work.exists())

    def test_the_judged_path_passes_the_pack_through_and_adds_no_opt_in(self):
        spec = self.tmp / "judged.json"
        spec.write_text(json.dumps({"contract": "stub-pack", "clauses": [{"id": "c1"}],
                                    "judge": {"model_id": "jev-1.13.0"}}))
        _exe(self.tmp / "judge" / "run_daily.py", "#!/usr/bin/env python3\n")
        _exe(self.tmp / "judge" / "rollup_day.py", STUB_ROLLUP_DAY)
        proc = self.run_report(*self.digest_args(), spec=spec)
        self.assertEqual(proc.returncode, 0, proc.stderr + proc.stdout)
        argv = self.build_argv()
        self.assertEqual(argv[argv.index("--wording-digest") + 1], _sha(PACK))
        self.assertEqual(self.built_extensions(), {})


STUB_ROLLUP_DAY = r'''#!/usr/bin/env python3
import pathlib, sys, json
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from result_v0 import build_result_v0_for_day
argv = sys.argv[1:]
out = pathlib.Path(argv[argv.index("--out") + 1])
out.mkdir(parents=True, exist_ok=True)
doc = build_result_v0_for_day("day:2026-10-01", [("case-1", {"c1": "met"}, {"c1": ["ab" * 32]}, {"c1": "judged"})],
                              "2026-10-01T23:59:59Z", ("c1",), "stub-pack@1")
(out / "result-v0-2026-10-01.json").write_text(json.dumps(doc))
'''


if __name__ == "__main__":
    unittest.main()
