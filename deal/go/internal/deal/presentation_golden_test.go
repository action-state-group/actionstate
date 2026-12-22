package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
	"github.com/action-state-group/actionstate/report/viewer/go/pageruntime"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The presentation goldens (testdata/presentation/, built by
// scripts/presentation-goldens/build-fixtures.sh): synthetic bundles of six
// kinds and the pages capsulectl emitted for them. Each later version of the
// viewer must reproduce what those pages show a reader -- the same
// verification state, the same views, the same evidence identifiers and the
// same words in the same order -- and none may overflow its viewport at
// 390px, 1280px or in print beyond what known-overflow.json records.
// Layout itself is not held.
//
// Every run re-emits each page from its bundle through the path capsulectl
// takes and checks the page gate's decision. With CAPSULECTL_CHROME set to a
// Chrome or Chromium binary, each page is also opened headless and its DOM
// compared with snapshot.json; with CAPSULECTL_PRESENTATION_PINNED=1 too
// (CI's pinned Chrome and fonts), its width in each view is held to
// known-overflow.json. CAPSULECTL_UPDATE_PRESENTATION_SNAPSHOTS=1
// rewrites the snapshots (only when a change to what a reader sees is meant);
// CAPSULECTL_UPDATE_PRESENTATION_PAGES=1 rewrites each page.html from its
// bundle through the same path (when a page's own script changed on purpose);
// CAPSULECTL_PRESENTATION_RENDERS=DIR also writes each view as a PNG (PDF
// for print) there.

// presentationDir is this plugin's own copy of the presentation fixtures and
// goldens, taken from capsule-cli's cli/testdata/presentation at the import
// (capsule-cli#326); the update modes rewrite it here.
const presentationDir = "../../../../plugin/go/testdata/presentation"

type presentationMeta struct {
	Kind     string `json:"kind"`
	Rerender string `json:"rerender"`
	Card     string `json:"card"`
	Page     string `json:"page"`
	Verify   string `json:"verify"`
	// Shared marks a page built as a sent copy (deal report --share), which
	// is told so (trust.copy, evidencebook#1156).
	Shared bool `json:"shared"`
}

// presentationSnapshot is what a reader is shown, read from the rendered
// DOM: never layout.
type presentationSnapshot struct {
	Verification struct {
		Verify    []string `json:"verify"`
		Verdict   []string `json:"verdict"`
		Sealed    []string `json:"sealed"`
		Unchecked []string `json:"unchecked"`
	} `json:"verification"`
	Views struct {
		Page    []string `json:"page"`
		Notice  []string `json:"notice"`
		Section []string `json:"section"`
	} `json:"views"`
	EvidenceIDs []string `json:"evidence_ids"`
	// Text is every text node outside script and style, whitespace
	// collapsed, in document order. It is compared as the sequence of its
	// words, so markup that only re-wraps the same words does not count as
	// a change.
	Text []string `json:"text"`
}

const snapshotScript = `(() => {
  const skip = new Set(["SCRIPT", "STYLE", "TEMPLATE", "NOSCRIPT"]);
  const hex = /\b[0-9a-f]{64}\b/g;
  const text = [], ids = new Set();
  const walk = (node) => {
    if (node.nodeType === Node.TEXT_NODE) {
      const s = node.nodeValue.replace(/\s+/g, " ").trim();
      if (s) { text.push(s); for (const m of s.matchAll(hex)) ids.add(m[0]); }
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE || skip.has(node.tagName)) return;
    for (const a of node.attributes) for (const m of a.value.matchAll(hex)) ids.add(m[0]);
    for (const child of node.childNodes) walk(child);
  };
  walk(document.body);
  const all = (name) => [...document.querySelectorAll("[" + name + "]")].map((e) => e.getAttribute(name));
  return {
    verification: { verify: all("data-verify"), verdict: all("data-verdict"), sealed: all("data-sealed"), unchecked: all("data-unchecked") },
    views: { page: all("data-page"), notice: all("data-notice"), section: all("data-section") },
    evidence_ids: [...ids].sort(),
    text,
  };
})()`

// overflowScript reports how wide the page is against its viewport, and the
// first elements that stick out past it.
const overflowScript = `(() => {
  const width = document.documentElement.clientWidth;
  const out = [];
  for (const e of document.querySelectorAll("body *")) {
    const r = e.getBoundingClientRect();
    if (r.width > 0 && r.right > width + 1) out.push(e.tagName.toLowerCase() + (e.className ? "." + String(e.className).split(" ")[0] : "") + " right=" + Math.round(r.right));
    if (out.length >= 5) break;
  }
  return { scroll_width: document.documentElement.scrollWidth, width, over: out };
})()`

func TestPresentationGoldens(t *testing.T) {
	entries, err := os.ReadDir(presentationDir)
	require.NoError(t, err)
	chromeBinary := os.Getenv("CAPSULECTL_CHROME")
	var chrome *headlessChrome
	if chromeBinary != "" {
		chrome = startHeadlessChrome(t, chromeBinary)
	}
	update := os.Getenv("CAPSULECTL_UPDATE_PRESENTATION_SNAPSHOTS") == "1"
	var baseline overflowBaseline
	readJSONFile(t, filepath.Join(presentationDir, "known-overflow.json"), &baseline)
	// Pinned: CI's Chrome and fonts, the environment known-overflow.json
	// was measured in. Only there are widths compared; elsewhere a
	// platform's own fonts move them, so they are logged.
	pinned := os.Getenv("CAPSULECTL_PRESENTATION_PINNED") == "1"
	if pinned {
		require.NotNil(t, chrome, "CAPSULECTL_PRESENTATION_PINNED needs CAPSULECTL_CHROME")
		product := chrome.version(t)
		require.Equal(t, baseline.Environment.Chrome, product[strings.LastIndex(product, "/")+1:],
			"the pinned Chrome (%s) is the one known-overflow.json was measured with", product)
	}
	measured := map[string]map[string]int{}
	defer func() {
		if chrome != nil {
			raw, _ := json.Marshal(measured)
			t.Logf("overflowing views measured (scroll width, px): %s", raw)
		}
	}()
	renders := os.Getenv("CAPSULECTL_PRESENTATION_RENDERS")
	seen := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		seen++
		dir := filepath.Join(presentationDir, entry.Name())
		t.Run(entry.Name(), func(t *testing.T) {
			var meta presentationMeta
			readJSONFile(t, filepath.Join(dir, "meta.json"), &meta)
			raw, err := os.ReadFile(filepath.Join(dir, "bundle.json"))
			require.NoError(t, err)
			bundle, err := cli.DecodeBundleJSON(raw)
			require.NoError(t, err)
			verdict, _ := dealBundleVerdict(bundle)
			require.Equal(t, meta.Verify, verdict, "verify --bundle's verdict on the fixture")
			require.Equal(t, "written", meta.Page, "every fixture has a page")

			page, err := rerenderPresentationPage(t, dir, meta, bundle)
			require.NoError(t, err, "the page gate must let this fixture's page through")
			// While the viewer this build carries is the one the fixture's page was
			// emitted with, re-emitting must give that page byte for byte:
			// the path re-emitted here is the one capsulectl took.
			pageFile := filepath.Join(dir, "page.html")
			if committed, err := os.ReadFile(pageFile); err == nil && os.Getenv("CAPSULECTL_UPDATE_PRESENTATION_PAGES") == "1" {
				if string(committed) != page {
					require.NoError(t, os.WriteFile(pageFile, []byte(page), 0o644))
					t.Logf("rewrote %s from its bundle", pageFile)
				}
			} else if err == nil && sameViewer(committed) {
				require.Equal(t, string(committed), page, "the re-emitted page differs from the one capsulectl emitted")
			}
			if chrome == nil {
				return
			}
			pagePath := filepath.Join(t.TempDir(), "page.html")
			require.NoError(t, os.WriteFile(pagePath, []byte(page), 0o600))
			url := "file://" + pagePath
			for _, view := range presentationViews {
				opened := chrome.open(t, url, view)
				var width struct {
					ScrollWidth int      `json:"scroll_width"`
					Width       int      `json:"width"`
					Over        []string `json:"over"`
				}
				opened.eval(t, overflowScript, &width)
				t.Logf("%s: %dpx wide in a %dpx viewport", view.name, width.ScrollWidth, width.Width)
				if width.ScrollWidth > width.Width {
					if measured[entry.Name()] == nil {
						measured[entry.Name()] = map[string]int{}
					}
					measured[entry.Name()][view.name] = width.ScrollWidth
				}
				if pinned {
					if problem := baseline.check(entry.Name(), view.name, width.ScrollWidth, width.Width); problem != "" {
						t.Errorf("%s: %s (%v)", view.name, problem, width.Over)
					}
				}
				if renders != "" {
					ext := ".png"
					if view.media == "print" {
						ext = ".pdf"
					}
					require.NoError(t, os.MkdirAll(renders, 0o755))
					opened.capture(t, view, filepath.Join(renders, entry.Name()+"-"+view.name+ext))
				}
				if view.name != "1280" {
					continue
				}
				var got presentationSnapshot
				opened.eval(t, snapshotScript, &got)
				snapshotPath := filepath.Join(dir, "snapshot.json")
				if update {
					writeSnapshotFile(t, snapshotPath, got)
					continue
				}
				var want presentationSnapshot
				readJSONFile(t, snapshotPath, &want)
				assert.Equal(t, want.Verification, got.Verification, "verification state")
				assert.Equal(t, want.Views, got.Views, "views")
				assert.Equal(t, want.EvidenceIDs, got.EvidenceIDs, "evidence identifiers")
				assertSameWords(t, want.Text, got.Text)
			}
		})
	}
	require.GreaterOrEqual(t, seen, 6, "the six presentation fixtures")
}

