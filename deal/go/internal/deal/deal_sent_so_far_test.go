// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sentRef is a payment reference of its own.
func sentRef(c string) string { return strings.Repeat(c, 32) }

// orderPayCheck is a pay check of amount on an order whose terms state the
// whole price, 6000, as a deposit's and a balance's do (actionstate#4386).
func orderPayCheck(t *testing.T, dealID string, amount int, ref string) map[string]any {
	t.Helper()
	in := fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"terms":{"item":"lamp","price_minor":6000,"quantity":1,"currency":"USD"},"payment_ref":%q}`, amount, amount, sentRef(ref))
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
}

// overLimit is the check's over_limit difference, "" when it has none.
func overLimit(check map[string]any) string {
	for _, d := range check["differences"].([]any) {
		if m := d.(map[string]any); m["rule"] == "over_limit" {
			return m["text"].(string)
		}
	}
	return ""
}

func settleAs(t *testing.T, dealID string, check map[string]any, status string) {
	t.Helper()
	dealRun(t, "settle", "--deal", dealID, "--check", check["check_id"].(string), "--status", status, "--out", filepath.Join(t.TempDir(), status+".json"))
}

// limitedBuyer is a buyer whose per-order limit is 6000: the deal's own
// (intent) or the pinned rules' (pack).
func limitedBuyer(t *testing.T, which string) *handshakeV1 {
	t.Helper()
	h := everydayBuyer(t)
	if which == "pack" {
		pinEverydayLimits(t, 6000, 1000000)
		return h
	}
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at most 60 dollars","max_total_minor":6000}`))
	return h
}

// The deal's payments together are held to the per-order limit: a deposit and
// a balance that come to it are silent, and a cent more asks, naming what was
// sent by what became of it. The card never says "within".
func TestPaymentsOnOneDealTogetherAreHeldToThePerOrderLimit(t *testing.T) {
	said := map[string]string{
		"":        "I already sent $20 on this deal, and it isn't confirmed yet. With this payment it comes to $60.01, over ",
		"settled": "You've already paid $20 on this deal. With this payment it comes to $60.01, over ",
		"failed":  "A payment of $20 on this deal was recorded as failed, but the money may still have gone out, so it counts. With this payment it comes to $60.01, over ",
	}
	for _, which := range []string{"intent", "pack"} {
		for status, want := range said {
			t.Run(which+"_"+status, func(t *testing.T) {
				h := limitedBuyer(t, which)
				deposit := orderPayCheck(t, h.dealID, 2000, "a1")
				assert.Empty(t, overLimit(deposit))
				payOn(t, h.dealID, deposit)
				if status != "" {
					settleAs(t, h.dealID, deposit, status)
				}

				balance := orderPayCheck(t, h.dealID, 4000, "a2")
				assert.Empty(t, overLimit(balance), "deposit and balance come to the limit")
				if which == "pack" && status != "failed" {
					// The period's total already counts the deposit: it is
					// not added a second time.
					assertCaps(t, balance, "7d", "pass", 1000000, 6000)
				}

				more := orderPayCheck(t, h.dealID, 4001, "a3")
				require.Equal(t, "pause", more["verdict"], "%v", more)
				assert.Contains(t, overLimit(more), want)
				card := more["card"].(string)
				assert.Contains(t, card, want)
				assert.Contains(t, card, "per-order limit.")
				assert.Contains(t, card, "$60.01 in total on this deal, over ")
				assert.NotContains(t, card, "within your")
				assert.NotContains(t, card, "An earlier payment of")
				if status == "failed" {
					assert.Contains(t, card, "Check that it did not go through before you pay again.")
				}
				payOn(t, h.dealID, more) // the person's yes passes it
			})
		}
	}
}

