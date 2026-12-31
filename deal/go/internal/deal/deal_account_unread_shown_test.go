package deal

import (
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
	for _, p := range append(r.Picked, r.Unattributed...) {
		assert.NotContains(t, p.Value, "ending")
	}
}
