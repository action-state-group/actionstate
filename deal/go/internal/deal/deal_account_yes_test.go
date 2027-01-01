package deal

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	termOnly  = `"payment_term":"30 days from invoice date"`
	withFirst = termOnly + `,"bank_account":"DE89370400440532013000"`
	withOther = termOnly + `,"bank_account":"DE02120300000000202051"`
	stillOpen = "Account ending 3000 is still open: it is from this order, and you haven't confirmed it."
	unasked   = "Account ending 3000 is from this order. You haven't confirmed it."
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

// pausedOrder is an order that asked for a reason of its own, its card naming
// the account, and was agreed after the yes; open leaves the account undecided.
func pausedOrder(t *testing.T, signed, open bool) (dealID string) {
	t.Helper()
	return pausedOrderTo(t, withFirst, signed, open)
}

func pausedOrderTo(t *testing.T, conditions string, signed, open bool) (dealID string) {
	t.Helper()
	const express = `,"delivery":"express"`
	dealID = orderOf(t, signed, conditions, orderIntent, byInvoice)
	check := orderCheck(t, dealID, conditions+express, 6000)
	require.Equal(t, "pause", check["verdict"])
	require.Contains(t, check["card"], "bank account ending 3000")
	require.Contains(t, check["card"], "You can say yes to the order and leave the bank account open. It then stays in this order, marked open.")
	require.Contains(t, check["account_left_open"], "--left-open bank_account")
	require.Contains(t, check["account_left_open"], "Do not make a new order")
	args := []string{"note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed",
		"--said", "yes to the order", "--shown-card", shownCardFile(t, check["card"].(string))}
	if open {
		args = append(args, "--left-open", "bank_account")
	}
	yes := dealRun(t, args...)
	require.Equal(t, true, yes["proceed"], "%v", yes)
	if open {
		require.Equal(t, []any{"bank_account"}, yes["left_open"])
		require.Contains(t, yes["next"], "go on with this order, not a new one")
	} else {
		require.NotContains(t, yes, "left_open")
	}
	return dealID
}

// A yes to the order is no yes to an account the person left open: the first
// payment asks about it, once, whatever setting is pinned (actionstate#4532).
func TestAnAccountLeftOpenIsAskedAtTheFirstPayment(t *testing.T) {
	const paid = withFirst + `,"delivery":"express"`
	for name, c := range map[string]struct {
		signed, neutral bool
		says            string
	}{
		"unsigned": {false, false, stillOpen},
		"signed":   {true, false, "Account ending 3000 is still open: it is from the seller's confirmation, and you haven't confirmed it."},
		"neutral":  {false, true, stillOpen},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := pausedOrder(t, c.signed, true)
			if c.neutral {
				pin(t, neutralMateriality)
			}
			first := dealCheckOf(t, dealID, invoicePay(paid))
			require.Equal(t, "pause", first["verdict"])
			assert.Equal(t, 1, strings.Count(first["card"].(string), "haven't confirmed"), "%v", first["card"])
			assert.Contains(t, first["card"], c.says)
			assert.Contains(t, first["card"], "Pay $60 to the account ending 3000?")
			assert.Contains(t, first["account_still_open"], "deal note --deal "+dealID+" --kind approval --check "+first["check_id"].(string)+" --choice proceed")
			assert.Contains(t, first["account_still_open"], "--confirms bank_account")
			// A general go-ahead releases nothing, however it is worded, and no
			// wording is told from another: only the flag says what it covers.
			answerOf := func(said string) []string {
				return []string{"note", "--deal", dealID, "--kind", "approval", "--check", first["check_id"].(string), "--choice", "proceed",
					"--said", said, "--shown-card", shownCardFile(t, first["card"].(string))}
			}
			for _, said := range []string{"go ahead", "please settle this bill today", "fine by me, send the money", "that account is right"} {
				_, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, answerOf(said)...)...)
				require.ErrorIs(t, err, cli.ErrInput, said)
				assert.ErrorContains(t, err, "The person left the order's bank account (", said)
			}
			answer := answerOf("yes, the account ending 3000 is theirs")
			yesTaken(t, dealRun(t, append(answer, "--confirms", "bank_account")...), false)
			again := dealCheckOf(t, dealID, invoicePay(paid))
			assert.NotContains(t, pausedOn(again), agreedAccountField)
			assert.NotContains(t, fmt.Sprint(again["card"]), "haven't confirmed")
			assert.NotContains(t, again, "account_still_open")
		})
	}
}

