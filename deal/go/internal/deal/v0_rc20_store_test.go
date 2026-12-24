package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const v0RC20StoreDir = "testdata/deal/v0-rc20-store"

// An x-deal-v0 store capsulectl-deal v0.1.0-rc20 wrote, a release that could
// still start such a deal (testdata/deal/v0-rc20-store/make.sh), opens on
// this build: the deal is listed, its report verifies and it takes its next
// step, before and after the store is moved to the new layout. No setting is
// needed for any of it (evidencebook#656).
func TestAnRC20V0StoreStillOpensAndVerifies(t *testing.T) {
	home := t.TempDir()
	dealTestEnv(t, home)
	setDealClock(t, "2027-01-04T18:00:00Z")
	store := filepath.Join(t.TempDir(), "store")
	require.NoError(t, os.MkdirAll(store, 0o700))
	for _, name := range []string{"deal.db", "signing.seed", "checkpoint.seed"} {
		require.NoError(t, os.WriteFile(filepath.Join(store, name), mustRead(t, filepath.Join(v0RC20StoreDir, "store", name)), 0o600))
	}
	profiles := filepath.Join(home, "capsule", "profiles")
	require.NoError(t, os.MkdirAll(profiles, 0o700))
	written := strings.ReplaceAll(string(mustRead(t, filepath.Join(v0RC20StoreDir, "deal.yaml"))), "@STORE@", store)
	require.NoError(t, os.WriteFile(filepath.Join(profiles, "deal.yaml"), []byte(written), 0o600))
	var ids struct{ Deal string }
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(v0RC20StoreDir, "ids.json")), &ids))

	verifies := func() {
		t.Helper()
		out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
		require.NoError(t, err, out)
		assert.Contains(t, out, ids.Deal)
		path := filepath.Join(t.TempDir(), "report.json")
		dealRun(t, "report", "--deal", ids.Deal, "--bundle", path)
		result, err := verifyBundleOutput(t, path)
		require.NoError(t, err, result)
	}
	verifies()
	dealRun(t, "note", "--deal", ids.Deal, "--kind", "message", "--input", writeJSON(t, `{"from":"agent","text":"The sticker was ordered."}`))
	verifies()
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	verifies()
	dealRun(t, "note", "--deal", ids.Deal, "--kind", "message", "--input", writeJSON(t, `{"from":"agent","text":"It arrived."}`))
	verifies()
	// The deal the release opened can still be closed.
	dealRun(t, "close", "--deal", ids.Deal, "--input", writeJSON(t, `{"status":"received"}`))
	verifies()
	out, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err, out)
	assert.Contains(t, out, `"closed"`)
}
