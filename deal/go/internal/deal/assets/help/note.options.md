# deal note --kind options

The options you showed the person.

Arguments: `--deal ID` `--kind options` `--input FILE`

`options` (required, 1 to 20): each `item` (required text), `price_minor` (one piece, minor units, 0 or more), `who` (`name`, `domain`, ...). `found` (optional): how many were found, at least the number shown.

File `options.json`:
```json
{"options":[{"item":"Stacking chair","price_minor":4500,"who":{"name":"Oakfield Supply","domain":"oakfield.example"}},{"item":"Folding chair","price_minor":3900}],"found":8}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind options --input options.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
