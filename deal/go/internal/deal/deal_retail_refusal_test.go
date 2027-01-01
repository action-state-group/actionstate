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
			"This costs $60, more than the $50 you set, so I did not order it. Nothing was ordered or paid. If you want it at this price, tell me your new limit."},
		"no limit": {4000, 0, v1Opening,
			"I can't place this order until you tell me the most you want to pay. Nothing was ordered or paid."},
		"payment type": {4000, 5000, notRefundable,
			cardRule + " Nothing was ordered or paid. You can place the order yourself."},
		"both, and no advice that clears only one": {6000, 5000, notRefundable,
			"This costs $60, more than the $50 you set, so I did not order it. " + cardRule + " Nothing was ordered or paid."},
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
	notCard := func(cur string) retailWire {
		order := limited(cur)
		order.Payment = retailPayment{Rail: new("card"), Refundable: new(false)}
		return order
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
		"card in EUR": {[]string{"refundable-card"}, notCard("EUR"), nil,
			"Your rules only let me pay in EUR with a card payment I know is refundable, and this isn't one." + end + " You can place the order yourself."},
		"card in BTC": {[]string{"refundable-card"}, notCard("BTC"), nil,
			"Your rules only let me spend 10,000 sat or more with a card payment I know is refundable, and this isn't one." + end + " You can place the order yourself."},
		"History card, two rows, said once": {[]string{"card-verified", cardFreshRow}, limited("USD"), &servedCard{State: servedCardFailed, Reason: "its signature does not check"},
			"This shop showed a History card that did not pass your rules: its signature does not check." + end},
		"untied History card": {[]string{"card-verified"}, limited("USD"), &servedCard{State: servedCardUntied, Reason: cardNotTied + ": its site did not answer"},
			"I couldn't check the History card this shop showed: " + cardNotTied + ": its site did not answer, so I can't place this order." + end},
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
	assert.Equal(t, "10,000 sat", resolveBitcoin(wireMoney("0.00010000000", "BTC")))
	assert.Equal(t, "¥5,000", wireMoney("5000", "JPY"))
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
	refusedWhole(t, "I tried to check this order against your shopping rules in the wrong way, so this try decided nothing.",
		"admit", "--deal", dealID, "--input", underRetail)

	refused, err := approveRetail(t, keys, "refuse")
	require.ErrorIs(t, err, evidencecli.ErrRefused)
	assert.Contains(t, refused, "You said no to the shopping rules, so I can't place orders under them. If you change your mind, ask me to show them again.")
}

// With no profile the refusal of an engine output under the pack stays one.
func TestAWrongCommandUnderRetailIsRefusedWithNoProfile(t *testing.T) {
	newV1Side(t)
	underRetail := engineOutput(t, "GO", true, func(out map[string]any) {
		out["pack"] = map[string]any{"id": "asg/admission_retail/1.0.0", "digest": retailPacks["asg/admission_retail/1.0.0"]}
		out["admit"].(map[string]any)["pack_digest"] = retailPacks["asg/admission_retail/1.0.0"]
	})
	out, err := invokeRaw(t, "", "deal", "admit", "--deal", "deal-0123456789abcdef", "--input", underRetail)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, err.Error(), "run `deal admit --deal ID --pack PACK` instead")
	assert.NotContains(t, out, "decided nothing", "no deal was read")
}

// The evaluator marks only the first failed row that decides NO; the person
// is told of both.
func TestTwoReasonsThatRefuseTheShopAreBothSaid(t *testing.T) {
	raw, err := os.ReadFile(retailPackPath(t))
	require.NoError(t, err)
	p, err := admission.Load(raw)
	require.NoError(t, err)
	rail, yes := "card", true
	order := retailWire{Now: "2026-12-22T12:00:00Z", Amount: "40.00", Currency: "USD", Payment: retailPayment{Rail: &rail, Refundable: &yes},
		BuyerLimit: &retailLimit{Amount: "50.00", Currency: "USD"},
		Own:        &retailOwn{Exchanges: 1, Verdicts: []retailVerdict{{Adverse: true, Final: true, At: "2026-12-20T12:00:00Z", Adjudicator: strings.Repeat("a", 64)}}}}
	order.Operator.DenyListed = true
	inputs, err := json.Marshal(order)
	require.NoError(t, err)
	in, err := admission.DecodeInputs(inputs)
	require.NoError(t, err)
	assert.Equal(t, "This shop is on your list of shops not to buy from. Your records show a ruling against this shop in the last 180 days, so your rules don't let me buy from it. Nothing was ordered or paid.",
		refusedOrderReason(evidencecli.BuiltinWording(), admission.Evaluate(p, in), order, nil))
}

