// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/go/store/adapter/x402"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixed-byte characterization tests for deal_settlement_report.go
// (actionstate#4054 Group 6, sub-group 2).
//
// Expected bytes under testdata/pinned/group6/settlement_report.json come from
// `git archive deal/go/v0.51.0` via PINNED_GROUP6_OUT.

const (
	pg6X402Tx    = "0x768ca5c170716362b0e854d1cad0135a3f881a9612f9d405f9ccfe23da91aba8"
	pg6X402Asset = "0x036CbD53842c5426634e7929541eC2318f3dCF7e"
	pg6X402Payee = "0x70997970c51812dc3a010c7d01b50e0d17dc79c8"
	pg6X402Nonce = "0x3f6a2671a3eb2be72a05ef3eb8e7659278ffc1957eaaea70fe531037d8a02797"
	pg6X402Payer = "0xf39fd6e51aad88f6f4ce6ab8827279cfffb92266"
)

type pg6HeldObj struct {
	PaymentPayload string          `json:"payment_payload"`
	SettleResponse string          `json:"settle_response"`
	Lookup         json.RawMessage `json:"lookup"`
	Report         json.RawMessage `json:"report"`
}

type pg6SettlementCase struct {
	ID  string `json:"id,omitempty"`
	Err string `json:"err,omitempty"`
}

type pg6SettlementReportFixture struct {
	SettlementFromCheck map[string]pg6SettlementCase   `json:"settlement_from_check"`
	AcceptedAmount      map[string]bool                `json:"accepted_amount"`
	FittingTransfers    map[string]int                 `json:"fitting_transfers"`
	AuthorizationsBy    map[string]int                 `json:"authorizations_by"`
	ReadableReport      map[string]bool                `json:"readable_report"`
	ExactObject         map[string]pg6ReportJSONResult `json:"exact_object"`
	TextMember          map[string]string              `json:"text_member"`
}

func pg6ReadX402Positive(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "adapters-x402", "cases", "positive", name))
	require.NoError(t, err)
	return b
}

func pg6MakeHeld(t *testing.T, edit func(*pg6HeldObj)) []byte {
	t.Helper()
	obj := pg6HeldObj{
		PaymentPayload: base64.StdEncoding.EncodeToString(pg6ReadX402Positive(t, "payment-payload.octets")),
		SettleResponse: base64.StdEncoding.EncodeToString(pg6ReadX402Positive(t, "settle-response.octets")),
		Lookup:         pg6ReadX402Positive(t, "lookup.json"),
		Report:         json.RawMessage(`[{"property":"native_check","status":"PASS","method":"recorded"}]`),
	}
	if edit != nil {
		edit(&obj)
	}
	out, err := json.Marshal(obj)
	require.NoError(t, err)
	return out
}

func pg6BaseWant() settlementWant {
	return settlementWant{
		Transaction: pg6X402Tx,
		Network:     "eip155:84532",
		Nonce:       pg6X402Nonce,
		AmountMinor: 1,
		Currency:    "USD",
		Payee:       func(a string) bool { return a == pg6X402Payee },
		Accepted: []acceptedAsset{
			{Network: "eip155:84532", Asset: pg6X402Asset, Currency: "USD", AtomicPerMinor: 10000},
		},
	}
}

func pg6ReplaceB64(t *testing.T, b64, oldStr, newStr string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	require.NoError(t, err)
	require.Contains(t, string(raw), oldStr)
	return base64.StdEncoding.EncodeToString([]byte(strings.Replace(string(raw), oldStr, newStr, 1)))
}

func pg6CloneLookupWithExtraLog(t *testing.T, lookupRaw json.RawMessage, topicMatch string, mutate func(clone map[string]any)) json.RawMessage {
	t.Helper()
	var lookup map[string]any
	require.NoError(t, json.Unmarshal(lookupRaw, &lookup))
	rcpt, ok := lookup["transaction_receipt"].(map[string]any)
	require.True(t, ok)
	logs, ok := rcpt["logs"].([]any)
	require.True(t, ok)
	added := false
	for _, entry := range logs {
		lg, ok := entry.(map[string]any)
		require.True(t, ok)
		topics, ok := lg["topics"].([]any)
		require.True(t, ok)
		if len(topics) > 0 && topics[0] == topicMatch {
			clone := pg6CloneMap(t, lg)
			mutate(clone)
			rcpt["logs"] = append(logs, clone)
			added = true
			break
		}
	}
	require.True(t, added, "expected matching log for topic %s", topicMatch)
	out, err := json.Marshal(lookup)
	require.NoError(t, err)
	return out
}

