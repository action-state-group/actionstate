"""A deal pack's compile targets (evidencebook#1727, Steven's Q1): one compile writes the contract, the receipt
obligations and the history frame instance beside compiled.json, all under one pack digest; no `receipt` or
`history` kind exists. The files are the Go compiler's, so these need $CAPSULE_ENGINE, built from engine/go
(actionstate#3139).

    python3 -m unittest discover -s compiler/tests -p 'test_deal_compile_targets.py'
"""
import copy
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

import jsonschema
import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
for sub in ("compiler", "compiler/evaluators"):
    sys.path.insert(0, str(ROOT / sub))
sys.path.insert(0, str(ROOT / "python" / "scripts"))

import deal_pack  # noqa: E402
import evidence_contract  # noqa: E402
import history_frame  # noqa: E402
import pack_compile  # noqa: E402
from test_compiled_bytes import go_files  # noqa: E402

SOURCE = ROOT / "packs" / "sticker-sale" / "pack-source.yaml"
SCHEMA = ROOT / "engine" / "python" / "capsule_engine" / "schemas" / "evidence-contract-v0.json"


def compile_targets(src):
    """({file name: bytes}, the digests that bind them) of what the Go compiler writes for `src`."""
    made = go_files(src, "out/compiled")
    return made, {"definition_digest": json.loads(made["compiled.json"])["definition_digest"],
                  "contract_digest": evidence_contract.contract_digest(json.loads(made["contract.json"]))}


def source():
    return pack_compile.load_source(SOURCE.read_text())


class CompileTargets(unittest.TestCase):
    def setUp(self):
        self.src = source()
        self.files, self.digests = compile_targets(self.src)

    def load(self, name):
        return json.loads(self.files[name])

    def test_one_compile_yields_the_four_files(self):
        self.assertEqual(sorted(self.files), ["compiled.json", "contract.json", "history-frame.json",
                                              "receipt-obligations.json"])

    def test_the_contract_is_the_evidence_contract_and_validates(self):
        contract = self.load("contract.json")
        jsonschema.validate(contract, json.loads(SCHEMA.read_text()))
        self.assertEqual(contract, deal_pack.from_deal(self.src))

    def test_the_obligations_are_the_contracts_own_requirements_and_cite_the_digest(self):
        obligations = self.load("receipt-obligations.json")
        self.assertEqual(obligations["obligations"], self.load("contract.json")["requirements"])
        self.assertEqual(obligations["definition_digest"], self.digests["definition_digest"])
        self.assertEqual(len(obligations["obligations"]), len(self.src["rows"]))

    def test_the_frame_has_one_cell_per_row_and_cites_the_digest(self):
        frame = self.load("history-frame.json")
        cells = frame["counting_table"]["cells"]
        self.assertEqual([c["row"] for c in cells], [r["id"] for r in self.src["rows"]])
        self.assertTrue(all(c["counts"] == ["met", "missed", "could_not_decide"] for c in cells))
        self.assertEqual(frame["definition_digest"], self.digests["definition_digest"])
        self.assertIn(self.digests["definition_digest"][:12], frame["instance"])

    def test_the_frame_documents_satisfy_the_specs_own_checks_and_their_digests_are_pinned(self):
        frame = self.load("history-frame.json")
        table, pack, instance = frame["counting_table"], frame["wording_pack"], frame["instance"]
        self.assertTrue(history_frame.header_ok(table, "counting_table", instance))
        self.assertTrue(history_frame.pack_form(table, pack, instance))  # HF 5.3, the checker the pinned packs use
        self.assertEqual(frame["digests"], {"counting_table": history_frame.json_digest(table),
                                            "wording_pack": history_frame.json_digest(pack)})
        self.assertIn("may_be_not_checked", table)
        self.assertTrue(set(pack["strings"]).issuperset(f"row_{r['id']}" for r in self.src["rows"]))

    def test_all_outputs_share_one_pack_digest(self):
        self.assertEqual(self.load("compiled.json")["definition_digest"], self.digests["definition_digest"])
        self.assertEqual({self.load(n)["definition_digest"] for n in
                          ("compiled.json", "receipt-obligations.json", "history-frame.json")},
                         {self.digests["definition_digest"]})

    def test_a_substituted_contract_with_the_same_id_and_version_is_caught(self):
        contract = self.load("contract.json")
        self.assertEqual(evidence_contract.contract_digest(contract), self.digests["contract_digest"])
        forged = copy.deepcopy(contract)
        forged["requirements"][0]["statement"] = "Anything goes."
        self.assertEqual((forged["id"], forged["version"]), (contract["id"], contract["version"]))
        self.assertNotEqual(evidence_contract.contract_digest(forged), self.digests["contract_digest"])

    def test_a_changed_row_moves_every_digest(self):
        other = copy.deepcopy(self.src)
        other["rows"][0]["statement"] = other["rows"][0]["statement"] + " Always."
        files, digests = compile_targets(other)
        self.assertNotEqual(digests["definition_digest"], self.digests["definition_digest"])
        self.assertNotEqual(digests["contract_digest"], self.digests["contract_digest"])
        self.assertEqual(json.loads(files["receipt-obligations.json"])["definition_digest"], digests["definition_digest"])

    def test_a_statement_the_counting_table_carries_is_refused_by_lint(self):
        for word in ("met", "cells", "price_as_offered"):
            other = copy.deepcopy(self.src)
            other["rows"][0]["statement"] = other["rows"][0]["id"] if word == "price_as_offered" else word
            issues = deal_pack.validate_deal(other)
            self.assertTrue(any("counting table carries" in i for i in issues), (word, issues))
        self.assertEqual(deal_pack.validate_deal(self.src), [])

    def test_validation_does_not_compute_digests(self):
        other = copy.deepcopy(self.src)
        other["rows"].append({"id": "matched_description", "statement": "The goods were as described.", "tier": "judged",
                              "proves": ["description"], "ask": {"derivation": "photos_of_goods"}})
        other["judge"] = {"model_id": "jev-1.13.0"}
        other["sample_policy"] = {"sales": 9007199254740992, "seed": "s"}  # a number JCS refuses
        self.assertEqual(deal_pack.validate_deal(other), [])

    def test_the_python_compiler_no_longer_writes_a_deal_pack(self):
        with tempfile.TemporaryDirectory(dir=ROOT) as tmp:
            with self.assertRaisesRegex(ValueError, "compiled by `capsule-engine pack compile"):
                pack_compile.write_compiled(self.src, SOURCE.parent, pathlib.Path(tmp) / "out", "x/out")

    def test_the_compile_command_writes_the_files_and_names_both_digests(self):
        # At the repository root (--out must be inside it): test_catalog scans examples/ and packs/ while other
        # tests run (#2836).
        with tempfile.TemporaryDirectory(dir=ROOT) as tmp:
            out = pathlib.Path(tmp) / "out"
            proc = subprocess.run([os.path.abspath(os.environ["CAPSULE_ENGINE"]), "pack", "compile", str(SOURCE),
                                   "--out", str(out)], capture_output=True, text=True, cwd=ROOT, stdin=subprocess.DEVNULL)
            self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
            result = json.loads(proc.stdout)
            self.assertEqual(sorted(p.name for p in out.iterdir()), sorted(self.files))
            self.assertEqual(sorted(pathlib.Path(f).name for f in result["files"]), sorted(self.files))
            self.assertEqual((result["definition_digest"], result["contract_digest"]),
                             (self.digests["definition_digest"], self.digests["contract_digest"]))


if __name__ == "__main__":
    unittest.main()
