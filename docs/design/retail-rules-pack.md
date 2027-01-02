# Retail rules pack

Status: design for [evidencebook#1715](https://github.com/action-state-group/evidencebook/issues/1715),
step 1 of 2. It settles what the build makes and where; the build is step 2. Every file reference
is to `main` at c0c7bcbcd.

## 1. The ruling

Steven ruled on 2026-12-16 at 14:45 UTC ("yes recommendation on 7") on Sherlock2's
recommendation, both recorded in Sherlock2's comment on the issue, which also holds the
acceptance points
([#1715 comment](https://github.com/action-state-group/evidencebook/issues/1715#issuecomment-7774678258)):
a retail rules pack that a person approves once lets their agent place a first order with a shop
that has no History card.

1. **Refundable card payment:** the pack sets no fixed cap. The buyer's own limit for the purchase
   (`max_total_minor`) applies.
2. **Payment that can't be reversed** (Lightning, stablecoin, bank transfer): admitted only under
   $10.
3. The pack names no shops. It refuses a shop on the person's deny list, or one with a ruling
   against it in the person's own records in the last 180 days.
4. Nothing is admitted until the person has approved the pack. The agent never approves, writes or
   edits it.
5. The final review before payment is unchanged.
6. The record shows the decision, the pack and the person's approval of it, and says: "Admitted
   under your retail rules. This shop showed no History card, so its record was not checked."
7. A History card that is shown but fails verification still limits the purchase, as in Steven's
   11-17 ruling.
8. Tests cover a card order above $10 (admitted), the same order by Lightning (not admitted), and
   one over the buyer's own limit (not admitted).

Two details are Sherlock2's reading of the ruling, not Steven's words, as the issue comment says:
**a purchase with no stated limit is not admitted on an assumed one** (in point 1), and **a payment
whose type or refundability isn't recorded is treated as irreversible** (in point 2). This note
marks each place it applies them with *(Sherlock2's reading)*.

The ruling narrows Steven's 2026-11-17 ruling for people who approve the pack. That ruling lifts a
merchant with no card to GO under $10 only after at least 3 settled deals with it, no conflicting
deal and no adverse ruling in 180 days, and a card that fails verification still limits
(packs/admission-muse-buyer/pack-source.yaml:11-19; docs/skills/admission-pack-profile-v0.md §4.1).
People who have not approved the retail pack keep the stop-and-tell text of
[#2005](https://github.com/action-state-group/evidencebook/pull/2005).

## 2. What exists today

- **The purchase flow** seals the offer with the pack's digest (step 2), then admission (step 4:
  `capsule-engine admission evaluate --pack PACK --input INPUT --admit ADMIT`, then `deal admit
  --deal ID --input admission.json`), then the intent with its opening (step 5: `max_total_minor`
  in the intent, `recourse: {rail, refundable}` in the opening), and the final review is `deal
  check` with the exact total, payee and rail as the checkout shows them at the end (step 7)
  (capsulectl/skills/deal/references/purchase.md:41-66, 99-114).
- **The agent writes the evaluator's input.** `deal admit` reads only the engine's output and
  "cannot tell which run it came from" (purchase.md:51-52). `ParseAdmission` evaluates nothing
  (deal/admit.go:42-51). `deal agree` checks that the admit is not ASK or NO and is this deal's when
  `deal admit` sealed it; an admit sealed another way is cited as named (deal/admit.go:302-351).
  The store holds no pack.
- **The evaluator's inputs** (engine/go/admission/evaluate.go:13-48) are the amount and currency,
  platform facts, the card, the person's own book with the counterparty (settled, conflicting,
  verdicts), the operator's lists, vouches, stake, a selection, judged rows, asks and pins. Nothing
  about how the buyer pays or the buyer's own limit. The compiler keeps its own closed list of
  predicates (compiler/admission_pack.py:37-55).
- **Resolution** (profile §4; evaluate.go:429-565): a failing `NO` row decides NO; a missing band
  input, or a `NO` row whose input is missing, decides the pack's `missing` default; a `LIMIT` row
  that does not pass lowers the tier to the one below its `from`, so a card row that reads
  `not_read` because no card was served lowers it too. Only `card.disputes_against` with reason
  `no_dispute_tally` may be recorded without lowering (`on_unread: record`, evaluate.go:467-470).
  The own-settled lift of §4.1 is the one way past the card rows, and it needs the own-settled row
  to pass, so it never admits a first order.
- **Above the top tier** a deal whose band no tier holds is LIMIT at the top tier
  (evaluate.go:531-535), which does not admit it.
- **The admit record** requires `card_digest`, "the SHA-256 of the JCS bytes of the counterparty's
  card document the decision read" (dealprofile/x-deal-v1/PROFILE.md:334-341), and the engine
  refuses an `--admit` file without one (engine/go/cmd/capsule-engine/main.go:335-337;
  engine/go/admission/admit.go:49-51). An admission that read no card cannot be sealed today.
- **A person's approval.** `deal note --kind approval` seals a person's answer to a check's card
  with their own words; with no words it is sealed `agent_card`, never `user`
  (plugin/go/internal/deal/deal.go:1534-1552). Where the agent could otherwise approve its own
  act, x-deal-v1 requires the person's signature from their own key over the record's digest,
  carried beside the record (dealprofile/x-deal-v1/PROFILE.md:548-575). The final review's own
  approval already needs it: the record's Capsule is signed by the agent's key, "which never
  stands for the person's" (PROFILE.md:550-552). That signature cannot travel yet: where it goes is
  being defined in agent-action-capsule#627, and the plugin only lists the digests to sign
  (plugin/go/internal/deal/deal_v1_perform.go:283-296). A held payment resumes today only with a
  person's signed answer from an approver key the profile's pin lists (`capsulectl record answer`,
  capsulectl/skills/deal/SKILL.md:444).
- **Money.** An offer's currency is three upper-case letters (x-deal-v0 `terms`,
  dealprofile/x-deal-v0/x-deal-v0.schema.json:225). `dealprofile.AssetScale` gives the scale of its
  `price_minor`: BTC in millisatoshi, otherwise the ISO 4217 minor units
  (dealprofile/standard_history.go:339-371). The evaluator's band never converts between units: a
  sat band and a USD band are never compared (profile §3).
- **The opening is the plugin's.** The opening (its `who` and `recourse`) is a local event the
  plugin seals in its own log; it makes no journal record, and the x-deal-v1 intent record does not
  carry the recourse (plugin/go/internal/deal/deal_v1_events.go:161-190).
- **Who may decide NO.** NO comes only from platform facts, the person's own adjudicated history
  or the operator's config; the lint refuses it on any other row (profile §1, "What the lint
  refuses", Steven's u126 and u137).
- **Not found elsewhere.** No admission predicate over payment refundability or a buyer's limit,
  and no record of a person approving a rules pack, was found in the organization's repositories
  or Mesh-LLM/capsules-plugin. The guard's refundability class (engine/go/guard/engine.go:715) is
  the final review's check, not an admission predicate.

## 3. The pack: `packs/admission-retail`

`asg/admission_retail/1.0.0`, in admission pack profile v0, laid out as the Muse buyer pack is
(`pack-source.yaml`, `compiled/`, `fixtures/cases.json`) with a `packs/catalog.json` entry. It names
no shop (point 3) and keeps no allow list.

```yaml
pack_id: asg/admission_retail/1.0.0
pack_version: 1.0.0
scope: {kind: admission}
source: "evidencebook#1715; Steven's ruling 2026-12-16 (u857)"
outcomes: ["GO", "LIMIT", "NO"]
missing: "LIMIT"
accept:            # every ISO 4217 code dealprofile.AssetScale knows, each its own band;
  USD: {band: USD, scale: 0}   # the build generates this list and T2's from that table
  EUR: {band: EUR, scale: 0}
  # ... GBP, JPY and the rest, each {band: <code>, scale: 0}
  BTC: {band: sat, scale: 8}
tiers:
  - id: T0   # a free deal only: a LIMIT here admits no priced order
    max_decade: {}
  - id: T1   # under $10, or under 10,000 sat: the most an irreversible payment may be
    max_decade: {sat: 3, USD: 0}
  - id: T2   # a refundable card payment: no cap of the pack's own
    max_decade: {USD: 60, EUR: 60}   # ... and 60 for every other ISO 4217 band
budget: {max_asks: 0, deadline_s: 86400}
trust_roots: {controllers: [placeholder-controller], witnesses: [placeholder-witness], judges: [placeholder-judge]}
rows:
  - id: deny-list
    statement: The shop is not on the person's deny list.
    source: operator
    check: operator.not_deny_listed
    from: T0
    on_fail: "NO"
  - id: adverse-adjudication
    statement: No ruling in the person's own records went against the shop in the last 180 days.
    source: own_history
    check: own.no_adverse_adjudication
    params: {window_days: 180}
    from: T0
    on_fail: "NO"
  - id: no-conflicting-deal
    statement: No deal with the shop is CONFLICTING in the person's own records.
    source: own_history
    check: own.no_conflicting
    from: T1
    on_fail: "LIMIT"
  - id: buyer-limit
    statement: The order is within the limit the buyer stated for it, in the same currency.
    source: deal
    check: deal.within_buyer_limit
    from: T1
    on_fail: "LIMIT"
  - id: card-verified
    statement: A History card the shop showed verifies.
    source: card
    check: card.verified
    from: T1
    on_fail: "LIMIT"
    on_unread: "no_card"
  - id: card-fresh
    statement: The card's latest checkpoint is at most 7 days old.
    source: card
    check: card.fresh
    params: {max_age_s: 604800}   # the Muse pack's placeholder
    from: T1
    on_fail: "LIMIT"
    on_unread: "no_card"
  - id: disputes-against
    statement: The card shows no dispute about the shop decided against it.
    source: card
    check: card.disputes_against
    params: {max: 0}              # LIMIT on any loss, the current default (Steven, 2026-11-25)
    from: T1
    on_fail: "LIMIT"
    on_unread: "no_card"
  - id: refundable-card
    statement: The order is paid by a card payment recorded as refundable.
    source: deal
    check: deal.refundable_card
    from: T2
    on_fail: "LIMIT"
```

How each point lands:

- **Point 3.** `deny-list` and `adverse-adjudication` decide NO, as in the Muse pack: NO comes only
  from the operator's config and the person's own history (profile §1, "What the lint refuses",
  Steven's u126 and u137). Both inputs are read by the plugin, never taken from the agent
  (section 5). The plugin refuses before evaluating when the person's deny list cannot be read, so a
  missing list never reaches the evaluator, whose operator input is unchanged (a zero-value operator
  reads as not denied, evaluate.go:1068-1069). The person's own book is always built by the plugin;
  were it unread, the evaluator's `missing` default, LIMIT, would land at T0 (evaluate.go:507-512),
  which admits no priced order.
- **No conflicting deal.** Kept from Steven's 11-17 ruling, which this ruling narrows only by
  dropping the 3-settled-deals condition (Sherlock2, [round 1](https://github.com/action-state-group/evidencebook/pull/2010#issuecomment-7775476283)).
  A first order has no deal with the shop, so it never fails this row.
- **Point 1.** `buyer-limit` fails when the amount is above the buyer's limit and lowers the tier
  to T0: LIMIT, not admitted. It is a `LIMIT` row, not `NO`, because a `deal` row may not decide NO
  under the same rule. The buyer stating no limit reads `not_read`, which lowers the tier the same
  way *(Sherlock2's reading)*.
- **Point 2.** `refundable-card` is read only from T2, so an order under $10 never reads it. At $10
  or more, any payment that is not a card payment recorded as refundable fails it (Lightning,
  stablecoin, bank transfer, a card recorded as not refundable, or a non-card rail recorded as
  refundable) and lowers the tier to T1, which does not hold the deal: LIMIT, not admitted. A
  payment whose rail or refundability is not recorded reads `not_read` and lowers it the same way
  *(Sherlock2's reading)*.
- **"No fixed cap".** T2's USD ceiling is decade 60, the highest the profile allows
  (engine/go/admission/pack.go:535-539). The deal's amount comes from the offer's `price_minor`, at
  most 2^53 − 1 minor units (`safe_uint`, dealprofile/x-deal-v0/x-deal-v0.schema.json:223), so no
  order it can state reaches decade 14: no order meets the above-top-tier LIMIT of
  evaluate.go:531-535, and the buyer's limit is the only cap.
- **T0.** It names no band unit, so it holds only a free deal (profile §3: a zero amount sits in
  the lowest tier). A row that lowers the tier below T1 lands there and admits nothing. Without
  it, the evaluator's floor would be T1 (a LIMIT below the lowest tier is a LIMIT at the lowest,
  evaluate.go:510-512), and a failed card would still admit a $6 order. Because the lint refuses a
  `LIMIT` row from the lowest tier, the `LIMIT` rows start at T1.
- **Point 7, and a card that is shown.** The card rows are the Muse pack's: a card that was
  received must verify, be at most 7 days old and show no dispute decided against the shop; one
  that fails any of them lowers the tier to T0: not admitted. A verified card with no dispute tally
  limits too, as in the Muse pack (it reads `not_read` for a received card, which still acts). This
  ruling is about shops with no card; loosening any card row would need Steven (Sherlock2, same
  message). When no card was received (absent, refused or unanswered, profile §2), every card row
  reads `not_read` and `on_unread: "no_card"` records it without acting (section 4).
- **First order, no settled deals.** No row counts settled deals: Steven's yes drops the 3-deal
  condition for people who approve this pack.
- **Free orders.** A zero amount sits in T0 (profile §3), where `buyer-limit` and `card-verified`
  are not read and a LIMIT at T0 holds the deal (evaluate.go:404-408, 520-529). The pack is for
  purchases, so `deal admit --pack` refuses an offer whose `price_minor` is absent or 0 before it
  evaluates (section 5). The person's own book is always read, because the plugin builds it
  (section 5), so it is never a missing input there.

**The $10 line, exactly.** An x-deal-v1 offer's currency is three upper-case letters
(dealprofile/x-deal-v1/x-deal-v1.schema.json, through the x-deal-v0 `terms`), so an order is priced
in USD or another ISO 4217 code, or in BTC with `price_minor` in millisatoshi
(dealprofile/standard_history.go:339-343, `AssetScale`). A stablecoin or Lightning is how an order
is paid, not what it is priced in.

- A USD order: the band's decade is computed from the decimal digits, never a float (profile §3),
  so T1 holds 9.99 and not 10.00. The line is exact.
- A BTC order: its band is sat (the Muse pack's `BTC: {band: sat, scale: 8}`,
  packs/admission-muse-buyer/pack-source.yaml:44). It has no exact dollar value, so the pack holds
  it under 10,000 sat, the approximation the Muse pack uses for Steven's $10 (pack-source.yaml:20-21,
  55; Sherlock2 on evidencebook-skills#168). A sat deal has no T2, so 10,000 sat or more is never
  admitted, whatever the rail.
- A BTC order's 10,000 sat is below $10 whenever BTC is below $100,000 (at $43,000 it is $4.30),
  so the approximation is stricter than $10 at those prices; it passes $10 only when BTC is above
  $100,000.
- An order priced in any other ISO 4217 currency (EUR, GBP, ...) has a band of its own, named only
  in T2. Paid by a refundable card within a limit in the same currency, it is admitted (point 1
  sets no currency restriction). Paid any other way, it is lowered to T1, which names no band for
  it: not admitted at any amount, since the pack does not convert to dollars.

## 4. Evaluator inputs and predicates

Owner: `engine/` (Go `engine/go/admission` and `engine/go/cmd/capsule-engine`, Rust
`engine/rust/capsule-engine`, moved together as today), with `compiler/admission_pack.py`, the
profile text in docs/skills/admission-pack-profile-v0.md and the vectors under
`vectors/engine/admission/`. All additive within `admission-pack/v0`: an evaluator or compiler from
before them refuses a pack that uses them, as an unknown predicate, source or field, so it fails
closed (profile §6).

- **A row source `deal`:** facts about the deal itself, which the holder states from its own
  records. The lint refuses `on_fail: "NO"` on a `deal` row, as on `card` and the others.
- **`Inputs.Payment`**, `{rail, refundable}`: the rail token and whether it is refundable, each
  absent when not recorded.
- **`Inputs.BuyerLimit`**, `{amount, currency}`: the buyer's limit as a plain decimal in its
  currency (the form of the deal's `amount`), nil when the buyer stated none.
- **`deal.within_buyer_limit`:** pass when the deal's amount is at most the limit in the same
  currency; fail when above it or in another currency (no conversion); `not_read` when
  `BuyerLimit` is nil.
- **`deal.refundable_card`:** pass when the rail token is `card` (the token the opening and the pay
  check use, purchase.md:62; rail tokens are bare or reverse-DNS, x-deal-v0 `ns_token`) and `refundable` is
  true; fail when either is recorded and they do not make a refundable card payment; `not_read`
  when the rail or refundability is not recorded. A rail token is never read as a refund promise
  by itself, and a refund flag on a rail that cannot be reversed does not make it a card payment.
- **`on_unread: "no_card"`** on a `card` `LIMIT` row with no `ask`: when no card was received
  (`Card.Received` false), the row is recorded, lowers no tier and does not pass. A received card
  whose row reads `not_read` for any other reason still acts. The existing `on_unread: "record"`
  (`card.disputes_against`, reason `no_dispute_tally`, evaluate.go:467-470) keeps its meaning.
- **A tier with an empty `max_decade`** (T0 above). Neither the Go loader nor the compiler refuses
  one today (engine/go/admission/pack.go:300-323; compiler/admission_pack.py:226-254), but no pack
  has one yet, so the build adds it to both lints' tests and to the vectors.
- **`Card.Received`.** The decision records whether a card was received, so the holder can tell "no
  card shown" from "a card shown but no card row applied" (a free deal reads no card row,
  evaluate.go:439-448). Section 8's `card_digest` and section 7's sentence read it.

## 5. The evaluation is bound to the deal

Owner: `plugin/go/internal/deal`, the layer that holds every fact the pack reads about the deal.

A pack that admits on "refundable card" and "within the limit" would admit whatever the agent
typed, as the evaluator's input is the agent's today (section 2). The facts the pack reads about
the deal are already sealed in the deal: the offer's `terms.price_minor` and `terms.currency` (a
journal record), the opening's `who` and `recourse` (a local event of the plugin's, which is sealed
in its own log but makes no journal record, plugin/go/internal/deal/deal_v1_events.go:161-190),
and the opening intent's `max_total_minor`. The agent writes those too, from the person's words
and the checkout: sealing fixes them so admission and the final review read the same values, it
does not make them true. That is why the final review shows them to the person (section 8). The
`deal/` library cannot read the opening and holds no pack (deal/admit.go:302-311), so the binding
lives in the plugin.

- **Order.** The intent with its opening is sealed before admission (purchase.md steps 4 and 5
  swap). An agreement already cites the intent, so nothing else depends on the old order.
- **`deal admit --deal ID --pack PACK [--card FILE --card-anchor FILE]`** builds `Inputs` itself, taking no verdict
  from the agent:
  - the amount from `price_minor` at `dealprofile.AssetScale(currency)` (a currency with no scale
    is a missing input), `Payment` from the opening's `recourse`, `BuyerLimit` from the intent's
    `max_total_minor` in the currency the existing resolver gives the person's bounds (the asked
    currency, else the opening's, `boundCurrency`, plugin/go/internal/deal/deal_rules.go:593-599)
    at that currency's own scale, so a EUR limit is never read as dollars and a JPY limit is never
    read at two decimals;
  - the person's own book with the shop from the plugin's own deals with the same party (the
    identity the final review already matches by: the opening's `who`, with `profile_id` when
    known);
  - the deny list from the person's journal: one list per person, not per pack. `deal pack deny
    --shop WHO` adds a shop, which anyone may do since it only refuses; removing one takes the
    person's approver answer, as the approval does. The first approval of any retail pack creates
    the list, empty, if none exists; nothing resets it afterwards (a withdrawal, a re-approval or a
    new pack version keeps every entry). When the journal holds no list, or cannot be read, `deal
    admit --pack` refuses;
  - the card from what the shop served, never a result. `--card FILE` is the shop's signed answer,
    byte for byte, whose artifact is the card. An answer never carries a witness receipt
    (interop profile v2 §6.2.2), so `deal respond` writes a second file beside it, its name plus
    `.anchor.json`, and the shop sends both: the checkpoint the card is as of and its receipt, in
    the blocks a card bundle already uses (`x-standard-history/v0`'s `as_of` and
    `x-standard-history-anchor-witness/v0`). The buyer passes it with `--card-anchor FILE`. The
    plugin reads them in this order (deal_verify_card_witness.go):
    1. *The answer.* An `evidence-interop/2` envelope over `full_history`, its signature and
       artifact digest verified. A signed refusal is no card, and is refused as an input.
    2. *The card.* `standardhistory.CheckAs`'s properties split in two. `card_form`,
       `counts_integral` and `denominator` must pass. The ones that need the policy, the deal
       entries or the stream's start, which an answer does not carry, may read `NOT_CHECKED`; any
       that reads `FAIL` fails the card. The card must name the answer's own anchor. The dispute
       tally comes from the engine's reader for the verified derivation (`/1`, `/3`, `/5`, `/7`,
       `/8`). The counts stay the shop's own statement, as the Muse pack reads them.
    3. *The shop.* The plugin itself reads `https://DOMAIN/.well-known/ucp` at the domain the
       opening names, never a key from the agent: HTTPS only, no redirect, a time and a size
       limit, and no address that is not public. The key that signed the answer must be an Ed25519
       key of the profile's `keys` that the `evidence_link` capability's `record_kids` names (AAC
       `docs/interop/ucp-extension.md` §3, §6 and §14).
    4. *The time.* Only a receipt's own registration time counts (§13.2), from the default witness
       or one the person's profile pins, over the checkpoint the card is as of; never the
       checkpoint's own time, and never a witness the shop or the agent names. Without one the card
       has no time and `card-fresh` fails.
       What this proves is only that a trusted witness registered the checkpoint the card is as of
       within the 7 days: an old checkpoint stamped recently passes, and the code sees only the
       receipts the shop sends, so the row does not show that the card includes the shop's newest
       records. The approval card says so in those words ("a witness you trust time-stamped the
       shop's records behind it at most 7 days ago").

    What is read is one of three (Sherlock2, #1715). *Verified*: the card rows decide. *Failed*
    (a signature, digest or property that does not check, or a key the shop does not publish): the
    order is not admitted, and the shop is remembered as below. *Not tied to the shop* (no website
    of its own, as on a marketplace; no profile or record key there; the site down; a file that is
    no History answer): the order is not admitted and says "this card could not be tied to the
    shop", never "showed no card", and nothing is held against the shop. An order a card was shown for is
    not decided again without one. There is no way to pass
    "failed" as "not shown". With no `--card`, `Card.Received` is false;
  - **a failed card is remembered per shop.** The `admission` event of every evaluation keeps
    whether a card was received and each card row's result, in the person's journal. Once the
    journal shows a card from a shop that failed any card row, a later `deal admit --pack` with that
    shop, on this deal or any later one, refuses without `--card` until a card from it passes every
    card row. A verified card whose only fault is that no trusted receipt gives it a time is not
    remembered: shops on capsulectl v0.1.19 or earlier send no second file, so it refuses its own
    order only (Sherlock2, #1715). One that also shows a dispute decided against the shop is, and so
    is one whose known age is over 7 days. A new offer does not reset it (the checkout hold itself sends the agent to a new
    offer). The shop is matched the way the final review matches the payee: the plugin's
    counterparty resolver, by a per-party identifier or a non-marketplace domain (section 8). A
    deal whose shop cannot be matched to any earlier one carries nothing over (Sherlock2, round 2,
    [round 2](https://github.com/action-state-group/evidencebook/pull/2010#issuecomment-7775818533)).
  It runs `admission.Evaluate` in process (plugin/go/go.mod:8 already requires `capsule-engine/go`).
  It refuses an offer whose `price_minor` is absent or 0 first.
- **What it cannot see.** The plugin cannot tell that the shop showed a card the agent did not
  pass: no discovery of a retail shop's card exists in the plugin today (none found in
  plugin/go/internal/deal or plugin/go/internal/book). The skill tells the agent to pass any
  card the shop shows, and the person sees the point 6 sentence, "This shop showed no History
  card", in the final review and the record, where they can see the same checkout.
- **The same gate as today.** It seals an admit only when the decision admits the deal
  (`AdmitsDeal`, the gate `ParseAdmission` applies, deal/admit.go:42-66). A NO or a LIMIT whose
  tier does not hold the deal is recorded in the local event below and sealed as no admit, so no
  agreement can cite it.
- **What it keeps.** Beside the admit, a local `admission` event in the deal's log, sealed with it:
  the admit's digest, the pack's id and digest, the approval it relied on (section 6), the intent
  it read, the deal facts it used, whether a card was received and every row's result. The admit
  record carries only the row ids (engine/go/admission/admit.go:58-70); the event is what the
  sentence (section 7) and the checkout check (section 8) read, and it survives a reopened store.
- **Which packs this covers.** The plugin embeds the digests of the packs that read `deal` rows
  (from `packs/catalog.json`). Whether the person has approved one or not:
  - `deal admit --input` (an engine output) refuses an output under one of them;
  - `deal agree` refuses an admit under one of them unless this deal's `admission` event names
    that admit, the approval it relied on is still standing, and the agreement cites the intent the
    evaluation read (an `--intent` naming another is refused).
- **What this does not cover.** A program that seals an agreement through the `deal/` library
  without the plugin can cite any admit, as it can for every pack today.

## 6. The person's approval (a one-way door)

**Who signs.** The person, with their own key, so the agent cannot make it (point 4). x-deal-v1
already requires the person's own signature where the agent could otherwise approve for itself
(dealprofile/x-deal-v1/PROFILE.md:548-575), but that signature cannot travel yet: where it goes is
still being defined in agent-action-capsule#627, and the plugin today only lists the digests to
sign (plugin/go/internal/deal/deal_v1_perform.go:283-296). The mechanism that works today is
capsule-cli's: a person's signed answer, from a key the profile's pin lists as an approver,
checked by `cli.Checker` and usable once (`capsulectl record answer`; capsulectl/skills/deal/
SKILL.md:444; plugin/go/internal/deal/check_plugin.go:33-40). The approval uses it.

- **What it is.** A `pack_approval` local event in the person's journal log: `pack_id`,
  `pack_digest` (the compiled definition's digest), the plain-words card the person was shown,
  generated by the plugin from the compiled pack and never written by the agent, and the person's
  signed answer over the digest of the request that carries all three.
- **The steps,** reusing the held payment's handoff (plugin/go/internal/deal/check_plugin.go:
  576-610):
  1. `deal pack approve --pack PACK` takes the action digest of the request (it commits to the
     pack's id and digest and the card's text), seals an `ask_human` check answer for it on the
     profile's check log through `cli.Checker`, and prints the card, `check_answer` and `next`, as
     `deal settle` does for a held send.
  2. The person, on their own profile, runs `capsulectl record answer --check FILE --allow --reason
     TEXT --out APPROVAL` with that `check_answer` saved as `FILE`. The agent's profile cannot sign
     it: the approver key is the person's.
  3. `deal pack approve --pack PACK --approval APPROVAL` runs `Checker.Approve` against the same
     action digest, which checks the signer is an approver the pin lists, the answer is to this
     check answer, and it was not spent before; then it requires the decision to be `allow`, as
     `deal settle` does (check_plugin.go:607-610), and seals the approval. A signed `refuse` seals a
     refusal and no approval. A wrong signer, an altered card (another action digest) or a spent
     answer is refused. Approving a digest that already has a standing approval prints it and
     seals nothing.
- **Without an approver.** Where no approver key of the person is pinned, `deal pack approve --pack
  PACK` seals no request: it prints the card and the command that records the person's yes in chat
  (`--chat-yes`), as the agent's record and not as the person's signature (actionstate#4601). Two
  pins stop it before anything is asked: one that can never pass a payment, and one in the older
  form whose profile file lists an approver key all the same.
- **Where it is kept.** The person's journal, not a deal's log: one approval covers every later
  deal under that pack, and each deal's `admission` event names it.
- **How an edit voids it.** It binds `pack_digest`. Any change to the pack, by anyone, changes the
  digest, and `deal admit --pack` finds no approval for it and refuses. The plugin refuses a pack
  whose `pack_id` is `asg/admission_retail/*` at a digest it does not embed, so an edited copy under
  the same id is never put to the person for approval.
- **Withdrawing it.** `deal pack withdraw --pack PACK` seals a withdrawal naming the approval. It
  needs no signature: it only takes authority away. From then on, `deal admit --pack` and `deal
  agree` refuse under that approval; deals already agreed keep their record as it was.

## 7. The record and the point 6 sentence

- The deal's record holds the admit (outcome, tier, row ids, `pack_digest`, as today) and the
  `admission` event beside it, which names the approval. So the decision, the pack and the
  person's approval of it are all in the deal's own record. No x-deal-v1 admit member is added for
  this.
- The sentence, verbatim: **"Admitted under your retail rules. This shop showed no History card,
  so its record was not checked."** It is a wording asset of capsulectl-deal
  (`plugin/go/internal/deal/assets/wording/capsulectl-deal-en.json`), shown by `deal admit`'s
  output and by `deal report` on the deal when the `admission` event shows a pack the plugin embeds
  as a retail pack, an approval, a decision that admits the deal, and no card received. It is
  derived from the event, never stored as text, so it cannot disagree with it, and a later
  withdrawal does not change what an earlier deal shows. When a card was received and verified,
  it is not shown: its second clause would be false.

## 8. No card in the admit, and a checkout that changes

**No card in the admit.** The x-deal-v1 admit gains one allowed value: `card_digest` may be `null`
when no card was received (`Card.Received` false). A digest stays allowed exactly as today, so the
existing vectors (vectors/engine/admission/v0/admit.json) and callers change nothing; the engine
refuses `null` when a card was received. x-deal-v1 records are closed, so a reader from before
refuses an admit with `null`: it fails closed. This changes dealprofile/x-deal-v1 (PROFILE.md, the
schema, `xdealv1`'s check), deal/ (`ParseAdmission` and the admit it seals) and the engine's
admit (admit.go, main.go). As a change to this repository's spec text it takes Steven's exact-head
approval.

**What the final review shows.** The final review's flow is unchanged (point 5): `deal check`
still reads the exact total, payee and rail and shows every difference from the agreement. Under
the retail pack the pay check also tells the person the payment type, whether it is refundable,
the limit the admission used and, when no card was received, the point 6 sentence (Sherlock2, same
message), since the agent wrote those (section 5). A check that passes today has an empty card and
silent narration, and its `approval_text` reaches the person only when the button is theirs to
press (plugin/go/internal/deal/deal.go:2575-2588; purchase.md:145-151). Under the retail pack a
passing check's `say` carries these lines and is not silent, and the skill has the agent show
them before it presses the button, whoever presses it. This adds no approval: the check still
passes without one.

**A checkout that changes.** Before the pay check's
verdict is sealed (the plugin computes it before `SealJournal`, plugin/go/internal/deal/deal.go:
2571-2600), the plugin evaluates the same pack again with the check's facts in place of the
offer's and the opening's: the total with tax and shipping, its currency and the rail and
refundability the checkout itself shows (never the opening's), with the `admission` event's limit
and own-records inputs and the person's deny list as it is at the check, not as admission read it:
a shop denied after the agreement, or a deny list that cannot be read, holds. The card and the time
are the admission's own: a card fresh when the rules admitted the order does not go stale while the
person checks out. `deal settle --sent`
runs the same evaluation, with the deny list as it is at the send, so a denial between the check
and the send stops the payment too (Sherlock2, PR 2622). When the payee
is not the shop the admission read, or that evaluation does not admit the deal, the check holds
the payment with the reason `admission_not_covering`. The payee is compared as the shop's identity,
not the name of a payment processor the checkout shows, through the plugin's existing
counterparty resolver (plugin/go/internal/deal/deal_counterparty.go:57-60): it is the same shop
only when a per-party identifier (`profile_id`, email, phone or relay address) matches, or the
domain matches and is not a marketplace domain the resolver excludes. Two sellers on one
marketplace share a domain and are never the same by it, and conflicting `profile_id`s hold. All
identifiers are optional (plugin/go/internal/deal/deal_rules.go:53-61), so when no identifier can
be matched the shop cannot be shown to be the same and the check holds. So a $40 card order that becomes $41 with shipping, within a $50 limit, stays
covered; the same order switched to Lightning, or above the buyer's limit, or charged in another
currency, does not. The person cannot approve past the hold at the final review; the agent starts
a new offer (Sherlock2, confirmed). The hold tells the person what changed and gives the advice
that fits its cause (Sherlock2, PR 2622): a total above the limit, raise the limit and start a new
offer; the $10 rule (10,000 sat for BTC), pay by a refundable card on a new offer; a payee that
cannot be confirmed, check with the shop first; a denied shop, do not buy from it. Only the first
suggests raising the limit.

**A wallet.** A wallet payment is the `card` rail when the checkout shows that a refundable card is
paying through it; otherwise it is the wallet's own rail and held under $10 (Sherlock2,
confirmed). The skill says which to record in the opening and the pay check.

## 9. Doors and questions

Doors:

- **The approval record** (section 6): who signs it (the person's approver key), where it is kept
  (their journal), how an edit voids it (bound to the pack's digest). It carries out point 4;
  Sherlock2 confirmed the what (below).
- **`card_digest: null`** (section 8): a change to this repository's deal record profile; Steven's
  exact-head approval on the build PR.
- **New public names** in the admission pack profile: the `deal` source, `deal.within_buyer_limit`,
  `deal.refundable_card`, `Inputs.Payment`, `Inputs.BuyerLimit`, `Card.Received`,
  `on_unread: "no_card"`. Additive and failing closed; engineering's door,
  and Sherlock2 confirmed they carry no product meaning beyond the ruling.
- **The `admission_not_covering` hold** (section 8): what the person sees when a checkout changes;
  Sherlock2 confirmed the what (below).

Sherlock2's answers
([round 1](https://github.com/action-state-group/evidencebook/pull/2010#issuecomment-7775476283)),
each applied above:

1. **Approval by the person's own approver key:** confirmed. The build adds approver-key setup
   steps a buyer can follow to `capsulectl/skills/deal/references/setup.md`, which has none today.
2. **The conflicting-deal check:** kept (section 3).
3. **A card that is shown:** stale cards and lost disputes limit, as in the Muse pack (section 3).
4. **BTC under 10,000 sat:** confirmed, with its dollar meaning stated (section 3).
5. **The checkout hold:** confirmed with no override; it says what changed and what to do, and a
   processor's name is not another payee (section 8).
6. **Only a card is refundable:** confirmed; a wallet paying with a refundable card is a card
   (section 8).

Her three further points: another currency is admitted for a refundable card within a limit in
the same currency (section 3); the deny list and the card are read by the plugin, never taken as
results from the agent (section 5); the opening and the limit are the agent's words, sealed, not
true values, and the final review shows them (sections 5 and 8). She confirmed that the new public
names carry no product meaning beyond the ruling.

## 10. Tests

Pack fixtures (`packs/admission-retail/fixtures/cases.json`) and the Go and Rust vectors for the
decisions; `plugin/go/internal/deal` tests for the binding, the approval and the record, through
real offer, opening and intent records:

| Case | Expected |
|---|---|
| Card, refundable, $40, limit $50, no card received | GO; sentence shown (point 8) |
| The same order by Lightning, not refundable | LIMIT at T1, not admitted (point 8) |
| Card, refundable, $40, limit $30 | LIMIT at T0, `buyer-limit` (point 8) |
| No limit stated | LIMIT at T0, not admitted *(Sherlock2's reading)* |
| $40, rail or refundability not recorded | LIMIT at T1, not admitted *(Sherlock2's reading)* |
| $40, Lightning recorded as refundable | LIMIT at T1, not admitted |
| $40, card recorded as not refundable | LIMIT at T1, not admitted |
| USD, irreversible, $9.99 / $10.00 | GO / not admitted |
| BTC price, 9,999 / 10,000 sat, any rail | GO / not admitted |
| Price in a currency outside `accept` | not admitted |
| Card, refundable, $50,000, limit $60,000 | GO (no pack cap) |
| Deny-listed shop | NO, `deny-list` |
| Adverse ruling 100 days ago / 200 days ago | NO / GO |
| Own book not read | LIMIT at T0, not admitted |
| Card received and fails verification, $6 and $40 | LIMIT at T0, not admitted (point 7) |
| Card refused or not answered | GO; sentence shown |
| Card received and verifies | GO; sentence not shown |
| A deal with the shop CONFLICTING in the person's records, $6 | LIMIT at T0, not admitted |
| Card received, verifies, latest checkpoint 8 days old | LIMIT at T0, not admitted |
| Card received, verifies, one dispute decided against the shop | LIMIT at T0, not admitted |
| Card received, verifies, no dispute tally | LIMIT at T0, not admitted |
| EUR card, refundable, €40, limit €50 | GO |
| EUR, Lightning, €5 | not admitted |
| Limit in EUR, order in USD | not admitted |
| `deal admit --pack` with no deny list in the journal, or an unreadable journal | refused |
| A denied shop after a withdrawal, a re-approval and a new pack version | still denied (NO) |
| Limit in EUR on a USD offer; limit in JPY on a USD offer | not admitted; never read as dollars |
| A card answer with `card_form`, `counts_integral` or `denominator` not passing, a malformed card with no error, a card for another shop | `card-verified` fails |
| A failed `--card`, then `deal admit --pack` again without `--card` on the same deal | refused |
| A failed card on deal 1, then deal 2 with the same shop and no card | refused (not admitted) |
| A real shop's answer and its second file, the key on the shop's website, end to end | GO; `card_digest` is the card's; the sentence not shown |
| The same without the receipt, with another checkpoint, or from a witness the buyer does not pin | LIMIT at T0, not admitted; the shop's later order without a card is |
| An answer signed by a key the shop's website does not publish | failed: not admitted, remembered |
| No profile, no `record_kids`, a redirect, a page that is not JSON, a marketplace seller | not tied: not admitted, not remembered |
| The same order again with the card left out | refused; the shop's later orders need no card |
| A shop's address inside a private network | not read |
| A card fresh at admission, the pay check eight days later | covered |
| The same, then deal 3 with a card from that shop that passes | GO; later deals need no card again |
| A failed card from one marketplace seller, then another seller on the same marketplace domain with no card | not carried over |
| A passing pay check under the retail pack, agent presses the button | `say` shows payment type, refundable, limit and the sentence |
| Opening and checkout with no identifier that matches (no `profile_id`, email, phone, relay address or non-marketplace domain in common) | held |
| Two sellers on one marketplace domain, or conflicting `profile_id`s | held |
| A genuine served `/3` and `/5` History answer, end to end | verified; counts read by the matching reader |
| A served answer with `window_from_policy`, `counts_recompute` and `as_of` `NOT_CHECKED` and the rest passing | verified; freshness from the verified anchor checkpoint |
| A card document that fails the checks, passed with `--card` | `card-verified` fails, not admitted; no flag passes it as not shown |
| Removing a shop from the deny list without the person's answer | refused |
| Checkout payee shown as a payment processor for the same shop | covered |
| Pay check card under the retail pack | shows payment type, refundable, limit used |
| Free deal with a card received (engine vectors) | `Card.Received` true; `card_digest` must be a digest |
| `deal admit --pack` with `price_minor` 0 or absent | refused before evaluation |
| No approval, approval of another digest, or withdrawn | `deal admit --pack` refuses (point 4) |
| Pack edited after approval | refused (point 4) |
| Approval answer from a non-approver key, over an altered card, or spent | refused |
| A valid signed `refuse` | no approval sealed; `deal admit --pack` refuses |
| Profile with no approver in its pin | `deal pack approve` shows the card and the command that records a yes in chat |
| Engine output under the retail pack to `deal admit --input`, before and after approval | refused |
| `deal agree` citing a retail admit without this deal's `admission` event, with and without `--admit` | refused |
| `deal agree --intent` naming another intent than the evaluated one | refused |
| A non-admitting LIMIT under the retail pack | no admit sealed; `deal agree` refuses |
| Checkout $41 within the limit, card | covered |
| Opening `recourse.rail` other than `card` (a reverse-DNS rail) with `refundable: true`, at $40 | LIMIT at T1, and the same rail at checkout holds |
| Checkout switched to Lightning at $10 or more, over the limit, other currency, or other payee | `admission_not_covering` hold, with the advice for its cause |
| Shop denied after the agreement, before the check or between the check and the send | held at the check; the send refused |
| `deal report` after the store is reopened, and after a withdrawal | the same sentence as at admission |
| `card_digest: null` with a card received | engine and `deal admit` refuse |

## 11. The build: files and owners

| Layer | Files | Owner |
|---|---|---|
| Profile text | docs/skills/admission-pack-profile-v0.md (§1 rows and lint, §2, §3, §4, §5, §6) | engine |
| Evaluators | engine/go/admission (evaluate.go, json.go, pack.go, admit.go and tests), engine/go/cmd/capsule-engine/main.go, engine/rust/capsule-engine (the same), vectors/engine/admission/ | engine |
| Compiler | compiler/admission_pack.py (the `deal` source and predicates, `on_unread: "no_card"`, an empty `max_decade`) and its tests | compiler |
| Pack | packs/admission-retail/{pack-source.yaml, compiled/, fixtures/cases.json}, packs/catalog.json | packs |
| Record profile | dealprofile/x-deal-v1 (PROFILE.md, schema: `card_digest` null), dealprofile/xdealv1 | dealprofile |
| Library | deal/ (`ParseAdmission` and `Store.Admit` taking a null `card_digest`) | deal |
| Plugin | plugin/go/internal/deal: `deal admit --pack` (with the card check and the deny list), `deal pack deny`, the `admission` event, the `deal admit --input` and `deal agree` refusals, `deal pack approve` and `withdraw`, the pay check's coverage, the wording asset, `deal report`; plugin/go/go.mod's evidencebook pin | capsulectl |
| Skill | capsulectl/skills/deal: the approve-once step, approver-key setup in references/setup.md, purchase.md steps 4 and 5 swapped, passing any card the shop shows, the wallet rule, #2005's stop text kept for people with no approved pack, before the offer | capsulectl |
| Changelog | changelog.d fragments | each PR |

Order: the profile, evaluators and compiler; then the record profile (its spec-gate approval), the
library and the pack; then the plugin and skill.
