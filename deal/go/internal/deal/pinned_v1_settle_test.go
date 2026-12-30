// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/require"
)

type pg4V1SettleFixture struct {
	Target             string                   `json:"target"`
	PaymentRefMember   []pg4RefMemberCase       `json:"payment_ref_member"`
	SettleOf           []pg4SettleOfCase        `json:"settle_of"`
	SendRef            []pg4SendRefCase         `json:"send_ref"`
	RefuseSimulated    []pg4ErrCase             `json:"refuse_real_money_on_simulated"`
	StatusHint         []pg4StringCase          `json:"status_hint"`
	FailedActStep      []pg4JCSCase             `json:"failed_act_step"`
	AnsweredRef        []pg4JCSCase             `json:"answered_ref"`
	LegAmountSaid      []pg4LegAmountCase       `json:"leg_amount_said"`
	CashMarkRefusal    []pg4StringCase          `json:"cash_mark_refusal"`
	CashWhen           []pg4StringCase          `json:"cash_when"`
	ReadPreimageFlags  []pg4PreimageFlagCase    `json:"read_preimage_flags"`
	CLIFlagRefusals    []pg4ErrCase             `json:"cli_flag_refusals"`
	ResolveV1Check     []pg4StringCase          `json:"resolve_v1_check"`
	PayerFlows         []pg4SettleFlowCase      `json:"payer_flows"`
	PayeeFlows         []pg4SettleFlowCase      `json:"payee_flows"`
	CashFlows          []pg4CashFlowCase        `json:"cash_flows"`
	RefundAndReconcile []pg4RefundReconcileCase `json:"refund_and_reconcile"`
	StoredMemberReads  []pg4StoredMemberCase    `json:"stored_member_reads"`
	CLIEndToEnd        []pg4SettleCLICase       `json:"cli_end_to_end"`
}

type pg4SettleCLICase struct {
	Name                 string `json:"name"`
	StdoutJCS            string `json:"stdout_jcs,omitempty"`
	SettlementSummaryJCS string `json:"settlement_summary_jcs,omitempty"`
	JournalProofs        int    `json:"journal_proofs,omitempty"`
	ErrorKind            string `json:"error_kind,omitempty"`
	Error                string `json:"error,omitempty"`
	SafeError            string `json:"safe_error,omitempty"`
}

type pg4ErrCase struct {
	Name      string `json:"name"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg4StringCase struct {
	Name      string `json:"name"`
	Value     string `json:"value,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg4JCSCase struct {
	Name      string `json:"name"`
	JCS       string `json:"jcs,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg4RefMemberCase struct {
	Name      string `json:"name"`
	JCS       string `json:"jcs,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg4SettleOfCase struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Leg  string `json:"leg,omitempty"`
}

type pg4SendRefCase struct {
	Name        string `json:"name"`
	Type        string `json:"type,omitempty"`
	Value       string `json:"value,omitempty"`
	Network     string `json:"network,omitempty"`
	Method      string `json:"method,omitempty"`
	DebtorAgent string `json:"debtor_agent,omitempty"`
	Origin      string `json:"origin,omitempty"`
	EmptyValue  bool   `json:"empty_value,omitempty"`
	ErrorKind   string `json:"error_kind,omitempty"`
	Error       string `json:"error,omitempty"`
	SafeError   string `json:"safe_error,omitempty"`
}

