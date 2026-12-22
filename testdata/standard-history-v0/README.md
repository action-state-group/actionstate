# Standard History Derivation v0: conformance vectors

These vectors exercise `spec/standard-history-v0.md` (`standard_history/1`,
`standard_history/2`, `standard_history/3`, `standard_history/4`, `standard_history/5`, `standard_history/6`, `standard_history/7` and `standard_history/8`, cited as SH): the card (SH §4), the counting rules (SH §5) and the six card
properties (SH §6), including `counterparty_class` (SH §7) as the input that decides whether a
deal is counted under `/1` to `/4`. `vectors.json` holds the `/1` cases. `vectors-2.json` holds the `/2` cases: a
deal whose agreed amount the records do not give, counted in every total and in no band.
`vectors-3.json` holds the `/3` cases (SH §11): deals counted from their term rows in the three
outcomes, the remedied and not-honoured counts, the deals not counted by reason, and the shelf
log's coverage start. `vectors-4.json` holds the `/4` cases (SH §12): `/3` with no deal left out
for want of a witness time. `vectors-5.json` holds the `/5` cases (SH §14): `/4` counting every
deal in the window, shop purchases paid up front included, in a `shop_preauth` tally.
`vectors-6.json` holds the `/6` cases (SH §15): `/5` with the counts by kind, from each row's
`kind` and `stated_by`, each dispute's `row_kind` and each deal's `returns`.
`vectors-7.json` holds the `/7` cases (SH §16): `/6` with each dispute's `finality`, and each ruled
outcome counted as provisional or final.
`vectors-8.json` holds the `/8` cases (SH §17): `/7` with each dispute's `answer` and each deal's
`forums`, and the two seller tallies `unanswered` and `agreed_forums`.

## Derivation

`python/scripts/generate_standard_history_v0_vectors.py` writes every card and every expected
property by hand from SH §4 to §6. It imports no implementation. Each case gives the card and what
a verifier may hold beside it:

| Input | What it is | Needed by |
|---|---|---|
| `card` | the card, as a JSON value | every property |
| `policy` | the policy's two members (SH §5.1): `digest` and `window` | `window_from_policy` |
| `as_of` | the anchor's digest and time, and the stream's first checkpoint time; in `vectors-3.json` to `vectors-7.json` also `coverage_start_time`, the time of the shelf log's coverage start (SH §11.5) | `as_of`, `counts_recompute` |
| `deals` | every deal entry (SH §5.2; under `/3` to `/5`, §11.2, with each row's result and its `disputes` as of the anchor's time, SH §11.1) the stream holds at the anchor, given only when coverage is shown and no payload member the mapping reads is withheld (SH §6 "Handing the material"; a vector cannot carry the proof, so `deals` stands for a complete handover) | `counts_recompute` |
| `derivation` | in `vectors-2.json` to `vectors-7.json` only: the token the request named, which the card is checked under (SH §6) | every property |

`counts_recompute` recomputes over the card's own `window`, so it needs the anchor and the deal entries but not the policy. A case without an input expects `NOT_CHECKED` for each property that needs it. `expected` gives
all six properties, whether the card is a standard card (SH §6), and the properties that `FAIL`.

The deal entries are abstract (SH §5.2): no record format is fixed here. Every digest is a label
digest, SHA-256 of a text string, for these vectors only.

## The cases

Positive: a person's card with a 3-month window, checked with every input, with the deal entries
left out, without the policy (the counts still recompute), and with nothing beside it; a node's card with window everything over the same deals;
the month-end clamp of SH §5.1; a window with no deal in it (`of` 0 recomputes `PASS` over complete coverage); and a window across a year end with
a sub-unit deal (a negative decade) and a zero amount (the band whose decade is null); and the decade of 1 msat, 1 sat, 250 sat and 1 BTC over Lightning and of
1 cent of USDC; and a window that starts before year 1.

