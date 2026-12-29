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
	Name          string `json:"name"`
	StdoutJCS     string `json:"stdout_jcs,omitempty"`
	OutHasPre     bool   `json:"out_has_preimage,omitempty"`
	JournalProofs int    `json:"journal_proofs,omitempty"`
	ErrorKind     string `json:"error_kind,omitempty"`
	Error         string `json:"error,omitempty"`
	SafeError     string `json:"safe_error,omitempty"`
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
	Name       string `json:"name"`
	Type       string `json:"type,omitempty"`
	Value      string `json:"value,omitempty"`
	Network    string `json:"network,omitempty"`
	Origin     string `json:"origin,omitempty"`
	EmptyValue bool   `json:"empty_value,omitempty"`
	ErrorKind  string `json:"error_kind,omitempty"`
	Error      string `json:"error,omitempty"`
	SafeError  string `json:"safe_error,omitempty"`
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
	OutHasPreimage   bool   `json:"out_has_preimage,omitempty"`
	ErrorKind        string `json:"error_kind,omitempty"`
	Error            string `json:"error,omitempty"`
	SafeError        string `json:"safe_error,omitempty"`
}

type pg4CashFlowCase struct {
	Name          string `json:"name"`
	StdoutJCS     string `json:"stdout_jcs,omitempty"`
	StdoutSHA256  string `json:"stdout_sha256,omitempty"`
	OutFileJCS    string `json:"out_file_jcs,omitempty"`
	OutFileSHA256 string `json:"out_file_sha256,omitempty"`
	ErrorKind     string `json:"error_kind,omitempty"`
	Error         string `json:"error,omitempty"`
	SafeError     string `json:"safe_error,omitempty"`
}