// The issue's sequence, with no price in the check's terms: $30 sent and not
// confirmed, then $20, under a $40 limit for each order.
func TestASecondPaymentOverTheLimitIsAskedAbout(t *testing.T) {
	h := everydayBuyer(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at most 40 dollars each","max_total_minor":4000}`))
	payOn(t, h.dealID, everydayPayCheck(t, h.dealID, 3000, sentRef("b1")))
	second := everydayPayCheck(t, h.dealID, 2000, sentRef("b2"))
	require.Equal(t, "pause", second["verdict"], "%v", second)
	assert.Contains(t, second["card"], "I already sent $30 on this deal, and it isn't confirmed yet. With this payment it comes to $50, over your $40 per-order limit.")
}

// Payments that ended differently are said together, with the failed part
// named; its date only when it is one payment.
func TestMixedPaymentsNameTheFailedPart(t *testing.T) {
	h := limitedBuyer(t, "intent")
	for i, p := range []struct{ ref, status string }{{"c1", "failed"}, {"c2", ""}} {
		check := orderPayCheck(t, h.dealID, 1000+i, p.ref)
		payOn(t, h.dealID, check)
		if p.status != "" {
			settleAs(t, h.dealID, check, p.status)
		}
	}
	card := orderPayCheck(t, h.dealID, 5000, "c3")["card"].(string)
	assert.Contains(t, card, "Payments on this deal already come to $20.01. With this one it comes to $70.01, over your $60 per-order limit. That includes $10 recorded as failed on ")
	assert.Contains(t, card, ". It counts, because the money may still have gone out. Check that it did not go through before you pay again.")
	assert.NotContains(t, card, "An earlier payment of")

	failed := orderPayCheck(t, h.dealID, 500, "c4")
	payOn(t, h.dealID, failed)
	settleAs(t, h.dealID, failed, "failed")
	card = orderPayCheck(t, h.dealID, 5000, "c5")["card"].(string)
	assert.Contains(t, card, "That includes $15 recorded as failed. They count, because the money may still have gone out. Check that none of them went through before you pay again.")
}

// sayYes records the person's yes to check's card, when it asked.
func sayYes(t *testing.T, dealID string, check map[string]any) {
	t.Helper()
	if check["verdict"] != "pause" {
		return
	}
	_, err := answer(t, dealID, check["check_id"].(string), "Buy anyway", shownCard(t, check["card"].(string)))
	require.NoError(t, err)
}

// sendLN counts check's payment as sent, its yes already recorded.
func sendLN(t *testing.T, dealID string, check map[string]any) {
	t.Helper()
	dealRun(t, "settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
}

// Two checks that each passed before either was sent: the second send is
// refused, and names the first payment.
func TestASecondSendTogetherOverTheLimitIsRefused(t *testing.T) {
	for _, which := range []string{"intent", "pack"} {
		t.Run(which, func(t *testing.T) {
			h := limitedBuyer(t, which)
			first := orderPayCheck(t, h.dealID, 4000, "d1")
			sayYes(t, h.dealID, first)
			second := orderPayCheck(t, h.dealID, 3000, "d2")
			assert.Empty(t, overLimit(second))
			sayYes(t, h.dealID, second)
			sendLN(t, h.dealID, first)
			err := v1Err(t, "settle", "--deal", h.dealID, "--check", second["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
			assert.Contains(t, err, "I already sent $40 on this deal, and it isn't confirmed yet. With this payment it comes to $70, over ")
			assert.Contains(t, err, "Nothing was sent")
		})
	}
}

// The running total of a period counts an unconfirmed payment of another
// deal; each deal's per-order limit is its own.
func TestTheRunningTotalCountsAnotherDealsUnconfirmedPayment(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 10000)
	payOn(t, h.dealID, everydayPayCheck(t, h.dealID, 6000, sentRef("e1")))
	g := againWith(t, h)
	other := everydayPayCheck(t, g.dealID, 6000, sentRef("e2"))
	assertCaps(t, other, "7d", "fail", 10000, 12000)
	assert.Empty(t, overLimit(other))
}

// Only payments in the check's currency are summed, and the send being made,
// named by its check's digest, is not counted with itself.
func TestSentSoFarLeavesOutAnotherCurrencyAndTheSendItself(t *testing.T) {
	h := limitedBuyer(t, "intent")
	payOn(t, h.dealID, orderPayCheck(t, h.dealID, 2000, "f1"))
	var first string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		first = checkDigest(t, journal)
	})
	payOn(t, h.dealID, orderPayCheck(t, h.dealID, 1500, "f2"))
	withSession(t, func(s *dealSession) {
		events, err := s.useV1Check(t.Context(), h.dealID)
		require.NoError(t, err)
		usd, err := s.sentSoFar(t.Context(), h.dealID, "USD", "", events)
		require.NoError(t, err)
		assert.EqualValues(t, 3500, usd.pending)
		eur, err := s.sentSoFar(t.Context(), h.dealID, "EUR", "", events)
		require.NoError(t, err)
		assert.Zero(t, eur.total())
		others, err := s.sentSoFar(t.Context(), h.dealID, "USD", first, events)
		require.NoError(t, err)
		assert.EqualValues(t, 1500, others.pending)
		assert.Len(t, others.seen, 1)
	})
}

// A payment the shop signed as a test moved no money: it is not summed with
// the next one. The same payments under an offer that says no are.
func TestAShopDeclaredTestPaymentIsNotSummed(t *testing.T) {
	for value, summed := range map[string]bool{"yes": false, "no": true} {
		t.Run(value, func(t *testing.T) {
			h := agreedBoth(t, func(key string) string {
				return strings.Replace(everydayOffer(key), `"currency": "USD"`, `"currency": "USD", "conditions": {"test_payment": "`+value+`"}`, 1)
			})
			h.buyer.act(t)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, everydayIntent), "--opening", writeJSON(t, v1Opening))
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"at most 60 dollars","max_total_minor":6000}`))
			first := orderPayCheck(t, h.dealID, 4000, "a7")
			sayYes(t, h.dealID, first)
			dealRun(t, "settle", "--deal", h.dealID, "--check", first["check_id"].(string), "--sent", "--payment-ref-type", "ucp.order_id")

			next := orderPayCheck(t, h.dealID, 3000, "a8")
			assert.Equal(t, summed, overLimit(next) != "", "%v", next)
			withSession(t, func(s *dealSession) {
				events, err := s.useV1Check(t.Context(), h.dealID)
				require.NoError(t, err)
				sent, err := s.sentSoFar(t.Context(), h.dealID, "USD", "", events)
				require.NoError(t, err)
				assert.Equal(t, summed, sent.total() == 4000, "%d", sent.total())
			})
		})
	}
}

// The History says "within" only of payments that together are within the
// limit, and none that follow a failed one.
func TestTheJourneySaysWithinOfTheDealsPaymentsTogether(t *testing.T) {
	for _, status := range []string{"", "failed"} {
		t.Run("first_"+status, func(t *testing.T) {
			h := limitedBuyer(t, "intent")
			first := orderPayCheck(t, h.dealID, 4000, "a4")
			payOn(t, h.dealID, first)
			if status != "" {
				settleAs(t, h.dealID, first, status)
			}
			payOn(t, h.dealID, orderPayCheck(t, h.dealID, 3000, "a5"))
			var labels []string
			withSession(t, func(s *dealSession) {
				events, err := s.useV1Check(t.Context(), h.dealID)
				require.NoError(t, err)
				w, _ := cli.ActiveWording(s.p)
				for _, step := range dealJourney(events, w) {
					if step.Move == "act.pay" {
						labels = append(labels, step.Label)
					}
				}
			})
			assert.NotContains(t, strings.Join(labels, "\n"), "Paid $30 within")
		})
	}
}

// noCheckPlugin unpins the check plugin the retail approval used, whose stub
// lets no send through.
func noCheckPlugin(t *testing.T) {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "profile", "update", "--rules-checker", "")
	require.NoError(t, err, out)
}

// retailOrderPay is a card pay check of amount on a retail order of 4000.
func retailOrderPay(amount int, rail string, refundable bool) string {
	return fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"terms":{"item":"lamp","price_minor":4000,"quantity":1,"currency":"USD"},"recourse":{"rail":%q,"refundable":%t},"payment_ref_after_payment":true,"who":%s}`, amount, amount, rail, refundable, kettleWho)
}