// yesNeedsConfirming records a yes to a payment check: refused without
// --confirms bank_account, taken with it.
func yesNeedsConfirming(t *testing.T, dealID string, check map[string]any, agreed bool) {
	t.Helper()
	answer := []string{"note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed",
		"--said", "yes", "--shown-card", shownCardFile(t, check["card"].(string))}
	assert.Contains(t, v1Err(t, answer...), "The person left the order's bank account")
	yesTaken(t, dealRun(t, append(answer, "--confirms", "bank_account")...), agreed)
}

// yesTaken is a yes to a payment that counts. It is paid once the deal is
// agreed, and until then the agent is told to agree first.
func yesTaken(t *testing.T, answered map[string]any, agreed bool) {
	t.Helper()
	require.Empty(t, answered["reason"], "%v", answered)
	assert.Equal(t, agreed, answered["proceed"])
	if !agreed {
		assert.Contains(t, answered["next"], "Agree first")
	}
}

// A card that takes no yes gives no command for one.
func TestARefusedPaymentGivesNoCommandForAYes(t *testing.T) {
	price, limit := int64(6000), int64(7000)
	terms := dealTerms{Item: "lamp", PriceMinor: &price, Currency: "USD", Conditions: map[string]string{bankAccountCondition: "ending 3000"}}
	state := dealState{open: dealOpen{Type: "purchase"}, intent: dealIntent{MaxTotalMinor: &limit, Asked: dealTerms{Item: "lamp"}}, agreed: terms, terms: terms, accountOpen: true}
	snap := dealSnapshot{Action: "pay", Terms: &terms}
	result := evaluateDeal(state, snap)
	result.Card = "Account ending 3000 is still open: it is from this order, and you haven't confirmed it."
	result.Options = []dealOption{{ID: "hold"}, {ID: "proceed"}}
	assert.NotEmpty(t, state.openAccountAsked(snap, result))

	// Without a yes to give, the card still says which account was left open.
	none := terms
	none.Conditions = map[string]string{bankAccountCondition: ""}
	noneSnap := dealSnapshot{Action: "pay", Terms: &none, Recourse: &dealRecourse{Rail: "invoice"}}
	ask := cli.Ask{Question: "Not allowed."}
	sayAccount(cli.BuiltinWording(), state, noneSnap, dealCheckResult{Options: []dealOption{{ID: "hold"}}}, "Kettle Shop", "lamp", "$60", &ask)
	assert.Contains(t, ask.Question, "You left the account on this order (ending 3000) open.")
	result.Options = []dealOption{{ID: "hold"}}
	assert.Empty(t, state.openAccountAsked(snap, result))
}

// An ending and a full number with that ending may be one account: neither the
// card nor the agent's instruction calls them different.
func TestAnEndingAndANumberAreNotCalledDifferent(t *testing.T) {
	number := "ending 6819 sha256-" + strings.Repeat("a", 64)
	for _, c := range [][2]string{{"ending 6819", number}, {number, "ending 6819"}} {
		price := int64(6000)
		terms := dealTerms{Item: "lamp", PriceMinor: &price, Currency: "USD", Conditions: map[string]string{bankAccountCondition: c[0]}}
		paid := terms
		paid.Conditions = map[string]string{bankAccountCondition: c[1]}
		state := dealState{open: dealOpen{Type: "purchase"}, agreed: terms, terms: terms, accountOpen: true}
		asks := state.openAccountAsked(dealSnapshot{Action: "pay", Terms: &paid}, dealCheckResult{
			Card: "the bank account ending 6819", Options: []dealOption{{ID: "proceed"}}, Differences: []dealDifference{{Rule: "terms_changed", Field: agreedAccountField}},
		})
		assert.Contains(t, asks, "it can't be told whether this payment goes to the same one")
		assert.NotContains(t, asks, "a different one")
	}
}

