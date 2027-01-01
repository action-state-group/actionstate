// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	pageSaysCard  = "The shop's page says card. A yes pays by card."
	nobodySaid    = "I have no record of who chose card. A yes pays by card."
	cardAsLast    = "You pay by card, as last time at Kettle Shop."
	onlyCard      = `["card"]`
	byCardShop    = `{"rail":"card","rail_by":"shop","refundable":true}`
	byCardPerson  = `{"rail":"card","rail_by":"person","refundable":true}`
	byCardUnknown = `{"rail":"card","refundable":true}`
)

// wayOrdered opens an order of the lamp from who in the current store, a minute
// after the last one, with the way to pay as recourse says it.
func wayOrdered(t *testing.T, who, recourse string) string {
	t.Helper()
	setClock(t, frozenAt(cli.Clock().Add(time.Minute)))
	offer := strings.Replace(v1OfferInput, `"owed_by": "buyer",`, `"owed_by": "buyer", "recomputed": true,`, 1)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, orderIntent), "--opening", writeJSON(t, `{"type":"purchase","who":`+who+`,"recourse":`+recourse+`}`))
	return dealID
}

func wayAgree(t *testing.T, dealID string) {
	t.Helper()
	dealRun(t, "agree", offerOf(t, dealID), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
}

func wayAgreed(t *testing.T, who, recourse string) string {
	t.Helper()
	dealID := wayOrdered(t, who, recourse)
	wayAgree(t, dealID)
	return dealID
}

// wayCheck checks an order ("commit") or a payment of the lamp; "" leaves
// recourse or the ways the page offers out.
func wayCheck(t *testing.T, dealID, action, recourse, offered string) map[string]any {
	t.Helper()
	input := `{"action":"` + action + `","terms":{"item":"lamp","price_minor":6000,"currency":"USD"}`
	if action == "pay" {
		input = strings.TrimSuffix(approvalShownPayInput(), "}")
	}
	for name, v := range map[string]string{"recourse": recourse, "rails_offered": offered} {
		if v != "" {
			input += `,"` + name + `":` + v
		}
	}
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, input+"}"))
}

// wayBought is one purchase paid to the end: its payment's card gets the yes.
func wayBought(t *testing.T, who, recourse, offered string) (dealID string, check map[string]any) {
	t.Helper()
	dealID = wayAgreed(t, who, recourse)
	check = wayCheck(t, dealID, "pay", recourse, offered)
	payTo(t, dealID, check, legSettled)
	return dealID, check
}

func wayNo(t *testing.T, dealID string, check map[string]any) {
	t.Helper()
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "hold", "--said", "no", "--shown-card", shownCard(t, check["card"].(string)))
}

func asksWay(t *testing.T, check map[string]any, line string) {
	t.Helper()
	require.Equal(t, "pause", check["verdict"], "%v", check)
	assert.Equal(t, 1, strings.Count(check["card"].(string), line), check["card"])
	assert.Contains(t, check["card"], line)
	assert.NotContains(t, check["card"], "as last time")
}

func passesWay(t *testing.T, check map[string]any) {
	t.Helper()
	require.Equal(t, "pass", check["verdict"], "%v", check["card"])
}

// A payment passes with no card only on a way to pay the person named
// (actionstate#4657).
func TestAPaymentAsksAboutAWayThePersonDidNotName(t *testing.T) {
	newV1Side(t)
	byInvoicePerson := `{"rail":"invoice","rail_by":"person","refundable":false}`
	for name, c := range map[string]struct{ opened, paid, line string }{
		"the person's":                           {byCardPerson, "", ""},
		"the person's, and on the page":          {byCardPerson, byCardShop, ""},
		"the page's, then the person's":          {byCardShop, byCardPerson, ""},
		"the page's":                             {byCardShop, "", pageSaysCard},
		"the page's, restated with no source":    {byCardShop, byCardUnknown, pageSaysCard},
		"not known":                              {byCardUnknown, "", nobodySaid},
		"another way of the person's, page":      {byInvoicePerson, byCardShop, pageSaysCard},
		"another way of the person's, no source": {byInvoicePerson, byCardUnknown, nobodySaid},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := wayAgreed(t, kettle, c.opened)
			check := wayCheck(t, dealID, "pay", c.paid, "")
			if c.line == "" {
				passesWay(t, check)
				return
			}
			asksWay(t, check, c.line)
			// One yes covers the amount and the way.
			approved(t, dealID, check)
			passesWay(t, wayCheck(t, dealID, "pay", c.paid, ""))
		})
	}
}

