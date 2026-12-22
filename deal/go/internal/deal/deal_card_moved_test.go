// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// A checkout that moved to another site never shows the shop the deal holds beside the new site
// (#2690): the new name or payee the checkout gives is said; with neither, the card names the site
// alone and says the shop's name isn't confirmed.
func TestACheckoutOnAnotherSiteNeverShowsTheStoredShopBesideIt(t *testing.T) {
	w := cli.BuiltinWording()
	state := dealState{who: dealWho{Name: "Lamp Shop", Payee: "Lamp Shop Ltd", Domain: "lamps.example"}}
	amount := int64(4320)
	for _, c := range []struct {
		name, who, payee, where string
		moved                   bool
		snapWho                 dealWho
	}{
		{"new name", "", "Other Lamps", " (other.example)", false, dealWho{Name: "Other Lamps", Domain: "other.example"}},
		{"new payee", "", "Other Lamps Inc", " (other.example)", false, dealWho{Payee: "Other Lamps Inc", Domain: "other.example"}},
		{"both", "", "Other Lamps Inc", " (other.example)", false, dealWho{Name: "Other Lamps", Payee: "Other Lamps Inc", Domain: "other.example"}},
		{"neither", "", "other.example", "", true, dealWho{Domain: "other.example"}},
		{"same site", "", "Lamp Shop Ltd", " (LAMPS.example)", false, dealWho{Domain: "LAMPS.example"}},
		{"no site in the check", "", "Lamp Shop Ltd", " (lamps.example)", false, dealWho{}},
	} {
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &c.snapWho}
		payee, where, moved := cardWho(state, snap)
		assert.Equal(t, c.payee, payee, c.name)
		assert.Equal(t, c.where, where, c.name)
		assert.Equal(t, c.moved, moved, c.name)
		if c.snapWho.Domain != "" && c.snapWho.Domain != "LAMPS.example" {
			assert.NotContains(t, payee, "Lamp Shop", c.name+": the stored shop is not said of the new site")
		}
	}
	assert.Equal(t, "The checkout named no shop at other.example, so I can't say whose shop it is.", w.Line("card.who.name_unconfirmed", cli.V{"domain": "other.example"}))
}

// The whole pay card of a moved checkout with no name: the new site alone, and the note.
func TestThePayCardOfAMovedCheckoutNamesTheSiteAndSaysTheShopIsUnconfirmed(t *testing.T) {
	w := cli.BuiltinWording()
	state := dealState{who: dealWho{Name: "Lamp Shop", Domain: "lamps.example"}, terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	amount := int64(4320)
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Domain: "other.example"}}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}}, Differences: []dealDifference{{Question: "safety", Rule: "recipient_changed", Text: "the payee or contact changed since you first talked"}}}
	card := checkCard(w, state, snap, r, nil)
	assert.Equal(t, "Pay $43.20 to other.example: desk lamp?", card.Question)
	assert.NotContains(t, card.Question, "Lamp Shop")
	assert.Contains(t, card.GoodToKnow, "The checkout named no shop at other.example, so I can't say whose shop it is.")
}
