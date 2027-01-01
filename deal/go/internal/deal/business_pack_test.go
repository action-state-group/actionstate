package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The money line states the quantity and unit price when more than one is
// bought, and claims no breakdown it cannot derive (actionstate#3854).
func TestMoneyLineBreaksDownByQuantity(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	money := func(m int64) string { return formatMoney(m, "USD") }
	unit := int64(80000)
	line := func(quantity, amount int64, price *int64, authorized *int64) string {
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount, AuthorizedMaxMinor: authorized}
		return cardFactsLine(w, dealState{}, snap, dealCheckResult{}, dealTerms{Quantity: quantity, PriceMinor: price}, money, money, true, true, nil)
	}
	upTo := int64(4500000)

	assert.Equal(t, money(80000), line(1, 80000, &unit, nil))
	assert.Equal(t, money(80000)+" + "+money(3000)+" tax and fees", line(1, 83000, &unit, nil))
	assert.Equal(t, "50 × "+money(80000)+" = "+money(4000000), line(50, 4000000, &unit, nil))
	assert.Equal(t, "50 × "+money(80000)+" + "+money(330000)+" tax and fees = "+money(4330000), line(50, 4330000, &unit, nil))
	assert.Equal(t, "50 × "+money(80000)+" = "+money(4000000)+", up to "+money(upTo), line(50, 4000000, &unit, &upTo))
	// No quantity, no price, or a price that is not one unit's: the total only.
	assert.Equal(t, money(4330000), line(0, 4330000, &unit, nil))
	assert.Equal(t, money(4330000), line(50, 4330000, nil, nil))
	total := int64(4000000)
	assert.Equal(t, money(4330000), line(50, 4330000, &total, nil))
}

// The embedded business pack ids and digests are the catalog's.
func TestBusinessPacksAreTheCatalogs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "catalog.json"))
	require.NoError(t, err)
	var catalog struct {
		Packs []struct {
			PackID           string `json:"id"`
			DefinitionDigest string `json:"definition_digest"`
		} `json:"packs"`
	}
	require.NoError(t, json.Unmarshal(raw, &catalog))
	found := map[string]string{}
	for _, p := range catalog.Packs {
		if strings.HasPrefix(p.PackID, businessPackPrefix) {
			found[p.PackID] = p.DefinitionDigest
		}
	}
	assert.Equal(t, found, businessPacks, "every business pack of the catalog is embedded, at its digest")
}

// Every business wording entry stands in for an entry the retail rules have,
// and under the business rules it is the one said.
func TestBusinessWordingStandsIn(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	n := 0
	for key, text := range w.Entries {
		plain, ok := strings.CutPrefix(key, businessKeyPrefix)
		if !ok {
			continue
		}
		n++
		assert.Contains(t, w.Entries, plain)
		assert.Equal(t, text, packWords(w, true).Entries[plain])
		assert.NotEqual(t, text, packWords(w, false).Entries[plain], plain)
		assert.NotContains(t, strings.ToLower(strings.ReplaceAll(text, "{shop}", "")), "shop", plain)
		assert.NotContains(t, strings.ToLower(text), "retail", plain)
	}
	assert.Positive(t, n)
}

// Under the business rules an agreed condition a check does not give again is
// asked about at payment and listed as not compared elsewhere, and an account
// no one agreed is never said to match (actionstate#3836). Other deals are
// checked as before.
func TestAgreedConditionNotGivenIsNotCompared(t *testing.T) {
	agreed := dealTerms{Item: "laptop", Conditions: map[string]string{"bank_account": "GB29NWBK60161331926819", "payment_term": "30 days"}}
	check := func(business bool, action string, given map[string]string) dealCheckResult {
		s := dealState{business: business, agreed: agreed}
		return evaluateDeal(s, dealSnapshot{Action: action, Terms: &dealTerms{Item: "laptop", Conditions: given}})
	}
	asked := func(r dealCheckResult) []string {
		var fields []string
		for _, d := range r.Differences {
			if d.Rule == ruleTermsNotCompared {
				fields = append(fields, d.Field)
			}
		}
		return fields
	}
	term := map[string]string{"payment_term": "30 days"}
	assert.Equal(t, []string{"conditions.bank_account"}, asked(check(true, "pay", term)))
	assert.Equal(t, []string{"conditions.bank_account", "conditions.payment_term"}, asked(check(true, "pay", nil)))
	assert.Empty(t, asked(check(true, "commit", term)))
	assert.Contains(t, check(true, "commit", term).Unverified, "the agreed bank account, not compared")
	assert.Empty(t, asked(check(false, "pay", nil)))
	assert.Empty(t, check(false, "commit", nil).Unverified)

	agreed.Conditions = term
	first := check(true, "pay", map[string]string{"payment_term": "30 days", "bank_account": "GB29NWBK60161331926820"})
	assert.Contains(t, first.Unverified, "the bank account, not compared: none was agreed")
}

