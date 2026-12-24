package deal

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// A limit of the user's rules that failed (evidencebook-deal#203): the card
// says it as a limit, the proceed button reads "anyway", and "within your
// limit" is never said.
func limitCard(t *testing.T, f dealRulesFinding, withDealCap bool) (cli.Ask, dealCheckResult) {
	t.Helper()
	return limitCards(t, withDealCap, false, f)
}

// limitCards is limitCard with several findings, and with the deal's own cap
// over too when overCap says so (the check's over_limit difference).
func limitCards(t *testing.T, withDealCap, overCap bool, fs ...dealRulesFinding) (cli.Ask, dealCheckResult) {
	t.Helper()
	w := cli.BuiltinWording()
	cap := int64(3500)
	amount := int64(3200)
	state := dealState{who: dealWho{Name: "Harbor Cases", Domain: "harborcases.example"}, intent: dealIntent{Verbatim: "buy it"},
		terms: dealTerms{Currency: "USD"}}
	if withDealCap {
		state.intent.MaxTotalMinor = &cap
	}
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount}
	r := dealCheckResult{Verdict: "pause", Differences: diffs("rules_escalate", "rules_escalate"),
		Recipient: &dealRecipient{Name: "Harbor Cases", FirstTime: true},
		Options:   []dealOption{{ID: "hold"}, {ID: "proceed"}},
		Rules:     &dealRules{Status: "evaluated", Verdict: "escalate", Findings: fs}}
	if overCap {
		r.Differences = diffs("over_limit", "rules_escalate")
	}
	labelOptions(w, &r, snap, state)
	return checkCard(w, state, snap, r, nil), r
}

func TestAFailedPerPurchaseLimitIsNamedAndTheButtonSaysAnyway(t *testing.T) {
	f := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	for _, withCap := range []bool{true, false} {
		card, _ := limitCard(t, f, withCap)
		assert.Contains(t, card.Facts, "over your $25 per-order limit")
		assert.NotContains(t, card.Facts, "within")
		if withCap { // $32 is within their $35: both are said (Sherlock a27e33ba)
			assert.Equal(t, []string{"this is within the $35 you gave me for this purchase, but over the $25 per-order limit you set, so I'm asking first", "first time dealing with this seller"}, card.Why)
		} else {
			assert.Equal(t, []string{"it's over your $25 per-order limit", "first time dealing with this seller"}, card.Why)
		}
		assert.Equal(t, "Pay $32 anyway", card.Options[1].Label)
		assert.Equal(t, "Hold", card.Options[0].Label)
	}
}

// A finding is a cap by its id, never by its numbers (Sherlock2 on
// evidencebook#1241): one whose id names no per-order or N-day limit (no
// suffix, a free-text check name, a window not in days) is not said as a
// limit, whatever its value and limit, and the card keeps its own words.
func TestAFailedFindingWhoseIDNamesNoCapIsNotALimit(t *testing.T) {
	for _, f := range []dealRulesFinding{
		{ID: "x", Verdict: "fail"},
		{ID: "x", Check: "per_purchase", Verdict: "fail"},
		{ID: "x", Check: "Per Purchase! <b>", Verdict: "fail"},
		{ID: "r05#weekly", Verdict: "fail"},
		{ID: "r05#7h", Verdict: "fail"},
		{ID: "r05#d", Verdict: "fail"},
		{ID: "r05#7d ", Verdict: "fail"},
	} {
		f.Limit, f.Value = json.RawMessage("2500"), json.RawMessage("3200")
		card, _ := limitCard(t, f, false)
		assert.NotContains(t, card.Facts, "over your", f.ID)
		assert.Equal(t, []string{"your rules ask for your OK on this", "first time dealing with this seller"}, card.Why, f.ID)
	}
}

