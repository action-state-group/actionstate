package deal

import (
	"slices"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A check that states no item is about the deal's item as it stands, a later
// change included (#3628).
func TestACheckAfterAChangeOfItemReadsTheChangedItem(t *testing.T) {
	open := sealedEvent{Event: dealEvent{Kind: "open", Open: &dealOpen{Type: "purchase", Terms: dealTerms{Item: "lamp"}}}}
	change := sealedEvent{Event: dealEvent{Kind: "change", Change: &dealChange{Terms: &dealTerms{Item: "chair"}}}}
	check := sealedEvent{CapsuleID: "c", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay"}}}
	got := agentEffortOf("c", []sealedEvent{open, moved(moveRecommended, "lamp"), change, check})
	assert.False(t, got.RecommendedBought)
}

// A return is no purchase.
func TestAReturnIsNoSecondPurchase(t *testing.T) {
	events := []sealedEvent{dealOpened("purchase"), paidCheck(), actedOn("pay")}
	ev, err := v1ActEvent(xdealv1.Record{Body: &xdealv1.PerformBody{Act: "return_unused"}}, nil, events)
	require.NoError(t, err)
	_, unchecked := purchases(append(events, sealedEvent{Event: ev}))
	assert.False(t, unchecked, "%+v", ev.Act)
}

// A second payment that failed bought nothing: the purchase that went through
// keeps its answer.
func TestAFailedSecondPaymentDoesNotFailTheDeal(t *testing.T) {
	check := func(id, effort string) sealedEvent {
		se := ranRules(id, "pass", "d", answeredRule(effortRuleID, effort))
		se.Event.Check.Action = "pay"
		return se
	}
	events := []sealedEvent{dealOpened("purchase"), check("noted", "pass"), actedOn("pay"),
		check("bare", "fail"), allowedCheck("bare"), failedPay(t)}
	assert.Equal(t, "pass noted", answersOf(v1CodeChecksOf(events, false))[effortRuleID])
}

func yes(id, check string) sealedEvent {
	se := allowedCheck(check)
	se.CapsuleID = id
	return se
}

// A return that cites another check leaves the latest commit check in place.
func TestAReturnExcludesOnlyTheCheckItCites(t *testing.T) {
	events := []sealedEvent{dealOpened("purchase"), yes("yes-other", "other")}
	assert.Equal(t, "other", returnCheck(events, dealAct{Action: "commit", Description: xdealv1.ActReturnUsed, AuthorizedBy: "yes-other"}))
	assert.Empty(t, returnCheck(events, dealAct{Action: "commit", Description: xdealv1.ActReturnUsed}))
}

// A return made after its own check leaves the purchase's answer as it was.
func TestAReturnsCheckDoesNotFailThePurchase(t *testing.T) {
	check := func(id, action, effort string) sealedEvent {
		se := ranRules(id, "pass", "d", answeredRule(effortRuleID, effort))
		se.Event.Check.Action = action
		return se
	}
	events := []sealedEvent{dealOpened("purchase"), check("noted", "pay", "pass"), actedOn("pay"),
		check("back", "commit", "fail"), yes("yes-back", "back")}
	ev, err := v1ActEvent(xdealv1.Record{Body: &xdealv1.PerformBody{Act: xdealv1.ActReturnUnused}}, nil, events)
	require.NoError(t, err)
	// Without a check the latest commit check is not the return's.
	assert.Equal(t, "fail back", answersOf(v1CodeChecksOf(append(slices.Clone(events), sealedEvent{Event: ev}), false))[effortRuleID])
	ev.Act.AuthorizedBy = "yes-back" // the approval of the check the return cites
	events = append(events, sealedEvent{Event: ev})
	assert.Equal(t, "pass noted", answersOf(v1CodeChecksOf(events, false))[effortRuleID])
	// Nor does that check stand before a later purchase.
	_, unchecked := purchases(append(events, actedOn("commit")))
	assert.True(t, unchecked)
}

// The return's check does not replace the purchase's earlier failing one.
func TestAReturnsCheckReplacesNoPurchaseCheck(t *testing.T) {
	check := func(id, action, effort string) sealedEvent {
		se := ranRules(id, "pass", "d", answeredRule(effortRuleID, effort))
		se.Event.Check.Action = action
		return se
	}
	events := []sealedEvent{dealOpened("purchase"), check("order", "commit", "fail"), allowedCheck("order"),
		check("noted", "pay", "pass"), actedOn("pay"), check("back", "commit", "pass"), yes("yes-back", "back")}
	ev, err := v1ActEvent(xdealv1.Record{Body: &xdealv1.PerformBody{Act: xdealv1.ActReturnUnused}}, nil, events)
	require.NoError(t, err)
	ev.Act.AuthorizedBy = "yes-back"
	got := answersOf(v1CodeChecksOf(append(events, sealedEvent{Event: ev}), false))
	assert.Equal(t, "fail order", got[effortRuleID])
}
