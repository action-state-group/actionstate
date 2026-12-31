package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const shop = "https://Shop.Example"

// merchantPayCheck runs a pay check with the given extra input members and returns
// its check id.
func merchantPayCheck(t *testing.T, dealID, extra string) string {
	t.Helper()
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, extra)))
	require.Equal(t, "pass", out["verdict"], "%v", out)
	return out["check_id"].(string)
}

// legRef is the payment_ref a pushed leg file's settlement member carries.
func legRef(t *testing.T, file string) map[string]any {
	t.Helper()
	ref, _ := settlementOf(t, file)["payment_ref"].(map[string]any)
	return ref
}

// Condition 1: when the checkout shows the order number before paying, the
// pay check carries it and binds it like a Lightning hash; it is trimmed, and
// a different --payment-ref is refused (evidencebook#771).
func TestAMerchantOrderKnownBeforePayingBindsThePayment(t *testing.T) {
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref":"  A-1234  "`)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop, "--payment-ref", "B-9"), "--payment-ref differs")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "B-9", "--out", filepath.Join(t.TempDir(), "x.json")), "--payment-ref differs")
	file := filepath.Join(t.TempDir(), "paid.json")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", " A-1234 ", "--out", file)
	assert.Equal(t, map[string]any{"type": merchantOrderType, "value": "A-1234", "origin": "https://shop.example"}, legRef(t, file))
	// Bound before paying: no "recorded after payment" note.
	notes := rowNotes(t, dealID)
	assert.NotContains(t, notes, noteRefAfterPayment)
	assert.Contains(t, notes, noteOneSided, "condition 6: the no-layer row says it is one-sided")
}

// Condition 2: with no reference before paying, the order number comes
// with --status; the note shows only on a settled leg with an order number.
func TestAMerchantOrderRecordedAfterPayment(t *testing.T) {
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"), "is sent as "+merchantOrderType)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop, "--payment-ref", "A-1"), "leave out --payment-ref here")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "x.json")), "the merchant's order number")
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "A-1", "--payment-ref-origin", "https://other.example", "--out", filepath.Join(t.TempDir(), "x.json")), "origin")
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "4111-1111-1111-1111", "--out", filepath.Join(t.TempDir(), "x.json")), "looks like a card number", "condition 4 on the order id given after paying")
	file := filepath.Join(t.TempDir(), "paid.json")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "A-1", "--out", file)
	assert.Equal(t, "A-1", legRef(t, file)["value"])
	assert.Contains(t, rowNotes(t, dealID), noteRefAfterPayment)
}

// A failed checkout that left no order number seals a leg whose value is ""
// and shows no "recorded after payment" note.
func TestAFailedCheckoutLeavesNoOrderNumber(t *testing.T) {
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	file := filepath.Join(t.TempDir(), "failed.json")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "failed", "--out", file)
	assert.Equal(t, "", legRef(t, file)["value"])
	assert.Equal(t, "failed", settlementOf(t, file)["status"])
	assert.NotContains(t, rowNotes(t, dealID), noteRefAfterPayment)
	acts := v1ActEvents(t, dealID)
	require.Len(t, acts, 1)
	assert.Nil(t, acts[0].Event.Act.AmountMinor, "the spend is released")
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop), "is used", "the failed checkout used up its check")
}

