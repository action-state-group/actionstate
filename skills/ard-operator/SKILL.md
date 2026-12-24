---
name: ard-operator
description: Set up, start, run and reset the ARD two-seller demo as its operator, in your own terminal. Use when someone asks you to install the ARD demo, seed its sample history, open its Goose windows, start the testbed, run the one-terminal script or tear it all down. Not for acting inside a demo window; the buyer, seller and adjudicator skills do that.
---
# ARD operator

> **Pack-author skill.** For the demo operator who types the commands, not for an agent buying, selling or
> adjudicating inside a window; those agents use [`buy-with-evidence`](../buy-with-evidence/SKILL.md),
> [`sell-with-evidence`](../sell-with-evidence/SKILL.md) and [`adjudicate-deal`](../adjudicate-deal/SKILL.md).

The one source for the steps, what each prints and what to do when a screen differs is
[`examples/ard/RUNBOOK.md`](../../examples/ard/RUNBOOK.md) (the UCP main line: [`RUNBOOK-UCP.md`](../../examples/ard/RUNBOOK-UCP.md);
scenario B: `RUNBOOK-B.md`; hosted sellers: `RUNBOOK-DNS.md`); read it and follow it as written. This file lists the commands and how each one fails, and
repeats none of the steps.

## Commands

The RUNBOOK's commands, as it types them: `(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed)`,
the same with `countersigner.py up`, and `.venv/bin/python examples/ard/goose/open-windows.py` from
`~/ard-demo/evidencebook-skills`. The Python scripts are not executable on their own; `setup.sh` and `testbed.sh` are.
`demo.py seed` and `run` need `ARD_EVIDENCEBOOK`, `CAPSULECTL_DEAL` and `CAPSULE_ENGINE` (`demo.py --help` lists the
environment each command needs); the set-up installs what they name.

| To | Run |
|---|---|
| Install or update the demo's tools (once; safe to repeat) | `setup.sh` with `--real-rail` or `--main`, and `--update` with `--main` (`--help` lists them) |
| Make the sample history | `demo.py seed [--rail ucp\|fake\|lightning\|local]` |
| Make Maya's profile only, for the hosted sellers (RUNBOOK-DNS.md) | `demo.py seed --hosted` |
| Start the countersigner, then stop it | `countersigner.py up`, `countersigner.py down` (`--home`) |
| Open the Goose windows | `goose/open-windows.py [--rail ucp\|fake\|lightning\|local] [--print] [--only <window>] [--goose-only]` |
| Open Maya's window for the hosted sellers (takes `--rail fake` only) | `goose/open-windows.py --hosted --rail fake` |
| Run both deals in one terminal, no Goose (`--auto` answers every question yes and takes `--rail ucp` or `fake` only; any other rail exits 2) | `demo.py run [--rail ucp\|fake\|lightning\|local] [--auto]` |
| Run one hosted deal in one terminal (no dispute, no second deal) | `demo.py run --hosted` |
| Stop the demo's processes and forget its home | `demo.py reset [--home HOME] [--end-of-run]` |
| Read the UCP payloads of the last run, read only (RUNBOOK-UCP.md), from `examples/ard` | `../../.venv/bin/python -m ucp.show profile\|search\|checkout\|record\|order\|steps [--full]` (`profile <seller>`, `search <seller> [query]`, `checkout\|record\|order <seller> <deal>` with the `deal-...` id Maya's reply names; `steps` takes `U1`, `U2` or `U4`; with no or a wrong command it prints its usage and exits 2) |
| Everything in one step (it resets, then seeds) | `testbed.sh [--main] [--witness public\|local\|off] [--agents desktop\|cli] [--no-probe]` |
| The testbed's parts | `testbed.py up\|reopen\|down\|env [--agents desktop\|cli] [--witness public\|local\|off] [--no-probe]` |

Seed and open the windows with the same `--rail`: the RUNBOOK's step 4 says a history made in msat reads wrongly in
the main run.

## Failures

Each prints its plain text, then the R1 failure object (`capsule-cli-result/v1`) as the last line of stdout, and
exits with the code below. The object holds fixed words only; the text says what happened.

| Failure | What you get | Do |
|---|---|---|
| A needed variable is unset (`demo.py seed`, `run`) | one block naming each missing variable and what it is, exit 1; `error_class` `not_set_up` | export the paths the block names, as the RUNBOOK's "In every terminal" gives them, and run again |
| `open-windows.py` without its variables | the missing ones named on stderr, exit 2; `error_class` `not_set_up` | the same |
| `setup.sh` with an unknown option | `Set-up stopped: unknown option ...`, exit 1; `error_class` `invalid_input` | use `--real-rail`, `--main` or `--update` |
| `countersigner.py up` before `seed` | `no party yet for ...: run demo.py seed first`, exit 1; `error_class` `not_set_up` | `demo.py seed`, then `up` again |
| The stage's ports are taken (`demo.py run`) | `The demo's local stage could not start ...`, exit 2; `error_class` `conflict` | another demo is running: close it, or `demo.py reset` and then `demo.py seed` (reset deletes the home, so `run` needs the seed again) |
| No seller could be assessed (`demo.py run`) | `no seller could be assessed: no deal opens and nothing is paid`, exit 2; `error_class` `refused` | if the seed's card time has not come, wait for it; otherwise read the lines printed above it for the refusal |
| `testbed.py reopen` after its local witness stopped | `testbed: the testbed's local witness is no longer running ...`, exit 2; `error_class` `not_set_up` | `testbed.py up` (it resets and seeds) |
| Ctrl-C during `demo.py run` | `interrupted: ...` (the deals so far are kept; in a hosted run's lookup, `interrupted: nothing was started`), exit 130; while the run waits for a ruling's stamp it may first print `stopped without the ruling's stamp`; `error_class` `operation_failed` | `demo.py reset`, then `demo.py seed`, to start over |

## Never

- Run `demo.py reset` to recover from a timeout or a payment error. It deletes the demo home, which holds the
  records you need to see what happened. Read the kept state first (the deal, the order, the payment in the window
  or `demo.py run`'s output) and reset only to start a new run on purpose.
- Answer a dialog for the person: the buyer's dialogs are the person's own, and the adjudicator must rule
  unattended.
- Point the demo at your own Goose or demo folders; the set-up uses its own roots (`ARD_GOOSE_ROOT`).
- Copy RUNBOOK text or another skill's tool table into this file.