// The payment's card asks about the account left open in both directions.
func TestTheCardAsksWhereOnlyTheEndingsCompare(t *testing.T) {
	const ending = termOnly + `,"bank_account":"ending 3000"`
	for _, c := range []struct{ order, invoice, says, asks string }{
		{withFirst, ending, "This order has a full number ending 3000. This invoice gives only the same ending.", "Pay $60 to the account ending 3000?"},
		{ending, withFirst, "This order said only \"ending 3000\". This invoice gives a full number with the same ending.", "Pay $60 to this account?"},
	} {
		dealID := pausedOrderTo(t, c.order, false, true)
		check := dealCheckOf(t, dealID, invoicePay(c.invoice+`,"delivery":"express"`))
		assert.Contains(t, check["card"], "I cannot tell whether this is the bank account on this order.\n"+c.says+
			"\nYou left the account on this order (ending 3000) open.\n")
		assert.Contains(t, check["card"], c.asks)
		assert.Contains(t, check["account_still_open"], "it can't be told")
		yesNeedsConfirming(t, dealID, check, false)
	}

	// The same ending in other words claims no full number.
	other := pausedOrderTo(t, termOnly+`,"bank_account":"NatWest bank account ending 3000"`, false, true)
	same := dealCheckOf(t, other, invoicePay(ending+`,"delivery":"express"`))
	assert.Contains(t, same["card"], stillOpen)
	assert.Contains(t, same["card"], "Pay $60 to the account ending 3000?")
	assert.NotContains(t, same["card"], "full number")
	yesNeedsConfirming(t, other, same, false)

	// An account confirmed on the order is asked about as before.
	dealID := pausedOrderTo(t, withFirst, false, false)
	check := dealCheckOf(t, dealID, invoicePay(ending+`,"delivery":"express"`))
	assert.NotContains(t, check["card"], "I cannot tell")
	assert.NotContains(t, check, "account_still_open")
}

// Spaces around an account, or between its words, change nothing: it is asked
// about while open, and is neither a change nor a full number.
func TestSpacesDoNotMakeAnotherAccount(t *testing.T) {
	const express = `,"delivery":"express"`
	with := func(account string) string { return termOnly + `,"bank_account":"` + account + `"` }
	for _, c := range [][2]string{{"ending 3000", " ending 3000"}, {"ending 3000", "ending  3000 "}, {" ending 3000 ", "ending 3000"}} {
		for _, open := range []bool{true, false} {
			dealID := pausedOrderTo(t, with(c[0]), false, open)
			check := dealCheckOf(t, dealID, invoicePay(with(c[1])+express))
			assert.NotContains(t, fmt.Sprint(check["card"]), "full number", "%q", c)
			assert.NotContains(t, fmt.Sprint(check["differences"]), "changed since", "%q", c)
			if open {
				assert.Contains(t, check["card"], stillOpen, "%q", c)
				yesNeedsConfirming(t, dealID, check, false)
			} else {
				assert.NotContains(t, check, "account_still_open", "%q", c)
				assert.NotContains(t, pausedOn(check), agreedAccountField, "%q", c)
			}
		}
	}
}

