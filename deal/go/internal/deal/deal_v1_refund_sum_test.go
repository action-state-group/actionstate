// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
)

// `deal settle --sent` shows the sum of a refund less a fee before it sends:
// a $90 check amount written after a $10 fee shows as $80 (actionstate#743).
func TestRefundSum(t *testing.T) {
	cancel := func(total, fee int64) *xdealv1.CheckBody {
		return &xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "cancel", CancelledAmountMinor: &total, FeeMinor: &fee, Currency: "USD"}}
	}
	reverses := "sha256:received"
	assert.Equal(t, "refund: $100.00 less the $10.00 fee = $90.00", refundSum(reverses, cancel(10000, 1000)))
	assert.Equal(t, "refund: $90.00 less the $10.00 fee = $80.00", refundSum(reverses, cancel(9000, 1000)))
	assert.Empty(t, refundSum(reverses, cancel(9000, 0)))
	assert.Empty(t, refundSum("", cancel(9000, 1000)))
}
