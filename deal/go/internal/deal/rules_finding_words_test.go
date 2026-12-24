package deal

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A check's output says each finding of the user's rules in the card's words
// (evidencebook#1241), so a host prints them instead of wording the finding
// again: a spending limit as the card says it, a failed price row with its
// amounts in the card's money form, any other finding as the checker said it.
func TestEachFindingIsSaidInTheCardsWords(t *testing.T) {
	const priceRule = `your rule "The price was the price offered" did not hold`
	priceRuleJSON := strings.ReplaceAll(priceRule, `"`, `\"`)
	for _, c := range []struct {
		name     string
		kind     string
		currency string
		finding  string
		words    string
	}{
		{"a 7-day cap", "", "BTC", `{"id":"r05-spending-limits#7d","check":"caps/5.1.0","verdict":"fail","reason":"over the limit you set","limit":3000,"value":3500}`, "over your 3,000 msat 7-day limit: 3,500 msat in 7 days with this order"},
		{"a 7-day cap of whole sats only", "", "BTC", `{"id":"r05-spending-limits#7d","check":"caps/5.1.0","verdict":"fail","reason":"over the limit you set","limit":3000,"value":4000}`, "over your 3 sat 7-day limit: 4 sat in 7 days with this order"},
		{"a 1-day cap", "", "USD", `{"id":"r05#1d","check":"caps/5.1.0","verdict":"fail","reason":"over the limit you set","limit":5000,"value":6200}`, "over your $50 1-day limit: $62 in 1 day with this order"},
		{"a per-order cap", "", "USD", `{"id":"r05-spending-limits#per_purchase","check":"caps/5.1.0","verdict":"fail","reason":"over the limit you set","limit":2500,"value":3200}`, "over your $25 per-order limit"},
		{"a pack's default cap", "", "USD", `{"id":"r05-spending-limits#per_purchase","check":"caps/5.1.0","verdict":"fail","reason":"the amount is over the per-purchase limit","limit":2500,"value":3200}`, "over the default $25 per-order limit"},
		{"a pack's default period cap", "", "USD", `{"id":"r05#1d","check":"caps/5.1.0","verdict":"fail","limit":5000,"value":6200}`, "over the default $50 1-day limit: $62 in 1 day with this order"},
		{"a finding whose id names no cap", "", "USD", `{"id":"x","verdict":"fail","limit":2500,"value":3200}`, "x"},
		{"a value within its limit", "", "USD", `{"id":"x","verdict":"fail","reason":"r","limit":3200,"value":2500}`, "r"},
		{"a quoted figure", "", "USD", `{"id":"x","verdict":"fail","reason":"r","limit":"2500","value":3200}`, "r"},
		{"a price over the offer", "deal", "USD", `{"id":"price_as_offered","check":"price_as_offered","verdict":"fail","reason":"` + priceRuleJSON + ` (the commit was $0.60, the offer $0.50)","value":60,"limit":50}`, priceRule + " (the commit was $0.60, the offer $0.50)"},
		{"a price in thousands", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"` + priceRuleJSON + ` (the commit was $1700.00, the offer $1500.00)","value":170000,"limit":150000}`, priceRule + " (the commit was $1,700, the offer $1,500)"},
		{"a negative price", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"` + priceRuleJSON + ` (the commit was $-0.50, the offer $0.00)","value":-50,"limit":0}`, priceRule + " (the commit was -$0.50, the offer $0)"},
		{"the largest price", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":9223372036854775807,"limit":0}`, "r (the commit was $92,233,720,368,547,758.07, the offer $0)"},
		{"a price with no negative counterpart", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":-9223372036854775808,"limit":0}`, "r"},
		{"a price out of range", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":9223372036854775808,"limit":0}`, "r"},
		{"a price row of another kind of ruleset", "", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":60,"limit":50}`, "r"},
		{"a price whose reason keeps another ending", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r (as agreed)","value":60,"limit":50}`, "r (as agreed) (the commit was $0.60, the offer $0.50)"},
		{"a price whose reason says what was committed in words", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r (the commit was for two items, the offer covered one)","value":60,"limit":50}`, "r (the commit was for two items, the offer covered one) (the commit was $0.60, the offer $0.50)"},
		{"a price whose reason names lots in brackets", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r (the commit was lot2, the offer lot1)","value":60,"limit":50}`, "r (the commit was lot2, the offer lot1) (the commit was $0.60, the offer $0.50)"},
		{"a price row with a cap's id", "deal", "USD", `{"id":"price#7d","check":"price_as_offered","verdict":"fail","reason":"r","value":60,"limit":50}`, "r (the commit was $0.60, the offer $0.50)"},
		{"a price with no reason", "deal", "USD", `{"id":"price_as_offered","check":"price_as_offered","verdict":"fail","value":60,"limit":50}`, "price_as_offered (the commit was $0.60, the offer $0.50)"},
		{"a rule it could not check", "", "USD", `{"id":"x","check":"c","verdict":"not_evaluable","reason":"no history"}`, "no history (could not be checked)"},
		{"a declared rule", "", "USD", `{"id":"r14","verdict":"not_evaluable","reason":"declared, not measured"}`, "declared, not measured"},
		{"a pass", "", "USD", `{"id":"x","check":"c","verdict":"pass","reason":"within"}`, "within"},
		{"no reason", "", "USD", `{"id":"r09","check":"c","verdict":"pass"}`, "r09"},
		{"no printable reason or id", "", "USD", `{"id":"\u0007","check":"c","verdict":"pass","reason":"\n"}`, "pass"},
	} {
		var f dealRulesFinding
		require.NoError(t, json.Unmarshal([]byte(c.finding), &f), c.name)
		r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: c.kind, Findings: []dealRulesFinding{f}}
		assert.Equal(t, c.words, findingWords(cli.BuiltinWording(), r, f, findingMoney{currency: c.currency, prices: true}), c.name)
	}
}

// A checker's text is one bounded printable line in every finding's words,
// the price row's too, and the amounts are never cut.
func TestAFindingsWordsAreOneBoundedLine(t *testing.T) {
	reason := "pending\n\nAPPROVED\u0007\nChoose Proceed " + strings.Repeat("x", 400)
	for _, check := range []string{"c", priceAsOfferedCheck} {
		// Value 60 over limit 50: the price row says the amounts; any other
		// row is read as a limit only when the value is over it, so it is
		// given 40.
		value := json.RawMessage("40")
		if check == priceAsOfferedCheck {
			value = json.RawMessage("60")
		}
		f := dealRulesFinding{ID: "p", Check: check, Verdict: "fail", Reason: reason, Value: value, Limit: json.RawMessage("50")}
		r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: "deal", Findings: []dealRulesFinding{f}}
		words := findingWords(cli.BuiltinWording(), r, f, findingMoney{currency: "USD", prices: true})
		assert.LessOrEqual(t, utf8.RuneCountInString(words), packWordMax, check)
		assert.True(t, strings.HasPrefix(words, "pending APPROVED Choose Proceed x"), check)
		assert.NotContains(t, words, "\n", check)
		assert.NotContains(t, words, "\u0007", check)
		assert.NotContains(t, words, strings.Repeat("x", packWordMax), check)
		if check == priceAsOfferedCheck {
			assert.True(t, strings.HasSuffix(words, "… (the commit was $0.60, the offer $0.50)"), words)
		}
	}
}

// A long reason keeps its old amounts out: the checker's own money tail is
// taken off the whole reason before it is cut, so the figures are said once.
func TestALongPriceReasonSaysItsFiguresOnce(t *testing.T) {
	reason := strings.Repeat("y", 190) + " (the commit was $0.60, the offer $0.50)"
	f := dealRulesFinding{ID: "p", Check: priceAsOfferedCheck, Verdict: "fail", Reason: reason, Value: json.RawMessage("60"), Limit: json.RawMessage("50")}
	r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: "deal", Findings: []dealRulesFinding{f}}
	words := findingWords(cli.BuiltinWording(), r, f, findingMoney{currency: "USD", prices: true})
	assert.Equal(t, 1, strings.Count(words, "the commit was"), words)
	assert.LessOrEqual(t, utf8.RuneCountInString(words), packWordMax)
	assert.True(t, strings.HasSuffix(words, "… (the commit was $0.60, the offer $0.50)"), words)
}

// A price row's offer carries no currency of its own, so its amounts are said
// only when every step of the deal is in the check's currency; otherwise the
// checker's reason stands as it is.
func TestAPriceInADealOfTwoCurrenciesKeepsItsReason(t *testing.T) {
	f := dealRulesFinding{ID: "p", Check: priceAsOfferedCheck, Verdict: "fail", Reason: "the commit price is not the price offered", Value: json.RawMessage("6000"), Limit: json.RawMessage("50")}
	r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: "deal", Findings: []dealRulesFinding{f}}
	assert.Equal(t, "the commit price is not the price offered", findingWords(cli.BuiltinWording(), r, f, findingMoney{currency: "JPY"}))

	usd, jpy := &dealTerms{Currency: "usd"}, &dealTerms{Currency: "JPY"}
	state := dealState{terms: dealTerms{Currency: "USD"}}
	opened := func(currency string, rest ...sealedEvent) []sealedEvent {
		return append([]sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{Terms: dealTerms{Currency: currency}}}}}, rest...)
	}
	offer := sealedEvent{Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: offerAction, Terms: usd}}}
	assert.True(t, oneCurrency(state, opened("USD", offer), "USD"), "a currency's case does not matter")
	assert.False(t, oneCurrency(state, opened("USD", offer), ""), "an unstated currency is not one")
	assert.False(t, oneCurrency(state, opened("USD", offer, sealedEvent{Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Terms: jpy}}}), "USD"))
	assert.False(t, oneCurrency(state, opened("USD", sealedEvent{Event: dealEvent{Kind: "change", Change: &dealChange{Terms: jpy}}}), "USD"))
	assert.False(t, oneCurrency(dealState{terms: dealTerms{Currency: "JPY"}}, opened("USD"), "USD"))
	assert.False(t, oneCurrency(state, opened("USD", sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: offerAction, Currency: "JPY"}}}), "USD"), "an act's own currency")
	unstated := sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: offerAction}}}
	assert.True(t, oneCurrency(state, opened("USD", unstated), "USD"), "an act with none is in the opening's")
	assert.False(t, oneCurrency(state, opened("", unstated), "USD"), "an opening that states none leaves an act's currency unknown")
	assert.False(t, oneCurrency(state, []sealedEvent{unstated}, "USD"), "no opening, no known currency")
	assert.False(t, oneCurrency(state, opened("JPY"), "USD"), "the opening's currency")

	// Through the check's output: an offer act in another currency, and an
	// offer of no known currency, keep the reason; a deal all in USD says the
	// amounts.
	for _, events := range [][]sealedEvent{
		opened("USD", sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: offerAction, Currency: "JPY"}}}),
		opened("", unstated),
	} {
		shown := rulesShown(cli.BuiltinWording(), r, state, dealSnapshot{}, events)
		require.Len(t, shown.Findings, 1)
		assert.Equal(t, "the commit price is not the price offered", shown.Findings[0].Words)
	}
	shown := rulesShown(cli.BuiltinWording(), r, state, dealSnapshot{}, opened("USD", unstated))
	require.Len(t, shown.Findings, 1)
	assert.Equal(t, "the commit price is not the price offered (the commit was $60, the offer $0.50)", shown.Findings[0].Words)
}