// The refusal says which account was left open and which one is asked about,
// and neither in full.
func TestTheRefusalNamesBothAccounts(t *testing.T) {
	dealID := pausedOrder(t, false, true)
	check := dealCheckOf(t, dealID, invoicePay(withOther+`,"delivery":"express"`))
	refusal := v1Err(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed",
		"--said", "yes", "--shown-card", shownCardFile(t, check["card"].(string)))
	assert.Contains(t, refusal, "ending 3000) open, and this payment goes to a different one (ending 2051)")
	assert.NotContains(t, refusal, "DE89")
	assert.NotContains(t, refusal, "sha256")
}

// An order whose offer writes the account with the bank's name, or so that no
// account is read from it, and whose account was left open (actionstate#4513
// beside #4532): the payment asks, and calls nothing a change it can't tell.
func TestAnAccountWrittenWithTheBanksNameAndLeftOpen(t *testing.T) {
	refuseNamedOfferAccounts = false
	t.Cleanup(func() { refuseNamedOfferAccounts = true })
	const express = `,"delivery":"express"`
	open := func(t *testing.T, offered string) string {
		dealID := orderOf(t, false, termOnly+`,"bank_account":"`+offered+`"`, orderIntent, byInvoice)
		order := orderCheck(t, dealID, termOnly+express, 6000)
		require.Equal(t, "pause", order["verdict"])
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", order["check_id"].(string), "--choice", "proceed",
			"--said", "yes to the order", "--shown-card", shownCardFile(t, order["card"].(string)), "--left-open", "bank_account")
		return dealID
	}
	t.Run("the bank's name", func(t *testing.T) {
		dealID := open(t, "Fenwick Mutual, DE89 3704 0044 0532 0130 00")
		same := dealCheckOf(t, dealID, invoicePay(withFirst+express))
		assert.Contains(t, same["card"], stillOpen)
		assert.NotContains(t, same["card"], "not the same account")
		yesNeedsConfirming(t, dealID, same, false)
		moved := dealCheckOf(t, open(t, "Fenwick Mutual, DE89 3704 0044 0532 0130 00"), invoicePay(withOther+express))
		assert.Contains(t, moved["card"], "On this order: ending 3000. Now: ending 2051.")
	})
	const two = "12345678 or 87654321"
	t.Run("an order that can't be read as one number", func(t *testing.T) {
		dealID := orderOf(t, false, termOnly+`,"bank_account":"`+two+`"`, orderIntent, byInvoice)
		order := orderCheck(t, dealID, termOnly+express, 6000)
		assert.NotContains(t, fmt.Sprint(order), "ending 4321", "no ending is made up")
		assert.NotContains(t, order, "account_left_open", "the card names no account to leave open")
		approved(t, dealID, order)
		pay := dealCheckOf(t, dealID, invoicePay(termOnly+`,"bank_account":"12345678"`+express))
		assert.Equal(t, "pause", pay["verdict"])
		assert.NotContains(t, fmt.Sprint(pay["card"]), "4321")
	})
	t.Run("the payment's card where the order's is open", func(t *testing.T) {
		price := int64(6000)
		key := make([]byte, 32)
		unread := accountForm(key, two) + unreadAccountMark
		at := func(account string) dealTerms {
			return dealTerms{Item: "lamp", PriceMinor: &price, Currency: "USD", Conditions: map[string]string{bankAccountCondition: account}}
		}
		state := dealState{open: dealOpen{Type: "purchase"}, agreed: at(unread), terms: at(unread), accountOpen: true}
		for named, says := range map[string]string{accountForm(key, "12345678"): "A yes confirms the account this payment's card names.", "": "A yes lets this payment go and confirms no account: the account stays open"} {
			terms := at(named)
			snap := dealSnapshot{Action: "pay", Terms: &terms, Recourse: &dealRecourse{Rail: "invoice"}}
			result := evaluateDeal(state, snap)
			require.Equal(t, "pause", result.Verdict)
			require.True(t, pickPausedOn(result, agreedAccountField), "%v", result.Differences)
			result.Options = []dealOption{{ID: "hold"}, {ID: "proceed"}}
			asks := state.openAccountAsked(snap, result)
			assert.Contains(t, asks, says)
			ask := cli.Ask{}
			sayAccount(cli.BuiltinWording(), state, snap, result, "Kettle Shop", "lamp", "$60", &ask)
			if named != "" {
				assert.Contains(t, ask.Question, "The bank account on this order is still open. It isn't written as one account number, so I could not compare this one (ending 5678).")
				assert.Contains(t, ask.Question, "Pay $60 to")
			} else {
				assert.Contains(t, ask.Question, "The bank account on this order is still open. It isn't written as one account number, and this payment names no other")
				assert.Contains(t, ask.Question, "Pay $60 with the bank account still open? A yes confirms no account.")
				assert.NotContains(t, ask.Next, "becomes the agreed account")
			}
			assert.NotContains(t, fmt.Sprint(result.Differences, ask, asks), "4321")
			refused := refuseUnconfirmed(asks).Error()
			assert.Contains(t, refused, says)
			assert.Contains(t, refused, "Only when their answer to it covers what the card says of the account, record it with --confirms bank_account. Nothing was recorded")
			assert.NotContains(t, refused, "includes the account")

			after := state
			after.accountsAsked = map[string]string{"check": state.checkTerms(snap).Conditions[bankAccountCondition]}
			after.noteAccountYes(dealApproval{Check: "check", Choice: "proceed", Proceed: true})
			assert.Equal(t, named == "", after.accountOpen, "only a readable account is confirmed")
		}
	})
	t.Run("asked for one, offered two", func(t *testing.T) {
		state := dealState{open: dealOpen{Type: "purchase"}, intent: dealIntent{Asked: withAccount("ending 1111")}}
		terms := withAccount(accountForm(make([]byte, 32), two) + unreadAccountMark)
		result := evaluateDeal(state, dealSnapshot{Action: "commit", Terms: &terms})
		assert.Contains(t, fmt.Sprint(result.Differences), askedAccountUnreadText)
		assert.NotContains(t, fmt.Sprint(result.Differences), "Not what you asked: bank account")
		assert.NotContains(t, fmt.Sprint(result.Differences), "4321")
	})
}

