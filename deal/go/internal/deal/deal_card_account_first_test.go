package deal

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A changed bank account is the first thing a payment's card says, and the
// question (actionstate#4287).
func TestAChangedAccountComesFirst(t *testing.T) {
	const agreed = "GB29NWBK60161331926819"
	deal := func(t *testing.T, account string) string {
		return placeDealOffering(t, offerWithConditions(`{"bank_account": "`+account+`"}`)).dealID
	}
	// pay is a payment of the agreed 45.00 by rail; account is the condition's
	// JSON value, "" to leave the member out.
	pay := func(t *testing.T, rail, account string) string {
		terms := ""
		if account != "" {
			terms = `"conditions":{"bank_account":` + account + `},`
		}
		in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"`+rail+`","refundable":false}`)
		return writeJSON(t, strings.Replace(in, `"terms":{`, `"terms":{`+terms, 1))
	}
	card := func(t *testing.T, check map[string]any) (ask cli.Ask) {
		raw, err := json.Marshal(check["ask"])
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &ask))
		return ask
	}

	for _, c := range []struct{ name, was, now, lines, question, button string }{
		{"another ending", agreed, "GB29NWBK60161331927122",
			"The bank account is not the one agreed for this order.\nAgreed: ending 6819. Now: ending 7122.",
			"Pay $45 to the account ending 7122?", "Pay $45 to ending 7122"},
		{"the same ending", agreed, "GB29NWBK99999999996819",
			"The bank account is not the one agreed for this order.\nBoth end in 6819, but they are not the same account.",
			"Pay $45 to the new account?", "Pay $45 to this account"},
		{"only the ending was agreed", "ending 6819", agreed,
			"I cannot tell whether this is the bank account agreed for this order.\nThe offer said only \"ending 6819\". This invoice gives a full number with the same ending.",
			"Pay $45 to the account ending 6819?", "Pay $45 to this account"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dealID := deal(t, c.was)
			for range 2 {
				check := dealRun(t, "check", "--deal", dealID, "--input", pay(t, "bank_transfer", `"`+c.now+`"`))
				require.Equal(t, "pause", check["verdict"], "a changed account never passes")
				ask := card(t, check)
				assert.True(t, strings.HasPrefix(ask.Question, c.lines+"\nBefore you pay, call "), ask.Question)
				assert.True(t, strings.HasSuffix(ask.Question, " on a number you already had. Do not use a number from this invoice or from the message it came with.\n"+c.question), ask.Question)
				assert.True(t, strings.HasPrefix(ask.Facts, "lamp · "), ask.Facts)
				assert.True(t, strings.HasSuffix(ask.Next, "If you pay, this account replaces the agreed one for this order."), ask.Next)
				assert.NotContains(t, ask.Terms, "account")
				assert.NotContains(t, ask.GoodToKnow, "account", "not said as the agent's pick")
				require.Len(t, ask.Options, 2)
				assert.Equal(t, "hold", ask.Options[0].Choice)
				assert.Equal(t, c.button, ask.Options[1].Label)
			}
		})
	}

	t.Run("the agreed account", func(t *testing.T) {
		check := dealRun(t, "check", "--deal", deal(t, agreed), "--input", pay(t, "bank_transfer", `"`+agreed+`"`))
		assert.NotContains(t, fmt.Sprint(check["differences"]), "bank_account")
		assert.True(t, strings.HasPrefix(card(t, check).Question, "Pay $45 to "), "the question reads as before")
	})

	t.Run("a payment that says nothing of the account", func(t *testing.T) {
		dealID := deal(t, agreed)
		for _, rail := range []string{"bank_transfer", "wire", "invoice"} {
			assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", pay(t, rail, "")), `or "" when the invoice names none`, rail)
		}
		check := dealRun(t, "check", "--deal", dealID, "--input", pay(t, "card", ""))
		assert.NotContains(t, fmt.Sprint(check["differences"]), "bank_account", "another rail, as before")
	})

	t.Run("a payment whose invoice names no account", func(t *testing.T) {
		dealID := deal(t, agreed)
		check := dealRun(t, "check", "--deal", dealID, "--input", pay(t, "bank_transfer", `""`))
		require.Equal(t, "pause", check["verdict"])
		ask := card(t, check)
		assert.True(t, strings.HasPrefix(ask.Question, "I could not compare the bank account: this payment names none. Agreed for this order: ending 6819. Before you pay, check that the money goes to that account.\nPay $45"), ask.Question)
		assert.NotContains(t, strings.Join(ask.Why, " "), "nothing was compared")

		// The yes keeps the agreed account: another one still asks.
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
		check = dealRun(t, "check", "--deal", dealID, "--input", pay(t, "bank_transfer", `"GB29NWBK60161331927122"`))
		require.Equal(t, "pause", check["verdict"])
		assert.Contains(t, card(t, check).Question, "Agreed: ending 6819. Now: ending 7122.")
	})
}

// A card that takes no yes asks no question about the account: it is its first
// reason.
func TestAChangedAccountWithNoYes(t *testing.T) {
	var state dealState
	state.agreed.Conditions = map[string]string{bankAccountCondition: "ending 6819"}
	state.terms = state.agreed
	snap := dealSnapshot{Action: "pay", Terms: &dealTerms{Conditions: map[string]string{bankAccountCondition: "ending 7122"}}}
	ask := cli.Ask{Question: "Pay?", Why: []string{"another reason"}}
	sayAccount(cli.BuiltinWording(), state, snap, dealCheckResult{Options: []dealOption{{ID: "hold"}}}, "Shop", "lamp", "$45", &ask)
	assert.Equal(t, "Pay?", ask.Question)
	assert.Empty(t, ask.Next)
	assert.Equal(t, []string{"The bank account is not the one agreed for this order. Agreed: ending 6819. Now: ending 7122.", "another reason"}, ask.Why)
}