// A yes to an order whose card named the way covers the payment; nothing else does.
func TestTheOrdersYesCoversTheWayItsCardNamed(t *testing.T) {
	newV1Side(t)
	const express = `{"action":"commit","terms":{"item":"lamp","price_minor":6000,"currency":"USD","conditions":{"delivery":"express"}}%s}`
	order := func(t *testing.T, opened string) (string, map[string]any) {
		dealID := wayOrdered(t, kettle, opened)
		check := dealCheckOf(t, dealID, fmt.Sprintf(express, ""))
		require.Equal(t, "pause", check["verdict"])
		return dealID, check
	}
	const noWay = `{}`
	for name, c := range map[string]struct {
		opened string
		then   func(t *testing.T, dealID string, check map[string]any)
		paid   string
		line   string
	}{
		"yes":       {byCardShop, func(t *testing.T, id string, c map[string]any) { approved(t, id, c) }, "", ""},
		"hold":      {byCardShop, wayNo, "", pageSaysCard},
		"no answer": {byCardShop, func(*testing.T, string, map[string]any) {}, "", pageSaysCard},
		"recorded after the order's card": {noWay, func(t *testing.T, id string, c map[string]any) {
			approved(t, id, c)
			dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"checkout","recourse":`+byCardShop+`}`))
		}, "", pageSaysCard},
		"not on the order's card": {noWay, func(t *testing.T, id string, c map[string]any) {
			assert.NotContains(t, c["card"], "rail")
			approved(t, id, c)
		}, byCardShop, pageSaysCard},
		"another way since, and back": {byCardShop, func(t *testing.T, id string, c map[string]any) {
			approved(t, id, c)
			dealRun(t, "note", "--deal", id, "--kind", "change", "--input", writeJSON(t, `{"source":"checkout","recourse":{"rail":"paypal"}}`))
		}, byCardShop, pageSaysCard},
	} {
		t.Run(name, func(t *testing.T) {
			dealID, check := order(t, c.opened)
			c.then(t, dealID, check)
			wayAgree(t, dealID)
			paid := wayCheck(t, dealID, "pay", c.paid, "")
			if c.line != "" {
				asksWay(t, paid, c.line)
				return
			}
			passesWay(t, paid)
		})
	}
}

// Rules the person approved admit an order but name no way to pay: its first
// payment asks once, on one card with whatever else is open there.
func TestAnOrderTheRulesAdmitAsksAboutTheWayOnce(t *testing.T) {
	const account = `"bank_account":"GB29NWBK60161331927122"`
	for name, c := range map[string]struct{ pack, rail, refundable, conditions string }{
		"retail":   {retailPackPath(t), "card", "true", ""},
		"business": {businessPackPath(t), "invoice", "false", `"payment_term":"30 days after the invoice"`},
	} {
		t.Run(name, func(t *testing.T) {
			statusHome(t)
			approveNamed(t, name)
			recourse := `{"rail":"` + c.rail + `","rail_by":"shop","refundable":` + c.refundable + `}`
			offer, paid := retailOffer(4000), account
			if c.conditions != "" {
				offer = strings.Replace(offer, `"currency": "USD"}`, `"currency": "USD", "conditions": {`+c.conditions+`}}`, 1)
				require.Contains(t, offer, c.conditions)
				paid = c.conditions + `,` + account
			}
			dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
			dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 50 dollars","max_total_minor":5000}`),
				"--opening", writeJSON(t, `{"type":"purchase","who":`+kettleWho+`,"recourse":`+recourse+`}`))
			require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", c.pack)["verdict"])
			dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
			pay := func() map[string]any {
				in := strings.Replace(retailPay(4000, "USD", c.rail, c.refundable == "true", kettleWho), `"terms":{`, `"terms":{"conditions":{`+paid+`},`, 1)
				return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
			}
			check := pay()
			asksWay(t, check, "The shop's page says "+c.rail+". A yes pays by "+c.rail+".")
			assert.Contains(t, check["card"], "No bank account was agreed for this order")
			approved(t, dealID, check)
			passesWay(t, pay())
		})
	}
}

