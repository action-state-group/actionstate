package emitter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// capsule-viewer#618: the host's say that a page is a copy made to send
// reaches the page as `trust.copy`, the only member of `trust` a host sets,
// and a page built without it carries no `trust` member at all.
func TestBuildOfflineHTMLCarriesTrustCopy(t *testing.T) {
	bundle := chartBundle(t)

	for _, copy := range []string{"shared", "private"} {
		got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", TrustCopy: copy})
		require.NoError(t, err, copy)
		require.NotContains(t, got, DefaultBootstrap, "a copy alone is not the default page: "+copy)
		require.Equal(t, map[string]interface{}{"copy": copy}, bootstrapOptions(t, got)["trust"], copy)

		both, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "counterparty", Depth: "L1", TrustCopy: copy})
		require.NoError(t, err, copy)
		options := bootstrapOptions(t, both)
		require.Equal(t, map[string]interface{}{"copy": copy}, options["trust"], copy)
		require.Equal(t, "L1", options["depth"], copy)

		embedded, err := BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", TrustCopy: copy})
		require.NoError(t, err, copy)
		require.Equal(t, map[string]interface{}{"copy": copy}, bootstrapOptions(t, embedded.HTML)["trust"], copy)
	}

	for name, o := range map[string]OfflineOptions{
		"unset": {Audience: "*"},
		"empty": {Audience: "*", TrustCopy: ""},
	} {
		plain, err := BuildOfflineHTML(bundle, []byte(marker), o)
		require.NoError(t, err, name)
		require.NotContains(t, plain, `"trust"`, name)
		require.Contains(t, plain, DefaultBootstrap, name)
		plainEmbedded, err := BuildEmbeddedHTML(bundle, []byte(marker), o)
		require.NoError(t, err, name)
		require.NotContains(t, plainEmbedded.HTML, `"trust"`, name)
	}
}

func TestBuildOfflineHTMLRefusesAnUnknownTrustCopy(t *testing.T) {
	bundle := chartBundle(t)
	o := OfflineOptions{Audience: "*", TrustCopy: "sent"}
	_, err := BuildOfflineHTML(bundle, []byte(marker), o)
	require.ErrorContains(t, err, "trust copy is not private or shared")
	_, err = BuildEmbeddedHTML(bundle, []byte(marker), o)
	require.ErrorContains(t, err, "trust copy is not private or shared")
}
