# Pinned fixed-byte fixtures — Group 6 (`actionstate#4054`)

Expected outputs for the Group 6 fixed-byte characterization tests in
`deal/go/internal/deal`, covering the 10 in-scope files:

1. `deal_report.go`, `deal_sealed_report.go`
2. `deal_settlement_report.go`, `deal_v0_countersign_report.go`
3. `deal_v1_report_confirmation.go`
4. `deal_node_bundle.go`
5. `deal_v1_page.go`, `deal_v1_page_stamp.go`, `deal_history_page.go`, `deal_page_openings.go`

**Coverage status:** All 10 in-scope files are pinned in full — Phase 1
non-HTML outputs and Phase 2 offline HTML page outputs (`dealReportHTML`,
`v1ReportPage` / `v1ReportPageJudged`, and `historyPageHTML`).

## Provenance

### Pinned to released tag `deal/go/v0.51.0` (`a51112d76`)

Generated twice from clean `git archive deal/go/v0.51.0` trees via
`PINNED_GROUP6_OUT` and verified bit-for-bit identical between runs, then
verified read-only on both `deal/go/v0.51.0` and `main` (`68e2a4ea0`):

- `report.json` (`pinned_report_test.go`, non-HTML functions of `deal_report.go`)
- `sealed_report.json` (`pinned_sealed_report_test.go`, `deal_sealed_report.go`)
- `settlement_report.json` (`pinned_settlement_report_test.go`, `deal_settlement_report.go`)
- `v0_countersign_report.json` (`pinned_v0_countersign_report_test.go`, `deal_v0_countersign_report.go`)
- `v1_report_confirmation.json` (`pinned_v1_report_confirmation_test.go`, `deal_v1_report_confirmation.go`)
- `node_bundle.json` (`pinned_node_bundle_test.go`, `deal_node_bundle.go`)
- `page_stamp.json` (`pinned_page_stamp_test.go`, `deal_v1_page_stamp.go`)
- `page_openings.json` (`pinned_page_openings_test.go`, `deal_page_openings.go`)
- `v1_page_data.json` (`pinned_v1_page_data_test.go`, non-HTML helpers in `deal_v1_page.go`)

### Pinned to `main` (`68e2a4ea0`) — intended callee and viewer changes since `deal/go/v0.51.0`

None of the 10 target files changed between `deal/go/v0.51.0` and `main`, but
three callees and the viewer dependency changed through merged, reviewed pull
requests. Per operator decisions (2026-12-29), these outputs are isolated in
`*_main_test.go` files using `PINNED_GROUP6_MAIN_OUT` (separate from
`PINNED_GROUP6_OUT`), comparing whole outputs alongside `deal/go/v0.51.0`-side
counterpart cases:

1. `self_verify_main.json` (`pinned_self_verify_main_test.go`, `selfVerifyReport` in `deal_v1_page.go`):
   - **PR #4213** (`5df433eb3`): `verify --bundle` adds `"voice"`, `"say"`, and `"reason"` (including `" Do not rely on this file."` on `INVALID`).
   - **PR #4224** (`75fdd8a82`): `verify --bundle` reads `x-deal-report/v0` instead of reporting `"uninterpreted"` / `"not_read"`.
   - **PR #4048** (`013b24b87`): `verify --bundle` adds finding `"checkpoint_earlier_form"` for checkpoints in the earlier draft `-01` form.
   - **Issue #4638**: on a copy whose other side's half the deal section's check verified, `x-deal-v1-counterparty-half` has an entry with status `"pass"`; `not_read` and the sentence in `"say"` that named it as not checked are gone. The same change is in the verifier report embedded in `v1_page_html_main.json`.
   - Includes a current-form bundle counterpart (no earlier-form note), an earlier-form v0 bundle with countersignatures, an `INVALID` tampered bundle, a v1 witnessed bundle with `--stamp-proof` + `--witness-directory`, and an ML-DSA-65 signed bundle verified both with and without `withPageKeys`.