type pg4RefundReconcileCase struct {
	Name             string `json:"name"`
	Wrote            bool   `json:"wrote,omitempty"`
	ActCount         int    `json:"act_count,omitempty"`
	LastActAction    string `json:"last_act_action,omitempty"`
	LastActDirection string `json:"last_act_direction,omitempty"`
	LastActAmount    int64  `json:"last_act_amount,omitempty"`
	SendLeg          string `json:"send_leg,omitempty"`
	ErrorKind        string `json:"error_kind,omitempty"`
	Error            string `json:"error,omitempty"`
	SafeError        string `json:"safe_error,omitempty"`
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
			row.Type, row.Value, row.Network, row.Origin, row.EmptyValue = got.Type, got.Value, got.Network, got.Origin, got.emptyValue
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
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"bad_rail", []string{"settle", "--deal", pg4DealID, "--rail", "UPPER_RAIL"}},
		{"bad_deal_id", []string{"settle", "--deal", "not-a-deal"}},
		{"bad_check_hex", []string{"settle", "--deal", pg4DealID, "--check", "short"}},
		{"bad_reverses_hex", []string{"settle", "--deal", pg4DealID, "--reverses", "short"}},
		{"bad_supersedes_hex", []string{"settle", "--deal", pg4DealID, "--supersedes", "short"}},
		{"bad_second_refund_after_hex", []string{"settle", "--deal", pg4DealID, "--second-refund-after", "short"}},
		{"finish_check_record_without_check", []string{"settle", "--deal", pg4DealID, "--finish-check-record"}},
		{"check_record_request_without_finish", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--check-record-request", "req.json"}},
		{"sent_without_check", []string{"settle", "--deal", pg4DealID, "--sent"}},
		{"cash_with_check", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--payment-ref-type", xdealv1.CashType}},
		{"no_payment_ref_on_sent", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--no-payment-ref"}},
		{"approval_without_sent", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "settled", "--approval", "a.json", "--out", "o.json"}},
		{"sent_with_rail", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--rail", "lightning"}},
		{"sent_with_out", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--out", "o.json"}},
		{"payer_pending_status", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "pending", "--out", "o.json"}},
		{"payer_status_with_second_refund_after", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "settled", "--second-refund-after", validHex, "--out", "o.json"}},
		{"payer_with_received_flag", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--sent", "--received", "100"}},
		{"payee_with_routing_fee", []string{"settle", "--deal", pg4DealID, "--status", "settled", "--received", "100", "--receive-fee", "0", "--routing-fee", "5", "--out", "o.json"}},
		{"payee_bad_status", []string{"settle", "--deal", pg4DealID, "--status", "reversed", "--received", "100", "--receive-fee", "0", "--out", "o.json"}},
		{"payee_missing_receive_fee", []string{"settle", "--deal", pg4DealID, "--status", "settled", "--received", "100", "--out", "o.json"}},
		{"missing_out", []string{"settle", "--deal", pg4DealID, "--status", "settled", "--received", "100", "--receive-fee", "0"}},
		{"history_without_sent", []string{"settle", "--deal", pg4DealID, "--check", validHex, "--status", "settled", "--history", "missing.json", "--out", "o.json"}},
	} {
		_, _, cErr := pg4RunCLIProfile(t, dummyProf, "", tc.args...)
		require.Error(t, cErr, tc.name)
		k, txt, safe := pg4ErrInfo(cErr)
		fix.CLIFlagRefusals = append(fix.CLIFlagRefusals, pg4ErrCase{
			Name:      tc.name,
			ErrorKind: k,
			Error:     pg4NormPath(txt, flagDir),
			SafeError: pg4NormPath(safe, flagDir),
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

		// e) re-run settle --status settled -> idempotent rewrite (Again=true).
		legFileAgain := filepath.Join(h.buyer.dir, "payer-ln-settled-again.json")
		out, serr, sErr = runSettleDirect(h.buyer, settleIn{
			dealID:        h.dealID,
			check:         chkDigest,
			status:        legSettled,
			routingFee:    15,
			hasRoutingFee: true,
			rail:          "lightning",
			statements:    []string{"paid_as_agreed=met"},
			out:           legFileAgain,
		}, map[string]string{"deal": h.dealID, "check": chkDigest, "status": legSettled, "out": legFileAgain})
		require.NoError(t, sErr)
		jcs, sum = pg4RawJCS(t, []byte(pg4NormPath(out, h.buyer.dir)))
		fileRawAgain, fErr := os.ReadFile(legFileAgain)
		require.NoError(t, fErr)
		fJCS, fSum = pg4RawJCS(t, fileRawAgain)
		fix.PayerFlows = append(fix.PayerFlows, pg4SettleFlowCase{
			Name:          "ln_settled_rerun_idempotent",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			Stderr:        serr,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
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
	// (4) recheckAtSend refusal when spend exceeds MaxTotalMinor;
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

	// settleSent refuses stale approval (approval with Reason != "") and recheckAtSend cap exceedance.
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
	}

	// settle refuses a flag carrying the deal's recorded bank account (accounts.check).
	{
		h := pg4SetupV1Deal(t, "payer-account-gate", 4500, "USD", true, false, false, nil, nil)
		const iban = "GB29NWBK60161331926819"
		// openV1 calls notedAccounts on intent.Asked.Conditions["bank_account"], creating deal_account_keys automatically.
		openingRaw := []byte(`{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example","payee":"Kettle Shop"},"recourse":{"rail":"bank_transfer","refundable":true}}`)
		intentRaw := []byte(`{"verbatim":"buy lamp","asked":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{"bank_account":"` + iban + `"}}}`)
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
			OutHasPreimage:  strings.Contains(string(setRaw), pg4SynthPreimage),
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

	// 15. Cash flows: initial settled cash, repeated cash (cashNotRecorded), new statement refusal (CodeCashStatement), new mark refusal (CodeCashMark), superseded cash + repeat refusal (CodeCashCorrected).
	{
		named := map[string]xdealv1.Named{
			"deposit_paid": {Side: xdealv1.RoleSeller, Latest: "2026-02-15T23:59:59Z"},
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
			Name:          "cash_first_settled",
			StdoutJCS:     jcs,
			StdoutSHA256:  sum,
			OutFileJCS:    fJCS,
			OutFileSHA256: fSum,
		})

		// Repeated cash -> cashNotRecorded (count=1). Note: cashNotRecorded formats
		// `when` using `cashWhen(w, at, cli.Clock())` which depends on time.Local;
		// we validate the exact local `when` text dynamically and normalize it to
		// "<local-cash-when>" so the test is identical across UTC and non-UTC zones.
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
		expectedWhen := cashWhen(wording, h.seller.now, cli.Clock())
		require.Contains(t, outRep, expectedWhen, "cashNotRecorded must include cashWhen output")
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

		// Repeated cash carrying a new mark -> CodeCashMark via cashRefused.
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

		// 15. Cash flows: initial settled cash, repeated cash (count 1, count 2 = twice, count 3 = many via --second-payment-after), new statement refusal (CodeCashStatement), new mark refusal (CodeCashMark both no-mark and held-mark), and repeated confirmed call after correction (CodeCashCorrected).
		// Second cash payment confirmed with --second-payment-after cash1Out.Digest -> seals a second 2000 payment.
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
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:         "cash_second_payment_with_second_after",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
		})

		// Repeat cash with 2 recorded -> cashNotRecorded count=2 ("twice").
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
		expectedWhen2 := cashWhen(wording, h.seller.now, cli.Clock())
		require.Contains(t, outRep2, expectedWhen2)
		normRep2 := strings.ReplaceAll(pg4NormPath(outRep2, h.seller.dir), expectedWhen2, "<local-cash-when>")
		jcs, sum = pg4RawJCS(t, []byte(normRep2))
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:         "cash_repeat_not_recorded_count2_twice",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
		})

		// Third cash payment -> repeat triggers cashNotRecorded count=3 ("3 times").
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		cash3 := filepath.Join(h.seller.dir, "cash-3.json")
		_, _, s3Err := runSettleDirect(h.seller, settleIn{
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
		expectedWhen3 := cashWhen(wording, h.seller.now, cli.Clock())
		require.Contains(t, outRep3, expectedWhen3)
		normRep3 := strings.ReplaceAll(pg4NormPath(outRep3, h.seller.dir), expectedWhen3, "<local-cash-when>")
		jcs, sum = pg4RawJCS(t, []byte(normRep3))
		fix.CashFlows = append(fix.CashFlows, pg4CashFlowCase{
			Name:         "cash_repeat_not_recorded_count3_many",
			StdoutJCS:    jcs,
			StdoutSHA256: sum,
		})

		// Correct cash2 by superseding it with 1800, then repeat the confirmed
		// second-payment call (`secondAfter: cash1Out.Digest`, `received: 2000`)
		// -> CodeCashCorrected via cashRefused!
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		cashCorr := filepath.Join(h.seller.dir, "cash-corrected.json")
		_, _, corrErr := runSettleDirect(h.seller, settleIn{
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
	}

	// 16. Refund creditRefund + reconcileV1Settle.
	{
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

		// Buyer receives a partial refund (2000 of 4500) as a settled payee leg reversing paidOut.Digest.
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
		acts := pg4ActEvents(t, h.buyer.session, h.dealID)
		require.Len(t, acts, 2)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:             "partial_refund_credited",
			Wrote:            true,
			ActCount:         len(acts),
			LastActAction:    acts[1].Event.Act.Action,
			LastActDirection: acts[1].Event.Act.Direction,
			LastActAmount:    *acts[1].Event.Act.AmountMinor,
		})

		// Simulate a second refund exceeding the remaining paid amount (3000 > remaining 2500) -> capped at 2500 via creditRefund!
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		refFile2 := filepath.Join(h.buyer.dir, "refund-2.json")
		outRef2, _, rErr := runSettleDirect(h.buyer, settleIn{
			dealID:            h.dealID,
			status:            legSettled,
			reverses:          paidOut.Digest,
			secondRefundAfter: ref1Out.Digest,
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
		acts = pg4ActEvents(t, h.buyer.session, h.dealID)
		require.Len(t, acts, 3)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:             "second_refund_capped_at_remaining",
			Wrote:            true,
			ActCount:         len(acts),
			LastActAction:    acts[2].Event.Act.Action,
			LastActDirection: acts[2].Event.Act.Direction,
			LastActAmount:    *acts[2].Event.Act.AmountMinor,
		})

		// Calling creditRefund again for ref1Out.Digest is a no-op (already credited).
		d, err := h.buyer.session.v1DealOf(ctx, h.dealID)
		require.NoError(t, err)
		book, err := h.buyer.session.ownBookV1(ctx, d)
		require.NoError(t, err)
		evs, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		wroteAgain, cErr := h.buyer.session.creditRefund(ctx, h.dealID, book, evs, book[2], ref1Out.Digest, legSettled, 2000, "USD")
		require.NoError(t, cErr)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:     "credit_refund_already_credited_noop",
			Wrote:    wroteAgain,
			ActCount: len(pg4ActEvents(t, h.buyer.session, h.dealID)),
		})

		// Simulate a stopped run where the payer leg was sealed on the book before CloseSend ran -> reconcileV1Settle closes the send!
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

		// Simulate a stopped run where a settled refund leg was sealed on the book before its local credit act was stored -> reconcileV1Settle credits it!
		_, err = h.buyer.session.db.ExecContext(ctx, `DELETE FROM deal_v1_events WHERE deal_id=? AND record_digest=?`, h.dealID, ref2Out.Digest)
		require.NoError(t, err)
		evsBefore, err := h.buyer.session.v1Events(ctx, h.dealID)
		require.NoError(t, err)
		ref2Body, ok := settleOf(book[3])
		require.True(t, ok)
		evsAfter, recErr := h.buyer.session.reconcileV1Settle(ctx, h.dealID, book, evsBefore, book[3], ref2Body, ref2Out.Digest)
		require.NoError(t, recErr)
		var actsAfter []sealedEvent
		for _, se := range evsAfter {
			if se.Event.Kind == "act" {
				actsAfter = append(actsAfter, se)
			}
		}
		require.Len(t, actsAfter, 3)
		fix.RefundAndReconcile = append(fix.RefundAndReconcile, pg4RefundReconcileCase{
			Name:             "reconcile_credits_unrecorded_refund",
			Wrote:            true,
			ActCount:         len(actsAfter),
			LastActAction:    actsAfter[2].Event.Act.Action,
			LastActDirection: actsAfter[2].Event.Act.Direction,
			LastActAmount:    *actsAfter[2].Event.Act.AmountMinor,
		})

		// reconcileV1Settle on a payer leg whose send row is missing -> ErrConflict.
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

	// 17. Real CLI `deal settle` end-to-end through `pg4RunCLI` (XDG_CONFIG_HOME) for both buyer (payer) and seller (payee with --preimage-file - on stdin).
	// Note: CLI `runDeal` opens a fresh store whose `Now` reads `cli.Clock()` (wall clock), so sealed timestamps and record digests vary per run;
	// we verify their format (Hex64 / RFC3339), normalize them, and pin all deterministic fields and stored DB/file invariants.
	{
		h := pg4SetupV1Deal(t, "cli-e2e-settle", 4500, "USD", true, false, false, nil, nil)
		chkDigest, chkID := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", pg4SynthPayHash, false, "")
		// Open seller intent so seller can seal Lightning preimage via CLI stdin.
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		_, sOpenErr := h.seller.session.openV1(ctx, h.dealID,
			[]byte(`{"verbatim":"sell lamp via cli"}`),
			[]byte(`{"type":"purchase","who":{"name":"Example Buyer","domain":"buyer.example"},"recourse":{"rail":"lightning","refundable":false}}`),
		)
		require.NoError(t, sOpenErr)

		// Buyer CLI --sent using checkID.
		sentOut, _, sentErr := pg4RunCLI(t, h.buyer, "", "settle", "--deal", h.dealID, "--check", chkID, "--sent", "--payment-ref-type", "ln.payment_hash")
		require.NoError(t, sentErr)
		var sentObj map[string]any
		require.NoError(t, json.Unmarshal([]byte(sentOut), &sentObj))
		sentDig, ok := sentObj["sent"].(string)
		require.True(t, ok)
		require.True(t, cli.Hex64.MatchString(sentDig), "expected 64-hex sent digest")
		sentObj["sent"] = "<wall-clock-digest>"
		sentJCS, _ := pg4JCS(t, sentObj)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg4SettleCLICase{
			Name:      "cli_buyer_sent",
			StdoutJCS: sentJCS,
		})

		// Buyer CLI --status settled.
		cliOutFile := filepath.Join(h.buyer.dir, "cli-payer.json")
		ansOut, _, ansErr := pg4RunCLIProfile(t, h.buyer.session.p, "", "settle", "--deal", h.dealID, "--check", chkDigest, "--status", "settled", "--out", cliOutFile)
		require.NoError(t, ansErr)
		var ansObj map[string]any
		require.NoError(t, json.Unmarshal([]byte(pg4NormPath(ansOut, h.buyer.dir)), &ansObj))
		ansDig, ok := ansObj["digest"].(string)
		require.True(t, ok)
		require.True(t, cli.Hex64.MatchString(ansDig), "expected 64-hex settled digest")
		ansObj["digest"] = "<wall-clock-digest>"
		ansJCS, _ := pg4JCS(t, ansObj)
		// Verify pushed file parses cleanly with valid unique JSON keys and expected leg fields.
		pushedRaw, pErr := os.ReadFile(cliOutFile)
		require.NoError(t, pErr)
		pg4RequireUniqueJSONKeys(t, pushedRaw)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg4SettleCLICase{
			Name:      "cli_buyer_settled",
			StdoutJCS: ansJCS,
		})

		// Seller CLI payee settled reading synthetic preimage from stdin (`--preimage-file -`).
		cliPayeeOut := filepath.Join(h.seller.dir, "cli-payee.json")
		payOut, _, payErr := pg4RunCLI(t, h.seller, pg4SynthPreimage+"\n",
			"settle", "--deal", h.dealID,
			"--payment-ref-type", "ln.payment_hash", "--payment-ref", pg4SynthPayHash,
			"--received", "4470", "--receive-fee", "30", "--status", "settled",
			"--preimage-file", "-", "--received-to", pg4SynthNodeID,
			"--out", cliPayeeOut,
		)
		require.NoError(t, payErr)
		require.NotContains(t, payOut, pg4SynthPreimage, "CLI stdout must never print preimage")
		var payObj map[string]any
		require.NoError(t, json.Unmarshal([]byte(pg4NormPath(payOut, h.seller.dir)), &payObj))
		payDig, ok := payObj["digest"].(string)
		require.True(t, ok)
		require.True(t, cli.Hex64.MatchString(payDig))
		payObj["digest"] = "<wall-clock-digest>"
		payJCS, _ := pg4JCS(t, payObj)
		payeePushRaw, pErr := os.ReadFile(cliPayeeOut)
		require.NoError(t, pErr)
		pg4RequireUniqueJSONKeys(t, payeePushRaw)
		require.NotContains(t, string(payeePushRaw), pg4SynthPreimage, "CLI --out file must never carry preimage")

		// Verify proof landed in seller's DB journal.
		dbChk, _, dErr := cli.SqliteConnection(h.seller.session.p)
		require.NoError(t, dErr)
		var proofCount int
		require.NoError(t, dbChk.QueryRowContext(ctx, `SELECT COUNT(*) FROM deal_v1_events WHERE deal_id=? AND kind='evidence' AND local LIKE ?`, h.dealID, "%"+pg4SynthPreimage+"%").Scan(&proofCount))
		require.NoError(t, dbChk.Close())
		require.Equal(t, 1, proofCount)
		fix.CLIEndToEnd = append(fix.CLIEndToEnd, pg4SettleCLICase{
			Name:          "cli_seller_payee_stdin_preimage",
			StdoutJCS:     payJCS,
			OutHasPre:     strings.Contains(string(payeePushRaw), pg4SynthPreimage),
			JournalProofs: proofCount,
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
