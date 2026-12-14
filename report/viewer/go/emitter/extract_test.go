// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// esc is a backslash: the JSON escape of "<" is written with it so the source
// holds no unicode-escape text.
const esc = "\\"

const (
	extractLoader = `<script>window.__BUNDLE__ = JSON.parse(document.currentScript.previousElementSibling.textContent);</script>`
	extractJSON   = `{"n":9007199254740993,"s":"a` + esc + `u003c/script` + esc + `u003e"}`
)

func TestExtractBundleCurrentShell(t *testing.T) {
	source := loadWeekBundle(t)
	page, err := EmitEvidenceGraphHTML(source, []byte("/*IIFE_MARKER*/"))
	require.NoError(t, err)
	got, err := ExtractBundle([]byte(page))
	require.NoError(t, err)
	var want, have interface{}
	wantRaw, err := json.Marshal(source)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(wantRaw, &want))
	require.NoError(t, json.Unmarshal(got, &have))
	require.Equal(t, want, have)
}

func TestExtractBundleKeepsTheBytes(t *testing.T) {
	page := "<!doctype html><div id=\"app\"></div>\n<script type=\"application/json\">" + extractJSON +
		"</script>\n<!-- prettier-ignore -->\n" + extractLoader + "\n<script>1</script>"
	got, err := ExtractBundle([]byte(page))
	require.NoError(t, err)
	require.Equal(t, extractJSON, string(got), "integer digits and escapes survive")
}

func TestExtractBundleReadsTheElementBeforeTheLoader(t *testing.T) {
	page := `<!doctype html><script type="application/json">{"decoy":true}</script>` +
		`<div></div><script type='application/json' id="b">` + extractJSON + `</script>` + extractLoader
	got, err := ExtractBundle([]byte(page))
	require.NoError(t, err)
	require.Equal(t, extractJSON, string(got))
}

func TestExtractBundleSkipsCommentsAndReadsTagsInAnyCase(t *testing.T) {
	decoy := `<!-- <script type="application/json">{"decoy":true}</script>` + extractLoader + ` -->`
	page := `<!DOCTYPE html>` + decoy + `<SCRIPT TYPE="application/json">` + extractJSON + `</SCRIPT>` +
		`<SCRIPT>window.__BUNDLE__ = JSON.parse(document.currentScript.previousElementSibling.textContent);</SCRIPT>`
	got, err := ExtractBundle([]byte(page))
	require.NoError(t, err)
	require.Equal(t, extractJSON, string(got))
}

func TestExtractBundleCommentOnlyPageHasNoBundle(t *testing.T) {
	for _, page := range []string{
		"<!doctype html><!-- <script>window.__BUNDLE__ = {\"a\":1};</script> -->",
		`<!doctype html><!-- <script type="application/json">{"a":1}</script>` + extractLoader + ` -->`,
	} {
		_, err := ExtractBundle([]byte(page))
		require.ErrorIs(t, err, ErrNoBundle)
	}
}

func TestExtractBundleEndsAtTheFirstCloseTagLikeABrowser(t *testing.T) {
	// An unescaped "</script>" inside the JSON ends the element, so what is
	// left is not JSON and the page is refused rather than read past it.
	page := `<!doctype html><script type="application/json">{"s":"</script>"}</script>` + extractLoader
	_, err := ExtractBundle([]byte(page))
	require.ErrorIs(t, err, ErrNoBundle)
}

func TestExtractBundleReturnsTheCarriedBytesWithTheirWhitespace(t *testing.T) {
	page := "<!doctype html><script type=\"application/json\"> \n" + extractJSON + "\t\n</script>" + extractLoader
	got, err := ExtractBundle([]byte(page))
	require.NoError(t, err)
	require.Equal(t, " \n"+extractJSON+"\t\n", string(got), "the text the page carries, not a trimmed copy")
	nbsp := "<!doctype html><script type=\"application/json\">\u00a0" + extractJSON + "</script>" + extractLoader
	_, err = ExtractBundle([]byte(nbsp))
	require.ErrorIs(t, err, ErrNoBundle, "a no-break space is not JSON whitespace, so JSON.parse refuses it too")
}

