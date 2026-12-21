// SPDX-License-Identifier: BSD-3-Clause
package emitter

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/stretchr/testify/require"
)

var packedBlock = regexp.MustCompile(`(<script type="application/x-aac-bundle-deflate">)([^<]*)(</script>)`)

// A packed page extracts to exactly the bytes the unpacked page of the same
// bundle extracts to: the sealed JSON is unchanged, only its embedding differs.
func TestPackedPageExtractsToTheSameBundleAsTheUnpackedPage(t *testing.T) {
	bundle := loadWeekBundle(t)
	plain, err := EmitEvidenceGraphHTMLWithOptions(bundle, []byte("/*IIFE_MARKER*/"), Options{})
	require.NoError(t, err)
	packed, err := EmitEvidenceGraphHTMLWithOptions(bundle, []byte("/*IIFE_MARKER*/"), Options{Pack: true})
	require.NoError(t, err)
	want, err := ExtractBundle([]byte(plain))
	require.NoError(t, err)
	got, err := ExtractBundle([]byte(packed))
	require.NoError(t, err)
	require.JSONEq(t, string(want), string(got))
	// The packed block holds the JCS bytes the bundle seals as, unescaped; the unpacked
	// page carries them with the HTML-script escapes a JSON parser reads back.
	jcs, err := canonical.JCS(bundle)
	require.NoError(t, err)
	require.True(t, bytes.Equal(jcs, got), "the packed block is not the bundle's JCS bytes")
	require.Less(t, len(packed), len(plain), "the packed page is smaller")
	require.NotContains(t, packed, `type="application/json"`)
	require.NotContains(t, packed, bundleLoaderBody, "a packed page has the packed loader only")
}

// The packed page is the shell with the packed block, the packed loader and a
// bootstrap that waits for the inflated bundle (testdata/expected-packed.html,
// its block replaced by a marker: the deflate bytes are the compressor's, the
// block is checked to inflate to the bundle instead).
func TestPackedPageMatchesTheGolden(t *testing.T) {
	// The golden does not move with the runtime's stylesheets (scripts/regen-goldens.sh
	// rewrites the style hash list, not this file): the page is emitted over a fixed list.
	saved := runtimeStyleHashes
	runtimeStyleHashes = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= .fixed\n"
	t.Cleanup(func() { runtimeStyleHashes = saved })
	bundle := loadWeekBundle(t)
	packed, err := EmitEvidenceGraphHTMLWithOptions(bundle, []byte("/*IIFE_MARKER*/"), Options{Pack: true})
	require.NoError(t, err)
	match := packedBlock.FindStringSubmatch(packed)
	require.Len(t, match, 4)
	inflated, err := ExtractBundle([]byte(packed))
	require.NoError(t, err)
	plain, err := EmitEvidenceGraphHTMLWithOptions(bundle, []byte("/*IIFE_MARKER*/"), Options{})
	require.NoError(t, err)
	plainBundle, err := ExtractBundle([]byte(plain))
	require.NoError(t, err)
	require.JSONEq(t, string(plainBundle), string(inflated))
	masked := packedBlock.ReplaceAllString(packed, "${1}__PACKED_BLOCK__${3}")
	// The CSP hashes the packed bootstrap and loader, not the block (it is data).
	if os.Getenv("UPDATE_EMITTER_GOLDENS") != "" {
		require.NoError(t, os.WriteFile("testdata/expected-packed.html", []byte(masked), 0o600))
	}
	golden, err := os.ReadFile("testdata/expected-packed.html")
	require.NoError(t, err)
	require.True(t, string(golden) == masked, "the packed page differs from testdata/expected-packed.html")
}

func TestPackedPageCSPHashesItsInlineScripts(t *testing.T) {
	packed, err := EmitEvidenceGraphHTMLWithOptions(loadWeekBundle(t), []byte("/*IIFE_MARKER*/"), Options{Pack: true})
	require.NoError(t, err)
	policy := policyOf(t, packed)
	scripts := []string{}
	for _, match := range inlineScript.FindAllStringSubmatch(packed, -1) {
		scripts = append(scripts, sourceOf(match[1]))
	}
	require.Len(t, scripts, 3, "the packed loader, the runtime and the bootstrap")
	require.Equal(t, scripts, policy["script-src"])
	require.Contains(t, policy["script-src"], sourceOf(packedLoaderBody))
}

func packedPageWith(t *testing.T, block string) []byte {
	t.Helper()
	packed, err := EmitEvidenceGraphHTMLWithOptions(loadWeekBundle(t), []byte("/*IIFE_MARKER*/"), Options{Pack: true})
	require.NoError(t, err)
	return []byte(packedBlock.ReplaceAllString(packed, "${1}"+block+"${3}"))
}

func deflated(t *testing.T, data []byte, trailing []byte) string {
	t.Helper()
	var buffer bytes.Buffer
	writer, err := flate.NewWriter(&buffer, flate.BestCompression)
	require.NoError(t, err)
	_, err = writer.Write(data)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	buffer.Write(trailing)
	return base64.StdEncoding.EncodeToString(buffer.Bytes())
}

