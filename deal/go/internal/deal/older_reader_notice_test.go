package deal

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const newerFormatNotice = "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid. It is not: they need to update."

func statedLeaf(leaf string) map[string]any {
	return map[string]any{"completeness_certificate": map[string]any{"leaf": leaf}}
}

// A bundle of the older format can hold newer ones, and the notice is about
// those too.
func TestOlderReaderNoticeAsksEveryBundleInside(t *testing.T) {
	newer := statedLeaf("mmr-profile-01")
	raw, err := json.Marshal(newer)
	require.NoError(t, err)
	outer := func(inside any) map[string]any {
		b := statedLeaf("cll-02")
		b["extensions"] = map[string]any{"x": []any{inside}}
		return b
	}
	assert.Equal(t, newerFormatNotice, olderReaderNotice(newer))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(outer(newer)))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(outer(base64.StdEncoding.EncodeToString(raw))), "a record's payload")
	assert.Empty(t, olderReaderNotice(outer(statedLeaf("cll-02"))))
	assert.Empty(t, olderReaderNotice(map[string]any{"completeness_certificate": map[string]any{}}), "a bundle that states no format")
	assert.Empty(t, olderReaderNotice(outer("eyJ not base64")))
}

// noticeOf runs a deal command and returns how often it said the notice, and
// the notice in its result.
func noticeOf(t *testing.T, args ...string) (int, any) {
	t.Helper()
	stdout, stderr := invokeSplit(t, append([]string{"--profile", "deal"}, args...)...)
	var result map[string]any
	if strings.TrimSpace(stdout) != "" {
		require.NoError(t, json.Unmarshal([]byte(stdout), &result), stdout)
	}
	return strings.Count(stderr, newerFormatNotice), result["reader_notice"]
}

// A new deal's log is in the newer format; a History's and a composition's own
// logs are in the older one and hold the deals' bundles.
func TestDealFilesWarnAboutOlderReaders(t *testing.T) {
	at := func(name string) string { return filepath.Join(t.TempDir(), name) }
	says := func(t *testing.T, args ...string) {
		t.Helper()
		times, stated := noticeOf(t, args...)
		assert.Equal(t, 1, times, args)
		assert.Equal(t, newerFormatNotice, stated, args)
	}

	t.Run("an x-deal-v0 deal", func(t *testing.T) {
		dealFixture(t)
		id := openPrivateDeal(t)
		says(t, "deal", "report", "--deal", id, "--html", at("r.html"), "--bundle", at("r.json"), "--email", at("r.eml"))
		says(t, "deal", "report", "--deal", id, "--email", at("alone.eml"))
		says(t, "deal", "report", "--deal", id, "--html", at("s.html"), "--share", "counterparty", "--to", "a reader")
		says(t, "disclose", "--deal", id, "--share", "counterparty", "--to", "a reader", "--out", at("d.json"))
		says(t, "deal", "history", "--deal", id, "--to", "a reader", "--out", at("h.json"), "--html", at("h.html"))

		// `bundle` prints no result object.
		times, stated := noticeOf(t, "bundle", "--deal", id, "--out", at("b.json"))
		assert.Equal(t, 1, times)
		assert.Nil(t, stated)
		stdout, stderr := invokeSplit(t, "--profile", "deal", "bundle", "--deal", id)
		assert.Equal(t, newerFormatNotice+"\n", stderr)
		assert.NotContains(t, stdout, newerFormatNotice, "the file itself does not say it")
		_, stderr = invokeSplit(t, "--profile", "deal", "deal", "report", "--deal", id)
		assert.NotContains(t, stderr, newerFormatNotice, "no file, no notice")
	})
	t.Run("an x-deal-v1 deal", func(t *testing.T) {
		h := newHandshakeV1(t)
		says(t, "deal", "report", "--deal", h.dealID, "--bundle", at("w.json"), "--withheld")
		sent := at("sent.json")
		says(t, "deal", "report", "--deal", h.dealID, "--bundle", at("own.json"))
		says(t, "deal", "report", "--deal", h.dealID, "--html", at("own.html"))
		says(t, "deal", "report", "--deal", h.dealID, "--bundle", sent, "--share", "counterparty", "--to", "a reader")
		says(t, "deal", "report", "--copy", sent, "--html", at("copy.html"))
		times, stated := noticeOf(t, "deal", "report", "--deal", h.dealID, "--out", at("signed.json"))
		assert.Zero(t, times, "the signed report alone holds no bundle")
		assert.Nil(t, stated)
		says(t, "deal", "history", "--deal", h.dealID, "--to", "a reader", "--out", at("h.json"), "--html", at("h.html"))
	})
}

// A copy an earlier release wrote is one every release reads.
func TestAnOlderCopyGetsNoNotice(t *testing.T) {
	copies, err := filepath.Glob("testdata/v0-old-copies/*.json")
	require.NoError(t, err)
	require.NotEmpty(t, copies)
	for _, path := range copies {
		c, stderr, result := &cobra.Command{}, &bytes.Buffer{}, map[string]any{}
		c.SetErr(stderr)
		addReaderNotice(c, result, mustRead(t, path))
		assert.Empty(t, stderr.String(), path)
		assert.Empty(t, result, path)
	}
}
