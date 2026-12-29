package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

const (
	repeatHereSaid    = "I already sent this seller"
	firstDealingWords = "first time dealing with this seller"
)

// The same amount twice in one deal (actionstate#3898): the card says this
// deal already sent it, first, and claims no first dealing.
func TestARepeatInThisDealIsSaidFirst(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 100000)
	first := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	assert.NotContains(t, first["card"], repeatHereSaid)

	// Checked and never sent: not a payment made.
	noted := everydayPayCheck(t, h.dealID, 6000, strings.Repeat("cd", 32))
	assert.NotContains(t, noted["card"], repeatHereSaid)
	assert.NotContains(t, noted["card"], "another deal went through")

	payOn(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	again := everydayPayCheck(t, h.dealID, 6000, strings.Repeat("cd", 32))
	card := again["card"].(string)
	assert.Contains(t, card, repeatHereSaid+" $60")
	assert.Contains(t, card, "in this deal, and I can't tell if this is the same thing again")
	assert.NotContains(t, card, firstDealingWords)
	assert.NotContains(t, card, "another deal went through")
	assert.Less(t, strings.Index(card, repeatHereSaid), strings.Index(card, "Your rules ask for your OK"), card)
}

func TestPaidInThisDealIsTheSamePayeeAndAmount(t *testing.T) {
	amount := func(v int64) *int64 { return &v }
	shop := dealWho{Name: "Shop", Domain: "shop.example"}
	state := dealState{who: shop, open: dealOpen{Who: shop}}
	sent := func(a *int64) []sealedEvent {
		return []sealedEvent{{Event: dealEvent{Kind: "act", At: "2026-01-02T03:04:05Z", Act: &dealAct{Action: "pay", AmountMinor: a, Currency: "USD"}}}}
	}
	for name, c := range map[string]struct {
		who    *dealWho
		events []sealedEvent
		toThem bool
		same   bool
	}{
		"the same":            {nil, sent(amount(3000)), true, true},
		"another amount":      {nil, sent(amount(100)), true, false},
		"a failed send":       {nil, sent(nil), false, false},
		"nothing sent":        {nil, nil, false, false},
		"another payee":       {&dealWho{Name: "Other", Domain: "other.example"}, sent(amount(3000)), false, false},
		"another destination": {&dealWho{Payee: "acct-2"}, sent(amount(3000)), true, false},
	} {
		toThem, at := paidInThisDeal(state, dealSnapshot{Action: "pay", AmountMinor: amount(3000), Who: c.who}, "USD", c.events)
		assert.Equal(t, c.toThem, toThem, name)
		assert.Equal(t, c.same, at != "", name)
	}
}

// The same seller at a changed account: no first dealing, and no claim that
// this account was sent anything.
func TestAChangedAccountIsNoFirstDealingAndNoRepeatHere(t *testing.T) {
	w := cli.BuiltinWording()
	r := dealCheckResult{Differences: diffs("rules_escalate"), Recipient: &dealRecipient{FirstTime: true}, Rules: &dealRules{}}
	pay := dealSnapshot{Action: "pay"}
	assert.Contains(t, cardWhy(w, r, pay, cardFacts{}), firstDealingWords)
	assert.Equal(t, []string{"your rules ask for your OK on this"}, cardWhy(w, r, pay, cardFacts{paidHere: true}))
}

