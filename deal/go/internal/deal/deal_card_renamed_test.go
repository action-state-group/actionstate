package deal

import (
	"encoding/json"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The same website giving another name keeps Hold and Pay, and asks about the name it gives (#2732).
func TestASameSiteWithAnotherNameAsksAboutThatName(t *testing.T) {
	amount := int64(4320)
	opened := dealWho{Name: "pen Shop", Domain: "pen.example", Payee: "pen Shop", Phone: "+1 555 0100"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: opened, terms: dealTerms{Item: "desk lamp", Currency: "USD"}}
	name := dealDifference{Question: "safety", Rule: "payee_or_contact_changed", Field: "name", Text: "x"}
	phone := dealDifference{Question: "safety", Rule: "payee_or_contact_changed", Field: "phone", Text: "x"}
	const line = "Your order was with pen Shop. This checkout is on the same website, pen.example, but says it's Pen Traders. I can't tell whether they're the same shop."
	plain := cli.BuiltinWording().Line("card.why.payee_changed", nil)
	card := func(who dealWho, diffs ...dealDifference) cli.Ask {
		r := dealCheckResult{Verdict: "pause", Options: []dealOption{{ID: "hold"}, {ID: "proceed"}}, Differences: diffs}
		return checkCard(cli.BuiltinWording(), state, dealSnapshot{Action: "pay", AmountMinor: &amount, Who: &who}, r, nil)
	}

	// The call puts the checkout's new name as the payee.
	c := card(dealWho{Name: "Pen Traders", Domain: "pen.example", Payee: "Pen Traders"}, name)
	assert.Equal(t, "Pay $43.20 to Pen Traders (pen.example): desk lamp?", c.Question)
	require.NotEmpty(t, c.Why)
	assert.Equal(t, line, c.Why[0])
	assert.NotContains(t, c.Why, plain)
	assert.Len(t, c.Options, 2)

	c = card(dealWho{Name: "Pen Traders", Payee: "Pen Traders"}, name, phone)
	assert.Equal(t, []string{line, "their contact details changed since you first talked"}, c.Why, "a contact changed too")

	for _, who := range []dealWho{{Name: "  PEN   shop ", Payee: "pen Shop"}, {Payee: "Pen shop"}} {
		c = card(who, phone)
		assert.NotContains(t, c.Why[0], "same website", "case and spaces are not another name")
	}
	c = card(dealWho{Payee: "M. Torres"}, name)
	assert.Equal(t, "the payee was pen Shop when you first talked, and is M. Torres now", c.Why[0], "a switched payee is said as a payee change")
	assert.Equal(t, "Pay $43.20 to M. Torres (pen.example): desk lamp?", c.Question)

	code := dealDifference{Question: "safety", Rule: "verification_code_request", Text: "x"}
	c = card(dealWho{Name: "Pen Traders", Payee: "M. Torres"}, name, code)
	require.Len(t, c.Why, 3, "both reasons that stop the payment are said (evidencebook#2981)")
	assert.Equal(t, line, c.Why[0])
	assert.NotEqual(t, plain, c.Why[1], "a code request is not pushed off the card")
	assert.Equal(t, "the payee was pen Shop when you first talked, and is M. Torres now", c.Why[2])

	c = card(dealWho{Name: "Pen Traders", Payee: "M. Torres"}, name, code, dealDifference{Rule: "rules_escalate"})
	require.Len(t, c.Why, 4)
	assert.Equal(t, "the payee was pen Shop when you first talked, and is M. Torres now", c.Why[2], "a stopping reason stands above the rules: %v", c.Why)

	c = card(dealWho{Name: "Pen Traders", Payee: "M. Torres"}, name)
	assert.Equal(t, []string{line, "the payee was pen Shop when you first talked, and is M. Torres now"}, c.Why, "a new name and a third payee are both said")
	assert.Equal(t, "Pay $43.20 to M. Torres (pen.example): desk lamp?", c.Question)

	c = card(dealWho{Name: "Pen Traders", Domain: "other.example", Payee: "pen Shop"}, name)
	assert.Contains(t, c.Why[0], "This checkout is at other.example", "another website is a move")
}

// Only a new name, on the order's own website, stands as the payee a check is about.
func TestARenamedCheckoutIsThePayeeChecked(t *testing.T) {
	opened := dealWho{Name: "pen Shop", Domain: "pen.example", Payee: "Pen Holdings"}
	state := dealState{open: dealOpen{Who: opened}, legFirst: opened, who: opened}
	assert.Equal(t, "Pen Traders", renamedCheckout(state, &dealWho{Name: "Pen Traders"}))
	changed := dealState{open: state.open, legFirst: opened, who: dealWho{Name: "Pen Traders", Domain: "pen.example", Payee: "Pen Holdings"}}
	assert.Equal(t, "Pen Traders", renamedCheckout(changed, nil), "a rename noted before the check")
	// After a switch to another shop, that shop is the one compared with: its own payee is no rename.
	switched := dealWho{Name: "Cup Shop", Domain: "pen.example", Payee: "Market Payments"}
	after := dealState{open: state.open, legFirst: switched, who: switched}
	assert.Empty(t, renamedCheckout(after, &dealWho{Payee: "Market Payments"}))
	for _, who := range []*dealWho{nil, {}, {Name: " PEN  shop"}, {Name: "pen holdings"}, {Name: "pen Shop LLC"}, {Name: "Pen Traders", Payee: "M. Torres"}, {Name: "Pen Traders", Domain: "other.example"}} {
		assert.Empty(t, renamedCheckout(state, who), "%+v", who)
	}
}

// A yes to the renamed shop covers a payment to that name and no other (#2732).
func TestTheYesToARenamedShopCoversThatNameOnly(t *testing.T) {
	for _, repeated := range []string{"", `,"payee":"pen Shop"`, "noted"} {
		t.Run("payee"+repeated, func(t *testing.T) { yesToARenamedShop(t, repeated) })
	}
}

func yesToARenamedShop(t *testing.T, repeated string) {
	dealFixture(t)
	opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":5000}}`))
	id := opened["deal_id"].(string)
	who := `,"who":{"name":"Pen Traders","domain":"pen.example"` + repeated + `}`
	if repeated == "noted" {
		// The rename was noted before the check, which then names no one.
		who = ""
		dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"checkout page","who":{"name":"Pen Traders"}}`))
	}
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320`+who+`,"recourse":{"rail":"card","refundable":true}}`))
	assert.Contains(t, check["card"], "to Pen Traders (pen.example)")
	assert.Contains(t, check["card"], "Your order was with pen Shop.")
	yes := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	require.Equal(t, true, yes["proceed"])
	old := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"pen Shop","amount_minor":4320}`))
	assert.Equal(t, "the payee differs from the one checked", old["reason"])
	third := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Pen Outlet","amount_minor":4320}`))
	assert.Equal(t, "the payee differs from the one checked", third["reason"])
	paid := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Pen Traders","amount_minor":4320}`))
	assert.Equal(t, yes["capsule_id"], paid["authorized_by"])
}

