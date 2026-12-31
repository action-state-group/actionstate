package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A trail line that opens with a mark keeps it: its first letter is not its
// first byte.
func TestASkippedCheckLineKeepsItsMarkOnThePage(t *testing.T) {
	dealFixture(t)
	setDealClock(t, "2026-10-03T21:00:00Z")
	id := dealRun(t, "open", "--input", writeJSON(t, crossPartyBuyerOpen))["deal_id"].(string)
	payNow(t, id, 6000)
	page := filepath.Join(t.TempDir(), "receipt.html")
	dealRun(t, "report", "--deal", id, "--html", page)
	raw, err := os.ReadFile(page)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "⚠️ SKIPPED CHECK")
	assert.NotContains(t, string(raw), "\uFFFD\uFFFD\uFFFD")
}

// The first line a reader meets about an email checked with a supplied key
// says so (actionstate#4564).
func TestTheUpperEmailLineSaysTheKeyWasSupplied(t *testing.T) {
	compared := []comparedValue{{What: comparedCheckedTotal, Result: "match", Confirmed: "$64"}}
	lines := v1ConfirmationLines([]v1Confirmation{{SignedByShop: true, KeySupplied: true, Compared: compared}, {SignedByShop: true, Compared: compared}})
	require.Len(t, lines, 2)
	assert.Equal(t, "The shop's email (email 1 of 2): its total, $64, is the amount checked for this payment; the sender was checked with a key given in a file, not looked up, so the sender is not confirmed.", lines[0])
	assert.NotContains(t, lines[1], "a key given in a file")
}