// rerenderPresentationPage emits the fixture's page from its bundle the way
// capsulectl does: disclose/bundle --html (the page gate, then capsule-viewer's
// runtime), deal report --html, or report build.
func rerenderPresentationPage(t *testing.T, dir string, meta presentationMeta, bundle map[string]interface{}) (string, error) {
	t.Helper()
	switch meta.Rerender {
	case "page":
		if err := dealCopyPageGate(bundle); err != nil {
			return "", err
		}
		return emitter.EmitEvidenceGraphHTML(bundle, pageruntime.IIFE)
	case "deal-report":
		usePluginVerify(t)
		return dealReportHTML(t.Context(), bundle, nil, nil, dealVerifyCommand(""), meta.Shared)
	case "report-build":
		// `book report build` is capsulectl-book's: its tests re-emit this
		// page and hold it to the committed one (TestReportBuildGoldens).
		// Here the committed page is what the browser checks measure.
		page, err := os.ReadFile(filepath.Join(dir, "page.html"))
		return string(page), err
	case "presentation-build":
		// The page as anyone renders it: no plugin, no profile.
		passIsolate(t)
		out := filepath.Join(t.TempDir(), "page.html")
		if _, err := invoke(t, "", "presentation", "build", "--bundle", filepath.Join(dir, "bundle.json"), "--out", out); err != nil {
			return "", err
		}
		page, err := os.ReadFile(out)
		return string(page), err
	}
	t.Fatalf("unknown rerender %q", meta.Rerender)
	return "", nil
}

