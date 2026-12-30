# Verification by hand

One run sheet per flow a person has after the simplification, for [#2645](https://github.com/action-state-group/actionstate/issues/2645). Each sheet says which page promises the flow,
the commands as that page gives them, what a person should see, where to stop and what to save. Results are for release
actionstate/v0.51.0, run from published files on 2026-12-29. Nothing was sent to a public witness and no money moved.

## Flows

| Sheet | Flow | Issue | Needs | State after this pass |
|---|---|---|---|---|
| [install](install.md) | install and first record | [#4071](https://github.com/action-state-group/actionstate/issues/4071) | nothing | run; a clean Mac without Homebrew stops ([#4065](https://github.com/action-state-group/actionstate/issues/4065)); the site installs v0.47.0 ([#4066](https://github.com/action-state-group/actionstate/issues/4066)) |
| [verify-a-file](verify-a-file.md) | verify a file someone sent | [#4072](https://github.com/action-state-group/actionstate/issues/4072) | nothing | passed ([#4067](https://github.com/action-state-group/actionstate/issues/4067)) |
| [check-before-paying](check-before-paying.md) | the check before a payment | [#4073](https://github.com/action-state-group/actionstate/issues/4073) | agent | sample passed; with Claude Code an over-limit order refused and a card shown before payment, with findings |
| [buy-and-sell](buy-and-sell.md) | buy and sell with evidence | [#4074](https://github.com/action-state-group/actionstate/issues/4074) | agent, screen | not run |
| [receipt-page](receipt-page.md) | the receipt and its page | [#4075](https://github.com/action-state-group/actionstate/issues/4075) | screen | viewed by a tester: passed, with findings |
| [dispute-file](dispute-file.md) | a purchase that never arrives | [#4076](https://github.com/action-state-group/actionstate/issues/4076) | nothing; agent for the ruling | sample passed |
| [history-card](history-card.md) | the History card | [#4077](https://github.com/action-state-group/actionstate/issues/4077) | nothing for an empty card | run by hand: passed, empty and with two deals, with findings ([#4184](https://github.com/action-state-group/actionstate/issues/4184), [#4185](https://github.com/action-state-group/actionstate/issues/4185)) |
| [outcomes-report](outcomes-report.md) | outcome report, packs, judge | [#4078](https://github.com/action-state-group/actionstate/issues/4078) | nothing with the mock judge | passed with the mock judge and, on three conversations, a live Claude judge |
| [own-log-report](own-log-report.md) | report over your agent's log | [#4079](https://github.com/action-state-group/actionstate/issues/4079) | a Claude Code log | run by hand: passed, page viewed, with findings ([#4186](https://github.com/action-state-group/actionstate/issues/4186), [#4187](https://github.com/action-state-group/actionstate/issues/4187), [#4069](https://github.com/action-state-group/actionstate/issues/4069)) |
| [claude-code](claude-code.md) | record a Claude Code session | [#4080](https://github.com/action-state-group/actionstate/issues/4080) | signed-in agent | passed (Claude session typed by hand) |
| [goose](goose.md) | record a Goose session | [#4081](https://github.com/action-state-group/actionstate/issues/4081) | Goose | pass, run by hand 2026-12-29 (plugin at v0.1.26) |
| [libraries](libraries.md) | the libraries' first page | [#4082](https://github.com/action-state-group/actionstate/issues/4082) | nothing | passed |
| [packs-authoring](packs-authoring.md) | write your own pack | [#4083](https://github.com/action-state-group/actionstate/issues/4083) | signed-in agent | outcome pack drafted and judged; terms and disclosure packs not run |
| [witness](witness.md) | the witness | [#4084](https://github.com/action-state-group/actionstate/issues/4084) | nothing | passed with a local witness ([page](../start/witness.md), [#4070](https://github.com/action-state-group/actionstate/issues/4070)) |

No page of the release describes a Codex plugin, so there is no sheet for one: the Claude Code and Goose pages are the two recording guides in `docs/start/`.

Results are **scripted runs** (the sheet's commands fed to a shell) except where a line says typed by hand; the hand runs stay open in each issue.

## Platforms

- **Linux arm64:** Ubuntu 24.04 containers on an Apple silicon Mac, native. Each install path in its own container.
- **Linux amd64:** a full-system emulated Ubuntu 24.04 VM (QEMU, software emulation). A plain `linux/amd64` container runs these programs under user-mode emulation, where they crash inside the Go runtime; those runs are not counted.
- **macOS:** a clean standard account (macOS 27.2, Apple silicon) with no Homebrew, `gh` or `capsulectl`. Each run used its own folder.
- **Not shown by any of these:** Linux amd64 on real hardware, Goose Desktop, and anything that needs a screen. A second new macOS account would be needed to repeat the signed-in flows from nothing.

## The visual pass (a later step)

Receipt page first, then the History card. Look at each at a desktop width and at 390 px, light and dark, online and offline.

| Page | States to look at | Known open |
|---|---|---|
| Receipt, buyer's own | paid; refused; refund; return; a failed verification; witness failed; no witness | [#3689](https://github.com/action-state-group/actionstate/issues/3689), [#3947](https://github.com/action-state-group/actionstate/issues/3947) |
| Receipt, shared copy and seller's copy | the other side's records present and absent; "not checked" rows | [#3421](https://github.com/action-state-group/actionstate/issues/3421) |
| Deal report page | waiting, ruled, never arrived | [#3631](https://github.com/action-state-group/actionstate/issues/3631) |
| History card | empty; sample deals only; with disputes; witnessed and not | [#3810](https://github.com/action-state-group/actionstate/issues/3810) |
| Outcome and obligations reports | all met; not met; could not decide; a mock judge; Incomplete banner | [#3657](https://github.com/action-state-group/actionstate/issues/3657), [#3513](https://github.com/action-state-group/actionstate/issues/3513) |

## Known limits, not filed again

The v0.51.0 release notes' known issues, the open viewer and receipt issues of 28 and 29 December, and [#3940](https://github.com/action-state-group/actionstate/issues/3940) (install lines that name old versions).
