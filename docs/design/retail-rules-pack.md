# Retail rules pack

Status: design for [evidencebook#1715](https://github.com/action-state-group/evidencebook/issues/1715),
step 1 of 2. It settles what the build makes and where; the build is step 2. Every file reference
is to `main` at 0b3970f72.

## 1. The ruling

Steven ruled on 2026-12-16 at 14:45 UTC ("yes recommendation on 7",
buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=12b72af293f5e1584893cf6629e0c71a212acb58d9adf69c21295d9780819bb8&thread=4e4cc04c7a2dcd464e4ecab2fd8170f781728b83c30c1fcb4df6a16ab80a0dad).
The recommendation he accepted is Sherlock2's
(buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=f41f62e994bdeefca1ae3846d49a9579d224c049f82a2c236d4365ed5eb1443f&thread=4e4cc04c7a2dcd464e4ecab2fd8170f781728b83c30c1fcb4df6a16ab80a0dad),
and the acceptance points are Sherlock2's comment on the issue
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
  card document the decision read" (dealprofile/x-deal-v1/PROFILE.md:316-323), and the engine
  refuses an `--admit` file without one (engine/go/cmd/capsule-engine/main.go:335-337;
  engine/go/admission/admit.go:49-51). An admission that read no card cannot be sealed today.
- **A person's approval.** `deal note --kind approval` seals a person's answer to a check's card
  with their own words; with no words it is sealed `agent_card`, never `user`
  (capsulectl/internal/deal/deal.go:1534-1552). Where the agent could otherwise approve its own
  act, x-deal-v1 requires the person's signature from their own key over the record's digest,
  carried beside the record (dealprofile/x-deal-v1/PROFILE.md:530-557). The final review's own
  approval already needs it: the record's Capsule is signed by the agent's key, "which never
  stands for the person's" (PROFILE.md:533-535).
- **Money.** `dealprofile.MinorUnits` gives a currency's ISO 4217 minor units
  (dealprofile/standard_history.go:360-371). The evaluator's band never converts between units:
  a sat band and a USD band are never compared (profile §3).
- **Not found elsewhere.** No admission predicate over payment refundability or a buyer's limit,
  and no record of a person approving a rules pack, was found in the organization's repositories
  or Mesh-LLM/capsules-plugin. The guard's refundability class (engine/go/guard/engine.go:715) is
  the final review's check, not an admission predicate.

## 3. The pack: `packs/admission-retail`

`asg/admission_retail/1.0.0`, in admission pack profile v0, laid out as the Muse buyer pack is
(`pack-source.yaml`, `compiled/`, `fixtures/cases.json`) with a `packs/catalog.json` entry. It names
no shop (point 3) and keeps no allow list.

```yaml
outcomes: ["GO", "LIMIT", "NO"]
missing: "NO"
accept:
  msat: {band: sat, scale: -3}
  sat: {band: sat, scale: 0}
  USD: {band: USD, scale: 0}
  USDC: {band: USD, scale: 0}
  USDT: {band: USD, scale: 0}
tiers:
  - id: T0   # a free deal only: a LIMIT here admits no priced order
    max_decade: {}
  - id: T1   # under $10: the most an irreversible payment may be
    max_decade: {sat: 3, USD: 0}
  - id: T2   # a refundable payment: no cap of the pack's own
    max_decade: {USD: 60}
rows:
  - {id: deny-list, check: operator.not_deny_listed, from: T0, on_fail: "NO"}
  - {id: adverse-adjudication, check: own.no_adverse_adjudication, params: {window_days: 180}, from: T0, on_fail: "NO"}
  - {id: buyer-limit, check: deal.within_buyer_limit, from: T0, on_fail: "NO"}
  - {id: card-verified, check: card.verified, from: T1, on_fail: "LIMIT", on_unread: record}
  - {id: payment-refundable, check: deal.payment_refundable, from: T2, on_fail: "LIMIT"}
```

How each point lands:

- **Point 3.** `deny-list` and `adverse-adjudication` decide NO, as in the Muse pack. The person's
  own book must be read: a book that was not read is a missing input and decides NO (below).
- **Point 1.** `buyer-limit` decides NO when the amount is above the buyer's limit. The buyer
  stating no limit is a missing input, and with `missing: "NO"` that decides NO *(Sherlock2's
  reading)*. The Muse pack's `missing: "LIMIT"` would instead admit a tiny order as a LIMIT at its
  lowest tier.
- **Point 2.** `payment-refundable` is read only from T2, so an order under $10 never reads it. At
  $10 or more, a payment that is not refundable fails it and lowers the tier to T1, which does not
  hold the deal: LIMIT, not admitted. A payment whose refundability is not recorded reads
  `not_read`, which lowers the tier the same way *(Sherlock2's reading)*.
- **"No fixed cap".** T2's USD ceiling is decade 60, the highest the profile allows
  (engine/go/admission/pack.go:535-539). The deal's amount comes from the offer's `price_minor`, an
  int64 (dealprofile/types.go:69), so no order it can state reaches decade 17: no order meets the
  above-top-tier LIMIT of evaluate.go:531-535, and the buyer's limit is the only cap.
- **T0.** It names no band unit, so it holds only a free deal (profile §3: a zero amount sits in
  the lowest tier). It exists so that a row lowering the tier below T1 lands somewhere that admits
  nothing: the evaluator turns a LIMIT below the lowest tier into a LIMIT at the lowest tier
  (evaluate.go:510-512), which without T0 would be T1 and would admit an order under $10.
- **Point 7.** `card-verified` is read for every priced order. A card that was served and fails
  verification fails the row and lowers the tier to T0: LIMIT, not admitted. A card that was not
  served reads `not_read` (absent, refused or unanswered, profile §2), which this row records and
  does not act on (`on_unread: record`, extended in section 4). A served card that verifies passes.
- **First order, no settled deals.** No row counts settled deals: Steven's yes drops the 3-deal
  condition for people who approve this pack, and a first order has none.

**The $10 line, exactly.** The band's decade is computed from the decimal digits, never a float
(profile §3), so for a USD, USDC or USDT amount T1 holds 9.99 and not 10.00: the line is exact. An
order priced in a currency the pack does not accept is a missing input and decides NO. An order
priced in USD and paid by Lightning is a USD deal (the band is the price's currency); only its
refundability comes from the rail. An order priced in sat or msat has no exact dollar value: the
pack holds it to under 10,000 sat, the same approximation the Muse pack uses for Steven's $10
(pack-source.yaml:20-21, 55; Sherlock2 on evidencebook-skills#168), and a sat order has no T2, so
10,000 sat or more is never admitted whatever the rail. Section 9 asks Sherlock2 to confirm that
approximation here.

## 4. Evaluator inputs and predicates

Owner: `engine/` (Go `engine/go/admission`, Rust `engine/rust/capsule-engine`, both evaluators
moved together as today), with `compiler/admission_pack.py`, the profile text in
docs/skills/admission-pack-profile-v0.md and the vectors under `vectors/engine/admission/`. All
additive within `admission-pack/v0`: an evaluator or compiler from before them refuses a pack that
uses them, as an unknown predicate or field, so it fails closed (profile §6).

- **`Inputs.Payment`**, `{refundable}`, nil when not recorded; `refundable` absent when the opening
  gives a rail but not whether it can be reversed.
- **`Inputs.BuyerLimit`**, `{amount, currency}`, the buyer's limit as a plain decimal in its
  currency (the same form as the deal's `amount`), nil when the buyer stated none.
- **`deal.within_buyer_limit`** (source `deal`): pass when the deal's amount is at most the limit
  in the same currency; fail when it is above it or the currencies differ (no conversion, as the
  band never converts); `not_read` when `BuyerLimit` is nil, which is a missing input (§4 step 3).
- **`deal.payment_refundable`** (source `deal`): pass when `refundable` is true, fail when false,
  `not_read` when not recorded. It reads no rail name: the opening states refundability, and the
  rail token is never read as a refund promise.
- **`on_unread: record` on `card.verified`.** Today it applies only to `card.disputes_against`
  with reason `no_dispute_tally`. It is extended to `card.verified` reading `not_read`: recorded,
  lowering no tier, never passing. The lint refuses it on any other predicate.
- **A tier with an empty `max_decade`** (T0 above). Neither the Go loader nor the compiler refuses
  one today (engine/go/admission/pack.go:305-323; compiler/admission_pack.py:229-254), but none is
  in a pack yet, so the build adds it to both lints' tests and to the vectors.
- **The decision's rows** keep their ids and results as today, so the record shows
  `card-verified` as `not_read` exactly when no card was served. That is what section 7's sentence
  reads.

## 5. The evaluation is bound to the deal

Owner: `deal/` (the library that seals x-deal-v1 records and checks agreements), called by
`capsulectl/internal/deal`.

A pack that admits on "refundable" and "within the limit" would admit whatever the agent typed, as
the input is the agent's today (section 2). The true values are already sealed in the deal: the
offer's `terms.price_minor` and `terms.currency`, the opening's `recourse.refundable`, and the
opening intent's `max_total_minor`. So the retail pack is never evaluated on the agent's input:

- **Order.** The intent with its opening is sealed before admission (purchase.md steps 4 and 5
  swap). An agreement already cites both, so nothing else depends on the old order.
- **`Store.Evaluate(ctx, dealID, pack, counterparty)`** builds the deal's members of the input from
  those records (the amounts converted to decimals with `dealprofile.MinorUnits`; a currency with
  no minor units is a missing input), fills the person's own book with the shop from the store's
  own records (settled and conflicting deals, rulings), takes only the card and the operator's
  lists from the caller, runs `admission.Evaluate` in process (the root module already requires
  `capsule-engine/go`, go.mod:7; the `deal` package may import it, as only the root package is
  barred, .github/workflows/ci.yml:148-152), and seals the admit. `deal admit --pack PACK
  --counterparty FILE` is its command.
- **One rule in `Store.Agree`:** an admit whose `pack_digest` the person has approved under
  section 6 is citable only when `Store.Evaluate` sealed it for this deal. That covers every
  agreement path: `deal agree` with or without `--admit`, and an admit sealed by `deal admit
  --input` or any other way.
- **The counterparty's members stay the caller's,** as for every pack today: a card is verified by
  the caller before it reaches the evaluator (evaluate.go:9-12). The shop's identity in the own book
  is the one the final review already uses (the opening's `who`, with `profile_id` when known).

## 6. The person's approval (a one-way door)

- **What it is.** One record in the person's journal: `pack_approval`, with `pack_id`,
  `pack_digest` (the compiled definition's digest) and the plain-words card the person was shown.
  The card is generated by the plugin from the compiled pack, never written by the agent.
- **Who signs.** The person, from their own key, over the record's digest, carried beside the
  record as x-deal-v1 already carries the person's signature where the agent could otherwise
  approve for itself (PROFILE.md:530-557), the same signature the final review's approval needs.
  The profile's key seals the record; the person's
  signature is what makes it an approval. The agent cannot make it, which is point 4.
- **Where it is kept.** The person's journal, not a deal's log: one approval covers every later
  deal under that pack, and each deal's record cites it (section 7).
- **How an edit voids it.** It binds `pack_digest`. Any change to the pack, by anyone, changes the
  digest, and `Store.Evaluate` finds no approval for the new one and refuses. The plugin also
  refuses a pack whose `pack_id` is `asg/admission_retail/*` at a digest its embedded catalog does
  not list, so an edited copy under the same id is never put to the person for approval.
- **Withdrawing it** is a second record, signed the same way, naming the first.
- **Point 4 at the gate.** `Store.Evaluate` refuses when the journal holds no standing, signed
  approval of that digest, and the skill then gives #2005's stop-and-tell text.
- **Command.** `deal pack approve --pack PACK` writes the card and the unsigned record for the
  person's signature; `deal pack approve --pack PACK --signed FILE` seals it once signed.

## 7. The record and the point 6 sentence

- The deal's log holds the admit (outcome, tier, rows, `pack_digest`, as today) and, beside it, a
  note `Store.Evaluate` seals citing the approval record's digest, so the decision, the pack and
  the person's approval of it are all in the deal's own record. No x-deal-v1 admit member is added
  for this.
- The sentence, verbatim: **"Admitted under your retail rules. This shop showed no History card,
  so its record was not checked."** It is a wording asset of capsulectl-deal
  (`capsulectl/internal/deal/assets/wording/capsulectl-deal-en.json`), shown by `deal admit`'s
  output and by `deal report` on the deal, when the admit's pack is an approved retail pack, the
  decision admits the deal and `card-verified` read `not_read`. It is derived from the record,
  never stored as text, so it cannot disagree with it. When a card was served and verified, it is
  not shown: its second clause would be false.

## 8. A card that is not needed in the admit, and a checkout that changes

**No card read.** The admit gains one allowed value: `card_digest` is `null` exactly when the
decision read no card (every card row `not_read`); the engine's `--admit` file may then give
`"card_digest": null`, and the engine refuses `null` when a card row read anything, and a digest
when none did. x-deal-v1 records are closed, so a reader from before refuses an admit with `null`:
it fails closed. This changes dealprofile/x-deal-v1 (PROFILE.md, the schema, `xdealv1`'s check)
and the engine's admit (admit.go, main.go), and as a change to this repository's spec text it
takes Steven's exact-head approval.

**Checkout changes after admission.** The final review is unchanged (point 5): `deal check` still
reads the exact total, payee and rail and shows every difference from the agreement. What changes
is what the retail admission covers. Before the pay check's verdict, `Store` compares the payment
with the evaluation: when the total is above the amount evaluated, or the recourse's refundability
differs from the opening's, the retail admission no longer covers the payment, and the check holds
it with the reason `admission_not_covering`. The person's approval at the final review does not
lift that hold: a payment the pack would not admit (a card checkout that turns into a Lightning
payment of $10 or more, or a total over the buyer's limit) needs a new offer and a new evaluation.
A lower total, or a change from irreversible to refundable, stays covered.

## 9. Doors and questions

Doors:

- **The approval record** (section 6): who signs it, where it is kept, how an edit voids it.
  Carries out point 4; Sherlock2 confirms the what before the build.
- **`card_digest: null`** (section 8): a change to this repository's deal record profile; Steven's
  exact-head approval on the build PR.
- **New public names** in the admission pack profile (`deal.within_buyer_limit`,
  `deal.payment_refundable`, `Inputs.Payment`, `Inputs.BuyerLimit`, `on_unread` on
  `card.verified`): additive and failing closed; engineering's door with Sherlock2's confirmation
  that they carry no product meaning beyond the ruling.
- **The `admission_not_covering` hold** (section 8): it decides what the person sees when a
  checkout changes; Sherlock2 confirms the what.

Questions for Sherlock2, each with this note's choice:

1. Approval: the person's own signature over the approval record (section 6), the same signature
   the final review's approval already needs. This note chooses it; is anything less (the person's
   words at a card the agent shows, sealed by the agent's key) enough for point 4?
2. Steven's 11-17 ruling also required no conflicting deal with the shop; this ruling lists only
   the deny list and an adverse ruling. This note drops the conflicting-deal row.
3. A shop that serves a card that verifies but is stale, or shows disputes decided against it:
   this note reads only that it verifies (point 7 names only a failed card). Should either limit,
   as the Muse pack's rows do?
4. An order priced in sat: held under 10,000 sat as the Muse pack does, not an exact $10.
5. A checkout that changes after admission (section 8): held, and a new offer needed, even if the
   person approves the change at the final review.

## 10. Tests

Pack fixtures (`packs/admission-retail/fixtures/cases.json`) and the Go and Rust vectors for the
decisions; `deal/` and `capsulectl/internal/deal` tests for the binding, the approval and the
record:

| Case | Expected |
|---|---|
| Card, refundable, $40, limit $50, no card served | GO; sentence shown (point 8) |
| The same order by Lightning, not refundable | LIMIT at T1, not admitted (point 8) |
| Card, refundable, $40, limit $30 | NO, `buyer-limit` (point 8) |
| No limit stated | NO, `buyer-limit` *(Sherlock2's reading)* |
| $40, refundability not recorded | LIMIT at T1, not admitted *(Sherlock2's reading)* |
| Irreversible, $9.99 / $10.00 (USD) | GO / not admitted |
| Lightning, 9,999 / 10,000 sat | GO / not admitted |
| Refundable, $50,000, limit $60,000 | GO (no pack cap) |
| Deny-listed shop | NO, `deny-list` |
| Adverse ruling 100 days ago / 200 days ago | NO / GO |
| Own book not read | NO, missing |
| Card served and fails verification, $6 and $40 | LIMIT at T0, not admitted (point 7) |
| Card refused or not answered | GO; sentence shown |
| Card served and verifies | GO; sentence not shown |
| No signed approval, or approval of another digest | `deal admit --pack` refuses (point 4) |
| Pack edited after approval | refused (point 4) |
| Agreement citing a retail admit not sealed by `Store.Evaluate`, with and without `--admit` | refused |
| Checkout total rises above the evaluated amount, or card becomes Lightning at $10 or more | `admission_not_covering` hold |
| Checkout total falls | covered |
| `card_digest: null` with a card row read, or a digest with none read | engine refuses |

## 11. The build: files and owners

| Layer | Files | Owner |
|---|---|---|
| Profile text | docs/skills/admission-pack-profile-v0.md (§2, §3, §4, §5, §6) | engine |
| Evaluators | engine/go/admission (evaluate.go, json.go, pack.go, admit.go and tests), engine/go/cmd/capsule-engine/main.go, engine/rust/capsule-engine (the same), vectors/engine/admission/ | engine |
| Compiler | compiler/admission_pack.py (predicates, `on_unread`, an empty `max_decade`) and its tests | compiler |
| Pack | packs/admission-retail/{pack-source.yaml, compiled/, fixtures/cases.json}, packs/catalog.json | packs |
| Record profile | dealprofile/x-deal-v1 (PROFILE.md, schema: `card_digest` null, the approval record), dealprofile/xdealv1 | dealprofile |
| Library | deal/ (`Store.Evaluate`, the `Store.Agree` rule, the approval record, the pay check's coverage) | deal |
| Plugin | capsulectl/internal/deal (`deal admit --pack`, `deal pack approve`, the wording asset, `deal report`); capsulectl/go.mod's evidencebook pin | capsulectl |
| Skill | capsulectl/skills/deal (the approve-once step; purchase.md steps 4 and 5 swapped; #2005's stop text kept for people with no approved pack, before the offer) | capsulectl |
| Changelog | changelog.d fragments | each PR |

Order: the profile, evaluators and compiler; then the record profile (its spec-gate approval) and
the pack; then the library, plugin and skill.
