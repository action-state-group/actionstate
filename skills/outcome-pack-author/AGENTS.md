---
name: outcome-pack-author
description: Turn a value proposition and a named source of recorded agent runs into one editable pack-source.yaml, then compile it to a judge spec and an Evidence Contract and judge it into a report. Use when someone wants a new outcome pack ("judge whether the agent resolved the request"), changes the criteria of an after-the-fact pack, or says to recompile one.
---
# Outcome pack author

> **Pack-author skill.** For whoever writes and runs a Terms Pack (an Evidence Contract), not for an agent
> buying, selling or adjudicating; the agent skills teach only five verbs (check, record, ask, verify, show).
> This skill keeps its authoring commands.

One authoring path with one editable file between its two steps: **`pack-source.yaml`**
(SEAMS ruling 1, quoted at the top of `compiler/evidence_contract.py`). The agent drafts it, the
person edits it, and scripts compile it. Nothing else is edited: compiled files are outputs, so
fix the source and compile again, never patch `compiled.json`, `axes.json` or a contract.

1. **Draft (LLM).** From the person's value proposition and a named source, write `pack-source.yaml`.
2. **Compile (no LLM).** `capsulectl book pack compile` writes the judge spec;
   `compiler/evidence_contract.py` writes the Evidence Contract v0. Judging stays with
   `judge/run_daily.py`'s pinned judge (through `judge/run_case_set.py` over case books, or
   `judge/report.sh` over a producer's own book) and the audit with
   [`weekly-blind-expert`](../weekly-blind-expert/SKILL.md). This skill judges nothing in prose.

This is also the skill for three example packs, `eu-ai-act-obligations` (EU AI Act obligations),
`uk-fca-handbook-obligations` (UK FCA Handbook obligations) and `buzz-moderation-rules` (Buzz
moderation rules, which names no judge yet). The
[Outcome Pack quickstart](../../examples/quickstart/RUNBOOK.md) walks a whole run, from set-up to report, with the
airline support outcomes pack and the EU AI Act obligations pack; it does not cover the FCA or the Buzz
pack.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## Step 1: draft the source

Start from the **value proposition**: what should improve, and for whom. Derive the rest from it and
the source, adopt a sensible default where one clearly exists, and ask **one focused question at a
time** about what is still missing and material, never a questionnaire and never a request that
the person write a spec.

Resolve, deriving first:

- **The unit judged**: one case (a conversation, a run), usually implied by the source.
- **Outcomes and criteria**: decompose the value proposition into the goal dimensions that should
  improve (`checks[]`, each a question) and, under each, the observable criteria (`criteria[]`: `id`,
  `label`, `text`, `tier`). Derive the number the value proposition implies; do not invent checks to
  split what belongs together or merge distinct goals. Group by the outcome the person cares
  about, not by output features, and claim no proxy as measured time saved or risk reduced.
- **What the judge can see, and so what a criterion can ask.** One judged criterion is decided from a case's
  conversation (`agent_interaction.messages`) and the `policy` reference file, and nothing else
  (`judge/judges/jev_judge.py`, `_transcript_sample`). The `booking_db` file is read only by a
  `recomputed` criterion's registered checker, never by the judge. The judge is not given a task's
  declared scenario or any other per-case ground truth. So every judged criterion must be decidable from the
  conversation and the policy, and the independent source is the policy file, not the agent's own account
  of what it did. If the value proposition needs a per-case source the judge is not
  given, say so to the person and stop: do not write a criterion that quietly judges from the transcript
  alone, and do not add the source yourself.
- **Tier**: `judged` for a semantic call. `recomputed` only when the criterion's id
  (`<check>.<criterion>`) is already a key of `RECOMPUTE_CHECKS` in `judge/recompute.py`, because
  the checker is chosen by that id and a `fold_id` alone does not make it run. Any other
  `recomputed` criterion stops the draft: tell the person, never downgrade it to `judged` and
  never invent a checker. Putting back the tier a committed source already has, where your own
  uncommitted edit changed it, is not a downgrade. One judged criterion, one claim.
- **The pack's own fields**: copy the shape of `packs/airline-support-outcomes/pack-source.yaml`, whose
  comments explain each field. `pack_id`, `pack_version`, `rubric_version`, `outcome_statement`,
  `resolution_rule`, `counterparty` (a marked placeholder when the pack has none; `capsulectl book close`
  requires one today), `checks` and the `judge` pin are required; the switches, `report` template,
  `sample_policy` and `disclosure` follow that example. About `outcome_statement` and `resolution_rule`: "These
  two sentences are for people who read the pack. The judge sees each criterion only, so put what it must know into
  the criterion." (`compiled/judge-prompt.md` holds them; no judge sends it, only its digest is in the judge pin.)
  Warn the person when a criterion leans on a word only those two sentences define, such as "resolved", and
  write its meaning into the criterion. The reference files are the one place a path is
  allowed: `judge.reference_files` with exactly the keys `policy` and `booking_db`, each relative to the
  repository root with no `..` (the run requires both keys); without it the run uses
  `examples/airline-data/policy.md` (read by the judge) and `examples/airline-data/db.json` (read only by a recomputed checker).
  Pass `sample_policy` and `disclosure` through; do not choose what to withhold from a disclosure or invent a sampling rule
  (`docs/skills/calibration-sampling-spec.md` owns it). Record no pack currency and fetch no newer pack.
