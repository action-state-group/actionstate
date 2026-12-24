package emitter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// #2420: the publisher's sample-data mark reaches the page options, alone too,
// and a page built without it carries no `demo` member.
func TestBuildOfflineHTMLCarriesDemo(t *testing.T) {
	bundle := chartBundle(t)

	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Demo: true})
	require.NoError(t, err)
	require.NotContains(t, got, DefaultBootstrap, "the mark alone is not the default page")
	require.Equal(t, true, bootstrapOptions(t, got)["demo"])

	embedded, err := BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", Demo: true})
	require.NoError(t, err)
	require.Equal(t, true, bootstrapOptions(t, embedded.HTML)["demo"])

	unmarked, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", TrustCopy: "shared"})
	require.NoError(t, err)
	require.NotContains(t, bootstrapOptions(t, unmarked), "demo")

	plain, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*"})
	require.NoError(t, err)
	require.Contains(t, plain, DefaultBootstrap)
}
