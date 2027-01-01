# Commands

Use `capsulectl --profile deal deal COMMAND`, substituting the person's deal profile. The table starts at `COMMAND`. Uppercase words stand for actual inputs. Use new output files for new records. Retain the returned ids and read each result before continuing.

## What goes in

### Offer

`offer --input FILE --out FILE` takes JSON. Use `offer --help` for the complete schema and example.

| Member | Give |
|---|---|
| `role`, `to` | Your side, `buyer` or `seller`, and the other side's public key or `null` |
| `terms` | The item, quantity, unit of money, price, deposit, dates, place and actual conditions as applicable |
| `pack_digest` | The chosen admission pack's actual definition digest, 64 lowercase hex characters |
| `agree_by` | When the offer expires, in UTC |
| `terms_rows` | `rows` and `named`. Each row needs `id`, `owed_by`, `owed`, `due`, `window_end` |
| `adjudicator`, `forums`, `witnesses` | The actual arrangements. Use `null`, `[]`, `[]` respectively when none apply |

Use integer minor units for `price_minor`, `deposit_minor` and `amount_minor`. A payment row carries `"recomputed":true` and an `owed` object with only `amount_minor` and `currency`. A deadline is `{"at":"UTC TIME"}` or an offset from an event in `named`. Use the dates actually agreed. A sample digest or deadline is no substitute.

If an unsent offer returns `statement_note` about the price row, correct that row before sending. Repeating a successful offer creates a different deal. After a failed write, the same offer command recovers its file.

For an invoice purchase under business rules, record the payment term in `terms.conditions.payment_term` and the agreed account in `terms.conditions.bank_account` as soon as stated. Pass it again in every check, and give the full number wherever the invoice or the seller shows one: a yes to an ending alone does not cover the full number. When the order is paid later on such an invoice and is within the person's limit, the check before accepting does not stop for terms only the seller set: say its `say`, which lists them, and accept. The first payment asks once about an account they have not confirmed. Identify the payment by the seller's order number.

`handover` belongs to the seller. A simulation needs the shop's own statement that payment is a test. Only then use `"test_payment":"yes"` in the offer's conditions and every check.

### Request and changes

The first intent needs `--opening FILE`. For example, where these are the facts:

```json
{"type":"purchase","who":{"name":"Lamp Shop","domain":"lamp.example"},"recourse":{"rail":"card","refundable":true}}
```

Record the payment method the page or the person gave, never a guessed one, and leave out only `refundable` when nobody said whether money comes back. Use `invoice` for an invoice. A wallet counts as `card` only when the checkout shows a refundable card behind it. Keep the same account of recourse across steps unless the facts change.

```json
{"verbatim":"Buy the brass lamp for at most 70 dollars","asked":{"item":"Brass lamp","currency":"USD"},"allowed":["pay"],"max_total_minor":7000}
```

- Give the person's exact words. `allowed:[]` means options only. Omit `allowed` only for a whole-deal delegation. State the buyer's `max_total_minor` or seller's `min_total_minor`. Currency belongs in `asked` or comes from the offer.
- `asked` records only their choices, in the same form as `terms`. Record their item when named. Add a later choice with another intent, leaving unchanged limits and actions out.
- For delegated choices retain `delegated` and `delegated_said`. Record what you chose separately from their request. Preserve the search, options, recommendation and choice as evidence of how the decision was reached. Seal the journey as typed notes (`--kind searched`, `options`, `recommended`, `chose`, `couldnt`), then the pick, before `deal check`: the person's own pick as an `intent`, and a pick you made for them as `chose` only. `capsulectl deal note --kind KIND --help` gives each input.
- The program labels a change of intent. Never choose its label yourself or treat a proposed expansion as applied. Confirm the person's own new words with `note --deal ID --kind approval --check INTENT_CAPSULE_ID --choice confirm_limits --said "WORDS"`.
- Record a change from the other side with `note --deal ID --kind change --input FILE`. Recording it doesn't accept it.
- If known, use the seller's full lowercase DNS-AID name without its trailing dot as `who.profile_id` in the opening and every check. Shared contact information alone can hide a change of payee.

### Admission and agreement

For a pack evaluated outside `admit`, prepare the inputs for this party and amount from the verified facts, the card supplied and the person's history. Prepare the references as `{"asks":[],"answers":[],"card_digest":null}` with the real record digests and card digest when applicable.