Negative, each failing the properties its `expected.fails` lists: `percentage-fraction`,
`percentage-member`, `count-without-denominator`, `tallies-disagree`, `counted-shop-purchase`,
`window-not-in-policy` (the counts differ over the card's own window too), `window-not-in-policy-counts-match` (only `window_from_policy` fails), `counterparty-member`, `since-day`, `since-non-ascii-digits`,
`bands-unsorted`, `band-duplicate`, `band-empty`, `currency-free-text`, `node-person-class`,
`node-class-free-text`, `window-all-false`,
`class-missing-over`, `dispute-forum-total` and `other-anchor`.

In `vectors-2.json`, positive: `unpriced-counted` (two counted deals without an amount, one held
and one undecided: every total counts them, `unpriced` is 2 of 2, no band counts them, an unpriced
shop purchase is only `not_counted`, and an unpriced deal before the window counts nowhere), the same card without the deal entries (`unpriced-without-deals`) and with nothing
beside it (`unpriced-card-only`), and a `/2` card whose every deal has an amount
(`unpriced-none`). Negative: `unpriced-left-out`, `unpriced-in-band`, `unpriced-outside-outcomes`,
`v2-without-unpriced`, `unpriced-with-currency`, `v1-card-for-v2-request`,
`v2-card-for-v1-request` and `v1-card-with-unpriced`.

In `vectors-3.json`, positive: `outcomes-from-rows` (every outcome; a final unmet row beside a row
in dispute, counted `did_not_hold`; an unmet row still in its contest window beside a row waiting on
a statement of not met, counted `undecided`; a ruling the holder did not honour, counted
`did_not_hold` before `undecided` and counted in `not_honoured`; a row not reached, counted
`undecided`, and one beside an unmet row, which stays `did_not_hold`; a deal where only the
counterparty failed, counted `held`; a remedy made without a ruling, counted remedied; a deal left
out for want of a witness time and a shop purchase that also carries `left_out`, `not_counted` under
one reason each; two unpriced deals and a zero amount), `quiet-deals-later-anchor` (the same deals
at a later anchor with no new fact: one moves from `undecided` to `held`), and the first card
without the deal entries (`outcomes-without-shelf`) and with nothing beside it
(`outcomes-card-only`). Negative: `outcome-not-first`, `dispute-hides-unmet`, `ruling-not-honoured-undecided`,
`other-side-did-not-hold`, `not-reached-left-out`, `not-reached-hides-unmet`, `left-out-counted`,
`local-times-dropped`, `refund-not-remedied`, `not-honoured-uncounted`,
`not-honoured-not-did-not-hold`, `remedied-and-not-honoured`, `remedied-not-did-not-hold`,
`not-counted-wrong-reason`,
`not-counted-not-the-window`, `outcomes-five-lines`, `band-five-lines`, `no-coverage-start`,
`coverage-start-before-since`, `coverage-start-other-month`, `anchor-before-coverage-start`,
`v2-card-for-v3-request` and `v3-card-for-v2-request`. A `/3` deal
entry carries row results, not the row statements and dates they are computed from: the rule that
computes them is EBL's (SH-11), whose own vectors test it.

In `vectors-4.json`, positive: `no-witness-time-counted` (`/3`'s shelf at the first anchor with
three deals that carry `no_witness_time`, each counted and in `local_times`: deal-311, whose
agreement names a witness and whose records hold no time from it, deal-315, whose agreement names no
witness, and deal-316, an agreement followed by silence whose rows hold no statement and are not
local; the shop purchase alone not counted), the same card without the deal entries
(`no-witness-time-without-shelf`) and with nothing beside it (`no-witness-time-card-only`).
Negative: `no-witness-time-left-out` and `silent-deal-not-local` (`counts_recompute`),
`not-counted-member`, `v3-card-for-v4-request` and `v4-card-for-v3-request` (`card_form`).

In `vectors-5.json`, positive: `shop-purchases-counted` (`/4`'s shelf and deal-317, so two shop
purchases paid up front, each counted and both in `shop_preauth`: deal-312, held, with a dispute
the shop raised, and deal-317, undecided because the shop's row is in dispute, with an open dispute
the holder raised through the payment rail), the same card without the deal entries
(`shop-purchases-without-shelf`) and with nothing beside it (`shop-purchases-card-only`).
Negative: `shop-purchases-dropped`, `shop-dispute-dropped` and `shop-preauth-uncounted`
(`counts_recompute`); `shop-purchases-not-counted`, `shop-preauth-not-the-counted` and
`shop-preauth-and-class-missing` (`denominator`); `v4-card-for-v5-request` and
`v5-card-for-v4-request` (`card_form`).

In `vectors-6.json`, positive: `counts-by-kind` (`/5`'s shelf with row kinds, and deal-600 to
deal-606: returns recorded by both sides, by the buyer alone and by the seller alone, pairs named
by `answers` (SH §15.1), a return and a receipt that name neither (one `buyer_only`, one
`seller_only`), a return the seller never received before a named pair, returns of a deal
agreed before the window, a kind-less delivery row, condition claims and the holder's deliveries
in every class), the same card without the deal entries (`counts-by-kind-without-shelf`) and with
nothing beside it (`counts-by-kind-card-only`), `return-without-time` (a return whose records hold
no time: in the window, and its deal not put in `local_times`), and on the seller's card (SH §15.2's
order) `seller-card-return-order` (a pair, the seller's lone receipt, then the buyer's lone return) and
`seller-card-crossed-receipts` (two pairs in the order the seller receipted them). Negative: `receipt-counted-as-return`,
`receipts-on-second-return`, `unnamed-pair-counted-once`, `paired-by-position`, `seller-only-used-both`,
`kindless-delivery-counted` and `seller-only-confirmed` (`counts_recompute`);
`returns-not-partitioned`, `used-and-differs-above-both` and `raised-disputes-without-of` (the raised disputes' `of` left out; `denominator`);
`v5-card-for-v6-request` and `v6-card-for-v5-request` (`card_form`).

In `vectors-7.json`, positive: `provisional-and-final` (`/6`'s shelf with each dispute's `finality`: a
ruling past its challenge window unchallenged is final, one still inside `challenge_by` or challenged
and undecided is provisional, open ones are not split; the holder's one lost condition claim is still
provisional, so `condition_claims.lost` is 0), the same card without the deal entries
(`provisional-and-final-without-shelf`) and with nothing beside it (`provisional-and-final-card-only`),
`loss-final` (the loss is final: `against_final` and `lost` 1) and `split-no-finding-withdrawn`.
Negative: `provisional-counted-final` and `final-loss-not-counted-lost` (`counts_recompute`);
`by-outcome-not-partitioned` and `lost-above-against-final` (`denominator`); `by-outcome-with-v6-parts`, `v6-card-for-v7-request`
and `v7-card-for-v6-request` (`card_form`). A `finality` that is missing, unknown or at odds with
the outcome is the caller's error, not a vector: the Go and Python tests refuse it.

In `vectors-8.json`, positive: `seller-tallies` (`/7`'s shelf with each dispute's `answer` and each
deal's `forums`: of the two disputes received on the holder's sales one is unanswered as of the card's
time with its response window passed, the disputes received on its purchases are in no part, and of
its ten sales three name no forum and two name two classes), the same card without the deal entries
(`seller-tallies-without-shelf`) and with nothing beside it (`seller-tallies-card-only`),
`answered-late` (an answer after the window but before the card's time is an answer),
`waiting-within-window` (no answer yet, the window still open), `withdrawn-within-window` (in
neither part), `withdrawn-after-window` (withdrawn after the window passed unanswered: in `count`),
`withdrawn-after-answer` (answered), `buyer-only` (a holder that only bought: both tallies empty) and
`one-sale-several-disputes` (a sale with a dispute the holder raised and two it received: each
received dispute counts, the raised one does not). Negative: `bought-dispute-counted`,
`unanswered-counted-answered`, `bought-forum-counted`, `forum-classes-counted-once`,
`raised-dispute-counted`, `disputes-counted-per-sale`, `waiting-counted-unanswered`,
`withdrawn-counted` and `withdrawn-late-left-out` (`counts_recompute`); `forum-classes-below-named`, `forum-class-above-named`,
`agreed-forums-not-provided`, `unanswered-above-of`, `unanswered-above-received`,
`unanswered-without-provided` and `unanswered-parts-above-of` (`denominator`);
`agreed-forums-without-none`, `v7-card-for-v8-request` and `v8-card-for-v7-request` (`card_form`). A
`forums` or `answer` that is missing or malformed, `withdrawn` on a dispute not withdrawn, or
`waiting` on a withdrawn dispute, is the
caller's error, not a vector: the Go, Python and Rust tests refuse it.

`finality-7.json` holds the cases of SH §16.1 (a ruling's mark, `challenge_by`, its challenges and their
decision, and the card's time, giving `provisional` or `final`), which the Go function `Finality`
and the Python function `finality` run.

## Gates

- `python/tests/test_standard_history_v0_vectors.py` runs every case through the Python
  reference, `agent_action_capsule.standard_history`, rebuilds each fully checked standard card
  from its inputs with `derive_card`, runs defective evaluators that must each disagree with a
  case, checks that a `/1` card cannot be built over an unpriced deal, that every pair of row
  results falls in exactly one `/3` line, that a `/4` or `/5` entry refuses `left_out` and carries `no_witness_time` only as `true`, that the `/5` shelf counted under `/4` leaves the shop purchases and their disputes out, and regenerates the directory twice, byte-identical.
- `go/standardhistory` runs every case through the Go package and rebuilds the same cards with
  `Derive`.

This README is the only hand-written file in the directory.
