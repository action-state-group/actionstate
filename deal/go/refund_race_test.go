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

func raceRef(c string) json.RawMessage {
	return json.RawMessage(`{"type":"ln.payment_hash","value":"` + strings.Repeat(c, 64) + `"}`)
}

// Of two refunds of one leg sent at once, the one stored second is refused,
// whether the first is still in flight or already sealed (actionstate#4489).
func TestTwoRefundsOfOneLegAtOnce(t *testing.T) {
	for name, settleInner := range map[string]bool{"the first in flight": false, "the first sealed": true} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			_, seller, dealID := agreedFull(t)
			received, err := seller.store.Settle(ctx, dealID, payeeIn(LegSettled))
			require.NoError(t, err)
			_, err = seller.store.SealJournal(ctx, dealID, JournalStep{Kind: xdealv1.TypeIntent, Build: func(StepFacts) (StepParts, error) {
				return StepParts{Record: &JournalRecord{RecordType: xdealv1.TypeIntent, Body: map[string]any{"verbatim_commitment": nonceOf("seller intent"), "allowed": []any{"cancel"}}}}, nil
			}})
			require.NoError(t, err)
			cancelCheck := func(label string) string {
				cancelled := int64(6000)
				card := nonceOf(label + " card")
				seller.tick()
				checked, err := seller.store.Check(ctx, dealID, CheckIn{Check: xdealv1.CheckBody{CheckBody: dealprofile.CheckBody{Action: "cancel", CancelledAmountMinor: &cancelled, Currency: "USD"}}, Verdict: passVerdict(card)})
				require.NoError(t, err)
				seller.tick()
				_, err = seller.store.SealJournal(ctx, dealID, approvalStep(checked.Verdict, card, nonceOf(label+" said")))
				require.NoError(t, err)
				seller.tick()
				return checked.Check
			}
			first, second := cancelCheck("first"), cancelCheck("second")
			_, err = seller.store.SendPayment(ctx, dealID, SendIn{Check: first, Reverses: received.Digest, PaymentRef: raceRef("1"),
				Binding: func() (json.RawMessage, error) {
					_, err := seller.store.SendPayment(ctx, dealID, SendIn{Check: second, Reverses: received.Digest, PaymentRef: raceRef("2")})
					require.NoError(t, err)
					if settleInner {
						seller.tick()
						_, err = seller.store.Settle(ctx, dealID, SettleIn{Check: second, Reverses: received.Digest, Status: LegSettled, PaymentRef: raceRef("2")})
						require.NoError(t, err)
					}
					return nil, nil
				}})
			var refused *InputError
			require.ErrorAs(t, err, &refused)
			assert.Equal(t, CodeSettleRefunded, refused.Code)
			send, err := seller.store.SendOf(ctx, dealID, first)
			require.NoError(t, err)
			assert.Nil(t, send)
		})
	}
}

// Two payments of one approved check cannot both be sent: the store keys a
// send on its check.
func TestTwoPaymentsOfOneCheckAtOnce(t *testing.T) {
	ctx := t.Context()
	buyer, _, dealID := agreedBuyerFirst(t)
	check := paidCheck(t, buyer, dealID, "pay")
	_, err := buyer.store.SendPayment(ctx, dealID, SendIn{Check: check, PaymentRef: raceRef("1"),
		Binding: func() (json.RawMessage, error) {
			_, err := buyer.store.SendPayment(ctx, dealID, SendIn{Check: check, PaymentRef: raceRef("2")})
			require.NoError(t, err)
			return nil, nil
		}})
	require.Error(t, err)
	send, err := buyer.store.SendOf(ctx, dealID, check)
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("2", 64), send.Ref)
}