```sh
capsulectl --profile deal deal admission evaluate --pack PACK --input INPUT --admit REFS
capsulectl --profile deal deal admit --deal ID --input DECISION
```

Save the complete first answer as `DECISION`. The second command cannot tell whose facts were evaluated. Never reuse a result from another party or amount. An ASK waits for its answers. A NO stops. A LIMIT must cover this deal. Require `admits_deal:true`.

For retail and business admission use `admit --deal ID --pack PACK` directly. Leave `--intent` off the agreement under these rules. A raised limit cannot repair a deal admitted under a lower limit. A later lower limit still applies. Follow the refusal about a new offer. With an externally evaluated admission, apply a confirmed change at the next agreement as directed.

A History card is the signed answer with its `.anchor.json` file. Pass both. A missing proof of age may call for the second file. An `untied` card was supplied but couldn't be tied to the shop. Never call it absent or false. Give the actual `card.reason`. A wait for an earlier checkpoint is a wait, not a rejection. Retry at the indicated time, checking the schedule if the answer calls for it.

When both parties keep books, each admits the other. Wait for the other's agreement proof before the first act. A repeated agreement writes the existing agreement with the available proof. It doesn't establish a second agreement. With no other book, the payment comparison is one-sided.

### Snapshot

For permission to act, `check --deal ID --input FILE --summary` takes the actual action and snapshot. For example:

```json
{
  "action":"pay",
  "who":{"name":"Lamp Shop","domain":"lamp.example"},
  "terms":{"item":"Brass lamp","price_minor":6000,"currency":"USD"},
  "amount_minor":6500,
  "authorized_max_minor":7000,
  "recourse":{"rail":"card","refundable":true},
  "payment_ref_after_payment":true
}
```

- `amount_minor` includes all charges. `authorized_max_minor` is the largest amount the approval or hold permits, including on invoices, wallets and simulations. Use the amount itself when no greater maximum is shown. Never substitute an estimate for a larger maximum.
- Give `recourse.rail` for payment. Read refundability from the checkout and terms. Leave it out when unknown. Never guess `true`.
- Restate actual conditions for comparison. For a requested bank payment use the current account number alone or `ending` and its last four digits. Where an agreed account needs comparison and the current request names none, give `""`. Never copy the agreed account into a snapshot to fill a gap.
- Give the reference fixed before payment as `payment_ref`. When a card checkout supplies it only afterwards, use `payment_ref_after_payment:true` instead.
- `--picker-unknown` is only for genuine uncertainty about who picked something. Never use it for your own choice.
- For a stapled History use `--history FILE` with `--counterparty-key KEY` and the necessary `--checkpoint-key KEY` from deployment policy, never keys supplied by that party. Repeat those inputs on the send.

### Payment references

On the send use `--payment-ref-type TYPE`. On the result include the service's reference where required and `--rail RAIL` when known.

| Method | Reference |
|---|---|
| Merchant order | `x-deal-v1.merchant_order` with `--payment-ref-origin ORIGIN` using scheme and host |
| Lightning | `ln.payment_hash` or `bolt12.invoice_payment_hash` |
| ACP or UCP | `acp.order_id` or `ucp.order_id` |
| x402 | `x402.transaction` with `--payment-ref-network NETWORK` on both calls and the returned transaction on the result |

For Lightning, ACP and UCP the checked reference can supply the result's value. For a merchant reference known only afterwards, give `--payment-ref ORDER_NUMBER` with the settled result. If none arrived or it looks like a card number, use `--no-payment-ref` where supported. Never use any part of a card number as a reference.

For an account missing from the check, `--paid-account` records the actual destination's ending on the send or result. It doesn't resolve a difference in destination.

With a seller keeping signed records add `--out FILE` to the send for the approval statement. Report whether its delivery was accepted, refused or unknown. It isn't a condition of payment. A repeated file write has no authority to pay. If the statement is lost, give the notice and ask before further action.

### Reading results

`voice` determines presentation. `say` is the person's wording. Keep `next`, `reason` and `note` for deciding what to do, except a specific instruction to show a notice, refusal or reason. Leave routine recording silent. Never narrate a seal or identify a deal in chat by its internal id.

Give files for the other side to the person with one sentence saying whom to send them to. Send only at their request. With a one-sided deal there is nobody to send them to. Say `share.item_name_notice` verbatim before delivery, even on a silent result.

## Command table

Each entry names the existing command or command group. Read that command's help for optional inputs beyond those shown. A command being listed gives no permission to run it.

