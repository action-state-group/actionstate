# The History card

**Promised by:** <https://actionstate.ai/> (step 3), [skills/deal/references/book.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/references/book.md), `capsulectl deal standard-history --help`
**Needs:** path A of [install.md](install.md) done first, and in your terminal `export PATH="$HOME/.local/bin:$PATH"`. The card of an empty profile needs no agent; a card with deals needs one.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

```bash
capsulectl deal init --profile card --dir ~/card-store --no-witness
capsulectl deal standard-history declare --profile card --holder-kind person
capsulectl deal tick --profile card
capsulectl deal standard-history card --profile card --out card.json
capsulectl deal verify --bundle card.json
```

## What you should see

Right after `declare` the card is refused until the next checkpoint (it says how many minutes). Run `tick` and `card` again after it; the card verifies.

## Where to stop

After the card verifies. Do not answer anyone's request.

## What to save

`card.json`, every output, the waiting time.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64, empty profile: **pass**. `card` was refused right after `declare`; about 7 minutes later, after `tick`, the card was made and `deal verify` and `verify` said VALID. A card with deals: **not yet run**.
