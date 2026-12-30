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

const v052OtherNameStoreDir = "testdata/deal/v052-other-name-store"

// A store actionstate/v0.52.0 wrote
// (testdata/deal/v052-other-name-store/make.sh): a paid deal whose shop
// agreement names another key. The payment stays on the record, the dispute
// still opens, and the agreement is not counted.
func TestAPaidDealWhoseShopAgreementNamesAnotherKeepsItsPayment(t *testing.T) {
	home := t.TempDir()
	dealTestEnv(t, home)
	store := filepath.Join(t.TempDir(), "store")
	require.NoError(t, os.MkdirAll(store, 0o700))
	for _, name := range []string{"deal.db", "signing.seed", "checkpoint.seed"} {
		require.NoError(t, os.WriteFile(filepath.Join(store, name), mustRead(t, filepath.Join(v052OtherNameStoreDir, "store", name)), 0o600))
	}
	profiles := filepath.Join(home, "capsule", "profiles")
	require.NoError(t, os.MkdirAll(profiles, 0o700))
	written := strings.ReplaceAll(string(mustRead(t, filepath.Join(v052OtherNameStoreDir, "deal.yaml"))), "@STORE@", store)
	require.NoError(t, os.WriteFile(filepath.Join(profiles, "deal.yaml"), []byte(written), 0o600))
	var ids struct{ Deal string }
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(v052OtherNameStoreDir, "ids.json")), &ids))

	path := filepath.Join(t.TempDir(), "keep.json")
	setDealClock(t, "2026-09-27T18:10:00Z") // past the next checkpoint
	dealRun(t, "tick")
	dealRun(t, "report", "--deal", ids.Deal, "--share", "keep", "--bundle", path)
	result, err := verifyBundleOutput(t, path)
	require.NoError(t, err, result)
	report := string(mustRead(t, path))
	// The agreement stays in the records and is not counted: the deal reads as
	// not agreed by the shop, and the report says why.
	assert.Contains(t, report, "names_another")
	assert.Contains(t, report, "awaiting_agreement")
	list, err := invoke(t, "", "--profile", "deal", "deal", "list", "--json")
	require.NoError(t, err, list)
	assert.Contains(t, list, `"open_start":"awaiting_agreement"`)
	// The payment sent stays among the deal's steps, which the card's limits
	// are counted from, and the dispute opens.
	s, err := openDealSession(context.WithValue(t.Context(), v1ReceiveKey{}, true), dealProfile(t))
	require.NoError(t, err)
	events, err := s.v1Events(t.Context(), ids.Deal)
	require.NoError(t, s.close())
	require.NoError(t, err)
	sent := 0
	for _, e := range events {
		if e.Event.Kind == "act" {
			sent++
		}
	}
	assert.Equal(t, 1, sent, "the payment sent")
	// No further payment goes out on it.
	check := dealRun(t, "check", "--deal", ids.Deal, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":100,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"},"payment_ref":"%s"}`, strings.Repeat("cd", 32))))
	assert.Contains(t, v1Err(t, "settle", "--deal", ids.Deal, "--check", check["check_id"].(string), "--sent", "--payment-ref-type", "ln.payment_hash"),
		"The shop's agreement names another buyer, so it doesn't count. Ask the shop for a new offer and start again. I haven't paid.")
	out := dealRun(t, "dispute", "--deal", ids.Deal, "--row", "paid_as_agreed", "--out", filepath.Join(t.TempDir(), "dispute.json"))
	assert.Equal(t, "dispute", out["kind"])
}