// A total over a period reads as that period's limit, not as a per-order one
// (evidencebook#1180: a 7-day total held an order and the card said "over your
// 1,500 msat limit").
func TestAFailedPeriodTotalIsNamedByItsPeriod(t *testing.T) {
	f := dealRulesFinding{ID: "r05-spending-limits#7d", Check: "caps/5.1.0", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	for _, withCap := range []bool{true, false} {
		card, _ := limitCard(t, f, withCap)
		assert.Contains(t, card.Facts, "over your $25 7-day limit")
		assert.NotContains(t, card.Facts, "per-order")
		assert.Equal(t, []string{"it's over your $25 7-day limit", "first time dealing with this seller"}, card.Why)
		assert.Equal(t, "Pay $32 anyway", card.Options[1].Label)
	}
	f.ID = "r05-spending-limits#30d"
	card, _ := limitCard(t, f, false)
	assert.Contains(t, card.Facts, "over your $25 30-day limit")
}

// Both failing at once: each limit is said with its own figure and kind.
func TestBothLimitsFailingAreBothNamed(t *testing.T) {
	per := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	win := dealRulesFinding{ID: "r05-spending-limits#7d", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("5000"), Value: json.RawMessage("6100")}
	for _, withCap := range []bool{true, false} {
		card, _ := limitCards(t, withCap, false, per, win)
		assert.Contains(t, card.Facts, "over your $25 per-order limit and your $50 7-day limit")
		assert.Equal(t, []string{"it's over your $25 per-order limit and your $50 7-day limit", "first time dealing with this seller"}, card.Why)
	}
	// Only the limit that failed is said: a passed one is not named.
	per.Verdict = "pass"
	card, _ := limitCards(t, true, false, per, win)
	assert.Contains(t, card.Facts, "over your $50 7-day limit")
	assert.NotContains(t, card.Facts, "per-order")
}

// The deal's own per-order cap over, and a 7-day total over as well: the cap
// is said once as the deal's per-order limit, then the total as its period,
// in the one reason, so a second reason (the agent's pick) is not pushed off.
func TestTheDealsCapAndAPeriodTotalAreBothNamed(t *testing.T) {
	per := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("3500"), Value: json.RawMessage("4000")}
	win := dealRulesFinding{ID: "r05-spending-limits#7d", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("5000"), Value: json.RawMessage("6100")}
	card, _ := limitCards(t, true, true, per, win)
	assert.Contains(t, card.Facts, "over your $35 per-order limit and your $50 7-day limit")
	assert.Equal(t, []string{"it's over your $35 per-order limit and your $50 7-day limit"}, card.Why)
	assert.NotContains(t, card.Facts, "per-order limit and your $35")
	// The cap alone over, with no rules finding: unchanged but for the kind.
	card, _ = limitCards(t, true, true)
	assert.Contains(t, card.Facts, "over your $35 per-order limit")
	assert.NotContains(t, card.Facts, "7-day")
}

// The cap over at $35 and a per-order rules limit of a lower figure ($25):
// both are the per-order limit, so only the binding, lower one is said, once.
// The engine can produce both: the deal's cap is the per-order limit the
// person sealed in this deal's intent, and the rules finding is the
// per-purchase limit in her profile's limits file; the two are set apart and
// can differ. A higher rules limit does not bind and is not said.
func TestTheLowerPerOrderLimitIsTheOneSaid(t *testing.T) {
	per := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	card, _ := limitCards(t, true, true, per)
	assert.Contains(t, card.Facts, "over your $25 per-order limit")
	assert.NotContains(t, card.Facts, "$35")
	assert.Equal(t, []string{"it's over your $25 per-order limit"}, card.Why)
	per.Limit, per.Value = json.RawMessage("4000"), json.RawMessage("4100")
	card, _ = limitCards(t, true, true, per)
	assert.Contains(t, card.Facts, "over your $35 per-order limit")
	assert.NotContains(t, card.Facts, "$40")
}

func TestLimitKind(t *testing.T) {
	for id, want := range map[string]string{
		"r05-spending-limits#per_purchase": "per-order", "r05-spending-limits#7d": "7-day", "r#14d": "14-day",
		"": "", "r05": "", "r#": "", "r#7": "", "r#d": "", "r#7D": "", "r#7d#8": "", "a#b#7d": "7-day", "r#99999d": "",
	} {
		assert.Equal(t, want, limitKind(id), id)
	}
}

func TestAFailedFindingWithoutALimitStaysAnOrdinaryAsk(t *testing.T) {
	for name, f := range map[string]dealRulesFinding{
		"no limit or value":              {ID: "r06", Verdict: "fail"},
		"no value":                       {ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Limit: json.RawMessage("2500")},
		"not a number":                   {ID: "r05", Verdict: "fail", Limit: json.RawMessage(`"2500"`), Value: json.RawMessage("3200")},
		"a floor: value under the limit": {ID: "r09", Check: "account_age", Verdict: "fail", Limit: json.RawMessage("30"), Value: json.RawMessage("5")},
		"value equal to the limit":       {ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Limit: json.RawMessage("2500"), Value: json.RawMessage("2500")},
	} {
		t.Run(name, func(t *testing.T) {
			card, _ := limitCard(t, f, true)
			assert.Contains(t, card.Facts, "within your $35 per-order limit")
			assert.Equal(t, "Pay $32", card.Options[1].Label)
			assert.Equal(t, []string{"your rules ask for your OK on this", "first time dealing with this seller"}, card.Why)
		})
	}
}

func TestAPassedLimitIsNotBroken(t *testing.T) {
	f := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "pass", Limit: json.RawMessage("5000"), Value: json.RawMessage("3200")}
	card, _ := limitCard(t, f, true)
	assert.Contains(t, card.Facts, "within your $35 per-order limit")
	assert.Equal(t, "Pay $32", card.Options[1].Label)
	assert.False(t, strings.Contains(strings.Join(card.Why, " "), "per-order"))
}

