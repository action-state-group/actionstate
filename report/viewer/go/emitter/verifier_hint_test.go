package emitter

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// bootstrapOptions parses the options object a page's bootstrap passes to
// renderEvidenceGraph, so a test reads the value the page's script would.
func bootstrapOptions(t *testing.T, page string) map[string]interface{} {
	t.Helper()
	const start = "undefined, "
	at := strings.Index(page, start)
	require.GreaterOrEqual(t, at, 0, "the page has no options argument")
	var options map[string]interface{}
	require.NoError(t, json.NewDecoder(strings.NewReader(page[at+len(start):])).Decode(&options))
	return options
}

// capsule-viewer#584: the host's re-check command reaches the page as the
// `verifierHint` option, on its own and beside other options, and a page
// built without one carries none (the core names no command).
func TestBuildOfflineHTMLCarriesVerifierHint(t *testing.T) {
	bundle := chartBundle(t)
	hint := "capsulectl verify --bundle <file>"

	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifierHint: hint})
	require.NoError(t, err)
	require.Equal(t, hint, bootstrapOptions(t, got)["verifierHint"])
	require.NotContains(t, got, DefaultBootstrap, "a hint alone is not the default page")

	both, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "counterparty", Depth: "L1", VerifierHint: hint})
	require.NoError(t, err)
	options := bootstrapOptions(t, both)
	require.Equal(t, hint, options["verifierHint"])
	require.Equal(t, "L1", options["depth"])

	embedded, err := BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifierHint: hint})
	require.NoError(t, err)
	require.Equal(t, hint, bootstrapOptions(t, embedded.HTML)["verifierHint"])

	for name, o := range map[string]OfflineOptions{
		"unset": {Audience: "*"},
		"empty": {Audience: "*", VerifierHint: ""},
	} {
		plain, err := BuildOfflineHTML(bundle, []byte(marker), o)
		require.NoError(t, err, name)
		require.NotContains(t, plain, "verifierHint", name)
		require.Contains(t, plain, DefaultBootstrap, name)
		plainEmbedded, err := BuildEmbeddedHTML(bundle, []byte(marker), o)
		require.NoError(t, err, name)
		require.NotContains(t, plainEmbedded.HTML, "verifierHint", name)
	}
}

// The hint is host text, kept exactly as given: quotes, backslashes, line
// breaks, U+2028/U+2029 and "</script" reach the page's script as the value
// and cannot end the element or the string.
func TestBuildOfflineHTMLVerifierHintIsKeptExactly(t *testing.T) {
	bundle := chartBundle(t)
	hint := "a \"b\" \\ c\nd e f </script><!-- g"
	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifierHint: hint})
	require.NoError(t, err)
	require.Equal(t, hint, bootstrapOptions(t, got)["verifierHint"])
	require.NotContains(t, got, "</script><!--")
	require.NotContains(t, got, " ")

	embedded, err := BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifierHint: hint})
	require.NoError(t, err)
	require.Equal(t, hint, bootstrapOptions(t, embedded.HTML)["verifierHint"])
}