// Condition 3: the origin's normal form.
func TestTheCheckoutOriginsNormalForm(t *testing.T) {
	for in, want := range map[string]string{
		"https://Shop.Example":          "https://shop.example",
		"https://shop.example/":         "https://shop.example",
		"HTTPS://SHOP.EXAMPLE:443":      "https://shop.example",
		"http://shop.example:80":        "http://shop.example",
		"https://Bücher.example":        "https://xn--bcher-kva.example",
		" https://bücher.example ":      "https://xn--bcher-kva.example",
		"https://www.Shop.Example/":     "https://www.shop.example",
		"https://shop.example:443/":     "https://shop.example",
		"https://SHOP.example":          "https://shop.example",
		"https://xn--bcher-kva.EXAMPLE": "https://xn--bcher-kva.example",
	} {
		got, err := normalOrigin(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for in, why := range map[string]string{
		"https://shop.example/checkout": "path",
		"https://shop.example/?order=1": "query",
		"https://user@shop.example":     "user info",
		"https://shop.example:8443":     "port",
		"https://shop.example/#done":    "fragment",
		"ftp://shop.example":            "scheme",
		"shop.example":                  "scheme",
		"https://":                      "host",
	} {
		_, err := normalOrigin(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), why, in)
	}
}

// Condition 4: no card data; separators are set aside, and a hex reference
// or an ordinary order number passes.
func TestNoCardDataInAReference(t *testing.T) {
	for _, card := range []string{"4111111111111111", "4111 1111 1111 1111", "4111-1111-1111-1111", "5555555555554444", "378282246310005"} {
		assert.True(t, cardLike(card), card)
	}
	// A checksum-valid number with no card network's prefix is an order
	// number, not a card (Sherlock2's text review).
	for _, ok := range []string{v1LnHash, "A-1234", "4111111111111112", "123456", "ORDER 4111", "1002003004005005", "70001234567892"} {
		assert.False(t, cardLike(ok), ok)
	}
	for _, card := range []string{"2223003122003222", "6011111111111117", "3530111333300000", "30569309025904", "6445644564456445",
		"6212345678901232", "2200123456789019", "5018123456789014", "8112345678901239", "3912345678901232"} {
		assert.True(t, cardLike(card), "a network's prefix and the checksum: %s", card)
	}
	dealID := noLayerAgreed(t)
	out := v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"4111 1111 1111 1111"`)))
	assert.Contains(t, out, "looks like a card number", "refused at deal check, before anything is sealed")
	assert.Contains(t, out, "--no-payment-ref", "the refusal names the way through")
}

// The way through for an order number that looks like a card: the pay check
// says payment_ref_after_payment, and --status settled takes --no-payment-ref.
// The leg carries no reference, the row says so, and the book verifies. The
// flag goes nowhere else (Sherlock2's text review).
func TestAPaymentWithNoReferenceIsRecordedHonestly(t *testing.T) {
	out := filepath.Join(t.TempDir(), "x.json")
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--sent", "--no-payment-ref", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop), "--no-payment-ref goes only with --status settled")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--no-payment-ref", "--payment-ref", "A-1", "--out", out), "without --payment-ref")
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--status", "failed", "--no-payment-ref", "--out", out), "--no-payment-ref goes only with --status settled")
	file := filepath.Join(t.TempDir(), "paid.json")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--no-payment-ref", "--out", file)
	assert.Equal(t, "", legRef(t, file)["value"])
	assert.Equal(t, "settled", settlementOf(t, file)["status"])
	notes := rowNotes(t, dealID)
	assert.Contains(t, notes, noteNoRef)
	assert.NotContains(t, notes, noteRefAfterPayment, "no order number was recorded after paying either")
	tickCovering(t)
	bundle := filepath.Join(t.TempDir(), "b.json")
	dealRun(t, "report", "--deal", dealID, "--bundle", bundle)
	verified, err := verifyBundleOutput(t, bundle)
	require.NoError(t, err)
	assert.Equal(t, "VALID", verified["verdict"], "%v", verified)

	// Bound before paying: the flag is refused.
	other := noLayerAgreed(t)
	bound := merchantPayCheck(t, other, `,"payment_ref":"A-7"`)
	dealRun(t, "settle", "--deal", other, "--check", bound, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	assert.Contains(t, v1Err(t, "settle", "--deal", other, "--check", bound, "--status", "settled", "--no-payment-ref", "--out", out), "--no-payment-ref goes only with --status settled")
	// A Lightning payment: refused.
	ln := noLayerAgreed(t)
	lnCheck := merchantPayCheck(t, ln, `,"payment_ref":"`+v1LnHash+`"`)
	dealRun(t, "settle", "--deal", ln, "--check", lnCheck, "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, v1Err(t, "settle", "--deal", ln, "--check", lnCheck, "--status", "settled", "--no-payment-ref", "--out", out), "--no-payment-ref goes only with --status settled")
	// A payee leg: refused.
	assert.Contains(t, v1Err(t, "settle", "--deal", other, "--row", "paid_as_agreed", "--status", "settled", "--received", "100", "--receive-fee", "0", "--no-payment-ref", "--out", out), "--no-payment-ref goes only")
}

// Condition 5: exactly one x- type is accepted; a payee leg never takes an
// empty value; the after-paying flag is a pay check's only.
func TestOnlyTheMerchantOrderTypeIsAccepted(t *testing.T) {
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref":"A-1"`)
	for _, typo := range []string{"x-deal-v1.merchant_orders", "x-deal-v1.other", "x-merchant_order"} {
		assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", typo, "--payment-ref-origin", shop), "--payment-ref-type must be one of", typo)
	}
	assert.Contains(t, v1Err(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash", "--payment-ref-origin", shop), "goes with "+merchantOrderType+" only")
	assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"A-2","payment_ref_after_payment":true`))), "leave out one of them")
	assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"item":"lamp","price_minor":4500,"currency":"USD"},"payment_ref_after_payment":true}`)), "pay check only")
	p := paymentRefFlags{Type: merchantOrderType, Origin: shop}
	_, err := p.member()
	assert.ErrorContains(t, err, "the merchant's order number", "an empty value outside a pay check's send is refused")
}

