// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The producer a caller of Check names goes in both sealed records
// (actionstate#4053). The expected values were written by
// actionstate/v0.51.0: set PIN_PRINT=1 to print what this code writes.
func pinTyped(t *testing.T, name, got string) {
	t.Helper()
	if os.Getenv("PIN_PRINT") != "" {
		fmt.Printf("PIN\t%q: %q,\n", name, got)
	}
	assert.Equal(t, fixedTyped[name], got, name)
}

func TestFixedBytesOfACheckWithAProducer(t *testing.T) {
	ctx := t.Context()
	buyer, seller := newSide(t, "buyer"), newSide(t, "seller")
	offer, err := buyer.store.Offer(ctx, fixedOffer(t, seller.keyID()), "offer-1")
	require.NoError(t, err)
	require.NoError(t, buyer.store.MarkWritten(ctx, offer))
	seller.receiveSent(offer.Pair, nil)
	seller.tick()
	amount := int64(9007199254740891)
	checked, err := seller.store.Check(ctx, offer.DealID, CheckIn{
		Check:    xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "commit", AmountMinor: &amount, Currency: "USD"}, PaymentRef: "réf-台-ü✓ <&>"},
		Verdict:  passVerdict(nonceOf("fixed card")),
		Producer: &dealprofile.Producer{Name: "Zürich <&>", Version: "1.0", Commit: strings.Repeat("9", 40)},
	})
	require.NoError(t, err)
	pinTyped(t, "check", string(seller.journalPayload(checked.Check)))
	pinTyped(t, "verdict", string(seller.journalPayload(checked.Verdict)))
}

var fixedTyped = map[string]string{
	"check":                 "{\"body\":{\"action\":\"commit\",\"amount_minor\":9007199254740891,\"currency\":\"USD\",\"nonce\":\"b37d8bc2602895a44b1897e2ca95113dd7b5f649dbe0555280523d876d061dd4\",\"payment_ref\":\"réf-台-ü✓ <&>\"},\"x-deal-v1\":{\"at\":\"2026-11-01T09:02:00Z\",\"canonicalization\":\"jcs\",\"deal_id\":\"deal-cc5c1b1adc4b8da4\",\"producer\":{\"commit\":\"9999999999999999999999999999999999999999\",\"name\":\"Zürich <&>\",\"version\":\"1.0\"},\"profile\":\"x-deal-v1\",\"record_type\":\"check\"}}",
	"verdict":               "{\"body\":{\"card_commitment\":\"b11bcd9bba6d99b8121b7c81277adda97556590d9572d634bb01f26ead0625e0\",\"differences\":[],\"nonce\":\"53ce6050b67ea03dee283199a6520c663251b9620eccddee345e423c02c71d9b\",\"options\":[],\"result\":\"pass\",\"rules\":{\"status\":\"not_configured\"}},\"x-deal-v1\":{\"at\":\"2026-11-01T09:02:00Z\",\"canonicalization\":\"jcs\",\"deal_id\":\"deal-cc5c1b1adc4b8da4\",\"producer\":{\"commit\":\"9999999999999999999999999999999999999999\",\"name\":\"Zürich <&>\",\"version\":\"1.0\"},\"profile\":\"x-deal-v1\",\"record_type\":\"verdict\",\"refs\":[{\"digest\":\"4dd6fdbeb6551c4d166474b028f21f1daf5945b3fab65e3dfe05d8125505dc73\",\"digest_alg\":\"SHA-256\",\"rel\":\"checks\",\"type\":\"deal-record\"}]}}",
	"ref array":             "refused: payment_ref is not a JSON object",
	"ref duplicate value":   "{\"type\":\"ln.payment_hash\",\"value\":\"ab\"}",
	"ref empty order":       "{\"origin\":\"https://shop.example\",\"type\":\"x-deal-v1.merchant_order\",\"value\":\"\"}",
	"ref ln":                "{\"type\":\"ln.payment_hash\",\"value\":\"ab\"}",
	"ref merchant order":    "{\"origin\":\"https://shop.example\",\"type\":\"x-deal-v1.merchant_order\",\"value\":\"a \\u003c\\u0026\\u003e ü-台\"}",
	"ref nothing":           "refused: payment_ref is not a JSON object",
	"ref null type":         "refused: payment_ref type  is neither a registered payment_ref type nor x-deal-v1.merchant_order (a receipt may also name x-deal-v1.cash)",
	"ref null value":        "refused: payment_ref has no value: the payment's reference",
	"ref null":              "refused: payment_ref is not a JSON object",
	"ref number origin":     "refused: payment_ref origin  is not a checkout origin: its scheme is not https or http",
	"ref number type":       "refused: payment_ref type  is neither a registered payment_ref type nor x-deal-v1.merchant_order (a receipt may also name x-deal-v1.cash)",
	"ref number value":      "refused: payment_ref has no value: the payment's reference",
	"ref other huge number": "refused: payment_ref member note does not go with ln.payment_hash",
	"ref other member":      "refused: payment_ref member note does not go with ln.payment_hash",
	"ref other object":      "refused: payment_ref member note does not go with ln.payment_hash",
	"ref trailing text":     "refused: payment_ref is not one JSON object: something follows it",
	"ref two objects":       "refused: payment_ref is not one JSON object: something follows it",
	"ref wrong case":        "refused: payment_ref type  is neither a registered payment_ref type nor x-deal-v1.merchant_order (a receipt may also name x-deal-v1.cash)",
	"ref cash":              "{\"type\":\"x-deal-v1.cash\",\"value\":\"\"}",
	"ref cash with more":    "refused: payment_ref type x-deal-v1.cash has the value \"\" and no other member",
}