// The payment itself waits for that yes, and goes with it.
func TestAPaymentToAnAccountLeftOpenIsSentOnlyOnTheYes(t *testing.T) {
	const ending = termOnly + `,"bank_account":"ending 3000"`
	dealID := pausedOrderTo(t, ending, false, true)
	dealRun(t, "agree", offerOf(t, dealID), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	check := dealCheckOf(t, dealID, invoicePay(ending))
	send := []string{"settle", "--deal", dealID, "--sent", "--check", check["check_id"].(string), "--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example"}
	assert.Contains(t, v1Err(t, send...), "its verdict has no sealed approval")
	yesNeedsConfirming(t, dealID, check, true)
	dealRun(t, send...)
}

// An account left open stays in the order: a payment that leaves it out is sent
// back, never let through with nothing compared.
func TestAPaymentCannotDropTheAccountLeftOpen(t *testing.T) {
	dealID := pausedOrder(t, false, true)
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, invoicePay(termOnly+`,"delivery":"express"`)))
	require.ErrorIs(t, err, cli.ErrInput)
	assert.ErrorContains(t, err, "this order already names a bank account")
}

// Another account than the one left open stops, and nothing is called agreed.
func TestAChangedAccountIsNotComparedWithAnAgreedOneWhereNoneWas(t *testing.T) {
	const express = `,"delivery":"express"`
	for name, c := range map[string]struct {
		signed bool
		says   string
	}{
		"unsigned": {false, "On this order: ending 3000. Now: ending 2051."},
		"signed":   {true, "On the seller's confirmation: ending 3000. Now: ending 2051."},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := pausedOrder(t, c.signed, true)
			moved := dealCheckOf(t, dealID, invoicePay(withOther+express))
			card := moved["card"].(string)
			require.Equal(t, "pause", moved["verdict"])
			assert.Contains(t, card, c.says+"\nYou left the account on this order (ending 3000) open.")
			assert.Contains(t, moved["account_still_open"], "(ending 3000) open, and this payment goes to a different one (ending 2051)")
			assert.NotContains(t, card, "Agreed")
			assert.NotContains(t, card, "replaces the agreed")
			yesNeedsConfirming(t, dealID, moved, false)

			dealID = pausedOrder(t, c.signed, true)

			none := dealCheckOf(t, dealID, invoicePay(termOnly+`,"bank_account":""`+express))
			assert.Contains(t, none["card"], "ending 3000. You haven't confirmed that account.")
			assert.Contains(t, none["card"], "You left the account on this order (ending 3000) open.")
			assert.Contains(t, none["account_still_open"], "(ending 3000) open, and this card asks about it.")
			assert.NotContains(t, none["card"], "Agreed")
			assert.NotContains(t, none["card"], "agreed account")
			yesNeedsConfirming(t, dealID, none, false)
		})
	}
}