- **`scope.kind: after_the_fact`** is this skill's kind. A deal terms pack is
  [`terms-pack-author`](../terms-pack-author/SKILL.md)'s.

### The named source gate

The source is always recorded runs already in a book: case books on a profile's shelf (one book per
conversation, the shape a backfill makes), which `judge/run_case_set.py` reads, or a producer's own book of
conversation records, which `judge/report.sh` reads. Either way `--profile` names a profile that is already
set up; nothing here seals data into it. A judge request reads each case's `case` and
`agent_interaction`, and the policy (judge) and booking-database (recomputed checkers) reference files default to
`examples/airline-data/policy.md` and `examples/airline-data/db.json`. So before drafting, learn from the person where the
runs are recorded, read one record for its shape only, and check that it has that shape:

- A benchmark or dataset not yet in a book enters through the existing backfill route, one case book per
  conversation (`examples/quickstart/tau2_reader.py rows`, then `capsulectl book backfill run --case-books`, then
  `tau2_reader.py cases --pass` and `capsulectl book case publish`; the steps are in `judge/tests/tau2_book.sh`).
  Do not stand up a book or backfill just to look.
- To read one record without changing anything, run `capsulectl get --profile <profile> --capsule-id <id>`: it
  prints the record as JSON and writes nothing. Take the id from the person, or from the `capsule_id` of a line of
  the profile's `artifacts.jsonl` (in the profile's `--jsonl-path` folder); the conversation's own record
  is the one whose `action_id` is the case's name (not the `.../case/<name>#1` opening record); its `payload`
  artifact's `content` holds the `case` and `agent_interaction` the judge reads. Do not read the shelf's request
  files or `book case set` a case to look; sealing is not reading.
- Name the policy file the judge reads and the booking database a recomputed checker reads, and who owns
  them; set `judge.reference_files` to them unless they are the airline defaults.
- A source in another shape, or whose criteria need a per-case reference the judge is not given, **stops here** with the reason. Do not
  write an adapter, and do not draft criteria the run cannot judge.

Never infer the domain, dataset or source from the working directory or from the value proposition's
wording. When the person gives only a value proposition, ask where the runs are recorded. Ignore
`examples/` and any earlier pack or bundle as input; read `packs/airline-support-outcomes/pack-source.yaml`
only as the field shape. Never put a profile name, date range or secret in the source, nor a path other than `judge.reference_files`.

### Write it, show it, check it

