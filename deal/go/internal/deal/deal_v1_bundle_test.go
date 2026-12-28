package deal

import (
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