// A payment_ref is read, refused and written again as the release did
// (actionstate#4053): each value is the written object, or the refusal.
func TestPaymentRefIsReadAsBefore(t *testing.T) {
	for name, raw := range map[string]string{
		"ln":                `{"value":"ab","type":"ln.payment_hash"}`,
		"merchant order":    `{"type":"x-deal-v1.merchant_order","value":"a <&> ü-台","origin":"https://shop.example"}`,
		"empty order":       `{"type":"x-deal-v1.merchant_order","value":"","origin":"https://shop.example"}`,
		"cash":              `{"type":"x-deal-v1.cash","value":""}`,
		"cash with more":    `{"type":"x-deal-v1.cash","value":"","note":7}`,
		"other member":      `{"type":"ln.payment_hash","value":"ab","note":7}`,
		"other huge number": `{"type":"ln.payment_hash","value":"ab","note":1e999}`,
		"other object":      `{"type":"ln.payment_hash","value":"ab","note":{"a":[1]}}`,
		"wrong case":        `{"Type":"ln.payment_hash","value":"ab"}`,
		"null value":        `{"type":"ln.payment_hash","value":null}`,
		"number value":      `{"type":"ln.payment_hash","value":5}`,
		"null type":         `{"type":null,"value":"ab"}`,
		"number type":       `{"type":5,"value":"ab"}`,
		"number origin":     `{"type":"x-deal-v1.merchant_order","value":"a","origin":5}`,
		"duplicate value":   `{"type":"ln.payment_hash","value":5,"value":"ab"}`,
		"null":              `null`,
		"array":             `[]`,
		"two objects":       `{"type":"x-deal-v1.cash","value":""} {}`,
		"trailing text":     `{"type":"x-deal-v1.cash","value":""} x`,
		"nothing":           ``,
	} {
		ref, err := checkPaymentRef(json.RawMessage(raw), true, true)
		got := ""
		if err != nil {
			got = "refused: " + err.Error()
		} else {
			written, err := json.Marshal(ref)
			require.NoError(t, err)
			got = string(written)
		}
		pinTyped(t, "ref "+name, got)
	}
}

// sameRemedy answers as reflect.DeepEqual did, which it replaced.
func TestSameRemedy(t *testing.T) {
	a, b := xdealv1.RefTo(strings.Repeat("a", 64)), xdealv1.RefTo(strings.Repeat("b", 64))
	again := xdealv1.RefTo(strings.Repeat("a", 64))
	all := []*xdealv1.RemedyFor{nil, {Row: "x"}, {Row: "y"}, {Row: "x", Ruling: &a}, {Row: "x", Ruling: &again}, {Row: "x", Ruling: &b}, {Row: "y", Ruling: &a}}
	for i, x := range all {
		for j, y := range all {
			assert.Equal(t, reflect.DeepEqual(x, y), sameRemedy(x, y), "%d %d", i, j)
		}
	}
}
