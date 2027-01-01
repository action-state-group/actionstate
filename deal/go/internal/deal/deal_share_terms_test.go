package deal

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// evidencebook#677: the counterparty copy keeps item, amount and order number; everything else
// stays withheld. The three are sealed members of the copy's report.

// sharedReport writes a copy for audience and returns its sealed report and
// the page, after checking the copy verifies from the file alone.
func sharedReport(t *testing.T, dealID, audience string) (map[string]any, string) {
	t.Helper()
	page := filepath.Join(t.TempDir(), audience+".html")
	shareRun(t, dealID, audience, page)
	raw, err := os.ReadFile(page)
	require.NoError(t, err)
	out, err := invoke(t, "", "verify", "--bundle", page)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"verdict":"VALID"`)
	return dealReportOf(embeddedBundle(t, string(raw))), string(raw)
}

func TestACounterpartyCopyOfABuyCarriesItemAndAmountPaid(t *testing.T) {
	dealFixture(t)
	dealID := openPrivateDeal(t)
	ext, html := sharedReport(t, dealID, "counterparty")
	assert.Equal(t, "sticker", ext["item"])
	assert.Equal(t, map[string]any{"minor": json.Number("627"), "currency": "USD", "kind": "paid"}, ext["amount"])
	assert.NotContains(t, ext, "order_id", "no merchant email confirms an order number")
	assertCarriesNone(t, html)
	assert.Contains(t, ext["withheld"], "place and condition details")
	assert.NotContains(t, ext["withheld"], "item, place and condition details")
	assert.Contains(t, ext["withheld"], "card and payment identifiers")
	assert.Contains(t, ext["withheld"], "home address")
	records, _ := sharedRecords(t, dealID)
	require.Len(t, records, 1)
	assert.Contains(t, records[0]["suppressed_receipt_fields"], "place and condition details")

	// The adjudicator's copy is unchanged: none of the three.
	adj, _ := sharedReport(t, dealID, "adjudicator")
	for _, k := range []string{"item", "amount", "order_id"} {
		assert.NotContains(t, adj, k)
	}
	assert.Contains(t, adj["withheld"], "item, place and condition details")
}

func TestACounterpartyCopyOfASaleCarriesTheAcceptedOffer(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, sellerTyped)
	// An offer below the opening price: the copy's amount is the accepted
	// offer's, never the asking price.
	check := makeOffer(t, id, "175000")
	_, err := acceptOffer(t, id, check)
	require.NoError(t, err)
	ext, _ := sharedReport(t, id, "counterparty")
	assert.Equal(t, "example bicycle", ext["item"])
	assert.Equal(t, map[string]any{"minor": json.Number("175000"), "currency": "USD", "kind": "agreed"}, ext["amount"])
	assert.NotContains(t, ext, "order_id")
	// The sealed copy says these steps in words, never by their kind (#1446).
	lines := map[string]any{}
	for _, s := range ext["steps"].([]any) {
		step := s.(map[string]any)
		lines[step["kind"].(string)] = step["line"]
	}
	assert.Equal(t, "The task this agent was given", lines["task_authority"])
	assert.Equal(t, "The offer was accepted", lines["acceptance"])
}

func TestACounterpartyCopyOfAnUnacceptedSaleNamesNoAmount(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, sellerTyped)
	makeOffer(t, id, "175000")
	ext, _ := sharedReport(t, id, "counterparty")
	assert.Equal(t, "example bicycle", ext["item"], "the listing's item")
	assert.NotContains(t, ext, "amount", "nothing was agreed yet")
}

func TestACounterpartyCopyCarriesTheMerchantConfirmedOrderNumber(t *testing.T) {
	dealFixture(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	dealID := openMerchantDeal(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	ext, _ := sharedReport(t, dealID, "counterparty")
	assert.Equal(t, "SE-104233", ext["order_id"])
	assert.Equal(t, "sticker pack", ext["item"])
	assert.Equal(t, map[string]any{"minor": json.Number("4800"), "currency": "USD", "kind": "paid"}, ext["amount"])

	// A second email confirming another order: the copy does not guess which.
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation-2.eml"))
	ext, _ = sharedReport(t, dealID, "counterparty")
	assert.NotContains(t, ext, "order_id")

	adj, _ := sharedReport(t, dealID, "adjudicator")
	assert.NotContains(t, adj, "order_id")
}

func TestACounterpartyCopyNamesNoOrderNumberNoSignatureConfirms(t *testing.T) {
	dealFixture(t)
	// No key published for the selector: the signature cannot be checked.
	stubDNS(t, map[string]string{})
	dealID := openMerchantDeal(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	ext, html := sharedReport(t, dealID, "counterparty")
	assert.NotContains(t, ext, "order_id")
	assertNoPrivateValue(t, html, "SE-104233")
}

func TestACounterpartyCopyNamesNoOrderNumberAnotherDomainSigned(t *testing.T) {
	dealFixture(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{
		"type": "purchase", "channel": "web",
		"intent": {"verbatim": "Buy the sticker pack", "allowed": ["pay"]},
		"who": {"name": "Other Shop", "domain": "other.example"},
		"terms": {"item": "sticker pack", "quantity": 1, "price_minor": 4800, "currency": "USD"},
		"recourse": {"rail": "card", "refundable": true}
	}`))["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	ext, html := sharedReport(t, dealID, "counterparty")
	assert.NotContains(t, ext, "order_id", "signed by shop.example, not the deal's counterparty")
	assertNoPrivateValue(t, html, "SE-104233")
	assert.NotContains(t, ext, "amount", "nothing was paid")
}

