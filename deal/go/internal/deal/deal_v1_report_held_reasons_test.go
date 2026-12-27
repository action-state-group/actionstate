// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The receipt page's "Paused for your answer" reasons state the person's
// per-order limit once, when the deal's own cap and a rule's per-order limit
// are the same number (actionstate#3680).
func TestTheHeldReasonsStateTheOverLimitOnce(t *testing.T) {
	w := cli.BuiltinWording()
	const overText = "Over your limit of $220.00 ($240.00)"
	const newSeller = "no earlier payment to this seller from this profile"
	perOrder := func(limit string) dealRulesFinding {
		return dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage(limit), Value: json.RawMessage("24000")}
	}
	weekly := dealRulesFinding{ID: "r05-spending-limits#7d", Check: "caps/5.1.0", Verdict: "fail", Reason: "over the limit you set", Limit: json.RawMessage("22000"), Value: json.RawMessage("24000")}
	other := dealRulesFinding{ID: "r06-new-merchant", Verdict: "fail", Reason: newSeller}
	reasons := func(capped bool, findings ...dealRulesFinding) []string {
		cap, amount := int64(22000), int64(24000)
		state := dealState{}
		state.intent.MaxTotalMinor = &cap
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount}
		ck := &dealCheckResult{Verdict: "pause", Rules: &dealRules{Status: "evaluated", Verdict: "escalate", Findings: findings}}
		if capped {
			ck.Differences = append(ck.Differences, dealDifference{Rule: "over_limit", Text: overText})
		}
		for _, f := range findings {
			ck.Differences = append(ck.Differences, dealDifference{Rule: "rules_escalate", Text: "Your rules ask for approval: " + f.ID})
		}
		return v1HeldReasons(w, ck, state, snap, nil)
	}

	// The order over the limit alone: the one reason, the rule's own words
	// for it restored by nothing.
	assert.Equal(t, []string{overText}, reasons(true, perOrder("22000")))
	// With another rule failing, as on the issue: once, and the rest stay.
	assert.Equal(t, []string{overText, newSeller}, reasons(true, other, perOrder("22000")))
	// A rule's limit that is another number, a limit over a period, and a
	// rule's limit where the deal states no difference of its own, are said.
	assert.Equal(t, []string{overText, "over your 200 per-order limit"}, reasons(true, perOrder("20000")))
	assert.Equal(t, []string{overText, "over your 220 7-day limit: 240 in 7 days with this order"}, reasons(true, weekly))
	assert.Equal(t, []string{"over your 220 per-order limit"}, reasons(false, perOrder("22000")))
}
