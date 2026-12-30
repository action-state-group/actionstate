package deal

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every share card that says it will ask again before paying is kept, not only
// the first: the next pay check asks until that ask has its yes
// (actionstate#4318).
func TestEveryPromiseToAskBeforePayingIsKept(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"marketplace",
		"intent":{"verbatim":"buy the bike for $120","allowed":["pay","share_contact"]},
		"who":{"name":"`+sellerName+`","phone":"`+sellerPhone+`"},
		"terms":{"item":"bike","price_minor":12000,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	check := func(in string) map[string]any {
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	}
	answer := func(c map[string]any, choice, said string) {
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", c["check_id"].(string), "--choice", choice, "--said", said)
	}
	share := func(class string) {
		c := check(`{"action":"share_contact","disclosing_to":"counterparty","disclosing":["` + class + `"]}`)
		require.Equal(t, "pause", c["verdict"], "%v", c)
		assert.Contains(t, c["card"], "ask you again before paying")
		answer(c, "proceed", "yes")
	}
	pay := func() map[string]any {
		return check(`{"action":"pay","amount_minor":12000,"authorized_max_minor":12000}`)
	}
	share("phone")
	first := pay()
	require.Equal(t, "pause", first["verdict"], "%v", first)
	answer(first, "proceed", "yes")
	require.Equal(t, "pass", pay()["verdict"], "that promise is kept")

	share("email")
	second := pay()
	require.Equal(t, "pause", second["verdict"], "the second card promised to ask again: %v", second)
	assert.Contains(t, second["card"], "I said I'd check with you before paying")
	answer(second, "hold", "not yet")
	third := pay()
	require.Equal(t, "pause", third["verdict"], "a hold keeps no promise: %v", third)
	answer(third, "proceed", "yes")
	assert.Equal(t, "pass", pay()["verdict"])
	share("address")
	old := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":12000}`))
	assert.Equal(t, true, old["unchecked"], "the pass before the last card does not cover the payment: %v", old)
}

// The same at send time, on x-deal-v1: a pay check made before the share card
// cannot send the payment; a new check asks, and its yes sends it.
func TestASendIsNotMadeOnACheckOlderThanAPromise(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	pinAdapter(t, checkerPrints("allow", ""), checkerPrints("allow", ""), nil)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 50 dollars","max_total_minor":5000,"allowed":["pay","share_contact"]}`), "--opening", writeJSON(t, v1Opening))
	ref := 0
	pay := func() map[string]any {
		ref++
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat(fmt.Sprintf("a%d", ref), 32)+`"`)))
	}
	send := func(c map[string]any, n int) (string, error) {
		return invoke(t, "", "--profile", "deal", "deal", "settle", "--deal", h.dealID, "--sent", "--check", c["check_id"].(string), "--payment-ref-type", "ln.payment_hash")
	}
	before := pay()
	require.Equal(t, "pass", before["verdict"], "%v", before)
	share := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["phone"]}`))
	require.Equal(t, "pause", share["verdict"], "%v", share)
	assert.Contains(t, share["card"], "ask you again before paying")
	dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", share["check_id"].(string), "--choice", "proceed", "--shown-card", writeJSON(t, share["card"].(string)), "--said", "yes")
	out, err := send(before, 1)
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "asked again before paying")

	asked := pay()
	require.Equal(t, "pause", asked["verdict"], "%v", asked)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", asked["check_id"].(string), "--choice", "proceed", "--shown-card", writeJSON(t, asked["card"].(string)), "--said", "yes, pay")
	out, err = send(before, 1)
	require.Error(t, err, "a later yes does not revive the older check: %s", out)
	out, err = send(asked, 2)
	require.NoError(t, err, out)
}

// In typed records an ask is answered only by the user: an answer of anyone
// else keeps no promise.
func TestOnlyTheUsersAnswerKeepsAPromiseInTypedRecords(t *testing.T) {
	events := func(approver string) []sealedEvent {
		return []sealedEvent{
			{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{Type: "purchase", Records: recordsTyped, Intent: dealIntent{Allowed: []string{"pay"}}}}},
			{CapsuleID: "share", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause"}}},
			{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pause", Differences: []dealDifference{{Rule: "promised_ask"}}}}},
			{CapsuleID: "yes", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "pay", Approver: approver, Proceed: true}}},
		}
	}
	assert.False(t, promiseOwed(events("user")))
	assert.True(t, promiseOwed(events("agent_card")))
}

// A share card after a payment makes no promise, so a payment check made
// before it still counts.
func TestAShareAfterPayingPromisesNothing(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{Type: "purchase", Intent: dealIntent{Allowed: []string{"pay"}}}}},
		{CapsuleID: "paid", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay"}}},
		{CapsuleID: "share", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause"}}},
	}
	assert.False(t, promisedAfter(events, -1))
	assert.True(t, promisedAfter([]sealedEvent{events[0], events[2]}, -1))
}

// A pay check an older build passed while a promise was owed does not send.
func TestAnOlderBuildsPassDoesNotStandForAPromise(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{Type: "purchase", Intent: dealIntent{Allowed: []string{"pay"}}}}},
		{CapsuleID: "share", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause"}}},
		{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pass"}}},
	}
	assert.True(t, promiseUnasked(events, 2))
	events[2].Event.Check = &dealCheckResult{Action: "pay", Verdict: "pause", Differences: []dealDifference{{Rule: "promised_ask"}}}
	assert.False(t, promiseUnasked(events, 2))
}

// The older check's refusal takes nothing from a no, and no promise is owed
// once paying is no longer asked for.
func TestAPromiseDoesNotHideANoOrOutliveTheRequest(t *testing.T) {
	share := sealedEvent{CapsuleID: "share", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause"}}}
	open := func(allowed ...string) sealedEvent {
		return sealedEvent{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{Type: "purchase", Intent: dealIntent{Allowed: allowed}}}}
	}
	pass := sealedEvent{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pass"}}}
	narrowed := sealedEvent{CapsuleID: "intent", Event: dealEvent{Kind: "intent", Intent: &dealIntent{Verbatim: "only give them my number", Allowed: []string{"share_contact"}}}}
	assert.True(t, promiseUnasked([]sealedEvent{open("pay", "share_contact"), share, pass}, 2))
	assert.False(t, promiseUnasked([]sealedEvent{open("pay", "share_contact"), share, narrowed, pass}, 3))
	held := []sealedEvent{open("pay"),
		{CapsuleID: "snap", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay"}}},
		{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pause", Snapshot: "snap"}}},
		{CapsuleID: "no", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "pay", Choice: "hold"}}},
		share}
	_, _, rule := authorizeAct(held, dealAct{Action: "pay"}, time.Time{})
	assert.Equal(t, "answer_was_not_proceed", rule)
}

// An answer sealed as not applied (given on a card that had gone stale)
// authorizes no payment.
func TestAYesThatWasNotAppliedAuthorizesNothing(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{Type: "purchase", Intent: dealIntent{Allowed: []string{"pay"}}}}},
		{CapsuleID: "snap", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay"}}},
		{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pause", Snapshot: "snap"}}},
		{CapsuleID: "late", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "pay", Choice: "proceed", Approver: "user", Proceed: true, Reason: "the limit changed"}}},
	}
	by, _, rule := authorizeAct(events, dealAct{Action: "pay"}, time.Time{})
	assert.Empty(t, by)
	assert.Equal(t, "no_sealed_approval", rule)
}
