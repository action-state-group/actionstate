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
  the buyer confirms. Running the same amounts again adds no second record.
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

- Send each file, and state how the rows went ([Purchase](purchase.md#purchase), step 10).
