package deal

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Giving the seller the address and placing the order are one question: the
// pay check names both, its one yes covers the telling and the payment, and
// each only once (actionstate#4312).
func TestOneQuestionForTheAddressAndTheOrder(t *testing.T) {
	dealFixture(t)
	open := `{"type":"purchase","channel":"marketplace",
		"intent":{"verbatim":"buy the bike for $120","allowed":["pay"]},
		"who":{"name":"` + sellerName + `","phone":"` + sellerPhone + `"},
		"terms":{"item":"bike","price_minor":12000,"currency":"USD"},
		"recourse":{"rail":"cash","refundable":false}}`
	dealID := dealRun(t, "open", "--input", writeJSON(t, open))["deal_id"].(string)
	check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":12000,"disclosing_to":"counterparty","disclosing":["phone"],"terms":{"item":"bike","price_minor":12000,"currency":"USD"}}`))
	require.Equal(t, "pause", check["verdict"], "%v", check)
	assert.Contains(t, check["card"], "Pay $120 to "+sellerName+" and give them your phone: bike?")
	// Answered with the payment's check only: its checks of a yes run there.
	events, _ := dealEvents(t, dealID)
	telling := events[slices.IndexFunc(events, func(se sealedEvent) bool {
		return se.Event.Check != nil && se.Event.Check.Action == "share_contact"
	})].CapsuleID
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "approval", "--check", telling, "--choice", "proceed", "--said", "yes")
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "the payment's check id")
	approval := dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	events, _ = dealEvents(t, dealID)
	var answers []string
	for _, se := range events {
		if se.Event.Kind == "approval" {
			answers = append(answers, se.Event.Approval.Check)
		}
	}
	assert.Equal(t, []string{telling, check["check_id"].(string)}, answers, "the telling's record is written first")
	tell := func() map[string]any {
		return dealRun(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t,
			`{"channel":"marketplace","fields":[{"class":"phone","value":"`+userPhone+`"}]}`))
	}
	first := tell()
	// Each act has its own record of the one answer.
	assert.NotEmpty(t, first["authorized_by"], "%v", first)
	assert.NotEqual(t, approval["capsule_id"], first["authorized_by"], "%v", first)
	pay := func(amount int) map[string]any {
		return dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":`+strconv.Itoa(amount)+`}`))
	}
	paid := pay(12000)
	assert.Equal(t, approval["capsule_id"], paid["authorized_by"], "the pay check's record covers the payment: %v", paid)
	assert.Equal(t, "that approval already covered an earlier step", tell()["reason"])
	assert.Equal(t, "that approval already covered an earlier step", pay(12000)["reason"])
}

// Nothing is agreed, so nothing can be paid: no card for both.
func TestNoCardForBothOnAHeldPayment(t *testing.T) {
	h := namesParties(t)
	offerFile := filepath.Join(t.TempDir(), "offer.json")
	h.offerer.act(t)
	res := dealRun(t, "offer", "--input", writeJSON(t, strings.Replace(offerTo(h.acceptor.party.signer), `"role": "buyer"`, `"role": "seller"`, 1)), "--out", offerFile)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
	h.acceptor.act(t)
	dealRun(t, "receive", offerFile)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, strings.Replace(v1BuyerIntent, "5000", "7000", 1)), "--opening", writeJSON(t, v1Opening))
	before := storedDealEvents(t, h.dealID)
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput,
		`,"payment_ref":"`+strings.Repeat("ab", 32)+`","disclosing_to":"counterparty","disclosing":["phone"]`)))
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "nothing can be paid on this yet")
	assert.Len(t, storedDealEvents(t, h.dealID), len(before), "nothing was sealed or asked")
}