// Conditions 2 and 6 in deal report: the notes sit beside the report, keyed
// by row id, and the printed report is the payload, with no note in it. The
// private-type note shows when the check read the legs unjoined.
func TestTheRowNotesSitBesideTheReport(t *testing.T) {
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "A-1", "--out", filepath.Join(t.TempDir(), "paid.json"))
	tickCovering(t)
	report := dealRun(t, "report", "--deal", dealID)
	notes, ok := report["row_notes"].(map[string]any)
	require.True(t, ok, "%v", report)
	raw, _ := json.Marshal(notes["paid_as_agreed"])
	assert.Contains(t, string(raw), "recorded after payment")
	payload, _ := json.Marshal(report["report"])
	assert.NotContains(t, string(payload), "recorded after payment", "the report itself is the sealed payload")
	withSession(t, func(s *dealSession) {
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		got, err := s.v1PaymentRowNotes(t.Context(), d, []string{"paid_as_agreed"}, map[string]xdealv1.PaymentResult{"paid_as_agreed": {Reason: xdealv1.ReasonUnjoined}})
		require.NoError(t, err)
		assert.Contains(t, got["paid_as_agreed"], notePrivateType)
	})
}

// rowNotes is the payment row's notes in deal settlement.
func rowNotes(t *testing.T, dealID string) []string {
	t.Helper()
	tickCovering(t)
	out := dealRun(t, "settlement", "--deal", dealID)
	var notes []string
	for _, r := range out["rows"].([]any) {
		for _, n := range r.(map[string]any)["notes"].([]any) {
			notes = append(notes, n.(string))
		}
	}
	return notes
}

