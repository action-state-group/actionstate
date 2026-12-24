# Standard History `/9`: how each deal count is supported

Design note for actionstate#3121. Proposal only: nothing here is built. It follows Steven's ruling
in the issue (2026-12-23) and Sherlock's answers there (issuecomment-8035518387). Read against
`f6c77aec7`. Section numbers are of `spec/standard-history-v0.md` (SH) and
`spec/inference-service-history-profile-v0.md` (IP).

`/9` is `/8` (SH §17) with the members below. Cards of `/1` to `/8` do not change.

## 1. One label for the card

`/9` adds `counts_label`, value `"self_reported"` (IP §7.1). It covers every count on the card,
the new ones included; any other value fails. A verifier or page that shows any count, a single
row included, shows the label with it. `stamped_by_both` stays the holder's statement that it
holds the other half; the reader has not checked it.

A deal entry, where entries are handed over (SH §6), is `peer_confirmed` only when the other
half passes IP §7.2: an accepted peer key, not the holder's, joined by digest, opposite roles.
`stamped_by_both` alone is never `peer_confirmed`, so the two label sets still do not map.
`corroborated` is defined and no card or entry reaches it (IP open point P-60).

## 2. Payments a third party supports

The test: a record from neither party, whose own check passed. Today only an x402 settlement
passing `settlement_onchain` meets it (capsule-evidence `docs/store/ADAPTERS.md`). UCP objects
are signed by the business, which on a seller's card is the seller. ACP checkout and order carry
no signature.

`outside_payment`, a tally over the counted deals that have a row of kind `payment` (SH §15.1):
`of`, `settled_outside`, `no_outside_record`. `no_outside_record` is never shown as a failure.

Work this needs: neither `deal/go` nor `report/go` reads an adapter's check report today, so the
deal entry gains a member the host fills only from a report whose `settlement_onchain` is `PASS`,
for the payment of that deal. The card names the source and the window; activity outside them is
not covered (IP §4.2).

## 3. Referee verdicts: not in `/9`

For a deal, the referee in x-deal-v1 is who rules on a dispute (`deal ruling --referee`), and
that ruling is already counted in `disputes`. No other referee verdict record for a deal was
found in `deal/go`. So `/9` has no verdict member. It is added when such a record exists, with
an eligibility rule for deals (IP §5.3's same-model rule means nothing here), a rule that a
dispute ruling is never also a verdict, and a member name a reader cannot take for the label
`corroborated`.

## 4. The draw rule

- The witness is named before the period and neither party operates it.
- Each side's first commitment for the period is the one that counts.
- The seed is taken from the first checkpoint that witness signs after the later of the two
  commitments.
- No checkpoint: no draw, recorded as such. No substitute seed is chosen afterwards.
- **Steering.** A digest of the checkpoint's root alone can be steered: a party that registers
  last can try entries until the root suits it. So the seed is the digest of the witness's
  signature over that checkpoint, which a party cannot compute without the witness's key.
  Remaining risk: a witness that colludes with a party. A deterministic signature scheme does not
  change this; a witness that signs twice and picks one does, and is the same risk.

The sample record states the rule and the seed. `sample-manifest/v1`
(`spec/judge-record-family-v1.md` §4) has no member for either, so this is `sample-manifest/v2`
with `draw_rule` and `seed`; the weekly judge sample keeps its policy seed.

## 5. Business holders

SH §4 allows `holder_kind` `person` or `node`. `/9` adds `"business"`, with `controller_class`
`"business_declared"`. It is the holder's own controller declaration (the host's holder setting),
not a verified identity, and a page says so. A `node` holder is not a business by default.

`outside_payment` is on a `business` card only. A `person` or `node` card of `/9` has `/8`'s
members and `counts_label`.

## For Steven at the spec PR's head

New token `standard_history/9`; new members `counts_label`, `outside_payment`; new values
`holder_kind: "business"` and `controller_class: "business_declared"`; `sample-manifest/v2`.
`found_later` counts are left out until he answers.

## Order

1. Spec `/9` and `sample-manifest/v2`, with vectors.
2. Go, then Rust and Python, then the viewer.
3. The Mesh trial, after the core hardening job.