// A clear yes to an order's card that names the account covers it.
func TestAYesToACardNamingTheAccountCoversIt(t *testing.T) {
	dealID := pausedOrder(t, false, false)
	check := dealCheckOf(t, dealID, invoicePay(withFirst+`,"delivery":"express"`))
	assert.NotContains(t, pausedOn(check), agreedAccountField)
	assert.NotContains(t, fmt.Sprint(check["card"]), "haven't confirmed")
	assert.NotContains(t, check, "account_still_open")
	approved(t, dealID, check) // a plain yes, as before
	moved := dealCheckOf(t, dealID, invoicePay(withOther+`,"delivery":"express"`))
	assert.Contains(t, moved["card"], "Agreed: ending 3000. Now: ending 2051.")
}

// The account the offer states in full is the order's too, where the order
// leaves it out: both answers reach it.
func TestAnAccountTheOrderLeavesToTheOfferIsAnswered(t *testing.T) {
	const paid = withFirst + `,"delivery":"express"`
	for _, open := range []bool{false, true} {
		dealID := orderOf(t, false, withFirst, orderIntent, byInvoice)
		check := orderCheck(t, dealID, termOnly+`,"delivery":"express"`, 6000)
		args := []string{"note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed",
			"--said", "yes", "--shown-card", shownCardFile(t, check["card"].(string))}
		if open {
			args = append(args, "--left-open", "bank_account")
		}
		dealRun(t, args...)
		asked := slices.Contains(pausedOn(dealCheckOf(t, dealID, invoicePay(paid))), agreedAccountField)
		assert.Equal(t, open, asked, "left open: %v", open)
	}
}

