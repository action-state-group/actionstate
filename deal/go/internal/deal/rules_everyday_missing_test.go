package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOverlayRecourse(t *testing.T) {
	yes, no := true, false
	agreed := dealRecourse{Rail: "card", Refundable: &yes}
	for name, tc := range map[string]struct{ top, want dealRecourse }{
		"nothing stated":            {dealRecourse{}, agreed},
		"the agreed rail alone":     {dealRecourse{Rail: "card"}, agreed},
		"refundable stated alone":   {dealRecourse{Refundable: &no}, dealRecourse{Rail: "card", Refundable: &no}},
		"a stated value wins":       {dealRecourse{Rail: "card", Refundable: &no}, dealRecourse{Rail: "card", Refundable: &no}},
		"another rail":              {dealRecourse{Rail: "lightning"}, dealRecourse{Rail: "lightning"}},
		"another rail, as it shows": {dealRecourse{Rail: "lightning", Refundable: &no}, dealRecourse{Rail: "lightning", Refundable: &no}},
	} {
		assert.Equal(t, tc.want, overlayRecourse(agreed, tc.top).onItsRail(), name)
	}
	assert.Equal(t, dealRecourse{Rail: "card", Refundable: &yes}, overlayRecourse(dealRecourse{Refundable: &yes}, dealRecourse{Rail: "card"}).onItsRail(), "a rail named for the first time")
	// A change moved the rail and an approval then adopted it: still unknown.
	moved := overlayRecourse(agreed, dealRecourse{Rail: "paypal"})
	assert.Equal(t, dealRecourse{Rail: "paypal"}, overlayRecourse(agreed, moved).onItsRail(), "adopted after the move")
	// The values an overlay gives are unchanged, so a record sealed before
	// this is recomputed as it was.
	assert.Equal(t, &yes, moved.Refundable)
}

// The one rule that decides refundability (actionstate#2875): it is read only
// when the rail in use is the rail it was said of. Every rail against every
// rail, said yes or no, directly and after a later agreement adopted the move.
func TestRefundabilityIsReadOnlyOnTheRailItWasSaidOf(t *testing.T) {
	var rails []string
	for r := range railNames {
		rails = append(rails, r)
	}
	for r := range railsWithoutRecourse {
		if _, named := railNames[r]; !named {
			rails = append(rails, r)
		}
	}
	require.Greater(t, len(rails), 10)
	for _, said := range []bool{true, false} {
		for _, a := range rails {
			agreed := dealRecourse{Rail: a, Refundable: &said}
			for _, b := range rails {
				moved := overlayRecourse(agreed, dealRecourse{Rail: b})
				adopted := overlayRecourse(agreed, moved)
				want := dealRecourse{Rail: b}
				if a == b {
					want.Refundable = &said
				}
				assert.Equal(t, want, moved.onItsRail(), "%s said %t, then %s", a, said, b)
				assert.Equal(t, want, adopted.onItsRail(), "%s said %t, then %s, then agreed", a, said, b)
				stated := !said
				assert.Equal(t, dealRecourse{Rail: b, Refundable: &stated}, overlayRecourse(agreed, dealRecourse{Rail: b, Refundable: &stated}).onItsRail(), "%s, then %s says %t", a, b, stated)
			}
		}
	}
}

