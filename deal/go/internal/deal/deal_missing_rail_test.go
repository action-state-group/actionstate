// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// How an order is paid is only what the shop's page or the person said
// (actionstate#4502): where nobody did, the program says that it is missing
// and never pushes the agent to fill it in.

const cardOnly = "a card payment I know is refundable"

// withRecourse is the opening with its way to pay replaced, "" for none.
func withRecourse(t *testing.T, recourse string) string {
	t.Helper()
	const stated = `"recourse": {"rail": "card", "refundable": true}`
	require.Contains(t, v1Opening, stated)
	if recourse == "" {
		return strings.Replace(v1Opening, ", "+stated, "", 1)
	}
	return strings.Replace(v1Opening, stated, `"recourse":`+recourse, 1)
}

func TestAnOrderWithNoRailIsRefusedAsThat(t *testing.T) {
	approvedRetail(t)
	const dontKnow, silent, ask = "I don't know how this order is paid, so I can't place it yet.", "The shop doesn't say whether this payment can be refunded.", "How will you pay for it?"
	for name, c := range map[string]struct {
		recourse, says string
		not            []string
	}{
		"refundable, no rail":      {`{"refundable":true}`, ask, []string{silent, "this isn't one"}},
		"nothing recorded":         {"", silent, []string{dontKnow, ask}},
		"card, no word on refunds": {`{"rail":"card"}`, silent, []string{dontKnow, ask}},
		"not refundable, no rail":  {`{"refundable":false}`, "this isn't one", []string{dontKnow, ask, silent}},
		"another rail":             {`{"rail":"lightning","refundable":false}`, "this isn't one", []string{dontKnow, ask, silent}},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := packDeal(t, 4000, 5000, withRecourse(t, c.recourse))
			out, err := invoke(t, "", admitPackArgs(dealID, t)...)
			require.ErrorIs(t, err, cli.ErrRefused, out)
			assert.Contains(t, out, c.says)
			assert.Contains(t, out, cardOnly)
			for _, not := range c.not {
				assert.NotContains(t, out, not)
			}
			assert.Contains(t, out, "Nothing was ordered or paid")
		})
	}
	// The question ends the text only when it is the one thing in the way.
	over := packDeal(t, 6000, 5000, withRecourse(t, `{"refundable":true}`))
	out, err := invoke(t, "", admitPackArgs(over, t)...)
	require.ErrorIs(t, err, cli.ErrRefused, out)
	assert.Contains(t, out, dontKnow)
	assert.NotContains(t, out, ask)

	// Under $10 the rules need no rail, and none is named.
	small := packDeal(t, 400, 5000, withRecourse(t, ""))
	res := dealRun(t, "admit", "--deal", small, "--pack", retailPackPath(t))
	assert.Equal(t, "GO", res["verdict"])
	assert.NotContains(t, res["say"], "card payment")
}

// The business rules' question is asked only where the seller's term, which
// the person's answer cannot give, is stated.
func TestABusinessOrderWithNoRail(t *testing.T) {
	statusHome(t)
	approveNamed(t, "business")
	const says = "Your rules only let me order on an invoice with a stated payment term."
	for term, asks := range map[string]bool{"30 days after the invoice": true, "\u200b": false, "": false} {
		offer := retailOffer(4000)
		if term != "" {
			require.Contains(t, offer, `"currency": "USD"}`)
			offer = strings.Replace(offer, `"currency": "USD"}`, `"currency": "USD", "conditions": {"payment_term": "`+term+`"}}`, 1)
		}
		dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
		dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 50 dollars","max_total_minor":5000}`), "--opening", writeJSON(t, withRecourse(t, "")))
		out, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", dealID, "--pack", businessPackPath(t))
		require.ErrorIs(t, err, cli.ErrRefused, out)
		assert.Contains(t, out, says, "%q", term)
		assert.Equal(t, asks, strings.Contains(out, "How will you pay for it?"), "%q: %s", term, out)
	}
}

// A pay check whose checkout shows no way to pay is held for that, with its
// own advice, and its card does not borrow the opening's rail.
func TestAPayCheckWithNoRailSaysSo(t *testing.T) {
	const stated = `"recourse":{"rail":"card","refundable":true},`
	const tell, another = "I can't pay here yet, because the checkout doesn't show how it is paid. Nothing was paid. Tell me how you pay here, and I'll check it again.", "start a new offer paid by a refundable card"
	for name, c := range map[string]struct {
		total      int64
		recourse   string
		says, next string
	}{
		"nothing shown, the shop said it refunds": {4000, "", tell, ""},
		"refundable, no rail":                     {4000, `"recourse":{"refundable":true},`, tell, ""},
		"not refundable":                          {4000, `"recourse":{"refundable":false},`, "need a refundable card payment", another},
		"over the limit":                          {6000, "", "the checkout doesn't show how it is paid", "raise your limit and start a new offer."},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := retailAgreed(t, 4000, 5000)
			got := dealCheckOf(t, dealID, strings.Replace(retailPay(c.total, "USD", "card", true, kettleWho), stated, c.recourse, 1))
			card := got["card"].(string)
			assert.Contains(t, card, c.says)
			assert.Contains(t, card, c.next)
			assert.NotContains(t, card, "on the card rail")
			if c.next != another {
				assert.NotContains(t, card, "refundable card")
			}
		})
	}
}

