# Admission pack profile v0

An admission pack is the relying party's own policy over what it has received
about a counterparty, run before the act. Its output is a decision: GO, ASK,
LIMIT or NO, with the tier and the rows that decided it. It is a Terms Pack in
the one pack format, `pack-source.yaml` with `scope.kind: admission`. Like any
pack, it is written by a person or their AI and pinned by digest.

The pack states thresholds only. The evaluator does the math: the value band,
the tier, the card's freshness, distinct-controller counts and denominators.
The evaluator is capsule-engine#265, one implementation in Go (`go/admission`)
and Rust (`rust/capsule-engine`), so every caller decides the same way. This
repository validates a pack (`compiler/admission_pack.py`, through
`compiler/pack_compile.py validate`, and `capsule-engine pack validate`) and
compiles it with `capsule-engine pack compile` (engine/go) to an Evidence
Contract and to `pack-definition.json`, the artifact the evaluator reads (§1.1).
It does not evaluate one.

Sources:

- Steven's ruling of 2026-10-30: admission uses the Terms Pack build approach, and the SDK does the math.
- The admission design of 2026-10-27, §2 to §4.
- Reference v3 §3A.2 and §3A.14.
- The register, §13.1 items 16 and 26.
- #51.

The baseline pack is [`packs/admission-baseline/`](../../packs/admission-baseline/pack-source.yaml).

## 1. The pack

| Field | Meaning |
|---|---|
| `pack_id`, `pack_version` | `owner/name/version`, ending in `pack_version` |
| `scope` | `{kind: admission}` |
| `source` | optional provenance text (a string) |
| `outcomes` | the outcomes this pack yields. It must include GO |
| `missing` | what a missing input gives: `LIMIT` (at the lowest tier) or `NO`, and never GO. It must be in `outcomes` |
| `accept` | the mapping table. Each accepted currency maps to its band unit and scale, `{band, scale}`: an amount in that currency times `10^scale` is the amount in the band unit, so `msat: {band: sat, scale: -3}`. Nothing converts across units |
| `tiers` | the ladder, lowest first, each `{id, max_decade: {<band unit>: <decade>}}`. Every key must be a band unit in `accept`. A unit's ceiling rises above that of the last lower tier naming it. A tier may name no unit (`max_decade: {}`): it holds only a free deal (§3) |
| `budget` | `{max_asks, deadline_s}` (0 to 1,000 asks; 1 second to a century): how many asks a counterparty may get in the caller's budget window, and how long an ask waits before an unanswered one is recorded as absence (design §8) |
| `trust_roots` | optional `{controllers, witnesses, judges, adjudicators, rails}`. The first four are lists of names, saying whose word this pack counts (`adjudicators` are key ids: see `own.no_adverse_adjudication`). `rails` is a list of `{id, digest}` pins, each naming a rail by its adapter declaration: the declaration's id and the SHA-256 of its bytes (AAC#406). An empty or absent list trusts none, except `adjudicators`: absent counts every final ruling held (see `own.no_adverse_adjudication`) |
| `rows` | the rows, below |

No other field is read, and an unknown field is refused. A pack has no weight,
score or other place a ranking could hide.

Write outcome names quoted (`"NO"`). YAML readers disagree on which unquoted
scalars are strings. PyYAML (YAML 1.1) reads `NO`, `1:30` and `010` as a
boolean and integers, and yaml.v3 (YAML 1.2) reads `1e3` and `0o10` as numbers.
So a plain (unquoted) scalar may only be:

- a plain decimal integer (`3`, `-1`);
- a dotted version (`1.0.0`);
- text that starts with none of `0-9 + - . ~ <` and is not a boolean or null
  word (`y`, `n`, `yes`, `no`, `on`, `off`, `true`, `false` or `null`, in any of
  their cases).

Anything else is quoted. The lint refuses a plain scalar outside this rule, and
also anchors, aliases and explicit tags.

A pack then reads one way everywhere, or not at all.

**A pack picks which outcomes it uses.** A Mesh pack under Steven's 10-29
rulings (u126, u137) yields `["GO", "NO"]` only. It also keeps `own_history`
from deciding NO: an adverse adjudication is sealed as a row result
(`record`), and the operator turns it into NO through its own config. The
baseline lets our own adjudicated history decide NO, as design §4 draws it, so
it is not the Mesh default while u137 stands.

### 1.1 The pinned artifact

Authors and operators write and edit `pack-source.yaml`. The evaluator never
reads YAML: `capsule-engine pack compile` writes `pack-definition.json`, and that
file is what a deployment pins and what a decision cites.

- It is the source in JSON with `"format": "admission-pack/v0"` added, encoded
  as RFC 8785 (JCS) bytes. Optional fields are written out: `params` as `{}`,
  and the three `trust_roots` lists of names. The evaluator therefore applies
  no default. `trust_roots.rails` and `trust_roots.adjudicators` are the
  exceptions: each is written only when the pack pins a rail or lists an
  adjudicator, and the evaluator reads its absence as an empty list.
  A pack that pins no rail and lists no adjudicator therefore keeps the bytes,
  and the digest, it had before they were added.
- A pin is named and cited as a live pack's is: `pack_id` plus
  `definition_digest`, the SHA-256 of those bytes. The decision's `reads`
  policy entry carries both. Admission adds no digest name of its own.
- The evaluator loads the bytes only if they are exactly the JCS encoding of
  their own parse. That rules out duplicate keys, other whitespace or key order,
  and non-integer numbers. It then decodes them strictly: unknown fields, nulls
  and wrong types are refused. Its loader holds every rule the lint holds
  (below), so a pack refused here is refused there too.
- Only the compilers read YAML: the Go command writes the files (yaml.v3) and
  the Python lint validates (PyYAML). Both refuse the YAML they could read
  differently, anchors, tags and ambiguous plain scalars among them.

The baseline's compiled files are committed beside it in
`packs/admission-baseline/compiled/`, and a test keeps them equal to what the
source compiles to.