// overflowBaseline is known-overflow.json: the views wider than their
// viewport when it was measured, in CI's pinned Chrome and fonts, and by
// how much.
type overflowBaseline struct {
	Environment struct {
		Chrome string `json:"chrome"`
	} `json:"environment"`
	TolerancePx int `json:"tolerance_px"`
	// Views maps fixture, then view, to its scroll width in px.
	Views map[string]map[string]int `json:"views"`
}

// check names what is wrong with one view's width, or returns "": a view
// that overflows and is not listed, a listed view now wider than recorded
// beyond the tolerance, or a listed view that no longer overflows (the
// list would go stale and could hide a later regression).
func (b overflowBaseline) check(fixture, view string, scrollWidth, width int) string {
	recorded, listed := b.Views[fixture][view]
	switch {
	case !listed && scrollWidth > width:
		return fmt.Sprintf("the page is %dpx wide in a %dpx viewport; it is not in known-overflow.json", scrollWidth, width)
	case listed && scrollWidth <= width:
		return fmt.Sprintf("the page no longer overflows (known-overflow.json records %dpx): remove it from the list", recorded)
	case listed && scrollWidth > recorded+b.TolerancePx:
		return fmt.Sprintf("the page is %dpx wide, worse than the %dpx known-overflow.json records (tolerance %dpx)", scrollWidth, recorded, b.TolerancePx)
	}
	return ""
}

func TestOverflowBaselineCheck(t *testing.T) {
	b := overflowBaseline{TolerancePx: 4, Views: map[string]map[string]int{"wide": {"390": 600}}}
	for _, c := range []struct {
		name, fixture string
		scrollWidth   int
		want          string
	}{
		{"an unlisted view that fits", "narrow", 390, ""},
		{"an unlisted view that overflows", "narrow", 391, "not in known-overflow.json"},
		{"a listed view as recorded", "wide", 600, ""},
		{"a listed view within the tolerance", "wide", 604, ""},
		{"a listed view that got better but still overflows", "wide", 500, ""},
		{"a listed view worse beyond the tolerance", "wide", 605, "worse than the 600px"},
		{"a listed view that no longer overflows", "wide", 390, "remove it from the list"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := b.check(c.fixture, "390", c.scrollWidth, 390)
			if c.want == "" {
				assert.Empty(t, got)
			} else {
				assert.Contains(t, got, c.want)
			}
		})
	}
}

// sameViewer: the page embeds the runtime this build carries, capsule-viewer's
// pageruntime, which every page capsulectl and this plugin emit now carries.
func sameViewer(page []byte) bool {
	return strings.Contains(string(page), string(pageruntime.IIFE))
}

