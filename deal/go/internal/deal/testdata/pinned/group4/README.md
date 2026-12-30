# Pinned fixed-byte expected files — Group 4 (issue #4054)

These files pin the exact canonical JSON (RFC 8785 JCS, after rejecting trailing JSON tokens and duplicate object keys), SHA-256 digests, stored database rows, sealed book records, written files, and refusal texts for eight files in `deal/go/internal/deal`:

1. `deal_v1_settle.go` and `deal_v1_settlement.go`
2. `deal_settlement.go`, `deal_settlement_amount.go`, and `deal_settlement_lightning.go`
3. `deal_cadence.go`
4. `deal_v1_merchant_order.go` and `deal_payload_hash.go`

## Expected files and sources

### Pinned from released tag `deal/go/v0.51.0` (`a51112d7699be52786cfd5ba34307b49560dd3b0`)

Generated twice from clean `git archive deal/go/v0.51.0` trees (verified byte-identical between runs) and checked verbatim against `main`:

- `v1_settle.json` — `TestPinnedV1Settle` (`deal_v1_settle.go`)
- `v1_settlement.json` — `TestPinnedV1Settlement` (`deal_v1_settlement.go`)
- `settlement.json` — `TestPinnedSettlement` (`deal_settlement.go`)
- `settlement_amount.json` — `TestPinnedSettlementAmount` (`deal_settlement_amount.go`)
- `settlement_lightning.json` — `TestPinnedSettlementLightning` (`deal_settlement_lightning.go`)
- `cadence.json` — `TestPinnedCadence` (`deal_cadence.go`)
- `v1_merchant_order.json` — `TestPinnedV1MerchantOrder` (`deal_v1_merchant_order.go`)
- `payload_hash.json` — `TestPinnedPayloadHash` (`deal_payload_hash.go`)

### Pinned from `main` (`25121742a1c4ba02c0cc74907da4a689d242886a`) — three authorized post-`v0.51.0` changes

Three intentional behavior/copy changes landed on `main` after `deal/go/v0.51.0` across these eight files. Each is isolated in its own test file and expected file, written only when `PINNED_GROUP4_MAIN_OUT` is set so regenerating the `v0.51.0` files never overwrites them:

- `cadence_witness_sees_main.json` — `TestPinnedCadenceWitnessSeesMain`: pins `dealWitnessSees` and `dealWitnessSeesNow` in `deal_cadence.go` updated in PR `#4116` (`fca8fd5cc`).
- `v1_settle_test_payment_main.json` — `TestPinnedV1SettleTestPaymentMain`: pins the extra `"next"` sentence emitted by `dealSession.settleSent` (`deal_v1_settle.go`) when `res.Test` is true (`test_payment: "yes"`), added in PR `#4207` / `#4161` (`de9791298`).
- `v1_settle_account_ref_main.json` — `TestPinnedV1SettleAccountRefMain`: pins the two account-in-`payment_ref` refusal texts (`settle_sent_account_in_inherited_check_ref_refused` and `payee_rerun_account_refused_by_write_push`) in `deal_v1_settle.go`, updated in PR `#4276` (`a84289854`).

## Regenerating expected files

During normal `go test` runs (with `PINNED_GROUP4_OUT` and `PINNED_GROUP4_MAIN_OUT` unset), the tests only read the committed expected files under `testdata/pinned/group4/` and never write them. Regenerating expected files is a separate command that sets `PINNED_GROUP4_OUT` (or `PINNED_GROUP4_MAIN_OUT`) to a separate output directory (refusing `testdata/pinned/group4/` itself), after which the generated files are copied into place explicitly.

To regenerate the eight `deal/go/v0.51.0` expected files from the tag archive:

```sh
mkdir -p /tmp/deal-v0510 /tmp/pg4-out
git archive deal/go/v0.51.0 | tar -x -C /tmp/deal-v0510
cp deal/go/internal/deal/pinned_group4_helpers_test.go \
   deal/go/internal/deal/pinned_v1_settle_test.go \
   deal/go/internal/deal/pinned_v1_settlement_test.go \
   deal/go/internal/deal/pinned_settlement_test.go \
   deal/go/internal/deal/pinned_settlement_amount_test.go \
   deal/go/internal/deal/pinned_settlement_lightning_test.go \
   deal/go/internal/deal/pinned_cadence_test.go \
   deal/go/internal/deal/pinned_v1_merchant_order_test.go \
   deal/go/internal/deal/pinned_payload_hash_test.go \
   /tmp/deal-v0510/deal/go/internal/deal/
(cd /tmp/deal-v0510/deal/go && PINNED_GROUP4_OUT=/tmp/pg4-out \
  go test -count=1 -run '^TestPinned(V1Settle|V1Settlement|Settlement|SettlementAmount|SettlementLightning|Cadence|V1MerchantOrder|PayloadHash)$' ./internal/deal)
cp /tmp/pg4-out/*.json deal/go/internal/deal/testdata/pinned/group4/
```

