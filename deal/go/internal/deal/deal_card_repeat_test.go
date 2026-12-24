package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// The repeat line takes neither of the card's two places (evidencebook#2726):
// a card shows the reasons it would show without it, and the repeat line too.
func TestTheRepeatLineTakesNeitherOfTheTwoPlaces(t *testing.T) {
	const repeat = "another deal went through recently, and I can't tell if this is the same thing again"
	w := cli.BuiltinWording()
	pay := dealSnapshot{Action: "pay"}
	rules := &dealRules{Findings: []dealRulesFinding{{Check: "dedupe/x", Verdict: "fail", Reason: "the act matches one already taken in another deal recently"}}}
	for _, tc := range []struct {
		name  string
		diffs []string
		want  []string
	}{
		{"a reason, the repeat and the pick", []string{"under_floor", "rules_escalate", ruleAgentPicked},
			[]string{"it's below the lowest price you'll take, $5", repeat, "I picked 200 badges, which you didn't name", "your rules ask for your OK on this"}},
		{"two reasons above the repeat", []string{"payee_or_contact_changed", "under_floor", "rules_escalate"},
			[]string{"the payee or contact changed since you first talked", "it's below the lowest price you'll take, $5", repeat, "your rules ask for your OK on this"}},
		{"the rules' own reason stays", []string{"rules_escalate"}, []string{repeat, "your rules ask for your OK on this"}},
		{"a refusal shows no repeat line", []string{"rules_deny", "rules_escalate"}, []string{"your rules don't allow this"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := cardFacts{floor: "$5", picked: "200 badges"}
			got := cardWhy(w, dealCheckResult{Differences: diffs(tc.diffs...), Rules: rules}, pay, f)
			assert.Equal(t, tc.want, got)
		})
	}
	four := diffs("payee_or_contact_changed", "under_floor", "not_asked", "off_platform_early")
	assert.Len(t, cardWhy(w, dealCheckResult{Differences: four}, pay, cardFacts{floor: "$5"}), 2, "no repeat: still two")
}
