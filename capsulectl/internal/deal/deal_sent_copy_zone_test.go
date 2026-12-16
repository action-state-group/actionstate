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

	text := func(zone string, shared bool) string {
		page, err := dealReportHTML(t.Context(), bundle, nil, nil, dealVerifyCommand(""), shared)
		require.NoError(t, err)
		path := filepath.Join(t.TempDir(), "page.html")
		require.NoError(t, os.WriteFile(path, []byte(page), 0o600))
		chrome := startHeadlessChromeIn(t, binary, zone)
		opened := chrome.open(t, "file://"+path, presentationViews[1])
		var got string
		opened.eval(t, `document.getElementById("app").textContent`, &got)
		return got
	}

	sentUTC, sentTokyo := text("UTC", true), text("Asia/Tokyo", true)
	require.NotEmpty(t, sentUTC)
	assert.Equal(t, sentUTC, sentTokyo, "a sent copy prints the same times in every reader's zone")

	// Guard: without the flag the same page does differ by zone, so the
	// comparison above can tell the two apart.
	assert.NotEqual(t, text("UTC", false), text("Asia/Tokyo", false), "an own copy prints the reader's zone")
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
