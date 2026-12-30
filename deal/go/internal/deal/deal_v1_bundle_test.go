package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

func TestV1DealBundleIsYourOwnCopy(t *testing.T) {
	v1Fixture(t)
	h := agreedBoth(t, offerTo)
	h.buyer.act(t)
	file := filepath.Join(t.TempDir(), "bundle.json")
	_, err := invoke(t, "", "--profile", "deal", "bundle", "--deal", h.dealID, "--out", file)
	require.NoError(t, err)
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	_, err = evidencebook.VerifyBundle(raw)
	require.NoError(t, err)

	// Every record and payload, as `deal report --bundle` carries them.
	report := filepath.Join(t.TempDir(), "report.json")
	dealRun(t, "report", "--deal", h.dealID, "--bundle", report)
	read := func(path string) map[string]any {
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		var b map[string]any
		require.NoError(t, json.Unmarshal(raw, &b))
		return b
	}
	own, full := read(file), read(report)
	assert.Equal(t, full["records"], own["records"])
	assert.Equal(t, full["disclosures"], own["disclosures"])
	assert.NotEmpty(t, own["disclosures"])
	assert.Contains(t, v1Err(t, "report", "--deal", h.dealID, "--bundle", file), "exists")
	_, err = invoke(t, "", "--profile", "deal", "bundle", "--deal", h.dealID, "--producer-key", "00")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--producer-key is not served")

	printed, err := invoke(t, "", "--profile", "deal", "bundle", "--deal", h.dealID)
	require.NoError(t, err)
	_, err = evidencebook.VerifyBundle([]byte(printed))
	require.NoError(t, err)

	for _, args := range [][]string{
		{"disclose", "--deal", h.dealID},
		{"disclose", "--deal", h.dealID, "--share", "counterparty", "--to", "them", "--out", file + "2"},
		{"bundle", "--deal", h.dealID, "--share", "counterparty"},
		{"bundle", "--deal", h.dealID, "--to", "them"},
	} {
		_, err = invoke(t, "", append([]string{"--profile", "deal"}, args...)...)
		require.Error(t, err, "%v", args)
		assert.Contains(t, err.Error(), "deal report --deal "+h.dealID+" --share", "%v", args)
	}
	assert.NoFileExists(t, file+"2")
}
