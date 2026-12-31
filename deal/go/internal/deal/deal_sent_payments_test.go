package deal

import (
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
	assert.Regexp(t, `^A payment of \$45 to .+ is recorded as sent on [A-Z][a-z]{2} \d+, \d{4}; its result is not recorded yet, so do not send it again\.$`, said[0])

	list, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err, list)
	assert.Contains(t, list, "is recorded as sent")
	plain, err := invoke(t, "", "--profile", "deal", "deal", "list")
	require.NoError(t, err, plain)
	assert.Contains(t, plain, h.dealID+": A payment of $45")
}

// A payment recorded as failed is not said as sent.
func TestAFailedPaymentIsNotSaidAsSent(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "ln.payment_hash")
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--status", "failed", "--out", filepath.Join(t.TempDir(), "leg.json"))
	dealRun(t, "tick", "--unless-scheduled")
	assert.Nil(t, dealRun(t, "settlement", "--deal", h.dealID)["payments_sent"])
}
