# Pinned fixed-byte expected files — Group 5 (issue #4054)

These files pin the exact canonical JSON (RFC 8785 JCS, after rejecting trailing JSON tokens and duplicate object keys), SHA-256 digests, stored database rows, written files, and refusal texts for five files in `deal/go/internal/deal`:

1. `deal_verify_helpers.go`
2. `deal_verify_cadence.go`
3. `deal_verify_history.go`
4. `deal_verify_sale.go`
5. `deal_page_keys.go`

No other verification files (`deal_verify_reader.go`, `deal_verify_entry.go`, `deal_verify_names.go`, `deal_verify_report.go`, or the card files) are covered here. Where tests invoke `deal verify --bundle`, they pin only the exit status, refusal text, and the specific report members produced by these five files (`reader_witnesses`, `x-history-selection/v0`, `x-deal-sale/v0`), never the whole verify report.

## Expected files and sources

### Pinned from released tag `deal/go/v0.51.0` (`a51112d7699be52786cfd5ba34307b49560dd3b0`)

Generated twice from clean `git archive deal/go/v0.51.0` trees (verified byte-identical between runs) and checked verbatim against `main`:

- `verify_helpers.json` — `TestPinnedVerifyHelpers` (`deal_verify_helpers.go`)
- `verify_cadence.json` — `TestPinnedVerifyCadence` (`deal_verify_cadence.go`)
- `verify_history.json` — `TestPinnedVerifyHistory` (`deal_verify_history.go`)
- `verify_sale.json` — `TestPinnedVerifySale` (`deal_verify_sale.go`)
- `page_keys.json` — `TestPinnedPageKeys` (`deal_page_keys.go`)

### Pinned from `main` (`685b24dec1fccc839086ac2142e21a98f856e53e`) — one authorized post-`v0.51.0` change

One intentional behavior change landed on `main` after `deal/go/v0.51.0` across these five files (PR `#4048`, commit `013b24b87`): in `deal_verify_helpers.go`, `receiptsClaim` now parses checkpoints in the earlier claims form of draft -01 via `evidencebook.ParseSignedCheckpoint` and appends `"checkpoint_earlier_form"` to findings when the claim passes. This case is isolated in its own test file and expected file, written only when `PINNED_GROUP5_MAIN_OUT` is set so regenerating the `v0.51.0` files never overwrites it:

- `verify_helpers_earlier_form_main.json` — `TestPinnedVerifyHelpersEarlierFormMain` (`deal_verify_helpers.go`, PR `#4048` `013b24b87`)

## Regenerating expected files

Tests only read expected files during `go test`. Writing expected files is a separate command.

To regenerate the five `deal/go/v0.51.0` expected files from the tag archive:

```sh
mkdir -p /tmp/deal-v0510 /tmp/pg5-out
git archive deal/go/v0.51.0 | tar -x -C /tmp/deal-v0510
cp deal/go/internal/deal/pinned_group3_helpers_test.go \
   deal/go/internal/deal/pinned_group5_helpers_test.go \
   deal/go/internal/deal/pinned_verify_helpers_test.go \
   deal/go/internal/deal/pinned_verify_cadence_test.go \
   deal/go/internal/deal/pinned_verify_history_test.go \
   deal/go/internal/deal/pinned_verify_sale_test.go \
   deal/go/internal/deal/pinned_page_keys_test.go \
   /tmp/deal-v0510/deal/go/internal/deal/
(cd /tmp/deal-v0510/deal/go && PINNED_GROUP5_OUT=/tmp/pg5-out \
  go test -count=1 -run '^TestPinned(VerifyHelpers|VerifyCadence|VerifyHistory|VerifySale|PageKeys)$' ./internal/deal)
cp /tmp/pg5-out/*.json deal/go/internal/deal/testdata/pinned/group5/
```

To regenerate the one authorized `main`-pinned file:

```sh
mkdir -p /tmp/pg5-main-out
(cd deal/go && PINNED_GROUP5_MAIN_OUT=/tmp/pg5-main-out \
  go test -count=1 -run '^TestPinnedVerifyHelpersEarlierFormMain$' ./internal/deal)
cp /tmp/pg5-main-out/*.json deal/go/internal/deal/testdata/pinned/group5/
```

## Synthetic data, randomness, and determinism notes

- All keys (Ed25519, ML-DSA-65, ML-DSA-87), witness receipts, checkpoints, deal IDs, sale IDs, and bundles are synthetic test values derived deterministically via `testing/cryptotest.SetGlobalRandom` and fixed SHA-256 seeds. No real key or real settlement preimage appears anywhere.
- No package function variable is patched (`nomonkeypatch` clean) and no network request is made.
- In `pg5AssembleDeterministicBundle`, input bundles cut checkpoints via `checkpoint.NewRunner` with `checkpoint.NewEd25519Signer` and explicit `mmr.LeafFormatCLL02` so the input bundles fed to the verifiers are bit-for-bit identical between `deal/go/v0.51.0` (`capsulectl@v0.1.29`) and `main` (`capsulectl@v0.1.32`, which switched `cli.CutCheckpointAt` from draft -01 legacy checkpoints to current-form checkpoints).
- None of the five target files read the wall clock directly; CLI `deal history` and `deal report --html` runs use temporary profiles (`XDG_CONFIG_HOME`) and assert structural invariants, stored DB rows, refusal texts, and file preservation without depending on wall-clock timestamps.