// A failed finding on rules that allowed is not an ask: nothing breaks.
func TestAFailedLimitUnderAnAllowingVerdictIsNotBroken(t *testing.T) {
	f := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	_, ok := brokenLimit(&dealRules{Status: "evaluated", Verdict: "allow", Findings: []dealRulesFinding{f}}, func(int64) string { return "$25" }, false)
	assert.False(t, ok)
	_, ok = brokenLimit(&dealRules{Status: "evaluated", Verdict: "deny", Findings: []dealRulesFinding{f}}, func(int64) string { return "$25" }, false)
	assert.True(t, ok)
}

// A cap the person asked to go over has its own reason, so a 7-day total that
// is over as well gets one of its own; with no ask, the total joins the
// cap's one reason (the two-reason card keeps room for another).
func TestAnAskedForCapAndAPeriodTotalKeepTwoReasons(t *testing.T) {
	w := cli.BuiltinWording()
	pay := dealSnapshot{Action: "pay"}
	r := dealCheckResult{Differences: diffs("over_limit")}
	f := cardFacts{limit: limitSaid{"$2 per-order limit", true}, brokenLimit: []limitSaid{{"$5 7-day limit", true}}, askedOver: true}
	assert.Equal(t, []string{"you asked for this one, but it's over your $2 per-order limit", "it's over your $5 7-day limit"}, cardWhy(w, r, pay, f))
	f.askedOver = false
	assert.Equal(t, []string{"it's over your $2 per-order limit and your $5 7-day limit"}, cardWhy(w, r, pay, f))
}

// A limit the person never set is the pack's default and is never said as
// theirs (evidencebook#1491); one they set is, and both can be on one card.
func TestAPackDefaultLimitIsNotSaidAsYours(t *testing.T) {
	deflt := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Reason: "the amount is over the per-purchase limit", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	mine := dealRulesFinding{ID: "r05-spending-limits#7d", Check: "caps/5.1.0", Verdict: "fail", Reason: "the 7-day total with this purchase is over the 7-day limit you set", Limit: json.RawMessage("3000"), Value: json.RawMessage("3200")}
	card, _ := limitCard(t, deflt, false)
	assert.Contains(t, card.Facts, "over the default $25 per-order limit")
	assert.NotContains(t, card.Facts, "your")
	assert.Equal(t, "it's over the default $25 per-order limit", card.Why[0])
	card, _ = limitCards(t, false, false, mine, deflt)
	assert.Contains(t, card.Facts, "over your $30 7-day limit and the default $25 per-order limit")
	assert.Equal(t, "it's over your $30 7-day limit and the default $25 per-order limit", card.Why[0])
	// The person's own $35 cap is over, but the lower default is what binds.
	card, _ = limitCards(t, true, true, deflt)
	assert.Contains(t, card.Facts, "over the default $25 per-order limit")
	assert.NotContains(t, card.Facts, "your")
}

