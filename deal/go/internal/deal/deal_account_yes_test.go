package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

	// Nor on a later payment, whose own question was another.
	dealID = invoiceOrder(t, ending, ending)
	approved(t, dealID, dealCheckOf(t, dealID, invoicePay(ending)))
	second := dealCheckOf(t, dealID, invoicePay(termOnly+`,"bank_account":""`))
	require.NotContains(t, pausedOn(second), agreedAccountField)
	id = approved(t, dealID, second)
	_, err = invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", dealID, "--sent", "--check", id, "--payment-ref-type", merchantOrderType,
		"--payment-ref-origin", "https://kettle.example", "--paid-account", "DE89370400440532013000")
	assert.ErrorContains(t, err, "covered only the ending")
}

// A payment that went out is recorded even when the pinned setting's file is
// gone by then.
func TestASentPaymentIsRecordedWithoutThePredicateFile(t *testing.T) {
	const account = "GB29NWBK60161331926819"
	dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "ending 6819"}`)).dealID
	body, err := os.ReadFile(neutralMateriality)
	require.NoError(t, err)
	predicate := writePredicate(t, string(body))
	pin(t, predicate)
	in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`)
	id := approved(t, dealID, dealCheckOf(t, dealID, strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":""},`, 1)))
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "iso20022.end_to_end_id", "--payment-ref-debtor-agent", "NWBKGB2L", "--paid-account", account)
	require.NoError(t, os.Remove(predicate))
	out := dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref", "E2E-9", "--paid-account", account, "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.Contains(t, out["say"], "The ending matches the agreed account, 6819.")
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
	state.asChecked(&dealCheckResult{Verdict: "pass"}, snap)
	assert.False(t, pickPausedOn(evaluateDeal(state, snap), agreedAccountField))
}

// checkEvent is a sealed check of snap, asking about the account or not.
func checkEvent(id string, asks bool) sealedEvent {
	ck := &dealCheckResult{Verdict: "pass"}
	if asks {
		ck.Verdict, ck.Differences = "pause", []dealDifference{{Rule: ruleUnattributedPick, Field: agreedAccountField}}
	}
	return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "check", Check: ck}}
}

func withAccount(account string) dealTerms {
	return dealTerms{Conditions: map[string]string{bankAccountCondition: account}}
}

// An old payment check compared with no account keeps that, though the order
// named one.
func TestAnOldCheckIsNotHeldToTheOrdersAccount(t *testing.T) {
	none := withAccount("")
	old := dealSnapshot{Action: "pay", Terms: &none}
	state := dealState{orderAccount: "ending 3000"}
	state.asChecked(&dealCheckResult{Verdict: "pass"}, old)
	assert.Empty(t, state.agreed.Conditions[bankAccountCondition])

	old.ComparedAccounts = &comparedAccounts{Agreed: "ending 3000"}
	state.asChecked(&dealCheckResult{Verdict: "pass"}, old)
	assert.Equal(t, "ending 3000", state.agreed.Conditions[bankAccountCondition], "a check that held it still does")
}

// A yes to a payment that names no account covers the agreed one, not another
// the deal's working terms still hold.
func TestAYesToNoAccountCoversTheAgreedOne(t *testing.T) {
	none := withAccount("")
	state := dealState{agreed: withAccount("ending 3000"), terms: withAccount("ending 2051")}
	state.noteAccount(checkEvent("c1", true), &dealSnapshot{Action: "pay", Terms: &none})
	assert.Equal(t, "ending 3000", state.accountsAsked["c1"])
}

// Another merchant starts with no account of the last one's.
func TestAnotherMerchantTakesNoAccountAlong(t *testing.T) {
	named := withAccount("ending 3000")
	state := dealState{accountYes: "ending 3000"}
	state.noteAccount(checkEvent("c1", false), &dealSnapshot{Action: "commit", Terms: &named})
	state.noteAccount(checkEvent("c2", true), &dealSnapshot{Action: "pay", Terms: &named})
	require.Equal(t, "ending 3000", state.orderAccount)
	state.startLeg(dealWho{Name: "Other"}, "lamp", nil)
	state.holdOrderAccount()
	assert.Empty(t, state.agreed.Conditions[bankAccountCondition])
	assert.Empty(t, state.accountYes)
	assert.Empty(t, state.accountsAsked)
}

// Which payment terms leave the payment for later.
func TestPaidLater(t *testing.T) {
	for term, later := range map[string]bool{
		"30 days from invoice date": true, "net 30": true, "2 weeks after delivery": true, "14 days": true,
		"Net 30 days": true, "due within 10 days of delivery": true, "30 days net": true, "30 days after receipt of invoice": true, "NET-45": true,
		"payment due 100": false, "due 30": false, "net 0": false, "0 days": false, "30": false, "payment due immediately, balance in 30 days": false, "10 days before delivery": false,
		"": false, "prepaid": false, "payment in advance": false, "50% now, 50% in 30 days": false, "30 days before delivery": false,
		"deposit with the order, rest net 30": false, "due on receipt": false,
	} {
		assert.Equal(t, later, paidLater(dealTerms{Conditions: map[string]string{"payment_term": term}}, "invoice"), term)
	}
}
