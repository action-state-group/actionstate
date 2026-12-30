package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The page of a record found later (actionstate#4326) on a phone and a desktop
// width, light and dark: every line at least 4.5:1 against what is behind it,
// no sideways scroll even for a long id and shop, nothing asked for outside
// the file. CAPSULECTL_KEEP_FOUND_PAGE names a directory to keep the
// screenshots in.
func TestPresentationFoundLaterPage(t *testing.T) {
	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	chrome := startHeadlessChrome(t, binary)
	keep := os.Getenv("CAPSULECTL_KEEP_FOUND_PAGE")

	purchase := testFoundRecord(foundSourceGoose, "action", "succeeded", "ceiling")
	unknown := testFoundRecord(foundSourceMuse, "approval", "unknown", "ceiling")
	unknown.MerchantDomain, unknown.AmountMinor, unknown.AmountKind, unknown.Currency = "", nil, "", ""
	listed := testFoundRecord(foundSourceGoose, "action", "failed", "listed")
	long := testFoundRecord(foundSourceMuse, "approval", "declined", "ceiling")
	long.SourceID = "lsr_0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	long.MerchantDomain = "a-very-long-shop-name-that-does-not-break-on-its-own-anywhere.stickers.example"

	for name, r := range map[string]foundRecord{"purchase": purchase, "unknown": unknown, "listed": listed, "long": long} {
		require.NoError(t, r.validate())
		html, err := foundPageHTML(r.card())
		require.NoError(t, err)
		file := filepath.Join(t.TempDir(), name+".html")
		require.NoError(t, os.WriteFile(file, html, 0o600))
		for _, view := range presentationViews[:2] {
			for _, scheme := range []string{"light", "dark"} {
				view.colorScheme = scheme
				p := chrome.load(t, "file://"+file, view)
				var errs []string
				p.eval(t, `window.__renderErrors || ["the error hook did not run"]`, &errs)
				assert.Empty(t, errs, "%s %s %s", name, view.name, scheme)
				assert.Empty(t, chrome.externalRequests(p.session))
				if keep != "" && name != "long" {
					p.capture(t, view, filepath.Join(keep, "found-"+name+"-"+view.name+"-"+scheme+".png"))
				}
				// This opens the details too.
				var colours textColours
				p.eval(t, textContrastScript, &colours)
				var seen []string
				for _, c := range colours.Texts {
					seen = append(seen, c.Text)
					assert.GreaterOrEqual(t, c.Contrast, 4.5, "%s %s %s: %q %s on %s", name, view.name, scheme, c.Text, c.Color, c.Background)
				}
				card := r.card()
				assert.Subset(t, seen, append(append([]string{card.Title}, card.Lines...), card.Details...), "%s %s %s: every line is visible", name, view.name, scheme)
				if scheme == "dark" {
					assert.Less(t, colours.PageLuminance, 0.1, "%s %s", name, view.name)
				} else {
					assert.Greater(t, colours.PageLuminance, 0.9, "%s %s", name, view.name)
				}
				var widths struct{ Scroll, Client int }
				p.eval(t, `({Scroll: document.documentElement.scrollWidth, Client: document.documentElement.clientWidth})`, &widths)
				assert.LessOrEqual(t, widths.Scroll, widths.Client, "%s %s %s: sideways scroll", name, view.name, scheme)
				assert.Equal(t, view.width, widths.Client, "%s %s", name, view.name)
			}
		}
	}
}
