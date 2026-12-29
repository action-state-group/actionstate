# Buy and sell with evidence (two sides)

**Promised by:** <https://actionstate.ai/agentic-commerce>, [examples/ard/RUNBOOK.md](https://github.com/action-state-group/actionstate/blob/main/examples/ard/RUNBOOK.md), [skills/buy-with-evidence/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/buy-with-evidence/SKILL.md), [skills/sell-with-evidence/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/sell-with-evidence/SKILL.md)
**Needs:** a Mac on Apple silicon (the runbook's demo runs Goose Desktop windows) and a signed-in model. Screen: goes to the standing tester.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/evidencebook/main/examples/ard/setup.sh -o "$f" && /bin/bash "$f"
```

Then steps 1 to 8 and Runs 1 to 16 of the runbook, as written. **Not yet run.** Simulated money only.

## What you should see

Each step's `Expect` in the runbook.

## Where to stop

At the first screen that differs from its `Expect` line.

## What to save

Screenshots per run, both books' reports.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

**Not yet run** by this pass. Earlier hand runs at v0.51.0 heads were partial (ARD parts of the v0.51.0 run were still open).
