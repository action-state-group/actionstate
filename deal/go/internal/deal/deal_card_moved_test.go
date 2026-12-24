// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	movedOld   = "Your order was with Lamp Shop at lamps.example. This checkout is at other.example and "
	movedNone  = movedOld + "names no shop, so I can't tell whether it's the same shop."
	movedOther = movedOld + "says it's Other Lamps. I haven't confirmed that."
	movedSame  = movedOld + "also says it's Lamp Shop. I haven't confirmed that."
)

// A checkout that moved to another site never shows the shop the deal holds beside the new site
// (#2690, Sherlock's table): with no name or payee, or with the stored shop's own name or payee (a
// copy; compared ignoring case and extra spaces, either of name and payee), the headline names the
// site alone; a different name or payee is said beside it. Each says why, with the reason for the stop.
func TestACheckoutOnAnotherSiteNeverShowsTheStoredShopBesideIt(t *testing.T) {
	state := dealState{who: dealWho{Name: "Lamp Shop", Payee: "Lamp Shop Ltd", Domain: "lamps.example"},
		terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	state.open.Who = state.who
	amount := int64(4320)
	for _, c := range []struct {
		name     string
		snapWho  dealWho
		headline string
		sentence string
	}{
		{"no name or payee", dealWho{Domain: "other.example"}, "Pay $43.20 to other.example: desk lamp?", movedNone},
		{"another name", dealWho{Name: "Other Lamps", Domain: "other.example"}, "Pay $43.20 to Other Lamps (other.example): desk lamp?", movedOther},
		{"another payee", dealWho{Payee: "Other Lamps", Domain: "other.example"}, "Pay $43.20 to Other Lamps (other.example): desk lamp?", movedOther},
		{"another name and payee", dealWho{Name: "Other Lamps", Payee: "Other Lamps", Domain: "other.example"}, "Pay $43.20 to Other Lamps (other.example): desk lamp?", movedOther},
		{"the same name", dealWho{Name: "Lamp Shop", Domain: "other.example"}, "Pay $43.20 to other.example: desk lamp?", movedSame},
		{"the same name, case and spaces", dealWho{Name: "  LAMP   shop ", Domain: "other.example"}, "Pay $43.20 to other.example: desk lamp?", movedSame},
		{"the deal's own payee alone (a check that names the payee copies it)", dealWho{Payee: "lamp shop ltd", Domain: "other.example"}, "Pay $43.20 to other.example: desk lamp?", movedNone},
		{"a new name and the deal's own payee copied beside it", dealWho{Name: "Other Lamps", Payee: "Lamp Shop Ltd", Domain: "other.example"}, "Pay $43.20 to Other Lamps (other.example): desk lamp?", movedOther},
		{"the old name and a new payee", dealWho{Name: "Lamp Shop", Payee: "Other Lamps", Domain: "other.example"}, "Pay $43.20 to other.example: desk lamp?", movedSame},
	} {
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &c.snapWho}
		r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}},
			Differences: []dealDifference{{Question: "safety", Rule: "payee_or_contact_changed", Text: "the payee or contact changed since you first talked"}}}
		card := checkCard(cli.BuiltinWording(), state, snap, r, nil)
		assert.Equal(t, c.headline, card.Question, c.name)
		require.NotEmpty(t, card.Why, c.name)
		assert.Equal(t, c.sentence, card.Why[0], c.name+": first among the reasons")
		require.Len(t, card.Options, 1, c.name+": only Hold")
		assert.Equal(t, "hold", card.Options[0].Choice)
		assert.Empty(t, card.GoodToKnow, c.name+": not under good to know")
		if c.snapWho.Name != "Lamp Shop" && c.snapWho.Payee != "Lamp Shop Ltd" {
			assert.NotContains(t, card.Question, "Lamp Shop", c.name)
		}
	}
}

// A changed website never costs a reason that stops the payment its place, and the rail
// line stays last (evidencebook#2981).
func TestAChangedWebsiteKeepsEveryStoppingReason(t *testing.T) {
	state := dealState{who: dealWho{Name: "Lamp Shop", Domain: "lamps.example"}}
	amount := int64(4320)
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Name: "Other Lamps", Domain: "other.example"}}
	diff := func(rules ...string) []dealDifference {
		var d []dealDifference
		for _, rule := range rules {
			d = append(d, dealDifference{Question: "safety", Rule: rule})
		}
		return d
	}
	w := cli.BuiltinWording()
	for _, c := range []struct {
		rules []string
		want  []string
	}{
		{[]string{"payee_or_contact_changed", "credentials_requested", "pay_before_seeing"}, []string{"they asked for a login or a code", "you haven't seen the item yet"}},
		{[]string{"pay_before_seeing", "irreversible_rail"}, []string{"you haven't seen the item yet", "money paid this way can't be pulled back"}},
		{[]string{"payee_or_contact_changed", "credentials_requested", "irreversible_rail"}, []string{"they asked for a login or a code", "money paid this way can't be pulled back"}},
	} {
		card := checkCard(w, state, snap, dealCheckResult{Verdict: "pause", Differences: diff(c.rules...), Options: []dealOption{{ID: "hold"}}}, nil)
		require.NotEmpty(t, card.Why)
		got := card.Why[1:]
		for i, want := range c.want {
			require.Greater(t, len(got), i, "%v: %v", c.rules, card.Why)
			assert.Contains(t, got[i], want, "%v: %v", c.rules, card.Why)
		}
		assert.Len(t, got, len(c.want), "%v: %v", c.rules, card.Why)
	}
}

