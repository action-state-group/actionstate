package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	shopAddress  = "0x1111111111111111111111111111111111111111"
	otherAddress = "0x2222222222222222222222222222222222222222"
	mixedAddress = "0xAbCdEfabcdefABCDEFabcdefabcdefABCDEFabcd"
)

func x402Check(address string, paid ...string) dealCheckResult {
	return railCheck("x402", address, paid...)
}

func railCheck(rail, address string, paid ...string) dealCheckResult {
	m := &dealCounterpartyMemory{}
	for _, a := range paid {
		m.received = append(m.received, siteAddress{site: "stickers.example", address: a})
	}
	who := dealWho{Name: "Sticker Shop", Domain: "stickers.example"}
	s := dealState{who: who, legFirst: who, memory: m}
	return evaluateDeal(s, dealSnapshot{Action: "pay", Recourse: &dealRecourse{Rail: rail}, Who: &dealWho{Name: who.Name, Domain: who.Domain, Payee: address}})
}

func changedWho(r dealCheckResult) []string {
	var out []string
	for _, d := range r.Differences {
		if d.Rule == "payee_or_contact_changed" {
			out = append(out, d.Text)
		}
	}
	return out
}

// The address is not compared with the shop's name; a first one is marked,
// a paid one in any case passes, and another one pauses naming the latest.
func TestAReceivingAddressIsNotTheShopsName(t *testing.T) {
	first := x402Check(shopAddress)
	assert.Empty(t, changedWho(first))
	assert.True(t, first.Receiving.FirstTime)

	again := x402Check("0xABCDEFabcdefABCDEFabcdefabcdefABCDEFABCD", mixedAddress)
	assert.Empty(t, changedWho(again))
	assert.False(t, again.Receiving.FirstTime)
	assert.Empty(t, again.Receiving.Was)

	changed := x402Check(otherAddress, mixedAddress, shopAddress)
	assert.Equal(t, []string{"Sticker Shop's receiving address changed: it was " + shopAddress + " and is now " + otherAddress +
		". Before paying, check it with the shop using contact details you already had."}, changedWho(changed))
	assert.Equal(t, "pause", changed.Verdict)
}

// Any other payee is compared as before.
func TestANamedPayeeStillPauses(t *testing.T) {
	r := x402Check("M. Torres")
	assert.Nil(t, r.Receiving)
	assert.Len(t, changedWho(r), 1)
}

// Another rail's payee is compared as any payee, and an address the deal named first passes once
// the shop was paid at the one now asked.
func TestOnlyAnX402AddressIsReadApart(t *testing.T) {
	card := railCheck("card", shopAddress)
	assert.Nil(t, card.Receiving)
	assert.Len(t, changedWho(card), 1)

	who := dealWho{Name: "Sticker Shop", Domain: "stickers.example", Payee: shopAddress}
	m := &dealCounterpartyMemory{received: []siteAddress{{site: who.Domain, address: shopAddress}, {site: who.Domain, address: otherAddress}}}
	r := evaluateDeal(dealState{who: who, legFirst: who, memory: m},
		dealSnapshot{Action: "pay", Recourse: &dealRecourse{Rail: "x402"}, Who: &dealWho{Name: who.Name, Domain: who.Domain, Payee: otherAddress}})
	assert.Empty(t, changedWho(r))
}

