# deal note --kind intent

What the person asked for, and any later change to it. The first one opens the deal (after `deal offer`). `deal offer --intent FILE --opening FILE` records it in the same call; then give no `--opening` here again.

Arguments: `--deal ID` `--kind intent` `--input FILE`, and `--opening FILE` on the first one only.

## Members of `--input`

| member | form |
|---|---|
| `verbatim` | required text: the person's own words |
| `asked` | object: `item` text; `quantity` whole number; `price_minor` one piece, minor units; `deposit_minor` minor units; `currency` 3 capital letters (never at the top level); `when` text; `place` text; `conditions` object of text values with names like `payment_term` |
| `asked_option` | the place, from 1, of the listed option they picked (after `--kind options`) |
| `max_total_minor` | buyer's limit on the total, minor units |
| `min_total_minor` | seller's lowest total, minor units |
| `party_role` | buyer or seller; default the deal's own role, and a different one is refused |
| `allowed` | list of pay, commit, cancel, share_contact, share_credentials, offer (rental and service also sign) |
| `delegated` | `["item"]` when the person leaves the choice of item to you; then no `asked.item` |
| `delegated_said` | their words handing you the choice; required with `delegated` |
| `ordered_representations` | seller only: list of claim classes the buyer must be told (see `capsulectl deal note --kind claim --help`) |
| `who` | later notes only, only when the person switches seller: the `who` members below |
| `why` | later notes only, only on a switch or a raised limit: their words |

## Members of `--opening`

`type` (purchase, rental, booking, service); `channel` (optional); `who`: `name`, `domain`, `phone`, `email`, `payee`, `relay_address`, `profile_id` (all text), `domain_age_days` (whole number); `recourse`: `rail` (lowercase word), `refundable` (true or false).

## Example: open the deal

File `opening.json`:
```json
{"type":"purchase","who":{"name":"Oakfield Supply","domain":"oakfield.example"},"recourse":{"rail":"invoice"}}
```
File `intent.json`:
```json
{"verbatim":"Get 12 chairs from Oakfield Supply, under 600 dollars, on their invoice, net 14.","asked":{"item":"Chair","quantity":12,"price_minor":4500,"currency":"USD","conditions":{"payment_term":"net 14"}},"max_total_minor":60000}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind intent --input intent.json --opening opening.json
```
Next: `deal admit --deal DEAL_ID --pack PACK_PATH` (`deal pack status --rail invoice` prints the path).

## Example: a higher limit

File `raise.json`:
```json
{"verbatim":"You can go up to 700 dollars.","max_total_minor":70000}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind intent --input raise.json
```
A higher limit or a new action is only a proposal. The output's `next` gives the `--check` value (INTENT_ID). Ask the person, and only on their yes:
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind approval --check INTENT_ID --choice confirm_limits --said "Yes, 700 is fine."
```

## Example: the person switches seller

File `switch.json`:
```json
{"verbatim":"Buy them from Elm Office instead.","who":{"name":"Elm Office","domain":"elmoffice.example"},"why":"Buy them from Elm Office instead."}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind intent --input switch.json
```

## Example: you sell (your own deal, after `deal receive` of the buyer's offer)

File `seller-opening.json`:
```json
{"type":"purchase","channel":"email","who":{"name":"Example Buyer","email":"buyer@buyer.example"},"recourse":{"rail":"invoice"}}
```
File `seller-intent.json`:
```json
{"verbatim":"Sell them 12 chairs, not below 500 dollars.","party_role":"seller","asked":{"item":"Chair","quantity":12,"currency":"USD"},"min_total_minor":50000,"ordered_representations":["delivery_date"]}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind intent --input seller-intent.json --opening seller-opening.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