2. `report_main.json` (`pinned_report_main_test.go`, `dealAssemble`, `dealReportBundle` in-log seal+reassemble, and `dealReportExtension` in `deal_report.go`):
   - **PR #4048** (`013b24b87`, updating `capsulectl` to `v0.1.32` / `capsule-evidence#1468`): `dealAssemble` and `dealReportBundle` (sealing a new in-log report and reassembling) on a `!offLog` legacy CLL deal call `cutCheckpoint`, which now writes a current-form CLL-02 checkpoint (`EarlierForm() == false`) instead of an earlier-form checkpoint. Paired with an `offLog` book deal counterpart.
   - **PR #3980** (`7b1175d75`, `#3953`): `dealReportExtension` with merchant email evidence now emits `"charge_stated_on"` (populated only from an explicit stated charge line) and `"email_dated"` (from `SentAt`) instead of `"charged_on"`, and shared copies omit `"charged_on"`. Covered with emails both with and without a stated charge line (keep and shared), paired with a non-email `v0.51.0`-side counterpart.
3. Expected offline HTML pages (`report_html_main.json`, `v1_page_html_main.json`, `history_page_main.json`) come from `main` (`68e2a4ea0`), not `deal/go/v0.51.0`. What differs from `deal/go/v0.51.0` in these expected pages:
   - **The viewer's own files — PR #4304 (`68e2a4ea0`):** raises `github.com/action-state-group/actionstate/report/viewer/go` in `deal/go` from `v0.51.0` to `v0.52.0`, changing the offline HTML shell, core runtime IIFE, and presentation modules embedded by `emitter.BuildOfflineHTML`.
   - **Viewer-release stability:** A viewer release no longer changes `report_html_main.json`, `v1_page_html_main.json`, or `history_page_main.json`: `pg6PinHTML` rebuilds the whole page with the linked viewer's `emitter.EmitEvidenceGraphHTMLWithOptions` from the same parts and compares it byte for byte with the page under test (so a viewer release changes both sides and no pinned file), while the pinned files fix the module names in order, the fixed CSP rules (without `sha256` sources), the deal data, the render options, the title, the theme CSS, and the refusals.
   - **Embedded verifier report fields — PRs #4213, #4224, and #4048:** each page carries the `selfVerifyReport` JSON output inside its bootstrap options, which differs from `deal/go/v0.51.0` by:
     - **PR #4213** (`5df433eb3`): `"voice"`, `"say"`, and `"reason"` (including `" Do not rely on this file."` on `INVALID`).
     - **PR #4224** (`75fdd8a82`): `x-deal-report/v0` read and verified instead of `"uninterpreted"` / `"not_read"`.
     - **PR #4048** (`013b24b87`): `"checkpoint_earlier_form"` finding for earlier draft `-01` checkpoints.
   - `report_html_main.json` (`pinned_report_html_main_test.go`, `dealReportHTML` and `dealThemeCSS` in `deal_report.go`).
   - `v1_page_html_main.json` (`pinned_v1_page_html_main_test.go`, `v1ReportPage`, `v1ReportPageJudged`, and `optionJSON` in `deal_v1_page.go`).
   - `history_page_main.json` (`pinned_history_page_main_test.go`, `historyPageHTML` in `deal_history_page.go`).

## Store tables added since v0.51.0

`node_bundle.json` and `v1_report_confirmation.json` count the rows of every
table. `deal_v1_check_offers` was added after v0.51.0, and its row was added to
both files by hand: a file regenerated from v0.51.0 has it to be added again.

## Regeneration commands

Normal `go test` runs only read and compare expected files; they never write,
and fail with an error (never skip) if `PINNED_GROUP6_OUT` or
`PINNED_GROUP6_MAIN_OUT` is left set in the environment. Regeneration requires
passing `-tags=pinned_group6_gen`.

To regenerate the `deal/go/v0.51.0` files in a throwaway directory:

