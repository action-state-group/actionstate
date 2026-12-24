package deal

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckedRecourse(t *testing.T) {
	yes, no := true, false
	agreed := dealRecourse{Rail: "card", Refundable: &yes}
	for name, tc := range map[string]struct {
		stated *dealRecourse
		want   dealRecourse
	}{
		"nothing stated":            {nil, agreed},
		"the agreed rail alone":     {&dealRecourse{Rail: "card"}, agreed},
		"refundable stated alone":   {&dealRecourse{Refundable: &no}, dealRecourse{Rail: "card", Refundable: &no}},
		"a stated value wins":       {&dealRecourse{Rail: "card", Refundable: &no}, dealRecourse{Rail: "card", Refundable: &no}},
		"another rail":              {&dealRecourse{Rail: "lightning"}, dealRecourse{Rail: "lightning"}},
		"another rail, as it shows": {&dealRecourse{Rail: "lightning", Refundable: &no}, dealRecourse{Rail: "lightning", Refundable: &no}},
	} {
		assert.Equal(t, tc.want, checkedRecourse(agreed, tc.stated), name)
	}
	assert.Equal(t, dealRecourse{Rail: "card"}, checkedRecourse(dealRecourse{}, &dealRecourse{Rail: "card"}), "nothing agreed")
}

// A pay check that leaves the way back out, or gives the rail alone, is checked
// with what the deal agreed (actionstate#2875): the opening of everydayBuyer
// says a refundable card.
func TestAPayCheckReadsTheAgreedRecourse(t *testing.T) {
	const refund = "r08-non-refundable-or-hard-to-undo"
	pay := func(t *testing.T, recourse string) map[string]any {
		h := everydayBuyer(t)
		pinEverydayLimits(t, 7000, 10000)
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},%s"payment_ref":%q}`, recourse, v1LnHash)))
	}
	for name, recourse := range map[string]string{
		"left out":       ``,
		"the rail alone": `"recourse":{"rail":"card"},`,
	} {
		t.Run(name, func(t *testing.T) {
			out := pay(t, recourse)
			require.Equal(t, "pass", rulesFinding(t, out, refund)["verdict"], "%v", out)
			assert.Contains(t, out["card"], "· refundable")
		})
	}
	t.Run("another rail", func(t *testing.T) {
		out := pay(t, `"recourse":{"rail":"paypal"},`)
		assert.NotEqual(t, "pass", rulesFinding(t, out, refund)["verdict"])
		assert.NotContains(t, out["card"], "· refundable")
	})
	t.Run("a stated no", func(t *testing.T) {
		out := pay(t, `"recourse":{"rail":"card","refundable":false},`)
		assert.Equal(t, "fail", rulesFinding(t, out, refund)["verdict"])
	})
}
