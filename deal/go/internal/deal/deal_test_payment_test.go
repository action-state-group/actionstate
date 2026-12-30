package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testPaymentOffer is offerTo with the signed condition that says the payment
// is a test.
func testPaymentOffer(value string) func(string) string {
	return func(key string) string {
		return strings.Replace(offerTo(key), `"currency": "USD"`, `"currency": "USD", "conditions": {"test_payment": "`+value+`"}`, 1)
	}
}

// checkedPay is a deal agreed on offer, opened to be paid by a refundable
// card, with its pay check: the check's output and its journal digest.
func checkedPay(t *testing.T, offer func(string) string) (h *handshakeV1, out map[string]any, check string) {
	t.Helper()
	h = agreedBoth(t, offer)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out = dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"T-1001"`)), "--summary")
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		check = checkDigest(t, journal)
	})
	return h, out, check
}

// The card says the shop's word that a payment is a test only where the
// signed offer does, beside the way to pay the rules read (actionstate#4161).
func TestTheCardSaysTheShopCallsItATestPayment(t *testing.T) {
	const line = "the shop says this is a test payment: no real money moves · refundable"
	for value, says := range map[string]bool{"yes": true, "no": false} {
		_, out, _ := checkedPay(t, testPaymentOffer(value))
		assert.Equal(t, says, strings.Contains(fmt.Sprint(out), line), "%v", out)
	}
	// Named in the check's terms too, as the skill says, it is not the agent's pick...
	named := strings.Replace(payInput, `"currency":"USD"`, `"currency":"USD","conditions":{"test_payment":"yes"}`, 1)
	h, _, _ := checkedPay(t, testPaymentOffer("yes"))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(named, `,"payment_ref":"T-1002"`)))
	assert.Contains(t, fmt.Sprint(out), line)
	assert.NotContains(t, out["card"], "I picked", "%v", out["card"])
	// ...and where the signed offer does not say it, it is, and the shop is not quoted.
	h, _, _ = checkedPay(t, offerTo)
	out = dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(named, `,"payment_ref":"T-1002"`)))
	assert.Contains(t, fmt.Sprint(out), "test payment")
	assert.NotContains(t, fmt.Sprint(out), "the shop says")
	_, out, _ = checkedPay(t, offerTo)
	assert.NotContains(t, fmt.Sprint(out), "test payment")
}

// A deal agreed as a test payment records a simulated payment on both sides
// and refuses every other kind, so its receipt can say no real money moved.
func TestADealAgreedAsATestPaymentRecordsNoOther(t *testing.T) {
	h, _, check := checkedPay(t, testPaymentOffer("yes"))
	send := []string{"settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type"}
	assert.Contains(t, v1Err(t, append(send, "x402.transaction", "--payment-ref-network", "base")...), "referenced only by the shop's order number")
	assert.Nil(t, sendRow(t, h.dealID, check))
	sent := dealRun(t, append(send, "ucp.order_id")...)
	assert.Contains(t, sent["next"], "call no payment tool")

	leg := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")}
	assert.Contains(t, v1Err(t, append(leg, "--rail", "card")...), "on the simulated rail only, not on card")
	dealRun(t, leg...)
	assert.Equal(t, "simulated", sealedRail(t, leg))

	h.seller.act(t)
	dealRun(t, "receive", leg[len(leg)-1])
	got := []string{"settle", "--deal", h.dealID, "--received", "4500", "--receive-fee", "0", "--payment-ref-type", "ucp.order_id", "--payment-ref", "T-1001", "--status", "settled", "--out", filepath.Join(t.TempDir(), "got.json")}
	assert.Contains(t, v1Err(t, append(got, "--rail", "card")...), "on the simulated rail only, not on card")
	dealRun(t, got...)
	assert.Equal(t, "simulated", sealedRail(t, got))
}

// A test payment uses up no limit of the person's and is no earlier payment to
// the shop: a real one after it is judged as if it were the first.
func TestATestPaymentUsesUpNoLimit(t *testing.T) {
	h := agreedBoth(t, func(key string) string {
		return strings.Replace(everydayOffer(key), `"currency": "USD"`, `"currency": "USD", "conditions": {"test_payment": "yes"}`, 1)
	})
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, everydayIntent), "--opening", writeJSON(t, v1Opening))
	pinEverydayLimits(t, 7000, 10000)
	check := everydayPayCheck(t, h.dealID, 6000, "ord_1")
	require.Equal(t, "pause", check["verdict"])
	_, err := answer(t, h.dealID, check["check_id"].(string), "Buy anyway", shownCard(t, check["card"].(string)))
	require.NoError(t, err)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ucp.order_id")

	real := againWith(t, h)
	out := everydayPayCheck(t, real.dealID, 6000, strings.Repeat("cd", 32))
	assertCaps(t, out, "7d", "pass", 10000, 6000)
	assert.Contains(t, differenceTexts(out), "r06-new-merchant")
	assert.EqualValues(t, 0, out["rules"].(map[string]any)["history"].(map[string]any)["acts"])
}

// An offer only the buyer signed is not quoted as the shop's word, and is held
// to a test all the same.
func TestATestMarkTheShopNeverSignedIsNotTheShopsWord(t *testing.T) {
	offer := &xdealv1.ProposeBody{Terms: dealprofile.Terms{Conditions: map[string]string{"test_payment": "yes"}}}
	for name, c := range map[string]struct {
		deal *dealapi.Deal
		says bool
	}{
		"the buyer offered, no answer":       {&dealapi.Deal{Role: "buyer", Side: "offerer", OwnAgreementID: "a"}, false},
		"the buyer offered, the shop agreed": {&dealapi.Deal{Role: "buyer", Side: "offerer", CounterpartyAgreement: "b"}, true},
		"the shop offered":                   {&dealapi.Deal{Role: "buyer", Side: "acceptor"}, true},
		"the shop, before it agreed":         {&dealapi.Deal{Role: "seller", Side: "acceptor"}, false},
		"the shop, agreed":                   {&dealapi.Deal{Role: "seller", Side: "acceptor", OwnAgreementID: "a"}, true},
	} {
		assert.Equal(t, c.says, dealapi.ShopSaysTest(c.deal, offer), name)
		assert.False(t, dealapi.ShopSaysTest(c.deal, &xdealv1.ProposeBody{}), name)
	}
}

// Any other deal records the rail its agent names, or none.
func TestARealPaymentIsRecordedAsBefore(t *testing.T) {
	h, _, check := checkedPay(t, offerTo)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ucp.order_id")
	leg := []string{"settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json")}
	dealRun(t, leg...)
	assert.Empty(t, sealedRail(t, leg))
}

// sealedRail is the rail of the leg in the file a settle command wrote last.
func sealedRail(t *testing.T, settle []string) string {
	t.Helper()
	rail := ""
	var find func(v any)
	find = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if r, ok := v["rail"].(string); ok {
				rail = r
			}
			for _, m := range v {
				find(m)
			}
		case []any:
			for _, m := range v {
				find(m)
			}
		}
	}
	raw, err := os.ReadFile(settle[slices.Index(settle, "--out")+1])
	require.NoError(t, err)
	var file any
	require.NoError(t, json.Unmarshal(raw, &file))
	find(file)
	return rail
}
