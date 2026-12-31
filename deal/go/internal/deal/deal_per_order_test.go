// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// perOrderBuyer is a buyer on a $60 order under the deal's own per-order limit
// (own, 0 for the $200 it was opened with) and the rules' (pack, 0 for none).
func perOrderBuyer(t *testing.T, own, pack int) *handshakeV1 {
	t.Helper()
	h := everydayBuyer(t)
	if own != 0 {
		dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, fmt.Sprintf(`{"verbatim":"at most that","max_total_minor":%d}`, own)))
	}
	if pack != 0 {
		pinEverydayLimits(t, pack, 1000000)
	}
	return h
}

// One limit, owner and total are chosen whichever limits there are, however
// the earlier payment ended, and whether the order or the payments together
// are over (actionstate#4386).
func TestThePerOrderLimitThatBindsIsSaidWithItsOwnerAndTotal(t *testing.T) {
	sentAs := map[string]string{
		"":        "I already sent $20 on this deal, and it isn't confirmed yet. ",
		"settled": "You've already paid $20 on this deal. ",
		"failed":  "A payment of $20 on this deal was recorded as failed, but the money may still have gone out, so it counts. ",
	}
	for _, c := range []struct {
		limits    string
		own, pack int
		binds     string
		together  bool
	}{
		// The order is over, what was sent and this payment are not.
		{"own", 4000, 0, "$40", false},
		{"pack", 0, 5000, "$50", false},
		{"both", 4000, 5000, "$40", false},
		// The order is at the limit, the payments together a cent over it.
		{"own", 6000, 0, "$60", true},
		{"pack", 0, 6000, "$60", true},
		{"both", 7000, 6000, "$60", true},
	} {
		for status, sent := range sentAs {
			t.Run(fmt.Sprintf("%s_together=%t_%s", c.limits, c.together, status), func(t *testing.T) {
				h := perOrderBuyer(t, c.own, c.pack)
				first, next := 1000, 1000
				if c.together {
					first, next = 2000, 4001
				}
				deposit := orderPayCheck(t, h.dealID, first, "f7")
				payOn(t, h.dealID, deposit)
				if status != "" {
					settleAs(t, h.dealID, deposit, status)
				}
				check := orderPayCheck(t, h.dealID, next, "f8")
				require.Equal(t, "pause", check["verdict"], "%v", check)
				card := check["card"].(string)
				limit := "your " + c.binds + " per-order limit"
				if c.together {
					assert.Contains(t, card, sent+"With this payment it comes to $60.01, over "+limit+".")
					assert.Contains(t, card, "$60.01 in total on this deal, over "+limit)
					assert.NotContains(t, card, "An earlier payment of")
				} else {
					// The deal's own limit over the order alone is said by the
					// check as before; a rules limit the payment passes by
					// this sentence.
					said := "he whole order is $60, over "
					if c.pack == 0 {
						said = "t's over "
					}
					assert.Contains(t, card, said+limit)
					assert.NotContains(t, card, "in total on this deal")
					assert.NotContains(t, card, "With this payment")
					// The warning of a failed payment is not swallowed.
					assert.Equal(t, status == "failed", strings.Contains(card, "An earlier payment of"), card)
				}
				payOn(t, h.dealID, check) // the person's yes passes the send
			})
		}
	}
}

// A note after the check that narrows the deal's own limit holds the send.
func TestAnOwnLimitNarrowedAfterTheCheckHoldsTheSend(t *testing.T) {
	for name, c := range map[string]struct {
		deposit int
		want    string
	}{
		"together": {4000, "With this payment it comes to $70, over your $60 per-order limit."},
		"order":    {0, "the whole order is $60, over your $50 per-order limit"},
	} {
		t.Run(name, func(t *testing.T) {
			h := perOrderBuyer(t, 8000, 0)
			amount, narrowed := 3000, 6000
			if c.deposit != 0 {
				payOn(t, h.dealID, orderPayCheck(t, h.dealID, c.deposit, "a9"))
			} else {
				amount, narrowed = 1000, 5000
			}
			check := orderPayCheck(t, h.dealID, amount, "b9")
			assert.Empty(t, overLimit(check))
			sayYes(t, h.dealID, check)
			dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, fmt.Sprintf(`{"verbatim":"less than that","max_total_minor":%d}`, narrowed)))
			err := v1Err(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
			assert.Contains(t, err, c.want)
			assert.Contains(t, err, "Nothing was sent")
		})
	}
}

// Rules with a per-order limit pinned after a check that had none are read
// against the order at the send.
func TestARulesLimitAddedAfterTheCheckIsReadAtTheSend(t *testing.T) {
	h := perOrderBuyer(t, 0, 0)
	check := orderPayCheck(t, h.dealID, 1000, "c9")
	sayYes(t, h.dealID, check)
	pinEverydayLimits(t, 5000, 1000000)
	err := v1Err(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, err, "the whole order is $60, over your $50 per-order limit")
}

// A payment approved although it is over the rules' limit all by itself was
// not approved against a lower one: it asks again.
func TestAYesToAPaymentOverTheLimitDoesNotCoverALowerLimit(t *testing.T) {
	h := perOrderBuyer(t, 0, 5000)
	check := orderPayCheck(t, h.dealID, 6000, "d9")
	require.Equal(t, "pause", check["verdict"], "%v", check)
	sayYes(t, h.dealID, check)
	pinEverydayLimits(t, 4000, 1000000)
	err := v1Err(t, "settle", "--deal", h.dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
	assert.Contains(t, err, "the whole order is $60, over your $40 per-order limit")
	assert.Contains(t, err, "Nothing was sent")

	again := orderPayCheck(t, h.dealID, 6000, "d9")
	require.Equal(t, "pause", again["verdict"], "%v", again)
	assert.Contains(t, again["card"], "your $40 per-order limit")
	payOn(t, h.dealID, again) // the fresh yes passes the send
}
