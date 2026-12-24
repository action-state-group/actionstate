package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPageNamesOnlyAnHTTPSOrigin(t *testing.T) {
	for _, ok := range []string{"https://cases.example", "https://cases.example:8443/"} {
		require.NoError(t, checkPageEndpoint(ok), ok)
	}
	for _, bad := range []string{"http://cases.example", "https://cases.example/path", "https://cases.example?q=1",
		"https://cases.example#", "https://[2001:db8::1]", "HTTPS://cases.example", "https://u:p@cases.example", "https://a;b.example", "https://$(id).example", "cases.example"} {
		require.Error(t, checkPageEndpoint(bad), bad)
	}
}

// TestThePrintedFetchCommandRuns: the command a page prints is one this
// release runs, its placeholders filled, against a holder's responder.
func TestThePrintedFetchCommandRuns(t *testing.T) {
	cp := sealedCasePage(t)
	partial := filepath.Join(t.TempDir(), "partial.json")
	require.NoError(t, os.WriteFile(partial, cp.partial, 0o600))
	_, page, err := runReportBuild(t, partial, "--card", "outcome", "--holder-checkpoint-key", cp.checkpointKey,
		"--profile", cp.p.Name, "--seal", "--fetch-endpoint", "https://cases.example")
	require.NoError(t, err)
	raw, err := os.ReadFile(page)
	require.NoError(t, err)
	found := regexp.MustCompile(`capsulectl book report fetch .*?</code>`).Find(raw)
	require.NotNil(t, found, "the page prints no fetch command")
	words := strings.Fields(regexp.MustCompile(`</?(nobr|code)>`).ReplaceAllString(string(found), ""))
	var flags []string
	for _, w := range words {
		if strings.HasPrefix(w, "--") {
			flags = append(flags, w)
		}
	}
	require.Equal(t, []string{"--page", "--checkpoint-key", "--responder-key", "--endpoint", "--all"}, flags, string(found))

	srv := serveCases(t, cp.p, page)
	filled := strings.NewReplacer("PAGE.html", page, "CHECKPOINT_KEY", cp.checkpointKey, "RESPONDER_KEY", cp.responderKey,
		"https://cases.example", srv.URL).Replace(strings.Join(words[1:], "\x00"))
	// The test responder is plain http on this machine; a holder's origin is https.
	out, err := invoke(t, "", append(strings.Split(filled, "\x00")[1:], "--allow-private-network")...)
	require.NoError(t, err, out)
	var got fetchResult
	require.NoError(t, json.Unmarshal([]byte(out), &got), out)
	assert.Equal(t, fetchChecked, lineOf(t, got, caseA).Line, lineOf(t, got, caseA).Detail)
}
