package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A currency at the top level of an intent is refused by naming
// asked.currency, on the first note of a deal and on a later one
// (actionstate#3605).
func TestAnIntentWithATopLevelCurrencyNamesTheField(t *testing.T) {
	newV1Side(t)
	seller := newV1Side(t)
	buyer := newV1Side(t)
	buyer.act(t)
	sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", t.TempDir()+"/offer.json")
	dealID := sent["deal_id"].(string)
	wrong := `{"verbatim":"at most 70 dollars","max_total_minor":7000,"currency":"USD"}`
	right := `{"verbatim":"at most 70 dollars","max_total_minor":7000,"asked":{"currency":"USD"}}`
	refused := func(t *testing.T, args ...string) {
		out, err := invoke(t, "", append([]string{"--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, wrong)}, args...)...)
		require.ErrorIs(t, err, cli.ErrInput, out)
		assert.Contains(t, err.Error(), "an intent's currency is asked.currency")
		assert.Contains(t, out, "I made a mistake writing it down")
		assert.Contains(t, err.Error(), `{"asked":{"currency":"USD"}}`)
	}
	refused(t, "--opening", writeJSON(t, v1Opening))
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, right), "--opening", writeJSON(t, v1Opening))
	refused(t)
}

// A value that is no currency code is not repeated back.
func TestTheCurrencyExampleTakesOnlyACode(t *testing.T) {
	newV1Side(t)
	for _, sent := range []string{`"dollars"`, `7`, `"usd"`} {
		err := intentCurrency(cli.Profile{}, []byte(`{"currency":`+sent+`}`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), `{"asked":{"currency":"<currency>"}}`, sent)
	}
}
