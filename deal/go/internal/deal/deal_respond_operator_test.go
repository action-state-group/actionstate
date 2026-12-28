package deal

import (
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
)

// An answer to the adjudicator carries the records the other side signed, each
// with the operator label that side chose. A shop with a one-word name whose
// label holds it must not stop the buyer answering.
func TestTheOtherSidesOperatorLabelIsNotAPrivateValue(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-1", Open: &dealOpen{Who: dealWho{Name: "Tallbrook"}}}}}
	received := func(label string) string {
		return `"extensions":{"other":"text","x-deal-v1":{"book":{"received":{"records":{"d":{"record":{"operator":"` + label + `"}}}}}}}`
	}
	gate := func(s string) error { return dealShareGate([]byte(s), events, dealprofile.AudienceAdjudicator) }

	copied := "{" + received("ard-tallbrook") + "}"
	assert.Error(t, dealPageGate([]byte(copied), events), "the label holds the shop's name")
	assert.NoError(t, gate(copied))
	// The file for the adjudicator wraps the bundle.
	assert.NoError(t, gate(`{"bundle":`+copied+`}`))

	assert.NoError(t, dealShareGate([]byte(copied), events, dealprofile.AudienceCounterparty), "the label is the counterparty's own")
	// A copy for anyone else would name the shop: the same bytes are refused.
	for _, audience := range []string{dealprofile.AudienceAudit, dealprofile.AudienceKeep, "public"} {
		assert.Error(t, dealShareGate([]byte(copied), events, audience), audience)
	}

	// The same text anywhere else is still refused, also when the label is
	// the name itself.
	assert.Error(t, gate(`{"note":"Tallbrook",`+received("ard-tallbrook")+`}`))
	assert.Error(t, gate(`{"note":"Tallbrook",`+received("Tallbrook")+`}`))
	// A record of this party's own is not the other side's.
	assert.Error(t, gate(`{"records":[{"operator":"ard-tallbrook"}]}`))
	assert.Error(t, gate(`{"records":[{"operator":"ard-tallbrook","seq":1}],`+received("ard-tallbrook")+`}`), "also with the same label")
	// A label is matched as written, escaped or not.
	for _, label := range []string{"ard-tallbrook&co", `ard-tallbrook\u0026co`} {
		assert.NoError(t, gate("{"+received(label)+"}"), label)
	}
	// The other side's other books are theirs too.
	assert.NoError(t, gate(`{"extensions":{"x-deal-v1":{"book":{"received_other":[{"records":{"d":{"record":{"operator":"ard-tallbrook"}}}}]}}}}`))
}
