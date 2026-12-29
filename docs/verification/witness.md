# The witness

**Promised by:** `capsulectl deal witness`, [skills/deal/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/SKILL.md), <https://actionstate.ai/open-standard>
**Needs:** a witness to talk to. **This pass sends nothing to the public witness.**

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

```bash
capsulectl deal witness   # prints the default public witness; contacts no one
```

No public page of the release says how to run a witness on your own machine, so the flow "my log is witnessed" cannot be done from the release without sending to the public witness.

## What you should see

The default endpoint and key.

## Where to stop

After the command. Do not run `deal tick` on a profile created without `--no-witness`.

## What to save

The output.

## Results at v0.51.0 (2026-12-29)

`deal witness` prints the default (Linux arm64). The witnessed path is **not run** (no local witness; see the finding).
