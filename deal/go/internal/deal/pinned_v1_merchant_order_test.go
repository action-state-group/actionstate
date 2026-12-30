// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"path/filepath"
	"strconv"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/require"
)

type pg4MerchantOrderFixture struct {
	Target            string              `json:"target"`
	NormalOrigin      []pg4StringCase     `json:"normal_origin"`
	CardLike          []pg4BoolCase       `json:"card_like"`
	RefuseCardData    []pg4ErrCase        `json:"refuse_card_data"`
	HoldsCardData     []pg4BoolCase       `json:"holds_card_data"`
	PaymentRefValues  []pg4StringListCase `json:"payment_ref_values"`
	ScrubPaymentRefs  []pg4ScrubCase      `json:"scrub_payment_refs"`
	V1GateScrubbed    []pg4ErrCase        `json:"v1_gate_scrubbed"`
	V1PaymentRowNotes []pg4RowNotesCase   `json:"v1_payment_row_notes"`
}

type pg4BoolCase struct {
	Name  string `json:"name"`
	Value bool   `json:"value"`
}

type pg4StringListCase struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type pg4ScrubCase struct {
	Name      string `json:"name"`
	Output    string `json:"output"`
	SHA256    string `json:"sha256"`
	Unchanged bool   `json:"unchanged"`
}