// An item that holds a withheld detail is left out, and the list says so;
// the copy is still written and verifies.
func TestACounterpartyCopyLeavesOutAnItemHoldingAPrivateValue(t *testing.T) {
	for name, c := range map[string]struct{ item, place string }{
		"address":            {"sticker for " + homeAddress, homeAddress},
		"address only there": {"sticker, deliver to 12 Juniper Road", ""},
		"address, fullwidth": {"sticker, deliver to \uff11\uff12 Juniper Road", ""},
		"code":               {"sticker, code " + verifyCode, homeAddress},
		"condition":          {"sticker, small tear on the corner", homeAddress},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			open, err := json.Marshal(map[string]any{
				"type": "purchase", "channel": "web",
				"intent": map[string]any{"verbatim": "Buy it, code " + verifyCode, "allowed": []string{"pay"}},
				"who":    map[string]any{"name": shopName, "domain": "stickers.example"},
				"terms": map[string]any{"item": c.item, "price_minor": 627, "currency": "USD", "place": c.place,
					"conditions": map[string]any{"wear": "small tear on the corner"}},
				"recourse": map[string]any{"rail": "card", "refundable": true},
			})
			require.NoError(t, err)
			dealID := dealRun(t, "open", "--input", writeJSON(t, string(open)))["deal_id"].(string)
			ext, html := sharedReport(t, dealID, "counterparty")
			assert.NotContains(t, ext, "item")
			assert.Contains(t, ext["withheld"], "item, place and condition details")
			assertCarriesNone(t, html)
			assert.NotContains(t, html, "small tear")
			assert.NotContains(t, html, "Juniper")
			records, _ := sharedRecords(t, dealID)
			require.Len(t, records, 1)
			assert.Contains(t, records[0]["suppressed_receipt_fields"], "item, place and condition details", "the record says what the copy left out")
		})
	}
}

// An item with a short model number is shared; one with a number of four
// digits or more is withheld, as the gate reads any such number in the deal's
// texts, the item's own field included.
func TestACounterpartyCopysItemAndItsNumbers(t *testing.T) {
	for item, shared := range map[string]bool{"RTX 490 card": true, "Lot 48213": false} {
		t.Run(item, func(t *testing.T) {
			dealFixture(t)
			open, err := json.Marshal(map[string]any{
				"type": "purchase", "channel": "web",
				"intent":   map[string]any{"verbatim": "Buy the card for me", "allowed": []string{"pay"}},
				"who":      map[string]any{"name": "Parts Shop", "domain": "parts.example"},
				"terms":    map[string]any{"item": item, "price_minor": 15900, "currency": "USD"},
				"recourse": map[string]any{"rail": "card", "refundable": true},
			})
			require.NoError(t, err)
			dealID := dealRun(t, "open", "--input", writeJSON(t, string(open)))["deal_id"].(string)
			ext, _ := sharedReport(t, dealID, "counterparty")
			if shared {
				assert.Equal(t, item, ext["item"])
			} else {
				assert.NotContains(t, ext, "item")
			}
		})
	}
}