// A pay check that leaves the way back out, or gives the rail alone, is checked
// with what the deal agreed (actionstate#2875): the opening of everydayBuyer
// says a refundable card.
func TestAPayCheckReadsTheAgreedRecourse(t *testing.T) {
	const refund = "r08-non-refundable-or-hard-to-undo"
	pay := func(t *testing.T, recourse string) map[string]any {
		h := everydayBuyer(t)
		pinEverydayLimits(t, 7000, 10000)
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},%s"payment_ref":%q}`, recourse, v1LnHash)))
	}
	for name, recourse := range map[string]string{
		"left out":       ``,
		"the rail alone": `"recourse":{"rail":"card"},`,
	} {
		t.Run(name, func(t *testing.T) {
			out := pay(t, recourse)
			require.Equal(t, "pass", rulesFinding(t, out, refund)["verdict"], "%v", out)
			assert.Contains(t, out["card"], "· refundable")
		})
	}
	t.Run("another rail", func(t *testing.T) {
		out := pay(t, `"recourse":{"rail":"paypal"},`)
		assert.NotEqual(t, "pass", rulesFinding(t, out, refund)["verdict"])
		assert.NotContains(t, out["card"], "· refundable")
	})
	t.Run("the rail changed since it was agreed", func(t *testing.T) {
		h := everydayBuyer(t)
		pinEverydayLimits(t, 7000, 10000)
		dealRun(t, "note", "--deal", h.dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the checkout","recourse":{"rail":"paypal"}}`))
		out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":%q}`, v1LnHash)))
		assert.NotEqual(t, "pass", rulesFinding(t, out, refund)["verdict"])
		assert.NotContains(t, out["card"], "· refundable")
	})
	t.Run("the rail changed by an approved check", func(t *testing.T) {
		// The opening names no way to pay: two approvals agree it, a card
		// and then PayPal with nothing said of a refund.
		h := agreedBoth(t, everydayOffer)
		h.buyer.act(t)
		dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, everydayIntent), "--opening", writeJSON(t, `{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example"}}`))
		pinEverydayLimits(t, 7000, 10000)
		check := func(recourse, ref string) map[string]any {
			return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},%s"payment_ref":%q}`, recourse, ref)))
		}
		approved(t, h.dealID, check(`"recourse":{"rail":"card","refundable":true},`, v1LnHash))
		approved(t, h.dealID, check(`"recourse":{"rail":"paypal"},`, strings.Repeat("cd", 32)))
		out := check(``, strings.Repeat("ef", 32))
		assert.NotEqual(t, "pass", rulesFinding(t, out, refund)["verdict"], "%v", out)
		assert.NotContains(t, out["card"], "· refundable")
	})
	t.Run("a stated no", func(t *testing.T) {
		out := pay(t, `"recourse":{"rail":"card","refundable":false},`)
		assert.Equal(t, "fail", rulesFinding(t, out, refund)["verdict"])
	})
}

// Under asg/everyday/0.3.11 a payment whose terms say nothing about a refund
// asks once, in the refund's own words; the rules that only record a missing
// fact hold nothing (actionstate#2875).
func TestEverydayMissingFactsOnAV1Deal(t *testing.T) {
	// The opening names no way to pay, so nothing was agreed about a refund.
	unsaid := func(h *handshakeV1) *handshakeV1 {
		h.buyer.act(t)
		dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, everydayIntent), "--opening", writeJSON(t, `{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example"}}`))
		return h
	}
	h := unsaid(agreedBoth(t, everydayOffer))
	pinEverydayLimits(t, 7000, 10000)
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"recourse":{"rail":"card"},"payment_ref":%q}`, v1LnHash)))
	rules := out["rules"].(map[string]any)
	require.Equal(t, "asg/everyday/0.3.11", rules["ruleset_id"])
	refund := rulesFinding(t, out, "r08-non-refundable-or-hard-to-undo")
	assert.Equal(t, "not_evaluable", refund["verdict"])
	assert.Equal(t, "ask", refund["disposition"])
	recorded := rulesFinding(t, out, "r10-materially-different-offer")
	assert.Equal(t, "not_evaluable", recorded["verdict"])
	assert.Nil(t, recorded["disposition"])
	assert.NotContains(t, differenceTexts(out), "r10-materially-different-offer")
	require.Equal(t, "pause", out["verdict"])
	assert.Equal(t, 1, strings.Count(out["card"].(string), "I couldn't find out whether you can get your money back"), "asked once: %s", out["card"])
	assert.NotContains(t, out["card"], "· refundable")

	// The same payment on a deal opened the same way, with the checkout's
	// answer stated, asks nothing about a refund.
	g := unsaid(agreedBoth(t, everydayOffer))
	pinEverydayLimits(t, 7000, 10000)
	stated := dealRun(t, "check", "--deal", g.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"recourse":{"rail":"card","refundable":true},"payment_ref":%q}`, v1LnHash)))
	assert.Equal(t, "pass", rulesFinding(t, stated, "r08-non-refundable-or-hard-to-undo")["verdict"])
	assert.NotContains(t, stated["card"], "whether you can get your money back")
	// It still holds, on the first-time seller alone: what is still missing is
	// only recorded.
	for _, id := range []string{"r10-materially-different-offer", "r22-unusual-counterparty-behaviour", "r26-stay-within-task-bounds"} {
		assert.Equal(t, "not_evaluable", rulesFinding(t, stated, id)["verdict"])
		assert.Nil(t, rulesFinding(t, stated, id)["disposition"])
		assert.NotContains(t, differenceTexts(stated), id)
	}
}

// Under approved retail rules an order under $10 is admitted on a rail with no
// way back, and the card at payment says why it asks: the irreversible payment,
// not a refund nobody spoke of. The profile pins the retail check, so the
// everyday rules do not run beside it (actionstate#3164).
func TestAnUnderTenDollarRetailOrderAsksAboutTheRailOnly(t *testing.T) {
	approvedRetail(t)
	dealID := packDeal(t, 900, 5000, `{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example"}}`)
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":900,"authorized_max_minor":900,"terms":{"item":"lamp","price_minor":900,"currency":"USD"},"recourse":{"rail":"lightning"},"payment_ref_after_payment":true,"who":`+kettleWho+`}`))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	assert.Contains(t, out["card"], "money paid this way can't be pulled back")
	assert.NotContains(t, out["card"], "couldn't find out")
	assert.Equal(t, "not_configured", out["rules"].(map[string]any)["status"])
}