// After the user switches shop, both lines compare with the shop switched to, and after a switch
// back with the first shop again.
func TestTheShopLinesFollowASwitch(t *testing.T) {
	dealFixture(t)
	opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":5000}}`))
	id := opened["deal_id"].(string)
	card := func(name, domain string) string {
		check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"name":"`+name+`","domain":"`+domain+`"},"recourse":{"rail":"card","refundable":true}}`))
		return check["card"].(string)
	}
	to := func(name, domain string) {
		dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"`+domain+`","who":{"name":"`+name+`","domain":"`+domain+`"}}`))
	}
	to("cup Shop", "cup.example")
	assert.Contains(t, card("Cup Traders", "cup.example"), "Your order was with cup Shop. This checkout is on the same website, cup.example")
	assert.Contains(t, card("cup Shop", "cups.example"), "Your order was with cup Shop at cup.example.")
	// The last card named cups.example, so a switch back needs a card that names pen.example first.
	card("pen Shop", "pen.example")
	to("pen Shop", "pen.example")
	assert.Contains(t, card("Pen Traders", "pen.example"), "Your order was with pen Shop. This checkout is on the same website, pen.example")
	assert.Contains(t, card("pen Shop", "pens.example"), "Your order was with pen Shop at pen.example.")
}

// A website is compared as the identity rules compare it: letter case and a trailing dot make no
// other site.
func TestATrailingDotIsTheSameSite(t *testing.T) {
	dealFixture(t)
	opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":5000}}`))
	id := opened["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"name":"Pen Traders","domain":"PEN.example."},"recourse":{"rail":"card","refundable":true}}`))
	assert.Contains(t, check["card"], "This checkout is on the same website")
	assert.NotContains(t, check["card"], "This checkout is at")
	yes := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	paid := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Pen Traders","amount_minor":4320}`))
	assert.Equal(t, yes["capsule_id"], paid["authorized_by"])
}

// A name noted with another website is not said of the order's own, and binds nothing there.
func TestANameFromAnotherSiteIsNotSaidOfThisOne(t *testing.T) {
	dealFixture(t)
	opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":5000}}`))
	id := opened["deal_id"].(string)
	dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"a message","who":{"name":"Other Traders","domain":"other.example"}}`))
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"pen.example"},"recourse":{"rail":"card","refundable":true}}`))
	assert.Contains(t, check["card"], "to pen Shop (pen.example)")
	assert.Contains(t, check["card"], "I read another shop name, Other Traders, for another website, other.example. This payment is to pen Shop.")
	assert.NotContains(t, check["card"], "the payee or contact changed")
	// The JSON names the payee the yes binds, as the card does.
	recipient, ok := check["recipient"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "pen Shop", recipient["name"])
	yes := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	other := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Other Traders","amount_minor":4320}`))
	assert.Equal(t, "the payee differs from the one checked", other["reason"])
	paid := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"pen Shop","amount_minor":4320}`))
	assert.Equal(t, yes["capsule_id"], paid["authorized_by"])
}

// A check that names only another website asks about that website and takes no yes (#2789).
func TestACheckNamingOnlyAnotherSiteTakesNoYes(t *testing.T) {
	dealFixture(t)
	opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":5000}}`))
	id := opened["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"other.example"},"recourse":{"rail":"card","refundable":true}}`))
	assert.Contains(t, check["card"], "This checkout is at other.example and names no shop")
	assert.Contains(t, check["card"], "to other.example:")
	options, err := json.Marshal(check["options"])
	require.NoError(t, err)
	assert.NotContains(t, string(options), "proceed")
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	assert.Error(t, err, out)
}

