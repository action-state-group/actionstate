"""docs/OUTCOME-REPORT-QUICKSTART.md and tests/quickstart_guide.sh (which runs it) say the same commands.

The script is the guide's run, so a command the guide shows and the script does not run is untested text,
and a flag the script uses and the guide lacks is a step a reader cannot follow (evidencebook-skills#748).

    python3 -m unittest tests.test_quickstart_guide
"""
import pathlib
import re
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
GUIDE = (ROOT / "docs" / "OUTCOME-REPORT-QUICKSTART.md").read_text()
SCRIPT = (ROOT / "tests" / "quickstart_guide.sh").read_text()

# each: a fragment the guide shows and the same fragment the script runs
SHARED = [
    "store init --profile tau2",
    "--case-books --no-handoff --spread-month 2025-11 --seed 1",
    "book backfill run --profile tau2 --case-books --source ./tau2/rows.jsonl",
    "cases --plan ./tau2 --pass ./tau2/pass.json",
    "book case publish --profile tau2 --case",
    "packs/airline-support-outcomes/compiled/compiled.json",
    "packs/eu-ai-act-obligations/compiled/compiled.json",
    "--holder-checkpoint-key",
    "install --quiet pyyaml rfc8785 jsonschema jevals==0.1.4",
    "--seal",
    "book report check --profile tau2 --page",
    "book case list --profile tau2",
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

    def test_every_shared_command_is_in_both(self):
        for fragment in SHARED:
            with self.subTest(fragment=fragment):
                self.assertIn(fragment, GUIDE)
                self.assertIn(fragment, SCRIPT)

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
        for word in ("bookfixture", "tau2-pass", "go build"):
            with self.subTest(word=word):
                self.assertNotIn(word, GUIDE)

    def test_the_guide_credits_the_benchmark(self):
        self.assertRegex(GUIDE, r"tau2-bench.{0,80}Sierra|Sierra.{0,80}tau2-bench")

    def test_the_guide_steps_are_numbered_in_order(self):
        steps = [int(n) for n in re.findall(r"^## (\d+)\. ", GUIDE, flags=re.M)]
        self.assertEqual(steps, list(range(1, len(steps) + 1)))


if __name__ == "__main__":
    unittest.main()
