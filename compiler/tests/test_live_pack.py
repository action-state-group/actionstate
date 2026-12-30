"""`scope.kind: live` pack sources (compiler/live_pack.py): the required scope kind, a
rejected missing or unknown kind, row-naming errors, the contract a live pack compiles to,
and the projection reproducing capsule-engine's definition_digest.

The fixtures are capsule-engine's packs written as live pack sources:
go/packs/inference-0.1.0 and seller-0.1.6, whose digests are the
`engine_definition_digest` recorded in each pack's PROVENANCE.json there, and
the five other catalog packs (python/capsule_engine/packs/catalog/, #98), whose
digests are what capsule-engine main f88a6e6 computes for them
(`load_pack_dir(...).definition_digest()`). engine-fields-0.1.0 is a synthetic
pack carrying the fields none of those uses, pinned the same way.
"""
import copy
import datetime
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.path[:0] = [str(pathlib.Path(__file__).resolve().parents[2] / "compiler"), str(pathlib.Path(__file__).resolve().parents[2] / "judge")]

import yaml  # noqa: E402

import evidence_contract as ec  # noqa: E402
import live_pack  # noqa: E402
import pack_compile  # noqa: E402
from test_pack_compile import minimal_source  # noqa: E402

try:
    import jsonschema
except ImportError:
    jsonschema = None

REPO_ROOT = pathlib.Path(__file__).resolve().parents[2]
FIXTURES = REPO_ROOT / "vectors/skills/live-pack"
SCHEMA = REPO_ROOT / "vectors/skills/capsule-engine/evidence-contract-v0.json"
ENGINE_DIGESTS = {
    "inference-0.1.0": "b8410fcf29faa0c027012a76bd275d397e210b788a6aa64098e96c4cd09098ed",
    "seller-0.1.6": "5e112a7f5136e2193adb177605dfad10b7b0753a2de93ed72e446695b7acc56a",
    "airline-engagement-1.0.1": "ea74a099524b5f7a82047cc883e211a25ef230a29c34438e68bfac22c9169277",
    "payments-safety-1.0.0": "81278051db5ca3755956b7adeaea727d333d12a0c14c51c7e030f15ea8b9666f",
    "standard-vendor-1.0.1": "9ae420d59ebfb1f87ecd740c948be4d0df16cefac97d8640da24934302359ae2",
    # outcomes-only packs: rows copied from two EU AI Act packs capsule-engine retired (#710), pack ids
    # renamed, so these two digests are ours and no longer the engine's
    "outcomes-only-0.1.1": "0b3e69f7501a7deff6c885828557be78ebfc508a1feec1d0b9af91a6daaa3edf",
    "outcomes-only-clauses-0.1.0": "06549c14998bb4613769d717b9e377a01943885881c73c89c855a39ef0cecd33",
    # synthetic: every pack field no catalog pack uses
    "engine-fields-0.1.0": "c345c247c987538986a6c2a0911499258584fbc0abae82c2a7eeb7ddb0c3b3ae",
}


def load(name):
    return pack_compile.load_source((FIXTURES / name / "pack-source.yaml").read_text())


def base(name):
    """The fixture's directory, which its fold files are read relative to."""
    return FIXTURES / name


def capsulectl():
    # CAPSULECTL names the build the jobs made, with its plugins, and is used as given; a capsulectl found on PATH
    # counts only when it carries the contract plugin (one installed without it cannot run these tests)
    if os.environ.get("CAPSULECTL"):
        return os.environ["CAPSULECTL"]
    found = shutil.which("capsulectl")
    if found and subprocess.run([found, "contract", "--help"], capture_output=True).returncode == 0:
        return found
    return None


class ScopeKind(unittest.TestCase):
    def test_a_source_with_no_scope_is_refused(self):
        source = minimal_source()
        del source["scope"]
        self.assertEqual(pack_compile.validate_source(source),
                         ["scope is required: state scope.kind, one of ['live', 'after_the_fact', 'admission', 'deal', 'conduct', 'disclosure', 'negotiation']"])

    def test_the_compiler_cli_refuses_a_source_with_no_scope_and_writes_nothing(self):
        source = minimal_source()
        del source["scope"]
        with tempfile.TemporaryDirectory() as tmp:
            src = pathlib.Path(tmp) / "pack-source.yaml"
            src.write_text(yaml.safe_dump(source))
            out = pathlib.Path(tmp) / "compiled"
            run = subprocess.run([sys.executable, str(pathlib.Path(pack_compile.__file__)), "compile", str(src), "--out", str(out)],
                                 capture_output=True, text=True)
            self.assertNotEqual(run.returncode, 0)
            self.assertIn("scope is required", run.stdout + run.stderr)
            self.assertFalse(out.exists())

    def test_a_scope_with_no_kind_is_refused(self):
        source = minimal_source()
        source["scope"] = {}
        self.assertEqual(pack_compile.validate_source(source),
                         ["scope.kind is required: one of ['live', 'after_the_fact', 'admission', 'deal', 'conduct', 'disclosure', 'negotiation']"])

    def test_after_the_fact_is_stated_not_defaulted(self):
        source = minimal_source()
        self.assertEqual(source["scope"], {"kind": "after_the_fact"})
        self.assertEqual(live_pack.scope_kind(source), "after_the_fact")
        self.assertFalse(live_pack.is_live(source))
        self.assertEqual(pack_compile.validate_source(source), [])

    def test_an_unknown_kind_is_rejected(self):
        for scope in ({"kind": "hybrid"}, {"kind": None}, {}, "live", {"kind": "live", "extra": 1}):
            source = minimal_source()
            source["scope"] = scope
            issues = pack_compile.validate_source(source)
            self.assertTrue(issues, scope)
            self.assertTrue(all(i.startswith("scope") for i in issues), issues)
        source = minimal_source()
        source["scope"] = {"kind": "hybrid"}
        self.assertIn("scope.kind 'hybrid' must be one of ['live', 'after_the_fact', 'admission', 'deal', 'conduct', 'disclosure', 'negotiation']", pack_compile.validate_source(source))
        with self.assertRaises(ec.ContractError):
            ec.from_pack(source)


