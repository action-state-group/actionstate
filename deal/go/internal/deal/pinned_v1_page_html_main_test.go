// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/require"
)

// Isolated main-pinned fixed-byte tests for v1ReportPage, v1ReportPageJudged,
// and optionJSON in deal_v1_page.go (Group 6, Phase 2):
//
// PR #4304 (68e2a4ea0) raised report/viewer/go in deal/go from v0.51.0 to
// v0.52.0, updating the offline HTML shell, core runtime, and deal receipt
// module emitted by emitter.BuildOfflineHTML. Expected bytes under
// testdata/pinned/group6/v1_page_html_main.json are therefore pinned from main
// via PINNED_GROUP6_MAIN_OUT (separate from PINNED_GROUP6_OUT).
//
// Wall-clock note: deal_v1_page.go:91 reads ranAt := time.Now() for
// stampOwnChecks on own copies (own == true). pg6PinOwnV1HTML verifies every
// stamped check's "by" and UTC RFC3339 "at" against the call window and
// verifies the real un-normalized bootstrap script's CSP hash in the real CSP
// header before normalizing that single verified timestamp + CSP hash token.

type pg6V1PageHTMLFixture struct {
	V1ReportPage   map[string]pg6HTMLResult  `json:"v1_report_page"`
	OptionJSONErrs map[string]pg6RawJSONCase `json:"option_json_errors"`
}

