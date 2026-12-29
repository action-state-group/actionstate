package deal

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/engine/go/admission"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A card lifts a buyer's limit only when it shows deals, and one that shows
// none is decided as no card, not as a missed row (actionstate#3586).
func TestASellersCardLiftsOnlyWithHistory(t *testing.T) {
	raw, err := os.ReadFile(testSellerPack(t))
	require.NoError(t, err)
	pack, err := admission.Load(raw)
	require.NoError(t, err)

	now := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	card := func(lost int64, bands ...admission.BandCount) admission.Card {
		return admission.Card{State: admission.CardVerified, LatestCheckpointAt: now.Add(-time.Hour), Bands: bands,
			Disputes: &admission.Disputes{Decided: &admission.Decided{Against: lost, Of: lost}, Raised: &admission.Raised{}}}
	}
	old := func(c admission.Card) admission.Card {
		c.FirstCheckpointAt = now.AddDate(-2, 0, 0)
		return c
	}
	kept := admission.BandCount{Currency: "USD", Decade: 2, Subjects: 3}
	verdict := func(amount string, c admission.Card) string {
		return admission.Evaluate(pack, admission.Inputs{Now: now, Amount: amount, Currency: "USD", Card: c, Own: &admission.OwnHistory{}}).Verdict
	}
	for name, tc := range map[string]struct {
		card        admission.Card
		small, over string // $40 and $5,000
	}{
		"no card":                             {admission.Card{}, "GO", "LIMIT"},
		"a card that shows no deals":          {card(0, []admission.BandCount{}...), "GO", "LIMIT"},
		"an old key and no deals":             {old(card(0, []admission.BandCount{}...)), "GO", "LIMIT"},
		"two deals are too few":               {card(0, admission.BandCount{Currency: "USD", Decade: 2, Subjects: 2}), "GO", "LIMIT"},
		"three deals too small for the order": {card(0, admission.BandCount{Currency: "USD", Decade: 1, Subjects: 3}), "GO", "LIMIT"},
		"history":                             {card(0, kept), "GO", "GO"},
		"history and a lost dispute":          {card(1, kept), "LIMIT", "LIMIT"},
		"three deals of a higher class":       {card(0, admission.BandCount{Currency: "USD", Decade: 3, Subjects: 3}), "GO", "GO"},
		"three deals two classes higher":      {card(0, admission.BandCount{Currency: "USD", Decade: 4, Subjects: 3}), "GO", "GO"},
		"three deals, one in each class": {card(0, admission.BandCount{Currency: "USD", Decade: 2, Subjects: 1},
			admission.BandCount{Currency: "USD", Decade: 3, Subjects: 1}, admission.BandCount{Currency: "USD", Decade: 4, Subjects: 1}), "GO", "LIMIT"},
		"one in ten did not hold":   {card(0, admission.BandCount{Currency: "USD", Decade: 2, Subjects: 10, Adverse: 1}), "GO", "GO"},
		"one of three did not hold": {card(0, admission.BandCount{Currency: "USD", Decade: 2, Subjects: 3, Adverse: 1}), "GO", "LIMIT"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.small, verdict("40", tc.card), "$40")
			assert.Equal(t, tc.over, verdict("5000", tc.card), "$5,000")
		})
	}

	// The check also passes on a stake, but only on a pinned rail, and the
	// published pack pins none.
	assert.Empty(t, pack.TrustRoots.Rails)
	staked := admission.Evaluate(pack, admission.Inputs{Now: now, Amount: "5000", Currency: "USD", Card: card(0, []admission.BandCount{}...), Own: &admission.OwnHistory{},
		Stake: &admission.Stake{Amount: "5000", Currency: "USD", Rail: admission.RailPin{}}})
	assert.Equal(t, "LIMIT", staked.Verdict, "an empty card with a stake does not lift")

	// The top of the lift: $9,999 on history, never $10,000.
	assert.Equal(t, "GO", verdict("9999", card(0, kept)))
	assert.Equal(t, "LIMIT", verdict("10000", card(0, admission.BandCount{Currency: "USD", Decade: 3, Subjects: 3})))
}