// tickCovering moves the clock two days on and ticks, so a checkpoint covers
// the book before it is read.
func tickCovering(t *testing.T) {
	t.Helper()
	clockAt(t, cli.Clock().Add(48*time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
}

// Both sides' legs under the private type, through VerifyBook and
// PaymentCheck: AAC's verifier reads the pair unjoined (Settlement Records
// -01), no leg is excluded, and the payee leg's origin member passes the
// settlement member's checks (evidencebook#771).
func TestBothSidesLegsUnderTheMerchantOrderReadUnjoined(t *testing.T) {
	h, check := buyerCheckedFor(t, paymentOffer, 6000, "A-77")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	payer := filepath.Join(t.TempDir(), "payer.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", payer)
	h.seller.act(t)
	dealRun(t, "receive", payer)
	payee := filepath.Join(t.TempDir(), "payee.json")
	dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", merchantOrderType, "--payment-ref", "A-77", "--payment-ref-origin", "https://SHOP.example/",
		"--received", "6000", "--receive-fee", "0", "--status", "settled", "--out", payee)
	assert.Equal(t, legRef(t, payer), legRef(t, payee), "both sides' references are one normal form")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop,
		"--received", "6000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "p2.json")), "the merchant's order number", "a payee leg takes no empty value")
	offer, err := os.ReadFile(h.offerFile)
	require.NoError(t, err)
	res, err := xdealv1.PaymentCheck(xdealv1.PaymentInput{Offer: offer, OfferDigest: h.offer, AcceptorKey: h.seller.party.signer, Row: "paid_as_agreed",
		Legs: [][]byte{readPush(t, payer).Record, readPush(t, payee).Record}})
	require.NoError(t, err)
	assert.Empty(t, res.Check)
	assert.Equal(t, xdealv1.ReasonUnjoined, res.Reason, "%+v", res)
	assert.Empty(t, res.Excluded, "no leg is excluded")

	// Each side's own settlement and report say why the pair is unjoined:
	// the seller, who wrote no send, from its payee leg (#772 review).
	h.buyer.act(t)
	dealRun(t, "receive", payee)
	for _, side := range []v1Side{h.buyer, h.seller} {
		side.act(t)
		notes := rowNotes(t, h.dealID)
		assert.Contains(t, notes, notePrivateType)
		report := dealRun(t, "report", "--deal", h.dealID)
		raw, _ := json.Marshal(report["row_notes"])
		assert.Contains(t, string(raw), "a generic verifier does not join")
	}
	// Each side's shared copy is written: the order number, known before
	// paying and so in the check's own event, and the origin travel in the
	// legs (the B6 hand run found this copy refused).
	for _, side := range []v1Side{h.buyer, h.seller} {
		side.act(t)
		bundle := filepath.Join(t.TempDir(), "shared.json")
		out := dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the other side", "--bundle", bundle)
		assert.Equal(t, bundle, out["bundle"], "%v", out)
	}
	// An origin on a Lightning payment's --status is refused plainly.
	h2, check2 := buyerCheckedFor(t, paymentOffer, 6000, v1LnHash)
	dealRun(t, "settle", "--deal", h2.dealID, "--check", check2, "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, v1Err(t, "settle", "--deal", h2.dealID, "--check", check2, "--status", "settled", "--payment-ref-origin", shop, "--out", filepath.Join(t.TempDir(), "x.json")), "goes with "+merchantOrderType+" only")
}

// The send-time recheck (#718/#723) holds in the after-paying mode: a
// second card payment that the first puts over the cap is refused at
// --sent (evidencebook#771), and still is once the first is recorded as
// failed, which counts and was not asked about (actionstate#3587).
func TestARecheckHoldsForAPaymentRecordedAfterPaying(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	pinStub(t, "10000", "5000")
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	check := func() string {
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":3000,"authorized_max_minor":3000,"terms":{"item":"lamp","price_minor":3000,"currency":"USD"},"payment_ref_after_payment":true}`))
		require.Equal(t, "pass", out["verdict"], "each fits the cap alone: %v", out)
		return out["check_id"].(string)
	}
	sent := []string{"--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop}
	send := func(id string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--check", id, "--sent"}, sent...)
	}
	a := check()
	pinStub(t, "2000", "2000")
	assert.Contains(t, v1Err(t, send(a)...), "no longer passes")
	pinStub(t, "10000", "5000")
	// Neither names a reference, so the newer check is of the same payment.
	b := check()
	assert.Contains(t, v1Err(t, send(a)...), "a newer check of this payment")
	dealRun(t, send(b)...)
	dealRun(t, "settle", "--deal", h.dealID, "--check", b, "--status", "failed", "--out", filepath.Join(t.TempDir(), "b.json"))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":3000,"authorized_max_minor":3000,"terms":{"item":"lamp","price_minor":3000,"currency":"USD"},"payment_ref_after_payment":true}`))
	assert.NotEqual(t, "pass", out["verdict"], "the failed payment still counts: %v", out)
}

// A card checkout's shared copy is written: the merchant order reference's
// origin is the merchant's own identity, in a leg that travels whole, and
// the share gate allows it even though the opening names the same domain
// (the B6 hand run on #759 found the copy refused).
func TestACardCheckoutsSharedCopyIsWritten(t *testing.T) {
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "K-12", "--out", filepath.Join(t.TempDir(), "paid.json"))
	tickCovering(t)
	bundle := filepath.Join(t.TempDir(), "shared.json")
	out := dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", bundle)
	assert.Equal(t, bundle, out["bundle"], "%v", out)
	raw, err := os.ReadFile(bundle)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "https://kettle.example", "the reference travels whole")
	assert.NotContains(t, string(scrubPaymentRefs(raw)), "https://kettle.example", "the gate scans the copy with the reference blanked")
}

// The gate scans the copy with each payment_ref's value and origin blanked
// by structure: the leg's own reference passes, and nothing else is hidden.
// A short reference does not hide a phone that contains it, any other form
// of the merchant's details still refuses, for either audience, an origin
// outside a payment_ref is not blanked, and a card-number value is left for
// the gate to refuse (#772 review).
func TestTheGateScansTheCopyWithReferencesBlanked(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Kettle Shop", Domain: "kettle.example", Email: "shop@kettle.example", Phone: "512 555 1234"}}}}}
	gate := func(copy, audience string) error {
		return dealShareGate(scrubPaymentRefs([]byte(copy)), events, audience)
	}
	leg := `{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"1234","origin":"https://kettle.example"}}`
	for _, audience := range []string{"counterparty", "adjudicator"} {
		assert.NoError(t, gate(leg, audience), audience)
		for _, more := range []string{`"note":"call 512 555 1234"`, `"note":"see kettle.example"`, `"note":"mail shop@kettle.example"`, `"note":"Kettle Shop"`} {
			assert.ErrorContains(t, gate(`{"leg":`+leg+`,`+more+`}`, audience), "private value", "%s: %s", audience, more)
		}
	}
	assert.ErrorContains(t, gate(`{"note":"https://kettle.example"}`, "counterparty"), "private value", "an origin outside a payment_ref is not blanked")
	assert.ErrorContains(t, gate(`{"payment_ref":{"type":"acp.order_id","value":"4111 1111 1111 1111"}}`, "counterparty"), "card number", "a card-number reference is refused")
	assert.ErrorContains(t, gate(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"visa-4111-1111-1111-1111"}}`, "audit"), "card number", "a labelled card number in a reference is refused, for the audit copy too")
	assert.ErrorContains(t, gate(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"<style>visa-4111-1111-1111-1111</style>"}}`, "audit"), "card number", "markup in a reference hides no card number from the scan")
	unchanged := []byte(`{"amount": 12345678901234567890, "note": "<b>"}`)
	assert.Equal(t, unchanged, scrubPaymentRefs(unchanged), "a copy with no payment_ref is scanned as it is")
	assert.Equal(t, []byte("not json"), scrubPaymentRefs([]byte("not json")))
}

