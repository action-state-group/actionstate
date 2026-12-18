package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A bundle with two rounds (#81, PROFILE rule 7 and "Later bundles"): the
// deal closes pending, a first report is sealed, then a later outcome and
// close and a second report. The later bundle carries the first report's
// Capsule with its payload withheld; the page reads the latest round, and
// the earlier report shows neither as missing evidence nor as a refusal.
func TestPresentationReceiptReadsTheLatestRound(t *testing.T) {
	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	chrome := startHeadlessChrome(t, binary)
	inLogReports(t)
	dealFixture(t)
	id := retailDeal(t)
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, `{"status":"pending"}`))
	dir := t.TempDir()
	dealRun(t, "report", "--deal", id, "--bundle", filepath.Join(dir, "first.json"))
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, received))
	later := filepath.Join(dir, "later.json")
	dealRun(t, "report", "--deal", id, "--bundle", later)
	bundle := exactBundle(t, string(mustRead(t, later)))
	reports := 0
	for _, raw := range bundle["records"].([]any) {
		if r := raw.(map[string]any); r["action_id"] == "capsulectl-deal-report" {
			reports++
		}
	}
	require.Equal(t, 2, reports, "the later bundle carries both rounds' reports")

	page := filepath.Join(dir, "page.html")
	dealRun(t, "report", "--deal", id, "--html", page)
	got := readV0Page(t, chrome, page)
	require.Empty(t, got.Errors)
	assert.Equal(t, "capsuleviewer.receipt.unilateral/v0", got.Module)
	assert.NotContains(t, got.Text, " refused ", "the earlier report is not a refusal")
	assert.Contains(t, got.Text, "Where it standsClosed", "the latest round is closed")
	assert.NotContains(t, got.Text, "Open", "not the first round's open state")
}
