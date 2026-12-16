package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func minorPtr(v int64) *int64 { return &v }

func diffTexts(r dealCheckResult, rule string) []string {
	var out []string
	for _, d := range r.Differences {
		if d.Rule == rule {
			out = append(out, d.Text)
		}
	}
	return out
}

// Each side of a changed term is said in its own currency and scale (#1865):
// the same integer in two currencies is two amounts.
func TestTermFieldDiffsSayEachSideInItsOwnCurrency(t *testing.T) {
	for _, tc := range []struct {
		name         string
		ref, got     dealTerms
		wantA, wantB string
	}{
		{"USD to KRW", dealTerms{Currency: "USD", PriceMinor: minorPtr(1500)}, dealTerms{Currency: "KRW", PriceMinor: minorPtr(1500)}, "15.00", "1500"},
		{"KRW to KWD", dealTerms{Currency: "KRW", PriceMinor: minorPtr(1500)}, dealTerms{Currency: "KWD", PriceMinor: minorPtr(1500)}, "1500", "1.500"},
		{"KWD to USD", dealTerms{Currency: "KWD", PriceMinor: minorPtr(1500)}, dealTerms{Currency: "USD", PriceMinor: minorPtr(1500)}, "1.500", "15.00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var price *termField
			for _, d := range termFieldDiffs(tc.ref, tc.got) {
				if d.key == "price" {
					price = &d
				}
			}
			require.NotNil(t, price, "the same integer in two currencies is a difference")
			assert.Contains(t, price.a, tc.wantA)
			assert.Contains(t, price.b, tc.wantB)
			assert.NotEqual(t, price.a, price.b)
		})
	}
	// The deposit follows the same rule: the same integer in two currencies.
	var deposit *termField
	for _, d := range termFieldDiffs(dealTerms{Currency: "KRW", DepositMinor: minorPtr(1500)}, dealTerms{Currency: "KWD", DepositMinor: minorPtr(1500)}) {
		if d.key == "deposit" {
			deposit = &d
		}
	}
	require.NotNil(t, deposit)
	assert.Contains(t, deposit.a, "1500")
	assert.Contains(t, deposit.b, "1.500")
	// A side with no currency uses the other's.
	deposit = nil
	for _, d := range termFieldDiffs(dealTerms{Currency: "KWD", DepositMinor: minorPtr(1500)}, dealTerms{DepositMinor: minorPtr(2500)}) {
		if d.key == "deposit" {
			deposit = &d
		}
	}
	require.NotNil(t, deposit)
	assert.Contains(t, deposit.a, "1.500")
	assert.Contains(t, deposit.b, "2.500")
	// Same currency, same amount: no difference.
	assert.Empty(t, termFieldDiffs(dealTerms{Currency: "KRW", PriceMinor: minorPtr(1500)}, dealTerms{Currency: "KRW", PriceMinor: minorPtr(1500)}))
}

func limitState(currency string, maxMinor, minMinor *int64) dealState {
	s := dealState{terms: dealTerms{Currency: currency}}
	s.open.Terms.Currency = currency
	s.intent.Asked.Currency = currency
	s.intent.MaxTotalMinor, s.intent.MinTotalMinor = maxMinor, minMinor
	return s
}

// The limit is said in the intent's currency and scale and the amount in the
// proposal's; across currencies the integers are not compared, and the
// changed currency is what is asked.
func TestOverLimitAndFloorUseEachAmountsOwnCurrency(t *testing.T) {
	t.Run("KRW limit, KRW amount: 0 decimals", func(t *testing.T) {
		s := limitState("KRW", minorPtr(1000), nil)
		r := evaluateDeal(s, dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500)})
		texts := diffTexts(r, "over_limit")
		require.Len(t, texts, 1)
		assert.Contains(t, texts[0], "1000")
		assert.Contains(t, texts[0], "1500")
		assert.NotContains(t, texts[0], ".")
	})
	t.Run("KWD limit, KWD amount: 3 decimals", func(t *testing.T) {
		s := limitState("KWD", minorPtr(1000), nil)
		r := evaluateDeal(s, dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500)})
		texts := diffTexts(r, "over_limit")
		require.Len(t, texts, 1)
		assert.Contains(t, texts[0], "1.000")
		assert.Contains(t, texts[0], "1.500")
	})
	t.Run("floor in KWD", func(t *testing.T) {
		s := limitState("KWD", nil, minorPtr(2000))
		r := evaluateDeal(s, dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500)})
		texts := diffTexts(r, "under_floor")
		require.Len(t, texts, 1)
		assert.Contains(t, texts[0], "2.000")
		assert.Contains(t, texts[0], "1.500")
	})
	t.Run("a KRW limit never judges a USD amount by its integer", func(t *testing.T) {
		s := limitState("KRW", minorPtr(1000), minorPtr(5000))
		r := evaluateDeal(s, dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500), Terms: &dealTerms{Currency: "USD"}})
		assert.Empty(t, diffTexts(r, "over_limit"))
		assert.Empty(t, diffTexts(r, "under_floor"))
		texts := diffTexts(r, "not_asked")
		require.NotEmpty(t, texts, "the changed currency is asked instead")
		assert.Contains(t, strings.Join(texts, " "), "KRW")
		assert.Contains(t, strings.Join(texts, " "), "USD")
		assert.Equal(t, "pause", r.Verdict)
	})
	t.Run("a deal that opened in KRW with no asked currency, USD proposed", func(t *testing.T) {
		s := limitState("KRW", minorPtr(1000), nil)
		s.intent.Asked.Currency = ""
		r := evaluateDeal(s, dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500), Terms: &dealTerms{Currency: "USD"}})
		assert.Empty(t, diffTexts(r, "over_limit"))
		assert.NotEmpty(t, diffTexts(r, "not_asked"))
	})
	t.Run("no currency anywhere keeps two decimals", func(t *testing.T) {
		s := limitState("", minorPtr(1000), nil)
		r := evaluateDeal(s, dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500)})
		texts := diffTexts(r, "over_limit")
		require.Len(t, texts, 1)
		assert.Contains(t, texts[0], "10.00")
		assert.Contains(t, texts[0], "15.00")
	})
}

