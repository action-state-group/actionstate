// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const v0510StoresDir = "testdata/v0510-stores"

// openStores copies the committed stores out and returns their deals, each
// with the config that opens its own copy.
func openStores(t *testing.T, dir string) []honestDeal {
	t.Helper()
	var index []struct{ Side, Deal string }
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, "deals.json")), &index))
	predicate, err := filepath.Abs(filepath.Join(v0510StoresDir, "materiality.json"))
	require.NoError(t, err)
	configs := map[string]string{}
	var deals []honestDeal
	for _, d := range index {
		config, opened := configs[d.Side]
		if !opened {
			config = t.TempDir()
			store := filepath.Join(t.TempDir(), "store")
			for from, to := range map[string]string{"config": config, "store": store} {
				root := filepath.Join(dir, d.Side, from)
				require.NoError(t, filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
					if err != nil || e.IsDir() {
						return err
					}
					raw := mustRead(t, path)
					if !strings.Contains(e.Name(), ".db") {
						raw = []byte(strings.NewReplacer("@STORE@", store, "@PREDICATE@", predicate).Replace(string(raw)))
					}
					rel, err := filepath.Rel(root, path)
					if err != nil {
						return err
					}
					target := filepath.Join(to, rel)
					if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
						return err
					}
					return os.WriteFile(target, raw, 0o600)
				}))
			}
			configs[d.Side] = config
		}
		deals = append(deals, honestDeal{config, d.Deal})
	}
	return deals
}

// Untouched stores v0.51.0 wrote are never refused (actionstate#4319).
func TestAnUntouchedV0510StoreIsNeverRefused(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	deals := openStores(t, v0510StoresDir)
	setDealClock(t, time.Date(2026, 9, 28, 18, 0, 0, 0, time.UTC).Format(time.RFC3339))
	kinds := verifyHonest(t, deals)
	for _, k := range []string{"open", "intent", "message", "agent_move", "change", "evidence", "snapshot", "check", "act", "approval", "claim", "counterparty_profile"} {
		require.True(t, kinds[k], "no %s step was walked: %v", k, kinds)
	}
	// The buyer's deal takes its next check.
	party(t, deals[0].config)
	out := dealRun(t, "check", "--deal", deals[0].dealID, "--input", writeJSON(t, strings.Replace(payInput, "%s", `,"payment_ref":"`+strings.Repeat("ef", 32)+`"`, 1)))
	require.NotEmpty(t, out["check_id"], "%v", out)
}