To regenerate the three authorized `main`-pinned files:

```sh
mkdir -p /tmp/pg4-main-out
(cd deal/go && PINNED_GROUP4_MAIN_OUT=/tmp/pg4-main-out \
  go test -count=1 -run '^TestPinned(CadenceWitnessSeesMain|V1SettleTestPaymentMain|V1SettleAccountRefMain)$' ./internal/deal)
cp /tmp/pg4-main-out/*.json deal/go/internal/deal/testdata/pinned/group4/
```

## Synthetic data, randomness, and wall-clock notes

- All keys, node IDs, payment hashes, and Lightning preimages are synthetic test values derived deterministically via `testing/cryptotest.SetGlobalRandom` and fixed SHA-256 seeds. No real key or real settlement preimage appears anywhere.
- No package function or package variable is patched (`nomonkeypatch` clean) and no external network request is made. Witness-delivery and scheduled-send tests in `TestPinnedCadence` run against an in-process loopback `httptest.NewTLSServer` trusted via `SSL_CERT_FILE` in a child test process (`TestPinnedCadenceWitnessHelper`), returning deterministic offline COSE_Sign1 receipts with the loopback origin normalized to `https://127.0.0.1:<port>`.
- Values that read the wall clock (`cli.Clock()` / `dealDeliverNow()`) without an injectable parameter are checked for exact UTC RFC3339 format AND tight call-time window bounds (`[before, after]` or `[before+interval, after+interval]`, or exact equality with the prior tick's `due` on `not_due`) before normalizing in the expected JSON so runs are deterministic across time and timezones:
  1. `deal_v1_settlement.go` (`runV1Settlement`): `as_of` — validated as UTC RFC3339 within `[before, after]`, normalized to `<wall-clock-rfc3339>`.
  2. `deal_settlement.go` (`settlementNoteEvent` when `--observed-at` is omitted): `observed_at` — validated as UTC RFC3339 within `[before, after]`, normalized to `<wall-clock-rfc3339>` (explicit `--observed-at` cases are exact fixed bytes).
  3. `deal_v1_settle.go` (`cashNotRecorded`): local past-date phrase — validated against an independent `"on " + local.Format("Jan 2, 2006") + " at " + local.Format("15:04")` computation (never calling `cashWhen`), then normalized to `<local-cash-when>`.
  4. `deal_v1_settle.go` via CLI (`dealSettleCommand` -> `runDeal` -> `dealStore` -> `Now: cli.Clock()`): `sent` and `digest` in `cli_end_to_end` are cross-checked against the exact SQLite `deal_v1_events.record_digest`, `deal_v1_sends.leg_digest`, and `xdealv1.VerifyBook` record digest of the written `--out` file (with `observed_at` validated within `[before, after]`) before normalizing to `<wall-clock-digest>` (all direct `dealSession.settle` cases inject fixed `Now` via `dealapi.Config` and pin exact bytes and digests).
  5. `deal_cadence.go` (`s.tick` and `dealTickCommand` for `due`, `shCutFile.At`, and `deal_scheduled_send.at`; `deliverCadence` reads `dealDeliverNow()` for pending-row due times and budget deadlines, while `stalenessLine` takes `now` as an explicit parameter): `due`, `shCutFile.At`, and `deal_scheduled_send.at` are validated within their call-time windows (and `not_due` / `quietTick` `due` for exact equality with the prior tick's `due`) before normalizing `due` to `<wall-clock-rfc3339>`. The multi-tick sleep loop inside `dealTickCommand` (`dealSleep`) is not exercised without waiting wall-clock minutes or patching package variables.

## Findings observed on `deal/go/v0.51.0` (and `main`, pinned as-is)

- In `deal_v1_settle.go` (`settlePayee`), sealing a Lightning preimage proof (`--preimage-file`) calls `s.v1Step(in.dealID, events, ev, false)` -> `buildDealRecord` (`deal_profile.go:1001`), which indexes `events[0].Digest` and panics (`index out of range [0] with length 0`) if the seller has not sealed an opening/intent step in its journal first (actionstate#4258; since fixed: `settlePayee` refuses before sealing and names the missing step).
