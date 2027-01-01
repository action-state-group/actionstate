// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

const detailsNoted = `{"channel":"web","fields":[{"class":"name","value":"Pat Buyer"},{"class":"address","value":"12 Made Up Street, Springfield 62701"},{"class":"email","value":"` + shopBuyerEmail + `"}]}`

// shopSentWithout is shopSent with no yes to the details.
func shopSentWithout(t *testing.T) (w *testShop, hold, dealID, check string) {
	t.Helper()
	w = newTestShop(t)
	hold, dealID = shopAgreed(t)
	dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
	return w, hold, dealID, shopPayAgain(t, dealID)
}

// shopPayAgain is another approved payment of the same order, recorded as sent.
func shopPayAgain(t *testing.T, dealID string) (check string) {
	t.Helper()
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, shopPay))
	approveCheck(t, dealID, out)
	check = out["check_id"].(string)
	dealRun(t, shopSentArgs(dealID, check)...)
	return check
}

func shopOrderFailed(t *testing.T, dealID, check string, more ...string) {
	t.Helper()
	dealRun(t, append([]string{"settle", "--deal", dealID, "--check", check, "--status", "failed", "--rail", "simulated", "--out", filepath.Join(t.TempDir(), "leg.json")}, more...)...)
}

func disclosuresOf(t *testing.T, dealID string) (out []sealedEvent) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		for _, se := range events {
			if se.Event.Disclosure != nil {
				out = append(out, se)
			}
		}
	})
	return out
}

// papersOf are the lines of a kind in the holder's report.
func papersOf(t *testing.T, dealID, kind string) (lines []string) {
	t.Helper()
	list, _ := dealRun(t, "report", "--deal", dealID)["papers"].([]any)
	for _, p := range list {
		if m := p.(map[string]any); m["kind"] == kind {
			lines = append(lines, m["say"].(string))
		}
	}
	return lines
}

func lose(w *testShop) {
	w.checkout = func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
}

// The order records what it gives the shop itself: kinds in the record and the
// report, the values on the device alone.
func TestShopOrderRecordsWhatItGives(t *testing.T) {
	_, hold, dealID, check := shopSent(t)
	require.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
	given := disclosuresOf(t, dealID)
	require.Len(t, given, 1)
	assert.NotEmpty(t, given[0].Event.Disclosure.AuthorizedBy)
	lines := papersOf(t, dealID, "disclosure")
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], "given to the seller with the order: ")
	for _, kind := range []string{"name", "address", "email"} {
		assert.Contains(t, lines[0], kind)
	}
	out := dealRun(t, "report", "--deal", dealID)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	var sealed []byte
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), dealID)
		require.NoError(t, err)
		sealed, err = json.Marshal(journal)
		require.NoError(t, err)
	})
	for _, value := range []string{"Made Up", "62701", "Pat", shopBuyerEmail} {
		assert.NotContains(t, string(raw), value, "the report")
		assert.NotContains(t, string(sealed), value, "the sealed records")
	}
	assert.Contains(t, string(sealed), `"disclosure"`)
	assert.Empty(t, papersOf(t, dealID, "outside"), "this tool sent the order")
	require.Len(t, papersOf(t, dealID, "shop_answers"), 1)
	assert.Contains(t, papersOf(t, dealID, "shop_answers")[0], "Answers from store-a.localhost kept with this deal: ")

	// The same after the folder is gone.
	shopSettledAndCleaned(t, hold, dealID, check)
	assert.Equal(t, lines, papersOf(t, dealID, "disclosure"))
}

// shopSettledAndCleaned settles the order and deletes the shop's folder.
func shopSettledAndCleaned(t *testing.T, hold, dealID, check string) {
	t.Helper()
	dealRun(t, "settle", "--deal", dealID, "--check", check, "--status", "settled", "--rail", "simulated", "--payment-ref", "77", "--out", filepath.Join(t.TempDir(), "leg.json"))
	shopOpened(t, storeA) // opening one marks the settled ones, and later deletes them
	skuTick(t, shopHoldSettled+time.Hour)
	shopOpened(t, storeA)
	withSession(t, func(s *dealSession) {
		_, err := s.shopHoldOf(hold)
		require.Error(t, err, "the folder is gone")
	})
}

