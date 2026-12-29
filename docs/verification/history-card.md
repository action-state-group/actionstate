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

If `card` is refused after `declare` (`the History card was not built … The next checkpoint is due in about 5 minutes`), no `card.json` is written and `verify` then says `input file not found: card.json`: wait the minutes it says, then run the last three lines again.

### A card with deals

The commands above make the card of the profile `card`, which holds no deal. An agent records its deals in the profile `deal`, so for a card with deals:

1. Do case 2 of [check-before-paying.md](check-before-paying.md) once or more (it needs a signed-in agent; add `--no-witness` as that sheet says).
2. Then make the card of the profile `deal`:

```bash
capsulectl deal standard-history declare --profile deal --holder-kind person
capsulectl deal tick --profile deal
capsulectl deal standard-history card --profile deal --out card.json
```

If this card is refused the same way, wait, then run `tick` and `card` again. Once the card is written, check it:

```bash
capsulectl deal verify --bundle card.json
```

### The card as a page

The page needs the `book` and `presentation` plugins and the History card's module files. Get them from the release, as [install.md](install.md) path B does (`OS-ARCH` is `darwin-arm64`, `linux-arm64` or `linux-amd64`):

```bash
base=https://github.com/action-state-group/actionstate/releases/download/actionstate/v0.51.0 \
  && curl --fail-early -fsSL -O $base/SHA256SUMS -O $base/capsulectl-book-v0.51.0-OS-ARCH -O $base/capsulectl-presentation-v0.51.0-OS-ARCH -O $base/standard-history-v0.51.0.tar.gz \
  && sha256sum --ignore-missing -c SHA256SUMS \
  && chmod +x capsulectl-book-v0.51.0-OS-ARCH capsulectl-presentation-v0.51.0-OS-ARCH \
  && capsulectl plugin install ./capsulectl-book-v0.51.0-OS-ARCH \
  && capsulectl plugin install ./capsulectl-presentation-v0.51.0-OS-ARCH \
  && tar -xzf standard-history-v0.51.0.tar.gz -C ~/.local/lib/capsulectl/plugins \
  && capsulectl presentation build --bundle card.json --out card.html
```

On a Mac use `shasum -a 256` in place of `sha256sum`. Open `card.html` (screen).

## What you should see

Right after `declare` the card is refused until the next checkpoint (it says how many minutes). Run `tick` and `card` again after it; the card verifies.

## Where to stop

After the card verifies. Do not answer anyone's request.

## What to save

`card.json`, every output, the waiting time.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64, empty profile: **pass**. `card` was refused right after `declare`; about 7 minutes later, after `tick`, the card was made and `deal verify` and `verify` said VALID.

Run by hand by a tester (macOS on Apple silicon, v0.51.0 release, 2026-12-29): **pass, with findings**. The empty card was refused right after `declare` and made 5.5 minutes later, `deal verify` VALID. A card with two simulated purchases ($5 and $6, made by Claude Code after the site's Mac block with `--no-witness`), made on the profile `deal`: `deal verify` and `verify` VALID, and the page opened (headless Chrome at 1280 and 390 px, light and dark, offline; not a window on the desktop). Findings: [#4184](https://github.com/action-state-group/actionstate/issues/4184), [#4185](https://github.com/action-state-group/actionstate/issues/4185), [#2453](https://github.com/action-state-group/actionstate/issues/2453), [#2306](https://github.com/action-state-group/actionstate/issues/2306). Not run: the shared copy of the card, and answering anyone's request.
