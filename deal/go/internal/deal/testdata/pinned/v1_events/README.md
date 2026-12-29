# Pinned bytes for `deal_v1_events.go` (actionstate#4054, group 2)

These files pin the exact canonical JSON, digests, and error responses produced
or read by `deal/go/internal/deal/deal_v1_events.go`:

| File | Scope |
|---|---|
| `pure.json` | `v1NoteRefusal`, `v1EventID`, `digestBytesHex`, `v1EventsOf`, `stepsMovedError`, `afterRecord`, `afterRecordStep`, `sellerMember`, `v1OpeningSeller`, `dealTermsOf` |
| `v1_record.json` | `(*dealSession).v1Record` across all 11 journal record types (plus opening-ref rewrite, `payment_ref`, `received_history`, `rules_input`, `seller`, `ordered_representations` stripping, and 5 refusal paths) |
| `v1_record_nonces.json` | `(*dealSession).v1Record` exact `Nonce` bytes for `check`, `verdict`, and `approval` (plus empty-nonce control for `intent`), seeded via `testing/cryptotest.SetGlobalRandom` |
| `store_ops.json` | `v1Step`, `v1LocalStep`, `sealV1Step`, `sealV1`, `storeV1`, `v1Events`, `v1StoredEvents`, `useV1Note`, `openV1` (initial refusal paths), `v1MemorySteps`, `unsentOfferDeal`, `markDealUnsent`, `v1UnsentDeals` |
| `open_v1.json` | `(*dealSession).openV1` and `(*dealSession).useV1Note(..., "intent", ...)` full success paths (buyer handover reset, seller handover preservation, default and pinned materiality, own/null-to/received offers, opening digest chain) and remaining refusal paths, seeded via `testing/cryptotest.SetGlobalRandom` |

## Source release

Every expected byte in this directory was generated from the released Go module
tag **`deal/go/v0.51.0`** (commit `a51112d7699be52786cfd5ba34307b49560dd3b0`),
using synthetic keys from fixed 32-byte seeds, fixed timestamps, fixed nonces,
fixed deterministic `io.Reader` streams passed into `ShelfConfig.Random` and
`dealapi.Config.Random`, and `testing/cryptotest.SetGlobalRandom` to seed
`crypto/rand` for `xdealv1.NewNonce` (`check`/`verdict`/`approval` record
nonces) and `fixStep` per-text commitment nonces (including `openV1` and
`useV1Note` with `intent`). No real key, no network, no wall clock, and no
patched package function is used. Nothing in `deal_v1_events.go` is unpinnable.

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