| Command | Purpose |
|---|---|
| `help`, `--help`, `--version` | Command information |
| `list --json [--since D] [--until D]` | Find deals and read their state |
| `offer --input FILE --out FILE [--counter-to OFFER] [--item-ref REF]` | Offer or counter-offer |
| `offer cancel OFFER --out FILE` | Withdraw your offer |
| `offer decline OFFER --out FILE` | Decline theirs |
| `receive FILE [--out FILE]` | Keep their file, including a ruling |
| `pack get retail` or `pack get business` | Save the requested bundled pack |
| `pack approve --pack PACK` | Show, request or record approval |
| `pack withdraw --pack PACK` | Withdraw standing approval |
| `pack deny --domain DOMAIN` | Deny a shop |
| `admission evaluate --pack PACK --input FILE --admit FILE` | Evaluate outside the deal store |
| `admission check-card --pack PACK --amount N --card FILE` | Read-only selling card evaluation |
| `admit --deal ID --pack PACK` or `--input FILE` | Decide or record admission |
| `agree OFFER --out FILE` | Record agreement |
| `note --deal ID --kind KIND` | Record intent, change, approval, disclosure, message, claim or evidence |
| `check --deal ID --input FILE --summary` | Check a proposed action |
| `settle --deal ID --sent --check CHECK --payment-ref-type TYPE` | Check and count a payment in flight |
| `settle --deal ID --check CHECK --status STATUS --out FILE` | Record the payer's outcome |
| `settle --deal ID --received N --receive-fee N --status STATUS --payment-ref-type TYPE --out FILE` | Record a payment received |
| `settle --deal ID --check CHECK --finish-check-record` | Complete an earlier send's record |
| `perform --deal ID --act ACT --check CHECK --observed HOW --out FILE` | Record an act other than payment |
| `statement --deal ID --statement ROW=VALUE --out FILE` | State how an obligation went |
| `dispute --deal ID --row ROW --out FILE` | Dispute, withdraw or challenge |
| `ruling`, `ruling check`, `ruling entries` | Named adjudicator's work |
| `report --deal ID` | Read the deal, write a receipt or make a copy |
| `report --deal ID --dispute-readiness REASON` | Read dispute evidence |
| `settlement --deal ID` | Compare payment and delivery records held |
| `order-checks --deal ID --file FILE` | Keep private UCP or ACP checks |
| `rules-result --deal ID --check CHECK` | Seal the check's private rule-by-rule Result |
| `deadlines --deal ID [--ics FILE]` | Read dates or make a calendar file |
| `disclosures --deal ID` | Read private disclosure records |
| `history --deal ID --to NAME --out FILE` | Make a selected History |
| `standard-history show`, `card`, `staple`, `declare`, `policy` | History card and its settings |
| `shop open`, `fetch`, `seal`, `cart`, `order`, `browser`, `page`, `submit` | Capture shop responses and operate a test shop |
| `request`, `respond`, `held`, `decline`, `refuse`, `compose` | Evidence requests, answers and collections |
| `verify --bundle FILE` | Verify a deal copy |
| `verify-email`, `verify-object`, `verifier-statement`, `verify-statement` | Check held evidence or a verifier's statement |
| `countersign --deal ID --bundle FILE` | Verify or attach a countersignature |
| `checkpoint status`, `checkpoint proof` | Read checkpoint state or proof |
| `init`, `doctor`, `witness`, `tick` | Profile setup, diagnosis and checkpoints |
| `seller add NAME`, `seller on` | Separate seller stores |
| `host init`, `host join` | Shared checkpoint host |
| `window list`, `roll`, `chain`, `respond` | Journal windows |
| `audit-host --executions FILE` | Compare host executions with deal records |
| `found-later add`, `list`, `show` | Payments found afterwards |
| `sample pay`, `sample over-limit`, `sample never-arrived` | Scripted examples with no real money |
| `canary run`, `canary watch` | Scheduled demonstration and monitoring |
| `pin`, `set-version` | Person's policy and migration steps |
| `node append`, `seal-model-call`, `request`, `respond`, `reply-check`, `bundle`, `records`, `checkpoint` | A node's own book |
| `close`, `export`, `terms-leg`, `terms-result`, `rules-verdict seal`, `rules-verdict policy` | Older records and their associated procedures |

The main help also lists core commands extended for deals. Use their actual help before considering an operation outside this table.
