"""The presentation digest and label under contract-report/v1 (#43).

A report wired now carries the empty opt-in only: no Result pins an
`x-presentation-digest`, and no page is labelled "producer-signed" for words a
signature does not cover. The words are pinned by `--wording-digest` when the
page is built.

`label` still checks a report already sealed with an earlier display block
(issue #29), whose Result pins the block's SHA-256 over its JCS form:

  - the block matches the sealed digest     -> "producer-signed"
  - one character changed after sealing     -> "unsigned producer text"
  - no earlier block                        -> no label

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import copy
import hashlib
import json
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

from result_v0 import build_result_v0_for_day  # noqa: E402
from rollup import all_criteria_from_clauses  # noqa: E402
from wire_presentation import (  # noqa: E402
    DIGEST_ALG, DIGEST_MEMBER, EARLIER_BLOCKS, LABEL_SIGNED, LABEL_UNSIGNED, WireError,
    block_digest, jcs, presentation_label, sealed_result_of, wire)

PRESENTATIONS = [json.loads((ROOT / "packs" / name / "compiled" / "presentation.json").read_text())
                 for name in ("airline-support-outcomes", "everyday-rules", "eu-ai-act-obligations")]
BLOCK = {"enabled": True, "terms": {"checks": [{"id": "a", "question": "A?"}]}}

CLAUSES = [{"id": "a.one", "check_id": "a"}, {"id": "a.two", "check_id": "a"}]
ALL_CRITERIA = all_criteria_from_clauses(CLAUSES)
ROOT_ID = "c2" * 32


def result_doc():
    tiers = {c: "judged" for c in ALL_CRITERIA}
    verdicts = {"a.one": "met", "a.two": "not_met"}
    digests = {c: "cd" * 32 for c in ALL_CRITERIA}
    return build_result_v0_for_day("day:2026-09-23", [("case-a", verdicts, digests, tiers)],
                                   "2026-09-23T23:59:59Z", ALL_CRITERIA, "some-pack@1.0.0")


def book_bundle(statement):
    """A disclosed bundle in book form: the root record's disclosed agent_input
    is the evidence_result header, the Result document under `statement`
    (the shape `capsulectl disclose` writes for a jsonl book)."""
    return {"root": ROOT_ID,
            "records": [{"capsule_id": ROOT_ID}],
            "disclosures": {ROOT_ID: {"agent_input": {"record_type": "evidence_result", "seq": 66,
                                                      "statement": copy.deepcopy(statement)}}},
            "extensions": {"producer-key/v1": {"public_key": "cd" * 32}}}


def sealed_earlier(template):
    """A report as it was sealed before #43: the block on the bundle, its digest in the Result."""
    sealed = dict(result_doc(), **{DIGEST_MEMBER: {"template": template, "digest_alg": DIGEST_ALG,
                                                   "digest": block_digest(BLOCK)}})
    bundle = book_bundle(sealed)
    bundle["extensions"][template] = copy.deepcopy(BLOCK)
    return sealed, bundle


class Jcs(unittest.TestCase):
    def test_keys_sort_and_no_whitespace(self):
        self.assertEqual(jcs({"b": 1, "a": [True, None, "x"]}), b'{"a":[true,null,"x"],"b":1}')

    def test_non_ascii_is_written_as_utf8_not_escaped(self):
        self.assertEqual(jcs({"k": "café ·"}), '{"k":"café ·"}'.encode("utf-8"))

    def test_keys_sort_by_utf16_code_units(self):
        # U+1F600 (surrogate pair D83D..) sorts BEFORE U+FF61 in UTF-16, after it by code point.
        self.assertEqual(jcs({"｡": 1, "\U0001F600": 2}),
                         '{"\U0001F600":2,"｡":1}'.encode("utf-8"))

    def test_a_non_integral_number_is_refused(self):
        with self.assertRaises(WireError):
            jcs({"ratio": 0.5})

    def test_digest_is_sha256_of_the_jcs_bytes(self):
        block = {"enabled": True, "z": "last", "a": 1}
        self.assertEqual(block_digest(block), hashlib.sha256(b'{"a":1,"enabled":true,"z":"last"}').hexdigest())


