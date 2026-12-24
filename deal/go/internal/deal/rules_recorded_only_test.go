package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// From asg/everyday/0.3.11 an unevaluated rule with no disposition is only
// recorded: it holds nothing and is no reason on the card (actionstate#2875).
// Older packs and other rulesets keep holding on it, and an overall
// not_evaluable holds whatever its findings say.
func TestRecordedOnly(t *testing.T) {
	finding := dealRulesFinding{ID: "r21-unexpected-channel-change", Verdict: "not_evaluable"}
	rules := func(id, verdict string) *dealRules {
		return &dealRules{Status: "evaluated", RulesetID: id, Verdict: verdict, Findings: []dealRulesFinding{finding}}
	}
	assert.True(t, recordedOnly(rules("asg/everyday/0.3.11", "allow"), finding))
	assert.True(t, recordedOnly(rules("asg/everyday/0.3.12", "escalate"), finding))
	for _, r := range []*dealRules{
		rules("asg/everyday/0.3.10", "allow"),
		rules("asg/everyday/0.3.11", "not_evaluable"),
		rules("stub-rules/0.3.11", "allow"),
		rules("asg/everyday/0.4.0", "allow"),
	} {
		assert.False(t, recordedOnly(r, finding), "%s %s", r.RulesetID, r.Verdict)
	}
	asking := finding
	asking.Disposition = "ask"
	assert.False(t, recordedOnly(rules("asg/everyday/0.3.11", "escalate"), asking))

	assert.Empty(t, rulesDifferences(rules("asg/everyday/0.3.11", "allow")))
	assert.Len(t, rulesDifferences(rules("asg/everyday/0.3.10", "allow")), 1)
}

// The refund reason stands alone only when nothing else failed or went
// unchecked.
func TestRefundUnknown(t *testing.T) {
	refund := dealRulesFinding{ID: "r08-non-refundable-or-hard-to-undo", Check: "refundability/1.1.0", Verdict: "not_evaluable", Disposition: "ask"}
	check := func(findings ...dealRulesFinding) dealCheckResult {
		return dealCheckResult{Rules: &dealRules{Status: "evaluated", RulesetID: "asg/everyday/0.3.11", Verdict: "escalate", Findings: findings}}
	}
	recorded := dealRulesFinding{ID: "r21-unexpected-channel-change", Verdict: "not_evaluable"}
	assert.True(t, refundUnknownAlone(check(refund, recorded)))
	failing := check(refund, dealRulesFinding{ID: "r06-new-merchant", Verdict: "fail", Disposition: "ask"})
	assert.True(t, refundUnknown(failing))
	assert.False(t, refundUnknownAlone(failing))
	assert.False(t, refundUnknown(check(recorded)))
	assert.False(t, refundUnknown(dealCheckResult{}))
}
