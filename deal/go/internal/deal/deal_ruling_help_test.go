package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The help names a value for --decided-by, not a command (evidencebook#1391).
func TestRulingHelpNamesAValueForDecidedBy(t *testing.T) {
	dealFixture(t)
	out, err := invoke(t, "", "--profile", "deal", "deal", "ruling", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "--decided-by record-id")
	assert.NotContains(t, out, "--decided-by deal ruling check")
}

// `deal ruling check` only reads, so its failure says nothing about recording
// or paying; `deal check` still says it stopped before paying.
func TestAReadOnlyRulingCheckErrorDoesNotSpeakOfPaying(t *testing.T) {
	root := DealGroup()
	ruling, _, err := root.Find([]string{"ruling", "check"})
	require.NoError(t, err)
	require.Equal(t, "check", ruling.Name())
	assert.Equal(t, "other", dealErrorPhase(ruling))
	pay, _, err := root.Find([]string{"check"})
	require.NoError(t, err)
	assert.Equal(t, "before", dealErrorPhase(pay))
}
