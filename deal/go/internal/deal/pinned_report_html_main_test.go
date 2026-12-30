// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

// Isolated main-pinned fixed-byte tests for dealReportHTML and dealThemeCSS in
// deal_report.go (Group 6, Phase 2):
//
// PR #4304 (68e2a4ea0) raised report/viewer/go in deal/go from v0.51.0 to
// v0.52.0, updating the offline HTML shell, core runtime, and presentation
// modules emitted by emitter.BuildOfflineHTML. Expected bytes under
// testdata/pinned/group6/report_html_main.json are therefore pinned from main
// via PINNED_GROUP6_MAIN_OUT (separate from PINNED_GROUP6_OUT).

type pg6ReportHTMLFixture struct {
	DealThemeCSS   string                   `json:"deal_theme_css"`
	DealReportHTML map[string]pg6HTMLResult `json:"deal_report_html"`
}

func TestPinnedDealReportHTMLMain(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()
	out := map[string]pg6HTMLResult{}

	run := func(name string, callCtx context.Context, b map[string]any, cs *v0PageCountersign, wit *v0PageWitness, cmd string, shared bool) {
		page, err := dealReportHTML(callCtx, b, cs, wit, cmd, shared)
		if err != nil {
			out[name] = pg6PinHTMLErr(page, err)
			return
		}
		out[name] = pg6PinHTML(t, page)
	}

	const verifyCmd = "capsulectl deal verify --bundle receipt.html"

	// 1. Synthetic deterministic buyer v0 book deal (standalone report sealed
	//    at pg6BaseTime): own copy (shared=false), counterparty copy (shared=true),
	//    and adjudicator copy (shared=true).
	buyerDeal := pg6NewV0BookDeal(t, "html-v0-buyer", "deal-b1b2b3b4b5b6b7b8", dealRoleBuyer, false)
	buyerKeep := pg6SealDeterministicV0Bundle(t, buyerDeal, dealprofile.AudienceKeep, verifyCmd, "", false)
	run("v0_buyer_keep_own", ctx, buyerKeep, nil, nil, verifyCmd, false)

	buyerCP := pg6SealDeterministicV0Bundle(t, buyerDeal, dealprofile.AudienceCounterparty, verifyCmd, "", false)
	run("v0_buyer_shared_counterparty", ctx, buyerCP, nil, nil, verifyCmd, true)

	buyerAdj := pg6SealDeterministicV0Bundle(t, buyerDeal, dealprofile.AudienceAdjudicator, verifyCmd, "arbiter@pg6.example", false)
	run("v0_buyer_shared_adjudicator", ctx, buyerAdj, nil, nil, verifyCmd, true)

	// 2. Synthetic deterministic seller v0 book deal (engages dealSellerExtension).
	sellerDeal := pg6NewV0BookDeal(t, "html-v0-seller", "deal-s1s2s3s4s5s6s7s8", dealRoleSeller, false)
	sellerKeep := pg6SealDeterministicV0Bundle(t, sellerDeal, dealprofile.AudienceKeep, verifyCmd, "", false)
	run("v0_seller_keep_own", ctx, sellerKeep, nil, nil, verifyCmd, false)

	// 3. Countersigned v0 bundle:
	//    (a) countersign == nil (not checked against directory)
	//    (b) countersign != nil with valid directory + actual producer key
	//    (c) countersign != nil with countersigner's own key passed as producerKey
	//        (proves countersign.producerKeys loop changes the verify report).
	v0Dir := "testdata/deal-v0-report"
	csBundleRaw, err := os.ReadFile(filepath.Join(v0Dir, "countersigned-keep.bundle.json"))
	require.NoError(t, err)
	csBundle, err := cli.DecodeBundleJSON(csBundleRaw)
	require.NoError(t, err)
	csDirRel := filepath.Join(v0Dir, "countersigners.json")
	run("v0_countersigned_no_directory", ctx, csBundle, nil, nil, verifyCmd, false)
	run("v0_countersigned_with_dir_and_producer_key", ctx, csBundle, &v0PageCountersign{
		directory:    csDirRel,
		producerKeys: []string{"a09aa5f47a6759802ff955f8dc2d2a14a5c99d23be97f864127ff9383455a4f0"},
	}, nil, verifyCmd, false)
	run("v0_countersigned_with_countersigner_as_producer_key", ctx, csBundle, &v0PageCountersign{
		directory:    csDirRel,
		producerKeys: []string{"d04ab232742bb4ab3a1368bd4615e4e6d0224ab71a016baf8520a332c9778737"},
	}, nil, verifyCmd, false)

	// 4. Witnessed v0 book deal: with pageWitness != nil vs pageWitness == nil.
	//    Isolate TMPDIR around pageWitness != nil to assert dealReportHTML
	//    cleans up its capsulectl-deal-witness-* temp directory on both success
	//    and refusal (Point 7).
	witBundle, pageWit := pg6BuildDeterministicV0WithWitness(t, "html-v0-wit", "deal-w1w2w3w4w5w6w7w8")
	{
		witTmp := t.TempDir()
		t.Setenv("TMPDIR", witTmp)
		page, wErr := dealReportHTML(ctx, witBundle, nil, pageWit, verifyCmd, false)
		require.NoError(t, wErr)
		leftovers, rErr := os.ReadDir(witTmp)
		require.NoError(t, rErr)
		require.Empty(t, leftovers, "dealReportHTML must clean up its capsulectl-deal-witness-* temp dir on success")
		cleaned := len(leftovers) == 0
		res := pg6PinHTML(t, page)
		res.WitnessTempDirCleaned = &cleaned
		out["v0_with_page_witness"] = res
	}
	run("v0_without_page_witness_same_bundle", ctx, witBundle, nil, nil, verifyCmd, false)

	// 5. ML-DSA-65 signed bundle and pageKeys behavior on dealReportHTML:
	//    dealCopyPageGate (cli.PageGateWith -> PageGateWithKeys(b, nil, ...))
	//    runs before refuseMLDSAPage and refuses ML-DSA records as INCOMPLETE
	//    even when withPageKeys is set. An unrelated COSE key on an Ed25519
	//    v0 bundle passes pageKeys and is filtered out by pageRecordKeys.
	mldsaRaw, mldsaKeyHex := pg6BuildMLDSABundleWithoutEmbeddedKey(t, "html-report")
	mldsaVal, err := cli.DecodeBundleJSON(mldsaRaw)
	require.NoError(t, err)
	run("refuse_mldsa_page_gate_before_mldsa_check", withPageKeys(ctx, []string{mldsaKeyHex}), mldsaVal, nil, nil, verifyCmd, false)
	run("v0_buyer_keep_with_unrelated_page_key", withPageKeys(ctx, []string{mldsaKeyHex}), buyerKeep, nil, nil, verifyCmd, false)

	// 6. Refusal: dealCopyPageGate refuses a malformed bundle.
	run("refuse_page_gate", ctx, map[string]any{"spec_version": "evidence-bundle/v2"}, nil, nil, verifyCmd, false)

	// 7. Refusal: dealPageOpenings refuses a validly sealed standalone report
	//    whose asked_opening.text does not recompute to verbatim_commitment.
	badOpenings := pg6SealDeterministicV0Bundle(t, buyerDeal, dealprofile.AudienceKeep, verifyCmd, "", true)
	run("refuse_page_openings", ctx, badOpenings, nil, nil, verifyCmd, false)

	// 8. Refusal: json.Marshal(b) fails on an unmarshalable extra member.
	unmarshalable := pg6CloneMap(t, buyerKeep)
	unmarshalable["pg6_unmarshalable"] = func() {}
	run("refuse_json_marshal", ctx, unmarshalable, nil, nil, verifyCmd, false)

	// 9. Refusal: canceled context fails selfVerifyReport (also exercises witness temp dir cleanup on refusal).
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	{
		witTmpRef := t.TempDir()
		t.Setenv("TMPDIR", witTmpRef)
		page, rErr := dealReportHTML(canceledCtx, buyerKeep, nil, pageWit, verifyCmd, false)
		require.Error(t, rErr)
		leftovers, dErr := os.ReadDir(witTmpRef)
		require.NoError(t, dErr)
		require.Empty(t, leftovers, "dealReportHTML must clean up its capsulectl-deal-witness-* temp dir on refusal")
		cleaned := len(leftovers) == 0
		res := pg6PinHTMLErr(page, rErr)
		res.WitnessTempDirCleaned = &cleaned
		out["refuse_canceled_context"] = res
	}

	// 10. Refusal: pageCountersignRefusal on missing countersigner directory.
	run("refuse_countersign_missing_directory", ctx, csBundle, &v0PageCountersign{
		directory: filepath.Join(v0Dir, "no-such-countersigners.json"),
	}, nil, verifyCmd, false)

	// 11. Refusal: pageCountersignRefusal on tampered/invalid countersignature.
	badCSRaw := make([]byte, len(csBundleRaw))
	copy(badCSRaw, csBundleRaw)
	var badCSMap map[string]any
	require.NoError(t, json.Unmarshal(badCSRaw, &badCSMap))
	badCSVal, err := cli.DecodeBundleJSON(badCSRaw)
	require.NoError(t, err)
	csList, ok := badCSVal["countersignatures"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, csList)
	cs0, ok := csList[0].(map[string]any)
	require.True(t, ok)
	origSig, ok := cs0["signature"].(string)
	require.True(t, ok)
	require.NotEmpty(t, origSig)
	flipped := "0"
	if origSig[0] == '0' {
		flipped = "1"
	}
	cs0["signature"] = flipped + origSig[1:]
	run("refuse_countersign_invalid_signature", ctx, badCSVal, &v0PageCountersign{
		directory: csDirRel,
	}, nil, verifyCmd, false)

	// 12. Refusal: malformed hex key in withPageKeys fails selfVerifyReport.
	run("refuse_bad_page_keys", withPageKeys(ctx, []string{"not-valid-hex"}), buyerKeep, nil, nil, verifyCmd, false)

	// 13. Refusal: emitter placeholder in verifyCommand fails BuildOfflineHTML.
	run("refuse_emitter_placeholder", ctx, buyerKeep, nil, nil, "capsulectl __TITLE_SLOT__", false)

	pg6CompareMain(t, "report_html_main.json", pg3Marshal(t, pg6ReportHTMLFixture{
		DealThemeCSS:   dealThemeCSS,
		DealReportHTML: out,
	}))
}
