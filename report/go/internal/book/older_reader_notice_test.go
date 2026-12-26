package book

import (
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const newerFormatNotice = "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid. It is not: they need to update."

func statedLeaf(leaf string) map[string]any {
	return map[string]any{"completeness_certificate": map[string]any{"leaf": leaf}}
}

// A report over case books holds each case's bundle as a record's payload.
func TestOlderReaderNoticeAsksEveryBundleInside(t *testing.T) {
	inside := func(leaf string) map[string]any {
		raw, err := json.Marshal(statedLeaf(leaf))
		require.NoError(t, err)
		b := statedLeaf("cll-02")
		b["records"] = []any{map[string]any{"payload": base64.StdEncoding.EncodeToString(raw)}}
		return b
	}
	assert.Equal(t, newerFormatNotice, olderReaderNotice(statedLeaf("mmr-profile-01")))
	assert.Equal(t, newerFormatNotice, olderReaderNotice(inside("mmr-profile-01")))
	assert.Empty(t, olderReaderNotice(inside("cll-02")))
	assert.Empty(t, olderReaderNotice(map[string]any{"completeness_certificate": map[string]any{}}), "a bundle that states no format")
}

// says runs a command that writes a file and checks that it says the notice
// once, on stderr and in its result.
func says(t *testing.T, args ...string) {
	t.Helper()
	stdout, stderr, err := invokeSplit(t, args...)
	require.NoError(t, err, stderr)
	assert.Equal(t, 1, strings.Count(stderr, newerFormatNotice), args)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &result), stdout)
	assert.Equal(t, newerFormatNotice, result["reader_notice"], args)
}

func TestBookFilesWarnAboutOlderReaders(t *testing.T) {
	t.Run("close --bundle-out", func(t *testing.T) {
		newAnswerPair(t)
		args := []string{"close", "--profile", "a", "--period", "day", "--date", "2026-09-24", "--counterparty", "b"}
		says(t, append(args, "--bundle-out", filepath.Join(t.TempDir(), "close.json"))...)
		_, stderr, err := invokeSplit(t, args...)
		require.NoError(t, err)
		assert.NotContains(t, stderr, newerFormatNotice, "no bundle, no notice")
	})
	t.Run("report derive, then report build", func(t *testing.T) {
		x := newPackExchange(t, packFileBody(""))
		response, bundle := x.record(), filepath.Join(x.dir, "bundle.json")
		says(t, "report", "derive", "--profile", "a", "--response", response, "--pack", x.digest, "--result", x.result(response, ""), "--out", bundle)
		assert.NotContains(t, string(mustRead(t, bundle)), newerFormatNotice, "the file itself does not say it")
		says(t, "report", "build", "--bundle", bundle, "--card", "outcome", "--out", filepath.Join(x.dir, "report.html"))
	})
	t.Run("disclose --case", func(t *testing.T) {
		p := backfillProfile(t)
		backfillPinClock(t, "2026-09-27T19:05:00Z")
		pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
		require.NoError(t, err)
		a := caseOf(t, pass, caseA)
		published, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseA, "--request", caseConversationRequest(t, a.ImportBatch, a.ImportedAt))
		require.NoError(t, err, published)
		var root cli.Publication
		require.NoError(t, json.Unmarshal([]byte(published), &root))
		out, err := invoke(t, "", "case", "checkpoint", "--profile", p.Name, "--case", caseA)
		require.NoError(t, err, out)
		args := []string{"disclose", "--profile", p.Name, "--case", caseA, "--root", root.CapsuleID, "--payloads", "selected"}
		stdout, stderr, err := invokeSplit(t, append(args, "--out", filepath.Join(t.TempDir(), "case.json"))...)
		require.NoError(t, err, stderr)
		assert.Equal(t, 1, strings.Count(stderr, newerFormatNotice))
		assert.Empty(t, stdout, "this command prints no result")
		stdout, stderr, err = invokeSplit(t, args...)
		require.NoError(t, err, stderr)
		assert.Equal(t, 1, strings.Count(stderr, newerFormatNotice), "a bundle on stdout too")
		assert.NotContains(t, stdout, newerFormatNotice)
	})
	t.Run("report build of a bundle in the older format", func(t *testing.T) {
		bundle := filepath.Join(presentationDir, "4-monthly-outcome", "bundle.json")
		stdout, stderr, err := invokeSplit(t, "report", "build", "--bundle", bundle, "--card", "outcome", "--out", filepath.Join(t.TempDir(), "report.html"))
		require.NoError(t, err, stderr)
		assert.NotContains(t, stderr, newerFormatNotice)
		assert.NotContains(t, stdout, "reader_notice")
	})
}
