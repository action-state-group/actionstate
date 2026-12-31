package deal

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// agreedDeal is an agreed order of price (the buyer's rows owe owed), under a
// person's limit of 100 dollars, to be paid by rail.
func agreedDeal(t *testing.T, price, owed int64, rail string) string {
	t.Helper()
	offer := strings.Replace(retailOffer(price), fmt.Sprintf(`"amount_minor": %d`, price), fmt.Sprintf(`"amount_minor": %d`, owed), 1)
	res := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 100 dollars","max_total_minor":10000}`),
		"--opening", writeJSON(t, strings.Replace(v1Opening, `"rail": "card"`, `"rail": "`+rail+`"`, 1)))
	dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	dealRun(t, "agree", res["offer"].(string), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	return dealID
}

func payOver(t *testing.T, dealID, rail string, members string) map[string]any {
	t.Helper()
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(
		`{"action":"pay","payment_ref":"r1","who":{"name":"Kettle Shop","domain":"kettle.example"},"recourse":{"rail":"%s","refundable":true},%s}`, rail, members)))
}

// amounts is the members of a pay of amount, with price as terms.price_minor
// unless 0, and the maximum card and wallet state.
func amounts(rail string, amount, price int) string {
	m := fmt.Sprintf(`"amount_minor":%d`, amount)
	// Every rail states a maximum today.
	if rail != "" {
		m += fmt.Sprintf(`,"authorized_max_minor":%d`, amount)
	}
	if price != 0 {
		m += fmt.Sprintf(`,"terms":{"item":"lamp","price_minor":%d,"currency":"USD"}`, price)
	}
	return m
}

func overAgreedOf(out map[string]any) (texts []string, rules []string) {
	all, _ := out["differences"].([]any)
	for _, d := range all {
		d := d.(map[string]any)
		rules = append(rules, d["rule"].(string))
		if text, _ := d["text"].(string); strings.HasPrefix(text, "More than was agreed") {
			texts = append(texts, text)
		}
	}
	return texts, rules
}

func TestAPaymentOverTheAgreedTotalAsks(t *testing.T) {
	for _, rail := range []string{"card", "wallet", "invoice", "bank_transfer"} {
		t.Run(rail, func(t *testing.T) {
			approvedRetail(t)
			dealID := agreedDeal(t, 600, 600, rail)
			for _, price := range []int{600, 0} {
				texts, rules := overAgreedOf(payOver(t, dealID, rail, amounts(rail, 900, price)))
				assert.Equal(t, []string{"More than was agreed: agreed $6, this payment $9, $3 over"}, texts, "price %d", price)
				assert.Equal(t, "terms_changed", rules[0], "price %d: %v", price, rules)
				assert.NotContains(t, rules, ruleAdmissionNotCovering, "price %d", price)
				texts, _ = overAgreedOf(payOver(t, dealID, rail, amounts(rail, 600, price)))
				assert.Empty(t, texts)
				texts, _ = overAgreedOf(payOver(t, dealID, rail, amounts(rail, 300, 0)))
				assert.Empty(t, texts)
			}
			over := payOver(t, dealID, rail, amounts(rail, 20000, 0))
			_, rules := overAgreedOf(over)
			assert.Contains(t, rules, "over_limit")
		})
	}
}

func TestTaxAndShippingTheAgreementIncludesPass(t *testing.T) {
	approvedRetail(t)
	dealID := agreedDeal(t, 6000, 6600, "card")
	out := payOver(t, dealID, "card", amounts("card", 6600, 6000))
	assert.Equal(t, true, out["proceed"], "%v", out["differences"])
	texts, _ := overAgreedOf(payOver(t, dealID, "card", amounts("card", 6700, 6000)))
	assert.Equal(t, []string{"More than was agreed: agreed $66, this payment $67, $1 over"}, texts)
}

