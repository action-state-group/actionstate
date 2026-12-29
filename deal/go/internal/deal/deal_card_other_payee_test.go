package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A payment to the same seller under another stated payee asks, and says the
// seller was paid before, not that no payment was found (actionstate#4030).
func TestAnotherPayeeOfAPaidSellerIsNotSaidToBeUnpaid(t *testing.T) {
	const other = "You have paid this seller before, but to a different payee. Check that this one is right before you pay."
	const none = "I can't find a payment to this seller"
	h := everydayBuyer(t)
	pinEverydayLimits(t, 100000, 200000)
	pay := func(dealID, ref, who string) map[string]any {
		return dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t,
			fmt.Sprintf(`{"action":"pay","amount_minor":6000,"authorized_max_minor":6000,"terms":{"item":"lamp","price_minor":6000,"currency":"USD"},"payment_ref":%q,"who":%s}`, ref, who)))
	}
	first := pay(h.dealID, strings.Repeat("a1", 32), `{"name":"Kettle Shop","domain":"kettle.example","payee":"acct-1"}`)
	payOn(t, h.dealID, first)

	g := againWith(t, h)
	out := pay(g.dealID, strings.Repeat("a2", 32), `{"name":"Kettle Shop","domain":"kettle.example","payee":"acct-2"}`)
	assert.Equal(t, "pause", out["verdict"], "%v", out)
	// The card already says what the payee was and is now: that is enough.
	assert.Contains(t, out["card"], "and is acct-2 now")
	assert.NotContains(t, out["card"], other)
	assert.NotContains(t, out["card"], none)
	assert.NotContains(t, out["card"], "First time dealing")

	// With no such line, the seller is said to have been paid before.
	withSession(t, func(s *dealSession) {
		w, _ := cli.ActiveWording(s.p)
		who := dealWho{Name: "Kettle Shop", Domain: "kettle.example", Payee: "acct-2"}
		why := []string{"I can't find a payment to this seller in the last 31 days"}
		got, err := s.sayPaidToAnotherPayee(t.Context(), w, dealState{who: who}, dealSnapshot{}, why)
		require.NoError(t, err)
		assert.Equal(t, []string{other}, got)
		// The line naming the old and new receiving address says it already.
		moved := w.Line("card.why.receiving_address_changed", cli.V{"shop": "Kettle Shop", "was": "acct-1", "now": "acct-2"})
		got, err = s.sayPaidToAnotherPayee(t.Context(), w, dealState{who: who}, dealSnapshot{}, append([]string{moved}, why...))
		require.NoError(t, err)
		assert.Equal(t, []string{moved}, got)
		// On a marketplace the site and the name are no one seller's.
		market := dealState{who: who}
		market.open.Channel = "marketplace"
		got, err = s.sayPaidToAnotherPayee(t.Context(), w, market, dealSnapshot{}, why)
		require.NoError(t, err)
		assert.Equal(t, why, got)
		who.Name, who.Domain = "Chair Shop", "chairs.example"
		got, err = s.sayPaidToAnotherPayee(t.Context(), w, dealState{who: who}, dealSnapshot{}, why)
		require.NoError(t, err)
		assert.Equal(t, why, got)
	})

	k := againWith(t, h)
	stranger := pay(k.dealID, strings.Repeat("a3", 32), `{"name":"Chair Shop","domain":"chairs.example","payee":"acct-3"}`)
	assert.Equal(t, "pause", stranger["verdict"], "%v", stranger)
	assert.NotContains(t, stranger["card"], other)
}
