# deal note --kind claim

Something someone asserts about what is being bought or sold.

Arguments: `--deal ID` `--kind claim` `--input FILE`; `--check ID` only for your own claim when you sell.

| member | form |
|---|---|
| `text` | required: the claim |
| `source_kind` | merchant, agent, platform, user or external |
| `source` | short word for where you read it, such as product_page; required for merchant, platform and external |
| `class` | price, condition, features, authenticity, availability, delivery_date, service_scope, warranty, refund_terms, payment_methods, pickup, deadline, address, other; also delivery_promise. Required for your own claim to a buyer |

## Example: the seller's claim

File `claim.json`:
```json
{"text":"The chairs carry a 2 year warranty.","source_kind":"merchant","source":"product_page","class":"warranty"}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind claim --input claim.json
```

## Example: you sell, and tell the buyer something

Check the exact words first.

File `represent.json`:
```json
{"action":"represent","representing":{"class":"delivery_date","text":"The chairs arrive by 8 January."}}
```
```sh
capsulectl --profile deal deal check --deal DEAL_ID --input represent.json --summary
```
If it says `proceed: false`, write its `card` text to `card.txt`, ask the person, and record the answer (skip this when it passed):
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind approval --check CHECK_ID --choice proceed --said "Yes, you can say that." --shown-card card.txt
```
Then note what you said, with that `check_id`:

File `said.json`:
```json
{"text":"The chairs arrive by 8 January.","source_kind":"agent","class":"delivery_date"}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind claim --check CHECK_ID --input said.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
