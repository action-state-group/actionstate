---
name: airline-support
description: Validate, recompile and judge with the airline support outcomes pack (tau2 airline conversations, nine criteria under three checks), and know its demo-only admission pack. Use when someone asks to change or recompile packs/airline-support-outcomes, to judge airline support conversations, or about packs/airline-support-admission.
---
# Airline support packs

> **Pack-author skill.** For whoever maintains or runs these packs, not for an agent buying, selling or
> adjudicating; the agent skills teach only five verbs (check, record, ask, verify, show). This skill keeps the
> packs' commands.

One product, two packs:

- `packs/airline-support-outcomes` is an example pack that judges tau2 airline support conversations on nine
  criteria under three checks (`pack-source.yaml` is the source, `compiled/` is built from it). Its README,
  `packs/airline-support-outcomes/README.md`, lists the known gaps (no per-row fixtures, an unfixed
  extra-cancellation case, tau2 data and the Jev judge only); read it before claiming a result.
- `packs/airline-support-admission` is a demo-only admission pack: one row, the customer is not on the airline's
  deny list. Edit `pack-source.yaml`, then recompile with `capsule-engine pack compile <source> --out
  packs/airline-support-admission/compiled` (engine/go). `examples/tau2-live/records.py` is the only script that loads
  `compiled/pack-definition.json`. Use [`tau2-live`](../tau2-live/SKILL.md) to run it.

The general procedure for drafting and judging an outcome pack is [`outcome-pack-author`](../outcome-pack-author/SKILL.md);
the nightly run is [`daily-judge-and-close`](../daily-judge-and-close/SKILL.md); a report over the results is
[`evidencebook-report`](../evidencebook-report/SKILL.md). This file repeats none of them.

`validate` and `compile` are `capsulectl book pack`, in the `capsulectl-book` plugin of release `actionstate/v0.45.0` or later.

Run from the repository root, after `pip install -r scripts/skills-requirements.txt`.

A run that judges cases also needs `capsule-engine` (the `capsule-engine-v*` binary of release `actionstate/v0.45.0`
or later, or `go -C engine/go build ./cmd/capsule-engine` from this checkout; `$CAPSULE_ENGINE`, else on `PATH`): from pack 1.7.0 `capsule-engine outcomes check` reads the fare rules row
(`policy_compliance.within_fare_rules`) before the judge, and the judge answers it only where the engine cannot decide.
Without the engine the run stops; the judge is not asked instead.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## Commands

| To | Run |
|---|---|
| Check the outcomes source | `capsulectl book pack validate packs/airline-support-outcomes/pack-source.yaml` |
| Recompile after editing it | `capsulectl book pack compile --out packs/airline-support-outcomes/compiled packs/airline-support-outcomes/pack-source.yaml`, then `git diff packs/airline-support-outcomes/compiled` |
| Check both packs against the catalog | `python3 compiler/check_catalog.py` (also recomputes the admission pack's digest) |
| Judge a day of tau2 cases and write the report | `judge/report.sh --spec packs/airline-support-outcomes/compiled/compiled.json --profile tau2 --date YYYY-MM-DD --out report.html --judge-backend live --judge-cmd CMD --judge-model-id ID`; the judge command and id are in `docs/skills/cli-judge.md`, the other flags in the usage `bash judge/report.sh --help` prints (it exits 2) |

With the default Jev judge and no `--judge-backend live`, `report.sh` runs a mock judge and its report says no model read
the conversation (`judge/report.sh:520-526`); never present that run as a judgment. A CLI judge command refuses a mock
model id (`judge/judges/cli_judge.py:378-379`), so name the live backend with it.

The demo `examples/tau2-live` judges its live case with this pack's compiled rules (see
[`tau2-live`](../tau2-live/SKILL.md)).

## Never

- Present `airline-support-admission` as a real admission policy: it is one demo row.
- Change `done_in_full_refusal_aware` without changing the label that describes it (the README says why).
- Edit `compiled/` by hand.

## Failures

A failed `capsulectl book pack`, `compiler/pack_compile.py`, `compiler/check_catalog.py` or `judge/report.sh` prints
one `capsule-cli-result/v1` failure object. `judge/report.sh` prints it as the last line of stdout, with the message on
stderr. Earlier lines of stdout can hold the output of finished steps: read the last line only.
