package book

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A case left off a case-book page is sized from the profile's book: one too
// large for a fetch reply refuses the page, sealed now or earlier; with no
// book at hand the page is built and names it as not checked
// (actionstate#3034).
func TestAPageNeverLeavesOffACaseNobodyCanFetch(t *testing.T) {
	p := periodProfile(t)
	sealed, err := sealSet(t, p, "--from", "2026-09-26", "--to", "2026-09-27")
	require.NoError(t, err)
	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, true))
	require.NoError(t, err)
	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	disclose := func(name string, more ...string) string {
		path := filepath.Join(t.TempDir(), name+".json")
		out, err := invoke(t, "", append([]string{"disclose", "--profile", p.Name, "--root", built.RecordID, "--out", path}, more...)...)
		require.NoError(t, err, out)
		return path
	}
	whole := disclose("all", "--payloads", "all")
	leftOff := disclose("left-off", "--payloads", "selected", "--withhold-payload", sealed.Cases[0].Record)
	args := []string{"--card", "outcome", "--holder-checkpoint-key", holderKey}

	result, _, err := runReportBuild(t, leftOff, append(args, "--profile", p.Name)...)
	require.NoError(t, err)
	assert.Empty(t, result.CasesNotSizeChecked, "a case that fits is checked and built")

	before := caseFetchLimit
	caseFetchLimit = 10
	t.Cleanup(func() { caseFetchLimit = before })
	_, page, err := runReportBuild(t, leftOff, append(args, "--profile", p.Name)...)
	require.ErrorContains(t, err, "over the limit of one fetch reply")
	assert.ErrorContains(t, err, caseA)
	assert.NoFileExists(t, page)

	result, _, err = runReportBuild(t, whole, append(args, "--profile", p.Name)...)
	require.NoError(t, err, "a large case carried on the page is not refused")
	assert.Empty(t, result.CasesNotSizeChecked)

	result, _, err = runReportBuild(t, leftOff, args...)
	require.NoError(t, err)
	assert.Equal(t, []string{caseA}, result.CasesNotSizeChecked)
}