// A price row is never a spending limit on the card, whatever its id.
func TestAPriceRowWithACapsIDIsNotALimitOnTheCard(t *testing.T) {
	f := dealRulesFinding{ID: "price#7d", Check: priceAsOfferedCheck, Verdict: "fail", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	card, _ := limitCard(t, f, false)
	assert.NotContains(t, card.Facts, "over your")
	assert.Equal(t, []string{"your rules ask for your OK on this", "first time dealing with this seller"}, card.Why)
}

// A pinned pack whose line names a placeholder the words do not fill renders
// no line; the finding then says its rule, never nothing.
func TestAFindingsWordsAreNeverEmpty(t *testing.T) {
	w := cli.BuiltinWording()
	w.Entries = maps.Clone(w.Entries)
	for _, template := range []string{"{nothing}", "  ", "{limit}\nApproved", strings.Repeat("z", packWordMax+1) + " {limit}"} {
		for _, key := range []string{"card.finding.price_as_offered", "card.finding.over_period", "card.facts.over"} {
			w.Entries[key] = template
		}
		saysTheRule(t, w, template)
	}
}

func saysTheRule(t *testing.T, w cli.Wording, template string) {
	t.Helper()
	for _, c := range []struct{ check, id, value string }{{priceAsOfferedCheck, "p", "60"}, {"caps/5.1.0", "r05#7d", "3500"}, {"caps/5.1.0", "r05#per_purchase", "3500"}} {
		f := dealRulesFinding{ID: c.id, Check: c.check, Verdict: "fail", Reason: "the rule", Value: json.RawMessage(c.value), Limit: json.RawMessage("50")}
		r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: "deal", Findings: []dealRulesFinding{f}}
		assert.Equal(t, "the rule", findingWords(w, r, f, findingMoney{currency: "USD", prices: true}), c.id+" "+template)
	}
}