// A payment checked with no payee at all covers no named one.
func TestAPaymentCheckedWithNoPayeeCoversNoNamedOne(t *testing.T) {
	dealFixture(t)
	opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"domain":"stickers.example"},"terms":{"item":"sticker","price_minor":400,"currency":"USD"},"intent":{"verbatim":"buy a sticker","max_total_minor":500}}`))
	id := opened["deal_id"].(string)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":400,"authorized_max_minor":400,"recourse":{"rail":"card","refundable":true}}`))
	named := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Someone Else","amount_minor":400}`))
	assert.Equal(t, "the payee differs from the one checked", named["reason"])
}

// A name noted with another website says nothing of a third payee, or of a third website.
func TestANameFromElsewhereKeepsThePayeeWarningAndNeverNamesTheRecipient(t *testing.T) {
	for _, c := range []struct{ name, who, recipient string }{
		{"a third payee named", `{"domain":"pen.example","payee":"M. Torres"}`, "M. Torres"},
		{"a third website", `{"domain":"checkout.example"}`, "pen Shop"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dealFixture(t)
			opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":5000}}`))
			id := opened["deal_id"].(string)
			dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"a message","who":{"name":"Other Traders","domain":"other.example"}}`))
			check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":`+c.who+`,"recourse":{"rail":"card","refundable":true}}`))
			recipient, ok := check["recipient"].(map[string]any)
			require.True(t, ok)
			assert.Equal(t, c.recipient, recipient["name"])
			if c.name == "a third payee named" {
				assert.Contains(t, check["card"], "to M. Torres (pen.example)")
				assert.Contains(t, check["card"], "This payment is to M. Torres.")
				assert.Contains(t, check["card"], "The payee was pen Shop when you first talked, and is M. Torres now.")
			}
		})
	}
}