// That the person left the account open is theirs to know: nothing the seller
// gets says it.
func TestTheSellerIsNotToldTheAccountWasLeftOpen(t *testing.T) {
	dealID := pausedOrderTo(t, termOnly+`,"bank_account":"ending 3000"`, false, true)
	dir := t.TempDir()
	agreement, bundle := filepath.Join(dir, "agreement.json"), filepath.Join(dir, "shared.json")
	dealRun(t, "agree", offerOf(t, dealID), "--admit", sealAdmit(t, "GO"), "--out", agreement)
	dealRun(t, "report", "--deal", dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", bundle)
	for _, path := range []string{agreement, bundle} {
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		require.NotEmpty(t, raw)
		for _, word := range []string{"left_open", "left-open", "leave the bank account open"} {
			assert.NotContains(t, string(raw), word, filepath.Base(path))
		}
	}
}

// An approved replacement is not said as the seller's, who signed another.
func TestAReplacementAccountIsNotTheSellersWord(t *testing.T) {
	dealID := orderOf(t, true, withOther, orderIntent, byInvoice)
	replaced := orderCheck(t, dealID, withFirst+`,"delivery":"express"`, 6000)
	approved(t, dealID, replaced)
	// Named again, and left out of an order after the yes to it.
	none := orderCheck(t, dealID, termOnly+`,"bank_account":"","delivery":"pickup"`, 6000)
	for _, check := range []map[string]any{replaced, none} {
		card := check["card"].(string)
		assert.Contains(t, card, "Also in this order: bank account ending 3000")
		assert.NotContains(t, card, "The seller's terms: bank account")
	}
}

// Nor does an order that names none hide the account a later change recorded:
// the card says that one, and both answers reach it.
func TestAnAccountFromALaterChangeIsAnswered(t *testing.T) {
	for _, c := range []struct {
		offered, says string
		signed, open  bool
	}{{termOnly, "3000", false, false}, {termOnly, "3000", false, true}, {withOther, "2051", false, false}, {withOther, "2051", false, true}, {withOther, "2051", true, true}} {
		open := c.open
		dealID := orderOf(t, c.signed, c.offered, orderIntent, byInvoice)
		dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the seller's mail","terms":{"conditions":{`+withFirst+`}}}`))
		check := orderCheck(t, dealID, termOnly+`,"bank_account":"","delivery":"express"`, 6000)
		require.Contains(t, check["card"], "ending "+c.says)
		if c.signed {
			require.Contains(t, check["card"], "The seller's terms: bank account ending 2051")
		} else {
			require.NotContains(t, check["card"], "The seller's terms")
		}
		if c.offered == withOther {
			require.NotContains(t, check["card"], "3000", "the order names none, so it is about the offer's")
		}
		args := []string{"note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed",
			"--said", "yes", "--shown-card", shownCardFile(t, check["card"].(string))}
		if open {
			require.Contains(t, check, "account_left_open")
			args = append(args, "--left-open", "bank_account")
		}
		dealRun(t, args...)
		paid := withFirst
		if c.offered == withOther {
			paid = withOther
		}
		pay := dealCheckOf(t, dealID, invoicePay(paid+`,"delivery":"express"`))
		assert.Equal(t, open, slices.Contains(pausedOn(pay), agreedAccountField), "left open: %v\n%v", open, pay["card"])
	}
}

// Leaving the account open counts over an account named when asking.
func TestLeavingTheAccountOpenCountsOverTheRequest(t *testing.T) {
	account := withAccount("ending 3000")
	state := dealState{intent: dealIntent{Asked: account}, agreed: account, terms: account}
	snap := dealSnapshot{Action: "pay", Terms: &account}
	assert.False(t, pickPausedOn(evaluateDeal(state, snap), agreedAccountField))
	assert.True(t, state.accountByPerson())
	state.accountOpen = true
	assert.True(t, pickPausedOn(evaluateDeal(state, snap), agreedAccountField))
	assert.False(t, state.accountByPerson())
}

// The account is one account however its bank is written.
func TestAnAccountInOtherLettersIsTheSame(t *testing.T) {
	was, now := withAccount("NatWest ending 6819"), withAccount("NATWEST ending 6819")
	state := dealState{agreed: was, terms: was}
	snap := dealSnapshot{Action: "pay", Terms: &now}
	r := evaluateDeal(state, snap)
	require.True(t, pickPausedOn(r, agreedAccountField))
	a, ok := state.cardAccount(snap, r)
	assert.True(t, ok && a.unconfirmed, "%+v", a)
	state.accountYes = "NatWest ending 6819"
	assert.False(t, pickPausedOn(evaluateDeal(state, snap), agreedAccountField))
}

// A yes covers a bank account the card calls one, not a card that ends alike.
func TestAnotherNumberWithTheSameEndingIsNoAccountNamed(t *testing.T) {
	listed := []dealcheck.MaterialityAttribute{{Field: agreedAccountField, Label: "bank account"}}
	for card, named := range map[string]bool{
		"Good to know: Also in this order: bank account ending 3000, payment term.": true,
		`Saying yes also agrees to bank account "NatWest ending 3000".`:             true,
		"Paid with the card ending 3000.":                                           false,
		"Also in this order: bank account (not shown), card ending 3000.":           false,
	} {
		assert.Equal(t, named, cardNamesAccount(&dealCheckResult{Verdict: "pause", Card: card, Unattributed: listed}, "ending 3000"), card)
	}
	assert.False(t, cardNamesAccount(&dealCheckResult{Verdict: "pause", Card: "bank account ending 3000"}, "ending 3000"), "not listed by the check")
}

// Only a yes to an order that names an account can leave it open.
func TestLeftOpenGoesOnlyWithAnOrderThatNamesAnAccount(t *testing.T) {
	answer := func(t *testing.T, dealID string, check map[string]any, choice, open string) error {
		_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", choice,
			"--said", "yes", "--shown-card", shownCardFile(t, check["card"].(string)), "--left-open", open)
		return err
	}
	dealID := orderOf(t, false, termOnly, orderIntent, byInvoice)
	bare := orderCheck(t, dealID, termOnly+`,"delivery":"express"`, 6000)
	assert.ErrorContains(t, answer(t, dealID, bare, "proceed", "bank_account"), "names no bank account")
	assert.ErrorContains(t, answer(t, dealID, bare, "proceed", "delivery"), "takes only bank_account")
	named := orderCheck(t, dealID, withFirst+`,"delivery":"express"`, 6000)
	assert.ErrorContains(t, answer(t, dealID, named, "hold", "bank_account"), "only with --choice proceed")
	require.NoError(t, answer(t, dealID, named, "proceed", "bank_account"))
	// The same answer again is recorded and applies to nothing, so it says nothing of the account.
	again := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", named["check_id"].(string), "--choice", "proceed",
		"--said", "yes", "--shown-card", shownCardFile(t, named["card"].(string)), "--left-open", "bank_account")
	assert.Equal(t, false, again["proceed"])
	assert.NotContains(t, again, "left_open")
	assert.NotContains(t, again, "next")
	pay := dealCheckOf(t, dealID, invoicePay(withFirst+`,"delivery":"express"`))
	assert.ErrorContains(t, answer(t, dealID, pay, "proceed", "bank_account"), "only with a yes to an order")
	confirms := func(check map[string]any, choice, what string) error {
		_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", choice,
			"--said", "yes", "--shown-card", shownCardFile(t, check["card"].(string)), "--confirms", what)
		return err
	}
	assert.ErrorContains(t, confirms(pay, "proceed", "delivery"), "takes only bank_account")
	assert.ErrorContains(t, confirms(pay, "hold", "bank_account"), "only with a yes that covers what the card says of the account")
}

