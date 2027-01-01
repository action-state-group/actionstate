# deal note --kind change

The seller changed who they are, the terms or the way to get money back, after you agreed them.

Arguments: `--deal ID` `--kind change` `--input FILE`

| member | form |
|---|---|
| `source` | required short word, such as seller_message |
| `who` | `name`, `domain`, `phone`, `email`, `payee`, `relay_address`, `profile_id` (no `domain_age_days`: that is evidence) |
| `terms` | `item`, `quantity`, `price_minor` (one piece, minor units), `deposit_minor`, `currency`, `when`, `place`, `conditions` (object of text) |
| `recourse` | `rail`, `refundable` |

At least one of `who`, `terms`, `recourse`. Give only what changed. The next check asks the person about it.

File `change.json`:
```json
{"source":"seller_message","who":{"email":"accounts@oakfield.example"},"terms":{"price_minor":4800,"currency":"USD"},"recourse":{"rail":"invoice","refundable":false}}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind change --input change.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