// Another website than the order's offers Hold only, with retail rules or without (#2789), and a
// payee recorded with another website is neither shown nor bound for the order's own (#2779).
func TestAnotherWebsiteOffersHoldOnlyAndItsPayeeStaysThere(t *testing.T) {
	open := func(t *testing.T) string {
		dealFixture(t)
		opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000}}`))
		return opened["deal_id"].(string)
	}
	pay := func(t *testing.T, id, who string) map[string]any {
		return dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":`+who+`,"recourse":{"rail":"card","refundable":true}}`))
	}
	t.Run("a checkout on another website", func(t *testing.T) {
		id := open(t)
		check := pay(t, id, `{"domain":"other.example"}`)
		assert.Equal(t, "pause", check["verdict"])
		options, err := json.Marshal(check["options"])
		require.NoError(t, err)
		assert.NotContains(t, string(options), "proceed")
		assert.Contains(t, string(options), "hold")
	})
	t.Run("a payee noted from another website", func(t *testing.T) {
		id := open(t)
		dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"a message","who":{"name":"Other Traders","payee":"Other Traders","domain":"other.example"}}`))
		check := pay(t, id, `{"domain":"pen.example"}`)
		assert.Contains(t, check["card"], "to pen Shop (pen.example)")
		yes := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
		other := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Other Traders","amount_minor":4320}`))
		assert.Equal(t, "the payee differs from the one checked", other["reason"])
		paid := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"pen Shop","amount_minor":4320}`))
		assert.Equal(t, yes["capsule_id"], paid["authorized_by"])
	})
}

// A payee switched to M. Torres after an earlier deal with hat Shop is M. Torres, first time,
// through check, yes and the payment (#2803).
func TestASwitchedPayeeIsTheRecipientAndFirstTimeAfterDealingWithTheShop(t *testing.T) {
	dealFixture(t)
	open := `{"type":"purchase","who":{"name":"hat Shop","domain":"hat.example"},"terms":{"item":"hat","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the hat","asked":{"item":"hat"},"max_total_minor":5000}}`
	dealRun(t, "open", "--input", writeJSON(t, open))
	id := dealRun(t, "open", "--input", writeJSON(t, open))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"name":"hat Shop","domain":"hat.example","payee":"M. Torres"},"recourse":{"rail":"card","refundable":true}}`))
	recipient, ok := check["recipient"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "M. Torres", recipient["name"])
	assert.Equal(t, true, recipient["first_time"])
	yes := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	paid := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"M. Torres","amount_minor":4320}`))
	assert.Equal(t, yes["capsule_id"], paid["authorized_by"])
}

// The other-website payee never changes what the card asks or drops the pause, and the user can
// always switch to the other website.
func TestAPayeeFromAnotherWebsiteKeepsTheCardTruthfulAndTheSwitchOpen(t *testing.T) {
	open := func(t *testing.T, who string) string {
		dealFixture(t)
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":`+who+`,"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000,"allowed":["pay"]}}`))["deal_id"].(string)
	}
	note := func(t *testing.T, id, who string) {
		dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"a message","who":`+who+`}`))
	}
	pay := func(t *testing.T, id, who string) map[string]any {
		return dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":`+who+`,"recourse":{"rail":"card","refundable":true}}`))
	}
	t.Run("a new name at the order's website", func(t *testing.T) {
		id := open(t, `{"name":"Pen Shop","domain":"pen.example","payee":"Pen Holdings"}`)
		note(t, id, `{"payee":"Other Traders","domain":"other.example"}`)
		check := pay(t, id, `{"domain":"pen.example","name":"New Pen"}`)
		card := check["card"].(string)
		assert.Contains(t, card, "to New Pen (pen.example)")
		yes := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
		paid := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"New Pen","amount_minor":4320}`))
		assert.Equal(t, yes["capsule_id"], paid["authorized_by"])
	})
	t.Run("no website at first contact", func(t *testing.T) {
		id := open(t, `{"name":"Pen Shop"}`)
		note(t, id, `{"payee":"Pen Billing","domain":"pen.example"}`)
		assert.Equal(t, "pause", pay(t, id, `{"domain":"other.example"}`)["verdict"])
	})
	t.Run("the user switches to a website already noted", func(t *testing.T) {
		id := open(t, `{"name":"Pen Shop","domain":"pen.example","email":"a@pen.example"}`)
		note(t, id, `{"domain":"newpen.example"}`)
		// The shop's move is not the user's switch: words that do not name the website are refused.
		out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"ok go on","who":{"name":"Pen Shop","domain":"newpen.example","email":"a@pen.example"}}`))
		assert.Error(t, err, out)
		dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"newpen.example","who":{"name":"Pen Shop","domain":"newpen.example","email":"a@pen.example"}}`))
		check := pay(t, id, `{"domain":"newpen.example"}`)
		options, err := json.Marshal(check["options"])
		require.NoError(t, err)
		assert.NotContains(t, string(options), `"hold"}]`)
	})
}

func TestOnlyTheTypedNameAloneNamesAWebsite(t *testing.T) {
	for _, words := range []string{"other.example", "Other.Example.", " other.example ", "\"other.example\"", "「other.example」。", "https://www.other.example", "www.other.example", "HTTPS://other.example"} {
		assert.True(t, typedSite(words, "other.example"), words)
	}
	for _, words := range []string{"no, not other.example", "don't use other.example", "is other.example a scam?", "yes", "0ther.example", "other-example.example", "shop.other.example", "other.example? no", "other.example?", "other.exampleでお願いします", "switch to other.example", "https://pen.example/other.example", "a@other.example", ""} {
		assert.False(t, typedSite(words, "other.example"), words)
	}
}

// Hold, switch, a fresh check that asks, yes, paid (#2789), with the shop's move noted first and with
// the two websites sharing an email. A bare yes switches nowhere.
func TestHoldThenTheUsersSwitchThenAsksAgainThenPays(t *testing.T) {
	for _, c := range []struct {
		name  string
		noted bool
		said  string
	}{
		{"the move noted, the user types the site", true, "newpen.example."},
		{"the sites share an email, the user types it", false, " newpen.example "},
	} {
		t.Run(c.name, func(t *testing.T) {
			dealFixture(t)
			id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Pen Shop","domain":"pen.example","email":"a@pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000,"allowed":["pay"]}}`))["deal_id"].(string)
			if c.noted {
				dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"a message","who":{"domain":"newpen.example"}}`))
			}
			input := `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"newpen.example"},"recourse":{"rail":"card","refundable":true}}`
			held := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, input))
			assert.Contains(t, held["card"], "type only newpen.example to go on there, or say no.")
			options, err := json.Marshal(held["options"])
			require.NoError(t, err)
			assert.NotContains(t, string(options), "proceed")
			intent := func(said string) (string, error) {
				return invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"`+said+`","who":{"name":"Pen Shop","domain":"newpen.example","email":"a@pen.example"}}`))
			}
			out, err := intent("ok")
			require.Error(t, err, out)
			for _, refused := range []string{"no, not newpen.example", "newpen.exampleでお願いします"} {
				out, err = intent(refused)
				require.Error(t, err, refused+out)
			}
			out, err = intent(c.said)
			require.NoError(t, err, out)
			fresh := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, input))
			assert.Equal(t, "pause", fresh["verdict"])
			assert.Contains(t, fresh["card"], "(newpen.example)")
			yes := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", fresh["check_id"].(string), "--choice", "proceed", "--said", "yes")
			paid := dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Pen Shop","amount_minor":4320}`))
			assert.Equal(t, yes["capsule_id"], paid["authorized_by"])
		})
	}
}

