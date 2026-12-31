package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A yes is not told to go ahead when money sent since its check leaves the
// payment over the agreed total: the send would refuse it.
func TestAYesAfterMoneyMovedDoesNotProceed(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, func(key string) string {
		return strings.Replace(offerTo(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 6000`, 1)
	})
	h.buyer.act(t)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp","max_total_minor":10000}`), "--opening", writeJSON(t, v1Opening))
	pay := func(amount int, ref string) map[string]any {
		return dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%d,"payment_ref":%q}`, amount, amount, ref)))
	}
	yes := func(c map[string]any) map[string]any {
		return dealRun(t, "note", "--deal", h.dealID, "--kind", "approval", "--check", c["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, c["card"].(string)))
	}
	first := pay(2000, "r1")
	if first["proceed"] != true {
		require.Equal(t, true, yes(first)["proceed"])
	}
	over := pay(7000, "r2")
	require.NotEqual(t, true, over["proceed"])
	dealRun(t, "settle", "--deal", h.dealID, "--check", first["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	answered := yes(over)
	assert.Equal(t, false, answered["proceed"], "%v", answered)
}

// Nothing is sent on a check with no amount, so a check that states a maximum
// and no amount is refused as it is written, before an agreement too.
func TestAPayCheckWithAMaximumAndNoAmountIsRefused(t *testing.T) {
	missing := missingFromCheck(dealSnapshot{Action: "pay", PaymentRef: "r1", AuthorizedMaxMinor: new(int64), Recourse: &dealRecourse{Rail: "card"}}, dealState{}, true)
	require.Len(t, missing, 1)
	assert.Contains(t, missing[0].alone, "amount_minor")
}