// The old name kept on a new website does not say who is paid: a new payee is said, with or
// without a login request (evidencebook#3061).
func TestANewPayeeBehindTheSameNameOnANewWebsiteIsSaid(t *testing.T) {
	first := dealWho{Name: "Lamp Shop", Payee: "Lamp Shop Ltd", Domain: "lamps.example"}
	state := dealState{who: first, legFirst: first}
	amount := int64(4320)
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Name: "Lamp Shop", Payee: "M. Torres", Domain: "other.example"}}
	payee := dealDifference{Question: "safety", Rule: "payee_or_contact_changed", Field: "payee"}
	login := dealDifference{Question: "safety", Rule: "credentials_requested"}
	const was = "the payee was Lamp Shop Ltd when you first talked, and is M. Torres now"
	const site = "Your order was with Lamp Shop at lamps.example. This checkout is at other.example and also says it's Lamp Shop. I haven't confirmed that."
	for _, c := range []struct {
		diffs []dealDifference
		want  []string
	}{
		{[]dealDifference{payee}, []string{site, was}},
		{[]dealDifference{payee, login}, []string{site, "they asked for a login or a code", was}},
	} {
		card := checkCard(cli.BuiltinWording(), state, snap, dealCheckResult{Action: "pay", Verdict: "pause", Differences: c.diffs, Options: []dealOption{{ID: "hold"}}}, nil)
		assert.Equal(t, c.want, card.Why)
	}

	// An earlier record on the new website already put the new payee on the deal (#3061).
	recorded := dealState{who: dealWho{Name: "Lamp Shop", Payee: "M. Torres", Domain: "other.example"}, legFirst: first}
	for _, name := range []string{"Lamp Shop", ""} {
		snap.Who = &dealWho{Name: name, Payee: "M. Torres", Domain: "other.example"}
		card := checkCard(cli.BuiltinWording(), recorded, snap, dealCheckResult{Action: "pay", Verdict: "pause", Differences: []dealDifference{payee}, Options: []dealOption{{ID: "hold"}}}, nil)
		require.Len(t, card.Why, 2, "%q", card.Why)
		assert.Equal(t, was, card.Why[1], "%q", card.Why)
	}
}

// Whatever the order's shop is recorded as, a payee the rules find changed on a new website is
// named on the card (evidencebook#3061).
func TestEveryPayeeTheRulesFindChangedOnANewWebsiteIsNamed(t *testing.T) {
	names := []string{"Lamp Shop", "Lamp Shop Ltd", "M. Torres"}
	found := 0
	for _, name := range names {
		for _, payee := range append([]string{""}, names...) {
			for _, now := range names {
				for _, newName := range append([]string{""}, names...) {
					for _, recorded := range []bool{false, true} {
						first := dealWho{Name: name, Payee: payee, Domain: "lamps.example"}
						state := dealState{who: first, legFirst: first}
						if recorded {
							state.who = dealWho{Name: name, Payee: now, Domain: "other.example"}
						}
						amount := int64(4320)
						snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Name: newName, Payee: now, Domain: "other.example"}}
						r := evaluateDeal(state, snap)
						if !slices.ContainsFunc(r.Differences, func(d dealDifference) bool { return d.Rule == "payee_or_contact_changed" && d.Field == "payee" }) {
							continue
						}
						found++
						card := checkCard(cli.BuiltinWording(), state, snap, r, nil)
						// The line about the site names the shop it claims to be, which the identity rules
						// may read as the payee itself ("Lamp Shop" for "Lamp Shop Ltd").
						text := strings.Join(card.Why, "\n")
						// What the line says of the order's own shop names nobody the payment goes to now.
						if _, after, ok := strings.Cut(text, "at lamps.example. "); ok {
							text = after
						}
						named := strings.Contains(text, now) || newName != "" && sameID("payee", newName, now) && strings.Contains(text, newName)
						assert.True(t, named, "%q %q -> %q %q recorded=%v: %q", name, payee, newName, now, recorded, text)
					}
				}
			}
		}
	}
	require.NotZero(t, found)
}

// The same site, or no site in the check, says nothing of a move.
func TestACheckOnTheSameSiteSaysNothingOfAMove(t *testing.T) {
	state := dealState{who: dealWho{Name: "Lamp Shop", Payee: "Lamp Shop Ltd", Domain: "lamps.example"}}
	amount := int64(4320)
	for _, who := range []*dealWho{nil, {}, {Domain: "LAMPS.example"}, {Domain: " lamps.example "}} {
		payee, where, moved := cardWho(state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: who})
		assert.Nil(t, moved)
		assert.Equal(t, "Lamp Shop Ltd", payee)
		assert.Contains(t, strings.ToLower(where), "lamps.example", "the site in brackets")
	}
}

