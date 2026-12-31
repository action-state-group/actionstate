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

// feeCheck is a yes to a cancel check of 60.00 with the given fee.
func feeCheck(t *testing.T, seller *side, dealID, label string, fee int64) string {
	t.Helper()
	cancelled := int64(6000)
	card := nonceOf(label + " card")
	seller.tick()
	checked, err := seller.store.Check(t.Context(), dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "cancel", CancelledAmountMinor: &cancelled, FeeMinor: &fee, Currency: "USD"}},
		Verdict: passVerdict(card)})
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.SealJournal(t.Context(), dealID, approvalStep(checked.Verdict, card, nonceOf(label+" said")))
	require.NoError(t, err)
	seller.tick()
	return checked.Check
}

// acceptCancel has the buyer ask to cancel and the seller accept it.
func acceptCancel(t *testing.T, buyer, seller *side, dealID string) string {
	t.Helper()
	buyer.tick()
	asked, err := buyer.store.Statement(t.Context(), dealID, StatementIn{CancelRequest: true})
	require.NoError(t, err)
	_, err = seller.shelf.Receive(t.Context(), asked.Pair, nil)
	require.NoError(t, err)
	seller.tick()
	_, err = seller.store.Statement(t.Context(), dealID, StatementIn{AnswerCancel: asked.Digest, CancelAnswer: "accepted"})
	require.NoError(t, err)
	return asked.Digest
}

// The buyer bears a cancellation fee only when the buyer cancelled, which the
// seller's accepted answer to their request says (actionstate#743).
func TestTheFeeIsTheBuyersOnlyWhenTheBuyerCancelled(t *testing.T) {
	ctx := t.Context()
	buyer, seller, dealID := agreedFull(t)
	received, err := seller.store.Settle(ctx, dealID, payeeIn(LegSettled))
	require.NoError(t, err)
	_, err = seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("seller intent"), "allowed": []any{"cancel"}}}}, nil
	}})
	require.NoError(t, err)
	ref := func(c string) json.RawMessage {
		return json.RawMessage(`{"type":"ln.payment_hash","value":"` + strings.Repeat(c, 64) + `"}`)
	}
	send := func(check, c string) (PaymentSent, error) {
		return seller.store.SendPayment(ctx, dealID, SendIn{Check: check, Reverses: received.Digest, PaymentRef: ref(c)})
	}

	early := feeCheck(t, seller, dealID, "early", 500)
	_, err = send(early, "1")
	assert.Contains(t, inputReason(t, err), "no accepted cancel request")

	asked := acceptCancel(t, buyer, seller, dealID)
	// Accepted after the check: that check still does not have it.
	_, err = send(early, "1")
	assert.Contains(t, inputReason(t, err), "no accepted cancel request")

	_, err = send(feeCheck(t, seller, dealID, "too big", 6000), "2")
	assert.Contains(t, inputReason(t, err), "nothing is owed back")

	check := feeCheck(t, seller, dealID, "after", 500)
	sent, err := send(check, "3")
	require.NoError(t, err)
	assert.Equal(t, int64(5500), sent.AmountMinor)
	seller.tick()
	leg, err := seller.store.Settle(ctx, dealID, SettleIn{Check: check, Reverses: received.Digest, Status: LegSettled, PaymentRef: ref("3")})
	require.NoError(t, err)
	assert.False(t, leg.AmountNotChecked)
	require.NotNil(t, leg.Authorization)
	assert.Empty(t, leg.Authorization.AmountNotHeld)

	// Exactly what was owed is not listed; more than it is, with both sums. The
	// sender only sends what is owed, so the larger send is written in.
	above, err := seller.store.RefundsAboveOwed(ctx, dealID)
	require.NoError(t, err)
	assert.Empty(t, above)
	_, err = seller.store.cfg.DB.ExecContext(ctx, `UPDATE deal_v1_sends SET amount_minor=6000 WHERE deal_id=? AND check_digest=?`, dealID, check)
	require.NoError(t, err)
	above, err = seller.store.RefundsAboveOwed(ctx, dealID)
	require.NoError(t, err)
	assert.Equal(t, []RefundAboveOwed{{Refunded: 6000, Owed: 5500, Currency: "USD"}}, above)
	_, err = seller.store.cfg.DB.ExecContext(ctx, `UPDATE deal_v1_sends SET amount_minor=5500 WHERE deal_id=? AND check_digest=?`, dealID, check)
	require.NoError(t, err)

	// One accepted request covers one refund with a fee, even accepted again.
	_, err = seller.store.Statement(ctx, dealID, StatementIn{AnswerCancel: asked, CancelAnswer: "accepted",
		Statements: []xdealv1.StatementItem{{Row: "paid_as_agreed", Value: "met"}}})
	require.NoError(t, err)
	_, err = send(feeCheck(t, seller, dealID, "again", 500), "4")
	assert.Contains(t, inputReason(t, err), "no accepted cancel request")
}