type pg4LegAmountCase struct {
	Name   string `json:"name"`
	Amount string `json:"amount,omitempty"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

type pg4PreimageFlagCase struct {
	Name      string `json:"name"`
	Preimage  string `json:"preimage,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

type pg4SettleFlowCase struct {
	Name             string `json:"name"`
	StdoutJCS        string `json:"stdout_jcs,omitempty"`
	StdoutSHA256     string `json:"stdout_sha256,omitempty"`
	Stderr           string `json:"stderr,omitempty"`
	OutFileJCS       string `json:"out_file_jcs,omitempty"`
	OutFileSHA256    string `json:"out_file_sha256,omitempty"`
	OutFileRawSHA256 string `json:"out_file_raw_sha256,omitempty"`
	BookRecordJCS    string `json:"book_record_jcs,omitempty"`
	SendRowJCS       string `json:"send_row_jcs,omitempty"`
	ActLocalJCS      string `json:"act_local_jcs,omitempty"`
	SendRef          string `json:"send_ref,omitempty"`
	SendLeg          string `json:"send_leg,omitempty"`
	ActCount         int    `json:"act_count,omitempty"`
	ActAmountPresent bool   `json:"act_amount_present,omitempty"`
	ActAmountMinor   int64  `json:"act_amount_minor,omitempty"`
	ActDirection     string `json:"act_direction,omitempty"`
	JournalHasProof  bool   `json:"journal_has_proof,omitempty"`
	ErrorKind        string `json:"error_kind,omitempty"`
	Error            string `json:"error,omitempty"`
	SafeError        string `json:"safe_error,omitempty"`
}

type pg4CashFlowCase struct {
	Name             string `json:"name"`
	StdoutJCS        string `json:"stdout_jcs,omitempty"`
	StdoutSHA256     string `json:"stdout_sha256,omitempty"`
	OutFileJCS       string `json:"out_file_jcs,omitempty"`
	OutFileSHA256    string `json:"out_file_sha256,omitempty"`
	OutFileRawSHA256 string `json:"out_file_raw_sha256,omitempty"`
	BookRecordJCS    string `json:"book_record_jcs,omitempty"`
	ErrorKind        string `json:"error_kind,omitempty"`
	Error            string `json:"error,omitempty"`
	SafeError        string `json:"safe_error,omitempty"`
}

type pg4RefundReconcileCase struct {
	Name              string `json:"name"`
	CreditRefundWrote *bool  `json:"credit_refund_wrote,omitempty"`
	StdoutJCS         string `json:"stdout_jcs,omitempty"`
	StdoutSHA256      string `json:"stdout_sha256,omitempty"`
	OutFileJCS        string `json:"out_file_jcs,omitempty"`
	OutFileSHA256     string `json:"out_file_sha256,omitempty"`
	OutFileRawSHA256  string `json:"out_file_raw_sha256,omitempty"`
	BookRecordJCS     string `json:"book_record_jcs,omitempty"`
	SendRowJCS        string `json:"send_row_jcs,omitempty"`
	ActCount          int    `json:"act_count,omitempty"`
	ActN              int64  `json:"act_n,omitempty"`
	ActKind           string `json:"act_kind,omitempty"`
	ActRecordType     string `json:"act_record_type,omitempty"`
	ActRecordDigest   string `json:"act_record_digest,omitempty"`
	ActAt             string `json:"act_at,omitempty"`
	ActLocalJCS       string `json:"act_local_jcs,omitempty"`
	LastActAction     string `json:"last_act_action,omitempty"`
	LastActDirection  string `json:"last_act_direction,omitempty"`
	LastActAmount     int64  `json:"last_act_amount,omitempty"`
	SendLeg           string `json:"send_leg,omitempty"`
	ErrorKind         string `json:"error_kind,omitempty"`
	Error             string `json:"error,omitempty"`
	SafeError         string `json:"safe_error,omitempty"`
}

type pg4StoredMemberCase struct {
	Name          string `json:"name"`
	MemberJCS     string `json:"member_jcs,omitempty"`
	MemberSHA256  string `json:"member_sha256,omitempty"`
	ReceivedValue string `json:"received_value,omitempty"`
	AssetCode     string `json:"asset_code,omitempty"`
	AssetScale    *int   `json:"asset_scale,omitempty"`
	ErrorKind     string `json:"error_kind,omitempty"`
	Error         string `json:"error,omitempty"`
	SafeError     string `json:"safe_error,omitempty"`
}

func TestPinnedV1Settle(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedV1Settle"))

	fix := pg4V1SettleFixture{
		Target: "deal/go/internal/deal/deal_v1_settle.go",
	}

	// 1. paymentRefFlags.member & paymentRefFlags.merchantOrder.
	for _, tc := range []struct {
		name string
		in   paymentRefFlags
	}{
		{"cash_alone", paymentRefFlags{Type: xdealv1.CashType}},
		{"cash_with_value_refused", paymentRefFlags{Type: xdealv1.CashType, Value: "123"}},
		{"cash_with_origin_refused", paymentRefFlags{Type: xdealv1.CashType, Origin: "https://shop.example"}},
		{"unknown_type_refused", paymentRefFlags{Type: "x-deal-v1.unknown", Value: "abc"}},
		{"origin_on_non_merchant_refused", paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash, Origin: "https://shop.example"}},
		{"missing_value_refused", paymentRefFlags{Type: "ln.payment_hash"}},
		{"ln_payment_hash_valid", paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash}},
		{"ln_with_extra_network_refused", paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash, Network: "base"}},
		{"x402_valid", paymentRefFlags{Type: "x402.transaction", Value: pg4X402Tx, Network: pg4X402Network}},
		{"x402_missing_network_refused", paymentRefFlags{Type: "x402.transaction", Value: pg4X402Tx}},
		{"x402_extra_method_refused", paymentRefFlags{Type: "x402.transaction", Value: pg4X402Tx, Network: pg4X402Network, Method: "card"}},
		{"mpp_valid", paymentRefFlags{Type: "mpp.reference", Value: "mpp-001", Method: "card"}},
		{"mpp_missing_method_refused", paymentRefFlags{Type: "mpp.reference", Value: "mpp-001"}},
		{"iso20022_valid", paymentRefFlags{Type: "iso20022.end_to_end_id", Value: "e2e-001", DebtorAgent: "BANKEX2L"}},
		{"iso20022_missing_debtor_agent_refused", paymentRefFlags{Type: "iso20022.end_to_end_id", Value: "e2e-001"}},
		{"merchant_order_valid_trimmed", paymentRefFlags{Type: merchantOrderType, Value: "  ORD-42  ", Origin: "HTTPS://Shop.Example:443/"}},
		{"merchant_order_empty_disallowed", paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"}},
		{"merchant_order_empty_allowed", paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example", emptyValue: true}},
		{"merchant_order_missing_origin", paymentRefFlags{Type: merchantOrderType, Value: "ORD-42"}},
		{"merchant_order_bad_origin", paymentRefFlags{Type: merchantOrderType, Value: "ORD-42", Origin: "https://shop.example/checkout"}},
		{"merchant_order_extra_network", paymentRefFlags{Type: merchantOrderType, Value: "ORD-42", Origin: "https://shop.example", Network: "base"}},
		{"merchant_order_card_number_refused", paymentRefFlags{Type: merchantOrderType, Value: "4111-1111-1111-1111", Origin: "https://shop.example"}},
	} {
		m, err := tc.in.member()
		row := pg4RefMemberCase{Name: tc.name}
		if err != nil {
			row.ErrorKind, row.Error, row.SafeError = pg4ErrInfo(err)
		} else {
			row.JCS, row.SHA256 = pg4JCS(t, m)
		}
		fix.PaymentRefMember = append(fix.PaymentRefMember, row)
	}

	// 2. settleOf.
	for _, tc := range []struct {
		name string
		rec  xdealv1.Record
	}{
		{"pointer_body", xdealv1.Record{Body: &xdealv1.SettleBody{Leg: xdealv1.LegPayer}}},
		{"value_body", xdealv1.Record{Body: xdealv1.SettleBody{Leg: xdealv1.LegPayee}}},
		{"other_body", xdealv1.Record{Body: &xdealv1.ProposeBody{Role: xdealv1.RoleBuyer}}},
	} {
		b, ok := settleOf(tc.rec)
		row := pg4SettleOfCase{Name: tc.name, OK: ok}
		if ok && b != nil {
			row.Leg = b.Leg
		}
		fix.SettleOf = append(fix.SettleOf, row)
	}

	// 3. sendRef.
	for _, tc := range []struct {
		name string
		in   settleIn
		cb   *xdealv1.CheckBody
	}{
		{
			"cancel_check_passes_flags_through",
			settleIn{check: pg4Hex32("chk1"), ref: paymentRefFlags{Type: "x402.transaction", Value: "tx-refund", Network: "base"}},
			&xdealv1.CheckBody{Action: "cancel"},
		},
		{
			"cancel_check_preserves_mpp_method",
			settleIn{check: pg4Hex32("chk1m"), ref: paymentRefFlags{Type: "mpp.reference", Value: "mpp-refund", Method: "card"}},
			&xdealv1.CheckBody{Action: "cancel"},
		},
		{
			"cancel_check_preserves_iso20022_debtor_agent",
			settleIn{check: pg4Hex32("chk1i"), ref: paymentRefFlags{Type: "iso20022.end_to_end_id", Value: "e2e-refund", DebtorAgent: "BANKEX2L"}},
			&xdealv1.CheckBody{Action: "cancel"},
		},
		{
			"pay_after_payment_wrong_type_refused",
			settleIn{check: pg4Hex32("chk2"), ref: paymentRefFlags{Type: "ln.payment_hash"}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: ""},
		},
		{
			"pay_after_payment_value_given_refused",
			settleIn{check: pg4Hex32("chk2"), ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example", Value: "ORD-1"}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: ""},
		},
		{
			"pay_after_payment_merchant_order_ok",
			settleIn{check: pg4Hex32("chk2"), ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: ""},
		},
		{
			"pay_equal_ln_inherits_check_ref",
			settleIn{check: pg4Hex32("chk3"), ref: paymentRefFlags{Type: "ln.payment_hash"}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: pg4SynthPayHash},
		},
		{
			"pay_equal_ln_mismatch_refused",
			settleIn{check: pg4Hex32("chk3"), ref: paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("other-hash")}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: pg4SynthPayHash},
		},
		{
			"pay_equal_merchant_order_matching",
			settleIn{check: pg4Hex32("chk4"), ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example", Value: "A-100"}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: "A-100"},
		},
		{
			"pay_x402_inherits_nonce_when_empty",
			settleIn{check: pg4Hex32("chk5"), ref: paymentRefFlags{Type: "x402.transaction", Network: "base"}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: "nonce-001"},
		},
		{
			"pay_x402_keeps_explicit_value",
			settleIn{check: pg4Hex32("chk5"), ref: paymentRefFlags{Type: "x402.transaction", Network: "base", Value: "nonce-explicit"}},
			&xdealv1.CheckBody{Action: "pay", PaymentRef: "nonce-001"},
		},
	} {
		got, err := sendRef(tc.in, tc.cb)
		row := pg4SendRefCase{Name: tc.name}
		if err != nil {
			row.ErrorKind, row.Error, row.SafeError = pg4ErrInfo(err)
		} else {
			row.Type, row.Value, row.Network, row.Method, row.DebtorAgent, row.Origin, row.EmptyValue =
				got.Type, got.Value, got.Network, got.Method, got.DebtorAgent, got.Origin, got.emptyValue
		}
		fix.SendRef = append(fix.SendRef, row)
	}

	// 4. refuseRealMoneyOnSimulated.
	simCheck := pg4Hex32("sim-check")
	lnCheck := pg4Hex32("ln-check")
	simEvents := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Shop", Domain: "shop.example"}}}},
		{Digest: simCheck, Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", Recourse: &dealRecourse{Rail: xdealv1.RailSimulated}}}},
		{Digest: lnCheck, Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", Recourse: &dealRecourse{Rail: "lightning"}}}},
	}
	for _, tc := range []struct {
		name    string
		check   string
		refType string
	}{
		{"non_lightning_allowed", simCheck, "x402.transaction"},
		{"missing_check_conflict", pg4Hex32("missing-check"), "ln.payment_hash"},
		{"lightning_rail_allowed", lnCheck, "ln.payment_hash"},
		{"simulated_ln_refused", simCheck, "ln.payment_hash"},
		{"simulated_bolt12_refused", simCheck, "bolt12.invoice_payment_hash"},
	} {
		err := refuseRealMoneyOnSimulated(simEvents, tc.check, tc.refType)
		k, txt, safe := pg4ErrInfo(err)
		fix.RefuseSimulated = append(fix.RefuseSimulated, pg4ErrCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
	}

	// 5. statusHint.
	hintChk := pg4Hex32("hint-chk")
	hintRev := pg4Hex32("hint-rev")
	for _, tc := range []struct {
		name, reverses, refType string
	}{
		{"equal_ln_pay", "", "ln.payment_hash"},
		{"equal_ln_refund", hintRev, "ln.payment_hash"},
		{"merchant_order_pay", "", merchantOrderType},
		{"x402_pay", "", "x402.transaction"},
		{"x402_refund", hintRev, "x402.transaction"},
		{"iso20022_pay", "", "iso20022.end_to_end_id"},
		{"iso20022_refund", hintRev, "iso20022.end_to_end_id"},
	} {
		fix.StatusHint = append(fix.StatusHint, pg4StringCase{
			Name:  tc.name,
			Value: statusHint(pg4DealID, hintChk, tc.reverses, tc.refType),
		})
	}

	// 6. failedActStep.
	validActLocal, err := json.Marshal(dealEvent{
		Kind: "act",
		Act: &dealAct{
			Action:       "pay",
			Direction:    "out",
			AmountMinor:  pg4Int64Ptr(4500),
			Currency:     "USD",
			Reference:    "order-1",
			AuthorizedBy: "step-2",
		},
	})
	require.NoError(t, err)
	nonActLocal, err := json.Marshal(dealEvent{Kind: "open", Open: &dealOpen{}})
	require.NoError(t, err)
	for _, tc := range []struct {
		name string
		raw  json.RawMessage
	}{
		{"valid_act_clears_amount_and_direction", validActLocal},
		{"non_act_corrupt", nonActLocal},
		{"invalid_json_corrupt", json.RawMessage(`{bad`)},
	} {
		got, fErr := failedActStep(tc.raw)
		row := pg4JCSCase{Name: tc.name}
		if fErr != nil {
			row.ErrorKind, row.Error, row.SafeError = pg4ErrInfo(fErr)
		} else {
			row.JCS, row.SHA256 = pg4RawJCS(t, got)
		}
		fix.FailedActStep = append(fix.FailedActStep, row)
	}

	// 7. answeredRef.
	ansChk := pg4Hex32("ans-chk")
	for _, tc := range []struct {
		name string
		in   settleIn
		cb   *xdealv1.CheckBody
		send *dealapi.Send
	}{
		{
			"corrupt_send_json",
			settleIn{status: legSettled},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefJSON: json.RawMessage(`{bad`)},
		},
		{
			"type_mismatch_refused",
			settleIn{status: legSettled, ref: paymentRefFlags{Type: "acp.order_id"}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "ln.payment_hash", Ref: pg4SynthPayHash, RefJSON: json.RawMessage(`{"type":"ln.payment_hash","value":"` + pg4SynthPayHash + `"}`)},
		},
		{
			"no_ref_on_non_merchant_refused",
			settleIn{status: legSettled, noRef: true},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "ln.payment_hash", Ref: pg4SynthPayHash, RefJSON: json.RawMessage(`{"type":"ln.payment_hash","value":"` + pg4SynthPayHash + `"}`)},
		},
		{
			"no_ref_on_failed_refused",
			settleIn{status: legFailed, noRef: true},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: merchantOrderType, Ref: "", RefJSON: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`)},
		},
		{
			"no_ref_valid_after_payment",
			settleIn{status: legSettled, noRef: true},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: merchantOrderType, Ref: "", RefJSON: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`)},
		},
		{
			"origin_on_non_merchant_refused",
			settleIn{status: legSettled, ref: paymentRefFlags{Origin: "https://shop.example"}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "ln.payment_hash", Ref: pg4SynthPayHash, RefJSON: json.RawMessage(`{"type":"ln.payment_hash","value":"` + pg4SynthPayHash + `"}`)},
		},
		{
			"origin_mismatch_refused",
			settleIn{status: legSettled, ref: paymentRefFlags{Origin: "https://other.example", Value: "ORD-1"}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: merchantOrderType, Ref: "", RefJSON: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`)},
		},
		{
			"origin_normal_form_matches",
			settleIn{status: legSettled, ref: paymentRefFlags{Origin: "HTTPS://SHOP.EXAMPLE:443/", Value: "ORD-9"}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: merchantOrderType, Ref: "", RefJSON: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`)},
		},
		{
			"network_mismatch_refused",
			settleIn{status: legSettled, ref: paymentRefFlags{Network: "ethereum", Value: pg4X402Tx}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "x402.transaction", Ref: "nonce-1", RefJSON: json.RawMessage(`{"type":"x402.transaction","value":"nonce-1","network":"base"}`)},
		},
		{
			"equal_ln_mismatch_refused",
			settleIn{status: legSettled, ref: paymentRefFlags{Value: pg4Hex32("other")}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "ln.payment_hash", Ref: pg4SynthPayHash, RefJSON: json.RawMessage(`{"type":"ln.payment_hash","value":"` + pg4SynthPayHash + `"}`)},
		},
		{
			"equal_ln_empty_keeps_send",
			settleIn{status: legSettled},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "ln.payment_hash", Ref: pg4SynthPayHash, RefJSON: json.RawMessage(`{"type":"ln.payment_hash","value":"` + pg4SynthPayHash + `"}`)},
		},
		{
			"merchant_after_payment_card_refused",
			settleIn{status: legSettled, ref: paymentRefFlags{Value: "4111-1111-1111-1111"}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: merchantOrderType, Ref: "", RefJSON: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`)},
		},
		{
			"merchant_after_payment_failed_empty_ok",
			settleIn{status: legFailed},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: merchantOrderType, Ref: "", RefJSON: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`)},
		},
		{
			"merchant_after_payment_settled_missing_value_refused",
			settleIn{status: legSettled},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: merchantOrderType, Ref: "", RefJSON: json.RawMessage(`{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`)},
		},
		{
			"x402_pay_missing_tx_refused",
			settleIn{status: legSettled},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "x402.transaction", Ref: "nonce-1", RefJSON: json.RawMessage(`{"type":"x402.transaction","value":"nonce-1","network":"base"}`)},
		},
		{
			"x402_pay_updates_value",
			settleIn{status: legSettled, ref: paymentRefFlags{Value: pg4X402Tx}},
			&xdealv1.CheckBody{Action: "pay"},
			&dealapi.Send{Check: ansChk, RefType: "x402.transaction", Ref: "nonce-1", RefJSON: json.RawMessage(`{"type":"x402.transaction","value":"nonce-1","network":"base"}`)},
		},
		{
			"iso20022_refund_omits_value_keeps_send",
			settleIn{status: legSettled},
			&xdealv1.CheckBody{Action: "cancel"},
			&dealapi.Send{Check: ansChk, RefType: "iso20022.end_to_end_id", Ref: "e2e-refund-1", RefJSON: json.RawMessage(`{"type":"iso20022.end_to_end_id","value":"e2e-refund-1","debtor_agent":"BANKEX2L"}`)},
		},
	} {
		got, aErr := answeredRef(tc.in, tc.cb, tc.send)
		row := pg4JCSCase{Name: tc.name}
		if aErr != nil {
			row.ErrorKind, row.Error, row.SafeError = pg4ErrInfo(aErr)
		} else {
			row.JCS, row.SHA256 = pg4JCS(t, got)
		}
		fix.AnsweredRef = append(fix.AnsweredRef, row)
	}

	// 8. legAmount.said.
	for _, tc := range []struct {
		name string
		amt  legAmount
	}{
		{"usd_valid", legAmount{Value: "4500", AssetCode: "USD", AssetScale: pg4IntPtr(2)}},
		{"btc_msat_valid", legAmount{Value: "500000", AssetCode: "BTC", AssetScale: pg4IntPtr(11)}},
		{"unknown_currency", legAmount{Value: "100", AssetCode: "ZZZ", AssetScale: pg4IntPtr(2)}},
		{"nil_scale", legAmount{Value: "4500", AssetCode: "USD", AssetScale: nil}},
		{"wrong_scale", legAmount{Value: "4500", AssetCode: "USD", AssetScale: pg4IntPtr(6)}},
		{"bad_int_error", legAmount{Value: "not-a-number", AssetCode: "USD", AssetScale: pg4IntPtr(2)}},
	} {
		said, ok, sErr := tc.amt.said()
		row := pg4LegAmountCase{Name: tc.name, Amount: said, OK: ok}
		if sErr != nil {
			row.Error = sErr.Error()
		}
		fix.LegAmountSaid = append(fix.LegAmountSaid, row)
	}

	// 9. cashMarkRefusal.
	cmDigest := pg4Hex32("cash-mark-digest")
	cmBase := settleIn{
		dealID:     pg4DealID,
		row:        "paid_as_agreed",
		remedyRow:  "delivered",
		status:     legSettled,
		received:   2500,
		receiveFee: 0,
		statements: []string{"paid_as_agreed=met"},
		marks:      []string{"deposit_paid"},
	}
	fix.CashMarkRefusal = append(fix.CashMarkRefusal,
		pg4StringCase{Name: "no_held_mark", Value: cashMarkRefusal(cmBase, "", "deposit_paid", cmDigest, "USD")},
		pg4StringCase{Name: "single_held_mark", Value: cashMarkRefusal(cmBase, "initial_mark", "deposit_paid", cmDigest, "USD")},
		pg4StringCase{Name: "two_held_marks", Value: cashMarkRefusal(cmBase, "mark_a\x00mark_b", "deposit_paid", cmDigest, "USD")},
	)

	// 10. cashWhen (constructed in time.Local so output is timezone-independent).
	wording, _ := cli.ActiveWording(cli.Profile{})
	localNow := time.Date(2026, 2, 10, 15, 0, 0, 0, time.Local)
	fix.CashWhen = append(fix.CashWhen,
		pg4StringCase{Name: "today", Value: cashWhen(wording, localNow.Add(-58*time.Minute), localNow)},
		pg4StringCase{Name: "previous_day", Value: cashWhen(wording, localNow.Add(-24*time.Hour-58*time.Minute), localNow)},
	)

	// 11. readPreimageFlags.
	preDir := t.TempDir()
	validPreFile := pg4WriteTempFile(t, preDir, "pre.hex", []byte("  "+pg4SynthPreimage+"\n"))
	badPreFile := pg4WriteTempFile(t, preDir, "bad.hex", []byte("not-hex"))
	for _, tc := range []struct {
		name  string
		in    settleIn
		stdin string
	}{
		{"both_empty_ok", settleIn{}, ""},
		{"file_without_received_to", settleIn{preimageFile: validPreFile}, ""},
		{"received_to_without_file", settleIn{receivedTo: pg4SynthNodeID}, ""},
		{"with_check_refused", settleIn{check: pg4Hex32("c"), preimageFile: validPreFile, receivedTo: pg4SynthNodeID, status: legSettled, ref: paymentRefFlags{Type: "ln.payment_hash"}}, ""},
		{"with_reverses_refused", settleIn{reverses: pg4Hex32("r"), preimageFile: validPreFile, receivedTo: pg4SynthNodeID, status: legSettled, ref: paymentRefFlags{Type: "ln.payment_hash"}}, ""},
		{"wrong_status_refused", settleIn{preimageFile: validPreFile, receivedTo: pg4SynthNodeID, status: legPending, ref: paymentRefFlags{Type: "ln.payment_hash"}}, ""},
		{"wrong_type_refused", settleIn{preimageFile: validPreFile, receivedTo: pg4SynthNodeID, status: legSettled, ref: paymentRefFlags{Type: "x402.transaction"}}, ""},
		{"bad_node_id_refused", settleIn{preimageFile: validPreFile, receivedTo: "not-a-node", status: legSettled, ref: paymentRefFlags{Type: "ln.payment_hash"}}, ""},
		{"missing_file_refused", settleIn{preimageFile: filepath.Join(preDir, "missing.hex"), receivedTo: pg4SynthNodeID, status: legSettled, ref: paymentRefFlags{Type: "ln.payment_hash"}}, ""},
		{"bad_preimage_hex_refused", settleIn{preimageFile: badPreFile, receivedTo: pg4SynthNodeID, status: legSettled, ref: paymentRefFlags{Type: "ln.payment_hash"}}, ""},
		{"valid_file_trimmed", settleIn{preimageFile: validPreFile, receivedTo: pg4SynthNodeID, status: legSettled, ref: paymentRefFlags{Type: "ln.payment_hash"}}, ""},
		{"valid_stdin", settleIn{preimageFile: "-", receivedTo: pg4SynthNodeID, status: legSettled, ref: paymentRefFlags{Type: "ln.payment_hash"}}, pg4SynthPreimage + "\n"},
	} {
		cmd, _, _ := pg4NewJSONCommand(t, tc.stdin)
		inCopy := tc.in
		pErr := readPreimageFlags(cmd, &inCopy)
		row := pg4PreimageFlagCase{Name: tc.name}
		if pErr != nil {
			k, txt, safe := pg4ErrInfo(pErr)
			row.ErrorKind = k
			row.Error = pg4NormPath(txt, preDir)
			row.SafeError = pg4NormPath(safe, preDir)
		} else {
			row.Preimage = inCopy.preimage
		}
		fix.ReadPreimageFlags = append(fix.ReadPreimageFlags, row)
	}

	// 12. dealSettleCommand CLI flag-validation refusals (fail before store open).
	dummyProf := cli.Profile{Name: "pg4-settle-flags", Type: "sqlite", Namespace: "deal"}
	flagDir := t.TempDir()
	dummyProf.Connection.Database = filepath.Join(flagDir, "unused.db")
	validHex := pg4Hex32("flag-hex")
	validStaple := historyStaple(t)
	validStapleDir := filepath.Dir(validStaple.path)
	for _, tc := range []struct {
		name         string
		args         []string
		wantContains string
	}{
		{"bad_rail", []string{"settle", "--deal", pg4DealID, "--rail", "UPPER_RAIL"}, ""},
		{"bad_deal_id", []string{"settle", "--deal", "not-a-deal"}, ""},
		{"bad_check_hex", []string{"settle", "--deal", pg4DealID, "--check", "short"}, ""},
		{"bad_reverses_hex", []string{"settle", "--deal", pg4DealID, "--reverses", "short"}, ""},
		{"bad_supersedes_hex", []string{"settle", "--deal", pg4DealID, "--supersedes", "short"}, ""},
		{"bad_second_refund_after_hex", []string{"settle", "--deal", pg4DealID, "--second-refund-after", "short"}, ""},
		{"finish_check_record_without_check", []string{"settle", "--deal", pg4DealID, "--finish-check-record"}, ""},
		{"check_record_request_without_finish", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--check-record-request", "req.json"}, ""},
		{"sent_without_check", []string{"settle", "--deal", pg4DealID, "--sent"}, ""},
		{"cash_with_check", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--payment-ref-type", xdealv1.CashType}, ""},
		{"no_payment_ref_on_sent", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--no-payment-ref"}, ""},
		{"approval_without_sent", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "settled", "--approval", "a.json", "--out", "o.json"}, ""},
		{"sent_with_rail", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--rail", "lightning"}, ""},
		{"sent_with_out", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--out", "o.json"}, ""},
		{"payer_pending_status", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "pending", "--out", "o.json"}, ""},
		{"payer_status_with_second_refund_after", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "settled", "--second-refund-after", validHex, "--out", "o.json"}, ""},
		{"payer_with_received_flag", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--received", "100"}, ""},
		{"payee_with_routing_fee", []string{"settle", "--deal", pg4DealID, "--status", "settled", "--received", "100", "--receive-fee", "0", "--routing-fee", "5", "--out", "o.json"}, ""},
		{"payee_bad_status", []string{"settle", "--deal", pg4DealID, "--status", "reversed", "--received", "100", "--receive-fee", "0", "--out", "o.json"}, ""},
		{"payee_missing_receive_fee", []string{"settle", "--deal", pg4DealID, "--status", "settled", "--received", "100", "--out", "o.json"}, ""},
		{"missing_out", []string{"settle", "--deal", pg4DealID, "--status", "settled", "--received", "100", "--receive-fee", "0"}, ""},
		{"history_unreadable_without_sent", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "settled", "--history", "missing.json", "--out", "o.json"}, ""},
		{"history_goes_with_sent", append([]string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "settled", "--out", "o.json"}, validStaple.args()...), "--history goes with --sent"},
	} {
		_, _, cErr := pg4RunCLIProfile(t, dummyProf, "", tc.args...)
		require.Error(t, cErr, tc.name)
		k, txt, safe := pg4ErrInfo(cErr)
		if tc.wantContains != "" {
			require.Contains(t, txt, tc.wantContains, tc.name)
		}
		fix.CLIFlagRefusals = append(fix.CLIFlagRefusals, pg4ErrCase{
			Name:      tc.name,
			ErrorKind: k,
			Error:     pg4NormPath(txt, flagDir, validStapleDir),
			SafeError: pg4NormPath(safe, flagDir, validStapleDir),
		})
	}

	// Helper to invoke s.settle directly with a deterministic session & cobra.Command.
	runSettleDirect := func(p *pg4Party, in settleIn, visitedFlags map[string]string) (stdout, stderr string, err error) {
		cmd := dealSettleCommand()
		t.Setenv("CAPSULECTL_JSON", "1")
		var outBuf, errBuf bytes.Buffer
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)
		cmd.SetContext(ctx)
		for k, v := range visitedFlags {
			require.NoError(t, cmd.Flags().Set(k, v))
		}
		err = p.session.settle(ctx, cmd, in)
		return outBuf.String(), errBuf.String(), err
	}

	// 13. resolveV1Check & Payer flows (Lightning settled + rerun + in-flight refusal, x402 failed + check-used refusal, merchant-order after-payment settled & --no-payment-ref).
	{
		h := pg4SetupV1Deal(t, "payer-ln-flow", 4500, "USD", true, false, false, nil, nil)
		chkDigest, chkID := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", pg4SynthPayHash, false, "")

		// resolveV1Check cases.
		for _, tc := range []struct {
			name, ref string
		}{
			{"empty", ""},
			{"unknown_passthrough", pg4Hex32("unknown-check")},
			{"check_id_resolves_to_digest", chkID},
			{"digest_passthrough", chkDigest},
		} {
			got, rErr := h.buyer.session.resolveV1Check(ctx, h.dealID, tc.ref)
			row := pg4StringCase{Name: tc.name}
			if rErr != nil {
				row.ErrorKind, row.Error, row.SafeError = pg4ErrInfo(rErr)
			} else {
				row.Value = got
			}
			fix.ResolveV1Check = append(fix.ResolveV1Check, row)
		}

		// a) settle --sent via checkID (exercises resolveV1Check + settleSent) and pins stored send & act rows.
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		out, serr, sErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkID,
			sent:   true,
			ref:    paymentRefFlags{Type: "ln.payment_hash"},
		}, map[string]string{"deal": h.dealID, "check": chkID, "sent": "true", "payment-ref-type": "ln.payment_hash"})
		require.NoError(t, sErr)
		jcs, sum := pg4RawJCS(t, []byte(out))
		send, err := h.buyer.session.store.SendOf(ctx, h.dealID, chkDigest)
		require.NoError(t, err)
		require.NotNil(t, send)
		sendRowJCS, _ := pg4JCS(t, send)
		acts := pg4ActEvents(t, h.buyer.session, h.dealID)
		require.Len(t, acts, 1)
		actLocalJCS, _ := pg4JCS(t, acts[0].Event)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:             "ln_sent",
			StdoutJCS:        jcs,
			StdoutSHA256:     sum,
			Stderr:           serr,
			SendRowJCS:       sendRowJCS,
			ActLocalJCS:      actLocalJCS,
			SendRef:          send.Ref,
			SendLeg:          send.Leg,
			ActCount:         len(acts),
			ActAmountPresent: acts[0].Event.Act.AmountMinor != nil,
			ActAmountMinor:   *acts[0].Event.Act.AmountMinor,
			ActDirection:     acts[0].Event.Act.Direction,
		})

		// b) second --sent while in flight -> refused (CodeSendInFlight), storing nothing.
		evsBefore := len(pg4AllV1Events(t, h.buyer.session, h.dealID))
		_, _, dupErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: "ln.payment_hash"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true", "payment-ref-type": "ln.payment_hash"})
		require.Error(t, dupErr)
		require.Equal(t, evsBefore, len(pg4AllV1Events(t, h.buyer.session, h.dealID)), "refused --sent must store nothing")
		k, txt, safe := pg4ErrInfo(dupErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "ln_second_sent_in_flight_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// b2) existing --out file with other content refused by settleAnswered, leaving file and open send unchanged.
		occupiedOut := pg4WriteTempFile(t, h.buyer.dir, "occupied-payer.json", []byte("do-not-overwrite-payer"))
		_, _, occErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			check:         chkDigest,
			status:        legSettled,
			routingFee:    15,
			hasRoutingFee: true,
			rail:          "lightning",
			statements:    []string{"paid_as_agreed=met"},
			out:           occupiedOut,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "out": occupiedOut})
		require.Error(t, occErr)
		gotOcc, oErr := os.ReadFile(occupiedOut)
		require.NoError(t, oErr)
		require.Equal(t, "do-not-overwrite-payer", string(gotOcc), "existing --out file must stay unchanged on refusal")
		sendStillOpen, err := h.buyer.session.store.SendOf(ctx, h.dealID, chkDigest)
		require.NoError(t, err)
		require.Empty(t, sendStillOpen.Leg, "refused settleAnswered must leave send open")
		k, txt, safe = pg4ErrInfo(occErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "ln_settled_existing_out_refused",
			ErrorKind: k,
			Error:     pg4NormPath(txt, h.buyer.dir),
			SafeError: pg4NormPath(safe, h.buyer.dir),
		})

		// c) --approval on profile with no check plugin -> refused.
		_, _, appErr := runSettleDirect(h.buyer, settleIn{
			dealID:   h.dealID,
			check:    chkDigest,
			sent:     true,
			approval: filepath.Join(h.buyer.dir, "approval.json"),
			ref:      paymentRefFlags{Type: "ln.payment_hash"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true"})
		require.Error(t, appErr)
		k, txt, safe = pg4ErrInfo(appErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "approval_without_plugin_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// d) settle --status settled -> writes payer leg file, seals book record, and closes send.
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		legFile := filepath.Join(h.buyer.dir, "payer-ln-settled.json")
		out, serr, sErr = runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			check:         chkDigest,
			status:        legSettled,
			routingFee:    15,
			hasRoutingFee: true,
			rail:          "lightning",
			statements:    []string{"paid_as_agreed=met"},
			out:           legFile,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "out": legFile})
		require.NoError(t, sErr)
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out, h.buyer.dir)))
		fileRaw, fErr := os.ReadFile(legFile)
		require.NoError(t, fErr)
		fJCS, fSum := pg4RawJCS(t, fileRaw)
		send, err = h.buyer.session.store.SendOf(ctx, h.dealID, chkDigest)
		require.NoError(t, err)
		sendRowJCS, _ = pg4JCS(t, send)
		dNow, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		bookNow, err := h.buyer.session.ownBookV1(ctx, dNow)
		require.NoError(t, err)
		require.Len(t, bookNow, 2)
		bookRecJCS, _ := pg4JCS(t, bookNow[1])
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:          "ln_settled",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			Stderr:        serr,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
			BookRecordJCS: bookRecJCS,
			SendRowJCS:    sendRowJCS,
			SendRef:       send.Ref,
			SendLeg:       send.Leg,
			ActCount:      len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// e) re-run settle --status settled -> idempotent rewrite to the SAME file (Again=true; exercises writePush accepting identical existing file).
		out, serr, sErr = runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			check:         chkDigest,
			status:        legSettled,
			routingFee:    15,
			hasRoutingFee: true,
			rail:          "lightning",
			statements:    []string{"paid_as_agreed=met"},
			out:           legFile,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "out": legFile})
		require.NoError(t, sErr)
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out, h.buyer.dir)))
		fileRawAgain, fErr := os.ReadFile(legFile)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, fileRawAgain)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:             "ln_settled_rerun_idempotent",
			StdoutJCS:        jcs,
			StdoutSHA256:     sum,
			Stderr:           serr,
			OutFileJCS:       fJCS,
			OutFileSHA256:    fSum,
			OutFileRawSHA256: pg4SHA256Hex(fileRawAgain),
		})

		// e2) re-run settle --status settled (Again=true, Before skipped) against an existing file with OTHER non-JSON content -> writePush refuses and leaves file untouched.
		occRerun := pg4WriteTempFile(t, h.buyer.dir, "occupied-rerun.json", []byte("do-not-overwrite-on-rerun"))
		_, _, occRErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			check:         chkDigest,
			status:        legSettled,
			routingFee:    15,
			hasRoutingFee: true,
			rail:          "lightning",
			statements:    []string{"paid_as_agreed=met"},
			out:           occRerun,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "out": occRerun})
		require.Error(t, occRErr)
		gotOccR, oRErr := os.ReadFile(occRerun)
		require.NoError(t, oRErr)
		require.Equal(t, "do-not-overwrite-on-rerun", string(gotOccR))
		rk, rtxt, rsafe := pg4ErrInfo(occRErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "ln_settled_rerun_existing_other_out_refused",
			ErrorKind: rk,
			Error:     pg4NormPath(rtxt, h.buyer.dir),
			SafeError: pg4NormPath(rsafe, h.buyer.dir),
		})

		// e3) re-run settle --status settled against a VALID v1Push JSON file holding a DIFFERENT record ->
		//     exercises `string(was.Record) != string(pair)` in writePush and leaves the existing file untouched.
		otherPushBytes := []byte(`{"record":{"other":"record"}}` + "\n")
		occPush := pg4WriteTempFile(t, h.buyer.dir, "occupied-other-push.json", otherPushBytes)
		_, _, occPErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			check:         chkDigest,
			status:        legSettled,
			routingFee:    15,
			hasRoutingFee: true,
			rail:          "lightning",
			statements:    []string{"paid_as_agreed=met"},
			out:           occPush,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "out": occPush})
		require.Error(t, occPErr)
		gotOccP, oPErr := os.ReadFile(occPush)
		require.NoError(t, oPErr)
		require.Equal(t, string(otherPushBytes), string(gotOccP))
		pk, ptxt, psafe := pg4ErrInfo(occPErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "ln_settled_rerun_existing_other_push_record_refused",
			ErrorKind: pk,
			Error:     pg4NormPath(ptxt, h.buyer.dir),
			SafeError: pg4NormPath(psafe, h.buyer.dir),
		})

		// Also capture StoredMemberReads (ownSettleMember + legReceived + missing seq).
		d, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		rawMem, err := h.buyer.session.ownSettleMember(ctx, d, 2)
		require.NoError(t, err)
		mJCS, mSum := pg4RawJCS(t, rawMem)
		fix.StoredMemberReads = append(fix.StoredMemberReads, pg4StoredMemberCase{
			Name:         "own_settle_member_payer_seq2",
			MemberJCS:    mJCS,
			MemberSHA256: mSum,
		})
		_, missErr := h.buyer.session.ownSettleMember(ctx, d, 99)
		require.Error(t, missErr)
		mk, mtxt, msafe := pg4ErrInfo(missErr)
		fix.StoredMemberReads = append(fix.StoredMemberReads, pg4StoredMemberCase{
			Name:      "own_settle_member_missing_seq",
			ErrorKind: mk,
			Error:     mtxt,
			SafeError: msafe,
		})
	}

	// Payer x402 failed flow (releases spend via failedActStep, check becomes used).
	{
		h := pg4SetupV1Deal(t, "payer-x402-failed", 4500, "USD", true, false, false, nil, nil)
		nonce := pg4Hex32("x402-nonce")
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", nonce, false, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		out, serr, sErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: "x402.transaction", Network: pg4X402Network},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true", "payment-ref-type": "x402.transaction", "payment-ref-network": pg4X402Network})
		require.NoError(t, sErr)
		jcs, sum := pg4RawJCS(t, []byte(out))
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:         "x402_sent",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
			Stderr:       serr,
		})

		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		failedFile := filepath.Join(h.buyer.dir, "payer-x402-failed.json")
		out, serr, sErr = runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			status: legFailed,
			rail:   xdealv1.RailSimulated,
			ref:    paymentRefFlags{Value: pg4X402Tx, Network: pg4X402Network},
			out:    failedFile,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legFailed, "payment-ref": pg4X402Tx, "out": failedFile})
		require.NoError(t, sErr)
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out, h.buyer.dir)))
		fileRaw, fErr := os.ReadFile(failedFile)
		require.NoError(t, fErr)
		fJCS, fSum := pg4RawJCS(t, fileRaw)
		acts := pg4ActEvents(t, h.buyer.session, h.dealID)
		require.Len(t, acts, 1)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:             "x402_failed_releases_spend",
			StdoutJCS:        jcs,
			StdoutSHA256:     sum,
			Stderr:           serr,
			OutFileJCS:       fJCS,
			OutFileSHA256:    fSum,
			ActCount:         len(acts),
			ActAmountPresent: acts[0].Event.Act.AmountMinor != nil,
			ActDirection:     acts[0].Event.Act.Direction,
		})

		// Second --sent on failed check -> check_used refusal.
		_, _, usedErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: "x402.transaction", Network: pg4X402Network},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true"})
		require.Error(t, usedErr)
		k, txt, safe := pg4ErrInfo(usedErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "x402_failed_check_used_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// Simulate a stopped run where the failed payer leg was sealed on the book
		// before CloseSend cleared its local act's amount and direction ->
		// reconcileV1Settle must close the send AND run failedActStep!
		dFail, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		bookFail, err := h.buyer.session.ownBookV1(ctx, dFail)
		require.NoError(t, err)
		require.Len(t, bookFail, 2)
		failBody, ok := settleOf(bookFail[1])
		require.True(t, ok)
		failLegDigest, err := xdealv1.Digest(bookFail[1])
		require.NoError(t, err)
		_, err = h.buyer.session.db.ExecContext(ctx, `UPDATE deal_v1_sends SET leg_digest='' WHERE deal_id=? AND check_digest=?`, h.dealID, chkDigest)
		require.NoError(t, err)
		actRow := acts[0]
		actRow.Event.Act.AmountMinor = pg4Int64Ptr(4500)
		actRow.Event.Act.Direction = "out"
		restoredAct, mErr := json.Marshal(actRow.Event)
		require.NoError(t, mErr)
		_, err = h.buyer.session.db.ExecContext(ctx, `UPDATE deal_v1_events SET local=? WHERE deal_id=? AND n=?`, string(restoredAct), h.dealID, actRow.Event.N)
		require.NoError(t, err)
		evsFailBefore, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		evsFailAfter, recFailErr := h.buyer.session.reconcileV1Settle(ctx, h.dealID, bookFail, evsFailBefore, bookFail[1], failBody, failLegDigest)
		require.NoError(t, recFailErr)
		sendFailAfter, err := h.buyer.session.store.SendOf(ctx, h.dealID, chkDigest)
		require.NoError(t, err)
		var failedActs []sealedEvent
		for _, se := range evsFailAfter {
			if se.Event.Kind == "act" {
				failedActs = append(failedActs, se)
			}
		}
		require.Len(t, failedActs, 1)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:             "x402_failed_reconcile_releases_spend",
			SendLeg:          sendFailAfter.Leg,
			ActCount:         len(failedActs),
			ActAmountPresent: failedActs[0].Event.Act.AmountMinor != nil,
			ActDirection:     failedActs[0].Event.Act.Direction,
		})
	}

	// Payer merchant-order after-payment (--no-payment-ref) flow.
	{
		h := pg4SetupV1Deal(t, "payer-merchant-noref", 4500, "USD", true, true, false, nil, nil)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "", true, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		out, _, sErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true"})
		require.NoError(t, sErr)
		jcs, sum := pg4RawJCS(t, []byte(out))
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:         "merchant_after_payment_sent",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
		})

		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		outPath := filepath.Join(h.buyer.dir, "merchant-noref.json")
		out, _, sErr = runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			status: legSettled,
			noRef:  true,
			out:    outPath,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "no-payment-ref": "true", "out": outPath})
		require.NoError(t, sErr)
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out, h.buyer.dir)))
		fileRaw, fErr := os.ReadFile(outPath)
		require.NoError(t, fErr)
		fJCS, fSum := pg4RawJCS(t, fileRaw)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:          "merchant_after_payment_settled_no_ref",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
		})
	}

	// Payer guard rails inside settle / settleSent:
	// (1) multi-row offer with --row, --mark, --remedy-row (each flag alters the sealed record);
	// (2) refuseRealMoneyOnSimulated inside settleSent;
	// (3) refuseStaleApproval inside settleSent;
	// (4) recheckAtSend refusal when --history is passed on a check that read no History;
	// (5) accounts.check refusal when a flag carries the deal's recorded bank account.
	{
		depOwed, _ := json.Marshal(struct {
			AmountMinor int64  `json:"amount_minor"`
			Currency    string `json:"currency"`
		}{AmountMinor: 4500, Currency: "USD"})
		extra := []xdealv1.Row{
			{
				ID:         "deposit",
				OwedBy:     xdealv1.RoleBuyer,
				Owed:       depOwed,
				Recomputed: false,
				Due:        xdealv1.Date{At: "2026-02-12T23:59:59Z"},
				WindowEnd:  xdealv1.Date{At: "2026-02-15T23:59:59Z"},
			},
		}
		named := map[string]xdealv1.Named{
			"deposit_sent": {Side: xdealv1.RoleBuyer, Latest: "2026-02-15T23:59:59Z"},
		}
		h := pg4SetupV1Deal(t, "payer-flags-row-mark-remedy", 4500, "USD", true, false, false, extra, named)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "DEP-ORD-1", false, "")

		// Omitting --row on a 2-payment-row offer fails; passing --row deposit + --mark + --remedy-row succeeds and pins all three in the book record.
		// Also verify --sent refuses invalid --statement, invalid --mark, and invalid --remedy-row (so dropping Statements/Marks/RemedyRow in settleSent fails).
		for _, badTC := range []struct {
			name string
			in   settleIn
		}{
			{
				"settle_sent_invalid_statement_refused",
				settleIn{dealID: h.dealID, check: chkDigest, row: "deposit", sent: true, statements: []string{"no_such_row=met"}, ref: paymentRefFlags{Type: "acp.order_id", Value: "DEP-ORD-1"}},
			},
			{
				"settle_sent_invalid_mark_refused",
				settleIn{dealID: h.dealID, check: chkDigest, row: "deposit", sent: true, marks: []string{"no_such_mark"}, ref: paymentRefFlags{Type: "acp.order_id", Value: "DEP-ORD-1"}},
			},
			{
				"settle_sent_invalid_remedy_row_refused",
				settleIn{dealID: h.dealID, check: chkDigest, row: "deposit", sent: true, remedyRow: "no_such_row", ref: paymentRefFlags{Type: "acp.order_id", Value: "DEP-ORD-1"}},
			},
		} {
			_, _, bErr := runSettleDirect(h.buyer, badTC.in, map[string]string{"deal": h.dealID, "check": chkDigest, "row": "deposit", "sent": "true"})
			require.Error(t, bErr, badTC.name)
			bk, btxt, bsafe := pg4ErrInfo(bErr)
			fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
				Name:      badTC.name,
				ErrorKind: bk,
				Error:     btxt,
				SafeError: bsafe,
			})
		}

		_, _, noRowErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: "acp.order_id", Value: "DEP-ORD-1"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true"})
		require.Error(t, noRowErr)
		k, txt, safe := pg4ErrInfo(noRowErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "multi_row_missing_row_flag_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		_, _, sErr := runSettleDirect(h.buyer, settleIn{
			dealID:    h.dealID,
			check:     chkDigest,
			row:       "deposit",
			sent:      true,
			marks:     []string{"deposit_sent"},
			remedyRow: "paid_as_agreed",
			ref:       paymentRefFlags{Type: "acp.order_id", Value: "DEP-ORD-1"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "row": "deposit", "sent": "true"})
		require.NoError(t, sErr)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		outRowFile := filepath.Join(h.buyer.dir, "deposit-settled.json")
		out, _, sErr := runSettleDirect(h.buyer, settleIn{
			dealID:    h.dealID,
			check:     chkDigest,
			row:       "deposit",
			status:    legSettled,
			marks:     []string{"deposit_sent"},
			remedyRow: "paid_as_agreed",
			out:       outRowFile,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "row": "deposit", "status": legSettled, "out": outRowFile})
		require.NoError(t, sErr)
		jcs, sum := pg4RawJCS(t, []byte(pg4NormPath(out, h.buyer.dir)))
		rawF, fErr := os.ReadFile(outRowFile)
		require.NoError(t, fErr)
		fJCS, fSum := pg4RawJCS(t, rawF)
		dNow, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		bookNow, err := h.buyer.session.ownBookV1(ctx, dNow)
		require.NoError(t, err)
		bRecJCS, _ := pg4JCS(t, bookNow[len(bookNow)-1])
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:          "multi_row_with_row_mark_remedy_settled",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
			BookRecordJCS: bRecJCS,
		})
	}

	// settleSent refuses real Lightning ref on a simulated check (refuseRealMoneyOnSimulated inside settleSent).
	{
		h := pg4SetupV1Deal(t, "payer-sim-ln-refused", 4500, "USD", true, false, false, nil, nil)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", pg4SynthPayHash, false, xdealv1.RailSimulated)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		_, _, simErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: "ln.payment_hash"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true"})
		require.Error(t, simErr)
		k, txt, safe := pg4ErrInfo(simErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_simulated_check_ln_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// settleSent refuses stale approval (approval with Reason != "") and recheckAtSend unexpected --history.
	{
		h := pg4SetupV1Deal(t, "payer-stale-and-recheck", 4500, "USD", true, false, false, nil, nil)
		chk1, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "ORD-CAP-1", false, "")
		chk2, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "ORD-CAP-2", false, "")

		// Mark chk1's local approval event with a non-empty Reason so refuseStaleApproval fires at --sent.
		evs, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		var appN int64
		for _, se := range evs {
			if se.Event.Kind == "approval" {
				appN = se.Event.N
				break
			}
		}
		require.NotZero(t, appN)
		var appLocal string
		require.NoError(t, h.buyer.session.db.QueryRowContext(ctx, `SELECT local FROM deal_v1_events WHERE deal_id=? AND n=?`, h.dealID, appN).Scan(&appLocal))
		var appEv dealEvent
		require.NoError(t, json.Unmarshal([]byte(appLocal), &appEv))
		appEv.Approval.Reason = "superseded by newer card"
		patchedLocal, mErr := json.Marshal(appEv)
		require.NoError(t, mErr)
		_, err = h.buyer.session.db.ExecContext(ctx, `UPDATE deal_v1_events SET local=? WHERE deal_id=? AND n=?`, string(patchedLocal), h.dealID, appN)
		require.NoError(t, err)

		_, _, staleErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chk1,
			sent:   true,
			ref:    paymentRefFlags{Type: "acp.order_id", Value: "ORD-CAP-1"},
		}, map[string]string{"deal": h.dealID, "check": chk1, "sent": "true"})
		require.Error(t, staleErr)
		k, txt, safe := pg4ErrInfo(staleErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_stale_approval_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// Pass an unexpected --history on chk2 (which read no History) -> recheckAtSend refuses it!
		_, _, rechErr := runSettleDirect(h.buyer, settleIn{
			dealID:  h.dealID,
			check:   chk2,
			sent:    true,
			history: &receivedHistory{},
			ref:     paymentRefFlags{Type: "acp.order_id", Value: "ORD-CAP-2"},
		}, map[string]string{"deal": h.dealID, "check": chk2, "sent": "true"})
		require.Error(t, rechErr)
		k, txt, safe = pg4ErrInfo(rechErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_recheck_unexpected_history_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// historyErr passed to settleSent -> returned after check-record recovery.
		_, _, hErr := runSettleDirect(h.buyer, settleIn{
			dealID:     h.dealID,
			check:      chk2,
			sent:       true,
			historyErr: cli.InputError("cannot read --history missing.json"),
			ref:        paymentRefFlags{Type: "acp.order_id", Value: "ORD-CAP-2"},
		}, map[string]string{"deal": h.dealID, "check": chk2, "sent": "true"})
		require.Error(t, hErr)
		k, txt, safe = pg4ErrInfo(hErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_history_err_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// Take back the yes on a paused check answered by the user (yes, then hold/no) ->
		// SendPayment returns ErrAnsweredNo and settleSent appends ". This send was not recorded..."
		const pauseCard = "Approve $45 payment to Kettle Shop"
		evsForNo, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		noSnap := dealSnapshot{
			Action:             "pay",
			AmountMinor:        pg4Int64Ptr(4500),
			AuthorizedMaxMinor: pg4Int64Ptr(4500),
			Terms:              &dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(4500), Currency: "USD"},
			Recourse:           &dealRecourse{Rail: "lightning", Refundable: pg4BoolPtr(false)},
			PaymentRef:         "ORD-TAKEBACK-1",
		}
		require.NoError(t, v1CheckInput(&noSnap))
		noState, err := foldDeal(evsForNo)
		require.NoError(t, err)
		noEval := evaluateDeal(noState, noSnap)
		require.Equal(t, "pause", noEval.Verdict)
		sealedNoSnap, err := h.buyer.session.sealV1(ctx, h.dealID, evsForNo, dealEvent{Kind: "snapshot", Snapshot: &noSnap}, false)
		require.NoError(t, err)
		chkTakeBack := sealedNoSnap.Digest
		evsForNo, err = h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		sealedNoChk, err := h.buyer.session.sealV1(ctx, h.dealID, evsForNo, dealEvent{
			Kind: "check",
			Check: &dealCheckResult{
				Snapshot:    sealedNoSnap.CapsuleID,
				Verdict:     noEval.Verdict,
				Differences: noEval.Differences,
				Options:     noEval.Options,
				Card:        pauseCard,
			},
		}, false)
		require.NoError(t, err)
		evsForNo, err = h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		_, err = h.buyer.session.sealV1(ctx, h.dealID, evsForNo, dealEvent{
			Kind: "approval",
			Approval: &dealApproval{
				Check:     sealedNoChk.CapsuleID,
				Choice:    "proceed",
				Approver:  "user",
				Proceed:   true,
				Said:      "yes, pay it",
				ShownCard: pauseCard,
			},
		}, false)
		require.NoError(t, err)
		evsForNo, err = h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		_, err = h.buyer.session.sealV1(ctx, h.dealID, evsForNo, dealEvent{
			Kind: "approval",
			Approval: &dealApproval{
				Check:     sealedNoChk.CapsuleID,
				Choice:    "hold",
				Approver:  "user",
				Proceed:   false,
				Said:      "no, do not pay",
				ShownCard: pauseCard,
			},
		}, false)
		require.NoError(t, err)
		evsBeforeNo := len(pg4AllV1Events(t, h.buyer.session, h.dealID))
		_, _, ansNoErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkTakeBack,
			sent:   true,
			ref:    paymentRefFlags{Type: "acp.order_id", Value: "ORD-TAKEBACK-1"},
		}, map[string]string{"deal": h.dealID, "check": chkTakeBack, "sent": "true"})
		require.Error(t, ansNoErr)
		require.Contains(t, ansNoErr.Error(), "This send was not recorded")
		require.Equal(t, evsBeforeNo, len(pg4AllV1Events(t, h.buyer.session, h.dealID)), "ErrAnsweredNo must store nothing")
		k, txt, safe = pg4ErrInfo(ansNoErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_answered_no_not_recorded_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// settleSent retailAtSend refusal: a pay check made BEFORE a retail admission event is refused by retailAtSend.
	{
		h := pg4SetupV1Deal(t, "payer-retail-at-send", 4500, "USD", true, false, false, nil, nil)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "ORD-RET-1", false, "")
		evsRet, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		admitDig := pg4Hex32("retail-admit-digest")
		_, err = h.buyer.session.storeV1(ctx, h.dealID, h.buyer.session.v1LocalStep(h.dealID, evsRet, dealEvent{
			Kind: "admission",
			Admission: &dealAdmission{
				PackID:      "asg/admission_retail/1.0.0",
				PackDigest:  retailPacks["asg/admission_retail/1.0.0"],
				AdmitDigest: admitDig,
				Inputs:      json.RawMessage(`{}`),
				Output:      json.RawMessage(`{}`),
				Pack:        json.RawMessage(`{}`),
				Shop:        []string{"kettle.example"},
			},
		}, h.buyer.now.UTC().Format(time.RFC3339), admitDig))
		require.NoError(t, err)
		_, _, retErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: merchantOrderType, Origin: "https://kettle.example", Value: "ORD-RET-1"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true"})
		require.Error(t, retErr)
		require.Contains(t, retErr.Error(), "before this deal was admitted under the retail rules")
		k, txt, safe := pg4ErrInfo(retErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_retail_check_before_admission_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// settle / settleSent / settleAnswered account checks:
	// (1) typed flag carries bank account (settle top-level check);
	// (2) --sent omits --payment-ref and inherits bank account from check's PaymentRef (RefFor check);
	// (3) --status omits --payment-ref and inherits bank account from bound send.RefJSON (LegRef check, before sealing).
	{
		h := pg4SetupV1Deal(t, "payer-account-gate", 4500, "USD", true, false, false, nil, nil)
		const iban = "GB29NWBK60161331926819"
		const acctRef = "BANK29NWBK6016"
		// openV1 calls notedAccounts on intent.Asked.Conditions["bank_account"], creating deal_account_keys automatically.
		openingRaw := []byte(`{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example","payee":"Kettle Shop"},"recourse":{"rail":"card","refundable":true}}`)
		intentRaw := []byte(`{"verbatim":"buy lamp","party_role":"buyer","max_total_minor":9000,"asked":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"bank_account":"` + iban + `"}}}`)
		_, oErr := h.buyer.session.openV1(ctx, h.dealID, intentRaw, openingRaw)
		require.NoError(t, oErr)
		_, _, accErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "acp.order_id", Value: iban},
			out:           filepath.Join(h.buyer.dir, "acc.json"),
		}, map[string]string{"deal": h.dealID, "payment-ref": iban})
		require.Error(t, accErr)
		k, txt, safe := pg4ErrInfo(accErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "account_gate_refuses_bank_account_in_flag",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// Check records acctRef as PaymentRef; --sent omits --payment-ref (so top-level visited-flag check passes),
		// sendRef inherits p.Value = acctRef, and RefFor's in.accounts.check([]byte(p.Value)) refuses!
		hRef := pg4SetupV1Deal(t, "payer-ref-account-gate", 4500, "USD", true, false, false, nil, nil)
		_, oRefErr := hRef.buyer.session.openV1(ctx, hRef.dealID,
			[]byte(`{"verbatim":"buy lamp","party_role":"buyer","max_total_minor":9000,"asked":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"bank_account":"`+acctRef+`"}}}`),
			openingRaw,
		)
		require.NoError(t, oRefErr)
		chkAcct, _ := pg4AddBuyerCheck(t, hRef, "pay", 4500, "USD", acctRef, false, "")
		evsBeforeRef := len(pg4AllV1Events(t, hRef.buyer.session, hRef.dealID))
		_, _, refAccErr := runSettleDirect(hRef.buyer, settleIn{
			dealID: hRef.dealID,
			check:  chkAcct,
			sent:   true,
			ref:    paymentRefFlags{Type: "acp.order_id"},
		}, map[string]string{"deal": hRef.dealID, "check": chkAcct, "sent": "true", "payment-ref-type": "acp.order_id"})
		require.Error(t, refAccErr)
		require.Contains(t, refAccErr.Error(), "bank account number")
		require.Equal(t, evsBeforeRef, len(pg4AllV1Events(t, hRef.buyer.session, hRef.dealID)), "RefFor account refusal must store nothing")
		k, txt, safe = pg4ErrInfo(refAccErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_sent_account_in_inherited_check_ref_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// Answered leg: deal records acctRef as its bank account; an in-flight send (e.g., opened before
		// the account gate) holds acctRef in send.RefJSON; settleAnswered omits --payment-ref in visited flags
		// -> top-level visited-flag check passes, and LegRef's in.accounts.check(raw) refuses BEFORE sealing.
		hAns := pg4SetupV1Deal(t, "payer-answered-account-gate", 4500, "USD", true, false, false, nil, nil)
		_, oAnsErr := hAns.buyer.session.openV1(ctx, hAns.dealID,
			[]byte(`{"verbatim":"buy lamp","party_role":"buyer","max_total_minor":9000,"asked":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"bank_account":"`+acctRef+`"}}}`),
			openingRaw,
		)
		require.NoError(t, oAnsErr)
		chkAns, _ := pg4AddBuyerCheck(t, hAns, "pay", 4500, "USD", "ORD-CLEAN-1", false, "")
		hAns.buyer.now = hAns.buyer.now.Add(1 * time.Minute)
		_, _, openSendErr := runSettleDirect(hAns.buyer, settleIn{
			dealID: hAns.dealID,
			check:  chkAns,
			sent:   true,
			ref:    paymentRefFlags{Type: "acp.order_id"},
		}, map[string]string{"deal": hAns.dealID, "check": chkAns, "sent": "true", "payment-ref-type": "acp.order_id"})
		require.NoError(t, openSendErr)
		_, err := hAns.buyer.session.db.ExecContext(ctx,
			`UPDATE deal_v1_sends SET ref_value=?, ref_json=? WHERE deal_id=? AND check_digest=?`,
			acctRef, `{"type":"acp.order_id","value":"`+acctRef+`"}`, hAns.dealID, chkAns,
		)
		require.NoError(t, err)

		dAns, err := hAns.buyer.session.v1DealOf(ctx, hAns.dealID)
		require.NoError(t, err)
		bookBeforeAns, err := hAns.buyer.session.ownBookV1(ctx, dAns)
		require.NoError(t, err)
		ansOutFile := filepath.Join(hAns.buyer.dir, "ans-iban.json")
		_, _, legAccErr := runSettleDirect(hAns.buyer, settleIn{
			dealID: hAns.dealID,
			check:  chkAns,
			status: legSettled,
			out:    ansOutFile,
		}, map[string]string{"deal": hAns.dealID, "check": chkAns, "status": legSettled, "out": ansOutFile})
		require.Error(t, legAccErr)
		require.Contains(t, legAccErr.Error(), "bank account number")
		bookAfterAns, err := hAns.buyer.session.ownBookV1(ctx, dAns)
		require.NoError(t, err)
		require.Len(t, bookAfterAns, len(bookBeforeAns), "LegRef account refusal must stop before sealing a book record")
		sendStillAns, err := hAns.buyer.session.store.SendOf(ctx, hAns.dealID, chkAns)
		require.NoError(t, err)
		require.Empty(t, sendStillAns.Leg, "LegRef account refusal must leave send open")
		k, txt, safe = pg4ErrInfo(legAccErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "settle_answered_account_in_bound_send_ref_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// Seller refund on a cancel check with a cancellation fee (evidencebook#743):
	// (1) --sent refuses (fee bearer unspecified);
	// (2) a pre-#743 open send row completes via settleAnswered and prints the exact AmountNotChecked note to stderr.
	{
		h := pg4SetupV1Deal(t, "seller-cancel-fee-note", 4500, "USD", true, false, false, nil, nil)
		// Seller seals received payee leg first.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		recFile := filepath.Join(h.seller.dir, "seller-received.json")
		recOut, _, rErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash},
			out:           recFile,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": recFile})
		require.NoError(t, rErr)
		var recRes struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(recOut), &recRes))

		// Seller opens intent and seals passing cancel check with fee_minor=500.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, err := h.seller.session.openV1(ctx, h.dealID,
			[]byte(`{"verbatim":"sell lamp","party_role":"seller","asked":{"item":"lamp","price_minor":4500,"currency":"USD"}}`),
			[]byte(`{"type":"purchase","who":{"name":"Example Buyer","domain":"buyer.example"},"recourse":{"rail":"lightning","refundable":true}}`),
		)
		require.NoError(t, err)
		sEvs, err := h.seller.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		cancelSnap := dealSnapshot{
			Action:      "cancel",
			AmountMinor: pg4Int64Ptr(4500),
			FeeMinor:    pg4Int64Ptr(500),
			Terms:       &dealTerms{Item: "lamp", PriceMinor: pg4Int64Ptr(4500), Currency: "USD"},
		}
		require.NoError(t, v1CheckInput(&cancelSnap))
		sState, err := foldDeal(sEvs)
		require.NoError(t, err)
		sEval := evaluateDeal(sState, cancelSnap)
		require.Equal(t, "pass", sEval.Verdict)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		sealedCancelSnap, err := h.seller.session.sealV1(ctx, h.dealID, sEvs, dealEvent{Kind: "snapshot", Snapshot: &cancelSnap}, false)
		require.NoError(t, err)
		cancelDigest := sealedCancelSnap.Digest
		sEvs, err = h.seller.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		sealedCancelChk, err := h.seller.session.sealV1(ctx, h.dealID, sEvs, dealEvent{
			Kind:  "check",
			Check: &dealCheckResult{Snapshot: sealedCancelSnap.CapsuleID, Verdict: sEval.Verdict, Differences: sEval.Differences},
		}, false)
		require.NoError(t, err)
		sEvs, err = h.seller.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, err = h.seller.session.sealV1(ctx, h.dealID, sEvs, dealEvent{
			Kind:     "approval",
			Approval: &dealApproval{Check: sealedCancelChk.CapsuleID, Choice: "proceed", Approver: "standing_intent", Proceed: true},
		}, false)
		require.NoError(t, err)

		// (a) Refund --sent on cancel check with cancellation fee -> refused (evidencebook#743).
		refHash := pg4Hex32("seller-cancel-fee-ref")
		_, _, feeSentErr := runSettleDirect(h.seller, settleIn{
			dealID:   h.dealID,
			check:    cancelDigest,
			reverses: recRes.Digest,
			sent:     true,
			ref:      paymentRefFlags{Type: "ln.payment_hash", Value: refHash},
		}, map[string]string{"deal": h.dealID, "check": cancelDigest, "reverses": recRes.Digest, "sent": "true"})
		require.Error(t, feeSentErr)
		require.Contains(t, feeSentErr.Error(), "evidencebook#743")
		k, txt, safe := pg4ErrInfo(feeSentErr)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:      "seller_refund_cancel_fee_sent_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// (b) Pre-#743 open send row on the fee-bearing cancel check -> settleAnswered succeeds and writes exact AmountNotChecked note to stderr.
		var maxN int64
		require.NoError(t, h.seller.session.db.QueryRowContext(ctx, `SELECT max(n) FROM deal_v1_events WHERE deal_id=?`, h.dealID).Scan(&maxN))
		_, err = h.seller.session.db.ExecContext(ctx,
			`INSERT INTO deal_v1_sends (deal_id, check_digest, event_n, amount_minor, currency, ref_type, ref_value, ref_json, reverses) VALUES (?, ?, ?, 4500, 'USD', 'ln.payment_hash', ?, ?, ?)`,
			h.dealID, cancelDigest, maxN, refHash, `{"type":"ln.payment_hash","value":"`+refHash+`"}`, recRes.Digest,
		)
		require.NoError(t, err)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		feeRefFile := filepath.Join(h.seller.dir, "seller-refund-fee.json")
		outFee, errFee, feeAnsErr := runSettleDirect(h.seller, settleIn{
			dealID:   h.dealID,
			check:    cancelDigest,
			reverses: recRes.Digest,
			status:   legSettled,
			out:      feeRefFile,
		}, map[string]string{"deal": h.dealID, "check": cancelDigest, "reverses": recRes.Digest, "status": legSettled, "out": feeRefFile})
		require.NoError(t, feeAnsErr)
		require.Contains(t, errFee, "is not checked (evidencebook#743)")
		jcsFee, sumFee := pg4RawJCS(t, []byte(pg4NormPath(outFee, h.seller.dir)))
		rawFeeF, fErr := os.ReadFile(feeRefFile)
		require.NoError(t, fErr)
		fFeeJCS, fFeeSum := pg4RawJCS(t, rawFeeF)
		dSelFee, err := h.seller.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		bookSelFee, err := h.seller.session.ownBookV1(ctx, dSelFee)
		require.NoError(t, err)
		bFeeJCS, _ := pg4JCS(t, bookSelFee[len(bookSelFee)-1])
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:          "seller_refund_cancel_fee_answered_amount_not_checked_note",
			StdoutJCS:     jcsFee,
			StdoutSHA256:  sumFee,
			Stderr:        errFee,
			OutFileJCS:    fFeeJCS,
			OutFileSHA256: fFeeSum,
			BookRecordJCS: bFeeJCS,
		})
	}

	// 14. Payee flows: pending -> settled with --supersedes, existing --out refusal, simulated narration, Lightning preimage sealed in journal only (and wrong preimage refused).
	{
		h := pg4SetupV1Deal(t, "payee-ln-flow", 4500, "USD", true, false, false, nil, nil)
		// Seller opens its journal intent first (required before sealing a Lightning preimage evidence step).
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, sOpenErr := h.seller.session.openV1(ctx, h.dealID,
			[]byte(`{"verbatim":"sell the synthetic lamp"}`),
			[]byte(`{"type":"purchase","who":{"name":"Example Buyer","domain":"buyer.example"},"recourse":{"rail":"lightning","refundable":false}}`),
		)
		require.NoError(t, sOpenErr)
		// a) Pending payee leg.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		pendFile := filepath.Join(h.seller.dir, "payee-pending.json")
		out, serr, sErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legPending,
			received:      4470,
			receiveFee:    30,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash},
			out:           pendFile,
		}, map[string]string{"deal": h.dealID, "status": legPending, "out": pendFile})
		require.NoError(t, sErr)
		jcs, sum := pg4RawJCS(t, []byte(pg4NormPath(out, h.seller.dir)))
		pendRaw, fErr := os.ReadFile(pendFile)
		require.NoError(t, fErr)
		fJCS, fSum := pg4RawJCS(t, pendRaw)
		var pendOut struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(out), &pendOut))
		fix.PayeeFlows = append(fix.PayeeFlows, pg4SettleFlowCase{
			Name:          "payee_pending",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			Stderr:        serr,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
		})

		// b) Wrong preimage refused (nothing sealed, no --out written).
		dSel, err := h.seller.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		selBookBefore, err := h.seller.session.ownBookV1(ctx, dSel)
		require.NoError(t, err)
		selEvsBefore := len(pg4AllV1Events(t, h.seller.session, h.dealID))
		wrongPreFile := filepath.Join(h.seller.dir, "payee-wrong-pre.json")
		_, _, wpErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			supersedes:    pendOut.Digest,
			received:      4470,
			receiveFee:    30,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash},
			preimage:      pg4Hex32("wrong-preimage"),
			receivedTo:    pg4SynthNodeID,
			out:           wrongPreFile,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": wrongPreFile})
		require.Error(t, wpErr)
		selBookAfter, err := h.seller.session.ownBookV1(ctx, dSel)
		require.NoError(t, err)
		require.Len(t, selBookAfter, len(selBookBefore), "wrong preimage must seal nothing on book")
		require.Equal(t, selEvsBefore, len(pg4AllV1Events(t, h.seller.session, h.dealID)), "wrong preimage must store no journal event")
		_, statErr := os.Stat(wrongPreFile)
		require.True(t, os.IsNotExist(statErr), "wrong preimage must write no --out file")
		k, txt, safe := pg4ErrInfo(wpErr)
		fix.PayeeFlows = append(fix.PayeeFlows, pg4SettleFlowCase{
			Name:      "payee_wrong_preimage_refused",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})

		// b2) Existing --out file with other content refused by settlePayee, leaving file & book unchanged.
		occPayee := pg4WriteTempFile(t, h.seller.dir, "occupied-payee.json", []byte("do-not-overwrite-payee"))
		_, _, occPErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			supersedes:    pendOut.Digest,
			received:      4470,
			receiveFee:    30,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash},
			preimage:      pg4SynthPreimage,
			receivedTo:    pg4SynthNodeID,
			out:           occPayee,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": occPayee})
		require.Error(t, occPErr)
		gotOccP, oErr := os.ReadFile(occPayee)
		require.NoError(t, oErr)
		require.Equal(t, "do-not-overwrite-payee", string(gotOccP), "existing payee --out must stay unchanged on refusal")
		selBookStill, err := h.seller.session.ownBookV1(ctx, dSel)
		require.NoError(t, err)
		require.Len(t, selBookStill, len(selBookBefore), "refused settlePayee must seal nothing")
		k, txt, safe = pg4ErrInfo(occPErr)
		fix.PayeeFlows = append(fix.PayeeFlows, pg4SettleFlowCase{
			Name:      "payee_existing_out_refused",
			ErrorKind: k,
			Error:     pg4NormPath(txt, h.seller.dir),
			SafeError: pg4NormPath(safe, h.seller.dir),
		})

		// c) Settled payee leg superseding pending, with valid synthetic Lightning preimage & --received-to.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		setFile := filepath.Join(h.seller.dir, "payee-settled-preimage.json")
		out, serr, sErr = runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			supersedes:    pendOut.Digest,
			received:      4470,
			receiveFee:    30,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4SynthPayHash},
			preimage:      pg4SynthPreimage,
			receivedTo:    pg4SynthNodeID,
			statements:    []string{"paid_as_agreed=met"},
			out:           setFile,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": setFile})
		require.NoError(t, sErr)
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out, h.seller.dir)))
		setRaw, fErr := os.ReadFile(setFile)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, setRaw)
		// Check preimage is in seller's journal evidence and NOT in pushed file or stdout.
		sEvs, eErr := h.seller.session.v1Events(ctx, h.dealID)
		require.NoError(t, eErr)
		hasProof := false
		for _, se := range sEvs {
			if se.Event.Evidence != nil && se.Event.Evidence.Preimage == pg4SynthPreimage {
				hasProof = true
			}
		}
		require.True(t, hasProof, "preimage must be sealed in seller's journal")
		require.NotContains(t, out, pg4SynthPreimage, "stdout must not print preimage")
		require.NotContains(t, string(setRaw), pg4SynthPreimage, "pushed file must not carry preimage")
		fix.PayeeFlows = append(fix.PayeeFlows, pg4SettleFlowCase{
			Name:            "payee_settled_with_preimage_supersedes",
			StdoutJCS:       jcs,
			StdoutSHA256:    sum,
			Stderr:          serr,
			OutFileJCS:      fJCS,
			OutFileSHA256:   fSum,
			JournalHasProof: hasProof,
		})

		// legReceived read on seller's book (seq 3 = settled payee leg).
		gotAmt, lErr := h.seller.session.legReceived(ctx, h.seller.session.store, h.dealID, 3)
		require.NoError(t, lErr)
		fix.StoredMemberReads = append(fix.StoredMemberReads, pg4StoredMemberCase{
			Name:          "leg_received_payee_seq3",
			ReceivedValue: gotAmt.Value,
			AssetCode:     gotAmt.AssetCode,
			AssetScale:    gotAmt.AssetScale,
		})
	}

	// Payee settled with --rail simulated -> spoken narration uses say.payment_received.amount.simulated.
	{
		h := pg4SetupV1Deal(t, "payee-simulated", 4500, "USD", true, false, false, nil, nil)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		simFile := filepath.Join(h.seller.dir, "payee-sim.json")
		out, serr, sErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			rail:          xdealv1.RailSimulated,
			ref:           paymentRefFlags{Type: "acp.order_id", Value: "sim-order-1"},
			out:           simFile,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "rail": xdealv1.RailSimulated, "out": simFile})
		require.NoError(t, sErr)
		jcs, sum := pg4RawJCS(t, []byte(pg4NormPath(out, h.seller.dir)))
		simRaw, fErr := os.ReadFile(simFile)
		require.NoError(t, fErr)
		fJCS, fSum := pg4RawJCS(t, simRaw)
		fix.PayeeFlows = append(fix.PayeeFlows, pg4SettleFlowCase{
			Name:          "payee_settled_simulated_rail",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			Stderr:        serr,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
		})
	}

	// Payee rerun where the previously sealed pair contains the deal's later-recorded bank account
	// (visited flags omit payment-ref) -> writePush's refuseAccounts blocks writing the file.
	{
		h := pg4SetupV1Deal(t, "payee-writepush-account-gate", 4500, "USD", true, false, false, nil, nil)
		const acctRef = "BANK29NWBK6016"
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		firstOut := filepath.Join(h.seller.dir, "payee-iban-first.json")
		_, _, fErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "acp.order_id", Value: acctRef},
			out:           firstOut,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": firstOut})
		require.NoError(t, fErr)

		// Record acctRef as the deal's bank account AFTER sealing the leg.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, oErr := h.seller.session.openV1(ctx, h.dealID,
			[]byte(`{"verbatim":"sell lamp","party_role":"seller","asked":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"bank_account":"`+acctRef+`"}}}`),
			[]byte(`{"type":"purchase","who":{"name":"Example Buyer","domain":"buyer.example"},"recourse":{"rail":"card","refundable":true}}`),
		)
		require.NoError(t, oErr)

		// Rerun without acctRef in visited flags -> writePush's s.refuseAccounts must refuse and write no file.
		secondOut := filepath.Join(h.seller.dir, "payee-iban-rerun.json")
		_, _, wpAccErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "acp.order_id", Value: acctRef},
			out:           secondOut,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": secondOut})
		require.Error(t, wpAccErr)
		require.Contains(t, wpAccErr.Error(), "bank account number")
		_, stErr := os.Stat(secondOut)
		require.True(t, os.IsNotExist(stErr), "writePush account refusal must write no file")
		k, txt, safe := pg4ErrInfo(wpAccErr)
		fix.PayeeFlows = append(fix.PayeeFlows, pg4SettleFlowCase{
			Name:      "payee_rerun_account_refused_by_write_push",
			ErrorKind: k,
			Error:     txt,
			SafeError: safe,
		})
	}

	// 15. Cash flows: initial settled cash, repeated cash (count 1, count 2 = twice, count 3 = many via --second-payment-after),
	//     correction file superseding cash2, writePush conflict on cashNotRecorded, new statement refusal (CodeCashStatement),
	//     new mark refusal (CodeCashMark both no-mark and held-mark), and repeat after correction refusal (CodeCashCorrected).
	{
		// Independent expected cash-when text for a past date (never calls cashWhen, the function under test).
		expectedPastCashWhen := func(at time.Time) string {
			localAt := at.In(time.Local)
			require.NotEqual(t, time.Now().In(time.Local).Format(time.DateOnly), localAt.Format(time.DateOnly), "test timestamp must be on a past date")
			return "on " + localAt.Format("Jan 2, 2006") + " at " + localAt.Format("15:04")
		}
		lastBookRecJCS := func(p *pg4Party, dealID string) string {
			d, err := p.session.v1DealOf(ctx, dealID)
			require.NoError(t, err)
			bk, err := p.session.ownBookV1(ctx, d)
			require.NoError(t, err)
			require.NotEmpty(t, bk)
			bJCS, _ := pg4JCS(t, bk[len(bk)-1])
			return bJCS
		}

		named := map[string]xdealv1.Named{
			"deposit_paid": {Side: xdealv1.RoleSeller, Latest: "2026-02-15T23:59:59Z"},
			"balance_paid": {Side: xdealv1.RoleSeller, Latest: "2026-02-15T23:59:59Z"},
		}
		h := pg4SetupV1Deal(t, "payee-cash-flow", 2000, "USD", true, false, false, nil, named)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		cash1 := filepath.Join(h.seller.dir, "cash-1.json")
		out, _, sErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cash1,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cash1})
		require.NoError(t, sErr)
		jcs, sum := pg4RawJCS(t, []byte(pg4NormPath(out, h.seller.dir)))
		raw1, fErr := os.ReadFile(cash1)
		require.NoError(t, fErr)
		fJCS, fSum := pg4RawJCS(t, raw1)
		var cash1Out struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(out), &cash1Out))
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:             "cash_first_settled",
			StdoutJCS:        jcs,
			StdoutSHA256:     sum,
			OutFileJCS:       fJCS,
			OutFileSHA256:    fSum,
			OutFileRawSHA256: pg4SHA256Hex(raw1),
			BookRecordJCS:    lastBookRecJCS(h.seller, h.dealID),
		})

		// Repeated cash -> cashNotRecorded (count=1). Independently checks the local-date
		// phrase ("on <Mon D, YYYY> at <HH:MM>") without calling cashWhen, then normalizes
		// it to "<local-cash-when>" so runs match across UTC and non-UTC zones.
		cashRepeat := filepath.Join(h.seller.dir, "cash-repeat.json")
		outRep, _, repErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashRepeat,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashRepeat})
		require.NoError(t, repErr)
		expectedWhen := expectedPastCashWhen(h.seller.now)
		require.Contains(t, outRep, expectedWhen, "cashNotRecorded must include independently expected local date/time")
		normRep := strings.ReplaceAll(pg4NormPath(outRep, h.seller.dir), expectedWhen, "<local-cash-when>")
		jcs, sum = pg4RawJCS(t, []byte(normRep))
		rawRep, fErr := os.ReadFile(cashRepeat)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, rawRep)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:          "cash_repeat_not_recorded_count1",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
		})

		// cashNotRecorded writing to an existing file with OTHER content -> writePush refuses and leaves file unchanged.
		occCash := pg4WriteTempFile(t, h.seller.dir, "occupied-cash.json", []byte("do-not-overwrite-cash"))
		_, _, occCashErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           occCash,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": occCash})
		require.Error(t, occCashErr)
		gotOccCash, oCErr := os.ReadFile(occCash)
		require.NoError(t, oCErr)
		require.Equal(t, "do-not-overwrite-cash", string(gotOccCash))
		ck, ctxt, csafe := pg4ErrInfo(occCashErr)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:      "cash_repeat_existing_other_out_refused",
			ErrorKind: ck,
			Error:     pg4NormPath(ctxt, h.seller.dir),
			SafeError: pg4NormPath(csafe, h.seller.dir),
		})

		// cashNotRecorded writing to a VALID v1Push JSON file holding a DIFFERENT record ->
		// exercises `string(was.Record) != string(pair)` in writePush and leaves it unchanged.
		otherCashPush := []byte(`{"record":{"other":"cash-record"}}` + "\n")
		occCashPush := pg4WriteTempFile(t, h.seller.dir, "occupied-cash-push.json", otherCashPush)
		_, _, occCashPushErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           occCashPush,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": occCashPush})
		require.Error(t, occCashPushErr)
		gotOccCashPush, oCPErr := os.ReadFile(occCashPush)
		require.NoError(t, oCPErr)
		require.Equal(t, string(otherCashPush), string(gotOccCashPush))
		cpk, cptxt, cpsafe := pg4ErrInfo(occCashPushErr)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:      "cash_repeat_existing_other_push_record_refused",
			ErrorKind: cpk,
			Error:     pg4NormPath(cptxt, h.seller.dir),
			SafeError: pg4NormPath(cpsafe, h.seller.dir),
		})

		// Repeated cash carrying a new statement -> CodeCashStatement via cashRefused.
		cashStmt := filepath.Join(h.seller.dir, "cash-stmt.json")
		outStmt, _, stmtErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			statements:    []string{"paid_as_agreed=met"},
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashStmt,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashStmt})
		require.Error(t, stmtErr)
		k, txt, safe := pg4ErrInfo(stmtErr)
		jcs, sum = pg4RawJCS(t, []byte(outStmt))
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:         "cash_repeat_statement_refused",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
			ErrorKind:    k,
			Error:        txt,
			SafeError:    safe,
		})

		// Repeated cash carrying a new mark (when recorded cash has no mark) -> CodeCashMark via cashRefused.
		cashMark := filepath.Join(h.seller.dir, "cash-mark.json")
		outMark, _, markErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			marks:         []string{"deposit_paid"},
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashMark,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashMark})
		require.Error(t, markErr)
		k, txt, safe = pg4ErrInfo(markErr)
		jcs, sum = pg4RawJCS(t, []byte(outMark))
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:         "cash_repeat_mark_refused",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
			ErrorKind:    k,
			Error:        txt,
			SafeError:    safe,
		})

		// Second cash payment confirmed with --second-payment-after cash1Out.Digest -> seals a second 2000 payment (full output + file + book record).
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		cash2 := filepath.Join(h.seller.dir, "cash-2.json")
		out2, _, s2Err := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			secondAfter:   cash1Out.Digest,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cash2,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cash2})
		require.NoError(t, s2Err)
		var cash2Out struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(out2), &cash2Out))
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out2, h.seller.dir)))
		raw2, fErr := os.ReadFile(cash2)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, raw2)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:          "cash_second_payment_with_second_after",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
			BookRecordJCS: lastBookRecJCS(h.seller, h.dealID),
		})

		// Repeat cash with 2 recorded -> cashNotRecorded count=2 ("twice"), pinning full output + file.
		cashRep2 := filepath.Join(h.seller.dir, "cash-rep-2.json")
		outRep2, _, rep2Err := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashRep2,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashRep2})
		require.NoError(t, rep2Err)
		expectedWhen2 := expectedPastCashWhen(h.seller.now)
		require.Contains(t, outRep2, expectedWhen2)
		normRep2 := strings.ReplaceAll(pg4NormPath(outRep2, h.seller.dir), expectedWhen2, "<local-cash-when>")
		jcs, sum = pg4RawJCS(t, []byte(normRep2))
		rawRep2, fErr := os.ReadFile(cashRep2)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, rawRep2)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:          "cash_repeat_not_recorded_count2_twice",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
		})

		// Third cash payment -> pinned full output + file + book record; then repeat triggers cashNotRecorded count=3 ("3 times").
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		cash3 := filepath.Join(h.seller.dir, "cash-3.json")
		out3, _, s3Err := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			secondAfter:   cash2Out.Digest,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cash3,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cash3})
		require.NoError(t, s3Err)
		var cash3Out struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(out3), &cash3Out))
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out3, h.seller.dir)))
		raw3, fErr := os.ReadFile(cash3)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, raw3)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:          "cash_third_payment_with_second_after",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
			BookRecordJCS: lastBookRecJCS(h.seller, h.dealID),
		})

		cashRep3 := filepath.Join(h.seller.dir, "cash-rep-3.json")
		outRep3, _, rep3Err := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashRep3,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashRep3})
		require.NoError(t, rep3Err)
		expectedWhen3 := expectedPastCashWhen(h.seller.now)
		require.Contains(t, outRep3, expectedWhen3)
		normRep3 := strings.ReplaceAll(pg4NormPath(outRep3, h.seller.dir), expectedWhen3, "<local-cash-when>")
		jcs, sum = pg4RawJCS(t, []byte(normRep3))
		rawRep3, fErr := os.ReadFile(cashRep3)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, rawRep3)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:          "cash_repeat_not_recorded_count3_many",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
		})

		// Correct cash2 by superseding it with 1800 -> pin full correction output + file + book record,
		// then repeat the confirmed second-payment call (`secondAfter: cash1Out.Digest`, `received: 2000`) -> CodeCashCorrected via cashRefused!
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		cashCorr := filepath.Join(h.seller.dir, "cash-corrected.json")
		outCorr, _, corrErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      1800,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			supersedes:    cash2Out.Digest,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashCorr,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashCorr})
		require.NoError(t, corrErr)
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(outCorr, h.seller.dir)))
		rawCorr, fErr := os.ReadFile(cashCorr)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, rawCorr)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:          "cash_corrected_supersedes_cash2",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
			BookRecordJCS: lastBookRecJCS(h.seller, h.dealID),
		})

		cashAfterCorr := filepath.Join(h.seller.dir, "cash-after-corr.json")
		outAfterCorr, _, acErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			secondAfter:   cash1Out.Digest,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashAfterCorr,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashAfterCorr})
		require.Error(t, acErr)
		k, txt, safe = pg4ErrInfo(acErr)
		jcs, sum = pg4RawJCS(t, []byte(outAfterCorr))
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:         "cash_repeat_after_correction_refused",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
			ErrorKind:    k,
			Error:        txt,
			SafeError:    safe,
		})

		// Supersede cash3 (the LAST 2000-minor leg) with 1700, then repeat 2000 ->
		// cashNotRecorded answers with live cash1 as `digest` while `second_payment_after`
		// names cash3 (the last leg of 2000, replaced or not), so `second_payment_after != digest`!
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		cashCorr3 := filepath.Join(h.seller.dir, "cash-corrected-3.json")
		_, _, corr3Err := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      1700,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			supersedes:    cash3Out.Digest,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashCorr3,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashCorr3})
		require.NoError(t, corr3Err)
		cashRepDiff := filepath.Join(h.seller.dir, "cash-rep-diff.json")
		outRepDiff, _, repDiffErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           cashRepDiff,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": cashRepDiff})
		require.NoError(t, repDiffErr)
		var diffCashObj struct {
			Digest             string `json:"digest"`
			SecondPaymentAfter string `json:"second_payment_after"`
		}
		require.NoError(t, json.Unmarshal([]byte(outRepDiff), &diffCashObj))
		require.Equal(t, cash1Out.Digest, diffCashObj.Digest)
		require.Equal(t, cash3Out.Digest, diffCashObj.SecondPaymentAfter)
		require.NotEqual(t, diffCashObj.Digest, diffCashObj.SecondPaymentAfter)
		expectedWhenDiff := expectedPastCashWhen(h.seller.now.Add(-4 * time.Minute))
		require.Contains(t, outRepDiff, expectedWhenDiff)
		normRepDiff := strings.ReplaceAll(pg4NormPath(outRepDiff, h.seller.dir), expectedWhenDiff, "<local-cash-when>")
		jcs, sum = pg4RawJCS(t, []byte(normRepDiff))
		rawRepDiff, fErr := os.ReadFile(cashRepDiff)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, rawRepDiff)
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:             "cash_repeat_after_last_replaced_second_payment_after_differs",
			StdoutJCS:        jcs,
			StdoutSHA256:     sum,
			OutFileJCS:       fJCS,
			OutFileSHA256:    fSum,
			OutFileRawSHA256: pg4SHA256Hex(rawRepDiff),
		})

		// Separate deal where cash already carries mark "deposit_paid", and a repeated call asks for "balance_paid"
		// -> exercises the held != "" branch of CodeCashMark in settlePayee.
		hMark := pg4SetupV1Deal(t, "payee-cash-held-mark", 2000, "USD", true, false, false, nil, named)
		hMark.seller.now = hMark.seller.now.Add(1 * time.Minute)
		mFile1 := filepath.Join(hMark.seller.dir, "cash-marked.json")
		_, _, m1Err := runSettleDirect(hMark.seller, settleIn{
			dealID:        hMark.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			marks:         []string{"deposit_paid"},
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           mFile1,
		}, map[string]string{"deal": hMark.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": mFile1})
		require.NoError(t, m1Err)
		mFile2 := filepath.Join(hMark.seller.dir, "cash-marked-2.json")
		outHeldMark, _, hmErr := runSettleDirect(hMark.seller, settleIn{
			dealID:        hMark.dealID,
			row:           "paid_as_agreed",
			status:        legSettled,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			marks:         []string{"balance_paid"},
			ref:           paymentRefFlags{Type: xdealv1.CashType},
			out:           mFile2,
		}, map[string]string{"deal": hMark.dealID, "status": legSettled, "payment-ref-type": xdealv1.CashType, "out": mFile2})
		require.Error(t, hmErr)
		k, txt, safe = pg4ErrInfo(hmErr)
		jcs, sum = pg4RawJCS(t, []byte(outHeldMark))
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:         "cash_repeat_mark_on_held_mark_refused",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
			ErrorKind:    k,
			Error:        txt,
			SafeError:    safe,
		})
	}

	// 16. Refund creditRefund + second_refund_after + superseded chains + full DB credit act rows + reconcileV1Settle.
	{
		fillActRow := func(dst *pg4RefundReconcileCase, p *pg4Party, dealID string, se sealedEvent) {
			var kind, localStr, recDigest, recType string
			require.NoError(t, p.session.db.QueryRowContext(ctx,
				`SELECT kind, local, record_digest, record_type FROM deal_v1_events WHERE deal_id=? AND n=?`,
				dealID, se.Event.N,
			).Scan(&kind, &localStr, &recDigest, &recType))
			localJCS, _ := pg4RawJCS(t, []byte(localStr))
			dst.ActN = se.Event.N
			dst.ActKind = kind
			dst.ActRecordType = recType
			dst.ActRecordDigest = recDigest
			dst.ActAt = se.Event.At
			dst.ActLocalJCS = localJCS
			dst.LastActAction = se.Event.Act.Action
			dst.LastActDirection = se.Event.Act.Direction
			if se.Event.Act.AmountMinor != nil {
				dst.LastActAmount = *se.Event.Act.AmountMinor
			}
		}

		h := pg4SetupV1Deal(t, "refund-reconcile", 4500, "USD", true, false, false, nil, nil)
		chkDigest, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", pg4SynthPayHash, false, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		_, _, sErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			sent:   true,
			ref:    paymentRefFlags{Type: "ln.payment_hash"},
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "sent": "true"})
		require.NoError(t, sErr)

		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		payerFile := filepath.Join(h.buyer.dir, "payer-paid.json")
		outPaid, _, sErr := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDigest,
			status: legSettled,
			out:    payerFile,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "out": payerFile})
		require.NoError(t, sErr)
		var paidOut struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outPaid), &paidOut))

		// (a) Buyer receives a partial refund (2000 of 4500) -> full stdout, out file, book record, and full credit act DB row.
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		refFile1 := filepath.Join(h.buyer.dir, "refund-1.json")
		outRef1, _, rErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			reverses:      paidOut.Digest,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-1")},
			out:           refFile1,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest, "out": refFile1})
		require.NoError(t, rErr)
		var ref1Out struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outRef1), &ref1Out))
		jcs1, sum1 := pg4RawJCS(t, []byte(pg4NormPath(outRef1, h.buyer.dir)))
		rawRef1, fErr := os.ReadFile(refFile1)
		require.NoError(t, fErr)
		fJCS1, fSum1 := pg4RawJCS(t, rawRef1)
		dNow, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		bookNow, err := h.buyer.session.ownBookV1(ctx, dNow)
		require.NoError(t, err)
		bJCS1, _ := pg4JCS(t, bookNow[len(bookNow)-1])
		acts := pg4ActEvents(t, h.buyer.session, h.dealID)
		require.Len(t, acts, 2)
		rowRef1 := pg4RefundReconcileCase{
			Name:             "partial_refund_credited",
			StdoutJCS:        jcs1,
			StdoutSHA256:     sum1,
			OutFileJCS:       fJCS1,
			OutFileSHA256:    fSum1,
			OutFileRawSHA256: pg4SHA256Hex(rawRef1),
			BookRecordJCS:    bJCS1,
			ActCount:         len(acts),
		}
		fillActRow(&rowRef1, h.buyer, h.dealID, acts[1])
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, rowRef1)

		// (b) Repeat exact same partial refund call -> settles nothing new and emits `"second_refund_after"` in stdout!
		outRef1Rep, _, repErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			reverses:      paidOut.Digest,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-1")},
			out:           refFile1,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest, "out": refFile1})
		require.NoError(t, repErr)
		require.Contains(t, outRef1Rep, `"second_refund_after":"`+ref1Out.Digest+`"`)
		jcs1R, sum1R := pg4RawJCS(t, []byte(pg4NormPath(outRef1Rep, h.buyer.dir)))
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:         "partial_refund_repeat_emits_second_refund_after",
			StdoutJCS:    jcs1R,
			StdoutSHA256: sum1R,
			ActCount:     len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// (c) Supersede ref1 with ref1b (1-hop) and ref1b with ref1c (2-hop) -> creditRefund must follow the
		// superseded chain (both b.Supersedes and the book map) and NOT double-credit!
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		refFile1b := filepath.Join(h.buyer.dir, "refund-1b.json")
		outRef1b, _, r1bErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			reverses:      paidOut.Digest,
			supersedes:    ref1Out.Digest,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-1")},
			out:           refFile1b,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest, "supersedes": ref1Out.Digest, "out": refFile1b})
		require.NoError(t, r1bErr)
		var ref1bOut struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outRef1b), &ref1bOut))
		jcs1b, sum1b := pg4RawJCS(t, []byte(pg4NormPath(outRef1b, h.buyer.dir)))
		raw1b, fErr := os.ReadFile(refFile1b)
		require.NoError(t, fErr)
		fJCS1b, fSum1b := pg4RawJCS(t, raw1b)
		require.Len(t, pg4ActEvents(t, h.buyer.session, h.dealID), 2, "1-hop superseded refund must not be double-credited")
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:          "partial_refund_superseded_1hop_not_recredited",
			StdoutJCS:     jcs1b,
			StdoutSHA256:  sum1b,
			OutFileJCS:    fJCS1b,
			OutFileSHA256: fSum1b,
			ActCount:      len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		refFile1c := filepath.Join(h.buyer.dir, "refund-1c.json")
		outRef1c, _, r1cErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			reverses:      paidOut.Digest,
			supersedes:    ref1bOut.Digest,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-1")},
			out:           refFile1c,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest, "supersedes": ref1bOut.Digest, "out": refFile1c})
		require.NoError(t, r1cErr)
		var ref1cOut struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outRef1c), &ref1cOut))
		jcs1c, sum1c := pg4RawJCS(t, []byte(pg4NormPath(outRef1c, h.buyer.dir)))
		raw1c, fErr := os.ReadFile(refFile1c)
		require.NoError(t, fErr)
		fJCS1c, fSum1c := pg4RawJCS(t, raw1c)
		require.Len(t, pg4ActEvents(t, h.buyer.session, h.dealID), 2, "2-hop superseded refund must not be double-credited")
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:          "partial_refund_superseded_2hop_not_recredited",
			StdoutJCS:     jcs1c,
			StdoutSHA256:  sum1c,
			OutFileJCS:    fJCS1c,
			OutFileSHA256: fSum1c,
			ActCount:      len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// (d) New refund without --second-refund-after -> refused naming latest observation ref1cOut.Digest.
		_, _, unconfErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			reverses:      paidOut.Digest,
			received:      3000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-2")},
			out:           filepath.Join(h.buyer.dir, "refund-unconfirmed.json"),
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest})
		require.Error(t, unconfErr)
		uk, utxt, usafe := pg4ErrInfo(unconfErr)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:      "second_refund_without_confirmation_refused",
			ErrorKind: uk,
			Error:     utxt,
			SafeError: usafe,
		})

		// (e) Second refund exceeding remaining paid amount (3000 > remaining 2500) -> capped at 2500, full outputs + full credit act DB row.
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		refFile2 := filepath.Join(h.buyer.dir, "refund-2.json")
		outRef2, _, rErr := runSettleDirect(h.buyer, settleIn{
			dealID:            h.dealID,
			status:            legSettled,
			reverses:          paidOut.Digest,
			secondRefundAfter: ref1cOut.Digest,
			received:          3000,
			receiveFee:        0,
			hasReceived:       true,
			hasReceiveFee:     true,
			ref:               paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-2")},
			out:               refFile2,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest, "out": refFile2})
		require.NoError(t, rErr)
		var ref2Out struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outRef2), &ref2Out))
		jcs2, sum2 := pg4RawJCS(t, []byte(pg4NormPath(outRef2, h.buyer.dir)))
		rawRef2, fErr := os.ReadFile(refFile2)
		require.NoError(t, fErr)
		fJCS2, fSum2 := pg4RawJCS(t, rawRef2)
		bookNow, err = h.buyer.session.ownBookV1(ctx, dNow)
		require.NoError(t, err)
		bJCS2, _ := pg4JCS(t, bookNow[len(bookNow)-1])
		acts = pg4ActEvents(t, h.buyer.session, h.dealID)
		require.Len(t, acts, 3)
		rowRef2 := pg4RefundReconcileCase{
			Name:             "second_refund_capped_at_remaining",
			StdoutJCS:        jcs2,
			StdoutSHA256:     sum2,
			OutFileJCS:       fJCS2,
			OutFileSHA256:    fSum2,
			OutFileRawSHA256: pg4SHA256Hex(rawRef2),
			BookRecordJCS:    bJCS2,
			ActCount:         len(acts),
		}
		fillActRow(&rowRef2, h.buyer, h.dealID, acts[2])
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, rowRef2)

		// (e2) Repeat ref1 AFTER ref2 is recorded -> stdout carries `digest == ref1Out.Digest`
		//      while `second_refund_after == ref2Out.Digest` (distinct from `digest`!).
		outRef1After2, _, r1a2Err := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			reverses:      paidOut.Digest,
			received:      2000,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-1")},
			out:           refFile1,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest, "out": refFile1})
		require.NoError(t, r1a2Err)
		var ref1After2Obj struct {
			Digest            string `json:"digest"`
			SecondRefundAfter string `json:"second_refund_after"`
		}
		require.NoError(t, json.Unmarshal([]byte(outRef1After2), &ref1After2Obj))
		require.Equal(t, ref1Out.Digest, ref1After2Obj.Digest)
		require.Equal(t, ref2Out.Digest, ref1After2Obj.SecondRefundAfter)
		require.NotEqual(t, ref1After2Obj.Digest, ref1After2Obj.SecondRefundAfter)
		jcs1a2, sum1a2 := pg4RawJCS(t, []byte(pg4NormPath(outRef1After2, h.buyer.dir)))
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:         "partial_refund_repeat_after_second_refund_differs_from_digest",
			StdoutJCS:    jcs1a2,
			StdoutSHA256: sum1a2,
			ActCount:     len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// (e3) Third settled refund AFTER full paid amount is already returned (returned == *paid == 4500) ->
		//      creditRefund sees `returned >= *paid` and MUST NOT write a 0-amount credit act!
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		refFile3 := filepath.Join(h.buyer.dir, "refund-3-exhausted.json")
		outRef3, _, r3Err := runSettleDirect(h.buyer, settleIn{
			dealID:            h.dealID,
			status:            legSettled,
			reverses:          paidOut.Digest,
			secondRefundAfter: ref2Out.Digest,
			received:          500,
			receiveFee:        0,
			hasReceived:       true,
			hasReceiveFee:     true,
			ref:               paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-hash-3")},
			out:               refFile3,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "reverses": paidOut.Digest, "out": refFile3})
		require.NoError(t, r3Err)
		var ref3Out struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outRef3), &ref3Out))
		jcs3, sum3 := pg4RawJCS(t, []byte(pg4NormPath(outRef3, h.buyer.dir)))
		rawRef3, fErr := os.ReadFile(refFile3)
		require.NoError(t, fErr)
		fJCS3, fSum3 := pg4RawJCS(t, rawRef3)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:             "third_refund_when_nothing_left_to_return_not_credited",
			StdoutJCS:        jcs3,
			StdoutSHA256:     sum3,
			OutFileJCS:       fJCS3,
			OutFileSHA256:    fSum3,
			OutFileRawSHA256: pg4SHA256Hex(rawRef3),
			ActCount:         len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})
		// Direct creditRefund call on ref3 when returned == *paid -> wrote=false, ActCount unchanged.
		d3, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		book3, err := h.buyer.session.ownBookV1(ctx, d3)
		require.NoError(t, err)
		evs3, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		wroteZeroLeft, c3Err := h.buyer.session.creditRefund(ctx, h.dealID, book3, evs3, book3[len(book3)-1], ref3Out.Digest, legSettled, 500, "USD")
		require.NoError(t, c3Err)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:              "credit_refund_nothing_left_noop",
			CreditRefundWrote: pg4BoolPtr(wroteZeroLeft),
			ActCount:          len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// (f) Calling creditRefund directly for ref1Out.Digest is a no-op (already credited).
		d, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		book, err := h.buyer.session.ownBookV1(ctx, d)
		require.NoError(t, err)
		evs, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		wroteAgain, cErr := h.buyer.session.creditRefund(ctx, h.dealID, book, evs, book[2], ref1Out.Digest, legSettled, 2000, "USD")
		require.NoError(t, cErr)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:              "credit_refund_already_credited_noop",
			CreditRefundWrote: pg4BoolPtr(wroteAgain),
			ActCount:          len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// (g) Stopped run where payer leg was sealed on the book before CloseSend ran -> reconcileV1Settle closes the send.
		_, err = h.buyer.session.db.ExecContext(ctx, `UPDATE deal_v1_sends SET leg_digest='' WHERE deal_id=? AND check_digest=?`, h.dealID, chkDigest)
		require.NoError(t, err)
		payerBody, ok := settleOf(book[1])
		require.True(t, ok)
		_, recErr := h.buyer.session.reconcileV1Settle(ctx, h.dealID, book, evs, book[1], payerBody, paidOut.Digest)
		require.NoError(t, recErr)
		sendAfter, err := h.buyer.session.store.SendOf(ctx, h.dealID, chkDigest)
		require.NoError(t, err)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:    "reconcile_closes_open_send",
			SendLeg: sendAfter.Leg,
		})

		// (h) Stopped run where ref2 was sealed on the book before its local credit act was stored -> reconcileV1Settle credits it with full DB row pinned.
		_, err = h.buyer.session.db.ExecContext(ctx, `DELETE FROM deal_v1_events WHERE deal_id=? AND record_digest=?`, h.dealID, ref2Out.Digest)
		require.NoError(t, err)
		evsBefore, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		ref2Rec := book[len(book)-2]
		ref2Body, ok := settleOf(ref2Rec)
		require.True(t, ok)
		evsAfter, recErr := h.buyer.session.reconcileV1Settle(ctx, h.dealID, book, evsBefore, ref2Rec, ref2Body, ref2Out.Digest)
		require.NoError(t, recErr)
		var actsAfter []sealedEvent
		for _, se := range evsAfter {
			if se.Event.Kind == "act" {
				actsAfter = append(actsAfter, se)
			}
		}
		require.Len(t, actsAfter, 3)
		rowRecRef := pg4RefundReconcileCase{
			Name:     "reconcile_credits_unrecorded_refund",
			ActCount: len(actsAfter),
		}
		fillActRow(&rowRecRef, h.buyer, h.dealID, actsAfter[2])
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, rowRecRef)

		// (i) reconcileV1Settle on a payer leg whose send row is missing -> ErrConflict.
		_, err = h.buyer.session.db.ExecContext(ctx, `DELETE FROM deal_v1_sends WHERE deal_id=? AND check_digest=?`, h.dealID, chkDigest)
		require.NoError(t, err)
		_, missSendErr := h.buyer.session.reconcileV1Settle(ctx, h.dealID, book, evsAfter, book[1], payerBody, paidOut.Digest)
		require.Error(t, missSendErr)
		mk, mtxt, msafe := pg4ErrInfo(missSendErr)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:      "reconcile_missing_send_conflict",
			ErrorKind: mk,
			Error:     mtxt,
			SafeError: msafe,
		})
	}

	// 16b. Pending refund is NOT credited (exercises `status != legSettled` guard in creditRefund),
	//      and seller payer-refund `--sent` forwards `--second-refund-after` (`SecondRefundAfter` in settleSent).
	{
		h := pg4SetupV1Deal(t, "refund-pending-and-seller-sent", 4500, "USD", true, false, false, nil, nil)
		chkDig, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", pg4Hex32("pend-pay-hash"), false, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		_, _, err := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDig,
			sent:   true,
			ref:    paymentRefFlags{Type: "ln.payment_hash"},
		}, map[string]string{"deal": h.dealID, "check": chkDig, "sent": "true"})
		require.NoError(t, err)
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		paidFile := filepath.Join(h.buyer.dir, "paid.json")
		outPaid, _, err := runSettleDirect(h.buyer, settleIn{
			dealID: h.dealID,
			check:  chkDig,
			status: legSettled,
			out:    paidFile,
		}, map[string]string{"deal": h.dealID, "check": chkDig, "status": legSettled, "out": paidFile})
		require.NoError(t, err)
		var paidOut struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outPaid), &paidOut))

		// Pending refund received by buyer -> must NOT write a credit act (ActCount remains 1).
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		pendRefFile := filepath.Join(h.buyer.dir, "refund-pending.json")
		outPendRef, _, pRefErr := runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			status:        legPending,
			reverses:      paidOut.Digest,
			received:      1500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("refund-pend-hash")},
			out:           pendRefFile,
		}, map[string]string{"deal": h.dealID, "status": legPending, "reverses": paidOut.Digest, "out": pendRefFile})
		require.NoError(t, pRefErr)
		var pendRefOut struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outPendRef), &pendRefOut))
		jcsPR, sumPR := pg4RawJCS(t, []byte(pg4NormPath(outPendRef, h.buyer.dir)))
		rawPR, fErr := os.ReadFile(pendRefFile)
		require.NoError(t, fErr)
		fJCSPR, fSumPR := pg4RawJCS(t, rawPR)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:             "pending_refund_not_credited",
			StdoutJCS:        jcsPR,
			StdoutSHA256:     sumPR,
			OutFileJCS:       fJCSPR,
			OutFileSHA256:    fSumPR,
			OutFileRawSHA256: pg4SHA256Hex(rawPR),
			ActCount:         len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})
		dP, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		bookP, err := h.buyer.session.ownBookV1(ctx, dP)
		require.NoError(t, err)
		evsP, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		wrotePend, cPErr := h.buyer.session.creditRefund(ctx, h.dealID, bookP, evsP, bookP[len(bookP)-1], pendRefOut.Digest, legPending, 1500, "USD")
		require.NoError(t, cPErr)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:              "credit_refund_pending_noop",
			CreditRefundWrote: pg4BoolPtr(wrotePend),
			ActCount:          len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// Seller payer-refunds: seller receives buyer's payment, then pays back TWO partial
		// refunds on separate cancel checks; the second `--sent` requires `--second-refund-after`
		// forwarded through settleSent -> st.SendPayment.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		sPaidFile := filepath.Join(h.seller.dir, "seller-paid.json")
		outSPaid, _, spErr := runSettleDirect(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("pend-pay-hash")},
			out:           sPaidFile,
		}, map[string]string{"deal": h.dealID, "status": legSettled, "out": sPaidFile})
		require.NoError(t, spErr)
		var sPaidOut struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outSPaid), &sPaidOut))

		sCancel1, _ := pg4AddSellerCancelCheck(t, h, 4500, "USD")
		sCancel2, _ := pg4AddSellerCancelCheck(t, h, 4500, "USD")

		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, _, s1SentErr := runSettleDirect(h.seller, settleIn{
			dealID:   h.dealID,
			check:    sCancel1,
			reverses: sPaidOut.Digest,
			sent:     true,
			ref:      paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("seller-ref-1")},
		}, map[string]string{"deal": h.dealID, "check": sCancel1, "reverses": sPaidOut.Digest, "sent": "true"})
		require.NoError(t, s1SentErr)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		sRef1File := filepath.Join(h.seller.dir, "seller-ref-1.json")
		outSRef1, _, s1SetErr := runSettleDirect(h.seller, settleIn{
			dealID:   h.dealID,
			check:    sCancel1,
			reverses: sPaidOut.Digest,
			status:   legSettled,
			out:      sRef1File,
		}, map[string]string{"deal": h.dealID, "check": sCancel1, "reverses": sPaidOut.Digest, "status": legSettled, "out": sRef1File})
		require.NoError(t, s1SetErr)
		var sRef1Out struct {
			Digest string `json:"digest"`
		}
		require.NoError(t, json.Unmarshal([]byte(outSRef1), &sRef1Out))

		// Second refund --sent WITHOUT --second-refund-after -> refused naming sRef1Out.Digest.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, _, s2RefusedErr := runSettleDirect(h.seller, settleIn{
			dealID:   h.dealID,
			check:    sCancel2,
			reverses: sPaidOut.Digest,
			sent:     true,
			ref:      paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("seller-ref-2")},
		}, map[string]string{"deal": h.dealID, "check": sCancel2, "reverses": sPaidOut.Digest, "sent": "true"})
		require.Error(t, s2RefusedErr)
		sk, stxt, ssafe := pg4ErrInfo(s2RefusedErr)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:      "seller_payer_refund_second_sent_without_flag_refused",
			ErrorKind: sk,
			Error:     stxt,
			SafeError: ssafe,
		})

		// Second refund --sent WITH --second-refund-after sRef1Out.Digest -> succeeds and writes send row!
		outS2Sent, _, s2SentErr := runSettleDirect(h.seller, settleIn{
			dealID:            h.dealID,
			check:             sCancel2,
			reverses:          sPaidOut.Digest,
			secondRefundAfter: sRef1Out.Digest,
			sent:              true,
			ref:               paymentRefFlags{Type: "ln.payment_hash", Value: pg4Hex32("seller-ref-2")},
		}, map[string]string{"deal": h.dealID, "check": sCancel2, "reverses": sPaidOut.Digest, "second-refund-after": sRef1Out.Digest, "sent": "true"})
		require.NoError(t, s2SentErr)
		jcsS2Sent, sumS2Sent := pg4RawJCS(t, []byte(outS2Sent))
		s2SendRow, err := h.seller.session.store.SendOf(ctx, h.dealID, sCancel2)
		require.NoError(t, err)
		require.NotNil(t, s2SendRow)
		s2RowJCS, _ := pg4JCS(t, s2SendRow)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:         "seller_payer_refund_second_sent_with_flag",
			StdoutJCS:    jcsS2Sent,
			StdoutSHA256: sumS2Sent,
			SendRowJCS:   s2RowJCS,
		})

		h.seller.now = h.seller.now.Add(1 * time.Minute)
		sRef2File := filepath.Join(h.seller.dir, "seller-ref-2.json")
		outSRef2, _, s2SetErr := runSettleDirect(h.seller, settleIn{
			dealID:   h.dealID,
			check:    sCancel2,
			reverses: sPaidOut.Digest,
			status:   legSettled,
			out:      sRef2File,
		}, map[string]string{"deal": h.dealID, "check": sCancel2, "reverses": sPaidOut.Digest, "status": legSettled, "out": sRef2File})
		require.NoError(t, s2SetErr)
		jcsS2Set, sumS2Set := pg4RawJCS(t, []byte(pg4NormPath(outSRef2, h.seller.dir)))
		rawSRef2, fErr := os.ReadFile(sRef2File)
		require.NoError(t, fErr)
		fJCSS2, fSumS2 := pg4RawJCS(t, rawSRef2)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:             "seller_payer_refund_second_settled",
			StdoutJCS:        jcsS2Set,
			StdoutSHA256:     sumS2Set,
			OutFileJCS:       fJCSS2,
			OutFileSHA256:    fSumS2,
			OutFileRawSHA256: pg4SHA256Hex(rawSRef2),
		})
	}

	// 17. Real CLI `deal settle` end-to-end through `pg4RunCLI` (XDG_CONFIG_HOME) for both buyer (payer) and seller (payee with --preimage-file - on stdin).
	// Each wall-clock digest is cross-checked against the exact record stored in SQLite and/or carried in the written --out file before normalizing.
	{
		extractSettlementSummary := func(pushRaw []byte, lo, hi time.Time) (string, string) {
			pg4RequireUniqueJSONKeys(t, pushRaw)
			var push v1Push
			require.NoError(t, json.Unmarshal(pushRaw, &push))
			verified, vErr := xdealv1.VerifyBook(push.Record)
			require.NoError(t, vErr)
			dig, dErr := xdealv1.Digest(verified.Record)
			require.NoError(t, dErr)
			var pair struct {
				Record map[string]json.RawMessage `json:"record"`
			}
			require.NoError(t, json.Unmarshal(push.Record, &pair))
			var sm map[string]any
			require.NoError(t, json.Unmarshal(pair.Record["settlement"], &sm))
			obsStr, ok := sm["observed_at"].(string)
			require.True(t, ok)
			_, sm["observed_at"] = pg4CheckRFC3339InWindow(t, obsStr, lo, hi)
			// terms_ref is a deterministic offer digest for this handshake.
			smJCS, _ := pg4JCS(t, sm)
			return dig, smJCS
		}

		h := pg4SetupV1Deal(t, "cli-e2e-settle", 4500, "USD", true, false, false, nil, nil)
		chkDigest, chkID := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", pg4SynthPayHash, false, "")
		// Open seller intent so seller can seal Lightning preimage via CLI stdin.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, sOpenErr := h.seller.session.openV1(ctx, h.dealID,
			[]byte(`{"verbatim":"sell lamp via cli"}`),
			[]byte(`{"type":"purchase","who":{"name":"Example Buyer","domain":"buyer.example"},"recourse":{"rail":"lightning","refundable":false}}`),
		)
		require.NoError(t, sOpenErr)

		// Buyer CLI --sent using checkID -> verify printed `sent` digest equals stored DB act record_digest and send row!
		sentOut, _, sentErr := pg4RunCLI(t, h.buyer, "", "settle", "--deal", h.dealID, "--check", chkID, "--sent", "--payment-ref-type", "ln.payment_hash")
		require.NoError(t, sentErr)
		var sentObj map[string]any
		require.NoError(t, json.Unmarshal([]byte(sentOut), &sentObj))
		sentDig, ok := sentObj["sent"].(string)
		require.True(t, ok)
		require.True(t, cli.Hex64.MatchString(sentDig), "expected 64-hex sent digest")
		dbBuyer, _, dErr := cli.SqliteConnection(h.buyer.session.p)
		require.NoError(t, dErr)
		var dbSentDig, dbSendRef string
		var dbSendAmt int64
		require.NoError(t, dbBuyer.QueryRowContext(ctx,
			`SELECT e.record_digest, s.ref_value, s.amount_minor FROM deal_v1_sends s JOIN deal_v1_events e ON e.deal_id=s.deal_id AND e.n=s.event_n WHERE s.deal_id=? AND s.check_digest=?`,
			h.dealID, chkDigest,
		).Scan(&dbSentDig, &dbSendRef, &dbSendAmt))
		require.NoError(t, dbBuyer.Close())
		require.Equal(t, dbSentDig, sentDig, "printed sent digest must match stored act record_digest")
		require.Equal(t, pg4SynthPayHash, dbSendRef)
		require.Equal(t, int64(4500), dbSendAmt)
		sentObj["sent"] = "<wall-clock-digest>"
		sentJCS, _ := pg4JCS(t, sentObj)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg4SettleCLICase{
			Name:      "cli_buyer_sent",
			StdoutJCS: sentJCS,
		})

		// Buyer CLI --status settled -> verify printed `digest` equals BOTH pushed record digest AND deal_v1_sends.leg_digest!
		cliOutFile := filepath.Join(h.buyer.dir, "cli-payer.json")
		beforeAns := time.Now().UTC().Truncate(time.Second)
		ansOut, _, ansErr := pg4RunCLIProfile(t, h.buyer.session.p, "", "settle", "--deal", h.dealID, "--check", chkDigest, "--status", "settled", "--out", cliOutFile)
		afterAns := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, ansErr)
		var ansObj map[string]any
		require.NoError(t, json.Unmarshal([]byte(pg4NormPath(ansOut, h.buyer.dir)), &ansObj))
		ansDig, ok := ansObj["digest"].(string)
		require.True(t, ok)
		require.True(t, cli.Hex64.MatchString(ansDig), "expected 64-hex settled digest")
		pushedRaw, pErr := os.ReadFile(cliOutFile)
		require.NoError(t, pErr)
		pushedDig, pushedSM := extractSettlementSummary(pushedRaw, beforeAns, afterAns)
		require.Equal(t, pushedDig, ansDig, "printed digest must match written book record digest")
		dbBuyer2, _, dErr := cli.SqliteConnection(h.buyer.session.p)
		require.NoError(t, dErr)
		var dbLegDig string
		require.NoError(t, dbBuyer2.QueryRowContext(ctx, `SELECT leg_digest FROM deal_v1_sends WHERE deal_id=? AND check_digest=?`, h.dealID, chkDigest).Scan(&dbLegDig))
		require.NoError(t, dbBuyer2.Close())
		require.Equal(t, dbLegDig, ansDig, "printed digest must match closed send leg_digest")
		ansObj["digest"] = "<wall-clock-digest>"
		ansJCS, _ := pg4JCS(t, ansObj)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg4SettleCLICase{
			Name:                 "cli_buyer_settled",
			StdoutJCS:            ansJCS,
			SettlementSummaryJCS: pushedSM,
		})

		// Seller CLI payee settled reading synthetic preimage from stdin (`--preimage-file -`) ->
		// verify printed `digest` equals written book record digest and preimage is only in seller's journal!
		cliPayeeOut := filepath.Join(h.seller.dir, "cli-payee.json")
		beforePay := time.Now().UTC().Truncate(time.Second)
		payOut, _, payErr := pg4RunCLI(t, h.seller, pg4SynthPreimage+"\n",
			"settle", "--deal", h.dealID,
			"--payment-ref-type", "ln.payment_hash", "--payment-ref", pg4SynthPayHash,
			"--received", "4470", "--receive-fee", "30", "--status", "settled",
			"--preimage-file", "-", "--received-to", pg4SynthNodeID,
			"--out", cliPayeeOut,
		)
		afterPay := time.Now().UTC().Truncate(time.Second)
		require.NoError(t, payErr)
		require.NotContains(t, payOut, pg4SynthPreimage, "CLI stdout must never print preimage")
		var payObj map[string]any
		require.NoError(t, json.Unmarshal([]byte(pg4NormPath(payOut, h.seller.dir)), &payObj))
		payDig, ok := payObj["digest"].(string)
		require.True(t, ok)
		require.True(t, cli.Hex64.MatchString(payDig))
		payeePushRaw, pErr := os.ReadFile(cliPayeeOut)
		require.NoError(t, pErr)
		require.NotContains(t, string(payeePushRaw), pg4SynthPreimage, "CLI --out file must never carry preimage")
		payeePushDig, payeeSM := extractSettlementSummary(payeePushRaw, beforePay, afterPay)
		require.Equal(t, payeePushDig, payDig, "printed payee digest must match written book record digest")
		payObj["digest"] = "<wall-clock-digest>"
		payJCS, _ := pg4JCS(t, payObj)

		// Verify proof landed in seller's DB journal.
		dbChk, _, dErr := cli.SqliteConnection(h.seller.session.p)
		require.NoError(t, dErr)
		var proofCount int
		require.NoError(t, dbChk.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_v1_events WHERE deal_id=? AND kind='evidence' AND local LIKE ?`, h.dealID, "%"+pg4SynthPreimage+"%").Scan(&proofCount))
		require.NoError(t, dbChk.Close())
		require.Equal(t, 1, proofCount)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg4SettleCLICase{
			Name:                 "cli_seller_payee_stdin_preimage",
			StdoutJCS:            payJCS,
			SettlementSummaryJCS: payeeSM,
			JournalProofs:        proofCount,
		})
	}

	pg4Compare(t, "v1_settle.json", pg4Marshal(t, fix))
}

func pg4AllV1Events(t *testing.T, s *dealSession, dealID string) []sealedEvent {
	t.Helper()
	evs, err := s.v1Events(t.Context(), dealID)
	require.NoError(t, err)
	return evs
}

func pg4ActEvents(t *testing.T, s *dealSession, dealID string) []sealedEvent {
	t.Helper()
	evs, err := s.v1Events(t.Context(), dealID)
	require.NoError(t, err)
	var out []sealedEvent
	for _, se := range evs {
		if se.Event.Kind == "act" {
			out = append(out, se)
		}
	}
	return out
}
