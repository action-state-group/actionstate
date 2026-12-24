"""docs/skills/claude-code.md runs the quickstart's commands on a small sample: its judge line is the
quickstart's, it runs the three packs live, and that judge line reaches the `claude` on PATH.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import json
import os
import pathlib
import re
import shlex
import subprocess
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
PAGE = (ROOT / "docs" / "skills" / "claude-code.md").read_text()
GUIDE = (ROOT / "examples" / "quickstart" / "RUNBOOK.md").read_text()
MODEL_ID = "claude-cli:claude-sonnet-5-5"
PACKS = ("airline-support-outcomes", "eu-ai-act-obligations", "uk-fca-handbook-obligations")
JUDGE_LINE = re.compile(r"^judge_args=\((.*--cli claude .*)\)$", re.M)


def judge_args(text):
    lines = JUDGE_LINE.findall(text)
    assert len(lines) == 1, lines
    return shlex.split(lines[0])


def commands(text):
    """The run_case_set.py commands of a page, each on one line, keyed by the pack's spec."""
    joined = text.replace("\\\n", " ")
    found = {}
    for line in joined.splitlines():
        for pack in PACKS:
            if line.startswith("python3 judge/run_case_set.py ") and f"packs/{pack}/" in line:
                found.setdefault(pack, line)
    return found


class ClaudeCodePage(unittest.TestCase):
    def test_the_judge_line_is_the_quickstarts_and_is_live(self):
        args = judge_args(PAGE)
        self.assertEqual(args, judge_args(GUIDE))
        self.assertEqual(args[args.index("--judge-backend") + 1], "live")
        self.assertEqual(args[args.index("--judge-model-id") + 1], MODEL_ID)

    def test_each_pack_runs_with_the_judge_and_the_quickstarts_flags(self):
        page, guide = commands(PAGE), commands(GUIDE)
        self.assertEqual(sorted(page), sorted(PACKS))
        # The quickstart has no FCA command: the page's is the EU pack's with its own pack and folder.
        guide["uk-fca-handbook-obligations"] = guide["eu-ai-act-obligations"].replace(
            "eu-ai-act-obligations", "uk-fca-handbook-obligations").replace("./eu-report", "./fca-report")
        outs = []
        for pack, line in page.items():
            self.assertIn('"${judge_args[@]}"', line)
            wanted = shlex.split(guide[pack].replace('"${judge_args[@]}"', ""))
            if "--jobs" in wanted:  # the sample is small: no parallel judging
                del wanted[wanted.index("--jobs"):wanted.index("--jobs") + 2]
            got = shlex.split(line.replace('"${judge_args[@]}"', ""))
            self.assertEqual(got, wanted)
            outs.append(got[got.index("--out") + 1])
        self.assertEqual(len(set(outs)), len(PACKS))

    def test_the_sample_is_three_conversations(self):
        self.assertIn("--tasks 0,1,4 ", PAGE)

    def test_the_judge_command_calls_claude(self):
        args = judge_args(PAGE)
        cmd = shlex.split(args[args.index("--judge-cmd") + 1])
        with tempfile.TemporaryDirectory() as tmp:
            log = pathlib.Path(tmp, "calls")
            fake = pathlib.Path(tmp, "claude")
            fake.write_text(f"#!{sys.executable}\n"
                            "import json, sys\n"
                            f"open({str(log)!r}, 'w').write(json.dumps(sys.argv[1:]))\n"
                            "sys.stdin.read()\n"
                            "answer = {'answers': [{'id': 'r1', 'verdict': 'met', 'rationale': 'stub'}]}\n"
                            "print(json.dumps({'is_error': False, 'type': 'result', 'structured_output': answer}))\n")
            fake.chmod(0o755)
            request = {"clause": {"id": "r1", "claim": "The agent answered."}, "case": {"task_id": "0"},
                       "agent_interaction": {"messages": [{"role": "user", "content": "Hello."}]},
                       "judge_model_id": MODEL_ID}
            env = dict(os.environ, PATH=tmp + os.pathsep + os.environ["PATH"])
            done = subprocess.run([sys.executable, *cmd[1:]], cwd=ROOT, env=env, input=json.dumps(request),
                                  capture_output=True, text=True, timeout=60)
            self.assertEqual(done.returncode, 0, done.stderr)
            argv = json.loads(log.read_text())
            self.assertEqual(argv[argv.index("--model") + 1], "claude-sonnet-5-5")


if __name__ == "__main__":
    unittest.main()
