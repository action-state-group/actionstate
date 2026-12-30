package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// TestSentCopyPagePrintsTheSendersTimes: a page capsulectl builds as a copy
// for someone else says so (trust.copy "shared", evidencebook#1156), so a
// recipient in another zone reads the same times the sender saw (UTC), while
// the holder's own copy keeps printing the reader's zone.
func TestSentCopyPagePrintsTheSendersTimes(t *testing.T) {
	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	usePluginVerify(t)
	dir := filepath.Join(presentationDir, "8-seller-buyer-copy")
	raw, err := os.ReadFile(filepath.Join(dir, "bundle.json"))
	require.NoError(t, err)
	bundle, err := cli.DecodeBundleJSON(raw)
	require.NoError(t, err)

	textAt := func(zone, path string) string {
		chrome := startHeadlessChromeIn(t, binary, zone)
		opened := chrome.open(t, "file://"+path, presentationViews[1])
		var got string
		opened.eval(t, `document.getElementById("app").textContent`, &got)
		return got
	}

	page, err := dealReportHTML(t.Context(), bundle, nil, nil, dealVerifyCommand(""), true)
	require.NoError(t, err)
	sent := filepath.Join(t.TempDir(), "sent.html")
	require.NoError(t, os.WriteFile(sent, []byte(page), 0o600))
	sentUTC, sentTokyo := textAt("UTC", sent), textAt("Asia/Tokyo", sent)
	require.NotEmpty(t, sentUTC)
	assert.Equal(t, sentUTC, sentTokyo, "a sent copy prints the same times in every reader's zone")

	// Guard: the holder's own copy does differ by zone, so the comparison above
	// can tell the two apart. The fixture above cannot serve: since the 0.52.0
	// viewer a counterparty's copy says UTC from its own audience, flag or not.
	dealFixture(t)
	own := filepath.Join(t.TempDir(), "own.html")
	dealRun(t, "report", "--deal", retailDeal(t), "--html", own)
	assert.NotEqual(t, textAt("UTC", own), textAt("Asia/Tokyo", own), "an own copy prints the reader's zone")
}

// A History is sent to someone else, so its page is told it is a shared copy
// too (no Chrome: the bootstrap is what carries it).
func TestSentHistoryPageIsToldItIsShared(t *testing.T) {
	usePluginVerify(t)
	_, h := historyStoreWithFiles(t)
	page, err := historyPageHTML(t.Context(), readHistory(t, h.picked), "capsulectl deal verify --bundle history.html")
	require.NoError(t, err)
	assert.Contains(t, page, `"trust":{"copy":"shared"}`)
}