// A verified card with no history did not fail the rules, so its buyer can
// still be admitted as one who shows none; the approval page says so.
func TestACardWithNoHistoryIsNotRememberedAsFailed(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSaleAt(t, 500000)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
	s.sellerWith(t, pack, c)
	page := dealRun(t, "pack", "approve", "--pack", pack, "--show-card")["card"].(string)
	assert.Contains(t, page, "A card lifts the limit only when it shows history. A card that shows none counts as no card.")
	assert.Contains(t, page, "An order of 5,000 USD needs 3 deals that are all from 100 to 999 USD, or all in one higher class, such as 1,000 to 9,999 USD.")
	// The ceiling named is the shop's own amount.
	assert.Contains(t, page, "A card never lifts an order of $10,000 or more.")
	own := dealRun(t, "pack", "approve", "--pack", pack, "--show-card", "--under-no-card", "100", "--under-card", "1000")["card"].(string)
	assert.Contains(t, own, "A card never lifts an order of $1,000 or more.")
	assert.NotContains(t, own, "An order of 5,000 USD", "no card can allow that order under these amounts")
	approveSelling(t, pack)

	res, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrRefused, "$5,000 on a card with no history: %v", res)
	assert.Equal(t, "LIMIT", res["verdict"])
	assert.Equal(t, servedCardVerified, cardStateOf(res), "%v", res["card"])
	s.seller.act(t)
	withSession(t, func(session *dealSession) {
		events, err := session.v1StoredEvents(t.Context(), s.dealID)
		require.NoError(t, err)
		seen := 0
		for _, e := range events {
			if ev := e.Event.Admission; e.Event.Kind == "admission" && ev != nil && ev.Card != nil {
				seen++
				_, others, err := cardRowsFailed(ev)
				require.NoError(t, err)
				assert.False(t, others, "the history row is recorded, not failed")
			}
		}
		assert.Positive(t, seen, "the decision on the card was stored")
	})
}

// The deals on a served card reach the evaluator: they are read off the card
// and written into the input the rules decide on.
func TestAServedCardsDealsReachTheRules(t *testing.T) {
	h := bothAgreed(t)
	served := cardServedBy(t, h, "standard_history/7")
	raw, err := os.ReadFile(served.answer)
	require.NoError(t, err)
	card, sound, err := checkServedCard(raw)
	require.NoError(t, err)
	require.True(t, sound, card.Reason)
	require.NotNil(t, card.bands, "the card's bands are read, empty for a card with no priced deal")

	// The same card, showing three kept deals of $100 or more.
	card.State, card.bands = servedCardVerified, []admission.BandCount{{Currency: "USD", Decade: 2, Subjects: 3}}
	card.disputes = &admission.Disputes{Decided: &admission.Decided{}, Raised: &admission.Raised{}}
	card.witnessedTime = *served.now
	input, err := json.Marshal(map[string]any{"now": served.now.Format(time.RFC3339), "amount": "5000", "currency": "USD", "card": card.wire()})
	require.NoError(t, err)
	in, err := admission.DecodeInputs(input)
	require.NoError(t, err)
	require.Len(t, in.Card.Bands, 1)
}

// An order refused over the no-card amount on a card with no history is
// decided again as no card, at the amounts then in force.
func TestACardWithNoHistoryNeedNotBeShownAgain(t *testing.T) {
	pack := testSellerPack(t)
	s := newSellerSaleAt(t, 500000)
	c := cardServedBy(t, &handshakeV1{seller: s.buyer}, "standard_history/7")
	s.sellerWith(t, pack, c)
	keys := pinApprover(t)
	approve := func(amounts ...string) {
		t.Helper()
		args := append([]string{"--profile", "deal", "deal", "pack", "approve", "--pack", pack}, amounts...)
		out, err := invoke(t, "", args...)
		require.ErrorIs(t, err, evidencecli.ErrPaused, out)
		caps := checkLogCapsules(t)
		answer := caps[len(caps)-1]
		out, err = invoke(t, "", append(args, "--approval", humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow"))...)
		require.NoError(t, err, out)
	}
	approve()
	res, err := admitSale(t, s.dealID, pack, "--card", c.answer, "--card-anchor", c.anchor)
	require.ErrorIs(t, err, evidencecli.ErrRefused, "$5,000 is over the no-card amount: %v", res)

	dealRun(t, "pack", "withdraw", "--pack", pack)
	approve("--under-missed", "10", "--under-no-card", "10000", "--under-card", "100000")
	res, err = admitSale(t, s.dealID, pack)
	require.NoError(t, err, "%v", res)
	assert.Equal(t, "GO", res["verdict"])
}