// The item is checked against every private value with no exception, and the
// gate allows no value for it, so a clean item that is part of a longer
// private value (a payee "Alpha Beta", the item "Beta") hides nothing: the
// payee on the page still refuses the copy.
func TestTheSharedItemIsCheckedWithNoException(t *testing.T) {
	events := plantedEvents()
	events[0].Event.Open.Terms.Item = "otter sticker"
	assert.Equal(t, "otter sticker", dealShareableItem(events, dealprofile.AudienceCounterparty))
	assert.Equal(t, "", dealShareableItem(events, dealprofile.AudienceAdjudicator))

	pin := plantedEvents()
	pin[0].Event.Open.Terms.Item = "4090"
	pin = append(pin, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "PIN 4090"}}})
	assert.Equal(t, "", dealShareableItem(pin, dealprofile.AudienceCounterparty), "an item equal to a PIN elsewhere")

	beta := plantedEvents()
	beta[0].Event.Open.Terms.Item = "Beta"
	beta = append(beta, sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", Payee: "Alpha Beta"}}})
	assert.Equal(t, "Beta", dealShareableItem(beta, dealprofile.AudienceCounterparty))
	assert.NoError(t, dealShareGate(gatePage(t, "Item Beta"), beta, dealprofile.AudienceCounterparty))
	assert.Error(t, dealShareGate(gatePage(t, "Item Beta, paid to Alpha Beta"), beta, dealprofile.AudienceCounterparty))
}

// A later leg the fold does not start afresh names no item (an unapproved
// check's item is never the agreement), and its amount counts only its own
// payments: a return of the first merchant's payment, posted after the
// switch, does not reduce it.
func TestACounterpartyCopyOfALaterLegNamesOnlyThatLeg(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "open", Open: &dealOpen{
			Who:   dealWho{Name: "First Shop", Domain: "first.example"},
			Terms: dealTerms{Item: "blue kettle", Currency: "USD"},
		}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(3000))}}},
		{CapsuleID: "d", Event: dealEvent{Kind: "intent", Intent: &dealIntent{Who: &dealWho{Name: "Second Shop", Domain: "second.example"}}}},
	}
	assert.Equal(t, "", dealShareItemText(events))
	assert.Nil(t, dealShareAmount(events), "nothing paid on this leg")
	events = append(events,
		sealedEvent{CapsuleID: "e", Event: dealEvent{Kind: "check", Snapshot: &dealSnapshot{Action: "pay", Terms: &dealTerms{Item: "red kettle"}}}},
		sealedEvent{CapsuleID: "f", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(2500))}}},
		sealedEvent{CapsuleID: "c", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "cancel", AmountMinor: ptr(int64(3000)), Direction: "in", Reverses: "b"}}},
		sealedEvent{CapsuleID: "g", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(900)), Currency: "EUR"}}},
	)
	assert.Equal(t, "", dealShareItemText(events), "an unapproved check's item is not agreed")
	assert.Equal(t, map[string]any{"minor": cli.Integer(2500), "currency": "USD", "kind": "paid"}, dealShareAmount(events))
}

// An opening with no currency takes the one the payments name, and names
// none when they disagree.
func TestACounterpartyCopysAmountTakesThePaymentsCurrency(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "open", Open: &dealOpen{Terms: dealTerms{Item: "kettle"}}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(3000)), Currency: "usd"}}},
	}
	assert.Equal(t, map[string]any{"minor": cli.Integer(3000), "currency": "USD", "kind": "paid"}, dealShareAmount(events))
	events = append(events, sealedEvent{CapsuleID: "c", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(900)), Currency: "EUR"}}})
	assert.Nil(t, dealShareAmount(events))
}

// An amount equal to a private number is left out, so the copy is still
// written; the number in prose is still refused.
func TestACounterpartyCopyLeavesOutAnAmountEqualToACode(t *testing.T) {
	events := plantedEvents()
	events[0].Event.Open.Terms.Currency = "USD"
	events = append(events, sealedEvent{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(739142))}}})
	assert.Nil(t, dealShareAmount(events))
	assert.Error(t, dealPageGate(gatePage(t, "code "+verifyCode), events))
}

