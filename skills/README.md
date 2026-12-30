# The skills

This directory is the repository's one skill tree: every skill lives in its own
directory here, with its `SKILL.md`, a byte-identical `AGENTS.md`, and any `assets/` or
`references/` it reads. Nothing outside `skills/` is a skill. `judge/tests/test_skill_tree.py`
holds that layout.

`outcome-pack-author` is the one authoring path for an outcome pack: an agent drafts
`pack-source.yaml`, the person edits it, and `capsulectl book pack compile` and
`compiler/evidence_contract.py` compile it. It replaced `evaluation-compiler` and
`evidence-contract-compile`. The two cron skills run what it compiles (see "Running the two cron skills").

## The skills, and where each one lives

| # | Skill | Here | Status |
|---|---|---|---|
| 0 | `outcome-pack-author` | [`outcome-pack-author/SKILL.md`](outcome-pack-author/SKILL.md) | runnable: draft `pack-source.yaml`, then `capsulectl book pack compile`, `compiler/evidence_contract.py`, `judge/report.sh` |
| 2 | `daily-judge-and-close` | [`daily-judge-and-close/SKILL.md`](daily-judge-and-close/SKILL.md) | runnable: `judge/run_daily.py` |
| 3 | `weekly-blind-expert` | [`weekly-blind-expert/SKILL.md`](weekly-blind-expert/SKILL.md) | runnable: `judge/run_weekly.py` |
| 5 | `evidencebook-report` | [`evidencebook-report/SKILL.md`](evidencebook-report/SKILL.md) | drafted: the three grades (narrated, sealed and checked, stamped) over `capsulectl book result build`, `report build --seal`, `report check`; `judge/report.sh --seal`, `compiler/packs.py`, `judge/narration_check.py` |
| 6 | `terms-pack-author` | [`terms-pack-author/SKILL.md`](terms-pack-author/SKILL.md) | runnable: `compiler/studio/terms` (lint, test, run, verify, compare, publish) over a deal terms pack |
| 7 | `buy-with-evidence` | [`buy-with-evidence/SKILL.md`](buy-with-evidence/SKILL.md) | agent skill; demo host, step A: the ARD demo's tools (`docs/skills/design/ard-buyer-seller-skills.md`) |
| 8 | `sell-with-evidence` | [`sell-with-evidence/SKILL.md`](sell-with-evidence/SKILL.md) | agent skill; demo host, step A: the ARD demo's seller process |
| 9 | `adjudicate-deal` | [`adjudicate-deal/SKILL.md`](adjudicate-deal/SKILL.md) | agent skill; demo host, step A: the ARD demo's adjudicator window (its own capsulectl-deal profile) |
| 10 | `otel-capsules` | [`otel-capsules/SKILL.md`](otel-capsules/SKILL.md) | agent skill; record and verify through capsule-emit's released Python library: add capsules to an app that already uses OpenTelemetry (capsule-emit#522) |
| 11 | `everyday-rules` | [`everyday-rules/SKILL.md`](everyday-rules/SKILL.md) | pack-author skill: validate, recompile and run `packs/everyday-rules` (`capsulectl book pack`, `judge/judge_bundle.py`) |
| 12 | `airline-support` | [`airline-support/SKILL.md`](airline-support/SKILL.md) | pack-author skill: the airline support outcomes pack and its demo-only admission pack |
| 13 | `tau2-live` | [`tau2-live/SKILL.md`](tau2-live/SKILL.md) | pack-author skill: run and check `examples/tau2-live`, the live airline support demo |
| 14 | `ard-operator` | [`ard-operator/SKILL.md`](ard-operator/SKILL.md) | operator skill: set up, seed, open and reset the ARD demo (`examples/ard/setup.sh`, `demo.py`, `countersigner.py`, `goose/open-windows.py`, `testbed.sh`), with each command's failure |
| 4 | `capsulectl` (thin verb skill) | **not here** | ships with capsule-evidence at `capsulectl/skills/capsulectl/`, generated from `spec.yaml` |

## Two kinds of skill: agent skills and pack-author skills

