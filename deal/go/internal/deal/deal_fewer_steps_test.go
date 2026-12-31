package deal

import (
	"path/filepath"
	"slices"
	"strings"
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

// Several pieces at a price each that is the order's total: the total typed as
// the price of one.
func TestAnOfferWithTheTotalAsThePriceOfOneIsRefused(t *testing.T) {
	newV1Side(t)
	offer := func(price string) []string {
		body := strings.Replace(v1OfferInput, `"currency": "USD"}`, `"currency": "USD", "quantity": 3, "price_minor": `+price+`}`, 1)
		return []string{"offer", "--input", writeJSON(t, body), "--out", filepath.Join(t.TempDir(), "offer.json")}
	}
	err := v1Err(t, offer("6000")...)
	for _, part := range []string{"quantity is 3", "$180.00", "$60.00"} {
		assert.Contains(t, err, part)
	}
	dealRun(t, offer("2000")...)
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

// One call records and agrees an order; run again it goes on with the same deal.
func TestOneCallRecordsAndAgreesAnOrder(t *testing.T) {
	approvedRetail(t)
	out := filepath.Join(t.TempDir(), "offer.json")
	opening := writeJSON(t, v1Opening)
	call := func(intent string) []string {
		return []string{"offer", "--input", writeJSON(t, retailOffer(4000)), "--out", out,
			"--intent", writeJSON(t, intent), "--opening", opening, "--pack", retailPackPath(t)}
	}
	const request = `{"verbatim":"a lamp","max_total_minor":10000,"asked":{"item":"lamp"}}`
	assert.Contains(t, v1Err(t, call(`{"verbatim":""}`)...), "run the same command again")
	done := dealRun(t, call(request)...)
	assert.Equal(t, []any{"offer", "request", "admission", "agreement"}, done["recorded"], "%v", done)
	again := dealRun(t, call(request)...)
	assert.Equal(t, done["deal_id"], again["deal_id"])
	assert.Contains(t, v1Err(t, "offer", "--input", writeJSON(t, retailOffer(4000)), "--intent", writeJSON(t, request)), "--opening")
	// Another order, or another request, is not taken for this one.
	assert.Contains(t, v1Err(t, "offer", "--input", writeJSON(t, retailOffer(3000)), "--out", out, "--intent", writeJSON(t, request), "--opening", opening), "another --out")
	assert.Contains(t, v1Err(t, call(`{"verbatim":"two lamps"}`)...), "another --out")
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
