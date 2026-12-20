package book

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAnOverLimitBundleNamesItsSizeLimitAndHowToNarrow: a bundle that is not
// over case books and exceeds the size every reader verifies is refused with
// a hint naming its size, the limit and what narrows it, never the bare
// limit error the caller prints as suppressed text (evidencebook#1216). No
// file is left.
func TestAnOverLimitBundleNamesItsSizeLimitAndHowToNarrow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bookClock(t, day0)
	storedJSONLProfile(t, "a")
	published := publishFile(t, "a", sealRequestFile(t, "published-1"))
	limit := caseSetSizeLimit
	t.Cleanup(func() { caseSetSizeLimit = limit })

	// Under the limit the same disclose succeeds.
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	_, err := invoke(t, "", "disclose", "--profile", "a", "--root", published.CapsuleID, "--payloads", "all", "--attach-input-originals", "--out", bundlePath)
	require.NoError(t, err)
	assert.FileExists(t, bundlePath)

	caseSetSizeLimit = 1 << 10
	overPath := filepath.Join(t.TempDir(), "over.json")
	_, err = invoke(t, "", "disclose", "--profile", "a", "--root", published.CapsuleID, "--closure-depth", "2", "--payloads", "all", "--attach-input-originals", "--out", overPath)
	require.ErrorIs(t, err, cli.ErrInput)
	message := cli.SafeError(err)
	for _, want := range []string{"this bundle is ", "over 0.0 MiB", "cannot be verified by its reader", "drop --attach-input-originals", "--payloads selected with --suppress", "lower --closure-depth"} {
		assert.Contains(t, message, want)
	}
	assert.NoFileExists(t, overPath)

	// A bundle that carries nothing optional names only what is left to narrow.
	_, err = invoke(t, "", "bundle", "--profile", "a", "--root", published.CapsuleID, "--out", overPath)
	require.ErrorIs(t, err, cli.ErrInput)
	message = cli.SafeError(err)
	assert.Contains(t, message, "root the bundle at fewer records")
	assert.NotContains(t, message, "--attach-input-originals")
	assert.NotContains(t, message, "--payloads")
}

func TestNarrowOverLimitNamesOnlyTheOptionsInUse(t *testing.T) {
	assert.Equal(t, "narrow it: root the bundle at fewer records (a narrower window or set)", narrowOverLimit(1, false, false, false))
	assert.Contains(t, narrowOverLimit(2, true, true, false), "drop --attach-input-originals, or withhold payloads (--payloads selected with --suppress agent_input or agent_output), or lower --closure-depth")
	assert.NotContains(t, narrowOverLimit(1, true, false, true), "--suppress")
}

// TestReportCoverageReadsABundleAsLargeAsAnyOtherBundleReader: `report
// coverage --bundle` reads a bundle file with the bundle reader's bound, not
// the 12 MiB of a request or Result file (evidencebook#1224). A 13 MiB file
// that is no bundle is refused for what it is, never for its size.
func TestReportCoverageReadsABundleAsLargeAsAnyOtherBundleReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.json")
	require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte(" "), 13<<20), 0o600))
	_, err := invoke(t, "", "report", "coverage", "--bundle", path, "--holder-checkpoint-key", strings.Repeat("ab", 32))
	require.Error(t, err)
	assert.NotContains(t, cli.SafeError(err), "12 MiB")
}
