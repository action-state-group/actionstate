package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestV1ReportPageSentCopyPrintsTheSendersTimes: a v1 receipt page of a copy made
// for someone else says so (trust.copy "shared"), so a reader in any zone sees
// the times the sender saw (UTC), while your own copy prints the reader's zone
// (evidencebook#3208).
func TestV1ReportPageSentCopyPrintsTheSendersTimes(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	dir := t.TempDir()
	own, shared, copied := filepath.Join(dir, "own.html"), filepath.Join(dir, "shared.html"), filepath.Join(dir, "copy.json")
	dealRun(t, "report", "--deal", h.dealID, "--html", own)
	dealRun(t, "report", "--deal", h.dealID, "--share", "counterparty", "--to", "Kettle Shop", "--bundle", copied)
	dealRun(t, "report", "--copy", copied, "--html", shared)

	const sharedOption = `trust: { copy: "shared" }`
	ownPage, err := os.ReadFile(own)
	require.NoError(t, err)
	sharedPage, err := os.ReadFile(shared)
	require.NoError(t, err)
	assert.Contains(t, string(sharedPage), sharedOption)
	assert.NotContains(t, string(ownPage), sharedOption)

	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	text := func(zone, file string) string {
		var got string
		startHeadlessChromeIn(t, binary, zone).open(t, "file://"+file, presentationViews[1]).
			eval(t, `document.getElementById("app").textContent`, &got)
		require.NotEmpty(t, got)
		return got
	}
	assert.Equal(t, text("UTC", shared), text("Asia/Tokyo", shared), "a sent copy prints the same times in every reader's zone")
	assert.NotEqual(t, text("UTC", own), text("Asia/Tokyo", own), "your own copy prints the reader's zone")
}
