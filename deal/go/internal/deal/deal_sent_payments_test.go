package deal

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A later command with only the store says first that a payment was sent, on
// settlement and on list (actionstate#4564).
func TestASentPaymentIsSaidBySettlementAndList(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	assert.Nil(t, dealRun(t, "settlement", "--deal", h.dealID)["payments_sent"], "nothing sent yet")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")

	out := dealRun(t, "settlement", "--deal", h.dealID)
	said, _ := out["payments_sent"].([]any)
	require.Len(t, said, 1, "%v", out)
	assert.Regexp(t, `^A payment of \$45 to .+ is recorded as sent on [A-Z][a-z]{2} \d+, \d{4}; its result is not recorded yet\. Check the payment service or account it was sent from before sending it again\.$`, said[0])

	list, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err, list)
	assert.Contains(t, list, "is recorded as sent")
	plain, err := invoke(t, "", "--profile", "deal", "deal", "list")
	require.NoError(t, err, plain)
	assert.Contains(t, plain, h.dealID+": A payment of $45")
}

// A payment recorded as failed is not said as sent, and is said as failed
// where no row shows it.
func TestAFailedPaymentIsNotSaidAsSent(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--out", filepath.Join(t.TempDir(), "leg.json"))
	dealRun(t, "tick", "--unless-scheduled")
	out := dealRun(t, "settlement", "--deal", h.dealID)
	assert.NotContains(t, fmt.Sprint(out["payments_sent"]), "recorded as sent")
	withSession(t, func(s *dealSession) {
		said, err := s.paymentsSent(t.Context(), h.dealID, false)
		require.NoError(t, err)
		require.Len(t, said, 1)
		assert.Regexp(t, `^A send of \$45 to .+ is recorded as failed\.$`, said[0])
		said, err = s.paymentsSent(t.Context(), h.dealID, true)
		require.NoError(t, err)
		assert.Empty(t, said)
	})
}

// "Recorded as sent" needs a send whose step reads, or a settled result's
// record: anything else is a send that was started (actionstate#4564).
func TestASendThatCannotBeShownIsNotSaidAsSent(t *testing.T) {
	for name, damage := range map[string]string{
		"a result whose record is not in the book": `UPDATE deal_v1_sends SET leg_digest='gone' WHERE deal_id=?`,
		"an open send whose step cannot be read":   `UPDATE deal_v1_events SET local='null' WHERE deal_id=? AND n=(SELECT event_n FROM deal_v1_sends WHERE deal_id=deal_v1_events.deal_id)`,
	} {
		t.Run(name, func(t *testing.T) {
			h, check := buyerChecked(t, v1LnHash)
			dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
			h.buyer.act(t)
			withSession(t, func(s *dealSession) {
				_, err := s.db.ExecContext(t.Context(), damage, h.dealID)
				require.NoError(t, err)
				said, err := s.paymentsSent(t.Context(), h.dealID, false)
				require.NoError(t, err)
				require.Len(t, said, 1)
				assert.Contains(t, said[0], "was started")
				assert.Contains(t, said[0], "its result isn't known")
				assert.NotContains(t, said[0], "recorded as sent")
			})
		})
	}
}

// A settled record shows the send even where the step no longer reads.
func TestASettledPaymentWithAnUnreadableStepIsStillSaidAsSent(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	h.buyer.act(t)
	withSession(t, func(s *dealSession) {
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_events SET local='null' WHERE deal_id=? AND n=(SELECT event_n FROM deal_v1_sends WHERE deal_id=deal_v1_events.deal_id)`, h.dealID)
		require.NoError(t, err)
		said, err := s.paymentsSent(t.Context(), h.dealID, false)
		require.NoError(t, err)
		require.Len(t, said, 1)
		assert.Contains(t, said[0], "is recorded as sent")
		assert.NotContains(t, said[0], "isn't known")
	})
}