// End to end: two payments whose sum equals a code the user's words hold
// leave the amount out, and the copy is still written and verifies.
func TestACounterpartyCopyWithAnAmountEqualToACodeIsStillWritten(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{
		"type": "purchase", "channel": "web",
		"intent": {"verbatim": "Buy the boat, the code they texted me is `+verifyCode+`", "allowed": ["pay"]},
		"who": {"name": "Boat Shop", "domain": "boats.example"},
		"terms": {"item": "boat", "currency": "USD"},
		"recourse": {"rail": "card", "refundable": true}
	}`))["deal_id"].(string)
	for _, minor := range []string{"700000", "39142"} {
		dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":`+minor+`,"rail":"card"}`))
	}
	ext, html := sharedReport(t, dealID, "counterparty")
	assert.NotContains(t, ext, "amount")
	assert.Equal(t, "boat", ext["item"])
	assertCarriesNone(t, html)
}

// A seller's amount is the accepted offer's, and a commit's only when it
// rests on that acceptance: a later offer the buyer has not accepted leaves
// no amount agreed, and a later accepted one replaces the earlier commit's.
func TestACounterpartyCopyOfASaleFollowsTheAcceptedOffer(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, sellerTyped)
	_, err := acceptOffer(t, id, makeOffer(t, id, "175000"))
	require.NoError(t, err)
	commitNow(t, id, "175000")
	ext, _ := sharedReport(t, id, "counterparty")
	assert.Equal(t, map[string]any{"minor": json.Number("175000"), "currency": "USD", "kind": "agreed"}, ext["amount"])

	makeOffer(t, id, "180000")
	ext, _ = sharedReport(t, id, "counterparty")
	assert.NotContains(t, ext, "amount", "the latest offer is not accepted")

	_, err = acceptOffer(t, id, makeOffer(t, id, "185000"))
	require.NoError(t, err)
	ext, _ = sharedReport(t, id, "counterparty")
	assert.Equal(t, map[string]any{"minor": json.Number("185000"), "currency": "USD", "kind": "agreed"}, ext["amount"], "not the earlier commit's")
}

// A fully returned payment names no amount paid.
func TestACounterpartyCopyNamesNoAmountForAReturnedPayment(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "open", Open: &dealOpen{Terms: dealTerms{Item: "kettle", Currency: "USD"}}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(3000))}}},
		{CapsuleID: "c", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "cancel", AmountMinor: ptr(int64(3000)), Direction: "in", Reverses: "b"}}},
	}
	assert.Nil(t, dealShareAmount(events))
}

// A real switch (a journey intent naming the new merchant and the item)
// starts the leg's agreement afresh: the new merchant's copy names that item
// through a later check proposing another one that nobody approved, and only
// what was paid on its own leg.
func TestACounterpartyCopyAfterASwitchNamesTheNewLegsAgreement(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, fawnOpen))["deal_id"].(string)
	dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":190,"rail":"card"}`))
	note(t, id, "intent", `{"verbatim":"lets change to ebay for the glossy one","asked":{"item":"Fawn Sticker, glossy"},"who":{"name":"eBay","domain":"ebay.com"}}`)
	c := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":900,"authorized_max_minor":900,"terms":{"item":"Fawn decal","price_minor":900},"recourse":{"rail":"card","refundable":true}}`))
	require.Equal(t, "pause", c["verdict"], "%v", c)
	ext, _ := sharedReport(t, id, "counterparty")
	assert.Equal(t, "Fawn Sticker, glossy", ext["item"], "the new leg's item: not the opening's, not the unapproved proposal")
	assert.NotContains(t, ext, "amount", "the first merchant's payment is not this leg's")
}

// An acceptance sealed after a switch that names the earlier buyer's offer
// is not the new buyer's: no amount and no offer item.
func TestACounterpartyCopyOfASaleIgnoresAnEarlierBuyersOffer(t *testing.T) {
	price := int64(175000)
	events := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "open", Open: &dealOpen{
			Who:    dealWho{Name: "First Buyer"},
			Intent: dealIntent{PartyRole: dealRoleSeller},
			Terms:  dealTerms{Item: "example bicycle", Currency: "USD"},
		}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: offerAction, AmountMinor: &price, Terms: &dealTerms{Item: "example bicycle, with lights"}}}},
		// The first buyer's terms changed to it and the holder approved them.
		{CapsuleID: "b1", Event: dealEvent{Kind: "change", Change: &dealChange{Source: "buyer message", Terms: &dealTerms{Item: "example bicycle, with lights"}}}},
		{CapsuleID: "b2", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Proceed: true}}},
		{CapsuleID: "c", Event: dealEvent{Kind: "intent", Intent: &dealIntent{Who: &dealWho{Name: "Second Buyer"}}}},
		{CapsuleID: "d", Event: dealEvent{Kind: "acceptance", Acceptance: &dealAcceptance{Offer: "b"}}},
	}
	state, err := foldDeal(events)
	require.NoError(t, err)
	require.Equal(t, "example bicycle, with lights", state.agreed.Item, "the fixture's fold adopted the first buyer's terms")
	sn, _ := dealShareAccepted(events)
	assert.Nil(t, sn)
	assert.Nil(t, dealShareAmount(events))
	assert.Equal(t, "example bicycle", dealShareItemText(events), "the listing's item, not the earlier offer's")
}

