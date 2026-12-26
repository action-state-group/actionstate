package deal

import (
	"path/filepath"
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
	assert.Contains(t, sent, "when you cancelled or returned: in your file, as your own request is dated.")
	assert.Contains(t, sent, "you tried to resolve it with the seller first: missing", "nothing shows it reached the seller")

	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--cancel-request", "--statement", "paid_as_agreed=not_met"), "goes on its own")

	// Only the buyer asks, and only the seller answers.
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--answer-cancel", asked["digest"].(string)+"=accepted"), "only the seller answers")
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--answer-cancel", "nonsense"), "DIGEST=accepted or DIGEST=refused")
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--reached-by", "email", "--cancel-request"), "goes on its own")

	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--reached-by", "email", "--out", filepath.Join(dir, "claim.json"))
	checkpointDeals(t)
	claimed := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.1")
	assert.Contains(t, claimed, "you tried to resolve it with the seller first: in your file, you recorded a claim and how you sent it; no answer recorded.")

	dealRun(t, "note", "--deal", h.dealID, "--kind", "message", "--input", writeJSON(t, `{"from":"user","text":"it is unused"}`))
	back := []string{"perform", "--deal", h.dealID, "--act", "return_unused", "--observed", "carrier_scan",
		"--carrier", "Post", "--tracking", "R123", "--out", filepath.Join(dir, "return.json")}
	assert.Contains(t, v1Err(t, back...), trackingNeedsConfirm)
	assert.NoFileExists(t, filepath.Join(dir, "return.json"))
	dealRun(t, append(back, "--confirm")...)
	checkpointDeals(t)
	returned := readinessRun(t, "--deal", h.dealID, "--dispute-readiness", "13.7")
	assert.Contains(t, returned, "how you returned the goods: in your file, as your own record states carrier and tracking; not confirmed by the carrier.")
	assert.NotContains(t, returned, "R123", "what a side typed is not repeated")

	h.seller.act(t)
	got := dealRun(t, "receive", cancel)
	assert.Equal(t, asked["digest"], got["cancel_request"], "what --answer-cancel takes")
	claim := dealRun(t, "receive", filepath.Join(dir, "claim.json"))
	require.NotEmpty(t, claim["claim"])
	answered := dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--answer", claim["claim"].(string), "--out", filepath.Join(dir, "claim-answer.json"))
	assert.Equal(t, claim["claim"], answered["answers_claim"])
	assert.Nil(t, answered["answers_dispute"])
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--cancel-request"), "only the buyer asks")
	assert.Contains(t, v1Err(t, "statement", "--deal", h.dealID, "--cancel-request", "--confirm"), "only the buyer asks")
	answer := dealRun(t, "statement", "--deal", h.dealID, "--answer-cancel", got["cancel_request"].(string)+"=accepted", "--out", filepath.Join(dir, "answer.json"))
	assert.NotEmpty(t, answer["digest"])
}
