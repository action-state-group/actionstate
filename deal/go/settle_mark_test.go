// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A refund carries no mark: marked "paid" it would be the named record the
// terms' dates hang on (actionstate#3483). It is refused before anything is
// sealed, on what you pay back and on what you received back.
func TestSettleRefusesAMarkOnARefund(t *testing.T) {
	ctx := t.Context()
	seller, dealID, _ := sellerWithIntent(t)
	_, hash := syntheticPayment("refund mark")
	for name, check := range map[string]string{"received back": "", "paid back": "a check"} {
		in := lnPayeeIn(hash, nil)
		in.Reverses, in.Check, in.Marks = nonceOf("receipt"), check, []string{"paid"}
		_, err := seller.store.Settle(ctx, dealID, in)
		var refused *InputError
		if assert.ErrorAs(t, err, &refused, name) {
			assert.Equal(t, "mark", refused.Field, name)
			assert.Contains(t, refused.Reason, "does not go with a refund", name)
		}
	}
}