// actionstate#3827: the account a check records is a keyed fingerprint and the
// last four, the same for one number however it is written.
func TestAnAccountNumberIsAFingerprintAndItsLastFour(t *testing.T) {
	key := make([]byte, 32)
	a, ok := normalizedAccount("GB29 NWBK 6016 1331 9268 19")
	require.True(t, ok)
	b, ok := normalizedAccount("gb29nwbk60161331926819")
	require.True(t, ok)
	assert.Equal(t, accountForm(key, a), accountForm(key, b))
	assert.Regexp(t, accountFingerprint, accountForm(key, a))
	assert.True(t, strings.HasPrefix(accountForm(key, a), "ending 6819 sha256-"))
	assert.NotEqual(t, accountForm(key, a), accountForm([]byte("another key"), a))

	for _, v := range []string{"account ending 4471", "NatWest ending 6819", "4471", "", accountForm(key, a)} {
		_, ok = normalizedAccount(v)
		assert.False(t, ok, v)
	}
	_, ok = normalizedAccount("US-999-8888")
	assert.True(t, ok)
}

// actionstate#3827: a short or punctuated number is an account too, and a check
// takes neither a number inside other text nor a fingerprint for one.
func TestACheckRefusesAnAccountItCannotRecordSafely(t *testing.T) {
	for _, v := range []string{"12345", "1234/5678", "12.34.56.78"} {
		_, ok := normalizedAccount(v)
		assert.True(t, ok, v)
	}
	input := func(v string) error {
		return checkAccountInput(&dealTerms{Conditions: map[string]string{bankAccountCondition: v}})
	}
	for _, v := range []string{"", "ending 4471", "NatWest ending 6819", "GB29 NWBK 6016 1331 9268 19", "1234/5678"} {
		assert.NoError(t, input(v), v)
	}
	for _, v := range []string{"pay 12345 to NatWest, or ask", "１２３４５６", "١٢٣٤٥٦", "12345:67890", "１２３４５６ Ending in 3456", "①②③④⑤⑥ ending 3456", "ending 6819 sha256-" + strings.Repeat("a", 64)} {
		err := input(v)
		assert.ErrorContains(t, err, "terms.conditions.bank_account", v)
		assert.NotContains(t, err.Error(), v)
	}
}

// actionstate#3827: two accounts that read alike by their last four are said
// apart, and only two numbers are said to be two accounts.
func TestShownAccountsNeverCarryADigest(t *testing.T) {
	one := accountForm(make([]byte, 32), "GB29NWBK60161331926819")
	two := accountForm(make([]byte, 32), "GB94BARC10201533336819")
	for _, c := range []struct{ a, b, x, y string }{
		{one, two, "ending 6819", "another account ending 6819"},
		{"ending 6819", one, "ending 6819", "a full number ending 6819"},
		{one, "ending 6819", "a full number ending 6819", "ending 6819"},
		{"ending 4471", one, "ending 4471", "ending 6819"},
		{"ending in 6819", one, "ending in 6819", "a full number ending 6819"},
	} {
		x, y := shownAccounts(c.a, c.b)
		assert.Equal(t, []string{c.x, c.y}, []string{x, y})
		now, was := sayPair("conditions."+bankAccountCondition, c.b, c.a)
		assert.NotContains(t, now+was, "sha256-")
	}
}

