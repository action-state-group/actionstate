package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The sentence under a card for a host with no buttons is chosen from the
// card's options (actionstate#4324).
func TestTheClosingQuestionFollowsTheCardsOptions(t *testing.T) {
	words := cli.BuiltinWording()
	state := dealState{}
	state.legFirst.Phone = "+1 555 0100"
	amount := int64(6000)
	pay := dealSnapshot{Action: "pay", AmountMinor: &amount}
	pay.Terms = &dealTerms{Currency: "USD"}
	options := func(ids ...string) dealCheckResult {
		var r dealCheckResult
		for _, id := range ids {
			r.Options = append(r.Options, dealOption{ID: id})
		}
		return r
	}
	for name, c := range map[string]struct {
		snap dealSnapshot
		r    dealCheckResult
		want string
	}{
		"a payment": {pay, options("hold", "proceed"),
			"Should I pay $60? Answer yes to pay, or no and I'll hold the order. I won't pay while it's on hold."},
		"a payment with no known amount": {dealSnapshot{Action: "pay"}, options("hold", "proceed"),
			"Should I make this payment? Answer yes to pay, or no and I'll hold the order. I won't pay while it's on hold."},
		"a payment that offers to call first": {pay, options("hold", "verify_contact", "proceed"),
			"Should I pay $60? Answer yes to pay, call if you want to phone +1 555 0100 yourself first, or no and I'll hold the order."},
		"another action": {dealSnapshot{Action: "commit"}, options("hold", "proceed"),
			"Should I go ahead? Answer yes, or no and I won't."},
		"no yes on a payment":      {pay, options("hold"), ""},
		"no yes on another action": {dealSnapshot{Action: "commit"}, options("hold"), ""},
		"no options at all":        {pay, options(), ""},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, closingQuestion(words, c.snap, c.r, state, cli.Ask{}))
		})
	}
}

// A card about a bank account keeps the account in the question, and a no to a
// paused payment is answered without a second question.
func TestTheClosingQuestionKeepsTheCardsAccount(t *testing.T) {
	const agreed = "GB29NWBK60161331926819"
	dealID := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+agreed+`"}`)).dealID
	in := fmt.Sprintf(payInput, `,"payment_ref":"R-1","recourse":{"rail":"bank_transfer","refundable":false}`)
	in = strings.Replace(in, `"terms":{`, `"terms":{"conditions":{"bank_account":"GB29NWBK60161331927122"},`, 1)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	require.Equal(t, "pause", check["verdict"])
	assert.Equal(t, "Should I pay $45 to the account ending 7122? Answer yes to pay, or no and I'll hold the order. I won't pay while it's on hold.",
		check["closing_question"])
	assert.Contains(t, check["approval_text"], "by bank transfer")
	assert.NotContains(t, check["approval_text"], " rail")

	// An amount only the order states is still asked about, with the account.
	in = strings.NewReplacer(`"amount_minor":4500,`, "", `"authorized_max_minor":4500`, `"authorized_max_minor":6000`,
		`"price_minor":4500`, `"price_minor":2250,"quantity":2`).Replace(in)
	noAmount := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	assert.Contains(t, noAmount["closing_question"], "Should I pay $45 to the account ending 7122?")

	// A no to the paused payment is answered, with no second question.
	held := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", noAmount["check_id"].(string),
		"--choice", "hold", "--said", "no", "--shown-card", writeJSON(t, noAmount["card"].(string)))
	assert.Equal(t, "Not paid. The order is on hold.", held["say"])
}

// After a payment is on the record, a no never says nothing was paid.
func TestAHoldAfterAPaymentClaimsNothingUnpaid(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay"}}}}
	said := approvalNarration(cli.BuiltinWording(), dealApproval{Choice: "hold", Check: "a-later-check"}, events, dealState{})
	assert.Equal(t, "OK, I've held off.", said.Say)
}