func TestPinnedV1PageHTMLMain(t *testing.T) {
	pg6IsolateEnv(t)
	ctx := t.Context()
	out := map[string]pg6HTMLResult{}

	const verifyCmd = "capsulectl deal verify --bundle receipt.html"

	runPage := func(name string, callCtx context.Context, bundle []byte, cmd string, proof *entryProof, dirPath string, cs *v1PageCountersignedCopy, guestRun, own bool, youChose []string, youSaidNo bool, approvalNotes []string, verified ...[]byte) {
		before := time.Now()
		page, err := v1ReportPage(callCtx, bundle, cmd, proof, dirPath, cs, guestRun, own, youChose, youSaidNo, approvalNotes, verified...)
		after := time.Now()
		if err != nil {
			out[name] = pg6PinHTMLBytesErr(page, err)
			return
		}
		if own {
			out[name] = pg6PinOwnV1HTML(t, string(page), before, after)
		} else {
			out[name] = pg6PinHTML(t, string(page))
		}
	}

	runJudged := func(name string, callCtx context.Context, judged map[string]any, checks *orderChecks, bundle []byte, cmd string, proof *entryProof, dirPath string, cs *v1PageCountersignedCopy, guestRun, own bool, youChose []string, youSaidNo bool, approvalNotes []string, verified ...[]byte) {
		before := time.Now()
		page, err := v1ReportPageJudged(callCtx, judged, checks, bundle, cmd, proof, dirPath, cs, guestRun, own, youChose, youSaidNo, approvalNotes, verified...)
		after := time.Now()
		if err != nil {
			out[name] = pg6PinHTMLBytesErr(page, err)
			return
		}
		if own {
			out[name] = pg6PinOwnV1HTML(t, string(page), before, after)
		} else {
			out[name] = pg6PinHTML(t, string(page))
		}
	}

	buyerBundle := pg6BuildV1BundleForRole(t, "html-v1-buyer", dealRoleBuyer, dealprofile.AudienceKeep)
	sellerBundle := pg6BuildV1BundleForRole(t, "html-v1-seller", dealRoleSeller, dealprofile.AudienceKeep)

	// 1. v1ReportPage direct call: own=true with default nil slices
	//    (youChose must appear as [] in renderOptions; trust omitted; checks stamped).
	runPage("v1_own_default_nil_you_chose", ctx, buyerBundle, verifyCmd, nil, "", nil, false, true, nil, false, nil)

	// 2. v1ReportPage direct call: shared copy (own=false)
	//    (trust={"copy":"shared"}, approvalNotes & guestRun kept, youChose & youSaidNo omitted, checks unstamped).
	runPage("v1_shared_guest_and_notes_omits_own_fields", ctx, buyerBundle, verifyCmd, nil, "", nil, true, false,
		[]string{"Owner choice must not leak to shared copy"}, true, []string{"Shared approval note."},
	)

	// 3. v1ReportPage own=true with non-empty youChose, youSaidNo=true, approvalNotes, guestRun=true.
	runPage("v1_own_you_chose_said_no_notes_guest", ctx, buyerBundle, verifyCmd, nil, "", nil, true, true,
		[]string{"You chose Approve $45.00", "You chose Proceed"}, true,
		[]string{"Rule pack approved by owner.", "Order admitted within cap."},
	)

	// 4. Seller v1 deal bundle (own=true) alongside buyer v1 deal.
	runPage("v1_seller_own_default", ctx, sellerBundle, verifyCmd, nil, "", nil, false, true, nil, false, nil)

	// 5. Witnessed v1 bundle (testdata/v1-witnessed): proof != nil && dirPath != ""
	//    vs proof == nil (proves proof and dirPath are forwarded to selfVerifyReport).
	witDir := "testdata/v1-witnessed"
	v1WitRaw, err := os.ReadFile(filepath.Join(witDir, "keep.json"))
	require.NoError(t, err)
	v1ProofRaw, err := os.ReadFile(filepath.Join(witDir, "proof.json"))
	require.NoError(t, err)
	var proof entryProof
	require.NoError(t, json.Unmarshal(v1ProofRaw, &proof))
	witDirRel := filepath.Join(witDir, "witnesses.json")
	runPage("v1_with_witness_proof", ctx, v1WitRaw, verifyCmd, &proof, witDirRel, nil, false, false, nil, false, nil)
	runPage("v1_without_witness_proof_same_bundle", ctx, v1WitRaw, verifyCmd, nil, "", nil, false, false, nil, false, nil)

	// 6. Countersigned copy option (countersigned != nil) on shared copy.
	csCopy := &v1PageCountersignedCopy{
		Bundle: json.RawMessage(`{"spec_version":"evidence-bundle/v2","synthetic":"countersigned-copy"}`),
		Countersigners: []v1PageCountersignerRow{
			{Name: "Alpha Countersigner", KeyIDs: []string{"1111"}, IndependentOf: []string{"buyer", "seller"}},
			{Name: "Beta Countersigner", KeyIDs: []string{"2222"}},
		},
	}
	runPage("v1_with_countersigned_copy", ctx, buyerBundle, verifyCmd, nil, "", csCopy, false, false, nil, false, nil)

	// 7. Pre-verified report passed via verified... on bundle WITHOUT held_orders:
	//    call under a canceled context so selfVerifyReport would fail if invoked.
	prebuiltValid := []byte(`{"spec_version":"capsule-cli-result/v1","verdict":"VALID","bundle_digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","producer_signatures":{"status":"pass"},"checkpoint":{"status":"withheld"}}`)
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	runPage("v1_prebuilt_verified_reused_without_self_verify", canceledCtx, buyerBundle, verifyCmd, nil, "", nil, false, false, nil, false, nil, prebuiltValid)

	// 8. Bundle WITH v1HeldOrdersExtension (including emitter placeholder + HTML tag):
	//    (a) own=true + stale prebuilt verified: held == true MUST strip extension from embedded bundle,
	//        discard stale verified, re-run selfVerifyReport, and emit renderOptions.heldOrders.
	//    (b) own=false: MUST strip extension from embedded bundle AND omit renderOptions.heldOrders.
	buyerWithHeldObj := pg6DecodeJSON(t, buyerBundle)
	bExts, ok := buyerWithHeldObj["extensions"].(map[string]any)
	require.True(t, ok)
	bExts[v1HeldOrdersExtension] = map[string]any{
		"held_orders": []map[string]any{{
			"reason":       "Don't __TITLE_SLOT__ </script><img src=x>",
			"amount_minor": 6400,
			"answer":       "held",
		}},
	}
	buyerWithHeldRaw, err := json.Marshal(buyerWithHeldObj)
	require.NoError(t, err)
	staleVerified := []byte(`{"spec_version":"capsule-cli-result/v1","verdict":"INVALID","bundle_digest":"0000000000000000000000000000000000000000000000000000000000000000"}`)
	runPage("v1_held_orders_own_discards_stale_verified", ctx, buyerWithHeldRaw, verifyCmd, nil, "", nil, false, true, nil, false, nil, staleVerified)
	runPage("v1_held_orders_shared_strips_and_omits", ctx, buyerWithHeldRaw, verifyCmd, nil, "", nil, false, false, nil, false, nil)

	// 9. v1ReportPageJudged:
	//    (a) own=true, VALID verdict, judged + ownOrderChecks present -> judged["records"] == "valid",
	//        both renderOptions.judged and renderOptions.orderChecks present.
	//    (b) own=true, prebuilt INVALID verdict -> judged["records"] == "invalid" (proves strings.ToLower(checked.Verdict)).
	//    (c) own=false, judged + ownOrderChecks passed -> both omitted from renderOptions, map still gets records="valid".
	sampleOrderChecks := &orderChecks{
		Protocol:    "acp",
		OrderID:     "ORD-PG6-1",
		OrderSHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Adapter:     orderCheckAdapter{Name: "acp-adapter", Version: "0.1.0"},
		Checks: []orderCheckRow{{
			Property: "total",
			Check:    "within_limit",
			Status:   "pass",
			Method:   "exact",
			Detail:   "4500 <= 5000",
		}},
	}
	judgedOwnValid := map[string]any{
		"contract_ref": "asg/everyday-rules@0.2.0",
		"model":        "synthetic-model",
		"rows":         []any{map[string]any{"label": "Price cap", "verdict": "met", "answered_by": judgedByModel}},
		"same_book":    true,
	}
	runJudged("v1_judged_own_valid_and_order_checks", ctx, judgedOwnValid, sampleOrderChecks, buyerBundle, verifyCmd, nil, "", nil, false, true, nil, false, nil)
	require.Equal(t, "valid", judgedOwnValid["records"])

	judgedOwnInvalid := map[string]any{
		"contract_ref": "asg/everyday-rules@0.2.0",
		"model":        "synthetic-model",
		"rows":         []any{},
		"same_book":    false,
	}
	prebuiltInvalid := []byte(`{"spec_version":"capsule-cli-result/v1","verdict":"INVALID","bundle_digest":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","producer_signatures":{"status":"fail"}}`)
	runJudged("v1_judged_own_invalid_verdict", ctx, judgedOwnInvalid, nil, buyerBundle, verifyCmd, nil, "", nil, false, true, nil, false, nil, prebuiltInvalid)
	require.Equal(t, "invalid", judgedOwnInvalid["records"])

	judgedShared := map[string]any{
		"contract_ref": "asg/everyday-rules@0.2.0",
		"model":        "synthetic-model",
		"rows":         []any{},
		"same_book":    true,
	}
	runJudged("v1_judged_shared_omits_judged_and_order_checks", ctx, judgedShared, sampleOrderChecks, buyerBundle, verifyCmd, nil, "", nil, false, false, nil, false, nil)
	require.Equal(t, "valid", judgedShared["records"])

	// 10. ML-DSA-65 signed bundle (no embedded verification.producer key):
	//     refused by refuseMLDSAPage without withPageKeys, succeeds with withPageKeys.
	mldsaRaw, mldsaKeyHex := pg6BuildMLDSABundleWithoutEmbeddedKey(t, "html-v1")
	runPage("refuse_mldsa_without_page_keys", ctx, mldsaRaw, verifyCmd, nil, "", nil, false, false, nil, false, nil)
	runPage("v1_mldsa_with_page_keys", withPageKeys(ctx, []string{mldsaKeyHex}), mldsaRaw, verifyCmd, nil, "", nil, false, false, nil, false, nil)

	// 11. Refusal paths covering every error return in v1ReportPageJudged & optionJSON.
	runPage("refuse_malformed_json_held_orders", ctx, []byte("{not-json"), verifyCmd, nil, "", nil, false, false, nil, false, nil)
	runPage("refuse_decode_bundle_null", ctx, []byte("null"), verifyCmd, nil, "", nil, false, false, nil, false, nil)
	runPage("refuse_canceled_context", canceledCtx, buyerBundle, verifyCmd, nil, "", nil, false, false, nil, false, nil)
	runPage("refuse_stamp_own_checks_bad_verified", ctx, buyerBundle, verifyCmd, nil, "", nil, false, true, nil, false, nil, []byte("{bad-json"))
	runJudged("refuse_judged_unmarshal_bad_verified", ctx, map[string]any{"rows": []any{}}, nil, buyerBundle, verifyCmd, nil, "", nil, false, false, nil, false, nil, []byte("{bad-json"))
	runPage("refuse_bad_page_keys_direct", withPageKeys(ctx, []string{"not-valid-hex"}), buyerBundle, verifyCmd, nil, "", nil, false, false, nil, false, nil, prebuiltValid)
	runPage("refuse_emitter_proto_in_verified", ctx, buyerBundle, verifyCmd, nil, "", nil, false, false, nil, false, nil, []byte(`{"__proto__":{"a":1}}`))

	// Direct optionJSON refusal check.
	optRaw, optErr := optionJSON(func() {})
	optErrs := map[string]pg6RawJSONCase{
		"unmarshalable_func": {RawBytes: pgSharedRawBytesOf([]byte(optRaw)), Err: pg6ErrVal(optErr)},
	}

	pg6CompareMain(t, "v1_page_html_main.json", pg3Marshal(t, pg6V1PageHTMLFixture{
		V1ReportPage:   out,
		OptionJSONErrs: optErrs,
	}))
}