// The typed name switches to that website only: words naming another one switch nowhere else (#2789).
func TestTheTypedNameSwitchesToThatWebsiteOnly(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Pen Shop","domain":"pen.example","email":"a@pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000,"allowed":["pay"]}}`))["deal_id"].(string)
	held := func(site string) {
		dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"`+site+`"},"recourse":{"rail":"card","refundable":true}}`))
	}
	intent := func(site string) (string, error) {
		return invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"c.example","who":{"name":"Pen Shop","domain":"`+site+`","email":"a@pen.example"}}`))
	}
	held("b.example")
	held("c.example")
	for _, site := range []string{"b.example", "d.example"} {
		out, err := intent(site)
		require.Error(t, err, out)
	}
	out, err := intent("c.example")
	require.NoError(t, err, out)
}

// The card says what changed: the old and new payee, the contact details, or both (#2805).
func TestTheCardSaysWhichOfThePayeeAndContactChanged(t *testing.T) {
	const was, contact, plain = "he payee was Pen Shop when you first talked, and is M. Torres now.", "heir contact details changed since you first talked.", "he payee or contact changed since you first talked"
	for _, c := range []struct {
		name, open, who string
		want, not       []string
	}{
		{"the payee", `{"name":"Pen Shop","domain":"pen.example"}`, `{"payee":"M. Torres"}`, []string{was}, []string{contact, plain}},
		{"a contact", `{"name":"Pen Shop","domain":"pen.example","email":"a@pen.example"}`, `{"email":"b@pen.example"}`, []string{contact}, []string{"payee was", plain}},
		{"both", `{"name":"Pen Shop","domain":"pen.example","email":"a@pen.example"}`, `{"payee":"M. Torres","email":"b@pen.example"}`, []string{was, contact}, []string{plain}},
		{"no old payee", `{"domain":"pen.example"}`, `{"payee":"M. Torres"}`, nil, []string{"payee was"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dealFixture(t)
			id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":`+c.open+`,"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000}}`))["deal_id"].(string)
			card := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":`+c.who+`,"recourse":{"rail":"card","refundable":true}}`))["card"].(string)
			for _, s := range c.want {
				assert.Contains(t, card, s)
			}
			for _, s := range c.not {
				assert.NotContains(t, card, s)
			}
		})
	}
}

