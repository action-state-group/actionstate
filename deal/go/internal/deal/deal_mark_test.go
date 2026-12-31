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
