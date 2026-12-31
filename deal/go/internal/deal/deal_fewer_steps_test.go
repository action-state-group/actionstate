package deal

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Inputs a run was refused for, though the program had all it needed
// (actionstate#4515).
func TestInputsNoLongerRefused(t *testing.T) {
	amount := int64(6000)
	pay := func(rail string) error {
		return checkAuthorizedMax(dealSnapshot{Action: "pay", AmountMinor: &amount, Recourse: &dealRecourse{Rail: rail}}, "")
	}
	for _, rail := range []string{"invoice", "bank_transfer"} {
		assert.NoError(t, pay(rail), rail)
	}
	for _, rail := range []string{"card", "wallet", ""} {
		assert.ErrorContains(t, pay(rail), "authorized_max_minor", rail)
	}
}

// Without a maximum, the limit still binds the amount of a pushed payment.
func TestTheLimitBindsAPushedPaymentWithNoMaximum(t *testing.T) {
	limit, amount := int64(6000), int64(9000)
	for _, rail := range []string{"invoice", "bank_transfer"} {
		state := dealState{intent: dealIntent{MaxTotalMinor: &limit, Asked: dealTerms{Currency: "USD"}}}
		r := evaluateDeal(state, dealSnapshot{Action: "pay", AmountMinor: &amount, Recourse: &dealRecourse{Rail: rail}})
		assert.True(t, slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Rule == "over_limit" }), "%s: %v", rail, r.Differences)
	}
}

// The yes comes with the send, or with the check that follows: recorded first,
// under the note's rules, and a yes that does not fit sends nothing.
func TestTheYesComesWithTheNextCall(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"terms":{"item":"kettle","price_minor":500,"currency":"USD"},"payment_ref":"hash-1"}`))
	require.NotEqual(t, true, out["proceed"], "%v", out)
	check := out["check_id"].(string)
	card := writeJSON(t, out["card"].(string))
	send := []string{"settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash"}
	assert.Contains(t, v1Err(t, append(send, "--said", "yes")...), "--shown-card")
	assert.Contains(t, v1Err(t, append(send, "--said", "yes", "--shown-card", writeJSON(t, "another card"))...), "card")
	assert.Contains(t, v1Err(t, append(send, "--said", "  ", "--shown-card", card)...), "--said")
	assert.Contains(t, v1Err(t, "check", "--ask", "--input", writeJSON(t, `{"amount":"5"}`), "--said", "yes"), "does not go with --ask")
	kept := afterYes(true, cli.ErrPending)
	assert.ErrorIs(t, kept, cli.ErrPending)
	assert.ErrorContains(t, kept, "without --approve, --said and --shown-card")
	assert.ErrorIs(t, afterYes(true, cli.ErrConflict), cli.ErrConflict)
	sent := dealRun(t, append(send, "--said", "yes", "--shown-card", card)...)
	assert.NotNil(t, sent["sent"], "%v", sent)
}

// One call records and agrees an order. Refused part way, it names the
// commands left, and they finish it; run again, it makes no second offer.
func TestOneCallRecordsAndAgreesAnOrder(t *testing.T) {
	approvedRetail(t)
	opening := writeJSON(t, v1Opening)
	call := func(out, intent string) []string {
		return []string{"offer", "--input", writeJSON(t, retailOffer(4000)), "--out", out,
			"--intent", writeJSON(t, intent), "--opening", opening, "--pack", retailPackPath(t)}
	}
	const request = `{"verbatim":"a lamp","max_total_minor":10000,"asked":{"item":"lamp"}}`
	out := filepath.Join(t.TempDir(), "offer.json")
	done := dealRun(t, call(out, request)...)
	assert.Equal(t, []any{"offer", "request", "admission", "agreement"}, done["recorded"], "%v", done)
	assert.Contains(t, v1Err(t, call(out, request)...), "names a new file")
	assert.Contains(t, v1Err(t, "offer", "--input", writeJSON(t, retailOffer(4000)), "--intent", writeJSON(t, request)), "--opening")

	taken := filepath.Join(t.TempDir(), "offer.json")
	require.NoError(t, os.WriteFile(taken+".agreement", []byte("x"), 0o600))
	assert.Contains(t, v1Err(t, call(taken, request)...), "offer.json.agreement exists")
	assert.NoFileExists(t, taken)
	stopped := filepath.Join(t.TempDir(), "offer.json")
	refusal := v1Err(t, call(stopped, `{"verbatim":""}`)...)
	var id, offer string
	for _, m := range regexp.MustCompile("deal note --deal (\\S+)|deal agree (\\S+)").FindAllStringSubmatch(refusal, -1) {
		id, offer = id+m[1], offer+m[2]
	}
	require.NotEmpty(t, id, refusal)
	require.NotEmpty(t, offer, refusal)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, request), "--opening", opening)
	assert.Equal(t, "GO", dealRun(t, "admit", "--deal", id, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offer, "--out", stopped+".agreement")
}

// A written report makes the checkpoint it needs: nothing else is run.
func TestAWrittenReportCutsItsOwnCheckpoint(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":500,"authorized_max_minor":500,"payment_ref":"r"}`))
	dealRun(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID), "after its last checkpoint")
	// A shared copy waits as before.
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "the other side", "--bundle", filepath.Join(t.TempDir(), "shared.json")), "after its last checkpoint")
	page := filepath.Join(t.TempDir(), "receipt.html")
	dealRun(t, "report", "--deal", h.dealID, "--html", page)
	assert.FileExists(t, page)
}
