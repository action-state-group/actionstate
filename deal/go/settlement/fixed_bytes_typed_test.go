package settlement

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixedLegs pins the bytes the builders and Verify write (actionstate#4053).
// The expected values were written by actionstate/v0.51.0: set PIN_PRINT=1 to
// print what this code writes, in the form of the table.
func pin(t *testing.T, name, got string) {
	t.Helper()
	if os.Getenv("PIN_PRINT") != "" {
		fmt.Printf("PIN\t%q: %q,\n", name, got)
	}
	assert.Equal(t, fixedLegs[name], got, name)
}

func built(t *testing.T, b Built, err error) string {
	t.Helper()
	if err != nil {
		return "error: " + err.Error()
	}
	raw, jsonErr := b.JSON()
	require.NoError(t, jsonErr)
	digests := make([]string, 0, len(b.Objects))
	for d := range b.Objects {
		digests = append(digests, d)
	}
	slices.Sort(digests)
	return string(raw) + " | " + strings.Join(digests, ",") + " | " + strings.Join(b.AccountIDs, ",")
}

func TestFixedBytesOfTheBuilders(t *testing.T) {
	scale := func(n int) *int { return &n }
	str := func(v string) *string { return &v }
	receipt := x402Input("exact")
	receipt.Receipt = []byte("eyJhbGciOiJFZERTQSJ9.e30.c2ln")
	failed := x402Input("exact")
	failed.SettleResponse = []byte(strings.Replace(string(failed.SettleResponse), "true", "false", 1))
	upto := x402Input("upto")
	upto.ReceiveFee = str("5")
	unknown := x402Input("exact")
	unknown.Requirements = []byte(strings.Replace(string(unknown.Requirements), "0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913", "0x9999999999999999999999999999999999999999", 1))
	unknown.AssetScale = scale(18)
	for name, in := range map[string]X402Receipt{"payee": x402Input("exact"), "payee receipt": receipt, "payee failed": failed, "payee upto": upto, "payee scale": unknown,
		"payee upto without fee": x402Input("upto")} {
		b, err := PayeeObservedX402(in)
		pin(t, name, built(t, b, err))
	}

	goods := Delivery{TermsRef: strings.Repeat("a", 64), ObservedAt: "2026-10-01T12:00:05Z", ContentDigest: strings.Repeat("d", 64), Carrier: "Zürich ü台 <&>",
		Status: "delivered", ShippedAt: "2026-10-01T09:00:00Z", DeliveredAt: "2026-10-02T09:00:00Z", TrackingDigest: strings.Repeat("e", 64), Proof: []byte("%PDF proof")}
	sent, err := DeliveredSent(goods)
	pin(t, "sent", built(t, sent, err))
	got, err := DeliveredReceived(Delivery{TermsRef: strings.Repeat("a", 64), ObservedAt: "2026-10-01T12:00:05Z", ContentDigest: strings.Repeat("d", 64)})
	pin(t, "received", built(t, got, err))
	odd, err := DeliveredSent(Delivery{TermsRef: strings.Repeat("a", 64), ObservedAt: "2026-10-01T12:00:05Z", Carrier: "\xff"})
	pin(t, "sent carrier not UTF-8", built(t, odd, err))
	// Two qualifier names that would read the same once rewritten as UTF-8:
	// each stays its own member, so the account in one is seen.
	keys := buyerTerms()
	keys.PaymentRef = &PaymentRef{Type: "x.other", Value: "v", Qualifiers: map[string]string{"\xfe": "account-1", "\xff": "safe"}}
	keys.AccountIDs = []string{"account-1"}
	_, err = TermsPayer(keys)
	pin(t, "terms account under a name not UTF-8", fmt.Sprint(err))
	_, err = DeliveredSent(Delivery{TermsRef: strings.Repeat("a", 64), ObservedAt: "2026-10-01T12:00:05Z"})
	pin(t, "sent nothing", fmt.Sprint(err))

	terms := buyerTerms()
	terms.DescriptionDigest = strings.Repeat("b", 64)
	terms.PaymentRef.Qualifiers = map[string]string{"network": "eip155:8453", "extra": "Zürich <&>", "assetCode": "x"}
	b, err := TermsPayer(terms)
	pin(t, "terms", built(t, b, err))
	bare, err := TermsPayer(Terms{Amount: buyerTerms().Amount})
	pin(t, "terms bare", built(t, bare, err))
	for name, change := range map[string]func(*Terms){
		"terms qualifier type": func(in *Terms) { in.PaymentRef.Qualifiers = map[string]string{"type": "x"} },
		"terms account in qualifier": func(in *Terms) {
			in.PaymentRef.Qualifiers["network"] = testPayTo
			in.AccountIDs = []string{testPayTo}
		},
		"terms account in assetCode qualifier": func(in *Terms) {
			in.PaymentRef.Qualifiers = map[string]string{"network": "eip155:8453", "assetCode": testPayTo}
			in.AccountIDs = []string{testPayTo}
		},
		"terms bad amount":   func(in *Terms) { in.Amount.Value = "1.5" },
		"terms bad until":    func(in *Terms) { in.ValidUntil = "soon" },
		"terms bad digest":   func(in *Terms) { in.ContentDigest = "abc" },
		"terms bad ref type": func(in *Terms) { in.PaymentRef.Type = "" },
	} {
		in := buyerTerms()
		change(&in)
		_, err := TermsPayer(in)
		pin(t, name, fmt.Sprint(err))
	}

	payment := buyerPayment()
	payment.PaymentPayload = []byte(testPayload)
	payment.RoutingFee = str("3")
	payment.AccountIDs = []string{"buyer-account"}
	p, err := PayerObservedX402(payment)
	pin(t, "payer", built(t, p, err))
	plain, err := PayerObservedX402(buyerPayment())
	pin(t, "payer bare", built(t, plain, err))
	for name, change := range map[string]func(*X402Payment){
		"payer upto": func(in *X402Payment) {
			in.Requirements = []byte(strings.Replace(string(in.Requirements), "exact", "upto", 1))
		},
		"payer bad fee": func(in *X402Payment) { in.RoutingFee = str("x") },
		"payer payload unsettled": func(in *X402Payment) {
			in.SettleResponse = []byte(strings.Replace(string(in.SettleResponse), "true", "false", 1))
			in.PaymentPayload = []byte(testPayload)
		},
		"payer payload scheme": func(in *X402Payment) { in.PaymentPayload = []byte(`{"accepted":{"scheme":"upto"}}`) },
		"payer account enters": func(in *X402Payment) { in.AccountIDs = []string{"2026"} },
	} {
		in := buyerPayment()
		change(&in)
		_, err := PayerObservedX402(in)
		pin(t, name, fmt.Sprint(err))
	}
}

func TestFixedBytesOfVerify(t *testing.T) {
	b, err := TermsPayer(buyerTerms())
	require.NoError(t, err)
	terms, payer := seal(t, "terms", 0, b)
	in := buyerPayment()
	// seal set capsule_id to the string ComputeCapsuleID returned.
	in.TermsRef = terms.Capsule["capsule_id"].(string)
	paid, err := PayerObservedX402(in)
	require.NoError(t, err)
	paidLeg, _ := seal(t, "payer", 0, paid)
	payee := x402Input("exact")
	payee.TermsRef = in.TermsRef
	observed, err := PayeeObservedX402(payee)
	require.NoError(t, err)
	observedLeg, _ := seal(t, "payee", 1, observed)
	sent, err := DeliveredSent(Delivery{TermsRef: in.TermsRef, ObservedAt: "2026-10-01T12:00:05Z", ContentDigest: strings.Repeat("c", 64), Proof: []byte("proof")})
	require.NoError(t, err)
	sentLeg, _ := seal(t, "sent", 1, sent)
	got, err := DeliveredReceived(Delivery{TermsRef: in.TermsRef, ObservedAt: "2026-10-01T12:00:05Z", ContentDigest: strings.Repeat("c", 64)})
	require.NoError(t, err)
	gotLeg, _ := seal(t, "received", 0, got)

	// The legs as given, and with legs the verifier cannot read.
	odd := Leg{Label: "odd", Capsule: map[string]any{"capsule_id": json.Number("7"), "settlement": "not an object", "other": map[string]any{"x": nil}}}
	noSettlement := Leg{Label: "bare", Capsule: map[string]any{"capsule_id": strings.Repeat("f", 64)}}
	empty := Leg{Label: "nil"}
	wrongTypes := Leg{Label: "types", Capsule: map[string]any{"capsule_id": strings.Repeat("e", 64),
		"settlement": map[string]any{"leg": json.Number("1"), "terms_ref": in.TermsRef, "delivery": "x", "wrapped": []any{"x", map[string]any{"type": json.Number("2")}}}}}
	for name, legs := range map[string][]Leg{
		"verify all":  {terms, paidLeg, observedLeg, sentLeg, gotLeg},
		"verify odd":  {terms, sentLeg, odd, noSettlement, empty, wrongTypes},
		"verify none": {},
	} {
		raw, err := json.Marshal(Verify(Input{Legs: legs, Policy: map[string][]string{RolePayer: {payer}}}))
		require.NoError(t, err)
		pin(t, name, string(raw))
	}
}

// Typed reads each leg a builder writes, and one a caller wrote into Member,
// with no member lost, and refuses a member it has no place for.
func TestTypedReadsEveryMember(t *testing.T) {
	terms := buyerTerms()
	terms.DescriptionDigest = strings.Repeat("b", 64)
	terms.PaymentRef = &PaymentRef{Type: "ap2.payment_id", Value: "<&> ü台", Qualifiers: nil}
	for name, build := range map[string]func() (Built, error){
		"terms": func() (Built, error) { return TermsPayer(terms) },
		"payer": func() (Built, error) { return PayerObservedX402(buyerPayment()) },
		"payee": func() (Built, error) { return PayeeObservedX402(x402Input("exact")) },
		"sent": func() (Built, error) {
			return DeliveredSent(Delivery{TermsRef: strings.Repeat("a", 64), ObservedAt: "2026-10-01T12:00:05Z", Carrier: "ups", Status: "failed", Proof: []byte("p")})
		},
		"received": func() (Built, error) {
			return DeliveredReceived(Delivery{TermsRef: strings.Repeat("a", 64), ObservedAt: "2026-10-01T12:00:05Z", ContentDigest: strings.Repeat("d", 64)})
		},
		"written by a caller": func() (Built, error) {
			return Built{Member: map[string]any{"version": Version, "leg": LegPayeeObserved, "terms_ref": "", "payment_ref": map[string]any{"type": "ln.payment_hash", "value": "x"},
				"received": map[string]any{"value": "1", "assetCode": "a", "assetScale": json.Number("11")}, "sealer_role": RolePayee}}, nil
		},
	} {
		b, err := build()
		require.NoError(t, err, name)
		m, err := b.Typed()
		require.NoError(t, err, name)
		got, err := json.Marshal(m)
		require.NoError(t, err, name)
		want, err := b.JSON()
		require.NoError(t, err, name)
		assert.JSONEq(t, string(want), string(got), name)
	}
	for name, member := range map[string]map[string]any{
		"an unknown member":   {"version": Version, "extra": 1},
		"another case":        {"version": Version, "LEG": LegTerms},
		"a nested other case": {"version": Version, "delivery": map[string]any{"Direction": "sent"}},
		"two names alike":     {"payment_ref": map[string]any{"type": "x.other", "\xfe": "a", "\xff": "b"}},
		"a value of another":  {"payment_ref": map[string]any{"type": 7}},
	} {
		_, err := Built{Member: member}.Typed()
		require.Error(t, err, name)
		assert.NotEmpty(t, err.Error(), name)
	}
	_, err := Built{Member: map[string]any{"payment_ref": map[string]any{"type": 7}}}.Typed()
	assert.ErrorContains(t, err, "payment_ref type is not a string")
}

// A member an unregistered reference type qualifies, whatever its name or
// value, stays a qualifier; an empty carrier and an empty wrapped list are
// members, not absent ones.
func TestTypedKeepsWhatALegCarries(t *testing.T) {
	leg := Built{Member: map[string]any{"version": Version, "leg": LegDelivered, "sealer_role": RolePayee, "terms_ref": strings.Repeat("a", 64),
		"observed_at": "2026-10-01T12:00:05Z", "delivery": map[string]any{"direction": "sent", "carrier": ""}, "wrapped": []any{},
		"payment_ref": map[string]any{"type": "x.other", "value": "v", "TYPE": json.Number("7"), "n": nil, "Value": "w",
			"nil list": []any(nil), "nil object": map[string]any(nil), "list": []any{}, "object": map[string]any{}}}}
	m, err := leg.Typed()
	require.NoError(t, err)
	got, err := json.Marshal(m)
	require.NoError(t, err)
	want, err := leg.JSON()
	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(got))
}

