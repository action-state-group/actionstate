---
name: tau2-live
description: Run and check the tau2 live demo, a live airline support case between two Goose agents sealed on the x-deal-v1 deal profile, judged by an evaluator and reported at two disclosure levels. Use when someone asks to run, replay, verify or extend examples/tau2-live, or to run its range report over several windows.
---
# tau2 live

> **Pack-author skill.** For the demo operator, not for an agent buying, selling or adjudicating; the agent
> skills teach only five verbs (check, record, ask, verify, show). This skill keeps the demo's commands.

`examples/tau2-live` plays one tau2 airline task live: a Goose agent is the airline and a second Goose session is
the customer, every turn is sealed as it is said, an evaluator judges the case with its own key, and the report
verifies at two disclosure levels. The one source for setup, the full run and what the demo does not show is
`examples/tau2-live/README.md`; read it before a live run and follow it as written. This file repeats none of
it. `evaluate.py` judges with [`airline-support`](../airline-support/SKILL.md)'s compiled pack
(`packs/airline-support-outcomes/compiled/`) and builds an Evidence Result and its report page; a report over many
results is [`evidencebook-report`](../evidencebook-report/SKILL.md).

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## Commands

Run from `examples/tau2-live`, in a shell with the README's `export` line, after `uv sync`.

| To | Run |
|---|---|
| Run one live case (needs Goose and a provider) | `uv run python roleplay.py --task 40` |
| Evaluate it | `uv run python evaluate.py "$CASE" --model M` (the `claude-acp` model to pin; or `--judge mock`), where `CASE` is the case directory `roleplay.py` printed (the newest under `state/cases/`) |
| Report and verify | `uv run python deal_report.py "$CASE"`, then `capsulectl deal verify --bundle` on `bundle-keep.json` and `bundle-adjudicator.json`; each verify prints `"verdict":"VALID"` |
| Export the walkthrough | `uv run python export_walkthrough.py "$CASE"` |
| Report over a range of windows, no Goose needed | `uv run python range_report.py "$(mktemp -d)/range"` |
| Unit tests | `uv run --group dev pytest -q ./tests/test_units.py` |
| Range check, no Goose needed | `uv run python ./tests/e2e_range.py "$(mktemp -d)/w"` |

`--task` takes a tau2 airline task id from 0 to 49; task 40 (a passenger name change) has one confirmed write, so
it shows the gate, the act and the span join. A live run differs each time: the agents are models.

## Never

- Treat a customer's "yes" as an approval: it is a received message; an approval is the airline's own principal's word.
- Present a `--judge mock` Result as a judgment: its verdicts are placeholders and its page says so.

## Failures

A failed command prints one `capsule-cli-result/v1` object on stdout: `error_class` says whether the input was
wrong (`invalid_input`), the command refused (`refused`) or it failed (`operation_failed`); its own message is on stderr.
`evaluate.py` and `deal_report.py` refuse a case that did not complete unless given `--allow-incomplete`; Ctrl-C during
`roleplay.py` marks the case `stopped` in its `case.json`.
