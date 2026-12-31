package deal

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sellerSigned opens a buyer's deal on an offer the seller made and signed, its
// conditions stating one of the seller's terms and a choice among what it sells.
func sellerSigned(t *testing.T) (dealID string) {
	t.Helper()
	seller, buyer := newV1Side(t), newV1Side(t)
	seller.act(t)
	offer := strings.NewReplacer(`"role": "buyer"`, `"role": "seller"`,
		`"item": "lamp", `, `"item": "lamp", "conditions": {"payment_term": "30 days from invoice date", "delivery": "standard, 5 to 7 days"}, `).Replace(offerTo(buyer.party.signer))
	file := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", file)
	buyer.act(t)
	dealRun(t, "receive", file)
	dealID = res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1CoveringIntent),
		"--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", res["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	return dealID
}

func checkWith(t *testing.T, dealID, conditions string) map[string]any {
	t.Helper()
	input := `{"action":"commit","terms":{"item":"lamp","price_minor":4500,"currency":"USD","conditions":{` + conditions + `}}}`
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, input))
}

// A term from the offer the seller signed is said as the seller's, and never
// as the agent's pick (actionstate#4506). A delivery the agent took stays said
// as its pick.
func TestATermTheSellerSignedIsSaidAsTheSellers(t *testing.T) {
	dealID := sellerSigned(t)
	pin(t, "") // no predicate: every pick pauses
	out := checkWith(t, dealID, `"payment_term":"30 days from invoice date","delivery":"standard, 5 to 7 days"`)
	card := out["card"].(string)
	assert.Contains(t, card, "The seller's terms: payment term "+outsideTerm("30 days from invoice date"))
	assert.Contains(t, card, "I picked delivery standard, 5 to 7 days, which you didn't name")
	assert.NotContains(t, card, "I picked payment term")
	assert.NotContains(t, card, "named payment term")
	assert.Contains(t, differenceTexts(out), "I have no record that you named payment term 30 days from invoice date")
	assert.NotContains(t, differenceTexts(out), "I picked payment term")

	// A value the signed offer does not state is not the seller's word.
	card = checkWith(t, dealID, `"payment_term":"due on receipt"`)["card"].(string)
	assert.NotContains(t, card, "The seller's terms")
	assert.Contains(t, card, "I have no record that you named payment term due on receipt")
}

// On a page nobody signed, the seller's terms are said neither as the agent's
// pick nor as the seller's, the test mark among them (actionstate#4482). A
// choice the agent made between two terms the shop offers is still its pick.
func TestAnUnsignedPagesTermsAreNobodysPick(t *testing.T) {
	h, _, _ := checkedPay(t, offerTo)
	pin(t, "")
	out := checkWith(t, h.dealID, `"test_payment":"yes","payment_term":"prepaid","return_policy":"30 days","delivery":"slower, 10 days","rate":"non-refundable"`)
	card := out["card"].(string)
	notes := differenceTexts(out)
	for _, term := range []string{"a test payment", "payment term prepaid", "return policy 30 days"} {
		assert.Contains(t, notes, "I have no record that you named "+term)
		assert.NotContains(t, notes, "I picked "+term)
	}
	assert.NotContains(t, card, "The seller's")
	assert.NotContains(t, card, "shop says")
	for _, choice := range []string{"delivery slower, 10 days", "rate non-refundable"} {
		assert.Contains(t, notes, "I picked "+choice+", which you didn't name")
		assert.Contains(t, card, choice)
	}
	assert.Contains(t, card, "I picked ")
}

// The test mark alone on an unsigned page: the card claims neither the agent's
// pick nor the shop's word (actionstate#4482).
func TestAnUnsignedTestMarkIsNeitherThePickNorTheShops(t *testing.T) {
	h, _, _ := checkedPay(t, offerTo)
	pin(t, "")
	out := checkWith(t, h.dealID, `"test_payment":"yes"`)
	card := out["card"].(string)
	assert.Contains(t, card, "I have no record that you named a test payment")
	assert.NotContains(t, card, "I picked")
	assert.NotContains(t, card, "I chose")
	assert.NotContains(t, card, "shop says")
}