var fixedLegs = map[string]string{
	"sent carrier not UTF-8":               "{\"delivery\":{\"carrier\":\"�\",\"direction\":\"sent\"},\"leg\":\"delivered\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"sealer_role\":\"payee\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\"} |  | ",
	"terms account under a name not UTF-8": "refusing to seal: the leg would carry an account identifier in clear",
	"payee":                                "{\"leg\":\"payee_observed\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"payment_ref\":{\"network\":\"eip155:8453\",\"type\":\"x402.transaction\",\"value\":\"0x5a1f00000000000000000000000000000000000000000000000000000000c3d2\"},\"receive_fee\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"0\"},\"received\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"1500000\"},\"sealer_role\":\"payee\",\"status\":\"settled\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.settle-response\"}]} | 8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3 | 0x1111111111111111111111111111111111111aaa,0x2222222222222222222222222222222222222bbb",
	"payee receipt":                        "{\"leg\":\"payee_observed\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"payment_ref\":{\"network\":\"eip155:8453\",\"type\":\"x402.transaction\",\"value\":\"0x5a1f00000000000000000000000000000000000000000000000000000000c3d2\"},\"receive_fee\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"0\"},\"received\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"1500000\"},\"sealer_role\":\"payee\",\"status\":\"settled\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.settle-response\"},{\"digest\":\"b8cc7dd5077a7f74fc0ab6a7289d7c4a1b60a09c605ddc290dea02911bb94bf5\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.receipt\"}]} | 8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3,b8cc7dd5077a7f74fc0ab6a7289d7c4a1b60a09c605ddc290dea02911bb94bf5 | 0x1111111111111111111111111111111111111aaa,0x2222222222222222222222222222222222222bbb",
	"payee failed":                         "{\"leg\":\"payee_observed\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"payment_ref\":{\"network\":\"eip155:8453\",\"type\":\"x402.transaction\",\"value\":\"0x5a1f00000000000000000000000000000000000000000000000000000000c3d2\"},\"receive_fee\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"0\"},\"received\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"1500000\"},\"sealer_role\":\"payee\",\"status\":\"failed\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"e436cee89c60ca33f8ead08a35fae577707ef7d2addf1b1dd59d0c84f578458a\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.settle-response\"}]} | e436cee89c60ca33f8ead08a35fae577707ef7d2addf1b1dd59d0c84f578458a | 0x1111111111111111111111111111111111111aaa,0x2222222222222222222222222222222222222bbb",
	"payee upto":                           "{\"leg\":\"payee_observed\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"payment_ref\":{\"network\":\"eip155:8453\",\"type\":\"x402.transaction\",\"value\":\"0x5a1f00000000000000000000000000000000000000000000000000000000c3d2\"},\"receive_fee\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"5\"},\"received\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"1500000\"},\"sealer_role\":\"payee\",\"status\":\"settled\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.settle-response\"}]} | 8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3 | 0x1111111111111111111111111111111111111aaa,0x2222222222222222222222222222222222222bbb",
	"payee scale":                          "{\"leg\":\"payee_observed\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"payment_ref\":{\"network\":\"eip155:8453\",\"type\":\"x402.transaction\",\"value\":\"0x5a1f00000000000000000000000000000000000000000000000000000000c3d2\"},\"receive_fee\":{\"assetCode\":\"eip155:8453/erc20:0x9999999999999999999999999999999999999999\",\"assetScale\":18,\"value\":\"0\"},\"received\":{\"assetCode\":\"eip155:8453/erc20:0x9999999999999999999999999999999999999999\",\"assetScale\":18,\"value\":\"1500000\"},\"sealer_role\":\"payee\",\"status\":\"settled\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.settle-response\"}]} | 8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3 | 0x1111111111111111111111111111111111111aaa,0x2222222222222222222222222222222222222bbb",
	"payee upto without fee":               "error: a receive fee may apply for the upto scheme: give the fee the payee's system reported (0 if none)",
	"sent":                                 "{\"delivery\":{\"carrier\":\"Zürich ü台 \\u003c\\u0026\\u003e\",\"content_digest\":\"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd\",\"delivered_at\":\"2026-10-02T09:00:00Z\",\"direction\":\"sent\",\"shipped_at\":\"2026-10-01T09:00:00Z\",\"status\":\"delivered\",\"tracking_digest\":\"eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee\"},\"leg\":\"delivered\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"sealer_role\":\"payee\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"1e13643ee6edb8d1a928b9737d4c1e8a2761b3b5bde8bbd4d2b4434561c20ee8\",\"digest_alg\":\"SHA-256\",\"type\":\"delivery.proof\"}]} | 1e13643ee6edb8d1a928b9737d4c1e8a2761b3b5bde8bbd4d2b4434561c20ee8 | ",
	"received":                             "{\"delivery\":{\"content_digest\":\"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd\",\"direction\":\"received\"},\"leg\":\"delivered\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"sealer_role\":\"payer\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\"} |  | ",
	"sent nothing":                         "the leg would not verify: settlement_malformed",
	"terms":                                "error: the leg would not verify: settlement_malformed",
	"terms bare":                           "{\"amount\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"1500000\"},\"leg\":\"terms\",\"sealer_role\":\"payer\",\"version\":\"0\"} |  | ",
	"terms bad amount":                     "the leg would not verify: amount_not_exact",
	"terms bad until":                      "the leg would not verify: settlement_malformed",
	"terms bad digest":                     "the leg would not verify: settlement_malformed",
	"terms bad ref type":                   "<nil>",
	"terms qualifier type":                 "a payment reference qualifier cannot be named type: it would replace the reference's own member",
	"terms account in qualifier":           "refusing to seal: the leg would carry an account identifier in clear",
	"terms account in assetCode qualifier": "the leg would not verify: settlement_malformed",
	"payer":                                "{\"amount\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"1500000\"},\"leg\":\"payer_observed\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"payment_ref\":{\"network\":\"eip155:8453\",\"type\":\"x402.transaction\",\"value\":\"0x5a1f00000000000000000000000000000000000000000000000000000000c3d2\"},\"routing_fee\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"3\"},\"sealer_role\":\"payer\",\"status\":\"settled\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.settle-response\"},{\"digest\":\"022503bd28717aa2d9674f72f59ac79ad03cd1b7be3d3111db283cb65703ea6a\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.payment-payload\"}]} | 022503bd28717aa2d9674f72f59ac79ad03cd1b7be3d3111db283cb65703ea6a,8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3 | 0x1111111111111111111111111111111111111aaa,0x2222222222222222222222222222222222222bbb,buyer-account,0x2222222222222222222222222222222222222bbb,0x1111111111111111111111111111111111111aaa",
	"payer bare":                           "{\"amount\":{\"assetCode\":\"eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913\",\"assetScale\":6,\"value\":\"1500000\"},\"leg\":\"payer_observed\",\"observed_at\":\"2026-10-01T12:00:05Z\",\"payment_ref\":{\"network\":\"eip155:8453\",\"type\":\"x402.transaction\",\"value\":\"0x5a1f00000000000000000000000000000000000000000000000000000000c3d2\"},\"sealer_role\":\"payer\",\"status\":\"settled\",\"terms_ref\":\"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"version\":\"0\",\"wrapped\":[{\"digest\":\"8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3\",\"digest_alg\":\"SHA-256\",\"type\":\"x402.settle-response\"}]} | 8c0d54adbd7891172eab3b530b3b28c45f5a7a3c14efc33b2e5ec873a585c5e3 | 0x1111111111111111111111111111111111111aaa,0x2222222222222222222222222222222222222bbb",
	"payer payload unsettled":              "a payment payload is a live authorization until the payment settles: give it only for a settled payment",
	"payer payload scheme":                 "the payment payload is for another scheme than the payment requirements",
	"payer account enters":                 "refusing to seal: the leg would carry an account identifier in clear",
	"payer upto":                           "the upto scheme's paid amount is not in the payment requirements: only the exact scheme is built",
	"payer bad fee":                        "the routing fee must be an integer string in the asset's atomic units",
	"verify all":                           "{\"conforming\":false,\"failures\":[{\"records\":[\"payee\"],\"code\":\"sealer_not_authorized_for_role\"},{\"records\":[\"sent\"],\"code\":\"sealer_not_authorized_for_role\"}],\"findings\":[],\"settlements\":[{\"terms\":\"terms\",\"payment_state\":\"payer_stated\",\"delivery_state\":\"stated\",\"delivery_evidence\":[\"buyer_receipt\"]}],\"legs\":[{\"record\":\"terms\",\"capsule_id\":\"cd49cef6c1d1fee3dc1ead26f5092ea913781322b5fdee6484bbff6b0fa3eb16\",\"authenticated_key\":\"af06a3e3291714e4f356c19c9b15cd1951ec6e6662aa77be07547f289383341d\"},{\"record\":\"payer\",\"capsule_id\":\"ef5ab6343aaf749e594f4cdb52614a18e24bc4ee6b42cfad05a3f444cd74edcd\",\"authenticated_key\":\"af06a3e3291714e4f356c19c9b15cd1951ec6e6662aa77be07547f289383341d\"},{\"record\":\"payee\",\"capsule_id\":\"7a88800cf646f58384ad263b5111ac36278c2155b48b8d76c23bb16f174f811b\",\"authenticated_key\":\"2df04125f0015afb47ce853aef8772094ff9498c14cb1b9e12973c2927da0fa6\"},{\"record\":\"sent\",\"capsule_id\":\"31e4bea922ae39a9d1b744278495d733f10c6c8a37860ba6db6b15bde241682a\",\"authenticated_key\":\"2df04125f0015afb47ce853aef8772094ff9498c14cb1b9e12973c2927da0fa6\"},{\"record\":\"received\",\"capsule_id\":\"d612dfd942a5cc6f3b5eb7bbb350df1eff3aa7180b20a08b41aa9ac2ca8f79ba\",\"authenticated_key\":\"af06a3e3291714e4f356c19c9b15cd1951ec6e6662aa77be07547f289383341d\"}],\"key_policy\":\"applied\"}",
	"verify odd":                           "{\"conforming\":false,\"failures\":[{\"records\":[\"sent\"],\"code\":\"sealer_not_authorized_for_role\"},{\"records\":[\"odd\",\"nil\"],\"code\":\"capsule_invalid\"},{\"records\":[\"odd\"],\"code\":\"settlement_malformed\"},{\"records\":[\"bare\"],\"code\":\"capsule_invalid\"},{\"records\":[\"bare\"],\"code\":\"settlement_malformed\"},{\"records\":[\"odd\",\"nil\"],\"code\":\"capsule_invalid\"},{\"records\":[\"types\"],\"code\":\"capsule_invalid\"},{\"records\":[\"types\"],\"code\":\"settlement_malformed\"}],\"findings\":[],\"settlements\":[{\"terms\":\"terms\",\"payment_state\":\"terms_only\",\"delivery_state\":\"none\"}],\"legs\":[{\"record\":\"terms\",\"capsule_id\":\"cd49cef6c1d1fee3dc1ead26f5092ea913781322b5fdee6484bbff6b0fa3eb16\",\"authenticated_key\":\"af06a3e3291714e4f356c19c9b15cd1951ec6e6662aa77be07547f289383341d\"},{\"record\":\"sent\",\"capsule_id\":\"31e4bea922ae39a9d1b744278495d733f10c6c8a37860ba6db6b15bde241682a\",\"authenticated_key\":\"2df04125f0015afb47ce853aef8772094ff9498c14cb1b9e12973c2927da0fa6\"},{\"record\":\"odd\"},{\"record\":\"bare\"},{\"record\":\"nil\"},{\"record\":\"types\"}],\"key_policy\":\"applied\"}",
	"verify none":                          "{\"conforming\":true,\"failures\":[],\"findings\":[],\"settlements\":[],\"legs\":[],\"key_policy\":\"applied\"}",
}
