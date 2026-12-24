package report

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/report/go/internal/drawndom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chromeFor is the browser EVIDENCEBOOK_CHROME names; unset, the test is
// skipped.
func chromeFor(t *testing.T) string {
	t.Helper()
	chrome := os.Getenv("EVIDENCEBOOK_CHROME")
	if chrome == "" {
		t.Skip("EVIDENCEBOOK_CHROME is not set; the page's times are read in headless Chrome")
	}
	return chrome
}

// pageDOMIn is the page's DOM once its verification has drawn, in a headless
// Chrome whose time zone is zone (TZ) and whose clock reads now when the page
// asks for the current time. The page prints the time it checked itself from
// that clock, so a fixed now makes the line the same in every run and on
// either side of UTC midnight.
func pageDOMIn(t *testing.T, html []byte, zone string, now time.Time) string {
	t.Helper()
	chrome := chromeFor(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, html, 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	page, err := drawndom.DOM(ctx, chrome, dir, zone, "file://"+file, now, 60*time.Second)
	require.NoError(t, err)
	// The browser really ran in zone: otherwise both runs could be UTC and
	// the comparison would prove nothing.
	loc, err := time.LoadLocation(zone)
	require.NoError(t, err)
	_, offset := now.In(loc).Zone()
	require.Equal(t, -offset/60, page.Offset, "the browser's offset from UTC in minutes, as getTimezoneOffset says it, in %s", zone)
	return page.HTML
}

// The wait returns only once the counts hold numbers, polling until the page
// writes them: this page fills its counts only on the wait's third look, so
// a single look would fail. The fixed clock reaches only a no-argument
// new Date().
func TestDrawnDOMWaitsForTheCounts(t *testing.T) {
	chrome := chromeFor(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, []byte(`<!doctype html><body>
<section data-core-counts data-passed=""></section>
<script>
const counts = document.querySelector("[data-core-counts]"), look = document.querySelector.bind(document);
let looks = 0;
document.querySelector = (selector) => {
  if (selector.startsWith("[data-core-counts]") && ++looks === 3) {
    const at = document.createElement("p");
    at.id = "clock";
    at.textContent = [new Date().toISOString(), new Date(0).toISOString(), Date.now() > 1e12, typeof Date(), new Date() instanceof Date, looks].join(" ");
    document.body.append(at);
    Object.assign(counts.dataset, { passed: "3", failed: "0", notChecked: "1" });
  }
  return look(selector);
};
</script></body>`), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	page, err := drawndom.DOM(ctx, chrome, dir, "Asia/Tokyo", "file://"+file, time.Date(2001, time.February, 3, 4, 5, 0, 0, time.UTC), 30*time.Second)
	require.NoError(t, err)
	assert.Contains(t, page.HTML, `data-passed="3" data-failed="0" data-not-checked="1"`)
	assert.Contains(t, page.HTML, `<p id="clock">2001-02-03T04:05:00.000Z 1970-01-01T00:00:00.000Z true string true 3</p>`)
	assert.Equal(t, -9*60, page.Offset, "Asia/Tokyo is nine hours ahead of UTC")
}

// A page that never draws its counts fails at the wait, naming the selector.
func TestDrawnDOMNamesTheSelectorWhenTheCountsNeverDraw(t *testing.T) {
	chrome := chromeFor(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, []byte(`<!doctype html><body><section data-core-counts data-passed="" data-failed="0" data-not-checked="0"></section></body>`), 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	_, err := drawndom.DOM(ctx, chrome, dir, "UTC", "file://"+file, time.Now(), 500*time.Millisecond)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "the page did not draw "+drawndom.Selector+" with numeric counts within 500ms")
}

var (
	// A data-time span not marked data-zone="utc" is one the runtime re-says
	// in the reader's zone after drawing.
	zonedSpan = regexp.MustCompile(`<[a-z]+[^>]*\bdata-time="\d{4}-[^>]*>`)
	utcSpan   = regexp.MustCompile(`\bdata-zone="utc"`)
	checkedAt = regexp.MustCompile(`Checked by this page \w+ \d+, \d{4}, \d\d:\d\d UTC ?:`)
	generated = regexp.MustCompile(`generated \w+ \d+, \d{4}, \d\d:\d\d UTC`)
)

// checkTime is the clock both browsers check the page at: a time when the
// UTC and Asia/Tokyo dates differ (Tokyo is on the next day), so a page that
// said its check time in the reader's zone would print another date and hour.
var checkTime = time.Date(2026, time.December, 4, 22, 47, 0, 0, time.UTC)

// A report page is made to send, so a reader in another zone reads the times
// the sender saw: named UTC, sealed or draft (evidencebook#1170, capsule-viewer
// receipt-presentation.md R6). The page's own times, the pack's generated time
// and the check time, print the same text in a UTC and an Asia/Tokyo browser,
// and any time span the page draws says data-zone="utc".
func TestReportPagePrintsNamedUTCInEveryReadersZone(t *testing.T) {
	for _, draft := range []bool{false, true} {
		name := map[bool]string{false: "sealed", true: "draft"}[draft]
		t.Run(name, func(t *testing.T) {
			page, err := Build(mustRead(t, settlementBundle), View{Card: "settlement", ContractReport: true, Draft: draft})
			require.NoError(t, err)
			assert.Equal(t, draft, page.Draft)

			utc, tokyo := pageDOMIn(t, page.HTML, "UTC", checkTime), pageDOMIn(t, page.HTML, "Asia/Tokyo", checkTime)
			flat := func(dom string) string { return strings.Join(strings.Fields(visibleText(dom)), " ") }
			assert.Regexp(t, generated, flat(tokyo), "the pack's time is named UTC")
			assert.Equal(t, "Checked by this page Dec 4, 2026, 22:47 UTC:", strings.ReplaceAll(checkedAt.FindString(flat(tokyo)), " :", ":"),
				"the check time is the browser's clock, named UTC")
			assert.Equal(t, flat(utc), flat(tokyo), "the same text, the check time's minute included, in a UTC and an Asia/Tokyo browser")
			for _, span := range zonedSpan.FindAllString(tokyo, -1) {
				assert.Regexp(t, utcSpan, span, "every time span is said in UTC")
			}
		})
	}
}