func TestPaymentsThatAddUpPastTheAgreedTotalAsk(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, func(key string) string {
		return strings.Replace(offerTo(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 6000`, 1)
	})
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp","max_total_minor":10000}`), "--opening", writeJSON(t, v1Opening))
	pay := func(amount int) map[string]any {
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"payment_ref":"r%d"}`, amount, amount, amount)))
	}
	first := pay(4000)
	texts, _ := overAgreedOf(first)
	require.Empty(t, texts)
	card := first["card"].(string)
	if first["proceed"] != true {
		dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", first["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, card))
	}
	dealRun(t, "settle", "--deal", h.dealID, "--check", first["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	texts, _ = overAgreedOf(pay(3000))
	assert.Equal(t, []string{"More than was agreed: agreed $60, already sent $40 (last on 27 Sep 2026 18:00 UTC), this payment $30, $10 over"}, texts)
	texts, _ = overAgreedOf(pay(2000))
	assert.Empty(t, texts)
}

func TestAYesToTheHigherAmountIsNotAskedTwice(t *testing.T) {
	approvedRetail(t)
	dealID := agreedDeal(t, 6000, 6000, "card")
	out := payOver(t, dealID, "card", amounts("card", 9000, 0))
	require.NotEqual(t, true, out["proceed"])
	card := out["card"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", out["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, card))
	texts, _ := overAgreedOf(payOver(t, dealID, "card", amounts("card", 9000, 0)))
	assert.Empty(t, texts)
	texts, _ = overAgreedOf(payOver(t, dealID, "card", amounts("card", 9500, 0)))
	assert.Len(t, texts, 1)
}

func TestAPaymentWithNoAmountIsRefused(t *testing.T) {
	approvedRetail(t)
	dealID := agreedDeal(t, 6000, 6000, "card")
	assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"recourse":{"rail":"card","refundable":true},"payment_ref":"r1"}`)), "amount_minor")
}

func TestWhatCountsAsAlreadySent(t *testing.T) {
	amount := func(v int64) *int64 { return &v }
	act := func(id, currency, direction, reverses string, v *int64) sealedEvent {
		return sealedEvent{CapsuleID: id, Event: dealEvent{Kind: "act", At: "2026-09-27T18:00:00Z", Act: &dealAct{Action: "pay", AmountMinor: v, Currency: currency, Direction: direction, Reverses: reverses}}}
	}
	state := dealState{agreed: dealTerms{Currency: "USD"}}
	state.countSent([]sealedEvent{
		act("pending", "USD", "out", "", amount(4000)),
		act("failed", "USD", "out", "", nil),
		act("older", "", "", "", amount(1000)),
		act("euro", "EUR", "out", "", amount(700)),
		act("refund", "USD", "in", "pending", amount(1500)),
		act("unrelated", "USD", "in", "failed", amount(900)),
	})
	assert.Equal(t, int64(3500), state.paid)
	assert.Equal(t, "EUR", state.paidOther)
	// Money sent and fully returned leaves the sum at nothing, and has still moved.
	back := dealState{agreed: dealTerms{Currency: "USD"}}
	back.countSent([]sealedEvent{act("sent", "USD", "out", "", amount(2000)), act("back", "USD", "in", "sent", amount(2000))})
	assert.Zero(t, back.paid)
	assert.Equal(t, 2, back.paidMoves)
}

func TestOnlyThePersonsYesToTheSameChargeIsReused(t *testing.T) {
	amount := func(v int64) *int64 { return &v }
	events := func(approver string) []sealedEvent {
		return []sealedEvent{
			{CapsuleID: "s", Event: dealEvent{Snapshot: &dealSnapshot{Action: "pay", AmountMinor: amount(6000), AuthorizedMaxMinor: amount(9000)}}},
			{CapsuleID: "c", Event: dealEvent{Check: &dealCheckResult{}}},
			{CapsuleID: "a", Event: dealEvent{Approval: &dealApproval{Check: "c", Proceed: true, Approver: approver}}},
		}
	}
	state := dealState{agreed: dealTerms{Currency: "USD"}}
	state.countSent(events("standing_intent"))
	assert.Equal(t, charge{}, state.saidYesTo)
	state.countSent(events("user"))
	yes := charge{amount: 6000, max: 9000, currency: "USD"}
	assert.Equal(t, yes, state.saidYesTo)
	// A later pass nobody was asked about leaves the yes.
	passed := sealedEvent{CapsuleID: "p", Event: dealEvent{Approval: &dealApproval{Check: "c", Proceed: true, Approver: "standing_intent"}}}
	state.countSent(append(events("user"), passed))
	assert.Equal(t, yes, state.saidYesTo)
	// A send spends it, a failed one too.
	sent := sealedEvent{CapsuleID: "x", Event: dealEvent{Act: &dealAct{Action: "pay", Direction: "out"}}}
	state.countSent(append(events("user"), sent))
	assert.Equal(t, charge{}, state.saidYesTo)
	// An answer given after money moved does not cover the new figures.
	late := events("user")
	state.countSent([]sealedEvent{late[0], late[1], sent, late[2]})
	assert.Equal(t, charge{}, state.saidYesTo)
}