// The account of an offer the seller signed is said by its last four digits
// alone, and it pauses the check as before (actionstate#4506).
func TestTheSellersAccountIsSaidByItsLastFour(t *testing.T) {
	const account = "DE89370400440532013000"
	seller, buyer := newV1Side(t), newV1Side(t)
	seller.act(t)
	offer := strings.NewReplacer(`"role": "buyer"`, `"role": "seller"`,
		`"item": "lamp", `, `"item": "lamp", "conditions": {"bank_account": "`+account+`"}, `).Replace(offerTo(buyer.party.signer))
	file := filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", file)
	buyer.act(t)
	dealRun(t, "receive", file)
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, v1CoveringIntent),
		"--opening", writeJSON(t, v1Opening))
	pin(t, "")
	out := checkWith(t, dealID, `"bank_account":"`+account+`"`)
	card := out["card"].(string)
	assert.Equal(t, "pause", out["verdict"])
	assert.Contains(t, pausedOn(out), "conditions.bank_account")
	assert.Contains(t, card, "The seller's terms: bank account ending 3000")
	assert.NotContains(t, card, account)
	assert.NotContains(t, card, "sha256")
}

// An ending said with other words before it is said by its last four alone.
func TestAnAccountEndingLosesTheWordsBeforeIt(t *testing.T) {
	a := dealcheck.MaterialityAttribute{Field: "conditions." + bankAccountCondition, Label: "bank account", Value: "NatWest business account ending 3000"}
	assert.Equal(t, "bank account ending 3000", sellerTermPhrase(a))
}

// The company order of actionstate#4506, under the business rules: the seller
// confirmed by email and signed nothing. Its payment term and account are
// nobody's pick, and the order goes through with them listed (actionstate#4532).
func TestAnOrderTheSellerNeverSignedNamesNobodysPick(t *testing.T) {
	newV1Side(t)
	keys := pinApprover(t)
	pin(t, "")
	approve := []string{"--profile", "deal", "deal", "pack", "approve", "--pack", businessPackPath(t)}
	_, err := invoke(t, "", approve...)
	require.ErrorIs(t, err, cli.ErrPaused)
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	out, err := invoke(t, "", append(approve, "--approval", humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow"))...)
	require.NoError(t, err, out)

	const conditions = `"payment_term": "30 days from invoice date", "bank_account": "NatWest ending 6819"`
	offer := strings.Replace(v1OfferInput, `"terms": {"item": "lamp", "currency": "USD"}`,
		`"terms": {"item": "laptop", "quantity": 10, "price_minor": 120000, "currency": "USD", "conditions": {`+conditions+`}}`, 1)
	offer = strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 1200000`, 1)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	opening := strings.Replace(strings.Replace(v1Opening, `"rail": "card"`, `"rail": "invoice"`, 1), `"refundable": true`, `"refundable": false`, 1)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--opening", writeJSON(t, opening),
		"--input", writeJSON(t, `{"verbatim":"order 10 laptop, at most 13000 dollars","max_total_minor":1300000,"asked":{"item":"laptop","quantity":10}}`))
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", businessPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--input", writeJSON(t, `{"about":"the seller's confirmation by email","source":"agent"}`))

	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t,
		`{"action":"commit","terms":{"item":"laptop","quantity":10,"price_minor":120000,"currency":"USD","conditions":{`+conditions+`}},"who":`+kettleWho+`}`))
	say := check["say"].(string)
	assert.Equal(t, "pass", check["verdict"], "%v", check["card"])
	assert.Contains(t, say, "Also in this order: bank account ending 6819, payment term "+outsideTerm("30 days from invoice date")+". You didn't name these.")
	assert.NotContains(t, say, "I picked")
	assert.NotContains(t, say, "The seller's")
}

// A term's words keep their signs, stay on one line and cannot close their
// quotes; a long one is cut with an ellipsis.
func TestOutsideTerm(t *testing.T) {
	said := outsideTerm("damage <\n10% \"or\" more")
	assert.Contains(t, said, `damage < 10% \"or\" more`)
	assert.NotContains(t, said, "\n")
	assert.Contains(t, outsideTerm(strings.Repeat("a", 200)), "…")
	assert.Empty(t, outsideTerm("  "))
}

// The shop's refund sentences are the shop's where the deal was opened on a
// refund page of the shop's own site, and nobody's otherwise (actionstate#4323).
func TestTheShopsRefundTermsAreSaidAsTheShops(t *testing.T) {
	const terms = "Refunds only if damage < 10%."
	w, _ := cli.ActiveWording(cli.Profile{})
	for page, says := range map[string]bool{"https://store-a.localhost/refunds/": true, "https://elsewhere.example/refunds/": false} {
		events := []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{
			Who:   dealWho{Name: "Kettle Shop", Domain: "store-a.localhost"},
			Terms: dealTerms{Conditions: map[string]string{refundPolicyCondition: page}},
		}}}}
		r := dealCheckResult{}
		r.Picked, r.Unattributed = unpickSellerTerms([]dealcheck.MaterialityAttribute{{Field: "conditions." + refundTermsCondition, Label: "refund terms", Value: terms}}, nil)
		assert.Empty(t, r.Picked)
		lines, _ := cardSellerTerms(w, dealState{}, dealTerms{}, events, &r)
		if says {
			assert.Equal(t, []string{"The refund terms I read on the shop's page: " + outsideTerm(terms)}, lines, page)
			assert.Contains(t, lines[0], "damage < 10%", "no sign is dropped")
			assert.Empty(t, r.Unattributed)
		} else {
			assert.Empty(t, lines, page)
			assert.Len(t, r.Unattributed, 1)
		}
	}
}