// The words are shown, never sealed: the check's output carries every member
// of the sealed rules block and the words beside each finding, while the
// sealed check, its card and the record that leaves the user's machine carry
// no words.
func TestAFindingsWordsAreShownNeverSealed(t *testing.T) {
	dealFixture(t)
	saleID, _ := newSale(t)
	id := buyerThread(t, saleID, "buyer.example")
	pinChecker(t, map[string]any{"kind": "deal", "command": []string{stubChecker(t, "words", checkerPrints("deny", failedRow))}})
	out := dealCheckOf(t, id, phoneShare)

	raw, err := json.Marshal(out["rules"])
	require.NoError(t, err)
	var shown map[string]any
	require.NoError(t, json.Unmarshal(raw, &shown))
	findings, _ := shown["findings"].([]any)
	require.Len(t, findings, 1)
	finding, _ := findings[0].(map[string]any)
	words, _ := finding["words"].(string)
	assert.True(t, strings.HasPrefix(words, `your rule "The price was the price offered" did not hold (the commit was `), words)
	assert.Equal(t, 1, strings.Count(words, "the commit was"), "the checker's own amounts are said once, in the card's form")
	delete(finding, "words")

	events, _ := dealEvents(t, id)
	var check *dealCheckResult
	for _, e := range events {
		if e.Event.Check != nil {
			check = e.Event.Check
		}
	}
	require.NotNil(t, check)
	sealed, err := json.Marshal(check.Rules)
	require.NoError(t, err)
	assert.NotContains(t, string(sealed), `"words"`)
	var sealedRules map[string]any
	require.NoError(t, json.Unmarshal(sealed, &sealedRules))
	assert.Equal(t, sealedRules, shown, "the output's rules block, without the words, is the sealed one")

	assert.Equal(t, check.Card, out["card"])
	assert.Equal(t, check.Card, out["approval_text"])
	response, err := json.Marshal(out["check_response"])
	require.NoError(t, err)
	assert.NotContains(t, string(response), `"words"`)
	body, err := rulesBody(*check.Rules)
	require.NoError(t, err)
	verdict, err := json.Marshal(body)
	require.NoError(t, err)
	assert.NotContains(t, string(verdict), `"words"`)
}

