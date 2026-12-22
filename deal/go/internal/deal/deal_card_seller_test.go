// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The same action reads differently from the side that sells: the seller accepts or cancels an
// order from the buyer, the buyer confirms or cancels their own order with the seller.
func TestACardQuestionAndDenialReadFromTheSignersSide(t *testing.T) {
	w := cli.BuiltinWording()
	vals := cli.V{"payee": "Example Buyer B", "where": " (buyer-b.example)", "item": "example bicycle"}
	noItem := cli.V{"payee": "Example Buyer B", "where": " (buyer-b.example)", "item": ""}
	for _, c := range []struct {
		action, seller, buyer string
		v                     cli.V
	}{
		{"commit", "Accept the order from Example Buyer B (buyer-b.example): example bicycle?", "Confirm your order with Example Buyer B (buyer-b.example): example bicycle?", vals},
		{"commit", "Accept this order from Example Buyer B (buyer-b.example)?", "Confirm this with Example Buyer B (buyer-b.example)?", noItem},
		{"cancel", "Cancel the order from Example Buyer B (buyer-b.example): example bicycle?", "Cancel your order with Example Buyer B (buyer-b.example): example bicycle?", vals},
		{"cancel", "Cancel this order from Example Buyer B (buyer-b.example)?", "Cancel this with Example Buyer B (buyer-b.example)?", noItem},
	} {
		snap := dealSnapshot{Action: c.action}
		assert.Equal(t, c.seller, cardQuestion(w, snap, c.v, true), c.action+" seller")
		assert.Equal(t, c.buyer, cardQuestion(w, snap, c.v, false), c.action+" buyer")
	}
	snap := dealSnapshot{Action: "commit"}
	assert.Equal(t, "I won't accept this order from Example Buyer B (buyer-b.example).", cardDenial(w, snap, vals, true))
	assert.Equal(t, "I won't confirm this with Example Buyer B (buyer-b.example).", cardDenial(w, snap, vals, false))
	// An action with no seller wording reads the same on both sides; an offer is only the seller's.
	assert.Equal(t, "Send Example Buyer B an offer?", cardQuestion(w, dealSnapshot{Action: offerAction}, vals, true))
	assert.Equal(t, cardQuestion(w, dealSnapshot{Action: "pay"}, vals, false), cardQuestion(w, dealSnapshot{Action: "pay"}, vals, true))
	// The changes question is the changes themselves, on either side.
	assert.Equal(t, cardQuestion(w, dealSnapshot{Action: "changes"}, cli.V{"changes": "x"}, false), cardQuestion(w, dealSnapshot{Action: "changes"}, cli.V{"changes": "x"}, true))
}

// A seller's card for a commit on a sale thread says the order is accepted from the buyer, never
// that the seller's own order is confirmed.
func TestASellersCommitCardAcceptsTheBuyersOrder(t *testing.T) {
	dealFixture(t)
	saleID, _ := newSale(t)
	thread := buyerThread(t, saleID, "buyer-b.example")
	check := dealRun(t, "check", "--deal", thread, "--input", writeJSON(t, `{"action":"commit","amount_minor":190000,"terms":{"item":"example bicycle","quantity":1,"price_minor":190000}}`))
	card, _ := check["approval_text"].(string)
	require.NotEmpty(t, card, "%v", check)
	assert.Contains(t, card, "Accept the order from Example Buyer (buyer-b.example): example bicycle?")
	assert.NotContains(t, card, "Confirm your order")
}
