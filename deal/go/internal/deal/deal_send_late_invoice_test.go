package deal

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A company invoice over the agreed total, answered after 20 minutes: asked
// once, and that check sends.
func TestALateYesToACompanyInvoiceSends(t *testing.T) {
	const account = "NatWest ending 6819"
	newV1Side(t)
	keys := pinApprover(t)
	approve := func(more ...string) (string, error) {
		return invoke(t, "", append([]string{"--profile", "deal", "deal", "pack", "approve", "--pack", businessPackPath(t)}, more...)...)
	}
	out, err := approve()
	require.ErrorIs(t, err, evidencecli.ErrPaused, out)
	caps := checkLogCapsules(t)
	answer := caps[len(caps)-1]
	out, err = approve("--approval", humanAnswer(t, keys.person, answer.Payload, answer.ID, "allow"))
	require.NoError(t, err, out)

	terms := `"terms": {"item": "laptop", "quantity": 10, "price_minor": 120000, "currency": "USD", "conditions": {"payment_term": "30 days after the invoice", "bank_account": "` + account + `"}}`
	offer := strings.Replace(v1OfferInput, `"terms": {"item": "lamp", "currency": "USD"}`, terms, 1)
	offer = strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 1200000`, 1)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	opening := withRecourse(t, `{"rail":"invoice"}`)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent",
		"--input", writeJSON(t, `{"verbatim":"order 10 laptop on invoice, at most 13000 dollars","max_total_minor":1300000,"asked":{"item":"laptop","quantity":10,"conditions":{"payment_term":"30 days after the invoice","bank_account":"`+account+`"}}}`),
		"--opening", writeJSON(t, opening))
	require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", businessPackPath(t))["verdict"])
	dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "agreement.json"))

	pay := func(amount, acct, ref string) map[string]any {
		in := `{"action":"pay","amount_minor":` + amount + `,"authorized_max_minor":` + amount + `,` + strings.Replace(terms, account, acct, 1) +
			`,"recourse":{"rail":"invoice"},"payment_ref":"` + ref + `","who":` + kettleWho + `}`
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
	}
	first := pay("1250000", account, "INV-7")
	require.Equal(t, "pause", first["verdict"], "%v", first)
	start := evidencecli.Clock()
	clockAt(t, start.Add(20*time.Minute))
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", first["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, first["card"].(string)))

	err = dealRunErr(t, "settle", "--deal", dealID, "--check", first["check_id"].(string), "--sent",
		"--payment-ref-type", "x-deal-v1.merchant_order", "--payment-ref-origin", "https://kettle.example")
	require.Error(t, err)
	// Every guard passed: the send reached the profile's check plugin.
	assert.Contains(t, err.Error(), "the check did not allow this payment")
}
