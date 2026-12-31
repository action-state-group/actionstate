package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
			"The bank account is not the one on this order.\nOn this order: ending 6819. Now: ending 7122.",
			"Pay $45 to the account ending 7122?", "Pay $45 to ending 7122"},
		{"the same ending", agreed, "GB29NWBK99999999996819",
			"The bank account is not the one on this order.\nBoth end in 6819, but they are not the same account.",
			"Pay $45 to the new account?", "Pay $45 to this account"},
		{"only the ending was agreed", "ending 6819", agreed,
			"I cannot tell whether this is the bank account on this order.\nThis order said only \"ending 6819\". This invoice gives a full number with the same ending.",
			"Pay $45 to this account?", "Pay $45 to this account"},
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
				// Where only the ending was agreed, nothing is known to have
				// changed (the other cases say both).
				if c.was == "ending 6819" {
					assert.True(t, strings.HasSuffix(ask.Next, "If you pay, this full number becomes the agreed account for this order."), ask.Next)
					assert.NotContains(t, ask.Next, "replaces the agreed one")
					assert.NotContains(t, strings.Join(ask.Why, " "), "terms changed")
				} else {
					assert.True(t, strings.HasSuffix(ask.Next, "If you pay, this becomes the agreed account for this order."), ask.Next)
					assert.NotContains(t, strings.Join(ask.Why, " "), "since you agreed", "the person agreed to no account")
				}
				assert.NotContains(t, ask.Terms, "account")
				assert.NotContains(t, ask.GoodToKnow, "account", "not said as the agent's pick")
				require.Len(t, ask.Options, 2)
				assert.Equal(t, "hold", ask.Options[0].Choice)
				assert.Equal(t, c.button, ask.Options[1].Label)
			}
		})
	}

	t.Run("only the ending was agreed and another term changed", func(t *testing.T) {
		dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "ending 6819", "gift_wrap": "yes"}`)).dealID
		check := dealRun(t, "check", "--deal", dealID, "--input", pay(t, "bank_transfer", `"`+agreed+`","gift_wrap":"no"`))
		assert.Contains(t, strings.Join(card(t, check).Why, " "), "the terms changed since you agreed")
	})

	// What the card says a yes does: the full number is what a later
	// payment is compared with.
	t.Run("a yes where only the ending was agreed adopts the full number", func(t *testing.T) {
		dealID := deal(t, "ending 6819")
		check := dealRun(t, "check", "--deal", dealID, "--input", pay(t, "bank_transfer", `"`+agreed+`"`))
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
		again := dealRun(t, "check", "--deal", dealID, "--input", pay(t, "bank_transfer", `"GB29NWBK99999999996819"`))
		assert.Contains(t, card(t, again).Question, "Both end in 6819, but they are not the same account.")
	})

	t.Run("a payment that states no amount", func(t *testing.T) {
		dealID := deal(t, agreed)
		raw, err := os.ReadFile(pay(t, "bank_transfer", `"GB29NWBK60161331927122"`))
		require.NoError(t, err)
		check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, strings.NewReplacer(`"amount_minor":4500,`, "", `"authorized_max_minor":4500`, `"authorized_max_minor":6000`, `"price_minor":4500`, `"price_minor":2250,"quantity":2`).Replace(string(raw))))
		assert.Contains(t, card(t, check).Question, "Pay $45 to the account ending 7122?")
		assert.Equal(t, "Pay $45 to ending 7122", card(t, check).Options[1].Label)
		assert.Contains(t, card(t, check).Facts, "2 × $22.50 = $45")
	})

	t.Run("a yes to another account, then a payment naming none", func(t *testing.T) {
		const other = "GB29NWBK60161331927122"
		dealID := deal(t, agreed)
		yes := func(check map[string]any) {
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
		}
		ask := func(account string) map[string]any {
			return dealRun(t, "check", "--deal", dealID, "--input", pay(t, "bank_transfer", `"`+account+`"`))
		}
		yes(ask(other))
		check := ask("  ")
		assert.Contains(t, card(t, check).Question, "Agreed for this order: ending 7122.")
		yes(check)
		check = ask(agreed)
		assert.Equal(t, "pause", check["verdict"])
		assert.Contains(t, card(t, check).Question, "Agreed: ending 7122. Now: ending 6819.")
	})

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
		assert.True(t, strings.HasPrefix(ask.Question, "I could not compare the bank account: this payment names none. On this order: ending 6819. You haven't confirmed that account. Before you pay, check that the money goes to it.\nPay $45 to the account ending 6819?"), ask.Question)
		assert.Equal(t, "hold", ask.Options[0].Choice)
		assert.Equal(t, "Pay $45 to ending 6819", ask.Options[1].Label)
		assert.True(t, strings.HasPrefix(ask.Facts, "Kettle Shop · lamp · "), ask.Facts)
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
	state.terms, state.accountYes = state.agreed, "ending 6819"
	snap := dealSnapshot{Action: "pay", Terms: &dealTerms{Conditions: map[string]string{bankAccountCondition: "ending 7122"}}}
	ask := cli.Ask{Question: "Pay?", Why: []string{"another reason"}}
	sayAccount(cli.BuiltinWording(), state, snap, dealCheckResult{Options: []dealOption{{ID: "hold"}}}, "Shop", "lamp", "$45", &ask)
	assert.Equal(t, "The bank account is not the one agreed for this order.\nAgreed: ending 6819. Now: ending 7122.\nTo check the account, call Shop on a number you already had. Do not use a number from this invoice or from the message it came with.\nPay?", ask.Question)
	assert.Empty(t, ask.Next)
	assert.Equal(t, []string{"another reason"}, ask.Why)

	// A first account on a card that takes no yes: said, with the call to
	// check, and no payment offered.
	var none dealState
	first := dealSnapshot{Action: "pay", Terms: &dealTerms{Conditions: map[string]string{bankAccountCondition: "ending 7122"}}}
	ask = cli.Ask{Question: "I will not do it."}
	sayAccount(cli.BuiltinWording(), none, first, dealCheckResult{Options: []dealOption{{ID: "hold"}}}, "Shop", "lamp", "$45", &ask)
	assert.Equal(t, "No bank account was agreed for this order, so I could not compare this one (ending 7122).\nTo check the account, call Shop on a number you already had. Do not use a number from this invoice or from the message it came with.\nI will not do it.", ask.Question)
	assert.Empty(t, ask.Next)

	// With no account named, nothing speaks of paying either.
	state.intent.Asked = dealTerms{}
	snap.Terms.Conditions[bankAccountCondition] = ""
	snap.Recourse = &dealRecourse{Rail: "bank_transfer"}
	ask = cli.Ask{Question: "I will not do it."}
	sayAccount(cli.BuiltinWording(), state, snap, dealCheckResult{Options: []dealOption{{ID: "hold"}}}, "Shop", "lamp", "$45", &ask)
	assert.Equal(t, "I could not compare the bank account: this payment names none. Agreed for this order: ending 6819.\nI will not do it.", ask.Question)
}

// The call back is offered for a payment to another account, on the number
// recorded at first contact, and not for a check that only could not compare.
func TestAChangedAccountOffersTheCallBack(t *testing.T) {
	for _, c := range []struct {
		name, action, rule, phone string
		offered                   bool
	}{
		{"a changed account", "pay", "terms_changed", "+1 555 0100", true},
		{"no number recorded", "pay", "terms_changed", "", false},
		{"not a payment", "commit", "terms_changed", "+1 555 0100", false},
		{"not compared", "pay", ruleTermsNotCompared, "+1 555 0100", false},
		{"the agreed account the agent filled in", "pay", "agent_picked", "+1 555 0100", false},
	} {
		var state dealState
		state.legFirst.Phone = c.phone
		r := dealCheckResult{otherAccount: c.rule == "terms_changed", Action: c.action, Differences: []dealDifference{{Question: "terms", Rule: c.rule, Field: "conditions." + bankAccountCondition}}}
		settleCheck(&r, state)
		assert.Equal(t, c.offered, slices.ContainsFunc(r.Options, func(o dealOption) bool { return o.ID == "verify_contact" }), c.name)
	}
}

// Which account a payment goes to is read off the deal and the payment
// together: the agreed one is not another, whatever was first asked for, and a
// change noted since is, though the payment states none.
func TestWhetherAPaymentGoesToAnotherAccount(t *testing.T) {
	account := func(v string) dealTerms {
		return dealTerms{Conditions: map[string]string{bankAccountCondition: v}}
	}
	for _, c := range []struct {
		name, asked, agreed, working, stated string
		other                                bool
	}{
		{"the newly agreed one, not the one first asked for", "ending 6819", "ending 7122", "ending 6819", "ending 7122", false},
		{"a change noted since, none stated", "", "ending 6819", "ending 7122", "", true},
		{"another one stated", "", "ending 6819", "ending 6819", "ending 7122", true},
	} {
		var state dealState
		state.intent.Asked = account(c.asked)
		state.agreed, state.terms = account(c.agreed), account(c.working)
		snap := dealSnapshot{Action: "pay"}
		if c.stated != "" {
			terms := account(c.stated)
			snap.Terms = &terms
		}
		assert.Equal(t, c.other, evaluateDeal(state, snap).otherAccount, c.name)
	}
}

// A yes given while the payment named no account covers the agreed one only.
func TestAYesWithNoAccountNamedCoversTheAgreedOneOnly(t *testing.T) {
	const agreed = "GB29NWBK60161331926819"
	for _, c := range []struct {
		name, later string
		sends       bool
	}{
		{"nothing later", "", true},
		{"the agreed account later", agreed, true},
		{"another account later", "GB29NWBK60161331927122", false},
		{"another account with the same ending later", "GB29NWBK99999999996819", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+agreed+`"}`)).dealID
			pay := func(account string) map[string]any {
				in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`)
				in = strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":"`+account+`"},`, 1)
				return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
			}
			check := pay("")
			require.Equal(t, "pause", check["verdict"], "no standing permission passes it")
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
			if c.later != "" {
				pay(c.later)
			}
			send := []string{"settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent", "--paid-account", agreed, "--payment-ref-type", "iso20022.end_to_end_id", "--payment-ref-debtor-agent", "NWBKGB2L"}
			if !c.sends {
				assert.Contains(t, v1Err(t, send...), "named no bank account, and a later record of this deal states one")
				return
			}
			dealRun(t, send...)
			out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, send...)...)
			require.Error(t, err, "the same check sends once")
			assert.Contains(t, out, "send_in_flight")
		})
	}
}