**Agent skills** teach five verbs and nothing else (Steven's ruling, 2026-11-25): **check** before an act,
**record** what was done, **ask** the other side for evidence, or answer when it asks, **verify** what comes back, and **show** a card
or a receipt. Each agent skill has one table, "The five verbs", that maps each verb to the existing command,
host tool or library call; no command is renamed or added. Commands outside the five (setting up a store or a
profile, plugins, windows, judges, contracts, `x-deal-v0` sales) are expert commands: an agent skill names none
of them in its own text, and keeps any it still needs in its `references/`. `judge/tests/test_five_verbs.py` holds
this. The agent skills here are `buy-with-evidence`, `sell-with-evidence`, `adjudicate-deal`,
`evidencebook-report` and `otel-capsules`, which teaches a coding agent to record and verify through
capsule-emit's library calls in an app that already uses OpenTelemetry.

**Pack-author skills** are for whoever writes and runs a Terms Pack, and keep their authoring commands:
`outcome-pack-author`, `daily-judge-and-close`, `weekly-blind-expert`,
`terms-pack-author` and the product skills for the packs and demo they name (`everyday-rules`,
`airline-support`, `tau2-live`, `ard-operator`). No agent buying, selling or adjudicating loads them; `evidencebook-report` runs
`daily-judge-and-close`'s judge step only to judge a pack's cases for a sealed report.

In commerce there is one card, `standard_history` (the History card), with `history_card/2` as its continuity
proof. A Mesh inference node's service card and its liar-catch checks are Mesh's own exception, not a second
commerce card.

Skill 4 is consumed, not vendored. Nothing in this repo copies its `SKILL.md`/`AGENTS.md` or
`spec.yaml` — a customer installs `capsulectl` and gets that skill with it. Duplicating the
files here would create a second copy that drifts from the binary it describes.

## Why skills 0, 2 and 3 are not `spec.yaml`-rendered

capsule-evidence renders skills from a `skill-spec/v0` document (`capsulectl/skills/SKILL-SPEC.md` there), so
that `SKILL.md` and `AGENTS.md` come out byte-identical from one source. That format is scoped,
by its own text, to thin tool-calling skills:

> "A **thin, tool-calling skill** — the shape this format is for — may call verbs, validate a
> contract, request evidence, verify a bundle, or inspect a result. It never reasons about
> business meaning... Contrast a **reasoning-heavy** skill (a compiler that decomposes a value
> proposition into axes and writes new instructions) — that shape does not fit this
> schema... See `outcome-pack-author`'s `SKILL.md`."

`outcome-pack-author` *is* that reasoning-heavy author (it decomposes a value proposition into
criteria). `daily-judge-and-close` and `weekly-blind-expert` judge, sample, and blind a rater —
also reasoning, not a closed verb list. Forcing any of the three into `skill-spec/v0` would mean
either misstating their verb surface or stripping the reasoning out.

So all three are hand-authored `SKILL.md` prose, in the same voice and rigor as the
`outcome-pack-author` skill, with `AGENTS.md` a literal byte-identical copy — Claude Code and
Codex read the same text. Only skill 4 goes through `skillgen`, because only skill 4 is thin.
This is the intended pattern for reasoning-heavy skills: hand-authored `SKILL.md`, with
`AGENTS.md` a byte-identical copy.

## Running the two cron skills

Both run with `capsulectl` built from `capsule-evidence` main and its `capsulectl-book` plugin, over a
book profile whose case shelf holds one case book per support ticket (`book backfill run
--case-books`, then `book case publish --case` for each conversation). The daily skill seals its
clause reports and Closes in the case books; the weekly skill's manifest, ratings, summaries and
Close go in the profile's own book. Each has an exercise script that performs exactly the skill's steps,
calling only the verbs the skill lists:

```sh
# nightly: judge yesterday's cases, seal one report per case, seal the day's Close
python3 judge/run_daily.py --profile NAME --spec COMPILED.json \
    --judge-cmd "PINNED_JUDGE_COMMAND" --judge-model-id MODEL_ID --date YYYY-MM-DD --out RUN_DIR
# weekly: seal the sample, then pause (exit 3) for the designated rater's blind ratings ...
python3 judge/run_weekly.py --profile NAME --spec COMPILED.json --date YYYY-MM-DD --out RUN_DIR
# ... and resume with them: ratings, calibration summary (k of n), the week's Close
python3 judge/run_weekly.py --profile NAME --spec COMPILED.json --date YYYY-MM-DD --out RUN_DIR --ratings RATINGS.json
```

`COMPILED.json` is a compiled contract at `packs/<name>/compiled/compiled.json`, for example
`capsulectl book pack compile packs/airline-support-outcomes/pack-source.yaml --out packs/airline-support-outcomes/compiled`;
`run_daily.py` takes the repository root from its own location, so the spec's depth does not matter.
`run_weekly.py` also needs the pack's `sample_policy` (`stratify_by`, `seed`, `per_stratum`). Set up the profile it
runs on with one book and no window, `capsulectl book window init --profile NAME --period none` and then
`capsulectl store init --profile NAME`: a store made by `store init` alone is split by month, and `capsulectl`
refuses its week Close for a week across two months. Run it once per pack, each with its own `--out`; the
ratings file is `[{packet_id, rating, rated_at, rater_ref?, rater?}]`, one entry per blind packet, where `rated_at` is
when the rater rated it (RFC 3339 with a UTC offset, such as `2026-11-03T14:05:00-06:00`). Each new rating also needs the rater's role and qualification, as stated and never
verified, and who stated them: `rater {role, qualification, stated_by}` in the entry, or `--rater-ref` with
`--rater-role`, `--rater-qualification` and `--stated-by rater|designator`.
`everyday-rules` does not run through these skills: it compiles to `packs/everyday-rules/compiled/`
and is judged with `judge/judge_bundle.py`.

A case belongs to the UTC day of its first source row (the earliest source time among the rows
imported into its book), whenever it was imported: the run for that day judges it, and only that
day's week samples it. That time is the source's own, self-attested, not witnessed. The cron never judges a ticket imported after its day's run: run
`run_daily.py --date <its day>`, or `report.sh` over the range, to judge it. A run closes the previous day, since `book
close` refuses a day that has not ended. Each Close covers what its case book committed that day,
so the reports a run seals on D+1 for day D's cases are covered by the Close for D+1, and a ticket
imported long after its day is in the Close for its import day. The weekly run writes the blind packets to a
directory beside its run directory; give the reviewer that directory and nothing else.

`packs/tau2-airline-policy/compiled/compiled.json` is the compiled spec for the tau2 airline demo. Its counterparty
is a marked sample placeholder: the demo contract has none, and `capsulectl book close` requires
the flag today. The judge is any
command that reads one case on stdin and prints `{"verdict", "rationale"}`; no model runs in
this repository. `judge/tests/stub_judge.py` and `judge/tests/stub_rater.py` are deterministic stand-ins
for the judge and the designated rater. `judge/tests/fresh_env.sh` and `judge/tests/fresh_env_outcomes.sh` run both
skills end to end on case books (in `scripts/skills-check.sh` and fast.yml, `fresh_env.sh` in the
`obligations-report` part and `fresh_env_outcomes.sh` in `obligations-outcomes`),
and `judge/tests/test_cron_day_rule.py` shows the day rule with a ticket imported long after its day.

Still pending: the `capsulectl-engine` plugin (`fold run --clause ID --profile NAME`) for
`tier: recomputed` clauses. Until it exists the daily skill runs such a clause through the
checker `judge/run_daily.py` registers for its id (`RECOMPUTE_CHECKS`), as the airline pack's
`within_fare_rules` does in `judge/tests/fresh_env_outcomes.sh`; a recomputed clause with no
registered checker stops the run.

## Record family — named here, not defined here

`contract-compile/v1`, `evaluation-report/v1`, `close/v1`, `sample-manifest/v1`,
`human-rating/v1`, `calibration-summary/v1` are referenced below by name and shape only. Their
JSON schemas belong to the judge record family spec; this repo does not define or fork a second
copy, and record names are kept in step with the monthly aggregation stage that consumes them.

## Calibration is k of n

`calibration-summary/v1` reports agreement as k of n, never a score. The estimators in
`docs/skills/calibration-sampling-spec.md` are marked superseded there; its sampling rule stays.

## Not yet done

The `capsulectl-engine` plugin for recomputed clauses.