// A yes to something else after the switch does not stand for the ask the switch owes, and a second
// payee line never takes another reason's place.
func TestOnlyTheSwitchChecksYesEndsItsAsk(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000,"allowed":["pay"]}}`))["deal_id"].(string)
	input := `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"newpen.example"},"recourse":{"rail":"card","refundable":true}}`
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, input))
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"newpen.example","who":{"name":"Pen Shop","domain":"newpen.example"}}`))
	share := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"share_contact","disclosing":["address"],"disclosing_to":"counterparty","who":{"domain":"newpen.example"}}`))
	if share["verdict"] == "pause" {
		dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", share["check_id"].(string), "--choice", "proceed", "--said", "yes")
	}
	assert.Equal(t, "pause", dealRun(t, "check", "--deal", id, "--input", writeJSON(t, input))["verdict"])
}

// Agreeing to a Hold card switches to no website, whatever the two shops share.
func TestAnAgreeingAnswerSwitchesToNoHeldWebsite(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":5000}}`))["deal_id"].(string)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"other.example"},"recourse":{"rail":"card","refundable":true}}`))
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"Absolutely.","who":{"name":"Other Traders","domain":"other.example"}}`))
	require.Error(t, err, out)
	assert.Contains(t, err.Error()+out, "type only other.example")
	var refusal *rulesRefusal
	require.ErrorAs(t, err, &refusal)
	assert.Equal(t, "Type only other.example to go on there, or say no.", refusal.reason)
	out, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"Yes","who":{"name":"Third Traders","domain":"third.example"}}`))
	require.Error(t, err, "a third website: "+out)
}

// A new order on a website an earlier card held asks before paying, even inside the limit and even
// though nothing links it but the website; a yes there ends that, and silence pays nothing (#2789).
func TestANewOrderOnAHeldWebsiteAsks(t *testing.T) {
	dealFixture(t)
	open := func(site string) string {
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Pen Shop","domain":"`+site+`"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000,"allowed":["pay"]}}`))["deal_id"].(string)
	}
	pay := func(id, site string) map[string]any {
		return dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"`+site+`"},"recourse":{"rail":"card","refundable":true}}`))
	}
	held := open("pen.example")
	pay(held, "other.example")
	next := open("other.example")
	check := pay(next, "other.example")
	assert.Equal(t, "pause", check["verdict"])
	assert.Contains(t, check["card"], "ou haven't said yes to paying on this website yet")
	paid := dealRun(t, "note", "--deal", next, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","payee":"Pen Shop","amount_minor":4320}`))
	assert.Equal(t, true, paid["unchecked"], "nothing is paid on silence")
	assert.Equal(t, "pause", pay(open("other.example"), "other.example")["verdict"])
	dealRun(t, "note", "--deal", next, "--kind", "approval", "--check", pay(next, "other.example")["check_id"].(string), "--choice", "proceed", "--said", "yes")
	last := pay(open("other.example"), "other.example")
	assert.Equal(t, "pass", last["verdict"], last["differences"])
}

