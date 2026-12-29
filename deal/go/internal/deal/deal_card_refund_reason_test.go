package deal

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A payment the refundability rule holds says the amount and what is recorded
// of getting it back (actionstate#4015).
func TestAPaymentHeldOverItsRefundTermsSaysSo(t *testing.T) {
	w := cli.BuiltinWording()
	yes, no := true, false
	amount := int64(25000)
	dollars := func(v int64) string { return markedMoney(v, "USD") }
	failed := dealCheckResult{Differences: diffs("rules_escalate"), Rules: &dealRules{RulesetID: "asg/everyday/0.4.0", Findings: []dealRulesFinding{{Check: "refundability/1.1.0", Verdict: "fail"}}}}
	refundSaid := func(w cli.Wording, r dealCheckResult, state dealState, snap dealSnapshot, currency string, money func(int64) string) string {
		line, _ := heldForRefund(w, r, state, snap, currency, money)
		return line
	}
	for _, c := range []struct {
		name       string
		refundable *bool
		currency   string
		minor      int64
		want       string
	}{
		{"large and refundable", &yes, "USD", amount, "it's $250, and your rules have me ask at $200 or more, though the seller says you can get it back"},
		{"not refundable", &no, "USD", amount, "it's $250, and you can't get it back"},
		{"not recorded", nil, "USD", amount, "it's $250, and I don't know whether you can get it back"},
		{"small and refundable: a term asked, which this does not name", &yes, "USD", 5000, ""},
		{"another currency is not compared with 200", &yes, "EUR", amount, ""},
	} {
		snap := dealSnapshot{Action: "pay", AmountMinor: &c.minor, Recourse: &dealRecourse{Rail: "card", Refundable: c.refundable}}
		assert.Equal(t, c.want, refundSaid(w, failed, dealState{}, snap, c.currency, dollars), c.name)
	}
	most := int64(5000)
	lightning := dealSnapshot{Action: "pay", AmountMinor: &amount, Recourse: &dealRecourse{Rail: "lightning", Refundable: &yes}}
	assert.Equal(t, "it's $250, and your rules have me ask at $200 or more; the seller says you can get it back, but if the seller doesn't pay, no bank or card can make them", refundSaid(w, failed, dealState{}, lightning, "USD", dollars))
	ceiling := dealSnapshot{Action: "pay", AmountMinor: &most, AuthorizedMaxMinor: &amount, Recourse: &dealRecourse{Rail: "card", Refundable: &yes}}
	assert.Equal(t, "it can be up to $250, and your rules have me ask at $200 or more, though the seller says you can get it back", refundSaid(w, failed, dealState{}, ceiling, "USD", dollars))
	for _, c := range []struct {
		refundable *bool
		want       string
	}{
		{&no, "it can be up to $250, and you can't get it back"},
		{nil, "it can be up to $250, and I don't know whether you can get it back"},
	} {
		open := dealSnapshot{Action: "pay", AmountMinor: &most, AuthorizedMaxMinor: &amount, Recourse: &dealRecourse{Rail: "card", Refundable: c.refundable}}
		assert.Equal(t, c.want, refundSaid(w, failed, dealState{}, open, "USD", dollars))
	}
	other := dealCheckResult{Differences: failed.Differences, Rules: &dealRules{RulesetID: "shop/rules/1.0.0", Findings: failed.Rules.Findings}}
	assert.Empty(t, refundSaid(w, other, dealState{}, lightning, "USD", dollars), "another pack's threshold is not known")
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount}
	assert.Empty(t, refundSaid(w, dealCheckResult{Rules: &dealRules{}}, dealState{}, snap, "USD", dollars), "the rule did not fail")
	got := cardWhy(w, failed, snap, cardFacts{refundLine: "it's $250, and you can't get it back"})
	assert.Equal(t, []string{"it's $250, and you can't get it back", "your rules ask for your OK on this"}, got)
	// A line that names the rules is not followed by "your rules ask".
	large := "it's $250, and your rules have me ask at $200 or more, though the seller says you can get it back"
	var owed []string
	got = cardWhy(w, failed, snap, cardFacts{refundLine: large, refundNamesRules: true, owed: &owed})
	assert.Equal(t, []string{large}, got)
	assert.Contains(t, owed, large, "kept by a later cut")
	first := failed
	first.Recipient = &dealRecipient{Name: "Kettle Shop", FirstTime: true}
	got = cardWhy(w, first, snap, cardFacts{refundLine: large, refundNamesRules: true})
	assert.Equal(t, []string{large, w.Line("card.why.first_dealing", nil)}, got)
}

// The same, with the engine's own finding.
func TestTheEverydayRefundRuleIsSaidOnTheCard(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 100000, 100000)
	in := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"recourse":{"rail":"card","refundable":false},"payment_ref":"` + v1LnHash + `"}`
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, in))
	assert.Contains(t, out["card"], "It's $60, and you can't get it back", "%v", out["rules"])
}

// The figure the card says is the one every Everyday pack asks at.
func TestTheSaidThresholdIsThePacks(t *testing.T) {
	sources, err := filepath.Glob("../../../../engine/go/packs/everyday-*/wickets/refundability*.yaml")
	require.NoError(t, err)
	require.NotEmpty(t, sources)
	for _, source := range sources {
		raw, err := os.ReadFile(source)
		require.NoError(t, err)
		if !strings.Contains(string(raw), "large:") {
			continue
		}
		assert.Contains(t, string(raw), "minor: "+strconv.Itoa(everydayLargeMinor)+", currency: USD}", source)
	}
}
