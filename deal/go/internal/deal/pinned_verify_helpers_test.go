// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"math"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/stretchr/testify/require"
)

type pg5VerifyHelpersFixture struct {
	Target               string                    `json:"target"`
	NonNilStrings        []pg5NonNilStringsCase    `json:"non_nil_strings"`
	SameJSONValue        []pg5BoolCase             `json:"same_json_value"`
	RegistrationTimeText []pg5TextCase             `json:"registration_time_text"`
	ReceiptsClaim        []pg5ReceiptsClaimCase    `json:"receipts_claim"`
	NestedBundleVerdict  []pg5NestedVerdictCase    `json:"nested_bundle_verdict"`
	DealDisclosureRecord []pg5DisclosureRecordCase `json:"deal_disclosure_record"`
}

type pg5NonNilStringsCase struct {
	Name   string   `json:"name"`
	IsNil  bool     `json:"is_nil"`
	Values []string `json:"values"`
}

type pg5BoolCase struct {
	Name  string `json:"name"`
	Value bool   `json:"value"`
}

type pg5TextCase struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type pg5ReceiptsClaimCase struct {
	Name           string `json:"name"`
	ClaimJCS       string `json:"claim_jcs"`
	ClaimSHA256    string `json:"claim_sha256"`
	ReceiptsJCS    string `json:"receipts_jcs"`
	ReceiptsSHA256 string `json:"receipts_sha256"`
}

type pg5NestedVerdictCase struct {
	Name         string `json:"name"`
	Verdict      string `json:"verdict"`
	ReportJCS    string `json:"report_jcs"`
	ReportSHA256 string `json:"report_sha256"`
}

type pg5DisclosureRecordCase struct {
	Name         string `json:"name"`
	RecordJCS    string `json:"record_jcs,omitempty"`
	RecordSHA256 string `json:"record_sha256,omitempty"`
	ErrorKind    string `json:"error_kind,omitempty"`
	Error        string `json:"error,omitempty"`
}