class LiveFixtures(unittest.TestCase):
    def test_fixtures_validate(self):
        for name in ENGINE_DIGESTS:
            self.assertEqual(pack_compile.validate_source(load(name), base(name)), [], name)

    def test_projection_reproduces_the_engine_definition_digest(self):
        for name, digest in ENGINE_DIGESTS.items():
            self.assertEqual(live_pack.project(load(name), base(name))["definition_digest"], digest, name)

    def test_the_digest_follows_what_the_engine_digests_and_not_what_it_does_not(self):
        base = load("inference-0.1.0")
        digest = live_pack.project(base)["definition_digest"]
        for edit in (lambda s: s["obligations"][0].update(statement="changed"),
                     lambda s: s["obligations"][0].update(default_disposition="ASK"),
                     lambda s: s["constraints"][0].update(digest="0" * 64),
                     lambda s: s.update(holds_integration="stubbed")):
            s = copy.deepcopy(base)
            edit(s)
            self.assertNotEqual(live_pack.project(s)["definition_digest"], digest)
        # not digested: the requirement tier
        s = copy.deepcopy(base)
        s["obligations"][0]["requirement_tier"] = "informational"
        self.assertEqual(live_pack.project(s)["definition_digest"], digest)

    def test_strings_are_digested_as_written(self):
        # capsule-engine keeps a folded `>` scalar's trailing newline in the digest
        text = (FIXTURES / "inference-0.1.0/pack-source.yaml").read_text()
        folded = text.replace("statement: >-\n      Checks the input", "statement: >\n      Checks the input", 1)
        self.assertNotEqual(folded, text)
        s = pack_compile.load_source(folded)
        self.assertTrue(s["obligations"][0]["statement"].endswith("\n"))
        self.assertNotEqual(live_pack.project(s)["definition_digest"], ENGINE_DIGESTS["inference-0.1.0"])

    def test_a_padded_kind_is_refused_not_stripped_into_live(self):
        text = (FIXTURES / "inference-0.1.0/pack-source.yaml").read_text().replace("\n  kind: live", '\n  kind: " live "', 1)
        s = pack_compile.load_source(text)
        self.assertEqual(pack_compile.validate_source(s), ["scope.kind ' live ' must be one of ['live', 'after_the_fact', 'admission', 'deal', 'conduct', 'disclosure', 'negotiation']"])

    def test_compile_is_byte_stable(self):
        a, b = load("seller-0.1.6"), load("seller-0.1.6")
        self.assertEqual(ec.to_bytes(ec.from_pack(a)), ec.to_bytes(ec.from_pack(b)))
        self.assertEqual(live_pack.projection_bytes(a), live_pack.projection_bytes(b))

    def test_contract_has_one_requirement_per_obligation(self):
        source = load("seller-0.1.6")
        contract = ec.from_pack(source)
        self.assertEqual((contract["id"], contract["version"]), ("asg/seller/0.1.6", "0.1.6"))
        self.assertEqual([r["id"] for r in contract["requirements"]], [o["id"] for o in source["obligations"]])
        self.assertEqual([r["statement"] for r in contract["requirements"]], [o["statement"] for o in source["obligations"]])
        self.assertTrue(all(r["tier"] == "must_have" and r["forward_verdict"] == "DETERMINISTIC"
                            for r in contract["requirements"]))

    @unittest.skipUnless(jsonschema, "jsonschema not installed (scripts/skills-requirements.txt)")
    def test_contracts_are_valid_against_the_pinned_schema(self):
        validator = jsonschema.Draft202012Validator(json.loads(SCHEMA.read_text()))
        for name in ENGINE_DIGESTS:
            self.assertEqual([e.message for e in validator.iter_errors(ec.from_pack(load(name), base(name)))], [], name)

    @unittest.skipUnless(capsulectl(), "capsulectl not available (set CAPSULECTL or put it on PATH)")
    def test_capsulectl_contract_validate_accepts_the_compiled_contracts(self):
        with tempfile.TemporaryDirectory() as tmp:
            for name in ENGINE_DIGESTS:
                out = pathlib.Path(tmp) / "contract.json"
                out.write_bytes(ec.to_bytes(ec.from_pack(load(name), base(name))))
                proc = subprocess.run([capsulectl(), "contract", "validate", str(out), "--schema", str(SCHEMA), "--json"],
                                      capture_output=True, text=True)
                self.assertEqual(proc.returncode, 0, f"{name}: {proc.stdout}{proc.stderr}")

    def test_declared_not_measured_obligation(self):
        s = load("inference-0.1.0")
        s["obligations"].append({"id": "r04-x", "statement": "Not measured yet.", "default_disposition": "ASK",
                                 "measurability": "declared_not_measured",
                                 "evidence_instrument": {"kind": "structured_field", "field": "peer_rate"}})
        self.assertEqual(pack_compile.validate_source(s), [])
        req = ec.from_pack(s)["requirements"][-1]
        self.assertEqual((req["measurability"], req["forward_verdict"]), ("declared_not_measured", "UNAVAILABLE-STATE-REQUIRED"))
        added = live_pack.canonical_definition(s)["obligations"][-1]
        self.assertEqual(added, {"id": "r04-x", "statement": "Not measured yet.", "default_disposition": "ASK",
                                 "measurability": "declared_not_measured",
                                 "evidence_instrument": {"kind": "structured_field", "field": "peer_rate"}})