### Rows

| Field | Meaning |
|---|---|
| `id` | lowercase letters, digits, `-` or `_`; unique |
| `statement` | what the row checks, in words |
| `source` | where its input comes from (design §3): `platform`, `card` (the counterparty's own card, as of its checkpoint), `bound` (an artifact returned to our own ask, over our nonce), `own_history`, `operator`, `vouch`, `stake`, `judged` or `deal` (facts the holder states about the deal itself from its own records: how it is paid and the buyer's limit; #1715) |
| `check` | the evaluator predicate, from the list in §2 |
| `params` | the predicate's thresholds, as integers |
| `from` | the lowest tier the row applies to |
| `on_fail` | `"NO"`, `"LIMIT"` or `"record"`. A judged row's is `{cap: <tier>}` |
| `on_unread` | optional, on a `LIMIT` row with no `ask` only. `"record"`, on a `card.disputes_against` row only: when the card verified but carries no dispute tally, the row is recorded and does not limit (§4, step 4); an unverified card and a failing row still limit; it is an interim (§3.3). `"no_card"`, on a `card` row only: when no card was received (absent, refused or unanswered, §2), the row is recorded and does not limit (§4, step 4); a card that was received (any state but absent, refused or unanswered, an unknown one included) and reads `not_read` still limits, and so does a failing row (#1715) |
| `ask` | optional `{derivation}`, on a `LIMIT` row only: the Evidence Request it makes when it does not pass |
| `lift` | optional, in one of two forms (§4.1): `{tier, unless_fail}` on an `own.settled` row that is `record` only, or `{tier, max_decade: {<band unit>: <decade>}}` on a `card` row |

`record` means the row is read and sealed with the decision but decides nothing.

### What the lint refuses

- An `on_fail: "NO"` on a `card`, `bound`, `vouch`, `stake`, `judged` or `deal` row. NO
  comes only from platform facts, the party's own adjudicated history, or the
  operator's own config (Steven, 10-29: u126 and u137).
- A judged row whose `on_fail` is anything but `{cap}`, or whose cap is not a
  tier below its `from`, or one in a pack whose `outcomes` lack LIMIT. A judged
  row caps a tier and never decides NO (D-23).
- `missing: GO`.
- `on_fail: "LIMIT"` on a row from the lowest tier. The lowest tier is the floor,
  with nothing below it to limit to.
- An `ask` on any row but a `LIMIT` row.
- An `on_unread` other than `"record"` or `"no_card"`; one on a row that is
  not `LIMIT` or carries an `ask`; `"record"` on a row that is not a
  `card.disputes_against` row; `"no_card"` on a row that is not a `card` row.
- An `on_fail` or `ask` whose outcome the pack does not yield.
- An unknown predicate, a predicate under the wrong source, or a missing or
  unknown param.
- A budget out of range: `max_asks` from 0 to 1,000, and `deadline_s` from 1
  second to a century.
- A currency, band unit or other key that is not a string (`840:` is quoted).
- A param below 0 or above its bound: `max_age_s` up to a century of seconds,
  `min_days` and `window_days` up to 36,500, `min` and `k` up to 2^53 − 1,
  `step_decades` up to 60, and `max_adverse_permille` up to 1,000.
- A `from` or `cap` that names no tier.
- A rail pin that is not exactly `{id, digest}`, has an empty id, has a digest
  other than 64 lowercase hex digits, or is listed twice. A rail named without
  a pin (`rails: [x402]`) is refused too.
- A ladder whose `k` is 0: a band is earned by at least one subject.
- A ceiling in a unit `accept` does not name, a ceiling that does not rise,
  or a unit in `accept` that no tier names.
- A `lift: {tier, unless_fail}` on any row but an `own.settled` row whose `on_fail` is `"record"`; one whose
  `tier` is not a tier at or above the row's `from`; one whose `unless_fail` is empty,
  repeats a row, names the lifting row itself, names no row, names a row that is not
  an `own_history` row, or names a row read only from a tier above `lift.tier`; and a pack with a `lift`
  but no `card.verified` row from `lift.tier` or below. A `lift: {tier, max_decade}` has its own refusals (§4.1).
- A field of the wrong type. It is reported, never raised.

## 2. Predicates

Each predicate reads `pass`, `fail` or `not_read`. A row that counts also
records its count, and its denominator where one exists.

| `check` | Source | Params | Pass when | `not_read` when | Count / denominator |
|---|---|---|---|---|---|
| `platform.attestation_not_invalid` | platform | | release attestation is not `invalid` | unknown | |
| `platform.owner_signed` | platform | | the owner signed | unknown | |
| `card.verified` | card | | the card verified (`unverifiable` fails) | absent, refused, unanswered | |
| `card.fresh` | card | `max_age_s` | latest checkpoint at most `max_age_s` old, and not after now | card not verified | |
| `card.key_age` | card | `min_days` | first checkpoint at least `min_days` old | card not verified | |
| `card.witnessed` | card | | the latest checkpoint's witness is in `trust_roots.witnesses` | card not verified | |
| `card.claims_held` | card | `min` | claims held ≥ `min` | card not verified, or it carries no counts | held / made |
| `card.controller_declared` | card | | the card's key declares a controller | card not verified | |
| `card.controller_trusted` | card | | that controller is in `trust_roots.controllers` | card not verified | |
| `bound.selection_verified` | bound | | the selection verified, inclusion proofs included (`unverifiable` fails) | absent, refused, unanswered | |
| `bound.no_unanswered_dispute` | bound | `window_days` | no dispute with anyone left unanswered in the window | selection not verified | unanswered disputes |
| `own.settled` | own_history | `min` | settled ≥ `min` | own book not read | settled / exchanges |
| `own.held_halves` | own_history | `min` | halves held ≥ `min` | own book not read | halves / exchanges |
| `own.no_conflicting` | own_history | | no CONFLICTING deal | own book not read | conflicting / exchanges |
| `own.no_adverse_adjudication` | own_history | `window_days` | no adverse verdict in the window; only a **final** ruling counts, and with `trust_roots.adjudicators` listed only one from a listed adjudicator (any other ruling is held and shown, never counted); the row's `reason` says which rule it used: `no adjudicators listed: every final ruling held counts` or `listed adjudicators: only a final ruling from one counts` | own book not read, or no verdict held yet | adverse / verdicts counted in the window |
| `operator.not_deny_listed` | operator | | not on the deny list | never | |
| `operator.allow_listed` | operator | | on the allow list, or no allow list kept | never | |
| `vouch.distinct_controllers` | vouch | `min` | distinct vouching controllers, the counterparty's own excluded, ≥ `min` | never | distinct / vouches |
| `stake.covers_deal` | stake | | collateral ≥ the deal, in the same band unit | no stake, a stake on a rail `trust_roots.rails` does not pin, or a different unit | |
| `card.band_history_or_stake` | card | `k`, `step_decades`, `max_adverse_permille` | the deal is within the earned band plus `step_decades` decades, or a stake on a pinned rail covers it (§3.1) | no covering stake, and the card is not verified or carries no per-band counts | |
| `card.open_disputes` | card | `max` | open disputes raised about the counterparty ≤ `max` (§3.3) | card not verified, or it carries no dispute tally | open / all received |
| `card.disputes_against` | card | `max` | disputes others raised about the counterparty that were decided against it ≤ `max` (§3.3) | card not verified, or it carries no dispute tally, or the input gives its received disputes without `decided` (§3.3) | against / decided |
| `card.claims_raised_open`, `_for`, `_against`, `_split`, `_no_finding`, `_withdrawn` | card | `max` | the claims the card's holder raised that ended that way ≤ `max`. `_for` and `_against` are for and against the holder, so `_against` are the claims it lost. On a `standard_history/7` or later card only final rulings count. The pack sets each threshold it reads; the check holds no policy | card not verified, or its raised tally does not read (`no_dispute_tally`) | that outcome / all raised |
| `card.not_stapled` | card | | the card was asked for, not stapled to the holder's own message (§3.6) | card not verified | |
| `card.witness_label` | card | | the verifier's label for the card's log is `witnessed` (§3.7) | card not verified | |
| `card.log_key_accepted` | card | | the caller accepts the card's `checkpoint_key` as the log key for this responder (§3.7) | card not verified, or the caller has not decided | |
| `card.not_behind_pin` | card | | the card's last checkpoint reaches the asker's pin and shows no different digest at the pin's log size (§3.7) | card not verified, no pin held, or the card shows no checkpoint | |
| `card.no_dropped_stream` | card | | no stream pinned for this `key_id` is missing from the current commitment (§3.7) | card not verified, or no commitment's streams were read | dropped / pinned |
| `card.self_reported_served_periods` | card | `window`, `min_periods` | at least `min_periods` of the last `window` closed periods have a published served total (§3.4) | card not verified, or it carries no served periods | periods counted / `window` |
| `card.referee_verdicts` | card | `window`, `min_periods` | at least `min_periods` of the last `window` closed periods have a published corroborated referee verdict count above zero (§3.5) | card not verified, or it carries no referee verdict counts | periods counted / `window` |
| `card.verdicts_corroborated` | card | `window` | a corroborated referee verdict total is published in at least one of the last `window` closed weeks (§3.5); never a fail; the counts are the peer's own statement | card not verified, the period policy is not a week with floor 5, or no corroborated total is published | periods with a total / `window` |
| `card.verdicts_contradicted` | card | `window` | fails when a contradicted total above zero is published in the last `window` closed weeks; otherwise passes when another verdict class has a published total in the window and every listed week's contradicted cell is suppressed `below_floor` (fewer than 5 in the week, not none; a published zero reads as below the floor) (§3.5); the counts are the peer's own statement | card not verified, the period policy is not a week with floor 5, or, when no contradicted total is published, a contradicted cell is `complementary` or absent, or no other class has a published total | weeks with a contradicted total, or with another class, / `window` |
| `card.witness_receipts` | card | `min` | witness receipts the verifier counted on the card's checkpoints ≥ `min` (§3.5) | card not verified, or the verifier counted none | receipts / checkpoints |
| `deal.within_buyer_limit` | deal | | the deal's amount is at most the buyer's limit for the purchase, in the same currency, compared exactly (§3); a limit in another currency fails, never converted | no limit stated, or the limit's or the deal's amount does not read | |
| `deal.refundable_card` | deal | | the rail is `card` and the payment is recorded as refundable; fails when the rail is recorded as another (the token is compared exactly) or the payment as not refundable | the rail or the refundability is not recorded, and what is recorded could still be a refundable card payment | |
| `deal.invoice_with_term` | deal | | the rail is `invoice` and the payment term is stated (not blank, §2); fails for another rail (the token is compared exactly) or for no or a blank term. It does not read the term's text, a due date or an invoice (actionstate#3836) | no rail is recorded | |
| `judged` | judged | | the judge met the row | not judged, or judged by a judge outside `trust_roots.judges` (reported, not counted) | |

**A missing input versus nothing to read.** `not_read` has two causes. The
input can be missing: the card was not received, or the own book was not
read. Or the input was read and held nothing yet, as when our own book holds no
verdict about the counterparty. Only the first is a missing input in §4. A book
that has been read and holds no verdict is `not_read`, but it never invokes the
missing default.

Freshness is measured from the holder's checkpoint, never from when a card
arrived (design §8). Verifying a card or a selection is the caller's job before
it reaches the evaluator: the signature, the witness receipt, that its subject
presented it, and for a selection its inclusion proofs and our nonce (design
§3, §5). Only `served_summary/1`, which no pack here asks for any more
(#380), carries claims counts; on any other card `card.claims_held` reads
`not_read`. The baseline and Muse packs read a track record from the
commerce card's bands instead (§3.1, #385).

## 3. The value band and the tier

The band is `(unit, decade)`. The decade is the power of ten of the amount's
leading digit, in the band unit, computed exactly from the decimal digits and
never through a float. 5 sat is decade 0, 1,000,000 msat is 1,000 sat or decade
3, and 0.25 USDC is decade −1.

- An amount must be a plain decimal (`0`, `12.50`): no sign, no exponent, no
  redundant leading zero.
- A zero amount is free and has no band. It sits in the lowest tier. A tier
  that names no unit (`max_decade: {}`) holds only a free deal.
- The deal's tier is the first tier whose `max_decade` for the band unit holds
  the decade, with any amount lift that took effect (§4.1) applied.
- A band above the highest tier that names its unit is `above_tier`. The deal is
  then held to that tier: the baseline names `sat` up to T1 only, so a sat deal
  above T1 is held at T1.
- A currency outside `accept`, or an amount that does not read, is a missing
  input.

### 3.1 The per-band ladder: history or stake

Reference v3 §3A.14 gives a new relationship's limit as
`max(earned band × step-up, collateral on this deal)`. There are two roads
to a band: earned history or posted stake. `card.band_history_or_stake` is
that rule.

- **Card input.** The card's per-band counts. Each count gives a currency
  and a decade, the subjects in that band, and how many of those subjects were
  resolved against the counterparty. A subject is corroborated and
  net-settled (settled − refunded − charged back), and it is banded once,
  after netting. Each band maps through `accept` as an amount does: a decade
  in a currency is that decade plus the currency's `scale` in its band unit.
  Bands that map to one decade of one unit are added together. The added
  subjects stop at 2^53 − 1, and the added adverse subjects never exceed the
  added subjects. A currency outside `accept`, a band in another unit, and a
  count that does not read are not counted. A count does not read when its
  subjects or adverse subjects are negative, its subjects are above 2^53 − 1,
  it has more adverse subjects than subjects, or its decade is outside −1,000
  to 1,000.
- **Earned band.** The highest decade, in the deal's band unit, with at least
  `k` subjects, of which at most `max_adverse_permille` per thousand were
  resolved against the counterparty. A lower band never adds up to a higher
  one: a hundred subjects at decade 0 earn decade 0. Disputes still open are
  not in this share: a pack shows them as their own count beside the ladder,
  with `card.open_disputes` (§3.3).
- **Pass** when the deal's decade is at most the earned band plus
  `step_decades`, where 1 is the 10× step-up. It also passes when a stake on a
  pinned rail covers the deal, whatever the card shows.
- **Fail** when the card's bands were read and neither road holds. An empty
  list of bands was read, so it fails. **not_read** when no stake covers and
  the card is not verified, carries no per-band counts at all (absent, not
  empty), or the deal's band does not read. Both ask, if the row carries an
  `ask`.
- **Effect.** A plain LIMIT row that does not pass lowers the tier admitted to
  the tier below its `from`. A ladder row lowers it only to the highest tier
  its earned limit holds whole: the earned limit holds a tier when every tier
  up to it that names the deal's unit has a ceiling at or below the earned band
  plus the step. It never lowers below the tier below its `from`. History
  earns a tier, not just a pass.

No served card carries per-band counts of corroborated, net-settled subjects
yet (§6). The rule ships with its own conformance pack,
`conformance-vectors/admission/v0/packs/history-or-stake.yaml` in
capsule-engine.

**From a `standard_history/1`, `/3`, `/5` or `/6` card.** These served cards carry
per-band counts; `/6` is the commerce card (AAC `spec/standard-history-v0.md`
§4, §5.3, §11, §14, §15). capsule-engine's `StandardHistoryCounts`,
`StandardHistory3Counts`, `StandardHistory5Counts` and `StandardHistory6Counts` read a verified card's
`bands` into the card input, each refusing the others' cards; the `bands` and
`disputes` members of a `/3`, `/5` or `/6` card are §4's, read the same way. Under
`/5` and `/6` they also count shop purchases paid up front. The artifact must be the
JCS of the card, as that spec's §3 says; bytes that are not exactly the JCS of
their own parse are refused, so every evaluator reads one card one way:

- each band tally gives `subjects = held + did_not_hold` (its decided deals)
  and `adverse = did_not_hold`; its `undecided` deals are left out, and a band
  whose `decade` is `null` (zero-amount deals) is skipped;
- the currency is the card's SR `assetCode` as written and the decade is in
  that asset's own unit, so 250 sat is `BTC` decade −6. A pack that reads these
  cards maps the asset in `accept`, for example `BTC: {band: sat, scale: 8}`.

A ladder filled this way counts decided deals by outcome claim, not
corroborated, net-settled subjects: a `/1` band carries no corroboration split
(`happened` is card-level), no netting, and both roles. It is therefore not
the ladder §3A.14 describes. Counting `did_not_hold` as adverse is the
conservative direction: the card does not say which side failed, and counting
it against the counterparty can only lower an earned band, never raise one.

It is the track record the baseline and Muse packs read at T1 (Steven's ruling
on #385): their `band-history` row asks for a `standard_history/6` card and
reads its bands this way, with `k` 10, `max_adverse_permille` 100 and
`step_decades` 0. The earned band is the highest decade that qualifies. A
band qualifies on its own; bands are not added across decades. So a qualifying
band above the deal's earns the deal's band even when the deal's own band
shows more not held, and history only in bands below it does not. The row
replaces `claims-held` there.

### 3.2 Rails

A rail is trusted by its adapter declaration, named by id plus digest
(AAC#406). A stake carries the pin of the rail it is posted on. A stake counts,
in `stake.covers_deal` and in the ladder's stake road, only when
`trust_roots.rails` holds that exact pin. A stake on any other rail is
`not_read`, never a pass. A pack with no rails therefore counts no stake.

### 3.3 Open disputes beside the ladder

The ladder's adverse share counts deals that were decided against the
counterparty. A dispute still open is not in it. So that leaving a dispute
unresolved cannot make a history look clean, a pack shows open disputes beside
the ladder, and `card.open_disputes` is that count: the open disputes others
raised about the counterparty, out of all disputes they raised, as the card
shows them. From a `standard_history/1` card these are
`disputes.received.by_outcome.open` and `disputes.received.of`. The count is
card-level, across all bands, since `/1` carries no disputes per band. It is a
`card` row, so it records or limits and never decides NO.

`card.disputes_against` counts the disputes others raised about the
counterparty that were decided against it, in deals with anyone, out of those
decided (#280). Our own book holds only deals we were in, so without it a
first-time buyer never sees that a seller lost a dispute to another buyer.
From a `standard_history/1`, `/3`, `/5` or `/6` card the count is
`disputes.received.by_outcome.against`, and the denominator is the received
disputes decided: `for + against + split + no_finding`. Open and withdrawn
disputes are not decided. A `split` is not counted as lost. The `raised`
side is left out: a dispute's outcome is stated for the holder (AAC
`spec/standard-history-v0.md` §5.4), so `raised.against` means the holder's
own complaint was rejected, not a dispute about its conduct that it lost. The
row is a `card` row and never decides NO. From a `standard_history/7` card
(AAC `spec/standard-history-v0.md` §16; #2196) only final rulings are decided:
the count is `disputes.received.by_outcome.against_final` and the denominator
is `for_final + against_final + split_final + no_finding_final`. A ruling a
challenge can still change (the `_provisional` parts) is never counted, so it
can never lead to a NO; the Go reader keeps their total apart as
`Disputes.Provisional`, which the JSON input of §5 does not carry, and a card
with only provisional rulings reads 0 of 0. A `standard_history/8` card (§17;
#2551) is read as a `/7` card: the seller tallies it adds (`unanswered`,
`agreed_forums`) are not read here. A `standard_history/9` card (§18) is read
as a `/8` card: its `counts_label`, `holder_business` and `outside_payment`
are not read here.
A `/4` card is not read. The count and denominator are
recorded whether the row passes or not, so the decision always shows them.
When the card is verified but carries no dispute tally, or the input gives
its received disputes without `decided` (§5), the row reads `not_read` with
`reason: no_dispute_tally`, never a pass. `card.open_disputes` still reads
`{open, of}` without `decided`.

The baseline and Muse packs ask for the one commerce card at T1,
`standard_history/6` (the one commerce card, asg-agent-team-ethan#465: `/5` plus counts by row kind, returns
and deliveries; a `/5` card is still read; `served_summary/1` is no longer
asked, Steven, 2026-11-25, Q6, #380). That card carries the tally, so their
`card.disputes_against` row has no `on_unread`: a verified card with no tally
limits, as a shown loss does. This ends #281's interim, under which the packs
recorded a missing tally without limiting while the card they asked for
carried claims counts and no tally. `on_unread` stays in the format for a
pack whose card may lack the tally.

A party that does not enter a ruling in its own book has a card that shows no
`against` for it. The buyer cannot see that gap; the adjudicator can, with
evidencebook's `deal ruling entries`, which shows from each party's copy
whether that party entered the ruling.

Not every pack carries these rows. A Mesh node's `inference-service-history/0`
card carries no disputes (§3.4), so `asg/admission_node_baseline` reads none,
and node deals are covered by `card.referee_verdicts` (§3.5). The
`examples/tau2-live` pack is deny-list-only by design. Both are exceptions to the
ruling that every pack reads lost disputes (#280).

### 3.4 Self-reported served periods

A Mesh node's history is an `inference-service-history/0` Standard answer
(AAC `spec/inference-service-history-profile-v0.md`, cited here as ISH). It
carries the node's own count of the exchanges it served in each closed period,
labelled `self_reported` (ISH §7.1). It has no amounts, no outcomes and no
disputes, so it fills neither the ladder nor `card.open_disputes`.
capsule-engine reads it into the card as its served periods: each closed
period, in order to the anchor, with its `exchanges_served` total or the
reason that total is suppressed (`below_floor` or `complementary`, ISH §6.2).

`card.self_reported_served_periods` reads the last `window` of those periods. A
period is counted when its served total is published. A suppressed total is not
counted, and neither is a period the answer does not list because the node's
stream is younger than `window`. Neither is a fail on its own. The row passes
when at least `min_periods` periods are counted. `min_periods` is at most
`window`.

The row never adds counts across periods or models, and never reads
`exchanges_requested`. Every count it reads is the node's own statement, so the
decision says so: the row's block entry carries `label: "self_reported"` and
`not_counted`, the number of periods not counted for each reason. Exchanges the
other side's own half confirms come only from the relying party's own book, in
`own.held_halves`. It is a `card` row, so it records or limits and never
decides NO.

### 3.5 Referee verdicts and witness receipts

Two more units of an `inference-service-history/0` answer (ISH §5.1), each read
by a row of its own and never added to the served periods or to each other.

`card.witness_receipts` reads the receipts on the card's checkpoints (ISH §5.2).
The node does not state them: the verifier counts the receipts it checked
offline under a witness key its own policy configures, out of the card's
checkpoints. A receipt under another key is shown and not counted. The row
passes when the counted receipts are at least `min`; its denominator is the
card's checkpoints. Under `inference-service-history/0` to `/2` the verifier's count
is per copy (ISH §5.2), so a caller counts each checkpoint and witness key once
before comparing with `min`; with `min` of 2 or more, copies of one receipt
otherwise pass it. The baseline pack's `min` is 1. The witness keys sit outside the pack and its digest, with
the verifier that counts: the pack states how many receipts it wants, not whose
they are, so `trust_roots.witnesses` of this pack stays empty.

`card.referee_verdicts` reads the closed periods' `referee_verdicts` cells of
one class, `corroborated`, as `card.self_reported_served_periods` reads served
totals, with the same `not_counted` and `label`. A period is counted when that
cell is published above zero. The count is the node's own statement (ISH §5.3).
The four verdict classes stay separate counts and are never added, so the unit's
total is not read and a period with only other classes is not counted. The
profile leaves how a class sits in a cell to vectors (ISH SH-12, and SH-14 for
verdict counts): the evaluator reads the cell whose dimension is
`{"verdict": "corroborated"}`.
A Mesh node's answer carries no referee verdicts, so the row is not read and the
pack's `missing` decides. Both are `card` rows, so they record or limit and
never decide NO.

### 3.6 A stapled card decides T0 only

A card the holder attached to its own message, not asked for, is a staple. Its
holder mints the staple's nonce, so a replay inside the freshness window still
works, and above the lowest tier the asker, not the holder, should bind the
request (Steven, 2026-11-01, D-31: a pack row, not a protocol rule).
`card.not_stapled` reads that: it passes for a verified card the caller did not
receive as a staple, fails for one it did, and is not read when no card
verified. A pack puts it in a `from: T1` LIMIT row with `ask:
{derivation: history_card/1}`: the staple still decides T0, and above it the
decision is ASK, or LIMIT at T0 when the budget allows no ask. Whether a card
is a staple is the caller's input, as the card's verification is; the evaluator
checks neither.

### 3.7 Witness label, log key and first-use pins

These are the judgements of a stapled card that the carrier binding
(agent-action-capsule, evidence-commitment-carriers) left to the asker's pack
(capsule-engine#304). Each reads what the caller verified; none fetches or
verifies anything.

**Label.** `card.witness_label` records `label` on its row and passes only for
`witnessed`. The verifier derives the label; the responder never sets it. A
counted receipt, on the latest checkpoint under a witness in
`trust_roots.witnesses` or on any earlier one the caller counted, is `witnessed`.
Receipts that were presented, none of which counts (an unconfigured key, a bad
signature, no `checkpoint_key`) are `unknown_witness`, never `unwitnessed`,
because a responder can mint receipts of its own. A card with no receipt is
`unwitnessed`. A label is not a failure by itself; the row's `on_fail` decides.

**Log key.** A label and a key age describe the log signed by `checkpoint_key`,
which need not be the responder's key: another commitment can staple the same
public card (the [Interop Profile v0](https://github.com/action-state-group/agent-action-capsule/blob/main/spec/interop-profile-v0.md),
§6.2.1, requirement P-31). A pack that relies on `card.witness_label`,
`card.witnessed`, `card.key_age` or `card.witness_receipts` should also carry a
`card.log_key_accepted` row; the lint does not require it, and the default
packs (`admission-baseline`, `admission-muse-buyer`, `admission-node-baseline`)
have none of these rows. Whether the key is right for this responder is the
caller's input, as the card's verification is.

**First-use pin.** For each (`key_id`, stream) the asker keeps the first
checkpoint it saw: log size and digest. `card.not_behind_pin` fails for a card
whose last checkpoint is earlier than the pin, or which shows another digest
at the pin's log size (a fork); it is not read with no pin, which is a stream
seen first. A first-seen stream, and every stream under a new key, is then
limited to the tier below the row's `from` tier until a pin exists. That a later checkpoint is consistent with the pin is the caller's
check, made before it marks the card verified: a `checkpoints` request under
`expected_pin` is answered with a checkpoint at or past the card's last one and
a consistency proof from the pin.

**Dropped and new streams.** `card.no_dropped_stream` counts, for one `key_id`,
the pinned streams missing from the current commitment, out of the pinned ones.
A stream with no pin is new and has no pin to fail. A log restarted under a new
stream name is a dropped stream, never a continuing one. Pins are
per `key_id`: a new key starts with none.

All four are `card` rows, so they record or limit and never decide NO.

## 4. Resolution

In order:

1. **Rows.** Each row whose `from` is at or below the deal's tier is read.
2. **NO.** A failing row with `on_fail: "NO"` decides NO, whatever the deal's
   band.
3. **Missing.** A missing band input decides the pack's `missing` default. So
   does a NO row that reads `not_read` because its input is missing (§2). The
   source is `missing` or that row's id.
4. **Tier admitted.** It starts at the deal's tier. A `LIMIT` row that does not
   pass lowers it to the tier below that row's `from`, and a ladder row lowers
   it only to the tier its earned history holds (§3.1). A `LIMIT` row with
   `on_unread: "record"` that reads `not_read` with `reason: no_dispute_tally`
   is recorded and lowers nothing; it does not pass either. So is a `LIMIT`
   row with `on_unread: "no_card"` that reads `not_read` when no card was
   received (#1715). A failing judged row lowers it to its `cap`.
5. **Above the top tier.** If the deal is `above_tier` and no row lowered the
   tier admitted, the decision is LIMIT at that top tier with source
   `above_tier`. If a row did lower it, the deal goes on to steps 6 to 8 like
   any other.
6. **GO.** If the tier admitted holds the deal, the decision is GO.
7. **ASK.** Otherwise, a `LIMIT` row that did not pass and carries an `ask` asks
   for it, if that derivation has not been asked of this counterparty and the
   budget allows. One ask answers every row that needs the same derivation. If
   any ask results, the decision is ASK at the tier admitted.
8. **LIMIT.** Otherwise the decision is LIMIT at the tier admitted. A refused,
   unanswered or pending ask lands here: a refusal limits and never bans.

An outcome the pack does not yield is never produced. The lint refuses rows
that could produce one. Only step 5 could still produce one: a LIMIT above the
top tier in a pack without LIMIT. The `missing` default then decides it, and the
source stays `above_tier`. In a Mesh pack yielding GO and NO only, that default
is NO.

No step sums, weights or ranks rows. There is no score.

### 4.1 Lifts

#### The own-settled lift

Steven's ruling of 2026-11-17 (evidencebook-skills#154): a person's own settled
deals with a counterparty may lift it to GO when it served no card, and only
narrowly. A pack that carries a row with `lift: {tier, unless_fail}` changes
step 4 for that deal, and only when all of these hold:

- the deal's tier is at or below `lift.tier` (the Muse buyer pack lifts at T1,
  under $10; above it the rows stand as written);
- the lifting row passes: `own.settled` at or above its `min` (the Muse buyer pack
  asks for 3);
- no row named in `unless_fail` fails. A `not_read` on the adverse-ruling row does
  not block the lift: a book that holds no verdict yet holds no adverse one. A book
  that was not read at all is a missing input and never reaches the lift (§4 step 3),
  and the lifting row itself must pass, which needs the book read;
- every `card` row from a tier at or below `lift.tier` reads `not_read`: nothing
  was served (the pack must read `card.verified` there, so a served card that fails
  verification reads `fail`, never `not_read`). A card that was served and verifies, fails or is stale speaks for
  itself, and the lift does not apply. The cost is named: a merchant that serves a
  valid card with no band at or above the deal's that qualifies, or one with no
  witness, is limited by the
  rows as written, while one that serves none is lifted. A card that was refused is
  read as served none (a refusal and silence both read `not_read`; Sherlock2,
  Buzz message 84a0b5acffe6).
  The own-settled lift is for a person's agent only once its evaluator implements
  this section: an evaluator that predates it refuses a pack with `lift`, so a
  client must not fall back to GO on a refused pack.

Then those card rows are treated as passed in step 4: they lower no tier and ask
for nothing. Every other row is read as written, so a `LIMIT` row on our own
book (`own.no_conflicting`) still limits, and a `NO` row still decides NO. The
lift's row reports effect `lift` and the decision's `rows` still list each card
row as `not_read`.

#### The amount lift

A good card can raise a tier's limit, to a higher limit the pack names and by
nothing otherwise (actionstate#3586). A `card` row with
`lift: {tier, max_decade}` does this: when that row and every `card` row from a
tier at or below `lift.tier` pass, tier `lift.tier`'s ceiling in each band unit
named is the lift's decade, from §3 on: the deal is placed in its tier, and two
composed packs compare ceilings (§5.1), by the raised one. No card, a card that
does not verify, or one card row that fails or is `not_read` (a `record` row
included) lifts nothing. The lifting row keeps its own `on_fail`, and reports
effect `lift` when the lift took effect. A limit moves by whole decades: a lift
cannot name an amount inside a decade.

The lint refuses a `max_decade` lift on a row that is not a `card` row; one with
`unless_fail` as well; an empty `max_decade`; a unit the tier does not name; a
decade that does not rise above the tier's own (it lifts nothing) or does not
stay below the next tier that names the unit; a second row lifting the same tier
and unit; and a pack whose `card.verified` is not read from the lowest tier any
`card` row is. A pack with no such lift decides, and compiles, as before.

## 5. Inputs and the decision

The evaluator's input is the deal and what was received:

- **The deal and the clock:** `now`; the deal's `amount` and `currency`.
- **What was received about the counterparty:**
  - the platform facts;
  - the card, with its state, first and latest checkpoint times, witness,
    declared controller, claims held and made, per-band counts
    `{currency, decade, subjects, adverse}`, its received disputes
    `{open, of, decided: {against, of}}` (`decided` absent when the caller
    did not read the decided disputes), and its served periods (§3.4);
  - a bound selection, with its state and its unanswered disputes;
  - the party's own book with the counterparty, as counts and adjudications, each `{at, adverse, final, adjudicator}` (`final` absent reads as final, and a present `final` must be true or false; `adjudicator` is the ruling's key id);
  - the operator's list result;
  - verified vouches (by controller) and the counterparty's own controller;
  - any stake posted on the deal, with its rail's pin `{id, digest}`;
  - judged rows' results, each with its judge.
- **The deal source** (#1715): `payment`, `{rail, refundable, term}`, each absent
  when the holder recorded none (`rail` a token such as `card`, `invoice` or
  `lightning`, `refundable` true or false, `term` the payment term the offer
  states, actionstate#3836; an evaluator without it refuses an input that
  carries it, so a caller sends it only to one that has it). For `term`, absent
  or null means the offer states none, not that a fact is missing. A term is
  blank when it holds only white space, controls and default-ignorable code
  points (such as U+200B or U+FEFF); and `buyer_limit`,
  `{amount, currency}` in the deal's amount form, absent or null when the
  buyer stated none.
- **Asks:** the asks already made (by derivation, with their state) and the
  number made in the budget window.

The [baseline fixtures](../../packs/admission-baseline/fixtures/cases.json) write
inputs in this shape.

The decision is the `admission_decision` block the Mesh capsules plugin
already seals. Its existing names are kept, so loop step 04 reads them as it
does today:

- `verdict`: GO, ASK, LIMIT or NO;
- `source`: the id of the row that decided, `rows` when the rows decided
  together, `above_tier`, or `missing`;
- `reads`: the policy entry, `pack_id` and the SHA-256 of its
  `pack-definition.json`;
- `rows`: each `{row, result}`.

The new members are additive:

- `tier`, which is null on NO and otherwise always set;
- `band`, `{currency, decade}`, null for a free deal or a band that does not
  read;
- `asks`, each `{row, derivation, deadline_s}`;
- each row's `effect` (`none`, `NO`, `LIMIT`, `ASK`, `cap` or `lift`), with `count` and
  `denominator` where it counts.
- on a `card.self_reported_served_periods` row, `label` (`self_reported`)
  and `not_counted`, `{below_floor, complementary, not_listed}`;
- on a `card.referee_verdicts` row, `label` and `not_counted` as above;
- on a failing `card.verified` row, `reason`: the History property an
  `inference-service-history/0` answer failed, never free text: one of
  `definition_form`, `definition_binding`, `artifact_form`, `anchor_match`,
  `coverage_declaration_form`, `coverage_declaration_anchor`, `units`,
  `labels`, `period_alignment`, `period_anchor` or `period_floor`;
- on an `own.no_adverse_adjudication` row that reads a held ruling, `reason`: `no adjudicators listed: every final ruling held counts` or `listed adjudicators: only a final ruling from one counts`;
- on a `card.disputes_against` row that reads `not_read` because a verified
  card carries no dispute tally, or the input gives its received disputes
  without `decided` (§3.3), `reason`: `no_dispute_tally`;
- `card_received`, true or false, only under a pack with an
  `on_unread: "no_card"` row: whether a card was received (any state but
  absent, refused or unanswered), so a reader can tell a card that was not shown from one
  shown that no card row applied to (#1715); a decision under any other
  pack keeps its bytes. A composed decision takes it from either pack;
- `coverage`, only when the card carries served periods:
  `{kind: "stream_interval", population: "NOT_CHECKED"}`. The counts were not
  checked against records, so completeness is not established (ISH §4.2).

The caller seals the block and names the counterparty by its own reference.
The block is about one counterparty, so it is local-only and is never exported
for another party.

### 5.1 Two packs on one node

A node may run its own pack beside the baseline (`Compose` in Go, `compose` in
Rust; `capsule-engine admission evaluate --pack BASELINE --pack NODE`). One
pack is `Evaluate`'s decision, unchanged in every byte. At most two packs, the
baseline first; a third is refused. Each pack keeps its own trust roots, so a
witness, controller or judge one pack trusts does not satisfy the other
pack's row.

- **Shared rows.** A row id both packs carry that fails in either copy counts
  as failed in both, and each pack then applies its own `on_fail` on its own
  ladder. `not_read` is not a fail. A copy counts only at the tiers its own
  pack applies it, and a lift in one pack treats only that pack's card rows as
  passed.
- **A forced failure holds no earned history.** A ladder row forced to fail by
  the other copy limits to the tier below its own, as a failing row does; the
  history that row's own check found does not hold the deal up. A copy that failed on its own keeps what its own history earned.
- **Refused when the packs are combined** (never from a deal's inputs): a
  shared row id that is `NO` in one pack and a card, judged, vouch, stake,
  bound or deal row in the other, since a failure there would ban on a source that may
  only limit. The error names the row and both packs; `Composable` (Go) and `composable` (Rust) check it from the packs alone, before a deal is read, and the command does. A composed decision is not sealed as an x-deal-v1 admit (`ErrComposed`), since an admit cites one pack's digest and the tier may belong to the other.
- **The outcome.** Either pack's `NO` is `NO`. Otherwise a `LIMIT` that does not
  admit the deal is `LIMIT`, and no ask is sent, since the answer could not
  change it. Otherwise either pack's `ASK` is `ASK`, with the asks of both,
  one per derivation. Otherwise `LIMIT` if either says it (an admitting
  `LIMIT`), else `GO`. When both give the same outcome class with a `LIMIT`,
  the lower ceiling applies (a shared row that fails in either copy fails in
  both, repeated until none newly fails), compared in the deal's own currency (a tier's ceiling in its pack's band unit less the scale that pack gives the deal's currency, since two packs may name their bands differently; a tier that does not name the deal's band holds none of it and is lower than any ceiling), and the block's
  `tier_pack` names the pack the tier belongs to; tier names are not compared
  across packs.
- **The block.** A composed decision's `reads` holds one policy entry per pack,
  baseline first; each row result names its `pack`; and `composed_pack_digest`
  is the SHA-256 of the JCS of `{"packs": [{"id", "digest"}, {"id", "digest"}]}`
  in that order. A one-pack decision has none of these members.

The shared vectors are `vectors/engine/admission/v0/compose.json`, replayed
by the Go and Rust evaluators.

## 6. Status and what v0 leaves out

v0. The baseline's numbers are placeholders, calibrated first from the live
stage-1 health report. The fixtures are checked against the evaluator in
capsule-engine's CI. `pack lint` and `pack test` are #56.

Added after the first v0 compile (#79, #87, capsule-engine#273):

- **The per-band ladder** with k and a step-up (§3.1; Reference v3 §3A.14,
  item 26). The evaluator reads it. No served card carries per-band counts of
  corroborated, net-settled subjects yet. The baseline and Muse packs use it on
  a `standard_history/6` card's decided deals (§3.1, #385), with Steven's `k`
  and adverse share and no step-up.
- **Rails in `trust_roots`** (§3.2), pinned by adapter declaration id plus
  digest (AAC#406).
- **The ladder from a `standard_history/1` card** (§3.1) and
  `card.open_disputes` (§3.3), from #87.
- **Self-reported served periods** (§3.4), from an `inference-service-history/0`
  card, for a personal agent admitting a Mesh node (capsule-engine#273).
- **A stapled card decides T0 only** (§3.6), `card.not_stapled` (capsule-engine#277).
- **Witness label, log key and first-use pins** (§3.7), `card.witness_label`,
  `card.log_key_accepted`, `card.not_behind_pin` and `card.no_dropped_stream`
  (capsule-engine#304).
- **The own-settled lift** (§4.1), the row field `lift` (evidencebook-skills#154).
- **Disputes decided against the counterparty** (§3.3), `card.disputes_against`,
  and the row field `on_unread` (§4, step 4) (#280).
- **The invoice check** (§2), `deal.invoice_with_term` with the input
  `payment.term` (actionstate#3836); the retail pack does not use it.
- **The deal source** (§2), `deal.within_buyer_limit` and
  `deal.refundable_card` with the inputs `payment` and `buyer_limit`;
  `on_unread: "no_card"` on card rows and the decision's `card_received`
  (§4, step 4; §5); and a tier that names no unit (§3). The retail pack
  `asg/admission_retail/1.0.0` uses them (#1715).

All are additive within `admission-pack/v0`. An evaluator from before them
refuses a pack that uses them, as an unknown predicate or field, so it fails
closed. A pack that uses none of them compiles to the same bytes as before, but
one meaning changes, in the fail-closed direction: a pack written before
rails that has a `stake.covers_deal` row pins no rail, so every stake it reads
is now `not_read` where a covering one used to pass.
