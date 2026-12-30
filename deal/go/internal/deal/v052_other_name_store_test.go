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

// Stores actionstate/v0.52.0 wrote
// (testdata/deal/v052-other-name-store/make.sh), each a paid deal with a shop
// agreement naming another key: that one alone, or received after one naming
// the buyer, with a record of the buyer's naming it. The payment stays on the
// record, the dispute still opens, and no agreement of the shop's is counted.
func TestAPaidDealWhoseShopAgreementNamesAnotherKeepsItsPayment(t *testing.T) {
	for name, dir := range map[string]string{
		"the wrong one alone":          "testdata/deal/v052-other-name-store",
		"a later one the records name": "testdata/deal/v052-later-wrong-store",
	} {
		t.Run(name, func(t *testing.T) { paidDealWithAnotherName(t, dir) })
	}
}

func paidDealWithAnotherName(t *testing.T, dir string) {
	home := t.TempDir()
	dealTestEnv(t, home)
	store := filepath.Join(t.TempDir(), "store")
	require.NoError(t, os.MkdirAll(store, 0o700))
	for _, name := range []string{"deal.db", "signing.seed", "checkpoint.seed"} {
		require.NoError(t, os.WriteFile(filepath.Join(store, name), mustRead(t, filepath.Join(dir, "store", name)), 0o600))
	}
	profiles := filepath.Join(home, "capsule", "profiles")
	require.NoError(t, os.MkdirAll(profiles, 0o700))
	written := strings.ReplaceAll(string(mustRead(t, filepath.Join(dir, "deal.yaml"))), "@STORE@", store)
	require.NoError(t, os.WriteFile(filepath.Join(profiles, "deal.yaml"), []byte(written), 0o600))
	var ids struct{ Deal string }
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(dir, "ids.json")), &ids))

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
	// No further payment goes out on it: the pay check says why.
	assert.Contains(t, v1Err(t, "check", "--deal", ids.Deal, "--input", writeJSON(t, fmt.Sprintf(`{"action":"pay","amount_minor":100,"authorized_max_minor":4500,"terms":{"item":"lamp","price_minor":4500,"currency":"USD"},"payment_ref":"%s"}`, strings.Repeat("cd", 32)))),
		"The shop's agreement names another buyer, so it doesn't count. Ask the shop for a new offer and start again. I haven't paid.")
	out := dealRun(t, "dispute", "--deal", ids.Deal, "--row", "paid_as_agreed", "--out", filepath.Join(t.TempDir(), "dispute.json"))
	assert.Equal(t, "dispute", out["kind"])
}
