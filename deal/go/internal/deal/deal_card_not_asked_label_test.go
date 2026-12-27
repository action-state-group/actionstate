package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// A condition is said by the wording's name for it, and by its field name's
// words where the wording has none (actionstate#3660).
func TestTheNotAskedCardNamesAConditionInWords(t *testing.T) {
	w := cli.BuiltinWording()
	said := func(name string) string {
		asked := dealTerms{Conditions: map[string]string{name: "90"}}
		got := dealTerms{Conditions: map[string]string{name: "88"}}
		r := dealCheckResult{Differences: []dealDifference{{Rule: "not_asked", Field: "conditions." + name}}}
		return notAskedWords(w, r, dealState{terms: got, intent: dealIntent{Asked: asked}}, dealSnapshot{Action: "pay"}, got)
	}
	assert.Equal(t, "it's not what you asked for (battery at least (%): you asked for 90, but this is 88)", said("battery_min_pct"))
	assert.Equal(t, "it's not what you asked for (screen size: you asked for 90, but this is 88)", said("screen_size"))
}