// Across deals, an address is known after the person's yes or a payment, never from a check that
// was held, answered without their words, or on another rail.
func TestAnAddressBecomesKnownOnlyWhenThePaymentWentAhead(t *testing.T) {
	dealFixture(t)
	open := func(rail string) string {
		return dealRun(t, "open", "--input", writeJSON(t,
			`{"type":"purchase","intent":{"verbatim":"buy a sticker","party_role":"buyer"},"who":{"name":"Sticker Shop","domain":"stickers.example"},"recourse":{"rail":"`+rail+`","refundable":false},"terms":{"item":"sticker","currency":"USD"}}`))["deal_id"].(string)
	}
	check := func(id, address string) map[string]any {
		return dealRun(t, "check", "--deal", id, "--input", writeJSON(t,
			`{"action":"pay","amount_minor":150,"authorized_max_minor":150,"terms":{"item":"sticker","currency":"USD"},"who":{"payee":"`+address+`"}}`))
	}
	pay := func(id string) {
		dealRun(t, "note", "--deal", id, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":150,"currency":"USD"}`))
	}
	changed := func(out map[string]any) bool {
		return strings.Contains(fmt.Sprint(out["differences"]), "receiving address changed")
	}

	first := open("x402")
	require.Equal(t, "pass", check(first, shopAddress)["verdict"])
	pay(first)
	// Held, and answered without their words: neither makes the address known.
	held := open("x402")
	require.True(t, changed(check(held, otherAddress)))
	assert.True(t, changed(check(open("x402"), otherAddress)))
	asked := check(held, otherAddress)
	dealRun(t, "note", "--deal", held, "--kind", "approval", "--check", asked["check_id"].(string), "--choice", "proceed")
	assert.True(t, changed(check(open("x402"), otherAddress)))
	// Paid by card: not an x402 address the shop was paid at.
	card := open("card")
	checked := check(card, mixedAddress)
	if checked["verdict"] != "pass" {
		_, err := answerCheck(t, card, checked["check_id"].(string), "yes, pay it", checked["card"].(string))
		require.NoError(t, err)
	}
	pay(card)
	assert.True(t, changed(check(open("x402"), mixedAddress)))
	// The person's own yes does.
	yes := open("x402")
	asked = check(yes, otherAddress)
	_, err := answerCheck(t, yes, asked["check_id"].(string), "yes, I checked with the shop", asked["card"].(string))
	require.NoError(t, err)
	assert.False(t, changed(check(open("x402"), otherAddress)))
}

// A deal that named its shop only as the payee still pauses when the checkout names another shop.
func TestAShopNamedAsThePayeeIsStillCompared(t *testing.T) {
	opened := dealWho{Payee: "Sticker Shop", Domain: "stickers.example"}
	check := func(name string) dealCheckResult {
		return evaluateDeal(dealState{who: opened, legFirst: opened, memory: &dealCounterpartyMemory{}},
			dealSnapshot{Action: "pay", Recourse: &dealRecourse{Rail: "x402"}, Who: &dealWho{Name: name, Payee: shopAddress}})
	}
	assert.Equal(t, []string{"Name changed since first contact (Sticker Shop → Other Shop)"}, changedWho(check("Other Shop")))
	assert.Empty(t, changedWho(check("sticker shop")))
}

// On x-deal-v1 deals a yes names its check by local event id: it lifts the hold another deal put
// on the website (actionstate#3255). A yes nothing sealed lifts nothing (actionstate#4319).
func TestAYesOnAV1DealLiftsAHeldWebsite(t *testing.T) {
	h := agreedBoth(t, lampAt(3000))
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	held, paid, third := h.dealID, secondDeal(t, h, 6000), "deal-3333333333333333"
	const site = "shop.example"
	withSession(t, func(s *dealSession) {
		seal := func(id string, ev dealEvent) string {
			events, err := s.v1Events(t.Context(), id)
			require.NoError(t, err)
			sealed, err := s.sealV1(t.Context(), id, events, ev, false)
			require.NoError(t, err)
			return sealed.CapsuleID
		}
		check := func(id string, differences []dealDifference) string {
			snap := seal(id, dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay"}})
			return seal(id, dealEvent{Kind: "check", Check: &dealCheckResult{Snapshot: snap, Site: site, Verdict: "pause", Differences: differences, Card: "Pay?",
				Options: []dealOption{{ID: "proceed", Label: "Pay"}}}})
		}
		yes := func(id, on, approver string) {
			seal(id, dealEvent{Kind: "approval", Approval: &dealApproval{Check: on, Choice: "proceed", Approver: approver, ShownCard: "Pay?", Proceed: true}})
		}
		heldOn := func() string {
			m, err := s.counterpartyMemory(t.Context(), third)
			require.NoError(t, err)
			return m.heldOn(site)
		}
		check(held, []dealDifference{{Question: "who", Rule: "payee_or_contact_changed", Field: "domain", Text: "changed"}})
		other := []dealDifference{{Question: "safety", Rule: "domain_recent", Text: "recent"}}
		asked := check(paid, other)
		require.Equal(t, held, heldOn())

		// An answer without the user's own words is not their yes.
		yes(paid, asked, "agent_card")
		require.Equal(t, held, heldOn())

		yes(paid, check(paid, other), "user")
		assert.Empty(t, heldOn())

		// The same yes on a deal whose opening cannot be shown lifts nothing.
		_, err := s.db.ExecContext(t.Context(), `UPDATE deal_v1_events SET record_digest=? WHERE deal_id=? AND kind='intent'`, strings.Repeat("0", 64), paid)
		require.NoError(t, err)
		assert.Equal(t, held, heldOn())
	})
}