// An order admitted under $10 with nothing said about refunds, whose checkout
// comes to more: no answer of the person's helps, so none is asked for.
func TestAPayCheckWithNoRailAndNoRefundWordAsksNothing(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 900, 5000, withRecourse(t, `{"rail":"card"}`))
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	in := strings.Replace(retailPay(1100, "USD", "card", true, kettleWho), `"recourse":{"rail":"card","refundable":true},`, "", 1)
	got := dealCheckOf(t, dealID, strings.Replace(in, `"price_minor":4000`, `"price_minor":900`, 1))
	assert.Contains(t, got["card"], "The checkout doesn't show how it is paid or whether it can be refunded, so your rules don't let me pay it. Nothing was paid. You can place the order yourself.")
	assert.NotContains(t, got["card"], "Tell me how you pay")
}

// Both forms of the refusal that asks for a rail say where it comes from.
func TestTheRefusalsForNoRailSayToAsk(t *testing.T) {
	alone := missingFromCheck(dealSnapshot{Action: "pay"}, dealState{}, true)
	require.NotEmpty(t, alone)
	for _, text := range []string{alone[0].alone, alone[0].brief} {
		assert.Contains(t, text, "when neither does, ask the person, never fill it in")
	}
	whole := checkInputRefusal(dealSnapshot{Action: "pay"}, []byte(`{"action":"pay"}`), "", dealState{}, nil, true)
	assert.ErrorContains(t, whole, "ask the person, never fill it in")
	assert.ErrorContains(t, whole, "authorized_max_minor")
}

// The line on a payment says what was said of refunds: at this checkout, else
// at the opening on the same way to pay, and "not stated" when nobody said.
func TestThePayLineTellsSilenceOnRefundsFromANo(t *testing.T) {
	approvedRetail(t)
	for name, c := range map[string]struct{ opening, checkout, says string }{
		"nobody said":           {`{"rail":"card"}`, `{"rail":"card"}`, "You pay by card, refunds not stated."},
		"the checkout says no":  {`{"rail":"card"}`, `{"rail":"card","refundable":false}`, "You pay by card, not refundable."},
		"only the opening said": {`{"rail":"card","refundable":true}`, `{"rail":"card"}`, "You pay by card, recorded as refundable."},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := packDeal(t, 400, 5000, withRecourse(t, c.opening))
			require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
			dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
			in := strings.Replace(retailPay(400, "USD", "card", true, kettleWho), `"recourse":{"rail":"card","refundable":true}`, `"recourse":`+c.checkout, 1)
			got := dealCheckOf(t, dealID, strings.Replace(in, `"price_minor":4000`, `"price_minor":400`, 1))
			assert.Contains(t, got["say"], c.says, "%v", got)
		})
	}
}

// A checkout that shows no way to pay, or no word on refunds, is not given one
// because an earlier check of the deal stated another way (actionstate#4319).
func TestAnEarlierCheckDoesNotFillInTheCheckoutsWayToPay(t *testing.T) {
	const stated = `"recourse":{"rail":"card","refundable":true},`
	for name, c := range map[string]struct{ earlier, checkout string }{
		"no way to pay":                  {"invoice", ""},
		"no way to pay, after no return": {"zelle", ""},
		"no word on refunds":             {"invoice", `"recourse":{"rail":"card"},`},
	} {
		t.Run(name, func(t *testing.T) {
			check := func(earlier bool) string {
				dealID := retailAgreed(t, 4000, 5000)
				if earlier {
					dealCheckOf(t, dealID, strings.Replace(retailPay(4000, "USD", "card", true, kettleWho), stated, `"recourse":{"rail":"`+c.earlier+`"},`, 1))
				}
				return dealCheckOf(t, dealID, strings.Replace(retailPay(4000, "USD", "card", true, kettleWho), stated, c.checkout, 1))["card"].(string)
			}
			alone, after := check(false), check(true)
			const unshown, needsCard = "the checkout doesn't show how it is paid", "need a refundable card payment"
			assert.Equal(t, strings.Contains(alone, unshown), strings.Contains(after, unshown), "alone:\n%s\nafter:\n%s", alone, after)
			assert.Equal(t, strings.Contains(alone, needsCard), strings.Contains(after, needsCard), "alone:\n%s\nafter:\n%s", alone, after)
		})
	}
}

// What was said of refunds on a card is not said of an invoice: neither the
// card, the sealed check nor the remote check's request carries it over.
func TestARefundWordStaysWithItsWayToPay(t *testing.T) {
	approvedRetail(t)
	for _, said := range []string{"true", "false"} {
		t.Run(said, func(t *testing.T) {
			dealID := packDeal(t, 400, 5000, withRecourse(t, `{"rail":"card","refundable":`+said+`}`))
			require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
			dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
			var asked string
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				asked = string(b)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer remote.Close()
			t.Setenv(dealCheckURLEnv, remote.URL)
			in := strings.Replace(retailPay(400, "USD", "card", true, kettleWho), `"recourse":{"rail":"card","refundable":true}`, `"recourse":{"rail":"invoice"}`, 1)
			got := dealCheckOf(t, dealID, strings.Replace(in, `"price_minor":4000`, `"price_minor":400`, 1))
			remote.Close() // waits for the handler, which writes asked
			assert.Equal(t, "pause", got["verdict"])
			assert.NotContains(t, got["card"], "refundable")
			assert.Contains(t, asked, `"rail":"invoice"`)
			assert.NotContains(t, asked, "refundable")
			var checks int
			for _, step := range v1Steps(t, dealID) {
				if step.Event.Check != nil {
					checks++
					assert.NotContains(t, step.Event.Check.Notes, "not refundable")
				}
			}
			assert.Equal(t, 1, checks)
		})
	}
}

// v1Steps are the sealed steps of an x-deal-v1 deal. The session is closed at
// once: the next command needs the store.
func v1Steps(t *testing.T, dealID string) []sealedEvent {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	s, err := openDealSession(t.Context(), p)
	require.NoError(t, err)
	events, err := s.v1Events(t.Context(), dealID)
	require.NoError(t, s.close())
	require.NoError(t, err)
	return events
}
