package deal

import (
	"context"
	"encoding/json"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// testPaymentCondition is the offer's condition that says the payment is a
// test ("yes"): the offer's author signs it, and so does the side that agrees
// (actionstate#4161).
const testPaymentCondition = "test_payment"

// orderRefTypes are the reference types a test payment may carry: an order
// number of the shop, which no payment rail made.
var orderRefTypes = map[string]bool{xdealv1.MerchantOrderType: true, "acp.order_id": true, "ucp.order_id": true}

// IsTestPayment is whether an offer says its payment is a test.
func IsTestPayment(offer *xdealv1.ProposeBody) bool {
	return offer != nil && offer.Terms.Conditions[testPaymentCondition] == "yes"
}

// ShopSaysTest is whether the shop itself signed an offer that says its
// payment is a test: it made the offer or agreed to it. An offer only the
// buyer signed is the buyer's word.
func ShopSaysTest(d *Deal, offer *xdealv1.ProposeBody) bool {
	if d == nil || !IsTestPayment(offer) {
		return false
	}
	if d.Role == "seller" {
		return d.Side == "offerer" || d.OwnAgreementID != ""
	}
	return d.Side == "acceptor" || d.CounterpartyAgreement != ""
}

// holdToTest keeps a deal whose offer says test_payment to one: its payment
// records name the simulated rail, which it returns, and a payment on another
// rail, in cash or under a rail's own reference is refused. A shop could call
// a real payment a test; this side then records none.
func (a *actDeal) holdToTest(rail, refType string) (string, error) {
	if !IsTestPayment(a.offer) {
		return rail, nil
	}
	const agreed = "this deal's offer says its payment is a test (test_payment), so "
	moved := ifMoneyMoved(a.d, a.offer)
	if rail != "" && rail != xdealv1.RailSimulated {
		return "", inputError(agreed + "it is recorded on the simulated rail only, not on " + rail + ". This payment was not recorded." + moved)
	}
	if !orderRefTypes[refType] {
		return "", inputError(agreed + "it is referenced only by the shop's order number, not by a " + refType + " reference. This payment was not sent or recorded." + moved)
	}
	return xdealv1.RailSimulated, nil
}

// ifMoneyMoved ends a refusal: what the agent says when the payment was a real
// one all the same. The shop is named only where it signed the mark.
func ifMoneyMoved(d *Deal, offer *xdealv1.ProposeBody) string {
	who := "the offer"
	if ShopSaysTest(d, offer) {
		who = "the shop"
	}
	return " If money did move, tell the person: " + who + " called this a test."
}

// refuseRealOnTest is holdToTest for every writer of a deal book, on the
// encoded record and the settlement member beside it.
func (s *Store) refuseRealOnTest(ctx context.Context, d *Deal, payload []byte, member json.RawMessage) error {
	rec, err := xdealv1.Decode(payload)
	if err != nil {
		return err
	}
	b, ok := settleOf(rec)
	// Maps, not structs: a struct field also matches a name in another case.
	var settled, ref map[string]any
	if len(member) > 0 {
		if err := json.Unmarshal(member, &settled); err != nil {
			return err
		}
		ref, _ = settled["payment_ref"].(map[string]any)
	}
	refType, _ := ref["type"].(string)
	if !ok || b.Rail == xdealv1.RailSimulated && (len(ref) == 0 || orderRefTypes[refType]) {
		return nil
	}
	held, err := s.HeldOffer(ctx, d.OfferDigest)
	if err != nil || held == nil {
		return err
	}
	if offer, _ := proposeOf(held.Record); IsTestPayment(offer) {
		return inputError("this deal's offer says its payment is a test (test_payment), so a payment record names the simulated rail and the shop's order number. This payment was not recorded." + ifMoneyMoved(d, offer))
	}
	return nil
}
