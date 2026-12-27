"""examples/quickstart/RUNBOOK.md and judge/tests/quickstart_guide.sh (which runs it) say the same commands.

The script is the guide's run, so a command the guide shows and the script does not run is untested text,
and a flag the script uses and the guide lacks is a step a reader cannot follow (evidencebook-skills#748).

    python3 -m unittest tests.test_quickstart_guide
"""
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "judge" / "tests"))

from test_quickstart_setup import git  # noqa: E402

GUIDE = (ROOT / "examples" / "quickstart" / "RUNBOOK.md").read_text()
SCRIPT = (ROOT / "judge" / "tests" / "quickstart_guide.sh").read_text()
SETUP = (ROOT / "examples" / "quickstart" / "setup.sh").read_text()

# each: a fragment the guide shows and the same fragment the script runs
SHARED = [
    "book window init --profile tau2 --period none",
    "store init --profile tau2",
    "--no-handoff --out ./tau2",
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
    """Each `judge/run_case_set.py` command of the guide as (spec, from, to, seal, out, payloads, jobs): those of the
    shipped packs, or with SPEC_IS_MINE step 8a's."""
    runs = []
    for block in bash_blocks():
        for command in re.sub(r"\\\n\s*", " ", block).split("\n"):
            if "judge/run_case_set.py" not in command:
                continue
            flag = lambda name: (re.search(rf"--{name} (\S+)", command) or [None, None])[1]
            if flag("out") == "./tfr-report":  # step 8b's live change, run by its own test below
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
    command = re.sub(r"\\\n\s*", " ", re.search(r"python3 \"\$REPO/judge/run_case_set\.py\".*", body, flags=re.S).group(0))
    command = command.split("\n")[0]
    assigned = dict(re.findall(r"^([A-Z_]+)=\$REPO/(\S+)$", script, flags=re.M))
    assigned.update(re.findall(r"^(DAY)=(\S+)$", script, flags=re.M))
    one_job = re.search(r"^  local jobs=(\d+);", body, flags=re.M)
    many_jobs = re.search(r'\[\[ "\$name" == \*-report \]\] && jobs=(\d+)', body)
    on_line = re.search(r"--jobs (\d+)", command)  # a flag on the command beats the environment
    runs = []
    for name, sp, a, b, payloads in re.findall(r'^run_pack (\S+) "\$(\w+)" (\S+) (\S+) \S+ (\w+)$', script, flags=re.M):
        a, b = a.strip('"').lstrip("$"), b.strip('"').lstrip("$")
        runs.append((assigned[sp], assigned.get(a, a), assigned.get(b, b),
                     '--from "$from" --to "$to"' in command and "--seal" in command.split(), f"./{name}"
                     if '--out "./$name"' in command else None,
                     payloads if '--payloads "$payloads"' in command else None,
                     int(on_line[1]) if on_line else int(many_jobs[1]) if many_jobs and name.endswith("-report")
                     and 'RUN_CASE_SET_JOBS=$jobs ' in body else int(one_job[1])))
    return runs


def weekly_runs(text):
    """Each `judge/run_weekly.py` command of TEXT (guide or script) as (profile, spec, date, out, ratings, rater-ref,
    role, qualification,
    stated-by), in
    order. The spec is the compiled pack's path, written out (the guide) or as "$EU" (the script)."""
    runs = []
    for command in re.findall(r"judge/run_weekly\.py\"?((?:\\\n|[^\n])*)", text):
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
        self.assertEqual(len(guide_runs()), 3)

    def test_the_comparison_sees_a_change_on_either_side(self):
        base = script_runs()
        self.assertEqual(base, guide_runs())
        for old, new in (('--seal --capsulectl', '--capsulectl'), ('AIRLINE=$REPO/packs/airline-support-outcomes',
                         'AIRLINE=$REPO/packs/other'), ('--from "$from" --to "$to"', '--from "$from"'),
                         ('run_pack airline-report', 'run_pack airline-rpt'), ('&& jobs=8', '&& jobs=4'), ('local jobs=1;', 'local jobs=6;'),
                         ('--seal --capsulectl', '--seal --jobs 2 --capsulectl'),
                         ('eu-rated "$EU" "$DAY" "$DAY" 50 none', 'eu-rated "$EU" "$DAY" "$DAY" 50 selected'), ('--payloads "$payloads" ', '')):
            with self.subTest(change=old):
                self.assertNotEqual(script_runs(SCRIPT.replace(old, new)), base)

    def test_the_weekly_blind_check_is_the_same_in_both(self):
        """#857: the sample (paused for the person), then the same command given their ratings; EU pack, one week."""
        eu = "packs/eu-ai-act-obligations/compiled/compiled.json"
        want = [("tau2", eu, "2025-06-05", "./eu-weekly", None, None, None, None, None),
                ("tau2", eu, "2025-06-05", "./eu-weekly", "./eu-ratings.json", "demo-model-session",
                 '"demo rater (a model session)"', '"none: a model session given the blind packets alone"', "designator")]
        self.assertEqual(weekly_runs(GUIDE), want)
        # The script also runs the sample a second time, to check what the guide says of a repeat.
        self.assertEqual(weekly_runs(SCRIPT), want[:1] + want)
        self.assertIn('EU=$REPO/packs/eu-ai-act-obligations/compiled/compiled.json', SCRIPT)

    def test_the_weekly_check_comes_after_the_first_eu_report_and_before_the_rated_one_in_both(self):
        """The first report judges what the sample is drawn from; the rated report, built once, after the ratings are
        sealed, pairs them."""
        for name, text, first_report, rated in (
                ("guide", GUIDE, "--out ./eu-report ", "--out ./eu-rated "),
                ("script", SCRIPT, "run_pack eu-report ", "run_pack eu-rated ")):
            with self.subTest(text=name):
                first, last = text.index("judge/run_weekly.py"), text.rindex("judge/run_weekly.py")
                self.assertLess(text.index(first_report), first)
                self.assertLess(last, text.index(rated))
                self.assertLess(text.index("--ratings ./eu-ratings.json"), text.index(rated))
                self.assertEqual(text.count(rated), 1)

    def test_the_script_checks_the_regrades_state(self):
        """Without ratings the sealed Result states none; with them, rated with one pair per rating sealed."""
        self.assertIn('[[ "$rc" -eq 3 ]]', SCRIPT)
        self.assertIn('"$(regrades ./eu-report)" == "none 0"', SCRIPT)
        self.assertIn('"$(regrades ./eu-rated)" == "rated $rated"', SCRIPT)
        self.assertIn('stub_rater.py', SCRIPT)
        self.assertNotIn("stub_rater", GUIDE)

    def test_the_guide_says_who_rates_and_where_the_qualification_is_stated(self):
        for words in ("**Who rates.**", "who the rater is, and why they are qualified, stays your responsibility", "In the quickstart demo the rater is a dedicated model session given the packets folder alone", "although a model session made them, and each sealed rating's `rater_ref` says `demo-model-session`", "**What they are given.**", "./eu-weekly/week-2025-W23-blind-packets",
                      "**Where the rater's qualification is stated.**", "as stated and never verified",
                      '"state": "rated"', "is a finding that the agent complies, or does not comply, with the EU AI Act",
                      "not a finding that any agent complies, or does not comply, with the EU AI Act",
                      "an example pack, not a supported one",
                      '"rated_at": "2026-12-04T14:05:00-06:00"', "evidencebook-skills/issues/863"):
            with self.subTest(words=words):
                self.assertIn(words, " ".join(GUIDE.split()))
        self.assertNotIn("does not run the weekly blind check", GUIDE)

    def test_the_guide_asks_for_no_github_sign_in(self):
        """The set-up installs from a public company release (#3038): gh is optional, and only checks the signature."""
        # a "Status" line records what a hand run used; it is not an instruction
        words = " ".join(" ".join(l for l in GUIDE.splitlines() if not l.startswith("Status")).split())
        self.assertNotIn("gh auth login", words)
        self.assertIn("`gh` 2.68 or later is optional: with it, the set-up also checks the release's signature (no sign-in needed)", words)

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
        self.assertIn("examples/quickstart/setup.sh", GUIDE)
        for typed in ("V=$(", "gh release download", "git clone", "python3 -m venv", "pip install"):
            with self.subTest(typed=typed):
                self.assertNotIn(typed, GUIDE)

    def test_the_period_is_the_one_recorded_day_in_both(self):
        self.assertIn("--from 2025-06-05 --to 2025-06-05", GUIDE)
        self.assertIn("DAY=2025-06-05\n", SCRIPT)
        for text in (GUIDE, SCRIPT):
            self.assertNotIn("2025-11", text)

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

    def test_step_8a_judges_the_readers_own_pack_over_the_recorded_day(self):
        self.assertEqual(guide_runs(spec_is_mine=True),
                         [(MY_PACK, "2025-06-05", "2025-06-05", True, "./my-report", "selected", 1)])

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
        judged = [c for c in commands if "judge/run_case_set.py" in c]
        self.assertEqual(len(judged), 5)
        for command in judged:
            self.assertTrue(command.removesuffix(" &&").endswith(' "${judge_args[@]}"'), command)
        for command in (c for c in commands if "judge/run_weekly.py" in c):
            self.assertNotIn("judge", command.replace("judge/run_weekly.py", ""))

    def test_step_5s_blocks_hand_run_case_set_the_flags_it_reads(self):
        """Step 2's empty array, each judge block, then every word a step 8 command receives, an empty one included
        (zsh passes one for an array never set, which run_case_set.py refuses), in bash and in zsh."""
        start = next(b for b in bash_blocks() if "judge_args=()" in b).splitlines()[-1]
        self.assertEqual(start, "judge_args=()")
        blocks = [b for b in bash_blocks() if b.startswith("judge_args=")]
        cli = "python3 judge/judges/cli_judge.py --cli"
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
            for name in ("compiler", "judge", "wording", str(pack)):
                shutil.copytree(ROOT / name, tree / name, ignore=shutil.ignore_patterns("__pycache__"))
            for argv in (["init", "-q"], ["add", "."], ["commit", "-qm", "t"]):
                git(*argv, cwd=tree)  # the helper that leaves the developer's git config (commit signing) out

            def run(*argv):
                return subprocess.run([sys.executable, *argv], cwd=tree, capture_output=True, text=True, timeout=120)
            before = (tree / pack / "pack-source.yaml").read_text()
            added = run("-c", code)
            self.assertEqual(added.returncode, 0, added.stderr)
            version = re.search(r'^pack_version: "(.*)"$', added.stdout.strip(), flags=re.M).group(1)
            self.assertNotIn(f'pack_version: "{version}"', before)
            # the Go compiler behind `capsulectl book pack`
            engine = os.environ.get("CAPSULE_ENGINE")
            if not engine:
                self.skipTest("CAPSULE_ENGINE names no capsule-engine built from engine/go")
            compiled = subprocess.run([engine, "pack", "compile", str(pack / "pack-source.yaml"), "--out", str(pack / "compiled")],
                                      cwd=tree, capture_output=True, text=True, timeout=120)
            self.assertEqual(compiled.returncode, 0, compiled.stdout + compiled.stderr)
            self.assertEqual(json.loads(compiled.stdout)["clauses"], 10)
            handoff = run("compiler/published_contracts.py", "handoff", "--spec", str(pack / "compiled" / "compiled.json"),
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
        self.assertIn(f"capsulectl book pack compile {pack}/pack-source.yaml", first)
        for words in (f"--spec {pack}/compiled/compiled.json", "--from 2025-06-05 --to 2025-06-05",
                      "--payloads selected --seal --out ./tfr-report"):
            self.assertIn(words, month)
        self.assertEqual(check, "capsulectl book report check --profile tau2 --page ./tfr-report/report.html")

    def test_the_guide_steps_are_numbered_in_order(self):
        steps = [int(n) for n in re.findall(r"^## (\d+)\. ", GUIDE, flags=re.M)]
        self.assertEqual(steps, list(range(1, 11)))

    def test_the_calendar_check_passes_only_the_recorded_day_with_every_case(self):
        """The script's own calendar_days and comparison, on a page as drawn and on changed copies (#1167, #1174)."""
        reader = re.search(r"^calendar_days\(\) \{\n.*?^\}\n", SCRIPT, flags=re.S | re.M).group(0)
        self.assertIn('[[ "$dated" == "$DAY Thursday, June 5 · $count" ]]', SCRIPT)

        def section(day, counted, shown="Thursday, June 5"):
            return (f'<section class="cv-day-section" data-day-section="{day}">'
                    f'<h3 id="h">{shown} · {counted} · judged · 48 not met</h3></section>')

        recorded = section("2025-06-05", "50 conversations")
        pages = {
            "main's words": (recorded, True),
            "a release's words": (section("2025-06-05", "50 cases"), True),
            "a pack's own noun": (section("2025-06-05", "50 sessions"), True),  # #1233
            "no day": ("<p>Thursday, June 5 · 50 conversations</p>", False),
            "a day only in a script": (f"<script>{recorded}</script>", False),
            "a day only in a comment": (f"<!-- {recorded} -->", False),
            "another date shown": (section("2025-06-05", "50 conversations", "Friday, June 6"), False),
            "another year": (section("2026-06-05", "50 conversations"), False),
            "a replay day too": (recorded + section("2026-12-10", "50 conversations"), False),
            "a replay day with no count": (recorded + section("2026-12-10", "Not run"), False),
            "a replay day with no heading": (recorded + '<section data-day-section="2026-12-10"></section>', False),
            "a case missing": (section("2025-06-05", "49 conversations"), False),
        }
        with tempfile.TemporaryDirectory() as tmp:
            dom = pathlib.Path(tmp) / "page.dom"
            for what, (page, passes) in pages.items():
                with self.subTest(what):
                    dom.write_text(page, encoding="utf-8")
                    run = subprocess.run(["bash", "-c", reader + 'calendar_days "$1"', "-", str(dom)],
                                         capture_output=True, text=True, check=True, timeout=60)
                    self.assertEqual(run.stdout.rstrip("\n") == "2025-06-05 Thursday, June 5 · 50", passes, run.stdout)


# A Chrome for the design read: it answers on the debugging pipe with the next of FAKE_READS, one per launch.
FAKE_CHROME = """
import json, os, sys
profile = next(a.split("=", 1)[1] for a in sys.argv if a.startswith("--user-data-dir="))
with open(os.environ["FAKE_LAUNCHES"], "a+") as f:
    f.write(os.path.basename(profile) + "\\n")
    f.seek(0)
    launch = len(f.readlines()) - 1
read = json.loads(os.environ["FAKE_READS"])[launch]
print("stderr of launch", launch, os.environ["FAKE_STDERR"] if launch == 0 else os.environ.get("FAKE_STDERR_ALL", ""), file=sys.stderr, flush=True)
if read == "EXIT":  # Chrome gone before it answers: the debugging pipe closes
    sys.exit(1)
buf = b""
for chunk in iter(lambda: os.read(3, 65536), b""):
    buf += chunk
    while b"\\0" in buf:
        raw, buf = buf.split(b"\\0", 1)
        asked = json.loads(raw)
        result = {"Target.createTarget": {"targetId": "t"}, "Target.attachToTarget": {"sessionId": "s"},
                  "Runtime.evaluate": {"result": {"value": read}}}[asked["method"]]
        os.write(4, json.dumps({"id": asked["id"], "result": result}).encode() + b"\\0")
"""

NO_CARD = {"cards": 0, "sections": ["How it was checked", "Every sealed record", "About this file"]}  # drawn, no case card
NO_READ = {"cards": 0}  # nothing drawn at all: Chrome gave no usable read
DRAWN = {"cards": 5, "sections": ["How it was checked", "Every sealed record", "About this file"], "notices": 1, "perCard": ["1 0 0 1"]}
CRASH = "ERROR: Network service crashed or was terminated, restarting service."


class DesignReadTest(unittest.TestCase):
    """The script's own page_design against a stand-in Chrome (#1176)."""

    def read(self, reads, dump_log="a quiet dump\n", stderr="", stderr_all=""):
        code = re.search(r"^CHROME_CRASH=.*?(?=^# carried BUNDLE)", SCRIPT, flags=re.S | re.M).group(0)
        # the page's 240 s, of which the last 100 are not spent waiting for a card: leave 2 s of waiting
        self.assertEqual(code.count("time.monotonic() + 240 "), 1)
        code = code.replace("time.monotonic() + 240 ", "time.monotonic() + 102 ")
        with tempfile.TemporaryDirectory() as tmp:
            work = pathlib.Path(tmp)
            chrome = work / "chrome"
            chrome.write_text(f"#!/usr/bin/env python3\n{FAKE_CHROME}", encoding="utf-8")  # a shebang cannot quote a path
            chrome.chmod(0o755)
            (work / "chrome-eu.log").write_text(dump_log, encoding="utf-8")
            env = dict(os.environ, FAKE_READS=json.dumps(reads), FAKE_LAUNCHES=str(work / "launches"), FAKE_STDERR=stderr, FAKE_STDERR_ALL=stderr_all)
            run = subprocess.run(
                ["bash", "-c", 'set -euo pipefail\nwork=$1 CHROME=$1/chrome\n'
                 'fail() { echo "FAIL: $*"; exit 1; }\n' + code + "page_design eu 5 none\n", "-", str(work)],
                env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=120)
            launches = (work / "launches").read_text().split()
        return run.returncode, run.stdout, launches

    def test_no_card_after_a_crash_in_either_log_is_read_again_with_a_fresh_profile(self):
        early = f"{CRASH}\n" + "x" * 3000 + "\nthe dump's end\n"  # the crash line is further up than the tail reaches
        for where, logs in {"dump": {"dump_log": early}, "design read": {"stderr": CRASH}}.items():
            with self.subTest(where):
                status, out, launches = self.read([NO_CARD, DRAWN], **logs)
                self.assertEqual(status, 0, out)
                self.assertEqual(launches, ["chrome-design-eu", "chrome-design-eu-retry"], out)
                dump, design = (out.split(f"--- eu: the {w}'s Chrome log")[1].split("--- end of")[0] for w in ("dump", "design read"))
                self.assertIn(CRASH, dump if where == "dump" else design)
                self.assertIn("the dump's end" if where == "dump" else "a quiet dump", dump)
                self.assertIn("stderr of launch 0", design)

    def test_no_card_with_no_crash_fails_on_the_first_read_and_prints_both_logs(self):
        status, out, launches = self.read([NO_CARD])
        self.assertEqual(status, 1, out)
        self.assertEqual(launches, ["chrome-design-eu"], out)
        for printed in ("the page drew no case card", "a quiet dump", "stderr of launch 0", "FAIL: eu: the page does not"):
            self.assertIn(printed, out)

    def test_a_retry_that_fails_too_prints_its_own_log_and_fails(self):
        status, out, launches = self.read([NO_CARD, NO_CARD], dump_log=f"{CRASH}\n")
        self.assertEqual(status, 1, out)
        self.assertEqual(len(launches), 2, out)
        retry_log = out.split("--- eu: the retry's Chrome log")[1]
        self.assertIn("stderr of launch 1", retry_log)
        self.assertIn("FAIL: eu: the page does not carry the current design", retry_log)

    def test_a_drawn_page_with_the_wrong_design_is_not_read_again(self):
        status, out, launches = self.read([dict(DRAWN, notices=0)], dump_log=f"{CRASH}\n")
        self.assertEqual(status, 1, out)
        self.assertEqual(launches, ["chrome-design-eu"], out)
        self.assertIn('"notices": 0', out)

    def test_a_read_chrome_never_gave_is_made_again_and_never_called_a_design_failure(self):
        retries = ["chrome-design-eu", "chrome-design-eu-retry", "chrome-design-eu-retry2"]
        for what, bad, verdict in [
                ("nothing drawn", NO_READ, "Chrome's last read (of 3) drew nothing and its log shows no crash"),
                ("pipe closed", "EXIT", "Chrome gave no usable read of the page in 3 reads")]:
            with self.subTest(what + ", then a drawn page"):
                status, out, launches = self.read([bad, DRAWN])
                self.assertEqual(status, 0, out)
                self.assertEqual(launches, retries[:2], out)
            with self.subTest(what + ", three times"):
                status, out, launches = self.read([bad, bad, bad])
                self.assertEqual(status, 1, out)
                self.assertEqual(launches, retries, out)
                self.assertIn(f"FAIL: eu: {verdict}", out)
                self.assertIn("not a finding about the page", out)
                self.assertNotIn("does not carry the current design", out)

    def test_the_verdict_names_the_last_reads_evidence_not_the_mix_of_reads(self):
        # a card-less read with a crash, a closed pipe, then nothing drawn and no crash: undecided, and only the last read said so
        status, out, launches = self.read([NO_CARD, "EXIT", NO_READ], stderr=CRASH)
        self.assertEqual(status, 1, out)
        self.assertEqual(len(launches), 3, out)
        self.assertIn("FAIL: eu: Chrome's last read (of 3) drew nothing and its log shows no crash", out)

    def test_nothing_drawn_with_a_crash_in_the_last_reads_log_is_a_chrome_failure(self):
        status, out, _ = self.read([NO_READ] * 3, stderr=CRASH, stderr_all=CRASH)
        self.assertEqual(status, 1, out)
        self.assertIn("FAIL: eu: Chrome gave no usable read of the page in 3 reads", out)

    def test_a_card_less_page_whose_last_read_crashed_is_a_chrome_failure(self):
        status, out, launches = self.read([NO_CARD] * 3, stderr=CRASH, stderr_all=CRASH)
        self.assertEqual(status, 1, out)
        self.assertEqual(len(launches), 3, out)
        self.assertIn("FAIL: eu: Chrome gave no usable read of the page in 3 reads", out)
        self.assertNotIn("does not carry the current design", out)

    def test_an_earlier_reads_crash_does_not_decide_the_last_reads_verdict(self):
        # the dump and the first read crashed; the retry drew the page, without a card and without a crash: the page's own failing
        status, out, launches = self.read([NO_CARD, NO_CARD], dump_log=f"{CRASH}\n", stderr=CRASH)
        self.assertEqual(status, 1, out)
        self.assertEqual(len(launches), 2, out)
        self.assertIn("FAIL: eu: the page does not carry the current design", out)
        self.assertNotIn("FAIL: eu: Chrome gave no usable read", out)


class WriteARule(unittest.TestCase):
    """examples/quickstart/WRITE-A-RULE.md, whose command blocks the script runs as written (evidencebook#3572)."""
    PAGE = (ROOT / "examples" / "quickstart" / "WRITE-A-RULE.md").read_text()

    def test_the_script_runs_the_pages_own_blocks(self):
        self.assertIn('"$REPO/examples/quickstart/WRITE-A-RULE.md" >"$work/write-a-rule.sh"', SCRIPT)
        self.assertEqual(len(bash_blocks(self.PAGE)), 3, "rule, run, check")
        self.assertIn("book report check --profile tau2 --page", bash_blocks(self.PAGE)[-1])

    def test_the_runbook_steps_it_sends_a_reader_to_exist(self):
        steps = re.search(r"Follow steps ([\d, and]+) of the", self.PAGE).group(1)
        self.assertEqual(re.findall(r"\d+", steps), ["1", "2", "6", "7"])  # set up, enter it, book, backfill
        for n in re.findall(r"\d+", steps):
            self.assertRegex(GUIDE, rf"(?m)^## {n}\. ")

    def test_it_names_every_field_a_condition_may_read(self):
        sys.path[:0] = [str(ROOT / "judge"), str(ROOT / "compiler")]
        import report_spec
        row = report_spec.case_row("c", {"case": {"benchmark": "tau2", "domain": "airline", "task_id": 0, "trial": 0},
                                         "agent_interaction": {"messages": []}}, "2025-06-05", None)
        line = next(l for l in self.PAGE.splitlines() if l.startswith("In `assert`"))
        for field in (k for k in row if not k.startswith("__")):
            self.assertIn(f"`{field}`", line)


if __name__ == "__main__":
    unittest.main()