func currencyCard(t *testing.T, intentCur, snapCur string, max, amount int64) cli.Ask {
	t.Helper()
	w := cli.BuiltinWording()
	state := dealState{who: dealWho{Name: "Harbor Cases", Domain: "harborcases.example"}, intent: dealIntent{Verbatim: "buy it"}, terms: dealTerms{Currency: intentCur}}
	state.open.Terms.Currency = intentCur
	state.intent.Asked.Currency = intentCur
	state.intent.MaxTotalMinor = &max
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Terms: &dealTerms{Currency: snapCur}}
	r := dealCheckResult{Verdict: "pause", Differences: diffs("first_disclosure"), Recipient: &dealRecipient{Name: "Harbor Cases", FirstTime: true},
		Options: []dealOption{{ID: "hold"}, {ID: "proceed"}}}
	labelOptions(w, &r, snap, state)
	return checkCard(w, state, snap, r, nil)
}

// The card says the limit in the intent's currency and the amount in the
// snapshot's, and never "within your limit" across two currencies.
func TestCardLimitAndAmountEachUseTheirOwnCurrency(t *testing.T) {
	card := currencyCard(t, "KWD", "KWD", 2000, 1500)
	assert.Contains(t, card.Facts, "1.500")
	assert.Contains(t, card.Facts, "within your 2")
	card = currencyCard(t, "KWD", "USD", 2000, 1500)
	assert.Contains(t, card.Facts, "15", "the amount is said in USD")
	assert.NotContains(t, card.Facts, "1.500")
	assert.NotContains(t, card.Facts, "within", "the integers of two currencies are not compared")
	card = currencyCard(t, "KRW", "KRW", 2000, 1500)
	assert.Contains(t, card.Facts, "1,500 KRW")
	assert.Contains(t, card.Facts, "2,000 KRW")
	assert.NotContains(t, card.Facts, ".00")
}

// The authorized maximum keeps the snapshot's currency, and an equal integer
// in another currency does not hide it as "the limit itself".
func TestUpToIsNotHiddenByAnEqualIntegerInAnotherCurrency(t *testing.T) {
	w := cli.BuiltinWording()
	state := limitState("KWD", minorPtr(2000), nil)
	snap := dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500), AuthorizedMaxMinor: minorPtr(2000), Terms: &dealTerms{Currency: "USD"}}
	money := func(v int64) string { return spokenMoney(v, "USD") }
	limitMoney := func(v int64) string { return spokenMoney(v, "KWD") }
	facts := cardFactsLine(w, state, snap, dealCheckResult{}, dealTerms{}, money, limitMoney, false, true, nil)
	assert.Contains(t, facts, "$20", "up to $20.00 in the snapshot's own currency")
}

// The shared copy's snapshot line says the amount in the snapshot's own
// currency, else the deal's.
func TestSharedSnapshotLineUsesTheSnapshotsCurrency(t *testing.T) {
	amount := minorPtr(1500)
	e := dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", AmountMinor: amount, Terms: &dealTerms{Currency: "KWD"}}}
	line := dealShareStepLine(e, "counterparty", dealPrivate{}, "KRW")
	assert.Contains(t, line, "1.500")
	e.Snapshot.Terms = nil
	line = dealShareStepLine(e, "counterparty", dealPrivate{}, "KRW")
	assert.Contains(t, line, "1500")
	assert.NotContains(t, line, ".")
	e.Snapshot.Terms = &dealTerms{Currency: "USD"}
	assert.Contains(t, dealShareStepLine(e, "counterparty", dealPrivate{}, "KRW"), "15.00")
}

// With only the intent naming a currency the card says the proposal at that
// currency's scale, as the check's own text does.
func TestCardAmountFallsBackToTheAskedCurrency(t *testing.T) {
	w := cli.BuiltinWording()
	state := dealState{who: dealWho{Name: "Harbor Cases"}, intent: dealIntent{Verbatim: "buy it"}}
	state.intent.Asked.Currency = "KWD"
	snap := dealSnapshot{Action: "pay", AmountMinor: minorPtr(1500)}
	r := dealCheckResult{Verdict: "pause", Differences: diffs("first_disclosure"), Options: []dealOption{{ID: "hold"}, {ID: "proceed"}}}
	labelOptions(w, &r, snap, state)
	card := checkCard(w, state, snap, r, nil)
	assert.Contains(t, card.Facts, "1.500")
	require.Len(t, card.Options, 2)
	assert.Contains(t, card.Options[1].Label, "1.500", "the button says the amount at the same scale")
	assert.Equal(t, "KWD", checkCurrency(state, snap), "the checker's findings use the same resolver")
	snap.Terms = &dealTerms{Currency: "KRW"}
	assert.Equal(t, "KRW", checkCurrency(state, snap))
}
