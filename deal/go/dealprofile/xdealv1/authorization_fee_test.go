// SPDX-License-Identifier: Apache-2.0

package xdealv1

import (
	"encoding/json"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
)

// With the buyer's accepted cancel request, a refund leg settles at least the
// amount less the fee and at most the amount before it; a $90 check with a $10
// fee is read the same way (actionstate#743).
func TestARefundLegLessItsFee(t *testing.T) {
	for _, c := range []struct {
		total, fee int64
		values     map[string]bool
	}{
		{6000, 500, map[string]bool{"5500": true, "5700": true, "6000": true, "6001": false, "7000": false, "5499": false}},
		{9000, 1000, map[string]bool{"8000": true, "9000": true, "9001": false, "10000": false, "7999": false}},
	} {
		for name, cb := range map[string]*CheckBody{
			"amount_minor":           {CheckBody: dealprofile.CheckBody{Action: "cancel", AmountMinor: &c.total, FeeMinor: &c.fee, Currency: "USD"}},
			"cancelled_amount_minor": {CheckBody: dealprofile.CheckBody{Action: "cancel", CancelledAmountMinor: &c.total, FeeMinor: &c.fee, Currency: "USD"}},
		} {
			for value, ok := range c.values {
				member := json.RawMessage(`{"amount":{"value":"` + value + `","assetCode":"USD","assetScale":2}}`)
				held, atMost := lessItsFee(cb)
				err := settledAmountHeld(member, LegPayer, held, atMost)
				assert.Equal(t, ok, err == nil, "%s %d %s: %v", name, c.total, value, err)
			}
		}
	}
}
