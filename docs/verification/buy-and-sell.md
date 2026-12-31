# Buy and sell with evidence (two sides)

**Promised by:** <https://actionstate.ai/agentic-commerce>, [examples/ard/RUNBOOK.md](https://github.com/action-state-group/actionstate/blob/main/examples/ard/RUNBOOK.md), [skills/buy-with-evidence/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/buy-with-evidence/SKILL.md), [skills/sell-with-evidence/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/sell-with-evidence/SKILL.md)
**Needs:** a Mac on Apple silicon (the runbook's demo runs Goose Desktop windows) and a signed-in model. Screen: goes to the standing tester.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

The runbook's own set-up sends one test stamp to the public witness. Do not run it that way. Set up without it,
then bring up every role with a witness on this Mac (needs Python 3.11 or later):

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/ard/setup.sh -o "$f" && ARD_SETUP_WITNESS=testbed /bin/bash "$f"
~/ard-demo/evidencebook-skills/examples/ard/testbed.sh --witness local
```

`~/ard-demo` here and below is where the demo's files are unless `ARD_DEMO_DIR` is set: then they are in the folder it names, so read `~/ard-demo` as `$ARD_DEMO_DIR`.

Then follow [The testbed](https://github.com/action-state-group/actionstate/blob/main/examples/ard/RUNBOOK.md#the-testbed-every-role-in-one-step)
from step 7, and Runs 1 to 16, as written. Simulated money only.

The windows are quarter size, so a long reply can show only its first lines: click the window and scroll to the end
before you type.

When done:

```bash
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/testbed.py down)
```

## What you should see

Each step's `Expect` in the runbook.

## Where to stop

At the first screen that differs from its `Expect` line.

## What to save

Screenshots per run, and each History card page and receipt page a window opened, saved from the browser.

## Results at v0.52.2 (2026-12-30)

By hand in Goose Desktop 1.59.2, macOS on Apple silicon, local witness, simulated money. The set-up, testbed
steps 7 and 8, and Runs 1 to 16 were done, and all 16 runs met their `Expect` line. Run 16 used the demo's own
countersigner; the other example countersigner was not tried. The findings are on
[actionstate#4074](https://github.com/action-state-group/actionstate/issues/4074).

**The Mac was not clean:** an earlier `capsulectl`, its plugins, the demo's settings and Goose were already there.
One change to the sheet: under a throwaway `HOME` Goose did not start, so it ran with the real `HOME`, with
`CAPSULECTL` and `PATH` pointing at the throwaway install.

**Still untested:** the demo's own set-up from start to finish on a clean machine. On 2026-12-29 it got as far as
choosing the model.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

**Not yet run** by this pass. Earlier hand runs at v0.51.0 heads were partial (ARD parts of the v0.51.0 run were still open).
