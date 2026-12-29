package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A payee that is an account number is said by its last four on the whole pay
// card (actionstate#4022); a name stays as it is.
func TestAPayeeThatIsAnAccountNumberIsSaidByItsEnding(t *testing.T) {
	for v, is := range map[string]bool{
		"DE89370400440532013000": true, "DE89 3704 0044 0532 0130 00": true, "123456789012": true,
		"DE00370400440532013000": false, "Shop 24": false, "+15125550100": false, "512-555-0100": false,
		"Lamp Shop": false, "02" + strings.Repeat("ab", 32): false,
	} {
		assert.Equal(t, is, accountPayee(v), v)
	}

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