class NewReports(unittest.TestCase):
    def test_a_report_wired_now_has_no_label(self):
        for presentation in PRESENTATIONS:
            with self.subTest(sorted(presentation)):
                self.assertEqual(presentation_label(wire(book_bundle(result_doc()), presentation)), (None, None))

    def test_a_sealed_digest_never_vouches_for_the_opt_in(self):
        sealed, _ = sealed_earlier(EARLIER_BLOCKS[0])
        wired = wire(book_bundle(sealed), PRESENTATIONS[0])
        self.assertEqual(presentation_label(wired), (None, None))

    def test_neither_entry_point_pins_a_digest(self):
        for script in ("judge/report.sh", "judge/run_case_set.py"):
            with self.subTest(script):
                text = (ROOT / script).read_text()
                self.assertNotIn("x-presentation-digest", text)
                self.assertNotIn("--sealed-result", text)


class EarlierReports(unittest.TestCase):
    def test_every_earlier_block_that_matches_reads_producer_signed(self):
        for template in EARLIER_BLOCKS:
            with self.subTest(template):
                _, bundle = sealed_earlier(template)
                self.assertEqual(presentation_label(bundle), (LABEL_SIGNED, template))

    def test_one_character_changed_after_sealing_reads_as_unsigned_producer_text(self):
        sealed, bundle = sealed_earlier(EARLIER_BLOCKS[0])
        bundle["extensions"][EARLIER_BLOCKS[0]]["terms"]["checks"][0]["question"] = "B?"
        self.assertEqual(presentation_label(bundle), (LABEL_UNSIGNED, EARLIER_BLOCKS[0]))
        # every verdict and count is unchanged: they live in the sealed claims
        self.assertEqual(sealed_result_of(bundle)["claims"], sealed["claims"])

    def test_no_sealed_digest_or_another_templates_reads_as_unsigned(self):
        template = EARLIER_BLOCKS[0]
        bundle = book_bundle(result_doc())
        bundle["extensions"][template] = copy.deepcopy(BLOCK)
        self.assertEqual(presentation_label(bundle), (LABEL_UNSIGNED, template))
        _, bundle = sealed_earlier(template)
        bundle["disclosures"][ROOT_ID]["agent_input"]["statement"][DIGEST_MEMBER]["template"] = EARLIER_BLOCKS[1]
        self.assertEqual(presentation_label(bundle), (LABEL_UNSIGNED, template))

    def test_the_label_reads_the_result_from_the_payload_form_too(self):
        sealed, bundle = sealed_earlier(EARLIER_BLOCKS[0])
        bundle["disclosures"][ROOT_ID] = {"agent_input": sealed}
        self.assertEqual(presentation_label(bundle), (LABEL_SIGNED, EARLIER_BLOCKS[0]))

    def test_the_label_cli(self):
        _, bundle = sealed_earlier(EARLIER_BLOCKS[0])
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "b.json"
            path.write_text(json.dumps(bundle))
            proc = subprocess.run([sys.executable, str(ROOT / "compiler/wire_presentation.py"), "label",
                                   "--bundle", str(path)], capture_output=True, text=True)
        self.assertEqual(json.loads(proc.stdout), {"template": EARLIER_BLOCKS[0], "label": LABEL_SIGNED})


class ReportShOrder(unittest.TestCase):
    """report.sh checks the pack's page before anything is judged, wires the
    block after disclose, and builds the page last."""

    SH = (ROOT / "judge/report.sh").read_text()

    def _at(self, pattern):
        lines = [i for i, line in enumerate(self.SH.splitlines())
                 if not line.lstrip().startswith("#") and re.search(pattern, line)]
        self.assertEqual(len(lines), 1, f"{pattern!r} should appear on exactly one command line: {lines}")
        return lines[0]

    def test_the_page_is_checked_before_judging_and_wired_after_disclose(self):
        check_at = self._at(r'wire_presentation\.py" check ')
        judge_at = self._at(r'run_daily\.py" --profile ')
        disclose_at = self._at(r'"\$CAPSULECTL" disclose ')
        wire_at = self._at(r'wire_presentation\.py" --bundle ')
        report_at = self._at(r'"\$CAPSULECTL" book report build ')
        self.assertLess(check_at, judge_at)
        self.assertLess(judge_at, disclose_at)
        self.assertLess(disclose_at, wire_at)
        self.assertLess(wire_at, report_at)


if __name__ == "__main__":
    unittest.main()
