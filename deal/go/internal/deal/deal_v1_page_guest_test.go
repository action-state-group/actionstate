package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --guest-run tells the receipt page of an x-deal-v1 deal that the run takes
// no dispute (evidencebook-skills#990). Without it the page is written as
// before. In a browser (CAPSULECTL_CHROME) the same records offer a dispute
// without the flag and neither offer nor announce one with it.
func TestV1ReportPageGuestRun(t *testing.T) {
	usePluginVerify(t)
	h := agreedBoth(t, paymentOffer)
	h.buyer.act(t)

	write := func(name string, extra ...string) (string, []byte) {
		file := filepath.Join(t.TempDir(), name)
		dealRun(t, append([]string{"report", "--deal", h.dealID, "--html", file}, extra...)...)
		page, err := os.ReadFile(file)
		require.NoError(t, err)
		return file, page
	}
	usual, usualPage := write("usual.html")
	guest, guestPage := write("guest.html", "--guest-run")
	_, offPage := write("off.html", "--guest-run=false")

	// The viewer's runtime names guestRun itself, so only this page's own
	// bootstrap is checked.
	const option = "guestRun: capsulectlDealPage.guest_run });"
	assert.NotContains(t, string(usualPage), option)
	assert.NotContains(t, string(pageBootstrapData(t, usualPage)), "guest_run")
	assert.NotContains(t, string(offPage), option)
	assert.NotContains(t, string(pageBootstrapData(t, offPage)), "guest_run")
	assert.Contains(t, string(guestPage), option)
	assert.Contains(t, string(pageBootstrapData(t, guestPage)), `"guest_run":true`)

	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		return
	}
	chrome := startHeadlessChrome(t, binary)
	read := func(file string) (got struct {
		Text      string `json:"text"`
		Problem   int    `json:"problem"`
		NoDispute int    `json:"noDispute"`
		Window    int    `json:"window"`
		Errors    []any  `json:"errors"`
	}) {
		chrome.open(t, "file://"+file, presentationViews[1]).eval(t, `(() => {
  const root = document.querySelector('[data-receipt-module="capsuleviewer.receipt.deal/v1"]');
  return {
    text: root.textContent,
    problem: root.querySelectorAll('[data-surface="problem"]').length,
    noDispute: root.querySelectorAll("[data-no-dispute]").length,
    window: root.querySelectorAll('[data-tile="challenge"]').length,
    errors: window.__renderErrors || [],
  };
})()`, &got)
		assert.Empty(t, got.Errors)
		return got
	}
	got := read(usual)
	assert.Positive(t, got.Problem, got.Text)
	assert.Zero(t, got.NoDispute)
	assert.Equal(t, 1, got.Window, got.Text)
	assert.Contains(t, got.Text, "Dispute a term")

	got = read(guest)
	assert.Zero(t, got.Problem, got.Text)
	assert.Zero(t, got.Window, got.Text)
	assert.Equal(t, 1, got.NoDispute)
	assert.Contains(t, got.Text, "You cannot dispute a deal in the guest run.")
	for _, offer := range []string{"raise a problem", "Raise a problem", "Dispute a term", "can dispute until", "can challenge until"} {
		assert.NotContains(t, got.Text, offer)
	}
}

// --guest-run goes with an x-deal-v1 --html page only.
func TestAV1ReportGuestRunRefusals(t *testing.T) {
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	for _, args := range [][]string{
		{"report", "--deal", h.dealID, "--guest-run"},
		{"report", "--deal", h.dealID, "--guest-run=false"},
		{"report", "--deal", h.dealID, "--guest-run", "--bundle", filepath.Join(t.TempDir(), "b.json")},
	} {
		assert.Contains(t, v1Err(t, args...), "--guest-run says what your --html page offers", args)
	}
}

// An x-deal-v0 deal's page has no guest form: the flag is refused, not
// ignored.
func TestAV0ReportRefusesGuestRun(t *testing.T) {
	dealFixture(t)
	id := openJetSki(t)
	file := filepath.Join(t.TempDir(), "receipt.html")
	err := dealRunErr(t, "report", "--deal", id, "--html", file, "--guest-run")
	require.ErrorContains(t, err, "names no x-deal-v1 deal")
	assert.NoFileExists(t, file)
}
