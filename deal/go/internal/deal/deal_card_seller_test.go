// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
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
		{"cancel", "Cancel your sale to Example Buyer B (buyer-b.example): example bicycle?", "Cancel your order with Example Buyer B (buyer-b.example): example bicycle?", vals},
		{"cancel", "Cancel this sale to Example Buyer B (buyer-b.example)?", "Cancel this with Example Buyer B (buyer-b.example)?", noItem},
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
// that the seller's own order is confirmed; the button says Accept. The commit is under the floor, so it pauses.
func TestASellersCommitCardAcceptsTheBuyersOrder(t *testing.T) {
	dealFixture(t)
	saleID, _ := newSale(t)
	thread := buyerThread(t, saleID, "buyer-b.example")
	check := dealRun(t, "check", "--deal", thread, "--input", writeJSON(t, `{"action":"commit","amount_minor":150000,"terms":{"item":"example bicycle","quantity":1,"price_minor":150000}}`))
	require.Equal(t, "pause", check["verdict"], "%v", check)
	text, _ := check["approval_text"].(string)
	assert.Contains(t, text, "Accept the order from Example Buyer (buyer-b.example): example bicycle?")
	assert.NotContains(t, text, "Confirm your order")
	labels := sellerOptionLabels(t, check)
	assert.Contains(t, labels, "Accept anyway", "the seller's button")
	assert.NotContains(t, labels, "Confirm anyway")
	assert.NotContains(t, text, "this seller", "a seller's card names the other side a buyer")
}

// The seller's side of the words a person reads after the button and in the reasons.
func TestASellersCardWordsOnTheOtherLines(t *testing.T) {
	w := cli.BuiltinWording()
	assert.Equal(t, "Accept", w.Line("card.button.commit.seller", nil))
	assert.Equal(t, "Accept anyway", w.Line("card.button.commit.anyway.seller", nil))
	assert.Equal(t, "Got it, you OK'd accepting the order. I'll accept it next.", w.Line("say.approval.proceed.commit.seller", nil))
	assert.Equal(t, "first time dealing with this buyer", w.Line("card.why.first_dealing.seller", nil))
	assert.Equal(t, "first time dealing with this seller", w.Line("card.why.first_dealing", nil), "the buyer's reason is unchanged")
	assert.Equal(t, "Confirm", w.Line("card.button.commit", nil), "the buyer's button is unchanged")
}

// sellerOptionLabels are the labels of the options a sale thread's check offers.
func sellerOptionLabels(t *testing.T, check map[string]any) []string {
	t.Helper()
	raw, err := json.Marshal(check["options"])
	require.NoError(t, err)
	var opts []struct {
		Label string `json:"label"`
	}
	require.NoError(t, json.Unmarshal(raw, &opts))
	var out []string
	for _, o := range opts {
		out = append(out, o.Label)
	}
	return out
}
