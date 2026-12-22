package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func provenancePay(from, policy string) string {
	cond := `"delivery_by":"2027-01-21T18:45:13Z","delivery_date_from":"` + from + `"`
	if policy != "" {
		cond += `,"refund_policy_url":"` + policy + `"`
	}
	return `{"action":"pay","amount_minor":190,"authorized_max_minor":190,"terms":{"item":"Fawn Sticker","price_minor":175,"conditions":{` + cond + `}},"recourse":{"rail":"card","refundable":true}}`
}

// The delivery date, who set it and the shop's refund policy are said in their own sentences on
// the card, never as "I picked delivery by ... and delivery date from agent, which you didn't
// name". They are still listed as the agent's picks (the plugin cannot check who set them: no key
// is exempt by name), and the check still pauses on them.
func TestTheCardSaysADeliveryDatePickInItsOwnWords(t *testing.T) {
	for name, tc := range map[string]struct {
		from, policy string
		want         []string
		notWant      []string
	}{
		"the agent set it": {"agent", "", []string{"The shop gave no delivery date. I set Jan 21, 2027 as the date to check by."},
			[]string{"I picked delivery", "refund policy:"}},
		"the agent says the shop gave it": {"shop", "https://kettle.example/refunds", []string{"The shop gave no delivery date. I set Jan 21, 2027 as the date to check by.", "The shop's refund policy: https://kettle.example/refunds"},
			[]string{"I picked delivery", "The shop said it would arrive"}},
	} {
		t.Run(name, func(t *testing.T) {
			id := pickerDeal(t, pickerOpen)
			out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, provenancePay(tc.from, tc.policy)))
			require.Equal(t, "pause", out["verdict"], "%v", out)
			card := out["card"].(string)
			assert.Contains(t, card, "I picked Fawn Sticker, which you didn't name. ", "the item is the agent's pick still")
			for _, w := range tc.want {
				assert.Contains(t, card, w)
			}
			for _, w := range tc.notWant {
				assert.NotContains(t, card, w)
			}
			// Still listed as the agent's picks, whoever the agent says set them.
			var fields []string
			for _, p := range out["picked_by_agent"].([]any) {
				fields = append(fields, p.(map[string]any)["field"].(string))
			}
			assert.Contains(t, fields, "conditions.delivery_by")
			assert.Contains(t, fields, "conditions.delivery_date_from")
		})
	}
}

// A source with no date is not dropped: it stays in the generic words, since no sentence says it.
func TestADeliverySourceWithNoDateStaysInTheCardsWords(t *testing.T) {
	id := pickerDeal(t, pickerOpen)
	pay := strings.Replace(provenancePay("shop", ""), `"delivery_by":"2027-01-21T18:45:13Z",`, "", 1)
	out := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, pay))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	card := out["card"].(string)
	assert.Contains(t, card, "delivery date from shop")
	assert.NotContains(t, card, "I set")
}
