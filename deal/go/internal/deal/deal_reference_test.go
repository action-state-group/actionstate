package deal

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPaymentReferenceIsNotAnAccount(t *testing.T) {
	for ref, iban := range map[string]bool{
		"GB29NWBK60161331926819":      true,
		"gb29 nwbk 6016 1331 9268 19": true,
		"GB28NWBK60161331926819":      false, // wrong check digits
		"ORDER-12345678":              false,
		"MT84ABCD1234EFGH5678IJ":      false,
	} {
		assert.Equal(t, iban, isIBAN(ref), ref)
	}

	dealID := noLayerAgreed(t)
	pay := func(ref, conditions string) string {
		return fmt.Sprintf(`{"action":"pay","amount_minor":4500,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"%s},"payment_ref":%q}`, conditions, ref)
	}
	const stated = `,"conditions":{"bank_account":"AB12CD34EF56"}`
	for name, in := range map[string]string{
		"the account this check states":  pay("AB12CD34EF56", stated),
		"within other words":             pay("order-ab12cd34ef56", stated),
		"grouped with another dash":      pay("AB12\u2011CD34\u2011EF56", stated),
		"with a mark that draws nothing": pay("AB12\u034fCD34EF56", stated),
		"an IBAN with unprinted marks":   pay("GB29\u2011NWBK\u200b60161331926819", ""),
	} {
		msg := v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, in))
		assert.Contains(t, msg, "payment's own reference", name)
		assert.NotContains(t, msg, "AB12CD34EF56", name)
	}
	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"771100"}}}`))
	assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, pay("771100", ""))), "payment's own reference", "an account recorded earlier")
	// Recorded as its digest only, in another grouping.
	for _, ref := range []string{"77\u201111\u201100", "77\u034f1100", "77\u200b1100"} {
		assert.Contains(t, v1Err(t, "check", "--deal", dealID, "--input", writeJSON(t, pay(ref, ""))), "payment's own reference", "%+q", ref)
	}

	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, pay("A-1234", "")))
	require.NotEmpty(t, out["check_id"])
	msg := v1Err(t, "settle", "--deal", dealID, "--check", out["check_id"].(string), "--status", "settled", "--payment-ref", "GB29NWBK60161331926819", "--out", filepath.Join(t.TempDir(), "x.json"))
	assert.Contains(t, msg, "payment's own reference")
	assert.NotContains(t, msg, "GB29NWBK60161331926819")
}

// A deal whose check was sealed with such a reference is checked again with
// the payment's own, and settles.
func TestACheckSealedWithAnAccountAsItsReferenceIsRunAgainAndSettles(t *testing.T) {
	// A form an earlier version sealed.
	const account = "AB12CD34EF56"
	dealID := noLayerAgreed(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
	check := func(ref string) string {
		out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+ref+`"`)))
		id := out["check_id"].(string)
		if out["verdict"] != "pass" {
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", id, "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
		}
		return id
	}
	send := []string{"--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop}
	// Sealed as an earlier version did, past the check's own refusals.
	refuseAccountReferences = false
	t.Cleanup(func() { refuseAccountReferences = true })
	old := check(account)
	refuseAccountReferences = true

	msg := v1Err(t, append([]string{"settle", "--deal", dealID, "--check", old}, send...)...)
	assert.Contains(t, msg, "run deal check again")
	assert.NotContains(t, msg, account)
	msg = v1Err(t, append([]string{"settle", "--deal", dealID, "--check", old, "--payment-ref", "B-9"}, send...)...)
	assert.NotContains(t, msg, account)

	again := check("A-1234")
	dealRun(t, append([]string{"settle", "--deal", dealID, "--check", again}, send...)...)
	leg := filepath.Join(t.TempDir(), "paid.json")
	dealRun(t, "settle", "--deal", dealID, "--check", again, "--status", "settled", "--out", leg)
	assert.NotContains(t, string(mustRead(t, leg)), account)
}

// An offer signed before this states the number itself; a check that does
// not state it again still cannot use it as the payment's reference.
func TestAnOldOffersAccountIsNoReference(t *testing.T) {
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "AB12CD34EF56"}`))
	msg := v1Err(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"AB12CD34EF56"`)))
	assert.Contains(t, msg, "payment's own reference")
	assert.NotContains(t, msg, "AB12CD34EF56")
	// The deal's row does not decide which offer was agreed: every offer held
	// under the deal is read.
	withSession(t, func(s *dealSession) {
		var digest string
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT offer_digest FROM deal_v1 WHERE deal_id=?`, h.dealID).Scan(&digest))
		held, err := s.offerByDigest(t.Context(), digest)
		require.NoError(t, err)
		require.NotNil(t, held)
		_, err = s.db.ExecContext(t.Context(), `UPDATE deal_v1 SET offer_digest=''`)
		require.NoError(t, err)
		accounts, err := s.offeredAccounts(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.Contains(t, accounts, "AB12CD34EF56")
	})
	// One written as no check would take it.
	assert.True(t, writesAccount("order-12345:67890", "12345:67890"))
	for _, ending := range []string{"ending 1234", "ending  1234", " ending 1234", "1234 "} {
		assert.False(t, writesAccount("A-1234", ending), "%q", ending)
	}
}

// A payment sent under an account that only an earlier step holds: no refusal
// at status repeats it.
func TestASentPaymentsAccountInAnEarlierStepIsNotRepeated(t *testing.T) {
	const account = "AB12CD34EF56"
	dealID := noLayerAgreed(t)
	refuseAccountReferences = false
	t.Cleanup(func() { refuseAccountReferences = true })
	dealRun(t, "note", "--deal", dealID, "--kind", "change", "--input", writeJSON(t, `{"source":"the bank","terms":{"conditions":{"bank_account":"`+account+`"}}}`))
	out := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+account+`"`)))
	id := out["check_id"].(string)
	if out["verdict"] != "pass" {
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", id, "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
	}
	dealRun(t, "settle", "--deal", dealID, "--check", id, "--sent", "--payment-ref-type", merchantOrderType, "--payment-ref-origin", shop)
	refuseAccountReferences = true

	msg := v1Err(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref", "B-9", "--out", filepath.Join(t.TempDir(), "x.json"))
	assert.Contains(t, msg, "leave --payment-ref out")
	assert.NotContains(t, msg, account)
	// A wrong flag that does not repeat the reference says what is wrong.
	msg = v1Err(t, "settle", "--deal", dealID, "--check", id, "--status", "settled", "--payment-ref-origin", "https://other.example", "--out", filepath.Join(t.TempDir(), "y.json"))
	assert.Contains(t, msg, "--payment-ref-origin differs")
	assert.NotContains(t, msg, account)
}

// On a type whose leg carries the rail's own reference, a status without one
// is told to give it, not to leave it out, and the account is not repeated.
func TestAnAccountSentOnX402StillAsksForTheTransaction(t *testing.T) {
	const account = "AB12CD34EF56"
	refuseAccountReferences = false
	t.Cleanup(func() { refuseAccountReferences = true })
	h, check := buyerCheckedOn(t, func(key string) string {
		return strings.Replace(paymentOffer(key), `"terms": {`, `"terms": {"conditions": {"bank_account": "`+account+`"},`, 1)
	}, account)
	dealRun(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", "x402.transaction", "--payment-ref-network", "base")
	refuseAccountReferences = true

	msg := v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--out", filepath.Join(t.TempDir(), "leg.json"))
	assert.Contains(t, msg, "--payment-ref is required")
	assert.NotContains(t, msg, account)
}