```sh
mkdir -p /tmp/g6-v0510 /tmp/g6-out
git archive deal/go/v0.51.0 | tar -x -C /tmp/g6-v0510
cp deal/go/internal/deal/pinned_group3_helpers_test.go \
   deal/go/internal/deal/pinned_shared_helpers_test.go \
   deal/go/internal/deal/pinned_group6_helpers_test.go \
   deal/go/internal/deal/pinned_group6_gen_disabled_test.go \
   deal/go/internal/deal/pinned_group6_gen_enabled_test.go \
   deal/go/internal/deal/pinned_report_test.go \
   deal/go/internal/deal/pinned_sealed_report_test.go \
   deal/go/internal/deal/pinned_settlement_report_test.go \
   deal/go/internal/deal/pinned_v0_countersign_report_test.go \
   deal/go/internal/deal/pinned_v1_report_confirmation_test.go \
   deal/go/internal/deal/pinned_node_bundle_test.go \
   deal/go/internal/deal/pinned_page_stamp_test.go \
   deal/go/internal/deal/pinned_page_openings_test.go \
   deal/go/internal/deal/pinned_v1_page_data_test.go \
   /tmp/g6-v0510/deal/go/internal/deal/
(cd /tmp/g6-v0510/deal/go && PINNED_GROUP6_OUT=/tmp/g6-out go test -tags=pinned_group6_gen -count=1 \
  -run '^(TestPinnedDealReport|TestPinnedDealSealedReport|TestPinnedSettlementReport|TestPinnedV0CountersignReport|TestPinnedV1ReportConfirmation|TestPinnedNodeBundle|TestPinnedV1PageStamp|TestPinnedPageOpenings|TestPinnedV1PageData)$' \
  ./internal/deal)
```

To regenerate the `main`-only diff and HTML page files in a throwaway directory:

```sh
mkdir -p /tmp/g6-main
(cd deal/go && PINNED_GROUP6_MAIN_OUT=/tmp/g6-main go test -tags=pinned_group6_gen -count=1 \
  -run '^(TestPinnedDealReportMainDiffs|TestPinnedSelfVerifyMain|TestPinnedDealReportHTMLMain|TestPinnedV1PageHTMLMain|TestPinnedHistoryPageHTMLMain)$' \
  ./internal/deal)
```

## Wall-clock sites (cannot be injected via existing parameters)

Every wall-clock timestamp is verified to be UTC RFC 3339 / RFC 3339 Nano within
a tight `[before, after]` call window, and every wall-clock-dependent record or
checkpoint ID is cross-checked against the stored record/file and verified
cryptographically before normalization:

- `deal_sealed_report.go:26` (`dealSealReport`): calls `cli.Clock()` for capsule timestamp.
- `deal_sealed_report.go:132` (`dealStandaloneReport`): calls `cli.Clock()` for standalone record timestamp (`agent_input` is 100% deterministic; only `record.timestamp`, `record.capsule_id`, `record.signature`, and matching `report_capsule_id` depend on the wall clock).
- `deal_report.go:255` (`dealAssemble` on `!offLog` legacy CLL): `cutCheckpoint` calls `cli.Clock()` for the newly cut checkpoint timestamp and COSE signature.
- `deal_report.go:548` (`dealReportExtension` when `s.reportAt.IsZero()`): calls `cli.Clock()` (and `dealShareExtension` calls `cli.Clock()` for `lifecycle.as_of`). Setting `s.reportAt` pins exact bytes without wall clock.
- `deal_v1_page.go:91` (`v1ReportPageJudged` when `own == true`): calls `ranAt := time.Now()` for `stampOwnChecks`, stamping `"at"` into each `"pass"`/`"fail"` check in `verifierReport` inside the bootstrap script (and affecting the bootstrap script's CSP hash). Verified to be UTC RFC3339 in `[before, after]` alongside the real un-normalized bootstrap CSP hash in the real CSP header before normalizing that single verified timestamp and CSP hash token. Shared copies (`own == false`) do not touch the wall clock.
- `deal_node_bundle.go` via CLI (`dealNodeCheckpointCommand` on an un-checkpointed book and `dealNodeBundleCommand` disclosure records): `openDealSession` wires `cli.Clock()` into the shelf for newly cut checkpoints and disclosure records; pre-cut checkpoints and bundle bytes themselves are 100% deterministic.