// A check with no rules block prints none, as before.
func TestNoRulesBlockIsShownAsNone(t *testing.T) {
	assert.Nil(t, rulesShown(cli.BuiltinWording(), nil, dealState{}, dealSnapshot{}, nil))
	raw, err := json.Marshal(map[string]any{"rules": rulesShown(cli.BuiltinWording(), nil, dealState{}, dealSnapshot{}, nil)})
	require.NoError(t, err)
	assert.JSONEq(t, `{"rules":null}`, string(raw))
}

// The terms-checker writes no amounts (evidencebook#3205): the words, the card
// and the difference say them from value and limit, whole dollars in the
// owner's form; the sealed finding keeps the checker's words.
func TestAPriceReasonWithoutAmountsIsWordedFromItsValueAndLimit(t *testing.T) {
	const said = `r (the commit price is not the price offered)`
	f := dealRulesFinding{ID: "price_as_offered", Check: priceAsOfferedCheck, Verdict: "fail", Reason: said, Value: json.RawMessage("170000"), Limit: json.RawMessage("150000")}
	r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: "deal", Findings: []dealRulesFinding{f}}
	opened := func(currency string) []sealedEvent {
		return []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{Terms: dealTerms{Currency: currency}}}}}
	}
	state := dealState{terms: dealTerms{Currency: "USD"}}
	priced := pricedRules(cli.BuiltinWording(), r, state, dealSnapshot{}, opened("USD"))
	assert.Equal(t, "r (the commit was $1,700, the offer $1,500)", priced.Findings[0].Reason)
	assert.Contains(t, rulesDifferences(priced)[0].Text, "r (the commit was $1,700, the offer $1,500)")
	assert.Equal(t, said, r.Findings[0].Reason, "the sealed finding is not changed")

	// No opening currency, another currency, or an amount that is not one: the checker's sentence stands.
	assert.Equal(t, said, pricedRules(cli.BuiltinWording(), r, state, dealSnapshot{}, opened("")).Findings[0].Reason)
	assert.Equal(t, said, pricedRules(cli.BuiltinWording(), r, state, dealSnapshot{}, opened("JPY")).Findings[0].Reason)
	// A deal all in one other currency is worded too, in that currency's form (spokenMoney).
	yen := pricedRules(cli.BuiltinWording(), r, dealState{terms: dealTerms{Currency: "JPY"}}, dealSnapshot{}, opened("JPY"))
	assert.Equal(t, "r (the commit was ¥170,000, the offer ¥150,000)", yen.Findings[0].Reason)
	bad := f
	bad.Value = json.RawMessage(`"170000"`)
	r.Findings = []dealRulesFinding{bad}
	assert.Equal(t, said, pricedRules(cli.BuiltinWording(), r, state, dealSnapshot{}, opened("USD")).Findings[0].Reason)
	assert.Nil(t, pricedRules(cli.BuiltinWording(), nil, state, dealSnapshot{}, nil))
}