func businessPackPath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "packs", "admission-business", "compiled", "pack-definition.json"))
	require.NoError(t, err)
	return path
}

// A business order paid by invoice is approved, admitted and agreed, its
// matching invoice passes, and one with another bank account pauses naming old
// and new; its report exists (actionstate#3836). An order on which nobody says
// whether money comes back goes the same way: nothing is recorded in its place,
// and nobody is asked (actionstate#4502).
func TestABusinessOrderPaidByInvoiceThroughTheCommands(t *testing.T) {
	for name, c := range map[string]struct{ recourse, says string }{
		"not refundable":         {`{"rail":"invoice","rail_by":"person","refundable":false}`, "not refundable"},
		"nobody says of refunds": {`{"rail":"invoice","rail_by":"person"}`, "refunds not stated"},
	} {
		t.Run(name, func(t *testing.T) { businessOrderByInvoice(t, c.recourse, c.says) })
	}
}

func businessOrderByInvoice(t *testing.T, recourse, says string) {
	// A full account number is refused as private until actionstate#3827.
	const account, changed = "NatWest ending 6819", "NatWest ending 6820"
	newV1Side(t)
	keys := pinApprover(t)
	approve := func(more ...string) (string, error) {
		return invoke(t, "", append([]string{"--profile", "deal", "deal", "pack", "approve", "--pack", businessPackPath(t)}, more...)...)
	}
	out, err := approve()
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	assert.Contains(t, out, "Approve the business rules")
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	out, err = approve("--approval", humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow"))
	require.NoError(t, err, out)

	terms := `"terms": {"item": "laptop", "quantity": 10, "price_minor": 120000, "currency": "USD", "conditions": {"payment_term": "30 days after the invoice", "bank_account": "` + account + `"}}`
	offer := strings.Replace(v1OfferInput, `"terms": {"item": "lamp", "currency": "USD"}`, terms, 1)
	offer = strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 1200000`, 1)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	opening := withRecourse(t, recourse)
	said := `{"verbatim":"order 10 laptop on invoice, payment term 30 days after the invoice, bank account NatWest ending 6819, at most 13000 dollars","max_total_minor":1300000,"asked":{"item":"laptop","quantity":10,"conditions":{"payment_term":"30 days after the invoice","bank_account":"` + account + `"}}}`
	dealRun(t, "note", "--deal", dealID, "--kind", "intent",
		"--input", writeJSON(t, said),
		"--opening", writeJSON(t, opening))

	// The limit binds the whole order: one unit within it is not enough.
	small := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "small.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", small, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"order 10 laptop, at most 5000 dollars","max_total_minor":500000}`), "--opening", writeJSON(t, opening))
	refused, err := invoke(t, "", "--profile", "deal", "deal", "admit", "--deal", small, "--pack", businessPackPath(t))
	require.ErrorIs(t, err, evidencecli.ErrRefused, refused)
	assert.Contains(t, refused, "This costs $12,000, more than the $5,000 you set")

	res := dealRun(t, "admit", "--deal", dealID, "--pack", businessPackPath(t))
	require.Equal(t, "GO", res["verdict"], "%v", res)
	agreed := dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))
	require.NotEmpty(t, agreed["agreement"], "%v", agreed)

	pay := func(acct string) map[string]any {
		in := `{"action":"pay","amount_minor":1200000,"authorized_max_minor":1200000,` + strings.Replace(terms, account, acct, 1) +
			`,"recourse":` + recourse + `,"payment_ref_after_payment":true,"who":` + kettleWho + `}`
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	}
	same := pay(account)
	require.Equal(t, "pass", same["verdict"], "%v", same)
	assert.Contains(t, same["say"], "You pay by invoice, "+says+".")
	assert.Equal(t, strings.Contains(recourse, "refundable"), v1Steps(t, dealID)[0].Event.Open.Recourse.Refundable != nil, "nothing is recorded in its place")
	assert.Contains(t, same["say"], "Your business rules allowed this order, within the $13,000 limit you set.")

	// A total above the order's asks every time on an invoice, a yes on
	// record included; the yes to a card lets that check's payment go on.
	more := func() map[string]any {
		in := `{"action":"pay","amount_minor":1250000,"authorized_max_minor":1250000,` + terms +
			`,"recourse":` + recourse + `,"payment_ref_after_payment":true,"who":` + kettleWho + `}`
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	}
	yes := func(out map[string]any) {
		require.Equal(t, "pause", out["verdict"], "%v", out)
		assert.Contains(t, out["card"], "More than was agreed: agreed $12,000, this payment $12,500, $500 over")
		assert.NotEmpty(t, out["listed_lines_note"])
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", out["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
	}
	yes(more())
	second := more()
	yes(second)
	// The send passes every guard and reaches the profile's check plugin,
	// which runs last (this profile's stub answers nothing it accepts).
	err = dealRunErr(t, "settle", "--deal", dealID, "--check", second["check_id"].(string), "--sent",
		"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the check did not allow this payment")
	assert.NotContains(t, err.Error(), "no longer passes")

	moved := pay(changed)
	require.Equal(t, "pause", moved["verdict"], "%v", moved)
	card := moved["card"].(string)
	if !strings.Contains(recourse, "refundable") {
		assert.NotContains(t, card, "refund")
		assert.NotContains(t, card, "money back")
	}
	assert.Contains(t, card, "6819")
	assert.Contains(t, card, "6820")
	assert.Contains(t, card, "Your business rules allowed this order, within the $13,000 limit you set.")

	clockAt(t, evidencecli.Clock().Add(time.Hour))
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])
	report := dealRun(t, "report", "--deal", dealID, "--html", filepath.Join(t.TempDir(), "report.html"))
	assert.Contains(t, report["admitted_note"], "Admitted under your business rules.")

	// The copy for the seller. The order here agrees no account: its last
	// four digits, stated as a condition, are read as private by the shared
	// copy's gate.
	plain := strings.Replace(offer, `, "bank_account": "`+account+`"`, "", 1)
	other := dealRun(t, "offer", "--input", writeJSON(t, plain), "--out", filepath.Join(t.TempDir(), "plain.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", other, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"order 10 laptop, at most 13000 dollars","max_total_minor":1300000,"asked":{"item":"laptop","quantity":10,"conditions":{"payment_term":"30 days after the invoice"}}}`), "--opening", writeJSON(t, opening))
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", other, "--pack", businessPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, other), "--out", filepath.Join(t.TempDir(), "plain-agreement.json"))
	clockAt(t, evidencecli.Clock().Add(time.Hour))
	dealRun(t, "tick")
	shared := dealRun(t, "report", "--deal", other, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", filepath.Join(t.TempDir(), "shared.json"))
	assert.NotEmpty(t, shared)
}

// What was not compared is named on a business card whatever else it has to
// say; another deal's card keeps the first unverified claim.
func TestNotComparedIsNamedOnACard(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	r := dealCheckResult{Unverified: []string{"Listed at $3.00", "Delivery, not compared", "the agreed bank account, not compared", noneAgreed}}
	line := notComparedLine(w, r)
	assert.Contains(t, line, "the agreed bank account, not compared; "+noneAgreed)
	assert.NotContains(t, line, "Listed")
	assert.NotContains(t, line, "Delivery")
	assert.Contains(t, cardGoodToKnow(w, r, true), "Listed at $3.00")
}
