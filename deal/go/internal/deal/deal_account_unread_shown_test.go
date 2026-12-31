package deal

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A text no account number could be read from is said as that: no ending is
// made of it, and it is not called another account than the one asked for.
func TestAnUnreadAccountIsNeverGivenAnEnding(t *testing.T) {
	unread := accountForm(make([]byte, 32), "12345678 or 87654321") + unreadAccountMark
	read := accountForm(make([]byte, 32), "12345678")
	assert.Equal(t, "not written as one account number", shortAccount(unread))
	assert.Regexp(t, `^ending [0-9]{4}$`, shortAccount(read))
	terms := func(v string) dealTerms { return dealTerms{Conditions: map[string]string{bankAccountCondition: v}} }
	state := dealState{intent: dealIntent{Asked: terms(read)}}
	proposed := terms(unread)
	r := evaluateDeal(state, dealSnapshot{Action: "commit", Terms: &proposed})
	var texts []string
	for _, d := range r.Differences {
		texts = append(texts, d.Text)
		assert.NotContains(t, d.Text, "Not what you asked: bank account")
		assert.NotContains(t, d.Text, "4321")
	}
	assert.Contains(t, texts, askedAccountUnreadText)
	same := terms(unread)
	texts = nil
	twice := evaluateDeal(dealState{intent: dealIntent{Asked: same}}, dealSnapshot{Action: "commit", Terms: &proposed})
	assert.NotContains(t, fmt.Sprintf("%+v", twice.Asked), "conditions."+bankAccountCondition)
	for _, d := range twice.Differences {
		texts = append(texts, d.Text)
	}
	assert.Contains(t, texts, askedAccountUnreadText, "the same text twice is not compared either")

	// With no account asked for, the one proposed is the agent's pick.
	picked := evaluateDeal(dealState{intent: dealIntent{Asked: dealTerms{Item: "lamp"}}}, dealSnapshot{Action: "commit", Terms: &proposed})
	var values []string
	for _, p := range append(picked.Picked, picked.Unattributed...) {
		if p.Field == "conditions."+bankAccountCondition {
			values = append(values, p.Value)
		}
	}
	assert.Equal(t, []string{"not written as one account number"}, values)
}