// A card that offers no yes does not say what a yes pays by.
func TestACardWithNoYesSaysNothingOfTheWay(t *testing.T) {
	statusHome(t)
	approveNamed(t, "retail")
	dealID := packDeal(t, 4000, 5000, `{"type":"purchase","who":`+kettleWho+`,"recourse":`+byCardShop+`}`)
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	over := strings.Replace(retailPay(4000, "USD", "card", true, kettleWho), `"authorized_max_minor":4000`, `"authorized_max_minor":6000`, 1)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, over))
	require.Equal(t, []any{map[string]any{"id": "hold", "label": "Hold"}}, check["options"])
	assert.NotContains(t, check["card"], "A yes pays by")

	// Nor that it is paid as last time, on the card or in the report.
	wayBought(t, kettle, byCardShop, onlyCard)
	over = strings.TrimSuffix(over, "}") + `,"rails_offered":["card"]}`
	check = dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, over))
	require.Equal(t, []any{map[string]any{"id": "hold", "label": "Hold"}}, check["options"])
	assert.NotContains(t, check["card"], "as last time")
	assert.Empty(t, papersOf(t, dealID, "way_to_pay"))
}

func TestASourceOfTheWayNeedsItsWay(t *testing.T) {
	newV1Side(t)
	dealID := wayAgreed(t, kettle, byCardShop)
	for _, c := range []struct{ recourse, want string }{
		{`{"rail_by":"shop"}`, "goes only with recourse.rail"}, {`{"rail":"card","rail_by":"agent"}`, `"shop" (its page or checkout) or "person"`},
	} {
		input := strings.TrimSuffix(approvalShownPayInput(), "}") + `,"recourse":` + c.recourse + `}`
		assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, input)), c.want)
		assert.Contains(t, v1Err(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"checkout","recourse":`+c.recourse+`}`)), c.want)
	}
}

// The way holds again at the same website, in words, and nothing of it reaches
// a sealed record.
func TestTheWayHoldsAtTheNextPurchase(t *testing.T) {
	newV1Side(t)
	_, first := wayBought(t, kettle, byCardShop, onlyCard)
	asksWay(t, first, pageSaysCard)

	// The order's card says it, and so does a payment that asks nothing.
	second := wayOrdered(t, kettle, byCardShop)
	order := dealCheckOf(t, second, `{"action":"commit","terms":{"item":"lamp","price_minor":6000,"currency":"USD","conditions":{"delivery":"express"}},"rails_offered":["card"]}`)
	require.Equal(t, "pause", order["verdict"])
	assert.Contains(t, order["card"], cardAsLast)

	third, check := wayBought(t, `{"name":"Kettle Shop","domain":"www.kettle.example"}`, byCardShop, onlyCard)
	passesWay(t, check)
	assert.Contains(t, check["say"], cardAsLast)
	said := papersOf(t, third, "way_to_pay")
	require.Len(t, said, 1)
	assert.Contains(t, said[0], cardAsLast)

	// The purchase after one that asked nothing rests on the same yes.
	_, check = wayBought(t, kettle, byCardShop, onlyCard)
	passesWay(t, check)

	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), third)
		require.NoError(t, err)
		sealed, err := json.Marshal(journal)
		require.NoError(t, err)
		for _, name := range []string{"rail_by", "rails_offered", "way_again", "as last time"} {
			assert.NotContains(t, string(sealed), name)
		}
	})
}

// Each of these asks again at the next purchase.
func TestTheWayIsAskedAgain(t *testing.T) {
	const withMail = `{"name":"Kettle Shop","domain":"kettle.example","email":"%s"}`
	local := func(t *testing.T, dealID, from, to string) {
		execStore(t, `UPDATE deal_v1_events SET local=replace(local,?,?) WHERE deal_id=? AND instr(local,?)>0`, from, to, dealID, from)
	}
	for name, c := range map[string]struct {
		first, next string // the shop, kettle when empty
		offered     string
		between     func(t *testing.T, dealID string)
	}{
		"no ways offered":              {offered: ""},
		"more ways offered":            {offered: `["card","paypal"]`},
		"another way offered":          {offered: `["paypal"]`},
		"another subdomain":            {next: `{"name":"Kettle Shop","domain":"tea.kettle.example"}`, offered: onlyCard},
		"a neighbour on a public host": {first: `{"name":"Kettle Shop","domain":"kettle.myshopify.com"}`, next: `{"name":"Kettle Shop","domain":"kettle-two.myshopify.com"}`, offered: onlyCard},
		"a marketplace":                {first: `{"name":"Kettle Shop","domain":"etsy.com"}`, next: `{"name":"Kettle Shop","domain":"etsy.com"}`, offered: onlyCard},
		"no website":                   {first: `{"name":"Kettle Shop","email":"a@kettle.example"}`, next: `{"name":"Kettle Shop","email":"a@kettle.example"}`, offered: onlyCard},
		"other contact details":        {first: fmt.Sprintf(withMail, "a@kettle.example"), next: fmt.Sprintf(withMail, "b@kettle.example"), offered: onlyCard},
		"a changed local step": {offered: onlyCard, between: func(t *testing.T, id string) {
			local(t, id, `"item":"lamp"`, `"item":"lump"`)
		}},
		"the yes taken back": {offered: onlyCard, between: func(t *testing.T, id string) {
			var check map[string]any
			withSession(t, func(s *dealSession) {
				events, err := s.v1Events(t.Context(), id)
				require.NoError(t, err)
				for _, se := range events {
					if se.Event.Check != nil {
						check = map[string]any{"check_id": se.CapsuleID, "card": se.Event.Check.Card}
					}
				}
			})
			wayNo(t, id, check)
		}},
		"another way named in an unpaid order": {offered: onlyCard, between: func(t *testing.T, _ string) {
			wayOrdered(t, `{"name":"Lamp House","domain":"lamps.example"}`, `{"rail":"paypal","rail_by":"person"}`)
		}},
		"a no to another shop's card": {offered: onlyCard, between: func(t *testing.T, _ string) {
			id := wayAgreed(t, `{"name":"Lamp House","domain":"lamps.example"}`, byCardShop)
			wayNo(t, id, wayCheck(t, id, "pay", "", ""))
		}},
		"a newer purchase another way": {offered: onlyCard, between: func(t *testing.T, _ string) {
			wayBought(t, kettle, `{"rail":"paypal","rail_by":"shop","refundable":true}`, "")
		}},
		"a newer purchase with no card": {offered: onlyCard, between: func(t *testing.T, _ string) {
			_, check := wayBought(t, kettle, byCardPerson, "")
			passesWay(t, check)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			newV1Side(t)
			first, next := cli.FirstNonEmpty(c.first, kettle), cli.FirstNonEmpty(c.next, kettle)
			dealID, _ := wayBought(t, first, byCardShop, onlyCard)
			if c.between != nil {
				setClock(t, frozenAt(cli.Clock().Add(time.Minute)))
				c.between(t, dealID)
			}
			check := wayCheck(t, wayAgreed(t, next, byCardShop), "pay", byCardShop, c.offered)
			asksWay(t, check, pageSaysCard)
		})
	}
}

// A purchase that asked nothing leads back to the yes it relied on, and only to
// that one, at a shop that is still the same.
func TestTheWayLeadsBackToItsOwnYes(t *testing.T) {
	const withMail = `{"name":"Kettle Shop","domain":"kettle.example","email":"%s"}`
	again := func(t *testing.T, who string) map[string]any {
		return wayCheck(t, wayAgreed(t, who, byCardShop), "pay", byCardShop, onlyCard)
	}
	t.Run("the contact details of the first purchase differ", func(t *testing.T) {
		newV1Side(t)
		wayBought(t, fmt.Sprintf(withMail, "a@kettle.example"), byCardShop, onlyCard)
		_, second := wayBought(t, kettle, byCardShop, onlyCard)
		passesWay(t, second)
		asksWay(t, again(t, fmt.Sprintf(withMail, "b@kettle.example")), pageSaysCard)
	})
	t.Run("a purchase in between has other contact details", func(t *testing.T) {
		newV1Side(t)
		wayBought(t, fmt.Sprintf(withMail, "b@kettle.example"), byCardShop, onlyCard)
		_, second := wayBought(t, fmt.Sprintf(withMail, "a@kettle.example"), byCardShop, onlyCard)
		asksWay(t, second, pageSaysCard)
		_, third := wayBought(t, kettle, byCardShop, onlyCard)
		passesWay(t, third)
		asksWay(t, again(t, fmt.Sprintf(withMail, "b@kettle.example")), pageSaysCard)
	})
	t.Run("the payment alone named the contact details", func(t *testing.T) {
		newV1Side(t)
		dealID := wayAgreed(t, kettle, byCardShop)
		in := strings.TrimSuffix(approvalShownPayInput(), "}") + `,"who":` + fmt.Sprintf(withMail, "a@kettle.example") + `,"rails_offered":["card"]}`
		payTo(t, dealID, dealCheckOf(t, dealID, in), legSettled)
		asksWay(t, again(t, fmt.Sprintf(withMail, "b@kettle.example")), pageSaysCard)
	})
	for _, rail := range []string{"paypal", "card"} {
		t.Run("another purchase by "+rail+" settled in the same second", func(t *testing.T) {
			newV1Side(t)
			wayBought(t, kettle, byCardShop, onlyCard)
			at := cli.Clock()
			setClock(t, frozenAt(at.Add(-time.Minute))) // wayOrdered moves it on by one
			wayBought(t, kettle, `{"rail":"`+rail+`","rail_by":"shop","refundable":true}`, "")
			require.Equal(t, at, cli.Clock())
			asksWay(t, again(t, kettle), pageSaysCard)
		})
	}
	for name, since := range map[string]int{"the note names another yes": 0, "the note of a purchase in between does": 1} {
		t.Run(name, func(t *testing.T) {
			newV1Side(t)
			_, older := wayBought(t, kettle, byCardShop, "")
			wayBought(t, kettle, byCardShop, "")
			carried, check := wayBought(t, kettle, byCardShop, onlyCard)
			passesWay(t, check)
			noteOf := func() (w *wayAgain) {
				withSession(t, func(s *dealSession) {
					events, err := s.v1Events(t.Context(), carried)
					require.NoError(t, err)
					for _, se := range events {
						if c := se.Event.Check; c != nil && c.WayAgain != nil {
							w = c.WayAgain
						}
					}
				})
				return w
			}
			for range since {
				_, check = wayBought(t, kettle, byCardShop, onlyCard)
				passesWay(t, check)
			}
			note := noteOf()
			require.NotNil(t, note)
			other := older["check_id"].(string)
			execStore(t, `UPDATE deal_v1_events SET local=replace(local,?,?) WHERE deal_id=? AND instr(local,'"way_again"')>0`, `"check":"`+note.Check+`"`, `"check":"`+other+`"`, carried)
			require.Equal(t, other, noteOf().Check)
			asksWay(t, again(t, kettle), pageSaysCard)
		})
	}
}

// A no and then a yes within one second: the yes is the later word.
func TestAYesAfterANoInTheSameSecondHoldsAgain(t *testing.T) {
	newV1Side(t)
	dealID := wayAgreed(t, kettle, byCardShop)
	wayNo(t, dealID, wayCheck(t, dealID, "pay", "", ""))
	payTo(t, dealID, wayCheck(t, dealID, "pay", "", ""), legSettled)
	passesWay(t, wayCheck(t, wayAgreed(t, kettle, byCardShop), "pay", "", onlyCard))
}

// Only the way holds again: a higher amount and a changed account still ask.
func TestOnlyTheWayHoldsAgain(t *testing.T) {
	newV1Side(t)
	wayBought(t, kettle, byCardShop, onlyCard)
	dealID := wayAgreed(t, kettle, byCardShop)
	input := strings.TrimSuffix(approvalShownPayInput(), "}") + `,"rails_offered":["card"]}`
	over := dealCheckOf(t, dealID, strings.NewReplacer(`"amount_minor":6000`, `"amount_minor":9000`, `"authorized_max_minor":6000`, `"authorized_max_minor":9000`).Replace(input))
	require.Equal(t, "pause", over["verdict"])
	assert.Contains(t, over["card"], cardAsLast)
	account := dealCheckOf(t, dealID, strings.Replace(input, `"terms":{`, `"terms":{"conditions":{"bank_account":"`+firstIBAN+`"},`, 1))
	require.Equal(t, "pause", account["verdict"])
	assert.Contains(t, account["card"], cardAsLast)
	assert.Contains(t, account["card"], "No bank account was agreed for this order")
}

// A checked payment still holds when it is sent, unless the person, after the
// check, named another way or said no to this one: in this deal always, in
// another one where nothing of this deal covers the way.
func TestThePaymentStopsWhereTheWayEndedAfterItsCheck(t *testing.T) {
	lamps := `{"name":"Lamp House","domain":"lamps.example"}`
	checks := map[string]func(t *testing.T) (string, map[string]any){
		"carried": func(t *testing.T) (string, map[string]any) {
			wayBought(t, kettle, byCardShop, onlyCard)
			dealID := wayAgreed(t, kettle, byCardShop)
			return dealID, wayCheck(t, dealID, "pay", "", onlyCard)
		},
		// Such a check says nothing of who named the way, and the same check would ask now.
		"before the rule": func(t *testing.T) (string, map[string]any) {
			dealID := wayAgreed(t, kettle, byCardShop)
			asksWay(t, wayCheck(t, dealID, "pay", "", ""), pageSaysCard)
			check := wayCheck(t, dealID, "pay", byCardPerson, "")
			execStore(t, `UPDATE deal_v1_events SET local=replace(local,?,'') WHERE deal_id=? AND instr(local,'"snapshot"')>0`, `,"rail_by":"person"`, dealID)
			withSession(t, func(s *dealSession) {
				events, err := s.v1Events(t.Context(), dealID)
				require.NoError(t, err)
				for _, se := range events {
					if snap := se.Event.Snapshot; snap != nil && snap.Recourse != nil {
						require.Empty(t, snap.Recourse.RailBy)
					}
					if c := se.Event.Check; c != nil {
						require.Nil(t, c.WayAgain)
					}
				}
			})
			return dealID, check
		},
		"named": func(t *testing.T) (string, map[string]any) {
			// Another way named before the payment's check, in the same second, is no later word.
			dealID := wayAgreed(t, kettle, byCardPerson)
			wayCheck(t, dealID, "commit", `{"rail":"paypal","rail_by":"person","refundable":true}`, "")
			return dealID, wayCheck(t, dealID, "pay", byCardPerson, "")
		},
		"said yes": func(t *testing.T) (string, map[string]any) {
			dealID := wayAgreed(t, kettle, byCardShop)
			check := wayCheck(t, dealID, "pay", "", "")
			asksWay(t, check, pageSaysCard)
			approved(t, dealID, check)
			return dealID, check
		},
	}
	// hereCard is another card of this deal that names the way.
	hereCard := func(t *testing.T, dealID string) map[string]any {
		card := dealCheckOf(t, dealID, `{"action":"commit","terms":{"item":"lamp","price_minor":6000,"currency":"USD","conditions":{"delivery":"express"}},"recourse":`+byCardShop+`}`)
		require.Contains(t, card["card"], "on the card rail")
		return card
	}
	const elsewhere, here = "elsewhere", "here"
	for name, c := range map[string]struct {
		after func(t *testing.T, dealID string)
		stops string
	}{
		"nothing since": {func(*testing.T, string) {}, ""},
		"another purchase settled": {func(t *testing.T, _ string) {
			wayBought(t, kettle, `{"rail":"paypal","rail_by":"shop","refundable":true}`, "")
		}, ""},
		"another way named elsewhere": {func(t *testing.T, _ string) { wayOrdered(t, lamps, `{"rail":"paypal","rail_by":"person"}`) }, elsewhere},
		"a no elsewhere": {func(t *testing.T, _ string) {
			id := wayAgreed(t, lamps, byCardShop)
			wayNo(t, id, wayCheck(t, id, "pay", "", ""))
		}, elsewhere},
		"another way named here": {func(t *testing.T, id string) {
			wayCheck(t, id, "commit", `{"rail":"paypal","rail_by":"person","refundable":true}`, "")
		}, here},
		"a no here": {func(t *testing.T, id string) { wayNo(t, id, hereCard(t, id)) }, here},
		"a no here, a yes, and the same no again": {func(t *testing.T, id string) {
			card := hereCard(t, id)
			wayNo(t, id, card)
			approved(t, id, hereCard(t, id))
			wayNo(t, id, card)
		}, ""},
		"a no here, a yes, then a yes and a no to the first card": {func(t *testing.T, id string) {
			card := hereCard(t, id)
			wayNo(t, id, card)
			approved(t, id, card)
			approved(t, id, hereCard(t, id))
			wayNo(t, id, card)
		}, here},
		"a no here and then a yes": {func(t *testing.T, id string) {
			wayNo(t, id, hereCard(t, id))
			approved(t, id, hereCard(t, id))
		}, ""},
	} {
		for kind, checked := range checks {
			t.Run(kind+"/"+name, func(t *testing.T) {
				newV1Side(t)
				dealID, check := checked(t)
				if kind != "said yes" {
					passesWay(t, check)
				}
				c.after(t, dealID)
				send := []string{"settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash"}
				if covered := kind == "named" || kind == "said yes"; c.stops == here || c.stops == elsewhere && !covered {
					assert.Contains(t, v1Err(t, send...), "named another way to pay or said no to paying by card")
					return
				}
				dealRun(t, send...)
			})
		}
	}
}

// A no in another deal from before the check, said again after it, is no new word.
func TestANoSaidAgainElsewhereStopsNoPayment(t *testing.T) {
	newV1Side(t)
	other := wayAgreed(t, `{"name":"Lamp House","domain":"lamps.example"}`, byCardShop)
	card := wayCheck(t, other, "pay", "", "")
	wayNo(t, other, card)
	wayBought(t, kettle, byCardShop, onlyCard)
	dealID := wayAgreed(t, kettle, byCardShop)
	check := wayCheck(t, dealID, "pay", "", onlyCard)
	passesWay(t, check)
	wayNo(t, other, card)
	dealRun(t, "settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
}

// A payment the shop signed as a test moves no money: nothing asks about its way
// to pay, and naming another way elsewhere doesn't stop it.
func TestAShopsTestPaymentIsNotHeldToTheWay(t *testing.T) {
	h := agreedBoth(t, testPaymentOffer("yes"))
	h.buyer.act(t)
	opening := strings.Replace(v1Opening, `"rail_by": "person"`, `"rail_by": "shop"`, 1)
	require.Contains(t, opening, `"shop"`)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, opening))
	check := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"T-1001"`)))
	passesWay(t, check)
	wayOrdered(t, `{"name":"Lamp House","domain":"lamps.example"}`, `{"rail":"paypal","rail_by":"person"}`)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ucp.order_id")
}

func TestWebsiteOf(t *testing.T) {
	for in, want := range map[string]string{
		"kettle.example": "kettle.example", "WWW.Kettle.example.": "kettle.example", "https://www.kettle.example:8443/lamp": "kettle.example",
		"tea.kettle.example": "tea.kettle.example", "etsy.com": "", "": "",
	} {
		assert.Equal(t, want, websiteOf(dealWho{Domain: in}, ""), in)
	}
	assert.Empty(t, websiteOf(dealWho{Domain: "kettle.example"}, "marketplace"))
}

func TestCardNamesWay(t *testing.T) {
	for _, c := range []struct {
		card, rail string
		want       bool
	}{
		{"Pay $60 on the card rail, refundable", "card", true}, {"on the credit card rail", "card", false}, {"on the card rail", "credit_card", false},
		{"on the x402 rail (an online payment standard)", "x402", true}, {"A yes pays by bank transfer.", "bank_transfer", true}, {"on the Apple Pay rail", "apple_pay", true},
		{"no money moves", "simulated", false}, {"on the  rail", "", false},
	} {
		assert.Equal(t, c.want, cardNamesWay(c.card, c.rail), "%s: %s", c.rail, c.card)
	}
}
