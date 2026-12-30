# Pinned bytes for `deal_halves.go` (actionstate#4054, group 1)

These files pin the exact canonical JSON, digests, openings, `why` messages,
and error responses produced by the three store-reading functions in
`deal/go/internal/deal/deal_halves.go`:

| File | Function | Cases |
|---|---|---:|
| `own_deal_half.json` | `(*dealSession).ownDealHalf` | 17 |
| `peer_copy.json` | `(*dealSession).peerCopy` | 19 |
| `close_openings.json` | `(*dealSession).closeOpenings` | 17 |

## Source release

Every expected byte in this directory was produced from the released Go module
tag **`deal/go/v0.51.0`** (commit `a51112d7699be52786cfd5ba34307b49560dd3b0`),
using synthetic keys derived from fixed 32-byte seeds, a fixed synthetic store
secret, fixed timestamps, and fixed field-opening nonces. No real key and no
settlement preimage appears anywhere in these files.

`evidencebook.Book.AppendCapsule` (`capsule-evidence/go/store/commitment.go`)
draws field-commitment nonces directly from `crypto/rand` in Go map iteration
order, so `pinned_halves_test.go` stages each synthetic book record with fixed
nonces into `originals` and `book_records` and reopens the book through
`evidencebook.Shelf.Open` (which verifies every record and commits it to CLL)
before exercising the three store-reading functions.

Two cases of `peer_copy.json`, `refuse_missing_key_id` and `refuse_numeric_key_id`,
are not that release's bytes: `peerCopy` now refuses a response row whose `key_id` is
not a string (actionstate#4054).

## Re-generating from `deal/go/v0.51.0`

```bash
tmp=$(mktemp -d)
mkdir -p "$tmp/src" "$tmp/out"
git archive deal/go/v0.51.0 | tar -x -C "$tmp/src"
cp deal/go/internal/deal/pinned_halves_test.go "$tmp/src/deal/go/internal/deal/"
(cd "$tmp/src/deal/go" && PINNED_HALVES_OUT="$tmp/out" go test -count=1 -run '^TestPinnedHalves' ./internal/deal) || true
ls -la "$tmp/out"
```

Normal `go test` runs read these files only and never overwrite them
(`PINNED_HALVES_OUT` refuses to target `testdata/pinned/halves`).
