package deal

import (
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A deal that opened in KRW with a ceiling of 1500, as events to fold.
func krwCeilingDeal(limit int64) []sealedEvent {
	return []sealedEvent{{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{
		Intent: dealIntent{PartyRole: dealRoleBuyer, MaxTotalMinor: &limit},
		Terms:  dealTerms{Currency: "KRW"}}}}}
}

func currencyNote(id, journey, currency string, limit *int64) sealedEvent {
	return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "intent", Journey: journey, Intent: &dealIntent{
		Verbatim: "in " + currency, Asked: dealTerms{Currency: currency}, MaxTotalMinor: limit}}}
}

// Case 1 (#1872): a note that changes the asked currency waits whole for the
// user's confirmation: the asked currency and the bound stay as they were,
// and the proposal never carries the old integer over.
func TestANoteChangingTheCurrencyWaitsForConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		from, to   string
		wantBefore string
	}{{"KRW to KWD", "KRW", "KWD", "1,500 KRW"}, {"KWD to KRW", "KWD", "KRW", "1.500 KWD"}} {
		t.Run(tc.name, func(t *testing.T) {
			events := krwCeilingDeal(1500)
			events[0].Event.Open.Terms.Currency = tc.from
			events = append(events, currencyNote("n1", dealJourneyVersion, tc.to, nil))
			state, err := foldDeal(events)
			require.NoError(t, err)
			assert.Equal(t, tc.from, state.boundCurrency(), "the asked currency stays until confirmed")
			assert.Equal(t, tc.from, state.intent.Asked.Currency+tc.from[len(state.intent.Asked.Currency):])
			require.NotNil(t, state.intent.MaxTotalMinor)
			assert.EqualValues(t, 1500, *state.intent.MaxTotalMinor)

			note := gatedNote(*events[1].Event.Intent, dealJourneyVersion)
			proposed, more := proposedLimits(state.limits(), note)
			assert.True(t, more)
			assert.Equal(t, tc.to, proposed.Currency)
			assert.Nil(t, proposed.MaxTotalMinor, "the old integer is never the proposed amount")

			// The card says the limit in its own currency and asks for the new one.
			w := cli.BuiltinWording()
			card := intentAsk(w, state.limits(), proposed, "")
			assert.Contains(t, card.Say, tc.wantBefore)
			assert.Contains(t, card.Say, tc.to)
			assert.NotContains(t, card.Say, "raise your limit")

			// Confirming it before the user gives the limit in the new currency is refused.
			events[1].Event.Intent.Why = ""
			confirm := &dealApproval{Check: "n1", Choice: "confirm_limits", Said: "yes"}
			err = judgeLimitsConfirmation(events, 1, confirm)
			require.Error(t, err)
			assert.Contains(t, cli.SafeError(err), "in another currency")
		})
	}
}

// The same integer restated in the new currency is still a change: it is
// proposed, not applied, and confirming applies the currency with the limit.
func TestARestatedBoundInAnotherCurrencyIsAProposalThenApplies(t *testing.T) {
	events := krwCeilingDeal(1500)
	events = append(events, currencyNote("n1", dealJourneyVersion, "KWD", minorPtr(1500)))
	state, err := foldDeal(events)
	require.NoError(t, err)
	assert.Equal(t, "KRW", state.boundCurrency())
	assert.EqualValues(t, 1500, *state.intent.MaxTotalMinor)

	confirm := &dealApproval{Check: "n1", Choice: "confirm_limits", Said: "yes, 1.5 KWD"}
	require.NoError(t, judgeLimitsConfirmation(events, 1, confirm))
	require.NotNil(t, confirm.Limits)
	assert.True(t, confirm.Proceed)
	events = append(events, sealedEvent{CapsuleID: "a1", Event: dealEvent{Kind: "approval", Approval: confirm}})
	state, err = foldDeal(events)
	require.NoError(t, err)
	assert.Equal(t, "KWD", state.boundCurrency())
	assert.EqualValues(t, 1500, *state.intent.MaxTotalMinor)
	// The confirm line says the limit in the new currency though the integer
	// is the same.
	line := confirmedLimitsLine(cli.BuiltinWording(), confirm.Limits, "KRW", "KWD")
	assert.Contains(t, line.Say, "1.500 KWD")
}

// A note sealed before the change (journey version 1) rebuilds as it did.
func TestAnOldCurrencyChangingNoteRebuildsAsItWas(t *testing.T) {
	events := append(krwCeilingDeal(1500), currencyNote("n1", "1", "KWD", nil))
	state, err := foldDeal(events)
	require.NoError(t, err)
	assert.Equal(t, "KWD", state.intent.Asked.Currency)
	_, more := proposedLimits(state.limits(), gatedNote(*events[1].Event.Intent, "1"))
	assert.False(t, more)
}

// A deal with no bound has nothing to misread: the currency just changes.
func TestACurrencyChangeWithNoBoundApplies(t *testing.T) {
	events := krwCeilingDeal(1500)
	events[0].Event.Open.Intent.MaxTotalMinor = nil
	events = append(events, currencyNote("n1", dealJourneyVersion, "KWD", nil))
	state, err := foldDeal(events)
	require.NoError(t, err)
	assert.Equal(t, "KWD", state.boundCurrency())
}

