"""demo/quickstart/RUNBOOK.md and tests/quickstart_guide.sh (which runs it) say the same commands.

The script is the guide's run, so a command the guide shows and the script does not run is untested text,
and a flag the script uses and the guide lacks is a step a reader cannot follow (evidencebook-skills#748).

    python3 -m unittest tests.test_quickstart_guide
"""
import pathlib
import re
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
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


def guide_runs():
    """Each `scripts/run_case_set.py` command of the guide as (spec, from, to, seal, out, payloads)."""
    runs = []
    for block in re.findall(r"```console\n(.*?)```", GUIDE, flags=re.S):
        for command in re.split(r"\n\$ ", "\n" + block):
            command = re.sub(r"\\\n\s*", " ", command)
            if "scripts/run_case_set.py" not in command:
                continue
            flag = lambda name: (re.search(rf"--{name} (\S+)", command) or [None, None])[1]
            runs.append((flag("spec"), flag("from"), flag("to"), "--seal" in command, flag("out"),
                         flag("payloads") or "none"))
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
    runs = []
    for name, sp, a, b, payloads in re.findall(r'^run_pack (\S+) "\$(\w+)" (\S+) (\S+) \S+ (\w+)$', script, flags=re.M):
        a, b = a.strip('"').lstrip("$"), b.strip('"').lstrip("$")
        runs.append((assigned[sp], assigned.get(a, a), assigned.get(b, b),
                     '--from "$from" --to "$to"' in command and "--seal" in command.split(), f"./{name}"
                     if '--out "./$name"' in command else None,
                     payloads if '--payloads "$payloads"' in command else None))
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
                         ('run_pack airline-week', 'run_pack airline-wk'),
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
                ("guide", GUIDE, "--out ./eu-month", "--out ./eu-week\n"),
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

    def test_the_guide_steps_are_numbered_in_order(self):
        steps = [int(n) for n in re.findall(r"^## (\d+)\. ", GUIDE, flags=re.M)]
        self.assertEqual(steps, list(range(1, 11)))


if __name__ == "__main__":
    unittest.main()