// A held private value typed as the order number is refused in every shared
// copy that carries the leg whole (evidencebook#1123): the gate reads the
// reference's own text against the deal's private values, with the case and
// containment forms its matcher already handles. The audience's copy is
// gated the way its command gates it: the counterparty's and the
// adjudicator's scrubbed, the audit copy's as exact bytes.
func TestAHeldValueTypedAsTheOrderNumberRefusesTheCopy(t *testing.T) {
	raw := "From: orders@kettle.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your order 739142\r\n\r\nThanks. Order 739142 ships soon.\r\n"
	events := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Kettle Shop", Domain: "kettle.example", Email: "alice@example.test", Phone: "512 555 0187"}}}},
		{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(raw), Parsed: merchantEmailParsed{OrderID: "739142", Subject: "Your order 739142"}}}}},
	}
	leg := func(value string) []byte {
		return []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":` + strconv.Quote(value) + `}}`)
	}
	gate := func(copy []byte, audience string) error {
		if audience == dealprofile.AudienceAudit {
			return dealShareGate(copy, events, audience)
		}
		return v1GateScrubbed(copy, events, audience)
	}
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator, dealprofile.AudienceAudit} {
		for _, held := range []string{"alice@example.test", "ALICE@Example.test", "order-alice@example.test", "512 555 0187", "5125550187"} {
			assert.ErrorContains(t, gate(leg(held), audience), "private value", "%s: %q", audience, held)
		}
		for _, fine := range []string{"K-12", "A-77"} {
			assert.NoError(t, gate(leg(fine), audience), "%s: %q", audience, fine)
		}
	}
	// The merchant email's own order number is what a checkout types: it
	// passes in the parties' copies, in its text and in its subject.
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		assert.NoError(t, gate(leg("739142"), audience), audience)
	}
}

