package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An offer's account written in words is kept out of other fields, and other
// numbers of an honest step still pass.
func TestAnAccountWrittenInWordsIsKnownToTheScan(t *testing.T) {
	for text, accounts := range map[string][]string{
		", 12345678":                  {"12345678"},
		"12345678 or 87654321":        {"12345678", "87654321"},
		"Acme Bank 12345678":          {"12345678"},
		"12345678, invoice 2026":      {"12345678"},
		"sort 20-00-00 acc: 12345678": {"12345678"},
		"1234 5678 due 2026-01-05":    {"12345678"},
		"Account 1234-56-78":          {"12345678"},
		"Sort 20-00-00 1234 5678":     {"12345678"},
		"Ref 2026-02-29 acc":          {"20260229"},
		"Sort 20-00-00 12-34-56-78":   {"12345678"},
		"Sort 20-00-00 12-34-56 78":   {"12345678"},
		"Sort 20-00-00 1234 5678;abcdefghabcdefghabcdefghabcdefghabcdefghabcdefghabcdefghabcdefgh": {"12345678"},
		"12345678 87654321": {"12345678", "87654321"},
		"Bank １２３４５６７８":     {"12345678"},
	} {
		g := &accountGate{key: make([]byte, 32), forms: map[string]bool{}, endings: map[string]bool{}}
		g.addWritten(text)
		for _, a := range accounts {
			assert.ErrorContains(t, g.check([]byte(`{"memo":"pay `+a+`"}`)), "bank account number", "%q: %s", text, a)
		}
		for _, honest := range []string{`{"order":"ORD-55500123"}`, `{"invoice":"2026"}`, `{"date":"2026-01-05"}`, `{"sort":"20-00-00"}`, `{"total":"4500"}`} {
			assert.NoError(t, g.check([]byte(honest)), "%q: %s", text, honest)
		}
	}
}

// A deal that already exists, its offer from the other side or sealed before an
// offer's account had a rule: the signed offer still states the text, so the
// next step is held to it.
func TestADealWithSuchAnOfferIsHeldToItsAccounts(t *testing.T) {
	refuseNamedOfferAccounts = false // no offer written now says this (actionstate#4513)
	t.Cleanup(func() { refuseNamedOfferAccounts = true })
	for _, offered := range []string{", 12345678", "12345678 or 87654321", "12345678, invoice 2026"} {
		h := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+offered+`"}`))
		check := func(memo string) string {
			return writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"99990000","memo":"`+memo+`"}}}`)
		}
		assert.Contains(t, v1Err(t, "check", "--deal", h.dealID, "--input", check("12345678")), "bank account", offered)
		dealRun(t, "check", "--deal", h.dealID, "--input", check("invoice 2026"))
	}
}

// Many branch codes in one text are each read once.
func TestManyBranchCodesAreReadInLinearWork(t *testing.T) {
	n := accountNumbersIn(strings.Repeat("20-00-00 12345678, ", 500))
	assert.Less(t, len(n), 10*500)
	assert.Contains(t, n, "12345678")
}

// An account is found whatever stands beside it and however its groups are
// written.
func TestAnAccountIsFoundBesideAnyOtherNumber(t *testing.T) {
	for _, beside := range []string{"", "20-00-00", "20 00 00", "Sort 20-00-00", "Sort 20-00-00 acc:", "branch 0042", "2026"} {
		for _, gap := range []string{" ", "  ", "-", ".", " - ", "\u00a0"} {
			for _, account := range []string{"12345678", "1234" + gap + "5678", "12" + gap + "34" + gap + "56" + gap + "78"} {
				for _, text := range []string{beside + gap + account, account + gap + beside, beside + gap + account + ";" + strings.Repeat("x", 80)} {
					assert.Contains(t, accountNumbersIn(text), "12345678", "%q", text)
				}
			}
		}
	}
}

// An order number the offer writes beside its account is a fair payment
// reference, from the check to the settled payment; an account the offer
// states alone is not.
func TestAnOrderNumberBesideTheAccountIsTheReference(t *testing.T) {
	const account, order = "12345678", "PO-2026-0017"
	refuseNamedOfferAccounts = false // the other side's offer, or an earlier one (actionstate#4513)
	t.Cleanup(func() { refuseNamedOfferAccounts = true })
	pay := func(t *testing.T, ref string) string {
		return writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"desk lamp","price_minor":6000,"currency":"USD","conditions":{"bank_account":"`+account+`"}},"recourse":{"rail":"bank","refundable":false},"payment_ref":"`+ref+`"}`)
	}
	h := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+account+`, `+order+`"}`))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", pay(t, order))
	check := out["check_id"].(string)
	if proceed, _ := out["proceed"].(bool); !proceed {
		dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", check, "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, out["card"].(string)))
	}
	sent := []string{"settle", "--deal", h.dealID, "--check", check, "--payment-ref-type", "acp.order_id"}
	dealRun(t, append(sent, "--sent")...)
	dealRun(t, append(sent, "--status", "settled", "--rail", "bank", "--out", filepath.Join(t.TempDir(), "leg.json"))...)
	// The leg's own reference is read the same way in the deal's file check.
	withSession(t, func(s *dealSession) {
		g, err := s.accountGateOf(t.Context(), h.dealID)
		require.NoError(t, err)
		assert.NoError(t, g.checkMember([]byte(`{"type":"acp.order_id","value":"`+order+`"}`)))
		assert.NoError(t, g.check([]byte(`{"payment_ref":"`+order+`"}`)))
		assert.Error(t, g.check([]byte(`{"memo":"`+order+`"}`)))
	})

	bare := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+account+`"}`))
	assert.Contains(t, v1Err(t, "check", "--deal", bare.dealID, "--input", pay(t, account)), "account number")
}
