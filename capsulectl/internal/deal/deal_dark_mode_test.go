package deal

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// textContrastScript opens every <details> and lists each visible piece of
// text with its computed colour, the background painted behind it and the
// WCAG contrast between the two, with the page's own background.
const textContrastScript = `(() => {
  for (const d of document.querySelectorAll("details")) d.open = true;
  const rgba = (v) => {
    const m = v.match(/^rgba?\(([^)]+)\)$/);
    if (!m) throw new Error("unreadable colour " + v);
    const n = m[1].split(",").map(Number);
    return [n[0], n[1], n[2], n.length > 3 ? n[3] : 1];
  };
  const over = (top, under) => [0, 1, 2].map((i) => top[i] * top[3] + under[i] * (1 - top[3])).concat(1);
  const background = (el) => {
    if (!el) return [255, 255, 255, 1];
    const own = rgba(getComputedStyle(el).backgroundColor);
    return own[3] === 1 ? own : over(own, background(el.parentElement));
  };
  const luminance = (c) => {
    const [r, g, b] = c.slice(0, 3).map((v) => (v / 255 <= 0.04045 ? v / 255 / 12.92 : ((v / 255 + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const contrast = (a, b) => {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
  };
  const texts = [];
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = walk.nextNode(); node; node = walk.nextNode()) {
    const el = node.parentElement;
    const text = node.textContent.trim();
    if (!text || el.closest("script, style, template, noscript") || !el.checkVisibility({ visibilityProperty: true })) continue;
    const range = document.createRange();
    range.selectNodeContents(node);
    // Text kept for screen readers only is clipped to a pixel.
    const box = range.getBoundingClientRect();
    if (box.width <= 1 || box.height <= 1 || el.getBoundingClientRect().width <= 1) continue;
    const color = rgba(getComputedStyle(el).color);
    if (color[3] === 0) continue;
    const under = background(el);
    texts.push({ text, color: getComputedStyle(el).color, background: "rgb(" + under.slice(0, 3).map(Math.round).join(", ") + ")",
      contrast: contrast(over(color, under), under) });
  }
  return { page_luminance: luminance(background(document.body)), texts };
})()`

type textColour struct {
	Text       string  `json:"text"`
	Color      string  `json:"color"`
	Background string  `json:"background"`
	Contrast   float64 `json:"contrast"`
}

type textColours struct {
	PageLuminance float64      `json:"page_luminance"`
	Texts         []textColour `json:"texts"`
}

// An x-deal-v0 receipt page is readable in both colour schemes
// (evidencebook#1824). Under a dark preference every line a reader sees has at
// least WCAG AA body-text contrast (4.5:1) against what is painted behind it.
// The light page keeps the colours it had, and paper stays light whatever the
// reader prefers. Some of capsule-viewer's own light greys and status pills
// are below 4.5:1 (capsule-viewer#928), so in light only the lines the issue
// names are held to it.
func TestPresentationV0ReceiptColourSchemes(t *testing.T) {
	chrome := chromeOrSkip(t)
	dealFixture(t)
	id := openJetSki(t)
	dealRun(t, "check", "--deal", id, "--input", filepath.Join(jetSkiDemo, "06-check-pay.json"))
	dir := t.TempDir()
	own, shared := filepath.Join(dir, "own.html"), filepath.Join(dir, "shared.html")
	dealRun(t, "report", "--deal", id, "--html", own)
	dealRun(t, "report", "--deal", id, "--html", shared, "--share", "counterparty", "--to", "the shop")

	read := func(t *testing.T, page, scheme, media string) textColours {
		t.Helper()
		view := pageView{name: scheme + " " + media, width: 1280, height: 900, media: media, colorScheme: scheme}
		var got textColours
		chrome.open(t, "file://"+page, view).eval(t, textContrastScript, &got)
		require.NotEmpty(t, got.Texts)
		return got
	}
	readable := func(t *testing.T, x textColour) {
		t.Helper()
		assert.GreaterOrEqual(t, x.Contrast, 4.5, "%q: %s on %s", x.Text, x.Color, x.Background)
	}

	for name, page := range map[string]string{"own copy": own, "shared copy": shared} {
		t.Run(name+", dark", func(t *testing.T) {
			got := read(t, page, "dark", "")
			assert.Less(t, got.PageLuminance, 0.05, "the page background is dark")
			for _, x := range got.Texts {
				readable(t, x)
			}
		})
	}

	// The lines evidencebook#1824 found unreadable, each by its first text.
	named := []string{`^DEMO$`, `^Deal report`, `^Checked in this browser`, `^Deal$`, `^This receipt covers`, `^With$`, `^Not countersigned`}
	t.Run("light", func(t *testing.T) {
		got := read(t, own, "light", "")
		assert.Greater(t, got.PageLuminance, 0.9, "the page background is light")
		for _, line := range named {
			found, first := false, regexp.MustCompile(line)
			for _, x := range got.Texts {
				if first.MatchString(x.Text) {
					found = true
					assert.Equal(t, "rgb(32, 39, 46)", x.Color, x.Text)
					readable(t, x)
				}
			}
			assert.True(t, found, "the page shows a line matching %s", line)
		}
	})
	t.Run("print is the same under either preference", func(t *testing.T) {
		got := read(t, own, "dark", "print")
		assert.Greater(t, got.PageLuminance, 0.9, "paper is light")
		assert.Equal(t, read(t, own, "light", "print"), got)
	})
}
