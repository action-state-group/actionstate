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

A deal entry, where entries are handed over (SH §6), is `peer_confirmed` only when all of IP §7.2
holds: the holder's half verifies under the holder key; the other half verifies under a key the
relying party accepts, not the holder's; both carry one join reference; the holder's half cites
the other half by its digest; the roles are opposite. The x-deal-v1 counterparty check
(`dealprofile/xdealv1/counterparty_half.go`) covers key, deal, offer and role but no citation of
the other half by digest, so the spec states the deal's join, or deal entries stay
`self_reported`. `stamped_by_both` alone is never `peer_confirmed`, so the two label sets still
do not map. `corroborated` is defined and no card or entry reaches it (IP open point P-60).

## 2. Payments a third party supports

The test: a record from neither party, whose own check passed. Today only an x402 settlement
passing `settlement_onchain` meets it (capsule-evidence `docs/store/ADAPTERS.md`). UCP objects
are signed by the business, which on a seller's card is the seller. ACP checkout and order carry
no signature.

`outside_payment`, a tally over the counted deals that have a row of kind `payment` (SH §15.1):
`of`, `settled_outside`, `no_outside_record`. `no_outside_record` is never shown as a failure.

Counting rules:

- A deal is `settled_outside` only when **every** row of kind `payment` has its own passing
  settlement. A deal with some rows covered is `no_outside_record`.
- One settlement (network, asset, payer, authorization nonce) supports one row of one deal. When
  two offer it, it goes to the deal with the earliest `agreed_at`, then the lowest deal id, then
  the first row, so every recomputation gives the same counts.
- `settlement_onchain` shows that an authorization was executed, not that it paid this deal. The
  settlement must also match the payee and the amount the deal agreed, and be bound to the deal
  by its records.
- **One card, one time** (SH §11.1): the check report is a record in the deal's book, counted only
  if it is there as of the anchor's time. A report obtained later changes no earlier card. A
  `counts_recompute` without the report in the handover is `NOT_CHECKED`.

Work this needs: neither `deal/go` nor `report/go` reads an adapter's check report today. The
card names the source and the window; activity outside them is not covered (IP §4.2).

## 3. Referee verdicts: not in `/9`

