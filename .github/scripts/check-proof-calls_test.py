# SPDX-License-Identifier: Apache-2.0
"""check-proof-calls.py: what it fails, what it lets through, and that this tree passes."""
import pathlib
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
MMR = '"github.com/action-state-group/checkpointed-local-log/go/mmr"'
LOG = "github.com/action-state-group/checkpointed-local-log/go/"
# What a Go file that calls the log library starts with: two lines, so the call is on line 3.
IMPORTS = 'import "' + LOG + 'mmr"\nimport clljsonl "' + LOG + 'store/jsonl"\n'


def run(files, allowed=""):
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        for name, text in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text)
        listed = root / "allowed.txt"
        listed.write_text(allowed)
        got = subprocess.run([sys.executable, str(HERE / "check-proof-calls.py"), str(root), str(listed)],
                             capture_output=True, text=True)
        return got.returncode, got.stdout


class CheckProofCalls(unittest.TestCase):
    def fails(self, files, want, allowed=""):
        code, out = run(files, allowed)
        self.assertEqual(code, 1, out)
        self.assertIn(want, out)

    def passes(self, files, allowed=""):
        code, out = run(files, allowed)
        self.assertEqual(code, 0, out)

    def test_go_building_opening_and_looking_up_fail(self):
        for line, want in (("p, err := tree.InclusionProof(1, 2)", ".InclusionProof"),
                           ("p, err := tree.ConsistencyProofAt(1, 2)", ".ConsistencyProofAt"),
                           ("t, err := mmr.New(nil)", "mmr.New"),
                           ("s, err := clljsonl.Open(path)", "clljsonl.Open"),
                           ("e, err := log.GetEntry(ctx, id)", ".GetEntry")):
            with self.subTest(line):
                self.fails({"deal/go/a.go": IMPORTS + line + "\n"}, "deal/go/a.go:3: " + want)

    def test_a_check_call_needs_its_line_in_the_list(self):
        files = {"report/go/a.go": IMPORTS + "ok := mmr.VerifyConsistency(a, b, p)\n"}
        self.fails(files, "mmr.VerifyConsistency")
        self.passes(files, "report/go/a.go mmr.VerifyConsistency # a carried proof\n")

    def test_a_listed_file_may_not_build(self):
        self.fails({"deal/go/a.go": IMPORTS + "mmr.VerifyConsistency(a, b, p)\nmmr.New(nil)\n"}, "a.go:4: mmr.New",
                   "deal/go/a.go mmr.VerifyConsistency # a carried proof\n")

    def test_go_calls_are_found_by_the_name_the_import_gives(self):
        store = '"github.com/action-state-group/checkpointed-local-log/go/store/sqlite"'
        self.fails({"plugin/a.go": "import (\n\t" + store + "\n)\nsqlite.Open(db, id)\n"}, "a.go:4: sqlite.Open")
        self.fails({"plugin/a.go": "\tm " + MMR + "\nm.New(nil)\n"}, "a.go:2: m.New")
        self.fails({"plugin/a.go": "\t. " + MMR + "\n"}, "dot import")
        for imported in ("\t" + MMR, "import " + MMR):
            self.passes({"plugin/a.go": imported + "\n\tproof := mmr.InclusionProof{}\n\tmmr.LeafCount(n)\n"})
        self.passes({"plugin/a.go": "\tm " + MMR + "\n\tm.LeafCount(n)\n"})

    def test_rust(self):
        for line, want in (("cll::mmr::verify_inclusion(r, s)", "cll::mmr::verify_inclusion"),
                           ("let p = tree.inclusion_proof(1, 2)?;", ".inclusion_proof"),
                           ("use cll::mmr::Mmr;", "use cll::mmr::Mmr"),
                           ("cll::log::jsonl::JsonlStore::open(path)?", "cll::log::jsonl::JsonlStore::open")):
            with self.subTest(line):
                self.fails({"deal/rust/src/a.rs": line + "\n"}, want)

    def test_python_every_log_library_import_is_listed(self):
        files = {"deal/python/a.py": "from cll.checkpoint.core import (\n    InclusionProof,\n    verify_inclusion,\n)\n"}
        self.fails(files, "cll:verify_inclusion")
        self.passes(files, "deal/python/a.py cll:InclusionProof,cll:verify_inclusion # a carried proof\n")
        self.fails({"deal/python/a.py": "import cll.store\n"}, "cll:cll.store")

    def test_a_line_nothing_uses_fails(self):
        self.fails({"deal/go/a.go": "package a\n"}, "no longer calls", "deal/go/a.go mmr.VerifyConsistency # gone\n")

    def test_tests_comments_and_the_engine_are_not_read(self):
        self.passes({"deal/go/a_test.go": IMPORTS + "mmr.New(nil)\n", "deal/rust/tests/a.rs": "cll::mmr::Mmr::new();\n",
                     "deal/go/a.go": IMPORTS + "// mmr.New(nil)\n", "engine/a.py": "from cll.mmr import Mmr\n"})

    def test_this_tree_passes(self):
        got = subprocess.run([sys.executable, str(HERE / "check-proof-calls.py")], capture_output=True, text=True)
        self.assertEqual(got.returncode, 0, got.stdout + got.stderr)


if __name__ == "__main__":
    unittest.main()