// A yes to the payment is none to the details, also for details given before.
func TestShopOrderNeedsAYesToTheDetails(t *testing.T) {
	t.Run("paused and not answered, then answered", func(t *testing.T) {
		w, hold, dealID, check := shopSentWithout(t)
		asked := len(w.requests)
		got := ordered(t, hold, check)
		assert.Equal(t, shopAskDetails, got["result"])
		assert.Contains(t, got["next"], `"disclosing": ["name", "address", "email"]`)
		assert.Equal(t, []string{askCart}, w.since(asked))
		assert.Empty(t, disclosuresOf(t, dealID))

		c := dealCheckOf(t, dealID, shopDetails)
		require.NotEqual(t, "pass", c["verdict"])
		require.Equal(t, shopAskDetails, ordered(t, hold, check)["result"], "the check alone is no yes")
		approveCheck(t, dealID, c)
		assert.Equal(t, shopPlaced, ordered(t, hold, check)["result"], "the same check's order goes out")
		assert.Len(t, disclosuresOf(t, dealID), 1)
	})
	t.Run("one card for the payment and the details", func(t *testing.T) {
		newTestShop(t)
		hold, dealID := shopAgreed(t)
		dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
		c := dealCheckOf(t, dealID, strings.Replace(shopPay, `{"action":"pay",`, `{"action":"pay","disclosing_to":"counterparty","disclosing":["name","address","email"],`, 1))
		require.Equal(t, "pause", c["verdict"], "%v", c)
		approveCheck(t, dealID, c)
		check := c["check_id"].(string)
		dealRun(t, shopSentArgs(dealID, check)...)
		allowed := papersOf(t, dealID, "allowed")
		require.Len(t, allowed, 1, "one yes to the details, and the payment's is none")
		assert.Contains(t, allowed[0], "No record says it was given.")
		assert.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
		assert.Len(t, disclosuresOf(t, dealID), 1)
		allowed = papersOf(t, dealID, "allowed")
		require.Len(t, allowed, 1)
		assert.NotContains(t, allowed[0], "No record says it was given.")
	})
	t.Run("the check names fewer details", func(t *testing.T) {
		w, hold, dealID, check := shopSentWithout(t)
		approveCheck(t, dealID, dealCheckOf(t, dealID, strings.Replace(shopDetails, `"name","address","email"`, `"name","email"`, 1)))
		asked := len(w.requests)
		assert.Equal(t, shopAskDetails, ordered(t, hold, check)["result"])
		assert.Equal(t, []string{askCart}, w.since(asked))
	})
	t.Run("given before, and a payment's yes alone", func(t *testing.T) {
		w, hold, dealID, check := shopSent(t)
		w.checkout = func(rw http.ResponseWriter, _ *http.Request) {
			w.say(rw, 400, `{"code":"rest_invalid_param","data":{"status":400}}`)
		}
		require.Equal(t, shopRefused, ordered(t, hold, check)["result"])
		shopOrderFailed(t, dealID, check)
		w.checkout, w.ordered = nil, false // a refused order leaves the cart as it was
		second := shopPayAgain(t, dealID)
		asked := len(w.requests)
		require.Equal(t, shopAskDetails, ordered(t, hold, second)["result"])
		assert.Equal(t, []string{askCart}, w.since(asked))

		// With its own yes the second goes out; its answer is lost.
		approveCheck(t, dealID, dealCheckOf(t, dealID, shopDetails))
		lose(w)
		require.Equal(t, shopUnknown, ordered(t, hold, second)["result"])
		lines := papersOf(t, dealID, "disclosure")
		require.Len(t, lines, 2)
		assert.Contains(t, lines[0], "given to the seller with the order", "the refused order, which the shop answered")
		assert.Contains(t, lines[1], "may have been sent to the seller", "the shop's answer is another order's")
		assert.Contains(t, lines[1], "No answer to that order is on record.")
	})
}

