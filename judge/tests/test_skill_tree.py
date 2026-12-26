"""The repository has one skill tree: skills/<name>/ holds each skill's SKILL.md,
a byte-identical AGENTS.md and any assets/ or references/ the skill reads.
Nothing outside skills/ is a skill, and every relative link in the repository's
Markdown resolves, with the case the file system holds (macOS would forgive a
wrong case that Linux and GitHub do not).

The checks walk the working tree, not git's index, so an untracked SKILL.md
(a generated bundle written into the checkout, say) fails them too: generated
bundles belong outside this repository.

    python3 -m unittest discover -s tests -p 'test_*.py'
"""
import os
import pathlib
import re
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SKILLS = ROOT / "skills"
# The folders of the imported skills tree: the repository around them holds other products (engine/, capsulectl/,
# spec/ ...) whose Markdown and agent files this test does not own.
IMPORTED = ("compiler", "judge", "packs", "skills", "docs/skills", "examples", "vectors/skills")

# CommonMark inline links (bare or <angle-bracketed> destination, with an optional
# "double", 'single' or (paren) title) and reference definitions, not footnotes.
_TITLE = r"""(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?"""
_LINK = re.compile(r"\]\(\s*(?:<([^>\n]*)>|([^)\s]+))" + _TITLE + r"\s*\)"
                   r"|^ {0,3}\[(?!\^)[^\]]+\]:\s*(?:<([^>\n]*)>|(\S+))", re.M)
# Code is not Markdown: fenced blocks (an unclosed one runs to the end of the
# file) and one-line code spans are dropped before links are read. Indented code
# blocks are not told apart from list continuations, so they are read: a link
# example there fails loudly rather than a real broken link passing.
# A backtick fence's info string holds no backtick (CommonMark), so a line like
# ```js``` x is a code span, not an unclosed fence that would swallow the file.
_FENCED = re.compile(r"^ {0,3}(?:(`{3,})[^`\n]*|(~{3,})[^\n]*)$.*?(?:^ {0,3}(?:\1`*|\2~*)[ \t]*$|\Z)",
                     re.M | re.S)
_CODE_SPAN = re.compile(r"(`+)(?!`)[^\n]*?(?<!`)\1(?!`)")
_FRONT_MATTER = re.compile(r"\A---\n(.*?)\n---\n", re.S)
_NAME = re.compile(r"^name:\s*(\S+)\s*$", re.M)


def _repo_files(pattern):
    """Files matching pattern in the imported folders, outside dot-directories (.git, a local .venv)."""
    return sorted(p for p in ROOT.glob(pattern)
                  if p.is_file() and not any(part.startswith(".") for part in p.relative_to(ROOT).parts)
                  and p.relative_to(ROOT).as_posix().startswith(tuple(f"{d}/" for d in IMPORTED)))


def skill_dirs():
    return sorted(p.parent for p in SKILLS.glob("*/SKILL.md"))


def _exists_exactly(base, rel):
    """rel names an entry under base that resolves (no dangling symlink), every
    component spelled with its case. A leading / is the repository root, as
    GitHub reads it."""
    if rel.startswith("/"):
        base, rel = ROOT, rel.lstrip("/")
    here = base
    for part in pathlib.PurePosixPath(rel).parts:
        if not here.is_dir():
            return False
        if part not in (".", "..") and part not in os.listdir(here):
            return False
        here = here / part
    return here.exists()


def _prose(text):
    """text with its code blocks and code spans removed."""
    return _CODE_SPAN.sub("", _FENCED.sub("", text))


def broken_links(path):
    """The relative link targets in path that name no file or directory."""
    broken = []
    for groups in _LINK.findall(_prose(path.read_text())):
        target = next((g for g in groups if g), "")
        if re.match(r"[a-z][a-z0-9+.-]*:", target) or target.startswith("#"):
            continue
        rel = target.split("#", 1)[0]
        if rel and not _exists_exactly(path.parent, rel):
            broken.append(target)
    return broken


def skill_name(text):
    """The name: line of a SKILL.md's front matter, never one from its body."""
    front = _FRONT_MATTER.match(text)
    name = front and _NAME.search(front.group(1))
    return name.group(1) if name else None


