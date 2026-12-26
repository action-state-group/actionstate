package deal

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An offer with no price is refused with what to add, and a new offer that
// carries the price is admitted.
func TestAnOfferWithNoPriceSaysWhatToAddAndANewOfferIsAdmitted(t *testing.T) {
	approvedRetail(t)
	noPrice := strings.Replace(retailOffer(4000), `"price_minor": 4000, `, "", 1)
	require.NotContains(t, noPrice, `"price_minor"`)
	res := dealRun(t, "offer", "--input", writeJSON(t, noPrice), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 50 dollars","max_total_minor":5000}`), "--opening", writeJSON(t, v1Opening))

	out, code := runWhole(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Equal(t, 2, code)
	assert.Equal(t, false, out["retryable"])
	assert.Equal(t, "input", out["requirement"])
	assert.Equal(t, "The offer doesn't state the item's price, so your shopping rules can't check this order. Nothing was ordered or paid. Your agent can make the offer again with the price.", out["say"])
	assert.Equal(t, out["say"], out["reason"])
	// What a caller branches on.
	assert.Equal(t, "invalid_input", out["error_class"])
	assert.Equal(t, "error", out["voice"])
	assert.Equal(t, true, out["hold"])
	for _, want := range []string{"terms.price_minor absent or 0", "make a new offer", "price_minor", "smallest unit", "deal note --kind intent --opening"} {
		assert.Contains(t, out["error"], want)
	}
	assert.NotContains(t, out["error"], "cents", "the unit depends on the currency")

	again := packDeal(t, 4000, 5000, v1Opening)
	_, code = runWhole(t, "admit", "--deal", again, "--pack", retailPackPath(t))
	assert.Zero(t, code)
}

// A currency without two decimals: the price is in its smallest unit, which
// for yen is the yen itself.
func TestAPriceInACurrencyWithNoDecimalsIsReadInItsSmallestUnit(t *testing.T) {
	approvedRetail(t)
	yen := strings.Replace(retailOffer(4000), `"USD"`, `"JPY"`, -1)
	res := dealRun(t, "offer", "--input", writeJSON(t, yen), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp, at most 5000 yen","max_total_minor":5000}`), "--opening", writeJSON(t, v1Opening))
	out, code := runWhole(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))
	assert.Zero(t, code, "%v", out)
	evs := admissionEvents(t, dealID)
	require.Len(t, evs, 1)
	var in map[string]any
	require.NoError(t, json.Unmarshal(evs[0].Inputs, &in))
	assert.Equal(t, "4000", in["amount"])
	assert.Equal(t, "JPY", in["currency"])
	assert.Equal(t, map[string]any{"amount": "5000", "currency": "JPY"}, in["buyer_limit"])
}