// Under the retail rules a deposit and a balance within the admitted limit are
// not refused, and a cent more is, with no way past.
func TestARetailAdmissionHoldsTheDealsPaymentsTogether(t *testing.T) {
	dealID := retailAgreed(t, 4000, 4000)
	deposit := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailOrderPay(1000, "card", true)))
	require.Equal(t, "pass", deposit["verdict"], "%v", deposit)
	noCheckPlugin(t)
	sendArgs := func(check map[string]any) []string {
		return []string{"settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent",
			"--payment-ref-type", merchantOrderType, "--payment-ref-origin", "https://kettle.example"}
	}
	dealRun(t, sendArgs(deposit)...)

	balance := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailOrderPay(3000, "card", true)))
	require.Equal(t, "pass", balance["verdict"], "%v", balance)

	over := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, retailOrderPay(3001, "card", true)))
	require.Equal(t, "pause", over["verdict"], "%v", over)
	assert.Equal(t, []any{map[string]any{"id": "hold", "label": "Hold"}}, over["options"])
	assert.Contains(t, over["card"], "with the 10.00 USD already sent on this deal, the total is 40.01 USD, above your 40.00 USD limit")
}

// The retail rules' $10 bound on a payment with no refund is on the deal's
// payments together. At it and above it one sentence names what was sent, the
// total and what the rule needs.
func TestARetailRefundableCardRuleCountsWhatWasSent(t *testing.T) {
	for _, c := range []struct {
		name  string
		each  int
		reads string
	}{
		{"above", 800, "with the 8.00 USD already sent on this deal, the total is 16.00 USD; orders of $10 or more need a refundable card payment"},
		{"at", 500, "with the 5.00 USD already sent on this deal, the total is 10.00 USD; orders of $10 or more need a refundable card payment"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Two payments agreed at twice one, each checkout listing one, so
			// each alone is under the bound. Each has its own reference: a later
			// check of the same reference would replace the earlier one.
			dealID := retailAgreed(t, int64(2*c.each), 5000)
			check := func(ref string) map[string]any {
				in := strings.Replace(retailOrderPay(c.each, "lightning", false), `"price_minor":4000`, fmt.Sprintf(`"price_minor":%d`, c.each), 1)
				in = strings.Replace(in, `"payment_ref_after_payment":true`, `"payment_ref":"`+sentRef(ref)+`"`, 1)
				return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
			}
			first := check("a6")
			sayYes(t, dealID, first)
			second := check("a7")
			sayYes(t, dealID, second)
			noCheckPlugin(t)
			sendLN(t, dealID, first)
			err := v1Err(t, "settle", "--deal", dealID, "--check", second["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
			assert.Contains(t, err, c.reads)

			held := check("a8")
			require.Equal(t, "pause", held["verdict"], "%v", held)
			assert.Contains(t, held["card"], c.reads)
			assert.NotContains(t, held["card"], "was already sent on this deal")
		})
	}
}

// The same in BTC, at and above its 10,000 sat bound; with nothing sent, only
// the rule's own sentence.
func TestARetailRefundableCardRuleInBTCSaysWhatWasSent(t *testing.T) {
	everydayBuyer(t) // the profile whose wording is read
	var w cli.Wording
	withSession(t, func(s *dealSession) { w, _ = cli.ActiveWording(s.p) })
	const rule = "orders of 10,000 sat or more need a refundable card payment"
	for name, c := range map[string]struct {
		sent, amount string
		reads        []string
	}{
		"at":           {"0.00005 BTC", "0.00010000", []string{"with the 0.00005 BTC already sent on this deal, the total is 0.00010000 BTC; " + rule}},
		"above":        {"0.00005 BTC", "0.00010001", []string{"with the 0.00005 BTC already sent on this deal, the total is 0.00010001 BTC; " + rule}},
		"nothing sent": {"", "0.0001", []string{rule}},
	} {
		cov := &retailCoverage{sent: c.sent}
		rail := "lightning"
		cov.checkoutCauses(w, admission.Decision{Rows: []admission.RowResult{{Row: "refundable-card", Effect: "deny"}}}, retailWire{Amount: c.amount, Currency: "BTC", Payment: retailPayment{Rail: &rail}})
		assert.Equal(t, c.reads, cov.changes, name)
	}
}

// The rules' per-order limit is for the order too: a deposit on a $60 order
// under a $50 limit asks, and so does the next payment, although neither
// amount, nor the two together, is over it.
func TestAnOrderOverThePackLimitAsksWhateverThePaymentIs(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 5000, 1000000)
	for i, amount := range []int{1000, 2000} {
		check := orderPayCheck(t, h.dealID, amount, fmt.Sprintf("b%d", i+3))
		require.Equal(t, "pause", check["verdict"], "%v", check)
		card := check["card"].(string)
		assert.Contains(t, card, "the whole order is $60, over your $50 per-order limit")
		assert.Contains(t, card, "over your $50 per-order limit")
		assert.NotContains(t, card, "With this payment")
		payOn(t, h.dealID, check) // the yes passes the send
	}
}