class OneSkillTree(unittest.TestCase):
    def test_no_skill_text_outside_skills(self):
        stray = [str(p.relative_to(ROOT)) for name in ("SKILL.md", "AGENTS.md")
                 for p in _repo_files(f"**/{name}") if SKILLS not in p.parents]
        self.assertEqual(stray, [], "skill text outside skills/")

    def test_skill_text_sits_exactly_one_level_down(self):
        misplaced = [str(p.relative_to(ROOT)) for name in ("SKILL.md", "AGENTS.md")
                     for p in _repo_files(f"skills/**/{name}") if p.parent.parent != SKILLS]
        self.assertEqual(misplaced, [], "skill text not at skills/<name>/")
        for d in sorted(p for p in SKILLS.iterdir() if p.is_dir() and not p.name.startswith(".")):
            self.assertTrue((d / "SKILL.md").is_file(), f"skills/{d.name}/ has no SKILL.md")

    def test_root_carries_no_skill_assets(self):
        for name in ("SKILL.md", "assets", "references"):
            self.assertFalse((ROOT / name).exists(), f"{name} at the repository root: it belongs under skills/<name>/")
        # The root AGENTS.md is the repository's page for a coding agent (actionstate#3310 item 6), not a skill's text.
        agents = ROOT / "AGENTS.md"
        if agents.exists():
            self.assertIsNone(skill_name(agents.read_text()), "the root AGENTS.md is a skill's text")

    def test_a_change_to_a_root_entry_runs_these_tests_on_a_pull_request(self):
        workflow = (ROOT / ".github" / "workflows" / "skills.yml").read_text()
        paths = re.search(r"^  push:\n(?:    .*\n)*?    paths: \[(.*)\]$", workflow, re.M).group(1)
        for path in ("AGENTS.md", "SKILL.md", "assets", "assets/**", "references", "references/**"):
            self.assertIn(f'"{path}"', paths)

    def test_each_skill_is_named_for_its_directory(self):
        dirs = skill_dirs()
        self.assertIn(SKILLS / "outcome-pack-author", dirs)
        for d in dirs:
            self.assertEqual(skill_name((d / "SKILL.md").read_text()), d.name,
                             f"{d.name}/SKILL.md's front-matter name")

    def test_agents_md_is_a_byte_identical_copy(self):
        for d in skill_dirs():
            if d.name == "deal":  # shipped in the capsulectl release as its own tree (skills/deal, evidencebook#1293)
                continue
            self.assertTrue((d / "AGENTS.md").is_file(), f"{d.name} has no AGENTS.md")
            self.assertEqual((d / "AGENTS.md").read_bytes(), (d / "SKILL.md").read_bytes(),
                             f"{d.name}/AGENTS.md differs from its SKILL.md")

    def test_every_relative_link_resolves(self):
        broken = {}
        for path in _repo_files("**/*.md"):
            found = broken_links(path)
            if found:
                broken[str(path.relative_to(ROOT))] = found
        self.assertEqual(broken, {})


class BrokenLinkCheckBites(unittest.TestCase):
    def test_a_moved_target_is_reported(self):
        import tempfile
        with tempfile.TemporaryDirectory() as tmp:
            doc = pathlib.Path(tmp) / "doc.md"
            (pathlib.Path(tmp) / "here.md").write_text("x")
            doc.write_text("[ok](here.md) [anchor](here.md#a) [web](https://example.com) "
                           "[self](#top) [gone](assets/execution.md) [titled](gone.md \"t\") "
                           "[angled](<gone2.md>) [case](Here.md)\n[ref]: gone3.md\n[ok-ref]: here.md\n")
            self.assertEqual(broken_links(doc), ["assets/execution.md", "gone.md", "gone2.md", "Here.md", "gone3.md"])

    def test_every_link_form_is_read_and_code_is_not(self):
        import tempfile
        with tempfile.TemporaryDirectory() as tmp:
            base = pathlib.Path(tmp)
            (base / "here.md").write_text("x")
            (base / "dangling.md").symlink_to(base / "nowhere.md")
            doc = base / "doc.md"
            doc.write_text("[a](single.md 'title') [b](paren.md (title)) [c](<has space.md>)\n"
                           "[d](dangling.md) [e](here.md/../here.md) [f](/root-gone.md)\n"
                           "[g](here.md \"t\") [h](<here.md>)\n[^1]: footnote.md\n\n"
                           "```\n[code](fenced.md)\n```\n\n"
                           "a `[span](spanned.md)` and ``[span](double.md)`` in prose\n\n"
                           "- item\n\n    [continued](list-gone.md)\n\n"
                           "a stray ` here\n\nand [after](after-gone.md) a ` there\n\n"
                           "```js``` is a span, not a fence\n\n[spanned-fence](span-gone.md)\n\n"
                           "~~~\n[tilde](tilde.md)\n~~~~\n\n"
                           "```\n[unclosed](fence.md)\n")
            self.assertEqual(broken_links(doc), ["single.md", "paren.md", "has space.md", "dangling.md",
                                                 "here.md/../here.md", "/root-gone.md", "list-gone.md",
                                                 "after-gone.md", "span-gone.md"])

    def test_a_name_only_in_the_body_is_not_the_skill_name(self):
        self.assertIsNone(skill_name("---\ndescription: x\n---\nname: impostor\n"))
        self.assertEqual(skill_name("---\nname: real\ndescription: x\n---\nname: impostor\n"), "real")