// A packed block that cannot be read fails closed: no bundle comes back.
func TestExtractBundleRefusesAPackedBlockThatCannotBeRead(t *testing.T) {
	for name, block := range map[string]string{
		"not base64":       "@@@@",
		"empty":            "",
		"corrupt stream":   base64.StdEncoding.EncodeToString([]byte("not a deflate stream at all")),
		"truncated":        deflated(t, []byte(`{"a":"`+strings.Repeat("x", 4000)+`"}`), nil)[:40],
		"trailing bytes":   deflated(t, []byte(`{"a":1}`), []byte("junk")),
		"not JSON":         deflated(t, []byte("plain text"), nil),
		"not UTF-8":        deflated(t, []byte{'{', '"', 'a', '"', ':', '"', 0xff, '"', '}'}, nil),
		"over the bound":   deflated(t, append([]byte(`{"a":"`), append(bytes.Repeat([]byte("x"), MaxPackedBundleBytes), []byte(`"}`)...)...), nil),
		"base64 with tail": deflated(t, []byte(`{"a":1}`), nil) + "!",
		"byte order mark":  deflated(t, append([]byte("\xef\xbb\xbf"), []byte(`{"a":1}`)...), nil),
		"text over bound":  strings.Repeat("A", 2*MaxPackedBundleBytes+4),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ExtractBundle(packedPageWith(t, block))
			require.ErrorIs(t, err, ErrNoBundle)
		})
	}
	good, err := ExtractBundle(packedPageWith(t, deflated(t, []byte(`{"a":1}`), nil)))
	require.NoError(t, err)
	require.Equal(t, `{"a":1}`, string(good))
}

// A packed loader with no packed data element before it reads no bundle.
func TestExtractBundleRefusesAPackedLoaderWithoutItsBlock(t *testing.T) {
	page := packedPageWith(t, "AAAA")
	page = bytes.Replace(page, []byte(`type="application/x-aac-bundle-deflate"`), []byte(`type="application/json"`), 1)
	_, err := ExtractBundle(page)
	require.ErrorIs(t, err, ErrNoBundle)
}

func TestPackIsForHTMLPagesOnly(t *testing.T) {
	_, err := BuildEmbeddedHTML(loadWeekBundle(t), []byte("/*IIFE_MARKER*/"), OfflineOptions{Audience: "*", Pack: true})
	require.ErrorContains(t, err, "not packed")
	_, err = BuildPresentationFragment(loadWeekBundle(t), []byte("/*IIFE_MARKER*/"), FragmentOptions{OfflineOptions: OfflineOptions{Audience: "*", Pack: true}})
	require.ErrorContains(t, err, "not packed")
	html, err := BuildOfflineHTML(loadWeekBundle(t), []byte("/*IIFE_MARKER*/"), OfflineOptions{Audience: "*", Pack: true})
	require.NoError(t, err)
	require.Contains(t, html, "application/x-aac-bundle-deflate")
}

// A page with two loaders, or a packed loader beside another, is read one way
// by the browser and could be read another by this: it is refused.
func TestExtractBundleRefusesMoreThanOneLoader(t *testing.T) {
	page := string(packedPageWith(t, deflated(t, []byte(`{"a":1}`), nil)))
	twice := strings.Replace(page, "</body>", `<script type="application/x-aac-bundle-deflate">`+deflated(t, []byte(`{"b":2}`), nil)+`</script><script>`+packedLoaderBody+`</script></body>`, 1)
	_, err := ExtractBundle([]byte(twice))
	require.ErrorContains(t, err, "more than one bundle loader")
	mixed := strings.Replace(page, "</body>", `<script type="application/json">{"b":2}</script><script>`+bundleLoaderBody+`</script></body>`, 1)
	_, err = ExtractBundle([]byte(mixed))
	require.ErrorContains(t, err, "more than one bundle loader")
}

// The wrapper puts the caller's bootstrap on its own lines, so one that ends in
// a line comment cannot swallow the closing of the wrapper.
func TestPackedBootstrapMayEndInALineComment(t *testing.T) {
	packed, err := EmitEvidenceGraphHTMLWithOptions(loadWeekBundle(t), []byte("/*IIFE_MARKER*/"), Options{Pack: true, Bootstrap: "render(window.__BUNDLE__); // done"})
	require.NoError(t, err)
	require.Contains(t, packed, "render(window.__BUNDLE__); // done\n}, function () {")
}

// A bundle the readers would refuse (over the bound) is not written as a page.
func TestPackRefusesABundleOverTheBound(t *testing.T) {
	bundle := map[string]interface{}{"payload": strings.Repeat("x", MaxPackedBundleBytes)}
	_, err := EmitEvidenceGraphHTMLWithOptions(bundle, nil, Options{Pack: true})
	require.ErrorContains(t, err, "over the")
}

// A packed bootstrap may declare any name, `bundle` included, and the data element's type is
// matched exactly, as the browser loader matches it.
func TestPackedBootstrapMayDeclareBundleAndTheTypeIsExact(t *testing.T) {
	packed, err := EmitEvidenceGraphHTMLWithOptions(loadWeekBundle(t), []byte("/*IIFE_MARKER*/"), Options{Pack: true, Bootstrap: "const bundle = window.__BUNDLE__; const __aacPackedBundle = 1;"})
	require.NoError(t, err)
	require.Contains(t, packed, "window.__BUNDLE__ = arguments[0]; }).then(function () { const bundle")
	upper := strings.Replace(packed, `type="application/x-aac-bundle-deflate"`, `type="Application/X-AAC-Bundle-Deflate"`, 1)
	_, err = ExtractBundle([]byte(upper))
	require.ErrorIs(t, err, ErrNoBundle)
}
