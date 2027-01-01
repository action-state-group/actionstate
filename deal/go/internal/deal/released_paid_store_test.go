// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// releasedStore loads a store actionstate/v0.52.2 wrote
// (testdata/deal/v0522-paid-stores) and returns its deal.
func releasedStore(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join("testdata/deal/v0522-paid-stores", name)
	home := t.TempDir()
	dealTestEnv(t, home)
	store := filepath.Join(t.TempDir(), "store")
	require.NoError(t, os.MkdirAll(store, 0o700))
	for _, f := range []string{"deal.db", "signing.seed", "checkpoint.seed"} {
		require.NoError(t, os.WriteFile(filepath.Join(store, f), mustRead(t, filepath.Join(dir, "store", f)), 0o600))
	}
	profiles := filepath.Join(home, "capsule", "profiles")
	require.NoError(t, os.MkdirAll(profiles, 0o700))
	predicate, err := filepath.Abs("../../dealprofile/x-deal-v0/materiality-predicate/neutral.json")
	require.NoError(t, err)
	written := strings.NewReplacer("@STORE@", store, "@PREDICATE@", predicate).Replace(string(mustRead(t, filepath.Join(dir, "deal.yaml"))))
	require.NoError(t, os.WriteFile(filepath.Join(profiles, "deal.yaml"), []byte(written), 0o600))
	var ids struct{ Deal string }
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, "ids.json")), &ids))
	return ids.Deal
}

// readsAsSealed is the verified read every check and send makes, and the
// deal's sent payments.
func readsAsSealed(t *testing.T, dealID string) int {
	t.Helper()
	s, err := openDealSession(context.WithValue(t.Context(), v1ReceiveKey{}, true), dealProfile(t))
	require.NoError(t, err)
	defer func() { require.NoError(t, s.close()) }()
	events, err := s.v1Events(t.Context(), dealID)
	require.NoError(t, err)
	n := 0
	for _, e := range events {
		if e.Event.Kind == "act" {
			n++
		}
	}
	return n
}

func TestAStoreAReleaseWroteIsNotRefused(t *testing.T) {
	for name, acts := range map[string]int{
		"paid":          3, // one settled, one failed, one in flight
		"interrupted":   3, // the last send stopped before its record was appended
		"refund-seller": 0,
		"refund-buyer":  0,
	} {
		t.Run(name, func(t *testing.T) {
			dealID := releasedStore(t, name)
			sent := readsAsSealed(t, dealID)
			if acts > 0 {
				assert.Equal(t, acts, sent)
			} else {
				assert.Positive(t, sent)
			}
			if name != "paid" && name != "interrupted" {
				return
			}
			check := dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":100,"authorized_max_minor":100,"payment_ref":%q}`, "inv-4")))
			if check["proceed"] != true {
				dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "yes", "--shown-card", writeJSON(t, check["card"].(string)))
			}
			dealRun(t, "settle", "--deal", dealID, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash")
		})
	}
}