def declares(script, flag):
    """True when `script` itself takes `flag`: an argparse declaration, or a shell `case` label."""
    declared = (rf"""add_argument\(\s*(?:["']-\w["'],\s*)?["']{flag}["']""" if script.suffix == ".py"
                else rf"^\s*(?:-\w\s*\|\s*)?{flag}[)|]")
    return re.search(declared, script.read_text(), re.M) is not None


def capsulectl_commands(text):
    """(command words, flags) of each command line that runs ``capsulectl``, in a code span or a fenced block: the
    words after the leading global flags up to the first flag, path or value. A line that names no subcommand is a
    mention."""
    fence = re.compile(r"^[ \t]*```[^\n]*\n(.*?)^[ \t]*```", re.M | re.S)
    lines = [line for block in fence.findall(text) for line in block.replace("\\\n", " ").splitlines()]
    lines += re.findall(r"`([^`]+)`", fence.sub("", text))
    found = []
    # each command of a line on its own: `a && capsulectl ...` and `capsulectl ... | b` hold one each
    for part in (p for line in lines for p in re.split(r"&&|\|\||[|;]", line)):
        words = part.split()
        if "capsulectl" not in words:
            continue
        rest = words[words.index("capsulectl") + 1:]
        for end, word in enumerate(rest):
            if word in (">", "2>", "<", "#"):
                rest = rest[:end]
                break
        start = 0
        while start < len(rest) and rest[start].startswith("-"):
            start += 2 if rest[start] == "--profile" else 1
        command = []
        for word in rest[start:]:
            # a flag, path, variable or PLACEHOLDER ends the command; anything else names a subcommand, typos included
            if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]*", word) or re.fullmatch(r"[A-Z][A-Z0-9_]*", word):
                break
            command.append(word)
        if command:
            flags = [w.split("=")[0] for w in rest if re.match(r"--?[A-Za-z]", w)]
            found.append((command, [f for f in flags if f != "--help"]))
    return found


def declared_flags(help_text):
    """The flags a command's help lists under ``Flags:`` and ``Global Flags:``, not the ones its prose mentions."""
    flags, listed = set(), False
    for line in help_text.splitlines():
        if line in ("Flags:", "Global Flags:"):
            listed = True
        elif not line.strip():
            listed = False
        elif listed:
            entry = re.match(r"\s+(?:(-\w), )?(--[\w-]+)", line)
            flags.update(f for f in (entry.groups() if entry else ()) if f)
    return flags