// The agent is asked which account it paid where the check named none
// (actionstate#4301): before the money goes a wrong or missing answer counts
// nothing, and after it the payment is recorded and the person told.
func TestTheAccountPaidIsAsked(t *testing.T) {
	const agreed = "GB29NWBK60161331926819"
	for _, c := range []struct{ name, offered, sent, settled, refused, say string }{
		{"the agreed one", agreed, agreed, agreed, "", "Your agent says it paid the agreed account, ending 6819."},
		{"none at sent", agreed, "", "", "Which account will you pay?", ""},
		{"another at sent", agreed, "GB29NWBK60161331927122", "", "That is not the agreed account.", ""},
		{"same ending at sent", agreed, "GB29NWBK99999999996819", "", "That is not the agreed account.", ""},
		{"none at settlement", agreed, agreed, "", "", "Your agent did not say which account it paid."},
		{"another at settlement", agreed, agreed, "GB29NWBK60161331927122", "", "Your agent says it paid an account ending 7122. The agreed account ends 6819, and your yes covered only that one. If you did not expect this, call your bank now."},
		{"same ending at settlement", agreed, agreed, "GB29NWBK99999999996819", "", "Your agent says it paid a different account with the same ending, 6819."},
		{"not an account at settlement", agreed, agreed, "****7122", "", "Your agent did not say which account it paid."},
		{"only the ending agreed", "ending 6819", agreed, agreed, "", "The ending matches the agreed account, 6819. The full number was not compared."},
	} {
		t.Run(c.name, func(t *testing.T) {
			dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+c.offered+`"}`)).dealID
			in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`)
			in = strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":""},`, 1)
			check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
			id := check["check_id"].(string)
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", id, "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
			send := []string{"settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "iso20022.end_to_end_id", "--payment-ref-debtor-agent", "NWBKGB2L"}
			if c.sent != "" {
				send = append(send, "--paid-account", c.sent)
			}
			if c.refused != "" {
				assert.Contains(t, v1Err(t, send...), c.refused)
				// Nothing was counted: the agreed account still sends.
				send = append(slices.Clone(send[:10]), "--paid-account", agreed)
				dealRun(t, send...)
				return
			}
			dealRun(t, send...)
			settle := []string{"settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref", "E2E-9", "--out", filepath.Join(t.TempDir(), "leg.json")}
			if c.settled != "" {
				settle = append(settle, "--paid-account", c.settled)
			}
			out := dealRun(t, settle...)
			if c.settled == "" {
				assert.Contains(t, out["next"], "Which account did you pay?")
			}
			assert.Equal(t, c.say, out["say"])
			assert.NotContains(t, fmt.Sprint(out), "GB29NWBK")

			// The same settlement reported again, the account not given this
			// time, keeps what is on record.
			again := []string{"settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref", "E2E-9", "--out", filepath.Join(t.TempDir(), "again.json")}
			assert.Equal(t, c.say, dealRun(t, again...)["say"])

			if c.name == "not an account at settlement" {
				// The answer says so, and a later good report replaces it.
				assert.Contains(t, out["next"], "could not be read as an account")
				later := []string{"settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref", "E2E-9", "--paid-account", agreed, "--out", filepath.Join(t.TempDir(), "good.json")}
				assert.Equal(t, "Your agent says it paid the agreed account, ending 6819.", dealRun(t, later...)["say"])
				return
			}

			if strings.Contains(c.say, "7122") {
				// An unreadable later value says the record is unchanged.
				bad := []string{"settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref", "E2E-9", "--paid-account", "****7122", "--out", filepath.Join(t.TempDir(), "bad.json")}
				res := dealRun(t, bad...)
				assert.Equal(t, c.say, res["say"])
				assert.Contains(t, res["next"], "the record keeps what an earlier report said")
			}

			// A later, different answer does not take a warning off the record.
			if strings.Contains(c.say, "7122") {
				later := []string{"settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref", "E2E-9", "--paid-account", "GB29NWBK99999999996819", "--out", filepath.Join(t.TempDir(), "later.json")}
				assert.Equal(t, c.say, dealRun(t, later...)["say"])
			}

			// The person's own report and page say it too.
			dealRun(t, "tick", "--now")
			page := filepath.Join(t.TempDir(), "page.html")
			report := dealRun(t, "report", "--deal", dealID, "--html", page)
			assert.Contains(t, fmt.Sprint(report["paid_account_notes"]), c.say)
			assert.Contains(t, string(mustRead(t, page)), strings.SplitN(c.say, ".", 2)[0])
		})
	}
}