LOADER = "capsule-engine packs validate: pack refused: "


class LoaderRefuses(unittest.TestCase):
    """The checks the engine's loader makes are its own (evidencebook#1790): what it refuses, the compiler
    reports as the one issue the loader printed."""

    def assertLoader(self, issues, *fragments):
        self.assertEqual(len(issues), 1, issues)
        self.assertTrue(issues[0].startswith(LOADER), issues)
        for fragment in fragments:
            self.assertIn(fragment, issues[0])


class LiveErrorsNameTheRow(LoaderRefuses):
    def issues(self, edit):
        s = load("inference-0.1.0")
        edit(s)
        return pack_compile.validate_source(s)

    def test_obligation_errors_name_the_row(self):
        self.assertEqual(self.issues(lambda s: s["obligations"][1].update(default_disposition="MAYBE")),
                         ["obligations[1] ('r02-counterparty-list').default_disposition 'MAYBE' must be one of "
                          "['DO', 'ASK', 'NEVER']"])
        self.assertLoader(self.issues(lambda s: s["obligations"][2].update(check="nope")),
                          "obligation_check_not_declared", "r03-same-purchase-twice", "'nope'")
        self.assertEqual(self.issues(lambda s: s["obligations"][0].update(statement="")),
                         ["obligations[0].statement must be a non-empty string"])

    def test_pack_id_version_and_closed_sets_follow_the_engine_loader(self):
        self.assertLoader(self.issues(lambda s: s.update(pack_id="Inference")), "invalid_pack_id_namespace")
        self.assertEqual(len(self.issues(lambda s: s.update(pack_version="9.9.9"))), 1)
        self.assertLoader(self.issues(lambda s: s.update(holds_integration="bogus")), "invalid_holds_integration")
        self.assertLoader(self.issues(lambda s: s.update(folds=[])), "'folds' is required")
        self.assertLoader(self.issues(lambda s: s.update(action_semantics=[])), "'action_semantics' is required")

    def test_a_missing_fact_and_what_it_only_records_compile(self):
        def edit(s):
            s["obligations"][1].update(default_disposition="ASK",  # a rule that refuses never only records
                                       missing_fact="ask", record_when_missing=["model_id"])
        s = load("inference-0.1.0")
        edit(s)
        self.assertEqual(pack_compile.validate_source(s), [])
        row = live_pack.canonical_definition(s)["obligations"][1]
        self.assertEqual((row["missing_fact"], row["record_when_missing"]), ("ask", ["model_id"]))

    def test_an_engine_that_ignores_missing_fact_is_not_a_pass(self):
        with tempfile.TemporaryDirectory() as tmp:
            old = pathlib.Path(tmp) / "capsule-engine"
            old.write_text('#!/bin/sh\necho \'{"kind": "live", "definition_digest": "%s"}\'\n' % ("0" * 64))
            old.chmod(0o700)
            s = load("inference-0.1.0")
            self.assertEqual(live_pack.loader_issues(s, engine=str(old)), [])
            s["obligations"][1].update(default_disposition="ASK", missing_fact="record")
            issues = live_pack.loader_issues(s, engine=str(old))
            self.assertEqual([type(i) for i in issues], [live_pack.EngineMissing], issues)
            self.assertIn("missing_fact", issues[0])

    def test_a_wrong_missing_fact_is_refused(self):
        for member in ({"missing_fact": "maybe"}, {"missing_fact": None}, {"record_when_missing": []},
                       {"record_when_missing": "model_id"}):
            issues = self.issues(lambda s: s["obligations"][1].update(member))
            self.assertEqual(len(issues), 1, (member, issues))
            self.assertIn(next(iter(member)), issues[0])

    def test_null_or_unknown_requirement_tier_is_refused(self):
        for tier in (None, "optional"):
            self.assertEqual(len(self.issues(lambda s: s["obligations"][0].update(requirement_tier=tier))), 1, tier)

    def test_duplicate_obligation_and_measured_with_instrument(self):
        self.assertLoader(self.issues(lambda s: s["obligations"][1].update(id="r01-rate-caps")),
                          "duplicate_obligation_id", "'r01-rate-caps'")
        issues = self.issues(lambda s: s["obligations"][0].update(evidence_instrument={"kind": "tool_call_name", "name": "x"}))
        self.assertLoader(issues, "r01-rate-caps", "also names an evidence_instrument")

    def test_constraint_fold_and_action_semantics_errors_name_the_row(self):
        self.assertLoader(self.issues(lambda s: s["constraints"][0].update(digest="ABC")),
                          "catalog_ref_digest_mismatch", "constraints[0] cites 'rate_cap/1.0.0'")
        self.assertLoader(self.issues(lambda s: s["folds"][0].pop("digest")), "folds[0].digest")
        self.assertLoader(self.issues(lambda s: s["action_semantics"][0].update(required_fields="target")),
                          "action_semantics['inference.purchase'].required_fields")

    def test_every_issue_is_reported_and_unknown_keys_are_refused(self):
        def edit(s):
            s["obligations"][0]["default_disposition"] = "X"
            s["constraints"][2]["digest"] = "y"
            s["outcome"] = []
        issues = self.issues(edit)  # what only the source shows is all reported; the loader is asked once it passes
        self.assertEqual(len(issues), 2, issues)
        self.assertIn("outcome is not a live pack field", issues)