func TestPinnedVerifyHelpers(t *testing.T) {
	cryptotest.SetGlobalRandom(t, pg5Seed("TestPinnedVerifyHelpers"))

	fix := pg5VerifyHelpersFixture{
		Target: "deal/go/internal/deal/deal_verify_helpers.go",
	}

	// 1. nonNilStrings.
	for _, tc := range []struct {
		name string
		in   []string
	}{
		{"nil_becomes_empty", nil},
		{"empty_stays_empty", []string{}},
		{"single_item", []string{"one"}},
		{"two_items_order_preserved", []string{"alpha", "beta"}},
	} {
		got := nonNilStrings(tc.in)
		fix.NonNilStrings = append(fix.NonNilStrings, pg5NonNilStringsCase{
			Name:   tc.name,
			IsNil:  got == nil,
			Values: got,
		})
	}

	// 2. sameJSONValue (including empty strings and int64 values > 2^53 where
	// float64 rounds distinct integers to the same value).
	for _, tc := range []struct {
		name string
		a, b any
	}{
		{"number_int_equal", json.Number("42"), json.Number("42")},
		{"number_int_unequal", json.Number("42"), json.Number("43")},
		{"number_int64_above_float64_precision_equal", json.Number("9007199254740993"), json.Number("9007199254740993")},
		{"number_int64_above_float64_precision_unequal", json.Number("9007199254740992"), json.Number("9007199254740993")},
		{"number_int64_overflow_falls_back_to_float_equal", json.Number("18446744073709551616"), json.Number("1.8446744073709552e19")},
		{"number_int_vs_float_equal", json.Number("1"), json.Number("1.0")},
		{"number_negative_zero_vs_zero", json.Number("-0.0"), json.Number("0")},
		{"number_float_equal", json.Number("1.50"), json.Number("1.5")},
		{"number_float_unequal", json.Number("1.5"), json.Number("2.5")},
		{"number_vs_string", json.Number("42"), "42"},
		{"number_vs_int", json.Number("42"), 42},
		{"number_invalid_false", json.Number("not-a-num"), json.Number("not-a-num")},
		{"string_empty_equal", "", ""},
		{"string_equal", "hello", "hello"},
		{"string_unequal", "hello", "world"},
		{"string_vs_int", "1", 1},
		{"bool_equal", true, true},
		{"bool_unequal", true, false},
		{"nil_equal", nil, nil},
		{"nil_vs_empty_string", nil, ""},
		{"slice_equal", []any{"a", "b"}, []any{"a", "b"}},
		{"slice_second_element_differs", []any{"a", "b"}, []any{"a", "c"}},
		{"map_equal", map[string]any{"k": "v"}, map[string]any{"k": "v"}},
		{"map_unequal", map[string]any{"k": "v"}, map[string]any{"k": "w"}},
	} {
		fix.SameJSONValue = append(fix.SameJSONValue, pg5BoolCase{
			Name:  tc.name,
			Value: sameJSONValue(tc.a, tc.b),
		})
	}

	// 3. registrationTimeText.
	t1 := pg5BaseTime.Unix()
	tZero := int64(0)
	rekorReason := witness.ReasonBindingWithoutIat
	noIatReason := witness.ReasonIatAbsent
	customReason := witness.ReasonReceiptNotPassed
	for _, tc := range []struct {
		name string
		r    witness.ReceiptResult
	}{
		{"signed_time_utc", witness.ReceiptResult{RegistrationTime: &t1}},
		{"signed_time_epoch_zero", witness.ReceiptResult{RegistrationTime: &tZero}},
		{"nil_time_nil_reason", witness.ReceiptResult{}},
		{"rekor_binding_without_iat", witness.ReceiptResult{RegistrationTimeReason: &rekorReason}},
		{"receipt_without_iat", witness.ReceiptResult{RegistrationTimeReason: &noIatReason}},
		{"other_reason", witness.ReceiptResult{RegistrationTimeReason: &customReason}},
	} {
		fix.RegistrationTimeText = append(fix.RegistrationTimeText, pg5TextCase{
			Name:  tc.name,
			Value: registrationTimeText(tc.r),
		})
	}

	// 4. receiptsClaim (current-form checkpoint; earlier-form is pinned from main in TestPinnedVerifyHelpersEarlierFormMain).
	cpKey := pg3Ed25519Key("vh-cp")
	witKey1 := pg3Ed25519Key("vh-wit-1")
	witKey2 := pg3Ed25519Key("vh-wit-2")
	strangerKey := pg3Ed25519Key("vh-stranger")

	leaf1 := []byte("helper-leaf-1")
	stmt, _, _ := pg5SignedCheckpoint(t, "deal/vh-log-1", cpKey, [][]byte{leaf1}, mmr.LeafFormatCLL02, pg5BaseTime)
	dir1, _ := pg5WitnessDirectory(t, pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: witKey1})
	dirBoth, _ := pg5WitnessDirectory(t,
		pg5WitnessRow{Name: "w1", Endpoint: pg5WitnessURL, Key: witKey1},
		pg5WitnessRow{Name: "w2", Endpoint: pg5Witness2, Key: witKey2},
	)

	rcpt1 := pg5ReceiptEntry(t, "vh-1", pg5WitnessURL, stmt, witKey1, pg5BaseTime.Add(1*time.Minute), true)
	rcpt1NoIat := pg5ReceiptEntry(t, "vh-no-iat", pg5WitnessURL, stmt, witKey1, time.Time{}, true)
	rcpt2 := pg5ReceiptEntry(t, "vh-2", pg5Witness2, stmt, witKey2, pg5BaseTime.Add(2*time.Minute), true)
	rcptStranger := pg5ReceiptEntry(t, "vh-stranger", pg5WitnessURL, stmt, strangerKey, pg5BaseTime.Add(1*time.Minute), true)

	for _, tc := range []struct {
		name      string
		entries   any
		statement []byte
		trusted   *witness.Directory
		via       string
	}{
		{"pass_single_no_via", []any{rcpt1}, stmt, &dir1, ""},
		{"pass_single_with_via_cadence", []any{rcpt1}, stmt, &dir1, "cadence"},
		{"pass_single_with_via_card_anchor", []any{rcpt1}, stmt, &dir1, "card_anchor"},
		{"pass_without_iat", []any{rcpt1NoIat}, stmt, &dir1, ""},
		{"withheld_nil_directory", []any{rcpt1}, stmt, nil, ""},
		{"fail_stranger_key", []any{rcptStranger}, stmt, &dir1, "cadence"},
		{"pass_two_trusted_receipts", []any{rcpt1, rcpt2}, stmt, &dirBoth, "cadence"},
		{"fail_second_receipt_stranger", []any{rcpt1, rcptStranger}, stmt, &dir1, ""},
		{"withheld_empty_entries", []any{}, stmt, &dir1, ""},
		{"withheld_malformed_entries_not_slice", "bad-entries", stmt, &dir1, ""},
		{"nil_statement_with_entry", []any{rcpt1}, nil, &dir1, ""},
		{"malformed_statement_bytes", []any{rcpt1}, []byte("not-cbor"), &dir1, ""},
	} {
		claim, receipts := receiptsClaim(tc.entries, tc.statement, tc.trusted, tc.via)
		cJCS, cSum := pg3JCS(t, claim)
		rJCS, rSum := pg3JCS(t, receipts)
		fix.ReceiptsClaim = append(fix.ReceiptsClaim, pg5ReceiptsClaimCase{
			Name:           tc.name,
			ClaimJCS:       cJCS,
			ClaimSHA256:    cSum,
			ReceiptsJCS:    rJCS,
			ReceiptsSHA256: rSum,
		})
	}

	// 5. nestedBundleVerdict (buyer & seller Ed25519, witnessed cadence with/without directory, ML-DSA with/without key, tampered, non-bundle).
	buyerKey := pg3Ed25519Key("vh-buyer")
	sellerKey := pg3Ed25519Key("vh-seller")
	buyerBundle, buyerStmt, _ := pg5V0BundleForAudience(
		t, "vh-buyer-b", pg5DealA, dealRoleBuyer, dealprofile.AudienceKeep,
		pg5Ed25519Identity(t, buyerKey), pg3Pub(buyerKey), nil, cpKey, pg5BaseTime,
	)
	sellerBundle, _, _ := pg5V0BundleForAudience(
		t, "vh-seller-b", pg5DealB, dealRoleSeller, dealprofile.AudienceKeep,
		pg5Ed25519Identity(t, sellerKey), pg3Pub(sellerKey), nil, cpKey, pg5BaseTime.Add(5*time.Minute),
	)

	// Attach a valid witnessed cadence chain to a clone of buyerBundle so
	// passing vs dropping directory changes reader_witnesses!
	cadBundle := pg5CloneMap(t, buyerBundle)
	cadFix := pg5BuildCadenceChain(
		t, "vh-cad", buyerStmt, nil, nil, cpKey, cpKey, witKey1, pg5WitnessURL,
		"deal-cadence/vh-1", mmr.LeafFormatCLL02, false, 0, pg5BaseTime.Add(3*time.Minute),
	)
	cadExts, ok := cadBundle["extensions"].(map[string]any)
	require.True(t, ok)
	cadExts[DealParentWitnessExtension] = pg5ParentWitnessBlock(t, cadFix.Chain)

	// Build a valid ML-DSA-65 bundle so passing vs dropping keys changes verdict!
	_, mldsaID, _, mldsaKey := pg5MLDSA65Key(t, "vh-mldsa65")
	mldsaBundle, _, _, _ := pg5AssembleDeterministicBundle(
		t, "vh-mldsa-b", "deal/vh-mldsa", mldsaID, nil, []cosekey.Key{mldsaKey}, cpKey,
		[]pg5LogRecordSpec{{ActionID: "mldsa-step-1", Payload: map[string]any{"ok": true}, Timestamp: pg5BaseTime}},
		pg5BaseTime.Add(1*time.Minute), nil, "all",
	)

	// Tampered bundle (alter action_id so the signed record no longer matches its capsule_id).
	tamperedBundle := pg5CloneMap(t, buyerBundle)
	recs, ok := tamperedBundle["records"].([]any)
	require.True(t, ok)
	rec0, ok := recs[0].(map[string]any)
	require.True(t, ok)
	rec0["action_id"] = "tampered-action"

	for _, tc := range []struct {
		name        string
		value       map[string]any
		dir         *witness.Directory
		keys        []cosekey.Key
		wantVerdict string
		wantRW      string
	}{
		{"valid_buyer_ed25519", buyerBundle, nil, nil, "VALID", ""},
		{"valid_seller_ed25519", sellerBundle, nil, nil, "VALID", ""},
		{"valid_with_cadence_and_trusted_directory", cadBundle, &dir1, nil, "VALID", "pass"},
		{"valid_with_cadence_without_directory", cadBundle, nil, nil, "VALID", "withheld"},
		{"valid_mldsa65_with_key", mldsaBundle, nil, []cosekey.Key{mldsaKey}, "VALID", ""},
		{"incomplete_mldsa65_without_key", mldsaBundle, nil, nil, "INCOMPLETE", ""},
		{"invalid_tampered_record", tamperedBundle, nil, nil, "INVALID", ""},
		{"invalid_non_bundle", map[string]any{"bundle_kind": "not-a-bundle"}, nil, nil, "INVALID", ""},
	} {
		verdict, report := nestedBundleVerdict(tc.value, tc.dir, tc.keys...)
		require.Equal(t, tc.wantVerdict, verdict, tc.name)
		if tc.wantRW != "" {
			rw, ok := report["reader_witnesses"].(map[string]any)
			require.True(t, ok, tc.name+": expected reader_witnesses")
			require.Equal(t, tc.wantRW, rw["status"], tc.name)
		}
		rJCS, rSum := pg3JCS(t, report)
		fix.NestedBundleVerdict = append(fix.NestedBundleVerdict, pg5NestedVerdictCase{
			Name:         tc.name,
			Verdict:      verdict,
			ReportJCS:    rJCS,
			ReportSHA256: rSum,
		})
	}

	// 6. dealDisclosureRecord.
	plainBundle := pg5CloneMap(t, buyerBundle)

	withStandalone := pg5CloneMap(t, buyerBundle)
	sExts, ok := withStandalone["extensions"].(map[string]any)
	require.True(t, ok)
	reportID := pg3Hex32("standalone-report-capsule")
	sExts[DealReportExtension] = map[string]any{
		"record":      map[string]any{"capsule_id": reportID},
		"agent_input": map[string]any{"audience": "counterparty", "deal_id": pg5DealA, "verdict": "met"},
	}

	withEmptyReportID := pg5CloneMap(t, buyerBundle)
	eExts, ok := withEmptyReportID["extensions"].(map[string]any)
	require.True(t, ok)
	eExts[DealReportExtension] = map[string]any{
		"record":      map[string]any{"capsule_id": ""},
		"agent_input": map[string]any{"audience": "counterparty"},
	}

	withBadAgentInput := pg5CloneMap(t, buyerBundle)
	bExts, ok := withBadAgentInput["extensions"].(map[string]any)
	require.True(t, ok)
	bExts[DealReportExtension] = map[string]any{
		"record":      map[string]any{"capsule_id": reportID},
		"agent_input": map[string]any{"bad": math.NaN()},
	}

	for _, tc := range []struct {
		name    string
		bundle  map[string]any
		wantErr bool
	}{
		{"without_standalone_report", plainBundle, false},
		{"with_standalone_report", withStandalone, false},
		{"with_empty_standalone_capsule_id", withEmptyReportID, false},
		{"with_uncanonicalizable_standalone_input_error", withBadAgentInput, true},
		{"uncanonicalizable_disclosed_payload_propagates_error", map[string]any{"disclosures": map[string]any{"c1": map[string]any{"agent_input": math.NaN()}}}, true},
		{"non_list_records_returns_empty_disclosure_record", map[string]any{"records": "not-a-list"}, false},
	} {
		rec, err := dealDisclosureRecord(tc.bundle)
		require.Equal(t, tc.wantErr, err != nil, tc.name+": err=%v", err)
		row := pg5DisclosureRecordCase{Name: tc.name}
		if err != nil {
			row.ErrorKind, row.Error, _ = pg3ErrInfo(err)
		} else {
			row.RecordJCS, row.RecordSHA256 = pg3JCS(t, rec)
		}
		fix.DealDisclosureRecord = append(fix.DealDisclosureRecord, row)
	}

	pg5Compare(t, "verify_helpers.json", pg3Marshal(t, fix))
}