class AirlineSkillCommands(unittest.TestCase):
    """The scripts and flags the two airline skills name exist: a command line that drifted from its script fails."""

    # A script named without its folder is the tau2 demo, or one of judge/.
    HOMES = ("", "examples/tau2-live", "judge")

    def commands(self, skill):
        """(script, flags) for each code span that runs one of the repository's scripts."""
        for span in re.findall(r"`([^`]+)`", (SKILLS / skill / "SKILL.md").read_text()):
            words = span.split()
            for i, word in enumerate(words):
                if word.endswith((".py", ".sh")) and not word.startswith(("-", "$")) and ":" not in word:
                    yield word, [w.split("=")[0] for w in words[i + 1:] if w.startswith("--")]
                    break

    def test_every_named_script_exists_and_takes_the_flags_named(self):
        for skill in ("airline-support", "tau2-live"):
            found = list(self.commands(skill))
            self.assertTrue(found, skill)
            for script, flags in found:
                paths = [ROOT / home / script for home in self.HOMES if (ROOT / home / script).is_file()]
                self.assertTrue(paths, f"{skill} names {script}, which is not a script of this repository")
                for flag in (f for f in flags if f != "--help"):  # every script answers it with its usage
                    self.assertTrue(declares(paths[0], flag), f"{skill}: {script} takes no {flag}")

    def test_a_flag_a_script_only_passes_on_is_not_one_it_takes(self):
        self.assertTrue(declares(ROOT / "examples" / "tau2-live" / "evaluate.py", "--judge"))
        self.assertFalse(declares(ROOT / "examples" / "tau2-live" / "evaluate.py", "--payloads"))

    def test_a_capsulectl_command_line_splits_into_its_words_and_flags(self):
        self.assertEqual(capsulectl_commands("run `capsulectl book pack compile --out d x.yaml`, `capsulectl deal`"),
                         [(["book", "pack", "compile"], ["--out"]), (["deal"], [])])
        self.assertEqual(capsulectl_commands("the `capsulectl` command, in `capsulectl-book`"), [])
        self.assertEqual(capsulectl_commands("`capsulectl --profile P deal bad2 -Z`"), [(["deal", "bad2"], ["--profile", "-Z"])])
        self.assertEqual(capsulectl_commands("```sh\n$ X=1 capsulectl deal verify \\\n  --bundle b.json | jq -r .x\n```\n"),
                         [(["deal", "verify"], ["--bundle"])])
        self.assertEqual(capsulectl_commands("`capsulectl book pack 2validate a.yaml && capsulectl deal verify -Z`"),
                         [(["book", "pack", "2validate"], []), (["deal", "verify"], ["-Z"])])
        self.assertEqual(capsulectl_commands("`capsulectl book pack Validate SOURCE`"), [(["book", "pack", "Validate"], [])])
        self.assertEqual(declared_flags("Says --raw.\n\nFlags:\n  -o, --out string   x\n      --in string   y\n\nMore --no.\n"),
                         {"-o", "--out", "--in"})


@unittest.skipUnless(os.environ.get("SKILL_COMMANDS_CAPSULECTL"),
                     "SKILL_COMMANDS_CAPSULECTL names no capsulectl with the book and deal plugins (actionstate#3183)")
class AirlineSkillCapsulectl(unittest.TestCase):
    """The `capsulectl` commands and flags the two airline skills name are ones the built binary has."""

    def problem(self, words, flags):
        """Why ``capsulectl WORDS`` with ``flags`` is not a command of the binary, or None."""
        run = subprocess.run([os.environ["SKILL_COMMANDS_CAPSULECTL"], *words, "--help"], capture_output=True,
                             text=True, timeout=120, stdin=subprocess.DEVNULL)
        if run.returncode != 0:
            return f"`capsulectl {' '.join(words)} --help` exits {run.returncode}"
        # A group answers an unknown subcommand with its own help and exit 0, so the Usage line has to name the words.
        lines = run.stdout.splitlines()
        usage = lines[lines.index("Usage:") + 1].split() if "Usage:" in lines else []
        if usage[1:len(words) + 1] != words:
            return f"`capsulectl {' '.join(words)}` is not a command: its help is for `{' '.join(usage)}`"
        declared = declared_flags(run.stdout)
        missing = [f for f in flags if f not in declared]
        return f"`capsulectl {' '.join(words)}` takes no {', '.join(missing)}" if missing else None

    def test_every_named_command_exists_and_takes_the_flags_named(self):
        for skill in ("airline-support", "tau2-live"):
            for name in ("SKILL.md", "AGENTS.md"):
                found = capsulectl_commands((SKILLS / skill / name).read_text())
                self.assertTrue(found, f"{skill}/{name}")
                for words, flags in found:
                    with self.subTest(skill=skill, file=name, command=words):
                        self.assertIsNone(self.problem(words, flags))

    def test_a_made_up_command_or_flag_is_caught(self):
        self.assertIn("is not a command", self.problem(["book", "pack", "nonsense"], []))
        self.assertIn("takes no --nonsense", self.problem(["book", "pack", "compile"], ["--nonsense"]))
        self.assertIsNotNone(self.problem(["nonsense"], []))
        self.assertIn("is not a command", self.problem(["book", "pack", "validate2"], []))
        # --raw is in deal verify's prose, not among its flags
        self.assertIn("takes no --raw", self.problem(["deal", "verify"], ["--raw"]))


if __name__ == "__main__":
    unittest.main()