// A note the agent made before the payment check, as the older guide had it, is
// the order's own record: no second one, and no second question.
func TestShopOrderUsesTheAgentsNote(t *testing.T) {
	given := func(t *testing.T, note string) (w *testShop, hold, dealID, check string) {
		w = newTestShop(t)
		hold, dealID = shopAgreed(t)
		dealRun(t, "shop", "seal", "--hold", hold, "--deal", dealID)
		detailsAllowed(t, dealID)
		dealRun(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t, note))
		return w, hold, dealID, shopPayAgain(t, dealID)
	}
	noted := func(t *testing.T) (w *testShop, hold, dealID, check string) { return given(t, detailsNoted) }
	t.Run("not one of details sent by email", func(t *testing.T) {
		w, hold, dealID, check := given(t, strings.Replace(detailsNoted, `"channel":"web"`, `"channel":"email"`, 1))
		before, asked := papersOf(t, dealID, "disclosure"), len(w.requests)
		require.Len(t, before, 1)
		assert.Contains(t, before[0], "your agent noted that it gave the seller, email: ")
		assert.Equal(t, shopAskDetails, ordered(t, hold, check)["result"])
		assert.Equal(t, []string{askCart}, w.since(asked), "the cart is read and nothing is sent")
		assert.Equal(t, before, papersOf(t, dealID, "disclosure"))
	})
	t.Run("used once", func(t *testing.T) {
		_, hold, dealID, check := noted(t)
		require.Len(t, papersOf(t, dealID, "disclosure"), 1)
		assert.Contains(t, papersOf(t, dealID, "disclosure")[0], "your agent noted that it gave the seller, web: ")
		require.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
		require.Len(t, disclosuresOf(t, dealID), 1)
		assert.Contains(t, papersOf(t, dealID, "disclosure")[0], "given to the seller with the order")
	})
	t.Run("another disclosure in between", func(t *testing.T) {
		_, hold, dealID, check := noted(t)
		approveCheck(t, dealID, dealCheckOf(t, dealID, `{"action":"share_contact","disclosing_to":"counterparty","description":"to arrange it","disclosing":["phone"]}`))
		dealRun(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t, `{"channel":"sms","fields":[{"class":"phone","value":"+1 555 010 7788"}]}`))
		// The newer share check is about a phone number: the yes to the address
		// is not the latest, so the person is asked again.
		got := ordered(t, hold, check)
		lines := papersOf(t, dealID, "disclosure")
		if got["result"] == shopPlaced {
			assert.Contains(t, lines[0], "with the order")
		} else {
			require.Equal(t, shopAskDetails, got["result"])
		}
		assert.NotContains(t, lines[1], "with the order")
	})
	t.Run("refused since", func(t *testing.T) {
		w, hold, dealID, check := noted(t)
		c := dealCheckOf(t, dealID, strings.Replace(shopDetails, `"email"`, `"email","phone"`, 1))
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", c["check_id"].(string), "--choice", "hold", "--said", "no, wait", "--shown-card", shownCard(t, c["card"].(string)))
		asked := len(w.requests)
		assert.Equal(t, shopAskDetails, ordered(t, hold, check)["result"])
		assert.Equal(t, []string{askCart}, w.since(asked))
	})
	for name, change := range map[string][2]string{"another number": {"12 Made Up", "14 Made Up"}, "no number": {"12 Made Up", "Made Up"}, "another name": {"Pat", "Sam"}} {
		t.Run(name, func(t *testing.T) {
			_, hold, dealID, check := noted(t)
			out, err := invoke(t, "", orderArgs(t, hold, check, strings.ReplaceAll(shopPeople, change[0], change[1]))...)
			require.ErrorIs(t, err, cli.ErrPaused)
			assert.Equal(t, shopAskDetails, decodeOut(t, out)["result"])
			assert.Len(t, disclosuresOf(t, dealID), 1)
		})
	}
}

// A run that stops after the record and before the order state leaves a record
// the next run uses; one that stops after the state says what is not known.
func TestShopOrderStoppedAroundTheRecord(t *testing.T) {
	w, hold, dealID, check := shopSent(t)
	stopAt(t, "details recorded", 1, func() { _, _ = invoke(t, "", orderArgs(t, hold, check, shopPeople)...) })
	require.Len(t, disclosuresOf(t, dealID), 1)
	assert.Contains(t, papersOf(t, dealID, "disclosure")[0], "may have been sent")
	assert.NotContains(t, strings.Join(w.requests, " "), askOrder)
	require.Equal(t, shopPlaced, ordered(t, hold, check)["result"])
	require.Len(t, disclosuresOf(t, dealID), 1)
	assert.Contains(t, papersOf(t, dealID, "disclosure")[0], "given to the seller with the order")
}

