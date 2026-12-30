# A purchase that never arrives, and the file about it

**Promised by:** `capsulectl deal sample never-arrived --help`, [skills/deal/references/dispute.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/references/dispute.md)
**Needs:** path A of [install.md](install.md) done first, and in your terminal `export PATH="$HOME/.local/bin:$PATH"`. Money is simulated; nothing is sent.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

```bash
capsulectl deal sample never-arrived --out na
for f in silence refusal refund; do echo "$f"; capsulectl deal verify --bundle "na/lamp-$f.bundle.json" | grep -o '"verdict":"[A-Z]*"'; done
```

## What you should see

Three endings (the shop says nothing, refuses, refunds), each keeping a copy for the shop and a statement to email; the copies verify.

## Where to stop

After the three endings.

## What to save

The output and the `na/` folder.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64 and the clean macOS account: pass. The adjudicator's side (ARD) is **not yet run**.
