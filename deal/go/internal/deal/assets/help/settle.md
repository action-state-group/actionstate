Usage:
  capsulectl deal settle [flags]

Records a payment in two calls: one before the money leaves (`--sent`) and one when the bank or card answers (`--status`). It moves no money; you pay yourself between the two.

Before: an agreed deal (`deal offer`, `deal note --kind intent`, `deal admit`, `deal agree`) and a pay check that passed, or that the person approved.

## Example: pay the invoice for 12 chairs at 45.00 USD, net 14

File `pay.json` (input of `deal check`):
```json
{"action":"pay","who":{"name":"Oakfield Supply","domain":"oakfield.example"},"terms":{"item":"Chair","quantity":12,"price_minor":4500,"currency":"USD","conditions":{"payment_term":"net 14"}},"amount_minor":54000,"authorized_max_minor":54000,"recourse":{"rail":"invoice"},"payment_ref":"OF-5190"}
```
Money is in minor units (cents). `price_minor` is ONE piece; `amount_minor` is the whole total; `authorized_max_minor` is the most that may be taken. `payment_ref` is the order number the seller showed; if it showed none, leave it out and put `"payment_ref_after_payment":true`. Also allowed: `terms.deposit_minor`, `terms.when`, `terms.place` (text), `recourse.refundable` (true or false). `action` is pay here; `rail` is a lowercase word; `currency` is 3 capital letters; `who` also takes `email`, `phone`, `payee`, `profile_id`.

```sh
capsulectl --profile deal deal check --deal DEAL_ID --input pay.json --summary
```
It prints `check_id` (CHECK_ID). If `proceed` is false, show `card` and record the answer first (`capsulectl deal note --kind approval --help`).

Before paying:
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --sent --check CHECK_ID --payment-ref-type x-deal-v1.merchant_order --payment-ref-origin https://oakfield.example
```
When the person has just said yes to the card, this call records that too: add `--said "WORDS" --shown-card card.txt` (the card's text, unchanged).
It prints a NEW `check` value (SENT_CHECK) and `next`. Do what `next` says: pay, or for a test payment call no payment tool. When the answer comes:
```sh
capsulectl --profile deal deal settle --deal DEAL_ID --check SENT_CHECK --status settled --out payment.json
```
A seller that keeps records takes `payment.json` with `deal receive`; another gets nothing. A failed payment uses up its check: run `deal check` again before retrying. A second `--sent` on a check sends nothing again: it is refused, unless it only finishes what a stopped first run left unrecorded (`recovered: true`) or, with `--out`, writes the saved approval statement.

## The arguments most orders need

| argument | use |
|---|---|
| `--deal ID` | always |
| `--check DIGEST` | first call: the `check_id`; second call: the `check` that `--sent` printed |
| `--sent` | first call only |
| `--payment-ref-type TYPE` | first call; x-deal-v1.merchant_order for the seller's order number |
| `--payment-ref-origin URL` | first call, with that type: scheme and host |
| `--status settled\|failed` | second call. While the answer is pending, run nothing |
| `--out FILE` | second call: the file to send |

All arguments (refunds, money you receive, Lightning, cash): `capsulectl deal settle --help all`
