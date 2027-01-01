# deal note --kind approval

The person's answer to a check that paused, or to a proposed higher limit.

Arguments: `--deal ID` `--kind approval` `--check ID` `--choice ID` `--said "WORDS"` `--shown-card FILE`, optional `--shown-options JSON`, `--left-open bank_account`, `--confirms bank_account`. No `--input`.

| argument | form |
|---|---|
| `--check` | the `check_id` that paused (or the intent note id, for a raised limit) |
| `--choice` | an `id` from the check's `options` (such as proceed, hold); `confirm_limits` for a raised limit |
| `--said` | the person's own words after they saw the card; give them with every answer |
| `--shown-card` | file holding the check's `card` text, unchanged (none for `confirm_limits`) |
| `--shown-options` | only if your buttons had other labels: JSON object of option id to label |
| `--left-open` | `bank_account`, on a yes to an order that does not clearly include the account its card names: the first payment then asks. Without it the yes covers that account |
| `--confirms` | `bank_account`, on a yes to a payment that covers what its card says of an account left open; without it that yes is refused |

## Before

`deal check` printed `proceed: false` with `check_id`, `card` and `options`. Show the card, then ask.

## Example

The check paused because the price became 48.00 instead of 45.00. Write its `card` text, unchanged, to `card.txt`.
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind approval --check CHECK_ID --choice proceed --said "Yes, order at 48 each." --shown-card card.txt --shown-options '{"proceed":"Order","hold":"Do not order"}'
```
Go on only if the output says `proceed: true`. On `hold` the same call takes `--choice hold`, and you stop.

For a raised limit see `capsulectl deal note --kind intent --help`.

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
