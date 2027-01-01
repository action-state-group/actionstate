# deal settle: the other arguments

The usual two calls are on `capsulectl deal settle --help`. `--profile NAME` (global); `-h`, `--help`.

## With the second call (`--status`)

| argument | form |
|---|---|
| `--payment-ref TEXT` | the rail's own reference (on x402.transaction, the transaction). Required for a payment except on ln.payment_hash, bolt12.invoice_payment_hash, acp.order_id and ucp.order_id, and on a merchant order whose number the check recorded or whose checkout failed |
| `--no-payment-ref` | card checkout that showed no order number, or one like a card number |
| `--rail ID` | simulated (no money moved) or the rail's id, such as lightning; leave out if unknown |
| `--row ID` | payment row; default the offer's only one. With more than one payment row, name it on `--sent` too |
| `--statement row=value[:remedy]` | value met, not_met or cannot_tell; remedy one the row lists; repeatable |
| `--mark NAME` | a record named in the offer's `terms_rows.named` that this payment is; repeatable |
| `--remedy-row ID` | this payment is a remedy for that row |
| `--routing-fee N` | fee you paid, minor units |

A card checkout with no order number: `pay.json` has `"payment_ref_after_payment":true`, `--sent` takes no `--payment-ref`, and:
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --check SENT_CHECK --status settled --no-payment-ref --out payment.json
```
If the order number came with the payment, pass `--payment-ref TEXT` in place of `--no-payment-ref`.
With the offer's own rows (this offer lists a remedy `redeliver` on `delivered` and a named record `goods_received`):
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --check SENT_CHECK --status settled --out payment.json --mark goods_received --statement delivered=not_met:redeliver --rail simulated --row paid_as_agreed --routing-fee 0 --remedy-row delivered
```

## Bank account (with either call)

`--paid-account TEXT`: only for a payment whose check named no bank account and the program asks which account you pay; only its ending is kept. Never put the account in another argument.

## Money you receive (no `--check`)

| argument | form |
|---|---|
| `--received N` | required: amount net of fee, minor units |
| `--receive-fee N` | required: fee taken, 0 if none |
| `--status` | pending, settled or failed |
| `--payment-ref-type`, `--payment-ref` | the reference; cash takes the type x-deal-v1.cash alone |
| `--out FILE` | required |
| `--reverses LEG_ID` | it refunds your own payment; LEG_ID is the `digest` that payment printed |
| `--supersedes LEG_ID` | a later observation of a leg you received |
| `--second-refund-after ID` | only after the person says it is another refund: the value the refusal gave |
| `--second-payment-after ID` | cash only, only after the person says it is another payment: the `second_payment_after` value |

A refund you (the buyer) got in cash, first pending, then settled (FIRST_ID is the first call's `digest`):
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --reverses LEG_ID --received 1000 --receive-fee 0 --status pending --payment-ref-type x-deal-v1.cash --out refund.json
capsulectl --profile deal deal settle --deal DEAL_ID --reverses LEG_ID --received 1000 --receive-fee 0 --status settled --payment-ref-type x-deal-v1.cash --supersedes FIRST_ID --out refund-settled.json
```
A second refund of the same payment, only after the person confirms it is another one:
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --reverses LEG_ID --received 500 --receive-fee 0 --status settled --payment-ref-type x-deal-v1.cash --second-refund-after SECOND_ID --out refund2.json
```
(SECOND_ID: the value the refusal of an unconfirmed second refund names.)

Cash you received as seller, twice:
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --received 1000 --receive-fee 0 --status settled --payment-ref-type x-deal-v1.cash --out cash.json
capsulectl --profile deal deal settle --deal DEAL_ID --received 1000 --receive-fee 0 --status settled --payment-ref-type x-deal-v1.cash --out cash-again.json
```
The second call records nothing and prints `second_payment_after` (AGAIN_ID). Only if the person says it is another payment:
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --received 1000 --receive-fee 0 --status settled --payment-ref-type x-deal-v1.cash --second-payment-after AGAIN_ID --out cash2.json
```

## Lightning you received

`--preimage-file FILE` (64 hex characters; `-` for standard input; never the preimage as an argument) with `--received-to NODE_ID` (66 lowercase hex) and `--payment-ref-type ln.payment_hash`.

File `preimage.txt`:
```
1111111111111111111111111111111111111111111111111111111111111111
```
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --received 500 --receive-fee 0 --status settled --payment-ref-type ln.payment_hash --payment-ref 02d449a31fbb267c8f352e9968a79e3e5fc95c1bbeaa502fd6454ebde5a4bedc --preimage-file preimage.txt --received-to 02abababababababababababababababababababababababababababababababab --rail lightning --out received.json
```

## Other reference types

| argument | with type |
|---|---|
| `--payment-ref-network NAME` | x402.transaction |
| `--payment-ref-method NAME` | mpp.reference |
| `--payment-ref-debtor-agent TEXT` | iso20022.end_to_end_id |

## Profiles that pin a check plugin

| argument | use |
|---|---|
| `--approval FILE` | with `--sent`: the person's answer file from `capsulectl record answer --out` |
| `--finish-check-record` | with `--deal` and `--check` alone, after a run exited 4 |
| `--check-record-request FILE` | with `--finish-check-record`: the request to compare |

## When the pay check read the seller's History

| argument | use |
|---|---|
| `--history FILE` | with `--sent`: the same history_card/2 file the check read; repeatable |
| `--counterparty-key KEY` | with `--history`: the same key the check used |
| `--checkpoint-key KEY` | with a stapled history_card/2: the same key the check used |

## Test shops

`--no-order "WORDS"`: with `--status failed`, when it is unknown whether a test shop has the order; the person's own words that it has none, after they looked.
