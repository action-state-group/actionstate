package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The buyer's three commands turn rows a deal could not hold into rows it
// does: a claim's reach, a cancel request and its answer, a return's carrier.
func TestTheDisputeCommandsFillTheirRows(t *testing.T) {
	h, check := buyerCheckedFor(t, paymentOffer, 6000, v1LnHash)
	dir := t.TempDir()
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--rail", "card", "--out", filepath.Join(dir, "payer.json"))
	checkpointDeals(t)
	before := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.7")
	assert.Contains(t, before, "when you cancelled or returned: missing")
	assert.Contains(t, before, "you tried to resolve it with the seller first: missing")

	cancel := filepath.Join(dir, "cancel.json")
	// Without --confirm it only shows what it would seal.
	shown := dealRun(t, "statement", "--deal", h.dealID, "--cancel-request", "--out", cancel)
	assert.Equal(t, false, shown["sealed"])
	assert.Equal(t, cancelRequestMeans, shown["means"])
	assert.NoFileExists(t, cancel)
	assert.Equal(t, before, readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.7"), "nothing was sealed")
	asked := dealRun(t, "statement", "--deal", h.dealID, "--cancel-request", "--confirm", "--out", cancel)
	checkpointDeals(t)
	sent := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.7")
	assert.Contains(t, sent, "when you cancelled or returned: missing (your cancel request is in your file and nothing shows the seller got it)", "an unsent request dates nothing")
	assert.Contains(t, sent, "you tried to resolve it with the seller first: missing (your cancel request is in your file). Get: receive the seller's answer to your cancel request (send them its file if you have not; then `capsulectl deal receive FILE`)", "nothing shows it reached the seller")

	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--cancel-request", "--statement", "paid_as_agreed=not_met"), "goes on its own")

	// Only the buyer asks, and only the seller answers.
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--answer-cancel", asked["digest"].(string)+"=accepted"), "only the seller answers")
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--answer-cancel", "nonsense"), "DIGEST=accepted or DIGEST=refused")
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--reached-by", "email", "--cancel-request"), "goes on its own")

	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--reached-by", "email", "--out", filepath.Join(dir, "claim.json"))
	checkpointDeals(t)
	claimed := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.1")
	assert.Contains(t, claimed, "you tried to resolve it with the seller first: missing (you recorded a claim and the way you said you would send it; no answer from the seller recorded). Get: add the seller's answer when you have it. Keep the email or message you sent: this file cannot hold it yet.", "a plan is not an attempt")

	dealRun(t, "note", "--deal", h.dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"it is unused"}`))
	back := []string{"perform", "--deal", h.dealID, "--act", "return_unused", "--observed", "carrier_scan",
		"--carrier", "Post", "--tracking", "R123", "--out", filepath.Join(dir, "return.json")}
	assert.Contains(t, v1Err(t, back...), trackingNeedsConfirm)
	assert.NoFileExists(t, filepath.Join(dir, "return.json"))
	dealRun(t, append(back, "--confirm")...)
	checkpointDeals(t)
	returned := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.7")
	assert.Contains(t, returned, "how you returned the goods: missing (your own record states the carrier and tracking number; not confirmed by the carrier; no record of the seller's says when they received it).")
	assert.NotContains(t, returned, "R123", "what a side typed is not repeated")

	h.seller.act(t)
	// The seller gets the files in the order the buyer wrote them.
	dealRun(t, "receive", filepath.Join(dir, "payer.json"))
	got := dealRun(t, "receive", cancel)
	assert.Equal(t, "kept, and counted", got["record"])
	assert.Equal(t, asked["digest"], got["cancel_request"], "what --answer-cancel takes")
	claim := dealRun(t, "receive", filepath.Join(dir, "claim.json"))
	require.NotEmpty(t, claim["claim"])
	assert.Equal(t, "kept, and counted", claim["record"])
	answered := dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--answer", claim["claim"].(string), "--out", filepath.Join(dir, "claim-answer.json"))
	assert.Equal(t, claim["claim"], answered["answers_claim"])
	assert.Nil(t, answered["answers_dispute"])
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--cancel-request"), "only the buyer asks")
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--cancel-request", "--confirm"), "only the buyer asks")
	answer := dealRun(t, "statement", "--deal", h.dealID, "--answer-cancel", got["cancel_request"].(string)+"=accepted", "--out", filepath.Join(dir, "answer.json"))
	assert.NotEmpty(t, answer["digest"])

	// An accepted request is the seller's answer: it reads neither as
	// cancelled nor as refunded.
	checkpointDeals(t)
	h.buyer.act(t)
	dealRun(t, "receive", filepath.Join(dir, "claim-answer.json"))
	require.Equal(t, "kept, and counted", dealRun(t, "receive", filepath.Join(dir, "answer.json"))["record"])
	for _, reason := range []string{"13.6", "13.7"} {
		accepted := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", reason)
		t.Log("\n" + accepted)
		assert.NotContains(t, strings.ToLower(accepted), "was cancelled")
		assert.NotContains(t, accepted, "refund was paid: in your file")
		if reason == "13.6" {
			assert.Contains(t, accepted, "toward a refund: missing (the seller accepted your cancel request). Get: the seller's record of the refund. If the seller only confirms in writing that money is owed back, keep that for the bank: this check cannot read it.")
			assert.Contains(t, accepted, "does not take an accepted cancel request as proof that a credit is due; the bank may.")
		} else {
			assert.Contains(t, accepted, "resolve it with the seller first: in your file: your cancel request counts as the attempt; the seller's own record accepts it. The seller's own record answers your claim: it says the term was met.")
		}
	}
}

// A command a row prints names the deal where the command requires one.
func TestAPrintedCommandNamesTheDeal(t *testing.T) {
	got := withDealID("x (`capsulectl deal statement --statement ROW=met`), y (`capsulectl deal perform --act return_unused`, `capsulectl deal perform --carrier NAME --tracking NUMBER`, `capsulectl deal perform --help`), z (`capsulectl deal receive FILE`)", "d1")
	assert.Equal(t, "x (`capsulectl deal statement --deal d1 --statement ROW=met`), y (`capsulectl deal perform --deal d1 --act return_unused`, `capsulectl deal perform --deal d1 --carrier NAME --tracking NUMBER`, `capsulectl deal perform --help`), z (`capsulectl deal receive FILE`)", got)
}
