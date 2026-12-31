# The receipt and its page

**Promised by:** <https://actionstate.ai/> (step 1), [skills/deal/SKILL.md](https://github.com/action-state-group/actionstate/blob/main/skills/deal/SKILL.md), `capsulectl bundle --help` (`--html`)
**Needs:** path A of [install.md](install.md) done first, and in your terminal `export PATH="$HOME/.local/bin:$PATH"` (it includes the presentation plugin), and a browser (screen).

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

```bash
mkdir -p ~/receipt && cd ~/receipt
key() { capsulectl key generate --output "$1" | sed -n 's/.*"public_key":"\([0-9a-f]*\)".*/\1/p'; }
capsulectl profile create --name first-receipt --type sqlite --sqlite-path "$PWD/capsules.db" \
  --namespace first-receipt --log-id first-receipt-log \
  --signing-key-file "$PWD/producer.seed" --trusted-key "$(key producer.seed)" \
  --checkpoint-signing-key-file "$PWD/checkpoint.seed" --checkpoint-trusted-key "$(key checkpoint.seed)"
capsulectl store init --profile first-receipt
echo '{"spec_version":"capsule-seal-request/v1","capsule":{"ActionID":"order-1","ActionType":"fyi","Operator":"me","Developer":"me","Timestamp":"2026-11-29T12:00:00Z"},"payload":{"order":1}}' > request.json
capsulectl seal --profile first-receipt --request request.json --output receipt.json
capsulectl verify --profile first-receipt --capsule receipt.json
```

```bash
capsulectl cll append --profile first-receipt --capsule receipt.json
capsulectl cll checkpoint create --profile first-receipt
capsulectl bundle --profile first-receipt --root "$(sed -n 's/.*"capsule_id": *"\([0-9a-f]\{64\}\)".*/\1/p' receipt.json | head -n 1)" --out bundle.json --html receipt.html
```

`receipt.html` carries the record's digests, not its contents. This writes a second page that shows them.
`--closure-depth 0` keeps it to this record: without it, records this one cites are opened too. `disclose` also
records the disclosure in the log, as one more entry. Read the page before you send it.

```bash
capsulectl disclose --profile first-receipt --root "$(sed -n 's/.*"capsule_id": *"\([0-9a-f]\{64\}\)".*/\1/p' receipt.json | head -n 1)" --closure-depth 0 --out disclosed.json --html disclosed.html
```

Then open `receipt.html` and `disclosed.html` in a browser, and again with the network off.

## What you should see

A page that says whether the record has changed since it was sealed, and that no witness vouched for the log.
In `disclosed.html`, the record's entry also shows its contents (`"order": 1`); in `receipt.html` it shows only
their digest.

## Where to stop

When you have read the whole page on a desktop width and on a 390 px wide phone view.

## What to save

Screenshots (light, dark, narrow), both page files.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64, after path A: the commands ran and wrote `receipt.html` (2.1 MB); `verify` passed. Path C of the install sheet also wrote one, at v0.47.0. Those two pages were not viewed.

Run by hand by a tester (macOS, Apple silicon, v0.51.0 release files, path B of the install sheet): the commands ran and `verify` passed; the page was viewed at 1280 and 390 px, light and dark, offline, with no overflow, page error or network request: **pass, with findings** [#4103](https://github.com/action-state-group/actionstate/issues/4103) to [#4107](https://github.com/action-state-group/actionstate/issues/4107).

Scripted run of the commands above including `disclose` (macOS, Apple silicon, capsulectl v0.1.29 and the v0.51.0
presentation plugin): both pages were written; `disclosed.html` shows `"order": 1` and `receipt.html` does not; the
log then holds a second entry.