// Case 2: an amount is said in its own currency; a within-limit is said only
// when the paid amount and the limit are in one.
func TestReceiptSaysWithinLimitOnlyInTheLimitsCurrency(t *testing.T) {
	paid := int64(1500)
	for _, tc := range []struct {
		currency string
		asked    string // the currency the limit was set in; "" is the deal's
		within   bool
	}{{"KRW", "", true}, {"KWD", "", false}, {"KRW", "KWD", false}} {
		events := krwCeilingDeal(1500)
		events[0].Event.Open.Intent.Asked.Currency = tc.asked
		events[0].Event.Open.Terms.Item = "sticker"
		events = append(events, sealedEvent{CapsuleID: "p", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: &paid, Currency: tc.currency}}})
		w := cli.BuiltinWording()
		lines := receiptLines(w, events)
		require.NotEmpty(t, lines)
		got := lines[0]
		if tc.within {
			assert.Contains(t, got, w.Line("say.receipt.done.within", cli.V{"item": "sticker", "amount": spokenMoney(1500, "KRW"), "limit": limitPhrase(spokenMoney(1500, "KRW"), perOrderKind)}))
		} else {
			assert.Contains(t, got, spokenMoney(1500, tc.currency))
			assert.NotContains(t, got, "within", "the limit is not compared across currencies")
		}
	}
}

// Case 3: when the user's limit is the approval basis, it is read in the
// currency it was set in, so a KWD limit of 1500 does not match a KRW charge
// of 1500.
func TestMerchantLimitBasisIsInTheLimitsCurrency(t *testing.T) {
	events := krwCeilingDeal(1500)
	events[0].Event.Open.Intent.Asked.Currency = "KWD"
	state, err := foldDeal(events)
	require.NoError(t, err)
	amount, currency, basis, _, limit := approvedAmount(events, state)
	require.NotNil(t, amount)
	assert.EqualValues(t, 1500, *amount)
	assert.Equal(t, "KWD", currency, "the limit was set in KWD, the deal's agreed currency is KRW")
	assert.Equal(t, dealBasisYourLimit, basis)
	assert.True(t, limit)
}

// Case 4: the amounts a copy shows exempt a bound only in the same currency,
// and a bound is read at its own currency's decimals.
func TestShareProtectionReadsEachBoundInItsOwnCurrency(t *testing.T) {
	floor := int64(1500)
	events := []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{
		Intent: dealIntent{PartyRole: dealRoleSeller, MinTotalMinor: &floor, Asked: dealTerms{Currency: "KWD"}},
		Terms:  dealTerms{Currency: "KRW", PriceMinor: &floor}}}}}
	// The opening KRW price of 1500 shows 1500 KRW; it exempts nothing in KWD.
	shown := dealShownAmounts(events)
	assert.True(t, shown[amountIn("KRW", 1500)])
	assert.False(t, shown[amountIn("KWD", 1500)])
	for _, text := range []string{"my lowest is 1.500 KWD", "lowest I'll take is KWD 1.5"} {
		assert.ErrorContains(t, dealCeilingGate([]byte(text), events, dealprofile.AudienceCounterparty), "lowest price", text)
	}
	// A bound set in the deal's own currency after a change is read there.
	later := append(events, sealedEvent{Event: dealEvent{Kind: "intent", Intent: &dealIntent{Asked: dealTerms{Currency: "USD"}, MinTotalMinor: minorPtr(2500)}}})
	assert.ErrorContains(t, dealCeilingGate([]byte("lowest I'll take is $25.00"), later, dealprofile.AudienceCounterparty), "lowest price")
}

// The journey says an agent payment is within the limit only when the payment
// and the limit are in one currency.
func TestJourneyWithinLimitNeedsTheLimitsCurrency(t *testing.T) {
	paid := int64(1500)
	for _, tc := range []struct {
		asked, paidIn string
		within        bool
	}{{"", "KRW", true}, {"KWD", "KRW", false}, {"KRW", "KWD", false}} {
		events := krwCeilingDeal(1500)
		events[0].Event.Open.Intent.Asked.Currency = tc.asked
		events = append(events, sealedEvent{CapsuleID: "p", Event: dealEvent{Kind: "act", Journey: dealJourneyVersion, Act: &dealAct{Action: "pay", AmountMinor: &paid, Currency: tc.paidIn}}})
		var key string
		for _, step := range dealJourney(events, cli.BuiltinWording()) {
			if step.Step == "p" {
				key = step.Key
			}
		}
		if tc.within {
			assert.Equal(t, "journey.agent.act.pay.within", key, "%+v", tc)
		} else {
			assert.Equal(t, "journey.agent.act.pay", key, "%+v", tc)
		}
	}
}

// The whole path through the CLI: a note that changes the currency is sealed
// as a proposal, a bare confirm is refused, the user's answer in the new
// currency is a proposal too, and its confirmation applies both together; the
// chain re-derives at each step.
func TestACurrencyChangeIsConfirmedThroughTheCLI(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"buy a sticker for at most 1500 won","max_total_minor":1500,"asked":{"currency":"KRW"},"allowed":["pay","commit","cancel"]},
		"who":{"name":"Sticker Marketplace","domain":"stickers.example"},
		"terms":{"item":"otter sticker","price_minor":1200,"currency":"KRW"},
		"recourse":{"rail":"card","refundable":true}}`)
	note := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"make it dinars","asked":{"currency":"KWD"}}`))
	assert.NotNil(t, note["proposed"], "a change of currency while a limit stands is a proposal")

	state, err := foldDeal(chainSteps(t, id))
	require.NoError(t, err)
	assert.Equal(t, "KRW", state.boundCurrency(), "nothing applied before the confirmation")

	_, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "approval", "--check", note["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes dinars")
	require.Error(t, err)
	assert.Contains(t, cli.SafeError(err), "in another currency")

	again := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"the limit is 1.5 dinars","asked":{"currency":"KWD"},"max_total_minor":1500}`))
	require.NotNil(t, again["proposed"])
	dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", again["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes, 1.5 dinars")
	state, err = foldDeal(chainSteps(t, id))
	require.NoError(t, err)
	assert.Equal(t, "KWD", state.boundCurrency())
	assert.EqualValues(t, 1500, *state.intent.MaxTotalMinor)
}
