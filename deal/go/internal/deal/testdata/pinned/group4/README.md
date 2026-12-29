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

### Pinned from `main` (`50346c74793f7b5e1a88efc86e0b5b79dc9317dd`) — two authorized post-`v0.51.0` changes

Two intentional behavior/copy changes landed on `main` after `deal/go/v0.51.0` (the only two commits touching any of the eight files between `deal/go/v0.51.0` and `50346c74793f7b5e1a88efc86e0b5b79dc9317dd`). Each is isolated in its own test file and expected file, written only when `PINNED_GROUP4_MAIN_OUT` is set so regenerating the `v0.51.0` files never overwrites them:

- `cadence_witness_sees_main.json` — `TestPinnedCadenceWitnessSeesMain`: pins `dealWitnessSees` and `dealWitnessSeesNow` in `deal_cadence.go` updated in PR `#4116` (`fca8fd5cc`).
- `v1_settle_test_payment_main.json` — `TestPinnedV1SettleTestPaymentMain`: pins the extra `"next"` sentence emitted by `dealSession.settleSent` (`deal_v1_settle.go`) when `res.Test` is true (`test_payment: "yes"`), added in PR `#4207` / `#4161` (`de9791298`).

## Regenerating expected files

Tests only read expected files during `go test`. Writing expected files is a separate command.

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

To regenerate the two authorized `main`-pinned files:

```sh
mkdir -p /tmp/pg4-main-out
(cd deal/go && PINNED_GROUP4_MAIN_OUT=/tmp/pg4-main-out \
  go test -count=1 -run '^TestPinned(CadenceWitnessSeesMain|V1SettleTestPaymentMain)$' ./internal/deal)
cp /tmp/pg4-main-out/*.json deal/go/internal/deal/testdata/pinned/group4/
```

## Synthetic data, randomness, and wall-clock notes

- All keys, node IDs, payment hashes, and Lightning preimages are synthetic test values derived deterministically via `testing/cryptotest.SetGlobalRandom` and fixed SHA-256 seeds. No real key or real settlement preimage appears anywhere.
- No package function variable is patched (`nomonkeypatch` clean) and no network request is made.
- Values that read the wall clock (`cli.Clock()` / `dealDeliverNow()`) without an injectable parameter are checked for exact format and normalized in the expected JSON so runs are deterministic across time and timezones:
  1. `deal_v1_settlement.go` (`runV1Settlement`): `as_of` — checked as UTC RFC3339 (`2006-01-02T15:04:05Z`), normalized to `<wall-clock-rfc3339>`.
  2. `deal_settlement.go` (`settlementNoteEvent` when `--observed-at` is omitted): `observed_at` — checked as UTC RFC3339, normalized to `<wall-clock-rfc3339>` (explicit `--observed-at` cases are exact fixed bytes).
  3. `deal_v1_settle.go` (`cashNotRecorded`): local time phrase via `cashWhen(w, at, cli.Clock())` — verified to contain the exact `cashWhen` value and normalized to `<local-cash-when>`.
  4. `deal_v1_settle.go` via CLI (`dealSettleCommand` -> `runDeal` -> `dealStore` -> `Now: cli.Clock()`): `sent` and `digest` fields in `cli_end_to_end` depend on wall-clock `at` — verified as 64 lowercase hex (`cli.Hex64`) and normalized to `<wall-clock-digest>` (all direct `dealSession.settle` cases inject fixed `Now` via `dealapi.Config` and pin exact bytes and digests).
  5. `deal_cadence.go` (`s.tick`, `deliverCadence`, `dealTickCommand`, `stalenessLine`): `due` timestamp from `cli.Clock()` — checked as UTC RFC3339 and normalized to `<wall-clock-rfc3339>`. Online witness-delivery branches inside `deliverCadence` (`dealDeliverWitness` HTTP requests) and the multi-tick sleep loop inside `dealTickCommand` (`dealSleep`) are not exercised offline without network or patching package variables.

## Findings observed on `deal/go/v0.51.0` (and `main`, pinned as-is)

- In `deal_v1_settle.go` (`settlePayee`), sealing a Lightning preimage proof (`--preimage-file`) calls `s.v1Step(in.dealID, events, ev, false)` -> `buildDealRecord` (`deal_profile.go:1001`), which indexes `events[0].Digest` and panics (`index out of range [0] with length 0`) if the seller has not sealed an opening/intent step in its journal first.