func TestPaidInThisDealReadsNameAloneAndDealCurrency(t *testing.T) {
	amount := func(v int64) *int64 { return &v }
	shop := dealWho{Name: "Shop", Payee: "acct-1"}
	state := dealState{who: shop, open: dealOpen{Who: shop, Terms: dealTerms{Currency: "USD"}}}
	events := []sealedEvent{
		{Event: dealEvent{Kind: "open", Open: &state.open}},
		{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: amount(3000)}}},
	}
	toThem, at := paidInThisDeal(state, dealSnapshot{Action: "pay", AmountMinor: amount(3000), Who: &dealWho{Payee: "acct-2"}}, "USD", events)
	assert.True(t, toThem, "the same name at another account")
	assert.Empty(t, at)
	events[1].Event.At = "2026-01-02T03:04:05Z"
	toThem, at = paidInThisDeal(state, dealSnapshot{Action: "pay", AmountMinor: amount(3000)}, "USD", events)
	assert.True(t, toThem)
	assert.NotEmpty(t, at, "an act with no currency is in the deal's")
	_, at = paidInThisDeal(state, dealSnapshot{Action: "pay", AmountMinor: amount(3000)}, "EUR", events)
	assert.Empty(t, at, "it is sealed in the deal's currency, not the check's")
	bare := state
	bare.open.Terms.Currency = ""
	_, at = paidInThisDeal(bare, dealSnapshot{Action: "pay", AmountMinor: amount(3000)}, "USD", []sealedEvent{{Event: dealEvent{Kind: "open", Open: &bare.open}}, events[1]})
	assert.Empty(t, at, "a payment sealed with no currency is claimed in none")
	_, at = paidInThisDeal(state, dealSnapshot{Action: "pay", AmountMinor: amount(3000), Who: &dealWho{Payee: "ACCT-1"}}, "USD", events)
	assert.NotEmpty(t, at, "the same payee written another way")
}

func TestTheRepeatHereLineStandsAheadOfAPrependedWarning(t *testing.T) {
	assert.Equal(t, []string{"sent", "moved", "asked"}, firstReason([]string{"moved", "sent", "asked"}, "sent"))
	assert.Equal(t, []string{"moved"}, firstReason([]string{"moved"}, ""))
}

// Another deal that just paid the same seller the same amount is said, in the
// reason the pinned engine gives (actionstate#4019). The engine's words are
// matched: this fails when they change.
func TestTheSameAmountPaidInAnotherDealIsSaid(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 100000)
	payOn(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, v1LnHash))
	other := againWith(t, h)
	got := everydayPayCheck(t, other.dealID, 6000, strings.Repeat("cd", 32))
	assert.Contains(t, differenceTexts(got), "same amount to the same payee", "the engine's words, which the card matches")
	card := got["card"].(string)
	assert.Contains(t, card, "another deal went through recently, and I can't tell if this is the same thing again")
	assert.NotContains(t, card, repeatHereSaid)
}

// Another deal keeps its own words, and a match with this deal's payment
// says that instead.
func TestTheRepeatLineFollowsWhichDealPaid(t *testing.T) {
	w := cli.BuiltinWording()
	rules := &dealRules{Findings: []dealRulesFinding{{Check: "dedupe/x", Verdict: "fail", Reason: "a payment of the same amount to the same payee was recorded inside the window"}}}
	r := dealCheckResult{Differences: diffs("rules_escalate"), Rules: rules}
	assert.True(t, repeatsSameAmount(r))
	const another = "another deal went through recently, and I can't tell if this is the same thing again"
	assert.Contains(t, cardWhy(w, r, dealSnapshot{Action: "pay"}, cardFacts{}), another)
	// Any act of the amount here, a reservation too, and no other deal is claimed.
	assert.NotContains(t, cardWhy(w, r, dealSnapshot{Action: "pay"}, cardFacts{amountActedHere: true}), another)
	var owed []string
	cardWhy(w, r, dealSnapshot{Action: "pay"}, cardFacts{owed: &owed})
	assert.Contains(t, owed, another, "the line about a moved website does not cut it")
	amount := int64(3000)
	held := []sealedEvent{
		{Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Who: &dealWho{Payee: "acct-1"}}}, CapsuleID: "s1"},
		{Event: dealEvent{Kind: "check", Check: &dealCheckResult{Snapshot: "s1"}}, CapsuleID: "c1"},
		{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "commit", AmountMinor: &amount, AuthorizedBy: "c1"}}},
	}
	acted := func(dealType, payee string) bool {
		state := dealState{open: dealOpen{Type: dealType}}
		return actedInThisDeal(state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Payee: payee, Email: "new@shop.example"}}, "", held)
	}
	assert.True(t, acted("purchase", "ACCT-1"), "an order commits to paying; a new email changes no target")
	assert.False(t, acted("rental", "acct-1"), "a lease signed is no payment")
	assert.False(t, acted("purchase", "acct-2"), "another account")
	deny := dealCheckResult{Differences: diffs("rules_deny", "rules_escalate"), Rules: rules}
	assert.Equal(t, []string{"your rules don't allow this"}, cardWhy(w, deny, dealSnapshot{Action: "pay"}, cardFacts{repeatHere: "x"}))
}