// orderOf is a buyer's deal whose offer states the seller's terms, with the
// person's request and limit noted; signed is whether the seller made it.
func orderOf(t *testing.T, signed bool, conditions, intent, opened string) (dealID string) {
	t.Helper()
	const lamp = `"item": "lamp", `
	with := lamp + `"conditions": {` + conditions + `}, `
	file := filepath.Join(t.TempDir(), "offer.json")
	if signed {
		seller, buyer := newV1Side(t), newV1Side(t)
		seller.act(t)
		offer := strings.NewReplacer(`"role": "buyer"`, `"role": "seller"`, lamp, with).Replace(offerTo(buyer.party.signer))
		dealID = dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", file)["deal_id"].(string)
		buyer.act(t)
		dealRun(t, "receive", file)
	} else {
		newV1Side(t).act(t)
		dealID = dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(v1OfferInput, lamp, with, 1)), "--out", file)["deal_id"].(string)
	}
	pin(t, "") // as a new install: no predicate, from the opening on
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, intent), "--opening", writeJSON(t, withRecourse(t, opened)))
	return dealID
}

const (
	byInvoice   = `{"rail":"invoice","refundable":false}`
	orderIntent = `{"verbatim":"order a lamp, at most 70 dollars","max_total_minor":7000,"asked":{"item":"lamp"}}`
	orderTerms  = `"payment_term":"30 days from invoice date","bank_account":"NatWest ending 6819","return_policy":"14 days"`
)

func orderCheck(t *testing.T, dealID, conditions string, price int) map[string]any {
	t.Helper()
	return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t,
		fmt.Sprintf(`{"action":"commit","terms":{"item":"lamp","price_minor":%d,"currency":"USD","conditions":{%s}}}`, price, conditions)))
}

// A shop's word that the payment is a test is said on a passing order too.
func TestAPassingOrderSaysTheShopsTestMark(t *testing.T) {
	conditions := orderTerms + `,"test_payment":"yes"`
	out := orderCheck(t, orderOf(t, true, conditions, orderIntent, byInvoice), conditions, 6000)
	require.Equal(t, "pass", out["verdict"], "%v", out["card"])
	assert.Contains(t, out["say"], "The shop says this is a test payment: no real money moves.")
}