func TestExtractBundleReadsTheLoadersPreviousElementLikeABrowser(t *testing.T) {
	data := `<script type="application/json">` + extractJSON + `</script>`
	decoy := `<script type="application/json">{"decoy":true}</script>`
	cases := map[string]struct {
		page string
		ok   bool
	}{
		"element in between":        {"<!doctype html>" + data + "<div></div>" + extractLoader, false},
		"comment in between":        {"<!doctype html>" + data + "<!-- c -->" + extractLoader, true},
		"decoy inside an attribute": {"<!doctype html><div title='" + decoy + extractLoader + "'></div>" + data + extractLoader, true},
		"data-type is not type":     {"<!doctype html><script data-type=\"application/json\">" + extractJSON + "</script>" + extractLoader, false},
		"type with a suffix":        {"<!doctype html><script type=application/jsonx>" + extractJSON + "</script>" + extractLoader, false},
		"spaces around equals":      {"<!doctype html><script type = \"application/json\">" + extractJSON + "</script>" + extractLoader, true},
		"template decoy first":      {"<!doctype html><template>" + decoy + extractLoader + "</template>" + data + extractLoader, true},
		"math decoy first":          {"<!doctype html><math><script type=\"application/json\">{\"decoy\":true}</script><script>" + bundleLoaderBody + "</script></math>" + data + extractLoader, true},
		"nomodule loader first":     {"<!doctype html>" + decoy + "<script nomodule>" + bundleLoaderBody + "</script>" + data + extractLoader, true},
		"empty type loader":         {"<!doctype html>" + data + "<script type>" + bundleLoaderBody + "</script>", false},
		"foreignObject template":    {"<!doctype html><svg><foreignObject><template></template></foreignObject></svg>" + data + extractLoader, false},
		"type in another case":      {"<!doctype html><script type=\"Application/JSON\">" + extractJSON + "</script>" + extractLoader, true},
	}
	for name, c := range cases {
		got, err := ExtractBundle([]byte(c.page))
		if c.ok {
			require.NoError(t, err, name)
			require.Equal(t, extractJSON, string(got), name)
		} else {
			require.ErrorIs(t, err, ErrNoBundle, name)
		}
	}
}

func TestExtractBundleReadsCRLFAsTheParserDoes(t *testing.T) {
	page := "<!doctype html><script type=\"application/json\">\r\n" + extractJSON + "\r\n</script>" + extractLoader
	got, err := ExtractBundle([]byte(page))
	require.NoError(t, err)
	require.Equal(t, "\n"+extractJSON+"\n", string(got))
}

func TestExtractBundleBeforeZeroPointFour(t *testing.T) {
	page := "<!doctype html><script>window.__BUNDLE__ = " + extractJSON + ";</script><script>x</script>"
	got, err := ExtractBundle([]byte(page))
	require.NoError(t, err)
	require.Equal(t, extractJSON, string(got))
}

func TestExtractBundleRefuses(t *testing.T) {
	cases := map[string]string{
		"empty":                "",
		"not a page":           `{"a":1}`,
		"no bundle":            "<!doctype html><p>hi</p>",
		"loader but no data":   "<!doctype html>" + extractLoader,
		"not a JSON element":   `<!doctype html><script>{"a":1}</script>` + extractLoader,
		"text is not JSON":     `<!doctype html><script type="application/json">{nope</script>` + extractLoader,
		"old form unfinished":  "<!doctype html><script>window.__BUNDLE__ = {\"a\":1}",
		"old form not JSON":    "<!doctype html><script>window.__BUNDLE__ = nope;</script>",
		"embedded fragment":    `<div data-aac-embedded></div><script type="application/json">{"a":1}</script><script>(function(){})()</script>`,
		"element only no page": `<script type="application/json">{"a":1}</script>`,
	}
	for name, page := range cases {
		_, err := ExtractBundle([]byte(page))
		require.ErrorIs(t, err, ErrNoBundle, name)
	}
}

func TestExtractBundleRefusesBuiltFragment(t *testing.T) {
	built, err := BuildEmbeddedHTML(map[string]interface{}{"a": "b"}, []byte("/*IIFE*/"), OfflineOptions{Audience: "counterparty", Depth: "L1"})
	require.NoError(t, err)
	require.False(t, strings.HasPrefix(strings.TrimSpace(built.HTML), "<!"))
	_, err = ExtractBundle([]byte(built.HTML))
	require.ErrorIs(t, err, ErrNoBundle)
}
