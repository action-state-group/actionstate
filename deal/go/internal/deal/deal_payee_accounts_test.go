package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnAccountAPaperWritesAfterACueIsReadAndOtherNumbersAreNot(t *testing.T) {
	const paid = "12345678"
	for text, want := range map[string]string{
		"Order 99887766 confirmed, call 415 555 0100":     "",
		"Pay to account 1234 5678 by Friday":              "",
		"Pay to account no. 8765-4321 by Friday":          "87654321",
		"Our new IBAN: GB29 NWBK 6016 1331 9268 19":       "GB29NWBK60161331926819",
		"Account 12345678. Old acct 11112222 is closed.":  "11112222",
		"Your account was created on 2026-09-30, welcome": "",
		"View your account. Order #99887766":              "",
		"account 912345678":                               "912345678",
		"Account: 12345678 or 87654321":                   "87654321",
		"Acct no. 7654321":                                "7654321",
	} {
		assert.Equal(t, want, otherAccount(text, paid), text)
	}
}

func TestEveryErrandsPaperIsReadForAnotherAccount(t *testing.T) {
	approvedRetail(t)
	lamp := dealRun(t, "note", "--from", "person", "--words", "a desk lamp")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--words", "Order confirmed, thank you.", "--deal", lamp)
	chair := dealRun(t, "note", "--from", "person", "--words", "a chair, account 11110000 is mine")["deal_id"].(string)
	dealRun(t, "note", "--from", "shop", "--words", "Invoice: pay to account 87654321.", "--deal", chair)
	dealRun(t, "note", "--from", "shop", "--words", "Remit to account 55554444.")
	withSession(t, func(s *dealSession) {
		got, err := s.payeeAccounts(t.Context(), []string{"shop.example"}, "12345678")
		require.NoError(t, err)
		var numbers []string
		for _, a := range got {
			numbers = append(numbers, a.Number)
		}
		assert.ElementsMatch(t, []string{"87654321", "55554444"}, numbers)
		got, err = s.payeeAccounts(t.Context(), nil, "87654321")
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, unattachedID, got[0].Errand)
	})
}

func TestAMailsOwnWordsAndSenderDecideWhatItNames(t *testing.T) {
	approvedRetail(t)
	lamp := dealRun(t, "note", "--from", "person", "--words", "a desk lamp")["deal_id"].(string)
	mailed := func(from, body string) {
		eml := writeJSON(t, "From: "+from+"\r\nTo: account-44443333@example.com\r\nSubject: Invoice\r\n\r\n"+body+"\r\n")
		dealRun(t, "note", "--from", "shop", "--email", eml, "--deal", lamp)
	}
	mailed("billing@shop.example", "Pay to account 87654321.")
	mailed("billing@other.example", "Pay to account 66665555.")
	withSession(t, func(s *dealSession) {
		got, err := s.payeeAccounts(t.Context(), []string{"shop.example"}, "12345678")
		require.NoError(t, err)
		require.Len(t, got, 1, "%v", got)
		assert.Equal(t, "87654321", got[0].Number)
	})
}
