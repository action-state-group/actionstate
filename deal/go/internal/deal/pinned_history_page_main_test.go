// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

// Isolated main-pinned fixed-byte tests for historyPageHTML in
// deal_history_page.go (Group 6, Phase 2):
//
// PR #4304 (68e2a4ea0) raised report/viewer/go in deal/go from v0.51.0 to
// v0.52.0, updating the offline HTML shell, core runtime, and history-selection
// module emitted by emitter.BuildOfflineHTML. Expected bytes under
// testdata/pinned/group6/history_page_main.json are therefore pinned from main
// via PINNED_GROUP6_MAIN_OUT (separate from PINNED_GROUP6_OUT).

type pg6HistoryPageFixture struct {
	HistoryPageHTML map[string]pg6HTMLResult `json:"history_page_html"`
}

func TestPinnedHistoryPageHTMLMain(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()
	out := map[string]pg6HTMLResult{}

	const verifyCmd = "capsulectl deal verify --bundle history.html"

	run := func(name string, callCtx context.Context, b map[string]any, cmd string) {
		page, err := historyPageHTML(callCtx, b, cmd)
		if err != nil {
			out[name] = pg6PinHTMLErr(page, err)
			return
		}
		out[name] = pg6PinHTML(t, page)
	}

	// 1. Valid deterministic sent History covering both a buyer deal and a seller deal.
	histBundle := pg6BuildDeterministicHistoryBundle(t, "html-history")
	run("history_valid_buyer_and_seller", ctx, histBundle, verifyCmd)

	// 2. Tampered carried deal copy (modified after selection sealing):
	//    selfVerifyReport returns INVALID and historyPageHTML still emits the page carrying it.
	tampered := pg6CloneMap(t, histBundle)
	tExts, ok := tampered["extensions"].(map[string]any)
	require.True(t, ok)
	tSel, ok := tExts[HistorySelectionExtension].(map[string]any)
	require.True(t, ok)
	tDeals, ok := tSel["deals"].(map[string]any)
	require.True(t, ok)
	tBuyer, ok := tDeals["deal-aa11bb22cc33dd44"].(map[string]any)
	require.True(t, ok)
	tBuyer["edited_after_sealing"] = true
	run("history_tampered_member_invalid", ctx, tampered, verifyCmd)

	// 3. ML-DSA-65 signed bundle (no embedded verification.producer key):
	//    refused by refuseMLDSAPage without withPageKeys, succeeds with withPageKeys.
	mldsaRaw, mldsaKeyHex := pg6BuildMLDSABundleWithoutEmbeddedKey(t, "html-history")
	mldsaVal, err := cli.DecodeBundleJSON(mldsaRaw)
	require.NoError(t, err)
	run("refuse_mldsa_without_page_keys", ctx, mldsaVal, verifyCmd)
	run("history_mldsa_with_page_keys", withPageKeys(ctx, []string{mldsaKeyHex}), mldsaVal, verifyCmd)

	// 4. Refusal: json.Marshal(b) fails on unmarshalable value.
	run("refuse_marshal_error", ctx, map[string]any{"bad": func() {}}, verifyCmd)

	// 5. Refusal: cli.DecodeBundleJSON fails on JSON null (nil map).
	run("refuse_decode_bundle_null", ctx, nil, verifyCmd)

	// 6. Refusal: canceled context fails selfVerifyReport.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	run("refuse_canceled_context", canceledCtx, histBundle, verifyCmd)

	// 7. Refusal: bad hex key in withPageKeys fails selfVerifyReport (line 35,
	//    before pageKeys at line 45), returning a plain fmt.Errorf with exit_code 1.
	run("refuse_bad_page_keys", withPageKeys(ctx, []string{"not-valid-hex"}), histBundle, verifyCmd)

	// 8. Refusal: emitter placeholder in verifyCommand fails BuildOfflineHTML
	//    and historyPageHTML wraps the error with "drawing the History page: ...".
	run("refuse_emitter_placeholder", ctx, histBundle, "capsulectl __TITLE_SLOT__")

	pg6CompareMain(t, "history_page_main.json", pg3Marshal(t, pg6HistoryPageFixture{
		HistoryPageHTML: out,
	}))
}