// No other value typed beside --paid-account carries the account, whatever
// the offer's account reads like.
func TestThePaidAccountIsWrittenNowhereElse(t *testing.T) {
	for _, offered := range []string{"GB29NWBK60161331926819", "primary"} {
		dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+offered+`"}`)).dealID
		for _, flag := range [][]string{{"--payment-ref", "INV 1234-5678"}, {"--rail", "bank_12345678"}, {"--preimage-file", "/nowhere/12345678"}} {
			args := append([]string{"settle", "--deal", dealID, "--check", "any", "--status", "settled", "--paid-account", "12345678"}, flag...)
			assert.Contains(t, v1Err(t, args...), "holds the account of --paid-account", flag[0])
		}
	}
}

// A settled payment with no answer on record says so on the report, however
// its send was closed (check recovery asks nobody); a failed one says nothing.
func TestASettledPaymentWithNoAnswerIsNotSilent(t *testing.T) {
	refuseNamedOfferAccounts = false // "A:1234" is an offer no check's rule takes
	t.Cleanup(func() { refuseNamedOfferAccounts = true })
	const agreed = "GB29NWBK60161331926819"
	for _, c := range []struct {
		status, offered string
		want            bool
	}{{"settled", agreed, true}, {"failed", agreed, false}, {"settled", "primary", false}, {"settled", "A:1234", true}} {
		dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+c.offered+`"}`)).dealID
		in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`)
		in = strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":""},`, 1)
		check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
		id := check["check_id"].(string)
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", id, "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
		send := []string{"settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", "iso20022.end_to_end_id", "--payment-ref-debtor-agent", "NWBKGB2L"}
		if c.offered != "primary" {
			account := c.offered
			if c.offered != agreed {
				account = "ending 1234"
			}
			send = append(send, "--paid-account", account)
		}
		dealRun(t, send...)
		dealRun(t, "settle", "--deal", dealID, "--check", id, "--status", c.status, "--payment-ref", "E2E-9", "--out", filepath.Join(t.TempDir(), "leg.json"))
		// As a send closed without the question leaves it.
		withSession(t, func(s *dealSession) {
			_, err := s.db.Exec(`UPDATE deal_v1_events SET local=json_remove(local,'$.act.description') WHERE deal_id=?`, dealID)
			require.NoError(t, err)
		})
		dealRun(t, "tick", "--now")
		report := dealRun(t, "report", "--deal", dealID)
		if c.want {
			assert.Contains(t, fmt.Sprint(report["paid_account_notes"]), "Your agent did not say which account it paid.")
		} else {
			assert.Nil(t, report["paid_account_notes"])
		}
	}
}