JUDGE_PIN = {"model_id": "judge-1", "prompt_template_hash": "a" * 64, "schema_hash": "b" * 64,
             "input_refs": ["outgoing_content"], "model_hosting": "hosted"}


class EnginePackFields(LoaderRefuses):
    """The fields the five catalog packs brought in (#98): inline wickets, fold
    files, obligations with no disposition or a judge, outcomes, profiles,
    proposers and scope_census. Each is accepted, digested as the engine
    digests it, and refused when malformed."""

    def check(self, name, edit):
        s = load(name)
        edit(s)
        return pack_compile.validate_source(s, base(name)), s

    def digest(self, name, s):
        return live_pack.project(s, base(name))["definition_digest"]

    def test_an_inline_wicket_is_digested_from_its_definition(self):
        name = "payments-safety-1.0.0"
        issues, s = self.check(name, lambda s: s["constraints"][0]["config"]["caps_minor"].update({"money.transfer": 5}))
        self.assertEqual(issues, [])
        self.assertNotEqual(self.digest(name, s), ENGINE_DIGESTS[name])
        issues, s = self.check(name, lambda s: s["constraints"][1].update(semantics="Counts one dispatch per key."))
        self.assertEqual(issues, [])
        self.assertNotEqual(self.digest(name, s), ENGINE_DIGESTS[name])
        # scope is the pack's, not the wicket's: it moves the pack digest, not the wicket digest
        a = live_pack.canonical_definition(load(name), base(name))["constraints"][0]
        s = load(name)
        s["constraints"][0]["scope"] = ["developer", "action_class"]
        b = live_pack.canonical_definition(s, base(name))["constraints"][0]
        self.assertEqual((a["digest"], b["scope"]), (b["digest"], ["developer", "action_class"]))
        self.assertLoader(self.check(name, lambda s: s["constraints"][0].update(config=[]))[0],
                          "constraints[0]", "config must be a mapping")
        self.assertEqual(self.check(name, lambda s: s["constraints"][1].update(digest="0" * 64))[0],
                         ["constraints[1] ('payments_safety.dedupe/1.0.0').digest is not an inline constraint field"])

    def test_inline_selectors_decide_whether_an_obligation_names_one(self):
        name = "payments-safety-1.0.0"
        def gate(s):
            s["constraints"][1]["config"]["selectors"] = {"twice": {}}
        self.assertLoader(self.check(name, gate)[0], "no-duplicate-dispatch", "has selectors ['twice']")
        self.assertEqual(self.check(name, lambda s: (gate(s), s["obligations"][1].update(selector="twice")))[0], [])
        self.assertLoader(self.check(name, lambda s: s["obligations"][1].update(selector="twice"))[0],
                          "no-duplicate-dispatch", "has no selectors")

    def test_a_fold_file_is_read_relative_to_the_source(self):
        name = "payments-safety-1.0.0"
        with tempfile.TemporaryDirectory() as tmp:
            shutil.copytree(base(name), tmp, dirs_exist_ok=True)
            fold = pathlib.Path(tmp) / "folds/spend_weekly.yaml"
            s = load(name)
            self.assertEqual(live_pack.project(s, tmp)["definition_digest"], ENGINE_DIGESTS[name])
            fold.write_text(fold.read_text().replace("duration: 7d", "duration: 8d"))
            self.assertEqual(pack_compile.validate_source(s, tmp), [])
            self.assertNotEqual(live_pack.project(s, tmp)["definition_digest"], ENGINE_DIGESTS[name])
            # derivation_class is not in the engine's fold digest
            fold.write_text(fold.read_text().replace("duration: 8d", "duration: 7d") + "derivation_class: deterministic\n")
            self.assertEqual(live_pack.project(s, tmp)["definition_digest"], ENGINE_DIGESTS[name])
            fold.write_text(fold.read_text().replace("reducer: sum", "reducer: distinct_count"))
            self.assertLoader(pack_compile.validate_source(s, tmp), "folds/spend_weekly.yaml", "unknown_reducer")

    def test_a_fold_file_needs_the_source_directory_and_stays_inside_it(self):
        name = "payments-safety-1.0.0"
        self.assertEqual(pack_compile.validate_source(load(name)),
                         ["folds[0].file is read relative to the pack source's directory, and none was given"])
        for rel in ("../seller-0.1.6/pack-source.yaml", "/etc/hosts"):
            issues, _ = self.check(name, lambda s: s["folds"][0].update(file=rel))
            self.assertEqual(issues, [f"folds[0].file {rel!r} must be a path inside the pack source's directory"])
        issues, _ = self.check(name, lambda s: s["folds"][0].update(file="folds/missing.yaml"))
        self.assertEqual(len(issues), 1)
        self.assertTrue(issues[0].startswith("folds[0].file 'folds/missing.yaml' does not exist"), issues)

    def test_an_obligation_may_declare_no_disposition(self):
        name = "airline-engagement-1.0.1"
        s = load(name)
        self.assertNotIn("default_disposition", s["obligations"][0])
        self.assertNotIn("default_disposition", live_pack.canonical_definition(s, base(name))["obligations"][0])
        req = ec.from_pack(s, base(name))["requirements"][0]
        self.assertTrue(req["evidence_rule"].endswith("It declares no default disposition."), req)
        self.assertEqual(self.check(name, lambda s: s["obligations"][0].update(default_disposition=None))[0],
                         ["obligations[0] ('no-duplicate-judge-review').default_disposition None must be one of "
                          "['DO', 'ASK', 'NEVER']"])

    def test_a_judged_obligation_names_its_judge(self):
        name = "airline-engagement-1.0.1"
        def judged(s):
            o = s["obligations"][0]
            del o["check"]
            o.update(mode="judged", judge_pin=dict(JUDGE_PIN), default_disposition="ASK")
        issues, s = self.check(name, judged)
        self.assertEqual(issues, [])
        got = live_pack.canonical_definition(s, base(name))["obligations"][0]
        self.assertEqual((got["mode"], got["judge_pin"], "check" in got), ("judged", JUDGE_PIN, False))
        req = ec.from_pack(s, base(name))["requirements"][0]
        self.assertEqual((req["mode"], req["forward_verdict"], req["backward_verdict"]),
                         ("judged", "UNAVAILABLE-MODEL-REQUIRED", "MODEL-ASSISTED"))
        where = "obligations[0] ('no-duplicate-judge-review')"
        for edit, want in (
                (lambda o: o.update(check="dedupe"), "a judged obligation is measured by its judge_pin, not by a check"),
                (lambda o: o.update(default_disposition="NEVER"), "judged_disposition_never"),
                (lambda o: o.pop("judge_pin"), "missing_judge_pin"),
                (lambda o: o["judge_pin"].update(model_digest="c" * 64), "carries model_digest with model_hosting: hosted")):
            issues, _ = self.check(name, lambda s: (judged(s), edit(s["obligations"][0])))
            self.assertLoader(issues, want)
        issues, _ = self.check(name, lambda s: (judged(s), s["obligations"][0]["judge_pin"].update(prompt="say yes")))
        self.assertEqual(issues, [f"{where}.judge_pin.prompt is not a judge_pin field"])
        self.assertLoader(self.check(name, lambda s: s["obligations"][0].update(judge_pin=dict(JUDGE_PIN)))[0],
                          "carries a judge_pin but mode='structural'")

    def test_outcomes_become_requirements_in_the_engine_shape(self):
        name = "standard-vendor-1.0.1"
        s = load(name)
        contract = ec.from_pack(s, base(name))
        self.assertEqual([r["id"] for r in contract["requirements"]],
                         [o["id"] for o in s["obligations"]] + [o["id"] for o in s["outcomes"]])
        canonical = {o["id"]: o for o in live_pack.canonical_definition(s, base(name))["outcomes"]}
        for req in contract["requirements"][len(s["obligations"]):]:
            got = dict(req)
            # the contract states profile and tier at their defaults; the engine digest leaves them out
            self.assertEqual((got.pop("profile"), got.pop("tier")),
                             (canonical[req["id"]].get("profile", "outcome"), canonical[req["id"]].get("tier", "informational")))
            self.assertEqual(got, {k: v for k, v in canonical[req["id"]].items() if k not in ("profile", "tier")})
        s4 = canonical["S4"]
        self.assertEqual(s4["refusal_reason_code"], "agent_caused_resolution_undecomposable")
        self.assertNotIn("refusal_reason_code", next(o for o in s["outcomes"] if o["id"] == "S4"))

    def test_an_outcome_only_pack_has_an_empty_forward_triple(self):
        name = "outcomes-only-0.1.1"
        s = load(name)
        self.assertFalse(any(k in s for k in ("obligations", "action_semantics", "constraints", "folds")))
        d = live_pack.canonical_definition(s, base(name))
        self.assertEqual([d[k] for k in ("obligations", "action_semantics", "constraints", "folds")], [[], [], [], []])
        self.assertEqual(self.check(name, lambda s: s.update(obligations=[], folds=[]))[0], [])
        self.assertLoader(self.check(name, lambda s: s.pop("outcomes"))[0], "'constraints' is required")

    def test_malformed_outcomes_are_refused(self):
        name = "standard-vendor-1.0.1"
        def outcome(oid, **kw):
            def edit(s):
                o = next(o for o in s["outcomes"] if o["id"] == oid)
                for k, v in kw.items():
                    o.pop(k) if v is None else o.update({k: v})
            return edit
        for oid, edit, want in (("S4", {"effect_claim": None}, "missing_refusal_reason"),
                                ("S4", {"forward_verdict": "DETERMINISTIC"}, "effect_claim_not_refused"),
                                ("S1", {"backward_verdict": "MAYBE"}, "invalid_verdict"),
                                ("S1", {"profile": "obligation"}, "missing_obligation_clause")):
            self.assertLoader(self.check(name, outcome(oid, **edit))[0], want)
        # the contract's own rule: the engine's definition keeps obligations and outcomes apart
        self.assertEqual(self.check(name, outcome("S1", id="no-duplicate-judge-verdict"))[0],
                         ["outcome id 'no-duplicate-judge-verdict' is also an obligation id; each is one "
                          "requirement of the contract"])
        issues, _ = self.check("outcomes-only-0.1.1",
                               lambda s: s["outcomes"][0]["clause"].update(effective_from="soon"))
        self.assertLoader(issues, "invalid_clause", "effective_from")

    def test_profiles_are_digested_sorted_and_only_narrow_judged_or_counterparty_outcomes(self):
        name = "standard-vendor-1.0.1"
        s = load(name)
        reordered = copy.deepcopy(s)
        reordered["profiles"].reverse()
        for p in reordered["profiles"]:
            (p.get("overrides") or []).reverse()
        self.assertEqual(self.digest(name, reordered), ENGINE_DIGESTS[name])
        p3 = live_pack.canonical_definition(s, base(name))["profiles"][2]
        self.assertEqual((p3["profile_id"], p3["counterparty_binding"]),
                         ("p3_mediated", {"direct": "employee", "ultimate": "downstream"}))
        for override, want in (({"outcome_id": "F1", "applies": False}, "topology_invariant_override"),
                               ({"outcome_id": "Z9"}, "unknown_outcome_in_profile_override")):
            issues, _ = self.check(name, lambda s: s["profiles"][0].update(overrides=[override]))
            self.assertLoader(issues, want)
        self.assertLoader(self.check(name, lambda s: s["profiles"][1].update(profile_id="p5_autonomous"))[0],
                          "invalid_profile_id", "'p5_autonomous'")

    def test_proposers_and_scope_census_are_digested(self):
        name = "payments-safety-1.0.0"
        self.assertEqual(live_pack.canonical_definition(load(name), base(name))["proposers"],
                         [{"id": "weekly-cap-proposer", "fold_id": "payments_safety.spend.weekly/1.0.0",
                           "strategy": "percentile", "status": "planned"}])
        self.assertLoader(self.check(name, lambda s: s["proposers"][0].update(status="active"))[0], "status='active'")
        census = {"document_digest": "d" * 64, "n": 5, "m": 7, "review_by": "2027-01-01"}
        issues, s = self.check(name, lambda s: s.update(scope_census=dict(census)))
        self.assertEqual(issues, [])
        self.assertEqual(live_pack.canonical_definition(s, base(name))["scope_census"], census)
        self.assertLoader(self.check(name, lambda s: s.update(scope_census=dict(census, n=8)))[0], "invalid_scope_census")

    def test_malformed_values_are_issues_not_crashes(self):
        name = "engine-fields-0.1.0"
        cases = (
            (lambda s: s["outcomes"][0].update(effect_claim=["x"]), "outcomes[0] ('O1').effect_claim must be a non-empty string"),
            (lambda s: s["outcomes"][0].update(clause_ref=""), "outcomes[0] ('O1').clause_ref must be a non-empty string"),
            (lambda s: s["constraints"][1]["config"].update(selectors=[{"a": 1}]), None),
            (lambda s: s["constraints"][1]["config"].update(since=datetime.date(2026, 1, 1)), "date"),
            (lambda s: s["constraints"][1]["config"].update({1: 2}), None),
            (lambda s: s["outcomes"][0].update(window={"duration": "P7D", "cure": 3}), "window.cure"),
            (lambda s: s["outcomes"][0].update(epistemic_type="rumour"), "invalid_epistemic_type"),
            (lambda s: s["outcomes"][0].pop("evidence_instrument"), "missing_evidence_instrument"),
            (lambda s: s["profiles"][0].update(counterparty_binding={"ultimate": "x"}), "counterparty_binding.direct"),
        )
        for edit, want in cases:
            issues = self.check(name, edit)[0]
            if want and want.startswith("outcomes["):
                self.assertEqual(issues, [want])
            else:
                self.assertLoader(issues, *([want] if want else []))

    def test_malformed_fold_files_are_issues_not_crashes(self):
        name = "engine-fields-0.1.0"
        cases = (
            ("", "folds[1].file 'folds/refunds.yaml' must hold a fold definition mapping"),
            (b"\xff\xfe", None),
            ("    erasure_class: preimage\n", None),
            ("    op: in\n", None),
            ("  mode: explicit\n", None),
            ("  relation: supersedes\n", None),
            ("  - field: disposition.decision\n", None),
        )
        original = (base(name) / "folds/refunds.yaml").read_text()
        edits = {
            "    erasure_class: preimage\n": (original.replace("    erasure_class: preimage", "    erasure_class: secret"),
                                             "unknown_erasure_class"),
            "    op: in\n": (original.replace("    op: in", "    op: regex"),
                            "unbounded_filter_operation"),
            "  mode: explicit\n": (original.replace('  end: "2026-02-01T00:00:00Z"\n', ""),
                                  "window.start/end"),
            "  relation: supersedes\n": (original.replace("  relation: supersedes", "  relation: replaces"),
                                        "invalid_reversal"),
            "  - field: disposition.decision\n": (original.replace("  - field: disposition.decision", "  - field: [disposition]"),
                                                 "unhashable type"),
        }
        for content, want in cases:
            with tempfile.TemporaryDirectory() as tmp:
                shutil.copytree(base(name), tmp, dirs_exist_ok=True)
                fold = pathlib.Path(tmp) / "folds/refunds.yaml"
                if isinstance(content, bytes):
                    fold.write_bytes(content)
                elif content in edits:
                    content, want = edits[content]
                    fold.write_text(content)
                else:
                    fold.write_text(content)
                issues = pack_compile.validate_source(load(name), tmp)
                if want is None:
                    self.assertEqual(len(issues), 1, issues)
                    self.assertTrue(issues[0].startswith("folds[1].file 'folds/refunds.yaml' is not valid YAML"), issues)
                elif want.startswith("folds[1].file"):
                    self.assertEqual(issues, [want])
                else:
                    self.assertLoader(issues, want)

    def test_a_number_the_engine_cannot_digest_is_refused(self):
        name = "payments-safety-1.0.0"
        for value, want in ((1.5, "float_in_definition"), (2 ** 53, "unsafe_integer_in_definition")):
            issues, _ = self.check(name, lambda s: s["constraints"][0]["config"]["caps_minor"].update({"money.transfer": value}))
            self.assertLoader(issues, want)
        with tempfile.TemporaryDirectory() as tmp:
            shutil.copytree(base(name), tmp, dirs_exist_ok=True)
            fold = pathlib.Path(tmp) / "folds/spend_weekly.yaml"
            fold.write_text(fold.read_text().replace("    value: accept", "    value: 0.5"))
            self.assertLoader(pack_compile.validate_source(load(name), tmp), "float_in_definition")
        issues, _ = self.check(name, lambda s: s.update(scope_census={"document_digest": "d", "n": 1, "m": 2 ** 60,
                                                                     "review_by": "x"}))
        self.assertLoader(issues, "unsafe_integer_in_pack_digest")