// An earlier step (evidence or a change) that only moved the deal's website is not the order's shop
// moving: the card still says the order was with the shop it opened with. A deal opened with a
// website alone says "the shop".
func TestAMovedWebsiteFromAnEarlierStepAndANamelessOrderAreSaidToo(t *testing.T) {
	amount := int64(4320)
	opened := dealWho{Name: "Lamp Shop", Domain: "lamps.example"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: dealWho{Name: "Lamp Shop", Domain: "other.example"}, terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Domain: "other.example"}}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}}}
	card := checkCard(cli.BuiltinWording(), state, snap, r, nil)
	assert.Equal(t, "Pay $43.20 to other.example: desk lamp?", card.Question)
	require.NotEmpty(t, card.Why)
	assert.Equal(t, "Your order was with Lamp Shop at lamps.example. This checkout is at other.example and names no shop, so I can't tell whether it's the same shop.", card.Why[0],
		"the name still stored on the moved deal is the old shop's, not one the checkout gave")

	nameless := dealState{open: dealOpen{Who: dealWho{Domain: "stickers.example"}}, legFirst: dealWho{Domain: "stickers.example"}, who: dealWho{Domain: "stickers.example"}, terms: dealTerms{Item: "sticker", Currency: "USD"}}
	card = checkCard(cli.BuiltinWording(), nameless, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Domain: "other.example"}}, r, nil)
	require.NotEmpty(t, card.Why)
	assert.Equal(t, "Your order was with the shop at stickers.example. This checkout is at other.example and names no shop, so I can't tell whether it's the same shop.", card.Why[0])
}

// A check that names the payee copies the deal's own payee onto the snapshot; with the checkout's own
// name the card says "other", and with none it says the checkout names no shop (found by hand).
func TestTheDealsOwnPayeeCopiedOntoTheCheckIsNotTheCheckoutsClaim(t *testing.T) {
	amount := int64(4320)
	opened := dealWho{Name: "rug Shop", Domain: "rug.example"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: opened, terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}}}
	card := checkCard(cli.BuiltinWording(), state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Name: "Other Lamps", Domain: "new.example", Payee: "rug Shop"}}, r, nil)
	assert.Equal(t, "Pay $43.20 to Other Lamps (new.example): desk lamp?", card.Question)
	assert.Equal(t, "Your order was with rug Shop at rug.example. This checkout is at new.example and says it's Other Lamps. I haven't confirmed that.", card.Why[0])
	card = checkCard(cli.BuiltinWording(), state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Domain: "new.example", Payee: "rug Shop"}}, r, nil)
	assert.Equal(t, "Your order was with rug Shop at rug.example. This checkout is at new.example and names no shop, so I can't tell whether it's the same shop.", card.Why[0])
}

// A payee the deal took earlier on the order's own website is copied onto a check, and is not what
// another website says; a share that names its recipient asks about that recipient.
func TestACopiedPayeeAndANamedRecipientAreNotTheOtherWebsitesClaim(t *testing.T) {
	state := dealState{}
	state.open.Who = dealWho{Name: "lamp Shop", Domain: "lamps.example"}
	state.legFirst = state.open.Who
	state.who = dealWho{Name: "lamp Shop", Domain: "lamps.example", Payee: "Lamp Shop LLC"}
	_, _, moved := cardWho(state, dealSnapshot{Action: "pay", Who: &dealWho{Domain: "other.example", Payee: "Lamp Shop LLC"}})
	require.NotNil(t, moved)
	assert.Equal(t, "nothing", moved.kind)

	// A later change of the website alone leaves the copied payee on the deal; it is still no claim of
	// the new website's.
	state.who.Domain = "other.example"
	_, _, moved = cardWho(state, dealSnapshot{Action: "pay", Who: &dealWho{Domain: "other.example", Payee: "Lamp Shop LLC"}})
	require.NotNil(t, moved)
	assert.Equal(t, "nothing", moved.kind)

	payee, where, moved := cardWho(state, dealSnapshot{Action: "share", DisclosingTo: "platform",
		Recipient: &dealWho{Name: "Relay", Domain: "relay.example"}})
	assert.Equal(t, "Relay", payee)
	assert.Equal(t, " (relay.example)", where)
	assert.Nil(t, moved)
}

// A moved checkout that names only the order's payee is quoted as it named itself, not as the shop.
func TestAMovedCheckoutIsQuotedAsItNamedItself(t *testing.T) {
	amount := int64(4320)
	opened := dealWho{Name: "Lamp Shop", Domain: "lamps.example", Payee: "Lamp Shop Ltd"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: opened, terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}}}
	card := checkCard(cli.BuiltinWording(), state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &dealWho{Name: "Lamp Shop Ltd", Domain: "other.example"}}, r, nil)
	require.NotEmpty(t, card.Why)
	assert.Equal(t, "Your order was with Lamp Shop at lamps.example. This checkout is at other.example and also says it's Lamp Shop Ltd. I haven't confirmed that.", card.Why[0])
}
