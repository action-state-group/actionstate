// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// failedOnce is sentOnce with the payment then recorded as failed.
func failedOnce(t *testing.T) (h *handshakeV1, second, checker string) {
	t.Helper()
	h, second, checker, check := sentOnce(t)
	dealRun(t, append([]string{"settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--payment-ref", "A-1001", "--out", filepath.Join(t.TempDir(), "leg.json")}, kettleRef...)...)
	return h, second, checker
}

// The warning about a failed payment stays where the stored amount is put
// back, and gives the amount that is sealed.
func TestAFailedPaymentKeepsItsWarning(t *testing.T) {
	for name, edit := range map[string]func(t *testing.T, h *handshakeV1){
		"its amount put back": func(t *testing.T, h *handshakeV1) {
			execStore(t, `UPDATE deal_v1_events SET local=json_set(local,'$.act.amount_minor',3000,'$.act.direction','out') WHERE deal_id=? AND kind='act'`, h.dealID)
		},
		"its sent amount lowered": func(t *testing.T, h *handshakeV1) {
			execStore(t, `UPDATE deal_v1_sends SET amount_minor=100 WHERE deal_id=?`, h.dealID)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, second, _ := failedOnce(t)
			edit(t, h)
			said := mustJSONString(t, dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay)))
			assert.Contains(t, said, "An earlier payment of $30 to this seller")
		})
	}
}

// A payment step added after the payment, resting on the real yes but on no
// sealed record, is not counted; nor is a step that is there twice.
func TestAStepOnNoRecordOfItsOwnIsNoPayment(t *testing.T) {
	unsealed := "'" + strings.Repeat("ab", 32) + "'"
	for name, digest := range map[string]string{"an unsealed one": unsealed, "the payment twice": "e.record_digest"} {
		t.Run(name, func(t *testing.T) {
			h, second, checker, _ := sentOnce(t)
			execStore(t, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type)
				SELECT e.deal_id, l.n+1, 'act', json_set(e.local,'$.n',l.n+1,'$.prev',l.record_digest), `+digest+`, NULL, e.record_type
				FROM deal_v1_events e, (SELECT n, record_digest FROM deal_v1_events WHERE deal_id=? ORDER BY n DESC LIMIT 1) l
				WHERE e.deal_id=? AND e.kind='act'`, h.dealID, h.dealID)
			dealRun(t, "check", "--deal", second, "--input", writeJSON(t, cardPay))
			assert.Len(t, paymentsGiven(t, checker), 1)
			assert.Contains(t, dealErr(t, "check", "--deal", h.dealID, "--input", writeJSON(t, cardPay)), "(payment) in deal "+h.dealID+" no longer match")
		})
	}
}

// A second observation of a refund already counted is the same refund: a step
// added on it does not count it again.
func TestARefundObservedTwiceIsCountedOnce(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	paid := dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))["digest"].(string)
	refund := func(ref string, extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--reverses", paid, "--payment-ref-type", "ln.payment_hash", "--payment-ref", strings.Repeat(ref, 32),
			"--received", "2000", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "r.json")}, extra...)
	}
	first := dealRun(t, refund("71")...)["digest"].(string)
	// Observed a minute later, so the two observations differ.
	before := cli.Clock()
	cli.Clock = func() time.Time { return before.Add(time.Minute) }
	t.Cleanup(func() { cli.Clock = func() time.Time { return before } })
	replaced := dealRun(t, refund("71", "--supersedes", first)...)["digest"].(string)
	execStore(t, `INSERT INTO deal_v1_events (deal_id, n, kind, local, record_digest, payload, record_type)
		SELECT e.deal_id, l.n+1, 'act', json_set(e.local,'$.n',l.n+1,'$.prev',l.record_digest), ?, NULL, e.record_type
		FROM deal_v1_events e, (SELECT n, record_digest FROM deal_v1_events WHERE deal_id=? ORDER BY n DESC LIMIT 1) l
		WHERE e.deal_id=? AND e.kind='act' AND json_extract(e.local,'$.act.reverses') IS NOT NULL`, replaced, h.dealID, h.dealID)
	assert.Contains(t, dealErr(t, refund("72")...), "(payment) in deal "+h.dealID+" no longer match")
}

// Another deal's changed record, while a payment is in flight, says both that
// it may have been made and that payments stop.
func TestAPaymentInFlightIsToldPaymentsStop(t *testing.T) {
	h, _ := checkedStore(t)
	other := secondDeal(t, h, 4000)
	check := dealRun(t, "check", "--deal", other, "--input", writeJSON(t, cardPay))["check_id"].(string)
	dealRun(t, "settle", "--deal", other, "--check", check, "--sent", "--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
	msg := v1Err(t, "settle", "--deal", other, "--check", check, "--status", "settled", "--payment-ref", "A-1001", "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.Contains(t, msg, mayBeMade+" Your agent can't make payments while that is so.")
}

// A result given for a payment never counted as sent is not said to be one
// that may have been made.
func TestAResultWithNothingSentIsNotInFlight(t *testing.T) {
	h, check := checkedStore(t)
	execStore(t, `UPDATE capsule_store_artifacts SET content_bytes=CAST(replace(CAST(content_bytes AS TEXT),'"max_total_minor":5000','"max_total_minor":9000') AS BLOB)`+sealedLimit)
	msg := v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.NotContains(t, msg, "may already have been made")
	assert.NotContains(t, msg, "payment was not made")
	assert.Contains(t, msg, "No payment is recorded as sent here, and I could not record this result.")
}
