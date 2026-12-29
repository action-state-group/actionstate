package deal

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const failedLine = "was recorded as failed. Check that it did not go through before you pay again."

// failPaid sends the checked payment and records it as failed.
func failPaid(t *testing.T, dealID string, check map[string]any) {
	t.Helper()
	payOn(t, dealID, check)
	dealRun(t, "settle", "--deal", dealID, "--check", check["check_id"].(string), "--status", "failed", "--out", filepath.Join(t.TempDir(), "failed.json"))
}

// After a payment is marked failed the rules are still checked, it counts
// toward the limits, and a new payment to that seller asks whatever its
// amount, in the same deal and in another (actionstate#3587).
func TestAFailedPaymentStillCountsAndTheNextOneAsks(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 10000, 10000)
	first := everydayPayCheck(t, h.dealID, 6000, strings.Repeat("a1", 32))
	assert.NotContains(t, first["card"], failedLine)
	failPaid(t, h.dealID, first)

	again := everydayPayCheck(t, h.dealID, 3000, strings.Repeat("a2", 32))
	assert.Equal(t, "pause", again["verdict"])
	assert.Contains(t, again["card"], "An earlier payment of $60 to this seller on ")
	assert.Contains(t, again["card"], failedLine)
	assertCaps(t, again, "7d", "pass", 10000, 9000)

	g := againWith(t, h)
	other := everydayPayCheck(t, g.dealID, 6000, strings.Repeat("a3", 32))
	assert.Equal(t, "pause", other["verdict"])
	assert.Contains(t, other["card"], failedLine)
	assertCaps(t, other, "7d", "fail", 10000, 12000)
}

// The agent marks a payment failed and tries again: the person is asked, and
// after their yes it can be sent.
func TestARetryAfterAFailedPaymentCanBeSent(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 100000, 200000)
	failPaid(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, strings.Repeat("b1", 32)))
	retry := everydayPayCheck(t, h.dealID, 6000, strings.Repeat("b2", 32))
	require.Equal(t, "pause", retry["verdict"])
	assert.Contains(t, retry["card"], failedLine)
	payOn(t, h.dealID, retry)
}

// A refund marked failed leaves the rules checked: the next check of a
// cancel, and of a payment, reads the history (actionstate#3587).
func TestAFailedRefundLeavesTheRulesChecked(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "paid.json"))

	h.seller.act(t)
	received := dealRun(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "4500", "--receive-fee", "0", "--status", "settled", "--out", filepath.Join(t.TempDir(), "received.json"))["digest"].(string)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1Intent), "--opening", writeJSON(t, v1Opening))
	cancelCheck := func() string {
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
		require.Equal(t, "pass", out["verdict"], "%v", out)
		var d string
		withSession(t, func(s *dealSession) {
			journal, err := s.v1DealJournal(t.Context(), h.dealID)
			require.NoError(t, err)
			d = checkDigest(t, journal)
		})
		return d
	}
	refund := func(check, ref string) []string {
		return []string{"settle", "--deal", h.dealID, "--check", check, "--reverses", received, "--payment-ref-type", "ln.payment_hash", "--payment-ref", ref}
	}
	first := cancelCheck()
	dealRun(t, append(refund(first, strings.Repeat("71", 32)), "--sent")...)
	second := cancelCheck()
	assert.Contains(t, v1Err(t, append(refund(second, strings.Repeat("72", 32)), "--sent")...), "already refunded", "one refund of a leg in flight at a time")
	failedFile := filepath.Join(t.TempDir(), "rf.json")
	dealRun(t, "settle", "--deal", h.dealID, "--check", first, "--reverses", received, "--status", "failed", "--out", failedFile)
	pinEverydayLimits(t, 100000, 200000)
	next := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"cancel","amount_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"}}`))
	assert.Equal(t, "evaluated", next["rules"].(map[string]any)["status"], "%v", next["rules"])
}

// Two retries approved after one failure: once the first retry fails too, the
// second is asked about again, its approval having been given before that.
func TestASecondFailureSinceTheCheckStopsTheSend(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 100000, 200000)
	failPaid(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, strings.Repeat("c1", 32)))
	g := againWith(t, h)
	later := everydayPayCheck(t, g.dealID, 3000, strings.Repeat("c3", 32))
	require.Contains(t, later["card"], failedLine)
	failPaid(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, strings.Repeat("c2", 32)))
	_, err := answer(t, g.dealID, later["check_id"].(string), "Buy anyway", shownCard(t, later["card"].(string)))
	require.NoError(t, err)
	assert.Contains(t, v1Err(t, "settle", "--deal", g.dealID, "--check", later["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash"), "no longer passes")
}

// A retry already sent, with no result, when the next one is checked: its
// failure recorded after that check stops the send, although the line reads
// the same.
func TestAFailureRecordedAfterTheCheckStopsTheSend(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 100000, 200000)
	failPaid(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, strings.Repeat("d1", 32)))
	pending := everydayPayCheck(t, h.dealID, 6000, strings.Repeat("d2", 32))
	payOn(t, h.dealID, pending)
	g := againWith(t, h)
	later := everydayPayCheck(t, g.dealID, 6000, strings.Repeat("d3", 32))
	_, err := answer(t, g.dealID, later["check_id"].(string), "Buy anyway", shownCard(t, later["card"].(string)))
	require.NoError(t, err)
	after := cli.Clock().Add(time.Minute)
	setClock(t, func() time.Time { return after })
	dealRun(t, "settle", "--deal", h.dealID, "--check", pending["check_id"].(string), "--status", "failed", "--out", filepath.Join(t.TempDir(), "failed.json"))
	assert.Contains(t, v1Err(t, "settle", "--deal", g.dealID, "--check", later["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash"), "no longer passes")
}