// openedToday is what a page works out from the clock it is opened on
// ("Not part of the report, …: today is …"): it changes every day, so the
// goldens compare it as a placeholder.
var openedToday = regexp.MustCompile(`(worked out by this page when you opened it: )[^.]*\.( The expected close, [^,]+, [^,]+, has passed as of today\.)?|(this date has passed as of today, )[^.]*\.`)

// checkedNow is the time a report page says it checked the records, from the
// clock it is opened on ("Checked by this page Nov 29, 2026, 1:09 PM UTC:",
// capsule-viewer#612, or "Nov 30, 2026, 00:27 UTC:" since report pages print
// named UTC, #1170; the colon is its own text node since v0.30.0, so a space
// may come before it): it changes with every open, so the goldens compare it
// as a placeholder too.
var checkedNow = regexp.MustCompile(`(Checked by this page )[A-Z][a-z]{2} \d+, \d{4}, (?:\d+:\d{2} [AP]M|\d{2}:\d{2}) UTC( ?:)`)

// ranAt is the time a report page says its checks ran ("The checks ran on
// 2026-12-02T19:40:06Z.", capsule-viewer#770, 68438cd8, in v0.30.0): the clock
// of the page's own run, so the goldens compare it as a placeholder too. Since
// viewer 0.43.0 the line says named UTC ("The checks ran on Dec 20, 2026, 06:27
// UTC.", evidencebook#2200); both forms match, so the pin bump needs no
// change here.
var ranAt = regexp.MustCompile(`(The checks ran on )(?:\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z|[A-Z][a-z]{2} \d+, \d{4}, \d{2}:\d{2} UTC)`)

func assertSameWords(t *testing.T, want, got []string) {
	t.Helper()
	norm := func(text []string) []string {
		words := openedToday.ReplaceAllString(strings.Join(text, " "), "${1}${3}[today].")
		words = checkedNow.ReplaceAllString(words, "${1}[now]${2}")
		return strings.Fields(ranAt.ReplaceAllString(words, "${1}[now]"))
	}
	w, g := norm(want), norm(got)
	for i := 0; i < len(w) && i < len(g); i++ {
		if w[i] != g[i] {
			lo := max(0, i-12)
			t.Errorf("the page's text differs at word %d:\n want ...%s\n  got ...%s", i,
				strings.Join(w[lo:min(len(w), i+12)], " "), strings.Join(g[lo:min(len(g), i+12)], " "))
			return
		}
	}
	if len(w) != len(g) {
		t.Errorf("the page's text has %d words, want %d", len(g), len(w))
	}
}

func readJSONFile(t *testing.T, path string, out any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, out))
}

func writeSnapshotFile(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, append(raw, '\n'), 0o644))
}

// What a page works out from the day it is opened compares equal on any
// day, so a golden taken today still holds tomorrow.
func TestTheGoldensIgnoreTheDayAPageIsOpened(t *testing.T) {
	a := []string{"Not part of the report, worked out by this page when you opened it: today is Oct 21, 2026. The expected close, Oct 20, 2026, has passed as of today.", "x this date has passed as of today, Oct 21, 2026. y"}
	b := []string{"Not part of the report, worked out by this page when you opened it: today is Nov 3, 2026.", "x this date has passed as of today, Nov 3, 2026. y"}
	assertSameWords(t, a, b)
	assertSameWords(t, []string{"x Checked by this page Nov 29, 2026, 1:09 PM UTC: y"}, []string{"x Checked by this page Dec 1, 2026, 11:42 AM UTC: y"})
	assertSameWords(t, []string{"x Checked by this page Nov 29, 2026, 14:43 UTC: y"}, []string{"x Checked by this page Dec 1, 2026, 00:27 UTC: y"})
}

// TestRanAtAcceptsBothTimeForms: viewer 0.42.x prints the checks' time as raw
// ISO, 0.43.0 as named UTC (evidencebook#2200); the goldens must treat both as
// the same placeholder, and must not swallow other text.
func TestRanAtAcceptsBothTimeForms(t *testing.T) {
	for in, want := range map[string]string{
		"The checks ran on 2026-12-16T01:24:14Z.":    "The checks ran on [now].",
		"The checks ran on Dec 20, 2026, 06:27 UTC.": "The checks ran on [now].",
		"The checks ran on Dec 7, 2026, 06:27 UTC.":  "The checks ran on [now].",
		"The checks ran on yesterday.":               "The checks ran on yesterday.",
	} {
		assert.Equal(t, want, ranAt.ReplaceAllString(in, "${1}[now]"), in)
	}
}
