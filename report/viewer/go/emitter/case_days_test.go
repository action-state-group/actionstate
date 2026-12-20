package emitter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// capsule-viewer#828: the day of each case of a case-set Result reaches the
// page as the `caseDays` option, on its own and beside other options, and a
// page built without one carries none.
func TestBuildOfflineHTMLCarriesCaseDays(t *testing.T) {
	bundle := chartBundle(t)
	days := map[string]string{"case-a": "2026-11-30", "case-b": "2026-12-01"}
	want := map[string]interface{}{"case-a": "2026-11-30", "case-b": "2026-12-01"}

	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", CaseDays: days})
	require.NoError(t, err)
	require.Equal(t, want, bootstrapOptions(t, got)["caseDays"])
	require.NotContains(t, got, DefaultBootstrap, "case days alone are not the default page")

	both, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "counterparty", Depth: "L1", CaseDays: days})
	require.NoError(t, err)
	options := bootstrapOptions(t, both)
	require.Equal(t, want, options["caseDays"])
	require.Equal(t, "L1", options["depth"])

	embedded, err := BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", CaseDays: days})
	require.NoError(t, err)
	require.Equal(t, want, bootstrapOptions(t, embedded.HTML)["caseDays"])

	for name, o := range map[string]OfflineOptions{
		"unset": {Audience: "*"},
		"nil":   {Audience: "*", CaseDays: nil},
		"empty": {Audience: "*", CaseDays: map[string]string{}},
	} {
		plain, err := BuildOfflineHTML(bundle, []byte(marker), o)
		require.NoError(t, err, name)
		require.NotContains(t, plain, "caseDays", name)
		require.Contains(t, plain, DefaultBootstrap, name)
	}
}

func TestBuildOfflineHTMLRefusesBadCaseDays(t *testing.T) {
	bundle := chartBundle(t)
	for name, days := range map[string]map[string]string{
		"empty record id":  {"": "2026-12-01"},
		"proto record id":  {"__proto__": "2026-12-01"},
		"not a date":       {"case-a": "yesterday"},
		"no leading zeros": {"case-a": "2026-1-5"},
		"impossible date":  {"case-a": "2026-02-30"},
		"with a time":      {"case-a": "2026-12-01T10:00:00Z"},
		"empty day":        {"case-a": ""},
	} {
		_, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", CaseDays: days})
		require.Error(t, err, name)
		_, err = BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", CaseDays: days})
		require.Error(t, err, name)
	}
}
