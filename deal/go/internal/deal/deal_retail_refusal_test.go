package deal

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/admission"
	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runWhole runs a command as the plugin's main does, through the core's Run,
// which adds its own failure fields to the result, and returns the result.
func runWhole(t *testing.T, args ...string) (map[string]any, int) {
	t.Helper()
	confirmTypedBuyerOpen(t, args)
	root := testCommand()
	root.SetArgs(append([]string{"--profile", "deal", "deal"}, args...))
	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	require.NoError(t, err)
	stdout := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = stdout }()
	code := evidencecli.Run(t.Context(), root, "capsulectl-deal")
	os.Stdout = stdout
	_, err = f.Seek(0, io.SeekStart)
	require.NoError(t, err)
	raw, err := io.ReadAll(f)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	require.Equal(t, 1, strings.Count(string(raw), "\n"), "one result object: %s", raw)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out, code
}

// refusedWhole is runWhole for a command the person's rules refuse: exit 8,
// class refused, and the plugin's reason in place of the core's sentence.
func refusedWhole(t *testing.T, reason string, args ...string) map[string]any {
	t.Helper()
	out, code := runWhole(t, args...)
	assert.Equal(t, 8, code, "%v", out)
	assert.Equal(t, "refused", out["error_class"])
	assert.Equal(t, retailRequirement, out["requirement"])
	assert.Equal(t, reason, out["reason"])
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "Something went wrong on this device")
	return out
}

func TestAnOrderTheRulesRefuseSaysWhichRule(t *testing.T) {
	approvedRetail(t)
	pack := retailPackPath(t)
	notRefundable := strings.Replace(v1Opening, `"refundable": true`, `"refundable": false`, 1)
	require.NotEqual(t, v1Opening, notRefundable)
	const cardRule = "Your rules only let me spend $10 or more with a card payment I know is refundable, and this isn't one."
	for name, c := range map[string]struct {
		price, limit int64
		opening      string
		reason       string
	}{
		"over the limit": {6000, 5000, v1Opening,
			"This costs $60.00, more than the $50.00 you set, so I did not order it. Nothing was ordered or paid. If you want it at this price, tell me your new limit."},
		"no limit": {4000, 0, v1Opening,
			"You set no limit for this order, so your rules don't let me place it. Nothing was ordered or paid. If you want it, tell me the most you want to spend."},
		"payment type": {4000, 5000, notRefundable,
			cardRule + " Nothing was ordered or paid. You can place the order yourself."},
		"both, and no advice that clears only one": {6000, 5000, notRefundable,
			"This costs $60.00, more than the $50.00 you set, so I did not order it. " + cardRule + " Nothing was ordered or paid."},
	} {
		t.Run(name, func(t *testing.T) {
			out := refusedWhole(t, c.reason, "admit", "--deal", packDeal(t, c.price, c.limit, c.opening), "--pack", pack)
			assert.Equal(t, "LIMIT", out["verdict"])
		})
	}

	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	out := refusedWhole(t, "This shop is on your list of shops not to buy from. Nothing was ordered or paid.",
		"admit", "--deal", packDeal(t, 4000, 5000, v1Opening), "--pack", pack)
	assert.Equal(t, "NO", out["verdict"])
}

