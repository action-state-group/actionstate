# Selling

Part of the [deal skill](../SKILL.md): its [Rules](../SKILL.md#rules-never-break-these) and [Points of no return](../SKILL.md#points-of-no-return) bind every step here, and `ID`, `OFFER` and `--profile deal` are as its [Procedures](../SKILL.md#procedures) say.

When the user knows which single item a sale is of, give it a reference:
`deal offer --item-ref REF` on their offer, or `deal receive FILE --item-ref
REF` on a buyer's offer to them.
Once they have approved the commit check for one buyer, the commit check for
another buyer with the same reference is refused: a selling rule, which the
pin of [Setup](setup.md) names. Give the same reference only
for the same single item (several of a kind get one each), and a new one when
they relist. A deal's reference cannot be changed. It stays on their device.
With no reference, the check can't tell whether two sales are of the same item:
it may ask, but it won't refuse the second buyer for that.

## Sale

The user sells one item. On x-deal-v1 each buyer sends an offer: keep each
with `deal receive`, run admission on the buyer you agree with, and agree to
that offer ([Purchase](purchase.md#purchase), steps 4 to 6, with the user as the seller). If the
sale has an item reference, first run `deal check` with `"action": "commit"`
on that buyer's deal and get the user's approval ([Purchase](purchase.md#purchase), step 8): on a
deny, do not agree. Decline
every other buyer's offer with `deal offer decline OFFER --out FILE` and
send each its file. A sale's listings and buyer threads were x-deal-v0 only,
and no new one starts: a sale opened before goes on only through its buyer
threads already open (see [LEGACY-X-DEAL-V0.md](../LEGACY-X-DEAL-V0.md)).

### A buyer who keeps no records

Such a sale is recorded from the user's side alone. The type in the opening is
what is sold, such as `"purchase"`; that the user sells is the offer's
`"role": "seller"`, with `"to": null`:

```sh
capsulectl --profile deal deal offer --input OFFER.json --out offer.sent.json
capsulectl --profile deal deal note --deal ID --kind intent --input SAID.json --opening OPENING.json
capsulectl --profile deal deal admit --deal ID --pack PACK
capsulectl --profile deal deal agree OFFER --out agreement.json
```

`SAID.json` is `{"verbatim": "THE USER'S WORDS"}`. `OPENING.json` names the buyer
in `who`, with an identifier (a domain, an email, a phone or a profile id), and how
the money comes in `recourse`. `PACK` is the selling rules (next section).

A user who was never shown any selling rules needs none for such a sale, unless
they owe the buyer money by its terms too: leave `deal admit` out. `deal agree`
then records that no selling rules were run, and every copy of the report says
so. It decides that itself. If it says that the user has seen selling rules, ask
them about those rules. Never offer this as a way around rules they have.

Run the commit check above before `deal agree` when the sale has an item
reference. The file of `deal agree` is the user's own copy. When they ask for a
report, see [What you say](../SKILL.md#what-you-say-voice-and-say).

## Deciding on the buyer's History card

A seller can weigh a buyer with the published selling rules
(`packs/admission-seller/compiled/pack-definition.json`). The user approves them
once, as a buyer approves shopping rules: `capsulectl --profile deal deal pack
approve --pack PACK`. They may set three amounts there, each a power of ten of
dollars: `--under-missed` (10), `--under-no-card` (1000) and `--under-card`
(10000). The order is: your offer, the buyer's agreement (kept with
`deal receive`), then admission, then your agreement:

```sh
capsulectl --profile deal deal admit --deal ID --pack PACK \
  --card CARD.json --card-anchor CARD.json.anchor.json
```

Leave out `--card` when the buyer showed none. A card counts only when the
buyer's agreement ties it to them; one that is not tied is decided as no card,
and the output says why. A card lifts the
limit only when it shows history (the approval page says what counts); one that
shows none counts as no card. Tell the user the verdict, the rules not met and the
claims the card counts.

Without an agent or a deal book, `capsulectl --profile deal deal admission
check-card --pack PACK --amount 40 --card CARD.json --card-anchor
CARD.json.anchor.json --buyer-agreement AGREEMENT.json` runs the card rules
alone. It seals nothing, names the rules it could not check, and exits 0 when
admitted, 7 when limited, 8 when refused.

## Where the user sells: payment received, and what was delivered

- **What the user received** is a payee leg, sealed when the payment shows
  up, with the amount net of any fee taken and the rail's reference:

  ```sh
  capsulectl --profile deal deal settle --deal ID --received 6000 --receive-fee 0 --status settled \
    --payment-ref-type TYPE --payment-ref REF --out payee-leg.json
  ```

  On x402 add `--payment-ref-network NETWORK`. `--status pending` first when
  the rail says so; a later observation of the same payment names the
  earlier leg with `--supersedes`.
- **Cash the user received** has no rail and no reference: give
  `--payment-ref-type x-deal-v1.cash` alone, with no `--payment-ref`. The record
  takes no `--rail`, is the user's own statement that they received it, and says nothing a rail or
  the buyer confirms. Running the same amounts again records
  nothing: the answer has `"recorded": false` and says when that cash was
  recorded. Tell the user that line and ask whether this is another payment;
  never decide it, and ask every time. Only after the user says yes, run the
  command again with `--second-payment-after` and the answer's
  `second_payment_after`, writing to a new `--out` file.
  A repeat that says something the recorded payment does not is refused, and
  `say` tells the user why; do not retry it. After the user says to add the
  statement, seal it with `deal statement`. After the user says to change the
  mark, run the `deal settle ... --supersedes` command in `error`, which
  records no second payment. If instead the user says it is another payment,
  run the command without the new statement or mark to get
  `second_payment_after`, then as above with them.
  If `say` says that record was later corrected, do not run anything until the
  user says this is another payment. Only then drop `--second-payment-after`
  and run the command again: it records the payment, or answers with a new
  `second_payment_after` to ask about.
- **A second refund of one payment** (paid back in parts) is refused until
  the user says it is another one: the refusal, or a repeat's
  `second_refund_after`, gives the value to name. Ask; never decide it. Only
  after the user says yes, run the command again with
  `--second-refund-after` and that value (a refund you pay back: on the
  `--sent` call, on its own cancel check). All refunds of a payment together
  count as returned at most what was paid.
- **An approval statement from the buyer** (a file with their agent's statement
  about the person's approval of a payment): run `deal receive FILE`, after
  their agreement. It changes nothing on the deal. Your report page shows the
  line; give it as the buyer's agent's word, never as the person's own.
- **A Lightning payment the user received** can also seal its proof of
  payment: the preimage whose SHA-256 is the payment hash, which the payer also
  holds once it has paid (never the invoice).
  Put the preimage in a file, or pipe it in with `--preimage-file -`, and never write it on
  the command line, where the shell history and the process list keep it:

  ```sh
  capsulectl --profile deal deal settle --deal ID --received 6000 --receive-fee 0 --status settled \
    --payment-ref-type ln.payment_hash --payment-ref PAYMENT_HASH \
    --preimage-file preimage.txt --received-to NODE_ID --out payee-leg.json
  ```

  `NODE_ID` is the node the payment came to (66 lowercase hex characters); only
  its per-deal fingerprint is sealed. The preimage must be the one whose
  SHA-256 is `PAYMENT_HASH` and the leg must be `--status settled`; otherwise
  nothing is sealed. The proof is sealed as an evidence record in the user's
  own journal: it is not in the leg, the file written to `--out` (the record
  the buyer receives) or any report or countersign bundle, so those files do
  not carry it. That is a fact about those files, not about the Lightning
  network, where the payer learns the preimage when it pays. If a run stops
  after the leg is sealed, run the same command again and it seals the
  proof. No export or bundle carries the proof, so only a copy of the user's
  deal store itself keeps it: say so if the user asks about backups.
- **What was delivered** is an act on a commit check: `deal check` with
  `"action": "commit"`, the user's answer as in [Purchase](purchase.md#purchase) step 8, then

  ```sh
  capsulectl --profile deal deal perform --deal ID --act deliver --check CHECK_ID \
    --observed carrier_scan --out perform.json
  ```

- **A return the user received** is the seller's own act, with what they
  found, used or unused:

  ```sh
  capsulectl --profile deal deal perform --deal ID --act return_received_unused \
    --observed HOW --answers RECORD_ID --out receipt.json
  ```

  `HOW` is how the return reached them: `carrier_scan`, or `in_person` for
  one handed over. Use `return_received_used` when they found it used. It needs no commit check
  and no words sealed first. `RECORD_ID` is the `record_id` of the buyer's
  return: keep their file with `deal receive` first, and the two count as one
  return. With no return from the buyer yet, leave `--answers` off. The same
  act run again with the same flags records nothing new, so a second returned
  item found in the same condition is recorded only with `--answers` naming the
  buyer's return of it: get their file first. Never decide the condition
  yourself: ask the user. Send the file to the buyer.
- Send each file, and state how the rows went ([Purchase](purchase.md#purchase), step 10).
