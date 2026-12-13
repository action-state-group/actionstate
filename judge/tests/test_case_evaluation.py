"""The retired evaluation-compiler's per-case report is `case-evaluation/v1`, not the AAC Judge
Record Family's `evaluation-report/v1` (evidencebook-skills#115, after #113). The docs must not
claim the JF name, except to say how a reader treats records sealed under the legacy name: only
with `axis_judgments` and no `cases[]`. The one place that says it is
docs/skills/retired-evaluation-records.md (evidencebook-skills#751).

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import pathlib
import re
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
FILES = ([ROOT / "README.md", ROOT / "docs" / "skills" / "README.md", ROOT / "docs" / "skills" / "calibration-sampling-spec.md", ROOT / "examples" / "quickstart" / "RUNBOOK.md",
          ROOT / "examples" / "slides" / "demo-deck.md", ROOT / "docs" / "skills" / "retired-evaluation-records.md"]
         + sorted((ROOT / "skills" / "outcome-pack-author").rglob("*.md")))
LEGACY = "evaluation-report/v1"


class CaseEvaluationName(unittest.TestCase):
    def test_docs_name_case_evaluation(self):
        for f in FILES:
            self.assertNotIn("evaluation-report Capsule", f.read_text(), f)
        text = (ROOT / "docs" / "skills" / "retired-evaluation-records.md").read_text()
        self.assertIn("spec_version: case-evaluation/v1", text)

    def test_legacy_name_only_with_the_shape_rule(self):
        for f in FILES:
            for para in re.split(r"\n\s*\n", f.read_text()):
                if LEGACY in para:
                    self.assertIn("`cases[]`", para, f"{f}: legacy name without the shape rule")
                    self.assertIn("axis_judgments", para, f)

    def test_the_retired_page_states_the_rule(self):
        text = (ROOT / "docs" / "skills" / "retired-evaluation-records.md").read_text()
        self.assertIn(LEGACY, text)
        self.assertIn("`axis_judgments` and no `cases[]`", " ".join(text.split()))


if __name__ == "__main__":
    unittest.main()
