---
name: everyday-rules
description: Check, recompile and run the Everyday Rules pack, the supported pack that judges the 13 semantic rows of the Everyday Rules set against one evidence bundle. Use when someone asks to validate, change or recompile packs/everyday-rules, or to judge a bundle against its rows.
---
# Everyday Rules pack

> **Pack-author skill.** For whoever maintains or runs this example pack, not for an agent buying, selling or
> adjudicating; the agent skills teach only five verbs (check, record, ask, verify, show). This skill keeps the
> pack's commands.

`packs/everyday-rules` is a supported pack whose judged rows run after the fact only
(actionstate#1842): never offer them as a check before or during an act. `pack-source.yaml` is the source, `compiled/` is what the compiler writes from it, and
`fixtures/cases.json` holds hand-written labelled cases for all 13 rows (2, 8, 9, 10, 11, 12, 14, 21, 22, 24, 25,
26, 27). The pack's own README is `packs/everyday-rules/README.md`. The general procedure for drafting and judging
an outcome pack is [`outcome-pack-author`](../outcome-pack-author/SKILL.md), and the nightly run is
[`daily-judge-and-close`](../daily-judge-and-close/SKILL.md); read them there, this file repeats none of it.

`validate` and `compile` are `capsulectl book pack`, in the `capsulectl-book` plugin of release `actionstate/v0.45.0` or later.

Of the commands below only `check_catalog.py` needs capsule-engine: it compiles every pack, and `validate` and
`compile` of an admission pack ask the Go command `capsule-engine admission validate` (a live pack, the Python package:
`pip install -e engine/python`). Build the Go command with
`(cd engine/go && go build -o ~/.local/bin/capsule-engine ./cmd/capsule-engine)` and have it on `PATH` (or `$CAPSULE_ENGINE`).

Run from the repository root. Install the scripts' requirements first: `pip install -r scripts/skills-requirements.txt`.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## Commands

| To | Run |
|---|---|
| Check the source | `capsulectl book pack validate packs/everyday-rules/pack-source.yaml` (prints `"valid": true`) |
| Recompile after editing the source | `capsulectl book pack compile --out packs/everyday-rules/compiled packs/everyday-rules/pack-source.yaml`, then `git diff packs/everyday-rules/compiled` shows what the edit changed |
| Check that the catalog still matches the pack | `python3 compiler/check_catalog.py` |
| Check each row asks one question | `python3 -m unittest judge.tests.test_everyday_questions` with `PYTHONPATH=judge:compiler` |
| Judge one evidence bundle | `python3 judge/judge_bundle.py --bundle BUNDLE.json --pack packs/everyday-rules/compiled/compiled.json --generated-at 2026-12-21T00:00:00Z --out RESULT.json` (add `--rule-ids 8,9,26` for a subset) |

`judge_bundle.py` first verifies the file with `capsulectl` and refuses one that reads INVALID (never add `--skip-verify`
yourself). It writes `RESULT.json` and, beside it, `RESULT.judge.json`. A bundle whose payloads are withheld
returns every row `not_evaluable` without calling a judge, as does a bundle that declares itself incomplete or
discloses no record (`judge/judge_bundle.py:510-525`); a bundle with disclosed records calls the Jev judge
(`judge/judges/jev_judge.py`), which needs its own model configuration.

## Never

- Judge a row the pack does not hold: the deterministic half of a rule is out of scope and its verdict is never
  asserted here.
- Edit `compiled/` by hand; change `pack-source.yaml` and recompile.
- Claim a result without a judge having read the bundle. No model has been run against the labelled cases yet.

## Failures

The R1 failure object is not built for this pack's commands yet (capsule-evidence#1039; surfaces in
evidencebook#2430). Read a failure from the command's own message and exit status.