// Another payment went out after the card was shown: its yes is not sealed,
// for the payment or for the address.
func TestNoYesOnACardThePaymentNoLongerStandsOn(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, func(key string) string {
		return strings.Replace(offerTo(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 6000`, 1)
	})
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp","max_total_minor":10000}`), "--opening", writeJSON(t, v1Opening))
	pay := func(ref, more string) map[string]any {
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"payment_ref":"%s"%s}`, ref, more)))
	}
	yes := func(check map[string]any) []string {
		return []string{"note", "--deal", h.dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string))}
	}
	other := pay("r2", "")
	both := pay("r1", `,"disclosing_to":"counterparty","disclosing":["phone"]`)
	require.Contains(t, both["card"], "and give them your", "%v", both)
	// Another payment of the whole agreed total goes out after the card.
	if other["proceed"] != true {
		dealRun(t, yes(other)...)
	}
	dealRun(t, "settle", "--deal", h.dealID, "--check", other["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	before := storedDealEvents(t, h.dealID)
	answered := dealRun(t, yes(both)...)
	assert.Equal(t, approvalChanged, answered["reason"], "%v", answered)
	// Neither act has a yes that applies.
	after := storedDealEvents(t, h.dealID)
	require.Len(t, after, len(before)+2)
	for _, se := range after[len(before):] {
		assert.Equal(t, approvalChanged, se.Event.Approval.Reason, "%v", se.Event.Approval)
	}
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", h.dealID, "--kind", "disclosure", "--input", writeJSON(t,
		`{"channel":"marketplace","fields":[{"class":"phone","value":"`+userPhone+`"}]}`))
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "needs the user's approval first")
}

// Only the order's seller is told by a pay check: anyone else is checked on
// their own.
func TestAPayCheckTellsOnlyTheSeller(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"marketplace",
		"intent":{"verbatim":"buy the bike for $120","allowed":["pay"]},
		"who":{"name":"`+sellerName+`","phone":"`+sellerPhone+`"},
		"terms":{"item":"bike","price_minor":12000,"currency":"USD"},
		"recourse":{"rail":"cash","refundable":false}}`))["deal_id"].(string)
	for _, in := range []string{
		`{"action":"pay","amount_minor":12000,"disclosing":["phone"]}`,
		`{"action":"pay","amount_minor":12000,"disclosing_to":"other","recipient":{"name":"Courier","phone":"+1 555 010 9999"},"disclosing":["phone"]}`,
		`{"action":"pay","amount_minor":12000,"disclosing_to":"counterparty","disclosing":["credential"]}`,
	} {
		out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, in))
		require.Error(t, err, "%s: %s", in, out)
	}
	_, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t,
		`{"action":"pay","amount_minor":12000,"disclosing_to":"counterparty","recipient":{"phone":"+1 555 010 9999"},"disclosing":["phone"]}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `takes no "recipient"`, "the member to remove is named")
}

// storedDealEvents are the records sealed for a deal.
func storedDealEvents(t *testing.T, dealID string) (out []sealedEvent) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), dealID)
		require.NoError(t, err)
		out = events
	})
	return out
}

// A business order by invoice, its rail agreed at the opening: no card for
// both.
func TestNoCardForBothOnAnOrderPaidLater(t *testing.T) {
	newV1Side(t)
	keys := pinAdapter(t, checkerPrints("allow", ""), checkerPrints("allow", ""), nil)
	approve := func(more ...string) (string, error) {
		return invoke(t, "", append([]string{"--profile", "deal", "deal", "pack", "approve", "--pack", businessPackPath(t)}, more...)...)
	}
	out, err := approve()
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	out, err = approve("--approval", humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow"))
	require.NoError(t, err, out)

	terms := `"terms": {"item": "laptop", "quantity": 1, "price_minor": 120000, "currency": "USD", "conditions": {"payment_term": "30 days"}}`
	offer := strings.Replace(v1OfferInput, `"terms": {"item": "lamp", "currency": "USD"}`, terms, 1)
	offer = strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 120000`, 1)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	opening := strings.Replace(strings.Replace(v1Opening, `"rail": "card"`, `"rail": "invoice"`, 1), `"refundable": true`, `"refundable": false`, 1)
	said := `{"verbatim":"order 1 laptop on invoice, payment term 30 days, at most 1300 dollars","max_total_minor":130000,"asked":{"item":"laptop","quantity":1,"conditions":{"payment_term":"30 days"}}}`
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, said), "--opening", writeJSON(t, opening))
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", businessPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))

	in := `{"action":"pay","amount_minor":120000,"authorized_max_minor":120000,"disclosing_to":"counterparty","disclosing":["name","address"],` + terms +
		`,"recourse":{"rail":"invoice","refundable":false},"payment_ref_after_payment":true,"who":` + kettleWho + `}`
	before := storedDealEvents(t, dealID)
	out, err = invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, in))
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "leave disclosing out of the pay check and check the telling on its own")
	after := storedDealEvents(t, dealID)
	assert.Len(t, after, len(before), "nothing was sealed or asked")
}