Write the file where the person says, by default `packs/<pack_id>/pack-source.yaml` (compiled
files then sit beside it in `compiled/`), and tell the person its `pack_id` in those words: the next steps
take it. Tell the person about any placeholder you copied, not by its value: what it stands for and whether they need to fill it in. For the other party: "The pack has a place for the other party to the agreement. Yours has none, so it holds a stand-in. You do not need to fill it in to judge these conversations." Leave out the settings they do not decide, such as the judge pin. Show the criteria in plain words (each check's question and
each criterion's label and text, and whether it rests on the conversation, the policy or both) and say it is theirs to
edit. What you tell them names the `pack_id` and the file you wrote, and no other field, setting, script, file
or word of this skill (not `judge_batch`, "shelf" or "a semantic call"): say what each means ("each
conversation takes one judge request", "this rule can be marked as not applying"). Say which criteria a
script recomputes only if there are any. Any count you give (checks, criteria) is the count in the file you wrote, not one from memory. Wait for their read-through. End by asking them to read the criteria; do not offer to compile or judge. Go on to Step 2 only when they ask you to.

Check every draft and every later edit before it goes on. Run the check through
`judge/skill_action.py`, which seals its record (see "Every action seals a record"), never `validate` on
its own.

`BOOK` is the profile the person named. If they named none, run `capsulectl profile list`, then
`capsulectl profile show NAME` for each, and use the only one that can publish (a local store, not
read-only, with a signing key). If more than one can, stop and ask which. If none can, stop: tell the person that no
profile here can publish the record, and ask them to set one up with `capsulectl profile create` (a local store, not
read-only, with a signing key). Do not create a profile or a key yourself, and do not run the compiler without the
record.

```sh
python3 judge/skill_action.py --profile BOOK --skill outcome-pack-author --action pack-validate \
    --at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" --input source=packs/NAME/pack-source.yaml \
    -- capsulectl book pack validate packs/NAME/pack-source.yaml
```

It prints `{"valid": true, "issues": []}`. A source with a problem makes it exit nonzero and list every problem
on the error line. A failing validation stops everything downstream. If your own draft broke it, fix the draft and validate again; if the person's edit did,
report the error line's problems verbatim. Never read an offending field loosely to get past it.

When a command fails with a result marked `"retryable": true`, run the same command once more, unchanged; if it
fails the same way, stop and report the error. Retry nothing marked `false`, and change no file or permission to
get past a failure.

When your own uncommitted edit broke a source that is already committed, `git diff HEAD --
packs/NAME/pack-source.yaml` shows what you changed: put the broken lines back to what the committed
ones say. Never write wording, an id, a tier or a version of your own in their place.

`validate` and `compile` are `capsulectl book pack`, in the `capsulectl-book` plugin of release
`actionstate/v0.45.0` or later. An error that says capsulectl has no `pack` command is the install and not the
pack: report it verbatim and do not edit the draft for it.

## Step 2: compile and judge

Only a valid source goes on. The pack's compiled files sit at its `packs/NAME/compiled` (run from the repository root: the
compiler refuses an `--out` outside the current directory or one segment deep):

```sh
capsulectl book pack compile packs/NAME/pack-source.yaml --out packs/NAME/compiled
python3 compiler/evidence_contract.py compile packs/NAME/pack-source.yaml
```

`packs/catalog.json` records each pack's digest, so refresh it after a compile with
`python3 compiler/check_catalog.py --write` (without `--write` it only checks).

Before judging, ask the person to approve what the judge will be asked. This shows each criterion as the judge
gets it and seals nothing:

```sh
python3 judge/pack_approval.py approve --profile BOOK --spec packs/NAME/compiled/compiled.json --at "$(date -u +%FT%TZ)"
```

Show them that text. On their yes, run the same command with `--yes` and the `shown` value it printed. If they do not want to be asked, run
`skip` instead of `approve`, which records that nobody approved. Never pass `--yes` without their yes to that text. Give it
the `--judge-cmd` the runs will use when that is not the default: the yes covers the criteria and the judge's
own instructions. The record names no person. A run of a pack nobody approved still runs, and each claim of its
Result says what was approved. An edit to the criteria needs a new yes. So does another judge command or a change to
the judge's instructions; until then the report says the approval covers the criteria only. Run with the book
that holds the yes. The preview does not print the
judge's instructions; tell the person the yes holds only while they stay as they are now.

Then judge, with the command for where the runs are. Case books on a profile's shelf (`capsulectl book case
list --profile BOOK` lists them):

```sh
python3 judge/run_case_set.py --profile BOOK --spec packs/NAME/compiled/compiled.json \
    --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" --holder-checkpoint-key CHECKPOINT_PUBLIC_KEY \
    --out RUN_DIR --capsulectl capsulectl
```

A producer's own book:

```sh
judge/report.sh --spec packs/NAME/compiled/compiled.json --profile BOOK --date YYYY-MM-DD \
    --out report.html --capsulectl capsulectl
```

`compile` is deterministic: the same source gives the same bytes. The judge pin covers the source's own
digest, so any edit to a criterion or switch separates the new rubric's judgments from the old ones in the
same book. Both commands run the mock judge unless `--judge-backend live` is passed, which spends money on
the pinned judge and needs the person's key and word. `evidence_contract.py publish` writes the immutable
`compiler/contracts/<id>/<version>.json`; a changed row needs a new `pack_version`, and publishing is the person's
call, not a step of compiling.

A mock verdict is a hash, not a judgment: say so when reporting a mock run, and report the counts the
run printed, not what the criteria mean for the agent.

To change a criterion, edit `pack-source.yaml`, validate, compile and run again. Audit of the judge is
`weekly-blind-expert`.

## Every action seals a record

Every action this skill takes (validate, compile, the report run) seals one `skill-action/v1` capsule
through `judge/skill_action.py`: digests only (inputs, stdout, argv), never contents, paths, profile or
environment.

```sh
python3 judge/skill_action.py --profile NAME --skill outcome-pack-author --action pack-validate \
    --at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" --input source=packs/NAME/pack-source.yaml \
    -- capsulectl book pack validate packs/NAME/pack-source.yaml
```

`--at` is required and is the capsule's timestamp: pass the time the action ran, read from the clock when you run it (never a time copied from an example), because the same `--at` on a re-run seals nothing new. To retry one action without sealing twice, repeat the `--at` you used for it. A failed action is
sealed too (`outcome: failed`). If its record cannot be sealed, the action reports `evidence unavailable`
and the skill stops there. See `docs/skills/skill-action-capsules.md`.

## What this skill never produces

A bundle, a runner, a script, a Go module or a Makefile; compiled files written by the agent instead of by the compile scripts; a second
Evidence Contract schema, sampling rule or judge; a judgment made in code, or a signature made in a
prompt; an adapter for a source whose records do not have the shape the judge reads. The per-case
`case-evaluation/v1` and `evaluation-summary/v1` records of the retired evaluation-compiler are named in
[`docs/skills/retired-evaluation-records.md`](../../docs/skills/retired-evaluation-records.md).
