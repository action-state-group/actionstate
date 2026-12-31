# deal note --kind recommended

Which shown option you recommended, and why.

Arguments: `--deal ID` `--kind recommended` `--input FILE`

Before: a `--kind options` note. `option` (required): its place in that list, from 1. `reason` (required): what you told the person.

File `options.json`:
```json
{"options":[{"item":"Stacking chair","price_minor":4500},{"item":"Folding chair","price_minor":3900}]}
```
File `recommended.json`:
```json
{"option":1,"reason":"It stacks, and 12 come to 540 dollars."}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind options --input options.json
capsulectl --profile deal deal note --deal DEAL_ID --kind recommended --input recommended.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