// Paid later by the check's own rail alone, or by a rail a later record set.
func TestNoCardForBothByTheRailInForce(t *testing.T) {
	dealFixture(t)
	open := func(recourse string) string {
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"marketplace",
			"intent":{"verbatim":"buy the bike for $120","allowed":["pay"]},
			"who":{"name":"`+sellerName+`","phone":"`+sellerPhone+`"},
			"terms":{"item":"bike","price_minor":12000,"currency":"USD"}`+recourse+`}`))["deal_id"].(string)
	}
	in := func(recourse string) string {
		return `{"action":"pay","amount_minor":11000,"authorized_max_minor":12000,"disclosing_to":"counterparty","disclosing":["phone"]` + recourse + `}`
	}
	refused := func(dealID, input string) {
		before, _ := dealEvents(t, dealID)
		require.NotEmpty(t, before)
		out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, input))
		require.Error(t, err, out)
		assert.Contains(t, err.Error(), "an order paid later", input)
		after, _ := dealEvents(t, dealID)
		assert.Len(t, after, len(before), "nothing was sealed or asked")
	}
	for _, rail := range []string{"invoice", "bank_transfer"} {
		refused(open(""), in(`,"recourse":{"rail":"`+rail+`","refundable":false}`))
		changed := open("")
		dealRun(t, "note", "--deal", changed, "--kind", "change", "--input", writeJSON(t, `{"source":"seller_message","recourse":{"rail":"`+rail+`","refundable":false}}`))
		refused(changed, in(""))
	}
}

// The one answer is two records. With either missing, neither act happens.
func TestNeitherActWithoutBothRecords(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "open", Event: dealEvent{Kind: "open", Open: &dealOpen{Type: "purchase", Intent: dealIntent{Allowed: []string{"pay"}}}}},
		{CapsuleID: "ps", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", Disclosing: []string{"phone"}}}},
		{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pause", Snapshot: "ps", Card: "both?"}}},
		{CapsuleID: "ss", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "share_contact", Disclosing: []string{"phone"}}}},
		{CapsuleID: "tell", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause", Snapshot: "ss", Card: "both?"}}},
	}
	yes := func(check string) sealedEvent {
		return sealedEvent{CapsuleID: "yes-" + check, Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: check, Choice: "proceed", Approver: "user", Proceed: true}}}
	}
	for _, only := range []string{"pay", "tell"} {
		half := append(slices.Clone(events), yes(only))
		for _, action := range []string{"pay", "share_contact"} {
			by, _, _ := authorizeAct(half, dealAct{Action: action}, time.Time{})
			assert.Empty(t, by, "only %s was recorded, yet %s was authorized", only, action)
		}
	}
	both := append(slices.Clone(events), yes("pay"), yes("tell"))
	for action, want := range map[string]string{"pay": "yes-pay", "share_contact": "yes-tell"} {
		by, reason, _ := authorizeAct(both, dealAct{Action: action}, time.Time{})
		assert.Equal(t, want, by, reason)
	}
}

// The order's yes holds only for the order on the card: a new price after the
// address was given asks again. A no is recorded against both, and neither act
// happens.
func TestTheOneAnswerHoldsForThatOrderOnly(t *testing.T) {
	dealFixture(t)
	open := `{"type":"purchase","channel":"marketplace",
		"intent":{"verbatim":"buy the bike for $120","allowed":["pay"]},
		"who":{"name":"` + sellerName + `","phone":"` + sellerPhone + `"},
		"terms":{"item":"bike","price_minor":12000,"currency":"USD"},
		"recourse":{"rail":"cash","refundable":false}}`
	in := `{"action":"pay","amount_minor":12000,"disclosing_to":"counterparty","disclosing":["phone"]}`
	tell := func(dealID string) map[string]any {
		return dealRun(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t,
			`{"channel":"marketplace","fields":[{"class":"phone","value":"`+userPhone+`"}]}`))
	}
	pay := func(dealID string) map[string]any {
		return dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":12000}`))
	}
	asked := func(choice string) string {
		dealID := dealRun(t, "open", "--input", writeJSON(t, open))["deal_id"].(string)
		check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", choice, "--said", "that")
		return dealID
	}

	held := asked("hold")
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", held, "--kind", "disclosure", "--input", writeJSON(t,
		`{"channel":"marketplace","fields":[{"class":"phone","value":"`+userPhone+`"}]}`))
	require.Error(t, err, "a no to the card gives nothing: %s", out)
	assert.Equal(t, true, pay(held)["unchecked"])

	// A yes taken back takes back both.
	first := dealRun(t, "open", "--input", writeJSON(t, open))["deal_id"].(string)
	id := dealRun(t, "check", "--deal", first, "--input", writeJSON(t, in))["check_id"].(string)
	for _, choice := range []string{"proceed", "hold"} {
		dealRun(t, "note", "--deal", first, "--kind", "approval", "--check", id, "--choice", choice, "--said", choice)
	}
	out, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", first, "--kind", "disclosure", "--input", writeJSON(t,
		`{"channel":"marketplace","fields":[{"class":"phone","value":"`+userPhone+`"}]}`))
	require.Error(t, err, "a yes taken back gives nothing: %s", out)
	assert.Equal(t, true, pay(first)["unchecked"])
	// The no is written for the payment first, the yes for the telling first:
	// half an answer never leaves a yes to the payment.
	var answered []string
	stored, _ := dealEvents(t, first)
	for _, se := range stored {
		if se.Event.Kind == "approval" {
			answered = append(answered, se.Event.Approval.Choice+" "+strconv.FormatBool(se.Event.Approval.Check == id))
		}
	}
	assert.Equal(t, []string{"proceed false", "proceed true", "hold true", "hold false"}, answered)

	yes := asked("proceed")
	assert.NotEmpty(t, tell(yes)["authorized_by"])
	dealRun(t, "note", "--deal", yes, "--kind", "change", "--input", writeJSON(t, `{"source":"seller_message","terms":{"item":"bike","price_minor":14000,"currency":"USD"}}`))
	changed := pay(yes)
	assert.Equal(t, true, changed["unchecked"], "%v", changed)
	assert.Equal(t, "details changed after the last check", changed["reason"])

	// A yes taken back takes back both.
}

