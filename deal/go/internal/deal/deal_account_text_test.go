package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// actionstate#4513: an account is read from a text the same way whatever is
// being paid.
func TestAnAccountIsReadFromItsText(t *testing.T) {
	for text, want := range map[string]string{
		"GB82 WEST 1234 5698 7654 32":                 "GB82WEST12345698765432",
		"Fenwick Mutual, GB82 WEST 1234 5698 7654 32": "GB82WEST12345698765432",
		"Acme Bank 12345678":                          "12345678",
		"Acme Bank, account number: 12345678":         "12345678",
		"20-00-00 12345678":                           "20000012345678",
		"A1234":                                       "A1234",
		"1234AB":                                      "1234AB",
		"DE86 3704 0044 0532 0130 54":                 "DE86370400440532013054",
		"DE 89 3704 0044 0532 0130 00":                "DE89370400440532013000",
		"Acme Bank, DE 89 3704 0044 0532 0130 00":     "DE89370400440532013000",
		" 12345678":                                   "12345678",
		"123456XXXX":                                  "123456XXXX",
	} {
		n, ok := accountText(text)
		assert.True(t, ok, text)
		assert.Equal(t, want, n, text)
	}
	for _, text := range []string{
		"", "Acme Bank", "AB 123456", "ending 4471", "Acme Bank ending 4471", "123456 AB", "123456 CD",
		"12345678 Acme Bank", "GB29NWBK60161331926819 or 12345678",
		"GB29NWBK60161331926819 12345678", "DE89 3704 0044 0532 0130 00 12345678",
		"GB29NWBK60161331926819 DE89370400440532013000",
	} {
		n, ok := accountText(text)
		assert.False(t, ok, "%q read %q", text, n)
	}
}

// The check's rule for an input: the number alone, with no bank's name.
func TestABanksNameIsRefusedAsAccountInput(t *testing.T) {
	input := func(v string) error {
		return checkAccountInput(&dealTerms{Conditions: map[string]string{bankAccountCondition: v}})
	}
	for _, v := range []string{"Acme Bank 12345678", "Fenwick Mutual, GB82 WEST 1234 5698 7654 32"} {
		assert.ErrorContains(t, input(v), "give the account number alone", v)
	}
	for _, v := range []string{"12345678", "GB82 WEST 1234 5698 7654 32", "NatWest ending 6819", "1234/5678"} {
		assert.NoError(t, input(v), v)
	}
}

// An offer sealed with the bank's name in it, as an earlier version or the
// other side may have: the same number is never said to be another account,
// another one still is, and a text that reads two ways is not compared.
func TestAnOfferNamingTheBankIsComparedByItsNumber(t *testing.T) {
	refuseNamedOfferAccounts = false
	t.Cleanup(func() { refuseNamedOfferAccounts = true })
	const named = "Fenwick Mutual, GB82 WEST 1234 5698 7654 32"
	for _, c := range []struct {
		name, offered, paid, says, never string
	}{
		{"same number", named, "GB82 WEST 1234 5698 7654 32", "", "different bank account"},
		{"unpunctuated name", "Acme Bank 12345678", "12345678", "", "different bank account"},
		{"another number", named, "GB29 NWBK 6016 1331 9268 19", "different bank account", ""},
		{"same last four", "Acme Bank 12345678", "99945678", "not the same account", ""},
		{"letters of its own", "DE 89 3704 0044 0532 0130 00", "89370400440532013000", "different bank account", ""},
		{"real XXXX ending", "123456XXXX", "987654XXXX", "not the same account", ""},
		{"two numbers", "12345678 or 87654321", "12345678", "isn't written as one account number", "different bank account"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := placeDealOffering(t, offerWithConditions(`{"bank_account": "`+c.offered+`"}`))
			out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"commit","terms":{"conditions":{"bank_account":"`+c.paid+`"}}}`))
			card, _ := out["card"].(string)
			if c.says != "" {
				assert.Contains(t, card, c.says)
			}
			if c.never != "" {
				assert.NotContains(t, card, c.never)
				assert.NotContains(t, card, "not the same account")
			}
		})
	}
}