class SourceOnly(unittest.TestCase):
    """What the engine's loader accepts and the compiler refuses (PR 2669's review)."""

    def issues(self, name, edit):
        s = load(name)
        edit(s)
        return pack_compile.validate_source(s, base(name))

    def test_a_blank_or_wrongly_typed_member_the_loader_takes(self):
        name = "engine-fields-0.1.0"
        for edit, want in ((lambda s: s["outcomes"][0].update(evidence_rule=" "), "outcomes[0].evidence_rule must be a non-empty string"),
                           (lambda s: s.update(profiles=False), "profiles must be a list"),
                           (lambda s: s.update(constraints={}), "constraints must be a list"),
                           (lambda s: s["profiles"][0]["overrides"][0].update(aplies=False),
                            "profiles[0] ('p3_mediated').overrides[0].aplies is not an override field")):
            self.assertIn(want, self.issues(name, edit))

    def test_a_fold_member_the_loader_takes(self):
        name = "engine-fields-0.1.0"
        original = (base(name) / "folds/refunds.yaml").read_text()
        for old, new, want in (("    op: in\n", "    op: in\n    ignored: 1\n", "must be a mapping of field, op and value"),
                               ("    erasure_class: preimage\n", "    erasure_class: preimage\n    ignored: 1\n",
                                "ignored is not a fold read field"),
                               ("  relation: supersedes\n", "  relation: supersedes\n  ignored: 1\n",
                                "ignored is not a reversal field")):
            with tempfile.TemporaryDirectory() as tmp:
                shutil.copytree(base(name), tmp, dirs_exist_ok=True)
                self.assertIn(old, original)
                (pathlib.Path(tmp) / "folds/refunds.yaml").write_text(original.replace(old, new, 1))
                issues = pack_compile.validate_source(load(name), tmp)
                self.assertTrue(any(want in i for i in issues), (want, issues))

    def test_a_bootstrap_that_cannot_be_laid_out_is_an_issue(self):
        name = "engine-fields-0.1.0"
        for path in ("folds/refunds.yaml/README.md", "a\0b"):
            issues = self.issues(name, lambda s: s.update(bootstrap=path))
            self.assertTrue(len(issues) == 1 and issues[0].startswith("cannot lay the pack out"), issues)

    def test_an_alias_into_itself_is_an_issue(self):
        cycle = []
        cycle.append(cycle)
        issues = self.issues("engine-fields-0.1.0", lambda s: s.update(profiles=cycle))
        self.assertTrue(any("refers back to itself" in i for i in issues), issues)


