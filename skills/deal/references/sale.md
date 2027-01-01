# Selling

Use the same record, admission, permission and disclosure procedure, with the person as seller and their minimum price recorded.

## Offers and claims

Use `--item-ref REF` on `deal offer` or `deal receive` for a single item. Give the same reference only to offers for that same item. Give another physical item or a relisting a new reference. Without it, a check cannot reliably identify competing commitments.

Keep each buyer's offer separately. Record what the person authorized you to say. Before making a representation about the item, check `action:represent` with the exact words and their class. After permission record those words with `deal note --deal ID --kind claim --check CHECK_ID --input FILE`.

Never assert authenticity yourself. Attribute only a claim the person actually made and authorized, marking an unsupported claim as such. Keep private contact details out of claim text.

State `terms.handover` as `in_person` or `shipped`, and the actual recourse and payment method.

Admit the buyer you intend to agree with. Where an item reference applies, obtain the person's approval on the buyer's commit check before agreeing. On denial don't agree. Decline competing offers once the buyer is chosen.

With the person's approved selling pack, use the buyer's agreement where the offer was yours and pass any History card with its anchor. Give the verdict, failed rules and claims counted. A card that cannot be tied to the buyer doesn't establish their history.

The standalone `deal admission check-card` accepts the pack, amount, currency, card, anchor and buyer agreement. Its answer doesn't seal admission. Selling thresholds on `deal pack approve` belong to the person.

### A buyer who keeps no records

Record such a sale from the person's side alone. The opening's type is what is sold, such as `"purchase"`. The offer says `"role": "seller"` with `"to": null`. The opening names the buyer in `who`, with an identifier of the buyer's own, not the marketplace's (a domain, an email, a phone or a profile id), and how the money comes in `recourse`.

```sh
capsulectl --profile deal deal offer --input OFFER.json --out offer.sent.json
capsulectl --profile deal deal note --deal ID --kind intent --input SAID.json --opening OPENING.json
capsulectl --profile deal deal admit --deal ID --pack PACK
capsulectl --profile deal deal agree OFFER --out agreement.json
```

With selling rules, the offer's `pack_digest` is that pack's digest. With none there is no pack to name: put 64 `a`s there.

A person who was never shown any selling rules needs none here, unless they owe the buyer money by its terms too: leave `deal admit` out, and `deal agree` records that no selling rules were run, which every copy of the report says. If it says the person has seen selling rules, ask them about those rules. Never offer this as a way around rules they have.

## Money received

```sh
capsulectl --profile deal deal settle --deal ID --received N --receive-fee FEE --status STATUS --payment-ref-type TYPE --payment-ref REF --out FILE
```

Use the amount after fees and actual status. Include the network for x402. Use `--supersedes LEG` for a later observation of that payment.

For cash use `--payment-ref-type x-deal-v1.cash` without a reference or rail. It is the person's statement. If the answer says nothing was recorded because the same amount is already present, give that line and ask each time whether this is another payment. Only after a yes use its `--second-payment-after` value and a new file.

A corrected record, added statement or changed mark follows the answer's own instructions. Never turn a correction into a second payment. A second refund likewise needs the person's explicit decision before `--second-refund-after`.

A buyer's approval statement is the buyer's agent's word. Keep it with `deal receive FILE` after the agreement. Never call it the buyer's signature.

## Payment proof and handover

For a settled Lightning payment use `--payment-ref-type ln.payment_hash`, the hash as the reference, `--preimage-file FILE` and `--received-to NODE_ID`. The preimage is the proof, never the invoice. Keep it out of command arguments, chat and copies. Use the file or standard input. Only the private store keeps the sealed proof. A stopped proof write can be completed with the same flags after inspecting the earlier result.

A handover uses the approved commit check and `deal perform --deal ID --act deliver --check CHECK_ID --observed HOW --out FILE`. A handover alone never proves the buyer received it.

For a return received ask the person about its condition. Use `return_received_used` or `return_received_unused` with `--observed HOW`. Receive the buyer's return file first when available and add `--answers RECORD_ID`. Never decide the condition yourself or record an apparent repeat as another identical return without its matching record.

State the outcomes of the rows. Give the person the appropriate files to send.