// A total above the agreed price at a shop's checkout asks once: the person's
// recorded yes to exactly that total passes it, one cent more does not.
func TestAShopsTaxIsAskedOnce(t *testing.T) {
	dealID := retailAgreed(t, 4000, 5000)
	check := func(total int64) map[string]any {
		in := strings.Replace(retailPay(total, "USD", "card", true, kettleWho), `"action":"pay",`, fmt.Sprintf(`"action":"pay","tax_minor":%d,`, total-4000), 1)
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	}
	first := check(4100)
	require.Equal(t, "pause", first["verdict"], "%v", first["differences"])
	assert.Contains(t, first["card"], "The total is $41: the agreed $40, plus $1 the shop lists as tax")
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", first["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, first["card"].(string)))
	assert.Equal(t, "pass", check(4100)["verdict"])
	assert.Equal(t, "pause", check(4101)["verdict"])
}

// A yes to a higher charge whose terms name the higher price does not raise
// what was agreed.
func TestAYesToAHigherPriceDoesNotRaiseTheAgreedTotal(t *testing.T) {
	approvedRetail(t)
	dealID := agreedDeal(t, 6000, 6000, "card")
	out := payOver(t, dealID, "card", amounts("card", 9000, 9000))
	require.NotEqual(t, true, out["proceed"])
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", out["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
	texts, _ := overAgreedOf(payOver(t, dealID, "card", amounts("card", 8000, 0)))
	assert.Equal(t, []string{"More than was agreed: agreed $60, this payment $80, $20 over"}, texts)
}

func TestTheRememberedYesIsForThisSellerAndOutlivesOtherAnswers(t *testing.T) {
	amount := func(v int64) *int64 { return &v }
	events := []sealedEvent{
		{CapsuleID: "s", Event: dealEvent{Snapshot: &dealSnapshot{Action: "pay", AmountMinor: amount(9000)}}},
		{CapsuleID: "c", Event: dealEvent{Check: &dealCheckResult{}}},
		{CapsuleID: "a", Event: dealEvent{Approval: &dealApproval{Check: "c", Proceed: true, Approver: "user"}}},
		{CapsuleID: "s2", Event: dealEvent{Snapshot: &dealSnapshot{Action: "disclose"}}},
		{CapsuleID: "c2", Event: dealEvent{Check: &dealCheckResult{}}},
		{CapsuleID: "a2", Event: dealEvent{Approval: &dealApproval{Check: "c2", Proceed: true, Approver: "user"}}},
	}
	state := dealState{agreed: dealTerms{Currency: "USD"}}
	state.countSent(events)
	assert.Equal(t, int64(9000), state.saidYesTo.amount)
	who := func(phone string) dealSnapshot {
		return dealSnapshot{Action: "pay", AmountMinor: amount(9000), Who: &dealWho{Name: "Ann", Domain: "market.example", Phone: phone}}
	}
	assert.NotEqual(t, chargeOf(who("+15550001"), "USD"), chargeOf(who("+15550002"), "USD"))
	assert.NotEqual(t, sellerKey(&dealWho{ProfileID: "ShopA"}), sellerKey(&dealWho{ProfileID: "shopa"}))
	age := func(days int64) string { return sellerKey(&dealWho{Name: "Ann", DomainAgeDays: &days}) }
	assert.Equal(t, age(100), age(101))
}

func TestAnAgreedTotalOfNothingIsCompared(t *testing.T) {
	state := dealState{open: dealOpen{agreedTotal: &agreedRows{terms: dealTerms{Currency: "USD"}}}}
	require.NotNil(t, state.agreedToPay())
	assert.Zero(t, *state.agreedToPay())
	state.open.agreedUnstated = true
	assert.Nil(t, state.agreedToPay())
}

func TestWhichCheckASendTakes(t *testing.T) {
	now := time.Date(2026, 9, 27, 18, 0, 0, 0, time.UTC)
	until := now.Add(time.Minute).Format(time.RFC3339)
	snap := func(id, ref string) sealedEvent {
		return sealedEvent{CapsuleID: id, Digest: "d" + id, Event: dealEvent{Snapshot: &dealSnapshot{Action: "pay", PaymentRef: ref}}}
	}
	verdict := func(of, until string) sealedEvent {
		return sealedEvent{CapsuleID: "v" + of, Event: dealEvent{Check: &dealCheckResult{Snapshot: of, SendBy: until}}}
	}
	first := []sealedEvent{snap("1", "r1"), verdict("1", until)}
	// A check interrupted before its verdict replaces nothing, and the next
	// one of another payment does not complete it.
	require.NoError(t, refuseOldCheck(append(first, snap("2", "r1"), snap("3", "r3"), verdict("3", until)), "d1", now))
	require.ErrorContains(t, refuseOldCheck(append(first, snap("2", "r1"), verdict("2", until)), "d1", now), "newer check")
	require.ErrorContains(t, refuseOldCheck([]sealedEvent{snap("1", "r1"), verdict("1", "")}, "d1", now), "no time limit")
	require.ErrorContains(t, refuseOldCheck(first, "d1", now.Add(time.Hour)), "stale")
}
