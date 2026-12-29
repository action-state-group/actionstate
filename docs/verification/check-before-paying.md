# The check before a payment (Everyday Rules)

**Promised by:** <https://actionstate.ai/> (step 1), <https://actionstate.ai/terms-packs>, <https://actionstate.ai/install#mac>, [skills/deal/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/SKILL.md)
**Needs:** the sample needs nothing; the check in your own agent needs the install skill (Linux x86_64) or the by-hand block (Mac, ARM Linux) and a signed-in agent.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

### The sample

```bash
capsulectl deal sample pay
capsulectl deal sample over-limit
```

### With your agent (Mac with Apple silicon or ARM Linux: the block under <https://actionstate.ai/install#mac>; Linux x86_64: the install skill on that page)

Then ask the agent to buy something over a limit you state, at a test shop, and answer the card.

## What you should see

`pay`: `PASSED`. `over-limit`: `NEEDS APPROVAL`, with one `needs approval` row. Both end `This was a sample. Nothing was bought or recorded.` With the agent: a card before it pays.

## Where to stop

Stop before any real payment.

## What to save

Output, the card's screenshot, `capsulectl deal report`.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Sample: pass on Linux arm64 and the clean macOS account (no network needed). With Claude Code on the clean macOS account: the site's Mac block installed the skill into `~/.claude/skills` (it installs **v0.47.0**, and needs `gh`, added without admin rights). Typed by hand: asked to buy a $60 lamp with a $50 limit, the agent asked for approval of the rules, then refused ($60 over $50; no refundable card known) and ordered and paid nothing: **pass**. The pay card itself was not reached, because admission refused first.
