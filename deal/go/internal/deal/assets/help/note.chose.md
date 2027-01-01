# deal note --kind chose

What you chose, when the person left the choice to you.

Arguments: `--deal ID` `--kind chose` `--input FILE`

Before: the intent note has `"delegated":["item"]` and `delegated_said`, and no `asked.item`. `item` (required text), `price_minor` (one piece, minor units), `who` (only while the deal has no seller yet; a deal opened with a seller takes none).

File `chose.json`:
```json
{"item":"Stacking chair","price_minor":4500}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind chose --input chose.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