// The same refusal end to end: a counterparty copy whose leg carries a held
// value as the order number is not written (evidencebook#1123).
func TestAHeldValueAsTheOrderNumberWritesNoCounterpartyCopy(t *testing.T) {
	dealID := noLayerAgreed(t)
	check := merchantPayCheck(t, dealID, `,"payment_ref_after_payment":true`)
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example")
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--payment-ref", "Kettle Shop", "--out", filepath.Join(t.TempDir(), "paid.json"))
	tickCovering(t)
	bundle := filepath.Join(t.TempDir(), "shared.json")
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", bundle), "private value")
	_, err := os.Stat(bundle)
	assert.True(t, os.IsNotExist(err), "no copy is written")
	// The withheld bundle, the countersigner's copy, is gated the same way.
	withheld := filepath.Join(t.TempDir(), "withheld.json")
	assert.Contains(t, v1Err(t, "report", "--deal", dealID, "--bundle", withheld, "--withheld"), "private value")
	_, err = os.Stat(withheld)
	assert.True(t, os.IsNotExist(err), "no withheld bundle is written")
}

// A held value that only a merchant email's text holds (an address, a phone,
// a code) is still refused as an order number: only the email's own order id
// and tracking number are left out of the read (evidencebook#1123 review).
func TestAValueOnlyAnEmailsTextHoldsIsRefusedAsTheOrderNumber(t *testing.T) {
	raw := "From: orders@kettle.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your order 739142\r\n\r\nOrder 739142. Questions? Write to private-person@example.test or call 512 555 0187. Your code is OTP 481516.\r\n"
	events := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Kettle Shop", Domain: "kettle.example"}}}},
		{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(raw), Parsed: merchantEmailParsed{OrderID: "739142"}}}}},
	}
	leg := func(value string) []byte {
		return []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":` + strconv.Quote(value) + `}}`)
	}
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		for _, held := range []string{"private-person@example.test", "512 555 0187", "481516"} {
			assert.ErrorContains(t, v1GateScrubbed(leg(held), events, audience), "private value", "%s: %s", audience, held)
		}
		assert.NoError(t, v1GateScrubbed(leg("739142"), events, audience), audience)
		assert.NoError(t, v1GateScrubbed(leg("#739142"), events, audience), audience)
	}
}

// The order number is left out only where the merchant email repeats it: the
// same digits held independently (a code a message holds) are still found
// (evidencebook#1123 review).
func TestAnIndependentValueEqualToTheOrderIDIsStillRefused(t *testing.T) {
	raw := "From: orders@kettle.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your order 739142\r\n\r\nOrder 739142.\r\n"
	events := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Kettle Shop", Domain: "kettle.example"}}}},
		{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(raw), Parsed: merchantEmailParsed{OrderID: "739142"}}}}},
	}
	leg := []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"739142"}}`)
	assert.NoError(t, v1GateScrubbed(leg, events, dealprofile.AudienceAdjudicator))
	events = append(events, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{From: "agent", Text: "the bank sent me the code 739142"}}})
	assert.ErrorContains(t, v1GateScrubbed(leg, events, dealprofile.AudienceAdjudicator), "private value")
}

// Each email's order id is left out only of that email's own text: a code in
// a second email that equals the first email's order id is still found
// (evidencebook#1123 review).
func TestAnotherEmailsValueEqualToAnOrderIDIsStillRefused(t *testing.T) {
	first := "From: orders@kettle.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your order 739142\r\n\r\nOrder 739142.\r\n"
	second := "From: bank@bank.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your code\r\n\r\nOTP 739142.\r\n"
	open := sealedEvent{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Kettle Shop", Domain: "kettle.example"}}}}
	mail := func(raw, orderID string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(raw), Parsed: merchantEmailParsed{OrderID: orderID}}}}}
	}
	leg := []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"739142"}}`)
	assert.NoError(t, v1GateScrubbed(leg, []sealedEvent{open, mail(first, "739142")}, dealprofile.AudienceAdjudicator))
	assert.ErrorContains(t, v1GateScrubbed(leg, []sealedEvent{open, mail(first, "739142"), mail(second, "")}, dealprofile.AudienceAdjudicator), "private value")
}