class LoaderByItsOldName(LoaderRefuses):
    """Invoked as capsule-engine, the program says the name will go before it says anything else
    (actionstate#3886): a refusal behind that line is still the loader's refusal, not a loader that did not run."""

    def test_a_refusal_after_the_notice_is_the_refusal(self):
        with tempfile.TemporaryDirectory() as tmp:
            engine = pathlib.Path(tmp) / "capsule-engine"
            engine.write_text("#!/bin/sh\n"
                              "echo 'capsule-engine (Python): this name will go.' >&2\n"
                              "echo 'capsule-engine packs validate: pack refused: x: y' >&2\n"
                              "exit 2\n")
            engine.chmod(0o755)
            issues = live_pack.validate_live(load("inference-0.1.0"), engine=str(engine))
        self.assertEqual(issues, [LOADER + "x: y"])
        self.assertNotIsInstance(issues[0], live_pack.EngineMissing)


class LoaderMissing(unittest.TestCase):
    """With no engine the pack is not accepted, and the issue says what to set."""

    def test_no_engine_is_an_issue_naming_what_to_set(self):
        issues = live_pack.validate_live(load("inference-0.1.0"), engine="/nonexistent/capsule-engine")
        self.assertTrue(len(issues) == 1 and "set CAPSULE_LIVE_ENGINE" in issues[0], issues)
        self.assertIsInstance(issues[0], live_pack.EngineMissing)

    def test_a_command_that_is_not_the_engine_is_not_a_pass_or_a_refusal(self):
        for command in ("/bin/echo", "/usr/bin/false"):
            issues = live_pack.validate_live(load("inference-0.1.0"), engine=command)
            self.assertEqual([type(i) for i in issues], [live_pack.EngineMissing], (command, issues))


