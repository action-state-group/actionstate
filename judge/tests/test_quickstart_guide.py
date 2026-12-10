"""demo/quickstart/RUNBOOK.md and tests/quickstart_guide.sh (which runs it) say the same commands.

The script is the guide's run, so a command the guide shows and the script does not run is untested text,
and a flag the script uses and the guide lacks is a step a reader cannot follow (evidencebook-skills#748).

    python3 -m unittest tests.test_quickstart_guide
"""
import json
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tests"))

from test_quickstart_setup import git  # noqa: E402

GUIDE = (ROOT / "demo" / "quickstart" / "RUNBOOK.md").read_text()
SCRIPT = (ROOT / "tests" / "quickstart_guide.sh").read_text()
SETUP = (ROOT / "demo" / "quickstart" / "setup.sh").read_text()

# each: a fragment the guide shows and the same fragment the script runs
SHARED = [
    "book window init --profile tau2 --period none",
    "store init --profile tau2",
    "--no-handoff --spread-month 2025-11 --seed 1 --out ./tau2",
    "book backfill run --profile tau2 --case-books --source ./tau2/rows.jsonl",
    "cases --plan ./tau2 --pass ./tau2/pass.json",
    "book case publish --profile tau2 --case",
    "packs/airline-support-outcomes/compiled/compiled.json",
    "packs/eu-ai-act-obligations/compiled/compiled.json",
    "--holder-checkpoint-key",
    "--seal",
    "book report check --profile tau2 --page",
    "book case list --profile tau2",
    "jq length ./eu-ratings.json",
]


MY_PACK = "packs/my-airline-outcomes/compiled/compiled.json"  # step 8a's own pack, which the script does not draft


def bash_blocks(text=None):
    """The command blocks of the guide: what a reader pastes."""
    found = re.findall(r"^([ \t]*)```bash\n(.*?)^\1```$", GUIDE if text is None else text, flags=re.S | re.M)
    return [textwrap.dedent(b).rstrip("\n") for _, b in found]


def guide_runs(spec_is_mine=False):
    """Each `scripts/run_case_set.py` command of the guide as (spec, from, to, seal, out, payloads, jobs): those of the
    shipped packs, or with SPEC_IS_MINE step 8a's."""
    runs = []
    for block in bash_blocks():
        for command in re.sub(r"\\\n\s*", " ", block).split("\n"):
            if "scripts/run_case_set.py" not in command:
                continue
            flag = lambda name: (re.search(rf"--{name} (\S+)", command) or [None, None])[1]
            if flag("out") == "./tfr-month":  # step 8b's live change, run by its own test below
                continue
            if (flag("spec") == MY_PACK) == spec_is_mine:
                runs.append((flag("spec"), flag("from"), flag("to"), "--seal" in command, flag("out"),
                             flag("payloads") or "none", int(flag("jobs") or 1)))
    return runs


def script_runs(script=None):
    """Each run_pack call of the script, with the values read from its own text: the variable assignments, and the
    run_case_set.py command inside run_pack (which flags it passes)."""
    script = SCRIPT if script is None else script
    body = re.search(r"^run_pack\(\) \{\n(.*?)\n\}\n", script, flags=re.S | re.M).group(1)
    command = re.sub(r"\\\n\s*", " ", re.search(r"python3 \"\$REPO/scripts/run_case_set\.py\".*", body, flags=re.S).group(0))
    command = command.split("\n")[0]
    assigned = dict(re.findall(r"^([A-Z_]+)=\$REPO/(\S+)$", script, flags=re.M))
    assigned.update({k: v for line in re.findall(r"^(WEEK_FROM=\S+ WEEK_TO=\S+)$", script, flags=re.M)
                     for k, v in (kv.split("=") for kv in line.split())})
    week_jobs = re.search(r"^  local jobs=(\d+);", body, flags=re.M)
    month_jobs = re.search(r'\[\[ "\$name" == \*-month \]\] && jobs=(\d+)', body)
    on_line = re.search(r"--jobs (\d+)", command)  # a flag on the command beats the environment
    runs = []
    for name, sp, a, b, payloads in re.findall(r'^run_pack (\S+) "\$(\w+)" (\S+) (\S+) \S+ (\w+)$', script, flags=re.M):
        a, b = a.strip('"').lstrip("$"), b.strip('"').lstrip("$")
        runs.append((assigned[sp], assigned.get(a, a), assigned.get(b, b),
                     '--from "$from" --to "$to"' in command and "--seal" in command.split(), f"./{name}"
                     if '--out "./$name"' in command else None,
                     payloads if '--payloads "$payloads"' in command else None,
                     int(on_line[1]) if on_line else int(month_jobs[1]) if month_jobs and name.endswith("-month")
                     and 'RUN_CASE_SET_JOBS=$jobs ' in body else int(week_jobs[1])))
    return runs


