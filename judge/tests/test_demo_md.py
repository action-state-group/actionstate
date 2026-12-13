"""The outcome report runbook's (examples/quickstart/RUNBOOK.md) command blocks are pasted into a person's own terminal, where a stock macOS zsh has
interactive_comments off: a `# comment` after a command on the same line is then handed to the command as
arguments or fails, and the line that sets EC or DEMO is lost (evidencebook-skills#751, the hand run of #753).
A whole-line comment is no better: a person who pastes the block sees `command not found: #` and reads it as a
failure. So no shell block carries a comment at all; what a block does is said in the prose around it, and
expected output goes in a ```text block. Heredoc bodies are not shell lines and are left alone.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import pathlib
import re
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
# each fenced block whole, with its indent (a block inside a list) and its full info string, so no other block shifts the pairs
FENCE = re.compile(r"^([ \t]*)```([^\n`]*)\n(.*?)^\1```", re.S | re.M)
SHELL = {"", "sh", "bash", "console"}
HEREDOC = re.compile(r"<<-?\s*['\"]?(\w+)['\"]?")


def comment_start(line):
    """Index of a `#` that starts a trailing comment: outside quotes, after whitespace and after some code."""
    quote = None
    i = 0
    while i < len(line):
        c = line[i]
        if quote:
            if c == quote:
                quote = None
            elif c == "\\" and quote == '"':
                i += 1
        elif c in "'\"":
            quote = c
        elif c == "#" and i > 0 and line[i - 1] in " \t" and line[:i].strip():
            return i
        i += 1
    return None


def comments(markdown):
    """Every line of a shell block (outside heredoc bodies) that is a comment or carries one."""
    found = []
    for _, info, block in FENCE.findall(markdown):
        if (info.split() or [""])[0] not in SHELL:
            continue
        heredoc = None
        for line in block.split("\n"):
            if heredoc is not None:
                if line.strip() == heredoc:
                    heredoc = None
                continue
            m = HEREDOC.search(line)
            if m:
                heredoc = m.group(1)
            if line.lstrip().startswith("#") or comment_start(line) is not None:
                found.append(line.strip())
    return found


class DemoBlocks(unittest.TestCase):
    def test_no_shell_block_carries_a_comment(self):
        self.assertEqual(comments((ROOT / "examples" / "quickstart" / "RUNBOOK.md").read_text()), [])

    def test_the_check_sees_an_inline_comment_and_leaves_quotes_and_heredocs_alone(self):
        block = lambda body: "```sh\n" + body + "\n```\n"  # noqa: E731
        self.assertEqual(comments(block("EC=~/x   # this repo")), ["EC=~/x   # this repo"])
        self.assertEqual(comments(block("# a whole-line comment")), ["# a whole-line comment"])
        self.assertEqual(comments(block("echo '# not a comment' \"a # b\"")), [])
        self.assertEqual(comments(block("python3 - <<'PY'\nx = 1  # python, not shell\nPY")), [])
        # an output block before a command block does not hide the command block's comment
        self.assertEqual(comments("```text\n# output\n```\n\n" + block("ls   # list")), ["ls   # list"])
        self.assertEqual(comments("```shell-session\n$ x\n```\n\n" + block("ls   # list")), ["ls   # list"])
        self.assertEqual(comments("- a step:\n\n  ```sh\n  ls   # list\n  ```\n"), ["ls   # list"])


if __name__ == "__main__":
    unittest.main()