For a deal, the referee in x-deal-v1 is who rules on a dispute (`deal ruling --referee`), and
that ruling is already counted in `disputes`. No other referee verdict record for a deal was
found in `deal/go`. So `/9` has no verdict member. It is added when such a record exists, with
an eligibility rule for deals (IP §5.3's same-model rule means nothing here), a rule that a
dispute ruling is never also a verdict, and a member name a reader cannot take for the label
`corroborated`.

## 4. The draw rule

**Replaced by the spec's draw rule (actionstate#3161).** This section draws cases so that a seller
who lists only good deals steers the drawn group; the spec draws from one candidate set instead,
and still shows every one-sided deal.

- The witness, its operator, its receipt key id, the period and the sample size `n` are named in
  the sample record's rule before the period. `n` is a positive integer. Neither party operates
  the witness. Each commitment carries the digest of this rule, so both sides sign it; two
  commitments with different rules give `no_draw`.
- **What a commitment fixes.** Each side's commitment carries the digest of that side's list for
  the period and its count. The list is the deal references of its deals in the period (the
  reference both sides' records carry), sorted, each once; the digest is the SHA-256 of its JCS
  form. A list supplied that does not match the digest and count is not the side's list; with no
  matching list the draw is `NOT_CHECKED`. So neither side changes its list after the seed.
- Each side registers its commitment with that witness under a subject that names the deal or
  holder, the period and the side. The witness checks no submitter's signature, and its entry hash
  covers a COSE statement's protected header and payload, not its signature. So the side's signed
  commitment, signature included, is the **payload** of the statement registered: the signature is
  fixed at registration and cannot be supplied or withheld afterwards. The earliest entry under
  the subject whose payload is a valid commitment signed by that side counts, so a second
  commitment changes nothing.
- The signed commitment itself names the deal or holder, the period, both sides' roles and the
  subject, and the outer statement's subject must equal it. An old commitment wrapped again for a
  new period is not a commitment of that period.
- **An entry nobody claims.** Anyone can register under a subject. An earlier entry whose
  statement nobody supplies leaves the draw `NOT_CHECKED`, and a page says "an earlier entry
  under this subject is unexplained" and blames nobody. The way out is before the seed: each side
  reads the listing and, if it is not clean, both sign one statement moving to the next attempt
  number, which the subject carries, and register it with the witness. **A move counts only when,
  at its `leaf_index`, at least one of the two sides' subjects for the abandoned attempt had no
  entry at all.** No seed could exist then, and a verifier reads that from the listing. So nobody
  moves after seeing a seed. Junk under both subjects closes the way out. A page shows the
  attempt number.
- **The same commitment registered twice.** What makes a new entry is the entry hash (the outer
  protected header and payload). A repeat with the same entry hash, even under another outer
  signature, returns the stored Receipt, so there is one. The same signed commitment in a
  statement with a different entry hash is a second entry with its own Receipt: for that side the
  earliest entry counts, and a verifier sees both in the witness's listing, by `leaf_index`. Each
  side's earliest entry is taken first; the seed comes from the later of those two. So one side at
  10 and 30 and the other at 20 draws from the Receipt at 20.
- **A verifier asks the witness itself** for everything registered under the two subjects, never
  a list a party hands over. The witness returns Receipts and digests (by default it keeps no
  statement bytes), so whoever holds each statement supplies it and the verifier checks it against
  the entry hash. If any entry earlier than the claimed commitment cannot be obtained, the draw is
  `NOT_CHECKED`, never shown as verified. Junk registered under a subject can therefore block a
  verification, but cannot steer a draw.
  The same holds when the claimed commitment's own statement is not supplied: it is never read
  as not registered. A side can see the seed and then withhold its statement, so it cannot change
  a draw but can stop one from being verified; a page says `NOT_CHECKED` and whose statement is
  missing.
- **The seed** is the SHA-256 of the signature of the Ed25519 Receipt the witness issued when the
  later of the two commitments was registered. In that Receipt `leaf_index` is `tree_size - 1`,
  so it is the first tree holding both, and a verifier needs no checkpoint numbering. The other
  commitment's Receipt shows it at a smaller index.
- **Which signature counts:** that one Receipt, under the named key. A Receipt re-issued under
  another algorithm or key never counts. Two different signatures seen for it: `no_draw`, with
  that reason.
- No such Receipt, a missing commitment or two empty lists: `no_draw` with that reason. No
  substitute seed is chosen afterwards.
- **From seed to cases.** Every deal that only one side lists is a case, all of them, and is
  shown as a finding naming which side lists it: never dropped. From the deals both list, the
  cases are the first `n` (all of them when fewer) ascending by the hex of
  `SHA-256( u32be(len(utf8(seed))) || utf8(seed) || utf8(deal reference) )`, ties by reference
  (the ordering of `docs/skills/calibration-sampling-spec.md`); `seed` is its lowercase hex.
- **What a page says:** "drawn using witness X". Never "random" or "independent".
- **What a witness must keep.** A witness can be named only if it keeps the Receipts and lists
  them by subject for as long as the draw can be reviewed. capsule-anchor does by default, and
  stops if its operator sets a retention limit.
- **What it does not do.** It trusts the named witness, which can sign twice and publish one, or
  publish nothing. Two sides acting together choose their own lists. A side that wants no sample
  can refuse to commit, post an entry it never claims, or withhold its statement or list: it gets
  no verified draw, never a chosen one. A side can pad its list, which adds cases to review and
  lowers no other deal's chance.

**What a side that wants a favourable sample can still do.** Buyer lists `d1 d2 d3 d4`; the
seller did badly on `d3`; `n` is 2.

| Step | The seller tries | Result |
|---|---|---|
| Before the period | choose the witness or `n` | both commitments sign the rule; a different one is `no_draw` |
| Commit first | list `d1 d2 d4` | `d3` is only in the buyer's list: reviewed for certain, and shown |
| Commit first | list `d3` under another reference | two one-sided deals, both reviewed |
| Commit first | add invented `x1 x2` | both reviewed and shown; `d1`–`d4` are drawn as before |
| Commit second, list seen | copy or cut the buyer's list | it moves deals between "both" (drawn) and one-sided (certain), never out |
| Commit second | register several commitments, keep the best seed | the first counts; hiding it leaves `NOT_CHECKED` |
| After the seed | change the list or commitment | the digest and the earliest entry are fixed |
| After the seed | withhold, or ask for a new subject | `NOT_CHECKED`; a move after both subjects have entries never counts |
| Any time | not commit, or post an unclaimed entry first | no verified draw; who blocked may be unknown |

With the lists `d1 d2 d3 d4` and `d1 d2 d4`: the cases are `d3` (only the buyer lists it) and the
first 2 of `d1 d2 d4` by the seed's ordering.

**The witness today.** `witness.agentactioncapsule.org` (capsule-anchor at `65a7d4f`) meets this
without a change: a registration appends and signs under one writer section, so the Receipt's
tree ends at the new leaf; the Receipt is stored and returned again on a repeat while retained; Ed25519 signs
the same input the same way. Its tree heads cannot be used: they carry no number or predecessor,
and a later signing of the same tree has a new time and so another valid signature. The Receipt
does sign its registration time. A seed with no time in it would need the witness to add one
signature over `{root_hash, tree_size}` alone; the rule above is the smaller change and is
recommended. A unique source (a randomness beacon, or a VRF, RFC 9381) would remove the choice
among signatures, not silence or a chosen input, and is not proposed.

**Mesh trial.** We operate that witness. A trial on our own nodes tests the mechanism only; a
trial that shows the rule between parties uses others' nodes or another operator's witness.

The record is `sample-manifest/v2`, with `outcome` (`drawn` or `no_draw`), `draw_rule` (the
witness, operator, key id and sample size among it), each committed side's list digest and count (absent, not empty, for a side that did not
commit), when drawn, `seed` and at least one case, and, whenever both lists are available, the one-sided deals with the side that lists each, the candidate count and the count both list and neither backs (actionstate#3161). The weekly
judge already writes `seed`, `rule` and `selected` under `sample-manifest/v1`
(`judge/run_weekly.py`); that path and its policy seed do not change.

## 5. Business holders

SH §4 allows `holder_kind` `person` or `node`, a profile sets it once, and `/1` to `/8` answer
with those two values. A third value would leave a business holder unable to answer an older
request. So `holder_kind` does not change, and `/9` adds `holder_business`, present only with the
value `"declared"`: the holder's own declaration (the host's holder setting), not a verified
identity, and a page says so.

`holder_business` goes only with `holder_kind` `node`; a `person` card that carries it fails
`card_form`. A `node` holder is not a business by default. A business whose profile is already set
to `person` cannot change it: it sets up a new holder profile as `node`, and its History starts
there; the person profile's deals are not carried over.

`outside_payment` is on a card with `holder_business` only. Any other `/9` card has `/8`'s members
and `counts_label`.

## For Steven at the spec PR's head

New token `standard_history/9`; new members `counts_label`, `outside_payment` and
`holder_business` (value `"declared"`); `sample-manifest/v2`. `found_later` counts are left out
until he answers.

## Order

1. Spec `/9` and `sample-manifest/v2`, with vectors.
2. Go, then Rust and Python, then the viewer.
3. The Mesh trial, after the core hardening job.