// An order of an older version names no disclosure: what was noted before it is
// not used again, and its answer is not assigned.
func TestShopOrderAfterAnOlderVersionsRefusal(t *testing.T) {
	_, hold, dealID, check := shopSent(t)
	stopAt(t, "details recorded", 1, func() { _, _ = invoke(t, "", orderArgs(t, hold, check, shopPeople)...) })
	withSession(t, func(s *dealSession) {
		events, err := s.v1Events(t.Context(), dealID)
		require.NoError(t, err)
		h, err := s.shopHoldOf(hold)
		require.NoError(t, err)
		digest, err := s.resolveV1Check(t.Context(), dealID, check)
		require.NoError(t, err)
		b := &shopBuy{s: s, h: h, events: events, check: digest}
		b.in = &shopOrderInput{}
		require.NoError(t, json.Unmarshal([]byte(shopPeople), b.in))

		answer := func(n int, gave string) sealedEvent {
			a := &shopAnswer{N: n, Method: "POST", Address: storeA + wooCheckout, Status: 400}
			return sealedEvent{CapsuleID: "answer", Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{About: a.about(), Wrapped: &dealWrapped{}, Gave: gave}}}
		}
		open, err := b.openDisclosure()
		require.NoError(t, err)
		require.NotNil(t, open)
		gave := open.CapsuleID

		own := slices.Clone(b.events)
		for name, after := range map[string]string{"linked": gave, "an older version's": ""} {
			b.events = append(slices.Clone(own), answer(9, after))
			open, err = b.openDisclosure()
			require.NoError(t, err)
			assert.Nil(t, open, name)
			b.events = own
		}
		b.events = append(slices.Clone(own), answer(9, ""))
		w, _ := cli.ActiveWording(s.p)
		d, err := s.v1DealOf(t.Context(), dealID)
		require.NoError(t, err)
		papers, err := s.v1Papers(t.Context(), w, d, "buyer", b.events)
		require.NoError(t, err)
		said := saidOf(t, papers)
		assert.Contains(t, said, "an answer of the shop to an order is on record; which details the shop got isn't.")
		assert.NotContains(t, said, "No answer to that order")

		// As that version left them: the agent's own note and the unlinked answer.
		older := slices.Clone(b.events)
		for i, se := range older {
			if d := se.Event.Disclosure; d != nil {
				noted := *d
				noted.Order = ""
				older[i].Event.Disclosure = &noted
			}
		}
		papers, err = s.v1Papers(t.Context(), w, d, "buyer", older)
		require.NoError(t, err)
		said = saidOf(t, papers)
		assert.Contains(t, said, "your agent noted that it gave the seller, web: ")
		assert.Contains(t, said, "which details the shop got isn't.")
		assert.NotContains(t, said, "with the order")
	})
}

// What an open record of this tool covers is that order's details to the letter.
func TestShopOrderMatchesItsOwnRecordExactly(t *testing.T) {
	read := func(s string) *shopOrderInput {
		in := &shopOrderInput{}
		require.NoError(t, json.Unmarshal([]byte(s), in))
		return in
	}
	own := &dealDisclosure{To: "counterparty", Order: "check", Fields: read(shopPeople).given("home_address")}
	note := &dealDisclosure{To: "counterparty", Fields: own.Fields}
	assert.True(t, read(shopPeople).notes(own))
	assert.True(t, read(shopPeople).notes(note))
	for name, change := range map[string][2]string{"country": {`"US"`, `"CA"`}, "state": {`"IL"`, `"MA"`}, "no number": {"12 Made", "Made"}, "email": {shopBuyerEmail, "b@buyer.example"}} {
		other := read(strings.ReplaceAll(shopPeople, change[0], change[1]))
		assert.False(t, other.notes(own), name)
		assert.False(t, other.notes(note), name+", noted")
	}
	// A change in one of the two addresses alone.
	for name, change := range map[string][2]string{"state": {`"IL"`, `"MA"`}, "country": {`"US"`, `"CA"`}} {
		i := strings.LastIndex(shopPeople, change[0])
		other := read(shopPeople[:i] + change[1] + shopPeople[i+len(change[0]):])
		assert.False(t, other.notes(own), "shipping "+name)
		assert.False(t, other.notes(note), "shipping "+name+", noted")
	}
	short := &dealDisclosure{To: "counterparty", Fields: slices.Clone(own.Fields)}
	short.Fields[1].Value = "12 Made Up Street, Springfield 62701"
	assert.True(t, read(shopPeople).notes(short), "without the state and the country")
	short.Fields[1].Value = "12 Made Up Street, Springfield"
	assert.False(t, read(shopPeople).notes(short), "without the postcode")
	flat := func(number, flat string) *shopOrderInput {
		return read(strings.ReplaceAll(shopPeople, "12 Made Up Street", number+" Main Street, Apt "+flat))
	}
	assert.True(t, flat("12", "34").notes(&dealDisclosure{To: "counterparty", Fields: flat("12", "34").given("address")}))
	assert.False(t, flat("12", "34").notes(&dealDisclosure{To: "counterparty", Fields: flat("34", "12").given("address")}), "the same words in another order")
}