// actionstate#3827: the change is read from the accounts, so words a user
// writes pass for none of what a check says, and four digits among letters
// are still an account.
func TestAnAccountChangeIsReadFromTheAccounts(t *testing.T) {
	one := accountForm(make([]byte, 32), "GB29NWBK60161331926819")
	for _, c := range []struct {
		a, b string
		want accountChange
	}{
		{"ending in 6819", one, accountFullNumber},
		{"Ending in 6819", one, accountFullNumber},
		{"NatWest ending 4471", one, accountOtherEnding},
		{one, "another account ending 4471", accountOtherEnding},
		{one, "ending 4471", accountOtherEnding},
	} {
		got, _, _ := compareAccounts(c.a, c.b)
		assert.Equal(t, c.want, got, "%s, %s", c.a, c.b)
	}
	for _, v := range []string{"ABCD1234", "A1234", "1234AB"} {
		n, ok := normalizedAccount(v)
		assert.True(t, ok, v)
		assert.Equal(t, v, n)
	}
	assert.Error(t, checkAccountInput(&dealTerms{Conditions: map[string]string{bankAccountCondition: "A:1234"}}))
	for _, v := range []string{"6819", "ending 6819", "account ending in 6819", "Ending In 6819"} {
		_, ok := normalizedAccount(v)
		assert.False(t, ok, v)
	}
}

// actionstate#3827: the own page's sentence names the offer record, so only
// the offer's account calls for it.
func TestOnlyTheOffersAccountCallsForThePageSentence(t *testing.T) {
	in := func(path string) bool {
		return carriesFullAccount([]byte(`{"extensions":{"x-deal-v1":{"book":{` + path + `}}}}`))
	}
	const full = `{"agent_input":{"body":{"terms":{"conditions":{"bank_account":"GB29NWBK60161331926819"}}}}}`
	assert.True(t, in(`"offer":`+full))
	assert.False(t, in(`"other":`+full))
	assert.False(t, in(`"offer":`+strings.Replace(full, "GB29NWBK60161331926819", "ending 6819", 1)))
}

// actionstate#3827: the one read of a finished file holds no number, and
// still finds one the file writes, in each kind of file that leaves.
func TestTheShareGateFindsARecordedAccount(t *testing.T) {
	key := make([]byte, 32)
	g := &accountGate{key: key, forms: map[string]bool{}, endings: map[string]bool{}}
	for _, n := range []string{"482913", "AB482913", "GB29NWBK60161331926819"} {
		g.forms[accountForm(key, n)] = true
		g.endings[lastFour(n)] = true
	}
	quoted := func(s string) string {
		b, err := json.Marshal(s)
		require.NoError(t, err)
		return string(b)
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	files := map[string]func(string) string{
		"share bundle":    func(v string) string { return `{"records":[{"note":` + quoted(v) + `}]}` },
		"report page":     func(v string) string { return `<html><body><p>` + v + `</p></body></html>` },
		"history":         func(v string) string { return `{"selection":{"recipient":` + quoted(v) + `}}` },
		"history payload": func(v string) string { return `{"payload":"` + b64(`{"recipient":`+quoted(v)+`}`) + `"}` },
		"dispute file":    func(v string) string { return `{"record":"` + b64(`{"ref":`+quoted(v)+`}`) + `"}` + "\n" },
		"a key":           func(v string) string { return `{` + quoted(v) + `:1}` },
		"settle record":   func(v string) string { return `{"body":{"payment_ref":{"value":` + quoted(v) + `}}}` },
		"perform record":  func(v string) string { return `{"body":{"tracking":` + quoted(v) + `}}` },
	}
	for _, way := range []string{
		"482913", "ORDER482913", "482913X", "ORDERAB482913", "ORDERGB29NWBK60161331926819REF",
		"INV%482913", "INV%2048%32913", "pay account 48 29-13 today", "gb29 nwbk 6016 1331 9268 19",
		"Accounts 482913", "４８２９１３",
		"482\t913", "482\n913", "482\r\n913", "482\u00a0913", "482\u2028913", "482\v913",
	} {
		for name, file := range files {
			assert.ErrorContains(t, g.check([]byte(file(way))), "bank account number", "%s in %s", way, name)
		}
	}
	for _, way := range []string{"order 592913", "4829,13", "ending 6819", accountForm(key, "482913"), "GB94BARC10201533336819"} {
		for name, file := range files {
			assert.NoError(t, g.check([]byte(file(way))), "%s in %s", way, name)
		}
	}
	for _, bad := range [][]byte{nil, key[:16]} {
		lost := &accountGate{key: bad, forms: g.forms, endings: g.endings}
		assert.ErrorContains(t, lost.check([]byte("anything")), "no longer holds the deal's account key")
	}
	var none *accountGate
	assert.NoError(t, none.check([]byte("482913")))
}
