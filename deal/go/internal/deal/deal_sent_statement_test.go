// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// The statement for the seller says "within the limit" of the deal's payments
// together, as the limit is held (actionstate#4386): the person's yes to one
// that takes them over it is never signed as within.
func TestTheStatementSaysWithinOfThePaymentsTogether(t *testing.T) {
	for name, c := range map[string]struct {
		second int
		asks   bool
		says   string
	}{
		// Nobody is asked: the person had allowed the agent to buy.
		"together at the limit":   {2000, false, xdealv1.SaysAllowedWithinLimit},
		"together over the limit": {3000, true, xdealv1.SaysApprovedOrAllowed},
	} {
		t.Run(name, func(t *testing.T) {
			h := limitedBuyer(t, "intent")
			payOn(t, h.dealID, orderPayCheck(t, h.dealID, 4000, "a4"))
			next := orderPayCheck(t, h.dealID, c.second, "a5")
			id := next["check_id"].(string)
			require.Equal(t, c.asks, next["verdict"] == "pause", "%v", next)
			sayYes(t, h.dealID, next)
			notice := filepath.Join(t.TempDir(), "notice.json")
			settledWith(t, "settle", "--deal", h.dealID, "--check", id, "--sent", "--payment-ref-type", "ln.payment_hash", "--out", notice)
			read, err := xdealv1.VerifySent([]byte(mustRead(t, notice)), nil)
			require.NoError(t, err)
			body, ok := read.Record.Body.(*xdealv1.ApprovalNoticeBody)
			require.True(t, ok, "%T", read.Record.Body)
			assert.Equal(t, c.says, body.Says)
			assert.Equal(t, int64(c.second), body.AmountMinor)
		})
	}
}