// Run 14 of the ARD demo (evidencebook#1857): a held order over the per-order limit whose first-payee rules (r02 and
// r06, the engine's counterparty_seen_before check, as recorded in engine/go/guard/external/testdata/ard-hold) failed
// as well, for a seller capsulectl's deal memory already knows (a deal agreed, nothing paid yet), showed only the
// limit on the card while the dialog listed the first payment too. The finding is the rules' own word that this is
// the first payment, so the card says it whatever the deal memory holds, beside a rules limit and beside the deal's
// own cap (the demo's per-order limit is the deal's cap).
func TestAFirstPaymentFindingIsSaidBesideAFailedLimitForAKnownSeller(t *testing.T) {
	w := cli.BuiltinWording()
	amount := int64(3200)
	cap := int64(2500)
	state := dealState{who: dealWho{Name: "Harbor Cases", Domain: "harborcases.example"}, intent: dealIntent{Verbatim: "buy it", MaxTotalMinor: &cap},
		terms: dealTerms{Currency: "USD"}}
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount}
	limit := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Disposition: "ask", Reason: "over the limit you set", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	seenBy := func(reason string) func(string) dealRulesFinding {
		return func(id string) dealRulesFinding {
			return dealRulesFinding{ID: id, Check: "counterparty_seen_before/5.0.0", Verdict: "fail", Disposition: "ask", Reason: reason}
		}
	}
	// the two reasons engine/go/guard/report.go gives r02 and r06: keyed by the profile, or by the deal only
	seen := seenBy("no earlier payment to this merchant from this profile")
	seenInDeal := seenBy("no earlier payment to this merchant in this deal (a merchant paid in an earlier deal is not recognised)")
	window := "I can't find a payment to this seller in the last " + strconv.Itoa(cli.RulesHistoryDays) + " days"
	for _, tc := range []struct {
		name     string
		diffs    []dealDifference
		findings []dealRulesFinding
		want     []string
	}{
		{"a rules limit and the first payment", diffs("rules_escalate", "rules_escalate"), []dealRulesFinding{seen("r02-ordinary-purchase"), limit, seen("r06-new-merchant")},
			[]string{"it's over your $25 per-order limit", window}},
		{"the deal's own cap and the first payment", diffs("over_limit", "rules_escalate"), []dealRulesFinding{seen("r02-ordinary-purchase"), seen("r06-new-merchant")},
			[]string{"it's over your $25 per-order limit", window}},
		{"the cap and the first payment on a rail with no way back", diffs("over_limit", "irreversible_rail", "rules_escalate"), []dealRulesFinding{seen("r02-ordinary-purchase"), seen("r06-new-merchant")},
			[]string{"it's over your $25 per-order limit", window, "money paid this way can't be pulled back"}},
		{"a first payment keyed by deal only", diffs("over_limit", "rules_escalate"), []dealRulesFinding{seenInDeal("r02-ordinary-purchase"), seenInDeal("r06-new-merchant")},
			[]string{"it's over your $25 per-order limit", "I can't tell whether you've paid this seller before"}},
		{"no first payment finding, a known seller: the limit alone", diffs("rules_escalate"), []dealRulesFinding{limit},
			[]string{"it's over your $25 per-order limit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := dealCheckResult{Verdict: "pause", Differences: tc.diffs,
				Recipient: &dealRecipient{Name: "Harbor Cases", FirstTime: false},
				Options:   []dealOption{{ID: "hold"}, {ID: "proceed"}},
				Rules:     &dealRules{Status: "evaluated", Verdict: "escalate", Findings: tc.findings}}
			labelOptions(w, &r, snap, state)
			assert.Equal(t, tc.want, checkCard(w, state, snap, r, nil).Why)
		})
	}
}

// A total within the amount the person gave for this purchase but over a lower per-order limit says
// both (Sherlock's ruling a27e33ba), for a default and for a limit they set. With no amount of theirs,
// or a total over it, the card says what it said before.
func TestATotalWithinTheirAmountButOverALowerPerOrderLimitSaysBoth(t *testing.T) {
	finding := func(reason string) dealRulesFinding {
		return dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Reason: reason, Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	}
	deflt, mine := finding("the amount is over the per-purchase limit"), finding("over the limit you set")
	card, _ := limitCard(t, deflt, true)
	assert.Equal(t, "this is within the $35 you gave me for this purchase, but over the default $25 per-order limit, so I'm asking first", card.Why[0])
	card, _ = limitCard(t, mine, true)
	assert.Equal(t, "this is within the $35 you gave me for this purchase, but over the $25 per-order limit you set, so I'm asking first", card.Why[0])
	card, _ = limitCard(t, deflt, false)
	assert.Equal(t, "it's over the default $25 per-order limit", card.Why[0], "no amount given: the first half is left out")
	card, _ = limitCard(t, mine, false)
	assert.Equal(t, "it's over your $25 per-order limit", card.Why[0])
	card, _ = limitCards(t, true, true, deflt)
	assert.NotContains(t, card.Why[0], "you gave me", "the total is over their amount too")
}

// The three cards, field by field (Sherlock's ruling a27e33ba): a default limit under the person's amount,
// a limit they set under it, and no amount given.
func TestTheCardsOfAWithinAmountButOverALowerLimit(t *testing.T) {
	finding := func(reason string) dealRulesFinding {
		return dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Reason: reason, Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	}
	for name, tc := range map[string]struct {
		f       dealRulesFinding
		cap     bool
		facts   string
		whyLine string
	}{
		"default": {finding("the amount is over the per-purchase limit"), true, "$32 · over the default $25 per-order limit",
			"this is within the $35 you gave me for this purchase, but over the default $25 per-order limit, so I'm asking first"},
		"set by the person": {finding("over the limit you set"), true, "$32 · over your $25 per-order limit",
			"this is within the $35 you gave me for this purchase, but over the $25 per-order limit you set, so I'm asking first"},
		"no amount given": {finding("the amount is over the per-purchase limit"), false, "$32 · over the default $25 per-order limit",
			"it's over the default $25 per-order limit"},
	} {
		t.Run(name, func(t *testing.T) {
			card, _ := limitCard(t, tc.f, tc.cap)
			assert.Equal(t, "Pay $32 to Harbor Cases (harborcases.example)?", card.Question)
			assert.Equal(t, tc.facts, card.Facts)
			assert.Equal(t, []string{tc.whyLine, "first time dealing with this seller"}, card.Why)
		})
	}
}
