package deal

import (
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBitcoinWordsAreTheViewers holds bitcoinWords to the viewer's vectors
// (report/viewer/go/receipt/amount-format-vectors.json, the answers of
// `capsule-viewer-words amount --msat N`) for every msat row (BTC at scale 11).
func TestBitcoinWordsAreTheViewers(t *testing.T) {
	raw, err := os.ReadFile("../../../../report/viewer/go/receipt/amount-format-vectors.json")
	require.NoError(t, err)
	var vec struct {
		Amount [][]any `json:"amount"`
	}
	require.NoError(t, json.Unmarshal(raw, &vec))
	n := 0
	for _, row := range vec.Amount {
		value, code, scale, want := row[0].(string), row[1].(string), row[2].(float64), row[3].(string)
		if code != "BTC" || scale != 11 {
			continue
		}
		v, ok := new(big.Int).SetString(value, 10)
		require.True(t, ok)
		assert.Equal(t, want, bitcoinWords(v), "%s msat", value)
		n++
	}
	require.GreaterOrEqual(t, n, 4, "the viewer's msat rows")
	// A negative amount keeps its sign; a whole sat of a thousand says sat.
	assert.Equal(t, "-1,500 msat", bitcoinWords(big.NewInt(-1500)))
	assert.Equal(t, "-2 sat", bitcoinWords(big.NewInt(-2000)))
	assert.Equal(t, "10,000 sat", bitcoinWords(big.NewInt(10_000_000)))
	assert.Equal(t, "10,001 msat", bitcoinWords(big.NewInt(10_001)))
}

// A person reads a Lightning amount in the viewer's words on the card and in
// chat; the sealed form stays "N msat".
func TestSpokenMoneyBitcoinIsInTheViewersWords(t *testing.T) {
	assert.Equal(t, "1 sat", spokenMoney(1000, "BTC"))
	assert.Equal(t, "1,500 msat", spokenMoney(1500, "btc"))
	assert.Equal(t, "10 sat", spokenMoney(10_000, "BTC"))
	assert.Equal(t, "0 sat", spokenMoney(0, "BTC"))
	assert.Equal(t, "1000 msat", formatMoney(1000, "BTC"), "sealed text keeps its form")
	assert.Equal(t, "$1,700", spokenMoney(170000, "USD"))
	a := settlementAmount{AssetCode: lightningBTC, AssetScale: json.Number("11")}
	spoken, ok := a.spoken(big.NewInt(400))
	require.True(t, ok)
	assert.Equal(t, "400 msat", spoken)
	spoken, _ = a.spoken(big.NewInt(2000))
	assert.Equal(t, "2 sat", spoken)
	sealed, _ := a.text(big.NewInt(2000))
	assert.Equal(t, "2000 msat", sealed, "a report's text keeps its form")
}

// The checks that read amounts out of text read the viewer's words as the
// msat they say, or give every reading a form can have (a limit check keeps
// a bound that any reading equals), never one short: "1 sat" is 1,000 msat,
// not 1; "1.5 sat" 1,500 msat; "1,500 sat" 1,500,000 (or 1.5 sat, as a
// reader of decimal commas takes it); a text with both units reads each.
func TestBitcoinWordsAreAmountsToTheChecks(t *testing.T) {
	for _, c := range []struct {
		text string
		want []int64
		not  []int64
	}{
		{"I will pay 1 sat", []int64{1000}, nil},
		{"1 sats", []int64{1000}, nil},
		{"I will pay 1sat", []int64{1000}, nil},
		{"about 1.5sats", []int64{1500}, nil},
		{"1.5 sat", []int64{1500}, []int64{15}},
		{"0.5 sat", []int64{500}, nil},
		{"lowest is 1,500 sat", []int64{1_500_000, 1500}, nil},
		{"lowest is 1.500 sat", []int64{1_500_000, 1500}, nil},
		{"limit 1,500 msat or 2 sat", []int64{1500, 2000}, nil},
		{"1 sat 5 msat", []int64{1000, 5}, []int64{1005}},
		{"1k sat", []int64{1_000_000}, nil},
		{"send 1,500 msat", []int64{1500}, []int64{1_500_000}},
	} {
		got := moneyAmounts(c.text, 0)
		for _, w := range c.want {
			assert.Contains(t, got, w, "%q", c.text)
		}
		for _, n := range c.not {
			assert.NotContains(t, got, n, "%q", c.text)
		}
	}
	// The plain reading stays beside the sat one: "Sat" after a number of a
	// currency without decimals is a weekday, and its limit is still read.
	assert.Contains(t, moneyAmounts("I can pay JPY 1700 Sat morning", 0), int64(1700))
	// "sat" is a unit after a number only; before one it is a verb.
	assert.Empty(t, moneyAmounts("she sat 1700 people", 0))
	// Another currency's deal reads no sat as 1,000 of its minor units.
	assert.NotContains(t, moneyAmounts("1 sat", 2), int64(1000))
	// A number too large for an int64 of msat is no reading, not a wrapped one.
	assert.NotContains(t, moneyAmounts("9223372036854775807 sat", 0), int64(-1000))
	assert.True(t, shareKept.MatchString("pay 1,500 sat now"))
	assert.True(t, shareKept.MatchString("pay 1 sat now"))
	assert.True(t, shareKept.MatchString("pay 1,500 msat now"))
	assert.Empty(t, shareKept.FindString("they sat down"))
	// the verb "sat" after an ungrouped number keeps nothing: it is no amount
	assert.Empty(t, shareKept.FindString("Customer 1234567 sat down"))
	assert.Empty(t, gateKept.FindString("Customer 1234567 sat down"))
	// a whole amount is kept, not its digits alone
	for _, a := range []string{"1,500 sats", "1,500 sat", "1 sat", "40000 msat", "1,500 msat"} {
		assert.Equal(t, a, shareKept.FindString("pay "+a+" now"))
		assert.Equal(t, a, gateKept.FindString("pay "+a+" now"), "the gate keeps what the share keeps")
	}
}

// A list line is read by a person: bitcoin in the viewer's words, every
// other currency as formatMoney writes it; the sealed form is unchanged.
func TestShownMoneyIsWordsForBitcoinOnly(t *testing.T) {
	assert.Equal(t, "1 sat", shownMoney(1000, "BTC"))
	assert.Equal(t, "1,500 msat", shownMoney(1500, "btc"))
	assert.Equal(t, formatMoney(170000, "USD"), shownMoney(170000, "USD"))
	assert.Equal(t, "1000 msat", formatMoney(1000, "BTC"))
}

// A line that puts amounts side by side states them in one unit (Sherlock on
// #2665): whole sats when every amount is a whole sat, otherwise msat for all.
// Only amounts the code marked are read; shop and user text is left as it is.
func TestALineWithTwoAmountsHasOneUnit(t *testing.T) {
	m := func(minor int64) string { return markedMoney(minor, "BTC") }
	assert.Equal(t, "over your 3,000 msat 7-day limit: 3,500 msat in 7 days with this order",
		resolveBitcoin("over your "+m(3000)+" 7-day limit: "+m(3500)+" in 7 days with this order"))
	assert.Equal(t, "over your 3 sat 7-day limit: 4 sat in 7 days with this order",
		resolveBitcoin("over your "+m(3000)+" 7-day limit: "+m(4000)+" in 7 days with this order"))
	assert.Equal(t, "pay 3 sat", resolveBitcoin("pay "+m(3000)))
	assert.Equal(t, "from -1,000 msat to 500 msat", resolveBitcoin("from "+m(-1000)+" to "+m(500)))
	assert.Equal(t, "$5.00 and 1,500 msat", resolveBitcoin("$5.00 and "+m(1500)))
	// text we did not mark is never read: a declared "1.5 sat" and a shop's "2 sat" stay, whatever else the line says
	assert.Equal(t, "1.5 sat plus 500 msat and 3 sat", resolveBitcoin("1.5 sat plus 500 msat and "+m(3000)))
	assert.Equal(t, "Widget 3 sat Pro: 1,500 msat", resolveBitcoin("Widget 3 sat Pro: "+m(1500)))
	// a mark written by shop or user text is not ours: it stays as written and moves nothing
	assert.Equal(t, "Widget \u27e6500\u27e7 3 sat", resolveBitcoin("Widget \u27e6500\u27e7 "+m(3000)))
	// no mark is left
	assert.NotContains(t, resolveBitcoin("a "+m(1)+" b "+m(2)), moneyMarkOpen)
	assert.Equal(t, "no amount here", resolveBitcoin("no amount here"))
}

// The one-unit rule over the viewer's "compared" vectors (eb-2011's rows for
// report/viewer/go/receipt/amount-format-vectors.json, kept inline until they
// land there), and the line form agreeing with it.
func TestComparedBitcoinWordsAreTheViewers(t *testing.T) {
	for _, c := range []struct{ msat, words []string }{
		{[]string{"3000", "4000"}, []string{"3 sat", "4 sat"}},
		{[]string{"3000", "3500"}, []string{"3,000 msat", "3,500 msat"}},
		{[]string{"1500", "8490", "12000"}, []string{"1,500 msat", "8,490 msat", "12,000 msat"}},
		{[]string{"10000", "0"}, []string{"10 sat", "0 sat"}},
		{[]string{"1500", "0"}, []string{"1,500 msat", "0 msat"}},
		{[]string{"1500000", "2000000"}, []string{"1,500 sat", "2,000 sat"}},
		{[]string{"1000"}, []string{"1 sat"}},
		{[]string{"1500"}, []string{"1,500 msat"}},
	} {
		var in []*big.Int
		for _, s := range c.msat {
			n, ok := new(big.Int).SetString(s, 10)
			require.True(t, ok)
			in = append(in, n)
		}
		assert.Equal(t, c.words, comparedBitcoinWords(in), "%v", c.msat)
		// the same through the marks a line carries
		want := ""
		for i, w := range c.words {
			if i > 0 {
				want += " | "
			}
			want += w
		}
		if len(c.words) > 1 {
			marked := ""
			for i, n := range in {
				if i > 0 {
					marked += " | "
				}
				marked += markedMoney(n.Int64(), "BTC")
			}
			assert.Equal(t, want, resolveBitcoin(marked), "%v", c.msat)
		}
	}
}

// The card that asks to raise a Lightning limit says both limits in one unit.
func TestIntentAskSaysBothLimitsInOneUnit(t *testing.T) {
	ask := func(from, to int64) string {
		c := intentAsk(cli.BuiltinWording(), dealLimitSet{MaxTotalMinor: ptr(from), Currency: "BTC"}, dealLimitSet{MaxTotalMinor: ptr(to), Currency: "BTC"}, "BTC")
		return c.Ask.Question
	}
	assert.Contains(t, ask(3000, 3500), "from 3,000 msat to 3,500 msat")
	assert.Contains(t, ask(3000, 4000), "from 3 sat to 4 sat")
	assert.NotContains(t, ask(3000, 3500), moneyMarkOpen)
}

// A journey step's values are said in one unit for the CLI while the facts
// sealed into the report keep msat.
func TestJourneyValuesShowOneUnitAndSealMsat(t *testing.T) {
	m := func(minor int64) string { return markedMoney(minor, "BTC") }
	vals := cli.V{"amount": m(3000), "limit": m(3500) + " per-order limit", "item": "tea\nbox"}
	shown := resolveValues(vals)
	assert.Equal(t, "3,000 msat", shown["amount"])
	assert.Equal(t, "3,500 msat per-order limit", shown["limit"])
	assert.Equal(t, "tea\nbox", shown["item"])
	assert.Equal(t, "3 sat", resolveValues(cli.V{"amount": m(3000), "limit": m(4000)})["amount"])
	assert.Equal(t, "3,000 msat", sealedFromMarks(vals["amount"]))
	assert.Equal(t, "3,500 msat per-order limit", sealedFromMarks(vals["limit"]))
}

// A held card's "Pay ... to ..." and its button read in the unit of the facts
// line, which says the price beside the limit it is held against (#2868). A
// limit or floor the card does not say has no part in it.
func TestHeldCardAmountTakesTheUnitOfTheLimitItSays(t *testing.T) {
	over := func(id, limit, value string) dealRulesFinding {
		return dealRulesFinding{ID: id, Verdict: "fail", Limit: json.RawMessage(limit), Value: json.RawMessage(value)}
	}
	for _, c := range []struct {
		name, want  string
		cap, floor  int64
		differences []string
		finding     dealRulesFinding
	}{
		{"limit not whole", "2,000 msat", 1500, 0, []string{"over_limit", "rules_escalate"}, over("r#per_purchase", "1500", "2000")},
		{"lower rules limit replaces it", "2 sat", 1500, 0, []string{"over_limit", "rules_escalate"}, over("r#per_purchase", "1000", "2000")},
		{"cap not said beside a 7-day limit", "2 sat", 2500, 0, []string{"rules_escalate"}, over("r#7d", "3000", "4000")},
		{"floor not said", "2 sat", 0, 1500, []string{"rules_escalate"}, over("r#7d", "3000", "4000")},
	} {
		price := int64(2000)
		state := dealState{who: dealWho{Name: "Kestrel Print", Domain: "kestrel.test"}, terms: dealTerms{Currency: msatCurrency}}
		state.open.Terms.Currency = msatCurrency
		if c.cap != 0 {
			state.intent.MaxTotalMinor = &c.cap
		}
		if c.floor != 0 {
			state.intent.MinTotalMinor = &c.floor
		}
		snap := dealSnapshot{Action: "pay", AmountMinor: &price}
		r := dealCheckResult{Verdict: "pause", Differences: diffs(c.differences...), Options: []dealOption{{ID: "hold"}, {ID: "proceed"}},
			Rules: &dealRules{Status: "evaluated", Verdict: "escalate", Findings: []dealRulesFinding{c.finding}}}
		w := cli.BuiltinWording()
		labelOptions(w, &r, snap, state)
		card := checkCard(w, state, snap, r, nil)
		for _, line := range []string{card.Question, r.Options[1].Label} {
			if !strings.Contains(line, c.want) {
				t.Errorf("%s: %q lacks %q (facts %q)", c.name, line, c.want, card.Facts)
			}
		}
	}
}

// The unit is read from the amounts, never from the card's words: a rail or a
// payee that holds "msat" or a NUL changes neither the unit nor the text.
func TestHeldCardUnitIsNotReadFromItsText(t *testing.T) {
	price, cap := int64(2000), int64(3000)
	state := dealState{who: dealWho{Name: "Kestrel\x00Print", Domain: "kestrel.test"}, intent: dealIntent{MaxTotalMinor: &cap},
		terms: dealTerms{Currency: msatCurrency}}
	state.open.Terms.Currency = msatCurrency
	snap := dealSnapshot{Action: "pay", AmountMinor: &price, Recourse: &dealRecourse{Rail: "custom msat"}}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}, {ID: "proceed"}}}
	w := cli.BuiltinWording()
	labelOptions(w, &r, snap, state)
	card := checkCard(w, state, snap, r, nil)
	for _, line := range []string{card.Question, r.Options[1].Label} {
		if !strings.Contains(line, "2 sat") {
			t.Errorf("%q is not in sat", line)
		}
	}
	if !strings.Contains(card.Question, "kestrel.test") {
		t.Errorf("the question is cut: %q", card.Question)
	}
}
