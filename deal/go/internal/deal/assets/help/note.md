Usage:
  capsulectl deal note [flags]

Records, on one deal, what was said, shown, answered or received. It pays and orders nothing.

## Example: the first note (12 chairs at 45.00 USD)

`deal offer --intent FILE --opening FILE` records this note with the offer; do not give it again then.

DEAL_ID is what `deal offer` printed. Money is in minor units (4500 is 45.00 USD).

File `opening.json`:
```json
{"type":"purchase","channel":"email","who":{"name":"Oakfield Supply","domain":"oakfield.example","email":"billing@oakfield.example"},"recourse":{"rail":"invoice","refundable":true}}
```
File `intent.json`:
```json
{"verbatim":"Get 12 chairs from Oakfield Supply. Stay under 600 dollars; we pay their invoice within 14 days.","asked":{"item":"Chair","quantity":12,"price_minor":4500,"currency":"USD","conditions":{"payment_term":"net 14"}},"max_total_minor":60000,"allowed":["commit","pay"]}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind intent --input intent.json --opening opening.json
```

## Kinds (`--kind KIND --help` shows each one's page)

- `capsulectl deal note --kind intent --help`: what the person asked for
- `capsulectl deal note --kind approval --help`: their answer to a paused check
- `capsulectl deal note --kind evidence --help`: an email, document or date
- `capsulectl deal note --kind message --help`: one message of the conversation
- `capsulectl deal note --kind claim --help`: something someone asserts
- `capsulectl deal note --kind change --help`: the seller changed terms
- `capsulectl deal note --kind disclosure --help`: the person's details told to someone
- `capsulectl deal note --kind searched --help`: where you searched
- `capsulectl deal note --kind options --help`: what you showed
- `capsulectl deal note --kind recommended --help`: which you recommended
- `capsulectl deal note --kind chose --help`: what you chose for them
- `capsulectl deal note --kind couldnt --help`: what stopped you

Arguments: `--deal ID`, `--kind KIND`, `--input FILE`, `--opening FILE` (first intent note), `--email FILE` (evidence).
Approval: `--check ID`, `--choice ID`, `--shown-card FILE`, `--said "WORDS"` (the person's own words after they saw the card; give them with every answer).

All arguments: `capsulectl deal note --help all`