// A limit lowered between the check and the send holds the deal's payments
// together as it stands at the send.
func TestALimitLoweredAfterTheCheckHoldsTheSend(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 8000, 1000000)
	payOn(t, h.dealID, orderPayCheck(t, h.dealID, 4000, "c6"))
	second := orderPayCheck(t, h.dealID, 3000, "c7")
	assert.Empty(t, overLimit(second))
	sayYes(t, h.dealID, second)
	pinEverydayLimits(t, 6000, 1000000)
	err := v1Err(t, "settle", "--deal", h.dealID, "--check", second["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, err, "With this payment it comes to $70, over your $60 per-order limit.")
	assert.Contains(t, err, "Nothing was sent")
}

// Whose the limit is, when only the payments together are over it: the
// person's is theirs, the rules' own is the default.
func TestTheLimitOverOnlyTogetherIsSaidAsWhoseItIs(t *testing.T) {
	for whose, pin := range map[string]func(){
		"your $60":         func() { pinEverydayLimits(t, 6000, 1000000) },
		"the default $200": func() { pinChecker(t, map[string]any{"command": []string{everydayEngine(t), "guard", "check"}}) },
	} {
		// The person's own cap is above the default, so the default is the
		// lower limit where no limits of theirs are pinned.
		h := agreedBoth(t, everydayOffer)
		h.buyer.act(t)
		dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 400 dollars","max_total_minor":40000}`), "--opening", writeJSON(t, v1Opening))
		pin()
		payOn(t, h.dealID, orderPayCheck(t, h.dealID, 2000, "d6"))
		amount := map[string]int{"your $60": 4001, "the default $200": 18001}[whose]
		assert.Contains(t, overLimit(orderPayCheck(t, h.dealID, amount, "d7")), ", over "+whose+" per-order limit.")
	}
}

// Two failed payments are not said as one payment of their sum.
func TestSeveralFailedPaymentsAreSaidAsSeveral(t *testing.T) {
	h := limitedBuyer(t, "intent")
	for i, amount := range []int{1000, 1500} {
		check := orderPayCheck(t, h.dealID, amount, fmt.Sprintf("e%d", i+3))
		payOn(t, h.dealID, check)
		settleAs(t, h.dealID, check, "failed")
	}
	card := orderPayCheck(t, h.dealID, 4000, "e9")["card"].(string)
	assert.Contains(t, card, "2 payments on this deal, $25 in total, were recorded as failed, but the money may still have gone out, so they count. With this payment it comes to $65, over your $60 per-order limit. Check that none of them went through before you pay again.")
	assert.NotContains(t, card, "A payment of $25")
}
