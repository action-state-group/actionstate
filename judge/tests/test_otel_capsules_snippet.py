"""The otel-capsules skill's step 4 snippet checks a record's correlation block before reading it (#922).

skills/otel-capsules/SKILL.md tells a coding agent to read every sealed record back and check it. A record's
`org.agentactioncapsule.otel` block, when the key is there, must pass capsule-emit's `block_problems` (on
capsule-emit main since 9f98d02, capsule-emit#590), and an explicit JSON null is a malformed block, not an
absent one. capsule-emit 0.18.0 has no `block_problems`, so the snippet falls back to checking that a present
block is a JSON object. This test runs the snippet as SKILL.md prints it, with stand-in capsule_evidence modules
for the parts it does not test: one with `block_problems` (a recording stub, so the test sees what the snippet
hands it) and one without (0.18.0). Runs against the real library, main and 0.18.0, are recorded on the PR.

    python3 -m unittest tests.test_otel_capsules_snippet
"""
import importlib.abc
import importlib.util
import pathlib
import re
import sys
import types
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SKILL = ROOT / "skills" / "otel-capsules" / "SKILL.md"
KEY = "org.agentactioncapsule.otel"

STEP4 = re.compile(r"^## Step 4: .*?(?=^## )", re.M | re.S)
PYTHON = re.compile(r"^```python\n(.*?)^```", re.M | re.S)

VALID = {"trace_id": "a" * 64, "span_id": "b" * 64}
ABSENT = object()


def step4_snippet():
    section = STEP4.search(SKILL.read_text())
    match = PYTHON.search(section.group(0)) if section else None
    if match is None:
        raise AssertionError("SKILL.md has no python block in step 4")
    return match.group(1)


class FailingInit(importlib.abc.MetaPathFinder, importlib.abc.Loader):
    """Finds one module whose initialization raises the given error."""

    def __init__(self, name, error):
        self.name, self.error = name, error

    def find_spec(self, fullname, path=None, target=None):
        return importlib.util.spec_from_loader(fullname, self) if fullname == self.name else None

    def exec_module(self, module):
        raise self.error


def record(block):
    compute = {} if block is ABSENT else {KEY: block}
    return {"capsule_id": "cap-1", "model_attestation": {"compute_attestation": compute}}


class Snippet(unittest.TestCase):
    def run_snippet(self, block, problems=None, block_module_error=None):
        """Run the snippet on one record. problems is the stub block_problems's answer, or None for 0.18.0's
        module, which has no block_problems; block_module_error is raised while capsule_evidence.otel.block
        initializes, as a missing dependency of that module would be."""
        self.calls = []
        records = [record(block)]

        def mod(name, **attrs):
            m = types.ModuleType(name)
            m.__dict__.update(attrs)
            return m

        block_mod = mod("capsule_evidence.otel.block")
        if problems is not None:
            def block_problems(b):
                self.calls.append(b)
                return list(problems)
            block_mod.block_problems = block_problems
        otel = mod("capsule_evidence.otel", OTEL_BLOCK_KEY=KEY, block=block_mod, __path__=[])
        root = mod("capsule_evidence", otel=otel, __path__=[])
        modules = {
            "capsule_evidence": root,
            "capsule_evidence.otel": otel,
            "capsule_evidence.otel.block": block_mod,
            "capsule_evidence.ledger": mod("capsule_evidence.ledger", read_ledger=lambda path: records),
            "capsule_evidence.signing": mod("capsule_evidence.signing", verify_capsule_signature=lambda r, keys=(): bool(tuple(keys))),
            "capsule_evidence.keys": mod("capsule_evidence.keys", ledger_public_keys=lambda path: (b"k",)),
            "capsule_evidence.verification": mod(
                "capsule_evidence.verification",
                verify_capsule=lambda r: types.SimpleNamespace(ok=True, findings=[])),
        }
        finder = None
        if block_module_error is not None:
            del modules["capsule_evidence.otel.block"], otel.block
            finder = FailingInit("capsule_evidence.otel.block", block_module_error)
            sys.meta_path.insert(0, finder)
        names = list(modules) + ["capsule_evidence.otel.block"]
        saved = {name: sys.modules.get(name, ABSENT) for name in names}
        sys.modules.pop("capsule_evidence.otel.block", None)
        sys.modules.update(modules)
        try:
            exec(step4_snippet(), {"LEDGER": "ledger", "EXPECTED": 1, "__name__": "step4"})
        finally:
            if finder is not None:
                sys.meta_path.remove(finder)
            for name, old in saved.items():
                if old is ABSENT:
                    sys.modules.pop(name, None)
                else:
                    sys.modules[name] = old

    # capsule-emit after 0.18.0: the library's check decides.

    def test_valid_block_passes_and_is_checked(self):
        self.run_snippet(VALID, problems=[])
        self.assertEqual(self.calls, [VALID])

    def test_absent_block_passes_unchecked(self):
        self.run_snippet(ABSENT, problems=["block_not_object"])
        self.assertEqual(self.calls, [])

    def test_explicit_null_is_handed_to_the_check_and_fails(self):
        with self.assertRaises(SystemExit) as caught:
            self.run_snippet(None, problems=["block_not_object"])
        self.assertEqual(self.calls, [None])
        self.assertIn("cap-1: malformed org.agentactioncapsule.otel block", str(caught.exception))
        self.assertIn("block_not_object", str(caught.exception))

    def test_a_problem_the_library_finds_fails_the_record(self):
        bad = {"trace_id": "a" * 64, "span_id": "b" * 64, "trace_flags": "ZZ"}
        with self.assertRaises(SystemExit) as caught:
            self.run_snippet(bad, problems=["trace_flags_malformed"])
        self.assertEqual(self.calls, [bad])
        self.assertIn("trace_flags_malformed", str(caught.exception))

    def test_a_broken_block_module_is_not_masked(self):
        error = ImportError("No module named 'a_dependency'", name="a_dependency")
        with self.assertRaises(ImportError) as caught:
            self.run_snippet(VALID, problems=[], block_module_error=error)
        self.assertIs(caught.exception, error)

    # capsule-emit 0.18.0: no block_problems, so only the block's type is checked.

    def test_018_valid_and_absent_blocks_pass(self):
        self.run_snippet(VALID)
        self.run_snippet(ABSENT)

    def test_018_explicit_null_fails(self):
        with self.assertRaises(SystemExit) as caught:
            self.run_snippet(None)
        self.assertIn("block_not_object", str(caught.exception))

    def test_018_a_malformed_object_is_not_caught(self):
        self.run_snippet({"trace_id": "a" * 64, "span_id": "b" * 64, "trace_flags": "ZZ"})


if __name__ == "__main__":
    unittest.main()
