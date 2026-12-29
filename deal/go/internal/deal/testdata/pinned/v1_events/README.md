# Pinned bytes for `deal_v1_events.go` (actionstate#4054, group 2)

These files pin the exact canonical JSON, digests, and error responses produced
or read by `deal/go/internal/deal/deal_v1_events.go`:

| File | Scope |
|---|---|
| `pure.json` | `v1NoteRefusal`, `v1EventID`, `digestBytesHex`, `v1EventsOf`, `stepsMovedError`, `afterRecord`, `afterRecordStep`, `sellerMember`, `v1OpeningSeller`, `dealTermsOf` |
| `v1_record.json` | `(*dealSession).v1Record` across all 11 journal record types (plus opening-ref rewrite, `payment_ref`, `received_history`, `rules_input`, `seller`, `ordered_representations` stripping, and 5 refusal paths) |
| `store_ops.json` | `v1Step`, `v1LocalStep`, `sealV1Step`, `sealV1`, `storeV1`, `v1Events`, `v1StoredEvents`, `useV1Note`, `openV1` (refusal paths), `v1MemorySteps`, `unsentOfferDeal`, `markDealUnsent`, `v1UnsentDeals` |

## Source release

Every expected byte in this directory was generated from the released Go module
tag **`deal/go/v0.51.0`** (commit `a51112d7699be52786cfd5ba34307b49560dd3b0`),
using synthetic keys from fixed 32-byte seeds, fixed timestamps, fixed nonces,
and fixed deterministic `io.Reader` streams passed into `ShelfConfig.Random`
and `dealapi.Config.Random`. No real key, no network, no wall clock, and no
patched package function is used.

## Unpinnable without changing product code

1. **`(*dealSession).v1Record` `Nonce` for `check`, `verdict`, and `approval`** (`deal_v1_events.go:357`): calls `xdealv1.NewNonce()` (`deal/go/dealprofile/xdealv1/nonce.go:16-18`), which reads directly from `crypto/rand.Read`. `v1_record.json` pins `RecordType`, `Block`, and `Body` byte-for-byte for these three types and asserts `Nonce` format (64 lowercase hex).
2. **`(*dealSession).v1BuildStep` -> `s.fixStep` (`deal_v1_events.go:163`, `deal.go:937`) for events with committed texts** (`open`, `intent`, `message`, `claim`, `approval`, text-bearing `evidence`/`agent_move`/`disclosure`) — including the success path of `openV1`: `fixStep` draws per-text commitment nonces directly from `crypto/rand.Read`. Textless events (`change`, `counterparty_profile`, textless `evidence`, textless `act`) make 0 `crypto/rand` calls and overwrite `At` from `StepFacts.At` / caller `at`, so they are pinned end-to-end through `v1Step`, `v1LocalStep`, `sealV1Step`, `sealV1`, and `storeV1`.

## Re-generating from `deal/go/v0.51.0`

```bash
tmp=$(mktemp -d)
mkdir -p "$tmp/src" "$tmp/out"
git archive deal/go/v0.51.0 | tar -x -C "$tmp/src"
cp deal/go/internal/deal/pinned_v1_events_test.go "$tmp/src/deal/go/internal/deal/"
(cd "$tmp/src/deal/go" && PINNED_V1_EVENTS_OUT="$tmp/out" go test -count=1 -run '^TestPinnedV1Events' ./internal/deal)
ls -la "$tmp/out"
```

Normal `go test` runs read these files only and never overwrite them
(`PINNED_V1_EVENTS_OUT` refuses to target `testdata/pinned/v1_events`).