// The order's account is what the payment is compared with, also where only
// the order named it.
func TestThePaymentIsComparedWithTheOrdersAccount(t *testing.T) {
	for name, offered := range map[string]string{"in the offer": withFirst, "first on the order": termOnly} {
		t.Run(name, func(t *testing.T) {
			dealID := invoiceOrder(t, offered, withFirst)
			moved := dealCheckOf(t, dealID, invoicePay(withOther))
			assert.Equal(t, "pause", moved["verdict"])
			assert.Contains(t, moved["card"], "On this order: ending 3000. Now: ending 2051.")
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

// An account only the order named keeps the payment's question its own: no card
// asks about the payment and the person's details together.
func TestAnOrdersAccountIsNotAskedWithTheDetails(t *testing.T) {
	dealID := invoiceOrder(t, termOnly, withFirst)
	before := v1Steps(t, dealID)
	in := strings.Replace(invoicePay(termOnly+`,"bank_account":""`), `"action":"pay"`, `"action":"pay","disclosing_to":"counterparty","disclosing":["phone"]`, 1)
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, in))
	require.ErrorIs(t, err, cli.ErrInput)
	assert.ErrorContains(t, err, "a payment to a bank account is asked on its own")
	assert.Len(t, v1Steps(t, dealID), len(before), "nothing was sealed or asked")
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
