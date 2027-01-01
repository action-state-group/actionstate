package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The steps to get a countersignature are in the command's help (#4508).
func TestTheCountersignHelpGivesTheStepsToGetOne(t *testing.T) {
	long := dealCountersignCommand().Long
	for _, step := range []string{"--bundle bundle.json --withheld", "countersign request --service", "--window WINDOW", "deal countersign --deal DEAL_ID --bundle bundle.json", "--countersign-directory", "only when the person asks"} {
		assert.Contains(t, long, step)
	}
}
