"""judge/judge_pin.py: a harness judge's version, provider and model ride in the pin; every other
judge pins exactly as before."""
import json
import pathlib
import sys
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]
from capsulectl_calls import EvidenceUnavailable  # noqa: E402
from judge_pin import HARNESS_KEYS, harness_pin, pin_input  # noqa: E402

SPEC = json.loads((ROOT / "packs" / "eu-ai-act-obligations" / "compiled" / "compiled.json").read_text())
DIGEST = "c" * 64
GOOSE_ID = "goose:claude-acp:claude-sonnet-5-5"
GOOSE = {"instruction_template_digest": DIGEST, "pinned_model": GOOSE_ID, "goose_version": "1.59.2",
         "goose_provider": "claude-acp", "goose_model": "claude-sonnet-5-5"}


class HarnessPin(unittest.TestCase):
    def test_a_goose_description_puts_all_four_in_the_pin(self):
        pin = pin_input(SPEC, ROOT, GOOSE_ID, GOOSE)
        self.assertEqual(pin["model_id"], GOOSE_ID)
        self.assertEqual({k: pin["sampling_params"][k] for k in HARNESS_KEYS + ("instruction_template_digest",)},
                         {k: GOOSE[k] for k in HARNESS_KEYS + ("instruction_template_digest",)})

    def test_a_judge_that_names_no_harness_pins_byte_for_byte_as_before(self):
        bare = pin_input(SPEC, ROOT, "jev-1.13.0", DIGEST)
        described = pin_input(SPEC, ROOT, "jev-1.13.0", {"instruction_template_digest": DIGEST,
                                                         "pinned_model": "jev-1.13.0"})
        self.assertEqual(json.dumps(bare, sort_keys=True), json.dumps(described, sort_keys=True))
        self.assertFalse(set(HARNESS_KEYS) & set(bare["sampling_params"]))

    def test_each_goose_field_moves_the_pin(self):
        base = pin_input(SPEC, ROOT, GOOSE_ID, GOOSE)
        self.assertNotEqual(pin_input(SPEC, ROOT, GOOSE_ID, dict(GOOSE, goose_version="1.60.0")), base)
        other = "goose:claude-acp:claude-opus-5-5"
        self.assertNotEqual(pin_input(SPEC, ROOT, other, dict(GOOSE, goose_model="claude-opus-5-5",
                                                               pinned_model=other)), base)

    def test_incomplete_mismatched_or_unnamed_goose_pins_are_refused(self):
        for described, model_id in (
                ({k: v for k, v in GOOSE.items() if k != "goose_version"}, GOOSE_ID),
                (dict(GOOSE, goose_provider=""), GOOSE_ID),
                (dict(GOOSE, goose_model=None), GOOSE_ID),
                (GOOSE, "goose:claude-acp:other"),
                (dict(GOOSE, pinned_model="goose:x:y"), GOOSE_ID),
                (dict(GOOSE, goose_model="current", pinned_model="goose:claude-acp:current"), "goose:claude-acp:current"),
                ({"instruction_template_digest": DIGEST}, GOOSE_ID),
                (DIGEST, GOOSE_ID)):
            with self.assertRaises(EvidenceUnavailable, msg=(described, model_id)):
                pin_input(SPEC, ROOT, model_id, described)

    def test_the_harness_keys_are_reserved_in_a_contract(self):
        spec = json.loads(json.dumps(SPEC))
        spec["judge"]["sampling_params"]["goose_model"] = "x"
        with self.assertRaisesRegex(EvidenceUnavailable, "reserved"):
            pin_input(spec, ROOT, "jev-1.13.0", DIGEST)

    def test_harness_pin_is_empty_for_other_judges(self):
        self.assertEqual(harness_pin({"instruction_template_digest": DIGEST}, "claude-cli:m"), {})


if __name__ == "__main__":
    unittest.main()
