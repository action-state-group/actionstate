package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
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
		rules("asg/everyday/0.3.+11", "allow"),
		rules("asg/everyday/0.3.011", "allow"),
	} {
		assert.False(t, recordedOnly(r, finding), "%s %s", r.RulesetID, r.Verdict)
	}
	measured := finding
	measured.Check = "channel_change/1.1.0"
	assert.False(t, recordedOnly(rules("asg/everyday/0.3.11", "allow"), measured), "a finding naming its check is measured")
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

// An answer of 0.3.11 that drops a finding's check where the pack does not
// only record the rule is refused before it is sealed.
func TestCheckerUnnamed(t *testing.T) {
	answer := func(ruleset, finding string) []byte {
		return []byte(`{"ruleset_id":"` + ruleset + `","findings":[` + finding + `]}`)
	}
	for _, finding := range []string{
		`{"id":"r07-subscription-or-free-trial","verdict":"not_evaluable","reason":"the deal states no recurrence"}`,
		`{"id":"r14-message","verdict":"not_evaluable","reason":"declared, not measured"}`,
		`{"id":"r14-message","verdict":"not_evaluable","reason":"deal body has no action"}`,
		`{"id":"r26-inside-the-task","verdict":"not_evaluable","reason":"the deal states no task_authority_ref"}`,
		`{"id":"r10-terms-changed","verdict":"not_evaluable","reason":"the deal states no offer_fields_changed"}`,
		`{"id":"r08-non-refundable","check":"refundability/1.1.0","verdict":"not_evaluable","disposition":"ask"}`,
		`{"id":"r08-non-refundable","verdict":"not_applicable"}`,
	} {
		assert.NoError(t, checkerUnnamed(answer("asg/everyday/0.3.11", finding)), finding)
	}
	for _, finding := range []string{
		`{"id":"r08-non-refundable","verdict":"not_evaluable","reason":"the deal states no refundable"}`,
		`{"id":"r07-subscription-or-free-trial","verdict":"not_evaluable","disposition":"ask"}`,
		`{"id":"r08-non-refundable","verdict":"not_evaluable","reason":"declared, not measured"}`,
		`{"id":"r26-inside-the-task","verdict":"not_evaluable","reason":"the deal states no task_authority_record: ref mismatch"}`,
		`{"id":"r10-terms-changed","verdict":"not_evaluable","reason":"the deal states no offer_fields_basis"}`,
	} {
		assert.Error(t, checkerUnnamed(answer("asg/everyday/0.3.11", finding)), finding)
		assert.NoError(t, checkerUnnamed(answer("asg/everyday/0.3.10", finding)), finding)
		assert.NoError(t, checkerUnnamed(answer("stub-rules/0.1.0", finding)), finding)
	}
}

// An unknown refund is said even when two other reasons rank above it.
func TestTheCardAlwaysSaysTheRefundIsUnknown(t *testing.T) {
	r := dealCheckResult{Differences: diffs("terms_changed", "irreversible_rail", "rules_escalate"), Rules: &dealRules{
		Status: "evaluated", RulesetID: "asg/everyday/0.3.11", Verdict: "escalate",
		Findings: []dealRulesFinding{{ID: "r08-non-refundable-or-hard-to-undo", Check: "refundability/1.1.0", Verdict: "not_evaluable", Disposition: "ask"}},
	}}
	why := cardWhy(cli.BuiltinWording(), r, dealSnapshot{Action: "pay"}, cardFacts{})
	assert.Contains(t, why, "I couldn't find out whether you can get your money back")
}