// The held website is the card's, also when a note moved it and the check named none (#2789).
func TestAHoldAfterTheShopsMoveIsOnTheNewWebsite(t *testing.T) {
	dealFixture(t)
	open := func(site string) string {
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Pen Shop","domain":"`+site+`"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000,"allowed":["pay"]}}`))["deal_id"].(string)
	}
	moved := open("pen.example")
	dealRun(t, "note", "--deal", moved, "--kind", "change", "--input", writeJSON(t, `{"source":"a message","who":{"domain":"other.example"}}`))
	input := writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"recourse":{"rail":"card","refundable":true}}`)
	dealRun(t, "check", "--deal", moved, "--input", input)
	assert.Equal(t, "pause", dealRun(t, "check", "--deal", open("other.example"), "--input", input)["verdict"])
}

// Only the name the Hold card showed switches: a third website is checked, and so shown, first (#2789).
func TestOnlyTheShownNameSwitches(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Pen Shop","domain":"pen.example"},"terms":{"item":"desk lamp","price_minor":4000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","asked":{"item":"desk lamp"},"max_total_minor":5000,"allowed":["pay"]}}`))["deal_id"].(string)
	pay := func(site string) {
		dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4320,"authorized_max_minor":4320,"who":{"domain":"`+site+`"},"recourse":{"rail":"card","refundable":true}}`))
	}
	switchTo := func(site string) (string, error) {
		return invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"`+site+`","who":{"name":"Pen Shop","domain":"`+site+`"}}`))
	}
	pay("other.example")
	out, err := switchTo("third.example")
	require.Error(t, err, out)
	assert.Contains(t, err.Error()+out, "type only other.example")
	pay("third.example")
	_, err = switchTo("third.example")
	require.NoError(t, err)
}