// A deal already agreed is never told that nothing was ordered, and an
// approval that was withdrawn is not called one never given.
func TestARefusalAfterTheAgreementDoesNotSayNothingWasOrdered(t *testing.T) {
	dealID := retailAgreed(t, 4000, 5000)
	pack := retailPackPath(t)
	dealRun(t, "pack", "withdraw", "--pack", pack)
	refusedWhole(t, "The approval this order was decided under is no longer in force, so I can't go on with this order. Nothing was paid.", "admit", "--deal", dealID, "--pack", pack)
	refusedWhole(t, "Your approval of the shopping rules is no longer in force, so I can't place this order. To use these rules again, approve them again. Nothing was ordered or paid.", "admit", "--deal", packDeal(t, 4000, 5000, v1Opening), "--pack", pack)
}

func TestThePersonsNoKeepsTheShopOnTheListAndSaysSo(t *testing.T) {
	keys := approvedRetail(t)
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	remove := []string{"pack", "deny", "--domain", "kettle.example", "--remove"}
	out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, remove...)...)
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	const no = "You said no, so this shop stays on your list of shops not to buy from."
	res := refusedWhole(t, no, append(remove, "--approval", humanAnswer(t, keys.person, answer.Payload, answer.ID, "refuse"))...)
	assert.Equal(t, no, res["say"])
	assert.Contains(t, refusedWhole(t, "This shop is on your list of shops not to buy from. Nothing was ordered or paid.",
		"admit", "--deal", packDeal(t, 4000, 5000, v1Opening), "--pack", retailPackPath(t))["verdict"], "NO", "still listed")
}

func TestPackApproveWithNoApproverKeySaysSo(t *testing.T) {
	newV1Side(t)
	stub := homeStub(t, "no-approver-stub", "echo '{}'")
	trustRoots(t, filepath.Dir(stub))
	pinChecker(t, map[string]any{"command": []string{stub}, "protocol": evidencecli.CheckProtocol})
	// The sentence may change with how a person approves, so only the pack holds it.
	refusedWhole(t, evidencecli.BuiltinWording().Entries["retail.refused.no_approver"],
		"pack", "approve", "--pack", retailPackPath(t))
}

// A send the rules stop goes through the settle command and the store: the
// reason still reaches the result.
func TestASendTheRulesStopSaysWhy(t *testing.T) {
	dealID := retailAgreed(t, 4000, 5000)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailPay(4000, "USD", "card", true, kettleWho)))
	dealRun(t, "pack", "deny", "--domain", "kettle.example")
	out, code := runWhole(t, "settle", "--deal", dealID, "--sent", "--check", check["check_id"].(string), "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	assert.Equal(t, 8, code, "%v", out)
	assert.Contains(t, out["reason"], "you put this shop on your deny list")
	assert.Contains(t, out["reason"], "I stopped before paying.")
	assert.NotContains(t, out["say"], "Something went wrong")
}

// Once a payment was sent the person is not told that nothing was paid.
func TestNothingWasPaidIsSaidOnlyWhileNoPaymentWasSent(t *testing.T) {
	pay := sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay"}}}
	assert.False(t, paymentSent([]sealedEvent{{Event: dealEvent{Kind: "open"}}, {Event: dealEvent{Kind: "act", Act: &dealAct{Action: "deliver"}}}}))
	assert.True(t, paymentSent([]sealedEvent{{Event: dealEvent{Kind: "open"}}, pay}))

	h, check := buyerChecked(t, v1LnHash)
	refused := func() string {
		var reason string
		withSession(t, func(s *dealSession) {
			d, err := s.v1DealOf(t.Context(), h.dealID)
			require.NoError(t, err)
			var r *rulesRefusal
			require.ErrorAs(t, s.refusedOrder(t.Context(), d, "retail.refused.approval_ended", "x"), &r)
			reason = r.reason
		})
		return reason
	}
	assert.Contains(t, refused(), "Nothing was paid.")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.NotContains(t, refused(), "Nothing was")
}