func TestShopOrderGivesEachDetailOnce(t *testing.T) {
	in := &shopOrderInput{
		Billing:  shopPostal{"first_name": "Pat", "last_name": "Buyer", "company": "Kettle Works", "address_1": "1 Mill Lane", "city": "Springfield", "postcode": "62701", "country": "US", "email": "pat@buyer.example", "phone": ""},
		Shipping: shopPostal{"first_name": "Pat", "last_name": "Buyer", "address_1": "2 Dock Road", "city": "Springfield", "country": "US"},
	}
	assert.Equal(t, []dealDisclosureField{
		{Class: "name", Value: "Pat Buyer Kettle Works"}, {Class: "home_address", Value: "1 Mill Lane, Springfield, 62701, US"}, {Class: "email", Value: "pat@buyer.example"},
		{Class: "name", Value: "Pat Buyer"}, {Class: "home_address", Value: "2 Dock Road, Springfield, US"},
	}, in.given("home_address"))
}

// No input file can set what ties an order to its details.
func TestNoteCannotSetTheOrdersOwnMembers(t *testing.T) {
	_, _, dealID, _ := shopChecked(t)
	assert.Contains(t, v1Err(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t, strings.Replace(detailsNoted, `{"channel"`, `{"order":"x","channel"`, 1))), "set only by deal shop order")
	assert.Contains(t, v1Err(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"a","source":"b","gave":"x"}`)), "set only by deal shop order")
}

// saidOf is every line of the papers, one below the other.
func saidOf(t *testing.T, papers []v1Paper) string {
	t.Helper()
	lines := make([]string, len(papers))
	for i, p := range papers {
		lines[i] = p.Say
		warning := strings.Contains(p.Say, "could not be confirmed") || strings.Contains(p.Say, "No yes of yours for it") || strings.Contains(p.Say, "may have been sent")
		assert.Equal(t, warning, p.warns, p.Say)
	}
	return strings.Join(lines, "\n")
}

// What a checkout was opened with: the report says what its record shows, in a
// run that stopped too, and no later order rests on it.
func TestWhatACheckoutGaveTheShopIsItsOwn(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA)
	lines := func() []string { return papersOf(t, b.dealID, "disclosure") }
	b.tell()
	stopAt(t, "details recorded", 1, func() { _, _ = b.open(ucpPeople) })
	require.Zero(t, w.opened)
	require.Len(t, lines(), 1)
	assert.Contains(t, lines()[0], "may have been sent to the seller to open a checkout: name, email and delivery address. ")
	assert.Contains(t, lines()[0], "No answer to that is on record.")

	// The answer came and the run stopped before it was sealed: the next run
	// seals it beside its own note's answer.
	b.tell()
	stopAt(t, "answer kept", 1, func() { _, _ = b.open(ucpPeople) })
	b.tell()
	_, err := b.open(ucpPeople)
	require.NoError(t, err)
	got := lines()
	require.Len(t, got, 3)
	assert.Contains(t, got[0], "may have been sent")
	assert.Contains(t, got[1], "given to the seller to open a checkout: ")
	assert.Contains(t, got[2], "given to the seller to open a checkout: ")

	// A field more is asked about before it goes, and is in the line.
	withPhone := strings.Replace(ucpPeople, `"address_country":"US"`, `"address_country":"US","phone_number":"+1 217 555 0142"`, 1)
	b.tell()
	held, err := b.open(withPhone)
	require.Error(t, err)
	assert.Contains(t, held["reason"].(string)+held["next"].(string), "phone")
	require.Len(t, lines(), 3)
	check, _ := b.run("check", "--deal", b.dealID, "--input", writeJSON(t, `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["name","email","phone","address"]}`))
	assert.Contains(t, check["card"], "name, email, phone and delivery address", "the question and the report name them alike")
	b.yes(check)
	_, err = b.open(withPhone)
	require.NoError(t, err)
	require.Len(t, lines(), 4)
	assert.Contains(t, lines()[3], "given to the seller to open a checkout: name, email, phone and delivery address.")

	// The next one gets no answer, and a search takes its number.
	b.tell()
	w.silent = true
	_, err = b.open(ucpPeople)
	require.Error(t, err)
	w.silent = false
	b.must("shop", "search", "--hold", b.hold, "a", "lamp")
	require.Len(t, lines(), 5)
	assert.Contains(t, lines()[4], "may have been sent")

	// Word for word what an order would give: still no order's yes.
	var in shopOrderInput
	require.NoError(t, json.Unmarshal([]byte(shopPeople), &in))
	withSession(t, func(s *dealSession) {
		h, err := s.shopHoldOf(b.hold)
		require.NoError(t, err)
		events, err := s.v1Events(t.Context(), b.dealID)
		require.NoError(t, err)
		i := len(events) - 1
		for events[i].Event.Disclosure == nil {
			i--
		}
		told := events[i].Event.Disclosure
		told.Fields = in.given("address")
		buy := &shopBuy{h: h, in: &in, events: events}
		open, err := buy.openDisclosure()
		require.NoError(t, err)
		assert.Nil(t, open)
		told.Order = ""
		open, err = buy.openDisclosure()
		require.NoError(t, err)
		assert.Nil(t, open, "a checkout was opened with it, its answer lost")
		require.NoError(t, os.Remove(h.openedFile()))
		open, err = buy.openDisclosure()
		require.NoError(t, err)
		require.NotNil(t, open, "the mark alone keeps it from the order")
		assert.Equal(t, events[i].CapsuleID, open.CapsuleID)
		buy.events = append(slices.Clone(events), sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Gave: open.CapsuleID}}})
		open, err = buy.openDisclosure()
		require.NoError(t, err)
		assert.Nil(t, open, "a checkout was opened with it, in any folder")
		buy.events, h.TiedAt = events, events[i].Event.N
		open, err = buy.openDisclosure()
		require.NoError(t, err)
		assert.Nil(t, open, "written before this folder was the deal's")
	})
}

// An address is "the delivery address" where a checkout asks for it or got it,
// and never in what was asked before, or for someone else.
func TestAnAddressIsNamedAsItWasAsked(t *testing.T) {
	w := newUCPShop(t, ucpMCP, false)
	b := ucpAgreed(t, w, storeA)
	b.tell()
	stopAt(t, "details recorded", 1, func() { _, _ = b.open(ucpPeople) })
	withSession(t, func(s *dealSession) {
		ds, all, err := s.shopDeal(testContext(t), b.dealID)
		require.NoError(t, err)
		d, err := ds.v1DealOf(t.Context(), b.dealID)
		require.NoError(t, err)
		searched := slices.IndexFunc(all, func(se sealedEvent) bool {
			return se.Event.Evidence != nil && strings.Contains(se.Event.Evidence.About, "#"+ucpDoSearch)
		})
		require.GreaterOrEqual(t, searched, 0)
		words := cli.BuiltinWording()
		said := func(kind string, events []sealedEvent) string {
			papers, err := ds.v1Papers(t.Context(), words, d, "buyer", events)
			require.NoError(t, err)
			i := slices.IndexFunc(papers, func(p v1Paper) bool { return p.Kind == kind })
			require.GreaterOrEqual(t, i, 0, "%v", papers)
			return papers[i].Say
		}
		assert.Contains(t, said("allowed", all), "email and delivery address")
		// The search came after the yes, or there was none.
		later := slices.Concat(all[:searched], all[searched+1:], all[searched:searched+1])
		for _, events := range [][]sealedEvent{later, later[:len(later)-1]} {
			assert.Contains(t, said("allowed", events), "email and address")
			assert.Contains(t, said("disclosure", events), "email and delivery address")
		}
		for to, want := range map[string]string{"counterparty": "delivery address", "other": "address", "platform": "address"} {
			assert.Equal(t, want, disclosureWords(askedWords(words, all, dealSnapshot{DisclosingTo: to}), []string{"address"}), to)
		}
	})
}