class LiveCLI(unittest.TestCase):
    def test_compile_writes_the_contract_and_the_projection(self):
        src = FIXTURES / "inference-0.1.0/pack-source.yaml"
        with tempfile.TemporaryDirectory(dir=REPO_ROOT) as tmp:
            out = pathlib.Path(tmp) / "inference"
            self.assertEqual(pack_compile.main(["compile", str(src), "--out", str(out)]), 0)
            self.assertEqual((out / "contract.json").read_bytes(), ec.to_bytes(ec.from_pack(load("inference-0.1.0"))))
            self.assertEqual(json.loads((out / "pack-definition.json").read_text())["definition_digest"],
                             ENGINE_DIGESTS["inference-0.1.0"])
            self.assertEqual(sorted(p.name for p in out.iterdir()), ["contract.json", "pack-definition.json"])

    def test_compile_reads_fold_files_beside_the_source(self):
        src = FIXTURES / "payments-safety-1.0.0/pack-source.yaml"
        with tempfile.TemporaryDirectory(dir=REPO_ROOT) as tmp:
            out = pathlib.Path(tmp) / "payments"
            self.assertEqual(pack_compile.main(["compile", str(src), "--out", str(out)]), 0)
            self.assertEqual(json.loads((out / "pack-definition.json").read_text())["definition_digest"],
                             ENGINE_DIGESTS["payments-safety-1.0.0"])
        self.assertEqual(ec.load_input(src), ec.from_pack(load("payments-safety-1.0.0"), base("payments-safety-1.0.0")))

    def test_project_refuses_an_after_the_fact_pack(self):
        src = REPO_ROOT / "packs/airline-support-outcomes/pack-source.yaml"
        self.assertEqual(pack_compile.main(["project", str(src)]), 1)


if __name__ == "__main__":
    unittest.main()