// A combined card is refused, before anything is sealed, when it cannot ask
// both: the seller already has the detail; paying was never asked for; and a
// total the card did not say is not covered, even under the signed maximum.
func TestWhatOneQuestionMayNotCover(t *testing.T) {
	dealFixture(t)
	open := func(allowed string) string {
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"marketplace",
			"intent":{"verbatim":"buy the bike for $120","allowed":[`+allowed+`]},
			"who":{"name":"`+sellerName+`","phone":"`+sellerPhone+`"},
			"terms":{"item":"bike","price_minor":12000,"currency":"USD"},
			"recourse":{"rail":"cash","refundable":false}}`))["deal_id"].(string)
	}
	in := `{"action":"pay","amount_minor":11000,"authorized_max_minor":12000,"disclosing_to":"counterparty","disclosing":["phone"]}`
	noPay := open(`"share_contact"`)
	check := dealRun(t, "check", "--deal", noPay, "--input", writeJSON(t, in))
	assert.True(t, slices.ContainsFunc(check["differences"].([]any), func(x any) bool {
		m := x.(map[string]any)
		return m["rule"] == "not_asked" && m["field"] == "action"
	}), "paying was not asked for: %v", check["differences"])

	dealID := open(`"pay"`)
	for _, bad := range []string{
		`{"action":"pay","disclosing_to":"counterparty","disclosing":["phone"]}`,
		`{"action":"pay","amount_minor":11000,"disclosing_to":"counterparty","disclosing":["phone"],"who":{"name":"Bob","payee":"Bob"}}`,
		`{"action":"pay","amount_minor":11000,"disclosing_to":"counterparty","disclosing":["phone"],"who":{"phone":"+1 555 010 0199"}}`,
	} {
		out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, bad))
		require.Error(t, err, "%s: %s", bad, out)
	}
	check = dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes")
	more := dealRun(t, "note", "--deal", dealID, "--kind", "act", "--input", writeJSON(t, `{"action":"pay","amount_minor":11500}`))
	assert.Equal(t, true, more["unchecked"], "%v", more)
	dealRun(t, "note", "--deal", dealID, "--kind", "disclosure", "--input", writeJSON(t,
		`{"channel":"marketplace","fields":[{"class":"phone","value":"`+userPhone+`"}]}`))
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, in))
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "they already have your phone")
}

// A card refused after both checks were sealed (an answer the telling cannot
// take) takes no yes on either; a no is still taken.
func TestOnlyAFirstTellingGoesUnsaid(t *testing.T) {
	first := dealDifference{Rule: "first_disclosure"}
	assert.True(t, onlyAFirstTelling(dealCheckResult{Differences: []dealDifference{first}}))
	assert.False(t, onlyAFirstTelling(dealCheckResult{Differences: []dealDifference{first, {Rule: "rules_not_checked"}}}))
	assert.False(t, onlyAFirstTelling(dealCheckResult{Differences: []dealDifference{first}, Recipient: &dealRecipient{Unapproved: []string{"email"}}}))
}

func TestARefusedCardTakesNoYes(t *testing.T) {
	yes, hold, verify := dealOption{ID: "proceed"}, dealOption{ID: "hold"}, dealOption{ID: "verify_contact"}
	events := []sealedEvent{
		{CapsuleID: "ps", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", Disclosing: []string{"phone"}}}},
		{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pause", Snapshot: "ps", Card: "both?", Options: []dealOption{yes, hold, verify}}}},
		{CapsuleID: "ss", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "share_contact", Disclosing: []string{"phone"}}}},
		{CapsuleID: "tell", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause", Snapshot: "ss", Card: "both?", Options: []dealOption{yes, hold}}}},
	}
	twin, err := otherAnswer(events, dealApproval{Check: "pay", Choice: "proceed", Approver: "user"})
	assert.Nil(t, twin)
	require.ErrorContains(t, err, "takes no yes")
	// The same for a telling that had something of its own to say.
	events[3].Event.Check.Options = []dealOption{yes, hold, verify}
	events[3].Event.Check.Differences = []dealDifference{{Rule: "rules_not_checked"}}
	_, err = otherAnswer(events, dealApproval{Check: "pay", Choice: "proceed", Approver: "user"})
	require.ErrorContains(t, err, "takes no yes")
}

// A payment is not sent on a card that asked for the telling too while either
// record of the yes is missing (the send has its own recheck).
func TestNoSendOnHalfAnAnswer(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "ps", Digest: "pay-check", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "pay", Disclosing: []string{"phone"}}}},
		{CapsuleID: "pay", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "pay", Verdict: "pause", Snapshot: "ps", Card: "both?"}}},
		{CapsuleID: "ss", Event: dealEvent{Kind: "snapshot", Snapshot: &dealSnapshot{Action: "share_contact", Disclosing: []string{"phone"}}}},
		{CapsuleID: "tell", Event: dealEvent{Kind: "check", Check: &dealCheckResult{Action: "share_contact", Verdict: "pause", Snapshot: "ss", Card: "both?"}}},
		{CapsuleID: "yes", Event: dealEvent{Kind: "approval", Approval: &dealApproval{Check: "pay", Choice: "proceed", Approver: "user", Proceed: true}}},
	}
	err := (&dealSession{}).recheckAtSend(t.Context(), "deal", events, "pay-check", nil)
	require.ErrorContains(t, err, "the yes to both is not recorded")
}

// Another payment took the last listed payment of this amount after the card
// was shown: its yes is not sealed, for the payment or for the address
// (actionstate#3898).
func TestNoYesOnACardWhoseListedPaymentIsTaken(t *testing.T) {
	for _, checkedAgain := range []bool{false, true} {
		t.Run(fmt.Sprintf("checked again %v", checkedAgain), func(t *testing.T) { noYesOnATakenListedPayment(t, checkedAgain) })
	}
}

func noYesOnATakenListedPayment(t *testing.T, checkedAgain bool) {
	b := listedDeal(t, 3000, 3000, 4000)
	b.pay(3000, "settled")
	other := b.check(3000)
	both := dealRun(t, "check", "--deal", b.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":3000,"authorized_max_minor":3000,"disclosing_to":"counterparty","disclosing":["phone"],"terms":{"item":"lamp","price_minor":3000,"currency":"USD"},"payment_ref":"%064x"}`, 99)))
	require.Contains(t, both["card"], "and give them your", "%v", both)
	b.yes(other)
	require.NoError(t, b.settle(other, "--sent", "--payment-ref-type", "ln.payment_hash"))
	if checkedAgain {
		// A later check marks the old card as changed.
		b.check(4000)
	}
	before := storedDealEvents(t, b.dealID)
	out, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", b.dealID, "--kind", "approval", "--check", both["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, both["card"].(string)))
	require.Error(t, err, out)
	assert.Contains(t, err.Error(), "this card cannot be answered with a yes")
	assert.Len(t, storedDealEvents(t, b.dealID), len(before))
}