// An order that fits the task and the limit is not held over the terms the
// seller sets: they are listed, as the seller's where it signed them and
// naming no source otherwise (actionstate#4532).
func TestAnOrderWithinTheLimitGoesThroughWithTheSellersTerms(t *testing.T) {
	for name, c := range map[string]struct {
		signed bool
		says   []string
	}{
		"signed":   {true, []string{"The seller's terms: ", "bank account ending 6819", "payment term " + outsideTerm("30 days from invoice date"), "return policy " + outsideTerm("14 days")}},
		"unsigned": {false, []string{"Also in this order: ", "bank account ending 6819", "payment term " + outsideTerm("30 days from invoice date"), "return policy " + outsideTerm("14 days") + ". You didn't name these."}},
	} {
		t.Run(name, func(t *testing.T) {
			dealID := orderOf(t, c.signed, orderTerms, orderIntent, byInvoice)
			out := orderCheck(t, dealID, orderTerms, 6000)
			require.Equal(t, "pass", out["verdict"], "%v", out["card"])
			for _, says := range c.says {
				assert.Contains(t, out["say"], says)
			}
			assert.NotContains(t, out["say"], "I picked")
			if !c.signed {
				assert.NotContains(t, out["say"], "seller")
			}
			// Another reason to ask lists them all too, with one period.
			over := orderCheck(t, dealID, orderTerms+`,"delivery":"express"`, 6000)
			require.Equal(t, "pause", over["verdict"])
			assert.Equal(t, []string{"conditions.delivery"}, pausedOn(over))
			for _, says := range c.says {
				assert.Contains(t, over["card"], says)
			}
		})
	}
}

// What the seller's terms no longer hold up still holds for every other reason.
func TestAnOrderStillAsksForEveryOtherReason(t *testing.T) {
	const noLimit = `{"verbatim":"order a lamp","asked":{"item":"lamp"}}`
	const thirty = `{"verbatim":"order a lamp, at most 70 dollars, 60 days to pay","max_total_minor":7000,"asked":{"item":"lamp","conditions":{"payment_term":"60 days"}}}`
	for name, c := range map[string]struct {
		intent, conditions string
		price              int
		says               string
	}{
		"over the limit":           {orderIntent, orderTerms, 8000, "over your $70"},
		"no limit noted":           {noLimit, orderTerms, 6000, "payment term 30 days from invoice date"},
		"against what they asked":  {thirty, orderTerms, 6000, "60 days"},
		"the agent's own delivery": {orderIntent, orderTerms + `,"delivery":"express"`, 6000, "I picked delivery express"},
	} {
		t.Run(name, func(t *testing.T) {
			out := orderCheck(t, orderOf(t, false, orderTerms, c.intent, byInvoice), c.conditions, c.price)
			assert.Equal(t, "pause", out["verdict"])
			assert.Contains(t, out["card"], c.says)
		})
	}
}

// Only a buyer's order of a purchase: every other act keeps its pause.
func TestOnlyABuyersPurchaseOrderIsWithinTheLimit(t *testing.T) {
	limit, price := int64(7000), int64(6000)
	terms := dealTerms{Item: "lamp", PriceMinor: &price, Currency: "USD", Conditions: map[string]string{"payment_term": "30 days"}}
	deposit := int64(1000)
	halfNow := terms
	halfNow.DepositMinor = &deposit
	prepaid := terms
	prepaid.Conditions = map[string]string{"payment_term": "50% in advance, the rest in 30 days"}
	pausedOver := func(terms dealTerms, rail string) bool {
		s := dealState{open: dealOpen{Type: "purchase"}, intent: dealIntent{MaxTotalMinor: &limit, Asked: dealTerms{Item: "lamp"}}, terms: terms, recourse: dealRecourse{Rail: rail}}
		return pickPausedOn(evaluateDeal(s, dealSnapshot{Action: "commit"}), "conditions.payment_term")
	}
	assert.False(t, pausedOver(terms, "invoice"))
	assert.True(t, pausedOver(terms, "card"), "the order is the payment")
	assert.True(t, pausedOver(halfNow, "invoice"), "a deposit with the order")
	assert.True(t, pausedOver(prepaid, "invoice"), "part of it now")
	paused := func(action, kind, role string) bool {
		s := dealState{open: dealOpen{Type: kind, Intent: dealIntent{PartyRole: role}}, intent: dealIntent{MaxTotalMinor: &limit, Asked: dealTerms{Item: "lamp"}}, terms: terms, recourse: dealRecourse{Rail: "invoice"}}
		return pickPausedOn(evaluateDeal(s, dealSnapshot{Action: action}), "conditions.payment_term")
	}
	assert.False(t, paused("commit", "purchase", dealRoleBuyer))
	assert.True(t, paused("pay", "purchase", dealRoleBuyer))
	assert.True(t, paused("commit", "purchase", dealRoleSeller))
	for _, kind := range []string{"booking", "rental", "service"} {
		assert.True(t, paused("commit", kind, dealRoleBuyer), kind)
	}
}
