package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Inputs a run was refused for, though the program had all it needed
// (actionstate#4515).
func TestInputsNoLongerRefused(t *testing.T) {
	amount := int64(6000)
	pay := func(rail string) error {
		return checkAuthorizedMax(dealSnapshot{Action: "pay", AmountMinor: &amount, Recourse: &dealRecourse{Rail: rail}}, "")
	}
	for _, rail := range []string{"invoice", "bank_transfer"} {
		assert.NoError(t, pay(rail), rail)
	}
	for _, rail := range []string{"card", "wallet", ""} {
		assert.ErrorContains(t, pay(rail), "authorized_max_minor", rail)
	}
}

// A shop that does not say whether it refunds is recorded as not saying.
func TestARailWithoutRefundableOpensADeal(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	note := func(opening string) []string {
		return []string{"note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, opening)}
	}
	assert.Contains(t, v1Err(t, note(`{"type":"purchase","who":{"name":"Kettle Shop"},"recourse":{"refundable":true}}`)...), "goes with the payment rail")
	dealRun(t, note(`{"type":"purchase","who":{"name":"Kettle Shop"},"recourse":{"rail":"card"}}`)...)
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"terms":{"item":"kettle","price_minor":500,"currency":"USD"},"payment_ref_after_payment":true}`))
	assert.NotContains(t, out["card"], "not refundable", "%v", out)
}

// Several pieces at a price each that is the order's total: the total typed as
// the price of one.
func TestAnOfferWithTheTotalAsThePriceOfOneIsRefused(t *testing.T) {
	newV1Side(t)
	offer := func(price string) []string {
		body := strings.Replace(v1OfferInput, `"currency": "USD"}`, `"currency": "USD", "quantity": 3, "price_minor": `+price+`}`, 1)
		return []string{"offer", "--input", writeJSON(t, body), "--out", filepath.Join(t.TempDir(), "offer.json")}
	}
	err := v1Err(t, offer("6000")...)
	for _, part := range []string{"quantity is 3", "$180.00", "$60.00"} {
		assert.Contains(t, err, part)
	}
	dealRun(t, offer("2000")...)
}

// The yes comes with the send, or with the check that follows: recorded first,
// under the note's rules, and a yes that does not fit sends nothing.
func TestTheYesComesWithTheNextCall(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"terms":{"item":"kettle","price_minor":500,"currency":"USD"},"payment_ref":"hash-1"}`))
	require.NotEqual(t, true, out["proceed"], "%v", out)
	check := out["check_id"].(string)
	card := writeJSON(t, out["card"].(string))
	send := []string{"settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"}
	assert.Contains(t, v1Err(t, append(send, "--said", "yes")...), "--shown-card")
	assert.Contains(t, v1Err(t, append(send, "--said", "yes", "--shown-card", writeJSON(t, "another card"))...), "card")
	sent := dealRun(t, append(send, "--said", "yes", "--shown-card", card)...)
	assert.NotNil(t, sent["sent"], "%v", sent)
}
