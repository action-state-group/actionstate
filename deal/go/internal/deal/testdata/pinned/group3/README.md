# Pinned bytes for Group 3 (`actionstate#4054`)

These files pin the exact canonical JSON, digests, and refusal texts produced
or read by the six Group 3 files in `deal/go/internal/deal/`:

| Expected file | Source file | Test file |
|---|---|---|
| `v1_check.json` | `deal_v1_check.go` | `pinned_v1_check_test.go` |
| `v1_ruling_check.json` | `deal_v1_ruling_check.go` | `pinned_v1_ruling_check_test.go` |
| `countersign.json` | `deal_countersign.go` | `pinned_countersign_test.go` |
| `v1_countersign.json` | `deal_v1_countersign.go` | `pinned_v1_countersign_test.go` |
| `v1_receive.json` | `deal_v1_receive.go` | `pinned_v1_receive_test.go` |
| `share_received.json` | `deal_share_received.go` | `pinned_share_received_test.go` |

`countersign_directory.json` is a static synthetic countersigner directory
(RFC 2606 names and keys derived from fixed 32-byte seeds) read by
`pinned_countersign_test.go` and `pinned_v1_countersign_test.go` without
network access.

## Source release

Every expected byte in this directory was generated from the released Go module
tag **`deal/go/v0.51.0`** (commit `a51112d7699be52786cfd5ba34307b49560dd3b0`),
using synthetic keys from fixed 32-byte seeds, fixed timestamps, fixed nonces,
and fixed deterministic `io.Reader` streams passed into `ShelfConfig.Random`
and `dealapi.Config.Random`. No real key, no network, no wall clock, and no
patched package function is used.

## Re-generating from `deal/go/v0.51.0`

```bash
tmp=$(mktemp -d)
mkdir -p "$tmp/src" "$tmp/out"
git archive deal/go/v0.51.0 | tar -x -C "$tmp/src"
cp deal/go/internal/deal/pinned_group3_helpers_test.go \
   deal/go/internal/deal/pinned_v1_check_test.go \
   deal/go/internal/deal/pinned_v1_ruling_check_test.go \
   deal/go/internal/deal/pinned_countersign_test.go \
   deal/go/internal/deal/pinned_v1_countersign_test.go \
   deal/go/internal/deal/pinned_v1_receive_test.go \
   deal/go/internal/deal/pinned_share_received_test.go \
   "$tmp/src/deal/go/internal/deal/"
mkdir -p "$tmp/src/deal/go/internal/deal/testdata/pinned/group3"
cp deal/go/internal/deal/testdata/pinned/group3/countersign_directory.json \
   "$tmp/src/deal/go/internal/deal/testdata/pinned/group3/"
(cd "$tmp/src/deal/go" && PINNED_GROUP3_OUT="$tmp/out" go test -count=1 -run '^TestPinned(V1Check|V1RulingCheck|Countersign|V1Countersign|V1Receive|ShareReceived)$' ./internal/deal)
ls -la "$tmp/out"
```

Normal `go test` runs read these files only and never overwrite them
(`PINNED_GROUP3_OUT` refuses to target `testdata/pinned/group3`).