func TestPinnedSettlementReport(t *testing.T) {
	cases := map[string]pg6SettlementCase{}
	run := func(name string, held []byte, want settlementWant) {
		id, err := settlementFromCheck(held, want)
		if err != nil {
			cases[name] = pg6SettlementCase{Err: err.Error()}
			return
		}
		cases[name] = pg6SettlementCase{ID: id}
	}

	// Success paths: buyer, mixed-case inputs, seller (no nonce), extra wrong-case member,
	// second transfer in unaccepted token, second authorization for buyer & for other payer.
	baseHeld := pg6MakeHeld(t, nil)
	run("ok_buyer", baseHeld, pg6BaseWant())

	mixedWant := pg6BaseWant()
	mixedWant.Transaction = strings.ToUpper(pg6X402Tx)
	mixedWant.Nonce = strings.ToUpper(pg6X402Nonce)
	mixedWant.Accepted[0].Asset = strings.ToUpper(pg6X402Asset)
	run("ok_buyer_mixed_case_normalized", baseHeld, mixedWant)
	assert.Equal(t, cases["ok_buyer"].ID, cases["ok_buyer_mixed_case_normalized"].ID)

	sellerWant := pg6BaseWant()
	sellerWant.Nonce = ""
	run("ok_seller_no_nonce", baseHeld, sellerWant)
	assert.Equal(t, cases["ok_buyer"].ID, cases["ok_seller_no_nonce"].ID)

	// Extra member differing in letter case ("From") must not shadow "from".
	otherAddr := "0x" + strings.Repeat("1", 40)
	caseVariantHeld := pg6MakeHeld(t, func(o *pg6HeldObj) {
		o.PaymentPayload = pg6ReplaceB64(t, o.PaymentPayload, `"nonce":`, `"From":"`+otherAddr+`","nonce":`)
	})
	run("ok_case_variant_member_ignored", caseVariantHeld, pg6BaseWant())

	// Second fitting transfer in a second token: allowed when unaccepted, refused when accepted (seller).
	otherToken := "0x" + strings.Repeat("2", 40)
	twoTransferHeld := pg6MakeHeld(t, func(o *pg6HeldObj) {
		o.Lookup = pg6CloneLookupWithExtraLog(t, o.Lookup, transferTopic, func(clone map[string]any) {
			clone["address"] = otherToken
		})
	})
	run("ok_seller_second_transfer_unaccepted_token", twoTransferHeld, sellerWant)
	sellerTwoTokens := pg6BaseWant()
	sellerTwoTokens.Nonce = ""
	sellerTwoTokens.Accepted = append(sellerTwoTokens.Accepted, acceptedAsset{
		Network: "eip155:84532", Asset: otherToken, Currency: "USD", AtomicPerMinor: 10000,
	})
	run("refuse_seller_second_transfer_second_accepted_token", twoTransferHeld, sellerTwoTokens)

	// Second fitting transfer in the SAME accepted token (seller refused).
	twoSameTokenHeld := pg6MakeHeld(t, func(o *pg6HeldObj) {
		o.Lookup = pg6CloneLookupWithExtraLog(t, o.Lookup, transferTopic, func(map[string]any) {})
	})
	run("refuse_seller_second_transfer_same_token", twoSameTokenHeld, sellerWant)

	// Second AuthorizationUsed for same payer: buyer with nonce succeeds, seller without nonce refused.
	twoAuthSamePayer := pg6MakeHeld(t, func(o *pg6HeldObj) {
		o.Lookup = pg6CloneLookupWithExtraLog(t, o.Lookup, authorizationUsedTopic, func(clone map[string]any) {
			topics, ok := clone["topics"].([]any)
			require.True(t, ok && len(topics) == 3)
			topics[2] = "0x" + strings.Repeat("4", 64)
		})
	})
	run("ok_buyer_two_authorizations_same_payer", twoAuthSamePayer, pg6BaseWant())
	run("refuse_seller_two_authorizations_same_payer", twoAuthSamePayer, sellerWant)

	// Second AuthorizationUsed for a DIFFERENT payer: seller still has 1 authorization by payer -> succeeds.
	twoAuthOtherPayer := pg6MakeHeld(t, func(o *pg6HeldObj) {
		o.Lookup = pg6CloneLookupWithExtraLog(t, o.Lookup, authorizationUsedTopic, func(clone map[string]any) {
			topics, ok := clone["topics"].([]any)
			require.True(t, ok && len(topics) == 3)
			topics[1] = "0x" + strings.Repeat("0", 24) + strings.Repeat("9", 40)
			topics[2] = "0x" + strings.Repeat("5", 64)
		})
	})
	run("ok_seller_second_authorization_other_payer", twoAuthOtherPayer, sellerWant)

	// Refusals: missing payment reference, bad held object, missing payload/response/report, failed check, mismatches.
	wNoTx := pg6BaseWant()
	wNoTx.Transaction = ""
	run("refuse_no_transaction", baseHeld, wNoTx)

	wNoNet := pg6BaseWant()
	wNoNet.Network = ""
	run("refuse_no_network", baseHeld, wNoNet)

	run("refuse_held_not_object", []byte(`[]`), pg6BaseWant())
	run("refuse_no_payload", pg6MakeHeld(t, func(o *pg6HeldObj) { o.PaymentPayload = "" }), pg6BaseWant())
	run("refuse_bad_payload_b64", pg6MakeHeld(t, func(o *pg6HeldObj) { o.PaymentPayload = "!!!not-b64!!!" }), pg6BaseWant())
	run("refuse_no_response", pg6MakeHeld(t, func(o *pg6HeldObj) { o.SettleResponse = "" }), pg6BaseWant())
	run("refuse_bad_response_b64", pg6MakeHeld(t, func(o *pg6HeldObj) { o.SettleResponse = "!!!not-b64!!!" }), pg6BaseWant())
	run("refuse_no_report", pg6MakeHeld(t, func(o *pg6HeldObj) { o.Report = nil }), pg6BaseWant())
	run("refuse_empty_report_list", pg6MakeHeld(t, func(o *pg6HeldObj) { o.Report = json.RawMessage(`[]`) }), pg6BaseWant())
	run("refuse_report_missing_status", pg6MakeHeld(t, func(o *pg6HeldObj) { o.Report = json.RawMessage(`[{"property":"native_check"}]`) }), pg6BaseWant())

	run("refuse_no_lookup_onchain_fail", pg6MakeHeld(t, func(o *pg6HeldObj) { o.Lookup = nil }), pg6BaseWant())
	run("refuse_failed_tx_status_0x0", pg6MakeHeld(t, func(o *pg6HeldObj) {
		o.Lookup = json.RawMessage(strings.Replace(string(o.Lookup), `"status": "0x1"`, `"status": "0x0"`, 1))
	}), pg6BaseWant())
	run("refuse_altered_payload_value", pg6MakeHeld(t, func(o *pg6HeldObj) {
		o.PaymentPayload = pg6ReplaceB64(t, o.PaymentPayload, `"value":"10000"`, `"value":"10001"`)
	}), pg6BaseWant())

	wOtherTx := pg6BaseWant()
	wOtherTx.Transaction = "0x" + strings.Repeat("a", 64)
	run("refuse_other_transaction", baseHeld, wOtherTx)

	wOtherNet := pg6BaseWant()
	wOtherNet.Network = "eip155:8453"
	run("refuse_other_network", baseHeld, wOtherNet)

	wOtherNonce := pg6BaseWant()
	wOtherNonce.Nonce = "0x" + strings.Repeat("b", 64)
	run("refuse_other_nonce", baseHeld, wOtherNonce)

	wOtherAmt := pg6BaseWant()
	wOtherAmt.AmountMinor = 2
	run("refuse_other_amount", baseHeld, wOtherAmt)

	wOtherCur := pg6BaseWant()
	wOtherCur.Currency = "EUR"
	run("refuse_other_currency", baseHeld, wOtherCur)

	wNoAccepted := pg6BaseWant()
	wNoAccepted.Accepted = nil
	run("refuse_no_accepted_token", baseHeld, wNoAccepted)

	wZeroAtomic := pg6BaseWant()
	wZeroAtomic.Accepted[0].AtomicPerMinor = 0
	run("refuse_zero_atomic_per_minor", baseHeld, wZeroAtomic)

	wNilPayee := pg6BaseWant()
	wNilPayee.Payee = nil
	run("refuse_nil_payee_fn", baseHeld, wNilPayee)

	wWrongPayee := pg6BaseWant()
	wWrongPayee.Payee = func(string) bool { return false }
	run("refuse_wrong_payee", baseHeld, wWrongPayee)

	// Direct helper tests.
	wDirect := pg6BaseWant()
	wDirect.Accepted = append(wDirect.Accepted, acceptedAsset{
		Network: "eip155:84532", Asset: otherToken, Currency: "USD", AtomicPerMinor: 100,
	})
	acceptedCases := map[string]bool{
		"first_asset_match":       acceptedAmount(wDirect, pg6X402Asset, big.NewInt(10000)),
		"first_asset_upper_case":  acceptedAmount(wDirect, strings.ToUpper(pg6X402Asset), big.NewInt(10000)),
		"second_asset_match":      acceptedAmount(wDirect, otherToken, big.NewInt(100)),
		"wrong_amount":            acceptedAmount(wDirect, pg6X402Asset, big.NewInt(9999)),
		"wrong_asset":             acceptedAmount(wDirect, otherAddr, big.NewInt(10000)),
		"wrong_currency":          acceptedAmount(settlementWant{Network: "eip155:84532", AmountMinor: 1, Currency: "EUR", Accepted: wDirect.Accepted}, pg6X402Asset, big.NewInt(10000)),
		"wrong_network":           acceptedAmount(settlementWant{Network: "eip155:1", AmountMinor: 1, Currency: "USD", Accepted: wDirect.Accepted}, pg6X402Asset, big.NewInt(10000)),
		"zero_atomic_per_minor":   acceptedAmount(settlementWant{Network: "eip155:84532", AmountMinor: 1, Currency: "USD", Accepted: []acceptedAsset{{Network: "eip155:84532", Asset: pg6X402Asset, Currency: "USD", AtomicPerMinor: 0}}}, pg6X402Asset, big.NewInt(0)),
		"negative_atomic_ignored": acceptedAmount(settlementWant{Network: "eip155:84532", AmountMinor: 1, Currency: "USD", Accepted: []acceptedAsset{{Network: "eip155:84532", Asset: pg6X402Asset, Currency: "USD", AtomicPerMinor: -10}}}, pg6X402Asset, big.NewInt(-10)),
	}

	var baseLookup x402.Lookup
	require.NoError(t, json.Unmarshal(pg6ReadX402Positive(t, "lookup.json"), &baseLookup))
	paddedPayee := "0x" + strings.Repeat("0", 24) + strings.TrimPrefix(pg6X402Payee, "0x")
	paddedPayer := "0x" + strings.Repeat("0", 24) + strings.TrimPrefix(pg6X402Payer, "0x")
	synthLookup := x402.Lookup{
		TransactionReceipt: &x402.RPCReceipt{
			Logs: []x402.RPCLog{
				// Valid transfer in asset 1 (10000 = 0x2710)
				{Address: pg6X402Asset, Topics: []string{transferTopic, paddedPayer, paddedPayee}, Data: "0x2710"},
				// Valid transfer in asset 2 (100 = 0x64)
				{Address: otherToken, Topics: []string{strings.ToUpper(transferTopic), paddedPayer, strings.ToUpper(paddedPayee)}, Data: "0x64"},
				// Ignored: wrong topic count
				{Address: pg6X402Asset, Topics: []string{transferTopic, paddedPayee}, Data: "0x2710"},
				// Ignored: short topic2
				{Address: pg6X402Asset, Topics: []string{transferTopic, paddedPayer, "0x1234"}, Data: "0x2710"},
				// Ignored: invalid hex data
				{Address: pg6X402Asset, Topics: []string{transferTopic, paddedPayer, paddedPayee}, Data: "0xzzzz"},
				// Valid auth 1 & auth 2 for payer on asset 1
				{Address: pg6X402Asset, Topics: []string{authorizationUsedTopic, paddedPayer, "0x" + strings.Repeat("1", 64)}, Data: "0x"},
				{Address: strings.ToUpper(pg6X402Asset), Topics: []string{strings.ToUpper(authorizationUsedTopic), strings.ToUpper(paddedPayer), "0x" + strings.Repeat("2", 64)}, Data: "0x"},
				// Ignored auth: different asset
				{Address: otherToken, Topics: []string{authorizationUsedTopic, paddedPayer, "0x" + strings.Repeat("3", 64)}, Data: "0x"},
				// Ignored auth: short topic1
				{Address: pg6X402Asset, Topics: []string{authorizationUsedTopic, "0x1234", "0x" + strings.Repeat("4", 64)}, Data: "0x"},
			},
		},
	}
	fittingCases := map[string]int{
		"nil_receipt":       fittingTransfers(x402.Lookup{}, wDirect, pg6X402Payee),
		"positive_vector":   fittingTransfers(baseLookup, pg6BaseWant(), pg6X402Payee),
		"two_assets_match":  fittingTransfers(synthLookup, wDirect, pg6X402Payee),
		"single_asset_only": fittingTransfers(synthLookup, pg6BaseWant(), pg6X402Payee),
		"other_payee":       fittingTransfers(synthLookup, wDirect, otherAddr),
	}
	authCases := map[string]int{
		"nil_receipt":      authorizationsBy(x402.Lookup{}, pg6X402Asset, pg6X402Payer),
		"positive_vector":  authorizationsBy(baseLookup, pg6X402Asset, pg6X402Payer),
		"two_for_payer":    authorizationsBy(synthLookup, pg6X402Asset, pg6X402Payer),
		"one_other_asset":  authorizationsBy(synthLookup, otherToken, pg6X402Payer),
		"zero_other_payer": authorizationsBy(synthLookup, pg6X402Asset, otherAddr),
	}
	readableCases := map[string]bool{
		"valid_single":               readableReport([]byte(`[{"property":"native_check","status":"PASS","method":"recorded"}]`)),
		"valid_two":                  readableReport([]byte(`[{"property":"a","status":"PASS"},{"property":"b","status":"FAIL"}]`)),
		"invalid_second_no_status":   readableReport([]byte(`[{"property":"a","status":"PASS"},{"property":"b"}]`)),
		"invalid_second_no_property": readableReport([]byte(`[{"property":"a","status":"PASS"},{"status":"PASS"}]`)),
		"invalid_empty":              readableReport([]byte(`[]`)),
		"invalid_object":             readableReport([]byte(`{}`)),
		"invalid_null":               readableReport([]byte(`null`)),
		"invalid_wrong_method_type":  readableReport([]byte(`[{"property":"a","status":"PASS","method":false}]`)),
		"invalid_not_json":           readableReport([]byte(`not-json`)),
	}

	exObjCases := map[string]pg6ReportJSONResult{}
	for name, raw := range map[string]string{
		"ok_case_preserved": `{"from":"a","From":"b","num":1}`,
		"err_array":         `[1,2]`,
		"err_malformed":     `{bad`,
	} {
		m, err := exactObject([]byte(raw))
		exObjCases[name] = pg6JSONRes(t, m, err)
	}

	tmObj, err := exactObject([]byte(`{"str":"hello","empty":"","num":42,"nullv":null,"obj":{"a":1}}`))
	require.NoError(t, err)
	textCases := map[string]string{
		"present_string": textMember(tmObj, "str"),
		"empty_string":   textMember(tmObj, "empty"),
		"absent_key":     textMember(tmObj, "missing"),
		"number_value":   textMember(tmObj, "num"),
		"null_value":     textMember(tmObj, "nullv"),
		"object_value":   textMember(tmObj, "obj"),
	}

	fix := pg6SettlementReportFixture{
		SettlementFromCheck: cases,
		AcceptedAmount:      acceptedCases,
		FittingTransfers:    fittingCases,
		AuthorizationsBy:    authCases,
		ReadableReport:      readableCases,
		ExactObject:         exObjCases,
		TextMember:          textCases,
	}
	pg6Compare(t, "settlement_report.json", pg3Marshal(t, fix))
}
