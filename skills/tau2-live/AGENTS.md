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
it. `evaluate.py` judges against `packs/tau2-outcomes/compiled/compiled.json` (`examples/tau2-live/evaluate.py:43`), an
older compiled copy that recompiling [`airline-support`](../airline-support/SKILL.md)'s source does not change; a report
over results is [`evidencebook-report`](../evidencebook-report/SKILL.md).

## Commands

Run from `examples/tau2-live`, in a shell with the README's `export` line, after `uv sync`.

| To | Run |
|---|---|
| Run one live case (needs Goose and a provider) | `uv run python roleplay.py --task 40` |
| Evaluate it | `uv run python evaluate.py "$CASE"`, where `CASE` is the case directory `roleplay.py` printed (the newest under `state/cases/`) |
| Report and verify | the README's parenthesized block under "Run it", as written (it fetches the viewer set, sets `ARD_VIEWER_SET`, runs `uv run python report.py "$CASE"`, then `capsulectl deal verify --bundle` on `bundle-keep.json` and `bundle-adjudicator.json`); each verify prints `"verdict":"VALID"` |
| Export the walkthrough | `uv run python export_walkthrough.py "$CASE"` |
| Report over a range of windows, no Goose needed | `uv run python range_report.py "$(mktemp -d)/range"` |
| Unit tests | `uv run --group dev pytest -q ./tests/test_units.py` |
| Range check, no Goose needed | `uv run python ./tests/e2e_range.py "$(mktemp -d)/w"` |

`--task` takes a tau2 airline task id from 0 to 49; task 40 (a passenger name change) has one confirmed write, so
it shows the gate, the act and the span join. A live run differs each time: the agents are models.

## Never

- Treat a customer's "yes" as an approval: it is a received message; an approval is the airline's own principal's word.
- Report the unpinned default judge's verdict as a pinned one (the README's note on the default judge says how to pin).

## Failures

The R1 failure object is not built for these commands yet (capsule-evidence#1039; surfaces in evidencebook#2430).
`evaluate.py` and `report.py` refuse a case that did not complete unless given `--allow-incomplete`; Ctrl-C during
`roleplay.py` marks the case `stopped` in its `case.json`.
