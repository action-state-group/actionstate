// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A card that takes no yes never says what a yes would agree to (#3091): the
// same changed price is said on the shop's own site, where the card takes one.
func TestACardWithNoYesNeverSaysWhatAYesAgreesTo(t *testing.T) {
	for _, c := range []struct {
		name, who string
		takesYes  bool
	}{
		{"the shop's own site", `{"name":"Lamp Shop","domain":"lamp.example"}`, true},
		{"a checkout on another site", `{"name":"Lamp Shop","domain":"pay.other.example"}`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dealFixture(t)
			opened := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","who":{"name":"Lamp Shop","domain":"lamp.example"},"terms":{"item":"desk lamp","price_minor":5000,"currency":"USD"},"intent":{"verbatim":"buy the desk lamp","max_total_minor":7000}}`))
			check := dealRun(t, "check", "--deal", opened["deal_id"].(string), "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"desk lamp","price_minor":6000,"currency":"USD"},"who":`+c.who+`,"recourse":{"rail":"card","refundable":true}}`))
			require.Equal(t, "pause", check["verdict"], "%v", check)
			if c.takesYes {
				assert.Contains(t, check["card"], "Saying yes also agrees to a price of $60")
				return
			}
			assert.Equal(t, []any{map[string]any{"id": "hold", "label": "Hold"}}, check["options"])
			assert.NotContains(t, check["card"], "Saying yes also agrees")
		})
	}
}
