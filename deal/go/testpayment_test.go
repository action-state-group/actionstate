package deal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// No writer of a deal book records a real payment on a deal whose offer says
// its payment is a test: not a receipt, not a record sealed directly
// (actionstate#4161).
func TestATestDealTakesNoRealPayment(t *testing.T) {
	ctx := t.Context()
	buyer, seller, id, ba := agreedOn(t, func(t *testing.T, key string) xdealv1.ProposeBody {
		o := fullOffer(t, key)
		o.Terms.Conditions = map[string]string{testPaymentCondition: "yes"}
		return o
	})
	seller.receiveAgreement(ba)
	order := json.RawMessage(`{"type":"ucp.order_id","value":"ord_1"}`)

	for name, in := range map[string]SettleIn{
		"another rail":       {Rail: "card", PaymentRef: order},
		"a rail's reference": {PaymentRef: json.RawMessage(`{"type":"ln.payment_hash","value":"` + strings.Repeat("ab", 32) + `"}`)},
		"cash":               {PaymentRef: json.RawMessage(`{"type":"` + xdealv1.CashType + `","value":""}`)},
	} {
		in.Status, in.Received = LegSettled, 6000
		_, err := seller.store.Settle(ctx, id, in)
		assert.ErrorContains(t, err, "says its payment is a test", name)
		assert.ErrorContains(t, err, "If money did move, tell the person: the shop called this a test.", name)
	}
	check := xdealv1.RefTo(strings.Repeat("e", 64))
	for member, rail := range map[string]string{`{"status":"settled"}`: "card", `{"payment_ref":{"type":"ln.payment_hash"}}`: xdealv1.RailSimulated,
		`{"payment_ref":{"type":"ln.payment_hash","Type":"ucp.order_id"}}`: xdealv1.RailSimulated} {
		_, err := buyer.store.SealInBook(ctx, id, BookRecord{Body: xdealv1.SettleBody{Leg: xdealv1.LegPayer, Statements: []xdealv1.StatementItem{}, Check: &check, Rail: rail},
			Members: map[string]json.RawMessage{"settlement": json.RawMessage(member)}})
		assert.ErrorContains(t, err, "says its payment is a test", member)
		assert.ErrorContains(t, err, "If money did move, tell the person: the shop called this a test.", member)
	}

	got, err := seller.store.Settle(ctx, id, SettleIn{Status: LegSettled, Received: 6000, PaymentRef: order})
	require.NoError(t, err)
	body, ok := settleOf(got.Record)
	require.True(t, ok)
	assert.Equal(t, xdealv1.RailSimulated, body.Rail)
}

// The refusal names the shop only where it signed the mark.
func TestTheRefusalNamesTheShopOnlyWhereItSigned(t *testing.T) {
	offer := &xdealv1.ProposeBody{}
	offer.Terms.Conditions = map[string]string{testPaymentCondition: "yes"}
	alone := &Deal{Role: "buyer", Side: "offerer", OwnAgreementID: "a"}
	assert.Contains(t, ifMoneyMoved(alone, offer), "the offer called this a test")
	alone.CounterpartyAgreement = "b"
	assert.Contains(t, ifMoneyMoved(alone, offer), "the shop called this a test")
}
