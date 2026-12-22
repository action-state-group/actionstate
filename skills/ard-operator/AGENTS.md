---
name: ard-operator
description: Set up, start, run and reset the ARD two-seller demo as its operator, in your own terminal. Use when someone asks you to install the ARD demo, seed its sample history, open its Goose windows, start the testbed, run the one-terminal script or tear it all down. Not for acting inside a demo window; the buyer, seller and adjudicator skills do that.
---
# ARD operator

> **Pack-author skill.** For the demo operator who types the commands, not for an agent buying, selling or
> adjudicating inside a window; those agents use [`buy-with-evidence`](../buy-with-evidence/SKILL.md),
> [`sell-with-evidence`](../sell-with-evidence/SKILL.md) and [`adjudicate-deal`](../adjudicate-deal/SKILL.md).

The one source for the steps, what each prints and what to do when a screen differs is
[`examples/ard/RUNBOOK.md`](../../examples/ard/RUNBOOK.md) (scenario B: `RUNBOOK-B.md`; hosted sellers:
`RUNBOOK-DNS.md`); read it and follow it as written. This file lists the commands and how each one fails, and
repeats none of the steps.

## Commands

Run from `examples/ard` (the RUNBOOK's `cd`), after the set-up. `demo.py seed` and `run` need `ARD_EVIDENCEBOOK`, `CAPSULECTL_DEAL` and `CAPSULE_ENGINE` (`demo.py --help` lists
the environment each command needs); `testbed.sh` exports them.

| To | Run |
|---|---|
| Install or update the demo's tools (once; safe to repeat) | `setup.sh` with `--real-rail`, `--main` or `--update` (`--update` goes with `--main`; `--help` lists them) |
| Make the sample history | `demo.py seed [--rail ucp\|fake\|lightning\|local] [--hosted]` |
| Start the countersigner, then stop it | `countersigner.py up`, `countersigner.py down` (`--home`) |
| Open the Goose windows | `goose/open-windows.py [--rail ucp\|fake\|lightning\|local] [--print] [--only <window>] [--hosted] [--goose-only]` |
| Run both deals in one terminal, no Goose | `demo.py run [--rail ...] [--auto] [--hosted]` |
| Stop the demo's processes and forget its home | `demo.py reset [--home HOME] [--end-of-run]` |
| Everything in one step | `testbed.sh [--main] [--witness public\|local\|off]` |
| The testbed's parts | `testbed.py up\|reopen\|down\|env [--agents desktop\|cli] [--witness public\|local\|off] [--no-probe]` |

Seed and open the windows with the same `--rail`: the RUNBOOK's step 4 says a history made in msat reads wrongly in the main run.

## Failures

None of these prints an R1 failure object: each prints plain text and sets the exit code below. R1 for the
demo's MCP tools is [actionstate#2469](https://github.com/action-state-group/actionstate/issues/2469); the CLIs' own
text failures are [actionstate#2591](https://github.com/action-state-group/actionstate/issues/2591).

| Failure | What you get | Do |
|---|---|---|
| `demo.py` with no command | the help, exit 2 | pick `seed`, `run` or `reset` |
| A needed variable is unset (`demo.py seed`, `run`) | one block naming each missing variable and what it is, exit 1 | export them (or run through `testbed.sh`), run again |
| `setup.sh` with an unknown option | `Set-up stopped: unknown option ...`, exit 1 | use `--real-rail`, `--main` or `--update` |
| `countersigner.py up` before `seed` | `no party yet for ...: run demo.py seed first`, exit 1 | run `demo.py seed`, then `up` again |
| The stage's ports are taken (`demo.py run`) | `The demo's local stage could not start ...`, exit 2 | `demo.py reset`, run again |
| No seller could be assessed (`demo.py run`) | `no seller could be assessed: no deal opens and nothing is paid`, exit 2 | wait for the card time `seed` printed, run again |
| Ctrl-C during `demo.py run` | `interrupted: the deals so far are kept`, exit 130 | `demo.py reset`, then `demo.py seed`, to start over |

## Never

- Run `demo.py reset` to recover from a timeout or a payment error. It deletes the demo home, which holds the
  records you need to see what happened. Read the kept state first (the deal, the order, the payment in the window
  or `demo.py run`'s output) and reset only to start a new run on purpose.
- Answer a dialog for the person: the buyer's dialogs are the person's own, and the adjudicator must rule
  unattended.
- Point the demo at your own Goose or demo folders; the set-up uses its own roots (`ARD_GOOSE_ROOT`).
- Copy RUNBOOK text or another skill's tool table into this file.
