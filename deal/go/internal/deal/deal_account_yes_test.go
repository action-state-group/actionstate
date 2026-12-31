package deal

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	termOnly  = `"payment_term":"30 days from invoice date"`
	withFirst = termOnly + `,"bank_account":"DE89370400440532013000"`
	withOther = termOnly + `,"bank_account":"DE02120300000000202051"`
	unasked   = "You haven't confirmed this order's bank account yet."
)

// invoiceOrder is an order that passed with the seller's terms listed, and was
// agreed. offered are the conditions of the offer, ordered those of the order.
func invoiceOrder(t *testing.T, offered, ordered string) (dealID string) {
	t.Helper()
	dealID = orderOf(t, false, offered, orderIntent, byInvoice)
	out := orderCheck(t, dealID, ordered, 6000)
	require.Equal(t, "pass", out["verdict"], "%v", out["card"])
	dealRun(t, "agree", offerOf(t, dealID), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	return dealID
}

func invoicePay(conditions string) string {
	return fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD","conditions":{%s}},"recourse":%s,"payment_ref_after_payment":true,"who":%s}`, conditions, byInvoice, kettleWho)
}

// An account no yes has covered is asked about once, at its first payment, on
// the one card, and never again after the yes (actionstate#4532).
func TestTheFirstPaymentToAnUnconfirmedAccountAsksOnce(t *testing.T) {
	for name, offered := range map[string]string{"in the offer": withFirst, "first on the order": termOnly} {
		t.Run(name, func(t *testing.T) {
			dealID := invoiceOrder(t, offered, withFirst)
			first := dealCheckOf(t, dealID, invoicePay(withFirst))
			card := first["card"].(string)
			require.Equal(t, "pause", first["verdict"])
			assert.Contains(t, card, unasked)
			assert.Contains(t, card, "Pay $60 to the account ending 3000?")
			assert.Contains(t, card, "payment term")
			assert.Contains(t, card, "not refundable")
			assert.NotContains(t, card, "named bank account")
			assert.NotContains(t, card, "DE89")
			approved(t, dealID, first)
			assert.NotContains(t, pausedOn(dealCheckOf(t, dealID, invoicePay(withFirst))), agreedAccountField)
		})
	}
}

// The order's account is what the payment is compared with, also where only
// the order named it.
func TestThePaymentIsComparedWithTheOrdersAccount(t *testing.T) {
	for name, offered := range map[string]string{"in the offer": withFirst, "first on the order": termOnly} {
		t.Run(name, func(t *testing.T) {
			dealID := invoiceOrder(t, offered, withFirst)
			moved := dealCheckOf(t, dealID, invoicePay(withOther))
			assert.Equal(t, "pause", moved["verdict"])
			assert.Contains(t, moved["card"], "Agreed: ending 3000. Now: ending 2051.")
			assert.NotContains(t, moved["card"], unasked)

			_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, invoicePay(termOnly)))
			require.ErrorIs(t, err, cli.ErrInput)
			assert.ErrorContains(t, err, "bank_account")

			none := dealCheckOf(t, dealID, invoicePay(termOnly+`,"bank_account":""`))
			assert.Equal(t, "pause", none["verdict"])
			assert.Contains(t, none["card"], "this payment names none")
		})
	}
}

// A yes to an ending alone does not cover a full number: not on a later check,
// and not when the payment is sent.
func TestAYesToAnEndingDoesNotCoverAFullNumber(t *testing.T) {
	const ending = termOnly + `,"bank_account":"ending 3000"`
	dealID := invoiceOrder(t, ending, ending)
	approved(t, dealID, dealCheckOf(t, dealID, invoicePay(ending)))
	full := dealCheckOf(t, dealID, invoicePay(withFirst))
	assert.Equal(t, "pause", full["verdict"])
	assert.Contains(t, full["card"], "This invoice gives a full number with the same ending.")

	dealID = invoiceOrder(t, ending, ending)
	id := approved(t, dealID, dealCheckOf(t, dealID, invoicePay(termOnly+`,"bank_account":""`)))
	_, err := invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", dealID, "--sent", "--check", id, "--payment-ref-type", merchantOrderType,
		"--payment-ref-origin", "https://kettle.example", "--paid-account", "DE89370400440532013000")
	assert.ErrorContains(t, err, "covered only the ending")
}

// A payment check that passed before an unconfirmed account was asked about is
// still sent: it is judged again as it was.
func TestAPassingCheckSealedBeforeTheAccountRuleStillHolds(t *testing.T) {
	price := int64(6000)
	limit := int64(7000)
	terms := dealTerms{Item: "lamp", PriceMinor: &price, Currency: "USD", Conditions: map[string]string{bankAccountCondition: "ending 3000"}}
	state := dealState{open: dealOpen{Type: "purchase"}, intent: dealIntent{MaxTotalMinor: &limit, Asked: dealTerms{Item: "lamp"}}, agreed: terms, terms: terms}
	snap := dealSnapshot{Action: "pay", Terms: &terms}
	require.True(t, pickPausedOn(evaluateDeal(state, snap), agreedAccountField), "a new check asks")
	state.asChecked(&dealCheckResult{Verdict: "pass"})
	assert.False(t, pickPausedOn(evaluateDeal(state, snap), agreedAccountField))
}

// Which payment terms leave the payment for later.
func TestPaidLater(t *testing.T) {
	for term, later := range map[string]bool{
		"30 days from invoice date": true, "net 30": true, "2 weeks after delivery": true, "14 days": true,
		"": false, "prepaid": false, "payment in advance": false, "50% now, 50% in 30 days": false, "30 days before delivery": false,
		"deposit with the order, rest net 30": false, "due on receipt": false,
	} {
		assert.Equal(t, later, paidLater(dealTerms{Conditions: map[string]string{"payment_term": term}}, "invoice"), term)
	}
}
