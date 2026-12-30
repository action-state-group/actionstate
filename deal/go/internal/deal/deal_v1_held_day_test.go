package deal

import (
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// A held reason says a delivery time as its day, and the date's source only beside the date (actionstate#4442).
func TestHeldReasonsSayTheDeliveryDay(t *testing.T) {
	by := dealDifference{Rule: "agent_picked", Field: fieldDeliveryBy, Text: `I picked delivery by "2027-01-29T10:10:22Z", which you didn't name`}
	from := dealDifference{Rule: "agent_picked", Field: fieldDeliveryDateFrom, Text: `I picked delivery date from "agent", which you didn't name`}
	reasons := func(d ...dealDifference) []string {
		return v1HeldReasons(cli.BuiltinWording(), &dealCheckResult{Differences: d}, dealState{}, dealSnapshot{}, nil)
	}
	assert.Equal(t, []string{`I picked delivery by Jan 29, 2027 UTC, which you didn't name`}, reasons(by, from))
	assert.Equal(t, []string{from.Text}, reasons(from), "with no date line, the pause still has its reason")
	assert.Equal(t, `"2027-13-99T10:10:22Z" and "soon"`, heldDay(`"2027-13-99T10:10:22Z" and "soon"`))
}
