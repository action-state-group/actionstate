# The witness

**Promised by:** `capsulectl deal witness`, [skills/deal/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/SKILL.md), <https://actionstate.ai/open-standard>
**Needs:** a witness to talk to. **This pass sends nothing to the public witness.**

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

Run `docs/start/witness.md` from start to end (it needs the library page first). Its stop is a witnessed checkpoint, not the printed default.

```bash
capsulectl deal witness   # prints the default public witness; contacts no one
```


## What you should see

`PASS  A witness's receipt shows the checkpoint was registered with it`, `VALID`, and a `POST /checkpoints` line in the witness log.

## Where to stop

After the witnessed checkpoint verifies. Do not run `deal tick` on a profile created without `--no-witness`.

## What to save

The output.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64 (Python 3.12): the page ran from start to end, the receipt verified under the local witness's key: **pass**. `deal witness` prints the default. `deal init` has no option for naming your own witness; `deal host init --witness-url` (a host several profiles join) takes one and was **not run**.