// A payment reference's value and origin are read by the gate although they
// are blanked from the scanned copy: a card number in an origin, and (for an
// audit copy) a held short name as the reference, refuse the copy, while an
// ordinary checkout origin passes (evidencebook#1120 review).
func TestAPaymentRefsOriginAndShortNameAreReadByTheGate(t *testing.T) {
	events := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Amy Quill", Domain: "kettle.example"}}}},
	}
	leg := func(value, origin string) []byte {
		return []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":` + strconv.Quote(value) + `,"origin":` + strconv.Quote(origin) + `}}`)
	}
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator, dealprofile.AudienceAudit} {
		assert.NoError(t, v1GateScrubbed(leg("K-12", "https://shop.example"), events, audience), audience)
		assert.Error(t, v1GateScrubbed(leg("K-12", "https://4111111111111111.example"), events, audience), "%s: card number in origin", audience)
	}
	assert.ErrorContains(t, v1GateScrubbed(leg("Amy", "https://shop.example"), events, dealprofile.AudienceAudit), "private value")
}

// A short order number that is part of a private value leaves that value
// private (actionstate#4483).
func TestAShortOrderNumberDoesNotBreakUpAPrivateValue(t *testing.T) {
	for _, tc := range []struct{ order, held, value string }{
		{"0100", "Phone 555 0100.", "555 0100"},
		{"0100", "Phone 555 0100.", "5550100"},
		{"4471", "Code 829 4471.", "829 4471"},
		{"3456", "Locker code 12 3456.", "12 3456"},
		{"7781", "Write to 7781@home.test today.", "7781@home.test"},
		{"pat1", "Write to pat1@home.test today.", "pat1@home.test"},
	} {
		raw := "From: orders@kettle.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your order " + tc.order + "\r\n\r\nOrder " + tc.order + ". " + tc.held + "\r\n"
		events := []sealedEvent{
			{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Kettle Shop", Domain: "kettle.example"}}}},
			{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(raw), Parsed: merchantEmailParsed{OrderID: tc.order}}}}},
		}
		leg := []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"` + tc.value + `"}}`)
		assert.ErrorContains(t, v1GateScrubbed(leg, events, dealprofile.AudienceAdjudicator), "private value", tc.value)
	}
}

// An order number with a hyphen: pieces of it, read only inside the whole
// number, refuse neither the reference nor the copy; the same characters
// elsewhere in the email still do (actionstate#4483).
func TestPiecesOfTheOrderNumberDoNotRefuseIt(t *testing.T) {
	const order = "10-6580beba"
	leg := []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"` + order + `"}}`)
	events := func(body string) []sealedEvent {
		raw := "From: orders@kettle.example\r\nTo: Pat <pat@home.test>\r\nSubject: Your order " + order + "\r\n\r\n" + body + "\r\n"
		return []sealedEvent{
			{Event: dealEvent{At: "2026-10-03T21:14:05Z", Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Kettle Shop", Domain: "kettle.example"}}}},
			{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Raw: []byte(raw), Parsed: merchantEmailParsed{OrderID: order}}}}},
		}
	}
	for _, body := range []string{"Order " + order + " at Kettle Shop.", "Order " + order + " " + order + ".", "(ORDER " + strings.ToUpper(order) + ")", "Ordered 2026 " + order + " today."} {
		assert.NoError(t, v1GateScrubbed(leg, events(body), dealprofile.AudienceAdjudicator), body)
	}
	// A longer code that ends in the order number is not the order number.
	longer := events("Order " + order + " at Kettle Shop. Your locker code is X-" + order + ".")
	assert.ErrorContains(t, v1GateScrubbed(leg, longer, dealprofile.AudienceAdjudicator), "private value")
	for _, code := range []string{"6580beba", "10-6580"} {
		body := "Order " + order + " at Kettle Shop. Your locker code is " + code + "."
		held := []byte(`{"payment_ref":{"type":"x-deal-v1.merchant_order","value":"` + code + `"}}`)
		assert.ErrorContains(t, v1GateScrubbed(held, events(body), dealprofile.AudienceAdjudicator), "private value", code)
		assert.ErrorContains(t, v1GateScrubbed(leg, events(body), dealprofile.AudienceAdjudicator), "private value", code+" elsewhere")
	}
}
