package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The rules checker fails on the card's run and answers on the run before the
// money goes (a pin set again, a passing timeout). The person who says yes is
// not told it is being paid, and when the later run holds it they are told in
// plain words that nothing was paid (evidencebook#2756).
func TestAPaymentHeldForWhatTheCardDidNotShowSaysSo(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	pinAdapter(t, "exit 1", checkerPrints("escalate", newFinding), nil)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent), "--opening", writeJSON(t, v1Opening))
	out := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, fmt.Sprintf(payInput, `,"payment_ref":"`+strings.Repeat("ab", 32)+`"`)))
	require.Equal(t, "pause", out["verdict"], "%v", out)
	check := out["check_id"].(string)
	approved, err := answer(t, h.dealID, check, "Pay", shownCard(t, out["card"].(string)))
	require.NoError(t, err)
	assert.Regexp(t, `^Got it, you OK'd paying \$[0-9.,]+\. I'll check it once more before paying\.$`, approved["say"])

	var d string
	withSession(t, func(s *dealSession) {
		journal, err := s.v1DealJournal(t.Context(), h.dealID)
		require.NoError(t, err)
		d = checkDigest(t, journal)
	})
	stdout, err := invoke(t, "", sentArgs(h, d)...)
	require.Error(t, err, stdout)
	assert.Contains(t, stdout, `"say":"I haven't paid. My last check before paying found something the card didn't show you. Here's the updated card."`)
	assert.NotContains(t, strings.SplitN(stdout, `"say":`, 2)[1], "stand")
	noSideEffect(t, h, d)
}
