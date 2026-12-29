// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// The same refusal on the direct writer, however the body is given: a value, a
// pointer, a type that embeds it, one Validate turns into a refund, or one that
// encodes as a refund only after it was first asked.
func TestSealInBookRefusesAMarkOnARefund(t *testing.T) {
	ctx := t.Context()
	seller, dealID, _ := sellerWithIntent(t)
	// A refund that passes the profile's checks: a sealed leg's own body, made
	// to reverse it.
	_, hash := syntheticPayment("direct writer")
	_, err := seller.store.Settle(ctx, dealID, lnPayeeIn(hash, nil))
	require.NoError(t, err)
	d, err := seller.store.Deal(ctx, dealID)
	require.NoError(t, err)
	held, err := seller.store.OwnBook(ctx, d)
	require.NoError(t, err)
	body, ok := settleOf(held[len(held)-1])
	require.True(t, ok)
	_, digest, err := xdealv1.Encode(held[len(held)-1])
	require.NoError(t, err)
	reversed := xdealv1.RefTo(digest)
	refund := *body
	refund.Reverses = &reversed
	type embeds struct{ xdealv1.SettleBody }
	kept := refund
	kept.Reverses = nil
	later := &kept
	for name, in := range map[string]BookRecord{
		"a value":   {Body: refund},
		"a pointer": {Body: &refund},
		"embedded":  {Body: embeds{refund}},
		"made by Validate": {Body: later, Validate: func(xdealv1.Record) error {
			later.Reverses = &reversed
			return nil
		}},
		"encodes as a refund later": {Body: &laterRefund{then: refund}},
	} {
		in.Marks = []string{"paid"}
		_, err := seller.store.SealInBook(ctx, dealID, in)
		var refused *InputError
		if assert.ErrorAs(t, err, &refused, name) {
			assert.Equal(t, "mark", refused.Field, name)
		}
	}
}

// laterRefund encodes as a payment that reverses nothing first and as then
// afterwards.
type laterRefund struct {
	calls int
	then  xdealv1.SettleBody
}

func (*laterRefund) RecordType() string { return xdealv1.TypeSettle }

func (b *laterRefund) MarshalJSON() ([]byte, error) {
	b.calls++
	if b.calls < 3 {
		first := b.then
		first.Reverses = nil
		return json.Marshal(first)
	}
	return json.Marshal(b.then)
}