// Two refunds judged at the same time would both find the one accepted
// request unused: the send that is stored second is refused (actionstate#743).
func TestTwoRefundsAtOnceCannotBothUseOneCancelRequest(t *testing.T) {
	ctx := t.Context()
	buyer, seller, dealID := agreedFull(t)
	received, err := seller.store.Settle(ctx, dealID, payeeIn(LegSettled))
	require.NoError(t, err)
	// A second payment in, so the two refunds reverse different legs.
	more := payeeIn(LegSettled)
	more.PaymentRef = json.RawMessage(`{"type":"ln.payment_hash","value":"` + strings.Repeat("d", 64) + `"}`)
	other, err := seller.store.Settle(ctx, dealID, more)
	require.NoError(t, err)
	require.NotEqual(t, received.Digest, other.Digest)
	_, err = seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
		return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("seller intent"), "allowed": []any{"cancel"}}}}, nil
	}})
	require.NoError(t, err)
	ref := func(c string) json.RawMessage {
		return json.RawMessage(`{"type":"ln.payment_hash","value":"` + strings.Repeat(c, 64) + `"}`)
	}
	acceptCancel(t, buyer, seller, dealID)
	first := feeCheck(t, seller, dealID, "first", 500)
	second := feeCheck(t, seller, dealID, "second", 500)
	_, err = seller.store.SendPayment(ctx, dealID, SendIn{Check: first, Reverses: received.Digest, PaymentRef: ref("1"),
		Binding: func() (json.RawMessage, error) {
			_, err := seller.store.SendPayment(ctx, dealID, SendIn{Check: second, Reverses: other.Digest, PaymentRef: ref("2")})
			require.NoError(t, err)
			return nil, nil
		}})
	assert.Contains(t, inputReason(t, err), "another refund was sent")
	send, err := seller.store.SendOf(ctx, dealID, first)
	require.NoError(t, err)
	assert.Nil(t, send)
}

// The seller's statement alone does not show the buyer cancelled: the request
// it names must be held (actionstate#743).
func TestAnAcceptedStatementNamingAnUnheldRequestDoesNotCount(t *testing.T) {
	ctx := t.Context()
	buyer, seller, dealID := agreedFull(t)
	asked := acceptCancel(t, buyer, seller, dealID)
	accepted := func(digest string) int {
		r := xdealv1.Record{Body: &xdealv1.StatementBody{Names: &xdealv1.StatementNames{CancelRequest: &xdealv1.Ref{Digest: digest}}, Answer: "accepted"}}
		r.Block.At = "2000-01-01T00:00:00Z"
		n, err := seller.store.acceptedCancels(ctx, dealID, []xdealv1.Record{r}, "2000-01-01T00:00:00Z")
		require.NoError(t, err)
		return n
	}
	assert.Equal(t, 1, accepted(asked))
	assert.Zero(t, accepted(nonceOf("a request nobody holds")))
}
