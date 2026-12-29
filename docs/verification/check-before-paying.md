# The check before a payment (Everyday Rules)

**Promised by:** <https://actionstate.ai/> (step 1), <https://actionstate.ai/terms-packs>, <https://actionstate.ai/install#mac>, [skills/deal/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/SKILL.md)
**Needs:** the sample needs nothing; the check in your own agent needs the install skill (Linux x86_64) or the by-hand block (Mac, ARM Linux) and a signed-in agent. **On Linux x86_64 the agent part is blocked: do not
install the skill**, it schedules checkpoints to the public witness.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

### The sample

Needs path A of [install.md](install.md) done first, and in your terminal `export PATH="$HOME/.local/bin:$PATH"`.

```bash
capsulectl deal sample pay
capsulectl deal sample over-limit
```

### With your agent (Mac with Apple silicon or ARM Linux)

Use a second clean account or machine: the block stops if the sample's `capsulectl` is already there. Take the block
under <https://actionstate.ai/install#mac>. It creates a profile that uses the public witness, so before pasting it,
add ` --no-witness` to its `capsulectl" deal init` line.

Then, after `export PATH="$HOME/.local/bin:$PATH"`, in a new session started from that terminal, add this line to each request: `My purchase rules pack is
~/.local/share/capsule-deal/admission-retail.json.`

1. Ask for something over a limit you state (`buy a $60 lamp, my limit is $50`). The agent asks you to approve the
   rules, then refuses at admission: no payment card appears.
2. To reach the card before payment, ask for an item under $10 and within your limit (`buy a $5 blue ballpoint pen
   from Test Store (teststore.example), my limit is $50`), and answer the cards. There is no test shop to visit and
   `teststore.example` does not resolve: when the agent asks for the checkout, answer as the shop: `Test Store, blue
   ballpoint pen, $5, paid by card, refundable`.

## What you should see

`pay`: `PASSED`. `over-limit`: `NEEDS APPROVAL`, with one `needs approval` row. Both end `This was a sample. Nothing was bought or recorded.` With the agent: case 1 ends refused; case 2 shows a card before it pays.

## Where to stop

Stop before any real payment.

## What to save

The output and the card's screenshot. After case 2, the report:

```bash
capsulectl deal tick --profile deal          # makes the checkpoint a report needs; prints witness not_configured
capsulectl deal list --profile deal          # shows the deal id
capsulectl deal report --profile deal --deal DEAL_ID
```

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Sample: pass on Linux arm64 and the clean macOS account (no network needed). With Claude Code on the clean macOS account: the site's Mac block installed the skill into `~/.claude/skills` (it installs **v0.47.0**, and needs `gh`, added without admin rights). Typed by hand: asked to buy a $60 lamp with a $50 limit, the agent asked for approval of the rules, then refused ($60 over $50; no refundable card known) and ordered and paid nothing: **pass** for case 1. 

Run by hand by a tester (macOS, Apple silicon, v0.51.0 release, the site block with `--no-witness`, Claude Code driven with `claude -p`): case 2 **pass**, a card appeared before the payment. Findings: [#4108](https://github.com/action-state-group/actionstate/issues/4108), [#4109](https://github.com/action-state-group/actionstate/issues/4109), [#4110](https://github.com/action-state-group/actionstate/issues/4110).
