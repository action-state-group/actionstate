package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A payee that is an account number is said by its last four on the whole pay
// card (actionstate#4022); a name stays as it is.
func TestAPayeeThatIsAnAccountNumberIsSaidByItsEnding(t *testing.T) {
	for v, is := range map[string]bool{
		"DE89370400440532013000": true, "DE89 3704 0044 0532 0130 00": true, "123456789012": true,
		"DE00370400440532013000": false, "Shop 24": false, "+15125550100": false, "512-555-0100": false,
		"Lamp Shop": false, "GB29-NWBK-6016-1331-9268-19": true, "1234-5678-9012": true,
		"1234/5678": true, "771100": true, "12345": false, "12-34-56 31926819": true, "1 512 555 0100": false, "02" + strings.Repeat("ab", 32): false,
	} {
		assert.Equal(t, is, accountPayee(v), v)
	}

	w := cli.BuiltinWording()
	m := accountMask(w, dealState{who: dealWho{Payee: "12345678"}, open: dealOpen{Who: dealWho{Payee: "123456789012"}}}, dealSnapshot{}, nil)
	assert.Equal(t, "to the bank account ending 9012, was the bank account ending 5678", m.Replace("to 123456789012, was 12345678"))

	const number = "DE89370400440532013000"
	h := placeDeal(t)
	pay := func(who string) map[string]any {
		in := `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"who":` + who + `,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":"abc123"}`
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, in))
	}
	for _, who := range []string{`{"name":"Shop","payee":"` + number + `"}`, `{"name":"Shop","payee":"` + number + `","domain":"other.example"}`} {
		out := pay(who)
		card, err := json.Marshal([]any{out["card"], out["card_fields"]})
		assert.NoError(t, err)
		assert.NotContains(t, string(card), number)
		assert.Contains(t, string(card), "the bank account ending 3000")
	}
	// The orders a check paused, on your own copy, quote the card's lines too.
	path := filepath.Join(t.TempDir(), "own.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", path)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var bundle struct {
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	require.NoError(t, json.Unmarshal(raw, &bundle))
	held := string(bundle.Extensions[v1HeldOrdersExtension])
	require.NotEmpty(t, held)
	assert.NotContains(t, held, number)
}

// The last four said for an IBAN written in full-width digits are its own.
func TestAnIBANInWideDigitsKeepsItsOwnEnding(t *testing.T) {
	const wide = "GB29NWBK601613319268\uff11\uff19"
	require.True(t, accountPayee(wide))
	assert.Equal(t, "6819", lastFour(referenceForm(wide)))
}