// The other rows, and an order in another currency, whose rule has no $10.
func TestEveryRetailRowHasItsWords(t *testing.T) {
	w := evidencecli.BuiltinWording()
	limited := func(cur string) retailWire {
		return retailWire{Amount: "60.00", Currency: cur, BuyerLimit: &retailLimit{Amount: "50.00", Currency: "USD"}}
	}
	const end = " Nothing was ordered or paid."
	for name, c := range map[string]struct {
		rows  []string
		order retailWire
		card  *servedCard
		want  string
	}{
		"ruling":      {[]string{"adverse-adjudication"}, limited("USD"), nil, "Your records show a ruling against this shop in the last 180 days, so your rules don't let me buy from it." + end},
		"conflicting": {[]string{"no-conflicting-deal"}, limited("USD"), nil, "Your records and this shop's disagree about an earlier purchase, so your rules don't let me buy from it." + end},
		"currency": {[]string{"buyer-limit"}, limited("EUR"), nil,
			"This is charged in EUR, and the limit you set is in USD, so I can't tell that it is within your limit." + end + " If you want it, tell me your limit in EUR."},
		"card in EUR": {[]string{"refundable-card"}, limited("EUR"), nil,
			"Your rules only let me pay in EUR with a card payment I know is refundable, and this isn't one." + end + " You can place the order yourself."},
		"card in BTC": {[]string{"refundable-card"}, limited("BTC"), nil,
			"Your rules only let me spend 10,000 sat or more with a card payment I know is refundable, and this isn't one." + end + " You can place the order yourself."},
		"History card, two rows, said once": {[]string{"card-verified", cardFreshRow}, limited("USD"), &servedCard{State: servedCardFailed, Reason: "its signature does not check"},
			"This shop showed a History card that did not pass your rules: its signature does not check." + end},
		"untied History card": {[]string{"card-verified"}, limited("USD"), &servedCard{State: servedCardUntied, Reason: cardNotTied + ": its site did not answer"},
			"I couldn't check the History card this shop showed: " + cardNotTied + ": its site did not answer." + end},
		"a row with no words": {[]string{"new-row"}, limited("USD"), nil, "Your rules don't let me place this order." + end},
	} {
		t.Run(name, func(t *testing.T) {
			dec := admission.Decision{Verdict: "LIMIT", Rows: []admission.RowResult{{Row: "deny-list", Result: admission.Pass, Effect: "none"}}}
			for _, r := range c.rows {
				dec.Rows = append(dec.Rows, admission.RowResult{Row: r, Result: "fail", Effect: "LIMIT"})
			}
			assert.Equal(t, c.want, refusedOrderReason(w, dec, c.order, c.card))
		})
	}
	assert.Equal(t, "10000 sat", wireMoney("0.00010000000", "BTC"))
	assert.Equal(t, "¥5000", wireMoney("5000", "JPY"))
}

// A refusal before anything is evaluated prints one result object of its own.
func TestARetailRefusalBeforeEvaluationSaysWhy(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	pack := retailPackPath(t)
	dealID := packDeal(t, 4000, 5000, v1Opening)
	const notYet = "You haven't approved the shopping rules yet, so I can't place this order. Nothing was ordered or paid."
	out := refusedWhole(t, notYet, "admit", "--deal", dealID, "--pack", pack)
	assert.Equal(t, notYet, out["say"])
	assert.Equal(t, true, out["hold"])
	assert.Contains(t, out["error"], "deal pack approve")

	underRetail := engineOutput(t, "GO", true, func(out map[string]any) {
		out["pack"] = map[string]any{"id": "asg/admission_retail/1.0.0", "digest": retailPacks["asg/admission_retail/1.0.0"]}
		out["admit"].(map[string]any)["pack_digest"] = retailPacks["asg/admission_retail/1.0.0"]
	})
	refusedWhole(t, "This order has to be checked against your shopping rules first, and it wasn't. Nothing was ordered or paid.",
		"admit", "--deal", dealID, "--input", underRetail)

	refused, err := approveRetail(t, keys, "refuse")
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, refused, "You said no to the shopping rules, so I can't place orders under them.")
}

func TestPackApproveWithNoApproverKeySaysSo(t *testing.T) {
	newV1Side(t)
	stub := homeStub(t, "no-approver-stub", "echo '{}'")
	trustRoots(t, filepath.Dir(stub))
	pinChecker(t, map[string]any{"command": []string{stub}, "protocol": evidencecli.CheckProtocol})
	refusedWhole(t, "You can't approve the shopping rules here yet, because this setup has no key for your own answers. Until it does, I can't place orders under them.",
		"pack", "approve", "--pack", retailPackPath(t))
}

// A send the rules stop goes through the settle command and the store: the
// reason still reaches the result.
func TestASendTheRulesStopSaysWhy(t *testing.T) {
	dealID := retailAgreed(t, 4000, 5000)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPay(4100, "USD", "card", true, kettleWho)))
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	out, code := runWhole(t, "settle", "--deal", dealID, "--sent", "--check", check["check_id"].(string), "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	assert.Equal(t, 8, code, "%v", out)
	assert.Contains(t, out["reason"], "you put this shop on your deny list")
	assert.NotContains(t, out["say"], "Something went wrong")
}
