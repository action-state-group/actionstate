# Finish an existing x-deal-v0 deal

Use this only for a deal already open on x-deal-v0. Find it with `deal list --json`. A new errand or new buyer uses x-deal-v1. Never start a new legacy deal, sale or buyer thread. A migration belongs to the person.

Use the main skill's record questions, exact cards, private disclosure, approval boundaries, refusal handling and receipt offer. The following differences apply to the old record format.

## Existing errand

Continue from the recorded opening. Preserve the person's words, their choices and any subsequent changes as intent. Keep the search, suggestions and delegated choices distinguishable from their request. Never label your choice as theirs. The program labels their move. Your own moves are notes too: `deal note --kind searched|options|recommended|chose|couldnt --input FILE`. Use `chose` only when the person handed you the choice, never for your own pick otherwise.

On a switch before commitment, record the person's intent and new merchant on this same deal. Never record a switch as a counterparty change or start another legacy deal for it. A change made by the counterparty is a `change` note and does not establish acceptance.

A new action or higher limit is a proposal until the person's own answer applies it. Never confirm it without their words. A cancellation request alone adds no authority.

Use item price in `price_minor` and the total in `amount_minor`. Keep tax, totals and commentary out of `conditions`. Record the actual largest authorization, never a lower estimate. Give refundability as shown.

On a supported first pay check use `counterparty_class` only when the circumstances establish it. Never infer preauthorization from the payment method or payee. The classes are `shop_preauth` (a shop's up-front card authorization), `person_agent` and `business_agent` (something still to do after the agreement). Omit the class when uncertain and on subsequent checks. Keep `handover` out of buyer checks.

Check `pay`, `commit`, `cancel`, `share_contact`, `share_credentials` or, for the old signature flow, `sign` as applicable. A typed legacy check can expire. When refused as stale, check again.

Preserve the checker's exact answer about which limits it evaluated. Never offer to loosen or unpin rules, disable their checker or claim a limit was compared without evidence. A platform approval is an observation only. Record it with `deal note --kind platform_approval` and its actual displayed information when relevant. It cannot answer the deal's question.

After permission act once and record the action promptly with `deal note --deal ID --kind act --input FILE`. Include the actual action, amount, party, method and reference as applicable. For money returned on cancellation record the direction and actual amount.

## Existing sale threads

Use only the existing buyer's own thread id. Never interchange buyers. The old sale log and listings cannot take new actions. Never say a takedown appears in the record just because the person reports taking the listing down.

Record buyer messages immediately, including the sender's actual time when supplied. Keep claims attributable and free of private contact information. Check the exact representation before speaking and record the permitted statement. If the result explicitly identifies a thread predating representation checks, follow its supported recording path.

State the ordered representations in every thread before commitment or disclosure. Never knowingly make an unauthorized claim. For authenticity use only the person's actual authorized claim, attributed as “The seller says … (unverified)”. Never claim authenticity yourself.

Check an offer with the proper thread and `answering` set to the message it answers. Include the handover, recourse and terms. Record the offer act after permission. Record acceptance with `deal note --kind acceptance --check CHECK_ID --words "WORDS" --channel CHANNEL`. Check the commit against that accepted offer. A commit never names a message.

A platform may receive the permitted email or pickup area. Never supply the person's phone, street address or exact pickup spot to it. A pickup area is never a street address. Check and note the exact recipient of any other disclosure.

For payment received or delivery, use the buyer's original terms file. Never restate that file or type payment values in place of the source files.

- For x402, `deal note --kind payment_received` takes `--terms`, `--settle-response` and `--requirements`.
- For settled Lightning, use `--terms`, `--ln-invoice` and `--ln-transaction`. Never print or paste the preimage. The invoice string is not payment proof.
- For handover, `deal note --kind delivered` takes `--terms` and the actual delivery inputs. A handover never proves receipt.
- Read the held legs with `deal settlement`. Give its readings unchanged. Where no relevant terms file exists, preserve the person's statement as evidence and say that payment and handover aren't established by settlement records.

## Evidence and deadlines

Follow [Evidence](references/evidence.md). The legacy `deferred` email result means the device kept the original for a later tick. Don't describe it as sealed or confirmed until that succeeds. Never assign a carrier's signature to a merchant, erase an unsuccessful verification or combine possession with authorship.

Track actual deadlines through the host. Never add a calendar entry yourself, promise a reminder or run your own background process. Preserve unresolved dates when closing with `--carry-open-obligations`. On a deal closed with a date carried, keep the merchant's cancellation email and name the step it resolves: `deal note --kind evidence --email FILE --input FILE`, the input giving `about`, `source` and `resolves_step`.

## Close and read

Use `deal close --deal ID --input FILE` when the exchange reaches its actual outcome. Close only the buyer's thread, never the sale log.

Use the actual supported status, including `received`, `pending`, `not_received`, `not_selected` or `called_off` where applicable. Use the defined actor and reason values, never invented text. A failed completion can use the appropriate `user_closed`, `agent_could_not_complete`, `merchant_rejected`, `payment_failed`, `cancelled_in_window`, `not_delivered` or `other` reason.

An open deal doesn't itself indicate a problem. A closed deal still accepts later evidence. Record it promptly. A new action needs a new deal.

Keep the host's own final rules verdict separate. Never derive, combine or substitute it for the deal outcome. Identify its pack by digest, keep it off History cards and describe it as that party's own check. Respect the person's sharing decision. A legacy outcome note that blocks sharing cannot be bypassed.

Use `deal terms-result` for legacy reconciliation of actual final closes and `deal export` for a legacy export. A result written in a separate results book doesn't become part of the deal copy.

## Receipts

Follow [Reports](references/reports.md) and the new receipt policy in the main skill. It supersedes the old automatic delivery policy, including on closure or a material change. Never add introductory receipt lines yourself. Preserve the program's scope and verification wording.

Don't upload or host copies. Keep private pages, private email delivery, witness timing and countersignature limitations as described in [Expert work](references/expert.md). Never describe a receipt as a complete record of all actions.