def weekly_runs(text):
    """Each `scripts/run_weekly.py` command of TEXT (guide or script) as (profile, spec, date, out, ratings, rater-ref,
    role, qualification,
    stated-by), in
    order. The spec is the compiled pack's path, written out (the guide) or as "$EU" (the script)."""
    runs = []
    for command in re.findall(r"scripts/run_weekly\.py\"?((?:\\\n|[^\n])*)", text):
        command = re.sub(r"\\\n\s*", " ", command)
        flag = lambda name: (re.search(rf'--{name} ("[^"]*"|\S+)', command) or [None, None])[1]  # noqa: E731
        spec = flag("spec")
        spec = {'"$EU"': "packs/eu-ai-act-obligations/compiled/compiled.json"}.get(spec, spec)
        runs.append((flag("profile"), spec, flag("date"), flag("out"), flag("ratings"), flag("rater-ref"),
                     flag("rater-role"), flag("rater-qualification"), flag("stated-by")))
    return runs


class GuideAndScript(unittest.TestCase):
    def test_the_guide_runs_what_the_script_runs(self):
        self.assertEqual(guide_runs(), script_runs())
        self.assertEqual(len(guide_runs()), 4)

    def test_the_comparison_sees_a_change_on_either_side(self):
        base = script_runs()
        self.assertEqual(base, guide_runs())
        for old, new in (('--seal --capsulectl', '--capsulectl'), ('AIRLINE=$REPO/packs/airline-support-outcomes',
                         'AIRLINE=$REPO/packs/other'), ('--from "$from" --to "$to"', '--from "$from"'),
                         ('run_pack airline-week', 'run_pack airline-wk'), ('&& jobs=8', '&& jobs=4'), ('local jobs=1;', 'local jobs=6;'),
                         ('--seal --capsulectl', '--seal --jobs 2 --capsulectl'),
                         ('eu-week "$EU" "$WEEK_FROM" "$WEEK_TO" "$week" none', 'eu-week "$EU" "$WEEK_FROM" "$WEEK_TO" "$week" selected'), ('--payloads "$payloads" ', '')):
            with self.subTest(change=old):
                self.assertNotEqual(script_runs(SCRIPT.replace(old, new)), base)

    def test_the_weekly_blind_check_is_the_same_in_both(self):
        """#857: the sample (paused for the person), then the same command given their ratings; EU pack, one week."""
        eu = "packs/eu-ai-act-obligations/compiled/compiled.json"
        want = [("tau2", eu, "2025-11-03", "./eu-weekly", None, None, None, None, None),
                ("tau2", eu, "2025-11-03", "./eu-weekly", "./eu-ratings.json", "demo-model-session",
                 '"demo rater (a model session)"', '"none: a model session given the blind packets alone"', "designator")]
        self.assertEqual(weekly_runs(GUIDE), want)
        # The script also runs the sample a second time, to check what the guide says of a repeat.
        self.assertEqual(weekly_runs(SCRIPT), want[:1] + want)
        self.assertIn('EU=$REPO/packs/eu-ai-act-obligations/compiled/compiled.json', SCRIPT)

    def test_the_weekly_check_comes_after_the_eu_month_and_before_the_eu_week_in_both(self):
        """The month judges the week's reports before the sample is drawn; the week, run once, after the ratings are
        sealed, pairs them. A second week run would be a second sealed Result of one week."""
        for name, text, month, week in (
                ("guide", GUIDE, "--out ./eu-month ", "--out ./eu-week "),
                ("script", SCRIPT, "run_pack eu-month ", "run_pack eu-week ")):
            with self.subTest(text=name):
                first, last = text.index("scripts/run_weekly.py"), text.rindex("scripts/run_weekly.py")
                self.assertLess(text.index(month), first)
                self.assertLess(last, text.index(week))
                self.assertLess(text.index("--ratings ./eu-ratings.json"), text.index(week))
                self.assertEqual(text.count(week), 1)

    def test_the_script_checks_the_regrades_state(self):
        """Without ratings the sealed Result states none; with them, rated with one pair per rating sealed."""
        self.assertIn('[[ "$rc" -eq 3 ]]', SCRIPT)
        self.assertIn('"$(regrades ./eu-month)" == "none 0"', SCRIPT)
        self.assertIn('"$(regrades ./eu-week)" == "rated $rated"', SCRIPT)
        self.assertIn('stub_rater.py', SCRIPT)
        self.assertNotIn("stub_rater", GUIDE)

    def test_the_guide_says_who_rates_and_where_the_qualification_is_stated(self):
        for words in ("**Who rates.**", "who the rater is, and why they are qualified, stays your responsibility", "In the quickstart demo the rater is a dedicated model session given the packets folder alone", "although a model session made them, and each sealed rating's `rater_ref` says `demo-model-session`", "**What they are given.**", "./eu-weekly/week-2025-W45-blind-packets",
                      "**Where the rater's qualification is stated.**", "as stated and never verified",
                      '"state": "rated"', "is a finding that the agent complies, or does not comply, with the EU AI Act",
                      "not a finding that any agent complies, or does not comply, with the EU AI Act",
                      "an example pack, not a supported one",
                      '"rated_at": "2026-12-04T14:05:00-06:00"', "evidencebook-skills#863"):
            with self.subTest(words=words):
                self.assertIn(words, " ".join(GUIDE.split()))
        self.assertNotIn("does not run the weekly blind check", GUIDE)

    def test_the_set_up_step_says_a_fresh_home_is_signed_out_before_its_blocks(self):
        step = GUIDE[GUIDE.index("## 1. Set up, once"):GUIDE.index("```bash", GUIDE.index("## 1. Set up, once"))]
        self.assertIn("a fresh `HOME` starts signed out, so run `gh auth login` there first", " ".join(step.split()))

    def test_the_rater_returns_bare_json_and_a_clockless_one_is_given_the_time(self):
        words = " ".join(GUIDE.split())
        for said in ("with no text before or after it and no Markdown code fence", "A model session has no clock",
                     "send it the current time (`date -u +%FT%TZ` prints it)"):
            with self.subTest(words=said):
                self.assertIn(said, words)

    def test_every_shared_command_is_in_both(self):
        for fragment in SHARED:
            with self.subTest(fragment=fragment):
                self.assertIn(fragment, GUIDE)
                self.assertIn(fragment, SCRIPT)

    def test_the_store_gets_one_book_before_store_init_in_both(self):
        """`store init` before `book window init` would split the store by month (#842)."""
        for name, text in (("guide", GUIDE), ("script", SCRIPT)):
            with self.subTest(text=name):
                self.assertLess(text.index("book window init --profile tau2 --period none"),
                                text.index("store init --profile tau2"))

    def test_the_set_up_and_the_script_install_the_same_packages(self):
        """The runbook's set-up (setup.sh) makes the environment the script's run makes for itself."""
        packages = re.search(r"^PACKAGES=\(([^)]*)\)", SETUP, flags=re.M).group(1).split()
        self.assertIn(f"install --quiet {' '.join(packages)}", SCRIPT)

    def test_the_guide_sets_up_with_setup_sh_and_types_no_install(self):
        self.assertIn("demo/quickstart/setup.sh", GUIDE)
        for typed in ("V=$(", "gh release download", "git clone", "python3 -m venv", "pip install"):
            with self.subTest(typed=typed):
                self.assertNotIn(typed, GUIDE)

    def test_the_month_is_the_same_in_both(self):
        self.assertIn("--from 2025-11-01 --to 2025-11-30", GUIDE)
        self.assertIn("2025-11-01 2025-11-30", SCRIPT)

    def test_the_week_is_the_same_in_both(self):
        self.assertIn("--from 2025-11-03 --to 2025-11-09", GUIDE)
        self.assertIn("WEEK_FROM=2025-11-03 WEEK_TO=2025-11-09", SCRIPT)

    def test_the_guide_names_both_packs_and_both_checks(self):
        for word in ("airline support outcomes pack", "EU AI Act", "verify --bundle", "book report check"):
            with self.subTest(word=word):
                self.assertIn(word, GUIDE)

    def test_the_placement_fixture_is_gone_from_the_guide(self):
        for word in ("tau2-pass", "go build"):
            with self.subTest(word=word):
                self.assertNotIn(word, GUIDE)

    def test_the_guide_credits_the_benchmark(self):
        self.assertRegex(GUIDE, r"tau2-bench.{0,80}Sierra|Sierra.{0,80}tau2-bench")

    def test_step_8a_judges_the_readers_own_pack_over_the_month_then_the_week(self):
        self.assertEqual(guide_runs(spec_is_mine=True),
                         [(MY_PACK, "2025-11-01", "2025-11-30", True, "./my-month", "selected", 1),
                          (MY_PACK, "2025-11-03", "2025-11-09", True, "./my-week", "selected", 1)])

    def test_every_set_up_command_is_there_for_both_modes_next_to_each_other(self):
        """A fresh machine, an existing checkout and QUICKSTART_REF: each a default block and the same with --main,
        labelled, so neither reader edits a command."""
        step = GUIDE[GUIDE.index("## 1. "):GUIDE.index("## 2. ")]
        blocks = bash_blocks(step)
        self.assertEqual(len(blocks), 6)
        for default, main, what in zip(blocks[::2], blocks[1::2], ("fresh", "existing", "ref")):
            with self.subTest(pair=what):
                self.assertEqual(main, f"{default} --main")
                self.assertNotIn("--main", default)
                self.assertIn(f"Latest release (default):\n\n```bash\n{default}\n```\n\n"
                              f"Built from main (`--main`, needs Go, Node and npm):\n\n```bash\n{main}\n```", step)
        self.assertEqual([b.count("QUICKSTART_REF=") for b in blocks], [0, 0, 0, 0, 1, 1])

    def test_a_step_with_one_command_for_both_modes_says_so_before_its_first_block(self):
        sections = re.split(r"^## (\d+[ab]?)\. .*$", GUIDE, flags=re.M)[1:]
        with_blocks = []
        for number, body in zip(sections[::2], sections[1::2]):
            if number == "1" or "```bash" not in body:
                continue
            with_blocks.append(number)
            with self.subTest(step=number):
                self.assertRegex(body[:body.index("```bash")], r"(?s)the same for the default\s+set-up and `--main`")
        self.assertEqual(with_blocks, ["2", "3", "5", "6", "7", "8", "8a", "8b", "9"])

    def test_a_command_block_holds_only_what_is_pasted(self):
        self.assertNotIn("```console", GUIDE)
        for block in bash_blocks():
            with self.subTest(block=block[:60]):
                self.assertNotRegex(block, r"(?m)^\$ |<[a-z][a-z -]*>|\A\s*--")
        self.assertNotIn("add `--main`", GUIDE)

    def test_every_judged_command_takes_step_5s_judge(self):
        commands = [c for b in bash_blocks() for c in re.sub(r"\\\n\s*", " ", b).split("\n")]
        judged = [c for c in commands if "scripts/run_case_set.py" in c]
        self.assertEqual(len(judged), 7)
        for command in judged:
            self.assertTrue(command.removesuffix(" &&").endswith(' "${judge_args[@]}"'), command)
        for command in (c for c in commands if "scripts/run_weekly.py" in c):
            self.assertNotIn("judge", command)

    def test_step_5s_blocks_hand_run_case_set_the_flags_it_reads(self):
        """Step 2's empty array, each judge block, then every word a step 8 command receives, an empty one included
        (zsh passes one for an array never set, which run_case_set.py refuses), in bash and in zsh."""
        start = next(b for b in bash_blocks() if "judge_args=()" in b).splitlines()[-1]
        self.assertEqual(start, "judge_args=()")
        blocks = [b for b in bash_blocks() if b.startswith("judge_args=")]
        cli = "python3 scripts/judges/cli_judge.py --cli"
        want = [["--judge-backend", "live", "--judge-cmd", f"{cli} claude --model claude-sonnet-5-5",
                 "--judge-model-id", "claude-cli:claude-sonnet-5-5"],
                ["--judge-backend", "live", "--judge-cmd", f"{cli} codex --model m1",
                 "--judge-model-id", "codex-cli:m1"],
                ["--judge-backend", "live"]]
        self.assertEqual(len(blocks), len(want))
        for shell in filter(None, (shutil.which("bash"), shutil.which("zsh"))):
            for block, words in zip([""] + blocks, [[]] + want):
                with self.subTest(shell=shell, block=block[:80]):
                    typed = f'codex_model=m1\n{start}\n{block}\ncount() {{ echo $#; printf "%s\\n" "$@"; }}\ncount "${{judge_args[@]}}"\n'
                    run = subprocess.run([shell, "-c", typed], capture_output=True, text=True, check=True, timeout=60)
                    lines = run.stdout.splitlines()
                    self.assertEqual((int(lines[0]), [w for w in lines[1:] if w]), (len(words), words))

    def test_step_8b_adds_its_rule_to_the_pack_as_it_is_today_and_the_run_accepts_it(self):
        """The rule block, run on a copy of the repository's own pack: it compiles to one more clause under a version
        with no published contract, so run_case_set.py does not refuse it; a second paste changes nothing."""
        step = GUIDE[GUIDE.index("## 8b. "):GUIDE.index("## 9. ")]
        block = next(b for b in bash_blocks(step) if b.startswith("python3 - <<'PY'"))
        code = block.split("\n", 1)[1].rsplit("\nPY", 1)[0]
        pack = pathlib.Path("packs") / "airline-support-outcomes"
        with tempfile.TemporaryDirectory() as t:
            tree = pathlib.Path(t)
            for name in ("scripts", "contracts", str(pack)):
                shutil.copytree(ROOT / name, tree / name)
            for argv in (["init", "-q"], ["add", "."], ["commit", "-qm", "t"]):
                git(*argv, cwd=tree)  # the helper that leaves the developer's git config (commit signing) out

            def run(*argv):
                return subprocess.run([sys.executable, *argv], cwd=tree, capture_output=True, text=True, timeout=120)
            before = (tree / pack / "pack-source.yaml").read_text()
            added = run("-c", code)
            self.assertEqual(added.returncode, 0, added.stderr)
            version = re.search(r'^pack_version: "(.*)"$', added.stdout.strip(), flags=re.M).group(1)
            self.assertNotIn(f'pack_version: "{version}"', before)
            compiled = run("scripts/pack_compile.py", "compile", str(pack / "pack-source.yaml"), "--out", str(pack / "compiled"))
            self.assertEqual(compiled.returncode, 0, compiled.stdout + compiled.stderr)
            self.assertEqual(json.loads(compiled.stdout)["clauses"], 10)
            handoff = run("scripts/published_contracts.py", "handoff", "--spec", str(pack / "compiled" / "compiled.json"),
                          "--snapshot-dir", "snap")
            self.assertEqual(handoff.returncode, 0, handoff.stderr)
            self.assertIsNone(json.loads(handoff.stdout)["sha256"])
            # the compile only rewrites files the repository has, so the step's `git checkout` puts all of it back
            self.assertEqual(git("status", "--porcelain", "--untracked-files=all", "--", str(pack), cwd=tree).count("??"), 0)
            again = run("-c", code)
            self.assertNotEqual(again.returncode, 0)
            self.assertIn("changes of your own", again.stderr)
        self.assertIn("git checkout -- packs/airline-support-outcomes\n", step)
        # compile, the month and the check, each only if the one before it passed, so a stale page is never checked
        joined = next(re.sub(r"\\\n\s*", " ", b) for b in bash_blocks(step) if "run_case_set.py" in b)
        first, month, check = joined.split(" &&\n")
        self.assertIn(f"pack_compile.py compile {pack}/pack-source.yaml", first)
        for words in (f"--spec {pack}/compiled/compiled.json", "--from 2025-11-01 --to 2025-11-30",
                      "--payloads selected --seal --out ./tfr-month"):
            self.assertIn(words, month)
        self.assertEqual(check, "capsulectl book report check --profile tau2 --page ./tfr-month/report.html")

    def test_the_guide_steps_are_numbered_in_order(self):
        steps = [int(n) for n in re.findall(r"^## (\d+)\. ", GUIDE, flags=re.M)]
        self.assertEqual(steps, list(range(1, 11)))


if __name__ == "__main__":
    unittest.main()