type pg4RowNotesCase struct {
	Name      string `json:"name"`
	NotesJCS  string `json:"notes_jcs,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Error     string `json:"error,omitempty"`
	SafeError string `json:"safe_error,omitempty"`
}

func TestPinnedV1MerchantOrder(t *testing.T) {
	ctx := t.Context()
	cryptotest.SetGlobalRandom(t, pg4Seed("TestPinnedV1MerchantOrder"))

	fix := pg4MerchantOrderFixture{
		Target: "deal/go/internal/deal/deal_v1_merchant_order.go",
	}

	// 1. normalOrigin (valid normalizations + all refusal classes).
	for _, tc := range []struct{ name, raw string }{
		{"mixed_case_https", "https://Shop.Example"},
		{"trailing_slash", "https://shop.example/"},
		{"default_https_port", "HTTPS://SHOP.EXAMPLE:443"},
		{"default_http_port", "http://shop.example:80"},
		{"idna_unicode", "https://Bücher.example"},
		{"idna_whitespace", " https://bücher.example "},
		{"punycode_upper", "https://xn--bcher-kva.EXAMPLE"},
		{"refuse_path", "https://shop.example/checkout"},
		{"refuse_query", "https://shop.example/?order=1"},
		{"refuse_userinfo", "https://user@shop.example"},
		{"refuse_non_default_port", "https://shop.example:8443"},
		{"refuse_fragment", "https://shop.example/#done"},
		{"refuse_ftp_scheme", "ftp://shop.example"},
		{"refuse_missing_scheme", "shop.example"},
		{"refuse_empty_host", "https://"},
	} {
		got, err := normalOrigin(tc.raw)
		row := pg4StringCase{Name: tc.name, Value: got}
		if err != nil {
			row.ErrorKind, row.Error, row.SafeError = pg4ErrInfo(err)
		}
		fix.NormalOrigin = append(fix.NormalOrigin, row)
	}

	// 2. cardLike & 3. refuseCardData.
	for _, tc := range []struct{ name, ref string }{
		{"visa_plain", "4111111111111111"},
		{"visa_spaced", "4111 1111 1111 1111"},
		{"visa_dashed", "4111-1111-1111-1111"},
		{"mastercard", "5555555555554444"},
		{"amex", "378282246310005"},
		{"discover", "6011111111111117"},
		{"jcb", "3530111333300000"},
		{"diners", "30569309025904"},
		{"bad_luhn", "4111111111111112"},
		{"order_id", "A-1234"},
		{"ln_hash", pg4SynthPayHash},
		{"non_network_luhn_valid", "1002003004005005"},
		{"empty", ""},
	} {
		fix.CardLike = append(fix.CardLike, pg4BoolCase{Name: tc.name, Value: cardLike(tc.ref)})
		k, txt, safe := pg4ErrInfo(refuseCardData("--payment-ref", tc.ref))
		fix.RefuseCardData = append(fix.RefuseCardData, pg4ErrCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
	}
	{
		k, txt, safe := pg4ErrInfo(refuseCardData("--other-flag", "4111-1111-1111-1111"))
		fix.RefuseCardData = append(fix.RefuseCardData, pg4ErrCase{Name: "custom_flag_name_visa_dashed", ErrorKind: k, Error: txt, SafeError: safe})
	}

	// 4. holdsCardData.
	for _, tc := range []struct{ name, ref string }{
		{"ordinary_order", "ORD-77"},
		{"plain_card", "4111111111111111"},
		{"labelled_card", "visa-4111-1111-1111-1111"},
		{"markup_wrapped_card", "<style>visa-4111-1111-1111-1111</style>"},
		{"code_word_and_number", "OTP 481516"},
	} {
		fix.HoldsCardData = append(fix.HoldsCardData, pg4BoolCase{Name: tc.name, Value: holdsCardData(tc.ref)})
	}

	// 5. paymentRefValues & 6. scrubPaymentRefs.
	for _, tc := range []struct{ name, raw string }{
		{"not_json", "not json"},
		{"no_payment_ref_preserves_big_int_and_html", `{"amount": 12345678901234567890, "note": "<b>"}`},
		{"normal_merchant_order", `{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"ORD-12","origin":"https://kettle.example"}}`},
		{"changed_preserves_big_int_and_html_unescaped", `{"amount":12345678901234567890,"note":"<b>&</b>","payment_ref":{"type":"x-deal-v1.merchant_order","value":"ORD-12","origin":"https://kettle.example"}}`},
		{"card_value_kept_origin_blanked", `{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"4111 1111 1111 1111","origin":"https://kettle.example"}}`},
		{"labelled_card_value_kept", `{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"visa-4111-1111-1111-1111","origin":"https://kettle.example"}}`},
		{"card_in_origin_extracted", `{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"ORD-12","origin":"https://4111111111111111.example"}}`},
		{"nested_array_payment_refs", `{"items":[{"payment_ref":{"type":"acp.order_id","value":"ACP-1"}},{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"ORD-2","origin":"https://5555555555554444.example"}},{"other":"keep"}]}`},
	} {
		vals := paymentRefValues([]byte(tc.raw))
		fix.PaymentRefValues = append(fix.PaymentRefValues, pg4StringListCase{Name: tc.name, Values: vals})

		scrubbed := scrubPaymentRefs([]byte(tc.raw))
		fix.ScrubPaymentRefs = append(fix.ScrubPaymentRefs, pg4ScrubCase{
			Name:      tc.name,
			Output:    string(scrubbed),
			SHA256:    pg4SHA256Hex(scrubbed),
			Unchanged: bytes.Equal(scrubbed, []byte(tc.raw)),
		})
	}

	// 7. v1GateScrubbed (counterparty, adjudicator, audit audiences).
	mailRaw := "From: orders@kettle.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your order 739142\r\n\r\nOrder 739142. Contact private-person@example.test or 512 555 0187. OTP 481516.\r\n"
	baseEvents := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Amy Quill", Domain: "kettle.example", Email: "alice@example.test", Phone: "512 555 0187"}}}},
		{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(mailRaw), Parsed: merchantEmailParsed{OrderID: "739142", Subject: "Your order 739142"}}}}},
	}
	legJSON := func(value, origin string) []byte {
		return []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":` + strconv.Quote(value) + `,"origin":` + strconv.Quote(origin) + `}}`)
	}
	for _, tc := range []struct {
		name     string
		data     []byte
		events   []sealedEvent
		audience string
		own      []string
	}{
		{"counterparty_clean_order", legJSON("K-12", "https://kettle.example"), baseEvents, dealprofile.AudienceCounterparty, nil},
		{"counterparty_email_order_id_allowed", legJSON("739142", "https://kettle.example"), baseEvents, dealprofile.AudienceCounterparty, nil},
		{"counterparty_held_email_in_ref_refused", legJSON("alice@example.test", "https://kettle.example"), baseEvents, dealprofile.AudienceCounterparty, nil},
		{"counterparty_held_email_allowed_when_in_own", legJSON("alice@example.test", "https://kettle.example"), baseEvents, dealprofile.AudienceCounterparty, []string{"alice@example.test"}},
		{"counterparty_held_phone_in_ref_refused", legJSON("5125550187", "https://kettle.example"), baseEvents, dealprofile.AudienceCounterparty, nil},
		{"counterparty_email_body_otp_refused", legJSON("481516", "https://kettle.example"), baseEvents, dealprofile.AudienceCounterparty, nil},
		{"counterparty_card_in_origin_refused", legJSON("K-12", "https://4111111111111111.example"), baseEvents, dealprofile.AudienceCounterparty, nil},
		{"counterparty_held_domain_outside_ref_refused", []byte(`{"note":"https://kettle.example"}`), baseEvents, dealprofile.AudienceCounterparty, nil},
		{"adjudicator_clean_order", legJSON("739142", "https://kettle.example"), baseEvents, dealprofile.AudienceAdjudicator, nil},
		{"adjudicator_independent_msg_code_refused", legJSON("739142", "https://kettle.example"), append(append([]sealedEvent{}, baseEvents...), sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{From: "agent", Text: "code 739142"}}}), dealprofile.AudienceAdjudicator, nil},
		{"audit_clean_order", legJSON("K-12", "https://shop.example"), baseEvents, dealprofile.AudienceAudit, nil},
		{"audit_short_first_name_in_ref_refused", legJSON("Amy", "https://shop.example"), baseEvents, dealprofile.AudienceAudit, nil},
		{"audit_labelled_card_in_ref_refused", legJSON("visa-4111-1111-1111-1111", "https://shop.example"), baseEvents, dealprofile.AudienceAudit, nil},
	} {
		k, txt, safe := pg4ErrInfo(v1GateScrubbed(tc.data, tc.events, tc.audience, tc.own...))
		fix.V1GateScrubbed = append(fix.V1GateScrubbed, pg4ErrCase{Name: tc.name, ErrorKind: k, Error: txt, SafeError: safe})
	}

	// 8. v1PaymentRowNotes (all combinations of one-sided, ref-after-payment, no-ref, private-type, payee-leg, failed-send, corrupt-event, missing-table).
	runDirectSettle := func(p *pg4Party, in settleIn) {
		cmd := dealSettleCommand()
		t.Setenv("CAPSULECTL_JSON", "1")
		var outBuf, errBuf bytes.Buffer
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)
		cmd.SetContext(ctx)
		require.NoError(t, p.session.settle(ctx, cmd, in))
	}
	captureNotes := func(name string, p *pg4Party, dealID string, rows []string, payments map[string]xdealv1.PaymentResult) {
		d, err := p.session.v1DealOf(ctx, dealID)
		require.NoError(t, err)
		got, nErr := p.session.v1PaymentRowNotes(ctx, d, rows, payments)
		row := pg4RowNotesCase{Name: name}
		if nErr != nil {
			row.ErrorKind, row.Error, row.SafeError = pg4ErrInfo(nErr)
		} else {
			row.NotesJCS, row.SHA256 = pg4JCS(t, got)
		}
		fix.V1PaymentRowNotes = append(fix.V1PaymentRowNotes, row)
	}

	// a) Two-sided non-merchant deal -> empty notes.
	{
		h := pg4SetupV1Deal(t, "mo-two-sided-clean", 4500, "USD", true, false, false, nil, nil)
		captureNotes("two_sided_no_merchant_empty", h.buyer, h.dealID, []string{"paid_as_agreed"}, nil)
	}

	// b) No-layer deal with merchant order bound before payment -> noteOneSided (+ notePrivateType only on unjoined row).
	{
		h := pg4SetupV1Deal(t, "mo-bound-before", 4500, "USD", true, true, false, nil, nil)
		chk, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "A-1234", false, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, sent: true, ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"}})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, status: legSettled, out: filepath.Join(h.buyer.dir, "paid.json")})
		captureNotes("no_layer_bound_before_paying", h.buyer, h.dealID, []string{"paid_as_agreed"}, nil)
		captureNotes("no_layer_bound_before_unjoined", h.buyer, h.dealID, []string{"paid_as_agreed", "deposit"}, map[string]xdealv1.PaymentResult{
			"paid_as_agreed": {Reason: xdealv1.ReasonUnjoined},
			"deposit":        {Reason: "not_agreed"},
		})
	}

	// c) No-layer deal with merchant order recorded after payment -> noteOneSided + noteRefAfterPayment (+ notePrivateType).
	{
		h := pg4SetupV1Deal(t, "mo-after-pay", 4500, "USD", true, true, false, nil, nil)
		chk, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "", true, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, sent: true, ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"}})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, status: legSettled, ref: paymentRefFlags{Value: "A-1"}, out: filepath.Join(h.buyer.dir, "paid.json")})
		captureNotes("no_layer_after_payment_unjoined", h.buyer, h.dealID, []string{"paid_as_agreed"}, map[string]xdealv1.PaymentResult{"paid_as_agreed": {Reason: xdealv1.ReasonUnjoined}})
	}

	// d) No-layer deal settled with --no-payment-ref -> noteNoRef takes precedence over noteRefAfterPayment.
	{
		h := pg4SetupV1Deal(t, "mo-no-ref", 4500, "USD", true, true, false, nil, nil)
		chk, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "", true, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, sent: true, ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"}})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, status: legSettled, noRef: true, out: filepath.Join(h.buyer.dir, "paid.json")})
		captureNotes("no_layer_no_payment_ref", h.buyer, h.dealID, []string{"paid_as_agreed"}, nil)
	}

	// e) Failed after-payment checkout -> AmountMinor cleared, so noteRefAfterPayment is NOT emitted.
	{
		h := pg4SetupV1Deal(t, "mo-failed-after", 4500, "USD", true, true, false, nil, nil)
		chk, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "", true, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, sent: true, ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"}})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, status: legFailed, out: filepath.Join(h.buyer.dir, "failed.json")})
		captureNotes("no_layer_failed_checkout_no_after_note", h.buyer, h.dealID, []string{"paid_as_agreed"}, nil)
	}

	// f) Seller payee leg under merchantOrderType (no send row) -> sets merchant=true -> notePrivateType when unjoined.
	{
		h := pg4SetupV1Deal(t, "mo-payee-side", 4500, "USD", true, false, false, nil, nil)
		h.seller.now = h.seller.now.Add(1 * time.Minute)
		runDirectSettle(h.seller, settleIn{
			dealID:        h.dealID,
			status:        legSettled,
			received:      4500,
			receiveFee:    0,
			hasReceived:   true,
			hasReceiveFee: true,
			ref:           paymentRefFlags{Type: merchantOrderType, Value: "ORD-77", Origin: "https://shop.example"},
			out:           filepath.Join(h.seller.dir, "payee.json"),
		})
		captureNotes("seller_payee_leg_merchant_unjoined", h.seller, h.dealID, []string{"paid_as_agreed"}, map[string]xdealv1.PaymentResult{"paid_as_agreed": {Reason: xdealv1.ReasonUnjoined}})
	}

	// g) Corrupt deal_v1_events.local JSON -> ErrCorrupt; and missing deal_v1_sends table -> degrades cleanly.
	{
		h := pg4SetupV1Deal(t, "mo-corrupt-and-missing-tbl", 4500, "USD", true, true, false, nil, nil)
		chk, _ := pg4AddBuyerCheck(t, h, "pay", 4500, "USD", "", true, "")
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, sent: true, ref: paymentRefFlags{Type: merchantOrderType, Origin: "https://shop.example"}})
		h.buyer.now = h.buyer.now.Add(1 * time.Minute)
		runDirectSettle(h.buyer, settleIn{dealID: h.dealID, check: chk, status: legSettled, ref: paymentRefFlags{Value: "A-1"}, out: filepath.Join(h.buyer.dir, "paid.json")})
		_, err := h.buyer.session.db.ExecContext(ctx, `UPDATE deal_v1_events SET local='{corrupt' WHERE deal_id=? AND kind='act'`, h.dealID)
		require.NoError(t, err)
		captureNotes("corrupt_send_event_json", h.buyer, h.dealID, []string{"paid_as_agreed"}, nil)

		_, err = h.buyer.session.db.ExecContext(ctx, `DROP TABLE deal_v1_sends`)
		require.NoError(t, err)
		captureNotes("missing_sends_table_degrades_cleanly", h.buyer, h.dealID, []string{"paid_as_agreed"}, nil)
	}

	pg4Compare(t, "v1_merchant_order.json", pg4Marshal(t, fix))
}
