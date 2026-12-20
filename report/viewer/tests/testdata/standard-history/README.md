# History card (standard_history/1) fixtures

The `v5-*`, `neg-v5-*` and `deal-store-v5-own` fixtures are the `standard_history/5` ones and the `v6-*` and `neg-v6-*` ones are the `standard_history/6` ones, each cut as its section below says; the rest of this part is about the `/1` fixtures.

Every `*.bundle.json` here (the `/1` ones) was written by a real capsulectl, built from
capsule-cli `f19729c15c88e8eba5e11cf62954c99cdc0f25d2` (main), by
`examples/standard-history/cut_fixtures.sh` on a scratch profile, and
`verify/<name>.json` is what `capsulectl verify --bundle` printed for it:
every file is VALID. `cut.json` names the holder's keys and the two commits. Its `evidencebook` member names the capsule-evidencebook that `cut_fixtures.sh` installed for the reference when these were cut (`cut-v6.json` names the current one) (`evidencebook.standard_history`, `evidencebook.sh`): its `cases.py` output is byte-equal to the committed `cases.json` (cases, cards and blocks, which AAC's reference at `aac_commit` first produced), and a cut with it into a scratch directory gave 16 VALID bundles that read with the same visible fields (#1452). These bundles are not re-signed, so their keys are the ones `cut.json` names.

Each bundle's root record carries one card as its `agent_input` (the payload
`capsulectl seal` takes) and an `x-standard-history/v0` block in its
extensions with what a receiver holds beside the card: `policy` {digest,
window} and `as_of` {anchor, anchor_time, first_checkpoint_time}. A block that
also carries `deals` (SH §5.2's deal entries) is the holder's own copy, named
`*-own`; no other file carries deal entries.

`cases.json` is what `examples/standard-history/cases.py` wrote with
agent-action-capsule's Python reference at `1037a1cf7f16bc48de3ed28efe6dfb7ef7908bb4`
(for the cases up to `neg-window-not-in-policy`; the `/5` cases below need AAC go/v0.26.0, whose `check_card`
takes the token, and cases.py run with that revision writes the same earlier cases):
each case's card, block, and the properties and standard verdict the reference
`check_card` reports for them. The cards are AAC's vectors, except
`two-currencies-own` (USD and EUR in one decade) and `all-undecided-own`,
derived with the reference `derive_card` from entries cases.py writes.
The negatives (`neg-*`) are cards the holder signed that are not standard
cards. AAC's `percentage-fraction` is not among them: capsulectl seals no
float, so that card is tested only as a vector.

`aac/vectors.json` is a byte copy of evidencebook's `testdata/standard-history-v0/vectors.json` at `053b7f3bbd1da720a3042e008ec09b8302f494cf` (sha256
`b1fbc5de68e69dee59f4da522f9dbe78e0d76ba57ef09e113f44aab6c9637bfc`, as its `manifest.json` names it; the same file as `vectors/standard-history-v0/vectors.json`). It replaces agent-action-capsule's copy at `1037a1c`, which counted a /1 card over the policy's window. js-tests run every vector through the module's
check. Every digest in it is a label digest, for those vectors only.

## standard_history/5 (capsule-viewer#372)

A `/5` card (agent-action-capsule `spec/standard-history-v0.md` §14, go/v0.26.0) counts every deal in its window, a
shop purchase paid up front included, and says how many counted deals were one in the top-level `shop_preauth`
`{of, count}`; `in_window.not_counted` is 0 on every `/5` card.

- `aac/vectors-5.json` is a byte copy of agent-action-capsule's `vectors/standard-history-v0/vectors-5.json` at
  go/v0.26.0 (sha256 `1046f4b2deb3a91baa0f76bf378b537e5b2e56aeece66c0843bf669c5db60e79`). `cases.py` reads it, and
  `js-tests/standard_history_5_card.test.js` and `ts/test/history-view-module-parity.test.ts` run every vector.
- `v5-shop-counted-shared`, `v5-shop-counted-own` and `neg-v5-shop-not-counted-own` are cases of `cases.py` built from
  those vectors. They were sealed by `cut_fixtures.sh` on a scratch profile, in a copy of this directory, with
  capsule-cli `034dc8fb77895b970dc91e3ef63a0c023ba6db59` and AAC go/v0.26.0 (`cut-v5.json` names the holder's keys and
  the commits); the older bundles above were not re-cut, so their keys are `cut.json`'s. `cases.json` is
  `cases.py`'s output at AAC go/v0.26.0, and the cases before these are unchanged.
- `deal-store-v5-own.bundle.json` is the file a real capsulectl deal store wrote for
  `deal standard-history card --derivation standard_history/5` (evidencebook `f85485fd`, PR 1348), unedited: a
  node's own copy with one deal counted and marked `shop_preauth` (`shop_preauth` 1 of 1). At that commit no real
  v1 record carries SH §7's class (`counterparty_kind` is null in every real status value,
  `deal_standard_history3.go:176-181`), so the cut sets it with the test hook evidencebook's own `/5` test uses;
  `examples/standard-history/cut_deal_store_v5.go.txt` is that cut. Once evidencebook#1349 (a real v1 `counterparty_kind`) lands, recut it from a real store, with no hook. `verify/deal-store-v5-own.json` is
  `capsulectl verify --bundle` on it (VALID). It is not a case of `cases.json`: `js-tests/standard_history_card.test.js`
  draws it through the script as `module_slot` bundles it and keeps its goldens at 390 and 1280 px.

## standard_history/6 (capsule-viewer#1561, #1569)

A `/6` card (evidencebook `spec/standard-history-v0.md` §15) adds the by-kind tallies `returns`, `condition_claims`,
`deliveries` and `kind_not_stated`.

- `v6-counts-by-kind-shared`, `v6-counts-by-kind-own` and `neg-v6-receipt-counted-as-return-own` (a `receipt-counted-as-return` card, which fails `counts_recompute`) are cases of `cases.py` built from evidencebook's vectors
  `counts-by-kind` and `receipt-counted-as-return` (`vectors/standard-history-v0/vectors-6.json`). They were sealed by `cut_fixtures.sh` with a real
  capsulectl, built from capsule-cli `8e28971599bba5e141d8d1c3495a86a1a16826cb` (main), and the reference at
  evidencebook `40925ac0a05b43cb1061575cf6d9ec7151b8a207` (main, which holds `standard_history/6`); `cut-v6.json` names the
  holder's keys and both commits. All three are VALID (`verify/<name>.json`). The cut ran with `CUT_OUT` set to a scratch
  directory, and only these three bundles, their verify files and the three new `cases.json` entries were copied here, so
  the older bundles, `cut.json` and the earlier `cases.json` entries are byte-identical to what they were.
- Every `/6` test and baseline reads them: `js-tests/standard_history_6_card.test.js`, `ts/test/history-view-card-v6.test.ts`,
  the `card-theirs-v6` page of `vectors/history-view/cases.json` (`make_cards.py` takes the bundle's canonical text and
  `capsulectl`'s recorded answer, which says no witness receipt is in it) and both `/6` visual pages. Tests that edit
  the card do it in memory, so the record is then not re-sealed.
