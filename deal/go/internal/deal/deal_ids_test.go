package deal

import (
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dealprofileDir is this module's dealprofile package (the profile moved into the
// module with the launcher, evidencebook#1293), and dealProfileDir the x-deal-v0
// profile it ships: its schemas, fixtures, reference checker (check_profile.py)
// and test data.
var (
	dealprofileDir = filepath.Join("..", "..", "dealprofile")
	dealProfileDir = filepath.Join(dealprofileDir, "x-deal-v0")
)

// sameID compares identifiers as their fingerprints would.
func TestDealSameID(t *testing.T) {
	assert.True(t, sameID("phone", "+1 555 010 2000", "(555) 010-2000"))
	assert.True(t, sameID("domain", "book.coastaljetrentals.example", "https://CoastalJetRentals.example/"))
	assert.False(t, sameID("payee", "Coastal Jet Rentals LLC", "M. Torres"))
}

func TestDealScanRefusesRawIdentifiers(t *testing.T) {
	ok := map[string]interface{}{"body": map[string]interface{}{"text": "has 2 jet skis", "digest": "0123456789abcdef0123"}}
	require.NoError(t, scanRecord(ok, []string{"M. Torres"}))
	for _, text := range []string{"call (555) 010-2044", "mail bookings@coastal.example", "ask for m. torres", "seller rating 4.9"} {
		rec := map[string]interface{}{"body": map[string]interface{}{"text": text}}
		assert.ErrorIs(t, scanRecord(rec, []string{"M. Torres"}), cli.ErrInput, text)
	}
}
