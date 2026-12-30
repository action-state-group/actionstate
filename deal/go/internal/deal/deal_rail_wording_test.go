package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// The payment line says how it was paid, "by <rail>" (actionstate#4324), and a
// simulated payment never reads "by simulated" (evidencebook-skills#674 item 3).
func TestThePaymentLineSaysHowItWasPaid(t *testing.T) {
	w := cli.BuiltinWording()
	amount := int64(500)
	paid := func(rail string) string {
		return actText(dealAct{Action: "pay", AmountMinor: &amount, Currency: "USD", Rail: rail}, "USD")
	}
	for rail, want := range map[string]string{"bank_transfer": "by bank transfer", "card": "by card", "zelle": "by Zelle"} {
		assert.Equal(t, want, w.Line("card.facts.by", cli.V{"rail": railName(rail)}), rail)
		assert.Equal(t, "pay $5.00 "+want, paid(rail), rail)
	}
	assert.Equal(t, "pay $5.00 by simulated payment", paid("simulated"))
	assert.Equal(t, "pay $5.00 online with x402 (an online payment standard)", paid("x402"))
}

// The card's payment line for a simulated payment says no money moves, keeps
// "not refundable" (the sealed card carries it), names x402 with what it is,
// and says nothing about a missing rail, so it never reads as a real one
// (evidencebook#1686).
func TestTheCardFactsLineSaysASimulatedPaymentMovesNoMoney(t *testing.T) {
	w := cli.BuiltinWording()
	money := func(v int64) string { return spokenMoney(v, "USD") }
	no := false
	line := func(rail string) string {
		amount := int64(50)
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Recourse: &dealRecourse{Rail: rail, Refundable: &no}}
		return cardFactsLine(w, dealState{}, snap, dealCheckResult{}, dealTerms{}, money, money, true, false, nil)
	}
	assert.Equal(t, "$0.50 · a simulated payment: no money moves · not refundable", line("simulated"))
	assert.Equal(t, "$0.50 · online with x402 (an online payment standard) · not refundable", line("x402"))
	assert.Equal(t, "$0.50 · by Zelle · not refundable", line("zelle"), "another rail is said as before")
	assert.Equal(t, "$0.50 · not refundable", line(""), "a missing rail draws no rail words, never a real one")
}
