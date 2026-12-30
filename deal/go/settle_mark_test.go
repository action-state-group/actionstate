// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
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

// The send of a marked refund is refused before anything is stored, so the
// money does not leave for a leg Settle would refuse.
func TestSendPaymentRefusesAMarkOnARefund(t *testing.T) {
	ctx := t.Context()
	// The offer names "paid" for the refunder, so only the refund refuses it.
	_, seller, dealID, held := agreedOn(t, func(t *testing.T, key string) xdealv1.ProposeBody {
		offer := fullOffer(t, key)
		offer.TermsRows.Named["paid"] = xdealv1.Named{Side: xdealv1.RoleSeller, Latest: offer.TermsRows.Named["shipped"].Latest}
		return offer
	})
	seller.receiveAgreement(held)
	received, err := seller.store.Settle(ctx, dealID, payeeIn(LegSettled))
	require.NoError(t, err)
	_, err = seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("seller intent"), "allowed": []any{"cancel"}}}}, nil
	}})
	require.NoError(t, err)
	cancelled, fee := int64(6000), int64(500)
	card := nonceOf("cancel card")
	seller.tick()
	checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "cancel", CancelledAmountMinor: &cancelled, FeeMinor: &fee, Currency: "USD"}},
		Verdict: passVerdict(card)})
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, card, nonceOf("said")))
	require.NoError(t, err)
	seller.tick()
	refundFeeGuard = false
	t.Cleanup(func() { refundFeeGuard = true })
	refund := SendIn{Check: checked.Check, Reverses: received.Digest, Marks: []string{"paid"},
		PaymentRef: json.RawMessage(`{"type":"ln.payment_hash","value":"` + strings.Repeat("7", 64) + `"}`)}
	_, err = seller.store.SendPayment(ctx, dealID, refund)
	var refused *InputError
	if assert.ErrorAs(t, err, &refused) {
		assert.Equal(t, "mark", refused.Field)
		assert.Contains(t, refused.Reason, "does not go with a refund")
	}
	send, err := seller.store.SendOf(ctx, dealID, checked.Check)
	require.NoError(t, err)
	assert.Nil(t, send, "nothing was stored")
	refund.Marks = nil
	_, err = seller.store.SendPayment(ctx, dealID, refund)
	require.NoError(t, err)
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
	if b.calls < 4 {
		first := b.then
		first.Reverses = nil
		return json.Marshal(first)
	}
	return json.Marshal(b.then)
}