// Every bank transfer says which account it goes to (the one list
// readiness reads too), ach and sepa among them.
func TestEveryBankTransferStatesItsAccount(t *testing.T) {
	for _, rail := range []string{"ach", "sepa", "SEPA", "zelle"} {
		t.Run(rail, func(t *testing.T) {
			dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "GB29NWBK60161331926819"}`)).dealID
			pay := func(conditions string) string {
				in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"`+rail+`","refundable":false}`)
				return writeJSON(t, strings.Replace(in, `"terms":{`, `"terms":{`+conditions, 1))
			}
			assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", pay("")), "this order already names a bank account")
			check := dealRun(t, "check", "--deal", dealID, "--input", pay(`"conditions":{"bank_account":""},`))
			assert.Contains(t, fmt.Sprint(check["card"]), "I could not compare the bank account")
		})
	}
}

// An account named while none is agreed is asked about once, whatever the
// rail (actionstate#4286).
func TestAFirstAccountIsAskedAboutOnce(t *testing.T) {
	const acct = "GB29NWBK60161331927122"
	pay := func(t *testing.T, dealID, rail, account string) map[string]any {
		in := fmt.Sprintf(payInput, `,"payment_ref":"R-1"`+rail)
		if account != "-" {
			in = strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":"`+account+`"},`, 1)
		}
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	}
	yes := func(t *testing.T, dealID string, check map[string]any) {
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
	}
	for name, rail := range map[string]string{"no rail stated": "", "by bank transfer": `,"recourse":{"rail":"bank_transfer","refundable":false}`} {
		t.Run(name, func(t *testing.T) {
			dealID := placeDealOffering(t, offerTo).dealID
			check := pay(t, dealID, rail, acct)
			require.Equal(t, "pause", check["verdict"], "no permission passes a first account")
			card := check["card"].(string)
			assert.Contains(t, card, "No bank account was agreed for this order, so I could not compare this one (ending 7122).")
			assert.Contains(t, card, "Do not use a number from this invoice or from the message it came with.\nPay $45 to this account?")
			assert.Contains(t, card, "If you pay, this becomes the agreed account for this order.")
			for _, gone := range []string{"I chose", "I picked", "agrees to a price of $45 and bank account", acct} {
				assert.NotContains(t, card, gone)
			}
			yes(t, dealID, check)
			again := pay(t, dealID, rail, acct)
			assert.NotContains(t, fmt.Sprint(again["card"]), "No bank account was agreed", "asked once")
			assert.NotContains(t, fmt.Sprint(again["card"]), "bank account", "nothing speaks of it as new or picked")
			assert.NotContains(t, fmt.Sprint(again["ask"]), "I picked", "the agreed account is no pick")
			if rail == "" {
				assert.Equal(t, "pass", again["verdict"])
			} else {
				differences := again["differences"].([]any)
				require.Len(t, differences, 1)
				assert.Equal(t, "irreversible_rail", differences[0].(map[string]any)["rule"])
			}
			other := pay(t, dealID, rail, "GB29NWBK99999999997122")
			assert.Contains(t, fmt.Sprint(other["card"]), "not the same account", "the yes was for the full number")
		})
	}
	t.Run("where the account is material, the agreed one is still no pick", func(t *testing.T) {
		dealID := placeDealOffering(t, offerTo).dealID
		pin(t, writePredicate(t, `{"type":"materiality-predicate/v0","name":"accounts","version":"1","material":[{"field":"conditions.bank_account"}]}`))
		yes(t, dealID, pay(t, dealID, "", acct))
		again := pay(t, dealID, "", acct)
		// The predicate was pinned mid-deal, so the check still says the rule
		// changed; what it must not say is that the account was picked.
		assert.NotContains(t, fmt.Sprint(again["differences"]), "agent_picked")
	})
	t.Run("a card payment naming no account is not asked", func(t *testing.T) {
		dealID := placeDealOffering(t, offerTo).dealID
		assert.Equal(t, "pass", pay(t, dealID, "", "-")["verdict"])
	})
	t.Run("a bank transfer naming none already pauses", func(t *testing.T) {
		dealID := placeDealOffering(t, offerTo).dealID
		check := pay(t, dealID, `,"recourse":{"rail":"bank_transfer","refundable":false}`, "-")
		assert.Equal(t, "pause", check["verdict"])
		assert.NotContains(t, fmt.Sprint(check["card"]), "bank account")
	})
	t.Run("a value with no ending is refused and not repeated", func(t *testing.T) {
		dealID := placeDealOffering(t, offerTo).dealID
		in := strings.Replace(fmt.Sprintf(payInput, `,"payment_ref":"R-1"`), `"terms":{`, `"terms":{"conditions":{"bank_account":"unknown-to-me"},`, 1)
		refusal := v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
		assert.Contains(t, refusal, "is not an account number")
		assert.NotContains(t, refusal, "unknown-to-me")
	})
	t.Run("a noted value the invoice does not name is left unsaid", func(t *testing.T) {
		dealID := placeDealOffering(t, offerTo).dealID
		dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"unknown-to-me"}}}`))
		check := pay(t, dealID, `,"recourse":{"rail":"bank_transfer","refundable":false}`, "")
		assert.NotContains(t, fmt.Sprint(check["card"], check["ask"]), "unknown-to-me")
	})
	t.Run("a noted value with no ending is refused too", func(t *testing.T) {
		dealID := placeDealOffering(t, offerTo).dealID
		dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"unknown-to-me"}}}`))
		refusal := v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"R-1"`)))
		assert.Contains(t, refusal, "is not an account number")
		assert.NotContains(t, refusal, "unknown-to-me")
	})
}
