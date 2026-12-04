"""The OpenTelemetry skill keeps records digest-only (capsule-emit#522, Acceptance 2).

skills/otel-capsules/SKILL.md must never tell a coding agent to turn on GenAI content capture, to admit
conditional attributes or clear trace context, or to put prompt, completion or tool-argument text into a
record; and it must say so in its own words, so an agent reads the rule and not only its absence. The checks
are patterns: they catch the settings and names below, not every way text could reach a record; the
acceptance runs on capsule-emit#522 scan the agents' own changes for the same patterns.

    python3 -m unittest tests.test_otel_skill
"""
import pathlib
import re
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
SKILL = ROOT / "skills" / "otel-capsules" / "SKILL.md"

_FENCED = re.compile(r"^```[^\n]*\n(.*?)^```", re.M | re.S)

# Settings that turn content capture on, or that let identifiers or conditional attributes into a record, in
# any form an agent could copy: an environment variable, a keyword argument, a YAML or JSON key.
_ON = r"""\s*['"]?\s*[=:]\s*['"]?\s*(?:true|1|yes|on|span_only|event_only|span_and_event)\b"""
ENABLING = (
    re.compile(r"CAPTURE_MESSAGE_CONTENT" + _ON, re.I),
    re.compile(r"capture_(?:message_)?content" + _ON, re.I),
    re.compile(r"""clear_trace_context['"]?\s*[=:](?!\s*(?:False|false)\b)"""),
    re.compile(r"""admit_conditional['"]?\s*[=:](?!\s*(?:frozenset\(\s*\)|\[\s*\]|\{\s*\}|None\b|null\b))\s*\S"""),
)
# No code an agent copies names a GenAI attribute at all (the content ones, messages, instructions, tool
# arguments and results, retrieval documents, memory records and those to come, are not a closed list), nor
# a prompt or a completion by any name.
CONTENT_NAMES = re.compile(r"gen_ai\.[a-z]|prompt|completion", re.I)

RULES = (
    "Never turn on content capture.",
    "Never put prompt, completion or tool-argument text into a record.",
    "Leave `clear_trace_context` and `admit_conditional` at their defaults (off and empty)",
)


# A YAML block list under admit_conditional: the key on one line, its first item on the next.
_ADMIT_BLOCK_LIST = re.compile(r"""^(.*admit_conditional['"]?\s*:\s*)\n(?:\s*(?:#[^\n]*)?\n)*\s*-\s*\S""", re.M)


def enabling_lines(text):
    """The lines of text that turn content capture on or open the record to identifiers or content."""
    lines = [line for line in text.splitlines() if any(p.search(line) for p in ENABLING)]
    return lines + [m.group(1) for m in _ADMIT_BLOCK_LIST.finditer(text)]


def code_naming_content(text):
    """The code blocks of text that name a GenAI content attribute."""
    return [block for block in _FENCED.findall(text) if CONTENT_NAMES.search(block)]


class DigestOnly(unittest.TestCase):
    def setUp(self):
        self.text = SKILL.read_text()

    def test_never_turns_content_capture_on(self):
        self.assertEqual(enabling_lines(self.text), [])

    def test_no_code_reads_content(self):
        self.assertEqual(code_naming_content(self.text), [])

    def test_states_the_rules(self):
        flat = " ".join(self.text.split())
        for rule in RULES:
            self.assertIn(rule, flat)

    def test_the_checks_see_what_they_look_for(self):
        for line in ("export OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT=true",
                     "OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT: \"span_only\"",
                     "OpenAIInstrumentor(capture_content=True)",
                     "CapsuleOTelSpanExporter(clear_trace_context=True)",
                     "seal_otlp_file(path, admit_conditional=frozenset({'gen_ai.agent.id'}))",
                     '{"capture_content": true}', "CapsuleOTelSpanExporter(clear_trace_context=1)",
                     "build_otel_block(name, clear_trace_context=(True))", 'clear_trace_context="yes"',
                     '{"clear_trace_context": true}', '{"admit_conditional":["gen_ai.workflow.name"]}',
                     'admit_conditional: ["gen_ai.workflow.name"]'):
            self.assertEqual(enabling_lines(line), [line], line)
        for line in ("leave `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT` as it is",
                     "CAPTURE_MESSAGE_CONTENT=false", "admit_conditional=frozenset()",
                     "admit_conditional=frozenset( )", "clear_trace_context=False", "clear_trace_context = False",
                     '{"admit_conditional": []}',
                     "Leave `clear_trace_context` and `admit_conditional` at their defaults"):
            self.assertEqual(enabling_lines(line), [], line)
        self.assertTrue(code_naming_content("```python\nseal(span.attributes['gen_ai.input.messages'])\n```\n"))
        self.assertEqual(enabling_lines("x:\n  admit_conditional:\n    - gen_ai.workflow.name\n"), ["  admit_conditional:"])
        self.assertEqual(enabling_lines("admit_conditional:\n  # approved attribute\n  - gen_ai.workflow.name\n"),
                         ["admit_conditional:"])
        self.assertEqual(enabling_lines("admit_conditional: []\nother:\n  - a\n"), [])
        self.assertTrue(code_naming_content("```python\nq = attrs['gen_ai.retrieval.query.text']\n```\n"))
        self.assertTrue(code_naming_content("```python\nseal(decision, extra_compute={'request': request.prompt})\n```\n"))
        self.assertTrue(code_naming_content("```python\nseal(response.completion_text)\n```\n"))
        self.assertFalse(code_naming_content("```python\nseal(decision)\n```\n"))
        self.assertTrue(code_naming_content("```python\nseal(attrs['gen_ai.retrieval.documents'])\n```\n"))
        self.assertTrue(code_naming_content("```python\nseal(attrs['gen_ai.memory.records'])\n```\n"))
        self.assertFalse(code_naming_content("The span's `gen_ai.operation.name` is outside a code block.\n"))


if __name__ == "__main__":
    unittest.main()
