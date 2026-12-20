package emitter

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// capsule-viewer#846: the host's verify command and its own verifier report
// reach the page as the `verifyCommand` and `verifierReport` options (HTML
// and embedded), so a host no longer hand-writes the renderEvidenceGraph
// bootstrap to pass them; a page built without them carries neither.
func TestBuildOfflineHTMLCarriesVerifyCommandAndReport(t *testing.T) {
	bundle := chartBundle(t)
	command := "capsulectl verify --bundle <file> </script>"
	report := `{"schema":"capsule-cli-result/v1","ok":true,"bundle_sha256":"ab","n":[1,2]}`

	got, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifyCommand: command, VerifierReport: report})
	require.NoError(t, err)
	options := bootstrapOptions(t, got)
	require.Equal(t, command, options["verifyCommand"])
	require.Equal(t, map[string]interface{}{
		"schema": "capsule-cli-result/v1", "ok": true, "bundle_sha256": "ab", "n": []interface{}{float64(1), float64(2)},
	}, options["verifierReport"])
	require.NotContains(t, got, "</script> ", "host text cannot end the script")

	embedded, err := BuildEmbeddedHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifyCommand: command, VerifierReport: report})
	require.NoError(t, err)
	require.Equal(t, command, bootstrapOptions(t, embedded.HTML)["verifyCommand"])
	require.Contains(t, bootstrapOptions(t, embedded.HTML), "verifierReport")

	plain, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*"})
	require.NoError(t, err)
	require.NotContains(t, plain, "verifyCommand")
	require.NotContains(t, plain, "verifierReport")
	require.Contains(t, plain, DefaultBootstrap, "no new option leaves the default page unchanged")
}

func TestBuildOfflineHTMLRefusesAVerifierReportItCannotCarry(t *testing.T) {
	bundle := chartBundle(t)
	for name, report := range map[string]string{
		"not JSON":      "{nope",
		"trailing text": `{"ok":true} x`,
		"fraction":      `{"n":1.5}`,
	} {
		_, err := BuildOfflineHTML(bundle, []byte(marker), OfflineOptions{Audience: "*", VerifierReport: report})
		require.Error(t, err, name)
		require.Contains(t, err.Error(), "no page is written", name)
	}
}
